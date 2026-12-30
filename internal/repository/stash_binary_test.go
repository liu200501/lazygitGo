package repository

import (
	"bytes"
	"context"
	"crypto/rand"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func randomBytes(n int) []byte {
	data := make([]byte, n)
	_, _ = rand.Read(data)
	return data
}

// git stash --staged cannot take staged binary files out of the tree ("cannot
// apply binary patch without full index line"); the stash is built from the
// index instead, for modified, added, deleted and renamed files alike.
func TestStashStagedTakesBinaryFilesAndEverythingElseStaged(t *testing.T) {
	dir := t.TempDir()
	runGit(t, dir, "init", "--initial-branch=main")
	write := func(name string, data []byte) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, name), data, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	modified, deleted, renamed := randomBytes(3000), randomBytes(2000), randomBytes(2500)
	write("mod.bin", modified)
	write("gone.bin", deleted)
	write("old.bin", renamed)
	write("t.txt", []byte("one\n"))
	write("keep.txt", []byte("stays\n"))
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
	// Staged: a changed binary, a new binary, a deleted one, a rename, a text change.
	write("mod.bin", randomBytes(3100))
	write("new.bin", randomBytes(1500))
	write("t.txt", []byte("two\n"))
	if err := os.Remove(filepath.Join(dir, "gone.bin")); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(filepath.Join(dir, "old.bin"), filepath.Join(dir, "renamed.bin")); err != nil {
		t.Fatal(err)
	}
	runGit(t, dir, "add", "-A")
	// An unstaged change in another file stays where it is.
	write("keep.txt", []byte("stays, and changed\n"))

	if err := session.(*gitSession).StashStagedChanges(context.Background(), "binary"); err != nil {
		t.Fatalf("stash failed: %v", err)
	}
	read := func(name string) []byte {
		data, _ := os.ReadFile(filepath.Join(dir, name))
		return data
	}
	if !bytes.Equal(read("gone.bin"), deleted) || !bytes.Equal(read("old.bin"), renamed) || string(read("t.txt")) != "one\n" {
		t.Fatal("the staged changes are still in the tree")
	}
	for _, name := range []string{"new.bin", "renamed.bin"} {
		if _, err := os.Stat(filepath.Join(dir, name)); !os.IsNotExist(err) {
			t.Fatalf("%s was not taken out of the tree", name)
		}
	}
	if string(read("keep.txt")) != "stays, and changed\n" {
		t.Fatalf("the unstaged change was touched: %q", read("keep.txt"))
	}
	status, _ := exec.Command("git", "-C", dir, "status", "--porcelain=v1").Output()
	if strings.TrimSpace(string(status)) != "M keep.txt" {
		t.Fatalf("status after the stash: %q", status)
	}
	// The stash holds all of it: popping puts it back.
	if out, err := exec.Command("git", "-C", dir, "stash", "pop", "--index").CombinedOutput(); err != nil {
		t.Fatalf("pop: %v: %s", err, out)
	}
	if _, err := os.Stat(filepath.Join(dir, "new.bin")); err != nil || string(read("t.txt")) != "two\n" {
		t.Fatal("the stash did not hold the staged changes")
	}
}

// A file staged and then changed again is git's to refuse, as before.
func TestStashStagedStillRefusesAFileChangedAfterStaging(t *testing.T) {
	dir := t.TempDir()
	runGit(t, dir, "init", "--initial-branch=main")
	write := func(name string, data []byte) {
		if err := os.WriteFile(filepath.Join(dir, name), data, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write("a.bin", randomBytes(2000))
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
	write("a.bin", randomBytes(2100))
	runGit(t, dir, "add", "-A")
	write("a.bin", randomBytes(2200))
	err = session.(*gitSession).StashStagedChanges(context.Background(), "x")
	if err == nil || !strings.Contains(err.Error(), "nothing was changed") {
		t.Fatalf("expected git's refusal, got %v", err)
	}
	list, _ := exec.Command("git", "-C", dir, "stash", "list").Output()
	if len(list) != 0 {
		t.Fatalf("a refused stash left an entry: %q", list)
	}
}
