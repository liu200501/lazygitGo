package app

import (
	"testing"
)

// "open stash page" has no phrase in common with "Open Stash", but every word
// is in it or its keywords.
func TestPaletteMatchesEveryWordOfAQuery(t *testing.T) {
	h := menuTestApp(t)
	s := newShell(nil)
	ctx := commandContext{Shell: s, App: h.app}
	catalog := s.catalogFor(ctx)
	for _, query := range []string{"open stash page", "stash page", "open stash tab"} {
		found := false
		for _, candidate := range catalog.Search(ctx, query, nil) {
			if candidate.ID == "workspace/stash" {
				found = true
			}
		}
		if !found {
			t.Errorf("%q did not find Open Stash", query)
		}
	}
	for _, candidate := range catalog.Search(ctx, "open nonexistentword page", nil) {
		t.Errorf("a word in no command still matched %q", candidate.ID)
	}
}

func TestPaletteOffersTheNewCommandsOnTheirPages(t *testing.T) {
	cases := []struct {
		id      commandID
		section int
		global  bool
	}{
		{"settings/diff-moved-lines", sectionChanges, true},
		{"settings/diff-connectors", sectionChanges, true},
		{"settings/graph-rows", sectionChanges, true},
		{"settings/conflict-resolver", sectionChanges, true},
		{"changes/review-mode", sectionChanges, false},
		{"branches/filter", sectionBranches, false},
		{"branches/sync-stack", sectionBranches, false},
		{"branches/open-in-graph", sectionBranches, false},
		{"history/filter-commits", sectionHistory, false},
		{"history/filter-commits", sectionGraph, false},
		{"history/checkout-as-branch", sectionHistory, false},
		{"worktrees/new-temporary", sectionWorktrees, false},
		{"worktrees/compare", sectionWorktrees, false},
		{"worktrees/copy-path", sectionWorktrees, false},
	}
	for _, test := range cases {
		h := menuTestApp(t)
		h.app.workspaceTab = test.section
		h.tester.Frame()
		s := newShell(nil)
		ctx := commandContext{Shell: s, App: h.app}
		catalog := s.catalogFor(ctx)
		if err := catalog.validate(); err != nil {
			t.Fatal(err)
		}
		found := false
		for _, candidate := range catalog.Search(ctx, string(test.id), nil) {
			if candidate.ID == test.id {
				found = true
			}
		}
		if !found {
			t.Errorf("%s is not offered on page %d", test.id, test.section)
		}
		if test.global {
			continue
		}
		// A page's command stays out of the other pages.
		other := sectionOverview
		if test.section == sectionOverview {
			other = sectionChanges
		}
		h.app.workspaceTab = other
		for _, candidate := range catalog.Search(ctx, string(test.id), nil) {
			if candidate.ID == test.id {
				t.Errorf("%s leaked onto page %d", test.id, other)
			}
		}
	}
}

func TestPaletteSwitchesRunTheirToggles(t *testing.T) {
	h := menuTestApp(t)
	h.app.pathUserData = t.TempDir()
	s := newShell(nil)
	ctx := commandContext{Shell: s, App: h.app}
	catalog := s.catalogFor(ctx)

	diffMovedLines.Store(false)
	t.Cleanup(func() { diffMovedLines.Store(false) })
	if !catalog.Invoke(ctx, "settings/diff-moved-lines").Accepted() || !diffMovedLines.Load() || !h.app.settings.ShowMovedLines {
		t.Fatal("the palette did not turn moved-line notes on")
	}
	before := h.app.settings.GraphRowsCompact
	catalog.Invoke(ctx, "settings/graph-rows")
	if h.app.settings.GraphRowsCompact == before {
		t.Fatal("the palette did not switch the graph rows")
	}
	before = h.app.settings.ConflictResolverOff
	catalog.Invoke(ctx, "settings/conflict-resolver")
	if h.app.settings.ConflictResolverOff == before {
		t.Fatal("the palette did not switch the conflict resolver")
	}
	h.app.workspaceTab = sectionChanges
	reviewing := h.app.review.mode
	catalog.Invoke(ctx, "changes/review-mode")
	if h.app.review.mode == reviewing {
		t.Fatal("the palette did not switch review mode")
	}
}
