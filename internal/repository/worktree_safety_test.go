package repository

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// A name such as Next.js's [id].tsx is also a Git glob. An action on it must
// not reach the files the glob matches.
func TestActionsOnAGlobNameLeaveItsNeighboursAlone(t *testing.T) {
	t.Parallel()
	dir, session := recoveryRepository(t)
	ctx := context.Background()
	for _, name := range []string{"[x].txt", "x.txt"} {
		writeFile(t, filepath.Join(dir, name), "base\n")
	}
	runGit(t, dir, "add", "-A")
	runGit(t, dir, "commit", "-m", "two files")
	for _, name := range []string{"[x].txt", "x.txt"} {
		writeFile(t, filepath.Join(dir, name), "changed\n")
	}
	if err := session.Stage(ctx, fileByPath(t, snapshotFiles(t, session), "[x].txt")); err != nil {
		t.Fatal(err)
	}
	if got := gitOutput(t, dir, "diff", "--cached", "--name-only"); got != "[x].txt\n" {
		t.Fatalf("staged %q", got)
	}
	if err := session.Discard(ctx, fileByPath(t, snapshotFiles(t, session), "[x].txt")); err != nil {
		t.Fatal(err)
	}
	if got, err := os.ReadFile(filepath.Join(dir, "x.txt")); err != nil || string(got) != "changed\n" {
		t.Fatalf("x.txt = %q, %v", got, err)
	}
}

// Staged changes come back staged from a stash, also while other files are
// staged, which git's own --index refuses.
func TestPoppingAStashStagesWhatWasStaged(t *testing.T) {
	t.Parallel()
	dir, session := recoveryRepository(t)
	ctx := context.Background()
	writeFile(t, filepath.Join(dir, "other.txt"), "staged and kept\n")
	writeFile(t, filepath.Join(dir, "gone.txt"), "g\n")
	runGit(t, dir, "add", "-A")
	runGit(t, dir, "commit", "-m", "files")
	writeFile(t, filepath.Join(dir, "a.txt"), "staged\n")
	writeFile(t, filepath.Join(dir, "other.txt"), "staged elsewhere\n")
	runGit(t, dir, "add", "-A")
	writeFile(t, filepath.Join(dir, "a.txt"), "staged\nthen more\n")
	before := gitOutput(t, dir, "diff", "--cached") + gitOutput(t, dir, "diff")
	if err := session.StashSelectedFiles(ctx, "one", []File{fileByPath(t, snapshotFiles(t, session), "a.txt")}, true); err != nil {
		t.Fatal(err)
	}
	if err := session.ApplyStash(ctx, 0, true); err != nil {
		t.Fatal(err)
	}
	if after := gitOutput(t, dir, "diff", "--cached") + gitOutput(t, dir, "diff"); after != before {
		t.Fatalf("got:\n%s\nwant:\n%s", after, before)
	}

	// Git saves a stash of a staged deletion and then fails to clear it.
	runGit(t, dir, "rm", "-q", "gone.txt")
	if err := session.StashSelectedFiles(ctx, "gone", []File{fileByPath(t, snapshotFiles(t, session), "gone.txt")}, true); err != nil {
		t.Fatal(err)
	}
	if got, err := os.ReadFile(filepath.Join(dir, "gone.txt")); err != nil || string(got) != "g\n" {
		t.Fatalf("gone.txt = %q, %v", got, err)
	}
}

func TestStashAndUndoKeepIntentToAdd(t *testing.T) {
	t.Parallel()
	dir, session := recoveryRepository(t)
	ctx := context.Background()
	writeFile(t, filepath.Join(dir, "a.txt"), "changed\n")
	writeFile(t, filepath.Join(dir, "intent.txt"), "later\n")
	runGit(t, dir, "add", "-N", "intent.txt")
	before := gitOutput(t, dir, "status", "--porcelain")
	if err := session.StashSelectedFiles(ctx, "a", []File{fileByPath(t, snapshotFiles(t, session), "a.txt")}, true); err != nil {
		t.Fatal(err)
	}
	if got := gitOutput(t, dir, "status", "--porcelain"); got != " A intent.txt\n" {
		t.Fatalf("after the stash: %q", got)
	}
	if err := session.ApplyStash(ctx, 0, true); err != nil {
		t.Fatal(err)
	}
	if err := session.Stage(ctx, fileByPath(t, snapshotFiles(t, session), "intent.txt")); err != nil {
		t.Fatal(err)
	}
	undoLatest(t, session)
	if got := gitOutput(t, dir, "status", "--porcelain"); got != before {
		t.Fatalf("after undo: %q, want %q", got, before)
	}
}

