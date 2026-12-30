package repository

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/FleetingEcho/lazygitGo/internal/sshintegration"
	"github.com/FleetingEcho/lazygitGo/internal/sshworkspace"
	"github.com/FleetingEcho/lazygitGo/internal/workspace"
)

// Over SSH, a new worktree gets its changes and ignored files by the host's own
// Git and file system.
func TestWorktreeSetupOverSSH(t *testing.T) {
	t.Parallel()
	server := sshintegration.Start(t)
	connector, err := sshworkspace.NewConnector(server.SecretStore, filepath.Join(t.TempDir(), "known_hosts"), func(sshworkspace.HostKeyInfo) (bool, error) {
		return true, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	client, err := connector.Connect(ctx, server.Profile)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = client.Close() })

	dir := t.TempDir()
	runGit(t, dir, "init", "--initial-branch=main")
	runGit(t, dir, "config", "user.name", "lazygitGo Test")
	runGit(t, dir, "config", "user.email", "lazygitgo@example.com")
	writeSetupFile(t, dir, ".gitignore", ".env*\n")
	writeSetupFile(t, dir, "a.txt", "one\n")
	runGit(t, dir, "add", "-A")
	runGit(t, dir, "commit", "-m", "root")

	opened, err := openFullRepositorySessionForTest(OpenSSHWorkspace(ctx, client, workspace.Location{
		Kind: workspace.SSH, ProfileID: server.Profile.ID, Root: dir,
	}, nil))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = opened.(interface{ Close() error }).Close() })
	session := opened.(WorktreeSession)

	for _, keep := range []bool{true, false} {
		writeSetupFile(t, dir, "a.txt", "two\n")
		writeSetupFile(t, dir, "new.txt", "new\n")
		writeSetupFile(t, dir, "web/.env.local", "B=2")
		other := filepath.Join(t.TempDir(), "other")
		if err := session.CreateWorktree(ctx, WorktreeCreateOptions{Path: other, Base: "HEAD", Detach: true}); err != nil {
			t.Fatal(err)
		}
		if err := session.TransferChanges(ctx, other, keep); err != nil {
			t.Fatalf("keep=%v: %v", keep, err)
		}
		result, err := session.CopyIgnoredFiles(ctx, other, []string{".env*"})
		if err != nil || len(result.Copied) != 1 {
			t.Fatalf("keep=%v: copied %q, %v", keep, result.Copied, err)
		}
		if readSetupFile(t, other, "a.txt") != "two\n" || readSetupFile(t, other, "new.txt") != "new\n" || readSetupFile(t, other, "web/.env.local") != "B=2" {
			t.Fatalf("keep=%v: the new worktree is missing files", keep)
		}
		if _, err := os.Stat(filepath.Join(dir, "new.txt")); keep != (err == nil) {
			t.Fatalf("keep=%v: source new.txt: %v", keep, err)
		}
	}
	if n, err := session.BranchUnmergedCommits(ctx, "main"); err != nil || n != 0 {
		t.Fatal(n, err)
	}
}
