package app

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

func commitProgressTester(t *testing.T, a *app) (*ui.Tester, func(time.Duration)) {
	t.Helper()
	now := time.Unix(1000, 0)
	spinnerClock = func() time.Time { return now }
	t.Cleanup(func() { spinnerClock = time.Now })
	tester := ui.NewTester(a.historyView, 1000, 500)
	t.Cleanup(tester.Close)
	step := func(d time.Duration) {
		now = now.Add(d)
		redraw()
		tester.Advance(d)
		tester.Frame()
	}
	step(0)
	return tester, step
}

// A slow read that is to replace the commits on screen says so over them, once,
// and not at the foot of a list that is scrolled to its top.
func TestSlowReadShowsASpinnerOverTheCommits(t *testing.T) {
	a := newApp(fakeOpener{})
	a.workspaceTab = sectionHistory
	a.snapshot.Branch = "main"
	query := &a.historyFilter
	query.applied, query.defaulted = repository.CommitFilter{Branch: "main"}, true
	for _, hash := range []string{"a", "b", "c", "d"} {
		query.matches = append(query.matches, repository.Commit{Hash: hash, ShortHash: hash, Subject: "Commit " + hash})
	}
	tester, step := commitProgressTester(t, a)
	query.loading = true
	step(0)
	step(spinnerDelay / 2)
	if _, shown := tester.Find(loadingCommits); shown {
		t.Fatal("the spinner did not wait for the read to prove slow")
	}
	step(spinnerDelay)
	spinner, shown := tester.Find(loadingCommits)
	row, listed := tester.Find("Commit a")
	if !shown || !listed {
		t.Fatalf("the spinner or the rows are missing: %q", tester.Texts())
	}
	if spinner.Y < row.Y-20 || spinner.Y > row.Y+60 {
		t.Fatalf("the spinner is not over the top of the list: %+v, first row %+v", spinner, row)
	}
	if _, shown := tester.Find("Loading older matches"); shown {
		t.Fatal("the foot of the list reports older commits that are not being read")
	}
	query.loading = false
	step(spinnerMinShown + time.Millisecond)
	step(time.Second)
	if _, shown := tester.Find(loadingCommits); shown {
		t.Fatal("the spinner outlived the read")
	}

	// Older commits are reported at the foot of the list alone.
	query.loading, query.paging = true, true
	step(0)
	step(spinnerDelay + time.Millisecond)
	if _, shown := tester.Find(loadingCommits); shown {
		t.Fatal("paging covered the top of the list")
	}
	if _, shown := tester.Find("Loading older matches"); !shown {
		t.Fatal("paging is not reported at the foot of the list")
	}
}

// As a repository opens, one read follows another before there are commits. The
// spinner counts from the first.
func TestEmptyCommitListKeepsItsSpinnerBetweenReads(t *testing.T) {
	a := newApp(fakeOpener{})
	a.workspaceTab = sectionHistory
	a.snapshot.Branch = "main"
	a.repositoryDetailsLoading = true
	tester, step := commitProgressTester(t, a)
	step(spinnerDelay / 2)
	a.historyFilter.applied, a.historyFilter.defaulted = repository.CommitFilter{Branch: "main"}, true
	a.historyFilter.loading = true
	step(0)
	a.repositoryDetailsLoading = false
	step(spinnerDelay/2 + time.Millisecond)
	if _, shown := tester.Find(loadingCommits); !shown {
		t.Fatalf("the wait began again with the second read: %q", tester.Texts())
	}
	a.historyFilter.loading = false
	step(0)
	if !tester.HasText("No commits match the filter.") {
		t.Fatalf("the empty list does not say so: %q", tester.Texts())
	}
}
