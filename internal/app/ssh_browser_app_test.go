package app

import (
	"context"
	"fmt"
	"os"
	"testing"

	"github.com/FleetingEcho/lazygitGo/internal/sshworkspace"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func TestSSHBrowserOpenInitializesOnlyWithOptIn(t *testing.T) {
	a, updates := sshBrowserTestApp(t)
	var initialized bool
	a.sshBrowseFolder = func(_ context.Context, _ sshworkspace.Profile, root string, initialize bool) (sshFolderListing, error) {
		initialized = initialize
		return sshFolderListing{Root: "/home/git", Repository: initialize, Entries: []os.FileInfo{remoteTestFileInfo{name: "project", mode: os.ModeDir}}}, nil
	}
	var opened string
	a.claimOpen = func(root string) bool { opened = root; return true }
	a.openSelectedSSHWorkspace()
	applySSHBrowserUpdate(t, updates)
	if initialized || opened != "" || !a.ssh.workspaceOpen || a.ssh.browser.AllowInit {
		t.Fatal("plain folder opened or initialized without permission")
	}
	tester := ui.NewTester(a.view, 1280, 900)
	t.Cleanup(tester.Close)
	redraw()
	tester.Frame()
	if !tester.HasText("This folder is not a Git repository") || !tester.HasText("Allow creating a Git repository") {
		t.Fatalf("missing plain-folder choices: %v", tester.Texts())
	}
	if tester.HasText("Initialize repository") {
		t.Fatal("separate initialize button remains")
	}
	if err := tester.Click("Allow creating a Git repository"); err != nil {
		t.Fatal(err)
	}
	redraw()
	tester.Frame()
	if err := tester.Click("Open selected SSH workspace"); err != nil {
		t.Fatal(err)
	}
	redraw()
	tester.Frame()
	if a.confirm != nil {
		t.Fatal("Open unexpectedly required a second confirmation")
	}
	applySSHBrowserUpdate(t, updates)
	if !initialized || opened != "ssh://server/home/git" {
		t.Fatalf("initialize=%v open=%q", initialized, opened)
	}
	a.openSSHWorkspacePicker()
	if a.ssh.browser.AllowInit {
		t.Fatal("initialization permission survived reopening")
	}
}

func TestSSHBrowserVirtualizesLargeFolder(t *testing.T) {
	a, _ := sshBrowserTestApp(t)
	entries := make([]os.FileInfo, 5000)
	for index := range entries {
		entries[index] = remoteTestFileInfo{name: fmt.Sprintf("entry-%04d", index), mode: os.ModeDir}
	}
	a.ssh.workspaceRoot = "/large"
	a.ssh.browser.Listing = sshFolderListing{Root: "/large", Entries: entries}
	tester := ui.NewTester(a.view, 1280, 900)
	t.Cleanup(tester.Close)
	redraw()
	tester.Frame()
	if tester.HasText("entry-4999") {
		t.Fatal("large folder built an entry thousands of rows outside its viewport")
	}
	redraw()
	tester.Frame()
	a.ssh.browser.List.ScrollTo(len(entries), s.End)
	redraw()
	tester.Frame()
	if !tester.HasText("entry-4999") {
		t.Fatal("virtualized folder cannot scroll to its last entry")
	}
}

func TestSSHBrowserFolderButtons(t *testing.T) {
	a, updates := sshBrowserTestApp(t)
	a.ssh.workspaceRoot = "/home/git"
	a.sshBrowseFolder = func(_ context.Context, _ sshworkspace.Profile, root string, _ bool) (sshFolderListing, error) {
		return sshFolderListing{Root: root, Entries: []os.FileInfo{remoteTestFileInfo{name: "project", mode: os.ModeDir}, remoteTestFileInfo{name: "notes.txt"}}}, nil
	}
	tester := ui.NewTester(a.view, 1280, 900)
	t.Cleanup(tester.Close)
	redraw()
	tester.Frame()
	if err := tester.Click("Browse remote folder"); err != nil {
		t.Fatal(err)
	}
	applySSHBrowserUpdate(t, updates)
	redraw()
	tester.Frame()
	if !tester.HasText("notes.txt") {
		t.Fatal("file entries missing")
	}
	if err := tester.Click("Browse remote folder project"); err != nil {
		t.Fatal(err)
	}
	applySSHBrowserUpdate(t, updates)
	redraw()
	tester.Frame()
	if a.ssh.workspaceRoot != "/home/git/project" {
		t.Fatalf("child path=%q", a.ssh.workspaceRoot)
	}
	if !tester.HasText("..") {
		t.Fatal("parent folder entry is missing")
	}
	if a.ssh.browser.AllowInit {
		t.Fatal("browsing enabled repository creation")
	}
	if err := tester.Click("Parent folder"); err != nil {
		t.Fatal(err)
	}
	applySSHBrowserUpdate(t, updates)
	redraw()
	tester.Frame()
	if a.ssh.workspaceRoot != "/home/git" {
		t.Fatalf("parent path=%q", a.ssh.workspaceRoot)
	}
	if dir := os.Getenv("MYGO_SHOTS"); dir != "" {
		saveScreenshot(t, dir, "ssh-folder-browser", tester)
	}
}

func TestSSHBrowserEditedPathRefreshesAndWarns(t *testing.T) {
	a, updates := sshBrowserTestApp(t)
	a.ssh.workspaceRoot = ""
	requests := make(chan string, 4)
	a.sshBrowseFolder = func(_ context.Context, _ sshworkspace.Profile, root string, _ bool) (sshFolderListing, error) {
		requests <- root
		if root == "/missing" {
			return sshFolderListing{}, os.ErrNotExist
		}
		return sshFolderListing{Root: root}, nil
	}
	tester := ui.NewTester(a.view, 1280, 900)
	t.Cleanup(tester.Close)
	redraw()
	tester.Frame()
	if err := tester.Click("SSH workspace remote folder"); err != nil {
		t.Fatal(err)
	}
	tester.Type("/project")
	redraw()
	tester.Frame()
	applySSHBrowserUpdate(t, updates)
	redraw()
	tester.Frame()
	if a.ssh.browser.Listing.Root != "/project" || a.ssh.workspaceRoot != "/project" {
		t.Fatalf("typed path and listing disagree: path=%q listing=%q", a.ssh.workspaceRoot, a.ssh.browser.Listing.Root)
	}
	// A later edit cancels the earlier pending refresh and hides the old folder.
	a.ssh.workspaceRoot = "/superseded"
	a.editSSHFolderPath()
	a.ssh.workspaceRoot = "/missing"
	a.editSSHFolderPath()
	if a.ssh.browser.Listing.Root != "" {
		t.Fatal("old listing remained under an edited path")
	}
	applySSHBrowserUpdate(t, updates)
	redraw()
	tester.Frame()
	if !tester.HasText("Remote folder does not exist.") || a.ssh.browser.Listing.Root != "" {
		t.Fatalf("missing path has no warning: %v", tester.Texts())
	}
	close(requests)
	for root := range requests {
		if root == "/superseded" {
			t.Fatal("superseded path was fetched")
		}
	}
}

func TestSSHBrowserContextMenuCreatesInDisplayedFolder(t *testing.T) {
	for _, directory := range []bool{false, true} {
		t.Run(fmt.Sprint(directory), func(t *testing.T) {
			a, updates := sshBrowserTestApp(t)
			a.ssh.workspaceRoot = "/home/git"
			a.ssh.browser.Listing = sshFolderListing{Root: "/home/git", Entries: []os.FileInfo{remoteTestFileInfo{name: "project", mode: os.ModeDir}}}
			var createdRoot, createdName string
			var createdDirectory bool
			a.sshCreateEntry = func(_ context.Context, _ sshworkspace.Profile, root, name string, isDir bool) (sshFolderListing, error) {
				createdRoot, createdName, createdDirectory = root, name, isDir
				return sshFolderListing{Root: root, Entries: []os.FileInfo{remoteTestFileInfo{name: name}}}, nil
			}
			tester := ui.NewTester(a.view, 1280, 900)
			t.Cleanup(tester.Close)
			redraw()
			tester.Frame()
			target := "Browse remote folder project"
			if directory {
				target = "Remote folder contents"
			}
			if err := tester.RightClick(target); err != nil {
				t.Fatal(err)
			}
			redraw()
			tester.Frame()
			menuLabel := "New File"
			if directory {
				menuLabel = "New Folder"
			}
			if err := tester.Click(menuLabel); err != nil {
				t.Fatal(err)
			}
			redraw()
			tester.Frame()
			if !a.ssh.workspaceOpen || !a.ssh.browser.CreateOpen {
				t.Fatal("context menu did not open the creation form")
			}
			if dir := os.Getenv("MYGO_SHOTS"); dir != "" {
				saveScreenshot(t, dir, fmt.Sprintf("ssh-browser-create-%v", directory), tester)
			}
			tester.Type("new entry")
			redraw()
			tester.Frame()
			if err := tester.Click("Create remote entry"); err != nil {
				t.Fatal(err)
			}
			redraw()
			tester.Frame()
			applySSHBrowserUpdate(t, updates)
			redraw()
			tester.Frame()
			if createdRoot != "/home/git" || createdName != "new entry" || createdDirectory != directory {
				t.Fatalf("created %q/%q directory=%v", createdRoot, createdName, createdDirectory)
			}
			if !tester.HasText("new entry") || a.ssh.browser.CreateOpen {
				t.Fatal("creation did not refresh and close its form")
			}
		})
	}
}

func TestSSHBrowserLoadsSelectedProfileImmediately(t *testing.T) {
	a, updates := sshBrowserTestApp(t)
	a.opener = appSSHRepositoryOpener{}
	a.settings.SSHProfiles[0].DefaultRoot = "/home/git/projects/"
	a.sshBrowseFolder = func(_ context.Context, _ sshworkspace.Profile, root string, _ bool) (sshFolderListing, error) {
		if root != "/home/git/projects/" {
			t.Errorf("initial root=%q", root)
		}
		resolved, err := sshworkspace.ResolveRemotePath("/home/git", root)
		return sshFolderListing{Root: resolved}, err
	}
	a.openSSHWorkspacePicker()
	if a.ssh.workspaceProfileID != "" || a.ssh.workspaceResolving {
		t.Fatal("picker connected before selection")
	}
	tester := ui.NewTester(a.view, 1280, 900)
	t.Cleanup(tester.Close)
	redraw()
	tester.Frame()
	if err := tester.Click("Use SSH profile Server"); err != nil {
		t.Fatal(err)
	}
	redraw()
	tester.Frame()
	applySSHBrowserUpdate(t, updates)
	if a.ssh.workspaceRoot != "/home/git/projects" || a.ssh.browser.Listing.Root != a.ssh.workspaceRoot {
		t.Fatal("selected profile did not populate and synchronize browser")
	}
	redraw()
	tester.Frame()
	if !tester.HasText("/home/git/projects") {
		t.Fatal("picker did not display the resolved profile folder")
	}
}

func TestSSHBrowserListRemainsVisibleWhileLoadingAndOnError(t *testing.T) {
	a, updates := sshBrowserTestApp(t)
	tester := ui.NewTester(a.view, 1280, 900)
	t.Cleanup(tester.Close)
	redraw()
	tester.Frame()
	initial, ok := tester.Find("Remote folder contents")
	if !ok || initial.H < 180 {
		t.Fatalf("initial explorer is missing: %+v", initial)
	}
	release := make(chan struct{})
	a.sshBrowseFolder = func(_ context.Context, _ sshworkspace.Profile, root string, _ bool) (sshFolderListing, error) {
		if root == "/missing" {
			return sshFolderListing{}, os.ErrNotExist
		}
		<-release
		return sshFolderListing{Root: root}, nil
	}
	a.loadSSHFolder("/next", false, false)
	redraw()
	tester.Frame()
	loading, ok := tester.Find("Remote folder contents")
	if !ok || loading.H != initial.H || !tester.HasText("Loading remote folder…") {
		t.Fatalf("loading explorer collapsed or has no indicator: %+v texts=%v", loading, tester.Texts())
	}
	if dir := os.Getenv("MYGO_SHOTS"); dir != "" {
		saveScreenshot(t, dir, "ssh-browser-loading", tester)
	}
	close(release)
	applySSHBrowserUpdate(t, updates)
	redraw()
	tester.Frame()
	loaded, _ := tester.Find("Remote folder contents")
	if loaded.H != initial.H {
		t.Fatal("loaded explorer height changed")
	}
	a.loadSSHFolder("/missing", false, false)
	applySSHBrowserUpdate(t, updates)
	redraw()
	tester.Frame()
	failed, ok := tester.Find("Remote folder contents")
	if !ok || failed.H != initial.H || !tester.HasText("Remote folder does not exist.") {
		t.Fatal("failed explorer disappeared or hid error")
	}
}

func TestSSHFolderListUsesExtraWindowHeight(t *testing.T) {
	a, _ := sshBrowserTestApp(t)
	a.ssh.workspaceRoot = "/home/git/projects"
	a.ssh.browser.Listing.Root = a.ssh.workspaceRoot
	for i := range 80 {
		a.ssh.browser.Listing.Entries = append(a.ssh.browser.Listing.Entries, remoteTestFileInfo{
			name: fmt.Sprintf("project-%02d", i), mode: os.ModeDir,
		})
	}
	tester := ui.NewTester(a.view, 1280, 720)
	t.Cleanup(tester.Close)
	measure := func(height float32) (ui.Rect, int) {
		t.Helper()
		tester.Resize(1280, height)
		tester.Frame()
		list, found := tester.Find("Remote folder contents")
		open, hasOpen := tester.Find("Open selected SSH workspace")
		if !found || !hasOpen || list.H < 180 || open.Y < list.Y+list.H || open.Y+open.H > height {
			t.Fatalf("window height %v: list=%+v open=%+v", height, list, open)
		}
		if dir := os.Getenv("MYGO_SHOTS"); dir != "" {
			saveScreenshot(t, dir, fmt.Sprintf("ssh-folder-list-%g", height), tester)
		}
		visible := 0
		for _, entry := range a.ssh.browser.Listing.Entries {
			row, ok := tester.Find("Browse remote folder " + entry.Name())
			if ok && row.H > 0 && row.Y >= list.Y && row.Y+row.H <= list.Y+list.H {
				visible++
			}
		}
		return list, visible
	}
	compact, compactRows := measure(720)
	tall, tallRows := measure(1080)
	if compactRows == 0 || tallRows <= compactRows || tall.W != compact.W {
		t.Fatalf("compact list=%+v (%d rows), tall list=%+v (%d rows)", compact, compactRows, tall, tallRows)
	}
	if smaller, rows := measure(720); smaller.H != compact.H || rows != compactRows {
		t.Fatalf("list stayed enlarged after shrinking window: %+v (%d rows)", smaller, rows)
	}
}

func TestSSHBrowserOpeningNeverSelectsAProfile(t *testing.T) {
	a, updates := sshBrowserTestApp(t)
	a.opener = appSSHRepositoryOpener{}
	requests := make(chan struct{}, 1)
	a.sshBrowseFolder = func(context.Context, sshworkspace.Profile, string, bool) (sshFolderListing, error) {
		requests <- struct{}{}
		return sshFolderListing{Root: "/home"}, nil
	}
	a.openSSHWorkspacePicker()
	tester := ui.NewTester(a.view, 1280, 900)
	t.Cleanup(tester.Close)
	for i := 0; i < 3; i++ {
		redraw()
		tester.Frame()
	}
	if a.ssh.workspaceProfileID != "" || a.ssh.workspaceResolving || a.ssh.workspaceRoot != "/home" {
		t.Fatal("opening auto-selected a profile")
	}
	select {
	case <-updates:
		t.Fatal("opening scheduled a connection")
	default:
	}
	select {
	case <-requests:
		t.Fatal("opening read remote credentials or files")
	default:
	}
}
