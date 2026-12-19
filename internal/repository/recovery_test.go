package repository

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

// The Safety Journal switch is one process-wide value, so tests that run side by
// side share it: the first holder turns it on and the last one puts it back.
var (
	journalHoldMu       sync.Mutex
	journalHolders      int
	journalBeforeHolder bool
)

func enableSafetyJournalForTest(t *testing.T) {
	t.Helper()
	journalHoldMu.Lock()
	if journalHolders == 0 {
		journalBeforeHolder = SafetyJournalEnabled()
		SetSafetyJournalEnabled(true)
	}
	journalHolders++
	journalHoldMu.Unlock()
	t.Cleanup(func() {
		journalHoldMu.Lock()
		defer journalHoldMu.Unlock()
		journalHolders--
		if journalHolders == 0 {
			SetSafetyJournalEnabled(journalBeforeHolder)
		}
	})
}

func recoveryRepository(t *testing.T) (string, FullSession) {
	t.Helper()
	enableSafetyJournalForTest(t)
	dir := t.TempDir()
	runGit(t, dir, "init", "--initial-branch=main")
	runGit(t, dir, "config", "user.email", "desktop@example.com")
	runGit(t, dir, "config", "user.name", "Desktop")
	if err := os.WriteFile(filepath.Join(dir, "a.txt"), []byte("base\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	runGit(t, dir, "add", "a.txt")
	runGit(t, dir, "commit", "-m", "base")
	session, err := openFullRepositorySessionForTest((Opener{}).Open(context.Background(), dir))
	if err != nil {
		t.Fatal(err)
	}
	return dir, session
}

func nativeStashList(t *testing.T, dir string) string {
	t.Helper()
	command := exec.Command("git", "stash", "list")
	command.Dir = dir
	output, err := command.Output()
	if err != nil {
		t.Fatal(err)
	}
	return string(output)
}

// Recovery captures the exact index/worktree split before a batch discard and
// restores it without consuming its entry or manufacturing a native stash.
func TestDiscardRecoveryRestoresStagedUnstagedAndUntrackedWork(t *testing.T) {
	t.Parallel()
	dir, session := recoveryRepository(t)
	ctx := context.Background()
	if err := os.WriteFile(filepath.Join(dir, "a.txt"), []byte("staged\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	runGit(t, dir, "add", "a.txt")
	if err := os.WriteFile(filepath.Join(dir, "a.txt"), []byte("staged\nunstaged\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "new.txt"), []byte("new\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	core, err := session.Snapshot(ctx)
	if err != nil {
		t.Fatal(err)
	}
	before, err := session.Snapshot(ctx)
	if err != nil {
		t.Fatal(err)
	}
	head := before.Commits[0].Hash
	if err := session.DiscardFiles(ctx, core.Files); err != nil {
		t.Fatal(err)
	}
	if core, err = session.Snapshot(ctx); err != nil || len(core.Files) != 0 {
		t.Fatalf("discard left changes: %#v, %v", core.Files, err)
	}
	snapshots, err := session.WorkSnapshots(ctx)
	if err != nil || len(snapshots) != 2 {
		t.Fatalf("recovery entries = %#v, %v", snapshots, err)
	}
	for _, snapshot := range snapshots {
		if snapshot.Kind != RecoverySnapshotKind {
			t.Fatalf("unexpected automatic recovery kind: %#v", snapshot)
		}
	}
	if nativeStashList(t, dir) != "" {
		t.Fatalf("recovery leaked into native stash: %q", nativeStashList(t, dir))
	}
	record := onlyOperation(t, session)
	if record.Snapshot == nil || record.AfterSnapshot == nil {
		t.Fatal("operation did not retain its before and after recovery points")
	}
	if err := session.RestoreWorkSnapshot(ctx, *record.Snapshot); err != nil {
		t.Fatal(err)
	}
	content, err := os.ReadFile(filepath.Join(dir, "a.txt"))
	if err != nil || string(content) != "staged\nunstaged\n" {
		t.Fatalf("restored working content = %q, %v", content, err)
	}
	content, err = os.ReadFile(filepath.Join(dir, "new.txt"))
	if err != nil || string(content) != "new\n" {
		t.Fatalf("restored untracked content = %q, %v", content, err)
	}
	command := exec.Command("git", "show", ":a.txt")
	command.Dir = dir
	indexed, err := command.Output()
	if err != nil || string(indexed) != "staged\n" {
		t.Fatalf("restored index = %q, %v", indexed, err)
	}
	after, err := session.Snapshot(ctx)
	if err != nil || after.Commits[0].Hash != head {
		t.Fatalf("restore moved HEAD: %v, %v", after.Commits, err)
	}
	kept, err := session.WorkSnapshots(ctx)
	if err != nil || len(kept) != 2 {
		t.Fatalf("restore consumed recovery: %#v, %v", kept, err)
	}
	if nativeStashList(t, dir) != "" {
		t.Fatal("restore added an ordinary stash")
	}
}

func TestNamedCheckpointPersistsAndRestoreRejectsOverlap(t *testing.T) {
	t.Parallel()
	dir, session := recoveryRepository(t)
	ctx := context.Background()
	if err := os.WriteFile(filepath.Join(dir, "a.txt"), []byte("checkpoint\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	checkpoint, err := session.CreateCheckpoint(ctx, "Before experiment")
	if err != nil {
		t.Fatal(err)
	}
	if checkpoint.Kind != CheckpointSnapshotKind || nativeStashList(t, dir) != "" {
		t.Fatalf("bad checkpoint: %#v, stash %q", checkpoint, nativeStashList(t, dir))
	}
	if content, _ := os.ReadFile(filepath.Join(dir, "a.txt")); string(content) != "checkpoint\n" {
		t.Fatalf("checkpoint changed the working tree: %q", content)
	}
	core, err := session.Snapshot(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if err := session.DiscardFiles(ctx, core.Files); err != nil {
		t.Fatal(err)
	}
	if err := session.RestoreWorkSnapshot(ctx, checkpoint); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "a.txt"), []byte("new overlapping work\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	err = session.RestoreWorkSnapshot(ctx, checkpoint)
	var conflict *RestoreConflictError
	if !errors.As(err, &conflict) || len(conflict.Paths) != 1 || conflict.Paths[0] != "a.txt" {
		t.Fatalf("overlap error = %#v", err)
	}
	if content, _ := os.ReadFile(filepath.Join(dir, "a.txt")); string(content) != "new overlapping work\n" {
		t.Fatalf("failed restore clobbered overlap: %q", content)
	}
	if err := session.DeleteWorkSnapshot(ctx, checkpoint); err != nil {
		t.Fatal(err)
	}
	snapshots, err := session.WorkSnapshots(ctx)
	if err != nil {
		t.Fatal(err)
	}
	for _, snapshot := range snapshots {
		if snapshot.ID == checkpoint.ID {
			t.Fatal("deleted checkpoint returned")
		}
	}
}

func TestRecoveryCaptureFailureDoesNotDiscard(t *testing.T) {
	t.Parallel()
	dir, session := recoveryRepository(t)
	if err := os.WriteFile(filepath.Join(dir, "a.txt"), []byte("keep\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	// Removing the repository's object directory guarantees that capture fails
	// before a destructive command; the working file itself must remain.
	if err := os.RemoveAll(filepath.Join(dir, ".git", "objects")); err != nil {
		t.Fatal(err)
	}
	core, err := session.Snapshot(context.Background())
	if err == nil {
		if err := session.Discard(context.Background(), core.Files[0]); err == nil {
			t.Fatal("discard unexpectedly succeeded after capture failure")
		}
	}
	content, err := os.ReadFile(filepath.Join(dir, "a.txt"))
	if err != nil || !strings.Contains(string(content), "keep") {
		t.Fatalf("failed capture discarded content: %q, %v", content, err)
	}
}

// A checkpoint is long-lived and a mirror push would publish it, so it must not
// carry ignored files or the local Git config, and restoring one must leave the
// config alone.
func TestCheckpointOmitsIgnoredFilesAndGitConfig(t *testing.T) {
	t.Parallel()
	dir, session := recoveryRepository(t)
	ctx := context.Background()
	const ignoredSecret, configSecret = "IGNORED_SECRET_VALUE", "CONFIG_SECRET_VALUE"
	for name, content := range map[string]string{
		".gitignore": ".env\n",
		".env":       "TOKEN=" + ignoredSecret + "\n",
		"keep.txt":   "untracked work\n",
	} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	runGit(t, dir, "config", "credential.helper", "store --file="+configSecret)
	checkpoint, err := session.CreateCheckpoint(ctx, "Before experiment")
	if err != nil {
		t.Fatal(err)
	}
	objects := gitOutput(t, dir, "rev-list", "--objects", "refs/lazygitgo/checkpoints/"+checkpoint.ID)
	for _, line := range strings.Split(objects, "\n") {
		oid, _, _ := strings.Cut(line, " ")
		if oid == "" {
			continue
		}
		if kind := strings.TrimSpace(gitOutput(t, dir, "cat-file", "-t", oid)); kind != "blob" {
			continue
		}
		body := gitOutput(t, dir, "cat-file", "-p", oid)
		if strings.Contains(body, ignoredSecret) || strings.Contains(body, configSecret) {
			t.Fatalf("checkpoint contains a secret in object %s", oid)
		}
	}
	runGit(t, dir, "config", "user.name", "Changed After")
	for _, name := range []string{"keep.txt", ".gitignore"} {
		if err := os.Remove(filepath.Join(dir, name)); err != nil {
			t.Fatal(err)
		}
	}
	if err := session.RestoreWorkSnapshot(ctx, checkpoint); err != nil {
		t.Fatal(err)
	}
	if got := strings.TrimSpace(gitOutput(t, dir, "config", "user.name")); got != "Changed After" {
		t.Fatalf("restore rewrote Git config: user.name = %q", got)
	}
	if got := strings.TrimSpace(gitOutput(t, dir, "config", "credential.helper")); !strings.Contains(got, configSecret) {
		t.Fatalf("restore removed Git config: %q", got)
	}
	if content, _ := os.ReadFile(filepath.Join(dir, ".env")); !strings.Contains(string(content), ignoredSecret) {
		t.Fatal("restore touched the ignored file")
	}
	if content, _ := os.ReadFile(filepath.Join(dir, "keep.txt")); string(content) != "untracked work\n" {
		t.Fatalf("restore lost ordinary untracked work: %q", content)
	}
}
