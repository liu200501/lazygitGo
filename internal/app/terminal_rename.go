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
	a.term.renamingSpace = false
	a.term.renameName = ""
}

func (a *app) beginTerminalRename() {
	name := normalizedTerminalName(a.term.renameName)
	if a.term.renamingSpace {
		a.closeTerminalRename()
		if a.renameSpace != nil {
			a.renameSpace(name)
		}
		return
	}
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
	modalOverlay(a.terminalRenameOpen, a.terminalRenameDialog)
}

func (a *app) terminalRenameOpen() bool {
	return a.term.renamingSpace || a.terminalRenameTarget() != nil
}

// renameSpace opens the form for a workspace's name, on its own panel.
func (st *terminalsState) renameSpace(root string) {
	st.selected = root
	st.shell.syncTerminals()
	if space := st.space(root); space != nil && !space.general() && space.tab != nil {
		a := space.tab.app
		a.closeTerminalRename()
		a.term.renamingSpace, a.term.renameName = true, space.title()
	}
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
	title, hint, label, placeholder := "Rename terminal", "Give this terminal a name of its own.", "Terminal name", ""
	note := "This only changes the terminal tab label; the shell and its working directory are unchanged."
	if a.term.renamingSpace {
		title, hint, label = "Rename workspace", "Give this workspace a name of its own.", "Workspace name"
		note = "This only changes the name on this page; the terminals and their folders are unchanged."
		if placeholder = tr("Workspace"); a.term.freeDir != "" {
			placeholder = repoName(a.term.freeDir)
		}
	} else if session := a.terminalRenameTarget(); session != nil {
		defaultSession := *session
		defaultSession.name = ""
		placeholder = terminalSessionLabel(&defaultSession)
	} else {
		return
	}
	muted := s.Of(s.TextColor(s.Palette.TextMuted), smallText(1))
	back := modalBackdrop()
	modalEnter(back)
	a.registerTerminalModalShortcuts(back)
	back.OverlayShortcut(0, ui.KeyEscape, handler(a.closeTerminalRename))
	back.Children(func() {
		panel := ui.Column().Role(ui.RoleDialog).Label(tr(title)).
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
					ui.Text(tr(title)).Style(s.FontSize(17), s.FontWeight(s.Bold))
					ui.Text(tr(hint)).Style(muted)
				})
				iconButton("Close rename form", "Escape", closeIcon, nil, a.closeTerminalRename)
			})
			ui.Column().Style(s.Gap(4)).Children(func() {
				ui.Text(tr(label)).Style(muted)
				input := textInput(bind(&a.term.renameName))
				recordedField(input.Element).Label(tr(label))
				input.Placeholder(placeholder).AutoFocus()
				input.OnSubmit(handler(a.beginTerminalRename))
			})
			ui.Text(tr(note)).Style(muted)
			ui.Row().Style(s.Align(s.Center), s.Gap(12)).Children(func() {
				ui.Text(trf("Up to %d characters. Leave it empty to show the default name again.", terminalNameLimit)).
					Style(muted, s.Grow(1))
				dialogSecondaryButton(tr("Cancel")).OnClick(handler(a.closeTerminalRename))
				navPrimaryButton(tr("Save")).Label(tr("Save name")).OnClick(handler(a.beginTerminalRename))
			})
		})
	})
}
