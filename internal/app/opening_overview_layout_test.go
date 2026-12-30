package app

import (
	"fmt"
	"testing"

	"github.com/egoist/mygo/ui"
)

// The placeholders of the Overview stand where its cards come to stand, in a
// window of any size: a gap under them would fill as the page opens.
func TestOpeningOverviewStandsWhereThePageDoes(t *testing.T) {
	titles := map[overviewSkeleton]string{
		skelContributors: "Contributors", skelHeatmap: "Commit activity", skelLanguages: "Languages",
		skelWorkingTree: "Working tree", skelCommits: "Commit history", skelBranches: "Branch health",
		skelCollaboration: "Collaboration", skelRecent: "Recent activity",
	}
	t.Cleanup(func() { skeletonCardShown = nil })
	for _, size := range [][2]float32{{640, 700}, {900, 640}, {1100, 1400}, {1280, 800}, {1600, 1100}, {1920, 1080}, {2560, 1440}, {3840, 2160}} {
		t.Run(fmt.Sprint(size[0], "x", size[1]), func(t *testing.T) {
			h, _ := menuTestAppWithCalls(t)
			a := h.app
			settle := func(view func()) *ui.Tester {
				tester := ui.NewTester(view, size[0], size[1])
				t.Cleanup(tester.Close)
				tester.SetPreferences(ui.Preferences{ReduceMotion: true})
				for range 4 {
					redraw()
					tester.Frame()
				}
				return tester
			}
			shown := map[overviewSkeleton]ui.Rect{}
			skeletonCardShown = func(kind overviewSkeleton, r ui.Rect) { shown[kind] = r }
			settle(func() { a.openingOverview(&openingWorkspace{}) })
			skeletonCardShown = nil
			page := settle(a.cockpitView)
			for kind := skelContributors; kind <= skelRecent; kind++ {
				real, ok := page.AccessNamed(titles[kind])
				if !ok {
					t.Errorf("no card %q", titles[kind])
					continue
				}
				got, want := shown[kind], real.Bounds
				// A page that has to scroll is as long as what the repository gives it.
				if size[1] >= 1080 {
					for _, off := range []float32{got.X - want.X, got.Y - want.Y, got.W - want.W, got.H - want.H} {
						if off > 18 || off < -18 {
							t.Errorf("%s: placeholder %v, card %v", titles[kind], got, want)
							break
						}
					}
				}
			}
			if foot := shown[skelRecent].Y + shown[skelRecent].H; foot < size[1]-2*cardGap() {
				t.Errorf("the placeholders end at %v, %v above the foot", foot, size[1]-foot)
			}
		})
	}
}