// Git saves the entry first and then cannot take a staged change out of a file
// that was edited again. Nothing moved, so no entry is left behind.
func TestAFailedStagedStashLeavesNoEntry(t *testing.T) {
	t.Parallel()
	dir, session := recoveryRepository(t)
	writeFile(t, filepath.Join(dir, "new.txt"), "one\n")
	runGit(t, dir, "add", "new.txt")
	writeFile(t, filepath.Join(dir, "new.txt"), "two\n")
	before := gitOutput(t, dir, "status", "--porcelain")
	if err := session.StashStagedChanges(context.Background(), "s"); err == nil {
		t.Skip("this git takes the staged part out")
	}
	if got := gitOutput(t, dir, "status", "--porcelain"); got != before {
		t.Fatalf("status = %q, want %q", got, before)
	}
	if got := nativeStashList(t, dir); got != "" {
		t.Fatalf("stash left: %q", got)
	}
}

// A rebase leaves an empty .git/refs/rewritten, which once made a complete
// undo report that it had not reproduced the workspace.
func TestUndoingARewriteReportsSuccess(t *testing.T) {
	t.Parallel()
	dir, session := recoveryRepository(t)
	for _, text := range []string{"one\n", "two\n"} {
		writeFile(t, filepath.Join(dir, "a.txt"), text)
		runGit(t, dir, "commit", "-am", text)
	}
	head := gitOutput(t, dir, "rev-parse", "HEAD")
	fields := []string{strings.TrimSpace(gitOutput(t, dir, "rev-parse", "HEAD~1")), strings.TrimSpace(gitOutput(t, dir, "rev-parse", "HEAD~2"))}
	if err := session.RewordCommit(context.Background(), Commit{Hash: fields[0], ShortHash: fields[0][:7], Parents: fields[1:], Subject: "one"}, "reworded", ""); err != nil {
		t.Fatal(err)
	}
	undoLatest(t, session)
	if got := gitOutput(t, dir, "rev-parse", "HEAD"); got != head {
		t.Fatalf("HEAD = %s, want %s", got, head)
	}
}

func undoLatest(t *testing.T, session FullSession) {
	t.Helper()
	ctx := context.Background()
	records, err := session.Operations(ctx)
	if err != nil || len(records) == 0 {
		t.Fatalf("no journal record: %v", err)
	}
	latest := records[0]
	for _, record := range records {
		if record.Sequence > latest.Sequence {
			latest = record
		}
	}
	if err := session.UndoOperation(ctx, latest.ID); err != nil {
		t.Fatal(err)
	}
}

// Redo after an undone commit moves HEAD back without touching the work.
func TestRedoLeavesUncommittedWorkAlone(t *testing.T) {
	t.Parallel()
	dir, session := recoveryRepository(t)
	ctx := context.Background()
	writeFile(t, filepath.Join(dir, "new.txt"), "n\n")
	runGit(t, dir, "add", "new.txt")
	runGit(t, dir, "commit", "-m", "add new")
	head := gitOutput(t, dir, "rev-parse", "HEAD")
	writeFile(t, filepath.Join(dir, "a.txt"), "dirty\n")
	before := gitOutput(t, dir, "status", "--porcelain")
	if err := session.Undo(ctx); err != nil {
		t.Fatal(err)
	}
	if err := session.Redo(ctx); err != nil {
		t.Fatal(err)
	}
	if got := gitOutput(t, dir, "status", "--porcelain"); got != before || gitOutput(t, dir, "rev-parse", "HEAD") != head {
		t.Fatalf("status = %q, want %q", got, before)
	}

	// The undone file is unstaged and edited: redo must not write over it.
	if err := session.Undo(ctx); err != nil {
		t.Fatal(err)
	}
	runGit(t, dir, "reset", "-q")
	writeFile(t, filepath.Join(dir, "new.txt"), "edited after the undo\n")
	if err := session.Redo(ctx); err != nil {
		t.Fatal(err)
	}
	if got, err := os.ReadFile(filepath.Join(dir, "new.txt")); err != nil || string(got) != "edited after the undo\n" {
		t.Fatalf("new.txt = %q, %v", got, err)
	}
}
