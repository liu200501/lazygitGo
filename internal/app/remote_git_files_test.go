package app

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/FleetingEcho/lazygitGo/internal/sshintegration"
	"github.com/FleetingEcho/lazygitGo/internal/sshworkspace"
)

func TestRemoteGitFileListingRealOpenSSH(t *testing.T) {
	server := sshintegration.Start(t)
	connector, err := sshworkspace.NewConnector(server.SecretStore, filepath.Join(t.TempDir(), "known_hosts"), func(sshworkspace.HostKeyInfo) (bool, error) { return true, nil })
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()
	client, err := connector.Connect(ctx, server.Profile)
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()
	root := t.TempDir()
	git := func(args ...string) {
		t.Helper()
		if out, err := exec.Command("git", append([]string{"-C", root}, args...)...).CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v %s", args, err, out)
		}
	}
	git("init", "-q")
	if names, err := listRemoteCodeFiles(ctx, client, root); err != nil || len(names) != 0 {
		t.Fatalf("empty repository = %q %v", names, err)
	}
	for _, dir := range []string{"empty", "子 目录"} {
		if err := os.Mkdir(filepath.Join(root, dir), 0700); err != nil {
			t.Fatal(err)
		}
	}
	for _, name := range []string{"子 目录/it's $x.go", "-dash", "deleted", "untracked"} {
		if err := os.WriteFile(filepath.Join(root, name), []byte("x"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Symlink("-dash", filepath.Join(root, "link")); err != nil {
		t.Fatal(err)
	}
	git("add", "--", "子 目录", "-dash", "deleted", "link")
	if err := os.Remove(filepath.Join(root, "deleted")); err != nil {
		t.Fatal(err)
	}
	names, err := listRemoteCodeFiles(ctx, client, root)
	if want := []string{"-dash", "untracked", "子 目录/it's $x.go"}; err != nil || !slices.Equal(names, want) {
		t.Fatalf("files = %q %v, want %q", names, err, want)
	}
	if got := listRemoteCodeEmptyDirectories(ctx, client, root); !slices.Equal(got, []string{"empty"}) {
		t.Fatalf("empty directories = %q", got)
	}
	if _, err := listRemoteCodeFiles(ctx, client, t.TempDir()); err == nil {
		t.Fatal("listing outside a repository must fail")
	}
}
