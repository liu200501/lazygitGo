package app

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

// The commit filter modal narrows the History list and a branch's commit
// list. Filtering runs in Git, so a match older than the snapshot's first
// page is still found, and a branch can be searched without checking it out.

// commitQuery is how one page narrows its commit list: the filter it applies,
// the draft the modal edits, its matches, and the read still in flight. The
// two commit pages own one each, so filtering History leaves the Graph whole
// and the other way round.
type commitQuery struct {
	applied repository.CommitFilter
	draft   repository.CommitFilter
	matches []repository.Commit
	loading bool
	// paging says the read in flight adds older commits, which the foot of the
	// list reports.
	paging bool
	err    string
	token  uint64
	limit  int
	more   bool
	// defaulted says the filter is still the one its page opened with: the
	// history of the branch checked out. The default follows a checkout
	// while this holds; a filter the user shapes or clears is theirs from
	// then on, and the page never takes it back.
	defaulted bool
	// all makes the Graph read the log of every branch itself, though nothing
	// is left out: that read carries the branches and tags on each commit,
	// which the snapshot's commits do not.
	all bool
	// pending says the page opened with no branch checked out (a rebase or a
	// detached HEAD) and so no default was made: the first branch to be checked
	// out becomes it, unless the user has shaped or cleared the filter by then.
	pending bool
	// stale says the list is to be read as its page is next shown.
	stale bool
	// headHash is the commit a detached HEAD sat on when the default last read:
	// checking out another commit moves the default without a branch changing.
	headHash string
	// cancel ends the read in flight, where it is this list's alone.
	cancel context.CancelFunc
	// base is how many newer commits of the history are no longer held above
	// matches[0]. A list read very far down keeps only a window of it.
	base int
	// shift is how many newer rows the read in flight puts above matches, for
	// the list to be scrolled by so that its rows stay where they are.
	shift int
}

// stop ends the read in flight, and Git with it.
func (q *commitQuery) stop() {
	if q.cancel != nil {
		q.cancel()
		q.cancel = nil
	}
}

// narrows reports whether the list shows the log's own read rather than the
// snapshot's commits: a filter leaves some commit out, or the Graph asks for
// every branch.
func (q *commitQuery) narrows() bool {
	return q.all || commitFilterNarrows(q.applied)
}

// reset drops the query and the read it had in flight, showing every commit
// again. The default is dropped with it: a list the user empties has said
// what it wants, and is not restored to the current branch behind its back.
func (q *commitQuery) reset() {
	q.applied = repository.CommitFilter{}
	q.draft = repository.CommitFilter{}
	q.matches, q.base = nil, 0
	q.loading = false
	q.err = ""
	q.token++
	q.limit = 0
	q.more = false
	q.defaulted = false
	q.all = false
	q.pending = false
	q.stale = false
	q.stop()
}

// commitQueryFor returns the list target narrows: History unless the target
// is the Graph. A branch's commit list is filtered by its own read, so it has
// no query of this kind.
func (a *app) commitQueryFor(target int) *commitQuery {
	if target == sectionCompare {
		return &a.compare.commitFilter
	}
	if target == sectionGraph {
		return &a.graphFilter
	}
	return &a.historyFilter
}

// visibleCommits is the commits the History or Graph list shows: the page's
// matches while a filter narrows it, the repository's history otherwise.
func (a *app) visibleCommits() []repository.Commit {
	if a.workspaceTab == sectionHistory {
		return a.historyFoldedCommits(a.historyBaseCommits())
	}
	if a.workspaceTab == sectionGraph && a.graphFilter.narrows() {
		return a.graphFilter.matches
	}
	return a.snapshot.Commits
}

// commitFilterNarrows reports whether a filter leaves out any commit.
func commitFilterNarrows(filter repository.CommitFilter) bool {
	return strings.TrimSpace(filter.Query) != "" ||
		strings.TrimSpace(filter.Author) != "" ||
		strings.TrimSpace(filter.Path) != "" ||
		strings.TrimSpace(filter.Branch) != "" ||
		!filter.Since.IsZero() || !filter.Until.IsZero() ||
		filter.IncludeInternalRefs || filter.NoMerges || commitFilterHasRevisions(filter)
}

// commitFilterHasRevisions says the filter names more than a branch: a base,
// a way of walking, the symmetric difference or a revision expression.
func commitFilterHasRevisions(filter repository.CommitFilter) bool {
	return strings.TrimSpace(filter.Base) != "" || filter.Walk != repository.WalkAll ||
		filter.Symmetric || strings.TrimSpace(filter.Raw) != ""
}

// normalizeCommitFilter trims the fields the user typed, so a field of spaces
// does not narrow the list.
func normalizeCommitFilter(filter repository.CommitFilter) repository.CommitFilter {
	branch := strings.TrimSpace(filter.Branch)
	return repository.CommitFilter{
		Query:               strings.TrimSpace(filter.Query),
		Author:              strings.TrimSpace(filter.Author),
		Path:                strings.TrimSpace(filter.Path),
		Branch:              branch,
		Since:               commitFilterMinute(filter.Since),
		Until:               commitFilterMinute(filter.Until),
		Limit:               filter.Limit,
		NoMerges:            filter.NoMerges,
		Base:                strings.Join(strings.Fields(filter.Base), " "),
		Walk:                filter.Walk,
		Symmetric:           filter.Symmetric && len(strings.Fields(filter.Base)) == 1 && strings.TrimSpace(filter.Raw) == "",
		Raw:                 strings.Join(strings.Fields(filter.Raw), " "),
		IncludeInternalRefs: filter.IncludeInternalRefs && branch == "",
	}
}

// commitFilterMinute takes a chosen time to its minute, which is as fine as
// the pickers go. Truncate also drops the monotonic reading, so two filters
// that name the same minute compare equal.
func commitFilterMinute(value time.Time) time.Time {
	if value.IsZero() {
		return time.Time{}
	}
	return value.Truncate(time.Minute)
}

