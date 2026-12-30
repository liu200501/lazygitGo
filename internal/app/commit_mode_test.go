package app

import (
	"slices"
	"testing"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

// History and Graph are one sidebar page; a button in the list's header moves
// between them, and the page reopens in the mode it was left in.
func TestCommitModeButtonSwitchesBetweenGraphAndHistory(t *testing.T) {
	h := menuTestApp(t)
	h.app.pathUserData = t.TempDir()
	if slices.Contains(h.app.visibleSections(), sectionHistory) {
		t.Fatalf("the sidebar lists History as a page of its own: %v", h.app.visibleSections())
	}
	h.openSection(t, sectionGraph)
	h.app.selectedCommit = 1
	if err := h.tester.Click("Show commits"); err != nil {
		t.Fatalf("leave the graph: %v", err)
	}
	h.refresh()
	if h.app.workspaceTab != sectionHistory {
		t.Fatalf("the mode button left the page on %d, want History", h.app.workspaceTab)
	}
	if !h.app.settings.CommitsAsHistory {
		t.Fatal("the mode was not remembered")
	}
	if h.app.navSelected != slices.Index(h.app.visibleSections(), sectionGraph) {
		t.Fatalf("the sidebar lost the commit row while in History: row %d", h.app.navSelected)
	}
	if got := commitHashAt(h.app.visibleCommits(), h.app.selectedCommit); got == "" {
		t.Fatalf("the chosen commit was lost across the switch: %q", got)
	}

	// Another page and back through the sidebar's row returns to History.
	h.openSection(t, sectionBranches)
	h.app.openNavSection(sectionGraph)
	h.refresh()
	if h.app.workspaceTab != sectionHistory {
		t.Fatalf("the commit row opened %d, want the mode it was left in", h.app.workspaceTab)
	}
	if err := h.tester.Click("Show graph"); err != nil {
		t.Fatalf("return to the graph: %v", err)
	}
	h.refresh()
	if h.app.workspaceTab != sectionGraph || h.app.settings.CommitsAsHistory {
		t.Fatalf("the mode button did not return to the graph: tab %d", h.app.workspaceTab)
	}
}

// A filter the user shaped follows them to the other mode; the default does not.
func TestCommitModeCarriesAShapedFilter(t *testing.T) {
	h := menuTestApp(t)
	h.app.pathUserData = t.TempDir()
	h.openSection(t, sectionGraph)
	h.app.workspacePaneCollapsed[sectionGraph] = true
	graph := h.app.commitQueryFor(sectionGraph)
	graph.applied = repository.CommitFilter{Query: "Second"}
	graph.draft = graph.applied
	graph.defaulted = false
	h.app.toggleCommitMode()
	h.refresh()
	history := h.app.commitQueryFor(sectionHistory)
	if h.app.workspaceTab != sectionHistory || history.applied.Query != "Second" || history.defaulted {
		t.Fatalf("the filter did not follow to History: tab %d, %+v", h.app.workspaceTab, history.applied)
	}
	if !h.app.workspacePaneCollapsed[sectionHistory] {
		t.Fatal("a folded list pane opened again on the switch")
	}
}

// Switching between History and Graph shows the commits the filter already
// found, without reading them again.
func TestCommitModeSwitchDoesNotSearchAgain(t *testing.T) {
	a := newApp(fakeOpener{})
	filter := repository.CommitFilter{Author: "Ada", Branch: "main"}
	a.settings.CommitsAsHistory = true
	history := a.commitQueryFor(sectionHistory)
	history.applied, history.draft = filter, filter
	history.matches = []repository.Commit{
		{Hash: "c3", Parents: []string{"c2"}}, {Hash: "c2", Parents: []string{"c1"}}, {Hash: "c1"},
	}
	history.limit = 100
	if !a.reuseCommitResults(sectionHistory, sectionGraph, filter) {
		t.Fatal("the matches were not reused")
	}
	graph := a.commitQueryFor(sectionGraph)
	if len(graph.matches) != 3 || graph.loading || graph.token != 1 || !commitFiltersEqual(graph.applied, filter) {
		t.Fatalf("graph = %+v", graph)
	}
	// An order the lanes cannot be drawn from is read again, not reused.
	history.matches = []repository.Commit{{Hash: "c1"}, {Hash: "c2", Parents: []string{"c1"}}}
	if a.reuseCommitResults(sectionHistory, sectionGraph, filter) {
		t.Fatal("parents before children were reused")
	}
	// A search still running is not stood in for.
	history.matches, history.loading = history.matches[:0:0], true
	if a.reuseCommitResults(sectionGraph, sectionHistory, filter) && !graph.loading {
		t.Log("reused from the finished graph")
	}
	history.loading = true
	graph.loading = true
	if a.reuseCommitResults(sectionGraph, sectionHistory, filter) {
		t.Fatal("a running search was reused")
	}
}
