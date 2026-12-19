package app

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
	"github.com/FleetingEcho/lazygitGo/internal/sshintegration"
	"github.com/FleetingEcho/lazygitGo/internal/sshworkspace"
	"github.com/FleetingEcho/lazygitGo/internal/workspace"
)

func sshBrowserTestApp(t *testing.T) (*app, chan func()) {
	t.Helper()
	a := newApp(fakeOpener{})
	a.settingsLoaded = true
	a.settings.SSHProfiles = []sshworkspace.Profile{{ID: "server", Name: "Server", Host: "example.test", Username: "git", AuthMode: sshworkspace.AuthAgent, DefaultRoot: "~"}}
	updates := make(chan func(), 10)
	a.update = func(fn func()) { updates <- fn }
	a.openSSHWorkspacePicker()
	a.selectSSHWorkspaceProfile("server")
	return a, updates
}

func applySSHBrowserUpdate(t *testing.T, updates chan func()) {
	t.Helper()
	select {
	case fn := <-updates:
		fn()
	case <-time.After(3 * time.Second):
		t.Fatal("SSH browser update timed out")
	}
}

func TestSSHBrowserNavigationAndStaleResults(t *testing.T) {
	a, updates := sshBrowserTestApp(t)
	repaints := make(chan bool, 4)
	a.updateChanged = func(fn func() bool) {
		updates <- func() { repaints <- fn() }
	}
	requests := make(chan string, 4)
	release := make(chan struct{})
	a.sshBrowseFolder = func(_ context.Context, _ sshworkspace.Profile, root string, _ bool) (sshFolderListing, error) {
		requests <- root
		if root == "/old" {
			<-release
		}
		return sshFolderListing{Root: root}, nil
	}
	a.loadSSHFolder("/old", false, false)
	<-requests
	a.loadSSHFolder("/new", false, false)
	<-requests
	applySSHBrowserUpdate(t, updates)
	if !<-repaints {
		t.Fatal("current listing did not request its one repaint")
	}
	close(release)
	applySSHBrowserUpdate(t, updates)
	if <-repaints {
		t.Fatal("stale listing requested a repaint")
	}
	if a.ssh.browser.Listing.Root != "/new" {
		t.Fatal("stale listing replaced current folder")
	}
	a.loadSSHFolder("/closed", false, false)
	<-requests
	a.closeSSHWorkspacePicker()
	applySSHBrowserUpdate(t, updates)
	if <-repaints {
		t.Fatal("closed browser completion requested a repaint")
	}
	if a.ssh.workspaceOpen || a.ssh.workspaceResolving {
		t.Fatal("closed browser reopened from background result")
	}
}

func TestSSHNotRepositoryReturnsToBrowser(t *testing.T) {
	a, updates := sshBrowserTestApp(t)
	a.closeSSHWorkspacePicker()
	a.sshBrowseFolder = func(context.Context, sshworkspace.Profile, string, bool) (sshFolderListing, error) {
		return sshFolderListing{Root: "/root"}, nil
	}
	a.setOpenError("ssh://server/root", a.generation, repository.ErrNotRepository)
	applySSHBrowserUpdate(t, updates)
	if !a.ssh.workspaceOpen || a.ssh.browser.Listing.Root != "/root" || a.offerInitPath != "" || a.ssh.browser.AllowInit {
		t.Fatal("plain SSH folder did not return to safe browser")
	}
}

func TestSSHNotRepositoryRecoveryReadsOnlyRequestedRoot(t *testing.T) {
	a, updates := sshBrowserTestApp(t)
	a.opener = appSSHRepositoryOpener{}
	requests := make(chan string, 2)
	a.sshBrowseFolder = func(_ context.Context, _ sshworkspace.Profile, root string, _ bool) (sshFolderListing, error) {
		requests <- root
		return sshFolderListing{Root: root}, nil
	}
	a.setOpenError("ssh://server/custom/repository", a.generation, repository.ErrNotRepository)
	applySSHBrowserUpdate(t, updates)
	if got := <-requests; got != "/custom/repository" {
		t.Fatalf("recovery requested %q before or instead of its repository", got)
	}
	select {
	case root := <-requests:
		t.Fatalf("recovery made a redundant %q read", root)
	default:
	}
	if !a.ssh.workspaceOpen || a.ssh.browser.Listing.Root != "/custom/repository" {
		t.Fatal("recovery did not leave the requested repository in the browser")
	}
}