// commitFiltersEqual reports whether two filters ask for the same commits,
// ignoring their page size.
func commitFiltersEqual(left, right repository.CommitFilter) bool {
	left, right = normalizeCommitFilter(left), normalizeCommitFilter(right)
	return left.Query == right.Query && left.Author == right.Author && left.Path == right.Path &&
		left.Branch == right.Branch && left.IncludeInternalRefs == right.IncludeInternalRefs &&
		left.Since.Equal(right.Since) && left.Until.Equal(right.Until) &&
		left.NoMerges == right.NoMerges && left.Base == right.Base &&
		left.Walk == right.Walk && left.Symmetric == right.Symmetric && left.Raw == right.Raw
}

// currentBranchName names the branch checked out as the filter names it: the
// ref Git would read. HEAD sitting detached, or a repository without a commit
// yet, has no such name, and the commit pages then keep the whole history.
func (a *app) currentBranchName() string {
	for _, branch := range a.snapshot.Branches {
		if branch.Head && !branch.DetachedHead {
			return branch.Name
		}
	}
	return ""
}

// followedRef is the ref the commit pages follow by default: the branch checked
// out, or HEAD itself while it is detached, so the list always starts where the
// checkout is. It is "" only before any commit exists.
func (a *app) followedRef() string {
	if a.jjMode() {
		return "@"
	}
	if name := a.currentBranchName(); name != "" {
		return name
	}
	for _, branch := range a.snapshot.Branches {
		if branch.Head && branch.DetachedHead {
			return "HEAD"
		}
	}
	return ""
}

// applyDefaultCommitFilters gives both commit pages the filter they open
// with: the history of the branch checked out, rather than the whole
// repository's. Each page keeps its own, so clearing History's still leaves
// the Graph on its branch and the other way round. It reads each list as it
// sets it, so the page shows its commits the first time it is drawn.
func (a *app) applyDefaultCommitFilters(snapshot repository.Snapshot) {
	if a.jjMode() {
		a.applyGraphDefaultScope()
		return
	}
	branch := ""
	for _, candidate := range snapshot.Branches {
		if candidate.Head {
			branch = candidate.Name
			if candidate.DetachedHead {
				branch = "HEAD"
			}
			break
		}
	}
	// A symbolic unborn branch can appear before it names a readable commit.
	// Keep the empty-repository view instead of starting a failing log search.
	if branch == "" || len(snapshot.Commits) == 0 {
		if branch == "" && len(snapshot.Commits) > 0 {
			// No branch to follow yet: the page waits for one.
			a.historyFilter.pending, a.graphFilter.pending = true, !a.settings.GraphAllBranches
			if a.settings.GraphAllBranches {
				a.openGraphAllBranches()
			}
		}
		return
	}
	a.openDefaultCommitFilters(branch)
}

// applyLateCommitFilters is applyDefaultCommitFilters for the details of a
// repository already on screen. A reader who has scrolled its commits by then
// keeps them, where they are, until the filtered ones are read.
func (a *app) applyLateCommitFilters(snapshot repository.Snapshot) {
	target, rows := a.workspaceTab, a.visibleCommits()
	reading := isCommitSection(target) && len(rows) > 0 && a.commitList.touched()
	a.applyDefaultCommitFilters(snapshot)
	query := a.commitQueryFor(target)
	if !reading || !query.loading || !query.narrows() {
		return
	}
	// The read that has just begun is not to scroll to the top.
	a.commitList.moves++
	query.matches = rows
	a.forgetGraphLayout()
	if len(rows) > query.limit {
		query.limit = len(rows)
		a.runCommitFilterMode(target, commitHashAt(rows, a.selectedCommit), false)
	}
}

// openGraphAllBranches opens the Graph on every branch: no filter, and the
// Graph's own read of the log. It is the Graph's default when the setting asks
// for it, and then no checkout moves it.
func (a *app) openGraphAllBranches() {
	query := a.commitQueryFor(sectionGraph)
	query.applied = repository.CommitFilter{}
	query.draft = query.applied
	query.defaulted, query.pending, query.all = false, false, true
	query.limit = repository.SnapshotCommitLimit
	query.matches = nil
	query.more = false
	query.headHash = a.snapshot.HeadHash
	a.runCommitFilterQueries("", true, sectionGraph)
}

// applyGraphDefaultScope puts the Graph back on the default the setting
// names, after the setting changes.
func (a *app) applyGraphDefaultScope() {
	if a.state != stateReady || len(a.snapshot.Commits) == 0 {
		return
	}
	if a.settings.GraphAllBranches {
		a.openGraphAllBranches()
		return
	}
	if branch := a.followedRef(); branch != "" {
		query := a.commitQueryFor(sectionGraph)
		query.all = false
		query.applied = repository.CommitFilter{Branch: branch}
		query.draft = query.applied
		query.defaulted = true
		query.limit = repository.SnapshotCommitLimit
		query.matches = nil
		query.more = false
		query.headHash = a.snapshot.HeadHash
		a.runCommitFilterQueries("", true, sectionGraph)
	}
}

func (a *app) openDefaultCommitFilters(branch string) {
	if a.jjMode() {
		a.applyGraphDefaultScope()
		return
	}
	targets := []int{sectionHistory, sectionGraph}
	if a.overviewCommitTarget.Hash != "" {
		targets = targets[1:]
	}
	if a.settings.GraphAllBranches {
		// The Graph opens on every branch; History still follows this one.
		targets = slices.DeleteFunc(targets, func(target int) bool { return target == sectionGraph })
		a.openGraphAllBranches()
	}

	for _, target := range targets {
		query := a.commitQueryFor(target)
		query.applied = repository.CommitFilter{Branch: branch}
		query.draft = query.applied
		query.defaulted = true
		query.limit = repository.SnapshotCommitLimit
		query.matches = nil
		query.more = false
	}
	for _, target := range targets {
		a.commitQueryFor(target).headHash = a.snapshot.HeadHash
	}
	a.runCommitFilterQueries("", true, targets...)
}

