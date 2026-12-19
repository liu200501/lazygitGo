package app

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

func TestAuthorStatsFindTheAuthorByEmailBeforeName(t *testing.T) {
	now := time.Unix(1_800_000_000, 0)
	old, recent := now.AddDate(-3, 0, 0).Unix(), now.AddDate(0, -1, 0).Unix()
	summary := repository.ContributorSummary{TotalCommits: 4, Contributors: []repository.Contributor{
		{Name: "Sam", Email: "other@example.invalid", Commits: 3},
		{Name: "Sam", Email: "sam@example.invalid", Commits: 2, FirstCommit: old, LastCommit: recent, CommitTimes: []int64{old, recent}},
	}}
	got, _ := authorStatsFor(summary, repository.Commit{AuthorName: "Sam", AuthorEmail: "SAM@example.invalid"})
	want := authorStats{commits: 2, total: 4, rank: 2, contributors: 2, first: old, last: recent}
	if got != want {
		t.Fatalf("stats = %+v, want %+v", got, want)
	}
	if got, _ := authorStatsFor(summary, repository.Commit{AuthorName: "Nobody"}); got != (authorStats{}) {
		t.Fatalf("an author not in the history got %+v", got)
	}
}

func TestClickingTheAuthorOpensTheirDetails(t *testing.T) {
	h, _ := historyHarness(t)
	h.waitFor(t, "the commit files", func() bool { return len(h.app.commitFiles) > 0 })
	commit := h.app.snapshot.Commits[0]
	label := "Show details for " + authorIdentity(commit)
	if err := h.tester.Click(label); err != nil {
		t.Fatalf("%v: %q", err, h.texts())
	}
	h.settle(t)
	if !h.app.authorCard.open || !h.tester.HasText("Author") {
		t.Fatalf("the author details did not open: %q", h.texts())
	}
	if err := h.tester.Click("Close author details"); err != nil {
		t.Fatal(err)
	}
	h.refresh()
	if h.app.authorCard.open || h.tester.HasText("Copy author email") {
		t.Fatal("the author details did not close")
	}
}

// The card counts the period picked for it, or the days between two dates,
// both included.
func TestAuthorCardCountsAPickedPeriod(t *testing.T) {
	now := time.Date(2026, 8, 20, 12, 0, 0, 0, time.Local)
	at := func(month time.Month, day, hour int) int64 {
		return time.Date(2026, month, day, hour, 0, 0, 0, time.Local).Unix()
	}
	card := authorCardState{times: []int64{at(3, 1, 9), at(8, 1, 0), at(8, 3, 23), at(8, 4, 0), at(8, 19, 9)}, period: contributorRangeWeek}
	if got := card.inPeriod(now); got != 1 {
		t.Fatalf("last week = %d, want 1", got)
	}
	card.choosePeriod(contributorRangeMonth, now)
	if got := card.inPeriod(now); got != 4 {
		t.Fatalf("last month = %d, want 4", got)
	}
	// A custom range starts from the period it replaces.
	card.choosePeriod(authorPeriodCustom, now)
	if got := card.inPeriod(now); got != 4 {
		t.Fatalf("custom from the month = %d, want 4", got)
	}
	card.from = time.Date(2026, 8, 1, 18, 0, 0, 0, time.Local)
	card.to = time.Date(2026, 8, 3, 1, 0, 0, 0, time.Local)
	if got := card.inPeriod(now); got != 2 {
		t.Fatalf("1 to 3 August = %d, want 2", got)
	}
	card.to = card.from.AddDate(0, 0, -5)
	if got := card.inPeriod(now); got != 0 {
		t.Fatalf("a range that ends before it starts = %d, want 0", got)
	}
}

// The period's name opens a dialog of buttons over the card, which stays open
// whatever is pressed there.
func TestAuthorCardPeriodDialog(t *testing.T) {
	h, _ := historyHarness(t)
	h.waitFor(t, "the commit files", func() bool { return len(h.app.commitFiles) > 0 })
	commit := h.app.snapshot.Commits[0]
	now := time.Now()
	author := repository.Commit{AuthorName: commit.AuthorName, AuthorEmail: commit.AuthorEmail}
	h.app.openListedAuthorCard(author, authorStats{commits: 2, total: 2, rank: 1, contributors: 1},
		[]int64{now.AddDate(0, 0, -20).Unix(), now.Unix()}, contributorRangeAll)
	card := &h.app.authorCard
	card.listed = false
	draw := func() {
		redraw()
		h.tester.Frame()
		h.tester.Frame()
		finishFrames(h.tester)
	}
	draw()
	if card.period != contributorRangeWeek {
		t.Fatalf("period = %d, want the last week", card.period)
	}
	press := func(label string) {
		t.Helper()
		if err := h.tester.Click(label); err != nil {
			t.Fatal(err)
		}
		draw()
	}
	press("Contributor period")
	press("Last month")
	if !card.open || card.picking || card.period != contributorRangeMonth || !h.tester.HasText("Last month") {
		t.Fatalf("a preset: open %v, picking %v, period %d", card.open, card.picking, card.period)
	}
	press("Contributor period")
	press("Time range")
	h.tester.Key(0, ui.KeyEscape)
	draw()
	if !card.open || card.picking {
		t.Fatalf("Escape: open %v, picking %v", card.open, card.picking)
	}
	press("Contributor period")
	press("Custom range")
	if !card.open || !card.picking || card.period != authorPeriodCustom {
		t.Fatalf("custom range: open %v, picking %v, period %d", card.open, card.picking, card.period)
	}
	press("From date")
	// Choosing the day before the one the calendar is on, from the keyboard.
	was := card.from
	h.tester.Key(0, ui.KeyLeft)
	h.tester.Key(0, ui.KeyEnter)
	draw()
	if !card.open || !card.picking || card.from.Format(time.DateOnly) != was.AddDate(0, 0, -1).Format(time.DateOnly) {
		t.Fatalf("choosing a day: open %v, picking %v, from %s", card.open, card.picking, card.from.Format(time.DateOnly))
	}
	press("Close time range")
	if !card.open || card.picking || !h.tester.HasText(card.periodLabel()) {
		t.Fatalf("closing the dialog: open %v, picking %v", card.open, card.picking)
	}
}
