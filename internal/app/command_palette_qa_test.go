package app

import "testing"

func TestPaletteListsLocalBranchesBeforeRemoteOnes(t *testing.T) {
	h, _ := menuTestAppWithCalls(t)
	s := newShell(nil)
	ctx := commandContext{Shell: s, App: h.app}
	s.palette.open, s.palette.query = true, "@"
	got := s.catalogFor(ctx).Search(ctx, "@", nil)
	if len(got) == 0 || got[0].ID != "branches/checkout/feature" {
		t.Fatalf("first branch row = %+v", got)
	}
}

func TestPaletteHistoryNamesTheTargetOfARowAction(t *testing.T) {
	if got := paletteHistoryLabel("branches/checkout/feature/x", "Delete this branch", 4); got != "Delete this branch: feature/x" {
		t.Fatalf("label = %q", got)
	}
	if got := paletteHistoryLabel("branches/checkout/main", "main", 0); got != "main" {
		t.Fatalf("label = %q", got)
	}
}
