package app

import (
	"testing"
	"time"
)

// The Graph can take the whole window by folding the sidebar and the commit
// details, which come back as they were.
func TestGraphFoldsItsDetailsAndTakesTheWindow(t *testing.T) {
	h := menuTestApp(t)
	h.app.setWorkspaceTab(sectionGraph)
	h.refresh()
	if _, ok := h.tester.Find("Maximize graph"); !ok {
		t.Fatalf("the Graph has no Maximize graph control: %q", h.texts())
	}
	if _, ok := h.tester.Find("Hide commit details"); ok {
		t.Fatal("the Graph still has a control that folds only the details")
	}

	if err := h.tester.Click("Maximize graph"); err != nil {
		t.Fatal(err)
	}
	h.refresh()
	if !h.app.navPaneCollapsed || !h.app.graphDetailCollapsed || !h.app.graphMax.on {
		t.Fatalf("maximize left sidebar folded %v, details folded %v, on %v", h.app.navPaneCollapsed, h.app.graphDetailCollapsed, h.app.graphMax.on)
	}
	if err := h.tester.Click("Restore panel"); err != nil {
		t.Fatal(err)
	}
	h.refresh()
	if h.app.navPaneCollapsed || h.app.graphDetailCollapsed || h.app.graphMax.on {
		t.Fatalf("restore left sidebar folded %v, details folded %v, on %v", h.app.navPaneCollapsed, h.app.graphDetailCollapsed, h.app.graphMax.on)
	}

	// Leaving the Graph while it is maximized brings the panes back.
	if err := h.tester.Click("Maximize graph"); err != nil {
		t.Fatal(err)
	}
	h.refresh()
	h.app.setWorkspaceTab(sectionChanges)
	h.refresh()
	if h.app.graphMax.on || h.app.graphDetailCollapsed || h.app.navPaneCollapsed {
		t.Fatal("the Graph stays maximized on another page")
	}
}

// A list left shut and built again, as on returning to the page, has its
// details right beside the rail, and opens to the width it had.
func TestAListBuiltShutLeavesNoGap(t *testing.T) {
	paneCollapseDuration = 200 * time.Millisecond
	t.Cleanup(func() { paneCollapseDuration = 0 })
	h := menuTestApp(t)
	h.app.setWorkspaceTab(sectionGraph)
	settle := func() {
		for range 5 {
			h.refresh()
			h.tester.Advance(time.Second)
		}
		h.refresh()
	}
	settle()
	detailsX := func() float32 {
		r, ok := h.tester.Find("Copy commit hash")
		if !ok {
			t.Fatalf("the details are gone: %q", h.texts())
		}
		return r.X
	}
	open := detailsX()
	if err := h.tester.Click("Collapse list pane"); err != nil {
		t.Fatal(err)
	}
	settle()
	shut := detailsX()
	h.app.setWorkspaceTab(sectionChanges)
	settle()
	h.app.setWorkspaceTab(sectionGraph)
	settle()
	if got := detailsX(); got < shut-1 || got > shut+1 {
		t.Fatalf("built shut, the details are at %v, not %v beside the rail", got, shut)
	}
	if err := h.tester.Click("Expand list pane"); err != nil {
		t.Fatal(err)
	}
	settle()
	if got := detailsX(); got < open-1 || got > open+1 {
		t.Fatalf("opened again, the details are at %v, not %v", got, open)
	}

	// Maximized, the list is all there is: nothing offers to shut it.
	if err := h.tester.Click("Maximize graph"); err != nil {
		t.Fatal(err)
	}
	settle()
	if _, ok := h.tester.Find("Collapse list pane"); ok {
		t.Fatal("the maximized Graph offers to shut its only pane")
	}
}
