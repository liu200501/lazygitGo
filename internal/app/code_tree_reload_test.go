package app

import "testing"

// Reading the file list again must not swap the tree for a loading screen.
func TestCodeTreeStaysWhileTheListIsReadAgain(t *testing.T) {
	h := menuTestApp(t)
	useRealCodeWorkspace(t, h, map[string]string{"note.txt": "note\n"})
	h.app.syncCodeTree()
	h.refresh()
	h.app.code.filesLoading = true
	h.refresh()
	if !h.tester.HasText("note.txt") || h.tester.HasText("Loading files…") {
		t.Fatalf("the tree was replaced while loading: %v", h.tester.Texts())
	}
}
