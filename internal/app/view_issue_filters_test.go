package app

import (
	"context"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/FleetingEcho/lazygitGo/internal/forge"
	"github.com/egoist/mygo/ui"
)

// filterSession also answers what the filter dialog asks, and notes what the
// lists and the counts were asked for.
type filterSession struct {
	*issueSession
	asked sync.Mutex
	calls []string
}

func (s *filterSession) RunHostingCommand(ctx context.Context, tool string, args []string) (string, error) {
	call := strings.Join(args, " ")
	s.asked.Lock()
	s.calls = append(s.calls, call)
	s.asked.Unlock()
	switch {
	case strings.Contains(call, "list:search("):
		return `{"data":{"list":{"pageInfo":{},"nodes":[{"number":9,"title":"Japanese input loses the last character","state":"OPEN"}]}}}`, nil
	case strings.HasPrefix(call, "api repos/{owner}/{repo}/assignees"), strings.Contains(call, "/assignees?per_page"):
		return `[{"login":"alice"},{"login":"bob"}]`, nil
	case strings.Contains(call, "/labels?per_page"):
		return `[{"name":"bug"},{"name":"help wanted"}]`, nil
	case strings.Contains(call, "/milestones?"):
		return `[{"number":4,"title":"v2.0"}]`, nil
	}
	return s.issueSession.RunHostingCommand(ctx, tool, args)
}

func (s *filterSession) last(part string) string {
	s.asked.Lock()
	defer s.asked.Unlock()
	for _, call := range slices.Backward(s.calls) {
		if strings.Contains(call, part) {
			return call
		}
	}
	return ""
}

func openIssueFilterDialog(t *testing.T) (*harness, *filterSession) {
	t.Helper()
	h, inner := openIssuesHarness(t)
	session := &filterSession{issueSession: inner}
	h.app.session = session
	mustClick(t, h, "Filter commits")
	h.waitFor(t, "the suggestions", func() bool { return !h.app.issues.filters.loading })
	h.refresh()
	return h, session
}

func TestIssueFilterNarrowsTheListAndItsCounts(t *testing.T) {
	h, session := openIssueFilterDialog(t)
	f := &h.app.issues.filters
	people, labels, milestones := h.app.issueSuggestions()
	// The names of the server and those the loaded issues have.
	if !slices.Contains(people, "alice") || !slices.Contains(people, "aki") || !slices.Contains(labels, "enhancement") ||
		!slices.Equal(milestones, []string{"v1.52", "v2.0"}) {
		t.Errorf("suggested %v, %v, %v", people, labels, milestones)
	}
	issueShot(t, h, "issues-filter-dialog")
	mustClick(t, h, "Author: Me")
	f.draft.Label, f.draft.Milestone = " help wanted ", "v2.0"
	f.afterAt = parseFilterDate("2026-12-01")
	mustClick(t, h, "Apply")
	h.waitFor(t, "the filtered list", func() bool { return !h.app.issues.loading && h.app.issues.counts != nil })
	h.refresh()
	issueShot(t, h, "issues-filtered")
	want := `is:issue state:open author:octo label:"help wanted" milestone:v2.0 updated:>=`
	if got := session.last("list:search("); !strings.Contains(got, want) {
		t.Errorf("listed with %q", got)
	}
	if got := session.last("per_page=1"); !strings.Contains(got, "author%3Aocto") || !strings.Contains(got, "milestone%3Av2.0") {
		t.Errorf("counted with %q", got)
	}
	if len(h.app.issues.items) != 1 {
		t.Errorf("listed %d issues", len(h.app.issues.items))
	}
	for _, badge := range []string{"Author: octo", "Label: help wanted", "Milestone: v2.0", "Updated after: 2026-12-01"} {
		if !h.tester.HasText(badge) {
			t.Errorf("no badge %q: %q", badge, h.texts())
		}
	}
	h.app.workspaceTab = sectionIssues
	if !h.app.pageHasFilter() || !h.app.pageFilterActive() {
		t.Error("the palette does not know the filter")
	}
	mustClick(t, h, "Clear all filters")
	h.waitFor(t, "the whole list", func() bool { return !h.app.issues.loading && len(h.app.issues.items) == 3 })
	if h.app.pageFilterActive() {
		t.Error("a filter is left")
	}
}

