package app

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

// safetyLevel is the Safety Journal level the settings choose.
func (s appSettings) safetyLevel() repository.SafetyLevel {
	switch {
	case s.SafetyJournalOff:
		return repository.SafetyOff
	case s.EnableSafetyJournal:
		return repository.SafetyFull
	}
	return repository.SafetyEssential
}

// setSafetyJournal asks to change the Safety Journal's level. Each level first
// says what it saves or costs, and waits for the answer.
func (a *app) setSafetyJournal(level repository.SafetyLevel) {
	if level == a.settings.safetyLevel() {
		return
	}
	a.safetyJournalAsked = level
	a.showSafetyJournalWarning = true
}

// applySafetyJournal puts the choice in force and saves it.
func (a *app) applySafetyJournal(level repository.SafetyLevel) {
	a.settings.EnableSafetyJournal = level == repository.SafetyFull
	a.settings.SafetyJournalOff = level == repository.SafetyOff
	a.applySettingsChange()
}

// safetyJournalWarningModal asks before the journal's level changes, saying what
// the new one saves or costs. Dismissing it leaves the level as it was.
func (a *app) safetyJournalWarningModal() {
	closeModal := func() { a.showSafetyJournalWarning = false }
	// Its own overlay, opened after the Settings dialog it can be raised from,
	// so it stays above it and receives the pointer there.
	modalOverlay(func() bool { return a.showSafetyJournalWarning }, func() {
		title, body, caution, confirm := "Turn on the full safety journal?",
			"Before most actions the app would save a recovery point of your working tree, so they can be undone.",
			"In a large repository this can make some operations very slow, such as checkout, merge, deleting a branch or dropping a stash. You can turn it off again at any time.",
			"Turn it on"
		switch a.safetyJournalAsked {
		case repository.SafetyEssential:
			title, body, caution, confirm = "Switch to the essential safety journal?",
				"Saves the steps where work is easiest to lose: staging, discarded changes, hard reset, Continue, Skip and Abort.",
				"Commit, stash, checkout, merge and similar actions are not backed up.",
				"Switch"
		case repository.SafetyOff:
			title, body, caution, confirm = "Turn the safety journal off?",
				"Nothing will be saved before any action. Entries already recorded are kept.",
				"Ctrl+Z will not undo staging or discarded changes, and a hard reset cannot be recovered.",
				"Turn it off"
		}
		back := modalBackdrop()
		modalEnter(back)
		a.registerTerminalModalShortcuts(back)
		back.OverlayShortcut(0, ui.KeyEscape, handler(closeModal))
		back.Children(func() {
			rounded := themed(func(t *ui.Theme) s.Attr { return s.Radius(t.Radius) })
			panel := ui.Column().Role(ui.RoleDialog).Label(tr(title)).Style(s.Width(500),
				s.MaxWidth(s.Percent(92)), s.Padding(22), s.Gap(16), s.Background(s.Palette.Background),
				s.BorderWidth(1), s.BorderColor(s.Palette.Border), themed(func(t *ui.Theme) s.Attr { return s.Radius(chromeRadius(t.Radius + 4)) }))
			panel.OnPressOutside(handler(closeModal))
			panel.Children(func() {
				ui.Row().Style(s.Align(s.Center), s.Gap(10)).Children(func() {
					ui.Box().Style(s.Width(34), s.Height(34), cornerRadius(9), s.Align(s.Center), s.Justify(s.Center),
						s.Background(s.Palette.Warning.Alpha(0.16))).Children(func() {
						ui.Icon(softResetIcon).Style(s.FontSize(18), s.TextColor(s.Palette.Warning))
					})
					ui.Text(tr(title)).Style(s.FontSize(17), s.FontWeight(s.Bold), s.Grow(1))
					iconButton("Close", "Escape", closeIcon, nil, closeModal)
				})
				ui.Text(tr(body)).
					Style(s.TextColor(s.Palette.TextMuted))
				ui.Row().Style(s.Align(s.Start), s.Gap(8), s.Padding(9, 11), s.Background(s.Palette.Warning.Alpha(0.14)),
					s.BorderWidth(1), s.BorderColor(s.Palette.Warning.Alpha(0.5)), rounded).Children(func() {
					ui.Text(tr(caution)).
						Style(s.Grow(1), s.MinWidth(0))
				})
				ui.Row().Style(s.Align(s.Center), s.Gap(12), s.Justify(s.End)).Children(func() {
					dialogSecondaryButton(tr("Not now")).OnClick(handler(closeModal))
					navPrimaryButton(tr(confirm)).OnClick(handler(func() {
						closeModal()
						a.applySafetyJournal(a.safetyJournalAsked)
					}))
				})
			})
		})
	})
}

