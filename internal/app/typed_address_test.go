package app

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
	"github.com/FleetingEcho/lazygitGo/internal/sshworkspace"
	"github.com/egoist/mygo/ui"
)

var addressProfiles = []sshworkspace.Profile{
	{ID: "server", Name: "Server", Host: "example.test", Username: "git", AuthMode: sshworkspace.AuthAgent, DefaultRoot: "~"},
	{ID: "other-port", Name: "Other", Host: "example.test", Username: "git", Port: 2222, AuthMode: sshworkspace.AuthAgent},
	{ID: "six", Name: "Six", Host: "[::1]", Username: "root", Port: 22, AuthMode: sshworkspace.AuthAgent},
}

func TestResolveAddress(t *testing.T) {
	home, err := os.UserHomeDir()
	if err != nil {
		t.Skip(err)
	}
	for text, want := range map[string]string{
		"/work/project":                          "/work/project",
		"~":                                      home,
		" ~/work/project ":                       filepath.Join(home, "work", "project"),
		"~other/work":                            "~other/work",
		"ssh://server/srv/app":                   "ssh://server/srv/app",
		"ssh://git@example.test/srv/app":         "ssh://server/srv/app",
		"SSH://git@Example.test:22/srv/app/":     "ssh://server/srv/app",
		"ssh://git@example.test:2222/srv/my app": "ssh://other-port/srv/my%20app",
		"ssh://example.test/srv/app":             "ssh://server/srv/app",
		"ssh://root@[::1]/srv":                   "ssh://six/srv",
		"docker://box/work":                      "ssh://container.docker.box/work",
		"podman://box/work":                      "ssh://container.podman.box/work",
		"ssh://container.docker.box/work":        "ssh://container.docker.box/work",
	} {
		if got := resolveAddress(text, addressProfiles); got.path != want {
			t.Errorf("%q opens %+v, want %q", text, got, want)
		}
	}
	for text, want := range map[string]sshAddress{
		"ssh://me@new.test:2200/srv/app": {user: "me", host: "new.test", port: 2200, root: "/srv/app"},
		"ssh://me@example.test/srv":      {user: "me", host: "example.test", port: 22, root: "/srv"},
		"ssh://new.test/srv":             {host: "new.test", port: 22, root: "/srv"},
		"ssh://git@example.test":         {user: "git", host: "example.test", port: 22},
		"ssh://git@example.test/~/app":   {user: "git", host: "example.test", port: 22, root: "~/app"},
	} {
		if got := resolveAddress(text, addressProfiles); got.ssh == nil || *got.ssh != want {
			t.Errorf("%q asks for %+v, want %+v", text, got.ssh, want)
		}
	}
	problems := map[string]string{
		"https://example.test/a.git":       addressUnknown,
		"docker:///work":                   addressContainer,
		"podman://bad name/work":           addressContainer,
		"ssh://":                           addressSSH,
		"ssh://me@host:99999/srv":          addressSSH,
		"ssh://me@host/srv?x=1":            addressSSH,
		"ssh://me:secret@host/srv":         addressSSHPassword,
		"ssh://me:secret@example.test/srv": addressSSHPassword,
	}
	if runtime.GOOS == "windows" {
		problems["wsl:///home"] = addressWSL
	} else {
		problems["wsl://Ubuntu/home/me"] = addressWSLWindows
	}
	for text, want := range problems {
		if got := resolveAddress(text, addressProfiles); got.problem != want || got.path != "" || got.ssh != nil {
			t.Errorf("%q is %+v, want the problem %q", text, got, want)
		}
	}
}

func TestLaunchPathKeepsWhatHomeAnswers(t *testing.T) {
	for _, text := range []string{"ssh://me@new.test/srv/app", "https://example.test/a.git"} {
		if got := launchPathFrom("/work", []string{text}); got != text {
			t.Errorf("%q became %q", text, got)
		}
	}
}

