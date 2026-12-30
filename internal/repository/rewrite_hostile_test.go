package repository

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// rewriteFixture is a branch of three commits, each with its own file of
// numbered lines, and an edit of the oldest one's file staged.
func rewriteFixture(t *testing.T) (dir string, git func(...string), write func(string, ...string), session Session) {
	t.Helper()
	dir, git, write = lineHistoryRepo(t)
	git("checkout", "-b", "work")
	write("f.txt", numberedLines("3", "two")...)
	write("two.txt", "two")
	git("add", ".")
	git("commit", "-m", "two")
	write("three.txt", "three")
	git("add", ".")
	git("commit", "-m", "three")
	write("f.txt", numberedLines("3", "staged")...)
	git("add", ".")
	return dir, git, write, absorbSession(t, dir)
}

func rewriteState(t *testing.T, dir string) string {
	t.Helper()
	return gitOutput(t, dir, "rev-parse", "HEAD") + gitOutput(t, dir, "symbolic-ref", "HEAD") +
		gitOutput(t, dir, "write-tree") + gitOutput(t, dir, "diff")
}

func planAll(t *testing.T, session Session) (AbsorbPlan, []int) {
	t.Helper()
	plan, err := session.(AbsorbSession).PlanAbsorb(context.Background(), true)
	if err != nil {
		t.Fatal(err)
	}
	var targets []int
	for _, hunk := range plan.Hunks {
		targets = append(targets, hunk.Target)
	}
	return plan, targets
}

// Whatever stops an absorb, the branch, the index and the files stay as they
// were, and Undo does not take back anything it did not do.
func TestAbsorbChangesNothingWhenItCannotFinish(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	for name, break_ := range map[string]func(t *testing.T, dir string, git func(...string), write func(string, ...string)){
		"the branch is locked": func(t *testing.T, dir string, _ func(...string), _ func(string, ...string)) {
			writeFile(t, filepath.Join(dir, ".git", "refs", "heads", "work.lock"), "")
		},
		"a hook refuses the ref update": func(t *testing.T, dir string, _ func(...string), _ func(string, ...string)) {
			hook := filepath.Join(dir, ".git", "hooks", "reference-transaction")
			writeFile(t, hook, "#!/bin/sh\n[ \"$1\" = prepared ] && grep -q refs/heads/work && exit 1\nexit 0\n")
			if err := os.Chmod(hook, 0o755); err != nil {
				t.Fatal(err)
			}
		},
		"another commit was made": func(t *testing.T, _ string, git func(...string), _ func(string, ...string)) {
			git("commit", "--allow-empty", "-m", "made elsewhere")
		},
		"the branch was changed": func(t *testing.T, _ string, git func(...string), _ func(string, ...string)) {
			git("checkout", "-b", "other")
		},
		"the object store is read only": func(t *testing.T, dir string, _ func(...string), _ func(string, ...string)) {
			if runtime.GOOS == "windows" {
				t.Skip("Windows still writes into a read-only folder")
			}
			objects := filepath.Join(dir, ".git", "objects")
			var shut []string
			if err := filepath.WalkDir(objects, func(path string, entry os.DirEntry, err error) error {
				if err == nil && entry.IsDir() {
					shut = append(shut, path)
				}
				return err
			}); err != nil {
				t.Fatal(err)
			}
			for _, path := range shut {
				if err := os.Chmod(path, 0o555); err != nil {
					t.Fatal(err)
				}
			}
			t.Cleanup(func() {
				for _, path := range shut {
					_ = os.Chmod(path, 0o755)
				}
			})
		},
	} {
		t.Run(name, func(t *testing.T) {
			dir, git, write, session := rewriteFixture(t)
			plan, targets := planAll(t, session)
			break_(t, dir, git, write)
			before := rewriteState(t, dir)
			if err := session.(AbsorbSession).Absorb(ctx, plan, targets); err == nil {
				t.Fatal("the absorb reported success")
			}
			if after := rewriteState(t, dir); after != before {
				t.Errorf("something changed:\n%s\n%s", before, after)
			}
			snapshot, err := session.Snapshot(ctx)
			if err != nil {
				t.Fatal(err)
			}
			for _, operation := range snapshot.Operations {
				if operation.Kind == OperationAbsorb && operation.UndoKind != "" {
					t.Errorf("a failed absorb offers undo: %+v", operation)
				}
			}
		})
	}
}

// A linked worktree and a detached HEAD are rewritten where they are, and the
// main worktree is left alone.
func TestAbsorbInALinkedWorktreeAndDetached(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	for _, detached := range []bool{false, true} {
		main, git, _, _ := rewriteFixture(t)
		git("stash")
		linked := filepath.Join(t.TempDir(), "linked")
		if detached {
			git("worktree", "add", "--detach", linked, "work")
		} else {
			git("worktree", "add", "-b", "side", linked, "work")
		}
		writeFile(t, filepath.Join(linked, "f.txt"), strings.Join(numberedLines("3", "linked"), "\n")+"\n")
		if out, err := exec.Command("git", "-C", linked, "add", "f.txt").CombinedOutput(); err != nil {
			t.Fatalf("%v: %s", err, out)
		}
		mainBefore := rewriteStateOfMain(t, main)
		session := absorbSession(t, linked)
		plan, targets := planAll(t, session)
		before := gitOutput(t, linked, "rev-parse", "HEAD")
		if err := session.(AbsorbSession).Absorb(ctx, plan, targets); err != nil {
			t.Fatalf("detached %v: %v", detached, err)
		}
		if got := gitOutput(t, linked, "status", "--porcelain"); got != "" {
			t.Errorf("detached %v: left %q", detached, got)
		}
		if got := rewriteStateOfMain(t, main); got != mainBefore {
			t.Errorf("detached %v: the main worktree changed", detached)
		}
		if err := session.(HistorySession).Undo(ctx); err != nil {
			t.Fatalf("detached %v: undo: %v", detached, err)
		}
		if got := gitOutput(t, linked, "rev-parse", "HEAD"); got != before {
			t.Errorf("detached %v: undo left %s, not %s", detached, got, before)
		}
	}
}

