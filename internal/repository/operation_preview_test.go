package repository

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func previewFile(t *testing.T, preview OperationPreview, name string) PreviewFile {
	t.Helper()
	for _, file := range preview.Files {
		if file.Path == name {
			return file
		}
	}
	t.Fatalf("%s is not in the preview: %+v", name, preview.Files)
	return PreviewFile{}
}

func writePreviewFile(t *testing.T, dir, name, text string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

func latestOperation(t *testing.T, session FullSession) OperationRecord {
	t.Helper()
	records, err := session.Operations(context.Background())
	if err != nil || len(records) == 0 {
		t.Fatalf("no journal entry: %v", err)
	}
	return records[0]
}

// A hard reset can be looked at before it is undone: the commits it left
// behind, and every kind of change it threw away.
func TestPreviewShowsWhatAHardResetThrewAway(t *testing.T) {
	t.Parallel()
	dir, session := recoveryRepository(t)
	// Line ends that Git converts are no changes of the user's.
	runGit(t, dir, "config", "core.autocrlf", "true")
	base := strings.TrimSpace(gitOutput(t, dir, "rev-parse", "HEAD"))
	writePreviewFile(t, dir, "plain.txt", "one\r\ntwo\r\n")
	writePreviewFile(t, dir, "b.txt", "b\r\n")
	runGit(t, dir, "add", ".")
	runGit(t, dir, "commit", "-m", "second commit")
	writePreviewFile(t, dir, "a.txt", "staged\r\n")
	runGit(t, dir, "add", "a.txt")
	writePreviewFile(t, dir, "b.txt", "changed\r\n")
	writePreviewFile(t, dir, "notes.txt", "new\r\n")

	ctx := context.Background()
	if err := session.ResetToCommit(ctx, Commit{Hash: base, ShortHash: base[:7]}, ResetHard); err != nil {
		t.Fatal(err)
	}
	record := latestOperation(t, session)
	previews := session.(OperationPreviewSession)
	preview, err := previews.OperationPreview(ctx, record.ID, OperationBefore, nil)
	if err != nil {
		t.Fatal(err)
	}
	if preview.Scope != PreviewWorkspace || preview.Regained != 1 || preview.Beyond != 0 || len(preview.Commits) != 1 ||
		!strings.HasSuffix(preview.Commits[0], "second commit") || preview.UndoBlocked != "" {
		t.Fatalf("preview = %+v", preview)
	}
	if len(preview.Files) != 3 {
		t.Fatalf("files = %+v", preview.Files)
	}
	for name, group := range map[string]PreviewGroup{"a.txt": PreviewStaged, "b.txt": PreviewChanged, "notes.txt": PreviewUntracked} {
		if file := previewFile(t, preview, name); file.Group != group {
			t.Errorf("%s is in group %d, want %d", name, file.Group, group)
		}
	}
	if file := previewFile(t, preview, "notes.txt"); file.State != PreviewSame {
		t.Errorf("a reset leaves an untracked file, but its state is %d", file.State)
	}
	text, err := previews.OperationFileText(ctx, record.ID, OperationBefore, previewFile(t, preview, "a.txt"))
	if err != nil || text.Then != "staged\r\n" || text.Now == text.Then {
		t.Fatalf("text = %+v, %v", text, err)
	}
	// What the reset left is clean, whatever the line ends on disk.
	after, err := previews.OperationPreview(ctx, record.ID, OperationAfter, nil)
	if err != nil || after.Head != base || len(after.Files) != 1 || after.Files[0].Path != "notes.txt" {
		t.Fatalf("after = %+v, %v", after, err)
	}

	// New work stops the undo of everything, and one file can still be had.
	writePreviewFile(t, dir, "a.txt", "newer\r\n")
	preview, err = previews.OperationPreview(ctx, record.ID, OperationBefore, []string{"a.txt"})
	if err != nil || preview.UndoBlocked != UndoBlockedNewer || previewFile(t, preview, "a.txt").State != PreviewNewer {
		t.Fatalf("preview after new work = %+v, %v", preview, err)
	}
	if err := previews.TakeBackOperationFiles(ctx, record.ID, OperationBefore, []string{"a.txt"}); err != nil {
		t.Fatal(err)
	}
	if got := string(readFileForTest(t, dir, "a.txt")); got != "staged\r\n" {
		t.Fatalf("a.txt = %q", got)
	}
	if head := strings.TrimSpace(gitOutput(t, dir, "rev-parse", "HEAD")); head != base {
		t.Fatal("taking a file back moved HEAD")
	}
	// Taking back is recorded too, so the newer text is not lost.
	if err := session.UndoOperation(ctx, latestOperation(t, session).ID); err != nil {
		t.Fatal(err)
	}
	if got := string(readFileForTest(t, dir, "a.txt")); got != "newer\r\n" {
		t.Fatalf("undo of taking back left %q", got)
	}
}

func readFileForTest(t *testing.T, dir, name string) []byte {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(dir, name))
	if err != nil {
		t.Fatal(err)
	}
	return data
}

// A staging entry shows the index alone, and gives back only that.
func TestPreviewOfStagingTakesBackTheIndexOnly(t *testing.T) {
	t.Parallel()
	dir, session := recoveryRepository(t)
	writePreviewFile(t, dir, "a.txt", "work\n")
	ctx := context.Background()
	if err := session.StageAll(ctx); err != nil {
		t.Fatal(err)
	}
	record := latestOperation(t, session)
	if err := session.UnstageAll(ctx); err != nil {
		t.Fatal(err)
	}
	writePreviewFile(t, dir, "a.txt", "later\n")
	previews := session.(OperationPreviewSession)
	preview, err := previews.OperationPreview(ctx, record.ID, OperationAfter, nil)
	if err != nil {
		t.Fatal(err)
	}
	file := previewFile(t, preview, "a.txt")
	if preview.Scope != PreviewIndex || file.Group != PreviewStaged || file.State != PreviewDiffers || preview.UndoBlocked == "" {
		t.Fatalf("preview = %+v", preview)
	}
	text, err := previews.OperationFileText(ctx, record.ID, OperationAfter, file)
	if err != nil || text.Now != "base\n" || text.Then != "work\n" {
		t.Fatalf("text = %+v, %v", text, err)
	}
	if err := previews.TakeBackOperationFiles(ctx, record.ID, OperationAfter, []string{"a.txt"}); err != nil {
		t.Fatal(err)
	}
	if got := gitOutput(t, dir, "show", ":a.txt"); strings.TrimSpace(got) != "work" {
		t.Fatalf("staged = %q", got)
	}
	if got := string(readFileForTest(t, dir, "a.txt")); got != "later\n" {
		t.Fatalf("the file on disk became %q", got)
	}
}
