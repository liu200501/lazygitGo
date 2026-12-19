package repository

import (
	"context"
	"os"
	"strings"
	"testing"
)

// A remote added without a fetch moves no ref. The quiet read reuses the last
// details while the refs are as they were, so it must still see the new remote.
func TestQuietSnapshotSeesARemoteAddedWithoutAFetch(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	runGit(t, dir, "init", "--initial-branch=main")
	runGit(t, dir, "config", "user.name", "Test")
	runGit(t, dir, "config", "user.email", "test@example.test")
	runGit(t, dir, "commit", "--allow-empty", "-m", "base")
	ctx := context.Background()
	session, err := openFullRepositorySessionForTest((Opener{}).Open(ctx, dir))
	if err != nil {
		t.Fatal(err)
	}
	quiet, ok := session.(interface {
		SnapshotQuiet(context.Context) (Snapshot, error)
	})
	if !ok {
		t.Fatalf("%T has no quiet read", session)
	}
	if first, err := quiet.SnapshotQuiet(ctx); err != nil || len(first.Remotes) != 0 {
		t.Fatalf("remotes = %+v, err = %v", first.Remotes, err)
	}
	runGit(t, dir, "remote", "add", "later", dir)
	next, err := quiet.SnapshotQuiet(ctx)
	if err != nil || len(next.Remotes) != 1 || next.Remotes[0].Name != "later" {
		t.Fatalf("remotes after the add = %+v, err = %v", next.Remotes, err)
	}
}

// Renaming a stash keeps its commit and so moves no ref; the quiet read must
// still show the new name.
func TestQuietSnapshotSeesARenamedStash(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	runGit(t, dir, "init", "--initial-branch=main")
	runGit(t, dir, "config", "user.name", "Test")
	runGit(t, dir, "config", "user.email", "test@example.test")
	runGit(t, dir, "commit", "--allow-empty", "-m", "base")
	if err := os.WriteFile(dir+"/a.txt", []byte("one"), 0o644); err != nil {
		t.Fatal(err)
	}
	runGit(t, dir, "add", "a.txt")
	runGit(t, dir, "commit", "-m", "a")
	if err := os.WriteFile(dir+"/a.txt", []byte("two"), 0o644); err != nil {
		t.Fatal(err)
	}
	runGit(t, dir, "stash", "push", "-m", "before")
	ctx := context.Background()
	session, err := openFullRepositorySessionForTest((Opener{}).Open(ctx, dir))
	if err != nil {
		t.Fatal(err)
	}
	quiet := session.(interface {
		SnapshotQuiet(context.Context) (Snapshot, error)
	})
	if first, err := quiet.SnapshotQuiet(ctx); err != nil || len(first.Stashes) != 1 {
		t.Fatalf("stashes = %+v, err = %v", first.Stashes, err)
	}
	if err := session.(interface {
		RenameStash(context.Context, int, string) error
	}).RenameStash(ctx, 0, "after"); err != nil {
		t.Fatal(err)
	}
	next, err := quiet.SnapshotQuiet(ctx)
	if err != nil || len(next.Stashes) != 1 || !strings.Contains(next.Stashes[0].Name, "after") {
		t.Fatalf("stashes after the rename = %+v, err = %v", next.Stashes, err)
	}
}
