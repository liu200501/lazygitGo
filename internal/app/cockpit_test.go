package app

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

func TestCockpitLanguageLegendScrollsWithinCard(t *testing.T) {
	a := newApp(nil)
	a.cockpit.insights.langLoaded = true
	stats := &a.cockpit.insights.languages
	for _, name := range []string{"Go", "Python", "JavaScript", "TypeScript", "Rust", "Ruby", "PHP", "Java"} {
		stats.Languages = append(stats.Languages, repository.LanguageShare{Name: name, Bytes: 100, Files: 1})
		stats.TotalBytes += 100
		stats.TotalFiles++
	}
	tester := ui.NewTester(a.cockpitLanguagesCard, 550, 195)
	t.Cleanup(tester.Close)
	redraw()
	tester.Frame()
	first, ok := tester.Find("Go")
	if !ok {
		t.Fatal("the first language is missing")
	}
	tester.Scroll(ui.Point{X: first.X + first.W/2, Y: first.Y + first.H/2}, 0, 400)
	for range 12 {
		tester.Advance(30 * time.Millisecond)
		redraw()
		tester.Frame()
	}
	last, ok := tester.Find("Other")
	if !ok || last.Y+last.H > 188 {
		t.Fatalf("the last language row did not scroll fully into the card: %+v", last)
	}
	if after, ok := tester.Find("Go"); ok && after.Y >= first.Y {
		t.Fatal("the legend did not scroll")
	}
}

func TestCockpitSummaryCleanRepository(t *testing.T) {
	summary := buildCockpitSummary(cockpitInput{Snapshot: repository.Snapshot{Root: "/work/clean", Branch: "main"}})
	if !summary.Repository.Clean || len(summary.Attention) != 1 || summary.Attention[0].ID != "clean" {
		t.Fatalf("clean summary is wrong: %+v", summary)
	}
	if summary.Operation != nil {
		t.Fatalf("zero state was misreported as loaded: %+v", summary)
	}
}

func TestCockpitSummaryWorkingTreeAndDivergence(t *testing.T) {
	input := cockpitInput{Snapshot: repository.Snapshot{
		Root: "/work/dirty", Branch: "feature",
		Files: []repository.File{
			{Path: "staged", Staged: true, Tracked: true},
			{Path: "modified", Unstaged: true, Tracked: true},
			{Path: "new", Unstaged: true},
			{Path: "conflict", HasMergeConflicts: true, Staged: true, Unstaged: true, Tracked: true},
		},
		Branches: []repository.Branch{{Name: "feature", Head: true, Ahead: "3", Behind: "2", UpstreamRemote: "origin", UpstreamBranch: "feature"}},
	}, Reviewed: 2, ReviewTotal: 4}
	summary := buildCockpitSummary(input)
	if summary.WorkingTree.Staged != 1 || summary.WorkingTree.Unstaged != 1 || summary.WorkingTree.Untracked != 1 || summary.WorkingTree.Conflicted != 1 {
		t.Fatalf("working-tree counts are wrong: %+v", summary.WorkingTree)
	}
	if summary.Collaboration.Ahead != 3 || summary.Collaboration.Behind != 2 || summary.Collaboration.Upstream != "origin/feature" {
		t.Fatalf("divergence is wrong: %+v", summary.Collaboration)
	}
	if len(summary.Attention) != 3 || summary.Attention[0].ID != "conflicts" || summary.Attention[1].ID != "branch-ahead" || summary.Attention[2].ID != "staged" {
		t.Fatalf("attention priority/cap is wrong: %+v", summary.Attention)
	}
}

func TestCockpitSummaryOperationAndFailurePriority(t *testing.T) {
	for _, test := range []struct {
		name  string
		input cockpitInput
		want  string
	}{
		{name: "rebase", input: cockpitInput{Snapshot: repository.Snapshot{Operation: "rebase"}}, want: "operation"},
		{name: "bisect", input: cockpitInput{Snapshot: repository.Snapshot{Bisect: &repository.BisectState{Active: true}}}, want: "operation"},
		{name: "failure", input: cockpitInput{ActionError: "fatal: token=ghp_secret", Snapshot: repository.Snapshot{Operation: "merge"}}, want: "failure"},
	} {
		t.Run(test.name, func(t *testing.T) {
			summary := buildCockpitSummary(test.input)
			if len(summary.Attention) == 0 || summary.Attention[0].ID != test.want {
				t.Fatalf("wrong highest-priority attention: %+v", summary.Attention)
			}
			if strings.Contains(fmt.Sprint(summary.Attention), "ghp_secret") {
				t.Fatal("failure attention was not redacted")
			}
		})
	}
}

func TestCockpitSummaryLatestFiveActivity(t *testing.T) {
	activities := make([]activityItem, 8)
	for index := range activities {
		activities[index] = activityItem{ID: activityID{Source: activitySourceCommand, Repo: "repo", Value: fmt.Sprint(index)}, Title: fmt.Sprint(index)}
	}
	summary := buildCockpitSummary(cockpitInput{Recent: activities})
	if len(summary.Recent) != 8 {
		t.Fatal("pure summary unexpectedly filtered its supplied recent copy")
	}
	if !slices.Equal(activities, summary.Recent) || len(cockpitInput{Recent: activities}.Recent) == 0 {
		// The copy check below mutates the original, proving no caller slice is retained.
		t.Fatal("recent fixture was not built")
	}
	activities[0].Title = "changed"
	if summary.Recent[0].Title == "changed" {
		t.Fatal("summary retained the caller's recent slice")
	}
}

func TestCockpitSummaryLoadingIsNotEmpty(t *testing.T) {
	summary := buildCockpitSummary(cockpitInput{
		DetailsLoading: true,
		Snapshot:       repository.Snapshot{Root: "/work/loading"},
	})
	if !summary.Repository.DetailsLoading {
		t.Fatalf("loading flags were lost: %+v", summary)
	}
	if len(summary.Attention) != 2 || summary.Attention[1].ID != "details-loading" {
		t.Fatalf("progressive loading was omitted or treated as a failure: %+v", summary.Attention)
	}
}

func TestCockpitSummaryAttentionMaximumThree(t *testing.T) {
	summary := buildCockpitSummary(cockpitInput{
		ActionError: "failure", DirtyEditors: 2,
		Transfers: []activityTransfer{{State: activityStateFailed}},
		Snapshot: repository.Snapshot{
			Operation: "merge",
			Files:     []repository.File{{HasMergeConflicts: true, Tracked: true}},
			Branches:  []repository.Branch{{Head: true, Ahead: "1", Behind: "0"}},
		},
	})
	if len(summary.Attention) != 3 || summary.Attention[0].ID != "failure" || summary.Attention[1].ID != "operation" || summary.Attention[2].ID != "conflicts" {
		t.Fatalf("attention order/cap is wrong: %+v", summary.Attention)
	}
}

func TestOverviewStartPreferenceMigration(t *testing.T) {
	fresh := defaultSettings()
	if !fresh.OpenRepositoriesOnOverview || !fresh.OverviewStartConfigured || fresh.SectionOrder[0] != "overview" {
		t.Fatalf("fresh defaults did not opt into Overview: %+v", fresh)
	}
	legacy := normalizeSettings(appSettings{
		Theme: defaultTheme, VisibleSections: []string{"code", "changes"}, SectionOrder: []string{"code", "changes"},
	})
	// Existing profiles are moved onto Overview once, as the landing page too.
	if !legacy.OpenRepositoriesOnOverview || !legacy.OverviewStartConfigured || !legacy.OverviewPlacementMigrated {
		t.Fatalf("legacy profile was not given Overview as its landing page: %+v", legacy)
	}
	// Existing profiles keep their own order and landing page, and get Overview
	// shown and first once.
	if !slices.Equal(legacy.SectionOrder[:3], []string{"overview", "code", "changes"}) || !slices.Contains(legacy.VisibleSections, "overview") {
		t.Fatalf("legacy profile was not given Overview first: order=%v visible=%v", legacy.SectionOrder, legacy.VisibleSections)
	}
	a := newApp(nil)
	a.state = stateReady
	a.session = fakeSession{}
	a.settings = legacy
	a.settingsLoaded = true
	if !a.repositoryStartsOnOverview() {
		t.Fatal("migrated legacy profile does not start on Overview")
	}
	a.settings.OpenRepositoriesOnOverview = false
	if a.repositoryStartsOnOverview() {
		t.Fatal("a later choice of another landing page was ignored")
	}
	a.settings = fresh
	if !a.repositoryStartsOnOverview() {
		t.Fatal("fresh loaded profile did not select Overview")
	}
	a.session = nil
	if a.repositoryStartsOnOverview() || a.sectionVisible(sectionOverview) {
		t.Fatal("editor-only workspace exposed or selected Overview")
	}
}

