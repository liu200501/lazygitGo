package app

import (
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

// Tags and the reflog check rows as the commit lists do.
func TestTagsAndReflogBatchSelection(t *testing.T) {
	h, _ := historyHarness(t)
	h.app.snapshot.Tags = []repository.Tag{{Name: "v2"}, {Name: "v1"}}
	h.app.snapshot.Reflog = []repository.Commit{
		{Hash: "aaaaaaaa", ShortHash: "aaaaaaa", Subject: "commit: newest"},
		{Hash: "bbbbbbbb", ShortHash: "bbbbbbb", Subject: "checkout: away"},
		{Hash: "aaaaaaaa", ShortHash: "aaaaaaa", Subject: "checkout: back"},
	}
	h.app.snapshotSeq++
	check := func(button, box string) {
		t.Helper()
		if err := h.tester.Click(button); err != nil {
			t.Fatal(err)
		}
		for range 3 {
			h.refresh()
		}
		at, ok := h.tester.Find(box)
		if !ok {
			t.Fatalf("the rows have no checkboxes: %q", h.texts())
		}
		h.tester.ClickAt(ui.Point{X: at.X + at.W/2, Y: at.Y + at.H/2})
		h.refresh()
		if !h.tester.HasText("Batch actions") {
			t.Fatalf("no batch actions: %q", h.texts())
		}
	}

	h.app.setWorkspaceTab(sectionTags)
	h.refresh()
	check("Select multiple tags", "Select tag for batch actions")
	if got := h.app.selectedTagsForBatch(); len(got) != 1 || got[0].Name != "v2" {
		t.Fatalf("checked tags %v", got)
	}
	// A tag a search hides is not acted on.
	h.app.tagFilter = "v1"
	if got := h.app.selectedTagsForBatch(); len(got) != 0 {
		t.Fatalf("a hidden tag stays chosen: %v", got)
	}

	h.app.setWorkspaceTab(sectionReflog)
	h.refresh()
	check("Select multiple commits", "Select commit for batch actions")
	// The same commit visited twice is one choice, and nothing rewrites it.
	if got := h.app.selectedCommitsForBatch(); len(got) != 1 || got[0].Hash != "aaaaaaaa" || h.app.batchCanRewrite() {
		t.Fatalf("checked commits %v", got)
	}
}
