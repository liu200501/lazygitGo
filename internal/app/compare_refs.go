package app

import (
	"cmp"
	"context"
	"slices"
	"strings"
	"time"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

// compareWorkingTree stands for the files as they are now, uncommitted work
// included. No Git revision can be written so without a path after it, and no
// branch can have the name.
const compareWorkingTree = ":worktree"

const (
	recentCompareRefsKept = 8
	compareChoicesShown   = 200
	compareCommitsOffered = 20
)

// compareChoice is one entry of a ref input's list: the revision it puts in
// the field, and how it reads.
type compareChoice struct{ value, label string }

// compareRefSearch is the commits found for the words typed in a ref input,
// from the whole history rather than the part already loaded.
type compareRefSearch struct {
	query   string
	commits []repository.Commit
	token   uint64
	cancel  context.CancelFunc
}

// compareDefaultBase is the ref a first comparison starts from: the main branch
// when another one is checked out, else "" for the commit before the latest.
func (a *app) compareDefaultBase() string {
	if a.jjMode() {
		return ""
	}
	if index := mainBranchIndex(a.snapshot); index >= 0 {
		main := a.snapshot.Branches[index]
		if !main.Head && main.Name != a.snapshot.Branch && a.isMainBranchName(main.Name) {
			return a.preferShortRef("refs/heads/" + main.Name)
		}
		if a.isMainBranchName(main.Name) {
			return ""
		}
	}
	// A clone of one branch has the main one only on the remote.
	for _, remote := range a.snapshot.Remotes {
		if remote.DefaultBranch != "" && remote.DefaultBranch != a.snapshot.Branch &&
			slices.ContainsFunc(remote.Branches, func(b repository.RemoteBranch) bool { return b.Name == remote.DefaultBranch }) {
			return a.preferShortRef("refs/remotes/" + remote.Name + "/" + remote.DefaultBranch)
		}
	}
	return ""
}

func (a *app) isMainBranchName(name string) bool {
	return name == "main" || name == "master" || slices.ContainsFunc(a.snapshot.Remotes, func(remote repository.Remote) bool {
		return remote.DefaultBranch == name
	})
}

// rememberCompareRefs puts the refs of a finished comparison first among the
// recent ones. Hashes and the entries always listed are left out.
func (a *app) rememberCompareRefs(from, to string) {
	key := a.remoteWebRepositoryKey()
	if key == "" {
		return
	}
	old := a.settings.RecentCompareRefs[key]
	recent := make([]string, 0, recentCompareRefsKept+2)
	for _, ref := range append([]string{to, from}, old...) {
		if ref == "HEAD" || ref == "HEAD~1" || ref == compareWorkingTree || slices.Contains(recent, ref) ||
			shortCompareRevision(ref) != shortCompareRef(ref) {
			continue
		}
		recent = append(recent, ref)
	}
	recent = recent[:min(len(recent), recentCompareRefsKept)]
	if slices.Equal(recent, old) {
		return
	}
	if a.settings.RecentCompareRefs == nil {
		a.settings.RecentCompareRefs = map[string][]string{}
	}
	a.settings.RecentCompareRefs[key] = recent
	a.saveSettings()
}

// compareRefChoices lists familiar revisions on click, the recent ones first,
// and while the user types only the matching ones, the closest first. The list
// is bounded after matching, so no ref is out of reach.
func (a *app) compareRefChoices(typed string, filtering bool) []string {
	choices := make([]string, 0, 3+len(a.snapshot.Branches)+len(a.snapshot.Tags))
	seen := make(map[string]bool)
	add := func(ref string) {
		if ref = a.preferShortRef(ref); ref != "" && !seen[ref] {
			seen[ref] = true
			choices = append(choices, ref)
		}
	}
	known := a.refNameUses()
	for _, ref := range a.settings.RecentCompareRefs[a.remoteWebRepositoryKey()] {
		// A branch deleted since is no longer offered; an expression may be.
		if known[shortCompareRef(ref)] > 0 || strings.ContainsAny(ref, "~^@") {
			add(ref)
		}
	}
	add("HEAD")
	add("HEAD~1")
	add(compareWorkingTree)
	for _, branch := range a.snapshot.Branches {
		add("refs/heads/" + branch.Name)
	}
	for _, remote := range a.snapshot.Remotes {
		for _, branch := range remote.Branches {
			if name := cmp.Or(branch.RemoteName, remote.Name); name != "" && branch.Name != "" {
				add("refs/remotes/" + name + "/" + branch.Name)
			}
		}
	}
	for _, tag := range a.snapshot.Tags {
		add("refs/tags/" + tag.Name)
	}
	if needle := strings.ToLower(strings.TrimSpace(typed)); filtering && needle != "" {
		type match struct {
			ref  string
			rank int
		}
		matches := make([]match, 0, len(choices))
		for _, ref := range choices {
			rank := refMatchRank(ref, needle)
			if ref == compareWorkingTree {
				rank = min(rank, refMatchRank(tr("Working tree"), needle))
			}
			if rank < refNoMatch {
				matches = append(matches, match{ref, rank})
			}
		}
		slices.SortStableFunc(matches, func(a, b match) int { return cmp.Compare(a.rank, b.rank) })
		choices = choices[:0]
		for _, found := range matches {
			choices = append(choices, found.ref)
		}
	}
	return choices[:min(len(choices), compareChoicesShown)]
}

const refNoMatch = 5

// refMatchRank says how well a name matches lower-case text, 0 the best: the
// whole name, the name after a slash, its start, the start of a word in it, or
// anywhere.
func refMatchRank(name, needle string) int {
	name = strings.ToLower(name)
	at := strings.Index(name, needle)
	switch {
	case at < 0:
		return refNoMatch
	case name == needle:
		return 0
	case strings.HasSuffix(name, "/"+needle):
		return 1
	case at == 0:
		return 2
	}
	for _, edge := range []string{"/", "-", "_", ".", " ", ":"} {
		if strings.Contains(name, edge+needle) {
			return 3
		}
	}
	return 4
}

// compareCommitChoices is the commits whose title or hash holds the typed
// text: those loaded, then those a search of the history found.
func (a *app) compareCommitChoices(typed string) []repository.Commit {
	needle := strings.ToLower(strings.TrimSpace(typed))
	if len([]rune(needle)) < 2 {
		return nil
	}
	var found []repository.Commit
	seen := make(map[string]bool)
	add := func(commit repository.Commit) {
		if len(found) < compareCommitsOffered && !seen[commit.Hash] {
			seen[commit.Hash] = true
			found = append(found, commit)
		}
	}
	for _, commit := range a.snapshot.Commits {
		if len(needle) >= 4 && strings.HasPrefix(commit.Hash, needle) || strings.Contains(strings.ToLower(commit.Subject), needle) {
			add(commit)
		}
	}
	if a.compare.refSearch.query == strings.TrimSpace(typed) {
		for _, commit := range a.compare.refSearch.commits {
			add(commit)
		}
	}
	return found
}

// compareChoices is what a ref input lists: refs, then commits by title.
func (a *app) compareChoices(typed string, filtering bool) []compareChoice {
	refs := a.compareRefChoices(typed, filtering)
	choices := make([]compareChoice, 0, len(refs))
	for _, ref := range refs {
		label := ref
		if ref == compareWorkingTree {
			label = tr("Working tree, with uncommitted changes")
		}
		choices = append(choices, compareChoice{ref, label})
	}
	if filtering {
		for _, commit := range a.compareCommitChoices(typed) {
			choices = append(choices, compareChoice{commit.Hash, cmp.Or(commit.ShortHash, commit.Hash) + " · " + commitSubject(commit)})
		}
	}
	return choices
}

// compareBestChoice is what Enter takes for the typed text. An expression such
// as HEAD~2 is meant as written unless a ref matches it, not as part of a title.
func (a *app) compareBestChoice(typed string) (string, bool) {
	choices := a.compareChoices(typed, true)
	if len(choices) == 0 || strings.ContainsAny(typed, "~^@{:") && len(a.compareRefChoices(typed, true)) == 0 {
		return "", false
	}
	return choices[0].value, true
}

func (a *app) stopCompareRefSearch() {
	if a.compare.refSearch.cancel != nil {
		a.compare.refSearch.cancel()
	}
	a.compare.refSearch = compareRefSearch{token: a.compare.refSearch.token + 1}
}

// searchCompareRefs looks for the typed words in the titles of the whole
// history once the typing pauses. The next text replaces a search under way.
func (a *app) searchCompareRefs(typed string) {
	if typed == a.compare.refSearch.query {
		return
	}
	a.stopCompareRefSearch()
	search := &a.compare.refSearch
	search.query = typed
	if len([]rune(typed)) < 3 || a.session == nil {
		return
	}
	session, generation, token := a.session, a.generation, search.token
	ctx, cancel := context.WithCancel(a.repositoryWork.Context())
	search.cancel = cancel
	go func() {
		defer a.recoverBackground()
		defer cancel()
		select {
		case <-ctx.Done():
			return
		case <-time.After(250 * time.Millisecond):
		}
		commits, err := requireHistorySession(session).SearchCommits(ctx, repository.CommitFilter{Query: typed, Limit: compareCommitsOffered})
		if err != nil || len(commits) == 0 {
			// The refs and the loaded commits stay listed without it.
			return
		}
		a.updateChanged(func() bool {
			if generation != a.generation || token != a.compare.refSearch.token {
				return false
			}
			a.compare.refSearch.commits = commits
			return a.workspaceTab == sectionCompare
		})
	}()
}
