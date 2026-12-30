package app

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/FleetingEcho/flit"
	"github.com/FleetingEcho/lazygitGo/internal/repository"
	"github.com/egoist/mygo/ui/editor"
)

func TestEditorReviewSearchRealGit(t *testing.T) {
	staged := strings.Replace(realHunkBase, "two", "marker staged", 1)
	dir, session := newRealHunkRepository(t, staged)
	runGitIn(t, dir, "add", "lines.txt")
	changed := strings.NewReplacer("three", "marker first", "five", "marker second").Replace(staged)
	writeRealHunkFile(t, dir, changed)
	files := []repository.File{{Path: "lines.txt", Tracked: true, Staged: true, Unstaged: true}}
	reader := requireWorkingTreeDiffSession(session)
	search := func(scope editorScope, query string) []flit.Match {
		t.Helper()
		hits, err := searchEditorDiff(context.Background(), reader, files, scope, flit.Options{Query: query, RegularExpr: true}, 100)
		if err != nil {
			t.Fatal(err)
		}
		return hits
	}
	hits := search(scopeAdded, "MARKER")
	if len(hits) != 3 || hits[1].Line != 5 || searchMatchDiff(hits[1]).hunk != 1 || searchMatchDiff(hits[2]).kind != "Staged" {
		t.Fatalf("added: %+v", hits)
	}
	if deleted := search(scopeRemoved, "^(two|five)$"); len(deleted) != 2 || deleted[0].Line != 5 || searchMatchDiff(deleted[0]).sign != "-" {
		t.Fatalf("removed: %+v", deleted)
	}
	if len(search(scopeBoth, "four")) != 0 {
		t.Fatal("context matched")
	}
	p := *searchMatchDiff(hits[1]).patch
	if editorRunForLine(p, 5) != 1 {
		t.Fatal("second run in same Git hunk lost")
	}
	state := &editor.DiffState{}
	state.SetPatch(p)
	state.GoToHunk(1)
	i, inside := state.CurrentHunk()
	if !inside || i != 1 {
		t.Fatalf("current run %d %v", i, inside)
	}
	patch := realCurrentHunkPatch(t, session, files[0], false, i, false)
	applyRealHunkPreview(t, session, patch, repository.PatchIndex, false)
	if got := search(scopeAdded, "marker first"); len(got) != 1 || searchMatchDiff(got[0]).kind != "Unstaged" {
		t.Fatalf("wrong change staged: %+v", got)
	}
	if got := search(scopeAdded, "marker second"); len(got) != 1 || searchMatchDiff(got[0]).kind != "Staged" {
		t.Fatalf("second change missing: %+v", got)
	}
}

func TestEditorReviewHistory(t *testing.T) {
	dir := t.TempDir()
	now := time.Now()
	for i := 0; i < 33; i++ {
		if err := saveEditorHistory(dir, "main.go", strings.Repeat("x", i), "Manual", now.Add(time.Duration(i))); err != nil {
			t.Fatal(err)
		}
	}
	entries, err := historyEntries(dir, "main.go", now)
	if err != nil || len(entries) != 30 {
		t.Fatalf("%v %d", err, len(entries))
	}
	data, err := os.ReadFile(filepath.Join(dir, entries[0]))
	if err != nil || len(data) != 32 {
		t.Fatal("wrong newest version")
	}
	if saveEditorHistory(dir, ".env.local", "secret", "Manual", now) == nil {
		t.Fatal("sensitive file stored")
	}
	if names, _ := historyEntries(dir, "main.go", now.Add(31*24*time.Hour)); len(names) != 0 {
		t.Fatal("history did not expire")
	}
}