// safetyJournalLevel is the window's current choice.
func (a *app) safetyJournalLevel() repository.SafetyLevel { return a.settings.safetyLevel() }

// safetyLevels are the choices in the order the control shows them.
var safetyLevels = []struct {
	level      repository.SafetyLevel
	name, hint string
}{
	{repository.SafetyOff, "Off", "Nothing is saved. Discarded changes are gone."},
	{repository.SafetyEssential, "Essential", "Saves the steps where work is easiest to lose: staging, discarded changes, hard reset, Continue, Skip and Abort."},
	{repository.SafetyFull, "Full", "Also saves a recovery point before most actions. Can be very slow in large repositories."},
}

// safetyJournalControl is the three-part choice of the journal's level.
func (a *app) safetyJournalControl() {
	ui.Row().Role(ui.RoleRadioGroup).Label(tr("Safety journal")).Style(s.Padding(3), s.Gap(2), s.NoShrink(true),
		s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Background(s.Palette.Surface.Alpha(0.6)),
		themed(func(t *ui.Theme) s.Attr { return s.Radius(chromeRadius(t.Radius + 3)) })).Children(func() {
		for _, choice := range safetyLevels {
			on := func() bool { trackUI(); return a.safetyJournalLevel() == choice.level }
			segment := navButtonBase().Role(ui.RoleRadio).Checked(liveBool(on)).
				Label(trf("Safety journal: %s", tr(choice.name))).Tooltip(tr(choice.hint))
			segment.Style(s.Padding(4, 12), s.Align(s.Center), s.Justify(s.Center), restyled(func(t *ui.Theme) s.Attr {
				if !on() {
					return s.Of(s.Radius(chromeRadius(t.Radius+1)), s.TextColor(t.TextMuted), s.Hover(s.Background(t.SurfaceHover)))
				}
				color := safetyLevelColor(t, choice.level)
				return s.Of(s.Radius(chromeRadius(t.Radius+1)), s.Background(color.Alpha(0.2)), s.TextColor(color), s.FontWeight(s.Bold))
			}))
			segment.OnClick(handler(func() { a.setSafetyJournal(choice.level) }))
			segment.Children(func() { ui.Text(tr(choice.name)).Style(s.SingleLine(true)) })
		}
	})
}

// safetyJournalSetting is the Behavior page's choice of the journal's level:
// the three side by side in a column, each saying what it saves.
func (a *app) safetyJournalSetting() {
	ui.Column().Role(ui.RoleRadioGroup).Label(tr("Safety journal")).Style(s.Gap(6)).Children(func() {
		revealSetting(ui.Text(tr("Safety journal")).Style(s.FontWeight(s.Bold)), "Safety journal")
		settingsNote(tr("Save a recovery point before actions so they can be undone"), 1)
		for _, choice := range safetyLevels {
			a.safetyJournalCard(choice.level, choice.name, choice.hint)
		}
	})
}

// safetyJournalCard is one level on the Behavior page.
func (a *app) safetyJournalCard(level repository.SafetyLevel, name, hint string) {
	on := func() bool { trackUI(); return a.safetyJournalLevel() == level }
	card := navButtonBase().Role(ui.RoleRadio).Checked(liveBool(on)).Label(trf("Safety journal: %s", tr(name)))
	card.Style(s.Width(s.Fill), s.MaxWidth(520), s.Direction(s.Vertical), s.Align(s.Start), s.Gap(3), s.Padding(9, 12), s.BorderWidth(1),
		restyled(func(t *ui.Theme) s.Attr {
			if !on() {
				return s.Of(s.Radius(t.Radius), s.BorderColor(t.Border), s.Hover(s.Background(t.SurfaceHover)))
			}
			color := safetyLevelColor(t, level)
			return s.Of(s.Radius(t.Radius), s.BorderColor(color), s.Background(color.Alpha(0.12)))
		}))
	card.OnClick(handler(func() { a.setSafetyJournal(level) }))
	card.Children(func() {
		ui.Text(tr(name)).Style(s.FontWeight(s.Bold))
		ui.Text(tr(hint)).Style(s.TextColor(s.Palette.TextMuted), smallText(1))
	})
}