func rewriteStateOfMain(t *testing.T, dir string) string {
	t.Helper()
	return gitOutput(t, dir, "rev-parse", "HEAD") + gitOutput(t, dir, "status", "--porcelain")
}

// A submodule's commit and its own uncommitted work are not part of an absorb.
func TestAbsorbLeavesSubmodulesAlone(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	library, libraryGit, libraryWrite := lineHistoryRepo(t)
	libraryWrite("lib.txt", "lib")
	libraryGit("add", ".")
	libraryGit("commit", "-m", "lib")
	dir, git, write, _ := rewriteFixture(t)
	git("stash")
	git("-c", "protocol.file.allow=always", "submodule", "add", library, "library")
	git("commit", "-m", "add library")
	git("stash", "pop", "--index")
	write("library/lib.txt", "dirty in the submodule")
	session := absorbSession(t, dir)
	plan, targets := planAll(t, session)
	if err := session.(AbsorbSession).Absorb(ctx, plan, targets); err != nil {
		t.Fatal(err)
	}
	if got := gitOutput(t, dir, "diff", "--cached", "--name-only"); got != "" {
		t.Errorf("left staged: %q", got)
	}
	if got := readLines(t, filepath.Join(dir, "library", "lib.txt")); got != "dirty in the submodule\n" {
		t.Errorf("the submodule's file: %q", got)
	}
}

func readLines(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

// The other rewrites of history keep uncommitted work, or stop with a way back.
func TestHistoryRewritesKeepUncommittedWork(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	for name, rewrite := range map[string]func(HistorySession, []Commit) error{
		"reword":  func(s HistorySession, c []Commit) error { return s.RewordCommit(ctx, c[1], "reworded", "") },
		"drop":    func(s HistorySession, c []Commit) error { return s.DropCommit(ctx, c[1]) },
		"squash":  func(s HistorySession, c []Commit) error { return s.CombineCommit(ctx, c[0], CombineSquash) },
		"reorder": func(s HistorySession, c []Commit) error { return s.MoveCommit(ctx, c[1], MoveCommitNewer) },
		"range":   func(s HistorySession, c []Commit) error { return s.EditCommitRange(ctx, c[:2], RangeFixup) },
	} {
		for _, locked := range []bool{false, true} {
			title := name
			if locked {
				title += " with the index locked"
			}
			t.Run(title, func(t *testing.T) {
				dir, git, write, session := rewriteFixture(t)
				git("commit", "-m", "staged line")
				write("f.txt", numberedLines("3", "staged", "18", "not committed")...)
				commitsBefore := gitOutput(t, dir, "log", "--format=%s")
				write("untracked.txt", "untracked")
				head := gitOutput(t, dir, "rev-parse", "HEAD")
				// Newest first, as History lists the branch.
				var commits []Commit
				for _, hash := range strings.Fields(gitOutput(t, dir, "log", "--format=%H")) {
					commits = append(commits, Commit{Hash: hash, ShortHash: hash[:7]})
				}
				if locked {
					writeFile(t, filepath.Join(dir, ".git", "index.lock"), "")
				}
				err := rewrite(session.(HistorySession), commits)
				if locked {
					if err := os.Remove(filepath.Join(dir, ".git", "index.lock")); err != nil {
						t.Fatal(err)
					}
				}
				if err != nil {
					t.Logf("refused: %v", err)
					// A rewrite that stopped must be able to go back.
					_ = session.(interface {
						AbortOperation(context.Context) error
					}).AbortOperation(ctx)
					if got := gitOutput(t, dir, "rev-parse", "HEAD"); got != head && !strings.HasPrefix(name, "reword") {
						t.Errorf("a failed rewrite left HEAD at %s, not %s", got, head)
					}
				} else if !locked {
					if got := gitOutput(t, dir, "log", "--format=%s"); got == commitsBefore && name != "reword" && name != "reorder" {
						t.Errorf("the history reads as before:\n%s", got)
					}
					if got := gitOutput(t, dir, "rev-parse", "HEAD"); got == head {
						t.Error("nothing was rewritten")
					}
				}
				if got := readLines(t, filepath.Join(dir, "f.txt")); !strings.Contains(got, "not committed") {
					t.Errorf("uncommitted work is gone from the file; stash: %q", gitOutput(t, dir, "stash", "list"))
				}
				if got := readLines(t, filepath.Join(dir, "untracked.txt")); got != "untracked\n" {
					t.Errorf("untracked file: %q", got)
				}
			})
		}
	}
}
