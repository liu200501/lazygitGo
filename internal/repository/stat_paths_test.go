package repository

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

// Counting again after a change to one file reads only that file's diff.
func TestStatPathsNarrowTheLineCounts(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	runGit(t, dir, "init", "--initial-branch=main")
	for _, name := range []string{"a.txt", "b.txt"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("one\n"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	session, err := openFullRepositorySessionForTest((Opener{}).Open(context.Background(), dir))
	if err != nil {
		t.Fatal(err)
	}
	if err := session.StageAll(context.Background()); err != nil {
		t.Fatal(err)
	}
	if err := session.Commit(context.Background(), "initial", "", false); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"a.txt", "b.txt"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("one\ntwo\n"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	reader := session.(OpeningFileStatsSession)
	opening, err := reader.OpeningSnapshot(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	filled, err := reader.OpeningFileStats(WithStatPaths(context.Background(), []string{"a.txt"}), opening.Files)
	if err != nil {
		t.Fatal(err)
	}
	for _, file := range filled {
		want := 0
		if file.Path == "a.txt" {
			want = 1
		}
		if file.LinesAdded != want {
			t.Errorf("%s counted %d added, want %d", file.Path, file.LinesAdded, want)
		}
	}
}
