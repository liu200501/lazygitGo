package app

import (
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

func TestStashBatchSelection(t *testing.T) {
	h, _ := historyHarness(t)
	h.app.snapshot.Stashes = []repository.Stash{
		{Index: 0, Hash: "aaaaaaaa", Name: "newest work"},
		{Index: 1, Hash: "bbbbbbbb", Name: "older work"},
		{Index: 2, Hash: "cccccccc", Name: "oldest work"},
	}
	h.app.snapshotSeq++
	h.app.setWorkspaceTab(sectionStash)
	h.refresh()
	if err := h.tester.Click("Select multiple stashes"); err != nil {
		t.Fatal(err)
	}
	for range 3 {
		h.refresh()
	}
	box, ok := h.tester.Find("Select stash for batch actions")
	if !ok {
		t.Fatalf("the rows have no checkboxes: %q", h.texts())
	}
	h.tester.ClickAt(ui.Point{X: box.X + box.W/2, Y: box.Y + box.H/2})
	h.refresh()
	// A click on another row checks it too.
	if err := h.tester.Click("oldest work"); err != nil {
		t.Fatal(err)
	}
	h.refresh()
	selected := h.app.selectedStashesForBatch()
	if len(selected) != 2 || selected[0].Hash != "aaaaaaaa" || selected[1].Hash != "cccccccc" {
		t.Fatalf("checked stashes %v", selected)
	}
	// Dropping goes from the bottom up, so no number moves under it.
	ordered := oldestStashFirst(selected)
	if ordered[0].Index != 2 || ordered[1].Index != 0 {
		t.Fatalf("drop order %v", ordered)
	}
	// A stash a search hides is not acted on.
	h.app.stashFilter = "oldest"
	if got := h.app.selectedStashesForBatch(); len(got) != 1 || got[0].Hash != "cccccccc" {
		t.Fatalf("a hidden stash stays chosen: %v", got)
	}
	h.app.cancelStashSelection()
	if h.app.selectedStashesForBatch() != nil {
		t.Fatal("cancel kept the selection")
	}
}
