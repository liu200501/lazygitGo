package repository

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// A restored index still knows the files it did not change, so that the next
// status need not read them all again.
func TestUndoingAStageKeepsWhatGitKnowsOfOtherFiles(t *testing.T) {
	dir := t.TempDir()
	runGit(t, dir, "init", "--initial-branch=main")
	runGit(t, dir, "config", "user.email", "test@example.com")
	runGit(t, dir, "config", "user.name", "Test")
	for _, name := range []string{"kept.txt", "staged.txt"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("one\n"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	runGit(t, dir, "add", "-A")
	runGit(t, dir, "commit", "-m", "base")
	if err := os.WriteFile(filepath.Join(dir, "staged.txt"), []byte("two\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	session, err := Opener{}.Open(context.Background(), dir)
	if err != nil {
		t.Fatal(err)
	}
	s := session.(*gitSession)
	known := func() string {
		output, err := exec.Command("git", "-C", dir, "ls-files", "--debug", "--", "kept.txt").Output()
		if err != nil {
			t.Fatal(err)
		}
		out := string(output)
		if strings.Contains(out, "size: 0\t") {
			t.Fatalf("the index forgot kept.txt:\n%s", out)
		}
		return out
	}
	before := known()
	if err := s.Stage(context.Background(), File{Path: "staged.txt", Unstaged: true, Tracked: true}); err != nil {
		t.Fatal(err)
	}
	records, err := s.Operations(context.Background())
	if err != nil || len(records) == 0 {
		t.Fatalf("no record to undo: %v", err)
	}
	if err := s.UndoOperation(context.Background(), records[0].ID); err != nil {
		t.Fatal(err)
	}
	if after := known(); after != before {
		t.Fatalf("kept.txt after undo:\n%s\nbefore:\n%s", after, before)
	}
}