func TestIssueFilterFormWaitsForApplyAndChecksItsDates(t *testing.T) {
	h, session := openIssueFilterDialog(t)
	f := &h.app.issues.filters
	f.draft.Author = "bob"
	f.afterAt, f.beforeAt = parseFilterDate("2026-12-20"), parseFilterDate("2026-12-01")
	mustClick(t, h, "Apply")
	if !f.open || !h.tester.HasText("The start date is after the end date.") {
		t.Fatalf("dates the wrong way round were taken: %q", h.texts())
	}
	mustClick(t, h, "Clear all")
	if f.draft != (issueFilterValues{}) || !f.afterAt.IsZero() || !f.beforeAt.IsZero() || !f.open {
		t.Errorf("the form still has %+v", f.draft)
	}
	f.draft.Author = "bob"
	mustClick(t, h, "Cancel")
	if f.open || f.applied != (issueFilterValues{}) || session.last("list:search(") != "" {
		t.Errorf("cancelling filtered by %+v", f.applied)
	}
}

func TestIssueFilterStateGoesToItsTab(t *testing.T) {
	h, session := openIssueFilterDialog(t)
	st := &h.app.issues
	pick := func(state string) {
		t.Helper()
		mustClick(t, h, "State")
		mustClick(t, h, state)
	}
	pick("All")
	if st.filters.tab != 2 || st.filter != 0 {
		t.Fatalf("picked tab %d, on %d", st.filters.tab, st.filter)
	}
	// Neither leaving the dialog nor emptying it changes the tab.
	mustClick(t, h, "Cancel")
	h.app.openIssueFilters()
	h.refresh()
	if st.filter != 0 || st.filters.tab != 0 {
		t.Fatalf("cancelling left the tabs at %d and %d", st.filter, st.filters.tab)
	}
	pick("All")
	mustClick(t, h, "Clear all")
	st.filters.draft.Author = "bob"
	mustClick(t, h, "Apply")
	h.waitFor(t, "the list", func() bool { return !st.loading })
	h.refresh()
	issueShot(t, h, "issues-filter-state")
	if got := session.last("list:search("); st.filter != 2 || !strings.Contains(got, "is:issue author:bob") {
		t.Errorf("on tab %d, listed with %q", st.filter, got)
	}
	st.filter = 1
	h.app.openIssueFilters()
	if st.filters.tab != 1 {
		t.Errorf("the dialog does not follow the tabs: %d", st.filters.tab)
	}
}

func TestIssueOrderKeepsTheCounts(t *testing.T) {
	h, session := openIssueFilterDialog(t)
	f := &h.app.issues.filters
	h.waitFor(t, "the counts", func() bool { return h.app.issues.counts != nil })
	f.draft.OrderBy = forge.SortComments
	mustClick(t, h, "Apply")
	h.waitFor(t, "the list", func() bool { return !h.app.issues.loading })
	h.refresh()
	if !h.tester.HasText("Sort by: Number of comments · Descending") {
		t.Errorf("no badge: %q", h.texts())
	}
	if h.app.issues.counts == nil || session.last("per_page=1&") != "" || session.last("search/issues") != "" {
		t.Error("another order was counted again")
	}
	if got := session.last("graphql"); !strings.Contains(got, "field:COMMENTS") {
		t.Errorf("listed with %q", got)
	}
}

func TestIssueOrderIsOfferedWhereTheServerHasOne(t *testing.T) {
	a := newApp(fakeOpener{})
	a.changeRequests.provider = forge.Gitea
	a.issues.filters.open = true
	tester := ui.NewTester(a.issueFilterModal, 900, 760)
	t.Cleanup(tester.Close)
	redraw()
	tester.Frame()
	if tester.HasText("Sort by") {
		t.Error("Gitea has no order to choose")
	}
	a.issues.filters.sorts = forge.ProviderIssueSorts(forge.Gitea)
	redraw()
	tester.Frame()
	if !tester.HasText("Sort by") {
		t.Error("Forgejo's order is not offered")
	}
}

func TestLaterIssuesInAnotherOrderGoByTheirPlaces(t *testing.T) {
	at := func(number, day int) forge.Issue {
		return forge.Issue{Number: number, UpdatedAt: time.Date(2026, 12, day, 0, 0, 0, 0, time.UTC)}
	}
	listed := []forge.Issue{at(1, 1), at(2, 9), at(3, 20), at(4, 3)}
	numbers := func(issues []forge.Issue) (found []int) {
		for _, issue := range issues {
			found = append(found, issue.Number)
		}
		return found
	}
	// The first two are read again, and one of them is gone from the list.
	fresh := []forge.Issue{at(1, 1), at(3, 20)}
	if got := numbers(laterIssues(fresh, listed, false)); !slices.Equal(got, []int{1, 3, 4}) {
		t.Errorf("merged %v", got)
	}
	if got := numbers(laterIssues([]forge.Issue{at(3, 20), at(2, 9)}, listed, true)); !slices.Equal(got, []int{3, 2, 1, 4}) {
		t.Errorf("merged by time %v", got)
	}
}
