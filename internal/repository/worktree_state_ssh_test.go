package repository

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/FleetingEcho/lazygitGo/internal/sshintegration"
	"github.com/FleetingEcho/lazygitGo/internal/sshworkspace"
	"github.com/FleetingEcho/lazygitGo/internal/workspace"
)

// A worktree on an SSH host is captured by the host's own Git, in a scratch
// directory on the host: its HEAD plus what is uncommitted, with its own index
// and files left as they were.
func TestWorktreeStateCommitOverSSH(t *testing.T) {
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
	if err := os.WriteFile(filepath.Join(dir, "tracked.txt"), []byte("one\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	runGit(t, dir, "add", "--", "tracked.txt")
	runGit(t, dir, "commit", "-m", "root")
	head := strings.TrimSpace(gitOutput(t, dir, "rev-parse", "HEAD"))

	session, err := openFullRepositorySessionForTest(OpenSSHWorkspace(ctx, client, workspace.Location{
		Kind: workspace.SSH, ProfileID: server.Profile.ID, Root: dir,
	}, nil))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = session.(interface{ Close() error }).Close() })
	reader, ok := session.(interface {
		WorktreeStateCommit(context.Context, string) (string, error)
	})
	if !ok {
		t.Fatal("SSH session cannot capture a worktree state")
	}

	clean, err := reader.WorktreeStateCommit(ctx, dir)
	if err != nil {
		t.Fatalf("capture a clean worktree: %v", err)
	}
	if clean != head {
		t.Fatalf("a clean worktree is its HEAD %s, got %s", head, clean)
	}

	if err := os.WriteFile(filepath.Join(dir, "tracked.txt"), []byte("one\ntwo\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "new.txt"), []byte("new\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	before := gitOutput(t, dir, "status", "--porcelain=v1", "-uall")
	state, err := reader.WorktreeStateCommit(ctx, dir)
	if err != nil {
		t.Fatalf("capture a dirty worktree: %v", err)
	}
	if state == head || state == "" {
		t.Fatalf("a dirty worktree must differ from HEAD: %q", state)
	}
	if got := gitOutput(t, dir, "show", state+":tracked.txt"); got != "one\ntwo\n" {
		t.Errorf("modified file in the captured state = %q", got)
	}
	if got := gitOutput(t, dir, "show", state+":new.txt"); got != "new\n" {
		t.Errorf("untracked file in the captured state = %q", got)
	}
	if after := gitOutput(t, dir, "status", "--porcelain=v1", "-uall"); after != before {
		t.Errorf("capturing changed the worktree's own state:\nbefore %q\nafter  %q", before, after)
	}
}

// A repository with no commit yet still has a state: its files, against an
// empty first commit.
func TestWorktreeStateCommitOfARepositoryWithoutCommitsOverSSH(t *testing.T) {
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
	if err := os.WriteFile(filepath.Join(dir, "first.txt"), []byte("first\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	session, err := openFullRepositorySessionForTest(OpenSSHWorkspace(ctx, client, workspace.Location{
		Kind: workspace.SSH, ProfileID: server.Profile.ID, Root: dir,
	}, nil))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = session.(interface{ Close() error }).Close() })
	reader := session.(interface {
		WorktreeStateCommit(context.Context, string) (string, error)
	})
	state, err := reader.WorktreeStateCommit(ctx, dir)
	if err != nil {
		t.Fatalf("capture a repository without commits: %v", err)
	}
	if got := gitOutput(t, dir, "show", state+":first.txt"); got != "first\n" {
		t.Errorf("file in the captured state = %q", got)
	}
	parent := strings.TrimSpace(gitOutput(t, dir, "rev-parse", state+"^"))
	if parent == "" {
		t.Fatal("the state has no parent to compare against")
	}
	if files := strings.TrimSpace(gitOutput(t, dir, "ls-tree", "-r", "--name-only", parent)); files != "" {
		t.Errorf("the base of an empty repository holds files: %q", files)
	}
	if head := strings.TrimSpace(gitOutput(t, dir, "branch", "--show-current")); head != "main" {
		t.Errorf("the branch changed to %q", head)
	}
}
