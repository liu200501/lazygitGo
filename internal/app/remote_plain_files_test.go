package app

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/FleetingEcho/lazygitGo/internal/sshintegration"
	"github.com/FleetingEcho/lazygitGo/internal/sshworkspace"
	"github.com/FleetingEcho/lazygitGo/internal/workspace"
)

func TestPlainRemoteEditorFilesRealOpenSSH(t *testing.T) {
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
	for _, dir := range []string{"empty", "子 目录/.git", "子 目录/src"} {
		if err := os.MkdirAll(filepath.Join(root, dir), 0700); err != nil {
			t.Fatal(err)
		}
	}
	for _, name := range []string{"子 目录/src/main.go", "子 目录/.git/HEAD", ".hidden"} {
		if err := os.WriteFile(filepath.Join(root, name), []byte("x"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Symlink(root, filepath.Join(root, "loop")); err != nil {
		t.Fatal(err)
	}
	result, err := client.Run(ctx, root, "git", "ls-files")
	if err == nil || result.ExitCode != 128 {
		t.Fatalf("expected non-repository exit 128, got %d %v", result.ExitCode, err)
	}
	a := newApp(fakeOpener{})
	a.pathUserData = t.TempDir()
	a.state = stateReady
	a.location = workspace.Location{Kind: workspace.SSH, Root: root, ProfileID: server.Profile.ID}
	a.snapshot.Root = root
	a.plainRemote = &plainRemoteFolder{client: client, root: root}
	a.workspaceTab = sectionCode
	updates := newUpdates()
	a.update = updates.update
	defer a.repositoryWork.Cancel()
	load := func() {
		a.requestCodeFiles()
		for a.code.filesLoading {
			updates.waitForUpdate(t)
		}
		if a.code.filesError != "" || !slices.Equal(a.code.files, []string{".hidden", "子 目录/src/main.go"}) {
			t.Fatalf("files %q error %q", a.code.files, a.code.filesError)
		}
	}
	load()
	if !a.code.extraDirectories["empty"] {
		t.Fatal("missing empty directory")
	}
	if err := os.Remove(filepath.Join(root, "empty")); err != nil {
		t.Fatal(err)
	}
	load()
	if a.code.extraDirectories["empty"] {
		t.Fatal("deleted directory remained after refresh")
	}
}
