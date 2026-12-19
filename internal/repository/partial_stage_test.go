package repository

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"testing"
)

// A file that cannot be read stays unstaged; the rest are staged, and can be
// taken back with one Undo.
func TestStagingLeavesOnlyTheUnreadableFiles(t *testing.T) {
	if runtime.GOOS == "windows" || os.Geteuid() == 0 {
		t.Skip("needs a file its owner cannot read")
	}
	for _, all := range []bool{true, false} {
		dir := t.TempDir()
		runGit(t, dir, "init", "--initial-branch=main")
		runGit(t, dir, "config", "user.email", "test@example.com")
		runGit(t, dir, "config", "user.name", "Test")
		write := func(name, content string) {
			if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o600); err != nil {
				t.Fatal(err)
			}
		}
		write("tracked.txt", "one\n")
		runGit(t, dir, "add", "-A")
		runGit(t, dir, "commit", "-m", "base")
		write("tracked.txt", "two\n")
		denied := []string{"owned by root.bin", "tracked.txt"}
		for _, name := range []string{"first.txt", "last.txt", denied[0]} {
			write(name, "new\n")
		}
		for _, name := range denied {
			if err := os.Chmod(filepath.Join(dir, name), 0); err != nil {
				t.Fatal(err)
			}
		}
		staged := func() string {
			out, err := exec.Command("git", "-C", dir, "diff", "--cached", "--name-only").Output()
			if err != nil {
				t.Fatal(err)
			}
			return string(out)
		}
		session, err := Opener{}.Open(context.Background(), dir)
		if err != nil {
			t.Fatal(err)
		}
		s := session.(*gitSession)
		if all {
			err = s.StageAll(context.Background())
		} else {
			var files []File
			for _, name := range []string{"first.txt", "last.txt", denied[0], denied[1]} {
				files = append(files, File{Path: name, Unstaged: true, Tracked: name == "tracked.txt"})
			}
			err = s.StageFiles(context.Background(), files)
		}
		partial, ok := AsPartialStage(err)
		if !ok {
			t.Fatalf("all %v: %v", all, err)
		}
		slices.Sort(partial.Files)
		if !slices.Equal(partial.Files, denied) || staged() != "first.txt\nlast.txt\n" {
			t.Fatalf("all %v: left %q, staged %q", all, partial.Files, staged())
		}
		// The list is still read, though a file in it cannot be.
		if _, err := s.CoreSnapshot(context.Background()); err != nil {
			t.Fatalf("all %v: refresh: %v", all, err)
		}
		records, err := s.Operations(context.Background())
		if err != nil || len(records) == 0 || !records[0].CanUndo() {
			t.Fatalf("all %v: nothing to undo: %v %+v", all, err, records)
		}
		if err := s.UndoOperation(context.Background(), records[0].ID); err != nil {
			t.Fatal(err)
		}
		if left := staged(); left != "" {
			t.Fatalf("all %v: still staged after undo: %q", all, left)
		}
	}
}

// A worktree opens though one of its files cannot be read: its state holds
// the others.
func TestWorktreeStateSkipsUnreadableFiles(t *testing.T) {
	if runtime.GOOS == "windows" || os.Geteuid() == 0 {
		t.Skip("needs a file its owner cannot read")
	}
	dir := t.TempDir()
	runGit(t, dir, "init", "--initial-branch=main")
	runGit(t, dir, "config", "user.email", "test@example.com")
	runGit(t, dir, "config", "user.name", "Test")
	write := func(name string, mode os.FileMode) {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(name+"\n"), mode); err != nil {
			t.Fatal(err)
		}
	}
	write("base.txt", 0o600)
	runGit(t, dir, "add", "-A")
	runGit(t, dir, "commit", "-m", "base")
	write("new.txt", 0o600)
	write("build.lock", 0)
	session, err := Opener{}.Open(context.Background(), dir)
	if err != nil {
		t.Fatal(err)
	}
	commit, err := session.(*gitSession).WorktreeStateCommit(context.Background(), dir)
	if err != nil {
		t.Fatal(err)
	}
	names, err := exec.Command("git", "-C", dir, "ls-tree", "--name-only", commit).Output()
	if err != nil || string(names) != "base.txt\nnew.txt\n" {
		t.Fatalf("state holds %q: %v", names, err)
	}
}
