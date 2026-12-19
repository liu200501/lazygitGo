package app

import (
	"context"
	"errors"
	"github.com/FleetingEcho/lazygitGo/internal/repository"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

type fileRecoveryOpener struct{ session repository.Session }

func (o fileRecoveryOpener) Open(context.Context, string) (repository.Session, error) {
	return o.session, nil
}

func (fileRecoveryOpener) Init(context.Context, string) error { return nil }

type conflictVersions struct {
	name                    string
	base, current, incoming []byte
	baseMode                os.FileMode
	currentMode             os.FileMode
	incomingMode            os.FileMode
	deleteCurrent           bool
	deleteIncoming          bool
}

func newFileRecoveryConflict(t *testing.T, versions conflictVersions) (string, repository.Session) {
	t.Helper()
	dir := t.TempDir()
	runGitIn(t, dir, "init", "--initial-branch=main")
	runGitIn(t, dir, "config", "user.name", "Desktop Test")
	runGitIn(t, dir, "config", "user.email", "desktop@example.com")
	writeVersion := func(content []byte, mode os.FileMode, remove bool) {
		t.Helper()
		name := filepath.Join(dir, versions.name)
		if remove {
			if err := os.Remove(name); err != nil && !errors.Is(err, os.ErrNotExist) {
				t.Fatal(err)
			}
			return
		}
		if mode == 0 {
			mode = 0o644
		}
		if err := os.WriteFile(name, content, mode); err != nil {
			t.Fatal(err)
		}
		if err := os.Chmod(name, mode); err != nil {
			t.Fatal(err)
		}
	}
	writeVersion(versions.base, versions.baseMode, false)
	runGitIn(t, dir, "add", "--", versions.name)
	runGitIn(t, dir, "commit", "-m", "base")
	runGitIn(t, dir, "checkout", "-b", "feature")
	writeVersion(versions.incoming, versions.incomingMode, versions.deleteIncoming)
	runGitIn(t, dir, "add", "-A", "--", versions.name)
	runGitIn(t, dir, "commit", "-m", "feature")
	runGitIn(t, dir, "checkout", "main")
	writeVersion(versions.current, versions.currentMode, versions.deleteCurrent)
	runGitIn(t, dir, "add", "-A", "--", versions.name)
	runGitIn(t, dir, "commit", "-m", "main")
	command := exec.Command("git", "-C", dir, "merge", "feature", "-m", "merge")
	if output, err := command.CombinedOutput(); err == nil {
		t.Fatalf("merge unexpectedly had no conflict: %s", output)
	}
	session, err := (repository.Opener{}).Open(context.Background(), dir)
	if err != nil {
		t.Fatal(err)
	}
	return dir, session
}

func readRecoveryFile(t *testing.T, dir, path string) []byte {
	t.Helper()
	content, err := os.ReadFile(filepath.Join(dir, path))
	if err != nil {
		t.Fatal(err)
	}
	return content
}

func onlyRecoveryRecord(t *testing.T, session repository.Session) repository.FileRecoveryRecord {
	t.Helper()
	records, err := session.(repository.FileRecoveryWorkflowSession).ListFileRecovery(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(records) != 1 {
		t.Fatalf("recovery records = %#v, want one", records)
	}
	return records[0]
}
