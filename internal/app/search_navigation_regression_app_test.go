package app

import (
	"testing"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

func TestChangesSearchButtonsWrapAndExposeAccessibleLabels(t *testing.T) {
	h, _ := changesTestApp(t, []repository.File{
		{Path: "match-one.txt", Status: " M", Unstaged: true, Tracked: true},
		{Path: "hidden.txt", Status: " M", Unstaged: true, Tracked: true},
		{Path: "match-two.txt", Status: " M", Unstaged: true, Tracked: true},
	})
	h.app.fileSearch = "match"
	h.refresh()

	for _, label := range []string{"Previous file search result", "Next file search result"} {
		if _, ok := h.tester.Find(label); !ok {
			t.Fatalf("search navigation has no accessible %q button; texts %q", label, h.texts())
		}
	}
	first := changeRowIndex(h.app.changeRows, "match-one.txt", false)
	last := changeRowIndex(h.app.changeRows, "match-two.txt", false)
	if first < 0 || last < 0 || first == last {
		t.Fatalf("filtered changes rows do not contain both matches: %#v", h.app.changeRows)
	}
	h.app.selectedFile = last

	if err := h.tester.Click("Next file search result"); err != nil {
		t.Fatalf("activate next-result icon: %v", err)
	}
	if h.app.selectedFile != first {
		t.Fatalf("next at the last match selected row %d, want first row %d", h.app.selectedFile, first)
	}
	if err := h.tester.Click("Previous file search result"); err != nil {
		t.Fatalf("activate previous-result icon: %v", err)
	}
	if h.app.selectedFile != last {
		t.Fatalf("previous at the first match selected row %d, want last row %d", h.app.selectedFile, last)
	}
}
