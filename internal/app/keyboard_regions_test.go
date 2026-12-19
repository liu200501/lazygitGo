package app

import (
	"fmt"
	"sort"
	"strings"
	"testing"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
	"github.com/egoist/mygo/ui"
)

// The one rule every arrow follows between regions.
func TestRegionTargetRule(t *testing.T) {
	rects := map[string]ui.Rect{
		"toolbar-row": {X: 900, Y: 10, W: 300, H: 30},  // at the window's end
		"header-row":  {X: 300, Y: 60, W: 280, H: 24},  // a panel's header
		"list":        {X: 300, Y: 90, W: 300, H: 600}, // under the header
		"details":     {X: 620, Y: 60, W: 600, H: 630}, // beside the list
		"status-row":  {X: 1000, Y: 760, W: 200, H: 24},
		"card":        {X: 300, Y: 800, W: 900, H: 200},
		"in-card-row": {X: 320, Y: 810, W: 200, H: 24}, // inside the card
	}
	for _, tc := range []struct {
		from   string
		dx, dy float32
		want   string
	}{
		// Straight up, the span across overlapping.
		{"list", 0, -1, "header-row"},
		// Straight down from the toolbar would be the details pane, which
		// overlaps; nearest straight on wins.
		{"toolbar-row", 0, 1, "details"},
		// The details pane leads down to the status bar's row.
		{"details", 0, 1, "status-row"},
		// Sideways: the region beside.
		{"list", 1, 0, "details"},
		{"details", -1, 0, "list"},
		// A region inside another lies no way from it: the card goes up to
		// the status row, not to its own header row...
		{"card", 0, -1, "status-row"},
		// ...but Down goes into it, onto the row it holds, and Up from that
		// row leaves the card for the list straight above.
		{"card", 0, 1, "in-card-row"},
		{"in-card-row", 0, -1, "list"},
		// Nothing above the toolbar's row.
		{"toolbar-row", 0, -1, ""},
	} {
		if got := regionTargetIn(rects, tc.from, tc.dx, tc.dy); got != tc.want {
			t.Errorf("from %s going (%v,%v): %q, want %q", tc.from, tc.dx, tc.dy, got, tc.want)
		}
	}
	// With nothing straight on, the nearest one that way by how far on and
	// across together, of those that lie more that way than across.
	side := map[string]ui.Rect{
		"column-top": {X: 120, Y: 277, W: 310, H: 48}, // the left column's top
		"header":     {X: 497, Y: 223, W: 656, H: 18}, // the far side's header, a little higher
		"toolbar":    {X: 1159, Y: 55, W: 221, H: 32}, // far up and far across
		"list":       {X: 190, Y: 200, W: 370, H: 640},
		"path-row":   {X: 104, Y: 870, W: 14, H: 14},
		"status-row": {X: 1306, Y: 864, W: 76, H: 26},
		"below-list": {X: 565, Y: 960, W: 40, H: 20},
	}
	for _, tc := range []struct {
		from   string
		dx, dy float32
		want   string
	}{
		// Up from a column's top does not jump across the page.
		{"column-top", 0, -1, ""},
		// Below and a little to the side: the nearest by on and across.
		{"list", 0, 1, "below-list"},
		// Along the status bar: the row at its other end, straight on.
		{"path-row", 1, 0, "status-row"},
	} {
		if got := regionTargetIn(side, tc.from, tc.dx, tc.dy); got != tc.want {
			t.Errorf("from %s going (%v,%v): %q, want %q", tc.from, tc.dx, tc.dy, got, tc.want)
		}
	}
}

