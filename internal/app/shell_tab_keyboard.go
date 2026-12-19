package app

import "github.com/egoist/mygo/ui"

// The window's tab strip joins the page's keyboard travel: Up from the page's
// top row of buttons focuses the open tab's pill, Left and Right move along the
// pills (Enter or Space opens the one focused), and Down goes back to the page
// button Up left.

// tabHandle is the element of tab t's pill.
func (s *shell) tabHandle(t *tab) *ui.Element {
	if s.tabFocus == nil {
		s.tabFocus = map[*tab]*ui.Element{}
	}
	h := s.tabFocus[t]
	if h == nil {
		h = &ui.Element{}
		s.tabFocus[t] = h
	}
	return h
}

// focusTabPill moves the focus from page a's button up to the open tab's pill.
func (s *shell) focusTabPill(a *app, button int) {
	t := s.activeTab()
	if t == nil || t.app != a {
		return
	}
	s.tabReturn, s.tabReturnApp = button, a
	s.tabHandle(t).Focus()
}

// tabKeyboard notes a pill's element and gives it the strip's arrows.
func (s *shell) tabKeyboard(pill ui.Element, t *tab) {
	handle := s.tabHandle(t)
	*handle = pill
	ui.OnCleanup(safeEvent0(func() {
		if *handle == pill {
			delete(s.tabFocus, t)
		}
	}))
	move := func(delta int) func() {
		return func() {
			at := s.indexOf(t)
			if at < 0 || len(s.tabs) == 0 {
				return
			}
			s.tabHandle(s.tabs[(at+delta+len(s.tabs))%len(s.tabs)]).Focus()
		}
	}
	s.onElementShortcut(pill, 0, ui.KeyLeft, shortcut("tabs/focus-previous", "Left", tr("Move to the previous tab")), move(-1))
	s.onElementShortcut(pill, 0, ui.KeyRight, shortcut("tabs/focus-next", "Right", tr("Move to the next tab")), move(1))
	s.onElementShortcut(pill, 0, ui.KeyDown, shortcut("tabs/back-to-page", "Down", tr("Move down into the page")), func() {
		a := s.activeApp()
		if a == nil {
			return
		}
		a.layoutKeys()
		// The button Up left, unless Enter opened another tab meanwhile.
		if a == s.tabReturnApp && s.tabReturn >= 0 && a.focusButton(s.tabReturn, 0) {
			return
		}
		a.keyboardFocusVisible = true
		if a == s.tabReturnApp && s.tabReturn < 0 && a.chromeReturnPane != "" {
			a.focusPane(a.chromeReturnPane)
		} else if pane := a.primaryKeyboardPane(); pane != "" {
			a.focusPane(pane)
		}
	})
}
