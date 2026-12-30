package repository

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// An ignored tree with a file the user cannot read used to fail every hunk
// save ("permission denied"), and every ignored file was read whole into memory.
func TestPatchStateSkipsReadingIgnoredFiles(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root can read everything")
	}
	dir := t.TempDir()
	runGit(t, dir, "init", "--initial-branch=main")
	write := func(name, text string) {
		t.Helper()
		path := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write(".gitignore", ".rootfs/\n")
	write("a.txt", "one\n")
	write(".rootfs/etc/private.key", "secret\n")
	write(".rootfs/etc/other.txt", "x\n")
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
	key := filepath.Join(dir, ".rootfs/etc/private.key")
	if err := os.Chmod(key, 0); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(key, 0o600) })

	git := session.(*gitSession)
	first, err := git.patchRepositoryState()
	if err != nil {
		t.Fatalf("an unreadable ignored file broke the state: %v", err)
	}
	if again, _ := git.patchRepositoryState(); again != first {
		t.Fatal("the state changed with nothing changed")
	}
	// An ignored file that is rewritten still changes the state.
	other := filepath.Join(dir, ".rootfs/etc/other.txt")
	if err := os.WriteFile(other, []byte("changed, longer\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	later := time.Now().Add(time.Hour)
	_ = os.Chtimes(other, later, later)
	if changed, _ := git.patchRepositoryState(); changed == first {
		t.Fatal("a changed ignored file went unnoticed")
	}
}

// A squash merge waiting for its commit leaves SQUASH_MSG; applying a patch to
// the working tree is still allowed.
func TestPatchIsNotBlockedByAPendingSquash(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	runGit(t, dir, "init", "--initial-branch=main")
	session, err := openFullRepositorySessionForTest((Opener{}).Open(context.Background(), dir))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, ".git", "SQUASH_MSG"), []byte("Squashed\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	blocked, err := session.(*gitSession).patchOperationDiagnostic()
	if err != nil || blocked != "" {
		t.Fatalf("blocked %q, err %v", blocked, err)
	}
}
