package app

import "github.com/egoist/mygo/plugins/terminal"

// The commands for agents name a terminal by its ID, which so comes to be in the
// text of terminals. A click with Cmd or Ctrl on one shows that terminal.

// terminalIDLength is that of an ID: 16 digits and letters from a to f.
const terminalIDLength = 16

// addressIn is the ID around a character of a line, where one is, as a word of
// its own.
func addressIn(line []rune, at int) (from, to int, ok bool) {
	part := func(i int) bool {
		if i < 0 || i >= len(line) {
			return false
		}
		r := line[i]
		return r >= '0' && r <= '9' || r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r == '_'
	}
	if !part(at) {
		return 0, 0, false
	}
	for from = at; part(from - 1); from-- {
	}
	for to = at + 1; part(to); to++ {
	}
	if to-from != terminalIDLength {
		return 0, 0, false
	}
	for _, r := range line[from:to] {
		if !(r >= '0' && r <= '9' || r >= 'a' && r <= 'f') {
			return 0, 0, false
		}
	}
	return from, to, true
}

// terminalAddressAt is terminal.Options.LinkAt.
func (a *app) terminalAddressAt(screen terminal.LinkScreen, col, row int) (terminal.Link, bool) {
	if a.terminalAddress == nil {
		return terminal.Link{}, false
	}
	text, cols := screen.RowText(row)
	line, at := []rune(text), -1
	for i, c := range cols {
		if c <= col {
			at = i
		}
	}
	from, to, ok := addressIn(line, at)
	if !ok || !a.terminalAddress(string(line[from:to]), false) {
		return terminal.Link{}, false
	}
	return terminal.Link{Text: string(line[from:to]), Path: true,
		Spans: []terminal.LinkSpan{{Row: row, Col0: cols[from], Col1: cols[to-1] + 1}}}, true
}

// terminalAddress says that a terminal with the ID runs. show has it over the
// Terminals page, or goes to it where that page is not.
func (s *shell) terminalAddress(id string, show bool) bool {
	if len(id) != terminalIDLength {
		return false
	}
	st := &s.terminals
	if !show {
		for _, info := range st.running {
			if info.ID == id {
				return true
			}
		}
		return false
	}
	for _, entry := range st.shellEntries() {
		if entry.ref.ID != id {
			continue
		}
		s.request(func() {
			switch {
			case !s.activeTab().isTerminals():
				s.goToTerminal(entry.key)
			case st.peeksAt(entry):
			case st.onPage(entry) || !st.startPeek(entry):
				st.showAgent(entry.key)
			}
		})
		return true
	}
	return false
}
