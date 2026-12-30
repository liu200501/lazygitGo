package app

import (
	"slices"
	"testing"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

func TestCodeExplorerScopes(t *testing.T) {
	stubCodeWorkspace(t, map[string]string{"src/one.go": "one", "two.go": "two", "other.go": "other"})
	h := menuTestApp(t)
	a := h.app
	a.pathUserData = t.TempDir()
	openCodePageForTest(t, h, 3)
	a.snapshot.Files = []repository.File{{Path: "two.go", Unstaged: true}, {Path: "src/one.go", Staged: true}, {Path: "deleted.go", Deleted: true, Unstaged: true}}
	a.code.scope = scopeRemoved
	check := func(want ...string) {
		t.Helper()
		h.refresh()
		if !slices.Equal(a.code.visiblePaths, want) || a.code.scope != scopeRemoved || len(a.code.files) != 3 {
			t.Fatalf("scope %d: got %v, want %v", a.code.explorer.scope, a.code.visiblePaths, want)
		}
	}
	if err := h.tester.Click("Filter files"); err != nil {
		t.Fatal(err)
	}
	h.refresh()
	if err := h.tester.Click("Changed files"); err != nil {
		t.Fatal(err)
	}
	check("src/one.go", "two.go")
	a.code.filter = "go"
	a.setExplorerScope(scopeStaged)
	check("src/one.go")
	a.setExplorerScope(scopeUnstaged)
	check("two.go")
	a.code.filter = ""
	a.setExplorerScope(scopeUnreviewed)
	a.review.files = map[string]bool{"two.go": true}
	check("src/one.go")
	a.setExplorerScope(scopeOpen)
	check()
	a.openPinnedCodeFile("other.go", 1)
	waitForCodeDocument(t, h, "other.go")
	check("other.go")
	a.code.searchFolder = "src"
	a.setExplorerScope(scopeChanged)
	check("src/one.go")
	a.code.searchFolder = ""
	a.setExplorerScope(scopeWorkspace)
	check("other.go", "src/one.go", "two.go")
}

func TestCodeScopeCounts(t *testing.T) {
	a := &app{}
	if a.editorScopeCount(true) != "" || a.editorScopeCount(false) != "" {
		t.Fatal("All files should hide the badge")
	}
	a.code.explorer.scope = scopeChanged
	a.code.explorer.paths = []string{"one", "src/two"}
	a.code.scope = scopeStaged
	a.snapshot.Files = []repository.File{{Path: "one", Staged: true}, {Path: "one", Staged: true}, {Path: "src/two", Unstaged: true}}
	if a.editorScopeCount(true) != "2" || a.editorScopeCount(false) != "1" {
		t.Fatal("expected independent unique counts")
	}
	a.code.searchFolder = "src"
	if a.editorScopeCount(true) != "1" || a.editorScopeCount(false) != "0" {
		t.Fatal("expected folder counts including zero")
	}
}