func TestOverviewViewCommandsUseCatalogAndSurviveExtraFrames(t *testing.T) {
	h, _ := menuTestAppWithCalls(t)
	h.app.setWorkspaceTab(sectionOverview)
	var invoked []commandID
	h.app.invokeCommand = func(id commandID) commandInvokeResult {
		invoked = append(invoked, id)
		return commandInvokeResult{Status: commandInvokeAccepted}
	}
	h.app.resolveCommand = func(commandID) commandState { return commandState{Visible: true, Enabled: true} }
	// Tall enough for the last card to be on screen.
	h.tester.Resize(1280, 1800)
	h.refresh()
	h.refresh()
	texts := h.texts()
	for _, expected := range []string{"Working tree", "Collaboration", "Recent activity"} {
		if !slices.Contains(texts, expected) {
			t.Errorf("Overview is missing %q: %q", expected, texts)
		}
	}
	for _, removed := range []string{"Continue where you left off", "Operation & recovery"} {
		if slices.Contains(texts, removed) {
			t.Errorf("Overview still shows the removed %q card", removed)
		}
	}
	if err := h.tester.Click("Open Command log"); err != nil {
		t.Fatal(err)
	}
	if len(invoked) != 1 || invoked[0] != commandOpenLog {
		t.Fatalf("CTA did not use Command Catalog: %v", invoked)
	}
	// Attention and cards can disappear/appear across builds without retaining
	// stale elements or losing stable identities.
	h.app.actionError = "fatal: example"
	h.refresh()
	h.app.actionError = ""
	h.refresh()
	h.refresh()
	if h.app.crash != "" {
		t.Fatalf("Overview rebuild crashed: %s", h.app.crash)
	}
}

func TestOverviewFillsTallViewportAndScrollsInShortWindows(t *testing.T) {
	h, _ := menuTestAppWithCalls(t)
	a := h.app
	a.snapshot.Files = nil
	a.cockpit.insights.healthLoaded = true
	tester := ui.NewTester(a.cockpitView, 3840, 1080)
	t.Cleanup(tester.Close)
	tester.SetPreferences(ui.Preferences{ReduceMotion: true})
	cardBounds := func(label string) ui.Rect {
		t.Helper()
		card, ok := tester.AccessNamed(label)
		if !ok {
			t.Fatalf("missing Overview card %q", label)
		}
		return card.Bounds
	}
	redraw()
	tester.Frame()
	redraw()
	tester.Frame()
	initial := cardBounds("Recent activity").H

	tester.Resize(3840, 2160)
	redraw()
	tester.Frame()
	redraw()
	tester.Frame()
	redraw()
	tester.Frame()
	recent := cardBounds("Recent activity")
	if bottom := recent.Y + recent.H; bottom < 2160-2*cardGap() || bottom > 2160-cardGap()/2 || recent.H <= initial || a.cockpit.scroll.MaxY() != 0 {
		t.Fatalf("recent activity did not grow to the viewport bottom: bounds=%+v max scroll=%g", recent, a.cockpit.scroll.MaxY())
	}
	height := cardBounds("Branch health").H
	for _, label := range []string{"Commit history", "Working tree", "Collaboration"} {
		if got := cardBounds(label).H; got < height-0.001 || got > height+0.001 {
			t.Errorf("%s height = %g, want %g (within 0.001 DIP)", label, got, height)
		}
	}

	tester.Resize(720, 400)
	redraw()
	tester.Frame()
	redraw()
	tester.Frame()
	redraw()
	tester.Frame()
	if a.cockpit.scroll.MaxY() <= 0 {
		t.Fatal("a short window clipped the cards without allowing scrolling")
	}
	tester.Scroll(ui.Point{X: 360, Y: 200}, 0, 10000)
	recent = cardBounds("Recent activity")
	if bottom := recent.Y + recent.H; bottom > 400-cardGap()/2 || bottom < 400-2*cardGap() {
		t.Fatalf("scrolling did not reach the last card: bounds=%+v", recent)
	}
}

func TestOverviewResponsiveWidths(t *testing.T) {
	for _, width := range []int{720, 1280, 1920} {
		t.Run(fmt.Sprint(width), func(t *testing.T) {
			h, _ := menuTestAppWithCalls(t)
			h.app.setWorkspaceTab(sectionOverview)
			h.tester.Resize(float32(width), 900)
			h.refresh()
			h.refresh()
			if h.app.crash != "" {
				t.Fatalf("Overview crashed at %d DIP: %s", width, h.app.crash)
			}
			if info, ok := h.tester.AccessNamed("Working tree"); ok {
				if info.Bounds.X < 0 || info.Bounds.X+info.Bounds.W > float32(width) {
					t.Fatalf("a card overflows %d DIP: %+v", width, info.Bounds)
				}
			}
		})
	}
}

func BenchmarkCockpitSummaryLargeRepository(b *testing.B) {
	input := cockpitInput{Snapshot: repository.Snapshot{Root: "/work/large", Branch: "main"}}
	for index := 0; index < 5000; index++ {
		input.Snapshot.Files = append(input.Snapshot.Files, repository.File{Path: fmt.Sprintf("file-%d", index), Staged: index%3 == 0, Unstaged: true, Tracked: index%5 != 0})
	}
	for index := 0; index < 500; index++ {
		input.Recent = append(input.Recent, activityItem{OccurredAt: time.Unix(int64(index), 0)})
	}
	b.ReportAllocs()
	for b.Loop() {
		_ = buildCockpitSummary(input)
	}
}

// Entering the Overview reads the contributor statistics once and shows them;
// switching the period recounts them without reading Git again.
func TestOverviewShowsContributorStatistics(t *testing.T) {
	h, _ := menuTestAppWithCalls(t)
	now := time.Now().Unix()
	day := int64(24 * 3600)
	h.app.session = summarySession{fakeSession: h.app.session.(fakeSession), summary: repository.ContributorSummary{
		Contributors: []repository.Contributor{
			{Name: "Alice Example", Email: "alice@example.com", Commits: 4, CommitTimes: []int64{now - 200*day, now - 40*day, now - 2*day, now - day}},
			{Name: "Bob Builder", Email: "bob@example.com", Commits: 2, CommitTimes: []int64{now - 300*day, now - 3*day}},
		},
		TotalCommits: 6, FirstCommit: now - 300*day, LastCommit: now - day,
	}}
	h.app.setWorkspaceTab(sectionOverview)
	h.tester.Resize(1280, 1800)
	h.refresh()
	h.waitFor(t, "the contributor statistics", func() bool { return h.app.cockpit.contributors.loaded })
	h.refresh()
	texts := h.texts()
	for _, want := range []string{"Contributors", "Most active · 2 people", "3 commits"} {
		if !slices.Contains(texts, want) {
			t.Errorf("Overview is missing %q: %q", want, texts)
		}
	}
	// The default period is the last week: Alice has 2 commits, Bob 1.
	if _, ok := h.tester.Find("Alice Example — 2 commits"); !ok {
		t.Fatalf("top contributor for the week is missing: %q", texts)
	}
	// A longer period reads the history again instead of reusing the week's data.
	if err := h.tester.Click("Contributor period"); err != nil {
		t.Fatal(err)
	}
	h.refresh()
	if err := h.tester.Click("Last year"); err != nil {
		t.Fatal(err)
	}
	h.refresh()
	// A longer period reads the history again (it covers twice the period), so
	// wait for that read before counting.
	h.waitFor(t, "the year's contributors", func() bool { return h.app.cockpit.contributors.loaded })
	h.refresh()
	if _, ok := h.tester.Find("Alice Example — 4 commits"); !ok {
		t.Fatalf("switching to a year did not recount: %q", h.texts())
	}

	// A session that cannot read contributors leaves the card out.
	plain, _ := menuTestAppWithCalls(t)
	plain.app.setWorkspaceTab(sectionOverview)
	plain.tester.Resize(1280, 1800)
	plain.tester.Frame()
	plain.tester.Frame()
	if slices.Contains(plain.texts(), "Top contributors") || !plain.app.cockpit.contributors.unavailable {
		t.Fatal("an unsupported session should have no Contributors card")
	}
}

