package repository

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// updateBranchFixture is a bare remote with main, a clone holding a feature
// branch that edits feature.txt, and a second clone standing in for a colleague
// who pushes to main.
type updateBranchFixture struct {
	remote, work, colleague string
}

func newUpdateBranchFixture(t *testing.T) updateBranchFixture {
	t.Helper()
	root := t.TempDir()
	f := updateBranchFixture{
		remote: filepath.Join(root, "remote.git"), work: filepath.Join(root, "work"), colleague: filepath.Join(root, "colleague"),
	}
	runGit(t, root, "init", "--bare", "-b", "main", f.remote)
	runGit(t, root, "clone", f.remote, f.work)
	for _, dir := range []string{f.work} {
		runGit(t, dir, "config", "user.name", "Test")
		runGit(t, dir, "config", "user.email", "test@example.com")
		runGit(t, dir, "config", "commit.gpgsign", "false")
	}
	writeFixtureFile(t, f.work, "shared.txt", "base\n")
	writeFixtureFile(t, f.work, "feature.txt", "base\n")
	runGit(t, f.work, "add", ".")
	runGit(t, f.work, "commit", "-m", "base")
	runGit(t, f.work, "push", "origin", "main")
	runGit(t, root, "clone", f.remote, f.colleague)
	runGit(t, f.colleague, "config", "user.name", "Colleague")
	runGit(t, f.colleague, "config", "user.email", "colleague@example.com")
	runGit(t, f.colleague, "config", "commit.gpgsign", "false")
	runGit(t, f.work, "checkout", "-b", "feature")
	writeFixtureFile(t, f.work, "feature.txt", "feature\n")
	runGit(t, f.work, "commit", "-am", "feature work")
	return f
}

func writeFixtureFile(t *testing.T, dir, name, content string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

func (f updateBranchFixture) colleaguePush(t *testing.T, file, content string) {
	t.Helper()
	writeFixtureFile(t, f.colleague, file, content)
	runGit(t, f.colleague, "commit", "-am", "colleague changes "+file)
	runGit(t, f.colleague, "push", "origin", "main")
}

func (f updateBranchFixture) updater(t *testing.T) BaseUpdateSession {
	t.Helper()
	session, err := openFullRepositorySessionForTest((Opener{}).Open(context.Background(), f.work))
	if err != nil {
		t.Fatal(err)
	}
	updater, ok := session.(BaseUpdateSession)
	if !ok {
		t.Fatal("the session does not offer UpdateBranchFromBase")
	}
	return updater
}

func TestUpdateBranchFromBaseRebasesAndKeepsABackup(t *testing.T) {
	t.Parallel()
	f := newUpdateBranchFixture(t)
	f.colleaguePush(t, "shared.txt", "colleague\n")
	oldTip := strings.TrimSpace(gitOutput(t, f.work, "rev-parse", "HEAD"))

	update, err := f.updater(t).UpdateBranchFromBase(context.Background(), "")
	if err != nil {
		t.Fatal(err)
	}
	if update.Base != "origin/main" || !strings.HasPrefix(update.Backup, "backup/feature-") {
		t.Fatalf("update = %+v", update)
	}
	if got := strings.TrimSpace(gitOutput(t, f.work, "rev-parse", update.Backup)); got != oldTip {
		t.Fatalf("backup points at %s, want the old tip %s", got, oldTip)
	}
	runGit(t, f.work, "merge-base", "--is-ancestor", "origin/main", "HEAD")
	if got := gitOutput(t, f.work, "show", "HEAD:shared.txt"); got != "colleague\n" {
		t.Fatalf("the colleague's change is missing after the update: %q", got)
	}
	if got := gitOutput(t, f.work, "show", "HEAD:feature.txt"); got != "feature\n" {
		t.Fatalf("the branch's own change was lost: %q", got)
	}
	if got := strings.TrimSpace(gitOutput(t, f.work, "symbolic-ref", "--short", "HEAD")); got != "feature" {
		t.Fatalf("checked out %q, want feature", got)
	}
}

func TestUpdateBranchFromBaseStopsOnAConflictAndKeepsTheBackup(t *testing.T) {
	t.Parallel()
	f := newUpdateBranchFixture(t)
	f.colleaguePush(t, "feature.txt", "colleague\n")
	oldTip := strings.TrimSpace(gitOutput(t, f.work, "rev-parse", "HEAD"))

	update, err := f.updater(t).UpdateBranchFromBase(context.Background(), "")
	if err == nil {
		t.Fatal("a conflicting update unexpectedly succeeded")
	}
	if update.Backup == "" {
		t.Fatalf("no backup was reported for the conflicting update: %+v", update)
	}
	if got := strings.TrimSpace(gitOutput(t, f.work, "rev-parse", update.Backup)); got != oldTip {
		t.Fatalf("backup points at %s, want the old tip %s", got, oldTip)
	}
	if got := gitOutput(t, f.work, "status", "--porcelain"); !strings.Contains(got, "UU feature.txt") {
		t.Fatalf("the rebase did not stop on the conflict for the resolver: %q", got)
	}
}

func TestUpdateBranchFromBaseDoesNothingWhenUpToDate(t *testing.T) {
	t.Parallel()
	f := newUpdateBranchFixture(t)
	update, err := f.updater(t).UpdateBranchFromBase(context.Background(), "")
	if err != nil {
		t.Fatal(err)
	}
	if update.Backup != "" {
		t.Fatalf("an up-to-date branch got a backup: %+v", update)
	}
	if got := strings.TrimSpace(gitOutput(t, f.work, "branch", "--list", "backup/*")); got != "" {
		t.Fatalf("backup branches exist: %q", got)
	}
}

func TestUpdateBranchFromBaseUsesAnExplicitTargetAndRejectsUnknownOnes(t *testing.T) {
	t.Parallel()
	f := newUpdateBranchFixture(t)
	runGit(t, f.colleague, "checkout", "-b", "release")
	writeFixtureFile(t, f.colleague, "shared.txt", "release\n")
	runGit(t, f.colleague, "commit", "-am", "release work")
	runGit(t, f.colleague, "push", "origin", "release")
	updater := f.updater(t)
	if _, err := updater.UpdateBranchFromBase(context.Background(), "origin/missing"); err == nil {
		t.Fatal("an unknown target unexpectedly succeeded")
	}
	if _, err := updater.UpdateBranchFromBase(context.Background(), "main"); err == nil {
		t.Fatal("a target without a remote unexpectedly succeeded")
	}
	if _, err := updater.UpdateBranchFromBase(context.Background(), "origin/release"); err != nil {
		t.Fatal(err)
	}
	if got := gitOutput(t, f.work, "show", "HEAD:shared.txt"); got != "release\n" {
		t.Fatalf("the branch is not on top of origin/release: %q", got)
	}
}
