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
	if state == nil || a.workspaceTab != sectionChanges ||
		!a.canMutateGitWorkspace() || a.actionBusy || a.session == nil {
		return false
	}
	if state != a.diffState {
		// The editor's own viewer, once it has been made again from the file:
		// its changes are the unstaged ones.
		_, editing := a.diffEditing()
		return editing && state == a.diffEdit.diff && a.diffKind != "Staged"
	}
	return a.currentHunkActionStatus().reason == ""
}

// reviewHunkActions builds the buttons of one change, as the viewer asks for
// them when the pointer is over it.
func (a *app) reviewHunkActions(bar ui.Element, act *editor.DiffHunkActions) {
	index := act.Index
	bar.Style(s.Direction(s.Horizontal), s.Gap(4), s.Align(s.Center))
	// The bar lies over the end of the change's first line. Where that line
	// reaches so far, small icons take the place of the words, and the count,
	// which the toolbar has too, goes.
	small := a.hunkBarOverCode(act.Hunk)
	// Which change this is, on the change itself: the toolbar's count says
	// which one the caret is in, and this one is under the pointer.
	if state := a.reviewState(); state != nil && !small {
		if count := len(state.Hunks()); count > 1 {
			// A solid accent pill: the bar lies over the code, where bare text
			// is lost in it in some themes, and it must not pass for a button.
			ui.Row().Style(s.Height(22), s.Padding(0, 8), s.Align(s.Center), s.NoShrink(true), themed(func(t *ui.Theme) s.Attr {
				return s.Of(s.Background(onColor(t)), s.Radius(chromeRadius(11)))
			})).Children(func() {
				ui.Text(trf("Hunk %d/%d", index+1, count)).Style(s.TextColor(s.Palette.AccentText), s.FontSize(11), s.SingleLine(true))
			})
		}
	}
	button := func(label, tip string, icon *ui.SVG, run func()) {
		// An element is drawn as soon as it is made: make only the one shown.
		title := tr(label)
		if small {
			title = ""
		}
		face := ui.Button(title).Style(s.Padding(0, 8), s.Height(22), s.MinHeight(22), s.FontSize(11))
		if small {
			face.Style(s.Padding(0, 4), s.Width(22), s.MinWidth(22)).
				Children(func() { ui.Icon(icon).Style(s.FontSize(12)) })
		}
		face.Label(tr(tip)).Tooltip(tr(tip)).
			OnClick(handler(func() {
				// The hunk actions work on the change the caret is in.
				if state := a.reviewState(); state != nil {
					state.GoToHunk(index)
				}
				run()
			}))
	}
	if a.diffKind == "Staged" {
		button("Unstage", "Take this change out of the index; it stays in the file", unstageIcon, a.beginCurrentHunkAction)
		return
	}
	keep, revert := hunkButtonLabels(a.settings.HunkButtonWording)
	button(revert, "Discard this change from the file", undoIcon, a.revertChange)
	button(keep, "Stage this change and move on to the next", stageIcon, a.keepChange)
}

// reviewState is the viewer whose changes Keep and Revert act on: the editor's
// while a file is being edited, otherwise the diff.
func (a *app) reviewState() *editor.DiffState {
	if _, editing := a.diffEditing(); editing && a.diffEdit.diff != nil {
		return a.diffEdit.diff
	}
	return a.diffState
}

const (
	hunkWordingReview = "review"
	hunkWordingGit    = "git"
)

// normalizeHunkButtonWording keeps "review" and turns everything else into the
// default, the Git words, which is stored as nothing.
func normalizeHunkButtonWording(wording string) string {
	if wording == hunkWordingReview {
		return hunkWordingReview
	}
	return ""
}

// hunkButtonLabels are the words on a change's two buttons: Git's Stage and
// Discard, or the review's Keep and Revert.
func hunkButtonLabels(wording string) (keep, revert string) {
	if normalizeHunkButtonWording(wording) == hunkWordingReview {
		return "Keep", "Revert"
	}
	return "Stage", "Discard"
}

func hunkWordingChoice(wording string) int {
	if normalizeHunkButtonWording(wording) == hunkWordingReview {
		return 1
	}
	return 0
}

func hunkWordingForChoice(choice int) string {
	if choice == 1 {
		return hunkWordingReview
	}
	return ""
}

// linesPicked says lines are selected in the diff, which is then what every
// button and key acts on.
func (a *app) linesPicked() bool {
	_, picked := a.selectedLineCount()
	return picked
}

// configureHunkActions gives a viewer the buttons on its changes, or takes
// them away, and reports whether anything changed.
func (a *app) configureHunkActions(state *editor.DiffState) bool {
	review := ui.Untrack(func() bool { return a.reviewHunkActionsAvailable(state) && !(state == a.diffState && a.linesPicked()) })
	// In hunk mode the buttons step from change to change without focusing the
	// diff: the actions, and the "Hunk n/m" in them, follow the caret instead
	// of waiting for the pointer.
	onCaret := review && a.hunkMode
	changed := state.HunkActions != review || state.HunkActionsOnCaret != onCaret
	state.HunkActions, state.RenderHunkActions, state.HunkActionsOnCaret = review, a.reviewHunkActions, onCaret
	return changed
}

// hunkBarWidth is about how wide the worded buttons of a change are.
const hunkBarWidth = 210

// hunkBarOverCode says the worded buttons would cover the end of the change's
// first line. It goes by the font's size, as code is set in a fixed width.
func (a *app) hunkBarOverCode(hunk editor.DiffHunk) bool {
	state := a.reviewState()
	if state == nil || a.reviewWidth <= 0 {
		return false
	}
	buffer, line := state.New, hunk.NewStart
	if hunk.NewStart == hunk.NewEnd && state.Layout == editor.DiffUnified {
		buffer, line = state.Old, hunk.OldStart
	}
	if buffer == nil || line < 0 || line >= buffer.LineCount() {
		return false
	}
	size := state.Font.Size
	if size <= 0 {
		size = 13
	}
	room := a.reviewWidth
	if state.Layout != editor.DiffUnified {
		room /= 2
	}
	const gutter = 60
	columns := 0
	for _, r := range buffer.Line(line) {
		switch {
		case r == '\t':
			columns += 4
		case r > 0x2e80: // wide characters
			columns += 2
		default:
			columns++
		}
	}
	return gutter+float32(columns)*size*0.6 > room-hunkBarWidth
}