func TestOverviewContributorCardsUseBalancedIdentityAndCounts(t *testing.T) {
	a := newApp(fakeOpener{})
	now := time.Now()
	state := &a.cockpit.contributors
	state.loaded = true
	state.summary = repository.ContributorSummary{
		Contributors: []repository.Contributor{
			{Name: "Alice", Email: "alice@example.com"},
			{Name: "Bob", Email: "bob@example.com"},
			{Name: "Chen", Email: "chen@example.com"},
			{Name: "Dana", Email: "dana@example.com"},
		},
	}
	for index, at := range []int{20, 7, 2, 0} {
		for commit := 0; commit <= at; commit++ {
			state.summary.Contributors[index].CommitTimes = append(state.summary.Contributors[index].CommitTimes,
				now.Add(-time.Duration(commit+1)*time.Hour).Unix())
		}
		state.summary.Contributors[index].Commits = at + 1
		state.summary.TotalCommits += at + 1
	}
	state.stats = computeContributorRange(state.summary, contributorRangeWeek, now)
	a.cockpit.width = 1200
	tester := ui.NewTester(func() { a.cockpitContributorsBody(true) }, 1200, 300)
	t.Cleanup(tester.Close)
	tester.Frame()

	avatar, ok := tester.Find("Alice")
	if !ok {
		t.Fatal("the top contributor avatar is missing")
	}
	if avatar.W != 44 || avatar.H != 44 {
		t.Fatalf("contributor avatar is %gx%g, want 44x44", avatar.W, avatar.H)
	}
	commits, ok := tester.Find("21")
	if !ok {
		t.Fatal("the top contributor commit count is missing")
	}
	if commits.H < 20 {
		t.Fatalf("the commit total is not visually emphasized: bounds=%+v", commits)
	}
	if commits.X < avatar.X+avatar.W || commits.Y >= avatar.Y+avatar.H || commits.Y+commits.H <= avatar.Y {
		t.Fatalf("identity and count are not side by side: avatar=%+v commits=%+v", avatar, commits)
	}
	for _, text := range []string{"63.64%", "#4"} {
		if !slices.ContainsFunc(tester.Texts(), func(shown string) bool { return strings.HasPrefix(shown, text) }) {
			t.Errorf("missing %q: %q", text, tester.Texts())
		}
	}
	if share := state.stats.Top[0]; len(share.Buckets) != 7 || share.ActiveDays == 0 {
		t.Errorf("the top contributor's trend = %v over %d days", share.Buckets, share.ActiveDays)
	}
	for _, item := range []struct {
		name, label string
	}{{"Alice", "Alice — 21 commits"}, {"Bob", "Bob — 8 commits"}, {"Chen", "Chen — 3 commits"}, {"Dana", "Dana — 1 commit"}} {
		if _, ok := tester.Find(item.label); !ok {
			t.Errorf("missing contributor card for %s", item.name)
		}
	}
}

func TestContributorRangeCountsPeriodsAndTrend(t *testing.T) {
	now := time.Unix(100_000_000, 0)
	day := int64(24 * 3600)
	at := func(daysAgo int64) int64 { return now.Unix() - daysAgo*day }
	summary := repository.ContributorSummary{
		Contributors: []repository.Contributor{
			{Name: "A", Email: "a@x", Commits: 5, CommitTimes: []int64{at(400), at(20), at(12), at(2), at(1)}},
			{Name: "B", Email: "b@x", Commits: 2, CommitTimes: []int64{at(10), at(3)}},
			{Name: "C", Email: "c@x", Commits: 1, CommitTimes: []int64{at(500)}},
		},
		TotalCommits: 8, FirstCommit: at(500), LastCommit: at(1),
	}
	week := computeContributorRange(summary, contributorRangeWeek, now)
	if week.Commits != 3 || week.Active != 2 || week.Total != 3 {
		t.Fatalf("week = %+v", week)
	}
	// The week before had A's commit 12 days ago and B's 10 days ago.
	if week.PreviousCommits != 2 {
		t.Fatalf("previous week = %d, want 2", week.PreviousCommits)
	}
	if len(week.Top) != 2 || week.Top[0].Contributor.Name != "A" || week.Top[0].Commits != 2 {
		t.Fatalf("top of the week = %+v", week.Top)
	}
	sum := 0
	for _, count := range week.Buckets {
		sum += count
	}
	if len(week.Buckets) != 7 || sum != 3 || week.Buckets[5] != 1 {
		t.Fatalf("week chart = %v", week.Buckets)
	}
	month := computeContributorRange(summary, contributorRangeMonth, now)
	if month.Commits != 6 || month.Active != 2 {
		t.Fatalf("month = %+v", month)
	}
	all := computeContributorRange(summary, contributorRangeAll, now)
	if all.Commits != 8 || all.Active != 3 || all.PreviousCommits != 0 || len(all.Buckets) != 24 {
		t.Fatalf("all time = %+v", all)
	}
	total := 0
	for _, count := range all.Buckets {
		total += count
	}
	if total != 8 {
		t.Fatalf("all-time chart lost commits: %v", all.Buckets)
	}
	if all.TopShare != 100 {
		t.Fatalf("top share = %d", all.TopShare)
	}
}

// The branch picker counts another branch's history, and a branch read earlier
// is reused instead of read again.
func TestOverviewContributorsFollowTheChosenBranch(t *testing.T) {
	h, _ := menuTestAppWithCalls(t)
	now := time.Now().Unix()
	day := int64(24 * 3600)
	var reads []string
	mu := &sync.Mutex{}
	h.app.session = summarySession{
		fakeSession: h.app.session.(fakeSession), reads: &reads, mu: mu,
		summary: repository.ContributorSummary{
			Contributors: []repository.Contributor{{Name: "Alice", Email: "a@x", Commits: 2, CommitTimes: []int64{now - day, now - 2*day}}},
			TotalCommits: 2,
		},
		byBranch: map[string]repository.ContributorSummary{
			"feature": {
				Contributors: []repository.Contributor{{Name: "Zoe", Email: "z@x", Commits: 1, CommitTimes: []int64{now - day}}},
				TotalCommits: 1,
			},
		},
	}
	h.app.snapshot.Branches = []repository.Branch{{Name: "main", Head: true}, {Name: "feature"}}
	h.app.setWorkspaceTab(sectionOverview)
	h.tester.Resize(1280, 1800)
	h.refresh()
	h.waitFor(t, "the current branch", func() bool { return h.app.cockpit.contributors.loaded })
	// The Overview starts on the checked-out branch, not on every branch.
	if h.app.cockpit.contributors.branch != "main" {
		t.Fatalf("the Overview started on %q, want the current branch", h.app.cockpit.contributors.branch)
	}
	if got := h.app.cockpit.contributors.stats.Top; len(got) != 1 || got[0].Contributor.Name != "Alice" {
		t.Fatalf("current-branch top = %+v", got)
	}

	h.app.selectContributorBranch("feature", "feature")
	h.waitFor(t, "the feature branch", func() bool { return h.app.cockpit.contributors.loaded })
	if got := h.app.cockpit.contributors.stats.Top; len(got) != 1 || got[0].Contributor.Name != "Zoe" {
		t.Fatalf("feature top = %+v", got)
	}

	// Back to the first branch: from the cache, with no further read.
	h.app.selectContributorBranch("main", "main")
	if !h.app.cockpit.contributors.loaded || h.app.cockpit.contributors.stats.Top[0].Contributor.Name != "Alice" {
		t.Fatalf("a branch read earlier was not reused: %+v", h.app.cockpit.contributors.stats.Top)
	}
	mu.Lock()
	defer mu.Unlock()
	main, feature := 0, 0
	for _, branch := range reads {
		switch branch {
		case "main":
			main++
		case "feature":
			feature++
		}
	}
	// The contributor list and the heat map each read a branch once; going back
	// to "main" read nothing more for the list.
	if main < 1 || feature < 1 || len(h.app.cockpit.contributors.cache) != 2 {
		t.Fatalf("branches read = %q, cache = %d", reads, len(h.app.cockpit.contributors.cache))
	}
	choices := h.app.contributorBranchChoices()
	if len(choices) < 3 || choices[0].branch != "" || choices[1].branch != "main" {
		t.Fatalf("branch choices = %+v", choices)
	}
}

