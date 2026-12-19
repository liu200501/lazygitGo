package repository

import (
	"context"
	"testing"
)

func TestForgetRemoteBranchLeavesTheServerAlone(t *testing.T) {
	server, dir := t.TempDir(), t.TempDir()
	runGit(t, server, "init", "-b", "main")
	runGit(t, server, "-c", "user.name=t", "-c", "user.email=t@example.com", "-c", "commit.gpgsign=false", "commit", "--allow-empty", "-m", "first")
	runGit(t, dir, "init", "-b", "work")
	runGit(t, dir, "remote", "add", "origin", server)
	runGit(t, dir, "fetch", "origin")
	session, err := (Opener{}).Open(context.Background(), dir)
	if err != nil {
		t.Fatal(err)
	}
	if err := session.(RemoteTrackingSession).ForgetRemoteBranch(context.Background(), "origin", "main"); err != nil {
		t.Fatal(err)
	}
	runGitExpectFailure(t, dir, "show-ref", "--verify", "refs/remotes/origin/main")
	runGit(t, server, "show-ref", "--verify", "refs/heads/main")
}
