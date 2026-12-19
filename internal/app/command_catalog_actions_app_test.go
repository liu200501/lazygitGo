package app

import (
	"testing"
)

func TestCommandCatalogHunkActionsResolveAndRecheckExistingStatus(t *testing.T) {
	h, calls := changesTestApp(t, unstagedTrackedFile())
	h.waitFor(t, "hunk diff", func() bool { return h.app.diffState != nil })
	h.app.diffState.GoToHunk(0)
	s := newShell(nil)
	ctx := commandContext{Shell: s, App: h.app}
	catalog := s.catalogFor(ctx)
	if err := catalog.validate(); err != nil {
		t.Fatal(err)
	}
	stage, ok := catalogCandidate(catalog.Search(ctx, "hunk", nil), "changes/hunk-stage-stage-or-unstage")
	if !ok || stage.Label != "Stage hunk" || !stage.Enabled {
		t.Fatalf("stage-hunk adapter did not use the canonical diff state: %+v", stage)
	}
	h.app.diffLoading = true
	result := catalog.Invoke(ctx, "changes/hunk-stage-stage-or-unstage")
	if result.Accepted() || !containsString(result.Reason, "load") || calls.has("stage:changed.txt") {
		t.Fatalf("stale diff still permitted a hunk mutation: result=%+v calls=%v", result, calls.all())
	}
	h.app.diffLoading = false
	h.app.diffKind = "Staged"
	catalog = s.catalogFor(ctx)
	stage, _ = catalogCandidate(catalog.Search(ctx, "stage hunk", nil), "changes/hunk-stage-stage-or-unstage")
	if stage.Label != "Unstage hunk" {
		t.Fatalf("dynamic action label diverged from the selected side: %+v", stage)
	}
}