func TestCommitHeatmapCountsDaysStreaksAndLevels(t *testing.T) {
	now := time.Date(2026, 6, 10, 15, 0, 0, 0, time.Local) // a Wednesday
	at := func(daysAgo int, hour int) int64 {
		day := time.Date(2026, 6, 10, hour, 0, 0, 0, time.Local).AddDate(0, 0, -daysAgo)
		return day.Unix()
	}
	summary := repository.ContributorSummary{Contributors: []repository.Contributor{
		{Name: "A", Email: "a@x", CommitTimes: []int64{at(0, 9), at(0, 11), at(1, 10), at(2, 10), at(9, 10), at(400, 10)}},
	}}
	heat := buildCommitHeatmap(summary, 4, now)
	if len(heat.Weeks) != 4 {
		t.Fatalf("weeks = %d", len(heat.Weeks))
	}
	// 5 commits fall inside four weeks; the one 400 days ago does not.
	if heat.Total != 5 || heat.ActiveDays != 4 || heat.Max != 2 {
		t.Fatalf("total=%d active=%d max=%d", heat.Total, heat.ActiveDays, heat.Max)
	}
	if heat.LongestStreak != 3 {
		t.Fatalf("longest streak = %d, want 3 (today, yesterday and the day before)", heat.LongestStreak)
	}
	if heat.Busiest.Count != 2 || !heat.Busiest.Date.Equal(time.Date(2026, 6, 10, 0, 0, 0, 0, time.Local)) {
		t.Fatalf("busiest = %+v", heat.Busiest)
	}
	// The last column starts on Monday; days after today are out of range.
	last := heat.Weeks[3]
	if weekdayIndex(last[0].Date) != 0 || last[2].Count != 2 || last[3].InRange {
		t.Fatalf("last week = %+v", last)
	}
	if heatLevel(0, 10) != 0 || heatLevel(1, 10) != 1 || heatLevel(10, 10) != 4 || heatLevel(5, 10) != 2 {
		t.Fatal("heat levels are off")
	}
}

func TestBranchHealthGroupsMergedStaleAndFarBehind(t *testing.T) {
	now := time.Unix(200_000_000, 0)
	day := int64(24 * 3600)
	health := repository.BranchHealth{Default: "main", Branches: []repository.BranchHealthEntry{
		{Name: "main", Current: true, LastCommit: now.Unix()},
		{Name: "done", Merged: true, LastCommit: now.Unix() - 5*day, Behind: 3},
		{Name: "abandoned", LastCommit: now.Unix() - 200*day, Behind: 40},
		{Name: "ancient", LastCommit: now.Unix() - 400*day, Behind: 900},
		{Name: "drifting", LastCommit: now.Unix() - 10*day, Behind: 350},
		{Name: "healthy", LastCommit: now.Unix() - 2*day, Behind: 4},
		{Name: "origin/main", Remote: true, LastCommit: now.Unix()},
		{Name: "origin/done", Remote: true, Merged: true, LastCommit: now.Unix() - 9*day},
	}}
	stats := classifyBranchHealth(health, now)
	if stats.Local != 6 || stats.Remote != 2 {
		t.Fatalf("local=%d remote=%d", stats.Local, stats.Remote)
	}
	merged, stale, behind := stats.Groups[branchCategoryMerged], stats.Groups[branchCategoryStale], stats.Groups[branchCategoryBehind]
	if len(merged) != 2 || len(stale) != 2 || len(behind) != 1 {
		t.Fatalf("groups = merged %v stale %v behind %v", merged, stale, behind)
	}
	if stale[0].Name != "ancient" || behind[0].Name != "drifting" {
		t.Fatalf("order wrong: stale %v behind %v", stale, behind)
	}
}

func TestOverviewShowsHeatmapCommitHistoryAndBranchHealth(t *testing.T) {
	h, _ := menuTestAppWithCalls(t)
	now := time.Now().Unix()
	day := int64(24 * 3600)
	h.app.snapshot.Branches = []repository.Branch{{Name: "main", Head: true}, {Name: "done"}, {Name: "old"}}
	h.app.session = insightsSession{
		summarySession: summarySession{fakeSession: h.app.session.(fakeSession), summary: repository.ContributorSummary{
			Contributors: []repository.Contributor{{Name: "Alice", Email: "a@x", Commits: 3, CommitTimes: []int64{now - 5*day, now - 4*day, now - day}}},
			TotalCommits: 3, FirstCommit: now - 5*day, LastCommit: now - day,
		}},
		health: repository.BranchHealth{Default: "main", Branches: []repository.BranchHealthEntry{
			{Name: "main", Current: true, LastCommit: now},
			{Name: "done", Merged: true, LastCommit: now - 3*day, Behind: 2},
			{Name: "old", LastCommit: now - 300*day, Behind: 40},
		}},
	}
	h.app.setWorkspaceTab(sectionOverview)
	h.tester.Resize(1280, 2400)
	h.refresh()
	h.waitFor(t, "the history reads", func() bool {
		return h.app.cockpit.contributors.loaded && h.app.cockpit.insights.healthLoaded
	})
	h.refresh()
	texts := h.texts()
	for _, want := range []string{"Commit activity", "Commit history", "Recent activity", "Branch health", "3 commits in 2026"} {
		if !slices.Contains(texts, want) {
			t.Errorf("Overview is missing %q: %q", want, texts)
		}
	}
	if slices.Contains(texts, "Code changes") {
		t.Fatal("the replaced Code changes card is still present")
	}
	// The merged group is first. Branches are only listed here: deleting them
	// is left to the Branches page.
	if _, ok := h.tester.Find("1 Merged"); !ok {
		t.Fatalf("merged group chip is missing: %q", texts)
	}
	if _, ok := h.tester.Find("Delete branch done"); ok {
		t.Fatal("the Overview should not offer to delete a branch")
	}
	if _, ok := h.tester.Find("Open Branches"); !ok {
		t.Fatalf("the Open Branches button is missing: %q", texts)
	}
	// The stale group lists the old branch.
	if err := h.tester.Click("1 Stale"); err != nil {
		t.Fatal(err)
	}
	h.refresh()
	if _, ok := h.tester.Find("old"); !ok {
		t.Fatalf("the stale branch is not listed: %q", h.texts())
	}
}

