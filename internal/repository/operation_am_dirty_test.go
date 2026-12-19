package repository

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

// A mailbox patch applied over staged work stops before git writes the patch
// itself. The operation must still be readable, or nothing offers a way out.
func TestAMStoppedByStagedWorkCanBeAborted(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	write := func(name, text string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	runGit(t, dir, "init", "--initial-branch=main")
	runGit(t, dir, "config", "user.name", "Test")
	runGit(t, dir, "config", "user.email", "test@example.test")
	runGit(t, dir, "commit", "--allow-empty", "-m", "base")
	write("patched.txt", "patched\n")
	runGit(t, dir, "add", "patched.txt")
	runGit(t, dir, "commit", "-m", "patched work")
	patch := []byte(gitOutput(t, dir, "format-patch", "-1", "--stdout"))
	runGit(t, dir, "reset", "--hard", "HEAD~1")
	write("staged.txt", "staged\n")
	runGit(t, dir, "add", "staged.txt")

	ctx := context.Background()
	session, err := openFullRepositorySessionForTest((Opener{}).Open(ctx, dir))
	if err != nil {
		t.Fatal(err)
	}
	if err := session.AmPatch(ctx, "patched.patch", patch); err == nil {
		t.Fatal("am over a dirty index unexpectedly succeeded")
	}
	operations := operationSession(t, session)
	state, err := operations.OperationState(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if state.Type != OperationTypeAM {
		t.Fatalf("operation type = %q, want am", state.Type)
	}
	if err := operations.DriveOperation(ctx, OperationDriveOptions{Action: OperationActionAbort, ExpectedFingerprint: state.Fingerprint}); err != nil {
		t.Fatalf("abort am: %v", err)
	}
	if got := gitOutput(t, dir, "status", "--porcelain"); got != "A  staged.txt\n" {
		t.Fatalf("status after abort = %q, want the staged file kept", got)
	}
}
