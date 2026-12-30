package app

import (
	"context"
	"fmt"
	"testing"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

// skippingCommitSession reads a filtered page as Git does, after Skip.
type skippingCommitSession struct{ *pagedCommitSession }

func (s skippingCommitSession) SearchCommits(_ context.Context, filter repository.CommitFilter) ([]repository.Commit, error) {
	return s.RecentCommits(context.Background(), filter.Limit, filter.Skip)
}

// A very long filtered list holds a window of the history, keeps the reader's
// commit as it slides, can read back up, and returns to the newest.
func TestLongCommitListHoldsAWindow(t *testing.T) {
	restore := releaseMemory
	releaseMemory = func() {}
	t.Cleanup(func() { releaseMemory = restore })

	const total = commitWindowRows + 2*commitPageLimit + 500
	row := func(i int) repository.Commit {
		return repository.Commit{Hash: fmt.Sprintf("%040d", i), ShortHash: fmt.Sprintf("%07d", i), Subject: fmt.Sprintf("Commit %d", i)}
	}
	session := &pagedCommitSession{
		fakeSession: fakeSession{snapshot: repository.Snapshot{Root: "/work/project", Branch: "main", Commits: []repository.Commit{row(0)}}},
		total:       total,
	}
	a := newApp(fixedSessionOpener{session: skippingCommitSession{session}})
	h := &harness{app: a, updates: newUpdates()}
	h.tester = ui.NewTester(a.view, 1280, 800)
	t.Cleanup(h.tester.Close)
	a.update = h.updates.update
	a.path = "/work/project"
	openFixture(t, h.tester)
	h.settle(t)
	a.setWorkspaceTab(sectionHistory)
	h.settle(t)
	query := &a.historyFilter
	idle := func() bool { return !query.loading }
	query.limit = commitPageLimit
	query.applied = repository.CommitFilter{Branch: "main"}
	a.runCommitFilter(sectionHistory, "")
	h.waitFor(t, "the first page", func() bool { return idle() && len(query.matches) > 0 })

	check := func(what string) {
		t.Helper()
		if len(query.matches) > commitWindowRows {
			t.Fatalf("%s: %d rows held", what, len(query.matches))
		}
		for i := 0; i < len(query.matches); i += 997 {
			if query.matches[i].Hash != row(query.base+i).Hash {
				t.Fatalf("%s: row %d with base %d is %s", what, i, query.base, query.matches[i].Hash)
			}
		}
	}
	for query.more {
		a.commitList.ScrollTo(len(query.matches)-1, style.End)
		h.refresh()
		if !query.loading {
			a.requestMoreFilteredCommits(sectionHistory)
		}
		first, _ := a.commitList.Visible()
		top := query.matches[first].Hash
		h.waitFor(t, "a further page", idle)
		h.refresh()
		check("reading down")
		if now, _ := a.commitList.Visible(); query.matches[now].Hash != top {
			t.Fatalf("top commit moved from %s to %s reading down", top, query.matches[now].Hash)
		}
	}
	if query.base+len(query.matches) != total || query.base == 0 {
		t.Fatalf("base %d with %d rows of %d", query.base, len(query.matches), total)
	}

	// Loading newer commits keeps the commit at the top where it was.
	a.commitList.ScrollTo(10, style.Start)
	h.refresh()
	first, _ := a.commitList.Visible()
	top := query.matches[first].Hash
	base := query.base
	a.loadNewerCommits(sectionHistory)
	h.waitFor(t, "newer commits", idle)
	h.refresh()
	check("reading up")
	if query.base != base-commitPageLimit {
		t.Fatalf("base %d after %d", query.base, base)
	}
	if now, _ := a.commitList.Visible(); query.matches[now].Hash != top {
		t.Errorf("top commit moved from %s to %s", top, query.matches[now].Hash)
	}

	// A refresh reads the same window again.
	base = query.base
	a.runCommitFilter(sectionHistory, "")
	h.waitFor(t, "the refresh", idle)
	check("refresh")
	if query.base != base {
		t.Fatalf("refresh moved the window from %d to %d", base, query.base)
	}

	// Leaving the page lets the window go and reads the newest again.
	a.setWorkspaceTab(sectionChanges)
	h.waitFor(t, "the newest commits", idle)
	check("left")
	if query.base != 0 || len(query.matches) != commitListKept {
		t.Fatalf("left with base %d and %d rows", query.base, len(query.matches))
	}
}

// A hidden tab keeps a list short enough to come back to, and cuts a deep one.
func TestHiddenTabCutsDeepCommitLists(t *testing.T) {
	restore := releaseMemory
	releaseMemory = func() {}
	t.Cleanup(func() { releaseMemory = restore })

	commits := make([]repository.Commit, 3*commitListKept)
	for i := range commits {
		commits[i].Hash = fmt.Sprintf("c%d", i)
	}
	a := newApp(fakeOpener{})
	a.workspaceTab = sectionHistory
	a.historyFilter = commitQuery{applied: repository.CommitFilter{Branch: "main"}, matches: commits[:commitListKept], limit: commitListKept}
	a.selectedCommit = 500
	a.hideCommitLists()
	if len(a.historyFilter.matches) != commitListKept || a.selectedCommit != 500 {
		t.Fatalf("a short list was cut: %d, chosen %d", len(a.historyFilter.matches), a.selectedCommit)
	}
	a.historyFilter.matches = commits
	a.hideCommitLists()
	if q := a.historyFilter; len(q.matches) != commitListKept || cap(q.matches) >= len(commits) || !q.more || a.selectedCommit != 500 {
		t.Fatalf("kept %d in room for %d, chosen %d", len(q.matches), cap(q.matches), a.selectedCommit)
	}
}