func TestEditorReviewNavigationAndCompare(t *testing.T) {
	stubCodeWorkspace(t, map[string]string{"a.txt": "first\nsecond\n", "b.txt": "third\n"})
	h := menuTestApp(t)
	a := h.app
	a.pathUserData = t.TempDir()
	openCodePageForTest(t, h, 2)
	a.openPinnedCodeFile("a.txt", 2)
	waitForCodeDocument(t, h, "a.txt")
	a.openCodeFile("b.txt", 1)
	waitForCodeDocument(t, h, "b.txt")
	a.navigateCodeHistory(true)
	if pos := a.currentCodeNavigationLocation(); pos.path != "a.txt" || pos.line != 2 {
		t.Fatalf("back: %+v", pos)
	}
	a.navigateCodeHistory(false)
	if pos := a.currentCodeNavigationLocation(); pos.path != "b.txt" {
		t.Fatalf("forward: %+v", pos)
	}
	a.compareEditorText("test", "old", "new")
	h.refresh()
	if err := h.tester.Click("Close"); err != nil {
		t.Fatal("comparison close missing")
	}
	h.refresh()
	if a.code.comparison != nil {
		t.Fatal("comparison still open")
	}
	if got := aiSnippet("a.md", "```", 2, 3); got != "### a.md:2-3\n\n````md\n```\n````" {
		t.Fatal(got)
	}
}

func TestEditorReviewScopedFiles(t *testing.T) {
	a := &app{}
	a.snapshot.Files = []repository.File{{Path: "a", Staged: true}, {Path: "b", Unstaged: true}}
	a.review.files = map[string]bool{"a": true}
	for scope, want := range map[editorScope]string{scopeStaged: "a", scopeUnstaged: "b", scopeUnreviewed: "b"} {
		got := a.scopedEditorFiles(scope)
		if len(got) != 1 || got[0].Path != want {
			t.Fatalf("scope %d: %v", scope, got)
		}
	}
	a.code.scope = scopeChanged
	a.code.searchResults = []flit.Match{{Path: "a"}}
	allowed := a.editorReplaceTargets()
	if !allowed["a"] || allowed["b"] {
		t.Fatal("replacement expanded beyond matches")
	}
}

func TestEditorReviewRestore(t *testing.T) {
	stubCodeWorkspace(t, map[string]string{"a.txt": "before"})
	h := menuTestApp(t)
	a := h.app
	a.pathUserData = t.TempDir()
	openCodePageForTest(t, h, 1)
	a.openPinnedCodeFile("a.txt", 1)
	d := waitForCodeDocument(t, h, "a.txt")
	dir := a.historyDir(d)
	if err := saveEditorHistory(dir, d.path, "checkpoint", "Manual", time.Now()); err != nil {
		t.Fatal(err)
	}
	a.openEditorHistory(d, dir, 0)
	h.waitFor(t, "history preview", func() bool { return a.code.comparison != nil })
	h.refresh()
	if err := h.tester.Click("Restore to editor"); err != nil {
		t.Fatal(err)
	}
	h.refresh()
	if d.state.Buffer.String() != "checkpoint" || !d.state.Buffer.Modified() {
		t.Fatal("checkpoint was not restored as a buffer edit")
	}
}

func TestEditorReviewAutomaticHistory(t *testing.T) {
	stubCodeWorkspace(t, map[string]string{"a.txt": "first"})
	h := menuTestApp(t)
	a := h.app
	a.pathUserData = t.TempDir()
	openCodePageForTest(t, h, 1)
	a.openPinnedCodeFile("a.txt", 1)
	d := waitForCodeDocument(t, h, "a.txt")
	dir := a.historyDir(d)
	d.state.Buffer.Reset("second")
	a.advanceEditorHistory(d, "External")
	if _, err := os.Stat(dir); !os.IsNotExist(err) {
		t.Fatal("history recorded without opt-in")
	}
	a.code.historyEnabled = true
	d.state.Buffer.Reset("third")
	a.advanceEditorHistory(d, "External")
	h.waitFor(t, "saved external history", func() bool {
		historyLock.Lock()
		defer historyLock.Unlock()
		names, err := historyEntries(dir, d.path, time.Now())
		if err != nil || len(names) != 1 {
			return false
		}
		data, err := os.ReadFile(filepath.Join(dir, names[0]))
		return err == nil && string(data) == "second"
	})
}

func TestEditorReviewDiffReplaceShortcut(t *testing.T) {
	stubCodeWorkspace(t, map[string]string{"a.txt": "example"})
	h := menuTestApp(t)
	h.app.pathUserData = t.TempDir()
	openCodePageForTest(t, h, 1)
	h.app.code.scope = scopeRemoved
	h.app.focusCodeReplace()
	h.refresh()
	if h.app.code.searchReplaceOpen {
		t.Fatal("replace offered for a deleted line")
	}
}
