package app

import (
	"os"
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

// A worktree with nothing uncommitted shows its commits, each with its files and
// diff, and one with changes shows those first.
func TestWorktreeShowsItsCommitsAndTheirChanges(t *testing.T) {
	h, calls := menuTestAppWithCalls(t)
	a := h.app
	session := &worktreeStatusFixture{fakeSession: a.session.(fakeSession), requests: make(chan worktreeStatusRequest, 4)}
	session.snapshot.Commits = []repository.Commit{
		{Hash: "aaaa1111", ShortHash: "aaaa111", Subject: "newest work", AuthorName: "Ada"},
		{Hash: "bbbb2222", ShortHash: "bbbb222", Subject: "older work", AuthorName: "Ada"},
	}
	a.session = session
	a.snapshot.Worktrees = []repository.Worktree{
		{Name: "clean", Path: "/clean", Branch: "clean", Head: "aaaa1111"},
		{Name: "dirty", Path: "/dirty", Branch: "dirty", Head: "aaaa1111", Modified: 2},
	}
	a.selectedWorktreeRow, a.selectedWorktree = 0, 0
	h.refresh()
	if a.worktreeCommits.path != "" {
		t.Fatal("commits were read before the page was shown")
	}
	a.setWorkspaceTab(sectionWorktrees)
	h.refresh()
	h.waitFor(t, "the newest commit's diff", func() bool {
		commit, ok := a.chosenWorktreeCommit()
		return ok && commit.Hash == "aaaa1111" && a.worktreeChanges.diffHash == "aaaa1111" && a.worktreeChanges.diffState != nil
	})
	if !h.tester.HasText("newest work") || !h.tester.HasText("older work") || !h.tester.HasText("Uncommitted changes") {
		t.Fatalf("the commits are not listed: %v", h.texts())
	}
	if dir := os.Getenv("MYGO_SHOTS"); dir != "" {
		saveScreenshot(t, dir, "worktree-commits", h.tester)
	}
	// Below the list, the details are in tabs.
	a.settings.CommitsStacked = true
	h.refresh()
	older, _ := h.tester.Find("older work")
	if tab, ok := h.tester.AccessByRole(ui.RoleTab, "Changes"); !ok || tab.Bounds.Y <= older.Y {
		t.Fatalf("the details are not below the commits: %v, %v", older, tab.Bounds)
	}
	if dir := os.Getenv("MYGO_SHOTS"); dir != "" {
		saveScreenshot(t, dir, "stacked-worktrees", h.tester)
	}
	a.settings.CommitsStacked = false
	h.refresh()
	if err := h.tester.Click("older work"); err != nil {
		t.Fatal(err)
	}
	h.waitFor(t, "the older commit's diff", func() bool {
		return a.worktreeChanges.diffHash == "bbbb2222" && !a.worktreeChanges.diffLoading
	})
	// The one being read stays chosen as the worktree moves on.
	session.snapshot.Commits = append([]repository.Commit{{Hash: "cccc3333", Subject: "just made"}}, session.snapshot.Commits...)
	next := append([]repository.Worktree(nil), a.snapshot.Worktrees...)
	next[0].Head = "cccc3333"
	a.snapshot.Worktrees = next
	h.refresh()
	h.waitFor(t, "the new commit", func() bool { return len(a.worktreeCommits.rows) == 4 })
	if commit, _ := a.chosenWorktreeCommit(); commit.Hash != "bbbb2222" {
		t.Fatalf("the chosen commit became %q", commit.Hash)
	}

	a.selectWorktreeRow(1)
	h.refresh()
	h.waitFor(t, "the uncommitted files", func() bool {
		return a.worktreeCommits.path == "/dirty" && a.worktreeChanges.commit.Hash != "" &&
			a.worktreeChanges.diffHash == a.worktreeChanges.commit.Hash && a.worktreeChanges.diffState != nil
	})
	if _, ok := a.chosenWorktreeCommit(); ok {
		t.Fatal("a commit hides the uncommitted changes")
	}
	if !calls.has("worktree-state:/dirty") || calls.has("worktree-state:/clean") {
		t.Fatal("the wrong worktree's changes were read")
	}
	a.chooseWorktreeCommit(1)
	h.refresh()
	h.waitFor(t, "its newest commit", func() bool { return a.worktreeChanges.diffHash == "cccc3333" })
	a.setWorkspaceTab(sectionChanges)
	if a.worktreeCommits.cancel != nil {
		t.Fatal("commits are read for a page that was left")
	}
}
