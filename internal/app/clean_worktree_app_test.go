package app

import (
	"testing"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

// The menu offers the three clean-up commands, each of which asks first.
func TestChangesMenuOffersTheCleanUpCommands(t *testing.T) {
	h := menuTestApp(t)
	h.app.snapshot.Files = []repository.File{{Path: "a.txt", Status: " M", Tracked: true, Unstaged: true}}
	h.app.workspaceTab = sectionChanges
	for i := 0; i < 6; i++ {
		h.refresh()
	}
	if err := h.tester.Click("More actions"); err != nil {
		t.Fatal(err)
	}
	h.refresh()
	h.chooseMenuItem(t, "Clean up and discard")
	for _, label := range []string{"Discard unstaged changes", "Remove untracked files", "Remove untracked and ignored files"} {
		if !h.tester.HasText(label) {
			t.Fatalf("the menu has no %q: %q", label, h.texts())
		}
	}
	h.chooseMenuItem(t, "Discard unstaged changes")
	if h.app.confirm == nil || !h.app.confirm.destructive {
		t.Fatalf("Discard unstaged changes did not ask first: %+v", h.app.confirm)
	}
}
