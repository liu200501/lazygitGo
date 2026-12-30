package app

import (
	"context"
	"errors"
	"fmt"
	"github.com/egoist/mygo/ui"
	"slices"
	"testing"

	"github.com/FleetingEcho/lazygitGo/internal/container"
	"github.com/FleetingEcho/lazygitGo/internal/sshworkspace"
)

func TestContainerPicker(t *testing.T) {
	h := menuTestApp(t)
	var found []container.Container
	var problem error
	h.app.listContainers = func(context.Context) ([]container.Container, error) { return found, problem }
	load := func(what string) {
		t.Helper()
		h.waitFor(t, what, func() bool { return !h.app.ssh.containers.loading })
		h.refresh()
	}

	// Still looking: the spinner is what there is to see.
	release := make(chan struct{})
	h.app.listContainers = func(context.Context) ([]container.Container, error) { <-release; return nil, nil }
	h.app.openContainerPicker()
	h.refresh()
	issueShot(t, h, "ctr-loading")
	close(release)
	load("the first answer")
	h.app.closeSSHWorkspacePicker()
	h.app.listContainers = func(context.Context) ([]container.Container, error) { return found, problem }

	problem = container.ErrNoEngine
	h.app.openContainerPicker()
	load("the list")
	if !h.tester.HasText("Docker or Podman is not installed") || h.tester.HasText("No running containers") {
		t.Fatalf("no engine: %q", h.texts())
	}
	issueShot(t, h, "ctr-noengine")
	if err := h.tester.Click("Set path"); err != nil {
		t.Fatal(err)
	}
	h.refresh()
	h.refresh()
	if !h.app.settingsUI.open || !h.app.ssh.workspaceOpen || !h.tester.HasText("Docker path") || !h.tester.HasText("Podman path") {
		t.Fatalf("the path settings: open=%v picker=%v %q", h.app.settingsUI.open, h.app.ssh.workspaceOpen, h.texts())
	}
	issueShot(t, h, "ctr-paths")
	// Escape closes only the settings, and the picker under them lists afresh.
	h.tester.Key(0, ui.KeyEscape)
	h.refresh()
	load("the list again")
	if h.app.settingsUI.open || !h.app.ssh.workspaceOpen || !h.app.ssh.containers.open {
		t.Fatalf("not back in the picker: settings=%v picker=%v", h.app.settingsUI.open, h.app.ssh.workspaceOpen)
	}
	problem = errors.New("podman: Cannot connect to Podman. Please verify your connection")
	h.app.loadContainers()
	load("the failure")
	if !h.tester.HasText("Podman is not running") || !h.tester.HasText("Run podman machine start, then refresh.") {
		t.Errorf("a stopped engine: %q", h.texts())
	}
	issueShot(t, h, "ctr-stopped")
	problem = errors.Join(errors.New("docker: failed to connect to the docker API at unix:///x"),
		errors.New("podman: Cannot connect to Podman. Please verify your connection"))
	h.app.loadContainers()
	load("both failures")
	if !h.tester.HasText("Container settings") {
		t.Errorf("no way to the settings: %q", h.texts())
	}
	if !h.tester.HasText("Docker and Podman are not running") || !h.tester.HasText("Start Docker, or run podman machine start, then refresh.") {
		t.Errorf("both engines stopped: %q", h.texts())
	}

	problem = nil
	found = []container.Container{{Engine: container.Podman, Name: "web", Image: "golang:1", Status: "Up 2 hours", Workdir: "/src/app", Pinned: "here"}}
	h.app.loadContainers()
	load("the containers")
	issueShot(t, h, "ctr-rows")
	if err := h.tester.Click("Open container web"); err != nil {
		t.Fatal(err)
	}
	profile, ok := h.app.selectedSSHProfile()
	if !ok || profile != sshworkspace.ContainerProfileAt(container.Podman, "here", "web") || h.app.ssh.workspaceRoot != "/src/app" {
		t.Fatalf("chose %+v at %q", profile, h.app.ssh.workspaceRoot)
	}
	if err := profile.Validate(); err != nil {
		t.Error(err)
	}
	h.app.closeSSHWorkspacePicker()
	if h.app.ssh.containers.open {
		t.Error("the next SSH picker would list containers")
	}
}

