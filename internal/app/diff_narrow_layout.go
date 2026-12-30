package app

import (
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
)

// A side-by-side diff needs room for two code columns. Below this width each
// column wraps to a few characters, so the diff reads as one word per line.
// The hysteresis keeps the layout from flipping when a pane sits at the edge.
const (
	diffSplitMinWidth   = float32(520)
	diffSplitRegainWith = float32(580)
)

// diffPane names the place a diff is shown in. Its width is remembered there,
// not with the diff: the next diff the pane shows is a new one, and has to be
// drawn right from its first frame.
type diffPane struct {
	viewer     string
	section    int
	fullscreen bool
}

// diffViewerID names the pane that shows state.
func (a *app) diffViewerID(state *editor.DiffState) string {
	switch state {
	case a.commitDiffState:
		return "history-diff"
	case a.branchCommitDiffState:
		return "branch-diff"
	case a.worktreeChanges.diffState:
		return "worktree-diff"
	case a.stashDiffState:
		return "stash-diff"
	case a.fileHistoryDiffState:
		return "file-history-diff"
	case a.compare.diffState:
		return "comparison-diff"
	case a.journal.diff.state:
		return "journal-diff"
	}
	if view := a.operationDetail.view; view != nil && state != nil && state == view.diff {
		return "operation-diff"
	}
	return "diff"
}

func (a *app) diffPaneOf(state *editor.DiffState) diffPane {
	return diffPane{a.diffViewerID(state), a.workspaceTab, a.diffFullscreen}
}

// fitDiffLayoutToWidth shows a diff unified while its pane is too narrow for
// two columns, and goes back to the user's layout once the pane is wide again.
// Width is read from the previous frame, as the commit details do.
func (a *app) fitDiffLayoutToWidth(state *editor.DiffState) {
	if state == nil {
		return
	}
	want := a.diffLayout()
	if want == editor.DiffSplit && a.narrowDiffs[a.diffPaneOf(state)] {
		want = editor.DiffUnified
	}
	if state.Layout != want {
		state.Layout = want
	}
}

// noteDiffWidth records whether the pane state is shown in is narrow, as it
// is laid out and resized.
func (a *app) noteDiffWidth(state *editor.DiffState, view ui.Element) {
	if state == nil {
		return
	}
	size, pane := view.Size(), a.diffPaneOf(state)
	ui.Watch(func() float32 { return size.Get().Width }, func(width, _ float32) {
		if state == a.reviewState() {
			a.reviewWidth = width
		}
	})
	ui.Watch(func() int {
		switch width := size.Get().Width; {
		case width <= 0:
			return 0
		case width < diffSplitMinWidth:
			return -1
		case width > diffSplitRegainWith:
			return 1
		}
		return 0
	}, func(width, _ int) {
		switch {
		case width < 0 && !a.narrowDiffs[pane]:
			if a.narrowDiffs == nil {
				a.narrowDiffs = map[diffPane]bool{}
			}
			a.narrowDiffs[pane] = true
		case width > 0 && a.narrowDiffs[pane]:
			delete(a.narrowDiffs, pane)
		default:
			return
		}
		redraw()
	})
}
