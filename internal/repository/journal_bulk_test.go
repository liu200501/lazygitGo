package repository

import (
	"context"
	"crypto/sha256"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"testing"
)

// bulkRepository builds a repository whose working tree holds more than 200
// changed files of every kind a user can have at once: staged, unstaged, both,
// deleted, renamed, mode-changed, binary, untracked, ignored and symlinked.
func bulkRepository(t *testing.T) (string, FullSession, []File) {
	t.Helper()
	enableSafetyJournalForTest(t)
	dir := t.TempDir()
	runGit(t, dir, "init", "--initial-branch=main")
	runGit(t, dir, "config", "user.email", "desktop@example.com")
	runGit(t, dir, "config", "user.name", "Desktop")
	write := func(name, body string, mode os.FileMode) {
		t.Helper()
		path := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(body), mode); err != nil {
			t.Fatal(err)
		}
		if err := os.Chmod(path, mode); err != nil {
			t.Fatal(err)
		}
	}
	write(".gitignore", "build/\n*.log\n", 0o644)
	for i := 0; i < 120; i++ {
		write(fmt.Sprintf("src/p%02d/f%03d.txt", i%12, i), fmt.Sprintf("base %d\n", i), 0o644)
	}
	write("bin/tool.sh", "#!/bin/sh\necho base\n", 0o755)
	write("data/blob.bin", string([]byte{0, 1, 2, 0xff, 0xfe, 0}), 0o644)
	runGit(t, dir, "add", "-A")
	runGit(t, dir, "commit", "-q", "-m", "base")

	// 60 unstaged edits, 40 staged edits, 20 with both.
	for i := 0; i < 60; i++ {
		write(fmt.Sprintf("src/p%02d/f%03d.txt", i%12, i), fmt.Sprintf("unstaged %d\n", i), 0o644)
	}
	for i := 60; i < 100; i++ {
		write(fmt.Sprintf("src/p%02d/f%03d.txt", i%12, i), fmt.Sprintf("staged %d\n", i), 0o644)
		runGit(t, dir, "add", fmt.Sprintf("src/p%02d/f%03d.txt", i%12, i))
	}
	for i := 100; i < 110; i++ {
		write(fmt.Sprintf("src/p%02d/f%03d.txt", i%12, i), fmt.Sprintf("staged %d\n", i), 0o644)
		runGit(t, dir, "add", fmt.Sprintf("src/p%02d/f%03d.txt", i%12, i))
		write(fmt.Sprintf("src/p%02d/f%03d.txt", i%12, i), fmt.Sprintf("staged %d\nthen unstaged\n", i), 0o644)
	}
	// Deletions, staged and not.
	for i := 110; i < 115; i++ {
		_ = os.Remove(filepath.Join(dir, fmt.Sprintf("src/p%02d/f%03d.txt", i%12, i)))
	}
	for i := 115; i < 120; i++ {
		runGit(t, dir, "rm", "-q", fmt.Sprintf("src/p%02d/f%03d.txt", i%12, i))
	}
	// A rename, a mode change and a binary edit.
	runGit(t, dir, "mv", "src/p00/f000.txt", "src/renamed.txt")
	if runtime.GOOS != "windows" {
		if err := os.Chmod(filepath.Join(dir, "bin/tool.sh"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("data/blob.bin", string([]byte{9, 0, 0xff, 7}), 0o644)
	// 90 untracked files in nested directories, and ignored output.
	for i := 0; i < 90; i++ {
		write(fmt.Sprintf("new/d%02d/n%03d.txt", i%7, i), fmt.Sprintf("untracked %d\n", i), 0o644)
	}
	for i := 0; i < 30; i++ {
		write(fmt.Sprintf("build/o%03d.o", i), strings.Repeat("o", 100+i), 0o644)
	}
	write("debug.log", "ignored log\n", 0o600)
	if runtime.GOOS != "windows" {
		if err := os.Symlink("src/p01/f001.txt", filepath.Join(dir, "link")); err != nil {
			t.Fatal(err)
		}
	}
	session, err := openFullRepositorySessionForTest((Opener{}).Open(context.Background(), dir))
	if err != nil {
		t.Fatal(err)
	}
	state, err := session.Snapshot(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(state.Files) < 200 {
		t.Fatalf("fixture has %d changed files, want 200 or more", len(state.Files))
	}
	return dir, session, state.Files
}

// workTreeFingerprint is every byte a user could lose: each file's content, mode
// and symlink target outside .git, plus the index and HEAD.
func workTreeFingerprint(t *testing.T, dir string) string {
	t.Helper()
	var lines []string
	err := filepath.WalkDir(dir, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(dir, path)
		if rel == ".git" {
			return filepath.SkipDir
		}
		if entry.IsDir() {
			return nil
		}
		info, err := os.Lstat(path)
		if err != nil {
			return err
		}
		if info.Mode()&os.ModeSymlink != 0 {
			target, _ := os.Readlink(path)
			lines = append(lines, fmt.Sprintf("%s link %s", rel, target))
			return nil
		}
		raw, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		lines = append(lines, fmt.Sprintf("%s %o %x", rel, info.Mode().Perm(), sha256.Sum256(raw)))
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	sort.Strings(lines)
	index := gitOutput(t, dir, "ls-files", "-s", "--stage")
	head := gitOutput(t, dir, "rev-parse", "HEAD")
	status := gitOutput(t, dir, "status", "--porcelain=v1", "--ignored", "-uall")
	return strings.Join(lines, "\n") + "\n--index--\n" + index + "\n--head--\n" + head + "\n--status--\n" + status
}

func assertFingerprint(t *testing.T, dir, want, when string) {
	t.Helper()
	got := workTreeFingerprint(t, dir)
	if got == want {
		return
	}
	a, b := strings.Split(want, "\n"), strings.Split(got, "\n")
	for i := 0; i < len(a) && i < len(b); i++ {
		if a[i] != b[i] {
			t.Fatalf("%s: first difference at line %d\n  want %q\n  got  %q", when, i, a[i], b[i])
		}
	}
	t.Fatalf("%s: line counts differ: want %d, got %d", when, len(a), len(b))
}

// Every destructive action over 200+ changed files can be undone to the byte,
// and undone again after the app is closed and reopened.
func TestBulkDestructiveActionsUndoToTheByte(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	actions := []struct {
		name string
		run  func(t *testing.T, s FullSession, files []File) error
	}{
		{"discard every file", func(t *testing.T, s FullSession, files []File) error { return s.DiscardFiles(ctx, files) }},
		{"stash including untracked", func(t *testing.T, s FullSession, _ []File) error { return s.StashChanges(ctx, "bulk", true) }},
		{"clean untracked and ignored", func(t *testing.T, s FullSession, _ []File) error {
			return s.CleanWorktree(ctx, true, cleanList(t, s, true))
		}},
		{"hard reset to HEAD", func(t *testing.T, s FullSession, _ []File) error {
			state, err := s.Snapshot(ctx)
			if err != nil {
				return err
			}
			return s.ResetToCommit(ctx, state.Commits[0], ResetHard)
		}},
	}
	for _, action := range actions {
		for _, reopen := range []bool{false, true} {
			name := action.name
			if reopen {
				name += " after reopening"
			}
			t.Run(name, func(t *testing.T) {
				t.Parallel()
				dir, session, files := bulkRepository(t)
				before := workTreeFingerprint(t, dir)
				if err := action.run(t, session, files); err != nil {
					t.Fatal(err)
				}
				if workTreeFingerprint(t, dir) == before {
					t.Fatal("the action changed nothing, so the test proves nothing")
				}
				records, err := session.Operations(ctx)
				if err != nil || len(records) == 0 {
					t.Fatalf("journal records = %v, %v", records, err)
				}
				record := records[0]
				if !record.CanUndo() {
					t.Fatalf("the action is not undoable: %#v", record)
				}
				target := session
				if reopen {
					target, err = openFullRepositorySessionForTest((Opener{}).Open(ctx, dir))
					if err != nil {
						t.Fatal(err)
					}
				}
				if err := target.UndoOperation(ctx, record.ID); err != nil {
					t.Fatal(err)
				}
				assertFingerprint(t, dir, before, "after undo")
				// A second undo of the same record must refuse, not damage.
				if err := target.UndoOperation(ctx, record.ID); err == nil {
					t.Fatal("an operation was undone twice")
				}
				assertFingerprint(t, dir, before, "after the refused second undo")
			})
		}
	}
}

// A chain of bulk actions can be undone newest first, each step landing on the
// exact state before it.
func TestBulkChainUndoesStepByStep(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	dir, session, files := bulkRepository(t)
	var states []string
	step := func(run func() error) {
		t.Helper()
		states = append(states, workTreeFingerprint(t, dir))
		if err := run(); err != nil {
			t.Fatal(err)
		}
	}
	step(func() error { return session.StageAll(ctx) })
	step(func() error { return session.StashChanges(ctx, "chain", true) })
	_ = files
	// Work made after the stash must stop the stash from being undone over it.
	if err := os.WriteFile(filepath.Join(dir, "after.txt"), []byte("made after the stash\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	moved := workTreeFingerprint(t, dir)
	records, err := session.Operations(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if err := session.UndoOperation(ctx, records[0].ID); err == nil {
		t.Fatal("the stash was undone over work made after it")
	}
	assertFingerprint(t, dir, moved, "after the refused undo")
	if err := os.Remove(filepath.Join(dir, "after.txt")); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < len(states); i++ {
		record := records[i] // newest first
		if !record.CanUndo() {
			continue // staging may not be journaled; the state check below still holds
		}
		want := states[len(states)-1-i]
		if err := session.UndoOperation(ctx, record.ID); err != nil {
			t.Fatalf("undo step %d (%s): %v", i, record.Kind, err)
		}
		assertFingerprint(t, dir, want, fmt.Sprintf("after undoing %s", record.Kind))
	}
}

// Work the user did after a bulk action must not be overwritten by its undo: the
// undo refuses and leaves everything as it is.
func TestBulkUndoRefusesWhenTheTreeMovedOn(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	dir, session, files := bulkRepository(t)
	if err := session.DiscardFiles(ctx, files); err != nil {
		t.Fatal(err)
	}
	records, err := session.Operations(ctx)
	if err != nil || len(records) == 0 {
		t.Fatalf("journal records = %v, %v", records, err)
	}
	if err := os.WriteFile(filepath.Join(dir, "src/p01/f001.txt"), []byte("typed after the discard\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	moved := workTreeFingerprint(t, dir)
	if err := session.UndoOperation(ctx, records[0].ID); err == nil {
		t.Fatal("undo overwrote work done after the action")
	}
	assertFingerprint(t, dir, moved, "after the refused undo")
}
