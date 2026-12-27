package repository

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// A conflict resolved once comes back resolved and marked so, and can be
// shown again.
func TestRerereMarksReplayedConflicts(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	dir, git, write := lineHistoryRepo(t)
	session := absorbSession(t, dir)
	rerere := session.(RerereSession)
	if on, err := rerere.RemembersResolutions(ctx); err != nil || on {
		t.Fatalf("before turning it on: %v, %v", on, err)
	}
	if err := rerere.SetRememberResolutions(ctx, true); err != nil {
		t.Fatal(err)
	}
	git("checkout", "-b", "side")
	write("f.txt", numberedLines("3", "side")...)
	git("commit", "-am", "side")
	git("checkout", "-b", "work", "HEAD~1")
	write("f.txt", numberedLines("3", "work")...)
	git("commit", "-am", "work")
	git("branch", "again")
	merge := func() File {
		t.Helper()
		if out, err := exec.Command("git", "-C", dir, "merge", "side").CombinedOutput(); err == nil {
			t.Fatalf("merge did not conflict: %s", out)
		}
		snapshot, err := session.Snapshot(ctx)
		if err != nil {
			t.Fatal(err)
		}
		for _, file := range snapshot.Files {
			if file.Path == "f.txt" {
				return file
			}
		}
		t.Fatalf("no conflicted file: %+v", snapshot.Files)
		return File{}
	}
	if file := merge(); file.Replayed {
		t.Fatal("a first conflict was marked as replayed")
	}
	write("f.txt", numberedLines("3", "both")...)
	git("commit", "-am", "merged")
	git("checkout", "again")

	file := merge()
	read := func() string {
		return func() string {
			data, err := os.ReadFile(filepath.Join(dir, "f.txt"))
			if err != nil {
				t.Fatal(err)
			}
			return string(data)
		}()
	}
	if !file.Replayed || !strings.Contains(read(), "both") {
		t.Fatalf("replayed %v:\n%s", file.Replayed, read())
	}
	write("f.txt", "edited by hand since")
	if err := rerere.ShowConflictAgain(ctx, "f.txt"); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(read(), "<<<<<<<") {
		t.Fatalf("the conflict was not written again:\n%s", read())
	}
	snapshot, err := session.Snapshot(ctx)
	if err != nil || len(snapshot.Files) == 0 || snapshot.Files[0].Replayed {
		t.Errorf("after showing it again: %+v, %v", snapshot.Files, err)
	}
	// The hand edit it wrote over comes back.
	operations, err := session.Operations(ctx)
	if err != nil || len(operations) == 0 {
		t.Fatalf("operations = %v, %v", operations, err)
	}
	if err := session.UndoOperation(ctx, operations[0].ID); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(read(), "edited by hand since") {
		t.Fatalf("undo gave:\n%s", read())
	}
}
