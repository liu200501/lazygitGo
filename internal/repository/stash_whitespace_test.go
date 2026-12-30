package repository

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// A whitespace policy for git apply must not stop stashing what is staged.
func TestStashStagedIgnoresAWhitespacePolicy(t *testing.T) {
	dir := t.TempDir()
	runGit(t, dir, "init", "--initial-branch=main")
	runGit(t, dir, "config", "apply.whitespace", "error")
	runGit(t, dir, "config", "core.whitespace", "trailing-space")
	if err := os.WriteFile(filepath.Join(dir, "base.txt"), []byte("one\ntail   \nthree\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	session, err := openFullRepositorySessionForTest((Opener{}).Open(context.Background(), dir))
	if err != nil {
		t.Fatal(err)
	}
	if err := session.StageAll(context.Background()); err != nil {
		t.Fatal(err)
	}
	if err := session.Commit(context.Background(), "initial", "", false); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "spaces.txt"), []byte("new\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "base.txt"), []byte("one\nchanged\nthree\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := session.StageAll(context.Background()); err != nil {
		t.Fatal(err)
	}
	if err := session.(*gitSession).StashStagedChanges(context.Background(), "ws"); err != nil {
		t.Fatalf("stash failed: %v", err)
	}
	if got, _ := os.ReadFile(filepath.Join(dir, "base.txt")); string(got) != "one\ntail   \nthree\n" {
		t.Fatalf("the staged change is still in the tree: %q", got)
	}
	listing, err := exec.Command("git", "-C", dir, "stash", "list").Output()
	if err != nil || !strings.Contains(string(listing), "ws") {
		t.Fatalf("no stash entry: %q %v", listing, err)
	}
}
