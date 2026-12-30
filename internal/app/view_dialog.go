package app

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// actionDialog is the frame of a dialog that asks for an action's input. It
// shows while shown holds; Escape and a press outside it call closeForm unless
// an action is running.
func (a *app) actionDialog(shown func() bool, width float32, label string, closeForm func(), body func(panel, back ui.Element)) {
	modalOverlay(shown, func() {
		back := modalBackdrop()
		modalEnter(back)
		a.registerTerminalModalShortcuts(back)
		dismiss := handler(func() {
			if !a.actionBusy {
				closeForm()
			}
		})
		// Registered as the dialog is made, so Escape closes it wherever the
		// focus was.
		back.OverlayShortcut(0, ui.KeyEscape, dismiss)
		back.Children(func() {
			panel := ui.Column().Role(ui.RoleDialog).Style(s.Width(width), s.MaxWidth(s.Percent(92)),
				s.MaxHeight(s.Percent(92)), s.Padding(22), s.Gap(14), s.Background(s.Palette.Background),
				s.BorderWidth(1), s.BorderColor(s.Palette.Border),
				themed(func(t *ui.Theme) s.Attr { return s.Radius(chromeRadius(t.Radius + 4)) }))
			if label != "" {
				panel.Label(tr(label))
			}
			// A dialog opened over this one is a child: a press in it is outside
			// this panel too, and must not close the dialog underneath.
			panel.OnPressOutside(safeEvent0(func() {
				if !a.dialogCoveredBy(label) {
					dismiss()
				}
			}))
			panel.Children(func() { body(panel, back) })
		})
	})
}

// listDialogHeight is the height of a dialog around a list that is read or
// changes while it is open. It stays, whatever there is to show.
const listDialogHeight float32 = 640

// dialogRest is the part of such a dialog that takes the height left over.
func dialogRest(body func()) {
	ui.Column().Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0), s.Gap(14)).Children(body)
}

// dialogMiddle centers what a dialog says in place of its list.
func dialogMiddle(body func()) {
	ui.Row().Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0), s.Align(s.Center), s.Justify(s.Center), s.Gap(10), s.Padding(30)).Children(body)
}

// dialogCoveredBy says another dialog is open above the one called label. The
// author card sits above the commit description, which sits above the rest.
func (a *app) dialogCoveredBy(label string) bool {
	trackUI()
	switch label {
	case "Author details":
		return false
	case "Commit description":
		return a.authorCard.open
	case "Sync stack", commitSplitLabel:
		if a.confirm != nil || a.settingsUI.open { // the hooks' answer
			return true
		}
	case "Push":
		if a.rangeDiff.open {
			return true
		}
	}
	return a.authorCard.open || a.descriptionModal.open
}

// dialogHeader names a dialog and closes it.
func (a *app) dialogHeader(icon *ui.SVG, title string, subtitle func() string, closeLabel string, closeForm func()) {
	a.dialogHeaderWith(icon, func() {
		ui.Text(title).Style(s.FontSize(17), s.FontWeight(s.Bold))
		ui.Text(live(subtitle)).Style(s.TextColor(s.Palette.TextMuted), smallText(1), s.SingleLine(true))
	}, closeLabel, closeForm)
}

// dialogHeaderWith is dialogHeader with a heading of the caller's own.
func (a *app) dialogHeaderWith(icon *ui.SVG, heading func(), closeLabel string, closeForm func()) {
	a.dialogHeaderActions(icon, heading, nil, closeLabel, closeForm)
}

// dialogHeaderActions is dialogHeaderWith with buttons of the dialog's own
// before the close button.
func (a *app) dialogHeaderActions(icon *ui.SVG, heading, actions func(), closeLabel string, closeForm func()) {
	ui.Row().Style(s.Align(s.Center), s.Gap(10)).Children(func() {
		if icon != nil {
			ui.Icon(icon).Style(s.FontSize(19), s.TextColor(s.Palette.Accent))
		}
		ui.Column().Style(s.Gap(2), s.Grow(1), s.MinWidth(0)).Children(func() {
			heading()
		})
		if actions != nil {
			actions()
		}
		iconButton(closeLabel, "Escape", closeIcon, func() bool { return a.actionBusy }, closeForm)
	})
}

// mutedNote is a dialog's explanation line.
func mutedNote(text string) ui.Element {
	return ui.Text(text).Style(s.TextColor(s.Palette.TextMuted), smallText(1))
}

// fieldProblem shows what is wrong with a field, while something is.
func fieldProblem(problem func() string) {
	ui.Show(live(func() bool { return problem() != "" }), func() {
		ui.Text(live(problem)).Style(s.TextColor(s.Palette.Danger), smallText(1))
	})
}

// onDoubleClick runs fn on the second press of a double click.
func onDoubleClick(fn func()) func(ui.PointerEvent) {
	run := handler(fn)
	return func(event ui.PointerEvent) {
		if event.Kind == ui.PointerPress && event.Clicks == 2 {
			run()
		}
	}
}
