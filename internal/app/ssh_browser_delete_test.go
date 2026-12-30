package app

import (
	"context"
	"image/color"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/FleetingEcho/lazygitGo/internal/sshintegration"
	"github.com/FleetingEcho/lazygitGo/internal/sshworkspace"
	"github.com/egoist/mygo/ui"
)

func TestSSHBrowserDeleteRealOpenSSH(t *testing.T) {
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

	root, outside := t.TempDir(), t.TempDir()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	must(os.MkdirAll(filepath.Join(root, "folder", "inner"), 0o755))
	must(os.WriteFile(filepath.Join(root, "folder", "inner", "a.txt"), []byte("a"), 0o644))
	must(os.WriteFile(filepath.Join(root, "file.txt"), []byte("f"), 0o644))
	must(os.WriteFile(filepath.Join(outside, "keep.txt"), []byte("keep"), 0o644))
	must(os.Symlink(outside, filepath.Join(root, "link")))

	if _, err := removeSSHBrowserEntry(ctx, client, root, "file.txt"); err != nil {
		t.Fatalf("delete a file: %v", err)
	}
	if _, err := os.Stat(filepath.Join(root, "file.txt")); !os.IsNotExist(err) {
		t.Fatal("file remains")
	}
	if _, err := removeSSHBrowserEntry(ctx, client, root, "folder"); err != nil {
		t.Fatalf("delete a folder: %v", err)
	}
	if _, err := os.Stat(filepath.Join(root, "folder")); !os.IsNotExist(err) {
		t.Fatal("folder remains")
	}
	// A link is removed itself; what it points to stays.
	listing, err := removeSSHBrowserEntry(ctx, client, root, "link")
	if err != nil {
		t.Fatalf("delete a link: %v", err)
	}
	if _, err := os.Stat(filepath.Join(outside, "keep.txt")); err != nil {
		t.Fatalf("deleting the link reached its target: %v", err)
	}
	if len(listing.Entries) != 0 {
		t.Fatalf("listing after deleting everything = %+v", listing.Entries)
	}
	must(os.MkdirAll(filepath.Join(root, ".git", "objects"), 0o755))
	if _, err := removeSSHBrowserEntry(ctx, client, root, ".git"); err != nil {
		t.Fatalf("delete .git: %v", err)
	}
	if _, err := os.Stat(filepath.Join(root, ".git")); !os.IsNotExist(err) {
		t.Fatal(".git remains")
	}
	for _, bad := range []string{"..", ".", "../x", "a/b", ""} {
		if _, err := removeSSHBrowserEntry(ctx, client, root, bad); err == nil {
			t.Fatalf("accepted the name %q", bad)
		}
	}
}

// Delete asks first: nothing is removed until the dialog is confirmed.
func TestSSHBrowserDeleteAsksBeforeRemoving(t *testing.T) {
	a, updates := sshBrowserTestApp(t)
	a.updateChanged = func(fn func() bool) { updates <- func() { fn() } }
	a.ssh.workspaceRoot = "/srv"
	a.ssh.browser.Listing = sshFolderListing{Root: "/srv"}
	removed := make(chan string, 1)
	a.sshDeleteEntry = func(_ context.Context, _ sshworkspace.Profile, root, name string) (sshFolderListing, error) {
		removed <- root + "/" + name
		return sshFolderListing{Root: root}, nil
	}

	a.askDeleteSSHBrowserEntry(sshBrowserEntry{name: "..", parent: true})
	if a.confirm != nil {
		t.Fatal("the parent entry can be deleted")
	}
	a.askDeleteSSHBrowserEntry(sshBrowserEntry{name: "old", target: "/srv/old"})
	if a.confirm == nil || !a.confirm.destructive {
		t.Fatal("Delete did not ask for a destructive confirmation")
	}
	select {
	case got := <-removed:
		t.Fatalf("removed %s before the confirmation", got)
	default:
	}
	a.confirm.run()
	applySSHBrowserUpdate(t, updates)
	select {
	case got := <-removed:
		if got != "/srv/old" {
			t.Fatalf("removed %q", got)
		}
	default:
		t.Fatal("nothing was removed after confirming")
	}
}

