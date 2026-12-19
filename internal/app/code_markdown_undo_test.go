package app

import (
	"strings"
	"testing"
)

// An edit in the preview of a file that ends with a footnote's definition
// keeps the file's final newline and the preview's Undo: the editor writes
// such a file without the newline at every edit, and the newline went back
// through the editor, which read its source again and so lost its history.
func TestMarkdownEditBeforeAFootnoteKeepsUndo(t *testing.T) {
	const source = "# P\n\nLast. [^1]\n\n> [!NOTE]\n> careful\n\n[^1]: fn text\n"
	h := menuTestApp(t)
	useRealCodeWorkspace(t, h, map[string]string{"plan.md": source})
	document := openRealCodeDocument(t, h, "plan.md")
	for _, name := range []string{"Toggle Markdown preview", "Edit Markdown preview", "Markdown preview"} {
		if err := h.tester.Click(name); err != nil {
			t.Fatal(err)
		}
		h.refresh()
	}
	doc := document.markdown.doc
	text := doc.Text().String()
	at := len([]rune(text[:strings.Index(text, "careful")])) + len("careful")
	doc.SetSelection(at, at)
	h.refresh()
	h.tester.Type("X")
	h.refresh()
	h.refresh()
	if got, want := document.state.Buffer.String(), strings.Replace(source, "careful", "carefulX", 1); got != want {
		t.Fatalf("file:\n%q\nwant:\n%q", got, want)
	}
	if !doc.Rich().CanUndo() {
		t.Fatal("Undo is disabled after typing")
	}
}
