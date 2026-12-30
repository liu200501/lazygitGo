package app

import (
	"os"
	"strings"
	"testing"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
	"github.com/egoist/mygo/ui"
)

// A row's buttons show on the pointer's row and the chosen one, without
// changing the row's height, and the usual one stays at the row's edge.
func TestFileRowButtonsKeepTheRow(t *testing.T) {
	h := menuTestApp(t)
	h.app.snapshot.Files = []repository.File{
		{Path: "one.go", Status: " M", Unstaged: true, Tracked: true}, {Path: "two.go", Status: " M", Unstaged: true, Tracked: true}, {Path: "three.go", Status: " M", Unstaged: true, Tracked: true},
	}
	h.app.setWorkspaceTab(sectionChanges)
	h.refresh()
	h.refresh()
	bounds := func(label string) (ui.Rect, bool) {
		found, ok := h.tester.AccessNamed(label)
		return found.Bounds, ok
	}
	for _, theme := range []string{"Tokyo Night", "GitHub Light", "Windows 98"} {
		h.app.settings.Theme = theme
		h.app.applyBufferFonts()
		h.tester.MoveTo(ui.Point{X: 1, Y: 1})
		h.refresh()
		h.refresh()
		for _, name := range []string{"one.go", "two.go", "three.go"} {
			before, ok := bounds(name)
			if !ok {
				t.Fatalf("%s: no row %s: %q", theme, name, h.texts())
			}
			h.tester.MoveTo(ui.Point{X: before.X + 60, Y: before.Y + before.H/2})
			h.refresh()
			after, _ := bounds(name)
			discard, hasDiscard := bounds("Discard " + name)
			stage, hasStage := bounds("Stage " + name)
			if !hasDiscard || !hasStage {
				t.Fatalf("%s: %s has no buttons under the pointer", theme, name)
			}
			if after.H != before.H {
				t.Errorf("%s: %s is %v high, then %v", theme, name, before.H, after.H)
			}
			if stage.X < discard.X+discard.W || stage.W < 16 || stage.H < 16 {
				t.Errorf("%s: discard at %v, stage at %v", theme, discard, stage)
			}
			if shots := os.Getenv("MYGO_SHOTS"); shots != "" {
				file := strings.ReplaceAll(theme, " ", "") + "-" + strings.TrimSuffix(name, ".go")
				h.tester.MoveTo(ui.Point{X: stage.X + stage.W/2, Y: stage.Y + stage.H/2})
				h.refresh()
				saveScreenshot(t, shots, "row-"+file+"-stage", h.tester)
				h.tester.MoveTo(ui.Point{X: discard.X + discard.W/2, Y: discard.Y + discard.H/2})
				h.refresh()
				saveScreenshot(t, shots, "row-"+file+"-discard", h.tester)
			}
		}
	}
}