// The entry a right-click lands on is highlighted while its menu is open, and
// loses the highlight when the menu closes.
func TestSSHBrowserRightClickHighlightsTheEntry(t *testing.T) {
	a, _ := sshBrowserTestApp(t)
	a.ssh.workspaceRoot = "/srv"
	a.ssh.browser.Listing = sshFolderListing{Root: "/srv", Entries: []os.FileInfo{
		remoteTestFileInfo{name: "alpha", mode: os.ModeDir},
		remoteTestFileInfo{name: "beta", mode: os.ModeDir},
	}}
	tester := ui.NewTester(a.view, 1280, 900)
	t.Cleanup(tester.Close)
	redraw()
	tester.Frame()
	row, ok := tester.Find("Browse remote folder /srv/beta")
	if !ok {
		row, ok = tester.Find("Browse remote folder beta")
	}
	if !ok {
		t.Fatalf("beta row missing: %q", tester.Texts())
	}
	// A point on the row's empty right side, away from the icon and the name.
	at := func() color.RGBA {
		tester.Frame()
		return tester.Image().RGBAAt(int(row.X+row.W-40), int(row.Y+row.H/2))
	}
	before := at()
	if err := tester.RightClick("Browse remote folder beta"); err != nil {
		t.Fatalf("right-click the row: %v", err)
	}
	redraw()
	during := at()
	if during == before {
		t.Fatalf("the right-clicked row is not highlighted: %v before and during", before)
	}
	if a.ssh.browser.MenuTarget != "beta" {
		t.Fatalf("the menu is about %q, not beta", a.ssh.browser.MenuTarget)
	}
	tester.Key(0, ui.KeyEscape)
	redraw()
	// The pointer is still over the row, so it keeps the ordinary hover colour:
	// only the menu's highlight must be gone.
	if after := at(); after == during {
		t.Fatalf("the highlight stayed after the menu closed: %v", after)
	}
}

// .git can be deleted from the browser, but only after a confirmation that says
// what it is. Nothing is dropped silently.
func TestSSHBrowserDeleteOfGitDataWarns(t *testing.T) {
	a, _ := sshBrowserTestApp(t)
	a.ssh.workspaceRoot = "/srv"
	a.ssh.browser.Listing = sshFolderListing{Root: "/srv"}
	a.askDeleteSSHBrowserEntry(sshBrowserEntry{name: ".git", target: "/srv/.git"})
	if a.confirm == nil {
		t.Fatal("Delete on .git did nothing")
	}
	if !a.confirm.destructive || a.confirm.title != tr("Delete repository data") {
		t.Fatalf("confirmation = %+v", a.confirm)
	}
}

// From the menu: right-click an entry, choose Delete, and the confirmation
// shows over the picker. Confirming removes the entry and reloads the folder.
func TestSSHBrowserDeleteFromTheMenu(t *testing.T) {
	a, updates := sshBrowserTestApp(t)
	a.updateChanged = func(fn func() bool) { updates <- func() { fn() } }
	a.ssh.workspaceRoot = "/srv"
	a.ssh.browser.Listing = sshFolderListing{Root: "/srv", Entries: []os.FileInfo{
		remoteTestFileInfo{name: "alpha", mode: os.ModeDir},
		remoteTestFileInfo{name: "beta", mode: os.ModeDir},
	}}
	removed := make(chan string, 1)
	a.sshDeleteEntry = func(_ context.Context, _ sshworkspace.Profile, root, name string) (sshFolderListing, error) {
		removed <- root + "/" + name
		return sshFolderListing{Root: root, Entries: []os.FileInfo{remoteTestFileInfo{name: "alpha", mode: os.ModeDir}}}, nil
	}
	tester := ui.NewTester(a.view, 1280, 900)
	t.Cleanup(tester.Close)
	redraw()
	tester.Frame()
	if err := tester.RightClick("Browse remote folder beta"); err != nil {
		t.Fatalf("right-click: %v", err)
	}
	redraw()
	tester.Frame()
	if err := tester.Click("Delete"); err != nil {
		t.Fatalf("choose Delete: %v (texts %q)", err, tester.Texts())
	}
	redraw()
	tester.Frame()
	if a.confirm == nil {
		t.Fatalf("Delete showed no confirmation: %q", tester.Texts())
	}
	if !tester.HasText("Delete remote folder") {
		t.Fatalf("the confirmation is not on screen: %q", tester.Texts())
	}
	if err := tester.Click("Delete"); err != nil {
		t.Fatalf("confirm: %v", err)
	}
	applySSHBrowserUpdate(t, updates)
	select {
	case got := <-removed:
		if got != "/srv/beta" {
			t.Fatalf("removed %q", got)
		}
	default:
		t.Fatal("confirming removed nothing")
	}
	if len(a.ssh.browser.Listing.Entries) != 1 {
		t.Fatalf("the folder was not reloaded: %+v", a.ssh.browser.Listing.Entries)
	}
}
