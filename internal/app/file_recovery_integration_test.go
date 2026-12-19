package app

import (
	"bytes"
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

func newFileRecoveryApp(t *testing.T, dir string, session repository.Session) *harness {
	t.Helper()
	a := newApp(fileRecoveryOpener{session: session})
	a.workspaceTab = sectionChanges
	a.settings.ConflictResolverOff = true
	h := &harness{app: a, updates: newUpdates()}
	h.tester = ui.NewTester(a.view, 1440, 900)
	t.Cleanup(h.tester.Close)
	a.update = h.updates.update
	a.path = dir
	openFixture(t, h.tester)
	h.settle(t)
	h.waitFor(t, "real repository recovery details", func() bool {
		return h.app.state == stateReady && filepath.Clean(h.app.snapshot.Root) == dir
	})
	h.tester.Frame()
	return h
}

func recoveryConflictFile(t *testing.T, session repository.Session, path string) repository.File {
	t.Helper()
	snapshot, err := session.Snapshot(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	for _, file := range snapshot.Files {
		if file.Path == path && file.HasMergeConflicts {
			return file
		}
	}
	t.Fatalf("no real conflict for %s: %#v", path, snapshot.Files)
	return repository.File{}
}

func TestRealAppRecoverySupportsBinaryExecutableAndDeletion(t *testing.T) {
	tests := []struct {
		name     string
		versions conflictVersions
		current  bool
		deleted  bool
	}{
		{name: "binary raw bytes", current: true, versions: conflictVersions{
			name: "binary.dat", base: []byte{0, 1, 2, '\n'}, current: []byte{0, 8, 0xff, '\n'}, incoming: []byte{0, 9, 0xfe, '\n'},
		}},
		{name: "executable mode", current: true, versions: conflictVersions{
			name: "run.sh", base: []byte("base\n"), current: []byte("current\n"), incoming: []byte("incoming\n"),
			baseMode: 0o644, currentMode: 0o755, incomingMode: 0o644,
		}},
		{name: "incoming deletion", current: false, deleted: true, versions: conflictVersions{
			name: "deleted.txt", base: []byte("base\n"), current: []byte("current\n"), deleteIncoming: true,
		}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if test.name == "executable mode" && !posixModes {
				t.Skip("Windows has no executable bit to keep")
			}
			dir, session := newFileRecoveryConflict(t, test.versions)
			path := test.versions.name
			originalFile := readRecoveryFile(t, dir, path)
			originalIndex := runGitIn(t, dir, "ls-files", "--stage", "-z", "--", path)
			file := recoveryConflictFile(t, session, path)
			if err := runFileRecoveryMutation(context.Background(), session, path, func() error {
				return requireChangesSession(session).ResolveConflict(context.Background(), file, test.current)
			}); err != nil {
				t.Fatal(err)
			}
			record := onlyRecoveryRecord(t, session)
			if test.deleted {
				if record.After.Worktree.Present || record.After.Index.Stage0.Present {
					t.Fatalf("deletion after-state was not recorded as absent: %#v", record.After)
				}
				if _, err := os.Lstat(filepath.Join(dir, path)); !errors.Is(err, os.ErrNotExist) {
					t.Fatalf("resolved deletion still exists: %v", err)
				}
			} else {
				if !record.After.Worktree.Present || !record.After.Index.Stage0.Present {
					t.Fatalf("resolved file was not captured: %#v", record.After)
				}
				if test.name == "binary raw bytes" && !bytes.Equal(readRecoveryFile(t, dir, path), test.versions.current) {
					t.Fatal("whole-file binary resolution changed raw bytes")
				}
				if test.name == "executable mode" {
					info, err := os.Stat(filepath.Join(dir, path))
					if err != nil || info.Mode().Perm()&0o111 == 0 || record.After.Index.Stage0.Mode != "100755" {
						t.Fatalf("executable resolution lost its mode: %v, %v, record=%#v", info, err, record.After)
					}
				}
			}
			if err := session.(repository.FileRecoverySession).RestoreFileRecovery(context.Background(), record.OperationID); err != nil {
				t.Fatal(err)
			}
			if got := readRecoveryFile(t, dir, path); !bytes.Equal(got, originalFile) {
				t.Fatalf("restored original bytes = %q, want %q", got, originalFile)
			}
			if got := runGitIn(t, dir, "ls-files", "--stage", "-z", "--", path); got != originalIndex {
				t.Fatalf("restored original index = %q, want %q", got, originalIndex)
			}
			if test.name == "executable mode" {
				info, err := os.Stat(filepath.Join(dir, path))
				if err != nil || info.Mode().Perm()&0o111 == 0 {
					t.Fatalf("executable original was not restored: %v, %v", info, err)
				}
			}
		})
	}
}

func TestRealAppUnsupportedConflictDoesNotMutateWithoutRecovery(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("symlink creation requires additional Windows privileges")
	}
	dir := t.TempDir()
	name := "linked"
	runGitIn(t, dir, "init", "--initial-branch=main")
	runGitIn(t, dir, "config", "user.name", "Desktop Test")
	runGitIn(t, dir, "config", "user.email", "desktop@example.com")
	writeLink := func(target string) {
		t.Helper()
		if err := os.Remove(filepath.Join(dir, name)); err != nil && !errors.Is(err, os.ErrNotExist) {
			t.Fatal(err)
		}
		if err := os.Symlink(target, filepath.Join(dir, name)); err != nil {
			t.Fatal(err)
		}
	}
	writeLink("base")
	runGitIn(t, dir, "add", "--", name)
	runGitIn(t, dir, "commit", "-m", "base")
	runGitIn(t, dir, "checkout", "-b", "feature")
	writeLink("incoming")
	runGitIn(t, dir, "add", "--", name)
	runGitIn(t, dir, "commit", "-m", "feature")
	runGitIn(t, dir, "checkout", "main")
	writeLink("current")
	runGitIn(t, dir, "add", "--", name)
	runGitIn(t, dir, "commit", "-m", "main")
	if output, err := exec.Command("git", "-C", dir, "merge", "feature", "-m", "merge").CombinedOutput(); err == nil {
		t.Fatalf("symlink merge unexpectedly had no conflict: %s", output)
	}
	session, err := (repository.Opener{}).Open(context.Background(), dir)
	if err != nil {
		t.Fatal(err)
	}
	file := recoveryConflictFile(t, session, name)
	called := false
	err = runFileRecoveryMutation(context.Background(), session, name, func() error {
		called = true
		return requireChangesSession(session).ResolveConflict(context.Background(), file, true)
	})
	if !errors.Is(err, repository.ErrFileRecoveryUnsupported) || !strings.Contains(err.Error(), "symbolic") {
		t.Fatalf("unsupported recovery error = %v", err)
	}
	if called {
		t.Fatal("unsupported symlink was resolved without a durable recovery")
	}
	if target, readErr := os.Readlink(filepath.Join(dir, name)); readErr != nil || target != "current" {
		t.Fatalf("unsupported symlink changed: target=%q err=%v", target, readErr)
	}
}
