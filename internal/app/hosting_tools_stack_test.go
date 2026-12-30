package app

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

// A tool's path dialog opens over the Git setup, and closing it leaves
// them there.
func TestToolPathDialogsStackOverHostingSettings(t *testing.T) {
	h := menuTestApp(t)
	h.app.openGitReady(gitReadyGit)
	h.refresh()
	for _, one := range []struct {
		row  string
		open *bool
	}{
		{"Set gh path", &h.app.hostingToolPaths.open},
		{"Set glab path", &h.app.hostingToolPaths.open},
		{"Set git-lfs path", &h.app.gitLFSPathDialog.open},
		{"Set jj path", &h.app.jjPathDialog.open},
	} {
		if err := h.tester.Click(one.row); err != nil {
			t.Fatal(one.row, err)
		}
		h.refresh()
		h.refresh()
		if !*one.open || !h.tester.HasText("Git setup") && !h.tester.HasText("Command-line tools") {
			t.Fatalf("%s: open=%v %q", one.row, *one.open, h.texts())
		}
		issueShot(t, h, "stack-"+one.row[4:6])
		h.tester.Key(0, ui.KeyEscape)
		h.refresh()
		if *one.open || !h.app.gitReady.open {
			t.Fatalf("Escape after %s: dialog=%v settings=%v", one.row, *one.open, h.app.gitReady.open)
		}
	}
}

// Adding or editing a host opens over the list, which stays.
func TestHostingEditorStacksOverTheList(t *testing.T) {
	h := menuTestApp(t)
	h.app.openHostingAccess()
	h.refresh()
	if err := h.tester.Click("Add server"); err != nil {
		t.Fatal(err)
	}
	h.refresh()
	h.refresh()
	if !h.app.hostingAccess.editing || !h.tester.HasText("Add Git host") || !h.tester.HasText("Connect your own Git server") {
		t.Fatalf("over the list: %q", h.texts())
	}
	issueShot(t, h, "stack-editor")
	h.tester.Key(0, ui.KeyEscape)
	h.refresh()
	if h.app.hostingAccess.editing || !h.app.hostingAccess.open || h.tester.HasText("Add Git host") {
		t.Fatalf("Escape closes the editor only: %+v %q", h.app.hostingAccess.open, h.texts())
	}
}
