package app

import (
	"testing"
	"time"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

func TestCommitsInDaysKeepsOnlyTheAuthorDays(t *testing.T) {
	t.Parallel()
	loc := time.FixedZone("x", 8*3600)
	day := time.Date(2026, 12, 5, 0, 0, 0, 0, loc)
	at := func(h int, d int) int64 { return time.Date(2026, 12, d, h, 0, 0, 0, loc).Unix() }
	got := commitsInDays([]repository.Commit{
		{Hash: "late", UnixTimestamp: at(23, 5)},
		{Hash: "next", UnixTimestamp: at(0, 6)},
		{Hash: "early", UnixTimestamp: at(0, 5)},
		{Hash: "before", UnixTimestamp: at(23, 4)},
	}, day, 1)
	if len(got) != 2 || got[0].Hash != "late" || got[1].Hash != "early" {
		t.Fatalf("got %+v", got)
	}
}

func TestCommitsInDaysTakesAWeek(t *testing.T) {
	t.Parallel()
	loc := time.FixedZone("x", 0)
	first := time.Date(2026, 11, 30, 0, 0, 0, 0, loc)
	at := func(d int) int64 { return time.Date(2026, 11, d, 12, 0, 0, 0, loc).Unix() }
	got := commitsInDays([]repository.Commit{
		{Hash: "after", UnixTimestamp: time.Date(2026, 12, 7, 0, 0, 0, 0, loc).Unix()},
		{Hash: "last", UnixTimestamp: time.Date(2026, 12, 6, 23, 0, 0, 0, loc).Unix()},
		{Hash: "first", UnixTimestamp: at(30)},
		{Hash: "before", UnixTimestamp: at(29)},
	}, first, 7)
	if len(got) != 2 || got[0].Hash != "last" || got[1].Hash != "first" {
		t.Fatalf("got %+v", got)
	}
}
