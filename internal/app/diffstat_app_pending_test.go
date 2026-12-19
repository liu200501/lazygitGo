package app

import (
	"github.com/egoist/mygo/ui"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
	"testing"
)

func TestFileInfoCountsAreGreenAndRed(t *testing.T) {
	h, _ := changesTestApp(t, []repository.File{
		{Path: "new.c", Status: "??", Unstaged: true, LinesAdded: 154},
	})
	if h.tester.HasText("+154 −0") {
		t.Fatal("the file info still draws its counts as one muted text element")
	}
	if !h.tester.HasText("Open file in editor") {
		t.Fatalf("the selected file's details did not render: %q", h.texts())
	}
	// The list's highlighted row has the same counts in its own shades, so
	// look only beside the file info's state badge.
	badge, ok := h.tester.Find("Unstaged")
	if !ok {
		t.Fatal("the file info has no state badge")
	}
	theme := themeForSettings(h.app.settings, true)
	beside := ui.Rect{X: badge.X + badge.W, Y: badge.Y, W: 120, H: badge.H}
	if !areaHasColor(h.tester, beside, theme.Success) {
		t.Error("the file-info additions are not drawn in the theme's success color")
	}
	if !areaHasColor(h.tester, beside, theme.Danger) {
		t.Error("the file-info deletions are not drawn in the theme's danger color")
	}
}