func TestHomeFieldOpensAddresses(t *testing.T) {
	a, tt := newsPicker(t, true)
	a.settings.SSHProfiles = addressProfiles
	var opened string
	a.claimOpen = func(path string) bool { opened = path; return true }
	for text, want := range map[string]string{
		"docker://box/work":              "ssh://container.docker.box/work",
		"ssh://git@example.test/srv/app": "ssh://server/srv/app",
	} {
		a.path, opened = text, ""
		a.openFromPicker()
		if opened != want {
			t.Errorf("%q opens %q, want %q", text, opened, want)
		}
	}
	// A wrong one is explained, and no folder is offered for it.
	a.path = "docker:///work"
	a.openFromPicker()
	redraw()
	tt.Frame()
	if a.confirm != nil || !tt.HasText(addressContainer) || a.path != "docker:///work" {
		t.Errorf("a wrong address: confirm=%v path=%q %q", a.confirm != nil, a.path, tt.Texts())
	}
	// A new machine fills the form in and saves nothing.
	a.path = "ssh://me@new.test:2200/srv/app"
	a.openFromPicker()
	redraw()
	tt.Frame()
	draft := a.ssh.profileDraft
	if !a.ssh.workspaceOpen || !a.ssh.profileFormOpen || draft.Host != "new.test" || draft.Username != "me" || draft.Port != "2200" || draft.DefaultRoot != "/srv/app" {
		t.Errorf("the form holds %+v", draft)
	}
	if a.state == stateError || len(a.settings.SSHProfiles) != len(addressProfiles) {
		t.Error("the error stays, or a profile was saved")
	}
}

// The folder a machine has to name is asked of it, then opened.
func TestHomeFieldAsksTheHostForItsHome(t *testing.T) {
	a, updates := sshBrowserTestApp(t)
	a.closeSSHWorkspacePicker()
	for range len(updates) {
		<-updates
	}
	a.sshBrowseFolder = func(_ context.Context, _ sshworkspace.Profile, root string, _ bool) (sshFolderListing, error) {
		if root == "~/app" {
			return sshFolderListing{Root: "/home/git/app", Repository: true}, nil
		}
		return sshFolderListing{Root: "/home/git"}, nil
	}
	var opened string
	a.claimOpen = func(path string) bool { opened = path; return true }
	a.path = "ssh://git@example.test/~/app"
	a.openFromPicker()
	applySSHBrowserUpdate(t, updates)
	if opened != "ssh://server/home/git/app" {
		t.Errorf("opened %q", opened)
	}
	opened, a.path = "", "ssh://git@example.test"
	a.openFromPicker()
	applySSHBrowserUpdate(t, updates)
	if opened != "" || !a.ssh.workspaceOpen || a.ssh.browser.Listing.Root != "/home/git" {
		t.Errorf("no folder: opened %q, shows %q", opened, a.ssh.browser.Listing.Root)
	}
}

func TestSecondLaunchAsksHowToConnect(t *testing.T) {
	s := newShell(repository.Opener{})
	updated := newUpdates()
	s.update, s.postMain, s.invalidate = updated.update, updated.update, func() {}
	t.Cleanup(s.shutdown)
	s.start("")
	s.openSecondInstance([]string{"ssh://me@new.test/srv/app"}, t.TempDir())
	a := s.activeApp()
	if len(s.tabs) != 1 || !a.ssh.profileFormOpen || a.ssh.profileDraft.Host != "new.test" {
		t.Errorf("%d tabs, form open %v for %q", len(s.tabs), a.ssh.profileFormOpen, a.ssh.profileDraft.Host)
	}
}

func TestAddressIcon(t *testing.T) {
	for text, want := range map[string]*ui.SVG{
		"": folderIcon, "/work": folderIcon, "ssh://me@host": remotesIcon, "Docker://box": containerIcon,
		"ssh://container.podman.box/work": containerIcon, "wsl://Ubuntu/home": terminalIcon, `\\wsl.localhost\Ubuntu`: terminalIcon,
	} {
		if addressIcon(text) != want {
			t.Errorf("wrong icon for %q", text)
		}
	}
}
