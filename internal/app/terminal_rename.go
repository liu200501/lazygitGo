package app

import (
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

const terminalNameLimit = 80

func (a *app) openTerminalRename(id uint64) {
	_, session := a.terminalSessionByID(id)
	if session == nil {
		return
	}
	a.term.renameID = id
	a.term.renameGroup = 0
	a.term.renameName = session.name
}

func (a *app) openTerminalGroupRename(group uint64) {
	if a.terminalGroupSession(group) == nil {
		return
	}
	a.term.renameID = 0
	a.term.renameGroup = group
	a.term.renameName = a.term.groupNames[group]
}

func (a *app) closeTerminalRename() {
	a.term.renameID = 0
	a.term.renameGroup = 0
	a.term.renameName = ""
}

func (a *app) beginTerminalRename() {
	name := normalizedTerminalName(a.term.renameName)
	if group := a.term.renameGroup; group != 0 {
		if a.terminalGroupSession(group) == nil {
			a.closeTerminalRename()
			return
		}
		if name == "" {
			delete(a.term.groupNames, group)
		} else {
			if a.term.groupNames == nil {
				a.term.groupNames = make(map[uint64]string)
			}
			a.term.groupNames[group] = name
		}
		a.closeTerminalRename()
		a.saveKeptTerminals()
		return
	}
	_, session := a.terminalSessionByID(a.term.renameID)
	if session == nil {
		a.closeTerminalRename()
		return
	}
	session.name = name
	a.closeTerminalRename()
	a.saveKeptTerminals()
}

func normalizedTerminalName(value string) string {
	name := strings.TrimSpace(value)
	runes := []rune(name)
	if len(runes) > terminalNameLimit {
		name = string(runes[:terminalNameLimit])
	}
	return name
}

// terminalRenameModal changes only the card's label. The shell process, its
// OSC title and its working directory remain independent of this name.
func (a *app) terminalRenameModal() {
	modalOverlay(func() bool { return a.terminalRenameTarget() != nil }, a.terminalRenameDialog)
}

// terminalRenameTarget is the shell the rename form is about, nil while the
// form is closed.
func (a *app) terminalRenameTarget() *terminalSessionState {
	if a.term.renameGroup != 0 {
		return a.terminalGroupSession(a.term.renameGroup)
	}
	_, session := a.terminalSessionByID(a.term.renameID)
	return session
}

func (a *app) terminalRenameDialog() {
	session := a.terminalRenameTarget()
	if session == nil {
		return
	}
	defaultSession := *session
	defaultSession.name = ""
	placeholder := terminalSessionLabel(&defaultSession)
	muted := s.Of(s.TextColor(s.Palette.TextMuted), smallText(1))
	back := modalBackdrop()
	modalEnter(back)
	a.registerTerminalModalShortcuts(back)
	back.OverlayShortcut(0, ui.KeyEscape, handler(a.closeTerminalRename))
	back.Children(func() {
		panel := ui.Column().Role(ui.RoleDialog).Label(tr("Rename terminal")).
			Style(s.Width(440), s.MaxWidth(s.Percent(92)), s.Padding(22), s.Gap(16),
				s.Background(s.Palette.Background), s.BorderWidth(1), s.BorderColor(s.Palette.Border),
				themed(func(t *ui.Theme) s.Attr { return s.Radius(chromeRadius(t.Radius + 4)) }))
		panel.OnPressOutside(handler(a.closeTerminalRename))
		panel.Children(func() {
			ui.Row().Style(s.Align(s.Center), s.Gap(10)).Children(func() {
				ui.Box().Style(s.Width(34), s.Height(34), cornerRadius(9), s.Align(s.Center), s.Justify(s.Center),
					s.Background(s.Palette.Accent.Alpha(0.14))).Children(func() {
					ui.Icon(editIcon).Style(s.FontSize(18), s.TextColor(s.Palette.Accent))
				})
				ui.Column().Style(s.Gap(2), s.Grow(1)).Children(func() {
					ui.Text(tr("Rename terminal")).Style(s.FontSize(17), s.FontWeight(s.Bold))
					ui.Text(tr("Give this terminal a name of its own.")).Style(muted)
				})
				iconButton("Close rename form", "Escape", closeIcon, nil, a.closeTerminalRename)
			})
			ui.Column().Style(s.Gap(4)).Children(func() {
				ui.Text(tr("Terminal name")).Style(muted)
				input := textInput(bind(&a.term.renameName))
				recordedField(input.Element).Label(tr("Terminal name"))
				input.Placeholder(placeholder).AutoFocus()
				input.OnSubmit(handler(a.beginTerminalRename))
			})
			ui.Text(tr("This only changes the terminal tab label; the shell and its working directory are unchanged.")).Style(muted)
			ui.Row().Style(s.Align(s.Center), s.Gap(12)).Children(func() {
				ui.Text(trf("Up to %d characters. Leave it empty to show the default name again.", terminalNameLimit)).
					Style(muted, s.Grow(1))
				dialogSecondaryButton(tr("Cancel")).OnClick(handler(a.closeTerminalRename))
				navPrimaryButton(tr("Save")).Label(tr("Save name")).OnClick(handler(a.beginTerminalRename))
			})
		})
	})
}
