package app

import (
	"errors"
	"strings"
	"testing"
)

func TestAFailedFetchLeavesAWarningUntilOneWorks(t *testing.T) {
	h := menuTestApp(t)
	a := h.app
	if a.fetchFailure() != "" {
		t.Fatal("a repository that was never fetched shows a failure")
	}
	run := &fetchRun{remote: "origin"}
	a.recordFetchFailure(run, errors.New("fatal: Authentication failed for 'https://example.com/x.git'"))
	if got := a.fetchFailure(); !strings.Contains(got, "Authentication failed") {
		t.Fatalf("fetchFailure() = %q, want the error", got)
	}
	// Dismissing the line under the branches does not hide the warning.
	a.fetchNoticeClosed = true
	if a.fetchFailure() == "" {
		t.Fatal("dismissing the notice cleared the warning")
	}
	// Pressing Fetch again: while it runs the button is its normal self.
	a.fetching = run
	if a.fetchFailure() != "" {
		t.Fatal("the warning stays while a fetch is running")
	}
	a.fetching = nil
	// A fetch the user stopped is no failure.
	a.stoppedByFailure = false
	if a.fetchFailure() != "" {
		t.Fatal("a cancelled fetch shows a failure")
	}
	// A fetch that works clears it.
	a.recordFetchFailure(run, errors.New("boom"))
	a.autoFetchStopped = false
	if a.fetchFailure() != "" {
		t.Fatal("a successful fetch leaves the warning")
	}
}

func TestReportFetchFailureIgnoresCancellation(t *testing.T) {
	h := menuTestApp(t)
	a := h.app
	run := &fetchRun{}
	if err := a.reportFetchFailure(run, errFetchCancelled); !errors.Is(err, errFetchCancelled) || a.autoFetchStopped {
		t.Fatalf("cancelled fetch recorded as a failure: %v %v", err, a.autoFetchStopped)
	}
	boom := errors.New("boom")
	if err := a.reportFetchFailure(run, boom); err != boom {
		t.Fatalf("the error was changed: %v", err)
	}
	h.waitFor(t, "the failure to be recorded", func() bool { return a.fetchFailure() == "boom" })
}

func TestFetchErrorSummaryKeepsTheFirstLines(t *testing.T) {
	long := "a\nb\nc\nd\ne\nf"
	if got := fetchErrorSummary(long); got != "a\nb\nc\nd\n…" {
		t.Fatalf("summary = %q", got)
	}
	if got := fetchErrorSummary(strings.Repeat("x", 900)); len([]rune(got)) != 401 {
		t.Fatalf("summary has %d runes", len([]rune(got)))
	}
}