// safetyLevelColor marks the chosen level. Off is the warning color: nothing is
// protected.
func safetyLevelColor(t *ui.Theme, level repository.SafetyLevel) s.Color {
	if level == repository.SafetyOff {
		return t.Warning
	}
	return t.Accent
}

// safetyJournalToggle is the choice at the foot of the Safety Journal's list,
// whose tooltips say what each level saves.
func (a *app) safetyJournalToggle() {
	ui.Row().Style(s.Align(s.Center), s.Gap(10), s.Wrap(true), s.NoShrink(true)).Children(func() {
		ui.Text(tr("Mode"))
		a.safetyJournalControl()
	})
}

// safetyJournalHeaderButton is the Changes header's control of the journal. It
// shows the level at a glance and opens a menu of the three: a click that
// cycled through them could turn the journal off by accident.
func (a *app) safetyJournalHeaderButton() {
	ui.DynamicOn(live(a.safetyJournalLevel), func(level repository.SafetyLevel) {
		button := navButtonBase()
		barMember(button)
		button.Label(tr("Safety journal")).Checked(level != repository.SafetyOff)
		button.Style(iconButtonSize(), iconFrame(), classicBevel(true), themed(func(t *ui.Theme) s.Attr {
			if currentChrome().square {
				return s.Radius(0)
			}
			return s.Radius(t.Radius)
		}))
		// Both levels that save something are filled, as every switch of the bar
		// is while it is on. The tooltip and the menu tell them apart.
		color := s.Palette.AccentText
		title := tr("Safety journal: essential")
		switch level {
		case repository.SafetyOff:
			// Greyed out, so the bar shows at a glance that nothing is saved.
			color = s.Palette.TextMuted.Alpha(0.4)
			title = tr("Safety journal is off")
		case repository.SafetyFull:
			title = tr("Safety journal: full")
		}
		if level == repository.SafetyOff {
			button.Style(s.Hover(s.Background(s.Palette.SurfaceHover)))
		} else {
			button.Style(selectedButtonLook(func() bool { return true }))
		}
		button.Children(func() { ui.Icon(softResetIcon).Style(s.FontSize(15), s.TextColor(color)) })
		body := ""
		for _, choice := range safetyLevels {
			if choice.level == level {
				body = tr(choice.hint)
			}
		}
		richTooltip(button, richTip{Title: title, Body: body})
		button.PopoverMenuButton(safeEvent(a.safetyJournalMenu))
	})
}

func (a *app) safetyJournalMenu(m *ui.Menu) {
	for _, choice := range safetyLevels {
		m.Item(tr(choice.name)).Tooltip(tr(choice.hint)).Checked(a.safetyJournalLevel() == choice.level).
			OnClick(handler(func() { a.setSafetyJournal(choice.level) }))
	}
}

// safetyJournalNotice warns while nothing is being saved.
func (a *app) safetyJournalNotice() {
	ui.Show(live(func() bool { return a.safetyJournalLevel() == repository.SafetyOff }), func() {
		color := s.Palette.Warning
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(10), s.Padding(9, 12), s.NoShrink(true),
			s.Background(color.Alpha(0.12)), s.BorderWidth(1), s.BorderColor(color.Alpha(0.45)),
			themed(func(t *ui.Theme) s.Attr { return s.Radius(t.Radius) })).Children(func() {
			ui.Icon(softResetIcon).Style(s.FontSize(15), s.TextColor(color), s.NoShrink(true))
			ui.Text(tr("The safety journal is off. Nothing new is saved: Ctrl+Z will not undo staging or discarded changes, and a hard reset cannot be recovered.")).
				Style(smallText(1), s.Grow(1), s.MinWidth(0))
		})
	})
}

// journalStatusColor is the dot that leads a journal card: what the entry
// means at a glance.
func journalStatusColor(theme *ui.Theme, record repository.OperationRecord) s.Color {
	switch {
	case record.CanUndo():
		return theme.Success
	case record.Status == repository.OperationFailed:
		return theme.Danger
	case record.Status == repository.OperationInterrupted || record.Status == repository.OperationPending ||
		record.UndoStartedAt != 0:
		return theme.Warning
	}
	return theme.TextMuted
}
