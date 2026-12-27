package app

import (
	"fmt"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

// The shell in front of a split has its card outlined, and so no second outline
// inside it once a key is pressed. A lone one, whose card has none, has that.
func TestTerminalHasOneOutline(t *testing.T) {
	h, peers, first := monitoredTerminalTestApp(t)
	outlined := func(shell monitoredTerminalPeer) bool {
		t.Helper()
		h.tester.Key(0, ui.KeyA)
		if _, err := shell.Write([]byte("a")); err != nil {
			t.Fatal(err)
		}
		pane := h.app.activeTerminal().pane
		h.waitFor(t, "the echo", func() bool { return strings.Contains(pane.Text(), "a") })
		h.refresh()
		h.refresh()
		view := h.app.keyboardHandles[fmt.Sprintf("terminal-%d", h.app.activeTerminal().id)]
		if view == nil || !h.app.keyboardFocusVisible || !view.FocusWithin() {
			t.Fatal("the terminal does not have the keyboard")
		}
		r := view.Bounds()
		y := r.Y + r.H/2
		return listPixel(h.tester, ui.Point{X: r.X + 0.5, Y: y}) != listPixel(h.tester, ui.Point{X: r.X + 3, Y: y})
	}
	if !outlined(first) {
		t.Error("a lone terminal does not show that it has the keyboard")
	}
	second := splitMonitoredTerminal(t, h, peers, false)
	if outlined(second) {
		t.Error("the terminal in front of a split has two outlines")
	}
	h.app.closeTerminalAt(h.app.term.active)
	h.refresh()
	h.refresh()
	if h.app.terminalSessionCount() != 1 || !outlined(first) {
		t.Error("the terminal left alone has no outline")
	}
}
