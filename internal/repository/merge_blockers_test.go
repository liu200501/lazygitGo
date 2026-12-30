package repository

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func TestPreviewMergeReportsWhatGitWouldRefuseToOverwrite(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	dir, session := mergeMethodFixture(t)
	write := func(name, text string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	// An untracked file where the branch adds one, and an unrelated one.
	write("topic.txt", "mine\n")
	write("unrelated.txt", "x\n")

	preview, err := session.PreviewMerge(ctx, "topic")
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(preview.Untracked, []string{"topic.txt"}) || len(preview.LocalChanges) != 0 {
		t.Fatalf("fast-forward preview = %+v", preview)
	}

	// Once the branches diverge the same file is still reported, through the
	// in-memory merge result.
	if err := os.Remove(filepath.Join(dir, "topic.txt")); err != nil {
		t.Fatal(err)
	}
	commitFileForTest(t, dir, "main-only.txt", "main\n", "main work")
	write("topic.txt", "mine\n")
	preview, err = session.PreviewMerge(ctx, "topic")
	if err != nil {
		t.Fatal(err)
	}
	if preview.FastForward || !slices.Equal(preview.Untracked, []string{"topic.txt"}) {
		t.Fatalf("diverged preview = %+v", preview)
	}
}

func TestPreviewMergeStopsWhenCancelled(t *testing.T) {
	t.Parallel()
	_, session := mergeMethodFixture(t)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := session.PreviewMerge(ctx, "topic"); err == nil {
		t.Fatal("a cancelled preview must not report a result")
	}
}

func TestCleanPreviewListsUntrackedAndStopsWhenCancelled(t *testing.T) {
	t.Parallel()
	dir, session := mergeMethodFixture(t)
	if err := os.WriteFile(filepath.Join(dir, "scratch.txt"), []byte("x\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	paths, err := session.CleanPreview(context.Background(), false)
	if err != nil || !slices.Equal(paths, []string{"scratch.txt"}) {
		t.Fatalf("paths = %v, err = %v", paths, err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := session.CleanPreview(ctx, false); err == nil {
		t.Fatal("a cancelled preview must not report a result")
	}
}
