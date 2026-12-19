package app

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

func rowsInSection(rows []changeRow, merge, staged bool) []changeRow {
	var out []changeRow
	for _, row := range rows {
		if row.isFile() && row.merge == merge && row.staged == staged {
			out = append(out, row)
		}
	}
	return out
}

// A file resolved to HEAD's own content leaves Git's status and the list. Nothing
// of the user's work may be lost: the original conflict is restorable byte for
// byte, and untracked work survives an Abort.
func TestRealAppUseCurrentLeavesMergeChangesAndNothingIsLost(t *testing.T) {
	dir, session := newAddAddConflict(t)
	path := "conflict.txt"
	originalFile := readRecoveryFile(t, dir, path)
	originalIndex := runGitIn(t, dir, "ls-files", "--stage", "-z", "--", path)
	untracked := filepath.Join(dir, "abort-should-keep-untracked.txt")
	if err := os.WriteFile(untracked, []byte("mine\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	h := newFileRecoveryApp(t, dir, session)
	h.app.confirm = nil
	if err := h.tester.Click("Use current " + path); err != nil {
		t.Fatalf("Use current: %v; texts=%q", err, h.texts())
	}
	h.confirmAttentionForTest(t)
	h.waitFor(t, "Use current finished", func() bool {
		return !h.app.actionBusy && h.app.actionError == "" && !hasConflictedFiles(h.app.snapshot.Files)
	})
	h.refresh()

	// The status no longer lists the path, and the list does not either: a
	// resolved file leaves Merge Changes.
	for _, file := range h.app.snapshot.Files {
		if file.Path == path {
			t.Fatalf("Use current == HEAD should leave Git's status, got %#v", file)
		}
	}
	if got := rowsInSection(h.app.changeRows, true, false); len(got) != 0 {
		t.Fatalf("a resolved file is still listed under Merge Changes: %#v", got)
	}
	if got := readRecoveryFile(t, dir, path); !bytes.Equal(got, []byte("current\n")) {
		t.Fatalf("worktree = %q", got)
	}

	// Undo: restore the original unresolved conflict.
	record := onlyRecoveryRecord(t, session)
	if err := session.(repository.FileRecoverySession).RestoreFileRecovery(context.Background(), record.OperationID); err != nil {
		t.Fatalf("restore: %v", err)
	}
	if got := readRecoveryFile(t, dir, path); !bytes.Equal(got, originalFile) {
		t.Fatalf("restored bytes = %q, want %q", got, originalFile)
	}
	if got := runGitIn(t, dir, "ls-files", "--stage", "-z", "--", path); got != originalIndex {
		t.Fatalf("restored index = %q, want %q", got, originalIndex)
	}
	snapshot, err := session.Snapshot(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	h.app.snapshot = snapshot
	rows := h.app.changeRowsFrom(snapshot.Files)
	if got := rowsInSection(rows, true, false); len(got) != 1 || !got[0].file.HasMergeConflicts {
		t.Fatalf("restored conflict is not offered for resolution again: %#v", got)
	}

	// Abort ends the operation; untracked work stays.
	runGitIn(t, dir, "merge", "--abort")
	snapshot, err = session.Snapshot(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	h.app.snapshot = snapshot
	if got := readRecoveryFile(t, dir, "abort-should-keep-untracked.txt"); string(got) != "mine\n" {
		t.Fatalf("untracked work lost: %q", got)
	}
}

// Mark resolved stages the file exactly as it is, markers and all: nothing is
// rewritten, the file is staged and leaves Merge Changes, and the original conflict can be restored.
func TestRealAppMarkResolvedKeepsBytesStagesAndStaysUndoable(t *testing.T) {
	dir, session := newAddAddConflict(t)
	path := "conflict.txt"
	originalFile := readRecoveryFile(t, dir, path)
	originalIndex := runGitIn(t, dir, "ls-files", "--stage", "-z", "--", path)

	h := newFileRecoveryApp(t, dir, session)
	h.app.confirm = nil
	if err := h.tester.Click("Mark resolved " + path); err != nil {
		t.Fatalf("Mark resolved: %v; texts=%q", err, h.texts())
	}
	h.waitFor(t, "Mark resolved finished", func() bool {
		return !h.app.actionBusy && h.app.actionError == "" && !hasConflictedFiles(h.app.snapshot.Files)
	})
	h.refresh()

	if got := readRecoveryFile(t, dir, path); !bytes.Equal(got, originalFile) {
		t.Fatalf("Mark resolved rewrote the file: %q", got)
	}
	if got := rowsInSection(h.app.changeRows, true, false); len(got) != 0 {
		t.Fatalf("the resolved file is still under Merge Changes: %#v", got)
	}
	staged := rowsInSection(h.app.changeRows, false, true)
	if len(staged) != 1 || staged[0].file.Path != path {
		t.Fatalf("file did not reach Staged Changes: %#v", h.app.changeRows)
	}

	record := onlyRecoveryRecord(t, session)
	if err := session.(repository.FileRecoverySession).RestoreFileRecovery(context.Background(), record.OperationID); err != nil {
		t.Fatalf("restore: %v", err)
	}
	if got := readRecoveryFile(t, dir, path); !bytes.Equal(got, originalFile) {
		t.Fatalf("restored bytes = %q", got)
	}
	if got := runGitIn(t, dir, "ls-files", "--stage", "-z", "--", path); got != originalIndex {
		t.Fatalf("restored index = %q, want %q", got, originalIndex)
	}
}

// Use incoming replaces the file with the other side. The original must stay
// recoverable, the result is staged, and the file leaves Merge Changes.
func TestRealAppUseIncomingStagesAndLeavesMergeChanges(t *testing.T) {
	dir, session := newAddAddConflict(t)
	path := "conflict.txt"
	originalFile := readRecoveryFile(t, dir, path)

	h := newFileRecoveryApp(t, dir, session)
	h.app.confirm = nil
	if err := h.tester.Click("Use incoming " + path); err != nil {
		t.Fatalf("Use incoming: %v; texts=%q", err, h.texts())
	}
	h.confirmAttentionForTest(t)
	h.waitFor(t, "Use incoming finished", func() bool {
		return !h.app.actionBusy && h.app.actionError == "" && !hasConflictedFiles(h.app.snapshot.Files)
	})
	h.refresh()

	if got := readRecoveryFile(t, dir, path); !bytes.Equal(got, []byte("incoming\n")) {
		t.Fatalf("Use incoming wrote %q", got)
	}
	if got := rowsInSection(h.app.changeRows, true, false); len(got) != 0 {
		t.Fatalf("the resolved file is still under Merge Changes: %#v", got)
	}
	if staged := rowsInSection(h.app.changeRows, false, true); len(staged) != 1 {
		t.Fatalf("incoming result is not staged: %#v", h.app.changeRows)
	}
	record := onlyRecoveryRecord(t, session)
	if err := session.(repository.FileRecoverySession).RestoreFileRecovery(context.Background(), record.OperationID); err != nil {
		t.Fatalf("restore: %v", err)
	}
	if got := readRecoveryFile(t, dir, path); !bytes.Equal(got, originalFile) {
		t.Fatalf("restored bytes = %q", got)
	}
}
