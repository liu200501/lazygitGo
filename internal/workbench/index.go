package workbench

import (
	"slices"
	"strings"
)

// CheckoutFilter narrows the branch list by whether a worktree has the branch.
type CheckoutFilter uint8

const (
	CheckoutAny CheckoutFilter = iota
	// CheckedOut keeps branches that a worktree has checked out.
	CheckedOut
	// NoWorktree keeps branches that no worktree has checked out.
	NoWorktree
)

// UpstreamFilter narrows branches by their remote branch.
type UpstreamFilter uint8

const (
	UpstreamAny UpstreamFilter = iota
	// HasUpstream keeps branches that track a remote branch.
	HasUpstream
	// LocalOnly keeps branches that track nothing.
	LocalOnly
	// UpstreamGone keeps branches whose remote branch was deleted.
	UpstreamGone
)

// SyncFilter narrows branches by how far they are from their upstream.
type SyncFilter uint8

const (
	SyncAny SyncFilter = iota
	// Unpushed keeps branches with commits their upstream lacks.
	Unpushed
	// Unpulled keeps branches that lack commits their upstream has.
	Unpulled
	// InSync keeps branches that track an upstream and match it.
	InSync
)

// AgeFilter narrows rows by the time of their last commit.
type AgeFilter uint8

const (
	AgeAny AgeFilter = iota
	Within7Days
	Within30Days
	Older90Days
)

// Filter scopes a search. The zero value keeps everything.
type Filter struct {
	// RepoID limits every view to one repository.
	RepoID string
	// DirtyOnly keeps worktrees with changes. A worktree whose status was never
	// read, or is stale, failed or timed out, cannot be called clean, so it is
	// counted in Results.Unconfirmed instead of being dropped without a word.
	DirtyOnly bool
	Checkout  CheckoutFilter
	// CleanOnly keeps worktrees whose status is known and has no changes.
	CleanOnly bool
	Upstream  UpstreamFilter
	Sync      SyncFilter
	Age       AgeFilter
	// Now is the time the freshness of a status is judged against, in Unix seconds.
	Now int64
}

// Results are positions in the index, one list per view. Reusing a Results
// between searches reuses its slices, so a keystroke allocates almost nothing.
type Results struct {
	Worktrees []int32
	Branches  []int32
	Repos     []int32
	// Unconfirmed is how many worktrees matching the query and scope have no
	// confirmed status. It is only filled when the filter asks for dirty ones.
	Unconfirmed int
}

type wtRow struct {
	repo, wt int32
	key      string
	ticket   string
}

type brRow struct {
	repo, br int32
	key      string
	ticket   string
}

type repoRow struct {
	key              string
	wtStart, brStart int
}

// Index holds search keys and positions for one repository listing.
// Searches use the current worktree statuses and never wait for Git.
type Index struct {
	repos []Repo
	wts   []wtRow
	brs   []brRow
	rps   []repoRow
	// TTL is how many seconds a successful status read stays fresh.
	TTL int64
}

// maxTokens is the most words a query uses; later words are ignored.
const maxTokens = 8

// NewIndex builds lowercase search keys. It shares branch and worktree
// storage with its caller, which must replace slices when names, paths,
// checkouts or other indexed fields change.
func NewIndex(repos []Repo, ttl int64) *Index {
	return Reindex(nil, repos, ttl)
}

