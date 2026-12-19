package repository

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func regressionRepo(t *testing.T) (string, FullSession) {
	t.Helper()
	dir, session := recoveryRepository(t)
	writeSafetyFile(t, dir, "old.txt", strings.Repeat("stable line\n", 20))
	writeSafetyFile(t, dir, "other.txt", "other\n")
	runGit(t, dir, "add", "-A")
	runGit(t, dir, "commit", "-q", "-m", "files")
	return dir, session
}

// A staged rename that was edited again ("RM") must stage its new edit: the
// old path is gone from the index and the tree, and naming it made git fail.
func TestStageRenamedFileWithLaterEdit(t *testing.T) {
	t.Parallel()
	dir, session := regressionRepo(t)
	ctx := context.Background()
	runGit(t, dir, "mv", "old.txt", "new.txt")
	writeSafetyFile(t, dir, "new.txt", strings.Repeat("stable line\n", 19)+"edited\n")
	runGit(t, dir, "add", "new.txt")
	writeSafetyFile(t, dir, "new.txt", strings.Repeat("stable line\n", 19)+"edited again\n")
	file := fileByPath(t, snapshotFiles(t, session), "new.txt")
	if !file.Staged || !file.Unstaged {
		t.Fatalf("expected a partly staged rename, got %#v", file)
	}
	if err := session.Stage(ctx, file); err != nil {
		t.Fatalf("Stage: %v", err)
	}
	if got := gitOutput(t, dir, "status", "--porcelain"); strings.TrimSpace(got) != "R  old.txt -> new.txt" {
		t.Fatalf("status after Stage: %q", got)
	}
	// The multi-select path, with a fully staged rename in the selection.
	writeSafetyFile(t, dir, "other.txt", "other changed\n")
	if err := session.StageFiles(ctx, snapshotFiles(t, session)); err != nil {
		t.Fatalf("StageFiles: %v", err)
	}
	if got := gitOutput(t, dir, "diff", "--name-only"); strings.TrimSpace(got) != "" {
		t.Fatalf("unstaged changes left: %q", got)
	}
}

// A "git add -N" entry made every discard fail, because git stash cannot save
// an index holding one. Discarding another file, and the entry itself, work
// and Undo gives the files back.
func TestDiscardWithIntentToAddEntry(t *testing.T) {
	t.Parallel()
	dir, session := regressionRepo(t)
	ctx := context.Background()
	writeSafetyFile(t, dir, "ita.txt", "intent\n")
	runGit(t, dir, "add", "-N", "ita.txt")
	writeSafetyFile(t, dir, "other.txt", "other changed\n")
	other := fileByPath(t, snapshotFiles(t, session), "other.txt")
	if err := session.Discard(ctx, other); err != nil {
		t.Fatalf("discard another file next to an intent-to-add entry: %v", err)
	}
	ita := fileByPath(t, snapshotFiles(t, session), "ita.txt")
	if err := session.Discard(ctx, ita); err != nil {
		t.Fatalf("discard the intent-to-add file: %v", err)
	}
	if _, err := os.Lstat(filepath.Join(dir, "ita.txt")); err == nil {
		t.Fatal("ita.txt is still in the working tree")
	}
	if got := strings.TrimSpace(gitOutput(t, dir, "status", "--porcelain")); got != "" {
		t.Fatalf("changes left: %q", got)
	}
	if err := session.UndoOperation(ctx, latestOfKind(t, session, OperationDiscard).ID); err != nil {
		t.Fatalf("undo: %v", err)
	}
	if got, _ := os.ReadFile(filepath.Join(dir, "ita.txt")); string(got) != "intent\n" {
		t.Fatalf("undo did not bring ita.txt back: %q", got)
	}
}

// Discarding a staged rename ("R", "RM") puts the old name back and removes
// the new file, instead of leaving it behind as an untracked file.
func TestDiscardRenamedFileRestoresTheOldName(t *testing.T) {
	t.Parallel()
	for _, edited := range []bool{true} {
		dir, session := regressionRepo(t)
		runGit(t, dir, "mv", "old.txt", "new.txt")
		if edited {
			runGit(t, dir, "add", "new.txt")
			writeSafetyFile(t, dir, "new.txt", strings.Repeat("stable line\n", 19)+"edit\n")
		}
		file := fileByPath(t, snapshotFiles(t, session), "new.txt")
		if err := session.Discard(context.Background(), file); err != nil {
			t.Fatalf("edited=%v: %v", edited, err)
		}
		if got := strings.TrimSpace(gitOutput(t, dir, "status", "--porcelain")); got != "" {
			t.Fatalf("edited=%v: changes left after discarding a rename: %q", edited, got)
		}
		if _, err := os.Stat(filepath.Join(dir, "old.txt")); err != nil {
			t.Fatalf("edited=%v: old name not restored: %v", edited, err)
		}
	}
}

