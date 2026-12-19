package app

import (
	"testing"
	"time"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
	"github.com/egoist/mygo/ui"
)

func TestSavedFiltersFromDialog(t *testing.T) {
	h := menuTestApp(t)
	a, tt := h.app, h.tester
	a.pathUserData = t.TempDir()
	h.press(t, ui.Key3)
	click := func(label string) {
		t.Helper()
		if err := tt.Click(label); err != nil {
			t.Fatalf("click %s: %v, %q", label, err, tt.Texts())
		}
		h.refresh()
	}
	click("Filter commits")
	click("Search messages or commit hashes")
	tt.Type("Initial")
	h.refresh()
	click("Saved filters")
	click("Filter name")
	tt.Type("My fixes")
	h.refresh()
	click("Save filter")
	if a.savedFilters.open || !a.filterOpen {
		t.Fatal("expected draft after save")
	}
	click("Close filter")
	h.press(t, ui.Key4)
	click("Filter commits")
	click("Saved filters")
	click("My fixes")
	if a.commitFilterDraft().Query != "Initial" || a.graphFilter.applied.Query != "" {
		t.Fatal("load should only change the draft")
	}
	click("Search commits")
	h.waitFor(t, "saved filter results", func() bool { return !a.graphFilter.loading })
	if len(a.visibleCommits()) != 1 || a.visibleCommits()[0].Subject != "Initial commit" {
		t.Fatalf("wrong matches %+v", a.visibleCommits())
	}
	click("Filter commits")
	click("Saved filters")
	click("Delete filter")
	click("Delete filter")
	if len(a.savedFilters.items) != 0 {
		t.Fatal("filter survived deletion")
	}
	click("Back to filters")
	click("Saved filters")
	if tt.HasText("My fixes") {
		t.Fatal("deleted filter reappeared")
	}
	requireClean(t, tt)
}

func TestSavedFiltersRoundTripAndScope(t *testing.T) {
	a := newApp(nil)
	a.pathUserData = t.TempDir()
	a.snapshot.Root = t.TempDir()
	a.filterTarget = sectionGraph
	want := repository.CommitFilter{Query: "fix", Author: "A", Path: "src/", Since: time.Now().Add(-time.Hour), Until: time.Now(), IncludeInternalRefs: true}
	a.graphFilter.draft = want
	a.savedFilters.name = " fixes "
	a.saveCommitFilter()
	want.Query = "Feature"
	a.graphFilter.draft = want
	a.saveCommitFilter()
	a.showSavedFilters()
	if len(a.savedFilters.items) != 1 || !commitFiltersEqual(a.savedFilters.items[0].Filter, want) {
		t.Fatalf("saved: %+v", a.savedFilters)
	}
	a.filterTarget = sectionBranches
	a.loadSavedFilter(a.savedFilters.items[0])
	if a.branchFilterDraft.IncludeInternalRefs || a.branchFilterDraft.Query != "Feature" {
		t.Fatal("graph flags leaked into branch search")
	}
	if pageCommitFilter(repository.CommitFilter{Branch: "main"}, sectionBranches).Branch != "" {
		t.Fatal("borrowed branch overridden")
	}
	a.snapshot.Root = t.TempDir()
	a.showSavedFilters()
	if len(a.savedFilters.items) != 0 {
		t.Fatal("another repository's filters leaked")
	}
}
