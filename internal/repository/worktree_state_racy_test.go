package repository

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// An edit that keeps the size, made in the second the index was written, must
// still be in a snapshot taken later.
func TestWorktreeStateCommitSeesRacyEdit(t *testing.T) {
	dir := t.TempDir()
	runGit(t, dir, "init", "--initial-branch=main")
	runGit(t, dir, "config", "user.name", "T")
	runGit(t, dir, "config", "user.email", "t@example.com")
	runGit(t, dir, "config", "core.trustctime", "false")
	name := filepath.Join(dir, "a.txt")
	stamp := time.Now().Add(-time.Hour).Truncate(time.Second)
	writeSetupFile(t, dir, "a.txt", "one\n")
	if err := os.Chtimes(name, stamp, stamp); err != nil {
		t.Fatal(err)
	}
	runGit(t, dir, "add", "-A")
	runGit(t, dir, "commit", "-m", "root")
	writeSetupFile(t, dir, "a.txt", "two\n")
	for _, path := range []string{name, filepath.Join(dir, ".git", "index")} {
		if err := os.Chtimes(path, stamp, stamp); err != nil {
			t.Fatal(err)
		}
	}
	opened, err := openFullRepositorySessionForTest(Opener{}.Open(context.Background(), dir))
	if err != nil {
		t.Fatal(err)
	}
	session := opened.(*gitSession)
	state, err := session.WorktreeStateCommit(context.Background(), dir)
	if err != nil {
		t.Fatal(err)
	}
	if got := gitOutput(t, dir, "show", state+":a.txt"); got != "two" && got != "two\n" {
		t.Fatalf("snapshot has %q", got)
	}
}