// Reindex reuses search strings for unchanged repositories. Git refreshes
// replace whole branch/worktree slices. Status and base counts change in
// place, but searches read those fields live, never from a search string.
func Reindex(prev *Index, repos []Repo, ttl int64) *Index {
	// Keep the old slice headers valid until a batched refresh is applied.
	ix := &Index{repos: slices.Clone(repos), TTL: ttl}
	var wtN, brN int
	for i := range repos {
		wtN += len(repos[i].Worktrees)
		brN += len(repos[i].Branches)
	}
	ix.wts = make([]wtRow, 0, wtN)
	ix.brs = make([]brRow, 0, brN)
	ix.rps = make([]repoRow, 0, len(repos))
	var sb strings.Builder
	key := func(parts ...string) string {
		sb.Reset()
		for i, part := range parts {
			if i > 0 {
				sb.WriteByte(0)
			}
			sb.WriteString(part)
		}
		return strings.ToLower(sb.String())
	}
	// Match old rows by repository ID, so adding, removing, pinning or
	// reordering repositories only rebuilds the ones that really changed.
	var prevAt map[string]int
	if prev != nil {
		prevAt = make(map[string]int, len(prev.repos))
		for i := range prev.repos {
			prevAt[prev.repos[i].ID] = i
		}
	}
	for ri := range repos {
		repo := &repos[ri]
		row := repoRow{wtStart: len(ix.wts), brStart: len(ix.brs)}
		if pi, ok := prevAt[repo.ID]; ok && sameSearchSource(&prev.repos[pi], repo) {
			old := prev.rps[pi]
			row.key = old.key
			ix.rps = append(ix.rps, row)
			from := len(ix.wts)
			ix.wts = append(ix.wts, prev.wts[old.wtStart:old.wtStart+len(repo.Worktrees)]...)
			for i := from; i < len(ix.wts); i++ {
				ix.wts[i].repo = int32(ri)
			}
			from = len(ix.brs)
			ix.brs = append(ix.brs, prev.brs[old.brStart:old.brStart+len(repo.Branches)]...)
			for i := from; i < len(ix.brs); i++ {
				ix.brs[i].repo = int32(ri)
			}
			continue
		}
		name := repo.DisplayName() + "\x00" + repo.Nick
		row.key = key(name, repo.Path, repo.ID)
		ix.rps = append(ix.rps, row)
		for wi := range repo.Worktrees {
			w := &repo.Worktrees[wi]
			ticket := TicketOf(w.Branch)
			if ticket == "" {
				ticket = TicketOf(w.Name())
			}
			kind := "linked worktree"
			if w.Main {
				kind = "main checkout"
			}
			var flags []string
			for ok, word := range map[bool]string{w.Detached: "detached", w.Bare: "bare", w.Locked: "locked", w.Prunable: "prunable", w.Missing: "missing"} {
				if ok {
					flags = append(flags, word)
				}
			}
			upstream := ""
			for bi := range repo.Branches {
				if repo.Branches[bi].Name == w.Branch {
					upstream = repo.Branches[bi].Upstream
				}
			}
			ix.wts = append(ix.wts, wtRow{repo: int32(ri), wt: int32(wi), ticket: ticket,
				key: key(name, w.Name(), w.Path, w.Branch, w.Head, kind, upstream, strings.Join(flags, " "))})
		}
		for bi := range repo.Branches {
			b := &repo.Branches[bi]
			checkout := ""
			if b.WT >= 0 && int(b.WT) < len(repo.Worktrees) {
				checkout = repo.Worktrees[b.WT].Name()
			}
			ix.brs = append(ix.brs, brRow{repo: int32(ri), br: int32(bi), ticket: TicketOf(b.Name),
				key: key(name, b.Name, checkout, b.Upstream, branchWords(b, checkout != ""))})
		}
	}
	return ix
}

func sameSearchSource(a, b *Repo) bool {
	return a.ID == b.ID && a.Path == b.Path && a.Name == b.Name && a.Nick == b.Nick &&
		len(a.Worktrees) == len(b.Worktrees) && (len(a.Worktrees) == 0 || &a.Worktrees[0] == &b.Worktrees[0]) &&
		len(a.Branches) == len(b.Branches) && (len(a.Branches) == 0 || &a.Branches[0] == &b.Branches[0])
}

// Counts is how many repositories, worktrees and branches the index holds.
func (ix *Index) Counts() (repos, worktrees, branches int) {
	return len(ix.rps), len(ix.wts), len(ix.brs)
}

// Repo returns the repository at position i of Results.Repos.
func (ix *Index) Repo(i int32) *Repo { return &ix.repos[i] }

// Worktree returns the worktree at position i of Results.Worktrees and its repository.
func (ix *Index) Worktree(i int32) (*Repo, *Worktree) {
	row := ix.wts[i]
	repo := &ix.repos[row.repo]
	return repo, &repo.Worktrees[row.wt]
}

// Branch returns the branch at position i of Results.Branches and its repository.
func (ix *Index) Branch(i int32) (*Repo, *Branch) {
	row := ix.brs[i]
	repo := &ix.repos[row.repo]
	return repo, &repo.Branches[row.br]
}

// RepoOfWorktree and RepoOfBranch give the position, in the order the
// repositories were indexed, of the repository a result row belongs to.
func (ix *Index) RepoOfWorktree(i int32) int32 { return ix.wts[i].repo }

// RepoOfBranch is RepoOfWorktree for a branch row.
func (ix *Index) RepoOfBranch(i int32) int32 { return ix.brs[i].repo }

// RepoAt returns the repository at an indexed position.
func (ix *Index) RepoAt(pos int32) *Repo { return &ix.repos[pos] }