func TestContainerWorkspaceBadge(t *testing.T) {
	h := menuTestApp(t)
	h.app.location.Kind, h.app.location.ProfileID, h.app.location.Root = "ssh", "container.docker.api.dev", "/src"
	if badge, target := h.app.sshConnectionBadge(); badge != "Docker · api.dev" || target != "docker exec api.dev" {
		t.Errorf("badge %q, %q", badge, target)
	}
	for _, id := range []string{"container.lxc.x", "container.docker.-it", "container.docker.", "work"} {
		if _, ok := sshworkspace.ContainerProfileFromID(id); ok {
			t.Errorf("%q named a container", id)
		}
	}
}

// A long list builds only what is in view and can be narrowed.
func TestContainerPickerWithManyContainers(t *testing.T) {
	h := menuTestApp(t)
	found := make([]container.Container, 1000)
	for i := range found {
		found[i] = container.Container{Engine: container.Docker, Name: fmt.Sprintf("web-%03d", i), Image: "golang:1", Status: "Up"}
	}
	h.app.listContainers = func(context.Context) ([]container.Container, error) { return found, nil }
	h.app.openContainerPicker()
	h.waitFor(t, "the containers", func() bool { return !h.app.ssh.containers.loading })
	h.refresh()
	if !h.tester.HasText("web-000") || h.tester.HasText("web-999") {
		t.Fatalf("the rows in view: %q", h.texts())
	}
	issueShot(t, h, "ctr-many")
	h.app.ssh.containers.query = "web-99"
	h.refresh()
	if !h.tester.HasText("web-999") || h.tester.HasText("web-000") {
		t.Errorf("a search: %q", h.texts())
	}
	h.app.ssh.containers.query = "nothing like it"
	h.refresh()
	if !h.tester.HasText("No matching containers") {
		t.Errorf("a search with no match: %q", h.texts())
	}
}

// A container can be hidden from the list and brought back, and stays hidden.
func TestContainerPickerHiding(t *testing.T) {
	h := menuTestApp(t)
	h.app.pathUserData = t.TempDir()
	found := []container.Container{
		{Engine: container.Docker, Name: "web", Image: "golang:1", Status: "Up"},
		{Engine: container.Docker, Name: "db", Image: "postgres:17", Status: "Up"},
	}
	h.app.listContainers = func(context.Context) ([]container.Container, error) { return found, nil }
	h.app.openContainerPicker()
	h.waitFor(t, "the containers", func() bool { return !h.app.ssh.containers.loading })
	h.refresh()
	if !h.tester.HasText("Search containers") {
		t.Errorf("a short list has no search: %q", h.texts())
	}
	issueShot(t, h, "ctr-two")
	h.app.settings.Theme = "GitHub Light"
	h.app.applySettingsChange()
	issueShot(t, h, "ctr-two-light")
	click := func(label string) {
		t.Helper()
		if err := h.tester.Click(label); err != nil {
			t.Fatal(err)
		}
		h.refresh()
	}
	click("Hide container db")
	if h.tester.HasText("Open container db") || !h.tester.HasText("Hidden 1") {
		t.Fatalf("after hiding: %q", h.texts())
	}
	if saved := loadAppSettings(h.app.dataDir()).HiddenContainers; !slices.Equal(saved, []string{"docker/db"}) {
		t.Errorf("saved hidden containers: %q", saved)
	}
	issueShot(t, h, "ctr-one-hidden")
	click("Hidden 1")
	if !h.tester.HasText("Open container db") || h.tester.HasText("Open container web") {
		t.Fatalf("the hidden list: %q", h.texts())
	}
	issueShot(t, h, "ctr-hidden-list")
	click("Show container db")
	if !h.tester.HasText("Open container db") || !h.tester.HasText("Open container web") || h.tester.HasText("Hidden 1") {
		t.Errorf("after bringing it back: %q", h.texts())
	}
	click("Hide container db")
	click("Hide container web")
	if !h.tester.HasText("All running containers are hidden") {
		t.Errorf("everything hidden: %q", h.texts())
	}
}

