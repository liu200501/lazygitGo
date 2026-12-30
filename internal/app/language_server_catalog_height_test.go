package app

import (
	"os"
	"testing"
)

// The list of language servers reaches the foot of its page, in a window of any
// height, and scrolls by itself there.
func TestLanguageServerCatalogFillsThePage(t *testing.T) {
	h, _ := historyHarness(t)
	h.app.pathUserData = t.TempDir()
	h.app.openSettingsSection(settingsPageLSP)
	for _, height := range []float32{520, 1100} {
		h.tester.Resize(1280, height)
		h.refresh()
		h.refresh()
		list, ok := h.tester.AccessNamed("Language server results")
		done, found := h.tester.AccessNamed("Done")
		if !ok || !found {
			t.Fatalf("at %v: no list or no Done button", height)
		}
		if gap := done.Bounds.Y - (list.Bounds.Y + list.Bounds.H); gap < 0 || gap > 60 || list.Bounds.H < 80 {
			t.Errorf("at %v: the list is %v high and ends %v above Done", height, list.Bounds.H, gap)
		}
	}
	if dir := os.Getenv("MYGO_SHOTS"); dir != "" {
		saveScreenshot(t, dir, "lsp", h.tester)
	}
}
