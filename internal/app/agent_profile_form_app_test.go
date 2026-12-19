package app

import (
	"testing"

	"github.com/FleetingEcho/lazygitGo/internal/agentwork"
)

func TestAgentTaskActionsUseCompactIconButtons(t *testing.T) {
	h, store := newAgentTestHarness(t)
	createAgentTestTask(t, h, store, agentwork.Task{
		Status:  agentwork.StatusExited,
		Profile: agentwork.Profile{LaunchCommand: "agent", TestCommand: "test", RunCommand: "run"},
	})
	h.refresh()
	for _, label := range []string{"Refresh tasks", "Analyze overlaps", "Integration dry run", "Coordinated updates", "Batch tests and reviews", "Resume agent", "Open worktree", "Review changes", "Run tests", "Run profile", "Mark ready for review", "Mark done", "Archive task"} {
		bounds, found := h.tester.Find(label)
		if !found {
			t.Fatalf("Agent icon action %q is missing from %q", label, h.tester.Texts())
		}
		if bounds.W > 40 || bounds.H > 30 {
			t.Fatalf("Agent action %q is not a compact icon button: bounds=%+v", label, bounds)
		}
	}
}
