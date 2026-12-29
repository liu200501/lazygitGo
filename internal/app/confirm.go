package app

import (
	"slices"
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
	// compare, when set, adds a button that leaves the question to look at what
	// it is about.
	compare     func()
	destructive bool
	run         func()
	// input, when set, adds a text area under the message, bound to it, that
	// run reads: the merge commit's message, for one. Enter then types a new
	// line, and Ctrl/Cmd+Enter confirms.
	input      *string
	inputLabel string
	fields     func()
	// multiline says fields or options hold a text area, so Enter types a new
	// line there and Ctrl/Cmd+Enter confirms.
	multiline bool
	// tall keeps the dialog inside a low window. The fields then hold a scroll
	// view that gives way.
	tall bool
	// choice, when set, adds the choices under the message, bound to the
	// chosen index that run reads.
	choice      *int
	choices     []confirmChoice
	choiceLabel string
	// choiceChips draws the choices as one row of chips and the chosen one's
	// detail under it, for a dialog with other things to show.
	choiceChips bool
	// options, when set, draws extra controls under the choices.
	options func()
	// notice, when set, is a finding shown in a box above the choices. It is
	// read again on every update, so it can arrive after the dialog opens.
	notice func() confirmNotice
	// warning shows the dialog as a warning, in the warning color, for one that
	// stops the action rather than asking to confirm it.
	warning bool
	// cautious says the safe answer is Cancel: Cancel is the prominent button
	// and Enter presses it, and the action is the plain one beside it.
	cautious bool
	// informational shows the dialog as a statement, in the success color, with
	// a close button at its top right: there is nothing to decide.
	informational bool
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
	request.destructive = request.destructive || request.cautious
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
	a.stageNext = nil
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

// confirmModal draws the pending question over the window. Escape and a press
// outside cancel it. A question that loses nothing starts on its action, so
// Enter runs it. A destructive one starts on Cancel, and Enter presses only the
// button it is on: Y, or the red button, runs the action.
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
	back := modalBackdrop()
	modalEnter(back)
	// The dialog's own buttons, which Enter presses while it is on one.
	var accept, cancel ui.Element
	var others []ui.Element
	typed := request.input != nil || request.multiline
	if typed || request.destructive {
		a.onElementShortcut(back, ui.Cmd, ui.KeyEnter, shortcut("confirmation/accept-input", cmdShortcutChord()+"+Enter", request.confirmLabel), a.acceptConfirm)
	}
	// With another way out beside Cancel the question is not a yes or no one,
	// and Y would pick one of the answers unsaid.
	yes := request.destructive && request.alternativeLabel == ""
	if yes {
		inText := ui.Current()
		for _, mods := range []ui.Modifiers{0, ui.Shift} {
			a.onKeyShortcut(back, mods, ui.KeyY, shortcut("confirmation/accept-key", "Y", request.confirmLabel),
				func() bool { return !inText.FocusTakesText() }, a.acceptConfirm)
		}
	}
	a.onKeyShortcut(back, 0, ui.KeyEnter, shortcut("confirmation/accept", "Enter", request.confirmLabel), func() bool {
		if accept.Valid() && accept.Focused() {
			return true
		}
		if request.destructive || typed || cancel.Valid() && cancel.Focused() {
			return false
		}
		return !slices.ContainsFunc(others, func(b ui.Element) bool { return b.Valid() && b.Focused() })
	}, a.acceptConfirm)
	// The key that opened the question may still be down. What it repeats must
	// not answer it.
	back.OnKey(safeEventBool(func(event ui.KeyEvent) bool {
		return event.Repeat && (event.Key == ui.KeyEnter || event.Key == ui.KeySpace || event.Key == ui.KeyY)
	}))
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
				themed(func(t *ui.Theme) s.Attr { return s.Radius(chromeRadius(t.Radius + 4)) }))
		if request.tall {
			panel.Style(s.MaxHeight(s.Percent(94)))
		}
		// A stray press must not throw away a long text being written.
		if !request.multiline {
			panel.OnPressOutside(handler(a.cancelConfirm))
		}
		panel.Children(func() {
			ui.Row().Style(s.Align(s.Center), s.Gap(10)).Children(func() {
				ui.Box().Style(s.Width(34), s.Height(34), cornerRadius(9), s.Align(s.Center), s.Justify(s.Center),
					s.Background(color.Alpha(0.14))).Children(func() {
					ui.Icon(icon).Style(s.FontSize(18), s.TextColor(color))
				})
				ui.Text(request.title).Style(s.FontSize(17), s.FontWeight(s.Bold), s.Grow(1))
				// Room for the corner button, which is placed last below so a
				// question still starts focused on Cancel.
				ui.Box().Style(s.Width(34), s.NoShrink(true))
			})
			ui.Text(live(func() string { return request.message })).Style(s.FontSize(15))
			if request.input != nil {
				textArea(bind(request.input)).Label(tr(request.inputLabel)).Style(s.Width(s.Fill), s.MinHeight(70), s.MaxHeight(200))
			}
			if request.fields != nil {
				request.fields()
			}
			if flow := request.flow; flow != nil {
				ui.Row().Style(s.Gap(6), s.Align(s.Center), s.Wrap(true)).Children(func() {
					ui.Text(flow.lead).Style(muted)
					pillBadge(flow.source).Style(s.SingleLine(true), s.MaxWidth(240), s.MinWidth(0)).Label(flow.source).Tooltip(flow.source)
					ui.Text(flow.link).Style(muted)
					pillBadge(flow.target).Style(s.SingleLine(true), s.MaxWidth(240), s.MinWidth(0)).Label(flow.target).Tooltip(flow.target)
				})
			}
			ui.DynamicOn(func() int { trackUI(); return len(request.badges) }, func(n int) {
				if n == 0 {
					return
				}
				ui.Row().Style(s.Gap(6), s.Wrap(true)).Children(func() {
					for _, badge := range request.badges {
						full := badge.label + ": " + badge.value
						pillBadge(full).Style(s.SingleLine(true), s.MaxWidth(420), s.MinWidth(0)).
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
			if request.options != nil {
				request.options()
			}
			ui.Show(liveBool(func() bool { return request.disabled && !request.settled }), func() {
				ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
					ui.Spinner().Style(workingInk()).Label(tr("Working"))
					label := request.checkingLabel
					if label == "" {
						label = tr("Checking stacked branches…")
					}
					ui.Text(label).Style(muted)
				})
			})
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8), s.Padding(4, 0)).Children(func() {
				// The other way out stands apart at the left; Cancel and the
				// action keep the right.
				if request.alternativeLabel != "" {
					others = append(others, dialogSecondaryButton(request.alternativeLabel).OnClick(handler(func() {
						a.confirm = nil
						request.alternative()
					})))
				}
				if request.compare != nil {
					others = append(others, dialogSecondaryButton(tr("Compare")).Tooltip(tr("Close this question and compare the text with the file on disk")).
						OnClick(handler(func() {
							a.cancelConfirm()
							request.compare()
						})))
				}
				if yes {
					hint := trf("Press %s to confirm", "Y")
					if typed || request.fields != nil {
						hint = trf("Press %s to confirm", cmdShortcutChord()+"+Enter")
					}
					ui.Text(hint).Style(muted, smallText(1), s.Grow(1), s.MinWidth(0), s.TextAlign(s.End), s.SingleLine(true), s.Ellipsis("…"))
				} else {
					ui.Spacer().Style(s.Grow(1))
				}
				// A statement has one way out besides its close button.
				if !request.informational {
					face := dialogSecondaryButton
					if request.cautious {
						face = navPrimaryButton
					}
					cancel = face(tr("Cancel")).OnClick(handler(a.cancelConfirm))
				}
				face := navPrimaryButton
				if request.cautious {
					face = dialogSecondaryButton
				}
				button := face(request.confirmLabel).
					Disabled(liveBool(func() bool { return request.disabled })).OnClick(handler(a.acceptConfirm))
				if request.destructive && !request.cautious {
					button.Style(s.Background(s.Palette.Danger), s.TextColor(accentText(theme.Danger)))
				}
				accept = button
				if !request.destructive && !typed && request.fields == nil && request.choice == nil && request.options == nil {
					button.AutoFocus()
					// A question still being checked cannot start on its action.
					ui.Watch(liveBool(func() bool { return request.disabled }), func(disabled, _ bool) {
						if !disabled && cancel.Valid() && cancel.Focused() {
							button.Focus()
						}
					})
				}
			})
			// Every dialog can be closed from its top right corner.
			others = append(others, iconButton("Close", "Escape", closeIcon, nil, a.cancelConfirm).
				Style(s.Position(s.Absolute), s.Top(14), s.Right(14)))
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