// keepCommitFilterDefault holds a commit page's filter on the branch checked
// out. The page opens on that branch's history, and a checkout moves the
// default with it; a filter the user shapes or clears is theirs and stops the
// default following. It runs while the page draws, so a checkout made by any
// action is picked up on the next frame rather than by each of them having to
// say so.
func (a *app) keepCommitFilterDefault(target int) {
	if a.jjMode() {
		return
	}
	query := a.commitQueryFor(target)
	if query.pending && a.followedRef() != "" && !commitFilterNarrows(query.applied) && !query.all {
		query.pending, query.defaulted = false, true
	}
	if !query.defaulted {
		return
	}
	branch := a.followedRef()
	if branch == "" || (query.applied.Branch == branch && (branch != "HEAD" || query.headHash == a.snapshot.HeadHash)) {
		return
	}
	// A default names a branch and nothing else. Any other field belongs to
	// a filter the user shaped, which a checkout leaves as the user left it.
	if query.applied.Query != "" || query.applied.Author != "" || query.applied.Path != "" ||
		!query.applied.Since.IsZero() || !query.applied.Until.IsZero() ||
		query.applied.NoMerges || commitFilterHasRevisions(query.applied) {
		query.defaulted = false
		return
	}
	selectedHash := commitHashAt(a.visibleCommits(), a.selectedCommit)
	if target == sectionHistory {
		a.clearHistoryFolds()
	}
	query.applied = repository.CommitFilter{Branch: branch}
	query.draft = query.applied
	query.headHash = a.snapshot.HeadHash
	query.limit = repository.SnapshotCommitLimit
	query.matches = nil
	query.more = false
	a.runCommitFilter(target, selectedHash)
}

// commitHashAt is the hash of the commit at index, "" when the index points
// nowhere.
func commitHashAt(commits []repository.Commit, index int) string {
	if index < 0 || index >= len(commits) {
		return ""
	}
	return commits[index].Hash
}

// filterTargetBranches reports whether the open filter belongs to the
// Branches page's commit list rather than to History.
func (a *app) filterTargetBranches() bool {
	return a.filterTarget == sectionBranches
}

// commitFilterDraft is the filter the open modal edits.
func (a *app) commitFilterDraft() *repository.CommitFilter {
	if a.filterTargetBranches() {
		return &a.branchFilterDraft
	}
	return &a.commitQueryFor(a.filterTarget).draft
}

// openCommitFilter shows the filter for target's commit list, starting from
// the filter it already applies. The author choices are read afresh, so a
// fetch that added authors does not leave them out.
func (a *app) openCommitFilter(target int) {
	a.savedFilters = savedFilterUI{}
	a.filterTarget = target
	a.filterOpen = true
	if target == sectionBranches {
		a.branchFilterDraft = a.branchFilter
	} else {
		query := a.commitQueryFor(target)
		query.draft = query.applied
	}
	a.loadCommitAuthors()
}

func (a *app) closeCommitFilter() {
	a.filterOpen = false
}

// applyCommitFilter closes the modal and narrows the list to the filter the
// user asked for. The commit on screen stays chosen when it is still in the
// result.
func (a *app) applyCommitFilter() {
	if a.filterTargetBranches() {
		a.branchFilter = normalizeCommitFilter(a.branchFilterDraft)
		a.branchFilterDraft = a.branchFilter
		a.filterOpen = false
		// The branch's commits are keyed by branch and filter, so clearing
		// the key makes the next frame read them with the new filter.
		a.branchCommitsBranch = ""
		a.selectedBranchCommit = -1
		return
	}
	if a.filterTarget == sectionCompare {
		a.applyCompareFilter()
		return
	}
	target := a.filterTarget
	query := a.commitQueryFor(target)
	selectedHash := commitHashAt(a.visibleCommits(), a.selectedCommit)
	normalized := normalizeCommitFilter(query.draft)
	changed := !commitFiltersEqual(query.applied, normalized)
	query.applied = normalized
	query.draft = query.applied
	// A filter the user shapes is theirs. It takes the default back only
	// when it is the default again: the branch checked out and nothing else,
	// which then keeps following the checkout as a default does.
	query.defaulted = normalized.Query == "" &&
		normalized.Author == "" && normalized.Path == "" && normalized.Since.IsZero() && normalized.Until.IsZero() &&
		!normalized.NoMerges && !commitFilterHasRevisions(normalized) &&
		!normalized.IncludeInternalRefs && (normalized.Branch == a.followedRef() || normalized.Branch == "HEAD")
	a.filterOpen = false
	query.pending = false
	query.all = target == sectionGraph && normalized.Branch == ""
	if !query.narrows() {
		a.dropCommitFilter(target, selectedHash)
		return
	}
	query.limit = repository.SnapshotCommitLimit
	query.more = false
	if changed {
		// The matches on screen belong to the old filter, so the list shows
		// the search it is running instead of them.
		query.matches = nil
		if target == sectionHistory {
			a.clearHistoryFolds()
		}
	}
	a.runCommitFilter(target, selectedHash)
}

// dropCommitFilter returns target's page to every commit, choosing the one
// that was on screen when it is still there.
func (a *app) dropCommitFilter(target int, selectedHash string) {
	query := a.commitQueryFor(target)
	if target == sectionHistory {
		a.clearHistoryFolds()
	}
	query.reset()
	a.selectedCommit = selectedCommitIndex(a.visibleCommits(), selectedHash)
	if a.workspaceTab == target {
		a.commitList.ScrollTo(0, s.Start)
	}
}

// clearCommitFilter drops every field of target's filter and shows the whole
// list again. target names the list, so the empty-state button of one page
// never clears the other page's filter.
func (a *app) clearCommitFilter(target int) {
	a.filterOpen = false
	if target == sectionBranches {
		a.branchFilter = repository.CommitFilter{}
		a.branchFilterDraft = repository.CommitFilter{}
		a.branchCommitsBranch = ""
		a.selectedBranchCommit = -1
		return
	}
	if target == sectionCompare {
		a.compare.commitFilter.draft = repository.CommitFilter{}
		a.applyCompareFilter()
		return
	}
	if target == sectionGraph {
		// The Graph cleared goes back to following the branch or HEAD checked
		// out; All branches is a choice made in the filter's branch field.
		a.filterTarget = sectionGraph
		a.graphFilter.draft = repository.CommitFilter{Branch: a.followedRef()}
		a.applyCommitFilter()
		return
	}
	if target == sectionHistory && a.blameReturn != nil && a.commitQueryFor(target).applied.OnlyCommit {
		// The commit was opened from a blame: clearing its filter goes back to
		// the page, commit, file and blame the jump left.
		a.goBackFromBlame()
		return
	}
	selectedHash := commitHashAt(a.visibleCommits(), a.selectedCommit)
	if target == sectionHistory {
		a.clearHistoryFolds()
	}
	a.commitQueryFor(target).reset()
	a.selectedCommit = selectedCommitIndex(a.visibleCommits(), selectedHash)
	if a.workspaceTab == target {
		a.commitList.ScrollTo(0, s.Start)
	}
}

