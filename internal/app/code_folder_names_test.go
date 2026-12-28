package app

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func writeFolderFiles(t *testing.T, root string, names ...string) {
	t.Helper()
	for _, name := range names {
		full := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(name), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

func TestFolderNamesAreAllFilesBelow(t *testing.T) {
	root := t.TempDir()
	writeFolderFiles(t, root, "top.txt", "a/b/c/deep.txt", "a/one.txt", "z/last.txt", ".git/config", "a/.git/HEAD", "a/node_modules/x/index.js")
	want := []string{"a/b/c/deep.txt", "a/one.txt", "top.txt", "z/last.txt"}
	if got := listFolderNames(context.Background(), root, []string{"node_modules"}, 100); !slices.Equal(got, want) {
		t.Fatalf("names = %v", got)
	}
	// Files alone: a limit also stops the reading of a folder, whose entries
	// come in no order, so folders among them would leave fewer files.
	flat := t.TempDir()
	writeFolderFiles(t, flat, "one.txt", "two.txt", "three.txt")
	if got := listFolderNames(context.Background(), flat, nil, 2); len(got) != 2 {
		t.Fatalf("a limit of 2 gave %v", got)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if got := listFolderNames(ctx, root, nil, 100); len(got) != 0 {
		t.Fatalf("a stopped read gave %v", got)
	}
}

// A plain folder with too many files is listed as its folders are opened, and
// the filter and the palette find the files of those that are not.
func TestLargeFolderIsListedAsItIsOpened(t *testing.T) {
	h := menuTestApp(t)
	a := h.app
	a.session = nil
	a.snapshot.Root, a.pathCache = t.TempDir(), t.TempDir()
	writeFolderFiles(t, a.snapshot.Root, "first.txt", "alpha/seen.txt", "deep/er/treasure.txt", "deep/note.txt", "deep/.git/HEAD", "node_modules/pkg/treasure.js")
	a.settings.SearchExcludedDirectories = []string{"node_modules"}
	previous := listPlainCodeFiles
	t.Cleanup(func() { listPlainCodeFiles = previous })
	listPlainCodeFiles = func(string) (plainFileList, error) {
		return plainFileList{Paths: []string{"alpha/seen.txt", "first.txt"}, ExtraDirectories: []string{"deep"}, Truncated: true}, nil
	}
	t.Cleanup(a.resetCodeSearchIndex)
	a.setWorkspaceTab(sectionCode)
	h.refresh()
	h.waitFor(t, "the top of the folder", func() bool {
		h.refresh()
		return a.code.filesLoaded && h.tester.HasText("first.txt") && h.tester.HasText("deep") && h.tester.HasText("node_modules")
	})
	if h.tester.HasText("Too many files; showing the first 25000 in this folder") || h.tester.HasText("note.txt") {
		t.Fatalf("the list is not by folder: %q", h.texts())
	}
	click := func(name string) {
		t.Helper()
		if err := h.tester.Click(name); err != nil {
			t.Fatal(err)
		}
		h.refresh()
	}
	click("deep")
	if !h.tester.HasText("note.txt") || !h.tester.HasText("er") || h.tester.HasText(".git") || a.code.names.loading || a.code.names.paths != nil {
		t.Fatalf("the folder did not open by itself: %q", h.texts())
	}
	click("er")
	if !h.tester.HasText("treasure.txt") {
		t.Fatalf("the folder below did not open: %q", h.texts())
	}
	// Reading the list again keeps both open.
	a.requestCodeFiles()
	h.waitFor(t, "the list again", func() bool { return !a.code.filesLoading })
	h.refresh()
	if !h.tester.HasText("treasure.txt") {
		t.Fatalf("reading again closed the folders: %q", h.texts())
	}
	click("deep")

	// As after opening the folder anew, with nothing opened in it.
	a.code.ignoredFiles, a.code.ignoredDirs = nil, map[string]bool{"alpha": false, "deep": false}
	a.code.namesChanged()
	a.code.filter = "treasure"
	a.syncCodeTree()
	h.waitFor(t, "a file of a folder that was not opened", func() bool {
		h.refresh()
		return slices.Equal(a.code.visiblePaths, []string{"deep/er/treasure.txt"})
	})
	if h.tester.HasText("Looking through the whole folder…") {
		t.Fatal("the read is over and still told of")
	}
	if specs := workspaceFileSpecs(a, "treas"); len(specs) != 1 || specs[0].Label != "deep/er/treasure.txt" {
		t.Fatalf("the palette finds %+v", specs)
	}
	if specs := workspaceFileSpecs(a, "treasure.txt"); len(specs) != 1 {
		t.Fatalf("a longer query finds %+v", specs)
	}
	if !slices.Equal(a.code.files, []string{"alpha/seen.txt", "first.txt"}) {
		t.Fatalf("the list became %v", a.code.files)
	}
	a.code.filter = ""
	a.syncCodeTree()
	a.forgetFolderNames()
	h.refresh()
	if a.code.names.paths != nil || !h.tester.HasText("first.txt") {
		t.Fatal("the names were kept, or the tree did not come back")
	}
}
