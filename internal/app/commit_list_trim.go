package app

import (
	"runtime/debug"
	"slices"
	"time"

	s "github.com/egoist/mygo/style"
)

// commitListKept is how many commits a commit page holds on to once it is left.
// A list scrolled to its end holds every commit of the history, tens of
// megabytes of them, for a page no longer on screen.
const commitListKept = 1000

// releaseMemory hands freed memory back to the system after a list is cut. It
// waits for the page that showed the list to be taken down.
var releaseMemory = func() {
	time.AfterFunc(time.Second, debug.FreeOSMemory)
}

// leaveCommitList ends what target's page was reading past commitListKept and
// cuts its list to that, as the page is left for the section tab: what is left
// is not wanted any more. Coming back shows the newest commits, and scrolling
// to their end reads further again.
func (a *app) leaveCommitList(target, tab int) {
	query := a.commitQueryFor(target)
	cut := false
	// A first read, with nothing yet to show, is left to finish.
	if query.loading && query.limit > commitListKept && len(query.matches) > 0 {
		query.stop()
		query.token++
		query.loading = false
		query.limit = len(query.matches)
		query.more = true
		cut = true
	}
	if len(query.matches) > commitListKept {
		// A copy, so that the longer array can be collected.
		query.matches = slices.Clone(query.matches[:commitListKept])
		query.limit = commitListKept
		query.more = true
		cut = true
	}
	// History and the Graph share the repository's own list: it is left only
	// when both are.
	if !isCommitSection(tab) && len(a.snapshot.Commits) >= commitListKept {
		if a.commitsLoading {
			a.stopMoreCommits()
			cut = true
		}
		if len(a.snapshot.Commits) > commitListKept {
			a.snapshot.Commits = slices.Clone(a.snapshot.Commits[:commitListKept])
			a.commitsMore = true
			cut = true
		}
	}
	if !cut {
		return
	}
	a.forgetCutCommits(target)
	if target == sectionHistory {
		// The fold cache keeps the History list it was built from, including
		// the old slice after a cut; drop it with the page.
		a.historyFoldCache = historyFoldCache{}
	}
	releaseMemory()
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
	if target == sectionGraph {
		a.graphLayoutCache = graphLayoutCacheState{}
		a.graphTrace.cache = graphTraceCache{}
		a.graphTrace.branches = graphBranchesCache{}
	}
	// From the top: the end of what is kept would read further at once.
	a.commitList.ScrollTo(0, s.Start)
}
