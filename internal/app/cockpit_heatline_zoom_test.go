package app

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

func TestHeatLineZoomKeepsThePointerWeekAndReturnsToAll(t *testing.T) {
	var in cockpitInsights
	in.zoomHeatLine(50, 0.5, 2)
	if !in.lineZoomed || in.lineLast-in.lineFirst+1 != 25 {
		t.Fatalf("zoomed to %d..%d", in.lineFirst, in.lineLast)
	}
	if mid := in.lineFirst + 12; mid < 23 || mid > 26 {
		t.Fatalf("the centre moved: %d..%d", in.lineFirst, in.lineLast)
	}
	in.zoomHeatLine(50, 0, 100)
	// The pointer was at the window's left edge, so that week stays put.
	if got := in.lineLast - in.lineFirst + 1; got != 4 || in.lineFirst != 13 {
		t.Fatalf("limit/left edge: %d..%d", in.lineFirst, in.lineLast)
	}
	in.zoomHeatLine(50, 0.5, 0.01)
	if in.lineZoomed {
		t.Fatal("zooming out to everything should clear the zoom")
	}
}

func TestHeatLinePanStaysInsideTheWeeks(t *testing.T) {
	in := cockpitInsights{lineFirst: 10, lineLast: 19, lineZoomed: true}
	in.panHeatLine(50, 1000)
	if in.lineLast != 49 || in.lineFirst != 40 {
		t.Fatalf("right: %d..%d", in.lineFirst, in.lineLast)
	}
	in.panHeatLine(50, -1000)
	if in.lineFirst != 0 || in.lineLast != 9 {
		t.Fatalf("left: %d..%d", in.lineFirst, in.lineLast)
	}
	in.panHeatLine(50, 0.2)
	if in.lineFirst != 1 {
		t.Fatalf("a fraction still moves one week: %d", in.lineFirst)
	}
}

func TestHeatLineZoomedInShowsDaysAndOpensOneDay(t *testing.T) {
	h, _ := menuTestAppWithCalls(t)
	a := h.app
	a.setWorkspaceTab(sectionOverview)
	now := time.Now()
	summary := repository.ContributorSummary{Contributors: []repository.Contributor{{
		Name: "A", CommitTimes: []int64{now.Add(-48 * time.Hour).Unix(), now.Unix(), now.Unix()},
	}}}
	insights := &a.cockpit.insights
	insights.heatmap = buildCommitHeatmap(summary, heatmapMaxWeeks, now)
	insights.heatTotal, insights.heatLoaded, insights.heatmapLine = insights.heatmap.Total, true, true
	insights.healthLoaded = true
	a.cockpit.contributors.unavailable = false
	tester := ui.NewTester(a.cockpitView, 1920, 1000)
	t.Cleanup(tester.Close)
	tester.Frame()
	tester.Frame()
	plot, ok := tester.Find("Commits per week")
	if !ok {
		t.Fatalf("the line plot is missing; texts=%v visible=%v err=%q", tester.Texts(), a.cockpitHeatmapVisible(), insights.heatErr)
	}
	x, y := plot.X+plot.W/2, plot.Y+plot.H/2
	for i := 0; i < 8 && !(insights.lineZoomed && insights.lineLast-insights.lineFirst+1 <= heatLineDailyWeeks); i++ {
		tester.Pinch(ui.Point{X: x, Y: y}, 1.6)
		tester.Frame()
	}
	if !insights.lineZoomed || insights.lineLast-insights.lineFirst+1 > heatLineDailyWeeks {
		t.Fatalf("pinching did not zoom in to days: zoomed=%v %d..%d", insights.lineZoomed, insights.lineFirst, insights.lineLast)
	}
	tester.Frame()
	tester.Frame()
	if a.crash != "" {
		t.Fatalf("zoomed line crashed: %s", a.crash)
	}
	// The window follows the pointer, so today is not in view: pan to the end.
	insights.lineFirst, insights.lineLast = len(insights.heatmap.Weeks)-5, len(insights.heatmap.Weeks)-1
	a.changed()
	tester.Frame()
	tester.Frame()
	plot, _ = tester.Find("Commits per week")
	// Today is the last day in range, so it is the plot's last point.
	tester.ClickAt(ui.Point{X: plot.X + plot.W - 2, Y: plot.Y + plot.H/2})
	if !insights.day.open || insights.day.days != 1 {
		t.Fatalf("clicking a day did not open that day: open=%v days=%d", insights.day.open, insights.day.days)
	}
}
