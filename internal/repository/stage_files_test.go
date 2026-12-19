package repository

import (
	"context"
	"strings"
	"testing"
)

// StageFiles and UnstageFiles change the named files and no others, in one
// recorded index change that Undo takes back to the exact index.
func TestStageFilesAndUnstageFilesTouchOnlyTheNamedFiles(t *testing.T) {
	t.Parallel()
	dir, session := richWorkspace(t)
	ctx := context.Background()
	before := fullDigest(t, dir)
	files := snapshotFiles(t, session)

	named := []File{
		fileByPath(t, files, "b.txt"),
		fileByPath(t, files, "new.txt"),
		fileByPath(t, files, "del.txt"),
		fileByPath(t, files, "sp ace/ünï.txt"),
	}
	if err := session.StageFiles(ctx, named); err != nil {
		t.Fatal(err)
	}
	cached := gitOutput(t, dir, "-c", "core.quotepath=false", "diff", "--cached", "--name-only")
	for _, want := range []string{"b.txt", "new.txt", "del.txt", "sp ace/ünï.txt", "a.txt", "staged-new.txt"} {
		if !strings.Contains(cached, want) {
			t.Fatalf("%s is not staged after StageFiles: %q", want, cached)
		}
	}
	for _, left := range []string{"empty.txt", "bin.dat"} {
		if strings.Contains(cached, left) {
			t.Fatalf("%s was staged though it was not named: %q", left, cached)
		}
	}
	if err := session.UndoOperation(ctx, latestOfKind(t, session, OperationStage).ID); err != nil {
		t.Fatalf("undo StageFiles: %v", err)
	}
	if got := fullDigest(t, dir); got != before {
		t.Fatal("undo did not restore the starting index")
	}

	// Unstage one tracked file and one that was only added to the index.
	if err := session.UnstageFiles(ctx, []File{
		fileByPath(t, snapshotFiles(t, session), "a.txt"),
		fileByPath(t, snapshotFiles(t, session), "staged-new.txt"),
	}); err != nil {
		t.Fatal(err)
	}
	if cached := gitOutput(t, dir, "diff", "--cached", "--name-only"); strings.TrimSpace(cached) != "" {
		t.Fatalf("something is still staged after unstaging both: %q", cached)
	}
	if err := session.UndoOperation(ctx, latestOfKind(t, session, OperationUnstage).ID); err != nil {
		t.Fatalf("undo UnstageFiles: %v", err)
	}
	if got := fullDigest(t, dir); got != before {
		t.Fatal("undo did not bring the staged files back")
	}
	if err := session.StageFiles(ctx, nil); err != nil {
		t.Fatalf("staging no files: %v", err)
	}
}
