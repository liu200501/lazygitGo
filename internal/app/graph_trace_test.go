package app

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

// traceHistory is newest first: main is m3-m2-m1-m0, "topic" forked from m1
// and was merged by m3, and "open" forked from m1 and is still its own tip.
func traceHistory() []repository.Commit {
	commit := func(hash string, parents ...string) repository.Commit {
		return repository.Commit{Hash: hash, ShortHash: hash, Subject: "subject " + hash, Parents: parents}
	}
	history := []repository.Commit{
		commit("open", "m1"),
		commit("m3", "m2", "t2"),
		commit("t2", "t1"),
		commit("m2", "m1"),
		commit("t1", "m1"),
		commit("m1", "m0"),
		commit("m0"),
	}
	history[1].Marks = &repository.CommitMarks{Refs: []repository.CommitRef{{Name: "main", Kind: repository.CommitRefBranch}}}
	return history
}

func litCommits(t *graphTraced) []string {
	var out []string
	for hash := range t.commits {
		out = append(out, hash)
	}
	slices.Sort(out)
	return out
}

func TestGraphTraceLineAndRelated(t *testing.T) {
	commits := traceHistory()
	layout := newGraphLayout(commits)
	for _, tc := range []struct {
		from          string
		line, related []string
	}{
		// A topic commit: its line runs down to the root and up into the merge.
		{"t1", []string{"m0", "m1", "m3", "t1", "t2"}, []string{"m0", "m1", "m3", "t1", "t2"}},
		// A commit on main: the line stays on main, while everything built on
		// it includes both branches.
		{"m1", []string{"m0", "m1", "m2", "m3"}, []string{"m0", "m1", "m2", "m3", "open", "t1", "t2"}},
		{"open", []string{"m0", "m1", "open"}, []string{"m0", "m1", "open"}},
	} {
		if got := litCommits(traceLine(commits, layout, tc.from)); !slices.Equal(got, tc.line) {
			t.Errorf("line of %s = %v, want %v", tc.from, got, tc.line)
		}
		if got := litCommits(traceRelated(commits, tc.from)); !slices.Equal(got, tc.related) {
			t.Errorf("related to %s = %v, want %v", tc.from, got, tc.related)
		}
	}
	// The merge's other side is not part of main's line.
	if line := traceLine(commits, layout, "m2"); line.edge("m3", "t2") || !line.edge("m3", "m2") {
		t.Errorf("edges of main's line = %v", line.edges)
	}
}

func TestClickingAGraphDotHighlightsAndEscapeStops(t *testing.T) {
	h, _ := historyHarness(t)
	h.app.workspaceTab = sectionGraph
	// All branches: no filter of its own, so the graph lists the snapshot.
	h.app.graphFilter.applied, h.app.graphFilter.defaulted = repository.CommitFilter{}, false
	h.app.snapshot.Commits = traceHistory()
	h.app.snapshotSeq++
	for range 4 {
		h.refresh()
	}
	row, ok := h.tester.Find("subject t1")
	if !ok {
		t.Fatalf("no row for t1: %q", h.tester.Texts())
	}
	// A click on the text only chooses the commit.
	h.tester.ClickAt(ui.Point{X: row.X + 4, Y: row.Y + row.H/2})
	h.refresh()
	if h.app.graphTrace.hash != "" {
		t.Fatalf("a click on the subject highlighted %q", h.app.graphTrace.hash)
	}
	// The dot sits in t1's lane, in the gutter left of the row's text.
	item, ok := h.tester.AccessByRole(ui.RoleListItem, "subject t1")
	if !ok {
		t.Fatal("t1 has no list row")
	}
	rows := graphLayout(h.app.visibleCommits())
	at := slices.IndexFunc(h.app.visibleCommits(), func(c repository.Commit) bool { return c.Hash == "t1" })
	pitch := graphPitch(graphLaneCount(rows))
	dot := ui.Point{X: item.Bounds.X + 6 + graphLanePad + (float32(rows[at].pos)+0.5)*pitch, Y: item.Bounds.Y + item.Bounds.H/2}
	h.tester.ClickAt(dot)
	h.refresh()
	h.refresh()
	if h.app.graphTrace.hash != "t1" {
		t.Fatalf("a click on t1's dot highlighted %q", h.app.graphTrace.hash)
	}
	for _, text := range []string{"Branch line", "All related"} {
		if !h.tester.HasText(text) {
			t.Fatalf("the highlight bar lacks %q: %q", text, h.tester.Texts())
		}
	}
	h.tester.Key(0, ui.KeyEscape)
	h.refresh()
	h.refresh()
	if h.app.graphTrace.hash != "" || h.tester.HasText("All related") {
		t.Fatal("Escape did not stop the highlighting")
	}
}

func TestTheHighlightButtonFollowsTheChosenCommit(t *testing.T) {
	h, _ := historyHarness(t)
	h.app.workspaceTab = sectionGraph
	h.app.graphFilter.applied, h.app.graphFilter.defaulted = repository.CommitFilter{}, false
	h.app.snapshot.Commits = traceHistory()
	h.app.snapshotSeq++
	for range 4 {
		h.refresh()
	}
	h.tester.Resize(1600, 900)
	h.refresh()
	if err := h.tester.Click("Highlight this branch"); err != nil {
		t.Fatal(err)
	}
	h.refresh()
	for _, hash := range []string{"t1", "open"} {
		if err := h.tester.Click("subject " + hash); err != nil {
			t.Fatal(err)
		}
		h.refresh()
		if got := h.app.graphTraceHash(); got != hash {
			t.Fatalf("the highlight is on %q, want the chosen %q", got, hash)
		}
	}
	if err := h.tester.Click("Highlight this branch"); err != nil {
		t.Fatal(err)
	}
	h.refresh()
	if h.app.graphTracing() {
		t.Fatal("the button did not take the highlight off")
	}
}

