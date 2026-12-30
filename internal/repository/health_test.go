package repository

import (
	"bytes"
	"context"
	"math/rand"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func TestHealthOfATidyRepository(t *testing.T) {
	_, session := performanceTestRepository(t)
	health, err := session.Health(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(health.Failed) != 0 || health.Space.LooseObjects == 0 || health.Space.Untidy() || health.Remotes || health.OldStashes != 0 ||
		health.UnpushedCommits != 0 || len(health.MissingWorktrees)+len(health.GoneBranches)+len(health.UnpushedBranches) != 0 {
		t.Fatalf("health = %+v", health)
	}
	files, err := session.LargeFiles(context.Background())
	if err != nil || len(files) != 0 {
		t.Fatalf("large files = %v, %v", files, err)
	}
}

func TestHealthFindsWhatIsLeftBehind(t *testing.T) {
	ctx := context.Background()
	dir, session := performanceTestRepository(t)
	remote := t.TempDir()
	runGit(t, remote, "init", "--bare")
	runGit(t, dir, "remote", "add", "origin", remote)
	runGit(t, dir, "checkout", "-b", "gone")
	runGit(t, dir, "push", "-u", "origin", "main", "gone")
	runGit(t, dir, "push", "origin", "--delete", "gone")
	runGit(t, dir, "checkout", "-b", "local", "main")
	runGit(t, dir, "commit", "--allow-empty", "-m", "only here")
	runGit(t, dir, "commit", "--allow-empty", "-m", "and here")

	tree := filepath.Join(t.TempDir(), "tree")
	runGit(t, dir, "worktree", "add", "-b", "lost", tree, "main")
	if err := os.RemoveAll(tree); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "a.txt"), []byte("stashed\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("GIT_COMMITTER_DATE", "2020-01-02T03:04:05Z")
	runGit(t, dir, "stash", "push")

	health, err := session.Health(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(health.GoneBranches, []string{"gone"}) {
		t.Errorf("gone branches = %q", health.GoneBranches)
	}
	if !health.Remotes || health.UnpushedCommits != 2 || !slices.Equal(health.UnpushedBranches, []string{"local"}) {
		t.Errorf("unpushed = %v %d %q", health.Remotes, health.UnpushedCommits, health.UnpushedBranches)
	}
	if len(health.MissingWorktrees) != 1 || filepath.Base(health.MissingWorktrees[0]) != "tree" {
		t.Errorf("missing worktrees = %q", health.MissingWorktrees)
	}
	if health.OldStashes != 1 || health.OldestStash.UTC().Year() != 2020 {
		t.Errorf("old stashes = %d, %v", health.OldStashes, health.OldestStash)
	}
}

func TestLargeFilesNamesEveryVersion(t *testing.T) {
	dir, session := performanceTestRepository(t)
	write := func(name string, size int, seed int64) {
		t.Helper()
		data := make([]byte, size)
		rand.New(rand.NewSource(seed)).Read(data)
		if err := os.WriteFile(filepath.Join(dir, name), data, 0o600); err != nil {
			t.Fatal(err)
		}
		runGit(t, dir, "add", name)
	}
	write("old name é.bin", largeFileSize+3, 1)
	write("small.bin", largeFileSize-1, 2)
	runGit(t, dir, "commit", "-m", "add")
	runGit(t, dir, "rm", "old name é.bin")
	write("now.bin", largeFileSize+2, 3)
	runGit(t, dir, "commit", "-m", "replace")
	write("never.bin", largeFileSize+1, 4)
	runGit(t, dir, "rm", "--cached", "never.bin")

	files, err := session.LargeFiles(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(files) != 3 {
		t.Fatalf("files = %+v", files)
	}
	for i, want := range []LargeFile{
		{Path: "old name é.bin", Size: largeFileSize + 3},
		{Path: "now.bin", Size: largeFileSize + 2, Current: true},
		{Size: largeFileSize + 1},
	} {
		got := files[i]
		if got.Path != want.Path || got.Size != want.Size || got.Current != want.Current || got.Stored == 0 {
			t.Errorf("file %d = %+v, want %+v", i, got, want)
		}
	}
}

func TestParseCountObjects(t *testing.T) {
	got := parseCountObjects("count: 7000\nsize: 3\nin-pack: 5\npacks: 2\nsize-pack: 4\nprune-packable: 0\ngarbage: 1\nsize-garbage: 1")
	want := RepositorySpace{LooseObjects: 7000, PackedObjects: 5, Packs: 2, Loose: 3 << 10, Packed: 4 << 10, Garbage: 1 << 10}
	if got != want || !got.Untidy() || got.Total() != 8<<10 {
		t.Fatalf("space = %+v, want %+v", got, want)
	}
}

func TestLineWriterJoinsPieces(t *testing.T) {
	var lines []string
	w := &lineWriter{end: '\n', line: func(line string) { lines = append(lines, line) }}
	text := []byte("one\ntwo words\n\nlast\n")
	for len(text) > 0 {
		n := min(3, len(text))
		_, _ = bytes.NewReader(text[:n]).WriteTo(w)
		text = text[n:]
	}
	if !slices.Equal(lines, []string{"one", "two words", "", "last"}) {
		t.Fatalf("lines = %q", lines)
	}
}
