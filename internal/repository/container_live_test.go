package repository

import (
	"context"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/FleetingEcho/lazygitGo/internal/sshworkspace"
	"github.com/FleetingEcho/lazygitGo/internal/workspace"
)

// TestContainerSessionLive opens a repository in a real container, named as in
// TestContainerLive, and reads it.
func TestContainerSessionLive(t *testing.T) {
	engine, name, ok := strings.Cut(os.Getenv("LAZYGITGO_TEST_CONTAINER"), ":")
	root := os.Getenv("LAZYGITGO_TEST_CONTAINER_REPO")
	if !ok || root == "" {
		t.Skip("set LAZYGITGO_TEST_CONTAINER and LAZYGITGO_TEST_CONTAINER_REPO")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	connector, err := sshworkspace.NewConnector(sshworkspace.NewMemorySecretStore(), t.TempDir()+"/known_hosts", nil)
	if err != nil {
		t.Fatal(err)
	}
	profile := sshworkspace.ContainerProfile(engine, name)
	start := time.Now()
	client, err := connector.Connect(ctx, profile)
	if err != nil {
		t.Fatal(err)
	}
	session, err := OpenSSHWorkspace(ctx, client, workspace.Location{Kind: workspace.SSH, ProfileID: profile.ID, Root: root}, client)
	if err != nil {
		t.Fatal(err)
	}
	defer closeSession(session)
	snapshot, err := session.Snapshot(ctx)
	if err != nil {
		t.Fatal(err)
	}
	took := time.Since(start)
	t.Logf("connect, open and first snapshot %v: %d commits, %d branches, %d files changed",
		took, len(snapshot.Commits), len(snapshot.Branches), len(snapshot.Files))
	if took > 5*time.Second {
		t.Errorf("opening took %v", took)
	}
	start = time.Now()
	if _, err := session.Snapshot(ctx); err != nil {
		t.Fatal(err)
	}
	t.Logf("a snapshot again %v", time.Since(start))
	if len(snapshot.Commits) == 0 || len(snapshot.Branches) == 0 {
		t.Errorf("nothing read: %+v", snapshot)
	}

	// gh runs on this machine, outside any repository, and is told the project.
	was := runLocalHostingCommand
	defer func() { runLocalHostingCommand = was }()
	var directory string
	var remotes []string
	runLocalHostingCommand = func(ctx context.Context, dir, program string, arguments []string) (string, error) {
		directory = dir
		remotes, _ = ctx.Value(wslRemotesKey{}).([]string)
		return "[]", nil
	}
	gs := session.(*gitSession)
	if _, err := gs.runHosting(ctx, "gh", []string{"pr", "list"}); err != nil {
		t.Fatal(err)
	}
	if directory != os.TempDir() || len(remotes) == 0 && len(snapshot.Remotes) > 0 {
		t.Errorf("gh ran in %q with remotes %v", directory, remotes)
	}
}

func closeSession(session Session) {
	if closer, ok := session.(interface{ Close() error }); ok {
		_ = closer.Close()
	}
}
