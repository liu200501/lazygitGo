package repository

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func journalCounts(t *testing.T, session FullSession) (operations, snapshots int) {
	t.Helper()
	records, err := session.Operations(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	points, err := session.WorkSnapshots(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	return len(records), len(points)
}

// At the essential level, stashing, applying and dropping a stash and deleting
// a branch take no recovery point and add no journal entry. Discarding whole
// files copies just those files.
func TestEssentialJournalRecordsOnlyDiscardsAmongStashAndBranchActions(t *testing.T) {
	dir, session := recoveryRepository(t)
	SetSafetyJournalEnabled(false)
	ctx := context.Background()

	if err := os.WriteFile(filepath.Join(dir, "note.txt"), []byte("note\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := session.StashSelectedFiles(ctx, "off", []File{{Path: "note.txt", Unstaged: true}}, false); err != nil {
		t.Fatalf("stash with the journal off: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "note.txt")); !os.IsNotExist(err) {
		t.Fatalf("the stash did not take the file: %v", err)
	}
	if err := session.ApplyStash(ctx, 0, false); err != nil {
		t.Fatalf("apply with the journal off: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "note.txt")); err != nil {
		t.Fatalf("apply did not restore the file: %v", err)
	}
	if err := session.Discard(ctx, File{Path: "note.txt", Unstaged: true}); err != nil {
		t.Fatalf("discard with the journal off: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "note.txt")); !os.IsNotExist(err) {
		t.Fatalf("discard left the file: %v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, "a.txt"), []byte("edited\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := session.DiscardFiles(ctx, []File{{Path: "a.txt", Tracked: true, Unstaged: true}}); err != nil {
		t.Fatalf("discard files with the journal off: %v", err)
	}
	if content, _ := os.ReadFile(filepath.Join(dir, "a.txt")); string(content) != "base\n" {
		t.Fatalf("discard files did not restore the tracked file: %q", content)
	}
	if err := session.DropStash(ctx, 0); err != nil {
		t.Fatalf("drop stash with the journal off: %v", err)
	}
	if out := gitOutput(t, dir, "stash", "list"); out != "" {
		t.Fatalf("the stash was not dropped: %q", out)
	}
	runGit(t, dir, "branch", "topic")
	if err := session.DeleteBranch(ctx, "topic", false); err != nil {
		t.Fatalf("delete branch with the journal off: %v", err)
	}
	if out := gitOutput(t, dir, "branch", "--list", "topic"); out != "" {
		t.Fatalf("the branch was not deleted: %q", out)
	}
	records, err := session.Operations(ctx)
	if err != nil {
		t.Fatal(err)
	}
	// The two discards keep a copy of the files they took, and nothing else does.
	for _, record := range records {
		if record.Kind != OperationDiscard || record.PathsCopy == "" || record.Snapshot != nil {
			t.Fatalf("an action was recorded, or took a recovery point: %#v", record)
		}
	}
	if len(records) != 2 {
		t.Fatalf("%d entries for two discards: %#v", len(records), records)
	}
}

// With it on, the same actions are recorded, so turning it off is the only
// thing that removes the safety net.
func TestActionsKeepRecoveryPointsWhileTheSafetyJournalIsOn(t *testing.T) {
	SetSafetyJournalEnabled(true)
	t.Cleanup(func() { SetSafetyJournalEnabled(false) })
	dir, session := recoveryRepository(t)
	ctx := context.Background()
	if err := os.WriteFile(filepath.Join(dir, "note.txt"), []byte("note\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := session.Discard(ctx, File{Path: "note.txt", Unstaged: true}); err != nil {
		t.Fatal(err)
	}
	if operations, snapshots := journalCounts(t, session); operations == 0 || snapshots == 0 {
		t.Fatalf("a discard with the journal on recorded %d entries and %d recovery points", operations, snapshots)
	}
}

// Commit, amend and stash lose nothing Git does not keep, so with the journal
// off they read no workspace for a recovery point and add no entry. Discarding
// selected lines saves only the file it rewrites and can still be undone.
func TestCheapActionsTakeNoWorkspaceRecoveryPointWhileTheSafetyJournalIsOff(t *testing.T) {
	dir, session := recoveryRepository(t)
	SetSafetyJournalEnabled(false)
	ctx := context.Background()
	write := func(content string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, "a.txt"), []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	unrecorded := func(action string) {
		t.Helper()
		if refs := gitOutput(t, dir, "for-each-ref", "refs/lazygitgo"); refs != "" {
			t.Fatalf("%s left recovery refs: %s", action, refs)
		}
		if records, err := session.Operations(ctx); err != nil || len(records) != 0 {
			t.Fatalf("%s was recorded: %#v, %v", action, records, err)
		}
	}
	write("committed\n")
	runGit(t, dir, "add", "a.txt")
	if err := session.Commit(ctx, "plain commit", "", false); err != nil {
		t.Fatal(err)
	}
	unrecorded("commit")
	if err := session.Commit(ctx, "amended", "", true); err != nil {
		t.Fatal(err)
	}
	unrecorded("amend")
	if err := session.Undo(ctx); err != nil {
		t.Fatalf("reflog undo of the amend: %v", err)
	}
	if subject := strings.TrimSpace(gitOutput(t, dir, "log", "-1", "--format=%s")); subject != "plain commit" {
		t.Fatalf("undo left %q at HEAD", subject)
	}
	write("stashed\n")
	if err := session.StashChanges(ctx, "off", false); err != nil {
		t.Fatal(err)
	}
	unrecorded("stash")

	write("edited\n")
	patch := gitOutput(t, dir, "diff", "--", "a.txt")
	if err := session.ApplyWorkingTreePatch(ctx, patch, true); err != nil {
		t.Fatal(err)
	}
	if refs := gitOutput(t, dir, "for-each-ref", "refs/lazygitgo"); refs != "" {
		t.Fatalf("discarding lines left recovery refs: %s", refs)
	}
	record := onlyOperation(t, session)
	if record.Kind != OperationDiscardLines || !record.CanUndo() {
		t.Fatalf("discarding lines cannot be undone: %#v", record)
	}
	if err := session.UndoOperation(ctx, record.ID); err != nil {
		t.Fatal(err)
	}
	if content, _ := os.ReadFile(filepath.Join(dir, "a.txt")); string(content) != "edited\n" {
		t.Fatalf("undo did not bring the lines back: %q", content)
	}
}
