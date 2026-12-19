package app

import (
	"reflect"
	"slices"
	"strings"
	"testing"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

func TestBuildFileTreeRowsKeepsSourceIdentityAndCollapsesParents(t *testing.T) {
	paths := []string{"z.txt", "src/ui/app.go", "README.md", "src/ui/tree/tree.go", "src/main.go"}
	rows := buildFileTreeRows(paths, true, nil, "commit")
	var got []string
	for _, row := range rows {
		got = append(got, row.path)
	}
	want := []string{"src", "src/ui", "src/ui/tree", "src/ui/tree/tree.go", "src/ui/app.go", "src/main.go", "README.md", "z.txt"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("tree paths = %v, want %v", got, want)
	}
	for _, row := range rows {
		if !row.isDirectory() && paths[row.source] != row.path {
			t.Fatalf("row %q points at source %d (%q)", row.path, row.source, paths[row.source])
		}
	}

	collapsed := map[string]bool{fileTreeCollapseKey("commit", "src"): true}
	rows = buildFileTreeRows(paths, true, collapsed, "commit")
	got = got[:0]
	for _, row := range rows {
		got = append(got, row.path)
	}
	want = []string{"src", "README.md", "z.txt"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("collapsed tree paths = %v, want %v", got, want)
	}

	// Collapsing a nested directory leaves its siblings visible.
	collapsed = map[string]bool{fileTreeCollapseKey("commit", "src/ui"): true}
	rows = buildFileTreeRows(paths, true, collapsed, "commit")
	got = got[:0]
	for _, row := range rows {
		got = append(got, row.path)
	}
	want = []string{"src", "src/ui", "src/main.go", "README.md", "z.txt"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("nested collapsed paths = %v, want %v", got, want)
	}
}

func TestChangesFileTreeFoldsDirectoriesAndRestoresFlatPaths(t *testing.T) {
	h := menuTestApp(t)
	h.app.snapshot.Files = []repository.File{
		{Path: "README.md", Status: " M", Unstaged: true, Tracked: true},
		{Path: "src/main.go", Status: " M", Unstaged: true, Tracked: true},
		{Path: "src/ui/app.go", Status: "??", Unstaged: true, Added: true},
	}
	h.refresh()
	requireClean(t, h.tester)
	if !h.app.fileTreeMode || !h.tester.HasText("src") || !h.tester.HasText("ui") {
		t.Fatalf("directory grouping was not enabled by default: %q", h.texts())
	}
	toggle, ok := h.tester.AccessNamed("Show files as a flat list")
	if !ok || !toggle.Checked {
		t.Fatalf("the active directory-grouping toggle is not exposed as pressed: %+v, found=%v", toggle, ok)
	}
	if err := h.tester.Click("Collapse directory src"); err != nil {
		t.Fatal(err)
	}
	h.refresh()
	for _, row := range h.app.changeRows {
		if row.isFile() && strings.HasPrefix(row.file.Path, "src/") {
			t.Fatalf("collapsed directory still shows %q", row.file.Path)
		}
	}
	if !h.tester.HasText("README.md") {
		t.Fatal("collapsing src hid its sibling")
	}
	if err := h.tester.Click("Show files as a flat list"); err != nil {
		t.Fatal(err)
	}
	h.refresh()
	if h.app.fileTreeMode || changeRowIndex(h.app.changeRows, "src/ui/app.go", false) < 0 {
		t.Fatalf("flat mode did not restore full paths: %+v", h.app.changeRows)
	}
}

func TestCommitFileTreeKeepsTheChosenDiffOnItsSourceFile(t *testing.T) {
	h := menuTestApp(t)
	h.app.workspaceTab = sectionHistory
	h.refresh()
	h.waitFor(t, "the commit files", func() bool { return len(h.app.commitFiles) > 0 })
	h.app.commitFiles = nestedTreeCommitFiles()
	h.app.selectedCommitFile = 0
	h.app.selectedCommitFileRow = -1
	h.app.commitFilesHeight = 400
	h.refresh()
	if got := h.tester.HasText("src") && h.tester.HasText("ui") && h.tester.HasText("app.go"); !got {
		t.Fatalf("commit tree is incomplete: %q", h.texts())
	}
	if !h.tester.HasText("Show files as a flat list") || h.tester.HasText("Expand all directories") ||
		h.tester.HasText("Collapse all directories") {
		t.Fatalf("commit files have the wrong directory controls: %q", h.texts())
	}
	shown := h.app.selectedCommitFile
	if err := h.tester.Click("Collapse directory src"); err != nil {
		t.Fatal(err)
	}
	h.refresh()
	if got := visibleCommitTreePaths(h.app.commitFileRows); !reflect.DeepEqual(got, []string{"src", "README.md", "z.txt"}) {
		t.Fatalf("collapsed commit rows = %v", got)
	}
	// The click only folds: no folder is highlighted, and the file stays shown.
	if selectedFileTreeDirectory(h.app.commitFileRows, h.app.selectedCommitFileRow) != "" || h.app.selectedCommitFile != shown {
		t.Fatalf("folding dropped the file shown: row=%d source=%d, was %d",
			h.app.selectedCommitFileRow, h.app.selectedCommitFile, shown)
	}
	if err := h.tester.Click("Expand directory src"); err != nil {
		t.Fatal(err)
	}
	h.refresh()
	if h.app.selectedCommitFile != shown || h.app.commitDiffPath == "" {
		t.Fatalf("unfolding dropped the file shown: source=%d path=%q", h.app.selectedCommitFile, h.app.commitDiffPath)
	}
	if err := h.tester.Click("app.go"); err != nil {
		t.Fatal(err)
	}
	h.refresh()
	if h.app.selectedCommitFile != 2 || h.app.commitFiles[h.app.selectedCommitFile].Path != "src/ui/app.go" {
		t.Fatalf("tree row targeted source file %d", h.app.selectedCommitFile)
	}
	h.waitFor(t, "the nested file's diff", func() bool {
		return h.app.commitDiffPath == "src/ui/app.go" && h.app.commitDiffState != nil
	})
}

func TestBranchAndStashFileTreesFoldDirectories(t *testing.T) {
	t.Run("branch commit", func(t *testing.T) {
		h := menuTestApp(t)
		h.app.workspaceTab = sectionBranches
		h.refresh()
		h.waitFor(t, "the branch commit files", func() bool { return len(h.app.branchCommitFiles) > 0 })
		h.app.branchCommitFiles = nestedTreeCommitFiles()
		h.app.selectedBranchCommitFile = 0
		h.app.selectedBranchCommitFileRow = -1
		h.refresh()
		h.refresh() // a narrow detail pane restacks its files on the frame after it measures
		scrollToTreeTop(t, h, "main.go")
		if err := h.tester.Click("Collapse directory src"); err != nil {
			t.Fatal(err)
		}
		h.refresh()
		if got := visibleCommitTreePaths(h.app.branchCommitFileRows); !reflect.DeepEqual(got, []string{"src", "README.md", "z.txt"}) {
			t.Fatalf("collapsed branch commit rows = %v", got)
		}
	})

	t.Run("stash", func(t *testing.T) {
		h, _ := stashTestApp(t)
		if err := h.tester.Click("Stash"); err != nil {
			t.Fatal(err)
		}
		h.waitFor(t, "the stash files", func() bool { return len(h.app.stashFiles) > 0 })
		h.app.stashFiles = nestedTreeCommitFiles()
		h.app.selectedStashFile = 0
		h.app.selectedStashFileRow = -1
		h.refresh()
		if err := h.tester.Click("Collapse directory src"); err != nil {
			t.Fatal(err)
		}
		h.refresh()
		if got := visibleCommitTreePaths(h.app.stashFileRows); !reflect.DeepEqual(got, []string{"src", "README.md", "z.txt"}) {
			t.Fatalf("collapsed stash rows = %v", got)
		}
		if h.app.selectedStashFile != 0 {
			t.Fatalf("folding dropped the stash file shown: source=%d", h.app.selectedStashFile)
		}
	})
}

func TestFileTreeFlatRowsKeepRealDirectoriesButNotTheSyntheticRoot(t *testing.T) {
	rows := buildFileTreeRowsWithDirectories([]string{"dir/file.txt"}, []string{"", "empty"}, false, nil, codeFileTreeScope)
	if len(rows) != 2 || rows[0].path != "empty" || !rows[0].isDirectory() || rows[1].path != "dir/file.txt" {
		t.Fatalf("flat Quick open rows = %+v", rows)
	}
}

func TestFileTreeDirectoryRowBlankAreaTogglesFold(t *testing.T) {
	a := newApp(fakeOpener{})
	a.fileTreeCollapsed = map[string]bool{fileTreeCollapseKey(codeFileTreeScope, "dir"): false}
	selected := 0
	tester := ui.NewTester(func() {
		ui.Column().Style(s.Width(300)).Children(func() {
			a.fileTreeDirectoryRow(codeFileTreeScope, fileTreeRow{
				source: -1, path: "dir", name: "dir",
			}, false, func() { selected++ }).Style(s.Width(s.Fill))
		})
	}, 320, 80)
	t.Cleanup(tester.Close)
	redraw()
	tester.Frame()
	text, ok := tester.Find("dir")
	if !ok {
		t.Fatal("directory row did not render")
	}
	// The right padding belongs to the directory item, outside the label's
	// old nested button. Clicking it must fold the row as its chevron does.
	tester.ClickAt(ui.Point{X: 295, Y: text.Y + text.H/2})
	redraw()
	tester.Frame()
	if !a.fileTreeCollapsed[fileTreeCollapseKey(codeFileTreeScope, "dir")] {
		t.Fatal("clicking the directory row's blank area did not collapse it")
	}
	if selected != 1 {
		t.Fatalf("blank-area click selected the row %d times, want 1", selected)
	}
}

func TestFileTreeSelectionDistinguishesDirectoriesFromFiles(t *testing.T) {
	rows := buildFileTreeRows([]string{"dir/a.txt", "dir/b.txt"}, true, nil, "changes")
	selectedRow, selectedSource := -1, -1
	selectFileTreeRow(rows, 0, &selectedRow, &selectedSource)
	if selectedRow != 0 || selectedSource != -1 {
		t.Fatalf("directory selection row=%d source=%d", selectedRow, selectedSource)
	}
	syncFileTreeRow(rows, &selectedRow, &selectedSource)
	if selectedRow != 0 || selectedSource != -1 {
		t.Fatalf("directory selection was replaced row=%d source=%d", selectedRow, selectedSource)
	}
	selectFileTreeRow(rows, 1, &selectedRow, &selectedSource)
	if selectedSource != 0 || rows[selectedRow].path != "dir/a.txt" {
		t.Fatalf("file selection row=%d source=%d", selectedRow, selectedSource)
	}

	// The same directory names in another pane have independent fold state.
	a := newApp(fakeOpener{})
	a.toggleFileTreeDirectory("changes", "dir")
	if a.fileTreeCollapsed[fileTreeCollapseKey("commit", "dir")] {
		t.Fatal("folding a Changes directory also folded commit files")
	}
	if got := buildFileTreeRows([]string{"dir/a.txt"}, false, a.fileTreeCollapsed, "changes"); len(got) != 1 || got[0].path != "dir/a.txt" {
		t.Fatalf("flat rows changed with fold state: %#v", got)
	}
}

// scrollToTreeTop scrolls a short file tree, which keeps its chosen row in
// view, back to its first rows.
func scrollToTreeTop(t *testing.T, h *harness, row string) {
	t.Helper()
	at, ok := h.tester.Find(row)
	if !ok {
		t.Fatalf("no tree row %q: %q", row, h.texts())
	}
	h.tester.Scroll(ui.Point{X: at.X + at.W/2, Y: at.Y + at.H/2}, 0, -1000)
	h.refresh()
}

// A folder with files both staged and not is listed in both sections; closing
// it in one leaves the other open.
func TestChangeSectionsFoldTheirFoldersSeparately(t *testing.T) {
	files := []repository.File{
		{Path: "dir/staged.txt", Tracked: true, Staged: true},
		{Path: "dir/changed.txt", Tracked: true, Unstaged: true},
	}
	listed := func(collapsed map[string]bool) []string {
		var paths []string
		for _, row := range buildChangeTreeRows(files, "", false, true, true, true, collapsed) {
			if !row.isHeader() && !row.isDirectory() {
				paths = append(paths, row.file.Path)
			}
		}
		return paths
	}
	a := &app{}
	for _, row := range buildChangeTreeRows(files, "", false, true, true, true, nil) {
		if row.isDirectory() && row.staged {
			a.toggleFileTreeDirectory(row.treeScope(), row.directory)
		}
	}
	if got := listed(a.fileTreeCollapsed); !slices.Equal(got, []string{"dir/changed.txt"}) {
		t.Fatalf("closing the staged folder left %q", got)
	}
}

// Folding a folder under Changes keeps it chosen, not the folder of the same
// name above it under Staged Changes.
func TestFoldingAFolderKeepsItsOwnRowChosen(t *testing.T) {
	h, _ := changesTestApp(t, []repository.File{
		{Path: "dir/staged.txt", Status: "M ", Tracked: true, Staged: true},
		{Path: "dir/changed.txt", Status: " M", Tracked: true, Unstaged: true},
	})
	h.app.fileTreeMode = true
	h.refresh()
	for _, staged := range []bool{false, true} {
		for i, row := range h.app.changeRows {
			if row.isDirectory() && row.staged == staged {
				h.app.selectedFile = i
			}
		}
		chosen := h.app.changeRows[h.app.selectedFile]
		for _, step := range []string{"folding", "unfolding"} {
			h.app.toggleFileTreeDirectory(chosen.treeScope(), chosen.directory)
			h.refresh()
			now := h.app.changeRows[h.app.selectedFile]
			if now.directory != chosen.directory || now.staged != staged {
				t.Fatalf("%s the folder (staged %v) chose %q (staged %v)", step, staged, now.directory, now.staged)
			}
		}
	}
}
