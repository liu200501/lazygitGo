package app

import (
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/egoist/mygo/plugins/terminal"
	"github.com/egoist/mygo/ui"
)

// The Overview's cards end on one line, a clear gap before the docked terminal,
// whose corner button hides it.
func TestDockedTerminalKeepsItsGap(t *testing.T) {
	original := newTerminal
	newTerminal = func(terminal.Options) (*terminal.Terminal, error) { return nil, os.ErrNotExist }
	defer func() { newTerminal = original }()
	h := overviewWithPeople(t, 4, 1700, 1000)
	h.app.openTerminal()
	for _, dock := range []string{terminalDockRight, terminalDockLeft, terminalDockTop, terminalDockBottom} {
		h.app.setTerminalDock(dock)
		h.refresh()
		h.tester.Advance(250 * time.Millisecond)
		h.refresh()
		h.refresh()
		if dir := os.Getenv("MYGO_SHOTS"); dir != "" {
			saveScreenshot(t, dir, "dock-"+dock, h.tester)
		}
		bounds := func(label string) ui.Rect {
			t.Helper()
			info, ok := h.tester.AccessNamed(label)
			if !ok {
				t.Fatalf("no %s", label)
			}
			return info.Bounds
		}
		people, tree, bar := bounds("Contributors"), bounds("Commit history"), bounds("Terminal actions")
		if off := people.X + people.W - (tree.X + tree.W); off > 0.6 || off < -0.6 {
			t.Errorf("%s: the cards end %g apart", dock, off)
		}
		if dock != terminalDockRight {
			continue
		}
		gap := bar.X - (people.X + people.W)
		if want := cardGap() + islandRegionGap(); gap < want-0.6 || gap > want+0.6 {
			t.Errorf("%s: %s", dock, fmt.Sprintf("the gap is %g, want %g", gap, want))
		}
	}
	hide, _ := h.tester.AccessNamed("Hide terminal")
	more, _ := h.tester.AccessNamed("More terminal actions")
	if hide.Bounds.X <= more.Bounds.X {
		t.Error("Hide is not in the corner")
	}
}