// refreshCommitFilter reads the authors again and re-runs the filter that is
// applied, so commits added since it was set show up. The modal stays open.
func (a *app) refreshCommitFilter() {
	a.loadCommitAuthors()
	if a.filterTargetBranches() {
		a.branchCommitsBranch = ""
		return
	}
	query := a.commitQueryFor(a.filterTarget)
	if !query.narrows() {
		return
	}
	if query.limit < repository.SnapshotCommitLimit {
		query.limit = repository.SnapshotCommitLimit
	}
	a.runCommitFilter(a.filterTarget, commitHashAt(a.visibleCommits(), a.selectedCommit))
}

// runCommitFilter asks Git for target's filter's matches. A replacement query
// starts at its top; the requestMoreFilteredCommits variant says otherwise.
func (a *app) runCommitFilter(target int, selectedHash string) {
	a.runCommitFilterMode(target, selectedHash, true)
}

func (a *app) runCommitFilterMode(target int, selectedHash string, resetScroll bool) {
	a.runCommitFilterQueries(selectedHash, resetScroll, target)
}

// The two default pages can share one initial query. Each page owns its token
// and can change its filter or page size while that read is in flight.
func (a *app) runCommitFilterQueries(selectedHash string, resetScroll bool, targets ...int) {
	a.readCommitQueries(selectedHash, resetScroll, 0, targets...)
}

// readCommitQueries reads targets' commits. Above zero, held is how many of the
// one target's commits stay, the read starting at the last of them.
func (a *app) readCommitQueries(selectedHash string, resetScroll bool, held int, targets ...int) {
	if targets = a.commitTargetsNow(targets); a.session == nil || len(targets) == 0 {
		return
	}
	query := a.commitQueryFor(targets[0])
	filter := query.applied
	graphQuery := false
	for _, target := range targets {
		if target == sectionGraph {
			// Order the walk before Git limits the page. Both orders keep
			// parents below their children. jj supplies its own graph order.
			filter.Order = repository.CommitOrderDate
			if a.settings.GraphTopological || a.jjMode() {
				filter.Order = repository.CommitOrderTopological
			}
			graphQuery = true
			break
		}
	}
	if !graphQuery {
		filter.IncludeInternalRefs = false
	}
	if filter.Limit <= 0 {
		filter.Limit = query.limit
	}
	if filter.Limit <= 0 {
		filter.Limit = repository.SnapshotCommitLimit
	}
	limit := filter.Limit
	switch {
	case held > 0:
		filter.Skip, filter.Limit = query.base+held-1, limit-held+1
	case len(targets) == 1 && query.base > 0 && query.matches != nil:
		// A refresh reads the window held again, where it is.
		filter.Skip = query.base
	default:
		for _, target := range targets {
			a.commitQueryFor(target).base = 0
		}
	}
	baseRead := query.base
	session := a.session
	repositoryGeneration := a.generation
	moves := a.commitList.moves
	ctx, cancel := context.WithCancel(a.snapshot.ReadContext(a.repositoryWork.Context()))
	tokens := make([]uint64, len(targets))
	for i, target := range targets {
		query := a.commitQueryFor(target)
		query.token++
		tokens[i] = query.token
		query.loading, query.paging, query.stale = true, false, false
		query.err = ""
		// The read this one replaces is not wanted. A read two lists share is
		// left to finish for the other.
		query.stop()
		if len(targets) == 1 {
			query.cancel = cancel
		}
	}
	publish := func(commits []repository.Commit, err error, statsOnly, provisional bool) {
		a.updateChanged(func() bool {
			if repositoryGeneration != a.generation {
				return false
			}
			changed := false
			for i, target := range targets {
				query := a.commitQueryFor(target)
				if query.token != tokens[i] {
					continue
				}
				changed = true
				page := commits
				// The window may have slid since this read began.
				kept := held
				if held > 0 {
					kept = held - (query.base - baseRead)
				}
				if held > 0 && err == nil {
					// The page starts at the last commit held. Another one there
					// means the history has moved: read it all again. What is
					// listed stays until then, under the reader.
					if kept <= 0 || len(query.matches) < kept || len(page) == 0 || page[0].Hash != query.matches[kept-1].Hash {
						a.readCommitQueries(selectedHash, resetScroll, 0, target)
						continue
					}
					page = append(query.matches[:kept], page[1:]...)
				}
				if statsOnly {
					query.matches = page
					query.loading = false
					continue
				}
				a.publishCommitFilter(target, selectedHash, limit-(query.base-baseRead), resetScroll && a.commitList.moves == moves, page, err)
				if held > 0 && err == nil {
					a.slideCommitWindow(target)
				}
				if query.shift > 0 && err == nil && a.workspaceTab == target {
					first, _ := a.commitList.Visible()
					a.commitList.ScrollTo(first+query.shift, s.Start)
				}
				query.shift = 0
				// Direct authors can arrive before co-authors. A second page
				// must not cancel the merge or reuse the provisional order.
				if provisional {
					query.loading = true
				}
				// Growing a long list leaves the shorter one behind, tens of
				// megabytes of it.
				if held > commitPageLimit/2 {
					releaseMemory()
				}
			}
			return changed
		})
	}
	go func() {
		defer a.recoverBackground()
		defer func() {
			// What a stopped read had gathered goes back to the system.
			if ctx.Err() != nil {
				releaseMemory()
			}
			cancel()
		}()
		if progressive, ok := session.(repository.ProgressiveCommitSession); ok {
			// The last page shown early. The finished list only brings the line
			// counts in when it is the same commits; otherwise (the co-authored
			// commits came in, or the hash's commit was joined by the rest) it
			// is shown in full.
			var shown []repository.Commit
			provisional := filter.Author != "" || repository.IsCommitHashPrefix(filter.Query)
			commits, err := progressive.SearchCommitsProgressively(ctx, filter, func(page []repository.Commit) {
				shown = page
				publish(page, nil, false, provisional)
			})
			if shown == nil || err == nil || provisional {
				publish(commits, err, err == nil && shown != nil && sameCommitHashes(shown, commits), false)
			}
			return
		}
		commits, err := requireCommitSearchSession(session).SearchCommits(ctx, filter)
		publish(commits, err, false, false)
	}()
}

