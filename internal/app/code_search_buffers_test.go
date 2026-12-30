package app

import (
	"context"
	"strings"
	"testing"

	"github.com/FleetingEcho/flit"
	"github.com/egoist/mygo/ui/editor"
)

func TestCodeSearchUntitledWithoutIndex(t *testing.T) {
	h := menuTestApp(t)
	root := useRealCodeWorkspace(t, h, map[string]string{"disk.txt": "needle"})
	a := h.app
	a.resetCodeSearchIndex()
	a.code.searchIndexWanted = false
	a.settings.FlitStoppedRepositories = []string{canonicalFlitRepositoryRoot(root)}
	codeSearchRequiresIndex = true
	doubleClickAt(t, h.tester, "Empty editor")
	h.refresh()
	d := a.activeCodeDocument()
	d.state.Insert("draft\nα Needle needle\n")
	a.newUntitledCodeFile()
	a.code.sidebar = codeSidebarSearch
	prepareCodeSearchReplacement(t, h, "needle", "thread")
	if got := a.code.searchResults; len(got) != 2 || got[0].Path != d.path || got[0].Line != 2 || got[0].Column != 4 || got[1].Column != 11 {
		t.Fatalf("results %+v, notice %q", got, a.code.searchNotice)
	}
	if !a.code.searchBuffersOnly || !strings.Contains(a.code.searchNotice, "unsaved") {
		t.Fatal(a.code.searchNotice)
	}
	h.refresh()
	if err := h.tester.Click("Open Untitled-1:2:11: α Needle needle"); err != nil {
		t.Fatal(err)
	}
	if a.activeCodeDocument() != d || d.state.SelectedText() != "needle" {
		t.Fatal("did not jump to the original draft")
	}
	a.code.searchPreserveCase = true
	a.startCodeSearchReplaceAll()
	h.waitFor(t, "buffers only", func() bool { return !a.code.searchReplaceRunning && !a.code.searchRunning })
	if got := d.state.Buffer.String(); got != "draft\nα Thread thread\n" || !codeDocumentModified(d) {
		t.Fatalf("%q %s", got, a.code.searchReplaceError)
	}
	if !d.state.Buffer.Undo() || d.state.Buffer.String() != "draft\nα Needle needle\n" {
		t.Fatal("draft undo")
	}
	if got := readCodeReplacementTestFile(t, root, "disk.txt"); got != "needle" {
		t.Fatal("disk changed", got)
	}
}

func TestCodeSearchDirtyShadowsDisk(t *testing.T) {
	h := menuTestApp(t)
	h.app.pathCache = t.TempDir()
	useRealCodeWorkspace(t, h, map[string]string{"edit.txt": "old disk\n", "other.txt": "new word\n"})
	a := h.app
	h.waitFor(t, "Flit", func() bool { return a.code.searchIndex.live != nil })
	defer a.resetCodeSearchIndex()
	codeSearchRequiresIndex = true
	d := openRealCodeDocument(t, h, "edit.txt")
	d.state.Select(0, d.state.Buffer.Len())
	d.state.Insert("new word\n")
	prepareCodeSearchReplacement(t, h, "old", "")
	if len(a.code.searchResults) != 0 {
		t.Fatal("old disk hit", a.code.searchResults)
	}
	prepareCodeSearchReplacement(t, h, "new", "updated")
	if len(a.code.searchResults) != 2 {
		t.Fatal(a.code.searchResults)
	}
	d.state.Insert("late")
	a.startCodeSearchReplaceAll()
	if a.code.searchReplaceRunning || a.code.searchReplaceError == "" {
		t.Fatal("late edit did not stop replacement")
	}
	d.state.Select(0, d.state.Buffer.Len())
	d.state.Insert("")
	prepareCodeSearchReplacement(t, h, "old", "")
	if len(a.code.searchResults) != 0 || a.code.searchNotice != "" {
		t.Fatal("empty draft did not shadow disk")
	}
}

func TestCodeSearchDraftScopeAndSnapshot(t *testing.T) {
	h, _ := newScratchTestApp(t)
	a := h.app
	a.newUntitledCodeFile()
	d := a.activeCodeDocument()
	d.state.Insert("abc ABC abc123")
	o := flit.Options{Query: "a.c", RegularExpr: true, WholeWord: true, Include: "Untitled-*"}
	b := a.captureSearchBuffers(o)
	d.state.Insert(" abc")
	got, err := b.search(t.Context(), o)
	if err != nil || len(got) != 2 {
		t.Fatalf("snapshot changed: %+v %v", got, err)
	}
	o.Folder = "src"
	if len(a.captureSearchBuffers(o)) != 0 {
		t.Fatal("folder included untitled")
	}
	o.Folder = ""
	o.Exclude = "Untitled-*"
	if len(a.captureSearchBuffers(o)) != 0 {
		t.Fatal("excluded draft matched")
	}
	a.code.scope = scopeOpen
	prepareCodeSearchReplacement(t, h, "abc", "")
	if len(a.code.searchResults) != 4 {
		t.Fatal(a.code.searchResults)
	}
	a.snapshot.Root = ""
	a.code.scope = scopeWorkspace
	prepareCodeSearchReplacement(t, h, "abc", "")
	if len(a.code.searchResults) != 4 || !a.code.searchBuffersOnly {
		t.Fatal(a.code.searchResults)
	}
}

func BenchmarkSearchDraft(b *testing.B) {
	buf := editor.NewBuffer(strings.Repeat("local text with no hit\n", 10000) + "needle")
	o := flit.Options{Query: "needle"}
	for b.Loop() {
		got, err := (searchBuffers{"note": buf.Snapshot()}).search(context.Background(), o)
		if err != nil || len(got) != 1 {
			b.Fatal(err)
		}
	}
}

func TestClosingADraftRemovesItsMatchesFromTheList(t *testing.T) {
	h, _ := newScratchTestApp(t)
	a := h.app
	a.newUntitledCodeFile()
	d := a.activeCodeDocument()
	d.state.Insert("needle here\n")
	a.code.scope = scopeOpen
	prepareCodeSearchReplacement(t, h, "needle", "")
	if len(a.code.searchResults) != 1 {
		t.Fatalf("results before closing: %+v", a.code.searchResults)
	}
	a.closeCodeFile(d.path)
	if a.confirm == nil || a.confirm.alternative == nil {
		t.Fatal("closing unsaved text should ask first")
	}
	a.confirm.alternative()
	h.waitFor(t, "refreshed list", func() bool { return !a.code.searchRunning && len(a.code.searchResults) == 0 })
}
