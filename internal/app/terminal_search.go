package app

import (
	"fmt"

	"github.com/egoist/mygo/plugins/terminal"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// terminalSearchMods is what is held with F to search a shell. Ctrl+F belongs to
// what runs in it: vim pages down with it and shells move the cursor. Where the
// command key is Ctrl itself, Shift tells the two apart.
func terminalSearchMods() ui.Modifiers {
	if ui.Cmd != ui.Ctrl {
		return ui.Cmd
	}
	return ui.Ctrl | ui.Shift
}

func terminalSearchChord() string {
	if ui.Cmd != ui.Ctrl {
		return "Cmd+F"
	}
	return "Ctrl+Shift+F"
}

// openTerminalSearch reveals and focuses only the active shell's find bar.
// The handle lives in the session, so a split or a drag cannot redirect focus.
func (a *app) openTerminalSearch() {
	if session := a.activeTerminal(); session != nil {
		a.openTerminalSearchByID(session.id)
	}
}

// openTerminalSearchByID makes the clicked card's search independent of which
// shell was active before the pointer reached its toolbar.
func (a *app) openTerminalSearchByID(id uint64) {
	index, session := a.terminalSessionByID(id)
	if session == nil || session.pane == nil {
		return
	}
	a.term.active = index
	session.searchOpen = true
	session.searchHandle.Focus()
}

// closeActiveTerminalSearch ends only the active search and gives the keyboard
// back to its shell. Other cards retain their queries and highlighted matches.
func (a *app) closeActiveTerminalSearch() {
	session := a.activeTerminal()
	if session == nil || !session.searchOpen {
		return
	}
	a.closeTerminalSearch(session.id)
}

func (a *app) closeTerminalSearch(id uint64) {
	index, session := a.terminalSessionByID(id)
	if session == nil || !session.searchOpen {
		return
	}
	a.endTerminalSearch(session)
	a.term.active = index
	if handle := a.keyboardHandles[fmt.Sprintf("terminal-%d", id)]; handle != nil {
		handle.Focus()
	}
}

func (a *app) endTerminalSearch(session *terminalSessionState) {
	if session.pane != nil {
		session.pane.EndSearch()
	}
	session.searchOpen = false
	session.searchText = ""
	session.searchStatus = terminal.SearchStatus{}
}

func (a *app) navigateTerminalSearch(direction int) {
	session := a.activeTerminal()
	if session == nil || session.pane == nil || !session.searchOpen {
		return
	}
	if direction < 0 {
		session.pane.SearchPrevious()
	} else {
		session.pane.SearchNext()
	}
}

// terminalSearchView shows one session's find controls above its terminal
// while its search is open.
func (a *app) terminalSearchView(id uint64) {
	session := func() *terminalSessionState {
		_, session := a.terminalSessionByID(id)
		return session
	}
	ui.Show(liveBool(func() bool {
		current := session()
		return current != nil && current.searchOpen && current.pane != nil
	}), func() { a.terminalSearchBar(id) })
}

func (a *app) terminalSearchBar(id uint64) {
	index, session := a.terminalSessionByID(id)
	if session == nil || session.pane == nil {
		return
	}
	pane := session.pane
	status := func() terminal.SearchStatus {
		if _, current := a.terminalSessionByID(id); current != nil {
			return current.searchStatus
		}
		return terminal.SearchStatus{}
	}
	query := func() string {
		if _, current := a.terminalSessionByID(id); current != nil {
			return current.searchText
		}
		return ""
	}
	ui.Row().Style(s.Align(s.Center), s.Gap(6), s.Padding(2, 4)).Label(tr("Terminal search")).Children(func() {
		input := searchField(bindFunc(query, func(text string) {
			if _, current := a.terminalSessionByID(id); current != nil {
				current.searchText = text
				pane.Search(text)
			}
		}))
		recordedField(input.Element).Label(tr("Search terminal scrollback")).Style(s.Grow(1)).Ref(&session.searchHandle)
		input.Placeholder(tr("Search scrollback")).OnSubmit(handler(pane.SearchNext))
		if index == a.term.active {
			input.AutoFocus()
		}
		input.OnShortcut(ui.Shift, ui.KeyEnter, handler(pane.SearchPrevious))
		input.OnShortcut(0, ui.KeyEscape, handler(func() { a.closeTerminalSearch(id) }))
		const (
			noQuery = iota
			searching
			noMatches
			matches
		)
		ui.DynamicOn(live(func() int {
			switch found := status(); {
			case query() == "":
				return noQuery
			case found.Searching && found.Total == 0:
				return searching
			case found.Total == 0:
				return noMatches
			}
			return matches
		}), func(state int) {
			switch state {
			case searching:
				ui.Text(tr("Searching…")).Style(s.TextColor(s.Palette.TextMuted), s.SingleLine(true))
			case noMatches:
				ui.Text(tr("No matches")).Style(s.TextColor(s.Palette.TextMuted), s.SingleLine(true))
			case matches:
				pillBadge(live(func() string { return fmt.Sprintf("%d / %d", status().Selected, status().Total) }))
			}
		})
		none := func() bool { return status().Total == 0 }
		flatIconButton("Previous terminal search result", "Shift+F3", chevronUpIcon, 13, 3, none, pane.SearchPrevious).
			Tooltip(func() string { return "Shift+F3 / Shift+Enter" })
		flatIconButton("Next terminal search result", "F3 / Enter", chevronDownIcon, 13, 3, none, pane.SearchNext)
		flatIconButton("Close terminal search", "Escape", closeIcon, 13, 3, nil, func() { a.closeTerminalSearch(id) })
	})
}
