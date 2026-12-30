package app

import (
	"testing"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

func TestFoldedFolderKeepsTheDiffOfTheSelectedFile(t *testing.T) {
	t.Parallel()
	a := &app{}
	file := changeRow{depth: 2}
	file.file.Path = "dir/sub/a.txt"
	a.snapshot.Files = append(a.snapshot.Files, file.file)
	folder := changeRow{directory: "dir/sub", depth: 1}
	a.changeRows = []changeRow{folder, file}

	a.selectedFile = 1
	if got, ok := a.detailChange(); !ok || got.file.Path != "dir/sub/a.txt" {
		t.Fatalf("the selected file must show, got %+v %v", got, ok)
	}
	// Folding leaves only the folder row, and the folder is selected.
	a.changeRows, a.selectedFile = []changeRow{folder}, 0
	if got, ok := a.detailChange(); !ok || got.file.Path != "dir/sub/a.txt" {
		t.Fatalf("folding must not clear the diff, got %+v %v", got, ok)
	}
	// The file leaving the working tree does.
	a.snapshot.Files = nil
	if _, ok := a.detailChange(); ok {
		t.Fatal("a file that is no longer changed must not stay in the detail pane")
	}
	if got := enclosingChangeDirectory([]changeRow{{directory: "dir"}, folder}, "dir/sub/a.txt", false); got != 1 {
		t.Fatalf("the deepest enclosing folder is row 1, got %d", got)
	}
}

func TestFoldedFolderKeepsTheTabsOfItsFiles(t *testing.T) {
	t.Parallel()
	a := &app{}
	a.snapshot.Files = append(a.snapshot.Files, repository.File{Path: "dir/a.txt"}, repository.File{Path: "dir/b.txt"})
	// Only the folder row is listed, as when "dir" is folded.
	a.changeRows = []changeRow{{directory: "dir"}}
	src := diffFileSource{
		scope: "changes", count: len(a.changeRows),
		label: func(i int) string {
			if row := a.changeRows[i]; row.isFile() {
				return row.file.Path
			}
			return ""
		},
		current: 0, choose: func(int) {}, has: a.stillChanged,
	}
	state := &diffTabsState{scope: "changes", tabs: []diffTab{{label: "dir/a.txt", kept: true}, {label: "dir/b.txt", kept: true}}}
	state.sync(src)
	if len(state.tabs) != 2 {
		t.Fatalf("folding a folder must not close its files' tabs: %+v", state.tabs)
	}
	// A file that left the working tree loses its tab.
	a.snapshot.Files = a.snapshot.Files[:1]
	a.changedPaths = nil
	state.sync(src)
	if len(state.tabs) != 1 || state.tabs[0].label != "dir/a.txt" {
		t.Fatalf("a file that is no longer changed keeps its tab: %+v", state.tabs)
	}
}

// Folding a whole section shut (Changes, Staged Changes, merge conflicts) is not
// choosing another file: the detail pane keeps its file, and opening the section
// chooses it again.
func TestFoldedSectionKeepsTheDiffOfTheSelectedFile(t *testing.T) {
	t.Parallel()
	for _, section := range []string{"changes", "staged", "merge"} {
		a := &app{mergeExpanded: true, stagedExpanded: true, changesExpanded: true}
		file := repository.File{Path: "a.txt", Status: " M", Tracked: true}
		switch section {
		case "staged":
			file.Status, file.Staged, file.Unstaged = "M ", true, false
		case "changes":
			file.Unstaged = true
		case "merge":
			file.Status, file.HasMergeConflicts = "UU", true
		}
		a.snapshot.Files = []repository.File{file, {Path: "z.txt", Status: " M", Tracked: true, Unstaged: true}}
		a.syncChangesPane()
		if section == "changes" {
			a.selectedFile = changeRowIndex(a.changeRows, "a.txt", false)
		} else {
			a.selectedFile = changeRowIndex(a.changeRows, "a.txt", section == "staged")
		}
		if got, ok := a.detailChange(); !ok || got.file.Path != "a.txt" {
			t.Fatalf("%s: the selected file must show, got %+v %v", section, got, ok)
		}
		switch section {
		case "merge":
			a.mergeExpanded = false
		case "staged":
			a.stagedExpanded = false
		default:
			a.changesExpanded = false
		}
		a.syncChangesPane()
		if got, ok := a.detailChange(); !ok || got.file.Path != "a.txt" {
			t.Fatalf("%s: folding the section closed the diff: %+v %v", section, got, ok)
		}
		a.mergeExpanded, a.stagedExpanded, a.changesExpanded = true, true, true
		a.syncChangesPane()
		if got, ok := a.selectedChange(); !ok || got.file.Path != "a.txt" {
			t.Fatalf("%s: opening the section did not choose the file again: %+v %v", section, got, ok)
		}
	}
}

// The batch bar's check selects every checkable file of its section, and a
// second use clears them.
func TestSelectAllChangesChecksAndClearsTheSection(t *testing.T) {
	h, _ := changesHunkApp(t, []repository.File{
		{Path: "a.go", Status: " M", Unstaged: true, Tracked: true},
		{Path: "b.go", Status: " M", Unstaged: true, Tracked: true},
	}, twoHunkPatch)
	h.app.changesBatch.mode = true
	h.app.selectAllChanges(false, true)
	if got := len(h.app.selectedChangeFiles(false)); got != 2 {
		t.Fatalf("%d files selected, want 2", got)
	}
	h.app.selectAllChanges(false, false)
	if got := len(h.app.selectedChangeFiles(false)); got != 0 {
		t.Fatalf("%d files still selected", got)
	}
}
