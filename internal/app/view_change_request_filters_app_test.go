package app

import (
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/FleetingEcho/lazygitGo/internal/forge"
)

func TestChangeRequestFilterDialogHeightDoesNotJumpWhenFacetsLoad(t *testing.T) {
	a := newApp(fakeOpener{})
	a.changeRequests.filterOpen = true
	a.changeRequests.facetsLoading = true
	tester := ui.NewTester(a.changeRequestFilterModal, 900, 760)
	t.Cleanup(tester.Close)
	redraw()
	tester.Frame()
	loading := changeRequestFilterDialogBounds(t, tester)

	a.changeRequests.facetsLoading = false
	a.changeRequests.facetsLoaded = true
	a.changeRequests.facets = forge.Facets{
		People: []string{"alice", "bob"}, Labels: []string{"bug", "feature"},
	}
	redraw()
	tester.Frame()
	loaded := changeRequestFilterDialogBounds(t, tester)
	if loading.H != loaded.H {
		t.Fatalf("filter dialog height changed after facets loaded: loading=%+v loaded=%+v", loading, loaded)
	}
}

// openFilterDialog opens the dialog over a loaded list, with its suggestions.
func openFilterDialog(t *testing.T) (*harness, func() string) {
	t.Helper()
	h, session := actionTestApp(t)
	h.app.openChangeRequestFilters()
	h.waitFor(t, "the suggestions", func() bool { return !h.app.changeRequests.facetsLoading })
	h.app.changeRequests.facets = forge.Facets{People: []string{"alice", "albert", "bob"}, Labels: []string{"bug"}, Viewer: "me-myself"}
	h.refresh()
	return h, func() string {
		h.waitFor(t, "the list", func() bool { return !h.app.changeRequests.loading })
		h.refresh()
		last := ""
		for _, call := range session.recorded() {
			if i := slices.Index(call, "--search"); i >= 0 {
				last = call[i+1]
			}
		}
		return last
	}
}

func mustClick(t *testing.T, h *harness, label string) {
	t.Helper()
	if err := h.tester.Click(label); err != nil {
		t.Fatalf("%v: %q", err, h.texts())
	}
	h.refresh()
}

func TestRequestFilterIsTypedPickedAndAppliedWithEnter(t *testing.T) {
	h, searched := openFilterDialog(t)
	mustClick(t, h, "Author")
	h.tester.Type("al")
	h.refresh()
	if !h.tester.HasText("albert") || h.tester.HasText("bob") {
		t.Fatalf("typing did not narrow the names: %q", h.texts())
	}
	h.tester.Key(0, ui.KeyDown)
	h.refresh()
	h.tester.Key(0, ui.KeyEnter)
	h.refresh()
	cr := &h.app.changeRequests
	if !cr.filterOpen || !strings.HasPrefix(cr.filterDraft.Author, "al") || cr.filterDraft.Author == "al" {
		t.Fatalf("Enter did not only pick the name: open %v, %q", cr.filterOpen, cr.filterDraft.Author)
	}
	if shots := os.Getenv("MYGO_SHOTS"); shots != "" {
		saveScreenshot(t, shots, "request-filter", h.tester)
	}
	h.tester.Key(0, ui.KeyEnter)
	h.refresh()
	if cr.filterOpen {
		t.Fatal("Enter did not apply the filters")
	}
	if got := searched(); !strings.Contains(got, "author:"+cr.filters.Author) {
		t.Fatalf("searched %q", got)
	}
}

func TestRequestFilterMeAndOrderShowOutsideTheDialog(t *testing.T) {
	h, searched := openFilterDialog(t)
	mustClick(t, h, "Author: Me")
	cr := &h.app.changeRequests
	cr.filterDraft.OrderBy, cr.filterDraft.Sort = forge.SortCreated, forge.SortAscending
	mustClick(t, h, "Apply")
	if got := searched(); got != "author:me-myself sort:created-asc" {
		t.Fatalf("searched %q", got)
	}
	for _, badge := range []string{"Author: me-myself", "Sort by: Created date · Ascending"} {
		if !h.tester.HasText(badge) {
			t.Errorf("no badge %q: %q", badge, h.texts())
		}
	}
	if cr.filters.active() != 1 {
		t.Errorf("an order counts as narrowing: %d", cr.filters.active())
	}
}

func TestRequestFilterStateGoesToItsTab(t *testing.T) {
	h, searched := openFilterDialog(t)
	cr := &h.app.changeRequests
	mustClick(t, h, "State")
	mustClick(t, h, "Merged")
	if cr.filterTab != 1 || cr.filter != 0 {
		t.Fatalf("picked tab %d, on %d", cr.filterTab, cr.filter)
	}
	cr.filterDraft.Author = "bob"
	if shots := os.Getenv("MYGO_SHOTS"); shots != "" {
		h.refresh()
		saveScreenshot(t, shots, "request-filter-state", h.tester)
	}
	mustClick(t, h, "Apply")
	if got := searched(); cr.filter != 1 || !strings.Contains(got, "author:bob") || h.app.changeRequestQuery().State != forge.FilterMerged {
		t.Errorf("on tab %d, searched %q", cr.filter, got)
	}
	// The tab is part of neither the filters nor the searches kept.
	h.app.clearChangeRequestFilters()
	if cr.filter != 1 {
		t.Errorf("clearing the filters went to tab %d", cr.filter)
	}
}

func TestClearingTheRequestFilterFormWaitsForApply(t *testing.T) {
	h, searched := openFilterDialog(t)
	cr := &h.app.changeRequests
	cr.search = "crash"
	cr.filterDraft.Author = "bob"
	mustClick(t, h, "Apply")
	if got := searched(); !strings.Contains(got, "crash author:bob") {
		t.Fatalf("searched %q", got)
	}
	h.app.openChangeRequestFilters()
	h.refresh()
	mustClick(t, h, "30d")
	mustClick(t, h, "Clear all")
	if !cr.filterOpen || cr.filterDraft != (changeRequestFilterValues{}) || !cr.afterAt.IsZero() || cr.filters.Author != "bob" {
		t.Fatalf("open %v, form %+v, in force %+v", cr.filterOpen, cr.filterDraft, cr.filters)
	}
	mustClick(t, h, "Apply")
	if got := searched(); got != "crash sort:updated-desc" || cr.search != "crash" {
		t.Fatalf("searched %q, box %q", got, cr.search)
	}
}