func TestOverviewBranchHealthKeepsHeightAcrossGroupsAndScrolls(t *testing.T) {
	h, _ := menuTestAppWithCalls(t)
	a := h.app
	insights := &a.cockpit.insights
	insights.healthLoaded = true
	insights.health = branchHealthStats{
		Default: "main",
		Groups: [3][]repository.BranchHealthEntry{
			branchCategoryMerged: {{Name: "merged"}},
			branchCategoryBehind: {
				{Name: "behind-1", Behind: 1200}, {Name: "behind-2", Behind: 1100},
				{Name: "behind-3", Behind: 1000}, {Name: "behind-4", Behind: 900},
				{Name: "behind-5", Behind: 800}, {Name: "behind-6", Behind: 700},
				{Name: "behind-7", Behind: 600}, {Name: "behind-8", Behind: 500},
				{Name: "behind-9", Behind: 400}, {Name: "behind-10", Behind: 350},
				{Name: "behind-11", Behind: 300}, {Name: "behind-12", Behind: 200},
			},
		},
	}
	tester := ui.NewTester(a.cockpitBranchHealthCard, 800, 400)
	t.Cleanup(tester.Close)
	tester.Frame()

	cardHeight := func() float32 {
		t.Helper()
		card, ok := tester.AccessNamed("Branch health")
		if !ok {
			t.Fatal("the Branch health card is missing")
		}
		return card.Bounds.H
	}
	listBounds := func() ui.Rect {
		t.Helper()
		list, ok := tester.Find("Branch health branches")
		if !ok {
			t.Fatal("the branch health scroll view is missing")
		}
		return list
	}
	mergedHeight, mergedList := cardHeight(), listBounds()
	if mergedList.H != 158 {
		t.Fatalf("a short group changed the list height to %g, want 158", mergedList.H)
	}
	if err := tester.Click("12 Far behind"); err != nil {
		t.Fatal(err)
	}
	tester.Frame()
	if behindHeight := cardHeight(); behindHeight != mergedHeight {
		t.Fatalf("Branch health changed height from %g to %g when the category changed", mergedHeight, behindHeight)
	}
	list := listBounds()
	if list.H != mergedList.H {
		t.Fatalf("the list changed height from %g to %g when the category changed", mergedList.H, list.H)
	}
	lastBefore, ok := tester.Find("behind-12")
	if !ok || lastBefore.Y < list.Y+list.H {
		t.Fatalf("the longest branch list fits without scrolling: last=%+v list=%+v", lastBefore, list)
	}
	tester.Scroll(list.Center(), 0, 10000)
	tester.Frame()
	lastAfter, ok := tester.Find("behind-12")
	if !ok || lastAfter.Y >= lastBefore.Y || lastAfter.Y >= list.Y+list.H || lastAfter.Y+lastAfter.H <= list.Y {
		t.Fatalf("scrolling did not reveal the last far-behind branch: before=%+v after=%+v list=%+v", lastBefore, lastAfter, list)
	}
}

// The heat map takes the height its card has instead of a fixed few pixels.
func TestOverviewHeatmapFillsItsCard(t *testing.T) {
	h, _ := menuTestAppWithCalls(t)
	now := time.Now().Unix()
	day := int64(24 * 3600)
	h.app.snapshot.Branches = []repository.Branch{{Name: "main", Head: true}, {Name: "done"}, {Name: "old"}}
	h.app.session = insightsSession{
		summarySession: summarySession{fakeSession: h.app.session.(fakeSession), summary: repository.ContributorSummary{
			Contributors: []repository.Contributor{{Name: "Alice", Email: "a@x", Commits: 3, CommitTimes: []int64{now - 5*day, now - 4*day, now - day}}},
			TotalCommits: 3, FirstCommit: now - 5*day, LastCommit: now - day,
		}},
		health: repository.BranchHealth{Default: "main", Branches: []repository.BranchHealthEntry{
			{Name: "done", Merged: true, LastCommit: now - 3*day, Behind: 2},
			{Name: "d2", Merged: true, LastCommit: now - 3*day}, {Name: "d3", Merged: true, LastCommit: now - 3*day},
			{Name: "d4", Merged: true, LastCommit: now - 3*day}, {Name: "d5", Merged: true, LastCommit: now - 3*day},
			{Name: "d6", Merged: true, LastCommit: now - 3*day}, {Name: "old", LastCommit: now - 300*day, Behind: 40},
		}},
	}
	h.app.setWorkspaceTab(sectionOverview)
	h.tester.Resize(1280, 2400)
	h.refresh()
	h.waitFor(t, "the history reads", func() bool {
		return h.app.cockpit.contributors.loaded && h.app.cockpit.insights.healthLoaded
	})
	h.refresh()
	info, ok := h.tester.AccessNamed("Commits over the period")
	if !ok {
		t.Fatal("the contributor chart is missing")
	}
	if info.Bounds.H < 44 {
		t.Errorf("the contributor chart is only %.0f DIP high", info.Bounds.H)
	}
}

// A wide window leaves room beside a year of weeks: the grid sits in the middle
// of its card, not against its left edge.
func TestOverviewHeatmapIsCentredInAWideCard(t *testing.T) {
	h, _ := menuTestAppWithCalls(t)
	now := time.Now().Unix()
	h.app.session = insightsSession{
		summarySession: summarySession{fakeSession: h.app.session.(fakeSession), summary: repository.ContributorSummary{
			Contributors: []repository.Contributor{{Name: "Alice", Email: "a@x", Commits: 1, CommitTimes: []int64{now}}},
			TotalCommits: 1, FirstCommit: now, LastCommit: now,
		}},
	}
	h.app.setWorkspaceTab(sectionOverview)
	h.tester.Resize(2560, 2400)
	h.refresh()
	h.waitFor(t, "the history reads", func() bool { return h.app.cockpit.insights.heatLoaded })
	h.refresh()
	grid, ok := h.tester.AccessNamed("Commits per day")
	if !ok {
		t.Fatal("the heat map is missing")
	}
	// The card carries its title as its name, so this is its whole width.
	card, ok := h.tester.Find("Commit activity")
	if !ok {
		t.Fatal("the card is missing")
	}
	// The day names, 26 wide and 6 apart from the weeks, belong to the grid.
	before := grid.Bounds.X - 32 - card.X
	after := card.X + card.W - (grid.Bounds.X + grid.Bounds.W)
	if before-after > 2 || after-before > 2 {
		t.Errorf("the heat map has %.0f DIP before it and %.0f after it", before, after)
	}
	// Up and down it sits between the header and the chips. The month names,
	// 12 high and 3 apart from the days, belong to it.
	toggle, ok := h.tester.AccessNamed("Show commits as a line over the weeks")
	if !ok {
		t.Fatal("the view toggle is missing")
	}
	chip, ok := h.tester.Find("1 commits in 2026")
	if !ok {
		t.Fatalf("the commit count is missing: %q", h.texts())
	}
	above := grid.Bounds.Y - 15 - (toggle.Bounds.Y + toggle.Bounds.H)
	below := chip.Y - (grid.Bounds.Y + grid.Bounds.H)
	t.Logf("toggle %+v grid %+v chip %+v: %.0f above, %.0f below", toggle.Bounds, grid.Bounds, chip, above, below)
	if above-below > 6 || below-above > 6 {
		t.Errorf("the heat map has %.0f DIP above it and %.0f below it", above, below)
	}
}

// overviewWithPeople opens the Overview of a repository with this many active
// contributors, named Person 1 (the most active) upwards.
func overviewWithPeople(t *testing.T, people int, width, height float32) *harness {
	t.Helper()
	h, _ := menuTestAppWithCalls(t)
	now := time.Now().Unix()
	summary := repository.ContributorSummary{FirstCommit: now - 100, LastCommit: now}
	for i := range people {
		times := make([]int64, people-i)
		for j := range times {
			times[j] = now - int64(j+1)
		}
		summary.Contributors = append(summary.Contributors, repository.Contributor{
			Name: fmt.Sprintf("Person %d", i+1), Email: fmt.Sprintf("p%d@x", i+1), Commits: len(times), CommitTimes: times,
		})
		summary.TotalCommits += len(times)
	}
	h.app.session = insightsSession{summarySession: summarySession{fakeSession: h.app.session.(fakeSession), summary: summary}}
	h.app.setWorkspaceTab(sectionOverview)
	h.tester.Resize(width, height)
	h.refresh()
	h.waitFor(t, "the history reads", func() bool { return h.app.cockpit.contributors.loaded })
	h.refresh()
	return h
}

// personCard is where the card or row of the person at this rank is.
func personCard(t *testing.T, h *harness, rank, people int) ui.Rect {
	t.Helper()
	label := fmt.Sprintf("Person %d — %s", rank, contributorCountLabel(people-rank+1))
	info, ok := h.tester.AccessNamed(label)
	if !ok {
		t.Fatalf("%q is missing: %q", label, h.texts())
	}
	return info.Bounds
}

