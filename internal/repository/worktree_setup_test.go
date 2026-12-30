package repository

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func setupWorktreeFixture(t *testing.T) (dir, other string, session *gitSession) {
	t.Helper()
	dir = t.TempDir()
	runGit(t, dir, "init", "-q", "-b", "main")
	runGit(t, dir, "config", "user.name", "T")
	runGit(t, dir, "config", "user.email", "t@example.com")
	writeSetupFile(t, dir, ".gitignore", ".env*\ncache/\nlink/\n")
	writeSetupFile(t, dir, "a.txt", "one\n")
	runGit(t, dir, "add", "-A")
	runGit(t, dir, "commit", "-qm", "first")
	other = filepath.Join(t.TempDir(), "other")
	runGit(t, dir, "worktree", "add", "-q", "-b", "other", other)
	return dir, other, openHistoryForTest(t, dir)
}

func writeSetupFile(t *testing.T, dir, name, text string) {
	t.Helper()
	full := filepath.Join(dir, name)
	if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(full, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
}

func readSetupFile(t *testing.T, dir, name string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(dir, name))
	if err != nil {
		return ""
	}
	return string(data)
}

func TestWorktreeCopiesOnlyMatchingIgnoredFiles(t *testing.T) {
	dir, other, session := setupWorktreeFixture(t)
	writeSetupFile(t, dir, ".env", "A=1")
	writeSetupFile(t, dir, "web/.env.local", "B=2")
	writeSetupFile(t, dir, "cache/big", "no")
	writeSetupFile(t, dir, "untracked.txt", "no")
	writeSetupFile(t, dir, ".env.kept", "from here")
	writeSetupFile(t, other, ".env.kept", "already there")

	result, err := session.CopyIgnoredFiles(context.Background(), other, []string{"# local", ".env*"})
	if err != nil {
		t.Fatal(err)
	}
	slices.Sort(result.Copied)
	if !slices.Equal(result.Copied, []string{".env", "web/.env.local"}) || !slices.Equal(result.Skipped, []string{".env.kept"}) {
		t.Fatalf("copied %q, skipped %q", result.Copied, result.Skipped)
	}
	if readSetupFile(t, other, "web/.env.local") != "B=2" || readSetupFile(t, other, ".env.kept") != "already there" || readSetupFile(t, other, "cache/big") != "" {
		t.Fatal("destination has the wrong files")
	}
}

func TestWorktreeCopyDoesNotFollowALinkedFolder(t *testing.T) {
	dir, other, session := setupWorktreeFixture(t)
	writeSetupFile(t, dir, "link/.env", "secret")
	outside := t.TempDir()
	if err := os.Symlink(outside, filepath.Join(other, "link")); err != nil {
		t.Skip(err)
	}
	result, err := session.CopyIgnoredFiles(context.Background(), other, []string{".env"})
	if err != nil || len(result.Copied) != 0 || readSetupFile(t, outside, ".env") != "" {
		t.Fatalf("copied %q, %v", result.Copied, err)
	}
}

func TestWorktreeTransferChanges(t *testing.T) {
	for _, keep := range []bool{false, true} {
		dir, other, session := setupWorktreeFixture(t)
		writeSetupFile(t, dir, "a.txt", "two\n")
		writeSetupFile(t, dir, "new.txt", "new\n")
		if err := session.TransferChanges(context.Background(), other, keep); err != nil {
			t.Fatalf("keep=%v: %v", keep, err)
		}
		if readSetupFile(t, other, "a.txt") != "two\n" || readSetupFile(t, other, "new.txt") != "new\n" {
			t.Fatalf("keep=%v: the changes are not in the other worktree", keep)
		}
		here := gitOutput(t, dir, "status", "--porcelain")
		if keep != strings.Contains(here, "new.txt") || keep != (readSetupFile(t, dir, "a.txt") == "two\n") {
			t.Fatalf("keep=%v: status here %q", keep, here)
		}
		if list := gitOutput(t, dir, "stash", "list"); strings.TrimSpace(list) != "" {
			t.Fatalf("keep=%v: stash left behind: %s", keep, list)
		}
	}
}

func TestWorktreeTransferConflictLeavesBothAsTheyWere(t *testing.T) {
	for _, keep := range []bool{false, true} {
		dir, other, session := setupWorktreeFixture(t)
		writeSetupFile(t, other, "a.txt", "theirs\n")
		runGit(t, other, "commit", "-qam", "theirs")
		writeSetupFile(t, dir, "a.txt", "mine\n")
		if err := session.TransferChanges(context.Background(), other, keep); err == nil {
			t.Fatalf("keep=%v: conflicting changes moved", keep)
		}
		if readSetupFile(t, dir, "a.txt") != "mine\n" || readSetupFile(t, other, "a.txt") != "theirs\n" {
			t.Fatalf("keep=%v: a worktree changed", keep)
		}
		if status := gitOutput(t, other, "status", "--porcelain"); strings.TrimSpace(status) != "" {
			t.Fatalf("keep=%v: destination left dirty: %s", keep, status)
		}
	}
}

func TestBranchUnmergedCommits(t *testing.T) {
	_, other, session := setupWorktreeFixture(t)
	if n, err := session.BranchUnmergedCommits(context.Background(), "other"); err != nil || n != 0 {
		t.Fatal(n, err)
	}
	writeSetupFile(t, other, "a.txt", "more\n")
	runGit(t, other, "commit", "-qam", "more")
	if n, err := session.BranchUnmergedCommits(context.Background(), "other"); err != nil || n != 1 {
		t.Fatal(n, err)
	}
}
