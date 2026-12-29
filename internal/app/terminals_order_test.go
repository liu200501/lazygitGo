package app

import (
	"slices"
	"testing"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
	"github.com/egoist/mygo/ui"
)

// The entries stay where they are dragged, also in the next run, and new ones
// come last.
func TestTerminalsEntriesAreArranged(t *testing.T) {
	data, _ := keptTerminalFolders(t)
	s, tt, updated := newShellTester(t, repository.Snapshot{})
	t.Cleanup(s.shutdown)
	s.pathUserData = data
	s.showTerminals()
	st := &s.terminals
	one, two := s.addTerminalSpace("", "One").Root, s.addTerminalSpace("", "Two").Root
	frame := func() { updated.flushPending(); redraw(); tt.Frame(); tt.Frame() }
	frame()
	want := func(what string, keys ...string) {
		t.Helper()
		if got := st.entryKeys(); !slices.Equal(got, keys) {
			t.Fatalf("%s: %q, not %q", what, got, keys)
		}
	}
	want("at first", freeTerminalsRoot, one, two)
	color := s.activeApp().shownColorOf(st, freeTerminalsRoot)
	center := func(name string) ui.Point {
		t.Helper()
		node, ok := tt.AccessNamed("Show terminals of " + name)
		if !ok {
			t.Fatalf("no row of %s", name)
		}
		return ui.Point{X: node.Bounds.X + node.Bounds.W/2, Y: node.Bounds.Y + node.Bounds.H/2}
	}
	selected := st.shownKey()
	tt.Drag(center("Two"), center("Workspace"))
	frame()
	want("dragged up", two, freeTerminalsRoot, one)
	if center("Two").Y >= center("Workspace").Y || st.shownKey() != selected {
		t.Fatal("the list does not follow, or the drag chose the row")
	}
	if s.activeApp().shownColorOf(st, freeTerminalsRoot) != color {
		t.Error("the move changed a color")
	}
	st.foldRail(true)
	frame()
	tt.Drag(center("Two"), center("One"))
	frame()
	want("dragged down in the strip", freeTerminalsRoot, one, two)
	if above, below := st.neighbors(one); above != freeTerminalsRoot || below != two {
		t.Fatalf("beside One are %q and %q", above, below)
	}
	st.moveEntry(two, one)
	three := s.addTerminalSpace("", "Three").Root
	want("a new one", freeTerminalsRoot, two, one, three)

	// One that is away keeps its place.
	st.order = []string{two, "/away", freeTerminalsRoot, one}
	st.moveEntry(one, freeTerminalsRoot)
	if !slices.Equal(st.order, []string{two, "/away", one, freeTerminalsRoot, three}) {
		t.Fatalf("the order is %q", st.order)
	}
	again, _, _ := newShellTester(t, repository.Snapshot{})
	t.Cleanup(again.shutdown)
	again.pathUserData = data
	again.showTerminals()
	if got := again.terminals.entryKeys(); !slices.Equal(got, []string{two, one, freeTerminalsRoot, three}) {
		t.Fatalf("in the next run: %q", got)
	}
}

// Each workspace has its card open or closed, unless it is pinned or set to stay.
func TestTerminalsCardIsOpenByWorkspace(t *testing.T) {
	s, tt, updated, repo := cardShell(t)
	c := &s.terminals.card
	wait := func(what string, done func() bool) { t.Helper(); terminalsWait(t, tt, updated, what, done) }
	choose := func(name string) {
		t.Helper()
		if err := tt.Click("Show terminals of " + name); err != nil {
			t.Fatal(err)
		}
		redraw()
		tt.Frame()
	}
	open := func() {
		t.Helper()
		c.setOpen(true)
		wait("the card", func() bool { return c.app == repo.app })
	}
	open()
	choose(repo.title())
	if !c.open {
		t.Fatal("the entry on show closed the card")
	}
	choose("Workspace")
	if c.open || c.app != nil || repo.app.onCard != nil {
		t.Fatal("the card is still open")
	}
	wait("the shell to have the keyboard", func() bool { return s.terminals.target.app.terminalFocused() })
	third := s.addTerminalSpace("", "Third")
	redraw()
	tt.Frame()
	choose(third.title())
	if c.open {
		t.Fatal("the card opened by itself")
	}
	choose(repo.title())
	wait("the card to come back", func() bool { return c.open && c.app == repo.app })
	wait("the shell to keep the keyboard", repo.app.terminalFocused)
	c.setOpen(false)
	wait("the card to close", func() bool { return !c.open })
	choose("Workspace")
	choose(repo.title())
	if c.open {
		t.Fatal("the card the user closed is open again")
	}
	open()
	c.pinned = repo
	choose("Workspace")
	if !c.open || c.app != repo.app {
		t.Fatal("the pinned card closed")
	}
	choose(repo.title())
	c.pinned = nil
	s.settings.CardStaysOpen = true
	s.activeApp().settings.CardStaysOpen = true
	choose("Workspace")
	if !c.open {
		t.Fatal("the card closed though it is set to stay")
	}
}
