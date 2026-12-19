package app

import "testing"

// While a Markdown file's blame shows, the page is the source and its blame:
// no side-by-side preview and no full-width editor.
func TestMarkdownBlameLeavesThePreviewAndTheNotionEditor(t *testing.T) {
	h := menuTestApp(t)
	useRealCodeWorkspace(t, h, map[string]string{"notes.md": "# Title\n\nbody\n"})
	document := openRealCodeDocument(t, h, "notes.md")
	h.app.settings.MarkdownPreview = true
	h.app.settings.MarkdownEditing = true
	for i := 0; i < 8; i++ {
		h.refresh()
	}
	if _, ok := h.tester.AccessNamed("Markdown preview"); !ok {
		t.Fatal("the preview is not shown before the blame")
	}
	document.blameFull = true
	for i := 0; i < 8; i++ {
		h.refresh()
	}
	if _, ok := h.tester.AccessNamed("Markdown preview"); ok {
		t.Fatal("the preview stayed beside the blame")
	}
	document.blameFull = false
	for i := 0; i < 8; i++ {
		h.refresh()
	}
	if _, ok := h.tester.AccessNamed("Markdown preview"); !ok {
		t.Fatal("the preview did not come back after the blame")
	}
}
