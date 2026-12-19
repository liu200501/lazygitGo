package app

import (
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

// A search that changes which branch groups are shown rebuilds the local list;
// the new list must not take the keyboard from the search field, or the rest of
// the query runs as commands (z asks to undo).
func TestBranchSearchKeepsTheKeyboardAsTheListsChange(t *testing.T) {
	for _, test := range []struct {
		name, query string
		remote      bool
		branches    []string
	}{
		{name: "local matches only", query: "zz", branches: []string{"main", "zzz/xxx"}},
		{name: "second letter z", query: "tzq", branches: []string{"main", "tzq/fix"}},
		{name: "with a remote", query: "zz", remote: true, branches: []string{"main", "zzz/xxx"}},
		{name: "after no match", query: "q\bzz", branches: []string{"main", "zzz/xxx"}},
	} {
		t.Run(test.name, func(t *testing.T) {
			h := listSearchFixture(t)
			h.app.snapshot.Branches = nil
			for i, name := range test.branches {
				h.app.snapshot.Branches = append(h.app.snapshot.Branches, repository.Branch{Name: name, Head: i == 0})
			}
			if !test.remote {
				h.app.snapshot.Remotes = nil
			}
			h.app.snapshotSeq++
			h.app.workspaceTab = sectionBranches
			h.refresh()
			h.tester.Key(0, ui.KeySlash)
			h.refresh()
			want := ""
			for _, r := range test.query {
				if r == '\b' {
					h.tester.Key(0, ui.KeyBackspace)
					want = want[:len(want)-1]
				} else {
					h.tester.Type(string(r))
					want += string(r)
				}
				h.refresh()
				h.refresh()
				if h.app.branchSearch != want {
					t.Fatalf("search = %q, want %q", h.app.branchSearch, want)
				}
			}
		})
	}
}

// A refresh that adds or removes the repository's remotes rebuilds the local
// list too, under a rename field or the filter dialog.
func TestBranchFieldsKeepTheKeyboardThroughARefresh(t *testing.T) {
	for _, test := range []struct {
		name, field string
		open        func(*app)
		get         func(*app) string
	}{
		{"rename", "New branch name", func(a *app) { a.showRenameForm, a.renameBranch = true, "" },
			func(a *app) string { return a.renameBranch }},
		{"filter dialog", "Search branch names", (*app).openBranchListFilter,
			func(a *app) string { return a.branchListDraft.Name }},
	} {
		t.Run(test.name, func(t *testing.T) {
			h := listSearchFixture(t)
			h.app.workspaceTab = sectionBranches
			h.refresh()
			test.open(h.app)
			h.refresh()
			if err := h.tester.Click(test.field); err != nil {
				t.Fatal(err)
			}
			h.refresh()
			remotes := h.app.snapshot.Remotes
			want := ""
			for _, shown := range []bool{false, true, false} {
				h.app.snapshot.Remotes = nil
				if shown {
					h.app.snapshot.Remotes = remotes
				}
				h.app.snapshotSeq++
				h.refresh()
				h.tester.Type("z")
				want += "z"
				h.refresh()
				if got := test.get(h.app); got != want {
					t.Fatalf("field = %q, want %q", got, want)
				}
			}
		})
	}
}
