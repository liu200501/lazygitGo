package app

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
)

// resetDiffView puts a diff back as it was first shown: hidden lines folded,
// nothing picked, and the first change in view. It changes nothing in Git.
func (a *app) resetDiffView(state *editor.DiffState) {
	state.CollapseAll()
	if state == a.diffState || state == a.commitDiffState {
		a.stopLineSelection()
		a.hunkMode = false
	}
	state.SetSelectedLines(editor.DiffLineRange{}, false)
	state.SetExtraSelectedLines(nil)
	if len(state.Hunks()) > 0 {
		state.GoToHunk(0)
	}
	a.changed()
}

// diffResetButton floats at the top right of a diff once lines are expanded,
// right DIPs in from the edge. It makes way for the find bar.
func (a *app) diffResetButton(state *editor.DiffState, right float32) {
	ui.Show(liveBool(func() bool { return state.Expanded() && !state.BarOpen() }), func() {
		button := navButtonBase().Label(tr("Reset diff view")).
			Tooltip(tr("Fold the expanded lines again and clear the selection")).
			OnClick(handler(func() { a.resetDiffView(state) }))
		button.Style(s.Position(s.Absolute), s.Top(6), s.Right(right), s.Width(26), s.Height(26), s.Align(s.Center), s.Justify(s.Center),
			s.BorderWidth(1), s.BorderColor(s.Palette.Border),
			themed(func(t *ui.Theme) s.Attr { return s.Of(s.Radius(t.Radius), s.Background(t.Surface.Alpha(0.88))) }))
		button.Children(func() {
			ui.Icon(undoIcon).Style(s.FontSize(14), s.TextColor(s.Palette.TextMuted))
		})
	})
}
