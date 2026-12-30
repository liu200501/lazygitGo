package app

import (
	"fmt"
	"slices"
	"testing"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

func TestReflogSearchReadsWhatTheRowShows(t *testing.T) {
	original := currentLanguage
	t.Cleanup(func() { currentLanguage = original })
	currentLanguage = "zh-Hans"
	a := newApp(fakeOpener{})
	a.snapshot.Reflog = []repository.Commit{
		{Hash: "aaaaaaaa", Subject: "checkout: moving from main to topic"},
		{Hash: "bbbbbbbb", Subject: "commit: tidy", AuthorName: "Ada"},
	}
	for query, want := range map[string][]int{
		"checkout topic": {0},
		"topic checkout": {0},
		"main → topic":   {0},
		"checkout tidy":  {},
		reflogOperationLabel("commit: tidy", "commit"): {1},
		"ada tidy": {1},
	} {
		a.reflogFilter = query
		if got := a.visibleReflog(); !slices.Equal(got, want) {
			t.Errorf("search %q = %v, want %v", query, got, want)
		}
	}
	entry := a.snapshot.Reflog[0]
	if !(reflogFilter{Text: "main → topic"}).matches(entry) || (reflogFilter{Text: "main tidy"}).matches(entry) {
		t.Error("the dialog's text field reads entries differently from the search")
	}
}

// longReflogHarness shows the first page of a reflog of three pages.
func longReflogHarness(t *testing.T) (*harness, *pagedReflogSession) {
	h, _ := reflogHarness(t)
	session := &pagedReflogSession{total: 2*repository.SnapshotCommitLimit + 7}
	entries, err := session.Reflog(t.Context(), repository.SnapshotCommitLimit, 0)
	if err != nil {
		t.Fatal(err)
	}
	session.fakeSession.snapshot = h.app.snapshot
	h.app.session = session
	h.app.snapshot.Reflog = entries
	h.app.snapshotSeq++
	h.app.resetReflogPaging(h.app.snapshot)
	h.refresh()
	if len(h.app.snapshot.Reflog) != repository.SnapshotCommitLimit {
		t.Fatalf("%d entries before any search", len(h.app.snapshot.Reflog))
	}
	return h, session
}

func TestReflogSearchReachesEntriesNotLoadedYet(t *testing.T) {
	h, session := longReflogHarness(t)
	oldest := session.total - 1
	h.app.reflogFilter = fmt.Sprintf("entry %d", oldest)
	if !h.app.reflogSearching() {
		t.Fatal("the search would report no match before reading the older entries")
	}
	h.refresh()
	h.waitFor(t, "the oldest entry", func() bool { return slices.Equal(h.app.visibleReflog(), []int{oldest}) })
	if h.app.reflogSearching() {
		t.Error("the search still waits after the last entry")
	}
	h.app.reflogFilter = "nowhere"
	h.refresh()
	if !h.reads(tr("No reflog entries match this search")) {
		t.Error("a finished search does not say that nothing matches")
	}
}

func TestReflogFilterDialogCountsTheWholeReflog(t *testing.T) {
	h, session := longReflogHarness(t)
	h.app.openReflogFilter()
	h.refresh()
	h.waitFor(t, "every entry", func() bool { return len(h.app.snapshot.Reflog) == session.total })
	h.refresh()
	if want := fmt.Sprintf("%s (%d)", tr("Other"), session.total); !h.hasNamed(want) && !h.reads(want) {
		t.Errorf("the dialog does not show %q", want)
	}
}
