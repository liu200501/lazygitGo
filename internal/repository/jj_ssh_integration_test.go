package repository

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/FleetingEcho/lazygitGo/internal/sshintegration"
	"github.com/FleetingEcho/lazygitGo/internal/sshworkspace"
	"github.com/FleetingEcho/lazygitGo/internal/workspace"
)

// A repository with only .jj opens over SSH, and part of a file can be moved.
func TestJJOnlyRealSSH(t *testing.T) {
	requireJJ(t)
	// sshd's own PATH does not reach a jj put elsewhere.
	t.Setenv(sshintegration.PathEnvironment, os.Getenv("PATH"))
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
	if out, err := client.Run(ctx, "/", "jj", "--version"); err != nil {
		t.Skipf("the SSH login has no jj on its PATH: %s", out.Output)
	}

	dir := t.TempDir()
	runJJ(t, dir, "git", "init", "--no-colocate")
	lines := strings.Repeat("line\n", 20)
	writeFile(t, filepath.Join(dir, "a.txt"), lines)
	runJJ(t, dir, "commit", "-m", "base")
	writeFile(t, filepath.Join(dir, "a.txt"), "top\n"+lines+"bottom\n")
	writeFile(t, filepath.Join(dir, "new.log"), "log\n")

	SetJJEnabled(true)
	t.Cleanup(func() { SetJJEnabled(false) })
	session, err := OpenSSHWorkspace(ctx, client, workspace.Location{Kind: workspace.SSH, ProfileID: server.Profile.ID, Root: dir}, nil)
	if err != nil {
		t.Fatal(err)
	}
	s := session.(*gitSession)
	snap := jjTestView(t, s)
	at := slices.IndexFunc(snap.Files, func(f File) bool { return f.Path == "new.log" })
	if at < 0 || len(snap.Files) != 2 {
		t.Fatalf("files %+v", snap.Files)
	}
	snap = jjApply(t, s, snap, JJAction{Kind: JJIgnore, Files: snap.Files[at : at+1]})
	if slices.ContainsFunc(snap.Files, func(f File) bool { return f.Path == "new.log" }) {
		t.Fatal("the ignored file is still tracked")
	}
	patch := "--- a/a.txt\n+++ b/a.txt\n@@ -1,3 +1,4 @@\n+top\n line\n line\n line\n"
	jjApply(t, s, snap, JJAction{Kind: JJHunkSquash, Target: snap.HeadHash, Paths: []string{"a.txt"}, Patch: patch})
	if got := jjTestRead(t, s, "file", "show", "-r", "@-", "root-file:\"a.txt\""); got != "top\n"+lines {
		t.Fatalf("the parent holds %q", got)
	}
}

func requireJJ(t *testing.T) {
	t.Helper()
	if _, err := exec.LookPath("jj"); err != nil {
		t.Skip("jj is not installed")
	}
}