// The people cards keep the same gap between them at any size of window.
func TestOverviewContributorCardsKeepTheirGaps(t *testing.T) {
	for _, size := range [][2]float32{{1040, 700}, {1280, 560}, {1280, 800}, {1600, 2400}, {2560, 1300}} {
		h := overviewWithPeople(t, 4, size[0], size[1])
		one, two, three, four := personCard(t, h, 1, 4), personCard(t, h, 2, 4), personCard(t, h, 3, 4), personCard(t, h, 4, 4)
		// The bounds are of what shows: a card cut off is lower than any.
		if four.H < cockpitContributorCardMinHeight-1 {
			t.Errorf("%.0fx%.0f: the fourth person is cut off: %+v", size[0], size[1], four)
		}
		card, ok := h.tester.Find("Contributors")
		if !ok || four.Y+four.H > card.Y+card.H {
			t.Errorf("%.0fx%.0f: the people run out of their card: %+v, card %+v", size[0], size[1], four, card)
		}
		for name, gap := range map[string]float32{
			"between 1 and 2": two.X - (one.X + one.W), "between 3 and 4": four.X - (three.X + three.W),
			"between 1 and 3": three.Y - (one.Y + one.H), "between 2 and 4": four.Y - (two.Y + two.H),
		} {
			if gap < 7.5 || gap > 8.5 {
				t.Errorf("%.0fx%.0f: the gap %s is %.1f, want 8 (%+v %+v %+v)", size[0], size[1], name, gap, one, two, three)
			}
		}
	}
}

// Fewer than four people sit in the middle of the room the cards have.
// One to three people fill the ranking's half of the card: a profile, or a row
// each with their share, none cut off.
func TestOverviewFewContributorsFillTheCard(t *testing.T) {
	for _, size := range [][2]float32{{1040, 700}, {1280, 560}, {1280, 800}, {1600, 2400}, {2560, 1300}} {
		for people := 1; people <= cockpitFewContributors; people++ {
			h := overviewWithPeople(t, people, size[0], size[1])
			card, ok := h.tester.Find("Contributors")
			if !ok {
				t.Fatal("no Contributors card")
			}
			var last ui.Rect
			for rank := 1; rank <= people; rank++ {
				row := personCard(t, h, rank, people)
				least := float32(50)
				if people == 1 {
					least = 115
				}
				if row.H < least-1 || row.Y+row.H > card.Y+card.H+1 || (rank > 1 && row.Y < last.Y+last.H) {
					t.Errorf("%.0fx%.0f, %d people: person %d is squeezed or cut off: %+v after %+v, card %+v",
						size[0], size[1], people, rank, row, last, card)
				}
				last = row
			}
		}
	}
	h := overviewWithPeople(t, 1, 1280, 800)
	for _, text := range []string{"Only contributor in this period", "100% of the period's commits", "1 / 30", "Active days", "Last commit", "Commits per active day", "contributor was active"} {
		if !h.tester.HasText(text) {
			t.Errorf("%q is missing: %q", text, h.texts())
		}
	}
	h = overviewWithPeople(t, 2, 1280, 800)
	for _, text := range []string{"Most active · 2 people", "66.67%", "33.33%"} {
		if !h.tester.HasText(text) {
			t.Errorf("%q is missing: %q", text, h.texts())
		}
	}
}

func TestSharePercent(t *testing.T) {
	for _, c := range []struct {
		part, whole int
		want        string
	}{{1, 3, "33.33%"}, {1, 400, "0.25%"}, {1, 1000000, "<0.01%"}, {5, 5, "100%"}, {0, 7, "0.00%"}} {
		if got := sharePercent(c.part, c.whole); got != c.want {
			t.Errorf("sharePercent(%d, %d) = %q, want %q", c.part, c.whole, got, c.want)
		}
	}
}

func TestContributorBucketsMatchCountingEachCommit(t *testing.T) {
	var times []int64
	for at := int64(-50); at < 1300; at += 1 + (at*at)%17 {
		times = append(times, at, at)
	}
	slices.Sort(times)
	want, got := make([]int, 7), make([]int, 7)
	for _, at := range times {
		want[min(max(int((at-10)/100), 0), 6)]++
	}
	addToBuckets(got, times, 10, 100)
	if !slices.Equal(got, want) {
		t.Fatalf("buckets = %v, want %v", got, want)
	}
}

func TestAllTimeBarsStartWhereTheReadCommitsDo(t *testing.T) {
	now := time.Date(2026, 12, 14, 12, 0, 0, 0, time.UTC)
	year := func(y int) int64 { return time.Date(y, 6, 1, 0, 0, 0, 0, time.UTC).Unix() }
	// One commit dated long before the rest, which were made in two years.
	times := []int64{year(1996)}
	for i := range repository.ContributorCommitLimit - 1 {
		times = append(times, year(2024)+int64(i)*300)
	}
	summary := repository.ContributorSummary{
		Contributors: []repository.Contributor{{Name: "A", CommitTimes: times}},
		TotalCommits: len(times), FirstCommit: times[0], Truncated: true,
	}
	stats := computeContributorRange(summary, contributorRangeAll, now)
	if !stats.Truncated || time.Unix(stats.BucketStart, 0).Year() != 2024 {
		t.Fatalf("truncated %v, bars start %v", stats.Truncated, time.Unix(stats.BucketStart, 0))
	}
	summary.Truncated = false
	// A whole history starts at its first commits, but not at one stray commit
	// dated long before the rest (Linux has one at the Unix epoch): that one
	// still counts, in the first bar.
	stats = computeContributorRange(summary, contributorRangeAll, now)
	if stats.Truncated || time.Unix(stats.BucketStart, 0).Year() != 2024 {
		t.Fatalf("a stray old commit stretches the bars from %v", time.Unix(stats.BucketStart, 0))
	}
	if total := sumInts(stats.Buckets); total != len(times) {
		t.Fatalf("the bars hold %d commits of %d", total, len(times))
	}
	// A real early period, a ten-thousandth of the commits or more, is kept.
	early := []int64{}
	for i := range 30 {
		early = append(early, year(1996)+int64(i)*86400)
	}
	summary.Contributors[0].CommitTimes = append(early, times[1:]...)
	summary.FirstCommit = early[0]
	if stats := computeContributorRange(summary, contributorRangeAll, now); stats.BucketStart > year(1996)+45*86400 {
		t.Fatalf("a whole history is cut: %v", time.Unix(stats.BucketStart, 0))
	}
}

func sumInts(values []int) (total int) {
	for _, v := range values {
		total += v
	}
	return total
}

func TestContributorActiveDays(t *testing.T) {
	zone := time.UTC
	at := func(day, hour int) int64 { return time.Date(2026, 12, day, hour, 0, 0, 0, zone).Unix() }
	days, last := activeDays([]int64{at(1, 9), at(2, 9), at(2, 23), at(4, 1), at(9, 1)}, at(2, 0), at(8, 0), zone)
	if days != 2 || last != at(4, 1) {
		t.Fatalf("activeDays = %d days, newest %v", days, time.Unix(last, 0).In(zone))
	}
}

// The list view names the twenty most active people and scrolls them inside
// the card, without making it taller.
func TestOverviewContributorsSwitchToAList(t *testing.T) {
	h := overviewWithPeople(t, 25, 1600, 1300)
	h.app.pathUserData = t.TempDir()
	chart, _ := h.tester.AccessNamed("Commits over the period")
	if err := h.tester.Click("Show contributors as a list"); err != nil {
		t.Fatal(err)
	}
	h.refresh()
	if !h.tester.HasText("Top 20 of 25 active") {
		t.Fatalf("the list has no heading: %q", h.texts())
	}
	one, two := personCard(t, h, 1, 25), personCard(t, h, 2, 25)
	if two.Y < one.Y+one.H || one.W < 500 {
		t.Errorf("the people are not rows: %+v %+v", one, two)
	}
	personCard(t, h, 20, 25)
	if !loadAppSettings(h.app.pathUserData).ContributorsList {
		t.Error("the list view was not remembered")
	}
	if _, ok := h.tester.AccessNamed("Person 21 — " + contributorCountLabel(5)); ok {
		t.Error("the list names more than twenty people")
	}
	if after, _ := h.tester.AccessNamed("Commits over the period"); after.Bounds.H != chart.Bounds.H {
		t.Errorf("the list changed the card's height: chart %.0f, was %.0f", after.Bounds.H, chart.Bounds.H)
	}
	if err := h.tester.Click("Show contributors as cards"); err != nil {
		t.Fatal(err)
	}
	h.refresh()
	personCard(t, h, 4, 25)
	if loadAppSettings(h.app.pathUserData).ContributorsList {
		t.Error("going back to cards was not remembered")
	}
}