// BranchWorktree is the worktree that has the branch checked out, or nil.
func (ix *Index) BranchWorktree(i int32) *Worktree {
	repo, branch := ix.Branch(i)
	if branch.WT < 0 || int(branch.WT) >= len(repo.Worktrees) {
		return nil
	}
	return &repo.Worktrees[branch.WT]
}

// Search finds the rows of all three views that match every word of query, in
// one pass each, so the counts of the other views are known without switching.
// Words are matched anywhere in the repository name, the branch, the folder
// name and the path, ignoring case. An empty query keeps everything in the
// order it was read; otherwise an exact ticket number comes first, then the
// most recent work. out is overwritten and its storage reused.
func (ix *Index) Search(query string, f Filter, out *Results) {
	out.Worktrees, out.Branches, out.Repos, out.Unconfirmed = out.Worktrees[:0], out.Branches[:0], out.Repos[:0], 0

	var tokens [maxTokens]string
	n := 0
	for rest := query; n < maxTokens; {
		rest = strings.TrimLeft(rest, " \t")
		if rest == "" {
			break
		}
		end := strings.IndexAny(rest, " \t")
		if end < 0 {
			end = len(rest)
		}
		tokens[n] = strings.ToLower(rest[:end])
		n++
		rest = rest[end:]
	}
	words := tokens[:n]

	for i := range ix.rps {
		if f.RepoID != "" && ix.repos[i].ID != f.RepoID {
			continue
		}
		if matchAll(ix.rps[i].key, words) {
			out.Repos = append(out.Repos, int32(i))
		}
	}
	for i := range ix.wts {
		row := &ix.wts[i]
		repo := &ix.repos[row.repo]
		if f.RepoID != "" && repo.ID != f.RepoID {
			continue
		}
		if wt := &repo.Worktrees[row.wt]; !matchAllState(row.key, words, wt, wt.Status.Ahead, wt.Status.Behind, f.Now, ix.TTL) {
			continue
		}
		if !f.keepWorktree(repo, &repo.Worktrees[row.wt]) {
			continue
		}
		if f.CleanOnly {
			status := &repo.Worktrees[row.wt].Status
			if status.State(f.Now, ix.TTL) != StateFresh || status.Dirty() != 0 {
				continue
			}
		}
		if f.DirtyOnly {
			status := &repo.Worktrees[row.wt].Status
			if status.State(f.Now, ix.TTL) != StateFresh {
				out.Unconfirmed++
			}
			if status.At == 0 || status.Dirty() == 0 {
				continue
			}
		}
		out.Worktrees = append(out.Worktrees, int32(i))
	}
	for i := range ix.brs {
		row := &ix.brs[i]
		repo := &ix.repos[row.repo]
		if f.RepoID != "" && repo.ID != f.RepoID {
			continue
		}
		if b := &repo.Branches[row.br]; !matchAllState(row.key, words, ix.BranchWorktree(int32(i)), b.Ahead, b.Behind, f.Now, ix.TTL) {
			continue
		}
		branch := &repo.Branches[row.br]
		checked := branch.WT >= 0
		if (f.Checkout == CheckedOut && !checked) || (f.Checkout == NoWorktree && checked) {
			continue
		}
		if !f.keepBranch(branch) {
			continue
		}
		// A branch has changes when the worktree that has it does.
		if f.DirtyOnly || f.CleanOnly {
			if !checked || int(branch.WT) >= len(repo.Worktrees) {
				continue
			}
			status := &repo.Worktrees[branch.WT].Status
			if status.At == 0 || (f.DirtyOnly && status.Dirty() == 0) || (f.CleanOnly && status.Dirty() != 0) {
				continue
			}
		}
		out.Branches = append(out.Branches, int32(i))
	}

	if len(words) > 0 {
		ix.rank(out, words)
	}
}

// branchFiltered says that some filter looks at a branch's own properties.
func (f *Filter) branchFiltered() bool {
	return f.Upstream != UpstreamAny || f.Sync != SyncAny || f.Age != AgeAny
}

// keepBranch applies the filters that concern a branch alone.
func (f *Filter) keepBranch(b *Branch) bool {
	switch f.Upstream {
	case HasUpstream:
		if b.Upstream == "" {
			return false
		}
	case LocalOnly:
		if b.Upstream != "" {
			return false
		}
	case UpstreamGone:
		if !b.Gone {
			return false
		}
	}
	switch f.Sync {
	case Unpushed:
		if b.Ahead == 0 {
			return false
		}
	case Unpulled:
		if b.Behind == 0 {
			return false
		}
	case InSync:
		if b.Upstream == "" || b.Gone || b.Ahead != 0 || b.Behind != 0 {
			return false
		}
	}
	return f.keepAge(b.Commit)
}