func (a *app) publishCommitFilter(target int, selectedHash string, limit int, resetScroll bool, commits []repository.Commit, err error) {
	query := a.commitQueryFor(target)
	query.loading = false
	if err != nil {
		if !a.dropResumeFilter(target) {
			query.err = safeError(err)
		}
		return
	}
	delete(a.resume.filterTokens, target)
	currentSelection := commitHashAt(a.visibleCommits(), a.selectedCommit)
	changeID := commitChangeIDAt(a.visibleCommits(), a.selectedCommit)
	if query.applied.OnlyCommit {
		changeID = ""
	}
	query.matches = commits
	query.more = len(commits) >= limit
	if target == sectionGraph {
		// A co-author result or a refresh can replace the middle of the
		// list while keeping its length and both ends unchanged.
		a.forgetGraphLayout()
		if a.graphReordered {
			a.graphReordered = false
			a.graphFocused = graphFocus{}
		}
	}
	if a.workspaceTab != target {
		return
	}
	// History may have folded days, so its rows are not the raw matches.
	page := commits
	if target == sectionHistory {
		page = a.visibleCommits()
	}
	if a.resume.commitToken != 0 && a.resume.commitToken == query.token && a.resume.Section == workspaceSectionIDs[target] {
		a.resume.commitToken = 0
		if a.resumeCommit(target, commits, &a.commitList) {
			return
		}
	}
	if a.revealChosenCommit {
		// Coming back from a jump, the commit chosen is scrolled into view
		// whichever way the choice below goes.
		defer func() {
			a.revealChosenCommit = false
			hash := commitHashAt(page, a.selectedCommit)
			if hash == "" {
				return
			}
			// The list takes in the rows it has just been given at its next
			// layout, so a scroll to one of them is asked again once it has.
			moves := a.commitList.moves
			reveal := func() {
				if a.workspaceTab == target && a.commitList.moves == moves {
					if index := selectedCommitIndex(a.visibleCommits(), hash); commitHashAt(a.visibleCommits(), index) == hash && a.selectedCommit == index {
						a.commitList.ScrollTo(index, s.Center)
					}
				}
			}
			reveal()
			for _, delay := range []time.Duration{120 * time.Millisecond, 500 * time.Millisecond} {
				safeAfterFunc(delay, func() {
					defer a.recoverBackground()
					a.update(reveal)
				})
			}
		}()
	}
	// A newer choice wins while the previous query was running.
	if selectedHash != "" && currentSelection != "" && currentSelection != selectedHash {
		a.commitList.Choose(selectedRevisionIndex(page, currentSelection, changeID, a.selectedCommit))
		return
	}
	a.commitList.Choose(a.commitRowAfter(page, selectedHash, selectedRevisionIndex(page, selectedHash, changeID, -1)))
	if resetScroll {
		a.commitList.ScrollTo(0, s.Start)
	}
}

// commitPageLimit bounds a further page of a long history.
const commitPageLimit = 50000

// requestMoreFilteredCommits pages target's filtered history in. The page is
// read after the commits held, so that they are not all read, and held, twice.
// Ordinary message searches can use Git's skip too. Keep the whole search
// for jj, a possible pinned hash or messages merged from two author logs.
func (a *app) requestMoreFilteredCommits(target int) {
	query := a.commitQueryFor(target)
	if a.session == nil || query.loading || !query.more {
		return
	}
	held := len(query.matches)
	filter := query.applied
	if a.jjMode() || filter.Limit > 0 || repository.IsCommitHashPrefix(filter.Query) ||
		(filter.Query != "" && filter.Author != "") {
		held = 0
	}
	// Growing by a fixed 50 would walk the history again and again as the user
	// scrolls, so pages double until they reach their bound.
	more := max(repository.SnapshotCommitLimit, query.limit)
	if held > 0 {
		more = min(more, commitPageLimit)
		query.limit = held
	}
	query.limit += more
	a.readCommitQueries(commitHashAt(a.visibleCommits(), a.selectedCommit), false, held, target)
	query.paging = query.loading
}

// loadCommitAuthors reads the author and co-author identities for the
// filter's choices, scoped to its history where the repository supports that.
// A read still in flight is replaced by the newer one.
func (a *app) loadCommitAuthors() {
	if a.session == nil {
		return
	}
	session := a.session
	repositoryGeneration := a.generation
	ctx := a.snapshot.ReadContext(a.repositoryWork.Context())
	readAuthors := requireHistorySession(session).Authors
	if a.filterOpen && !a.filterTargetBranches() {
		// Keep suggestions in the same history the filter reads. Authors from
		// other branches cannot match this branch even when copied exactly.
		scoped, ok := session.(interface {
			AuthorsForScope(context.Context, repository.CommitFilter) ([]string, error)
		})
		if ok {
			draft := a.commitQueryFor(a.filterTarget).draft
			if a.filterTarget == sectionCompare {
				draft = repository.CommitFilter{}
				draft.Base, draft.Branch = a.compareSideRange()
			}
			readAuthors = func(ctx context.Context) ([]string, error) {
				return scoped.AuthorsForScope(ctx, draft)
			}
		}
	}
	a.authorsToken++
	token := a.authorsToken
	a.authorsLoading = true
	a.authorsError = ""
	go func() {
		defer a.recoverBackground()
		authors, err := readAuthors(ctx)
		a.update(func() {
			if repositoryGeneration != a.generation || token != a.authorsToken {
				return
			}
			a.authorsLoading = false
			if err != nil {
				a.authorsError = safeError(err)
				return
			}
			a.authors = authors
		})
	}()
}

