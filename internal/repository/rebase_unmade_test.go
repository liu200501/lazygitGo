package repository

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/FleetingEcho/lazygitGo/internal/sshintegration"
	"github.com/FleetingEcho/lazygitGo/internal/sshworkspace"
	"github.com/FleetingEcho/lazygitGo/internal/workspace"
)

// refusedRebase rebases main, with the commits source and later, onto a new
// commit, and stops where the signature of source is refused.
func refusedRebase(t *testing.T) (f historyPatchFixture, refuse func(string)) {
	t.Helper()
	f = newHistoryPatchFixture(t)
	runGit(t, f.dir, "checkout", "-q", "-b", "upstream", f.base)
	writePatchImportFile(t, f.dir, "upstream.txt", []byte("upstream\n"))
	runGit(t, f.dir, "add", ".")
	runGit(t, f.dir, "commit", "-q", "-m", "upstream")
	runGit(t, f.dir, "checkout", "-q", "main")
	refuse = signHistoryPatches(t, f)
	refuse("source")
	command := exec.Command("git", "rebase", "upstream")
	command.Dir = f.dir
	if out, err := command.CombinedOutput(); err == nil || !strings.Contains(string(out), "signing cancelled") {
		t.Fatalf("the rebase did not stop at the signature: %v: %s", err, out)
	}
	return f, refuse
}

// overSSH opens f's repository again as a workspace on an SSH server.
func overSSH(t *testing.T, f historyPatchFixture) historyPatchFixture {
	t.Helper()
	server := sshintegration.Start(t)
	connector, err := sshworkspace.NewConnector(server.SecretStore, filepath.Join(t.TempDir(), "known_hosts"), func(sshworkspace.HostKeyInfo) (bool, error) {
		return true, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	t.Cleanup(cancel)
	client, err := connector.Connect(ctx, server.Profile)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = client.Close() })
	f.session, err = openFullRepositorySessionForTest(OpenSSHWorkspace(ctx, client, workspace.Location{
		Kind: workspace.SSH, ProfileID: server.Profile.ID, Root: f.dir,
	}, nil))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = f.session.(interface{ Close() error }).Close() })
	return f
}

func driveRebase(t *testing.T, f historyPatchFixture, action OperationAction) error {
	t.Helper()
	session := f.session.(OperationSession)
	state, err := session.OperationState(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if state.Type != OperationTypeRebase {
		t.Fatalf("operation = %s, want a rebase", state.Type)
	}
	return session.DriveOperation(context.Background(), OperationDriveOptions{Action: action, ExpectedFingerprint: state.Fingerprint})
}

func TestRebaseContinuesAfterSigningFails(t *testing.T) {
	t.Parallel()
	f, refuse := refusedRebase(t)
	requireRebaseContinues(t, f, refuse)
}

func TestRebaseContinuesAfterSigningFailsOverSSH(t *testing.T) {
	t.Parallel()
	f, refuse := refusedRebase(t)
	requireRebaseContinues(t, overSSH(t, f), refuse)
}

func requireRebaseContinues(t *testing.T, f historyPatchFixture, refuse func(string)) {
	t.Helper()
	// It can be refused again, and again be continued.
	if err := driveRebase(t, f, OperationActionContinue); err == nil || !strings.Contains(err.Error(), "signing cancelled") {
		t.Fatalf("continue while signing is refused = %v", err)
	}
	refuse("")
	writePatchImportFile(t, f.dir, "note.txt", []byte("untracked\n"))
	if err := driveRebase(t, f, OperationActionContinue); err != nil {
		t.Fatal(err)
	}
	requireHistoryPatchDone(t, f, "base,upstream,source,later")
	requireSignedSince(t, f, "upstream")
	if got := strings.TrimSpace(gitOutput(t, f.dir, "diff", "--name-only", f.head, "HEAD")); got != "upstream.txt" {
		t.Fatalf("the rebase changed %q", got)
	}
	if got := strings.TrimSpace(gitOutput(t, f.dir, "status", "--porcelain")); got != "?? note.txt" {
		t.Fatalf("status = %q", got)
	}
}

func TestRebaseOverSSHKeepsChangesMadeAfterSigningFailed(t *testing.T) {
	t.Parallel()
	for _, staged := range []bool{false, true} {
		t.Run(map[bool]string{false: "unstaged", true: "staged"}[staged], func(t *testing.T) {
			t.Parallel()
			f, refuse := refusedRebase(t)
			f = overSSH(t, f)
			refuse("")
			writePatchImportFile(t, f.dir, "b.txt", []byte("my own work\n"))
			if staged {
				runGit(t, f.dir, "add", "b.txt")
			}
			if err := driveRebase(t, f, OperationActionContinue); err == nil {
				t.Fatal("the rebase went on over new work")
			}
			if text, err := os.ReadFile(filepath.Join(f.dir, "b.txt")); err != nil || string(text) != "my own work\n" {
				t.Fatalf("new work was lost: %q, %v", text, err)
			}
			if err := driveRebase(t, f, OperationActionAbort); err != nil {
				t.Fatal(err)
			}
			if got := strings.TrimSpace(gitOutput(t, f.dir, "rev-parse", "HEAD")); got != f.head {
				t.Fatalf("HEAD after abort = %s, want %s", got, f.head)
			}
		})
	}
}
