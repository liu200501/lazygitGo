package app

import (
	"strings"
	"testing"
	"time"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

func TestParseCommitDuration(t *testing.T) {
	t.Parallel()
	good := map[string]time.Duration{
		"+2h": 2 * time.Hour, "-1d 3h": -27 * time.Hour, "90m": 90 * time.Minute, "1w": 7 * 24 * time.Hour,
		"1d2h30m": 26*time.Hour + 30*time.Minute, " +  45s ": 45 * time.Second, "-2 h": -2 * time.Hour,
	}
	for text, want := range good {
		if got, err := parseCommitDuration(text); err != nil || got != want {
			t.Errorf("parseCommitDuration(%q) = %v, %v; want %v", text, got, err, want)
		}
	}
	for _, text := range []string{"", "+", "h", "2", "2x", "two hours", "1d -2h", "99999999999999999999h", "1000000w"} {
		if got, err := parseCommitDuration(text); err == nil {
			t.Errorf("parseCommitDuration(%q) = %v; want an error", text, got)
		}
	}
}

func TestParseCommitDateTime(t *testing.T) {
	t.Parallel()
	for _, text := range []string{"2026-12-16 18:30", "2026-12-16 18:30:15", "2026-12-16T18:30", "2026-12-16"} {
		if _, err := parseCommitDateTime(text); err != nil {
			t.Errorf("parseCommitDateTime(%q): %v", text, err)
		}
	}
	for _, text := range []string{"", "tomorrow", "2026-13-40 10:00", "16/12/2026", "2026-12-16 25:00"} {
		if _, err := parseCommitDateTime(text); err == nil {
			t.Errorf("parseCommitDateTime(%q) succeeded", text)
		}
	}
}

// Changing dates is reviewed before it runs: the question lists what is
// disturbed, and nothing is rewritten until it is accepted.
func TestChangingCommitDatesIsReviewedBeforeItRuns(t *testing.T) {
	h, calls := menuTestAppWithCalls(t)
	h.openSection(t, sectionHistory)
	h.settle(t)
	commit := h.app.snapshot.Commits[0]

	h.app.openCommitDateForm([]repository.Commit{commit})
	if !h.app.commitDate.open {
		t.Fatal("the form did not open")
	}
	h.app.commitDate.modeChoice = 0
	h.app.commitDate.shift = "soon"
	if h.app.commitDateReady() {
		t.Fatal("a shift that cannot be read was accepted")
	}
	if _, problem := h.app.commitDateChange(); problem == "" {
		t.Fatal("no problem was named for an unreadable shift")
	}
	h.app.commitDate.shift = "+2h"
	if !h.app.commitDateReady() {
		t.Fatal("a readable shift was refused")
	}

	h.app.reviewCommitDates()
	h.waitFor(t, "the review of the dates", func() bool { return h.app.confirm != nil && !h.app.confirm.disabled })
	if recorded := calls.all(); strings.Contains(strings.Join(recorded, "\n"), "set-dates") {
		t.Fatal("dates were changed before the question was accepted")
	}
	notice := h.app.confirm.notice()
	if !notice.warn || !strings.Contains(strings.Join(notice.items, "\n"), "origin/main") {
		t.Fatalf("the question did not warn about the published branch: %+v", notice)
	}
	h.app.confirm.run()
	h.waitFor(t, "the dates to be changed", func() bool {
		return strings.Contains(strings.Join(calls.all(), "\n"), "set-dates:shift:both:2h0m0s:"+commit.Hash)
	})
}

func TestChangingCommitDatesCancelledChangesNothing(t *testing.T) {
	h, calls := menuTestAppWithCalls(t)
	h.openSection(t, sectionHistory)
	h.settle(t)
	h.app.openCommitDateForm([]repository.Commit{h.app.snapshot.Commits[0]})
	h.app.commitDate.modeChoice, h.app.commitDate.shift = 0, "-3d"
	h.app.reviewCommitDates()
	h.waitFor(t, "the review of the dates", func() bool { return h.app.confirm != nil && !h.app.confirm.disabled })
	h.app.cancelConfirm()
	h.settle(t)
	if strings.Contains(strings.Join(calls.all(), "\n"), "set-dates") {
		t.Fatal("cancelling the question still changed the dates")
	}
	if !h.app.commitDate.open {
		t.Fatal("cancelling the question closed the form")
	}
}
