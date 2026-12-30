package app

import (
	"slices"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

// commitWindowRows is the most commits a filtered list holds while it is read
// further down, so that its memory does not grow with the history: about 40 MB
// at this size. The newest of the window are let go as older ones come in.
const commitWindowRows = 100_000

// slideCommitWindow cuts target's list to the window after a further page,
// keeping the same commits under the reader.
func (a *app) slideCommitWindow(target int) {
	query := a.commitQueryFor(target)
	drop := len(query.matches) - commitWindowRows
	if drop <= 0 {
		return
	}
	first, _ := a.commitList.Visible()
	// A copy, so that the longer array can be collected.
	query.matches = slices.Clone(query.matches[drop:])
	query.base += drop
	query.limit = len(query.matches)
	if target == sectionGraph {
		a.forgetGraphLayout()
	}
	a.commitKeys, a.commitKeysFor = nil, nil
	if a.workspaceTab != target {
		return
	}
	if a.selectedCommit >= 0 {
		a.selectedCommit = max(a.selectedCommit-drop, -1)
	}
	a.forgetCutCommits(target)
	a.commitList.ScrollTo(max(first-drop, 0), s.Start)
}

// restartCommitList reads target's list again from the newest commit, rows
// long, after its window has moved away from the top.
func (a *app) restartCommitList(target, rows int) {
	query := a.commitQueryFor(target)
	query.stop()
	query.matches, query.base = nil, 0
	query.limit, query.more, query.loading = rows, false, false
	a.runCommitFilter(target, "")
}

// loadNewerCommits moves target's window back up by a page.
func (a *app) loadNewerCommits(target int) {
	query := a.commitQueryFor(target)
	if a.session == nil || query.loading || query.base == 0 {
		return
	}
	step := min(commitPageLimit, query.base)
	if step == query.base {
		a.restartCommitList(target, repository.SnapshotCommitLimit)
		return
	}
	// The window is read again, a page higher up.
	query.base -= step
	query.limit = min(len(query.matches)+step, commitWindowRows)
	query.shift = step
	a.readCommitQueries(commitHashAt(a.visibleCommits(), a.selectedCommit), false, 0, target)
}

// commitWindowBar says that newer commits are not held above the list, and
// reads them again.
func (a *app) commitWindowBar(target int) {
	ui.DynamicOn(live(func() bool { return a.commitQueryFor(target).narrows() && a.commitQueryFor(target).base > 0 }), func(moved bool) {
		if !moved {
			return
		}
		ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
			ui.Text(tr("Newer commits are not loaded here.")).Style(s.TextColor(s.Palette.TextMuted), smallText(1), s.Grow(1))
			navButton(tr("Load newer")).OnClick(handler(func() { a.loadNewerCommits(target) }))
			navButton(tr("Back to newest")).OnClick(handler(func() { a.restartCommitList(target, repository.SnapshotCommitLimit) }))
		})
	})
}
