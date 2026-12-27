package repository

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Every action that writes over files keeps a copy at the default level, and
// Undo brings back the files, the index and the branch it was on.
func TestOverwritingActionsAreUndoneAtTheEssentialLevel(t *testing.T) {
	ctx := context.Background()
	for name, detached := range map[string]bool{
		"stash file": false, "restore file": false, "force branch": false, "force commit": false, "force branch from detached": true,
	} {
		t.Run(name, func(t *testing.T) {
			dir, session := essentialWorkspace(t)
			write := func(root, path, content string) {
				t.Helper()
				path = filepath.Join(root, path)
				if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			// "other" has files where this workspace has untracked ones: the
			// same file, a file in place of a folder, a folder in place of a file.
			elsewhere := filepath.Join(t.TempDir(), "other")
			runGit(t, dir, "worktree", "add", "-q", "-b", "other", elsewhere)
			if name == "stash file" {
				write(elsewhere, "crlf.txt", "saved\n")
				hash := strings.TrimSpace(gitOutput(t, elsewhere, "stash", "create"))
				runGit(t, dir, "stash", "store", "-m", "saved", hash)
			}
			write(elsewhere, "crlf.txt", "other\n")
			write(elsewhere, "mine.txt", "other's\n")
			write(elsewhere, "folder", "a file on other\n")
			write(elsewhere, "plain/inner.txt", "inner\n")
			runGit(t, elsewhere, "add", ".")
			runGit(t, elsewhere, "commit", "-qm", "other")
			other := strings.TrimSpace(gitOutput(t, elsewhere, "rev-parse", "HEAD"))
			runGit(t, dir, "worktree", "remove", "--force", elsewhere)
			if detached {
				runGit(t, dir, "checkout", "-q", "--detach")
			}
			write(dir, "mine.txt", "untracked work\n")
			write(dir, "folder/deep/work.txt", "in a folder\n")
			write(dir, "plain", "a file here\n")
			before := statusOf(t, dir)
			head := gitOutput(t, dir, "rev-parse", "HEAD") + gitOutput(t, dir, "rev-parse", "--abbrev-ref", "HEAD")

			commit := Commit{Hash: other, ShortHash: other[:7]}
			var err error
			switch name {
			case "stash file":
				err = session.ApplyStashFile(ctx, 0, CommitFile{Path: "crlf.txt"})
			case "restore file":
				err = session.RestoreCommitFile(ctx, commit, CommitFile{Path: "crlf.txt"})
			case "force commit":
				err = session.ForceCheckoutCommit(ctx, commit)
			default:
				err = session.ForceCheckoutBranch(ctx, "other")
			}
			if err != nil {
				t.Fatal(err)
			}
			if statusOf(t, dir) == before {
				t.Fatal("the action changed nothing, so the test proves nothing")
			}
			operations, err := session.Operations(ctx)
			if err != nil || len(operations) == 0 || !operations[0].CanUndo() {
				t.Fatalf("no entry to undo: %+v, %v", operations, err)
			}
			if err := session.UndoOperation(ctx, operations[0].ID); err != nil {
				t.Fatal(err)
			}
			if got := statusOf(t, dir); got != before {
				t.Fatalf("undo gave\n%s\nwant\n%s", got, before)
			}
			if got := gitOutput(t, dir, "rev-parse", "HEAD") + gitOutput(t, dir, "rev-parse", "--abbrev-ref", "HEAD"); got != head {
				t.Fatalf("HEAD = %s, want %s", got, head)
			}
		})
	}
}

// Undo of a forced checkout never writes over what was done since.
func TestUndoOfAForcedCheckoutStopsAtNewerWork(t *testing.T) {
	previous := CurrentSafetyLevel()
	t.Cleanup(func() { SetSafetyLevel(previous) })
	f := newCheckoutUndoFixture(t)
	SetSafetyLevel(SafetyEssential)
	ctx, file := context.Background(), filepath.Join(f.dir, "a.txt")
	if err := os.WriteFile(file, []byte("first work\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := f.session.ForceCheckoutBranch(ctx, "feature"); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file, []byte("newer work\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	operations, err := f.session.Operations(ctx)
	if err != nil || len(operations) == 0 {
		t.Fatalf("operations = %v, %v", operations, err)
	}
	if err := f.session.UndoOperation(ctx, operations[0].ID); err == nil {
		t.Fatal("undo wrote over newer work")
	}
	if got, _ := os.ReadFile(file); string(got) != "newer work\n" {
		t.Fatalf("a.txt = %q", got)
	}
}
