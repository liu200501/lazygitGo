package app

import (
	"strings"
	"testing"
)

func TestCommandCatalogConflictActionsReuseControlsAndReasons(t *testing.T) {
	h, calls := menuTestAppWithCalls(t)
	h.app.conflictState = newConflictState("one.txt", "before\n<<<<<<< HEAD\nold\n=======\nnew\n>>>>>>> topic\nafter\n", 0)
	h.app.conflictStageTab = 3
	s := newShell(nil)
	ctx := commandContext{Shell: s, App: h.app}
	catalog := s.catalogFor(ctx)
	if err := catalog.validate(); err != nil {
		t.Fatal(err)
	}
	for _, target := range []struct {
		id    commandID
		query string
	}{{"conflicts/view-base", "View Base"}, {"conflicts/use-current", "Use current"}, {"conflicts/use-incoming", "Use incoming"}, {"conflicts/use-both", "Use both"}, {"conflicts/mark-resolved", "Mark resolved"}} {
		id := target.id
		candidate, ok := catalogCandidate(catalog.Search(ctx, target.query, nil), id)
		if !ok || !candidate.Enabled {
			t.Errorf("existing conflict action %s is missing or incorrectly disabled: %+v", id, candidate)
		}
	}
	h.app.actionBusy = true
	result := catalog.Invoke(ctx, "conflicts/mark-resolved")
	if result.Accepted() || calls.has("stage:one.txt") {
		t.Fatalf("busy conflict resolution bypassed the shared mutation gate: %+v %v", result, calls.all())
	}
}

func containsString(value, substring string) bool {
	return len(value) >= len(substring) && len(substring) > 0 && strings.Contains(value, substring)
}