// The first read of a repository has the checked-out branch but not yet the
// list of branches: the cards follow it rather than count every branch.
func TestOverviewFollowsTheCheckoutBeforeTheBranchListArrives(t *testing.T) {
	a := newApp(nil)
	a.snapshot.HeadBranch = &repository.Branch{Name: "main", Head: true}
	a.syncCockpitBranch()
	if a.cockpit.contributors.branch != "main" || a.cockpit.contributors.branchInput == "" {
		t.Errorf("Contributors counts %q (%q)", a.cockpit.contributors.branch, a.cockpit.contributors.branchInput)
	}
	if got := a.syncHeatBranch(); got != "main" || a.cockpit.insights.heatSelLabel == "" {
		t.Errorf("Commit activity counts %q (%q)", got, a.cockpit.insights.heatSelLabel)
	}
}

// The Overview reads its data only once it is opened, and its refresh button
// reads everything again.
func TestOverviewLoadsOnlyWhenOpenedAndRefreshes(t *testing.T) {
	h, _ := menuTestAppWithCalls(t)
	now := time.Now().Unix()
	h.app.session = insightsSession{
		summarySession: summarySession{fakeSession: h.app.session.(fakeSession), summary: repository.ContributorSummary{
			Contributors: []repository.Contributor{{Name: "Alice", Email: "a@x", Commits: 1, CommitTimes: []int64{now}}},
			TotalCommits: 1, FirstCommit: now, LastCommit: now,
		}},
	}
	h.app.setWorkspaceTab(sectionHistory)
	h.tester.Resize(1280, 1800)
	h.refresh()
	h.refresh()
	if h.app.cockpit.contributors.loading || h.app.cockpit.contributors.loaded || h.app.cockpit.insights.healthLoading {
		t.Fatal("the Overview read its data before it was opened")
	}
	h.app.setWorkspaceTab(sectionOverview)
	h.refresh()
	h.waitFor(t, "the first read", func() bool { return h.app.cockpit.contributors.loaded })
	h.app.cockpit.contributors.loadedAt = time.Time{}
	before := h.app.cockpit.contributors.token
	h.app.beginRefresh()
	if h.app.cockpit.contributors.token == before || h.app.cockpit.contributors.cache != nil && h.app.cockpit.contributors.loaded {
		t.Fatal("refreshing did not drop the cached read")
	}
	h.waitFor(t, "the second read", func() bool { return h.app.cockpit.contributors.loaded })
}

// The start page is a choice among the visible pages; an older Overview
// preference still applies when none is chosen.
func TestRepositoryStartSectionFollowsTheChosenPage(t *testing.T) {
	a := newApp(nil)
	a.state = stateReady
	a.session = fakeSession{}
	a.settingsLoaded = true
	a.settings = defaultSettings()
	if got := a.repositoryStartSection(); got != sectionOverview {
		t.Fatalf("fresh settings start on %d, want Overview", got)
	}
	a.settings.StartSection = "history"
	if got := a.repositoryStartSection(); got != sectionHistory {
		t.Fatalf("chosen History, start on %d", got)
	}
	a.settings.VisibleSections = slices.DeleteFunc(slices.Clone(a.settings.VisibleSections), func(id string) bool { return id == "history" || id == "graph" })
	if got := a.repositoryStartSection(); got != sectionOverview {
		t.Fatalf("a hidden start page should fall back to Overview, got %d", got)
	}
	a.settings.StartSection, a.settings.OpenRepositoriesOnOverview = "", false
	if got := a.repositoryStartSection(); got != sectionCode {
		t.Fatalf("no Overview preference should start on the Editor, got %d", got)
	}
	if normalized := normalizeSettings(appSettings{StartSection: "nonsense"}); normalized.StartSection != "" {
		t.Fatalf("an unknown start page was kept: %q", normalized.StartSection)
	}
}

// A checkout in a terminal, or any other change of the checked-out branch,
// makes the Overview follow it: the branch it shows and the data it reads.
func TestOverviewFollowsTheCheckedOutBranch(t *testing.T) {
	h, _ := menuTestAppWithCalls(t)
	now := time.Now().Unix()
	var reads []string
	mu := &sync.Mutex{}
	h.app.session = summarySession{
		fakeSession: h.app.session.(fakeSession), reads: &reads, mu: mu,
		summary: repository.ContributorSummary{
			Contributors: []repository.Contributor{{Name: "Alice", Email: "a@x", Commits: 1, CommitTimes: []int64{now}}},
			TotalCommits: 1,
		},
		byBranch: map[string]repository.ContributorSummary{
			"feature": {
				Contributors: []repository.Contributor{{Name: "Zoe", Email: "z@x", Commits: 1, CommitTimes: []int64{now}}},
				TotalCommits: 1,
			},
		},
	}
	checkout := func(name string) {
		h.app.snapshot.Branch = name
		h.app.snapshot.Branches = []repository.Branch{{Name: "main", Head: name == "main"}, {Name: "feature", Head: name == "feature"}, {Name: "other", Head: name == "other"}}
	}
	checkout("main")
	h.app.setWorkspaceTab(sectionOverview)
	h.tester.Resize(1280, 1800)
	h.refresh()
	h.waitFor(t, "main", func() bool { return h.app.cockpit.contributors.loaded })
	if h.app.cockpit.contributors.branch != "main" {
		t.Fatalf("started on %q", h.app.cockpit.contributors.branch)
	}

	old := h.app.snapshot
	checkout("feature")
	h.app.cockpitRepositoryMoved(old)
	h.waitFor(t, "feature", func() bool {
		c := h.app.cockpit.contributors
		return c.loaded && c.branch == "feature"
	})
	if got := h.app.cockpit.contributors.stats.Top; len(got) != 1 || got[0].Contributor.Name != "Zoe" {
		t.Fatalf("the Overview did not read the new branch: %+v", got)
	}

	// A branch the user chose is not replaced by a checkout.
	h.app.selectContributorBranch("main", "main")
	h.waitFor(t, "chosen main", func() bool { return h.app.cockpit.contributors.loaded })
	old = h.app.snapshot
	checkout("other")
	h.app.cockpitRepositoryMoved(old)
	h.refresh()
	if h.app.cockpit.contributors.branch != "main" {
		t.Fatalf("a chosen branch was replaced by %q", h.app.cockpit.contributors.branch)
	}
}

func TestOverviewCollaborationCentersInTallCard(t *testing.T) {
	h, _ := menuTestAppWithCalls(t)
	a := h.app
	a.cockpit.insights.healthLoaded = true
	for index := range a.snapshot.Branches {
		a.snapshot.Branches[index].Ahead, a.snapshot.Branches[index].Behind = "0", "0"
	}
	tester := ui.NewTester(a.cockpitView, 3840, 2160)
	t.Cleanup(tester.Close)
	tester.SetPreferences(ui.Preferences{ReduceMotion: true})
	redraw()
	tester.Frame()
	redraw()
	tester.Frame()
	redraw()
	tester.Frame()
	card, ok := tester.AccessNamed("Collaboration")
	if !ok {
		t.Fatal("missing Collaboration card")
	}
	chip, ok := tester.AccessNamed("Branch for Collaboration")
	if !ok {
		t.Fatal("missing the Collaboration branch picker")
	}
	if chip.Bounds.Y > card.Bounds.Y+40 || chip.Bounds.X > card.Bounds.X+card.Bounds.W/2 {
		t.Errorf("branch picker is not in the card's top left: card=%+v picker=%+v", card.Bounds, chip.Bounds)
	}
	ahead, ok := tester.AccessNamed("0 ahead")
	if !ok {
		t.Fatal("divergence badges are not shown")
	}
	behind, _ := tester.AccessNamed("0 behind")
	left, right := ahead.Bounds.X, behind.Bounds.X+behind.Bounds.W
	if d := (card.Bounds.X + card.Bounds.W/2) - (left+right)/2; d < -2 || d > 2 {
		t.Errorf("ahead/behind are not horizontally centered: card=%+v ahead=%+v behind=%+v", card.Bounds, ahead.Bounds, behind.Bounds)
	}
	mid := ahead.Bounds.Y + ahead.Bounds.H/2
	if want := card.Bounds.Y + card.Bounds.H/2; mid < want-card.Bounds.H/4 || mid > want+card.Bounds.H/4 {
		t.Errorf("ahead/behind are not vertically centered: card=%+v ahead=%+v", card.Bounds, ahead.Bounds)
	}
}

