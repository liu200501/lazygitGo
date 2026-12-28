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

// remoteAhead gives a repository whose remote has changed shared.txt and added
// new.txt since.
func remoteAhead(t *testing.T) (string, FullSession) {
	t.Helper()
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	t.Setenv("GIT_CONFIG_SYSTEM", os.DevNull)
	dir, session := newHistoryEditingSession(t)
	writeHistoryCommit(t, dir, "shared.txt", "one\n2\n3\n4\n5\n6\n7\n8\nlast\n", "base")
	remote := filepath.Join(t.TempDir(), "remote.git")
	runGit(t, dir, "init", "--bare", remote)
	runGit(t, dir, "remote", "add", "origin", remote)
	if err := session.Push(context.Background()); err != nil {
		t.Fatal(err)
	}
	other := filepath.Join(t.TempDir(), "other")
	runGit(t, dir, "clone", "--branch", "main", remote, other)
	runGit(t, other, "config", "user.name", "Remote Test")
	runGit(t, other, "config", "user.email", "remote@example.com")
	writeHistoryCommit(t, other, "shared.txt", "remote\n2\n3\n4\n5\n6\n7\n8\nlast\n", "remote edit")
	writeHistoryCommit(t, other, "new.txt", "remote\n", "remote file")
	runGit(t, other, "push", "origin", "main")
	return dir, session
}

func writeWork(t *testing.T, dir, name, text string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestPullOverUncommittedChangesNamesThemAndCanSetThemAside(t *testing.T) {
	for _, strategy := range []PullStrategy{pullConfigured, PullMerge, PullRebase} {
		dir, session := remoteAhead(t)
		ctx := context.Background()
		writeWork(t, dir, "shared.txt", "one\n2\n3\n4\n5\n6\n7\n8\nmine\n")
		var err error
		if strategy == pullConfigured {
			err = session.Pull(ctx)
		} else {
			err = session.PullWithStrategy(ctx, strategy)
		}
		blocked, ok := AsPullBlocked(err)
		if !ok || blocked.Strategy != strategy {
			t.Fatalf("strategy %d: %v", strategy, err)
		}
		if strategy != PullRebase && !slices.Equal(blocked.Local, []string{"shared.txt"}) {
			t.Fatalf("strategy %d names %q", strategy, blocked.Local)
		}
		kept, err := session.(PullAutostashSession).PullWithAutostash(ctx, strategy)
		if err != nil || kept {
			t.Fatalf("strategy %d: kept %v, %v", strategy, kept, err)
		}
		got, _ := os.ReadFile(filepath.Join(dir, "shared.txt"))
		if string(got) != "remote\n2\n3\n4\n5\n6\n7\n8\nmine\n" {
			t.Fatalf("strategy %d: shared.txt = %q", strategy, got)
		}
		if stash := gitOutput(t, dir, "stash", "list"); stash != "" {
			t.Fatalf("strategy %d left a stash: %s", strategy, stash)
		}
	}
}

func TestPullKeepsTheStashWhenChangesConflict(t *testing.T) {
	dir, session := remoteAhead(t)
	writeWork(t, dir, "shared.txt", "mine\n2\n3\n4\n5\n6\n7\n8\nlast\n")
	kept, err := session.(PullAutostashSession).PullWithAutostash(context.Background(), pullConfigured)
	if err != nil || !kept {
		t.Fatalf("kept %v, %v", kept, err)
	}
	if stash := gitOutput(t, dir, "stash", "list"); strings.Count(stash, "\n") != 1 {
		t.Fatalf("stash = %q", stash)
	}
	if show := gitOutput(t, dir, "stash", "show", "-p"); !strings.Contains(show, "+mine") {
		t.Fatalf("the change is not in the stash: %s", show)
	}
}

func TestPullOverAnUntrackedFileNamesIt(t *testing.T) {
	dir, session := remoteAhead(t)
	writeWork(t, dir, "new.txt", "mine\n")
	blocked, ok := AsPullBlocked(session.Pull(context.Background()))
	if !ok || !slices.Equal(blocked.Untracked, []string{"new.txt"}) || len(blocked.Local) != 0 {
		t.Fatalf("blocked = %+v", blocked)
	}
	if got, _ := os.ReadFile(filepath.Join(dir, "new.txt")); string(got) != "mine\n" {
		t.Fatalf("new.txt = %q", got)
	}
}

func TestPullWithFastForwardOnlyStillOffersAChoice(t *testing.T) {
	dir, session, _, _ := newDivergedPullSession(t)
	runGit(t, dir, "config", "pull.ff", "only")
	if err := session.Pull(context.Background()); !errors.Is(err, ErrPullDiverged) {
		t.Fatalf("pull = %v, want ErrPullDiverged", err)
	}
	if err := session.PullWithStrategy(context.Background(), PullMerge); err != nil {
		t.Fatalf("the merge it offers: %v", err)
	}
}
