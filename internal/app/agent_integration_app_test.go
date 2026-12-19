package app

import (
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/FleetingEcho/lazygitGo/internal/agentwork"
)

func TestAgentIntegrationConfirmationOrderCapturedSHAsAndInspectableSuccess(t *testing.T) {
	h, _ := newAgentTestHarness(t)
	repositoryID := h.app.agentRepositoryID()
	dependent := agentIntegrationTask(repositoryID, "11111111111111111111111111111111", "Dependent", "/work/dependent", "base-dependent", "agent/dependent", "22222222222222222222222222222222")
	dependency := agentIntegrationTask(repositoryID, "22222222222222222222222222222222", "Dependency", "/work/dependency", "base-dependency", "agent/dependency")
	independent := agentIntegrationTask(repositoryID, "33333333333333333333333333333333", "Independent", "/work/independent", "base-independent", "agent/independent")
	archived := agentIntegrationTask(repositoryID, "44444444444444444444444444444444", "Archived", "/work/archived", "base-archived", "agent/archived")
	archived.Status = agentwork.StatusArchived
	h.app.agents.tasks = []agentwork.Task{independent, archived, dependent, dependency}

	source := &agentIntegrationTestSession{resolveSHA: "immutable-base-sha"}
	dependencyTarget := agentIntegrationTarget("captured-dependency-sha", "resolved-base-dependency")
	dependentTarget := agentIntegrationTarget("captured-dependent-sha", "resolved-base-dependent")
	independentTarget := agentIntegrationTarget("captured-independent-sha", "resolved-base-independent")
	integration := &agentIntegrationTestSession{}
	opener := &agentIntegrationTestOpener{integration: integration}
	opener.prepare(h, source, map[string]*agentIntegrationTestSession{
		dependency.WorktreePath:  dependencyTarget,
		dependent.WorktreePath:   dependentTarget,
		independent.WorktreePath: independentTarget,
	})

	h.app.beginAgentIntegrationDryRun()
	if !h.app.agentIntegration.open || len(h.app.agentIntegration.ordered) != 3 {
		t.Fatalf("selection did not open with exactly the active tasks: %#v", h.app.agentIntegration)
	}
	for _, selected := range h.app.agentIntegration.selected {
		if selected == nil || !*selected {
			t.Fatal("eligible active tasks were not selected by default")
		}
	}
	if got := len(opener.openedPaths()); got != 0 {
		t.Fatalf("opening selection unexpectedly opened %d sessions", got)
	}
	h.app.beginAgentIntegrationDryRun()
	if h.app.confirm == nil {
		t.Fatal("explicit destructive/attention confirmation was not requested")
	}
	if len(source.createCalls) != 0 || len(integration.mergeCalls) != 0 {
		t.Fatal("a Git write happened before confirmation")
	}
	h.app.acceptConfirm()
	h.waitFor(t, "integration dry run", func() bool { return h.app.agentIntegration.completed && !h.app.agentIntegration.running })

	state := h.app.agentIntegration
	if state.err != "" || !state.succeeded || state.stopped {
		t.Fatalf("dry run failed: %#v", state)
	}
	if len(source.createCalls) != 1 {
		t.Fatalf("create calls = %#v", source.createCalls)
	}
	created := source.createCalls[0]
	if created.Base != "immutable-base-sha" || !created.Detach || created.Branch != "" || created.Force {
		t.Fatalf("integration worktree was not immutable/detached: %#v", created)
	}
	if filepath.Dir(created.Path) != filepath.FromSlash("/work") || created.Path == dependency.WorktreePath || created.Path == h.app.snapshot.Root {
		t.Fatalf("integration path is not a unique sibling: %q", created.Path)
	}
	if !state.worktreeCreated || state.worktreePath != created.Path || state.baseCommit != "immutable-base-sha" {
		t.Fatalf("inspectable result lost its captured base/path: %#v", state)
	}
	wantMerges := []string{"captured-dependency-sha", "captured-dependent-sha", "captured-independent-sha"}
	if !reflect.DeepEqual(integration.mergeCalls, wantMerges) {
		t.Fatalf("merge calls = %#v, want dependency-first captured SHAs %#v", integration.mergeCalls, wantMerges)
	}
	for _, forbidden := range []string{dependency.Branch, dependent.Branch, independent.Branch} {
		for _, merged := range integration.mergeCalls {
			if merged == forbidden {
				t.Fatalf("branch name %q was merged instead of a captured SHA", forbidden)
			}
		}
	}
	if len(state.steps) != 3 {
		t.Fatalf("per-step results = %#v", state.steps)
	}
	if dependent.BaseCommit != "base-dependent" || h.app.agents.tasks[2].Status != agentwork.StatusExited {
		t.Fatal("dry run mutated task BaseCommit or readiness")
	}
	opened := strings.Join(opener.openedPaths(), "\n")
	for _, exact := range []string{dependency.WorktreePath, dependent.WorktreePath, independent.WorktreePath, created.Path} {
		if !strings.Contains(opened, exact) {
			t.Fatalf("exact session path %q was not opened: %s", exact, opened)
		}
	}
	if !reflect.DeepEqual(dependencyTarget.statusInputs, []string{"base-dependency"}) ||
		!reflect.DeepEqual(dependentTarget.statusInputs, []string{"base-dependent"}) ||
		!reflect.DeepEqual(independentTarget.statusInputs, []string{"base-independent"}) {
		t.Fatalf("captured bases used the wrong immutable task values")
	}

	tester := ui.NewTester(func() { h.app.agentIntegrationModal() }, 1200, 850)
	t.Cleanup(tester.Close)
	redraw()
	tester.Frame()
	text := strings.Join(tester.Texts(), "\n")
	for _, visible := range []string{"DRY RUN", "Immutable integration BASE SHA: immutable-base-sha", "CAPTURED_HEAD captured-dependent-sha", "KEPT FOR INSPECTION"} {
		if !strings.Contains(text, visible) {
			t.Fatalf("modal does not show %q:\n%s", visible, text)
		}
	}
}