// filterAuthorChoices are the authors the popup offers: all of them when it
// first opens, those containing what was typed while filtering.
func (a *app) filterAuthorChoices(typed string, filtering bool) []string {
	authors := a.authors
	if filtering {
		needle := strings.ToLower(strings.TrimSpace(typed))
		if needle != "" {
			matched := make([]string, 0, len(authors))
			for _, author := range authors {
				if strings.Contains(strings.ToLower(author), needle) {
					matched = append(matched, author)
				}
			}
			authors = matched
		}
	}
	if len(authors) > 200 {
		authors = authors[:200]
	}
	return authors
}

// filterPopupList wraps the options of a filter popup in a vertical scroll,
// so a long author or branch list scrolls instead of running off the window.
// The popup panel keeps room for about a dozen options, and moving the
// highlight with the arrows scrolls the option into view.
func filterPopupList(theme *ui.Theme, build func()) {
	ui.ScrollView().Style(s.MaxHeight(theme.Space(70))).Children(build)
}

// commitFilterModal is the filter dialog, over the page it filters.
func (a *app) commitFilterModal() {
	modalOverlay(func() bool { return a.filterOpen }, func() {
		target := a.filterTarget
		draft := a.commitFilterDraft()
		title := "Filter commits"
		subtitle := "Narrow the History list by message, hash, author, path and branch."
		switch target {
		case sectionBranches:
			subtitle = "Narrow this branch's commits by message, hash, author and path."
		case sectionCompare:
			subtitle = "Narrow these commits by message, hash, author and path."
		case sectionGraph:
			subtitle = "Narrow the graph by message, hash, author, path and branch."
		}
		back := modalBackdrop()
		modalEnter(back)
		a.registerTerminalModalShortcuts(back)
		back.OverlayShortcut(0, ui.KeyEscape, handler(a.closeCommitFilter))
		back.Children(func() {
			panel := ui.Column().Role(ui.RoleDialog).Label(tr(title)).Style(s.Width(620), s.MaxWidth(s.Percent(92)),
				s.MaxHeight(s.Percent(94)), s.Padding(22), s.Gap(16), s.Background(s.Palette.Background),
				s.BorderWidth(1), s.BorderColor(s.Palette.Border), themed(func(t *ui.Theme) s.Attr { return s.Radius(chromeRadius(t.Radius + 4)) }))
			panel.OnPressOutside(handler(a.closeCommitFilter))
			panel.Children(func() {
				ui.Row().Style(s.Align(s.Center), s.Gap(10)).Children(func() {
					ui.Box().Style(s.Width(34), s.Height(34), cornerRadius(9), s.Align(s.Center), s.Justify(s.Center),
						s.Background(s.Palette.Accent.Alpha(0.14))).Children(func() {
						ui.Icon(filterIcon).Style(s.FontSize(18), s.TextColor(s.Palette.Accent))
					})
					ui.Column().Style(s.Gap(2), s.Grow(1)).Children(func() {
						ui.Text(tr(title)).Style(s.FontSize(19), s.FontWeight(s.Bold))
						ui.Text(tr(subtitle)).Style(s.TextColor(s.Palette.TextMuted), smallText(1))
					})
					iconButton("Close filter", "Escape", closeIcon, nil, a.closeCommitFilter)
				})
				ui.Divider()
				ui.Show(live(func() bool { return a.savedFilters.open }), a.savedFilterPanel, func() {
					// The fields scroll when the window is shorter than they are;
					// the title above and the buttons below stay in view.
					ui.ScrollView().Style(s.Shrink(1), s.MinHeight(0)).Children(func() {
						a.commitFilterBody(draft)
					})
					ui.Divider()
					a.commitFilterFooter()
				})
			})
		})
	})
}

// commitFilterBody is the fields the filter is made of.
func (a *app) commitFilterBody(draft *repository.CommitFilter) {
	heading := s.Of(s.FontWeight(s.Bold), smallText(1))
	titled := func(icon *ui.SVG, title string) {
		ui.Row().Style(s.Align(s.Center), s.Gap(6)).Children(func() {
			ui.Icon(icon).Style(s.FontSize(13), s.TextColor(s.Palette.TextMuted))
			ui.Text(tr(title)).Style(heading)
		})
	}
	field := s.Of(s.Grow(1), s.Padding(7, 10), s.Background(s.Palette.Surface), s.BorderWidth(1),
		s.BorderColor(s.Palette.Border), themed(func(t *ui.Theme) s.Attr { return s.Radius(t.Radius) }))
	popup := s.Of(s.Padding(4), s.Background(s.Palette.Surface), s.BorderWidth(1), s.BorderColor(s.Palette.Border),
		themed(func(t *ui.Theme) s.Attr { return s.Radius(t.Radius) }))
	option := func(combo *ui.ComboboxParts, value string) ui.Element {
		return combo.Item(value).Style(s.Padding(7, 10), s.Checked(s.Background(s.Palette.SurfaceHover)))
	}
	window := ui.Current()
	ui.Column().Style(s.Width(s.Fill), s.Gap(16)).Children(func() {
		ui.Column().Style(s.Width(s.Fill), s.Gap(6)).Children(func() {
			ui.Text(tr("Message or hash")).Style(heading)
			input := searchField(bind(&draft.Query)).Placeholder(tr("Search messages or commit hashes"))
			input.OnSubmit(handler(a.applyCommitFilter))
			recordedField(input.Element).Label(tr("Search messages or commit hashes")).AutoFocus()
		})
		ui.Column().Style(s.Width(s.Fill), s.Gap(6)).Children(func() {
			titled(personIcon, "Author or co-author")
			combo := ui.ComboboxBase(bind(&draft.Author))
			combo.Input.Placeholder(tr("Any author"))
			recordedInput(sunken(combo.Input.Element)).Label(tr("Filter by author")).Style(field)
			combo.Popup(func(panel ui.Element) {
				panel.Style(popup)
				filterPopupList(ui.Untrack(window.Theme), func() {
					ui.DynamicOn(live(func() string {
						return strings.Join(a.filterAuthorChoices(combo.Filter(), combo.Filtering()), "\x00")
					}), func(authors string) {
						if authors == "" {
							return
						}
						for _, author := range strings.Split(authors, "\x00") {
							option(combo, author).Children(func() {
								ui.Text(author).Style(s.SingleLine(true)).Tooltip(author)
							})
						}
					})
					// The authors are read as the dialog opens; the selector says so
					// itself, so the dialog never gains a line.
					combo.Empty(func() {
						type status struct {
							err     string
							loading bool
						}
						ui.DynamicOn(live(func() status { return status{a.authorsError, a.authorsLoading} }), func(now status) {
							ui.Row().Style(s.Padding(7, 10), s.Gap(8), s.Align(s.Center)).Children(func() {
								muted := s.TextColor(s.Palette.TextMuted)
								switch {
								case now.loading:
									ui.Spinner().Label(tr("Loading…"))
									ui.Text(tr("Loading…")).Style(muted)
								case now.err != "":
									ui.Text(trf("Authors could not be read: %s", now.err)).Style(s.TextColor(s.Palette.Danger))
								default:
									ui.Text(tr("No authors match")).Style(muted)
								}
							})
						})
					})
				})
			})
		})
		ui.Column().Style(s.Width(s.Fill), s.Gap(6)).Children(func() {
			titled(fileIcon, "Path")
			input := searchField(bind(&draft.Path)).Placeholder(tr("File or folder, for example src/app or *.go"))
			input.OnSubmit(handler(a.applyCommitFilter))
			recordedField(input.Element).Label(tr("Filter by path"))
		})
		a.commitFilterTimeRange(draft)
		// The branch and the base the filter reads, and the merges left out
		// of them: the advanced part comes last, inside its own surface.
		a.commitFilterOwnCommits(draft, field, popup, option)
		a.commitFilterStatus(draft)
	})
}

