package app

import (
	"errors"
	"testing"

	"github.com/egoist/mygo/plugins/terminal"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
	"github.com/FleetingEcho/lazygitGo/internal/workspace"
)

// The terminal action of a local worktree opens a shell in this tab's own
// dock, started in the worktree's folder: no tab is opened, and a second request
// adds a terminal tab rather than another page.
func TestWorktreeTerminalOpensInThisTabsDock(t *testing.T) {
	s, tester, updated := newShellTester(t, repository.Snapshot{
		Root:      "/work/project",
		Worktrees: []repository.Worktree{{Name: "feature", Path: "/work/feature", Branch: "feature"}},
	})
	t.Cleanup(s.shutdown)
	openShellRepo(t, s, tester, updated, "/work/main")
	mainApp := s.activeApp()
	mainApp.selectedWorktreeRow, mainApp.selectedWorktree = 0, 0

	originalTerminal, originalLaunch := newTerminal, launchWorktreeTerminal
	t.Cleanup(func() {
		newTerminal = originalTerminal
		launchWorktreeTerminal = originalLaunch
	})
	terminalCalls := make(chan terminal.Options, 2)
	peers := make(chan monitoredTerminalPeer, 2)
	newTerminal = func(options terminal.Options) (*terminal.Terminal, error) {
		terminalCalls <- options
		return newMonitoredTerminal(options, peers)
	}
	systemCalls := 0
	launchWorktreeTerminal = func(string) error {
		systemCalls++
		return nil
	}
	tabs := len(s.tabs)

	mainApp.openSelectedWorktreeTerminal()
	s.applyPending()
	for range 12 {
		if t := mainApp.activeTerminal(); t != nil && t.pane != nil {
			break
		}
		updated.waitForUpdate(t)
	}
	if len(s.tabs) != tabs || s.activeApp() != mainApp {
		t.Fatalf("the worktree terminal opened a tab: tabs=%d want %d", len(s.tabs), tabs)
	}
	if !mainApp.term.panelOpen || len(mainApp.term.sessions) != 1 {
		t.Fatalf("this tab's terminal did not open: %+v", mainApp.term)
	}
	options := <-terminalCalls
	if options.Dir != "/work/feature" || len(options.Command) != 0 {
		t.Fatalf("shell started in %q with %v, want the worktree's folder and no command", options.Dir, options.Command)
	}
	peer := <-peers
	t.Cleanup(func() { _ = peer.Close() })
	if systemCalls != 0 {
		t.Fatal("the in-app action opened the system terminal")
	}
}

func TestWorktreeTerminalPreservesRemoteWorkspace(t *testing.T) {
	a := &app{
		location: workspace.Location{Kind: workspace.SSH, ProfileID: "prod", Root: "/srv/main"},
		path:     "ssh://prod/srv/main",
		snapshot: repository.Snapshot{Root: "/srv/main", Worktrees: []repository.Worktree{
			{Name: "feature", Path: "/srv/feature", Branch: "feature"},
		}},
	}
	var opened string
	a.openTerminalTab = func(path string) { opened = path }

	a.openSelectedWorktreeTerminal()

	if opened != "ssh://prod/srv/feature" {
		t.Fatalf("terminal worktree identity = %q, want remote target", opened)
	}
	if a.path != "ssh://prod/srv/main" || a.location.Root != "/srv/main" || a.term.panelOpen {
		t.Fatal("requesting a remote worktree terminal replaced the current workspace")
	}
}

func TestWorktreeTerminalButtonsUseSelection(t *testing.T) {
	h := menuTestApp(t)
	h.app.workspaceTab = sectionWorktrees
	h.app.snapshot.Worktrees = []repository.Worktree{{Name: "feature", Path: "/work/feature", Branch: "feature"}}
	h.app.selectedWorktreeRow, h.app.selectedWorktree = 0, 0
	integratedCalls := 0
	h.app.openTerminalTab = func(string) { t.Error("a local worktree terminal opened a tab") }
	systemCalls := 0
	original := launchWorktreeTerminal
	t.Cleanup(func() { launchWorktreeTerminal = original })
	launchWorktreeTerminal = func(path string) error {
		systemCalls++
		if path != "/work/feature" {
			t.Errorf("system terminal path = %q", path)
		}
		return nil
	}

	h.refresh()
	if err := h.tester.Click("Open worktree terminal"); err != nil {
		t.Fatal(err)
	}
	if systemCalls != 0 || !h.app.term.panelOpen {
		t.Fatalf("detail action made %d system calls, dock open=%v", systemCalls, h.app.term.panelOpen)
	}
	h.rightClick(t, "feature")
	h.requireMenuLabels(t, "Open worktree terminal", "Open system terminal here")
	h.chooseMenuItem(t, "Open system terminal here")
	if integratedCalls != 0 || systemCalls != 1 {
		t.Fatalf("row action made %d integrated and %d system calls", integratedCalls, systemCalls)
	}
}

func TestFailedOpenCancelsPendingWorktreeTerminal(t *testing.T) {
	a := newApp(fakeOpener{})
	a.state = stateLoading
	a.openTerminalWhenReady()
	if !a.openTerminalOnReady {
		t.Fatal("loading repository did not retain its terminal request")
	}

	a.setOpenError("/work/feature", a.generation, errors.New("open failed"))

	if a.openTerminalOnReady || a.term.panelOpen || len(a.term.sessions) != 0 {
		t.Fatal("failed repository open left a terminal request behind")
	}
}

func TestWorktreeSystemTerminalRemainsAvailable(t *testing.T) {
	a := &app{
		location: workspace.Location{Kind: workspace.Local, Root: "/work/main"},
		snapshot: repository.Snapshot{Worktrees: []repository.Worktree{{Path: "/work/feature"}}},
	}
	var launched string
	original := launchWorktreeTerminal
	t.Cleanup(func() { launchWorktreeTerminal = original })
	launchWorktreeTerminal = func(path string) error {
		launched = path
		return nil
	}

	a.openSelectedWorktreeSystemTerminal()

	if launched != "/work/feature" {
		t.Fatalf("system terminal directory = %q, want selected worktree", launched)
	}
}
