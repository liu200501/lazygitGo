package app

import (
	"io"
	"net"
	"strings"
	"testing"

	"github.com/egoist/mygo/plugins/terminal"
	"github.com/egoist/mygo/ui"
)

// copyText is a terminal's rows for copy mode, 4 of them on show.
type copyText struct {
	rows []string
	top  int
	cols int
}

func (c *copyText) Viewport() terminal.Viewport {
	return terminal.Viewport{Top: c.top, Rows: 4, Cols: c.cols, Total: len(c.rows)}
}

func (c *copyText) RowText(y int) string {
	if c.top+y < len(c.rows) {
		return c.rows[c.top+y]
	}
	return ""
}

func (c *copyText) ScrollToRow(row int) { c.top = max(min(row, len(c.rows)-4), 0) }

func copyKeys(m *copyMode, keys string) (last copyOutcome) {
	named := map[rune]boundKey{'^': {ui.Shift, ui.Key6}, '$': {ui.Shift, ui.Key4}, '{': {ui.Shift, ui.KeyBracketLeft}, '}': {ui.Shift, ui.KeyBracketRight}, '0': {0, ui.Key0},
		'<': {0, ui.KeyEscape}, 'u': {ui.Ctrl, ui.KeyU}, '/': {0, ui.KeySlash}, '?': {ui.Shift, ui.KeySlash}}
	for _, r := range keys {
		key, ok := named[r]
		if !ok && r >= 'a' {
			key = boundKey{0, ui.KeyA + ui.Key(r-'a')}
		} else if !ok {
			key = boundKey{ui.Shift, ui.KeyA + ui.Key(r-'A')}
		}
		m.read = nil
		last = m.key(key.mods, key.key)
		m.show()
	}
	return last
}

func TestCopyModeMovesAndSelects(t *testing.T) {
	text := func() *copyText {
		return &copyText{cols: 20, top: 6, rows: []string{"first line", "", "go test ./...", "ok  pkg/中文 0.1s", "", "a very long row goes", "on here", "x := foo(bar, 1)", "", "$ end"}}
	}
	for _, c := range []struct{ keys, want string }{
		{"gvey", "first"},
		{"gjjwvey", "test"},
		{"gjjjwvly", "pk"},
		{"gjjjwwwvly", "中文"},
		{"gjjj$vby", "1s"},
		{"gjjjjjVjy", "a very long row goeson here\n"},
		{"gjy", ""},
		{"gjjy", "go test ./..."},
		{"Gvkky", "x := foo(bar, 1)\n\n$"},
		{"gv<y", "first line"},
	} {
		m := newCopyMode(text(), 9)
		if got := copyKeys(m, c.keys); got != copyTakes {
			t.Errorf("%s ended with %v", c.keys, got)
		}
		if got := m.text(); got != c.want {
			t.Errorf("%s copies %q, not %q", c.keys, got, c.want)
		}
	}
	if m := newCopyMode(text(), 9); copyKeys(m, "<") != copyLeaves || copyKeys(m, "q") != copyLeaves || m.key(ui.Ctrl|ui.Shift, ui.KeyT) != copyPasses {
		t.Error("the keys to leave do not")
	}
}

func TestCopyModeSearches(t *testing.T) {
	rows := &copyText{cols: 20, rows: strings.Split("Error one\nb error two error\nc\nd\ne\nf\nERROR", "\n")}
	m := newCopyMode(rows, 0)
	if copyKeys(m, "/"); !m.asking || m.back {
		t.Fatal("no search is asked for")
	}
	m.asking, m.query = false, "error"
	for i, want := range []copyPoint{{1, 2}, {1, 12}, {6, 0}, {0, 0}} {
		if copyKeys(m, "n"); m.copyPoint != want {
			t.Errorf("%d: at %v, not %v", i, m.copyPoint, want)
		}
	}
	if copyKeys(m, "NN"); m.copyPoint != (copyPoint{1, 12}) || rows.top > 1 || rows.top+4 <= 1 {
		t.Errorf("back at %v, showing from %d", m.copyPoint, rows.top)
	}
	m.query = "Error"
	if copyKeys(m, "n"); m.copyPoint != (copyPoint{0, 0}) {
		t.Errorf("with a capital at %v", m.copyPoint)
	}
	m.query = "nothing"
	if copyKeys(m, "n"); !m.lost || m.copyPoint != (copyPoint{0, 0}) {
		t.Errorf("lost %v at %v", m.lost, m.copyPoint)
	}
}

