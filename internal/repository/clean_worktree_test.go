package repository

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCleanWorktreePreviewsAndRemovesWhatItSays(t *testing.T) {
	t.Parallel()
	dir, session := richWorkspace(t)
	ctx := context.Background()
	writeSafetyFile(t, dir, ".gitignore", "ignored.log\nbuild/\n")
	writeSafetyFile(t, dir, "ignored.log", "noise\n")
	writeSafetyFile(t, dir, "build/out.bin", "artifact\n")
	runGit(t, dir, "add", ".gitignore")

	plain, err := session.CleanPreview(ctx, false)
	if err != nil {
		t.Fatal(err)
	}
	all, err := session.CleanPreview(ctx, true)
	if err != nil {
		t.Fatal(err)
	}
	has := func(list []string, name string) bool {
		for _, p := range list {
			if strings.TrimSuffix(p, "/") == name {
				return true
			}
		}
		return false
	}
	if !has(plain, "new.txt") || has(plain, "ignored.log") || has(plain, "build") {
		t.Fatalf("the plain preview is wrong: %v", plain)
	}
	if !has(all, "new.txt") || !has(all, "ignored.log") || !has(all, "build") {
		t.Fatalf("the preview with ignored files is wrong: %v", all)
	}

	if err := session.CleanWorktree(ctx, false, cleanList(t, session, false)); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, "new.txt")); !os.IsNotExist(err) {
		t.Fatal("clean left an untracked file")
	}
	if _, err := os.Stat(filepath.Join(dir, "ignored.log")); err != nil {
		t.Fatal("a plain clean removed an ignored file")
	}
	if err := session.CleanWorktree(ctx, true, cleanList(t, session, true)); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"ignored.log", "build"} {
		if _, err := os.Stat(filepath.Join(dir, name)); !os.IsNotExist(err) {
			t.Fatalf("clean -x left %s", name)
		}
	}
	if _, err := os.Stat(filepath.Join(dir, "b.txt")); err != nil {
		t.Fatal("clean removed a tracked file")
	}
}

func TestRestoreUnstagedKeepsTheIndex(t *testing.T) {
	t.Parallel()
	dir, session := richWorkspace(t)
	ctx := context.Background()
	if err := session.RestoreUnstaged(ctx); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(filepath.Join(dir, "a.txt"))
	if err != nil || string(got) != "staged\n" {
		t.Fatalf("a.txt = %q, %v; want the staged text", got, err)
	}
	if b, _ := os.ReadFile(filepath.Join(dir, "b.txt")); string(b) != "b base\n" {
		t.Fatalf("b.txt = %q; want the committed text", b)
	}
	if _, err := os.Stat(filepath.Join(dir, "new.txt")); err != nil {
		t.Fatal("restore removed an untracked file")
	}
}

func TestPermissionFailureMarksOnlyPermissionErrors(t *testing.T) {
	t.Parallel()
	denied := permissionFailure("git clean -fd", errString("clean: unable to unlink 'x': Permission denied"))
	if p, ok := AsPermissionError(denied); !ok || p.Command != "git clean -fd" {
		t.Fatalf("a permission error was not marked: %v", denied)
	}
	if _, ok := AsPermissionError(permissionFailure("git clean -fd", errString("clean: not a git repository"))); ok {
		t.Fatal("another error was marked as a permission error")
	}
}

type errString string

func (e errString) Error() string { return string(e) }
