package app

import (
	"github.com/FleetingEcho/lazygitGo/internal/repository"
	"testing"
)

import ()

// A commit list's title row keeps its refresh, filter and collapse buttons when
// the pane is narrow, and leaves out the ones that only tune the view, instead
// of running past the pane's edge.
func TestCommitListHeaderDropsViewButtonsWhenNarrow(t *testing.T) {
	for _, section := range []int{sectionHistory, sectionGraph} {
		t.Run(workspaceSectionIDs[section], func(t *testing.T) {
			h, _ := historyHarness(t)
			h.app.workspaceTab = section
			h.tester.Resize(1600, 900)
			for i := 0; i < 6; i++ {
				h.refresh()
			}
			if _, ok := h.tester.AccessNamed("Select multiple commits"); !ok {
				t.Fatal("a wide list lost its selection button")
			}
			h.tester.Resize(520, 900)
			for i := 0; i < 6; i++ {
				h.refresh()
			}
			if _, ok := h.tester.AccessNamed("Select multiple commits"); ok {
				t.Fatal("a narrow list still draws the selection button")
			}
			if _, ok := h.tester.AccessNamed("Filter commits"); !ok {
				t.Fatal("a narrow list lost its filter button")
			}
		})
	}
}

// While files are being chosen, the Changes header carries the batch menu and
// leaves out the stage-all and discard-all icons it duplicates, so the row
// stays inside its bar.
func TestChangesHeaderInSelectionModeKeepsToTheBatchMenu(t *testing.T) {
	h, _ := historyHarness(t)
	h.app.workspaceTab = sectionChanges
	for i := 0; i < 4; i++ {
		h.refresh()
	}
	if _, ok := h.tester.AccessNamed("Stage all changes"); !ok {
		t.Fatal("the Changes header lost its stage-all icon outside selection mode")
	}
	h.app.changesBatch.mode = true
	for i := 0; i < 4; i++ {
		h.refresh()
	}
	if _, ok := h.tester.AccessNamed("Stage all changes"); ok {
		t.Fatal("the stage-all icon still crowds the header in selection mode")
	}
	if _, ok := h.tester.AccessNamed("Batch actions"); !ok {
		t.Fatal("the batch menu is missing in selection mode")
	}
}

// In batch mode a click anywhere on a changed file's row checks it, and the
// checkbox itself still toggles it once.
func TestChangesRowClickTogglesInSelectionMode(t *testing.T) {
	h, _ := historyHarness(t)
	h.app.workspaceTab = sectionChanges
	// The fixture's file is staged, so it is the staged section's to check.
	h.app.stagedBatch.mode = true
	for i := 0; i < 6; i++ {
		h.refresh()
	}
	files := h.app.snapshot.Files
	if len(files) == 0 {
		t.Skip("the fixture has no changed files")
	}
	path := files[0].Path
	name := displayPathFor(h.app.fileTreeMode, path)
	if err := h.tester.Click(name); err != nil {
		t.Fatal(err)
	}
	h.refresh()
	if !h.app.stagedBatch.paths[path] {
		t.Fatalf("clicking the row of %s did not check it: %v", path, h.app.stagedBatch.paths)
	}
	if err := h.tester.Click(name); err != nil {
		t.Fatal(err)
	}
	h.refresh()
	if h.app.stagedBatch.paths[path] {
		t.Fatal("clicking the row again did not uncheck it")
	}
}

// A right-click on a changed file chooses its row, so the highlight names the
// file the menu acts on.
func TestChangesRightClickChoosesTheRow(t *testing.T) {
	h, _ := historyHarness(t)
	h.app.snapshot.Files = []repository.File{
		{Path: "alpha.txt", Status: " M", Tracked: true, Unstaged: true},
		{Path: "beta.txt", Status: " M", Tracked: true, Unstaged: true},
	}
	h.app.fileTreeMode = false
	h.app.workspaceTab = sectionChanges
	for i := 0; i < 8; i++ {
		h.refresh()
	}
	h.rightClick(t, "beta.txt")
	h.refresh()
	got := h.app.selectedFile
	if got < 0 || got >= len(h.app.changeRows) || h.app.changeRows[got].file.Path != "beta.txt" {
		t.Fatalf("a right-click on beta.txt left %d chosen", got)
	}
}

// The Branches title row does the same: view-only buttons go, the rest stay.
func TestBranchListHeaderDropsViewButtonsWhenNarrow(t *testing.T) {
	h, _ := historyHarness(t)
	h.app.workspaceTab = sectionBranches
	h.tester.Resize(1600, 900)
	for i := 0; i < 6; i++ {
		h.refresh()
	}
	if _, ok := h.tester.AccessNamed("Select multiple branches"); !ok {
		t.Fatal("a wide list lost its selection button")
	}
	h.tester.Resize(520, 900)
	for i := 0; i < 6; i++ {
		h.refresh()
	}
	// Batch selection is an action, not a view setting: it stays.
	if _, ok := h.tester.AccessNamed("Select multiple branches"); !ok {
		t.Fatal("a narrow list lost its selection button")
	}
	if _, ok := h.tester.AccessNamed("Filter commits"); !ok {
		t.Fatal("a narrow list lost its filter button")
	}
}
