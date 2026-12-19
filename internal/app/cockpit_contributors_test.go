package app

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
	"github.com/egoist/mygo/ui"
)

// A commit dated at the Unix epoch, as the Linux history has, does not stretch
// the bars of the whole history over the years before the project began.
func TestContributorRangeSkipsCommitsDatedLongBeforeTheHistory(t *testing.T) {
	const day = int64(86400)
	began := time.Date(2005, 4, 16, 0, 0, 0, 0, time.UTC).Unix()
	times := []int64{1}
	for i := range 20000 {
		times = append(times, began+int64(i)*day/20)
	}
	summary := repository.ContributorSummary{
		FirstCommit: 1, TotalCommits: len(times),
		Contributors: []repository.Contributor{{Name: "A", Email: "a@x", CommitTimes: times, FirstCommit: 1}},
	}
	stats := computeContributorRange(summary, 0, time.Unix(began+2000*day, 0))
	for i, spec := range contributorRanges {
		if spec.days == 0 {
			stats = computeContributorRange(summary, i, time.Unix(began+2000*day, 0))
		}
	}
	if stats.BucketStart < began-31*day {
		t.Fatalf("the bars start at %v, long before the project's first real commit at %v", time.Unix(stats.BucketStart, 0).UTC(), time.Unix(began, 0).UTC())
	}
	total := 0
	for _, n := range stats.Buckets {
		total += n
	}
	if total != len(times) {
		t.Fatalf("the bars hold %d commits of %d", total, len(times))
	}
}

// While the rest of a long history is read, the figures of the part read wait:
// the card says it is reading, and shows no count or "latest commits" chips.
func TestContributorsCardHidesPartialChipsWhileReading(t *testing.T) {
	for _, loading := range []bool{true, false} {
		a := newApp(fakeOpener{})
		state := &a.cockpit.contributors
		state.loaded, state.loading = true, loading
		now := time.Now()
		state.summary = repository.ContributorSummary{
			Truncated: true, TotalCommits: 3, FirstCommit: now.Add(-3 * time.Hour).Unix(),
			Contributors: []repository.Contributor{{Name: "Alice", Email: "a@example.com", Commits: 3,
				CommitTimes: []int64{now.Add(-3 * time.Hour).Unix(), now.Add(-2 * time.Hour).Unix(), now.Add(-time.Hour).Unix()}}},
		}
		state.stats = computeContributorRange(state.summary, contributorRangeAll, now)
		state.period = contributorRangeAll
		a.cockpit.width = 1200
		tester := ui.NewTester(func() { a.cockpitContributorsBody(true) }, 1200, 300)
		tester.Frame()
		shown := tester.Texts()
		texts := strings.Join(shown, "|")
		tester.Close()
		reading := slices.Contains(shown, "reading the rest of the history…")
		partial := slices.Contains(shown, "latest 3 commits read") || slices.Contains(shown, "3 commits")
		if loading && (!reading || partial) {
			t.Errorf("while reading: reading chip %v, partial chips %v: %q", reading, partial, texts)
		}
		if !loading && (reading || !partial) {
			t.Errorf("once read: reading chip %v, partial chips %v: %q", reading, partial, texts)
		}
	}
}

// A branch menu names its branch in the language the window has now, not the
// one it was stored in.
func TestBranchPickerTextFollowsTheLanguage(t *testing.T) {
	before := currentLanguage
	t.Cleanup(func() { currentLanguage = before })
	a := newApp(fakeOpener{})
	a.snapshot.Branches = []repository.Branch{{Name: "master", Head: true}, {Name: "dev"}}
	currentLanguage = "zh-Hans"
	stored := a.branchPickerText("master", "stale")
	if !strings.Contains(stored, "master") || strings.Contains(stored, "current") {
		t.Fatalf("in Chinese: %q", stored)
	}
	currentLanguage = "en"
	if got := a.branchPickerText("master", stored); got != "master (current)" {
		t.Fatalf("after switching to English the menu shows %q", got)
	}
	if got := a.branchPickerText("", "全部分支"); got != "All branches" {
		t.Fatalf("all branches shows %q", got)
	}
	if got := a.branchPickerText("", ""); got != "" {
		t.Fatalf("a menu with no text shows %q", got)
	}
}