// Neither a long subject nor a narrow list pane pushes the highlight's close
// button out of the pane.
func TestTheHighlightBarStaysInThePane(t *testing.T) {
	h, _ := historyHarness(t)
	h.app.workspaceTab = sectionGraph
	h.app.graphFilter.applied, h.app.graphFilter.defaulted = repository.CommitFilter{}, false
	h.app.snapshot.Commits = traceHistory()
	h.app.snapshot.Commits[4].Subject = strings.Repeat("git://git.kernel.org/pub/scm/", 6)
	h.app.snapshotSeq++
	for range 4 {
		h.refresh()
	}
	h.app.toggleGraphTrace("t1")
	for _, percent := range []float32{25, 55} {
		h.app.graphListPercent = percent
		redraw()
		for _, width := range []float32{900, 1150, 1500, 2200} {
			h.tester.Resize(width, 700)
			for range 4 {
				h.refresh()
			}
			row, ok := h.tester.AccessByRole(ui.RoleListItem, "subject m3")
			closing, found := h.tester.AccessByRole(ui.RoleButton, "Stop highlighting")
			if !ok || !found {
				t.Fatalf("at %v%% of %v: row %v, close button %v", percent, width, ok, found)
			}
			if end, edge := closing.Bounds.X+closing.Bounds.W, row.Bounds.X+row.Bounds.W; end > edge+1 {
				t.Errorf("at %v%% of %v the close button ends at %v, past the pane at %v", percent, width, end, edge)
			}
		}
	}
}

// A graph with more branches than fit pans to the chosen commit's lane, and a
// sideways scroll over the lanes pans it by hand.
func TestAWideGraphPansItsLanes(t *testing.T) {
	h, _ := historyHarness(t)
	h.app.workspaceTab = sectionGraph
	h.app.graphFilter.applied, h.app.graphFilter.defaulted = repository.CommitFilter{}, false
	var commits []repository.Commit
	for i := range 45 {
		hash := fmt.Sprintf("tip%02d", i)
		commits = append(commits, repository.Commit{Hash: hash, ShortHash: hash, Subject: "subject " + hash, Parents: []string{"root"}})
	}
	h.app.snapshot.Commits = append(commits, repository.Commit{Hash: "root", ShortHash: "root", Subject: "root"})
	h.app.snapshotSeq++
	for range 4 {
		h.refresh()
	}
	h.app.selectedCommit = 44
	h.app.commitList.ScrollTo(44, s.Center)
	for range 6 {
		h.refresh()
	}
	followed := h.app.graphPan
	if followed <= 0 {
		t.Fatalf("the graph did not follow the last lane: pan %v", followed)
	}
	item, ok := h.tester.AccessByRole(ui.RoleListItem, "subject tip44")
	if !ok {
		t.Fatal("tip44 has no list row")
	}
	over := ui.Point{X: item.Bounds.X + 40, Y: item.Bounds.Y + item.Bounds.H/2}
	h.tester.Wheel(over, -60, 0, true, 0)
	h.refresh()
	if got := h.app.graphPan; got != followed-60 {
		t.Fatalf("a sideways scroll left the pan at %v, want %v", got, followed-60)
	}
	// A scroll down the list is the list's own.
	h.tester.Wheel(over, 0, -30, true, 0)
	h.refresh()
	if got := h.app.graphPan; got != followed-60 {
		t.Fatalf("a vertical scroll panned the graph to %v", got)
	}
}

// Folding the panes around the Graph, and changing its rows, keep the place in
// the list.
func TestTheGraphKeepsItsPlace(t *testing.T) {
	h, _ := historyHarness(t)
	h.app.workspaceTab = sectionGraph
	h.app.graphFilter.applied, h.app.graphFilter.defaulted = repository.CommitFilter{}, false
	// One line at the top, then forty-five branches far below it.
	var commits []repository.Commit
	for i := range 100 {
		commits = append(commits, repository.Commit{Hash: fmt.Sprintf("m%03d", i), Subject: fmt.Sprintf("main %03d", i), Parents: []string{fmt.Sprintf("m%03d", i+1)}})
	}
	for i := range 45 {
		commits = append(commits, repository.Commit{Hash: fmt.Sprintf("tip%02d", i), Subject: fmt.Sprintf("tip %02d", i), Parents: []string{"m100"}})
	}
	h.app.snapshot.Commits = append(commits, repository.Commit{Hash: "m100", Subject: "root"})
	h.app.snapshotSeq++
	for range 4 {
		h.refresh()
	}
	h.app.selectedCommit = 144
	h.app.commitList.ScrollTo(144, s.Center)
	for range 6 {
		h.refresh()
	}
	if h.app.graphPan <= 0 {
		t.Fatal("the graph did not pan to the last branch")
	}
	first, _ := h.app.commitList.Visible()
	for _, step := range []func(){h.app.toggleMaximizeGraph, h.app.toggleMaximizeGraph, h.app.toggleGraphRows} {
		step()
		redraw()
		for range 6 {
			h.refresh()
		}
		if at, last := h.app.commitList.Visible(); at > first+2 || last < first {
			t.Fatalf("the list moved from row %d to %d..%d", first, at, last)
		}
	}
}
