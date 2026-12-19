package app

import (
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// confirmRequest is a question an operation asks before it runs:
// what it is about to do, why, and the label of the button that does it.
type confirmRequest struct {
	title   string
	message string
	detail  string
	// badges are short facts shown as badges under the message, such as a
	// tool's version and location. They are already presentation-ready.
	badges []confirmBadge
	// flow reads as a sentence with its two names in badges: "Merging [a]
	// into [b]". It comes before badges.
	flow         *confirmFlow
	confirmLabel string
	// disabled holds acceptance while the modal's read-only preflight runs.
	// It does not hide the question or present the preflight as repository work.
	disabled      bool
	checkingLabel string
	// settled says the read is over and only the user's choices keep the
	// confirm button disabled, so no spinner shows.
	settled          bool
	cancelCheck      func()
	alternativeLabel string
	alternative      func()
	destructive      bool
	run              func()
	// input, when set, adds a text area under the message, bound to it, that
	// run reads: the merge commit's message, for one. Enter then types a new
	// line, and Ctrl/Cmd+Enter confirms.
	input      *string
	inputLabel string
	fields     func()
	// choice, when set, adds the choices under the message, bound to the
	// chosen index that run reads.
	choice      *int
	choices     []confirmChoice
	choiceLabel string
	// notice, when set, is a finding shown in a box above the choices. It is
	// read again on every update, so it can arrive after the dialog opens.
	notice func() confirmNotice
	// warning shows the dialog as a warning, in the warning color, for one that
	// stops the action rather than asking to confirm it.
	warning bool
	// informational shows the dialog as a statement, in the success color, with
	// a close button at its top right: there is nothing to decide.
	informational bool
	// closable adds a close button at the dialog's top right, as Escape.
	closable bool
	// icon, when set, stands for the action in place of the usual icon.
	icon *ui.SVG
}

// confirmFlow is a source and a target joined by a word, each shown as a badge.
type confirmFlow struct {
	lead, source, link, target string
}

// confirmBadge is one fact in a confirmation: a label, its value and the full
// text a tooltip shows when the value is long.
type confirmBadge struct {
	label, value string
}

// askConfirm opens the app's own confirmation dialog. It replaces the
// system's message box, so the question takes the window's theme and stays
// inside the app, as every other dialog does.
func (a *app) askConfirm(request confirmRequest) {
	if a.confirm != nil {
		return
	}
	if strings.TrimSpace(request.confirmLabel) == "" {
		request.confirmLabel = "Confirm"
	}
	request.title = tr(request.title)
	request.message = tr(request.message)
	request.detail = tr(request.detail)
	request.confirmLabel = tr(request.confirmLabel)
	for i := range request.choices {
		request.choices[i] = confirmChoice{tr(request.choices[i].label), tr(request.choices[i].detail)}
	}
	run := request.run
	alternative := request.alternative
	generation, root, branch := a.generation, a.snapshot.Root, a.snapshot.Branch
	request.run = func() {
		if a.generation != generation || a.snapshot.Root != root || a.snapshot.Branch != branch {
			return
		}
		if run != nil {
			run()
		}
	}
	request.alternative = func() {
		if a.generation == generation && a.snapshot.Root == root && a.snapshot.Branch == branch && alternative != nil {
			alternative()
		}
	}
	request.alternativeLabel = tr(request.alternativeLabel)
	a.confirm = &request
}

func (a *app) cancelConfirm() {
	if a.confirm != nil && a.confirm.cancelCheck != nil {
		a.confirm.cancelCheck()
	}
	a.confirm = nil
}

// acceptConfirm clears the question before running it, so Enter and the
// button cannot run the same action twice during the following rebuild.
func (a *app) acceptConfirm() {
	request := a.confirm
	if request == nil || request.disabled {
		return
	}
	a.confirm = nil
	if request.run != nil {
		request.run()
	}
}

// confirmModal draws the pending question over the window. Escape and a
// press outside cancel it; Enter or the named button runs the action.
func (a *app) confirmModal() {
	ui.DynamicOn(func() *confirmRequest { trackUI(); return a.confirm }, func(request *confirmRequest) {
		if request != nil {
			ui.Overlay(func() { a.confirmDialog(request) })
		}
	})
}

func (a *app) confirmDialog(request *confirmRequest) {
	theme := ui.Untrack(ui.Current().Theme)
	icon, color := confirmIcon(theme, request.destructive)
	if request.warning {
		icon, color = conflictIcon, theme.Warning
	}
	if request.informational {
		icon, color = indexIcon, theme.Success
	}
	if request.icon != nil {
		icon = request.icon
	}
	muted := s.TextColor(s.Palette.TextMuted)
	// A modal-scoped command claims Enter before the focused button,
	// including Cancel, can consume it as that button's click.
	back := modalBackdrop()
	modalEnter(back)
	if request.input == nil {
		a.onElementShortcut(back, 0, ui.KeyEnter, shortcut("confirmation/accept", "Enter", request.confirmLabel), a.acceptConfirm)
	} else {
		a.onElementShortcut(back, ui.Cmd, ui.KeyEnter, shortcut("confirmation/accept-input", cmdShortcutChord()+"+Enter", request.confirmLabel), a.acceptConfirm)
	}
	a.registerTerminalModalShortcuts(back)
	a.onOverlayShortcut(back, 0, ui.KeyEscape, shortcut("confirmation/cancel-overlay", "Escape", tr("Cancel")), a.cancelConfirm)
	back.Children(func() {
		width := float32(470)
		if request.input != nil || request.choice != nil || request.fields != nil {
			width = 560
		}
		panel := ui.Column().Role(ui.RoleDialog).Label(request.title).
			Style(s.Width(width), s.MaxWidth(s.Percent(92)), s.Padding(22), s.Gap(14),
				s.Background(s.Palette.Background), s.BorderWidth(1), s.BorderColor(s.Palette.Border),
				themed(func(t *ui.Theme) s.Attr { return s.Radius(t.Radius + 4) }))
		panel.OnPressOutside(handler(a.cancelConfirm))
		panel.Children(func() {
			ui.Row().Style(s.Align(s.Center), s.Gap(10)).Children(func() {
				ui.Box().Style(s.Width(34), s.Height(34), s.Radius(9), s.Align(s.Center), s.Justify(s.Center),
					s.Background(color.Alpha(0.14))).Children(func() {
					ui.Icon(icon).Style(s.FontSize(18), s.TextColor(color))
				})
				ui.Text(request.title).Style(s.FontSize(17), s.FontWeight(s.Bold), s.Grow(1))
				if request.informational || request.closable {
					iconButton("Close", "Escape", closeIcon, nil, a.cancelConfirm)
				}
			})
			ui.Text(live(func() string { return request.message })).Style(s.FontSize(15))
			if request.input != nil {
				ui.TextArea(bind(request.input)).Label(tr(request.inputLabel)).Style(s.Width(s.Fill), s.MinHeight(70), s.MaxHeight(200))
			}
			if request.fields != nil {
				request.fields()
			}
			if flow := request.flow; flow != nil {
				ui.Row().Style(s.Gap(6), s.Align(s.Center), s.Wrap(true)).Children(func() {
					ui.Text(flow.lead).Style(muted)
					ui.Badge(flow.source).Style(s.SingleLine(true), s.MaxWidth(240), s.MinWidth(0)).Label(flow.source).Tooltip(flow.source)
					ui.Text(flow.link).Style(muted)
					ui.Badge(flow.target).Style(s.SingleLine(true), s.MaxWidth(240), s.MinWidth(0)).Label(flow.target).Tooltip(flow.target)
				})
			}
			ui.DynamicOn(func() int { trackUI(); return len(request.badges) }, func(n int) {
				if n == 0 {
					return
				}
				ui.Row().Style(s.Gap(6), s.Wrap(true)).Children(func() {
					for _, badge := range request.badges {
						full := badge.label + ": " + badge.value
						ui.Badge(full).Style(s.SingleLine(true), s.MaxWidth(420), s.MinWidth(0)).
							Label(full).Tooltip(full)
					}
				})
			})
			ui.Text(live(func() string { return request.detail })).Style(muted).
				Hidden(liveBool(func() bool { return request.detail == "" }))
			if request.notice != nil {
				confirmNoticeBox(request.notice)
			}
			if request.choice != nil {
				a.confirmChoiceList(back, request)
			}
			ui.Show(liveBool(func() bool { return request.disabled && !request.settled }), func() {
				ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
					ui.Spinner().Style(s.TextColor(s.Palette.Warning)).Label(tr("Working"))
					label := request.checkingLabel
					if label == "" {
						label = tr("Checking stacked branches…")
					}
					ui.Text(label).Style(muted)
				})
			})
			ui.Row().Style(s.Justify(s.End), s.Gap(8), s.Padding(4, 0)).Children(func() {
				// A statement has one way out besides its close button.
				if !request.informational {
					dialogSecondaryButton(tr("Cancel")).OnClick(handler(a.cancelConfirm))
				}
				if request.alternativeLabel != "" {
					dialogSecondaryButton(request.alternativeLabel).OnClick(handler(func() {
						a.confirm = nil
						request.alternative()
					}))
				}
				button := navPrimaryButton(request.confirmLabel).
					Disabled(liveBool(func() bool { return request.disabled })).OnClick(handler(a.acceptConfirm))
				if request.destructive {
					button.Style(s.Background(s.Palette.Danger), s.TextColor(accentText(theme.Danger)))
				}
			})
		})
	})
}

// confirmIcon picks the warning triangle for a destructive question and a
// question mark for one that only changes history.
func confirmIcon(theme *ui.Theme, destructive bool) (*ui.SVG, s.Color) {
	if destructive {
		return conflictIcon, theme.Danger
	}
	return questionIcon, theme.Accent
}
