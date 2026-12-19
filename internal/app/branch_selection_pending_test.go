package app

import (
	"testing"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

func TestRightClickChoosesTheTagRowItOpensTheMenuOn(t *testing.T) {
	h := menuTestApp(t)
	h.press(t, sectionKeys[sectionTags])
	h.app.selectTagRow(0)
	h.refresh()

	h.rightClick(t, "v1.0.0")
	if got := h.app.snapshot.Tags[h.app.selectedTag].Name; got != "v1.0.0" {
		t.Fatalf("right-clicking v1.0.0 left %q chosen", got)
	}
}

func TestRightClickChoosesTheStashRowItOpensTheMenuOn(t *testing.T) {
	h := menuTestApp(t)
	h.app.snapshot.Stashes = []repository.Stash{
		{Index: 0, Name: "first saved work", Hash: "aaaaaaa0"},
		{Index: 1, Name: "second saved work", Hash: "aaaaaaa1"},
	}
	h.press(t, sectionKeys[sectionStash])
	h.app.selectStashRow(0)
	h.refresh()

	h.rightClick(t, "second saved work")
	if got := h.app.snapshot.Stashes[h.app.selectedStash].Name; got != "second saved work" {
		t.Fatalf("right-clicking the second stash left %q chosen", got)
	}
}