// A right-click on a container offers what can be done with it.
func TestContainerRowMenu(t *testing.T) {
	h := menuTestApp(t)
	h.app.listContainers = func(context.Context) ([]container.Container, error) {
		return []container.Container{{Engine: container.Docker, Name: "web", Image: "golang:1", Status: "Up"}}, nil
	}
	h.app.openContainerPicker()
	h.waitFor(t, "the containers", func() bool { return !h.app.ssh.containers.loading })
	h.rightClick(t, "Open container web")
	for _, item := range []string{"Open", "Copy name", "Copy image name", "Hide from list"} {
		if !h.tester.HasText(item) {
			t.Errorf("the menu has no %q: %q", item, h.texts())
		}
	}
}

// The SSH profiles are listed as containers are: searched, changed from their
// row, and with a menu.
func TestSSHProfilePicker(t *testing.T) {
	h := menuTestApp(t)
	h.app.settings.SSHProfiles = []sshworkspace.Profile{
		{ID: "one", Name: "Build box", Host: "build.example.com", Port: 22, Username: "ci", AuthMode: sshAuthAgent},
		{ID: "two", Name: "Web", Host: "10.0.0.7", Port: 2200, Username: "root", AuthMode: sshAuthPassword, DefaultRoot: "/srv"},
	}
	h.app.openSSHWorkspacePicker()
	h.refresh()
	for _, want := range []string{"Use SSH profile Build box", "Use SSH profile Web", "Edit SSH profile Web", "Delete SSH profile Web", "New SSH profile"} {
		if !h.tester.HasText(want) {
			t.Fatalf("missing %q: %q", want, h.texts())
		}
	}
	issueShot(t, h, "ssh-profiles")
	h.rightClick(t, "Use SSH profile Web")
	for _, item := range []string{"Open", "Edit", "Copy host", "Copy SSH command", "Delete"} {
		if !h.tester.HasText(item) {
			t.Errorf("the menu has no %q", item)
		}
	}
	if got := sshCommand(h.app.settings.SSHProfiles[1]); got != "ssh -p 2200 root@10.0.0.7" {
		t.Errorf("command %q", got)
	}
	h.app.ssh.profileQuery = "10.0.0"
	h.refresh()
	if h.tester.HasText("Use SSH profile Build box") || !h.tester.HasText("Use SSH profile Web") {
		t.Errorf("a search: %q", h.texts())
	}
}

// A paused container is shown with the way to resume it, and does not open.
func TestContainerPickerPaused(t *testing.T) {
	h := menuTestApp(t)
	h.app.listContainers = func(context.Context) ([]container.Container, error) {
		return []container.Container{{Engine: container.Docker, ID: "a", Name: "web", Image: "golang:1", Status: "Up (Paused)", Paused: true}}, nil
	}
	h.app.openContainerPicker()
	h.waitFor(t, "the containers", func() bool { return !h.app.ssh.containers.loading })
	h.refresh()
	if !h.tester.HasText("Paused · unpause it with docker unpause web") {
		t.Fatalf("a paused container: %q", h.texts())
	}
	_ = h.tester.Click("Open container web")
	h.refresh()
	if h.app.ssh.workspaceProfileID != "" {
		t.Error("a paused container opened")
	}
	issueShot(t, h, "ctr-paused")
}

// Choosing a context lists it, and what is opened there remembers it.
func TestContainerPickerContexts(t *testing.T) {
	h := menuTestApp(t)
	h.app.listContainers = func(context.Context) ([]container.Container, error) {
		return []container.Container{{Engine: container.Docker, ID: "a", Name: "near", Image: "golang:1", Status: "Up"}}, nil
	}
	away := container.Place{Engine: container.Docker, Context: "server", Remote: true}
	h.app.listPlaces = func(context.Context) []container.Place {
		return []container.Place{{Engine: container.Docker, Context: "default", Current: true}, away}
	}
	fail := false
	h.app.listContainersAt = func(_ context.Context, place container.Place) ([]container.Container, error) {
		if fail {
			return nil, errors.New("docker: ssh: connect to host server: timed out")
		}
		return []container.Container{{Engine: place.Engine, Context: place.Context, ID: "b", Name: "far", Image: "golang:1", Status: "Up"}}, nil
	}
	load := func() {
		h.waitFor(t, "the containers", func() bool { return !h.app.ssh.containers.loading })
		h.refresh()
	}
	h.app.openContainerPicker()
	load()
	if !h.tester.HasText("Current context") || !h.tester.HasText("near") {
		t.Fatalf("the switcher: %q", h.texts())
	}
	issueShot(t, h, "ctr-context")
	h.app.choosePlace("Docker · server")
	load()
	if !h.tester.HasText("far") || h.tester.HasText("near") {
		t.Fatalf("the other machine: %q", h.texts())
	}
	issueShot(t, h, "ctr-context-remote")
	fail = true
	h.app.loadContainers()
	load()
	if !h.tester.HasText("Could not reach server") {
		t.Errorf("unreachable: %q", h.texts())
	}
	fail = false
	h.app.loadContainers()
	load()
	h.app.chooseContainer(h.app.ssh.containers.found[0])
	profile, ok := sshworkspace.ContainerProfileFromID(h.app.ssh.workspaceProfileID)
	if !ok || profile.Context != "server" {
		t.Errorf("the profile forgot where: %+v", profile)
	}
}

