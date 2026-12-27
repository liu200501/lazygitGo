package app

import "slices"

// commitTargetsNow are the lists of targets to read at once. In the Terminals
// page's card, and for a folder read for it alone, one that is not on show is
// marked to be read once it is.
func (a *app) commitTargetsNow(targets []int) []int {
	if a.onCard == nil && !a.cardOnly {
		return targets
	}
	return slices.DeleteFunc(slices.Clone(targets), func(target int) bool {
		if a.workspaceTab == target {
			return false
		}
		a.commitQueryFor(target).putOff()
		return true
	})
}

// putOff ends the read in flight: the list is read as its page is next shown.
func (q *commitQuery) putOff() {
	q.stop()
	q.token++
	q.loading, q.stale = false, true
}

// readStaleCommits reads section's list if that was put off.
func (a *app) readStaleCommits(section int) {
	query := a.commitQueryFor(section)
	if !query.stale || a.session == nil || a.workspaceTab != section {
		return
	}
	query.stale = false
	if query.narrows() {
		a.runCommitFilterMode(section, commitHashAt(a.visibleCommits(), a.selectedCommit), false)
	}
}

// stopGraphReads ends what the Graph and Commits read as both are left. A read
// they share goes on. What was not read is asked for when it is next shown.
func (a *app) stopGraphReads() {
	for _, query := range []*commitQuery{&a.graphFilter, &a.historyFilter} {
		if !query.loading || query.cancel == nil {
			continue
		}
		if held := len(query.matches); held > 0 && query.limit > held {
			query.limit, query.more = held, true
		}
		query.putOff()
	}
	if a.commitFilesLoading && a.cancelCommitFiles != nil {
		a.cancelCommitFiles()
		a.cancelCommitFiles = nil
		a.commitFilesGeneration++
		a.commitFilesHash, a.commitFilesLoading = "", false
	}
	if a.commitDiffLoading && a.cancelCommitDiff != nil {
		a.cancelCommitDiff()
		a.cancelCommitDiff = nil
		a.commitDiffGeneration++
		a.commitDiffHash, a.commitDiffPath, a.commitDiffLoading = "", "", false
	}
	if a.commitDetailMessage.loading {
		a.commitDetailMessage.resetSelection()
	}
}
