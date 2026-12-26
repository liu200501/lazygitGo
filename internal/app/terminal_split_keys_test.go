package app

import (
	"fmt"
	"slices"
	"testing"

	"github.com/egoist/mygo/plugins/terminal"
	"github.com/egoist/mygo/ui"
)

// splitLayout is 1 on the left, and on the right 2 above 3 beside 4.
func splitLayout() *terminalLayoutNode {
	leaf := func(id uint64) *terminalLayoutNode { return &terminalLayoutNode{sessionID: id} }
	return &terminalLayoutNode{percent: 50, first: leaf(1), second: &terminalLayoutNode{below: true, percent: 40,
		first: leaf(2), second: &terminalLayoutNode{percent: 50, first: leaf(3), second: leaf(4)}}}
}

func TestSplitNeighbours(t *testing.T) {
	layout := splitLayout()
	for _, test := range []struct {
		from uint64
		way  splitDirection
		want uint64
	}{
		{1, splitRight, 3}, {1, splitLeft, 0}, {1, splitUp, 0}, {2, splitLeft, 1}, {2, splitDown, 3}, {3, splitRight, 4},
		{3, splitUp, 2}, {4, splitUp, 2}, {4, splitLeft, 3}, {4, splitRight, 0}, {9, splitLeft, 0},
	} {
		if got := layout.beside(test.from, test.way); got != test.want {
			t.Errorf("from %d way %d: %d, want %d", test.from, test.way, got, test.want)
		}
	}
	if got := layout.divider(4, false); got != layout.second.second {
		t.Errorf("4's divider sideways is %+v", got)
	}
	if got := layout.divider(2, false); got != layout {
		t.Errorf("2's divider sideways is %+v", got)
	}
	if got := layout.divider(1, true); got != nil {
		t.Errorf("1 has a divider %+v", got)
	}
}

func TestSplitKeysMoveResizeAndSwap(t *testing.T) {
	h := menuTestApp(t)
	a := h.app
	a.term.sessions = []terminalSessionState{{id: 1, groupID: 1}, {id: 2, groupID: 1}, {id: 3, groupID: 1}, {id: 4, groupID: 1}}
	a.term.layout, a.term.panelOpen = splitLayout(), true
	active := func(want uint64) {
		t.Helper()
		if got := a.activeTerminal().id; got != want {
			t.Fatalf("active is %d, want %d", got, want)
		}
	}
	a.focusSplit(splitRight)
	active(3)
	a.resizeSplit(splitLeft)
	if got := a.term.layout.second.second.percent; got != 45 {
		t.Fatalf("resized to %v", got)
	}
	a.swapSplit(1)
	active(3)
	right := a.term.layout.second.second
	if right.first.sessionID != 4 || right.second.sessionID != 3 {
		t.Fatalf("swapped to %+v %+v", right.first, right.second)
	}
	a.swapSplit(1) // around to the first
	active(3)
	if a.term.layout.first.sessionID != 3 || right.second.sessionID != 1 {
		t.Fatal("the last one does not swap with the first")
	}
	for range 30 {
		a.resizeSplit(splitRight)
	}
	if a.term.layout.percent != 90 {
		t.Fatalf("resized to %v", a.term.layout.percent)
	}
}

