package app

import (
	"testing"

	"github.com/FleetingEcho/lazygitGo/internal/agentwork"
)

func TestAgentOverlapReportsPartialTargetFailures(t *testing.T) {
	h, _ := newAgentTestHarness(t)
	h.app.agents.tasks = []agentwork.Task{
		{ID: "11111111111111111111111111111111", Title: "Readable", BaseCommit: "base", WorktreePath: "/work/readable"},
		{ID: "22222222222222222222222222222222", Title: "Missing", BaseCommit: "base", WorktreePath: "/work/missing"},
	}
	h.app.opener = agentOverlapOpener{targets: map[string]*agentOverlapTarget{"/work/readable": {}}}
	h.app.beginAgentOverlapAnalysis()
	h.waitFor(t, "partial overlap analysis", func() bool { return !h.app.agents.overlap.loading })
	if len(h.app.agents.overlap.errors) != 1 || len(h.app.agents.overlap.report.Findings) != 0 {
		t.Fatalf("partial result = errors %#v findings %#v", h.app.agents.overlap.errors, h.app.agents.overlap.report.Findings)
	}
	h.refresh()
	if !h.tester.HasText("Some tasks could not be analyzed; findings below are partial.") {
		t.Fatalf("partial warning is not visible: %q", h.tester.Texts())
	}
}