// commitFilterTimeLayout is how a chosen minute is written in the summary.
const commitFilterTimeLayout = "2006-01-02 15:04"

// commitFilterTimeRange is the filter's time window: a start and an end, one
// line each, with a date and a time of day to the minute. Either can stay open.
func (a *app) commitFilterTimeRange(draft *repository.CommitFilter) {
	ui.Column().Style(s.Width(s.Fill), s.Gap(8)).Children(func() {
		ui.Row().Style(s.Align(s.Center), s.Gap(6)).Children(func() {
			ui.Icon(historyIcon).Style(s.FontSize(13), s.TextColor(s.Palette.TextMuted))
			ui.Text(tr("Time range")).Style(s.FontWeight(s.Bold), smallText(1))
		})
		commitFilterTimeBound(tr("From"), &draft.Since)
		commitFilterTimeBound(tr("To"), &draft.Until)
	})
}

// commitFilterTimeBound edits one end of the window on a single line. An open
// end is a field that reads "Any time" and opens at the current minute when
// clicked; a set end shows its date and time pickers and a button that opens
// it again.
func commitFilterTimeBound(caption string, value *time.Time) {
	ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).Children(func() {
		ui.Text(caption).Style(s.TextColor(s.Palette.TextMuted), smallText(1), s.Width(44))
		ui.DynamicOn(live(func() bool { return value.IsZero() }), func(open bool) {
			if open {
				field := navButtonBase().Label(trf("Set %s time", caption)).Tooltip(tr("Choose a date and time")).
					OnClick(handler(func() { *value = commitFilterMinute(time.Now()) }))
				field.Style(s.Grow(1), s.Padding(7, 10), s.Gap(8), s.Background(s.Palette.Surface), s.BorderWidth(1),
					s.BorderColor(s.Palette.Border), themed(func(t *ui.Theme) s.Attr { return s.Radius(t.Radius) }))
				field.Children(func() {
					ui.Icon(historyIcon).Style(s.FontSize(13), s.TextColor(s.Palette.TextMuted))
					ui.Text(tr("Any time")).Style(s.TextColor(s.Palette.TextMuted), s.Grow(1))
				})
				return
			}
			chosen := bind(value)
			recordedInput(ui.DateInput(chosen)).Label(trf("%s date", caption)).Style(s.Grow(3))
			recordedInput(ui.TimeInput(chosen)).Label(trf("%s time", caption)).Style(s.Grow(2))
			iconButton(trf("Clear %s time", caption), "Leave this end open", closeIcon, nil, func() { *value = time.Time{} })
		})
	})
}

// commitFilterTimeSummary writes the window for the chip beside the list's
// title: "from → to", or one end alone.
func commitFilterTimeSummary(filter repository.CommitFilter) string {
	switch {
	case !filter.Since.IsZero() && !filter.Until.IsZero():
		return filter.Since.Format(commitFilterTimeLayout) + " → " + filter.Until.Format(commitFilterTimeLayout)
	case !filter.Since.IsZero():
		return trf("Since %s", filter.Since.Format(commitFilterTimeLayout))
	case !filter.Until.IsZero():
		return trf("Until %s", filter.Until.Format(commitFilterTimeLayout))
	}
	return ""
}

// branchFilterLabel names the branch the filter reads, or every branch.
func branchFilterLabel(branches []repository.Branch, name string) string {
	if name == "" {
		return tr("All branches")
	}
	for _, branch := range branches {
		if branch.Name == name {
			return branchDisplay(branch)
		}
	}
	return name
}

// commitFilterStatus says what the filter is doing: reading authors or
// commits, why it failed, or how many commits match once the fields equal the
// filter that is applied.
func (a *app) commitFilterStatus(draft *repository.CommitFilter) {
	// Only what needs saying is said: that something is being read, or why it
	// failed. How many commits match is already in the list.
	type status struct {
		text   string
		failed bool
	}
	ui.DynamicOn(live(func() status {
		query := a.commitQueryFor(a.filterTarget)
		switch {
		case a.filterTargetBranches():
		case query.loading:
			return status{tr("Searching commits…"), false}
		case query.err != "":
			return status{query.err, true}
		}
		return status{}
	}), func(now status) {
		if now.text == "" {
			return
		}
		color := s.Palette.TextMuted
		if now.failed {
			color = s.Palette.Danger
		}
		ui.Text(now.text).Style(s.TextColor(color), smallText(1))
	})
}

