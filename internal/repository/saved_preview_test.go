package repository

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// A checkpoint is looked at, and gives back single files, as an entry of the
// journal does.
func TestPreviewOfACheckpoint(t *testing.T) {
	t.Parallel()
	dir, session := recoveryRepository(t)
	ctx := context.Background()
	writePreviewFile(t, dir, "b.txt", "b\n")
	runGit(t, dir, "add", "b.txt")
	runGit(t, dir, "commit", "-m", "b")
	writePreviewFile(t, dir, "a.txt", "staged\n")
	runGit(t, dir, "add", "a.txt")
	writePreviewFile(t, dir, "b.txt", "changed\n")
	writePreviewFile(t, dir, "notes.txt", "new\n")
	snapshot, err := session.CreateCheckpoint(ctx, "before lunch")
	if err != nil {
		t.Fatal(err)
	}
	previews := session.(OperationPreviewSession)
	read := func(changed ...string) OperationPreview {
		t.Helper()
		preview, err := previews.OperationPreview(ctx, snapshot.PreviewID(), OperationBefore, changed)
		if err != nil {
			t.Fatal(err)
		}
		return preview
	}
	preview := read("a.txt")
	if preview.Scope != PreviewWorkspace || preview.Missing || len(preview.Files) != 3 || preview.UndoBlocked != UndoBlockedOverlap ||
		preview.Point == "" || preview.Point != preview.HeadNow {
		t.Fatalf("preview = %+v", preview)
	}
	for name, group := range map[string]PreviewGroup{"a.txt": PreviewStaged, "b.txt": PreviewChanged, "notes.txt": PreviewUntracked} {
		if file := previewFile(t, preview, name); file.Group != group || file.State != PreviewSame {
			t.Errorf("%s = %+v", name, file)
		}
	}

	runGit(t, dir, "reset", "--hard")
	if err := os.Remove(filepath.Join(dir, "notes.txt")); err != nil {
		t.Fatal(err)
	}
	preview = read()
	notes := previewFile(t, preview, "notes.txt")
	if preview.UndoBlocked != "" || notes.State != PreviewDiffers {
		t.Fatalf("preview after the reset = %+v", preview)
	}
	text, err := previews.OperationFileText(ctx, snapshot.PreviewID(), OperationBefore, notes)
	if err != nil || text.Now != "" || text.Then != "new\n" {
		t.Fatalf("text = %+v, %v", text, err)
	}
	if err := previews.TakeBackOperationFiles(ctx, snapshot.PreviewID(), OperationBefore, []string{"notes.txt"}); err != nil {
		t.Fatal(err)
	}
	if data, _ := os.ReadFile(filepath.Join(dir, "notes.txt")); string(data) != "new\n" {
		t.Fatalf("notes.txt = %q", data)
	}
	if data, _ := os.ReadFile(filepath.Join(dir, "b.txt")); string(data) == "changed\n" {
		t.Fatal("a file that was not asked for came back")
	}
	if record := latestOperation(t, session); !strings.Contains(record.Summary, "before lunch") {
		t.Fatalf("entry = %q", record.Summary)
	}

	if err := session.DeleteWorkSnapshot(ctx, snapshot); err != nil {
		t.Fatal(err)
	}
	if _, err := previews.OperationPreview(ctx, snapshot.PreviewID(), OperationBefore, nil); err == nil {
		t.Fatal("a deleted checkpoint still has a preview")
	}
}

// A conflict kept before it was resolved shows its markers beside the result.
func TestPreviewOfAKeptConflict(t *testing.T) {
	t.Parallel()
	dir, session := recoveryRepository(t)
	ctx := context.Background()
	recovery := session.(FileRecoveryWorkflowSession)
	writePreviewFile(t, dir, "a.txt", "<<<<<<< ours\n")
	state, err := recovery.CaptureFileRecoveryState(ctx, "a.txt")
	if err != nil {
		t.Fatal(err)
	}
	record, err := recovery.ArchiveFileRecovery(ctx, FileRecoveryArchive{Path: "a.txt", After: state})
	if err != nil {
		t.Fatal(err)
	}
	writePreviewFile(t, dir, "a.txt", "resolved\n")
	if state, err = recovery.CaptureFileRecoveryState(ctx, "a.txt"); err != nil {
		t.Fatal(err)
	}
	if record, err = recovery.RecordFileRecoveryAfter(ctx, record.OperationID, state); err != nil {
		t.Fatal(err)
	}
	previews := session.(OperationPreviewSession)
	preview, err := previews.OperationPreview(ctx, record.PreviewID(), OperationBefore, nil)
	if err != nil {
		t.Fatal(err)
	}
	if preview.Scope != PreviewConflict || len(preview.Files) != 1 || preview.Files[0].State != PreviewDiffers || preview.UndoBlocked != "" {
		t.Fatalf("preview = %+v", preview)
	}
	text, err := previews.OperationFileText(ctx, record.PreviewID(), OperationBefore, preview.Files[0])
	if err != nil || text.Now != "resolved\n" || text.Then != "<<<<<<< ours\n" {
		t.Fatalf("text = %+v, %v", text, err)
	}
	writePreviewFile(t, dir, "a.txt", "resolved, and more\n")
	preview, err = previews.OperationPreview(ctx, record.PreviewID(), OperationBefore, nil)
	if err != nil || preview.UndoBlocked != UndoBlockedNewer || preview.Files[0].State != PreviewNewer {
		t.Fatalf("preview after more work = %+v, %v", preview, err)
	}
}
