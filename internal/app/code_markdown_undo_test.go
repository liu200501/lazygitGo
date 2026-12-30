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

// Reading a file's pictures is not an edit of the user's: Undo is off until
// there is one, and undoing it leaves the pictures.
func TestMarkdownPicturesAreNoUndoStep(t *testing.T) {
	const source = "# P\n\n![A](a.png)\n\nLast.\n"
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
	shown := func() bool {
		for _, run := range doc.Text().Runs(0, doc.Text().Len()) {
			if at := run.Attributes.Attachment; at != nil {
				return at.Image != nil || at.Draw != nil
			}
		}
		return false
	}
	if !shown() {
		t.Fatal("the picture has neither its image nor a placeholder")
	}
	if doc.Rich().CanUndo() {
		t.Fatal("Undo is enabled in a file just opened")
	}
	n := doc.Text().Len()
	doc.SetSelection(n, n)
	h.refresh()
	h.tester.Type("X")
	h.refresh()
	doc.Rich().Undo()
	h.refresh()
	if got := document.state.Buffer.String(); got != source {
		t.Fatalf("undone to %q", got)
	}
	if doc.Rich().CanUndo() || !shown() {
		t.Fatalf("after undoing: can undo %v, picture shown %v", doc.Rich().CanUndo(), shown())
	}
}
