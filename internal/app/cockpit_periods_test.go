package app

import (
	"testing"
	"time"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

// overviewPeriodsApp opens the Overview with every remaining history card loaded.
func overviewPeriodsApp(t *testing.T) *harness {
	t.Helper()
	h, _ := menuTestAppWithCalls(t)
	now := time.Now().Unix()
	day := int64(24 * 3600)
	h.app.snapshot.Branches = []repository.Branch{{Name: "main", Head: true}}
	h.app.session = insightsSession{
		summarySession: summarySession{fakeSession: h.app.session.(fakeSession), summary: repository.ContributorSummary{
			Contributors: []repository.Contributor{{Name: "Alice", Email: "a@x", Commits: 3, CommitTimes: []int64{now - 5*day, now - 4*day, now - day}}},
			TotalCommits: 3, FirstCommit: now - 5*day, LastCommit: now - day,
		}},
		health: repository.BranchHealth{Default: "main"},
	}
	h.app.setWorkspaceTab(sectionOverview)
	h.tester.Resize(1280, 2400)
	h.refresh()
	h.waitFor(t, "the history reads", func() bool {
		in := h.app.cockpit.insights
		return h.app.cockpit.contributors.loaded && in.healthLoaded && in.heatLoaded
	})
	return h
}

func pickPeriod(t *testing.T, h *harness, button, period string) {
	t.Helper()
	if err := h.tester.Click(button); err != nil {
		t.Fatal(err)
	}
	h.refresh()
	if err := h.tester.Click(period); err != nil {
		t.Fatal(err)
	}
	h.refresh()
}

// The Contributors period reads twice its length of history, so choosing a
// longer range must issue a new read rather than reusing the shorter period.
func TestContributorPeriodRereadsHistory(t *testing.T) {
	h := overviewPeriodsApp(t)
	before := h.app.cockpit.contributors
	pickPeriod(t, h, "Contributor period", "Last 3 months")
	h.waitFor(t, "the contributors read again", func() bool { return h.app.cockpit.contributors.loaded })
	after := h.app.cockpit.contributors
	if after.period != contributorRangeQuarter {
		t.Fatalf("Contributors period = %d, want Last 3 months", after.period)
	}
	if after.token == before.token {
		t.Fatal("a longer Contributors period must read the history again")
	}
}
