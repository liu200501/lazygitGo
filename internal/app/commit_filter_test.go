package app

import (
	"context"
	"fmt"
	"github.com/FleetingEcho/lazygitGo/internal/repository"
	"github.com/egoist/mygo/ui"
	"image/color"
	"slices"
	"strings"
	"testing"
	"time"
)

type commitFilterOrderSession struct {
	fakeSession
	filters chan repository.CommitFilter
}

func (s commitFilterOrderSession) SearchCommits(_ context.Context, filter repository.CommitFilter) ([]repository.Commit, error) {
	s.filters <- filter
	commits := traceHistory()
	if filter.Order == repository.CommitOrderTopological {
		// Group t2 and t1. The page's first and last hashes stay the same.
		commits[3], commits[4] = commits[4], commits[3]
	}
	return commits, nil
}

func TestGraphCommitQueriesUseSelectedOrder(t *testing.T) {
	for _, test := range []struct {
		name            string
		targets         []int
		includeInternal bool
		topological     bool
		wantOrder       repository.CommitOrder
		wantInternal    bool
	}{
		{name: "graph default", targets: []int{sectionGraph}, wantOrder: repository.CommitOrderDate},
		{name: "graph topological", targets: []int{sectionGraph}, topological: true, wantOrder: repository.CommitOrderTopological},
		{name: "graph internal refs", targets: []int{sectionGraph}, includeInternal: true, wantOrder: repository.CommitOrderDate, wantInternal: true},
		{name: "history strips internal refs", targets: []int{sectionHistory}, includeInternal: true},
		{name: "history ignores graph order", targets: []int{sectionHistory}, topological: true},
		{name: "shared history and graph", targets: []int{sectionHistory, sectionGraph}, wantOrder: repository.CommitOrderDate},
		{name: "shared topological", targets: []int{sectionHistory, sectionGraph}, topological: true, wantOrder: repository.CommitOrderTopological},
	} {
		t.Run(test.name, func(t *testing.T) {
			filters := make(chan repository.CommitFilter, 1)
			a := newApp(fakeOpener{})
			a.settings.GraphTopological = test.topological
			a.session = commitFilterOrderSession{filters: filters}
			a.updateChanged = func(fn func() bool) { fn() }
			query := a.commitQueryFor(test.targets[0])
			query.limit = repository.SnapshotCommitLimit
			query.applied.IncludeInternalRefs = test.includeInternal
			a.runCommitFilterQueries("", true, test.targets...)
			select {
			case filter := <-filters:
				if filter.Order != test.wantOrder || filter.IncludeInternalRefs != test.wantInternal {
					t.Fatalf("query order/scope = %+v, want order=%v internal=%v",
						filter, test.wantOrder, test.wantInternal)
				}
			case <-time.After(time.Second):
				t.Fatal("commit query was not sent")
			}
		})
	}
}

func TestGraphOrderMenuPreservesSelectionAndScope(t *testing.T) {
	h := menuTestApp(t)
	h.openSection(t, sectionGraph)
	a := h.app
	h.waitFor(t, "the initial graph", func() bool { return !a.graphFilter.loading })
	a.pathUserData = t.TempDir()
	filters := make(chan repository.CommitFilter, 4)
	a.session = commitFilterOrderSession{filters: filters}
	a.graphFilter = commitQuery{all: true, limit: 2 * repository.SnapshotCommitLimit,
		applied: repository.CommitFilter{Query: "subject"}, matches: traceHistory()}
	a.selectedCommit = 3
	h.refresh()
	historyToken := a.historyFilter.token
	for _, step := range []struct {
		label string
		order repository.CommitOrder
		row   int
	}{
		{"Topological order", repository.CommitOrderTopological, 4},
		{"Date order", repository.CommitOrderDate, 3},
	} {
		if err := h.tester.Click("Sort graph"); err != nil {
			t.Fatal(err)
		}
		h.refresh()
		h.requireMenuLabels(t, "Date order", "Topological order")
		h.chooseMenuItem(t, step.label)
		h.waitFor(t, "the reordered graph", func() bool { return !a.graphFilter.loading })
		select {
		case filter := <-filters:
			if filter.Order != step.order || filter.Limit != 2*repository.SnapshotCommitLimit ||
				filter.Query != "subject" || filter.Branch != "" {
				t.Fatalf("%s sent %+v", step.label, filter)
			}
		default:
			t.Fatalf("%s did not reload the graph", step.label)
		}
		rows, _ := a.graphLayoutFor(a.visibleCommits())
		if a.selectedCommit != step.row || commitHashAt(a.visibleCommits(), step.row) != "m2" || rows.row(a.visibleCommits(), step.row).hash != "m2" {
			t.Fatalf("%s lost the selected commit or its lane at row %d", step.label, step.row)
		}
		if !a.graphFilter.all || a.historyFilter.token != historyToken {
			t.Fatalf("%s changed the branch scope or reloaded History", step.label)
		}
		if loadAppSettings(a.pathUserData).GraphTopological != (step.order == repository.CommitOrderTopological) {
			t.Fatalf("%s was not saved", step.label)
		}
	}
	requireClean(t, h.tester)

	// A refresh or a further page keeps the lanes where they were panned to;
	// a new order looks for the selected commit again.
	panned := graphFocus{hash: "m2", lanes: 2, limit: 1}
	a.graphFocused = panned
	a.publishCommitFilter(sectionHistory, "", 100, false, traceHistory(), nil)
	a.publishCommitFilter(sectionGraph, "", 100, false, traceHistory(), nil)
	if a.graphFocused != panned {
		t.Fatalf("new rows in the same order moved the pan: %+v", a.graphFocused)
	}
	a.graphReordered = true
	a.publishCommitFilter(sectionGraph, "", 100, false, traceHistory(), nil)
	if a.graphFocused != (graphFocus{}) || a.graphReordered {
		t.Fatalf("new order did not pan again: %+v reordered=%v", a.graphFocused, a.graphReordered)
	}
}