// On every page, the arrow keys reach every region from the page's first
// pane: no region is an island only Tab or the pointer can get to.
func TestEveryRegionOfEveryPageIsReachableWithTheArrows(t *testing.T) {
	for _, section := range []int{sectionChanges, sectionHistory, sectionBranches, sectionStash, sectionTags, sectionOverview, sectionCode} {
		t.Run(workspaceSections[section], func(t *testing.T) {
			s, tt, _ := newShellTester(t, repository.Snapshot{Root: "/work/project"})
			tab := readyShellTab(s, "/work/project")
			s.activate(s.indexOf(tab))
			a := tab.app
			// A repository, not a plain folder, which has no sidebar.
			a.session = fakeSession{snapshot: a.snapshot}
			// Something on every page, so its panes are drawn as they are
			// in use.
			a.snapshot.Files = []repository.File{{Path: "docs/guide.md", Status: " M", Tracked: true, Unstaged: true}}
			a.snapshot.Branch = "main"
			a.snapshot.Commits = []repository.Commit{
				{Hash: "c2", ShortHash: "c2", Subject: "Second", Parents: []string{"c1"}},
				{Hash: "c1", ShortHash: "c1", Subject: "First"},
			}
			a.snapshot.Branches = []repository.Branch{{Name: "main", Head: true}, {Name: "feature"}}
			a.snapshot.Stashes = []repository.Stash{{Index: 0, Name: "WIP", Hash: "s0"}}
			a.snapshot.Tags = []repository.Tag{{Name: "v1.0.0"}}
			if section == sectionOverview {
				a.session = overviewShowcaseSession()
				a.prepareCockpit()
			}
			a.workspaceTab = section
			tt.Resize(1400, 900)
			for i := 0; i < 10; i++ {
				redraw()
				tt.Frame()
			}
			rects := a.regionRects()
			start := a.primaryKeyboardPane()
			if _, ok := rects[start]; !ok {
				start = "sidebar"
			}
			missed := unreachableRegions(a, start)
			if len(missed) > 0 {
				t.Errorf("from %s the arrows never reach: %s", start, strings.Join(missed, "; "))
			}
		})
	}
}

// unreachableRegions are the regions the four arrows never reach from start,
// each with where it sits. Use the complete runtime rule, including its
// fallback to the window toolbar above a page.
func unreachableRegions(a *app, start string) []string {
	rects := a.regionRects()
	seen := map[string]bool{start: true}
	queue := []string{start}
	for len(queue) > 0 {
		from := queue[0]
		queue = queue[1:]
		for _, d := range [][2]float32{{0, -1}, {0, 1}, {-1, 0}, {1, 0}} {
			if to := a.regionTarget(from, d[0], d[1]); to != "" && !seen[to] {
				seen[to] = true
				queue = append(queue, to)
			}
		}
	}
	var missed []string
	for id, r := range rects {
		if !seen[id] {
			missed = append(missed, id+" "+rectString(r))
		}
	}
	sort.Strings(missed)
	return missed
}

func rectString(r ui.Rect) string {
	return fmt.Sprintf("(%.0f,%.0f %.0fx%.0f)", r.X, r.Y, r.W, r.H)
}

// Right from the workspace sidebar enters every page: its main pane, or on a
// page with none yet, as Compare refs before a comparison, its first field.
func TestSidebarRightEntersEveryPage(t *testing.T) {
	for _, section := range []int{sectionCompare, sectionChanges, sectionBranches, sectionOverview, sectionCode} {
		t.Run(workspaceSections[section], func(t *testing.T) {
			s, tt, _ := newShellTester(t, repository.Snapshot{Root: "/work/project"})
			tab := readyShellTab(s, "/work/project")
			s.activate(s.indexOf(tab))
			a := tab.app
			// A repository, not a plain folder, which has no sidebar.
			a.session = fakeSession{snapshot: a.snapshot}
			a.snapshot.Files = []repository.File{{Path: "docs/guide.md", Status: " M", Tracked: true, Unstaged: true}}
			a.snapshot.Branch = "main"
			a.snapshot.Branches = []repository.Branch{{Name: "main", Head: true}}
			if section == sectionOverview {
				a.session = overviewShowcaseSession()
				a.prepareCockpit()
			}
			a.workspaceTab = section
			tt.Resize(1400, 900)
			frames := func() {
				for i := 0; i < 8; i++ {
					redraw()
					tt.Frame()
				}
			}
			frames()
			a.keyboardGo("", "sidebar")
			s.invalidate()
			frames()
			if a.regionFocused != "sidebar" {
				t.Fatalf("the keyboard could not focus the sidebar (focus in %q)", a.regionFocused)
			}
			tt.Key(0, ui.KeyRight)
			frames()
			region := a.regionFocused
			r, ok := a.regionRects()[region]
			sidebar := a.keyboardRects["sidebar"]
			if !ok || region == "sidebar" || r.X < sidebar.X+sidebar.W || r.Y > 800 {
				t.Fatalf("Right from the sidebar went to %q %v, not into the page", region, r)
			}
		})
	}
}