// The keys of a shell go to it and not to the window's tabs, and the terminal's
// own open, change and close its tabs.
func TestKeysInATerminal(t *testing.T) {
	peers := make(chan monitoredTerminalPeer, 4)
	original := newTerminal
	newTerminal = func(options terminal.Options) (*terminal.Terminal, error) {
		return newMonitoredTerminal(options, peers)
	}
	t.Cleanup(func() { newTerminal = original })
	h := menuTestApp(t)
	a := h.app
	started := func() bool { return a.activeTerminal() != nil && a.activeTerminal().pane != nil }
	h.tester.Key(ui.Ctrl, ui.KeyBackquote)
	h.waitFor(t, "the shell to start", started)
	h.waitFor(t, "the shell to take the keyboard", func() bool { h.refresh(); return a.terminalFocused() })

	s := &shell{tabs: []*tab{{app: a}}}
	named := func() (ids []string) {
		s.chromeKeys(func(_ ui.Modifiers, _ ui.Key, def shortcutDefinition, _ func()) { ids = append(ids, def.id) })
		return ids
	}
	for _, id := range []string{"tabs/close-active", "tabs/new-home", "commands/find-file", "activity/open"} {
		if got := slices.Contains(named(), id); got != (ui.Cmd != ui.Ctrl) {
			t.Errorf("%s in a terminal: %v", id, got)
		}
	}
	for _, id := range []string{"commands/palette", "tabs/cycle-next"} {
		if !slices.Contains(named(), id) {
			t.Errorf("%s does not work in a terminal", id)
		}
	}

	first := a.activeTerminal().id
	h.tester.Key(ui.Ctrl|ui.Shift, ui.KeyT)
	h.waitFor(t, "another tab", func() bool { return len(a.terminalGroups()) == 2 && started() })
	h.waitFor(t, "its keyboard", func() bool { h.refresh(); return a.terminalFocused() })
	second := a.activeTerminal().id
	for _, want := range []uint64{first, second} {
		h.tester.Key(ui.Ctrl, ui.KeyPageDown)
		h.refresh()
		if got := a.activeTerminal().id; got != want {
			t.Fatalf("Ctrl+PageDown went to %d, want %d", got, want)
		}
	}
	h.tester.Key(ui.Alt|ui.Shift, ui.KeyEqual)
	h.waitFor(t, "a split", func() bool { h.refresh(); return a.terminalIsSplit() && started() && a.terminalFocused() })
	h.tester.Key(ui.Alt|ui.Shift, ui.KeyMinus)
	h.waitFor(t, "a split below", func() bool { h.refresh(); return a.terminalSessionCount() == 4 && started() && a.terminalFocused() })
	for left := 3; left > 1; left-- {
		h.tester.Key(ui.Ctrl|ui.Shift, ui.KeyW)
		h.waitFor(t, "the split to close", func() bool { h.refresh(); return a.terminalSessionCount() == left })
		for range 5 {
			h.refresh()
		}
		want := fmt.Sprintf("terminal-%d", a.activeTerminal().id)
		if got := a.focusedKeyboardPane(); got != want {
			t.Fatalf("with %d left the keyboard is in %q, want %q", left, got, want)
		}
	}
	if a.activeTerminal().id != second {
		t.Fatalf("%d is in front, want %d", a.activeTerminal().id, second)
	}
	// The palette gives the keyboard back to the shell it was opened over, and
	// a shell chosen in it takes it instead.
	a.keyboardFocus = fmt.Sprintf("terminal-%d", second)
	a.showTerminalSession(first)
	for range 5 {
		h.refresh()
	}
	if got, want := a.focusedKeyboardPane(), fmt.Sprintf("terminal-%d", first); got != want || a.activeTerminal().id != first {
		t.Fatalf("after a jump the keyboard is in %q, want %q", got, want)
	}
}

// While a shell starts, the terminal's keys work on it and the window's do not
// take what a shell would get.
func TestKeysWhileAShellStarts(t *testing.T) {
	peers := make(chan monitoredTerminalPeer, 4)
	gate := make(chan struct{}, 3)
	original := newTerminal
	newTerminal = func(options terminal.Options) (*terminal.Terminal, error) {
		<-gate
		return newMonitoredTerminal(options, peers)
	}
	t.Cleanup(func() { newTerminal = original })
	h := menuTestApp(t)
	a := h.app
	gate <- struct{}{}
	h.tester.Key(ui.Ctrl, ui.KeyBackquote)
	h.waitFor(t, "the shell", func() bool {
		h.refresh()
		return a.activeTerminal() != nil && a.activeTerminal().pane != nil && a.terminalFocused()
	})
	h.tester.Key(ui.Alt|ui.Shift, ui.KeyMinus)
	for range 3 {
		h.refresh()
	}
	if a.terminalSessionCount() != 2 || !a.activeTerminal().loading || !a.terminalFocused() {
		t.Fatalf("%d shells, loading %v, keyboard %v", a.terminalSessionCount(), a.activeTerminal().loading, a.terminalFocused())
	}
	s := &shell{tabs: []*tab{{app: a}}}
	s.chromeKeys(func(_ ui.Modifiers, _ ui.Key, def shortcutDefinition, _ func()) {
		if def.id == "tabs/close-active" && ui.Cmd == ui.Ctrl {
			t.Error("Ctrl+W would close the repository")
		}
	})
	h.tester.Key(ui.Ctrl|ui.Shift, ui.KeyW)
	h.waitFor(t, "the split to close", func() bool { h.refresh(); return a.terminalSessionCount() == 1 && a.terminalFocused() })
	gate <- struct{}{}
}
