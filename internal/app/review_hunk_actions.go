package app

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
)

// The Changes page's diff offers its changes one at a time, as a review does:
// pointing at a change shows what to do with it. Keep stages it, so it stops
// being a change and the lines around it fold away; Revert discards it after
// asking. On the staged side one button takes it back out of the index. They
// act through the same hunk actions as the toolbar's, so the same limits hold:
// no whole-file view, no conflicts, nothing while the diff loads.

// reviewHunkActionsAvailable says the viewer of state shows Keep and Revert.
func (a *app) reviewHunkActionsAvailable(state *editor.DiffState) bool {
	if state == nil || state != a.diffState || a.workspaceTab != sectionChanges ||
		!a.canMutateGitWorkspace() || a.actionBusy || a.session == nil {
		return false
	}
	return a.currentHunkActionStatus().reason == ""
}

// reviewHunkActions builds the buttons of one change, as the viewer asks for
// them when the pointer is over it.
func (a *app) reviewHunkActions(bar ui.Element, act *editor.DiffHunkActions) {
	index := act.Index
	bar.Style(s.Direction(s.Horizontal), s.Gap(4))
	button := func(label, tip string, run func()) {
		ui.Button(tr(label)).Label(tr(tip)).Tooltip(tr(tip)).
			Style(s.Padding(0, 8), s.Height(22), s.MinHeight(22), s.FontSize(11)).
			OnClick(handler(func() {
				// The hunk actions work on the change the caret is in.
				if a.diffState != nil {
					a.diffState.GoToHunk(index)
				}
				run()
			}))
	}
	if a.diffKind == "Staged" {
		button("Unstage", "Take this change out of the index; it stays in the file", a.beginCurrentHunkAction)
		return
	}
	button("Revert", "Discard this change from the file, after asking", a.confirmDiscardCurrentHunk)
	button("Keep", "Stage this change and move on to the next", a.beginCurrentHunkAction)
}
