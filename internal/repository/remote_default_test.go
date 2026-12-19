package repository

import (
	"context"
	"testing"
)

func TestSnapshotNamesEachRemotesDefaultBranch(t *testing.T) {
	dir := t.TempDir()
	runGit(t, dir, "init", "-b", "main")
	runGit(t, dir, "-c", "user.name=t", "-c", "user.email=t@example.com", "-c", "commit.gpgsign=false", "commit", "--allow-empty", "-m", "first")
	for _, remote := range []string{"origin", "other"} {
		runGit(t, dir, "remote", "add", remote, t.TempDir())
		runGit(t, dir, "update-ref", "refs/remotes/"+remote+"/trunk", "HEAD")
	}
	runGit(t, dir, "symbolic-ref", "refs/remotes/origin/HEAD", "refs/remotes/origin/trunk")
	session, err := (Opener{}).Open(context.Background(), dir)
	if err != nil {
		t.Fatal(err)
	}
	_, remotes, err := session.(*gitSession).snapshotBranches(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]string{}
	for _, remote := range remotes {
		got[remote.Name] = remote.DefaultBranch
	}
	if got["origin"] != "trunk" || got["other"] != "" {
		t.Fatalf("default branches: %v", got)
	}
}
