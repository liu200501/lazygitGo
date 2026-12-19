package app

import (
	"context"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/FleetingEcho/lazygitGo/internal/forge"
	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

type countingListSession struct {
	fakeSession
	mu    sync.Mutex
	lists []string
}

func (s *countingListSession) PullRequestTool(context.Context) (string, error) { return "gh", nil }

func (s *countingListSession) RunHostingCommand(_ context.Context, _ string, args []string) (string, error) {
	switch {
	case args[0] == "api" && args[1] == "graphql":
		return `{"data":{"open":{"issueCount":8},"merged":{"issueCount":300},"closed":{"issueCount":12},"all":{"issueCount":320}}}`, nil
	case args[0] == "pr" && args[1] == "list":
		s.mu.Lock()
		s.lists = append(s.lists, strings.Join(args, " "))
		s.mu.Unlock()
		return `[{"number":42,"title":"Ship it","state":"OPEN","url":"https://example.com/pull/42","updatedAt":"2026-12-01T00:00:00Z"}]`, nil
	case args[0] == "api" && args[1] == "repos/{owner}/{repo}/pulls/42":
		return `{"body":"Details"}`, nil
	}
	return `[]`, nil
}

func (s *countingListSession) listed() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.lists)
}

func openCountingRequests(t *testing.T) (*harness, *countingListSession) {
	t.Helper()
	h := menuTestApp(t)
	snapshot := repository.Snapshot{Branch: "feature", Root: t.TempDir()}
	session := &countingListSession{fakeSession: fakeSession{snapshot: snapshot}}
	h.app.snapshot = snapshot
	h.app.session = session
	h.app.state = stateReady
	h.app.setWorkspaceTab(sectionPullRequests)
	h.waitFor(t, "the list and its counts", func() bool {
		return h.app.changeRequests.detail != nil && len(h.app.changeRequests.counts) == 4
	})
	return h, session
}

func chooseRequestTab(t *testing.T, h *harness, filter int) {
	t.Helper()
	h.app.changeRequests.filter = filter
	h.app.chooseChangeRequestFilter()
	h.waitFor(t, "the tab's list", func() bool { return h.app.changeRequests.loaded && !h.app.changeRequests.loading })
}

func TestPullRequestTabLabelsShowTotalsOverGitLabsLimit(t *testing.T) {
	a := newApp(fakeOpener{})
	a.changeRequests.counts = map[forge.StateFilter]int{
		forge.FilterOpen:   8,
		forge.FilterMerged: forge.CountOver10000,
		forge.FilterAll:    forge.CountOver10000,
	}
	for _, test := range []struct {
		state forge.StateFilter
		name  string
		want  string
	}{
		{forge.FilterOpen, "Open", "Open (8)"},
		{forge.FilterMerged, "Merged", "Merged (10k+)"},
		{forge.FilterClosed, "Closed", "Closed"},
		{forge.FilterAll, "All", "All (10k+)"},
	} {
		if got := a.changeRequestTabLabel(test.state, test.name); got != test.want {
			t.Errorf("%s label = %q, want %q", test.name, got, test.want)
		}
	}
}

func TestPullRequestListStartsWiderAndResizesIndependently(t *testing.T) {
	a := newApp(fakeOpener{})
	tester := ui.NewTester(a.changeRequestsView, 1280, 800)
	t.Cleanup(tester.Close)
	redraw()
	tester.Frame()
	finishFrames(tester)

	var sashes []ui.Rect
	for _, info := range tester.AccessAll() {
		if info.Name == tr("Drag to resize") && !info.Offscreen && info.Bounds.W > 0 && info.Bounds.H > info.Bounds.W {
			sashes = append(sashes, info.Bounds)
		}
	}
	if len(sashes) != 1 {
		t.Fatalf("Pull Request dividers = %+v, want its outer list divider", sashes)
	}
	sash := sashes[0]
	center := sash.X + sash.W/2
	if delta := center - changeRequestDefaultListWidth; delta < -0.5 || delta > 0.5 {
		t.Fatalf("Pull Request list divider is at %v, want %v; shared list width %v", center, changeRequestDefaultListWidth, a.filePaneWidth)
	}
	if a.changeRequests.listWidth != changeRequestDefaultListWidth || a.filePaneWidth == a.changeRequests.listWidth {
		t.Fatalf("independent widths: pull requests=%v shared=%v", a.changeRequests.listWidth, a.filePaneWidth)
	}

	before, shared := a.changeRequests.listWidth, a.filePaneWidth
	dragTo(t, tester, sash.X+sash.W/2, sash.Y+sash.H/2, 40, 0)
	if a.changeRequests.listWidth < before+30 {
		t.Fatalf("Pull Request width after drag = %v, was %v", a.changeRequests.listWidth, before)
	}
	if a.filePaneWidth != shared {
		t.Fatalf("Pull Request drag changed the shared list width to %v, was %v", a.filePaneWidth, shared)
	}
}