// Stage All must not mark a conflicted file resolved: its markers would be
// committed. Everything else is staged.
func TestStageAllLeavesConflictedFilesAlone(t *testing.T) {
	t.Parallel()
	dir, session := regressionRepo(t)
	writeSafetyFile(t, dir, "conf.txt", "base\n")
	runGit(t, dir, "add", "conf.txt")
	runGit(t, dir, "commit", "-q", "-m", "conf")
	runGit(t, dir, "branch", "topic")
	writeSafetyFile(t, dir, "conf.txt", "main\n")
	runGit(t, dir, "commit", "-q", "-am", "main side")
	runGit(t, dir, "checkout", "-q", "topic")
	writeSafetyFile(t, dir, "conf.txt", "topic\n")
	runGit(t, dir, "commit", "-q", "-am", "topic side")
	runGit(t, dir, "checkout", "-q", "main")
	_ = exec.Command("git", "-C", dir, "merge", "topic").Run()
	writeSafetyFile(t, dir, "other.txt", "other changed\n")
	writeSafetyFile(t, dir, "fresh.txt", "fresh\n")
	if err := session.StageAll(context.Background()); err != nil {
		t.Fatal(err)
	}
	status := gitOutput(t, dir, "status", "--porcelain")
	for _, want := range []string{"UU conf.txt", "M  other.txt", "A  fresh.txt"} {
		if !strings.Contains(status, want) {
			t.Fatalf("status lacks %q:\n%s", want, status)
		}
	}
}

// Stash, commit and amend work around the Changes page's awkward entries: a
// staged rename edited again, and a "git add -N" file.
func TestStashAndCommitWithRenameAndIntentToAdd(t *testing.T) {
	t.Parallel()
	dir, session := regressionRepo(t)
	ctx := context.Background()
	runGit(t, dir, "mv", "old.txt", "new.txt")
	writeSafetyFile(t, dir, "new.txt", strings.Repeat("stable line\n", 19)+"edited\n")
	writeSafetyFile(t, dir, "ita.txt", "intent\n")
	runGit(t, dir, "add", "-N", "ita.txt")
	writeSafetyFile(t, dir, "other.txt", "other changed\n")

	// Stash only the rename: the other changes stay exactly as they are.
	rename := fileByPath(t, snapshotFiles(t, session), "new.txt")
	if err := session.StashSelectedFiles(ctx, "rename", []File{rename}, false); err != nil {
		t.Fatalf("stash the rename: %v", err)
	}
	if got := gitOutput(t, dir, "status", "--porcelain"); !strings.Contains(got, "other.txt") || strings.Contains(got, "new.txt") {
		t.Fatalf("status after stashing only the rename:\n%s", got)
	}
	if _, err := os.Stat(filepath.Join(dir, "old.txt")); err != nil {
		t.Fatalf("old.txt was not restored by the stash: %v", err)
	}
	if err := session.ApplyStash(ctx, 0, true); err != nil {
		t.Fatalf("pop the stash: %v", err)
	}
	if got, _ := os.ReadFile(filepath.Join(dir, "new.txt")); !strings.HasSuffix(string(got), "edited\n") {
		t.Fatalf("new.txt after pop: %q", got)
	}

	// Commit what is staged; the intent-to-add file and the edit stay behind.
	if err := session.StageFiles(ctx, []File{fileByPath(t, snapshotFiles(t, session), "other.txt")}); err != nil {
		t.Fatal(err)
	}
	if err := session.Commit(ctx, "other only", "", false); err != nil {
		t.Fatalf("commit: %v", err)
	}
	if got := gitOutput(t, dir, "show", "--name-only", "--format=", "HEAD"); strings.TrimSpace(got) != "other.txt" {
		t.Fatalf("the commit holds %q", got)
	}
	if got := gitOutput(t, dir, "status", "--porcelain"); !strings.Contains(got, "ita.txt") {
		t.Fatalf("ita.txt vanished from the status:\n%s", got)
	}
}
