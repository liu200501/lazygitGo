package app

import (
	"strings"
	"testing"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

func TestChangeSelectionActsOnlyOnCheckedFiles(t *testing.T) {
	h, calls := changesTestApp(t, sectionedFiles())
	a := h.app
	a.changesBatch = changeBatch{mode: true, paths: map[string]bool{"work.txt": true, "untracked.txt": true, "gone.txt": true}}
	files := a.selectedChangeFiles(false)
	if len(files) != 2 || files[0].Path != "work.txt" || files[1].Path != "untracked.txt" {
		t.Fatalf("selected = %+v", files)
	}
	a.beginBatchStage(files, true)
	h.waitFor(t, "batch stage", func() bool { return calls.has("stage-files:work.txt,untracked.txt") && !a.actionBusy })
	if a.changesBatch.mode || a.changesBatch.paths != nil {
		t.Fatal("a finished batch action must leave the mode")
	}
	a.changesBatch = changeBatch{mode: true, paths: map[string]bool{"work.txt": true, "untracked.txt": true}}
	a.beginBatchIgnore(a.selectedChangeFiles(false), false)
	h.waitFor(t, "batch ignore", func() bool { return calls.has("ignore:untracked.txt") && !a.actionBusy })
	if calls.has("ignore:work.txt") {
		t.Fatal("a tracked file must not be added to .gitignore")
	}
}

func TestChangeSelectionIsOffUntilTurnedOn(t *testing.T) {
	h, _ := changesTestApp(t, sectionedFiles())
	h.app.changesBatch.paths = map[string]bool{"work.txt": true}
	if got := h.app.selectedChangeFiles(false); got != nil {
		t.Fatalf("a selection outside the mode must not count: %+v", got)
	}
}

// The staged and the changes sections are checked apart: a file staged in part
// is listed in both, and checking it in one leaves the other alone. A conflict
// is never checked, nor is a file a search hides.
func TestStagedAndChangesAreSelectedApart(t *testing.T) {
	h, _ := changesTestApp(t, []repository.File{
		{Path: "partly.txt", Status: "MM", Tracked: true, Staged: true, Unstaged: true},
		{Path: "ready.txt", Status: "M ", Tracked: true, Staged: true},
		{Path: "work.txt", Status: " M", Tracked: true, Unstaged: true},
		{Path: "clash.txt", Status: "UU", Tracked: true, Unstaged: true, HasMergeConflicts: true},
	})
	a := h.app
	a.workspaceTab = sectionChanges
	for range 4 {
		h.refresh()
	}
	if err := h.tester.Click("Select multiple staged files"); err != nil {
		t.Fatal(err)
	}
	for range 4 {
		h.refresh()
	}
	if !a.stagedBatch.mode || a.changesBatch.mode {
		t.Fatal("turning on the staged section's mode turned on the other's")
	}
	if _, ok := h.tester.AccessNamed("Stage all changes"); !ok {
		t.Fatal("the changes section lost its own actions")
	}
	a.toggleChangeForBatch(true, "partly.txt")
	a.changesBatch.mode = true
	if got := a.selectedChangeFiles(false); len(got) != 0 {
		t.Fatalf("a check under Staged counts under Changes: %v", got)
	}
	for _, path := range []string{"partly.txt", "ready.txt", "clash.txt"} {
		a.toggleChangeForBatch(false, path)
	}
	// ready.txt has nothing unstaged and clash.txt is a conflict.
	if got := a.selectedChangeFiles(false); len(got) != 1 || got[0].Path != "partly.txt" {
		t.Fatalf("checked under Changes: %v", got)
	}
	if got := a.selectedChangeFiles(true); len(got) != 1 || got[0].Path != "partly.txt" {
		t.Fatalf("checked under Staged: %v", got)
	}
	// Discarding or stashing it takes both sides, and says so.
	if warning := partlyStaged(a.selectedChangeFiles(false), "both"); !strings.Contains(warning, "partly.txt") {
		t.Fatalf("no warning for a file staged in part: %q", warning)
	}
	a.fileSearch = "work"
	if got := a.selectedChangeFiles(true); len(got) != 0 {
		t.Fatalf("a hidden file stays chosen: %v", got)
	}
	a.fileSearch = ""
	a.cancelChangeSelection(false)
	if !a.stagedBatch.mode || len(a.selectedChangeFiles(true)) != 1 {
		t.Fatal("leaving one section's mode left the other's")
	}
}
