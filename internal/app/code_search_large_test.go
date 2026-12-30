//go:build linux || darwin || freebsd || netbsd || openbsd || illumos || windows

package app

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/FleetingEcho/flit"
)

func TestFlitLargeReadOnlyDialog(t *testing.T) {
	for _, dark := range []bool{false, true} {
		h := menuTestApp(t)
		h.tester.SetDark(dark)
		h.app.pathUserData = t.TempDir()
		h.app.snapshot.Root = t.TempDir()
		name := "events.log"
		writeCodeTestFile(t, h.app.snapshot.Root, name, strings.Repeat("x", flit.MaxFileSize)+"\nreadOnlyMarker\nthree")
		matches, err := searchLiveIndex(t, openTestSearchIndex(t, h.app.snapshot.Root, []string{name}), []string{name}, flit.Options{Query: "readOnlyMarker"})
		if err != nil || len(matches) != 1 || !matches[0].InLargeFile() {
			t.Fatal(matches, err)
		}
		m := matches[0]
		h.app.code.searchResults = matches
		if h.app.hasWritableSearchResults() {
			t.Fatal("large file exposed to replace")
		}
		h.app.openCodeSearchMatch(m)
		h.waitFor(t, "preview", func() bool { return h.app.confirm != nil })
		if !h.app.confirm.informational || h.app.code.documents[name] != nil || !h.tester.HasText("Large file preview (read-only)") {
			t.Fatal(dark, h.texts())
		}
	}
}

// openTestSearchIndex builds the index of root outside a window.
func openTestSearchIndex(t *testing.T, root string, paths []string) *codeSearchIndexState {
	t.Helper()
	directory := filepath.Join(t.TempDir(), "index")
	live, _, _, err := flit.Open(t.Context(), t.Context(), directory, root, paths, flit.OpenOptions{LargeLimit: largeLimitBytes(0)})
	if err != nil || live == nil {
		t.Fatal(err)
	}
	t.Cleanup(live.Close)
	return &codeSearchIndexState{live: live, directory: directory}
}

func TestFlitLargeExplicitIgnoredScope(t *testing.T) {
	root := t.TempDir()
	runGitIn(t, root, "init", "--quiet")
	writeCodeTestFile(t, root, ".gitignore", "*.log\n")
	writeCodeTestFile(t, root, "logs/private.log", strings.Repeat("x", flit.MaxFileSize)+"privateMarker")
	writeCodeTestFile(t, root, "logs/listed.json", strings.Repeat("x", flit.MaxFileSize)+"privateMarker")
	paths := []string{"logs/listed.json"}
	state := openTestSearchIndex(t, root, paths)
	o := flit.Options{Folder: "logs", Query: "privateMarker"}
	listed := scopedCodeSearchPaths(t.Context(), root, paths, o, nil)
	got, err := searchLiveIndex(t, state, listed, o)
	if err != nil || len(got) != 2 {
		t.Fatal(got, err)
	}
	got, err = searchLiveIndex(t, state, paths, flit.Options{Query: o.Query})
	if err != nil || len(got) != 1 || got[0].Path != paths[0] {
		t.Fatal(got, err)
	}
	cached, err := os.ReadDir(filepath.Join(state.directory, "flit-large.idx"))
	if err != nil || len(cached) != 1 {
		t.Fatal(cached, err)
	}
}

func TestFlitLargeMixedWorkspaceReplace(t *testing.T) {
	h := menuTestApp(t)
	h.app.pathCache = t.TempDir()
	h.app.pathUserData = t.TempDir()
	body := strings.Repeat("a", flit.MaxFileSize) + "needle"
	root := useRealCodeWorkspace(t, h, map[string]string{"small.txt": "needle", "events.log": body})
	h.waitFor(t, "live large index", func() bool { return h.app.code.searchIndex.live != nil && !h.app.code.searchIndex.busy })
	h.app.code.searchQuery = "needle"
	h.app.code.searchReplaceQuery = "changed"
	h.app.beginCodeSearch()
	h.waitFor(t, "both files", func() bool { return !h.app.code.searchRunning })
	if len(h.app.code.searchResults) != 2 || h.app.code.searchNotice == "" {
		t.Fatalf("matches=%v error=%s notice=%s", h.app.code.searchResults, h.app.code.searchError, h.app.code.searchNotice)
	}
	h.app.startCodeSearchReplaceAll()
	h.waitFor(t, "replace", func() bool { return !h.app.code.searchReplaceRunning && !h.app.code.searchRunning })
	for name, want := range map[string]string{"small.txt": "changed", "events.log": body} {
		got, err := os.ReadFile(filepath.Join(root, name))
		if err != nil || string(got) != want {
			t.Fatal(name, err, len(got))
		}
	}
	h.app.resetCodeSearchIndex()
}