func TestCommitFilterTimeRangeDefaultsAndUpdatesState(t *testing.T) {
	a := newApp(fakeOpener{})
	a.filterTarget = sectionHistory
	draft := repository.CommitFilter{}
	tt := ui.NewTester(func() { a.commitFilterBody(&draft) }, 600, 700)
	t.Cleanup(tt.Close)
	tt.Frame()
	if !draft.Since.IsZero() || !draft.Until.IsZero() || commitFilterNarrows(draft) {
		t.Fatalf("a new filter has a time window: %+v", draft)
	}
	if err := tt.Click("Set From time"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if draft.Since.IsZero() || draft.Since.Second() != 0 || !commitFilterNarrows(draft) {
		t.Fatalf("opening the start did not set a minute and narrow the draft: %+v", draft)
	}
	if !tt.HasText("To") || !tt.HasText("Any time") {
		t.Fatal("the end of the window should stay open")
	}
	draft.Until = draft.Since.Add(2 * time.Hour)
	tt.Frame()
	withoutUntil := draft
	withoutUntil.Until = time.Time{}
	if commitFiltersEqual(draft, withoutUntil) {
		t.Fatal("filter equality ignored the end time")
	}
	if summary := commitFilterSummary(draft); !strings.Contains(summary, "→") {
		t.Fatalf("window summary = %q, want from → to", summary)
	}
	if err := tt.Click("Clear From time"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !draft.Since.IsZero() || draft.Until.IsZero() {
		t.Fatalf("clearing the start changed the wrong end: %+v", draft)
	}
	a.branchFilter = draft
	before := a.branchCommitsKey("main")
	a.branchFilter.Until = a.branchFilter.Until.Add(time.Hour)
	if after := a.branchCommitsKey("main"); after == before {
		t.Fatal("changing time did not invalidate the branch commit read")
	}
}

// Long branch names belong below the title rather than competing with its
// count and compact controls for room on the first line.
func TestHistoryFilterBranchUsesTheSecondHeaderLine(t *testing.T) {
	a := newApp(fakeOpener{})
	a.historyFilter.applied = repository.CommitFilter{Branch: "feature/example-branch"}
	tt := ui.NewTester(a.historyListHeader, 420, 100)
	t.Cleanup(tt.Close)
	tt.Frame()
	title, found := tt.Find("Commits")
	if !found {
		t.Fatal("the commit-list title is missing")
	}
	branch, found := tt.Find("feature/example-branch")
	if !found {
		t.Fatal("the branch filter is missing")
	}
	if branch.Y < title.Y+title.H {
		t.Fatalf("the branch begins at y=%.0f, within the title row ending at y=%.0f", branch.Y, title.Y+title.H)
	}
}

// The same query field finds the abbreviated hash shown in the commit list.
func TestHistoryFilterFindsACommitByHash(t *testing.T) {
	h := menuTestApp(t)
	h.openSection(t, sectionHistory)
	if err := h.tester.Click("Filter commits"); err != nil {
		t.Fatalf("open the commit filter: %v", err)
	}
	h.tester.Frame()
	if err := h.tester.Click("Search messages or commit hashes"); err != nil {
		t.Fatalf("focus the message or hash search: %v", err)
	}
	h.tester.Type("c1c1c1c")
	h.tester.Frame()
	if err := h.tester.Click("Search commits"); err != nil {
		t.Fatalf("apply the hash filter: %v", err)
	}
	h.tester.Frame()
	h.settle(t)
	h.waitFor(t, "the hash-filtered history", func() bool {
		return !h.app.historyFilter.loading && len(h.app.historyFilter.matches) == 1
	})
	if got := h.app.historyFilter.matches[0].Hash; got != "c1c1c1c1" {
		t.Fatalf("the hash filter selected %q, want c1c1c1c1", got)
	}
	h.tester.Frame()
	if !slices.Contains(h.texts(), "Initial commit") || slices.Contains(h.texts(), "Second commit") {
		t.Fatalf("the hash filter shows the wrong history: %q", h.texts())
	}
}

// checkOut moves the snapshot to another branch, as an action that checks a
// branch out does once its read lands.
func checkOut(h *harness, name string) {
	for i := range h.app.snapshot.Branches {
		branch := &h.app.snapshot.Branches[i]
		branch.Head = branch.Name == name && !branch.DetachedHead
	}
	h.refresh()
}

// Both commit pages open on the branch checked out rather than on the whole
// repository, so History reads what the Branches page shows for the branch
// that is out. Each page holds its own default.
func TestCommitPagesOpenOnTheBranchCheckedOut(t *testing.T) {
	h := menuTestApp(t)
	h.openSection(t, sectionHistory)
	h.waitFor(t, "the branch's history", func() bool {
		return !h.app.historyFilter.loading && len(h.app.historyFilter.matches) > 0
	})
	if got := h.app.historyFilter.applied.Branch; got != "main" {
		t.Fatalf("History reads %q, want the branch checked out", got)
	}
	h.openSection(t, sectionGraph)
	h.waitFor(t, "the graph's history", func() bool {
		return !h.app.graphFilter.loading && len(h.app.graphFilter.matches) > 0
	})
	if got := h.app.graphFilter.applied.Branch; got != "main" {
		t.Fatalf("the Graph reads %q, want the branch checked out", got)
	}
}

// The setting opens the Graph on every branch and leaves History on the branch
// checked out; a checkout moves History's default and not the Graph's.
func TestGraphCanOpenOnEveryBranch(t *testing.T) {
	h := menuTestApp(t)
	h.openSection(t, sectionHistory)
	h.waitFor(t, "the branch's history", func() bool {
		return !h.app.historyFilter.loading && len(h.app.historyFilter.matches) > 0
	})
	h.openSection(t, sectionGraph)
	h.app.toggleGraphAllBranches()
	h.waitFor(t, "the graph on every branch", func() bool {
		return !h.app.graphFilter.loading && h.app.graphFilter.all
	})
	if got := h.app.graphFilter.applied.Branch; got != "" || h.app.graphFilter.defaulted {
		t.Fatalf("the Graph is on %q (default %v), want every branch", got, h.app.graphFilter.defaulted)
	}
	if got := h.app.historyFilter.applied.Branch; got != "main" {
		t.Fatalf("the setting moved History to %q", got)
	}
	h.openSection(t, sectionHistory)
	checkOut(h, "feature")
	h.waitFor(t, "History following the checkout", func() bool {
		return h.app.historyFilter.applied.Branch == "feature" && !h.app.historyFilter.loading
	})
	h.openSection(t, sectionGraph)
	if !h.app.graphFilter.all || h.app.graphFilter.applied.Branch != "" {
		t.Fatalf("a checkout moved the Graph: %#v", h.app.graphFilter.applied)
	}
	h.app.toggleGraphAllBranches()
	h.waitFor(t, "the graph back on the branch checked out", func() bool {
		return h.app.graphFilter.applied.Branch == "feature" && !h.app.graphFilter.all && h.app.graphFilter.defaulted
	})
}

// The default follows a checkout: History names the branch that is out, not
// the one that was when the page first opened.
func TestTheDefaultFilterFollowsACheckout(t *testing.T) {
	h := menuTestApp(t)
	h.openSection(t, sectionHistory)
	h.waitFor(t, "the branch's history", func() bool {
		return !h.app.historyFilter.loading && len(h.app.historyFilter.matches) > 0
	})
	checkOut(h, "feature")
	h.waitFor(t, "the new branch's history", func() bool {
		return h.app.historyFilter.applied.Branch == "feature" && !h.app.historyFilter.loading
	})
}

// Clearing the filter hands the list back: the branch default is the user's
// to remove and stays removed, even across a checkout.
func TestAClearedFilterStaysCleared(t *testing.T) {
	h := menuTestApp(t)
	h.openSection(t, sectionHistory)
	h.waitFor(t, "the branch's history", func() bool {
		return !h.app.historyFilter.loading && len(h.app.historyFilter.matches) > 0
	})
	if err := h.tester.Click("Clear all filters"); err != nil {
		t.Fatalf("clear the filter: %v", err)
	}
	h.tester.Frame()
	h.settle(t)
	if h.app.historyFilter.narrows() {
		t.Fatalf("Clear left the filter applied: %#v", h.app.historyFilter.applied)
	}
	checkOut(h, "feature")
	h.tester.Frame()
	h.settle(t)
	if h.app.historyFilter.narrows() {
		t.Fatalf("the branch default came back after a checkout: %#v", h.app.historyFilter.applied)
	}
}

// The filter button takes the accent while a filter narrows the list and
// gives it back when the list is whole, so the reason a list is short sits
// on screen and not behind a click.
func TestTheFilterButtonTakesTheAccentWhileFiltered(t *testing.T) {
	h := menuTestApp(t)
	h.openSection(t, sectionHistory)
	h.waitFor(t, "the branch's history", func() bool {
		return !h.app.historyFilter.loading && len(h.app.historyFilter.matches) > 0
	})
	// Park the pointer on the window's corner before every ink read: a
	// click leaves it where the clear button was, and the button that moves
	// into that seat would sample as hovered.
	h.tester.MoveTo(ui.Point{X: 2, Y: 2})
	narrowed := buttonInk(t, h.tester, "Filter commits", 0.5, 0.5)
	narrowedFill := buttonInk(t, h.tester, "Filter commits", 0.25, 0.25)

	if err := h.tester.Click("Clear all filters"); err != nil {
		t.Fatalf("clear the filter: %v", err)
	}
	h.tester.Frame()
	h.settle(t)
	h.tester.MoveTo(ui.Point{X: 2, Y: 2})
	whole := buttonInk(t, h.tester, "Filter commits", 0.5, 0.5)
	wholeFill := buttonInk(t, h.tester, "Filter commits", 0.25, 0.25)

	if narrowed == whole {
		t.Fatalf("the filter button's glyph draws the same ink (%v) with and without a filter", narrowed)
	}
	if narrowedFill == wholeFill {
		t.Fatalf("the filter button's face draws the same ink (%v) with and without a filter", narrowedFill)
	}
}

// buttonInk is the colour the frame draws at fx,fy of a button's box, so a
// glyph (½,½) and the face beside it (¼,¼) both read what the button wears.
func buttonInk(t *testing.T, tt *ui.Tester, label string, fx, fy float32) color.RGBA {
	t.Helper()
	tt.Frame()
	rect, ok := tt.Find(label)
	if !ok {
		t.Fatalf("the frame draws no %q", label)
	}
	img := tt.Image()
	x, y := int(rect.X+rect.W*fx), int(rect.Y+rect.H*fy)
	if x < 0 || y < 0 || x >= img.Bounds().Dx() || y >= img.Bounds().Dy() {
		t.Fatalf("%q sits off the frame at %d,%d", label, x, y)
	}
	return color.RGBAModel.Convert(img.At(x, y)).(color.RGBA)
}

// A repository can have more authors than fit in the window, so the author
// popup scrolls rather than running off the top of the page where its lower
// rows could not be reached.
func TestCommitFilterAuthorListScrolls(t *testing.T) {
	h := menuTestApp(t)
	h.openSection(t, sectionHistory)
	if err := h.tester.Click("Filter commits"); err != nil {
		t.Fatalf("open the commit filter: %v", err)
	}
	h.settle(t)

	// Stand in for a long history: the modal reads the repository's authors
	// when it opens, and 40 do not fit under one field.
	authors := make([]string, 0, 40)
	for i := range 40 {
		authors = append(authors, fmt.Sprintf("Author %02d", i))
	}
	h.app.authors = authors
	h.app.authorsLoading = false
	h.tester.Frame()

	if err := h.tester.Click("Filter by author"); err != nil {
		t.Fatalf("open the author list: %v", err)
	}
	h.tester.Frame()
	first, ok := h.tester.Find("Author 00")
	if !ok {
		t.Fatalf("the author list does not show its first author: %q", h.texts())
	}
	if !slices.Contains(h.texts(), "Author 39") {
		t.Fatalf("the author list does not build its last author: %q", h.texts())
	}
	// Scroll over the popup itself, as the wheel does, and watch the
	// first row move: rows below the panel are culled and sized later.
	// Move first, so the pointer's highlight settles before the wheel.
	x, y := first.X+first.W/2, first.Y+first.H/2
	h.tester.MoveTo(ui.Point{X: x, Y: y})
	h.tester.Frame()
	h.tester.Scroll(ui.Point{X: x, Y: y}, 0, 300)
	h.tester.Frame()
	scrolled, ok := h.tester.Find("Author 00")
	if !ok {
		t.Fatalf("the author list lost its first author while scrolling")
	}
	if scrolled.Y >= first.Y {
		t.Fatalf("the author list did not scroll: its first row stayed at y=%v", scrolled.Y)
	}
}

// The list header carries a small clear button beside the filter whenever a
// filter narrows the list, so every field can be dropped without reopening
// the modal. The branch the list opens on is a filter like any other, so the
// button is there from the start to drop that default with the rest.
func TestCommitHeaderClearsEveryFilter(t *testing.T) {
	h := menuTestApp(t)
	h.openSection(t, sectionHistory)
	if !h.tester.HasText("Clear all filters") {
		t.Fatalf("the header has no clear button beside the default filter: %q", h.texts())
	}
	if err := h.tester.Click("Filter commits"); err != nil {
		t.Fatalf("open the commit filter: %v", err)
	}
	h.tester.Frame()
	if err := h.tester.Click("Search messages or commit hashes"); err != nil {
		t.Fatalf("focus the message search: %v", err)
	}
	h.tester.Type("Initial")
	h.tester.Frame()
	if err := h.tester.Click("Search commits"); err != nil {
		t.Fatalf("apply the filter: %v", err)
	}
	h.tester.Frame()
	h.settle(t)
	h.waitFor(t, "the filtered history", func() bool {
		return !h.app.historyFilter.loading && len(h.app.historyFilter.matches) == 1
	})
	h.tester.Frame()
	if !h.tester.HasText("Clear all filters") {
		t.Fatalf("the header has no clear button while filtered: %q", h.texts())
	}
	if err := h.tester.Click("Clear all filters"); err != nil {
		t.Fatalf("clear the filter from the header: %v", err)
	}
	h.tester.Frame()
	h.settle(t)
	if h.app.historyFilter.narrows() {
		t.Fatalf("the header clear left the filter applied: %#v", h.app.historyFilter.applied)
	}
	if !slices.Contains(h.texts(), "Second commit") || !slices.Contains(h.texts(), "Initial commit") {
		t.Fatalf("the header clear did not restore every commit: %q", h.texts())
	}
}

// The branch card holds the branch and the base one over the other, with the
// swap between them, and says in words what they ask for.
func TestHistoryFilterBranchCardHoldsBothRefs(t *testing.T) {
	h := menuTestApp(t)
	h.openSection(t, sectionHistory)
	if err := h.tester.Click("Filter commits"); err != nil {
		t.Fatalf("open the commit filter: %v", err)
	}
	h.tester.Frame()
	for _, want := range []string{"Show", "Without", "Hide merge commits"} {
		if !h.tester.HasText(want) {
			t.Fatalf("the branch card is missing %q: %q", want, h.texts())
		}
	}
	if h.tester.HasText("Compare with Base") || h.tester.HasText("Show Branch") {
		t.Fatalf("the tabs are still there: %q", h.texts())
	}
	if h.tester.HasText("Commits on feature that origin/main does not have") {
		t.Fatal("the sentence showed before a base was named")
	}
	h.app.historyFilter.draft.Branch = "feature"
	h.app.historyFilter.draft.Base = "origin/main"
	h.refresh()
	if !h.tester.HasText("Commits on feature that origin/main does not have") {
		t.Fatalf("the sentence is missing: %q", h.texts())
	}
	h.app.historyFilter.draft.Branch = ""
	h.refresh()
	if !h.tester.HasText("Commits of every branch that origin/main does not have") {
		t.Fatalf("the all-branches sentence is missing: %q", h.texts())
	}
}

// The footer says what its buttons do in words, and Saved filters sits there
// with its icon; there is no swap between the refs.
func TestHistoryFilterFooterNamesItsButtons(t *testing.T) {
	h := menuTestApp(t)
	h.openSection(t, sectionHistory)
	if err := h.tester.Click("Filter commits"); err != nil {
		t.Fatalf("open the commit filter: %v", err)
	}
	h.tester.Frame()
	for _, want := range []string{"Saved filters", "Clear all", "Apply"} {
		if !h.tester.HasText(want) {
			t.Fatalf("the footer is missing %q: %q", want, h.texts())
		}
	}
	if _, found := h.tester.AccessNamed("Swap the branch and the base"); found {
		t.Fatal("the swap button is still there")
	}
	h.app.historyFilter.draft.Branch = "feature"
	h.app.historyFilter.draft.Base = "origin/main"
	h.refresh()
	branch, branchFound := h.tester.AccessNamed("Filter by branch")
	base, baseFound := h.tester.AccessNamed("Leave out commits already in this branch or ref")
	if !branchFound || !baseFound || branch.Value != "feature" || base.Value != "origin/main" {
		t.Fatalf("refs = %q, %q; found = %v, %v", branch.Value, base.Value, branchFound, baseFound)
	}
	if err := h.tester.Click("Clear filters"); err != nil {
		t.Fatalf("clear all: %v", err)
	}
}

// The History list's filter icon opens a modal that narrows the list through
// Git. The list opens on the branch checked out, and the Graph keeps its own
// filter while History is narrowed.
func TestHistoryFilterNarrowsTheCommitList(t *testing.T) {
	h := menuTestApp(t)
	h.openSection(t, sectionHistory)
	if err := h.tester.Click("Filter commits"); err != nil {
		t.Fatalf("open the commit filter: %v", err)
	}
	h.tester.Frame()
	for _, want := range []string{"Filter commits", "Message or hash", "Author or co-author", "Show", "Filter by branch"} {
		if !slices.Contains(h.texts(), want) {
			t.Fatalf("the filter modal is missing %q: %q", want, h.texts())
		}
	}
	// The page opens on the branch checked out, so its filter reads that
	// branch from the start rather than every branch.
	if got := h.app.historyFilter.applied.Branch; got != "main" {
		t.Fatalf("the filter reads %q, want the branch checked out", got)
	}
	if err := h.tester.Click("Search messages or commit hashes"); err != nil {
		t.Fatalf("focus the message search: %v", err)
	}
	h.tester.Type("Initial")
	h.tester.Frame()
	if err := h.tester.Click("Search commits"); err != nil {
		t.Fatalf("apply the filter: %v", err)
	}
	h.tester.Frame()
	h.settle(t)
	h.waitFor(t, "the filtered history", func() bool {
		return !h.app.historyFilter.loading && len(h.app.historyFilter.matches) == 1
	})
	h.tester.Frame()
	if h.app.filterOpen {
		t.Fatal("the filter modal stayed open after Search")
	}
	if !slices.Contains(h.texts(), "Initial commit") {
		t.Fatalf("the filtered history does not show the match: %q", h.texts())
	}
	if slices.Contains(h.texts(), "Second commit") {
		t.Fatalf("the filtered history still shows a commit the filter left out: %q", h.texts())
	}

	// The Graph keeps its own filter, so narrowing History must not hide a
	// lane there.
	h.openSection(t, sectionGraph)
	if !slices.Contains(h.texts(), "Second commit") || !slices.Contains(h.texts(), "Initial commit") {
		t.Fatalf("the Graph lost commits when History was filtered: %q", h.texts())
	}

	// Clear puts every commit back, still from the same filter modal.
	h.openSection(t, sectionHistory)
	if err := h.tester.Click("Filter commits"); err != nil {
		t.Fatalf("reopen the commit filter: %v", err)
	}
	h.tester.Frame()
	if err := h.tester.Click("Clear filters"); err != nil {
		t.Fatalf("clear the filter: %v", err)
	}
	h.tester.Frame()
	h.settle(t)
	if h.app.historyFilter.narrows() {
		t.Fatalf("Clear left the filter applied: %#v", h.app.historyFilter.applied)
	}
	if !slices.Contains(h.texts(), "Second commit") || !slices.Contains(h.texts(), "Initial commit") {
		t.Fatalf("clearing the filter did not show every commit: %q", h.texts())
	}
}

// The Graph gives its branch filter the same second line as History.
func TestGraphFilterBranchUsesTheSecondHeaderLine(t *testing.T) {
	a := newApp(fakeOpener{})
	a.workspaceTab = sectionGraph
	a.graphFilter.applied = repository.CommitFilter{Branch: "feature/example-branch"}
	tt := ui.NewTester(a.graphView, 600, 240)
	t.Cleanup(tt.Close)
	tt.Frame()
	title, found := tt.Find("Graph")
	if !found {
		t.Fatal("the graph title is missing")
	}
	branch, found := tt.Find("feature/example-branch")
	if !found {
		t.Fatal("the graph's branch filter is missing")
	}
	if branch.Y < title.Y+title.H {
		t.Fatalf("the branch begins at y=%.0f, within the title row ending at y=%.0f", branch.Y, title.Y+title.H)
	}
}

// The Graph has the same filter as History and keeps its own: narrowing the
// graph leaves History whole, and the graph stays narrowed until cleared.
func TestGraphFilterNarrowsTheGraph(t *testing.T) {
	h := menuTestApp(t)
	h.openSection(t, sectionGraph)
	if err := h.tester.Click("Filter commits"); err != nil {
		t.Fatalf("open the graph filter: %v", err)
	}
	h.tester.Frame()
	if !slices.Contains(h.texts(), "Narrow the graph by message, hash, author, path and branch.") {
		t.Fatalf("the graph filter does not name the graph: %q", h.texts())
	}
	if err := h.tester.Click("Search messages or commit hashes"); err != nil {
		t.Fatalf("focus the message search: %v", err)
	}
	h.tester.Type("Initial")
	h.tester.Frame()
	if err := h.tester.Click("Search commits"); err != nil {
		t.Fatalf("apply the graph filter: %v", err)
	}
	h.tester.Frame()
	h.settle(t)
	h.waitFor(t, "the filtered graph", func() bool {
		return !h.app.graphFilter.loading && len(h.app.graphFilter.matches) == 1
	})
	h.tester.Frame()
	if !slices.Contains(h.texts(), "Initial commit") {
		t.Fatalf("the filtered graph does not show the match: %q", h.texts())
	}
	if slices.Contains(h.texts(), "Second commit") {
		t.Fatalf("the filtered graph still shows a commit the filter left out: %q", h.texts())
	}

	// History is a different list, so nothing of the graph's narrowing
	// reaches it. It still holds only its own default, the branch checked
	// out.
	h.openSection(t, sectionHistory)
	got := h.app.historyFilter.applied
	if got.Query != "" || got.Author != "" || got.Branch != "main" {
		t.Fatalf("the graph filter reached History: %#v", got)
	}
	if !slices.Contains(h.texts(), "Second commit") || !slices.Contains(h.texts(), "Initial commit") {
		t.Fatalf("History lost commits when the Graph was filtered: %q", h.texts())
	}

	// The graph keeps its own filter across a visit to History.
	h.openSection(t, sectionGraph)
	if !h.app.graphFilter.narrows() {
		t.Fatal("the graph lost its filter on the way back")
	}
	if slices.Contains(h.texts(), "Second commit") {
		t.Fatalf("the graph forgot its filter: %q", h.texts())
	}
}

// Clearing the graph's filter leaves History's alone: each page's empty
// state acts on the list that is empty.
func TestGraphEmptyFilterClearsOnlyTheGraph(t *testing.T) {
	h := menuTestApp(t)

	// Narrow History to one commit.
	h.openSection(t, sectionHistory)
	if err := h.tester.Click("Filter commits"); err != nil {
		t.Fatalf("open the History filter: %v", err)
	}
	h.tester.Frame()
	if err := h.tester.Click("Search messages or commit hashes"); err != nil {
		t.Fatalf("focus the message search: %v", err)
	}
	h.tester.Type("Initial")
	h.tester.Frame()
	if err := h.tester.Click("Search commits"); err != nil {
		t.Fatalf("apply the History filter: %v", err)
	}
	h.tester.Frame()
	h.settle(t)
	h.waitFor(t, "the filtered History", func() bool {
		return !h.app.historyFilter.loading && len(h.app.historyFilter.matches) == 1
	})

	// A graph filter with no matches shows the empty state.
	h.openSection(t, sectionGraph)
	if err := h.tester.Click("Filter commits"); err != nil {
		t.Fatalf("open the graph filter: %v", err)
	}
	h.tester.Frame()
	if err := h.tester.Click("Search messages or commit hashes"); err != nil {
		t.Fatalf("focus the message search: %v", err)
	}
	h.tester.Type("nothing matches this")
	h.tester.Frame()
	if err := h.tester.Click("Search commits"); err != nil {
		t.Fatalf("apply the graph filter: %v", err)
	}
	h.tester.Frame()
	h.settle(t)
	h.waitFor(t, "the empty graph", func() bool {
		return !h.app.graphFilter.loading && len(h.app.graphFilter.matches) == 0
	})
	h.tester.Frame()
	if !slices.Contains(h.texts(), "No commits match the filter.") {
		t.Fatalf("the empty graph explains nothing: %q", h.texts())
	}

	if err := h.tester.Click("Clear filters"); err != nil {
		t.Fatalf("clear the graph filter: %v", err)
	}
	h.tester.Frame()
	h.settle(t)
	// A cleared Graph goes back to following the branch checked out; All
	// branches is a choice made in the filter's branch field.
	if want := (repository.CommitFilter{Branch: "main"}); h.app.graphFilter.applied != want {
		t.Fatalf("Clear left the graph filter %#v, want it following the checked-out branch", h.app.graphFilter.applied)
	}
	if slices.Contains(h.texts(), "No commits match the filter.") {
		t.Fatalf("the graph stayed empty after clearing: %q", h.texts())
	}

	// History's filter is untouched by the graph's empty state.
	h.openSection(t, sectionHistory)
	if !h.app.historyFilter.narrows() {
		t.Fatal("clearing the graph filter cleared History's too")
	}
	if slices.Contains(h.texts(), "Second commit") {
		t.Fatalf("History forgot its own filter: %q", h.texts())
	}
}

// A branch's commit list has the same filter, without a branch choice: the
// branch is already the one on screen.
func TestBranchCommitsFilterHasNoBranchChoice(t *testing.T) {
	h := menuTestApp(t)
	h.openSection(t, sectionBranches)
	h.settle(t)
	// The Branches page has two filter buttons: the list's own, which filters
	// branches, and the commit list's. Open the commit list's.
	h.app.openCommitFilter(sectionBranches)
	h.refresh()
	if slices.Contains(h.texts(), "All branches") {
		t.Fatalf("the branch commit filter offers a branch choice: %q", h.texts())
	}
	if !slices.Contains(h.texts(), "Author or co-author") {
		t.Fatalf("the branch commit filter has no author field: %q", h.texts())
	}
	if err := h.tester.Click("Search messages or commit hashes"); err != nil {
		t.Fatalf("focus the message search: %v", err)
	}
	h.tester.Type("Initial")
	h.refresh()
	if err := h.tester.Click("Search commits"); err != nil {
		t.Fatalf("apply the branch filter: %v", err)
	}
	h.refresh()
	h.settle(t)
	h.waitFor(t, "the filtered branch commits", func() bool {
		return !h.app.branchCommitsLoading && len(h.app.branchCommits) == 1
	})
	h.refresh()
	if !h.app.branchFilterActive() {
		t.Fatalf("the branch filter was not applied: %#v", h.app.branchFilter)
	}
	if got := h.app.branchCommits[0].Subject; got != "Initial commit" {
		t.Fatalf("the branch's filtered commits start with %q, want Initial commit", got)
	}

	h.app.openCommitFilter(sectionBranches)
	h.refresh()
	if err := h.tester.Click("Clear filters"); err != nil {
		t.Fatalf("clear the branch filter: %v", err)
	}
	h.refresh()
	h.settle(t)
	h.waitFor(t, "the branch's whole history", func() bool {
		return !h.app.branchCommitsLoading && len(h.app.branchCommits) == 2
	})
	if h.app.branchFilterActive() {
		t.Fatalf("Clear left the branch filter applied: %#v", h.app.branchFilter)
	}
}

// The branch's commit list takes the Graph's way of walking and its base too:
// both reach the read, and changing only one of them reads the branch again.
func TestBranchCommitsFilterWalksAndLeavesOutABase(t *testing.T) {
	h, calls := menuTestAppWithCalls(t)
	h.openSection(t, sectionBranches)
	h.settle(t)
	h.waitFor(t, "the branch's whole history", func() bool {
		return !h.app.branchCommitsLoading && len(h.app.branchCommits) == 2
	})
	last := func() repository.CommitFilter {
		t.Helper()
		calls.mu.Lock()
		defer calls.mu.Unlock()
		if len(calls.searches) == 0 {
			t.Fatal("no commit search was made")
		}
		return calls.searches[len(calls.searches)-1]
	}
	count := func() int { calls.mu.Lock(); defer calls.mu.Unlock(); return len(calls.searches) }
	apply := func(searches int) {
		t.Helper()
		h.refresh()
		if err := h.tester.Click("Search commits"); err != nil {
			t.Fatalf("apply the branch filter: %v", err)
		}
		h.refresh()
		h.settle(t)
		h.waitFor(t, "the branch read again", func() bool { return count() >= searches && !h.app.branchCommitsLoading })
	}
	h.app.openCommitFilter(sectionBranches)
	h.refresh()
	for _, want := range []string{"Walk", "First parent", "Ancestry path", "Merges only", "Hide merge commits"} {
		if !slices.Contains(h.texts(), want) {
			t.Fatalf("the branch commit filter lacks %q: %q", want, h.texts())
		}
	}
	if err := h.tester.Click("Merges only"); err != nil {
		t.Fatalf("choose the merges walk: %v", err)
	}
	apply(1)
	if got := last(); got.Walk != repository.WalkMerges || got.Branch != "main" {
		t.Fatalf("the read was asked for %#v, want the merges walk on main", got)
	}
	if !slices.Contains(commitFilterParts(h.app.branchFilter), "Merges only") {
		t.Fatalf("the filter badge does not name the walk: %q", commitFilterParts(h.app.branchFilter))
	}
	// Changing only the walk reads the branch again.
	h.app.openCommitFilter(sectionBranches)
	h.refresh()
	if err := h.tester.Click("First parent"); err != nil {
		t.Fatalf("choose the first-parent walk: %v", err)
	}
	apply(2)
	if got := last(); got.Walk != repository.WalkFirstParent {
		t.Fatalf("the walk was not read again: %#v", got)
	}
	// And so does a base alone.
	h.app.openCommitFilter(sectionBranches)
	h.refresh()
	h.app.branchFilterDraft.Base = "HEAD~1"
	apply(3)
	if got := last(); got.Base != "HEAD~1" || got.Branch != "main" {
		t.Fatalf("the base was not read: %#v", got)
	}
}

// The dialog keeps one height while the authors are read as it opens, and when
// they arrive or fail: the status line it shows for that has a place of its own.
func TestCommitFilterDialogHeightDoesNotJump(t *testing.T) {
	h := menuTestApp(t)
	h.openSection(t, sectionGraph)
	h.app.openCommitFilter(sectionGraph)
	height := func() float32 {
		t.Helper()
		h.refresh()
		panel, ok := h.tester.AccessByRole(ui.RoleDialog, "Filter commits")
		if !ok {
			t.Fatalf("no filter dialog: %q", h.texts())
		}
		return panel.Bounds.H
	}
	h.app.authorsLoading, h.app.authorsError = false, ""
	idle := height()
	h.app.authorsLoading = true
	loading := height()
	h.app.authorsLoading, h.app.authorsError = false, "git failed"
	failed := height()
	if loading != idle || failed != idle {
		t.Fatalf("dialog height changes with the status line: idle=%v loading=%v failed=%v", idle, loading, failed)
	}
}

// The card also offers the walk's modes, the symmetric difference and a raw
// revision field; typing one greys the branch and the base, which it replaces.
func TestHistoryFilterOffersWalkSymmetricAndRawRevisions(t *testing.T) {
	h := menuTestApp(t)
	h.openSection(t, sectionHistory)
	if err := h.tester.Click("Filter commits"); err != nil {
		t.Fatalf("open the commit filter: %v", err)
	}
	h.tester.Frame()
	for _, want := range []string{"Walk", "All", "First parent", "Ancestry path", "Merges only", "Only on one side", "Advanced: raw git revisions"} {
		if !h.tester.HasText(want) {
			t.Fatalf("the filter is missing %q: %q", want, h.texts())
		}
	}
	if h.tester.HasText("Raw git revisions") {
		t.Fatal("the raw field showed before it was unfolded")
	}
	// The scroll area keeps the fold below the test window's fold; open it as
	// its button does.
	h.app.filterRawOpen = true
	h.refresh()
	if !h.tester.HasText("Anything git log accepts") {
		t.Fatalf("the raw field did not unfold: %q", h.texts())
	}
	h.app.historyFilter.draft.Raw = "main..feature"
	h.app.historyFilter.draft.Branch, h.app.historyFilter.draft.Base = "feature", "origin/main"
	h.refresh()
	if !h.tester.HasText("The raw revisions below decide which commits are read") {
		t.Fatalf("no word that the raw revisions replace the refs: %q", h.texts())
	}
	if parts := commitFilterParts(repository.CommitFilter{Raw: "main..feature", Walk: repository.WalkMerges}); len(parts) != 2 || parts[0] != "main..feature" || parts[1] != "Merges only" {
		t.Fatalf("badges = %q", parts)
	}
	if !commitFilterNarrows(repository.CommitFilter{Walk: repository.WalkFirstParent}) {
		t.Fatal("a walk mode alone should count as a filter")
	}
}
