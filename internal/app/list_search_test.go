package app

import (
	"strings"
	"testing"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

// listSearchFixture gives every list two candidates, with the wanted item
// second. Proving the selected source becomes 1 catches accidental use of the
// filtered row as a snapshot index.
func listSearchFixture(t *testing.T) *harness {
	t.Helper()
	h := menuTestApp(t)
	h.app.snapshot.Remotes = append(h.app.snapshot.Remotes, repository.Remote{
		Name: "upstream", URLs: []string{"https://example.com/upstream.git"},
	})
	h.app.snapshot.Stashes = []repository.Stash{
		{Name: "WIP on main", Hash: "stash-1", Index: 3},
		{Name: "release preparation", Hash: "stash-2", Index: 7},
	}
	h.app.snapshot.Worktrees = []repository.Worktree{
		{Name: "project", Path: "/work/project", Branch: "main", Current: true, Main: true},
		{Name: "bugfix", Path: "/work/bugfix", Branch: "feature/fix"},
	}
	h.app.snapshot.Submodules = []repository.Submodule{
		{Name: "library", Path: "vendor/library", URL: "https://example.com/library.git"},
		{Name: "editor", Path: "tools/editor", URL: "https://example.com/editor.git"},
	}
	h.app.snapshot.Reflog = append(h.app.snapshot.Reflog, repository.Commit{
		Hash: "d3d3d3d3", ShortHash: "d3d3d3d", Subject: "commit: release notes",
		AuthorName: "Ada", AuthorEmail: "ada@example.com", UnixTimestamp: 2,
	})
	h.app.selectedStashRow, h.app.selectedStash = 0, 0
	h.app.selectedWorktreeRow, h.app.selectedWorktree = 0, 0
	h.app.selectedSubmoduleRow, h.app.selectedSubmodule = 0, 0
	h.app.selectedReflogRow, h.app.selectedReflog = 0, 0
	return h
}

func TestFilteredRowHelpersNeverExposeHiddenSources(t *testing.T) {
	items := []string{"main", "feature", "release"}
	rows := filteredSourceRows(len(items), "FEATURE", func(source int) string {
		return strings.Join([]string{items[source], "desktop work"}, "\x00")
	})
	if len(rows) != 1 || rows[0] != 1 {
		t.Fatalf("matching source rows = %v, want [1]", rows)
	}
	source, row := -1, -1
	selectFilteredRow(rows, 0, &row, &source)
	if source != 1 || row != 0 {
		t.Fatalf("selected source=%d row=%d", source, row)
	}
	selectFilteredRow(nil, 0, &row, &source)
	if source != -1 || row != -1 {
		t.Fatalf("empty result retained source=%d row=%d", source, row)
	}
}
