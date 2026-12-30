package app

import (
	"runtime/debug"
	"slices"
	"time"

	s "github.com/egoist/mygo/style"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

// commitListKept is how many commits a commit page holds on to once it is left.
// A list scrolled to its end holds every commit of the history, tens of
// megabytes of them, for a page no longer on screen.
const commitListKept = 1000

// releaseMemory hands freed memory back to the system after a list is cut. It
// waits for the page that showed the list to be taken down.
var releaseMemory = func() {
	safeAfterFunc(time.Second, debug.FreeOSMemory)
}

// leaveCommitList is called as target's page is left for the section tab.
// Between History and Graph nothing is let go: each is still there to come back
// to. Leaving both ends what they were reading past commitListKept and cuts
// their lists to that, since what is left is not wanted any more. Coming back
// shows the newest commits, and scrolling to their end reads further again.
func (a *app) leaveCommitList(target, tab int) {
	if isCommitSection(tab) {
		return
	}
	clear(a.commitPlaces)
	if !a.cutCommitLists(commitListKept) {
		return
	}
	a.forgetCutCommits(target)
	if target == sectionHistory {
		// The fold cache keeps the History list it was built from, including
		// the old slice after a cut; drop it with the page.
		a.historyFoldCache = historyFoldCache{}
	}
	// From the top: the end of what is kept would read further at once.
	a.commitList.ScrollTo(0, s.Start)
	releaseMemory()
}

// hideCommitLists is called as the app's tab is hidden. Lists paged very deep
// are cut; a reader above the cut comes back to the same rows.
func (a *app) hideCommitLists() {
	first, _ := a.commitList.Visible()
	if !a.cutCommitLists(commitListKept) {
		return
	}
	target := sectionHistory
	if a.workspaceTab == sectionGraph {
		target = sectionGraph
	}
	a.forgetCutCommits(target)
	// Rows near the cut would read further as soon as the tab is shown.
	if first >= commitListKept-repository.SnapshotCommitLimit {
		a.commitList.ScrollTo(0, s.Start)
	}
	releaseMemory()
}

// cutCommitLists cuts History's and Graph's lists to their newest kept commits
// and ends the reads going past them. It reports whether anything was let go.
func (a *app) cutCommitLists(kept int) bool {
	cut := false
	for _, section := range []int{sectionHistory, sectionGraph} {
		query := a.commitQueryFor(section)
		shortened := false
		// A first read, with nothing yet to show, is left to finish.
		if query.loading && query.limit > kept && len(query.matches) > 0 {
			query.stop()
			query.token++
			query.loading = false
			query.limit = len(query.matches)
			query.more = true
			shortened = true
		}
		if query.base > 0 {
			// The newest commits were let go from the window: read them again.
			a.restartCommitList(section, kept)
			shortened = true
		} else if len(query.matches) > kept {
			// A copy, so that the longer array can be collected.
			query.matches = slices.Clone(query.matches[:kept])
			query.limit = kept
			query.more = true
			shortened = true
		}
		cut = cut || shortened
	}
	// History and the Graph share the repository's own list.
	if len(a.snapshot.Commits) >= kept {
		if a.commitsLoading {
			a.stopMoreCommits()
			cut = true
		}
		if len(a.snapshot.Commits) > kept {
			a.snapshot.Commits = slices.Clone(a.snapshot.Commits[:kept])
			a.commitsMore = true
			cut = true
		}
	}
	if cut {
		a.commitKeys, a.commitKeysFor = nil, nil
		a.forgetGraphLayout()
	}
	return cut
}

func (a *app) forgetGraphLayout() {
	a.graphLayoutCache = graphLayoutCacheState{}
	a.graphTrace.cache = graphTraceCache{}
	a.graphTrace.branches = graphBranchesCache{}
}

// commitPlace is where History's or Graph's list was left: the commit at its
// top and the chosen one.
type commitPlace struct {
	hash   string
	row    int
	chosen string
}

// keepCommitPlace notes where the list of the mode being left was scrolled.
func (a *app) keepCommitPlace(section int) {
	// The other mode opens at its own place, not at this one's.
	first, _ := a.commitList.Visible()
	a.commitList.topKey = nil
	hash := commitHashAt(a.visibleCommits(), first)
	if hash == "" {
		return
	}
	if a.commitPlaces == nil {
		a.commitPlaces = map[int]commitPlace{}
	}
	a.commitPlaces[section] = commitPlace{hash, first, commitHashAt(a.visibleCommits(), a.selectedCommit)}
}

// restoreCommitPlace puts the mode come back to where it was left, when the
// commits it showed are still listed. ownChoice brings back the chosen commit
// too: it is for when the other mode never had it, so that what is chosen
// there was not the user's pick.
func (a *app) restoreCommitPlace(section int, ownChoice bool) {
	place, ok := a.commitPlaces[section]
	if !ok {
		return
	}
	commits := a.visibleCommits()
	if ownChoice {
		chosen := selectedCommitIndex(commits, place.chosen)
		if commitHashAt(commits, chosen) == place.chosen {
			a.commitList.Choose(chosen)
		}
	}
	row := selectedCommitIndexNear(commits, place.hash, place.row)
	if commitHashAt(commits, row) == place.hash {
		queueScroll(&a.commitList, row, len(commits))
	}
}

// forgetCutCommits drops what points at rows no longer held: a commit checked
// there would be acted on unseen.
func (a *app) forgetCutCommits(target int) {
	commits := a.snapshot.Commits
	if query := a.commitQueryFor(target); query.narrows() {
		commits = query.matches
	}
	if len(a.commitSelection) > 0 {
		kept := map[string]bool{}
		for _, commit := range commits {
			if a.commitSelection[commit.Hash] {
				kept[commit.Hash] = true
			}
		}
		a.commitSelection = kept
	}
	if a.selectedCommit >= len(commits) {
		a.selectedCommit = -1
	}
}

// The lists of Branches, Worktrees and Reflog are cut as their page is left or
// their tab is hidden, as History's is: scrolling to the end reads further
// again. One cut to less than what it showed opens at its top.

// cutBranchCommits cuts the commits of the branch on show.
func (a *app) cutBranchCommits(kept int) {
	scope := "branch:" + a.branchCommitsBranch
	if a.branchCommitsLoadingMore && len(a.branchCommits) >= kept || a.branchCommitsLoading && a.branchCommitsLimit > kept {
		// It would bring back the long list.
		a.stopBranchReads()
		a.branchCommitsLimit = min(a.branchCommitsLimit, kept)
	}
	if len(a.branchCommits) <= kept {
		return
	}
	a.branchCommits = slices.Clone(a.branchCommits[:kept])
	a.branchCommitsLimit, a.branchCommitsMore = kept, true
	if a.selectedBranchCommit >= kept {
		a.selectedBranchCommit = 0
	}
	a.finishListCut(&a.branchCommitList, scope, a.branchCommits)
}

// cutWorktreeCommits cuts the commits of the worktree on show, whose first row
// is its changes.
func (a *app) cutWorktreeCommits(kept int) {
	state := &a.worktreeCommits
	if (state.loading || state.loadingMore) && max(state.limit, len(state.rows)) > kept {
		a.stopWorktreeCommits()
		state.limit = min(state.limit, kept)
	}
	if len(state.rows) <= kept+1 {
		return
	}
	state.rows = slices.Clone(state.rows[:kept+1])
	state.limit, state.more = kept, true
	if state.row > kept {
		state.row = 1
	}
	a.finishListCut(&state.list, "worktree:"+state.path, state.rows[1:])
}

// cutReflog cuts the entries read past the first ones.
func (a *app) cutReflog(kept int) {
	if len(a.snapshot.Reflog) < kept {
		return
	}
	if a.reflogLoading {
		a.reflogToken++
		a.reflogLoading = false
	}
	if len(a.snapshot.Reflog) == kept {
		return
	}
	a.snapshot.Reflog = slices.Clone(a.snapshot.Reflog[:kept])
	a.reflogMore = true
	a.reflogVisibleCache, a.reflogFilterRows = filteredCache{}, reflogFilterCache{}
	if a.selectedReflog >= kept {
		a.selectedReflog, a.selectedReflogRow = 0, 0
	}
	a.syncReflogRow()
	a.finishListCut(&a.reflogList, "reflog", a.snapshot.Reflog)
}

// finishListCut drops the checks of commits no longer held, which would be
// acted on unseen, and leaves the list where it was scrolled unless that is
// near the cut: rows there would read further at once.
func (a *app) finishListCut(list *listState, scope string, held []repository.Commit) {
	if a.commitSelectionScope == scope && len(a.commitSelection) > 0 {
		checked := map[string]bool{}
		for _, commit := range held {
			if a.commitSelection[commit.Hash] {
				checked[commit.Hash] = true
			}
		}
		a.commitSelection = checked
	}
	if first, _ := list.Visible(); first >= len(held)-repository.SnapshotCommitLimit {
		list.ScrollTo(0, s.Start)
	}
	releaseMemory()
}
