package repository

import (
	"context"
	"strings"
	"testing"
)

// A discarded hunk is named for what it was in the Undo list, not as the
// selected lines of a line-level discard.
func TestDiscardingAHunkNamesItInTheUndoRecord(t *testing.T) {
	// The small per-file record is the one kept while the recovery journal is
	// off; another test may have left the journal on.
	previous := SafetyJournalEnabled()
	SetSafetyJournalEnabled(false)
	t.Cleanup(func() { SetSafetyJournalEnabled(previous) })
	dir, session := patchImportRepository(t)
	patchPath := makeImportPatch(t, dir, func() {
		writePatchImportFile(t, dir, "a.txt", []byte("one\nHUNK\nthree\n"))
	})
	text := readRequestedPatch(t, patchPath)
	runGit(t, dir, "checkout", "--", "a.txt")
	writePatchImportFile(t, dir, "a.txt", []byte("one\nHUNK\nthree\n"))
	request := PatchRequest{Text: text, Target: PatchWorktree, Reverse: true, Summary: "Discard hunk in a.txt"}
	preview, err := session.PreviewPatchRequest(context.Background(), request)
	if err != nil || !preview.Clean {
		t.Fatalf("preview = %#v, %v", preview, err)
	}
	if err := session.ApplyPatch(context.Background(), preview); err != nil {
		t.Fatal(err)
	}
	record := latestOfKind(t, session, OperationDiscardLines)
	if !strings.HasPrefix(record.Summary, "Discard hunk in") {
		t.Fatalf("the Undo record says %q, want it to name the hunk", record.Summary)
	}
}
