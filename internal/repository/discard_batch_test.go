package repository

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// Discarding every change at once puts every kind of file back with a few git
// commands, however many files there are.
func TestDiscardManyFilesOfEveryKindInBatches(t *testing.T) {
	dir := t.TempDir()
	runGit(t, dir, "init", "--initial-branch=main")
	write := func(name, text string) {
		if err := os.MkdirAll(filepath.Dir(filepath.Join(dir, name)), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	const many = 400
	for i := range many {
		write(fmt.Sprintf("m/f%04d.txt", i), "original\n")
	}
	write("both.txt", "both\n")
	write("del.txt", "del\n")
	write("staged-del.txt", "sd\n")
	write("old.txt", strings.Repeat("rename me\n", 20))
	session, err := openFullRepositorySessionForTest((Opener{}).Open(context.Background(), dir))
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	if err := session.StageAll(ctx); err != nil {
		t.Fatal(err)
	}
	if err := session.Commit(ctx, "initial", "", false); err != nil {
		t.Fatal(err)
	}
	for i := range many {
		write(fmt.Sprintf("m/f%04d.txt", i), "changed\n")
	}
	write("both.txt", "both staged\n")
	runGit(t, dir, "add", "both.txt")
	write("both.txt", "both staged\nand edited\n")
	os.Remove(filepath.Join(dir, "del.txt"))
	runGit(t, dir, "rm", "-q", "staged-del.txt")
	runGit(t, dir, "mv", "old.txt", "renamed.txt")
	write("new-staged.txt", "new\n")
	runGit(t, dir, "add", "new-staged.txt")
	write("fresh/untracked.txt", "u\n")

	var files []File
	for _, f := range snapshotFiles(t, session) {
		files = append(files, f)
	}
	if len(files) < many {
		t.Fatalf("only %d files listed", len(files))
	}
	start := time.Now()
	if err := session.DiscardFiles(ctx, files); err != nil {
		t.Fatalf("discard failed: %v", err)
	}
	t.Logf("discarded %d files in %v", len(files), time.Since(start))
	if out, _ := exec.Command("git", "-C", dir, "status", "--porcelain=v1", "-uall").Output(); strings.TrimSpace(string(out)) != "" {
		t.Fatalf("changes left after discarding everything:\n%s", out)
	}
	if got, _ := os.ReadFile(filepath.Join(dir, "m/f0007.txt")); string(got) != "original\n" {
		t.Fatalf("a file was not restored: %q", got)
	}
}

// A file that cannot be changed is skipped and named; the others are still
// discarded.
func TestDiscardSkipsAFileItCannotRemoveAndDoesTheRest(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root can remove anything")
	}
	dir := t.TempDir()
	runGit(t, dir, "init", "--initial-branch=main")
	write := func(name, text string) {
		if err := os.MkdirAll(filepath.Dir(filepath.Join(dir, name)), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write("a.txt", "a\n")
	write("b.txt", "b\n")
	session, err := openFullRepositorySessionForTest((Opener{}).Open(context.Background(), dir))
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	if err := session.StageAll(ctx); err != nil {
		t.Fatal(err)
	}
	if err := session.Commit(ctx, "initial", "", false); err != nil {
		t.Fatal(err)
	}
	write("a.txt", "a changed\n")
	write("b.txt", "b changed\n")
	write("locked/stuck.txt", "stuck\n")
	write("free.txt", "free\n")
	lockDiscardTestFile(t, filepath.Join(dir, "locked", "stuck.txt"))

	err = session.DiscardFiles(ctx, snapshotFiles(t, session))
	if err == nil || !strings.Contains(err.Error(), "locked/stuck.txt") || !strings.Contains(err.Error(), "1 could not be changed") {
		t.Fatalf("expected the stuck file to be named, got %v", err)
	}
	for name, want := range map[string]string{"a.txt": "a\n", "b.txt": "b\n"} {
		if got, _ := os.ReadFile(filepath.Join(dir, name)); string(got) != want {
			t.Fatalf("%s was not restored: %q", name, got)
		}
	}
	if _, err := os.Stat(filepath.Join(dir, "free.txt")); !os.IsNotExist(err) {
		t.Fatal("the other untracked file was not removed")
	}
}
