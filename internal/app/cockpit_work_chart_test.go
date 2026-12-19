package app

import (
	"fmt"
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

// The Working tree card's pie and legend stay inside the card at every window
// size, also with the narrowest two-column cards and a large interface font.
func TestOverviewWorkingTreePieStaysInsideItsCard(t *testing.T) {
	for _, test := range []struct {
		width, height int
		fontSize      float64
		conflicts     bool
	}{
		{720, 480, 0, false},
		{940, 600, 0, false}, // the narrowest cards that share a row
		{940, 600, 18, true},
		{1040, 700, 18, true},
		{1280, 720, 0, false},
		{1440, 900, 0, true},
		{3840, 2160, 0, false},
	} {
		t.Run(fmt.Sprintf("%dx%d font %g conflicts %t", test.width, test.height, test.fontSize, test.conflicts), func(t *testing.T) {
			h, _ := menuTestAppWithCalls(t)
			h.app.setWorkspaceTab(sectionOverview)
			h.app.cockpit.workPie = true
			if test.fontSize > 0 {
				h.app.settings.FontSize = test.fontSize
			}
			if test.conflicts {
				h.app.snapshot.Files = append(h.app.snapshot.Files, repository.File{Path: "three.txt", HasMergeConflicts: true})
			}
			h.tester.Resize(float32(test.width), float32(test.height))
			for range 4 {
				h.refresh()
			}
			// Scroll down the page and keep the frame that shows the most of the card.
			var card, pie ui.Rect
			var legend []ui.Rect
			for range 100 {
				var shownCard, shownPie ui.Rect
				var shownLegend []ui.Rect
				for _, info := range h.tester.AccessAll() {
					switch {
					case info.Name == tr("Working tree") && info.Role == ui.RoleGroup:
						// The card comes first, then the chart inside it.
						if shownCard.W == 0 {
							shownCard = info.Bounds
						} else {
							shownPie = info.Bounds
						}
					case shownCard.W > 0 && (info.Name == tr("Staged") || info.Name == tr("Modified") || info.Name == tr("Untracked")):
						shownLegend = append(shownLegend, info.Bounds)
					}
				}
				if shownCard.H > card.H {
					card, pie, legend = shownCard, shownPie, shownLegend
				}
				h.tester.Scroll(ui.Point{X: float32(test.width) / 2, Y: float32(test.height) / 2}, 0, 30)
				h.refresh()
			}
			if pie.W < cockpitWorkPieMinWidth || pie.H < cockpitWorkPieMinSize {
				t.Fatalf("pie is cut off or missing: card=%+v pie=%+v", card, pie)
			}
			if pie.X < card.X || pie.Y < card.Y || pie.X+pie.W > card.X+card.W-8 || pie.Y+pie.H > card.Y+card.H-6 {
				t.Fatalf("pie leaves its card: card=%+v pie=%+v", card, pie)
			}
			if len(legend) < 3 {
				t.Fatalf("legend is missing rows: %+v", legend)
			}
			for _, row := range legend {
				if row.W <= 0 || row.X+row.W > card.X+card.W-8 {
					t.Fatalf("legend leaves its card: card=%+v row=%+v", card, row)
				}
			}
		})
	}
}

// Switching between the bars and the pie leaves the card as high as it was,
// also where the card is stacked on its own and takes only what it needs.
func TestOverviewWorkingTreeCardKeepsItsHeight(t *testing.T) {
	for _, test := range []struct {
		conflicts bool
		fontSize  float64
	}{{false, 0}, {true, 0}, {false, 18}, {true, 18}} {
		conflicts := test.conflicts
		var heights [2]float32
		for i, pie := range []bool{false, true} {
			h, _ := menuTestAppWithCalls(t)
			h.app.setWorkspaceTab(sectionOverview)
			h.app.cockpit.workPie = pie
			if test.fontSize > 0 {
				h.app.settings.FontSize = test.fontSize
			}
			if conflicts {
				h.app.snapshot.Files = append(h.app.snapshot.Files, repository.File{Path: "three.txt", HasMergeConflicts: true})
			}
			h.tester.Resize(720, 480)
			for range 4 {
				h.refresh()
			}
			for range 100 {
				for _, info := range h.tester.AccessAll() {
					// The card comes before the chart inside it.
					if info.Name == tr("Working tree") && info.Role == ui.RoleGroup {
						heights[i] = max(heights[i], info.Bounds.H)
						break
					}
				}
				h.tester.Scroll(ui.Point{X: 360, Y: 240}, 0, 30)
				h.refresh()
			}
		}
		if heights[0] == 0 || heights[0] != heights[1] {
			t.Errorf("conflicts %t font %g: the card is %v high with bars and %v with the pie", conflicts, test.fontSize, heights[0], heights[1])
		}
	}
}
