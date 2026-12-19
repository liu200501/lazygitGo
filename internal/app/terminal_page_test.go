package app

import (
	"slices"
	"testing"
)

// The Terminal page is the dock given a whole page: the same shells, which
// leaving either one keeps running.
func TestTerminalPageSharesTheDockShells(t *testing.T) {
	_, calls := captureAgentTerminalOptions(t)
	h := &harness{}
	h.app, h.tester, h.updates = realCommandHarness(t)
	a, tt := h.app, h.tester
	if a.sectionVisible(sectionTerminal) || slices.Contains(defaultVisibleSections, "terminal-page") {
		t.Fatal("the Terminal page is shown before it is chosen")
	}
	a.setSectionVisible(sectionTerminal, true)
	a.setWorkspaceTab(sectionTerminal)
	h.waitFor(t, "the shell", func() bool { return len(a.term.sessions) == 1 && a.term.sessions[0].pane != nil })
	h.refresh()
	pane := a.term.sessions[0].pane
	for _, want := range []string{"New terminal tab", "Split terminal right", "Kill all terminals"} {
		if _, ok := tt.Find(want); !ok {
			t.Fatalf("missing %q on the page: %q", want, tt.Texts())
		}
	}
	for _, gone := range []string{"Hide terminal", "Maximize terminal", "Terminal position"} {
		if _, ok := tt.Find(gone); ok {
			t.Fatalf("%q has no place on the page", gone)
		}
	}
	// The toggle does nothing where the shells already are.
	a.toggleTerminal()
	h.refresh()
	if a.term.panelOpen || !a.terminalVisible() {
		t.Fatal("the toggle opened the dock over its own page")
	}
	if err := tt.Click("Split terminal right"); err != nil {
		t.Fatal(err)
	}
	h.waitFor(t, "the split", func() bool { return len(a.term.sessions) == 2 && a.term.sessions[1].pane != nil })

	// Elsewhere the dock shows the same shells.
	a.setWorkspaceTab(sectionChanges)
	h.refresh()
	if _, ok := tt.Find("Terminal pane"); ok {
		t.Fatal("the dock opened by itself")
	}
	a.toggleTerminal()
	h.refresh()
	if _, ok := tt.Find("Hide terminal"); !ok || len(a.term.sessions) != 2 || a.term.sessions[0].pane != pane {
		t.Fatalf("the dock does not show the page's shells: %d, %q", len(a.term.sessions), tt.Texts())
	}
	// Back to the page with the dock open: it stands aside, and returns.
	a.setWorkspaceTab(sectionTerminal)
	h.refresh()
	if _, ok := tt.Find("Hide terminal"); ok {
		t.Fatal("the dock is shown beside the page")
	}
	a.setWorkspaceTab(sectionChanges)
	h.refresh()
	if _, ok := tt.Find("Hide terminal"); !ok {
		t.Fatal("the dock did not return")
	}
	if calls.Load() != 2 || a.term.sessions[0].pane != pane {
		t.Fatalf("shells were restarted: %d started", calls.Load())
	}

	// Killing them all asks first, even for one.
	a.setWorkspaceTab(sectionTerminal)
	h.refresh()
	if err := tt.Click("Kill all terminals"); err != nil {
		t.Fatal(err)
	}
	h.refresh()
	if a.confirm == nil || len(a.term.sessions) != 2 {
		t.Fatal("the shells were ended without asking")
	}
	old := a.term.sessions[0].pane
	run := a.confirm.run
	a.cancelConfirm()
	run()
	h.waitFor(t, "the fresh shell", func() bool { return len(a.term.sessions) == 1 && a.term.sessions[0].pane != nil })
	h.refresh()
	if a.term.sessions[0].pane == old || a.term.panelOpen || !tt.HasText("Terminals killed") ||
		!tt.HasText("All 2 previous terminals were killed. A new one has been opened.") {
		t.Fatalf("after killing: %q", tt.Texts())
	}

	// Closing the last tab by itself leaves the page empty.
	a.closeTerminalAt(0)
	h.refresh()
	if len(a.term.sessions) != 0 || !tt.HasText("No terminals are open.") {
		t.Fatalf("after closing: %d, %q", len(a.term.sessions), tt.Texts())
	}
	if err := tt.Click("New terminal"); err != nil {
		t.Fatal(err)
	}
	h.waitFor(t, "a new shell", func() bool { return len(a.term.sessions) == 1 && a.term.sessions[0].pane != nil })
}
