package app

import (
	"fmt"
	"testing"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

func listCutCommits(n int) []repository.Commit {
	commits := make([]repository.Commit, n)
	for i := range commits {
		commits[i].Hash = fmt.Sprintf("c%d", i)
		commits[i].Subject = "checkout: moving"
	}
	return commits
}

// Branches, Worktrees and Reflog give up what was scrolled to when they are
// left and when the tab is hidden.
func TestLeavingAPageCutsItsCommits(t *testing.T) {
	restore := releaseMemory
	releaseMemory = func() {}
	t.Cleanup(func() { releaseMemory = restore })
	for name, leave := range map[string]func(a *app, section int){
		"left":   func(a *app, section int) { a.releaseSectionData(section) },
		"hidden": func(a *app, _ int) { a.releaseHidden() },
	} {
		t.Run(name, func(t *testing.T) {
			a := newApp(fakeOpener{})
			a.branchCommits, a.branchCommitsLimit, a.selectedBranchCommit = listCutCommits(5000), 5000, 3000
			a.branchCommitsBranch = "main"
			a.commitSelectionScope, a.commitSelection = "branch:main", map[string]bool{"c5": true, "c3000": true}
			leave(a, sectionBranches)
			if len(a.branchCommits) != commitListKept || cap(a.branchCommits) >= 5000 || a.branchCommitsLimit != commitListKept ||
				!a.branchCommitsMore || a.selectedBranchCommit != 0 {
				t.Errorf("branch: %d commits, limit %d, more %v, chosen %d", len(a.branchCommits), a.branchCommitsLimit, a.branchCommitsMore, a.selectedBranchCommit)
			}
			if !a.commitSelection["c5"] || a.commitSelection["c3000"] {
				t.Errorf("checked: %v", a.commitSelection)
			}

			w := &a.worktreeCommits
			w.rows, w.limit, w.row = append(make([]repository.Commit, 1), listCutCommits(5000)...), 5000, 700
			leave(a, sectionWorktrees)
			if len(w.rows) != commitListKept+1 || w.rows[0].Hash != "" || w.rows[700].Hash != "c699" || w.limit != commitListKept || !w.more || w.row != 700 {
				t.Errorf("worktree: %d rows, limit %d, more %v, chosen %d", len(w.rows), w.limit, w.more, w.row)
			}

			a.snapshot.Reflog, a.selectedReflog = listCutCommits(5000), 4000
			a.reflogLoading = true
			token := a.reflogToken
			_ = a.visibleReflog()
			leave(a, sectionReflog)
			if len(a.snapshot.Reflog) != commitListKept || !a.reflogMore || a.reflogLoading || a.reflogToken == token ||
				a.selectedReflog != 0 || len(a.visibleReflog()) != commitListKept {
				t.Errorf("reflog: %d entries, more %v, loading %v, chosen %d", len(a.snapshot.Reflog), a.reflogMore, a.reflogLoading, a.selectedReflog)
			}
		})
	}
}

// A short list stays as it is, with its place and what more there is.
func TestLeavingAPageKeepsAShortList(t *testing.T) {
	a := newApp(fakeOpener{})
	a.branchCommits, a.branchCommitsLimit, a.selectedBranchCommit = listCutCommits(300), 300, 250
	a.worktreeCommits.rows, a.worktreeCommits.row = append(make([]repository.Commit, 1), listCutCommits(300)...), 250
	a.snapshot.Reflog, a.selectedReflog = listCutCommits(300), 250
	a.releaseHidden()
	if len(a.branchCommits) != 300 || a.branchCommitsMore || a.selectedBranchCommit != 250 ||
		len(a.worktreeCommits.rows) != 301 || a.worktreeCommits.row != 250 ||
		len(a.snapshot.Reflog) != 300 || a.reflogMore || a.selectedReflog != 250 {
		t.Fatal("a short list was changed")
	}
}
