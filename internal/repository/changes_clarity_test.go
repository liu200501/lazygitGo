package repository

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func writeLines(t *testing.T, dir, name string, lines ...string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, name), []byte(strings.Join(lines, "\n")+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
}

func gitStatus(t *testing.T, dir string) string {
	return gitOutput(t, dir, "status", "--porcelain=v1")
}

// Undoing a rebase carries uncommitted work over a hard reset; what was staged
// must come back staged.
func TestUndoingARebaseKeepsStagedFilesStaged(t *testing.T) {
	for _, level := range []SafetyLevel{SafetyOff, SafetyEssential} {
		dir, session := recoveryRepository(t)
		SetSafetyLevel(level)
		writeLines(t, dir, "both.txt", "1", "2", "3", "4", "5", "6", "7", "8")
		runGit(t, dir, "add", ".")
		runGit(t, dir, "commit", "-m", "both")
		runGit(t, dir, "checkout", "-b", "topic")
		writeLines(t, dir, "topic.txt", "topic")
		runGit(t, dir, "add", ".")
		runGit(t, dir, "commit", "-m", "topic")
		runGit(t, dir, "checkout", "main")
		writeLines(t, dir, "main.txt", "main")
		runGit(t, dir, "add", ".")
		runGit(t, dir, "commit", "-m", "main")
		runGit(t, dir, "checkout", "topic")
		writeLines(t, dir, "a.txt", "staged")
		writeLines(t, dir, "both.txt", "ONE", "2", "3", "4", "5", "6", "7", "8")
		runGit(t, dir, "add", ".")
		writeLines(t, dir, "both.txt", "ONE", "2", "3", "4", "5", "6", "7", "EIGHT")
		before := gitStatus(t, dir)
		if err := session.RebaseOntoBranch(context.Background(), "main"); err != nil {
			t.Fatal(err)
		}
		if got := gitStatus(t, dir); got != before {
			t.Fatalf("status after the rebase = %q, want %q", got, before)
		}
		if err := session.Undo(context.Background()); err != nil {
			t.Fatal(err)
		}
		if got := gitStatus(t, dir); got != before {
			t.Errorf("level %v: status after Undo = %q, want %q", level, got, before)
		}
		if left := nativeStashList(t, dir); left != "" {
			t.Errorf("a stash was left: %q", left)
		}
	}
}

// Git finds out only after writing the stash that a file edited again on the
// staged lines cannot give up its staged part. It is told before anything runs.
func TestStashStagedNamesFilesEditedAgain(t *testing.T) {
	dir, session := recoveryRepository(t)
	writeLines(t, dir, "apart.txt", "1", "2", "3", "4", "5", "6", "7", "8", "9")
	runGit(t, dir, "add", ".")
	runGit(t, dir, "commit", "-m", "apart")
	writeLines(t, dir, "a.txt", "staged")
	runGit(t, dir, "add", ".")
	writeLines(t, dir, "a.txt", "edited again")
	before := gitStatus(t, dir)
	var steps []ActionStep
	ctx := WithActionSteps(context.Background(), func(step ActionStep) { steps = append(steps, step) })
	var again *StagedEditedAgainError
	if err := session.StashStagedChanges(ctx, "work"); !errors.As(err, &again) || !slices.Equal(again.Paths, []string{"a.txt"}) {
		t.Fatalf("err = %v", err)
	}
	if len(steps) != 0 || gitStatus(t, dir) != before || nativeStashList(t, dir) != "" {
		t.Fatalf("something ran: steps %v, status %q", steps, gitStatus(t, dir))
	}
	// Edits elsewhere in the file are no obstacle.
	runGit(t, dir, "checkout", "HEAD", "--", "a.txt")
	writeLines(t, dir, "apart.txt", "ONE", "2", "3", "4", "5", "6", "7", "8", "9")
	runGit(t, dir, "add", ".")
	writeLines(t, dir, "apart.txt", "ONE", "2", "3", "4", "5", "6", "7", "8", "NINE")
	if err := session.StashStagedChanges(ctx, "work"); err != nil {
		t.Fatal(err)
	}
	if got, _ := os.ReadFile(filepath.Join(dir, "apart.txt")); string(got) != "1\n2\n3\n4\n5\n6\n7\n8\nNINE\n" {
		t.Fatalf("apart.txt = %q", got)
	}
	if !slices.Contains(steps, StepRecoveryPoint) || !slices.Contains(steps, StepVerify) {
		t.Fatalf("steps = %v", steps)
	}
}