func TestOverviewCardsKeepTheirOwnBranch(t *testing.T) {
	h, _ := menuTestAppWithCalls(t)
	a := h.app
	a.cockpit.contributors.branch = "main"
	a.selectHeatBranch("feature", "feature")
	if a.cockpit.contributors.branch != "main" || a.cockpit.insights.heatSel != "feature" {
		t.Fatalf("Commit activity moved another card: contributors=%q heat=%q", a.cockpit.contributors.branch, a.cockpit.insights.heatSel)
	}
	a.selectContributorBranch("dev", "dev")
	if a.cockpit.insights.heatSel != "feature" || a.cockpit.collab.chosen {
		t.Fatalf("Contributors moved another card: heat=%q", a.cockpit.insights.heatSel)
	}
}

// A partly staged file is both staged and modified, yet it is one changed
// file: the Overview total counts it once, as the header and git status do.
func TestCockpitTotalCountsAPartlyStagedFileOnce(t *testing.T) {
	summary := buildCockpitSummary(cockpitInput{Snapshot: repository.Snapshot{Files: []repository.File{
		{Path: "both", Staged: true, Unstaged: true, Tracked: true},
		{Path: "new", Unstaged: true},
	}}})
	if summary.WorkingTree.Total != 2 {
		t.Fatalf("total = %d, want 2 (%+v)", summary.WorkingTree.Total, summary.WorkingTree)
	}
}

// The Commit activity card draws one calendar year: the current one by default,
// with the days after today left out, and an earlier year in full.
func TestYearHeatmapCoversTheCalendarYear(t *testing.T) {
	loc := time.UTC
	now := time.Date(2026, time.March, 4, 12, 0, 0, 0, loc)
	at := func(y int, m time.Month, d int) int64 { return time.Date(y, m, d, 9, 0, 0, 0, loc).Unix() }
	summary := repository.ContributorSummary{Contributors: []repository.Contributor{{
		CommitTimes: []int64{at(2025, time.June, 1), at(2025, time.December, 31), at(2026, time.January, 1), at(2026, time.March, 4)},
	}}}
	current := buildYearHeatmap(summary, 2026, now)
	if current.Total != 2 || current.ActiveDays != 2 {
		t.Fatalf("2026 should hold its two commits: %+v", current)
	}
	for _, day := range current.Weeks[len(current.Weeks)-1] {
		if day.InRange && day.Date.After(now) {
			t.Fatalf("a day after today is drawn: %v", day.Date)
		}
	}
	past := buildYearHeatmap(summary, 2025, now)
	if past.Total != 2 {
		t.Fatalf("2025 should hold its two commits: %+v", past)
	}
	end := time.Date(2025, 12, 31, 0, 0, 0, 0, loc)
	if got := past.Weeks[len(past.Weeks)-1][weekdayIndex(end)]; !got.InRange || got.Count != 1 {
		t.Fatalf("31 December is missing from 2025: %+v", got)
	}
}

// Calendar weeks do not all have 168 hours when daylight saving time starts.
// The current Monday must still have a column in the year heat map.
func TestYearHeatmapIncludesMondayAfterDSTStarts(t *testing.T) {
	loc, err := time.LoadLocation("America/Denver")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, time.June, 15, 12, 0, 0, 0, loc) // a Monday in MDT
	committed := time.Date(2026, time.June, 15, 9, 0, 0, 0, loc)
	summary := repository.ContributorSummary{Contributors: []repository.Contributor{{
		CommitTimes: []int64{committed.Unix()},
	}}}
	heat := buildYearHeatmap(summary, 2026, now)
	if heat.Total != 1 || heat.ActiveDays != 1 {
		t.Fatalf("today's commit is missing after a shorter DST week: total=%d active=%d weeks=%d", heat.Total, heat.ActiveDays, len(heat.Weeks))
	}
	lastMonday := heat.Weeks[len(heat.Weeks)-1][0].Date
	if !lastMonday.Equal(dayStart(now)) {
		t.Fatalf("the last week starts %v, want today %v", lastMonday, dayStart(now))
	}
}

// A click on the status bar gives the focus to the nearest card as a place
// for Tab to start from; the card under the bar must not scroll into view.
func TestClickingTheStatusBarKeepsTheOverviewInPlace(t *testing.T) {
	h, _ := menuTestAppWithCalls(t)
	a := h.app
	a.snapshot.Files = nil
	a.cockpit.insights.healthLoaded = true
	frames := func() {
		h.settle(t)
		for range 3 {
			redraw()
			h.tester.Frame()
		}
	}
	h.tester.SetPreferences(ui.Preferences{ReduceMotion: true})
	h.tester.Resize(760, 420)
	a.setWorkspaceTab(sectionOverview)
	frames()
	a.cockpit.scroll.ScrollTo(0, 0)
	frames()
	if a.cockpit.scroll.MaxY() <= 0 {
		t.Fatal("the Overview does not scroll at this size")
	}
	for _, x := range []float32{250, 400} {
		h.tester.ClickAt(ui.Point{X: x, Y: 406})
		frames()
		a.settleClick()
		frames()
		if y := a.cockpit.scroll.Y(); y != 0 {
			t.Fatalf("clicking the status bar at x=%g scrolled the Overview to %g", x, y)
		}
	}
}

// Another period can be chosen while all of a long history is still read.
func TestChoosingAPeriodEndsTheReadInFlight(t *testing.T) {
	h, _ := menuTestAppWithCalls(t)
	session := &stuckHistorySession{fakeSession: h.app.session.(fakeSession), ended: make(chan struct{})}
	h.app.session = session
	state := &h.app.cockpit.contributors
	state.period = contributorRangeAll
	h.app.loadCockpitContributors()
	state.period = contributorRangeWeek
	h.app.loadCockpitContributors()
	select {
	case <-session.ended:
	case <-time.After(5 * time.Second):
		t.Fatal("the read of all history was not cancelled")
	}
	h.waitFor(t, "the week", func() bool { return state.loaded && !state.loading })
}

type stuckHistorySession struct {
	fakeSession
	ended chan struct{}
}

func (s *stuckHistorySession) ContributorSummary(context.Context, string) (repository.ContributorSummary, error) {
	return repository.ContributorSummary{}, nil
}

func (s *stuckHistorySession) ContributorHistory(ctx context.Context, _ string, _ func(repository.ContributorSummary)) (repository.ContributorSummary, error) {
	<-ctx.Done()
	close(s.ended)
	return repository.ContributorSummary{}, ctx.Err()
}

type slowRootSession struct {
	summarySession
	release chan struct{}
}

func (s slowRootSession) FirstCommitTime(ctx context.Context, branch string) (int64, error) {
	select {
	case <-ctx.Done():
		return 0, ctx.Err()
	case <-s.release:
		return time.Date(2005, 4, 1, 0, 0, 0, 0, time.UTC).Unix(), nil
	}
}

func TestOverviewHeatmapDoesNotWaitForRoots(t *testing.T) {
	h := menuTestApp(t)
	release := make(chan struct{})
	unblock := sync.OnceFunc(func() { close(release) })
	defer unblock()
	var reads []string
	var mu sync.Mutex
	h.app.session = slowRootSession{
		summarySession: summarySession{
			fakeSession: h.app.session.(fakeSession), reads: &reads, mu: &mu,
			summary: repository.ContributorSummary{
				Contributors: []repository.Contributor{{CommitTimes: []int64{time.Now().Unix()}}},
			},
		},
		release: release,
	}
	h.app.loadCockpitHeatmap()
	h.app.loadCockpitHeatmap()
	state := &h.app.cockpit.insights
	h.waitFor(t, "activity grid", func() bool { return state.heatLoaded })
	if state.heatFirstKnown || state.heatTotal != 1 {
		t.Fatal("grid should show today's commit before the year range arrives")
	}
	unblock()
	h.waitFor(t, "year range", func() bool { return state.heatFirstKnown })
	mu.Lock()
	defer mu.Unlock()
	if state.heatFirstYear != 2005 || len(reads) != 1 {
		t.Fatalf("first year %d, reads %q", state.heatFirstYear, reads)
	}
}