// One dialog holds both ways in, and opens on the tab used last.
func TestRemotePickerTabs(t *testing.T) {
	h := menuTestApp(t)
	h.app.listContainers = func(context.Context) ([]container.Container, error) {
		return []container.Container{{Engine: container.Docker, ID: "a", Name: "web", Image: "golang:1", Status: "Up"}}, nil
	}
	h.app.openRemotePicker()
	h.refresh()
	if h.app.ssh.containers.open || !h.tester.HasText("Docker / Podman") {
		t.Fatalf("the first tab: %q", h.texts())
	}
	issueShot(t, h, "tabs-ssh")
	if err := h.tester.Click("Docker / Podman"); err != nil {
		t.Fatal(err)
	}
	h.refresh()
	h.waitFor(t, "the containers", func() bool { return !h.app.ssh.containers.loading })
	h.refresh()
	if !h.app.ssh.containers.open || !h.tester.HasText("web") {
		t.Fatalf("the containers tab: %q", h.texts())
	}
	issueShot(t, h, "tabs-containers")
	if err := h.tester.Click("SSH"); err != nil {
		t.Fatal(err)
	}
	h.refresh()
	if h.app.ssh.containers.open || h.tester.HasText("web") {
		t.Fatalf("back on SSH: %q", h.texts())
	}
	h.app.showRemoteTab(true)
	h.app.closeSSHWorkspacePicker()
	h.app.openRemotePicker()
	if !h.app.ssh.containers.open {
		t.Error("the last tab was not remembered")
	}
}

// All lists every place, showing each as it answers.
func TestContainerPickerAll(t *testing.T) {
	h := menuTestApp(t)
	one := func(name, context string) []container.Container {
		return []container.Container{{Engine: container.Podman, Context: context, ID: name, Name: name, Image: "golang:1", Status: "Up"}}
	}
	h.app.listContainers = func(context.Context) ([]container.Container, error) { return one("near", ""), nil }
	h.app.listPlaces = func(context.Context) []container.Place {
		return []container.Place{{Engine: container.Podman, Context: "machine", Current: true},
			{Engine: container.Podman, Context: "rootful"}, {Engine: container.Docker, Context: "away", Remote: true}}
	}
	slow := make(chan struct{})
	h.app.listContainersAt = func(_ context.Context, place container.Place) ([]container.Container, error) {
		if place.Context == "away" {
			<-slow
			return nil, errors.New("docker: ssh: timed out")
		}
		return one("root-one", place.Context), nil
	}
	h.app.openContainerPicker()
	h.waitFor(t, "the first list", func() bool { return !h.app.ssh.containers.loading })
	h.app.choosePlace("All")
	// The one that hangs holds nothing else up.
	h.waitFor(t, "those that answer", func() bool { return h.app.ssh.containers.pending == 1 })
	h.refresh()
	if !h.tester.HasText("near") || !h.tester.HasText("root-one") || !h.tester.HasText("Podman · rootful") || !h.tester.HasText("Looking for containers…") {
		t.Fatalf("while one is pending: %q", h.texts())
	}
	close(slow)
	h.waitFor(t, "the last", func() bool { return h.app.ssh.containers.pending == 0 })
	h.refresh()
	if !h.tester.HasText("Could not read Docker · away") || !h.tester.HasText("near") {
		t.Fatalf("after it failed: %q", h.texts())
	}
	issueShot(t, h, "ctr-all")
}
