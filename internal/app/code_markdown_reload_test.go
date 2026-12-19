package app

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Discarding changes (or a stash, a pull, another program) rewrites a file the
// editor has open: a document without unsaved edits shows the new text, in the
// source and in the Notion preview, and one with unsaved edits keeps them.
func TestCodeMarkdownFollowsTheFileWhenItChangesOnDisk(t *testing.T) {
	const original = "# Plan\n\nfirst line\n"
	const edited = "# Plan\n\nfirst line\n\nadded by an edit that Discard throws away\n"
	h := menuTestApp(t)
	root := useRealCodeWorkspace(t, h, map[string]string{"plan.md": edited})
	document := openRealCodeDocument(t, h, "plan.md")
	h.tester.Click("Toggle Markdown preview")
	h.refresh()
	h.tester.Click("Edit Markdown preview")
	h.refresh()
	h.refresh()
	if !strings.Contains(document.markdown.doc.Rich().Text().String(), "added by an edit") {
		t.Fatalf("the preview does not show the file: %q", document.markdown.doc.Rich().Text().String())
	}

	// Discard puts the committed text back on disk.
	if err := os.WriteFile(filepath.Join(root, "plan.md"), []byte(original), 0o644); err != nil {
		t.Fatal(err)
	}
	h.app.refreshCleanCodeDocuments()
	h.waitFor(t, "the editor to read the file again", func() bool {
		return document.state.Buffer.String() == original
	})
	h.refresh()
	h.refresh()
	if got := document.markdown.doc.Rich().Text().String(); strings.Contains(got, "added by an edit") {
		t.Fatalf("the Notion preview still shows the discarded text: %q", got)
	}
	if document.state.Buffer.Modified() {
		t.Fatal("a file read again is not an unsaved change")
	}

	// A document with unsaved edits is the user's work: the disk does not win.
	document.state.Buffer.Edit(markdownBufferEdit(original, original+"\nmy own text\n"))
	typed := document.state.Buffer.String()
	if err := os.WriteFile(filepath.Join(root, "plan.md"), []byte(edited), 0o644); err != nil {
		t.Fatal(err)
	}
	h.app.refreshCleanCodeDocuments()
	h.refresh()
	h.refresh()
	if got := document.state.Buffer.String(); got != typed {
		t.Fatalf("unsaved edits were replaced by the disk:\n%q\nwant\n%q", got, typed)
	}
}

// The preview's toolbar has the editor's settings: where dropped pictures go
// and the pictures of the document, in a dialog the editor builds.
func TestCodeMarkdownPreviewOpensItsSettings(t *testing.T) {
	h := menuTestApp(t)
	useRealCodeWorkspace(t, h, map[string]string{"plan.md": "# Plan\n\n![one](assets/one.png)\n"})
	openRealCodeDocument(t, h, "plan.md")
	h.tester.Click("Toggle Markdown preview")
	h.refresh()
	for _, editing := range []bool{false, true} {
		if editing {
			h.tester.Click("Edit Markdown preview")
			h.refresh()
		}
		if err := h.tester.Click("Markdown preview settings"); err != nil {
			t.Fatalf("editing=%v: no settings button: %v", editing, err)
		}
		h.refresh()
		h.refresh()
		if _, ok := h.tester.Find("Images in this document (1)"); !ok {
			t.Fatalf("editing=%v: the settings did not open: %q", editing, h.tester.Texts())
		}
		if err := h.tester.Click("Done"); err != nil {
			t.Fatalf("editing=%v: %v", editing, err)
		}
		h.refresh()
	}
}

// The settings show the folder files go to in full, and the app keeps it
// relative, so it means "beside the document" for every other document too.
func TestCodeMarkdownImageFolderIsShownInFullAndKeptRelative(t *testing.T) {
	h := menuTestApp(t)
	root := useRealCodeWorkspace(t, h, map[string]string{"docs/a.md": "# A\n", "notes/b.md": "# B\n"})
	first := openRealCodeDocument(t, h, "docs/a.md")
	h.tester.Click("Toggle Markdown preview")
	h.refresh()
	second := openRealCodeDocument(t, h, "notes/b.md")
	h.refresh()
	folder := func(document *codeDocument) string {
		settings, _ := document.markdown.doc.ImageSettings()
		return settings.Folder
	}
	if got, want := folder(first), filepath.Join(first.markdown.base, "assets"); got != want || !filepath.IsAbs(got) {
		t.Fatalf("folder of docs/a.md = %q, want %q (workspace %s)", got, want, root)
	}

	chosen, _ := first.markdown.doc.ImageSettings()
	chosen.Folder = filepath.Join(first.markdown.base, "img", "shots")
	h.app.keepMarkdownImageSettings(chosen, first.markdown.base)
	if got := h.app.settings.MarkdownImages.Folder; got != "img/shots" {
		t.Fatalf("kept folder = %q, want it relative", got)
	}
	if got, want := folder(second), filepath.Join(second.markdown.base, "img", "shots"); got != want {
		t.Fatalf("folder of the other document = %q, want %q", got, want)
	}

	// A folder elsewhere stays the full path.
	outside := t.TempDir()
	chosen.Folder = outside
	h.app.keepMarkdownImageSettings(chosen, first.markdown.base)
	if got := h.app.settings.MarkdownImages.Folder; got != outside {
		t.Fatalf("kept folder = %q, want %q", got, outside)
	}
}