func (f *Filter) keepAge(commit int64) bool {
	const day = 24 * 3600
	switch f.Age {
	case Within7Days:
		return commit != 0 && f.Now-commit <= 7*day
	case Within30Days:
		return commit != 0 && f.Now-commit <= 30*day
	case Older90Days:
		return commit != 0 && f.Now-commit > 90*day
	}
	return true
}

// keepWorktree applies the branch filters to a worktree through the branch it
// has checked out. A detached one has no branch, so only the age can judge it.
func (f *Filter) keepWorktree(repo *Repo, w *Worktree) bool {
	if !f.branchFiltered() {
		return true
	}
	for i := range repo.Branches {
		if repo.Branches[i].Name == w.Branch && w.Branch != "" {
			return f.keepBranch(&repo.Branches[i])
		}
	}
	return f.Upstream == UpstreamAny && f.Sync == SyncAny && f.keepAge(w.Commit)
}

// branchWords are the words a branch row can be found by beyond its names.
func branchWords(b *Branch, checkedOut bool) string {
	var words []string
	if checkedOut {
		words = append(words, "checked out")
	} else {
		words = append(words, "not checked out", "no worktree")
	}
	switch {
	case b.Gone:
		words = append(words, "upstream gone")
	case b.Upstream == "":
		words = append(words, "local only", "no upstream")
	}
	return strings.Join(words, " ")
}

// statusMatches says whether a word is one of the words a worktree's state can
// be found by: what the Status column says. It is worked out when a search
// needs it, not kept, since the state changes under the index, and it makes
// no text so that a search allocates nothing.
func statusMatches(word string, wt *Worktree, ahead, behind int32, now, ttl int64) bool {
	has := func(text string) bool { return strings.Contains(text, word) }
	state := wt.Status.State(now, ttl)
	switch {
	case wt.Missing:
		if has("missing") {
			return true
		}
	case state == StateFailed || state == StateTimedOut:
		if has("error") || has("failed") {
			return true
		}
	case state == StateUnknown:
		if has("unknown") || has("unread") {
			return true
		}
	case wt.Status.Conflicts > 0:
		if has("conflicts") || has("changed") || has("dirty") {
			return true
		}
	case wt.Status.Dirty() > 0:
		if has("changed") || has("dirty") || has("uncommitted") {
			return true
		}
	default:
		if has("clean") {
			return true
		}
	}
	return state == StateStale && has("stale") || behind > 0 && has("behind") || ahead > 0 && has("ahead")
}

// matchAllState is matchAll that also takes a word the worktree's state says.
func matchAllState(key string, words []string, wt *Worktree, ahead, behind int32, now, ttl int64) bool {
	for _, word := range words {
		if !strings.Contains(key, word) && (wt == nil || !statusMatches(word, wt, ahead, behind, now, ttl)) {
			return false
		}
	}
	return true
}

func matchAll(key string, words []string) bool {
	for _, word := range words {
		if !strings.Contains(key, word) {
			return false
		}
	}
	return true
}

// rank puts rows whose ticket number is one of the words first, then the most
// recent commit, and otherwise keeps the order the rows were read in.
func (ix *Index) rank(out *Results, words []string) {
	isTicket := func(ticket string) bool {
		if ticket == "" {
			return false
		}
		for _, word := range words {
			if word == ticket {
				return true
			}
		}
		return false
	}
	slices.SortStableFunc(out.Worktrees, func(a, b int32) int {
		ra, rb := &ix.wts[a], &ix.wts[b]
		if ta, tb := isTicket(ra.ticket), isTicket(rb.ticket); ta != tb {
			return boolFirst(ta)
		}
		ca := ix.repos[ra.repo].Worktrees[ra.wt].Commit
		cb := ix.repos[rb.repo].Worktrees[rb.wt].Commit
		return compareDescending(ca, cb)
	})
	slices.SortStableFunc(out.Branches, func(a, b int32) int {
		ra, rb := &ix.brs[a], &ix.brs[b]
		if ta, tb := isTicket(ra.ticket), isTicket(rb.ticket); ta != tb {
			return boolFirst(ta)
		}
		return compareDescending(ix.repos[ra.repo].Branches[ra.br].Commit, ix.repos[rb.repo].Branches[rb.br].Commit)
	})
}

// boolFirst orders the row whose flag is set before the other.
func boolFirst(aSet bool) int {
	if aSet {
		return -1
	}
	return 1
}

func compareDescending(a, b int64) int {
	switch {
	case a > b:
		return -1
	case a < b:
		return 1
	}
	return 0
}