func TestPullRequestTabsShowCountsAndCacheLists(t *testing.T) {
	h, session := openCountingRequests(t)
	h.refresh()
	for _, label := range []string{"Open (8)", "Merged (300)", "Closed (12)", "All (320)"} {
		if !h.tester.HasText(label) {
			t.Fatalf("no %q tab: %q", label, h.texts())
		}
	}
	chooseRequestTab(t, h, 1)
	if session.listed() != 2 {
		t.Fatalf("lists = %q", session.lists)
	}
	// Going back reads nothing: list and detail are there at once.
	h.app.changeRequests.filter = 0
	h.app.chooseChangeRequestFilter()
	if session.listed() != 2 || h.app.changeRequests.loading || len(h.app.changeRequests.items) != 1 ||
		h.app.changeRequests.detail == nil || len(h.app.changeRequests.counts) != 4 {
		t.Fatalf("cached tab was not reused: %d reads, detail %v, counts %v", session.listed(), h.app.changeRequests.detail, h.app.changeRequests.counts)
	}

	h.app.refreshChangeRequests()
	h.waitFor(t, "a manual refresh", func() bool { return session.listed() == 3 && !h.app.changeRequests.loading })

	for key, listing := range h.app.changeRequests.cache.lists {
		listing.at = time.Now().Add(-changeRequestCacheTTL)
		h.app.changeRequests.cache.lists[key] = listing
	}
	chooseRequestTab(t, h, 0)
	h.waitFor(t, "a stale list to be read again", func() bool { return session.listed() == 4 })
}

func TestPullRequestSearchesArePinnedAndReapplied(t *testing.T) {
	h, session := openCountingRequests(t)
	h.app.changeRequests.search = "crash"
	h.app.searchChangeRequests()
	h.waitFor(t, "the search", func() bool { return !h.app.changeRequests.loading })
	h.app.changeRequests.search = ""
	h.app.changeRequests.filters = changeRequestFilterValues{Author: "octo"}
	h.app.searchChangeRequests()
	h.waitFor(t, "the filter", func() bool { return !h.app.changeRequests.loading })

	searches := h.app.requestSearches()
	if len(searches) != 2 || searches[0].Filters.Author != "octo" || searches[1].Search != "crash" {
		t.Fatalf("history = %+v", searches)
	}
	h.app.pinRequestSearch(searches[1], true)
	h.refresh()
	reads := session.listed()
	if err := h.tester.Click("crash"); err != nil {
		t.Fatalf("no badge for the pinned search: %v %q", err, h.texts())
	}
	if h.app.changeRequests.search != "crash" || h.app.changeRequests.filters.Author != "" {
		t.Fatalf("badge applied %q %+v", h.app.changeRequests.search, h.app.changeRequests.filters)
	}
	if session.listed() != reads {
		t.Fatal("a search read moments ago was read again")
	}

	// The dialog lists the searches; choosing one fills the box and runs it.
	if err := h.tester.Click("Recent searches"); err != nil {
		t.Fatal(err)
	}
	h.refresh()
	if err := h.tester.Click("Author: octo"); err != nil {
		t.Fatalf("%v %q", err, h.texts())
	}
	if h.app.changeRequests.historyOpen || h.app.changeRequests.search != "" || h.app.changeRequests.filters.Author != "octo" {
		t.Fatalf("choosing a recent search: open %v, %q %+v", h.app.changeRequests.historyOpen, h.app.changeRequests.search, h.app.changeRequests.filters)
	}
	h.waitFor(t, "the chosen search", func() bool { return !h.app.changeRequests.loading })
	if err := h.tester.Click("Recent searches"); err != nil {
		t.Fatal(err)
	}
	h.refresh()
	if err := h.tester.Click("Clear search history"); err != nil {
		t.Fatal(err)
	}
	h.refresh()
	if searches = h.app.requestSearches(); len(searches) != 1 || !searches[0].Pinned {
		t.Fatalf("after clearing = %+v", searches)
	}
}
