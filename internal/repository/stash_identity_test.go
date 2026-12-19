package repository

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLocateStashFollowsTheStashWhenTheListShifts(t *testing.T) {
	t.Parallel()
	dir, session := stashVariantRepository(t)
	runGit(t, dir, "stash", "push", "-m", "chosen")
	chosen := strings.TrimSpace(gitOutput(t, dir, "rev-parse", "refs/stash"))
	locator := session.(interface {
		LocateStash(context.Context, string) (int, error)
	})

	if err := os.WriteFile(filepath.Join(dir, "both.txt"), []byte("later\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	runGit(t, dir, "stash", "push", "-m", "made later")
	if index, err := locator.LocateStash(context.Background(), chosen); err != nil || index != 1 {
		t.Fatalf("index = %d, %v; want 1", index, err)
	}
	runGit(t, dir, "stash", "drop", "stash@{1}")
	if _, err := locator.LocateStash(context.Background(), chosen); err == nil {
		t.Fatal("a dropped stash was still located")
	}
}

func TestStashChangesReportsThatNothingWasSaved(t *testing.T) {
	t.Parallel()
	dir, session := newHistoryEditingSession(t)
	writeHistoryCommit(t, dir, "one.txt", "one\n", "add one")
	if err := os.WriteFile(filepath.Join(dir, "new.txt"), []byte("new\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	err := session.StashChanges(context.Background(), "nothing", false)
	if !errors.Is(err, ErrNothingStashed) {
		t.Fatalf("err = %v", err)
	}
	if err := session.StashChanges(context.Background(), "untracked", true); err != nil {
		t.Fatal(err)
	}
}
