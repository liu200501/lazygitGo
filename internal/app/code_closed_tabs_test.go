package app

import (
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
)

func openTabsForTest(t *testing.T, files map[string]string, paths ...string) (*harness, map[string]string) {
	t.Helper()
	stubCodeWorkspace(t, files)
	h := menuTestApp(t)
	openCodePageForTest(t, h, len(files))
	for _, path := range paths {
		h.app.openCodeDocumentLocation(path, "", false, 0, 0, true)
		waitForCodeDocument(t, h, path)
	}
	return h, files
}

func TestClosedTabsAreReopenedWhereTheyWere(t *testing.T) {
	gone := ""
	original := closedCodeFileGone
	closedCodeFileGone = func(path string) bool { return gone != "" && filepath.Base(path) == gone }
	t.Cleanup(func() { closedCodeFileGone = original })
	h, _ := openTabsForTest(t, map[string]string{"a.txt": "a", "b.txt": strings.Repeat("line\n", 50), "c.txt": "c"}, "a.txt", "b.txt", "c.txt")
	h.app.code.documents["b.txt"].state.GoTo(editor.Pos{Line: 20, Col: 2})
	h.app.closeCodeFile("b.txt")
	h.refresh()
	h.app.closeCodeFile("a.txt")
	h.refresh()
	h.app.closeCodeFile("c.txt")
	h.refresh()
	if len(h.app.code.allTabs()) != 0 {
		t.Fatalf("still open: %v", h.app.code.allTabs())
	}
	// The key works with no editor left, and passes over a file now gone.
	gone = "c.txt"
	h.tester.Key(ui.Cmd|ui.Shift, ui.KeyW)
	waitForCodeDocument(t, h, "a.txt")
	h.tester.Key(ui.Cmd|ui.Shift, ui.KeyW)
	document := waitForCodeDocument(t, h, "b.txt")
	if got := document.state.CursorPos(); got.Line != 20 || got.Col != 2 {
		t.Fatalf("the caret is at %+v", got)
	}
	if got := h.app.code.allTabs(); !slices.Equal(got, []string{"a.txt", "b.txt"}) {
		t.Fatalf("tabs = %v", got)
	}
	h.app.reopenClosedCodeTab()
	if len(h.app.code.allTabs()) != 2 {
		t.Fatal("a tab was opened that was not closed")
	}
}

func TestUnsavedTextIsComparedWithTheFile(t *testing.T) {
	h, stored := openTabsForTest(t, map[string]string{"a.txt": "one\ntwo\n"}, "a.txt")
	document := h.app.code.documents["a.txt"]
	document.state.Buffer.Edit(editor.Edit{Start: 0, End: 3, Text: "ONE"})
	stored["a.txt"] = "one\r\ntwo\r\nthree\r\n"
	h.refresh()
	h.app.closeCodeFile("a.txt")
	h.refresh()
	if h.app.confirm == nil || h.app.confirm.compare == nil {
		t.Fatal("closing an unsaved file does not offer to compare it")
	}
	if err := h.tester.Click("Compare"); err != nil {
		t.Fatal(err)
	}
	h.waitFor(t, "the comparison", func() bool { return h.app.code.comparison != nil })
	if h.app.confirm != nil || h.app.code.documents["a.txt"] != document {
		t.Fatal("comparing closed the file or left the question open")
	}
	h.refresh()
	h.app.code.comparison.restore()
	if got := document.state.Buffer.String(); got != "one\ntwo\nthree\n" {
		t.Fatalf("restored %q", got)
	}
	h.app.compareWithSaved(document)
	yieldToBackground()
	h.refresh()
	if h.app.code.comparison != nil {
		t.Fatal("equal texts were compared")
	}
}

func TestReplaceTextEditsChangeOnlyWhatDiffers(t *testing.T) {
	apply := func(old string, edits []editor.Edit) string {
		buffer := editor.NewBuffer(old)
		buffer.Edit(edits...)
		return buffer.String()
	}
	long := strings.Repeat("same\n", 40)
	for _, test := range [][2]string{
		{"", "a\n"}, {"a\n", ""}, {"a", "a\n"}, {"a\n", "a"}, {"a\nb\nc\n", "a\nB\nc\n"}, {"b\n", "a\nb\n"}, {"a\n", "a\nb\n"},
		{"x=1\n" + long + "y=2\n", "x = 1\n" + long + "y = 2\n"}, {"é\n", "è\n"}, {"界a\n", "畍a\n"}, {"a\n\n\nb\n", "a\n\nb\n"},
		{"--a\n++b\n", "++b\n--a\n"}, {long + "end", long + "END"},
	} {
		edits := replaceTextEdits(test[0], 0, test[1])
		if got := apply(test[0], edits); got != test[1] {
			t.Errorf("%q became %q, want %q", test[0], got, test[1])
		}
	}
	edits := replaceTextEdits("x=1\n"+long+"y=2\n", 5, "x = 1\n"+long+"y = 2\n")
	if len(edits) != 2 || edits[0] != (editor.Edit{Start: 6, End: 7, Text: " = "}) {
		t.Fatalf("edits = %+v", edits)
	}
	if replaceTextEdits("a", 0, "a") != nil {
		t.Fatal("equal texts have edits")
	}
}
