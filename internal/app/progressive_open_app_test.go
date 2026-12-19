package app

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func TestProgressiveOpenShowsCommitPagesBeforeDetailsFinish(t *testing.T) {
	a, updated, session := progressiveOpenFixtureWithHead(t, nil, "detail-commit")
	defer close(session.detailsRelease)
	a.setWorkspaceTab(sectionChanges)
	tester := ui.NewTester(a.view, 1280, 800)
	t.Cleanup(tester.Close)
	timer := time.NewTimer(2 * time.Second)
	defer timer.Stop()
	for {
		updated.flushPending()
		if len(a.historyFilter.matches) > 0 {
			break
		}
		select {
		case <-updated.done:
		case <-timer.C:
			t.Fatalf("History waited for the repository details: %q", tester.Texts())
		}
	}
	a.setWorkspaceTab(sectionHistory)
	redraw()
	tester.Frame()
	if !a.repositoryDetailsLoading || !tester.HasText("Deferred history") {
		t.Fatalf("History waited for the repository details: %q", tester.Texts())
	}
	if a.selectedCommit != 0 || tester.HasText("Select a commit") {
		t.Fatalf("entering History did not select its first commit: index=%d", a.selectedCommit)
	}
	h := &harness{app: a, tester: tester, updates: updated}
	h.waitFor(t, "the first commit's diff", func() bool {
		return a.commitDiffHash == "detail-commit" && a.commitDiffState != nil
	})
	a.setWorkspaceTab(sectionGraph)
	redraw()
	tester.Frame()
	if !tester.HasText("Deferred history") {
		t.Fatalf("Graph did not reuse the loaded branch page: %q", tester.Texts())
	}
	searches := 0
	for _, call := range session.calls.all() {
		if call == "search-commits" {
			searches++
		}
	}
	if searches != 1 {
		t.Fatalf("initial History and Graph needed %d branch searches, want one", searches)
	}
}

func TestProgressiveOpenShowsHistoryLoadingInsteadOfEmpty(t *testing.T) {
	for _, target := range []int{sectionHistory, sectionGraph} {
		t.Run(workspaceSections[target], func(t *testing.T) {
			a, updated, session := progressiveOpenFixture(t, nil)
			a.workspaceTab = target
			tester := ui.NewTester(a.view, 1280, 800)
			t.Cleanup(tester.Close)
			redraw()
			tester.Frame()
			tester.Advance(spinnerDelay)
			tester.Frame()
			if !tester.HasText("Reading the branch's history…") || tester.HasText("No commits yet") {
				t.Fatalf("deferred history does not look like loading: %q", tester.Texts())
			}

			close(session.detailsRelease)
			for range 8 {
				redraw()
				tester.Frame()
				query := a.commitQueryFor(target)
				if !a.repositoryDetailsLoading && !query.loading && len(query.matches) > 0 {
					break
				}
				updated.waitForUpdate(t)
			}
			query := a.commitQueryFor(target)
			if a.repositoryDetailsLoading || query.loading || len(query.matches) == 0 {
				t.Fatal("deferred repository history did not finish")
			}
			if tester.HasText("Reading the branch's history…") || !tester.HasText("Deferred history") {
				t.Fatalf("loaded history did not replace loading state: %q", tester.Texts())
			}
		})
	}
}
