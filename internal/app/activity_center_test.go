package app

import (
	"context"
	"fmt"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

func activityCenterShell(t *testing.T) (*shell, *ui.Tester, *updates) {
	t.Helper()
	s, tt, updated, _ := newShellShot(t, true, defaultTheme)
	a := s.activeApp()
	// Not the Overview: its recent-activity card would print the same rows.
	a.workspaceTab = sectionHistory
	if a.commandLog == nil {
		a.commandLog = repository.NewCommandLog()
	}
	a.commandLog.Record("git push --dry-run", "remote: authentication failed", true)
	a.commandLog.Record("git status", "clean", false)
	a.recordActivityNotice(activitySeverityInfo, "Workspace restored", "Pinned tabs were restored.", activityTarget{})
	tt.Resize(1280, 800)
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	redraw()
	tt.Frame()
	return s, tt, updated
}

// hasRow reports whether the list has a row labelled with the given prefix. The
// page behind the overlay also prints these titles, so only row labels count.
func hasRow(tt *ui.Tester, prefix string) bool {
	for _, text := range tt.Texts() {
		if strings.HasPrefix(text, prefix+" — ") {
			return true
		}
	}
	return false
}

func TestActivityCenterListsFiltersAndOpens(t *testing.T) {
	s, tt, _ := activityCenterShell(t)
	s.openActivityCenter()
	redraw()
	tt.Frame()
	if !tt.HasText("Activity Center") {
		t.Fatal("the Activity Center did not open")
	}
	for _, title := range []string{"git push --dry-run", "git status", "Workspace restored"} {
		if !hasRow(tt, title) {
			t.Fatalf("%q has no row in the Activity Center: %q", title, tt.Texts())
		}
	}

	// Needs attention keeps only the failed command.
	if err := tt.Click("Needs attention"); err != nil {
		t.Fatal(err)
	}
	redraw()
	tt.Frame()
	if !hasRow(tt, "git push --dry-run") || hasRow(tt, "git status") || hasRow(tt, "Workspace restored") {
		t.Fatalf("attention filter kept the wrong rows: %q", tt.Texts())
	}
	if err := tt.Click("Needs attention"); err != nil {
		t.Fatal(err)
	}
	redraw()
	tt.Frame()

	// A source chip narrows to that source.
	if err := tt.Click("Notices"); err != nil {
		t.Fatal(err)
	}
	redraw()
	tt.Frame()
	if !hasRow(tt, "Workspace restored") || hasRow(tt, "git status") {
		t.Fatalf("source filter kept the wrong rows: %q", tt.Texts())
	}
	if err := tt.Click("Notices"); err != nil {
		t.Fatal(err)
	}
	redraw()
	tt.Frame()

	// Opening a command row goes to the command log and leaves the center.
	if err := tt.Click("git push --dry-run — Failed"); err != nil {
		t.Fatalf("open the failed command: %v", err)
	}
	redraw()
	tt.Frame()
	redraw()
	tt.Frame()
	if s.activity.open {
		t.Fatal("the Activity Center stayed open after opening a row")
	}
	if !s.activeApp().commandLogOpen {
		t.Fatal("opening a command activity did not show the command log")
	}
}

func TestActivityCenterKeyboardAndShortcutGuards(t *testing.T) {
	s, tt, _ := activityCenterShell(t)
	tt.Key(ui.Cmd|ui.Shift, ui.KeyA)
	redraw()
	tt.Frame()
	if !s.activity.open {
		t.Fatal("the shortcut did not open the Activity Center")
	}
	// The palette must not open over it.
	s.openCommandPalette()
	if s.palette.open {
		t.Fatal("the command palette opened over the Activity Center")
	}
	tt.Key(0, ui.KeyEscape)
	redraw()
	tt.Frame()
	if s.activity.open {
		t.Fatal("Escape did not close the Activity Center")
	}
}

func TestActivityCenterIsInTheCommandPalette(t *testing.T) {
	s, _, _ := activityCenterShell(t)
	ctx := s.commandContext()
	candidate, ok := catalogCandidate(s.catalogFor(ctx).Search(ctx, "activity center", nil), "activity/open")
	if !ok || !candidate.Enabled {
		t.Fatalf("palette offers no Activity Center command: %+v", candidate)
	}
	s.invokeCommand("activity/open")
	if !s.activity.open {
		t.Fatal("the palette command did not open the Activity Center")
	}
}

func TestActivityCenterScreenshots(t *testing.T) {
	dir := os.Getenv("MYGO_SHOTS")
	if dir == "" {
		t.Skip("set MYGO_SHOTS to a directory to write screenshots")
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	s, tt, updated := activityCenterShell(t)
	s.openActivityCenter()
	saveScreenshot(t, dir, "activity-center-dark", tt)
	s.activity.attention = true
	saveScreenshot(t, dir, "activity-center-attention-dark", tt)
	s.activity.attention = false
	a := s.activeApp()
	a.session = contributorTestSession{
		searchSession: searchSession{fakeSession: fakeSession{}, mu: &sync.Mutex{}, filters: &[]repository.CommitFilter{}},
		contributors: []repository.Contributor{
			{Name: "Alice Example", Email: "alice@example.com", Commits: 128, LastCommit: 1_700_000_000},
			{Name: "Bob Builder", Email: "bob@example.com", Commits: 64, LastCommit: 1_690_000_000},
			{Name: "Chen Wei", Email: "chen@example.com", Commits: 9, LastCommit: 1_650_000_000},
		},
	}
	s.activity.view = activityViewContributors
	settleShot(t, tt, updated, func() bool { return s.activity.contributors.list != nil })
	saveScreenshot(t, dir, "contributors-dark", tt)
	s.toggleContributor(s.visibleContributors()[0])
	settleShot(t, tt, updated, func() bool { return !s.activity.contributors.commitsLoading })
	saveScreenshot(t, dir, "contributors-expanded-dark", tt)
}

// contributorTestSession adds the contributor list to a session that already
// answers commit searches.
type contributorTestSession struct {
	searchSession
	contributors []repository.Contributor
}

func (s contributorTestSession) Contributors(context.Context) ([]repository.Contributor, error) {
	return s.contributors, nil
}

// Match the real session's branch-aware capability. The fixture's data is the
// same for every branch; individual tests supply branch-specific data when
// branch selection itself is under test.
func (s contributorTestSession) ContributorSummary(_ context.Context, _ string) (repository.ContributorSummary, error) {
	return repository.ContributorSummary{Contributors: s.contributors}, nil
}

func TestContributorsListLoadsExpandsAndFiltersHistory(t *testing.T) {
	s, h, filters := commitSearchShell(t)
	h.app.session = contributorTestSession{
		searchSession: h.app.session.(searchSession),
		contributors: []repository.Contributor{
			{Name: "Alice Example", Email: "alice@example.com", Commits: 12, FirstCommit: 1_600_000_000, LastCommit: 1_700_000_000},
			{Name: "Bob Builder", Email: "bob@example.com", Commits: 3, LastCommit: 1_690_000_000},
		},
	}
	s.openActivityCenterView(activityViewContributors)
	s.ensureContributors()
	h.waitFor(t, "the contributor list", func() bool { return !s.activity.contributors.loading && s.activity.contributors.list != nil })
	if got := s.visibleContributors(); len(got) != 2 || got[0].Name != "Alice Example" {
		t.Fatalf("contributors = %+v", got)
	}
	s.activity.query = "bob@"
	if got := s.visibleContributors(); len(got) != 1 || got[0].Name != "Bob Builder" {
		t.Fatalf("search by email = %+v", got)
	}
	s.activity.query = ""

	// Choosing a contributor reads their recent commits by author, on the
	// branch the list was counted for.
	s.activity.contributors.branch = "main"
	s.toggleContributor(s.visibleContributors()[0])
	h.waitFor(t, "their commits", func() bool {
		return !s.activity.contributors.commitsLoading && len(s.activity.contributors.commits) > 0
	})
	if last := (*filters)[len(*filters)-1]; last.Author != "alice@example.com" || last.Branch != "main" || last.Limit != contributorRecentLimit {
		t.Fatalf("recent commits were read with %+v", last)
	}
	if len(s.activity.contributors.commits) != 1 || s.activity.contributors.commits[0].Subject != "Fix the ancient parser" {
		t.Fatalf("recent commits = %+v", s.activity.contributors.commits)
	}
	// A commit narrows History to itself by its hash.
	picked := s.activity.contributors.commits[0]
	s.openContributorCommit(picked)
	if s.activity.open || s.palette.open || h.app.workspaceTab != sectionHistory || h.app.historyFilter.applied.Query != picked.Hash {
		t.Fatalf("the commit was not searched in History: activity=%v palette=%v tab=%d filter=%+v",
			s.activity.open, s.palette.open, h.app.workspaceTab, h.app.historyFilter.applied)
	}
	// Show in History narrows the list to the author.
	h.app.filterHistoryByAuthor("alice@example.com", s.activity.contributors.branch)
	if h.app.workspaceTab != sectionHistory || h.app.historyFilter.applied.Author != "alice@example.com" || h.app.historyFilter.applied.Branch != "main" {
		t.Fatalf("history was not narrowed: tab=%d filter=%+v", h.app.workspaceTab, h.app.historyFilter.applied)
	}
}

func TestContributorsViewRendersAndIsInThePalette(t *testing.T) {
	s, tt, updated := activityCenterShell(t)
	a := s.activeApp()
	a.session = contributorTestSession{
		searchSession: searchSession{fakeSession: fakeSession{}, mu: &sync.Mutex{}, filters: &[]repository.CommitFilter{}},
		contributors:  []repository.Contributor{{Name: "Alice Example", Email: "alice@example.com", Commits: 12, LastCommit: 1_700_000_000}},
	}
	ctx := s.commandContext()
	if candidate, ok := catalogCandidate(s.catalogFor(ctx).Search(ctx, "contributors", nil), "activity/contributors"); !ok || !candidate.Enabled {
		t.Fatalf("palette has no contributors command: %+v", candidate)
	}
	s.invokeCommand("activity/contributors")
	settleShot(t, tt, updated, func() bool { return s.activity.contributors.list != nil })
	if !hasRow(tt, "Alice Example") {
		t.Fatalf("the contributor is not listed: %q", tt.Texts())
	}
	if err := tt.Click("Alice Example — 12 commits"); err != nil {
		t.Fatalf("expand the contributor: %v", err)
	}
	redraw()
	tt.Frame()
	if s.activity.contributors.expanded != "alice@example.com" {
		t.Fatalf("expanded = %q", s.activity.contributors.expanded)
	}
}

// TestOverviewScreenshots is opt-in like the other screenshot harnesses.
func TestOverviewScreenshots(t *testing.T) {
	dir := os.Getenv("MYGO_SHOTS")
	if dir == "" {
		t.Skip("set MYGO_SHOTS to a directory to write screenshots")
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, size := range []struct {
		name string
		w, h int
	}{{"wide", 1280, 1700}, {"narrow", 720, 2300}} {
		s, tt, updated := activityCenterShell(t)
		a := s.activeApp()
		a.session = overviewShowcaseSession()
		a.workspaceTab = sectionOverview
		a.prepareCockpit()
		tt.Resize(float32(size.w), float32(size.h))
		// A working tree with changes in each state, so the card has something
		// to show. The session refreshes the snapshot, so set it on every poll.
		now := time.Now()
		commits := []repository.Commit{
			{Hash: "merge-full", ShortHash: "m3rge00", Subject: "Merged feature/network-update", UnixTimestamp: now.Add(-12 * time.Minute).Unix(), Parents: []string{"parent-1", "parent-2"}},
			{Hash: "fix-full", ShortHash: "a83f21c", Subject: "Fix session timeout handling", UnixTimestamp: now.Add(-8 * time.Minute).Unix(), Parents: []string{"parent"}},
			{Hash: "branch-full", ShortHash: "br4nch0", Subject: "Created feature/api-v2", UnixTimestamp: now.Add(-35 * time.Minute).Unix(), Marks: &repository.CommitMarks{Refs: []repository.CommitRef{{Kind: repository.CommitRefBranch, Name: "feature/api-v2"}}}},
			{Hash: "release-full", ShortHash: "r3l34s3", Subject: "Released v8.0.24", UnixTimestamp: now.Add(-2 * time.Hour).Unix(), Marks: &repository.CommitMarks{Tags: []string{"v8.0.24"}}},
		}
		changes := []repository.File{
			{Path: "internal/app/view_cockpit.go", Staged: true, Tracked: true},
			{Path: "internal/app/cockpit_test.go", Staged: true, Tracked: true},
			{Path: "README.md", Unstaged: true, Tracked: true},
			{Path: "docs/guide.md", Unstaged: true, Tracked: true},
			{Path: "docs/notes.md", Unstaged: true, Tracked: true},
			{Path: "scratch.txt"},
		}
		settleShot(t, tt, updated, func() bool {
			a.snapshot.Branch = "main"
			a.snapshot.Files = changes
			a.snapshot.Commits = commits
			in := a.cockpit.insights
			return a.cockpit.contributors.loaded && in.healthLoaded
		})
		a.snapshot.Files = changes
		a.snapshot.Commits = commits
		redraw()
		tt.Frame()
		saveScreenshot(t, dir, "overview-"+size.name+"-dark", tt)
	}
}

func TestContributorsDefaultToCheckedOutBranchBeforeOverviewOpens(t *testing.T) {
	s, h, _ := commitSearchShell(t)
	h.app.workspaceTab = sectionHistory
	h.app.snapshot.Branches = []repository.Branch{{Name: "main", Head: true}, {Name: "topic"}}
	var reads []string
	var mu sync.Mutex
	h.app.session = summarySession{
		fakeSession: h.app.session.(searchSession).fakeSession,
		summary: repository.ContributorSummary{
			Contributors: []repository.Contributor{{Name: "Alice", Email: "alice@example.com", Commits: 1}},
			TotalCommits: 1,
		},
		reads: &reads,
		mu:    &mu,
	}

	s.openActivityCenterView(activityViewContributors)
	s.ensureContributors()
	h.waitFor(t, "the checked-out branch's contributors", func() bool { return s.activity.contributors.list != nil })
	mu.Lock()
	gotReads := append([]string(nil), reads...)
	mu.Unlock()
	if len(gotReads) != 1 || gotReads[0] != "main" {
		t.Fatalf("contributor history reads = %q, want only the checked-out branch", gotReads)
	}
	if got := s.activity.contributors.branch; got != "main" {
		t.Fatalf("contributor branch = %q, want main", got)
	}
	if got := h.app.cockpit.contributors.branch; got != "main" {
		t.Fatalf("the shared branch picker was left on %q, want main", got)
	}
}

// Hundreds of contributors stay quick to draw: one page at first, more on
// request, sortable, and searchable across the whole list.
func TestContributorsScaleToHundredsOfPeople(t *testing.T) {
	s, h, _ := commitSearchShell(t)
	var people []repository.Contributor
	for i := 0; i < 320; i++ {
		people = append(people, repository.Contributor{
			Name: fmt.Sprintf("Person %03d", i), Email: fmt.Sprintf("p%03d@example.com", i),
			Commits: 1000 - i, LastCommit: int64(1_600_000_000 + i*100),
		})
	}
	h.app.session = contributorTestSession{searchSession: h.app.session.(searchSession), contributors: people}
	s.openActivityCenterView(activityViewContributors)
	s.ensureContributors()
	h.waitFor(t, "the contributor list", func() bool { return s.activity.contributors.list != nil })

	if got := len(s.shownContributors()); got != contributorPageSize {
		t.Fatalf("first page = %d rows, want %d", got, contributorPageSize)
	}
	if got := len(s.visibleContributors()); got != 320 {
		t.Fatalf("the whole list = %d, want 320", got)
	}
	s.activity.contributors.limit = 120
	if got := len(s.shownContributors()); got != 120 {
		t.Fatalf("after show more = %d, want 120", got)
	}

	// Search reaches people beyond the page.
	s.activity.query = "p319@"
	if got := s.visibleContributors(); len(got) != 1 || got[0].Name != "Person 319" {
		t.Fatalf("search across the full list = %+v", got)
	}
	s.activity.query = ""

	// Sorting by recency puts the newest first; by name, alphabetical.
	s.activity.contributors.sortBy = contributorSortRecent
	if first := s.visibleContributors()[0]; first.Name != "Person 319" {
		t.Fatalf("most recent first = %q", first.Name)
	}
	s.activity.contributors.sortBy = contributorSortName
	if first := s.visibleContributors()[0]; first.Name != "Person 000" {
		t.Fatalf("by name first = %q", first.Name)
	}
	s.activity.contributors.sortBy = contributorSortCommits
	if first := s.visibleContributors()[0]; first.Name != "Person 000" {
		t.Fatalf("most commits first = %q", first.Name)
	}
}

// Choosing a person in the overview opens the contributor list already
// searched for them.
func TestOpeningContributorsFromAPersonFiltersToThem(t *testing.T) {
	s, h, _ := commitSearchShell(t)
	h.app.session = contributorTestSession{
		searchSession: h.app.session.(searchSession),
		contributors: []repository.Contributor{
			{Name: "chaud", Email: "chaud@users.noreply.github.com", Commits: 3, LastCommit: 1_700_000_000},
			{Name: "Michael Chaudhary", Email: "chaudharymic@gmail.com", Commits: 2, LastCommit: 1_690_000_000},
		},
	}
	s.openContributorsSearching("chaud@users.noreply.github.com")
	s.ensureContributors()
	h.waitFor(t, "the contributor list", func() bool { return !s.activity.contributors.loading && s.activity.contributors.list != nil })
	if got := s.visibleContributors(); len(got) != 1 || got[0].Name != "chaud" {
		t.Fatalf("contributors = %+v", got)
	}
}

// The list opens with the overview's period, showing each person's commits in
// it and leaving out those with none, and the period can be changed there.
func TestContributorsOpenWithTheOverviewPeriod(t *testing.T) {
	s, h, _ := commitSearchShell(t)
	now := time.Now().Unix()
	h.app.session = contributorTestSession{
		searchSession: h.app.session.(searchSession),
		contributors: []repository.Contributor{
			{Name: "Recent", Email: "recent@example.com", Commits: 9, LastCommit: now, CommitTimes: []int64{now - 40*86400, now - 86400, now}},
			{Name: "Old", Email: "old@example.com", Commits: 4, LastCommit: now - 300*86400, CommitTimes: []int64{now - 300*86400}},
		},
	}
	h.app.cockpit.contributors.period = contributorRangeWeek
	s.openContributorsSearching("")
	s.ensureContributors()
	h.waitFor(t, "the contributor list", func() bool { return !s.activity.contributors.loading && s.activity.contributors.list != nil })
	got := s.visibleContributors()
	if len(got) != 1 || got[0].Name != "Recent" || got[0].Commits != 2 {
		t.Fatalf("last week = %+v", got)
	}
	s.activity.contributors.period = contributorRangeAll
	if got := s.visibleContributors(); len(got) != 2 {
		t.Fatalf("all time = %+v", got)
	}
}

// Searching the contributors down to a few shows the highlighted one in full.
func TestContributorSearchShowsTheAuthorProfile(t *testing.T) {
	s, tt, updated := activityCenterShell(t)
	filters := &[]repository.CommitFilter{}
	recent := time.Now().Add(-20 * 24 * time.Hour).Unix()
	s.activeApp().session = contributorTestSession{
		searchSession: searchSession{fakeSession: fakeSession{}, mu: &sync.Mutex{}, filters: filters},
		contributors: []repository.Contributor{
			{Name: "Alice Example", Email: "alice@example.com", Commits: 12, LastCommit: 1_700_000_000},
			{Name: "Bob Builder", Email: "bob@example.com", Commits: 3, LastCommit: recent,
				CommitTimes: []int64{1_600_000_000, 1_600_000_001, recent}},
		},
	}
	s.openActivityCenterView(activityViewContributors)
	s.activity.contributors.period = contributorPeriodAll(t)
	state := &s.activity.contributors
	settleShot(t, tt, updated, func() bool { return state.list != nil })
	if tt.HasText("Contributor rank") {
		t.Fatal("the profile shows without a search")
	}
	draw := func() {
		redraw()
		tt.Frame()
		tt.Frame()
		finishFrames(tt)
	}
	s.activity.query = "bob@"
	draw()
	for _, want := range []string{"All history", "#2 of 2", "3 (20.0%)", "Copy author email", "Show these commits"} {
		if !tt.HasText(want) {
			t.Fatalf("the profile has no %q", want)
		}
	}
	// The profile stands in for the row, which would repeat it, and the
	// commits wait until they are asked for.
	if tt.HasText("Bob Builder — 3 commits") || tt.HasText("Show in History") {
		t.Fatal("the result row or the commit list is still drawn")
	}

	// The count opens the period's commits; Escape closes that dialog only.
	state.period = contributorRangeMonth
	draw()
	searches := func() (by []repository.CommitFilter) {
		for _, filter := range *filters {
			if filter.Author == "bob@example.com" {
				by = append(by, filter)
			}
		}
		return by
	}
	if !tt.HasText("Last month") || len(searches()) != 0 {
		t.Fatalf("changing the period read commits: %+v", searches())
	}
	if err := tt.Click("Show these commits"); err != nil {
		t.Fatal(err)
	}
	settleShot(t, tt, updated, func() bool { return !state.commitsLoading })
	if got := searches(); len(got) != 1 || got[0].Since.IsZero() {
		t.Fatalf("the month's commits were not read once: %+v", got)
	}
	if !tt.HasText("Recent commits by Bob Builder") || !tt.HasText("Show in History") {
		t.Fatal("the commit list did not open")
	}
	// It says who they are and how many commits there are in all.
	if !tt.HasText("bob@example.com") || !tt.HasText(contributorCountLabel(state.commitsOf.Commits)) {
		t.Fatal("the commit list lacks the author's email or the count")
	}
	// A press inside the list reaches neither dialog's dismissal.
	if err := tt.Click("Recent commits by Bob Builder"); err != nil {
		t.Fatal(err)
	}
	draw()
	if !state.showCommits || !s.activity.open {
		t.Fatalf("a press in the list: list open %v, center open %v", state.showCommits, s.activity.open)
	}
	tt.Key(0, ui.KeyEscape)
	draw()
	if state.showCommits || !s.activity.open || tt.HasText("Show in History") {
		t.Fatalf("Escape: list open %v, center open %v", state.showCommits, s.activity.open)
	}

	// With no commits in the period the profile stays and says so.
	state.period = contributorRangeWeek
	draw()
	if !tt.HasText("No commits in this period") || !tt.HasText("All history") || tt.HasText("Show these commits") {
		t.Fatal("an empty period is not shown as such")
	}
}

func contributorPeriodAll(t *testing.T) int {
	t.Helper()
	for i, period := range contributorRanges {
		if period.days == 0 {
			return i
		}
	}
	t.Fatal("no all-time period")
	return 0
}

// The list opens on the last week however it is reached, and a row's name opens
// that person's card over it without opening their commits.
func TestContributorListDefaultsToAWeekAndNamesOpenTheCard(t *testing.T) {
	s, tt, updated := activityCenterShell(t)
	s.activeApp().session = contributorTestSession{
		searchSession: searchSession{fakeSession: fakeSession{}, mu: &sync.Mutex{}, filters: &[]repository.CommitFilter{}},
		contributors: []repository.Contributor{
			{Name: "Alice Example", Email: "alice@example.com", Commits: 12, LastCommit: 1_700_000_000},
			{Name: "Bob Builder", Email: "bob@example.com", Commits: 3, LastCommit: 1_690_000_000},
		},
	}
	s.openActivityCenterView(activityViewContributors)
	state := &s.activity.contributors
	if state.period != contributorRangeWeek {
		t.Fatalf("period = %d, want the last week", state.period)
	}
	settleShot(t, tt, updated, func() bool { return state.list != nil })
	draw := func() {
		redraw()
		tt.Frame()
		tt.Frame()
		finishFrames(tt)
	}
	open := func() {
		t.Helper()
		if err := tt.Click("Show details for Bob Builder"); err != nil {
			t.Fatal(err)
		}
		draw()
	}
	a := state.app
	open()
	// It counts the list's period first, and nothing by the year.
	if !a.authorCard.open || !tt.HasText("Author details") || !tt.HasText("#2 of 2") || !tt.HasText("Last week") ||
		tt.HasText("Commits in the last year") {
		t.Fatal("the card did not open over the list")
	}
	if state.expanded != "" {
		t.Fatal("the press also opened the row's commits")
	}
	// A press inside the card leaves both; Escape closes the card only.
	if err := tt.Click("Author details"); err != nil {
		t.Fatal(err)
	}
	draw()
	if !a.authorCard.open || !s.activity.open {
		t.Fatalf("a press in the card: card %v, center %v", a.authorCard.open, s.activity.open)
	}
	tt.Key(0, ui.KeyEscape)
	draw()
	if a.authorCard.open || !s.activity.open {
		t.Fatalf("Escape: card %v, center %v", a.authorCard.open, s.activity.open)
	}
	open()
	if err := tt.Click("Close author details"); err != nil {
		t.Fatal(err)
	}
	draw()
	if a.authorCard.open || !s.activity.open {
		t.Fatalf("closing the card: card %v, center %v", a.authorCard.open, s.activity.open)
	}
}
