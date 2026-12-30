package app

import (
	"fmt"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

func TestTabInSight(t *testing.T) {
	// A strip 400 wide with 1000 of tabs, whose ends fade over 36.
	for _, test := range []struct{ x, from, long, want float32 }{
		{0, 0, 100, 0},       // the first, at the start
		{0, 100, 100, 0},     // in sight already
		{0, 350, 100, 86},    // past the end
		{0, 290, 100, 26},    // under the fade alone
		{300, 310, 100, 274}, // under the other
		{300, 0, 100, 0},     // the first again
		{0, 900, 100, 600},   // the last, at the end
		{300, 390, 390, 354}, // longer than the room: its start
	} {
		if got := tabInSight(test.x, 600, 400, test.from, test.long); got != test.want {
			t.Errorf("from %v, a tab at %v long %v: %v, want %v", test.x, test.from, test.long, got, test.want)
		}
	}
}

// Many terminals keep the names of their tabs, which scroll, and the chosen one
// is in sight.
func TestManyTerminalTabsScroll(t *testing.T) {
	data, _ := keptTerminalFolders(t)
	s, tt, updated := newShellTester(t, repository.Snapshot{})
	t.Cleanup(s.shutdown)
	s.pathUserData, s.settings.KeepTerminals = data, true
	s.pushSettings(s.activeApp())
	s.showTerminals()
	wait := func(what string, done func() bool) { t.Helper(); terminalsWait(t, tt, updated, what, done) }
	wait("the page", func() bool { return s.terminals.target != nil && s.terminals.target.app.terminalSessionCount() == 1 })
	a := s.terminals.target.app
	const count = 25
	for a.terminalSessionCount() < count {
		a.newTerminalTab()
	}
	wait("the shells", func() bool {
		for _, session := range a.term.sessions {
			if session.pane == nil || session.pane.Text() == "" {
				return false
			}
		}
		return true
	})
	frames := func() {
		for range 6 {
			updated.flushPending()
			redraw()
			tt.Frame()
			tt.Advance(50 * time.Millisecond)
		}
	}
	place := func(group uint64) ui.Rect {
		r, _ := tt.Find(fmt.Sprintf("Terminal tab %d", group))
		return r
	}
	clear := func(what string, group uint64) {
		t.Helper()
		frames()
		add, ok := tt.Find("New terminal tab")
		tab, x := place(group), a.term.tabs.X()
		left, right := float32(276), add.X
		if x > 0 {
			left += tabFadeWidth
		}
		if x < a.term.tabs.MaxX() {
			right -= tabFadeWidth
		}
		if !ok || tab.W < 60 || tab.X < left || tab.X+tab.W > right || add.X+add.W > 1280 {
			t.Errorf("%s: the tab is at %+v, between %v and %v", what, tab, left, right)
			return
		}
		// Nor is a fade left over it: its face is one color from end to end.
		face, y := tt.Image(), int(tab.Y+tab.H/2)-9
		if start, end := face.At(int(tab.X)+8, y), face.At(int(tab.X+tab.W)-8, y); start != end {
			t.Errorf("%s: the tab's face goes from %v to %v", what, start, end)
		}
	}
	groups := a.terminalGroups()
	clear("a new terminal", groups[count-1])
	hostedShot(t, "terminal-tabs-last", tt)
	for _, i := range []int{0, 7, 8, 7, 20, count - 1, 12} {
		a.selectTerminalGroup(groups[i])
		clear(fmt.Sprintf("tab %d", i+1), groups[i])
		hostedShot(t, fmt.Sprintf("terminal-tabs-%d", i+1), tt)
	}
	a.moveTerminalGroup(groups[12], groups[0])
	clear("moved to the front", groups[12])

	// The wheel goes elsewhere, and a new name does not come back from there.
	tab := place(groups[12])
	tt.Scroll(ui.Point{X: tab.X + 5, Y: tab.Y + 5}, 0, 600)
	frames()
	away := a.term.tabs.X()
	if away < 300 {
		t.Fatalf("the wheel scrolled the tabs to %v", away)
	}
	a.term.groupNames = map[uint64]string{groups[12]: "a much longer name than it had"}
	frames()
	if x := a.term.tabs.X(); x < away-150 {
		t.Errorf("a new name scrolled from %v to %v", away, x)
	}
	a.selectTerminalGroup(groups[3])
	clear("chosen from afar", groups[3])
}