func TestSSHBrowserRealOpenSSH(t *testing.T) {
	server := sshintegration.Start(t)
	connector, err := sshworkspace.NewConnector(server.SecretStore, filepath.Join(t.TempDir(), "known_hosts"), func(sshworkspace.HostKeyInfo) (bool, error) { return true, nil })
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	client, err := connector.Connect(ctx, server.Profile)
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()
	root := t.TempDir()
	if err := os.Mkdir(filepath.Join(root, "project"), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "hello.txt"), []byte("hello"), 0644); err != nil {
		t.Fatal(err)
	}

	if _, err := repository.OpenSSHWorkspace(ctx, client, workspace.Location{Kind: workspace.SSH, ProfileID: server.Profile.ID, Root: root}, nil); !errors.Is(err, repository.ErrNotRepository) {
		t.Fatalf("plain repository error=%v", err)
	}
	listing, err := readSSHFolder(ctx, client, root, false)
	if err != nil {
		t.Fatal(err)
	}
	if listing.Repository || len(listing.Entries) != 2 || listing.Entries[0].Name() != "project" {
		t.Fatalf("plain folder = %+v", listing)
	}
	if _, err := os.Stat(filepath.Join(root, ".git")); !os.IsNotExist(err) {
		t.Fatal("browsing created .git")
	}

	if _, err := createSSHBrowserEntry(ctx, client, root, "created folder", true); err != nil {
		t.Fatal(err)
	}
	if _, err := createSSHBrowserEntry(ctx, client, root, "created file.txt", false); err != nil {
		t.Fatal(err)
	}
	if _, err := createSSHBrowserEntry(ctx, client, root, "hello.txt", false); err == nil {
		t.Fatal("existing file was overwritten")
	}
	contents, err := os.ReadFile(filepath.Join(root, "hello.txt"))
	if err != nil || string(contents) != "hello" {
		t.Fatalf("original contents=%q error=%v", contents, err)
	}
	if _, err := createSSHBrowserEntry(ctx, client, root, "created folder", true); err == nil {
		t.Fatal("existing folder was silently reused")
	}
	if _, err := createSSHBrowserEntry(ctx, client, root, "../escape", false); err == nil {
		t.Fatal("path traversal accepted")
	}
	listing, err = readSSHFolder(ctx, client, root, true)
	if err != nil || !listing.Repository {
		t.Fatalf("initialized listing=%+v err=%v", listing, err)
	}
	nested, err := readSSHFolder(ctx, client, filepath.Join(root, "project"), true)
	if err != nil || !nested.Repository {
		t.Fatalf("nested listing=%+v err=%v", nested, err)
	}
	if _, err := os.Stat(filepath.Join(root, "project", ".git")); !os.IsNotExist(err) {
		t.Fatal("created a nested repository inside an existing worktree")
	}
	_, err = readSSHFolder(ctx, client, filepath.Join(root, "missing"), false)
	if err == nil || strings.Contains(err.Error(), "not a Git repository") {
		t.Fatalf("missing-directory error=%v", err)
	}
}

func TestSSHBrowserOpenNonRepositoryNotifies(t *testing.T) {
	a, updates := sshBrowserTestApp(t)
	a.sshBrowseFolder = func(_ context.Context, _ sshworkspace.Profile, root string, initialize bool) (sshFolderListing, error) {
		if initialize {
			t.Error("creation was not enabled")
		}
		return sshFolderListing{Root: root}, nil
	}
	a.loadSSHFolder("/plain", false, false)
	applySSHBrowserUpdate(t, updates)
	if len(a.pendingToasts) != 0 {
		t.Fatal("browsing emitted a non-repository notification")
	}
	a.openSelectedSSHWorkspace()
	applySSHBrowserUpdate(t, updates)
	if !a.ssh.workspaceOpen || len(a.pendingToasts) != 1 || a.pendingToasts[0].title != "This folder is not a Git repository" {
		t.Fatalf("Open did not explain missing Git repository: %+v", a.pendingToasts)
	}
}

func TestSSHBrowserDefaultPathIsHome(t *testing.T) {
	a, updates := sshBrowserTestApp(t)
	a.settings.SSHProfiles[0].DefaultRoot = ""
	a.selectSSHWorkspaceProfile("server")
	if a.ssh.workspaceRoot != "/home" {
		t.Fatalf("default selected path=%q", a.ssh.workspaceRoot)
	}
	a.sshBrowseFolder = func(_ context.Context, _ sshworkspace.Profile, root string, _ bool) (sshFolderListing, error) {
		if root != "/home" {
			t.Errorf("default browse path=%q", root)
		}
		return sshFolderListing{Root: root}, nil
	}
	a.loadSSHFolder("", false, false)
	applySSHBrowserUpdate(t, updates)
	if a.ssh.workspaceRoot != "/home" || a.ssh.browser.Listing.Root != "/home" {
		t.Fatal("default explorer path is not /home")
	}
}

func TestSSHBrowserUsesSelectedProfileDefault(t *testing.T) {
	for _, saved := range []string{"~", "~/projects", "/", "/custom/repository"} {
		t.Run(saved, func(t *testing.T) {
			a, updates := sshBrowserTestApp(t)
			a.settings.SSHProfiles[0].DefaultRoot = saved
			a.ssh.workspaceRoot = "/previous"
			a.closeSSHWorkspacePicker()
			a.openSSHWorkspacePicker()
			a.selectSSHWorkspaceProfile("server")
			if a.ssh.workspaceRoot != saved {
				t.Fatalf("selected path = %q, want %q", a.ssh.workspaceRoot, saved)
			}
			a.sshBrowseFolder = func(_ context.Context, _ sshworkspace.Profile, root string, _ bool) (sshFolderListing, error) {
				if root != saved {
					t.Errorf("empty path browsed %q, want %q", root, saved)
				}
				resolved, err := sshworkspace.ResolveRemotePath("/home/git", root)
				return sshFolderListing{Root: resolved}, err
			}
			a.loadSSHFolder("", false, false)
			applySSHBrowserUpdate(t, updates)
		})
	}
}
