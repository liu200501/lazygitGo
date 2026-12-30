package app

import (
	"os"
	"os/exec"
	"strings"
	"testing"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

func workbenchGitOut(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	out, _ := cmd.Output()
	return strings.TrimSpace(string(out))
}

func TestWorkbenchDeletesAMergedBranchAndAsksAgainForAnUnmergedOne(t *testing.T) {
	repo, _ := workbenchFixture(t)
	workbenchGit(t, repo, "checkout", "-q", "-b", "ahead")
	workbenchGit(t, repo, "commit", "-q", "--allow-empty", "-m", "only here")
	workbenchGit(t, repo, "checkout", "-q", "main")
	s, tt, updated := newShellTester(t, repository.Snapshot{})
	w := showTestWorkbench(t, s, tt, updated, repo)
	a := s.activeApp()
	has := func(name string) bool { return workbenchGitOut(t, repo, "branch", "--list", name) != "" }

	a.deleteWorkbenchBranch(w, repo, "old_1234567_attempt", false)
	waitWorkbench(t, updated, tt, func() bool { return !has("old_1234567_attempt") })

	a.deleteWorkbenchBranch(w, repo, "ahead", false)
	waitWorkbench(t, updated, tt, func() bool { return a.confirm != nil })
	if !has("ahead") {
		t.Fatal("an unmerged branch was deleted without the second question")
	}
	a.confirm.run()
	waitWorkbench(t, updated, tt, func() bool { return !has("ahead") })
}

func TestWorkbenchRemovesALinkedWorktreeAndForcesOnlyAfterAsking(t *testing.T) {
	repo, linked := workbenchFixture(t)
	if err := os.WriteFile(linked+"/dirty.txt", []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	workbenchGit(t, linked, "add", "dirty.txt")
	s, tt, updated := newShellTester(t, repository.Snapshot{})
	w := showTestWorkbench(t, s, tt, updated, repo)
	a := s.activeApp()

	a.removeWorkbenchWorktree(w, repo, linked, "alpha ticket", false)
	// Git refuses a worktree with changes, so nothing is removed and a failure
	// toast shows instead of a silent force.
	waitWorkbench(t, updated, tt, func() bool { return len(a.pendingToasts) > 0 || a.confirm != nil })
	if _, err := os.Stat(linked); err != nil {
		t.Fatal("a worktree with changes was removed without force")
	}
	a.confirm = nil
	a.removeWorkbenchWorktree(w, repo, linked, "alpha ticket", true)
	waitWorkbench(t, updated, tt, func() bool { _, err := os.Stat(linked); return os.IsNotExist(err) })
}
