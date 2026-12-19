package app

import (
	"testing"
	"time"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

// Reflog can contain several identical reset entries recorded in the same
// second. They must still be separate list rows: sharing a key also shares
// hover and pressed state, which lights every duplicate at once.
func TestDuplicateReflogEntriesHaveDistinctRowIdentity(t *testing.T) {
	a := newApp(nil)
	entry := repository.Commit{
		Hash:          "c330bf9f",
		ShortHash:     "c330bf9f",
		Subject:       "reset: moving to HEAD",
		UnixTimestamp: 1_700_000_000,
	}
	a.snapshot.Reflog = []repository.Commit{entry, entry}

	first := a.reflogList.Key(0)
	second := a.reflogList.Key(1)
	if first == second {
		t.Fatalf("duplicate reflog rows share identity %v, so their hover state is shared", first)
	}
}

func TestReflogRowIdentitySurvivesEarlierInsert(t *testing.T) {
	a := newApp(nil)
	entry := repository.Commit{Hash: "c330bf9f", ShortHash: "c330bf9f", Subject: "reset: moving to HEAD", UnixTimestamp: 1_700_000_000}
	a.snapshot.Reflog = []repository.Commit{entry, entry}
	first, second := a.reflogList.Key(0), a.reflogList.Key(1)

	a.snapshot.Reflog = append([]repository.Commit{{Hash: "feedface", Subject: "different operation", UnixTimestamp: 1_800_000_000}}, a.snapshot.Reflog...)
	if first != a.reflogList.Key(1) || second != a.reflogList.Key(2) {
		t.Fatalf("reflog identities moved when a different entry was prepended: first=%v/%v second=%v/%v",
			first, a.reflogList.Key(1), second, a.reflogList.Key(2))
	}
}

func reflogHarness(t *testing.T) (*harness, *callRecorder) {
	t.Helper()
	h, calls := menuTestAppWithCalls(t)
	h.app.snapshot.Reflog = []repository.Commit{
		{Hash: "feedface", ShortHash: "feedfac", Subject: "reset: moving to HEAD", UnixTimestamp: time.Now().Add(-time.Hour).Unix()},
		{Hash: "cafebabe", ShortHash: "cafebab", Subject: "checkout: moving to main", UnixTimestamp: time.Now().Add(-2 * time.Hour).Unix()},
	}
	h.app.selectedReflog = 0
	h.app.workspaceTab = sectionReflog
	h.refresh()
	return h, calls
}