// pipeTerminals has every shell be a terminal that says nothing.
func pipeTerminals(t *testing.T) {
	t.Helper()
	before := newTerminal
	newTerminal = func(terminal.Options) (*terminal.Terminal, error) {
		ours, theirs := net.Pipe()
		t.Cleanup(func() { ours.Close() })
		go func() { _, _ = io.Copy(io.Discard, ours) }()
		return terminal.New(terminal.Options{Conn: theirs})
	}
	t.Cleanup(func() { newTerminal = before })
}

// The prefix opens, moves and copies in a real window, and twice it is the
// shell's.
func TestPrefixKey(t *testing.T) {
	pipeTerminals(t)
	h := menuTestApp(t)
	a := h.app
	press := func(mods ui.Modifiers, key ui.Key) bool {
		t.Helper()
		taken := a.terminalModeKey(a.activeTerminal().id, mods, key)
		h.settle(t)
		h.refresh()
		return taken
	}
	a.openTerminal()
	h.waitFor(t, "the terminal", func() bool { return a.activeTerminal() != nil && a.activeTerminal().pane != nil })
	h.settle(t)
	h.refresh()
	if press(ui.Ctrl, ui.KeyB) {
		t.Fatal("the prefix works without being chosen")
	}
	a.settings.TerminalPrefix = "ctrl+b"
	first := a.activeTerminal().id
	if !press(ui.Ctrl, ui.KeyB) || !press(0, ui.KeyV) || a.terminalGroupSize(a.activeTerminalGroup()) != 2 {
		t.Fatal("v does not split")
	}
	if press(ui.Ctrl, ui.KeyB); !press(0, ui.KeyH) || a.activeTerminal().id != first {
		t.Fatal("h does not go left")
	}
	press(ui.Ctrl, ui.KeyB)
	press(0, ui.KeyR)
	if press(0, ui.KeyL); a.term.layout.percent <= 50 || a.term.prefix != prefixResizes {
		t.Errorf("resized to %v", a.term.layout.percent)
	}
	press(0, ui.KeyEscape)
	press(ui.Ctrl, ui.KeyB)
	press(ui.Shift, ui.KeySlash)
	t.Cleanup(func() { currentLanguage = defaultLanguage })
	a.settings.Language = "zh-Hans"
	h.finishFrames()
	h.identityShot(t, "prefix-help")
	if a.term.prefix != prefixHelps || !press(0, ui.KeyC) || len(a.terminalGroups()) != 2 {
		t.Errorf("after the list: %v, %d tabs", a.term.prefix, len(a.terminalGroups()))
	}
	press(ui.Ctrl, ui.KeyB)
	if press(0, ui.Key1); a.activeTerminalGroup() != a.terminalGroups()[0] {
		t.Error("1 is not the first tab")
	}
	press(ui.Ctrl, ui.KeyB)
	if press(ui.Ctrl, ui.KeyB) || a.term.prefix != prefixIdle {
		t.Error("twice does not reach the shell")
	}
	done := ""
	a.terminalPrefixDoes = func(name string) { done = name }
	press(ui.Ctrl, ui.KeyB)
	press(0, ui.KeyUnknown)
	if press(ui.Shift, ui.KeyN); done != "workspace-new" {
		t.Errorf("N does %q", done)
	}
}

// Copy mode draws over a real terminal, and what it copies is on the clipboard.
func TestCopyModeInATerminal(t *testing.T) {
	h := menuTestApp(t)
	a := h.app
	t.Cleanup(func() { currentLanguage = defaultLanguage })
	a.settings.Language = "zh-Hans"
	pipeTerminals(t)
	a.openTerminal()
	h.settle(t)
	h.refresh()
	h.finishFrames()
	pane := a.activeTerminal().pane
	if pane == nil {
		t.Skip("no terminal can be made here")
	}
	pane.Feed([]byte("$ go test ./...\r\nok  pkg/one 0.1s\r\nok  pkg/two 0.2s\r\n$ "))
	id := a.activeTerminal().id
	a.startCopyMode(id)
	for _, key := range []ui.Key{ui.KeyK, ui.KeyV, ui.KeyK, ui.KeyW} {
		if !a.terminalModeKey(id, 0, key) {
			t.Fatalf("%v goes to the shell", key)
		}
	}
	h.refresh()
	h.finishFrames()
	h.identityShot(t, "copy-mode")
	if !a.terminalModeKey(id, 0, ui.KeyY) || a.activeTerminal().copying != nil {
		t.Fatal("y does not copy and leave")
	}
	if got := h.tester.Clipboard(); got != "pkg/one 0.1s\no" {
		t.Errorf("copied %q", got)
	}
}
