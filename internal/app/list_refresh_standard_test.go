package app

import (
	"math"
	"testing"

	"github.com/egoist/mygo/ui"
)

// Every list page carries its own icon-only refresh button, and it is the
// first button of the header's action cluster: nothing the page offers sits to
// its left on the same row. This is the standard for list headers.
func TestEveryListPageStartsItsHeaderActionsWithRefresh(t *testing.T) {
	collapse := "Collapse list pane"
	pages := []struct {
		name     string
		section  int
		refresh  string
		siblings []string
	}{
		{"changes", sectionChanges, "Refresh changes", []string{
			"Show files as tree", "Show files as a flat list", "Review mode", "Apply patch", "Stash changes", "More actions", "Collapse file list"}},
		{"history", sectionHistory, "Refresh commits", []string{"Open Rebase TODO", collapse}},
		{"graph", sectionGraph, "Refresh commits", []string{collapse}},
		{"branches", sectionBranches, "Refresh branches", []string{"New branch", "Sync stack", collapse}},
		{"stash", sectionStash, "Refresh stashes", []string{"Recovery & checkpoints", "Stash changes", collapse}},
		{"tags", sectionTags, "Refresh tags", []string{"Create tag", collapse}},
		{"worktrees", sectionWorktrees, "Refresh worktrees", []string{"New worktree", collapse}},
		{"submodules", sectionSubmodules, "Refresh submodules", []string{"Add submodule", collapse}},
		{"reflog", sectionReflog, "Refresh reflog", []string{collapse}},
		{"pull requests", sectionPullRequests, "Refresh pull requests", []string{"New pull request", "Issues", "Connect host", collapse}},
	}
	for _, page := range pages {
		t.Run(page.name, func(t *testing.T) {
			h := menuTestApp(t)
			h.app.setWorkspaceTab(page.section)
			h.refresh()
			h.refresh()

			refresh, found := h.tester.AccessByRole(ui.RoleButton, page.refresh)
			if !found {
				t.Fatalf("the %s page has no %q button", page.name, page.refresh)
			}
			compared := 0
			defer func() {
				if compared == 0 {
					t.Errorf("the %s page showed none of %q, so nothing was compared with refresh", page.name, page.siblings)
				}
			}()
			for _, label := range page.siblings {
				sibling, found := h.tester.AccessByRole(ui.RoleButton, label)
				if !found {
					continue
				}
				compared++
				sameRow := math.Abs(float64(sibling.Bounds.Y-refresh.Bounds.Y)) < 12
				if sameRow && sibling.Bounds.X < refresh.Bounds.X {
					t.Errorf("on the %s page %q (x=%.0f) sits before the refresh button (x=%.0f)",
						page.name, label, sibling.Bounds.X, refresh.Bounds.X)
				}
			}
		})
	}
}
