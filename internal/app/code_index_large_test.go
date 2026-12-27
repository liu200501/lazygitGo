package app

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/FleetingEcho/flit"
)

// A folder with a great many files is indexed only once the user has said so,
// and then whole, though the Explorer lists a part of it.
func TestLargeFolderIsIndexedOnlyAfterAsking(t *testing.T) {
	if !flit.Supported() {
		t.Skip("Flit is unavailable on this platform")
	}
	h := menuTestApp(t)
	a := h.app
	required := codeSearchRequiresIndex
	codeSearchRequiresIndex = true
	t.Cleanup(func() { codeSearchRequiresIndex = required })
	a.session = nil
	a.snapshot.Root, a.pathCache = t.TempDir(), t.TempDir()
	for _, name := range []string{"first.txt", "deep/hidden.txt", "node_modules/x/skipped.txt"} {
		full := filepath.Join(a.snapshot.Root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(full), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte("needle in "+name), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	a.settings.SearchExcludedDirectories = []string{"node_modules"}
	previous := listPlainCodeFiles
	t.Cleanup(func() { listPlainCodeFiles = previous })
	listPlainCodeFiles = func(string) (plainFileList, error) {
		return plainFileList{Paths: []string{"first.txt"}, Truncated: true}, nil
	}
	t.Cleanup(a.resetCodeSearchIndex)
	a.setWorkspaceTab(sectionCode)
	h.refresh()
	h.waitFor(t, "the list", func() bool { return a.code.filesLoaded })
	a.startCodeSearchIndex()
	h.refresh()
	click := func(name string) {
		t.Helper()
		if err := h.tester.Click(name); err != nil {
			t.Fatal(err)
		}
		h.refresh()
	}
	click("Large folder, not indexed")
	if !h.tester.HasText("Index this large folder?") || a.code.searchIndex.busy {
		t.Fatal("the button does not ask first")
	}
	if dir := os.Getenv("MYGO_SHOTS"); dir != "" {
		saveScreenshot(t, dir, "index-large", h.tester)
	}
	click("Cancel")
	if a.confirm != nil || a.code.indexWhole || a.code.searchIndex.busy || a.code.searchIndex.requested {
		t.Fatal("Cancel started the index")
	}
	click("Large folder, not indexed")
	click("Index anyway")
	h.waitFor(t, "the index", func() bool { return a.code.searchIndex.status == flit.StatusReady })
	if want := []string{"deep/hidden.txt", "first.txt"}; !slices.Equal(a.code.wholeFiles, want) || !slices.Equal(a.code.files, []string{"first.txt"}) {
		t.Fatalf("indexed %v, listed %v", a.code.wholeFiles, a.code.files)
	}
	a.code.searchQuery = "needle"
	a.beginCodeSearch()
	h.waitFor(t, "both files", func() bool { return !a.code.searchRunning && len(a.code.searchResults) == 2 })

	// Reading the list again keeps the index as it is.
	a.requestCodeFiles()
	h.waitFor(t, "the list again", func() bool { return !a.code.filesLoading })
	if a.codeIndexHeld() || a.code.searchIndex.live == nil {
		t.Fatal("the index was dropped")
	}
}

func TestWholeFolderListEndsAtItsLimitAndWhenStopped(t *testing.T) {
	root := t.TempDir()
	for _, name := range []string{"a", "b", "c"} {
		if err := os.WriteFile(filepath.Join(root, name), nil, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := listWholeFolder(context.Background(), root, nil, true, 2); err == nil {
		t.Fatal("a folder over the limit was listed in part")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := listWholeFolder(ctx, root, nil, true, 9); !errors.Is(err, context.Canceled) {
		t.Fatalf("a stopped list went on: %v", err)
	}
}