// commitFilterFooter is the modal's actions: clear, refresh, and search.
func (a *app) commitFilterFooter() {
	searching := func() bool {
		if a.filterTargetBranches() {
			return a.branchCommitsLoading
		}
		return a.commitQueryFor(a.filterTarget).loading
	}
	ui.Row().Style(s.Align(s.Center), s.Gap(8), s.Wrap(true)).Children(func() {
		saved := navButton("").Label(tr("Saved filters")).Tooltip(tr("Apply or keep filters you use often"))
		saved.Style(s.Gap(6), s.Align(s.Center))
		saved.Children(func() {
			ui.Icon(pinIcon).Style(s.FontSize(14))
			ui.Text(tr("Saved filters")).Style(s.SingleLine(true))
		})
		saved.OnClick(handler(a.showSavedFilters))
		if a.filterTarget == sectionHistory && a.historyChangesAvailable() {
			navButton(tr(historyChangesLabel)).OnClick(handler(func() { a.openHistoryChanges(nil) }))
		}
		// These two stay together at the right, also on a line of their own.
		ui.Row().Style(s.Grow(1), s.Justify(s.End), s.Align(s.Center), s.Gap(8)).Children(func() {
			navButton(tr("Clear all")).Label(tr("Clear filters")).Tooltip(tr("Show every commit again")).
				OnClick(handler(func() { a.clearCommitFilter(a.filterTarget) }))
			apply := navPrimaryButton("").Label(tr("Search commits")).Tooltip(tr("Apply the filter")).
				Disabled(liveBool(searching))
			apply.Style(s.Gap(6), s.Align(s.Center))
			apply.Children(func() {
				ui.Icon(searchIcon).Style(s.FontSize(14))
				ui.Text(tr("Apply")).Style(s.SingleLine(true))
			})
			apply.OnClick(handler(a.applyCommitFilter))
		})
	})
}

// branchFilterActive reports whether the Branches page's commit list is
// narrowed.
func (a *app) branchFilterActive() bool {
	return commitFilterNarrows(a.branchFilter)
}

// commitFilterSummary says what a filter narrows to, in the user's words,
// for the chip beside the list's title.
func commitFilterSummary(filter repository.CommitFilter) string {
	return strings.Join(commitFilterParts(filter), " · ")
}

// commitFilterParts names each thing a filter asks for, one text for each, for
// the badges under the list's title. None is cut short.
func commitFilterParts(filter repository.CommitFilter) []string {
	var parts []string
	if filter.Query != "" {
		parts = append(parts, fmt.Sprintf("%q", filter.Query))
	}
	if filter.Author != "" {
		parts = append(parts, filter.Author)
	}
	if filter.Path != "" {
		parts = append(parts, filter.Path)
	}
	if filter.Branch != "" {
		parts = append(parts, filter.Branch)
	}
	if filter.IncludeInternalRefs {
		parts = append(parts, tr("Internal recovery refs"))
	}
	if filter.Raw != "" {
		parts = append(parts, filter.Raw)
	} else {
		for _, base := range strings.Fields(filter.Base) {
			if filter.Symmetric {
				parts = append(parts, "..."+base)
			} else {
				parts = append(parts, "^"+base)
			}
		}
	}
	switch filter.Walk {
	case repository.WalkFirstParent:
		parts = append(parts, tr("First parent only"))
	case repository.WalkAncestryPath:
		parts = append(parts, tr("Ancestry path"))
	case repository.WalkMerges:
		parts = append(parts, tr("Merges only"))
	}
	if filter.NoMerges {
		parts = append(parts, tr("No merges"))
	}
	if window := commitFilterTimeSummary(filter); window != "" {
		parts = append(parts, window)
	}
	return parts
}

// filterBranchChoiceLabel shows a detached HEAD choice as Git does, with the
// commit it sits on; every other choice is its own name.
func (a *app) filterBranchChoiceLabel(name string) string {
	if name == "HEAD" {
		for _, branch := range a.snapshot.Branches {
			if branch.DetachedHead {
				return branchDisplay(branch)
			}
		}
	}
	return name
}

// filterBranchChoices are the branches the commit filter's branch field offers
// as the user types: local ones first, then remote ones, at most 200.
func (a *app) filterBranchChoices(typed string, filtering bool) []string {
	needle := ""
	if filtering {
		needle = strings.ToLower(strings.TrimSpace(typed))
	}
	const limit = 200
	var names []string
	add := func(name string) bool {
		if needle == "" || strings.Contains(strings.ToLower(name), needle) {
			names = append(names, name)
		}
		return len(names) < limit
	}
	for _, branch := range a.snapshot.Branches {
		name := branch.Name
		if branch.DetachedHead {
			// A detached HEAD has no branch name, only a hash: offer it as HEAD.
			name = "HEAD"
		}
		if !add(name) {
			return names
		}
	}
	for _, remote := range a.snapshot.Remotes {
		for _, branch := range remote.Branches {
			if branch.Name == "HEAD" {
				continue
			}
			name := remote.Name + "/" + branch.Name
			if slices.Contains(names, name) {
				name = "refs/remotes/" + name
			}
			if !add(name) {
				return names
			}
		}
	}
	return names
}

// openBranchInGraph shows the Graph page narrowed to one branch, local or
// remote (origin/main), as if it had been chosen in the filter.
func (a *app) openBranchInGraph(ref string) {
	if ref == "" {
		return
	}
	a.setWorkspaceTab(sectionGraph)
	a.filterTarget = sectionGraph
	a.graphFilter.draft = repository.CommitFilter{Branch: ref}
	a.applyCommitFilter()
}

// sameCommitHashes tells whether two pages list the same commits in the same order.
func sameCommitHashes(a, b []repository.Commit) bool {
	return slices.EqualFunc(a, b, func(x, y repository.Commit) bool { return x.Hash == y.Hash })
}
