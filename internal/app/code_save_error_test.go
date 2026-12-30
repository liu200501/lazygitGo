package app

import (
	"slices"
	"testing"
	"time"
)

// A save that fails is said in a notification and on a line of its own over the
// document, which leaves the document's buttons at the same place in their row.
func TestFailedSaveKeepsTheButtonsInPlace(t *testing.T) {
	files := map[string]string{"note.txt": "original\n"}
	stubCodeWorkspace(t, files)
	h := menuTestApp(t)
	openCodePageForTest(t, h, 1)
	h.app.openCodeFile("note.txt", 0)
	document := waitForCodeDocument(t, h, "note.txt")
	document.state.Insert("local\n")
	h.refresh()
	before, ok := h.tester.Find("Split the editor right")
	if !ok {
		t.Fatalf("no split button: %q", h.texts())
	}

	files["note.txt"] = "external\n"
	h.app.saveCodeDocument(document)
	if !slices.ContainsFunc(h.app.pendingToasts, func(toast appToast) bool {
		return toast.kind == "error" && toast.title == "Could not save" &&
			toast.description == "note.txt\nThis file changed on disk after it was opened."
	}) {
		t.Fatalf("no notification of the failed save: %+v", h.app.pendingToasts)
	}
	h.app.confirm = nil
	h.refresh()
	after, ok := h.tester.Find("Split the editor right")
	if !ok || after.X != before.X || after.W != before.W {
		t.Errorf("the split button went from %+v to %+v", before, after)
	}
	strip, ok := h.tester.Find("Could not save: This file changed on disk after it was opened.")
	if !ok || strip.Y+strip.H > after.Y {
		t.Fatalf("the error is at %+v (%v), want it over the buttons at %+v", strip, ok, after)
	}

	if err := h.tester.Click("Dismiss notification"); err != nil {
		t.Fatal(err)
	}
	h.tester.Advance(time.Second)
	h.refresh()
	// Trying again asks what to do with the other text, as the save did.
	if err := h.tester.Click("Try again"); err != nil {
		t.Fatal(err)
	}
	if h.app.confirm == nil || h.app.confirm.confirmLabel != "Overwrite" {
		t.Fatalf("confirmation = %+v", h.app.confirm)
	}
	h.app.confirm.run()
	h.app.confirm = nil
	h.refresh()
	if _, ok := h.tester.Find("Try again"); ok || document.saveError != "" {
		t.Errorf("the error stayed after a save: %q", document.saveError)
	}
}
