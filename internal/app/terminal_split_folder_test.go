package app

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

// A split starts where the shell it was split from is now, and not where that
// one was started.
func TestSplitStartsInTheFolderOfItsShell(t *testing.T) {
	t.Run("here", func(t *testing.T) { splitStartsInTheFolderOfItsShell(t, false) })
	t.Run("kept", func(t *testing.T) { splitStartsInTheFolderOfItsShell(t, true) })
}

func splitStartsInTheFolderOfItsShell(t *testing.T, keep bool) {
	if runtime.GOOS == "darwin" && filepath.Base(os.Getenv("SHELL")) == "bash" {
		t.Skip("bash does not say where it is, and macOS is not asked")
	}
	data, root := keptTerminalFolders(t)
	s, tt, updated := newShellTester(t, repository.Snapshot{})
	s.pathUserData, s.settings.KeepTerminals = data, keep
	s.pushSettings(s.activeApp())
	s.showTerminals()
	a := s.terminals.space(freeTerminalsRoot).tab.app
	terminalsWait(t, tt, updated, "the shell", func() bool {
		return len(a.term.sessions) == 1 && a.term.sessions[0].pane != nil && a.term.sessions[0].pane.Text() != ""
	})
	// Its cleanup waits for the kept shells to end, which are in it.
	folder := filepath.Join(root, "here")
	if err := os.Mkdir(folder, 0o755); err != nil {
		t.Fatal(err)
	}
	first := &a.term.sessions[0]
	first.pane.Send([]byte("cd \"" + folder + "\"\r"))
	terminalsWait(t, tt, updated, "the shell to say where it is", func() bool {
		time.Sleep(50 * time.Millisecond)
		return sameFolder(terminalReportedDir(&a.term.sessions[0]), folder)
	})
	a.splitTerminalPane(first.id, true)
	terminalsWait(t, tt, updated, "the split", func() bool {
		return len(a.term.sessions) == 2 && a.term.sessions[1].pane != nil
	})
	if got := a.term.sessions[1].startDir; !sameFolder(got, folder) {
		t.Fatalf("the split started in %q, want %q", got, folder)
	}
	// So do a new tab, and a new workspace.
	a.newTerminalTab()
	terminalsWait(t, tt, updated, "the tab", func() bool {
		return len(a.term.sessions) == 3 && a.term.sessions[2].pane != nil
	})
	if got := a.term.sessions[2].startDir; !sameFolder(got, folder) {
		t.Fatalf("the tab started in %q, want %q", got, folder)
	}
	s.newTerminalSpace()
	space := s.terminals.target.app
	terminalsWait(t, tt, updated, "the workspace", func() bool {
		return space != a && len(space.term.sessions) == 1 && space.term.sessions[0].pane != nil
	})
	if got := space.term.sessions[0].startDir; !sameFolder(got, folder) {
		t.Fatalf("the workspace started in %q, want %q", got, folder)
	}
	// The folder is let go before it is deleted.
	for _, page := range []*app{a, space} {
		for len(page.term.sessions) > 0 {
			page.closeTerminalAt(0)
		}
	}
	awaitClosedTerminals()

	// A chroot's shell names a folder this computer does not have.
	if got := shellFolder(&terminalSessionState{agent: agentNote{Folder: "/no/such/folder"}, startDir: t.TempDir()}); got == "" {
		t.Fatal("a folder that is not here hides the one the shell started in")
	}

	// One that is gone is passed over, and an SSH shell has none here.
	if got := shellFolder(&terminalSessionState{startDir: filepath.Join(folder, "gone")}); got != "" {
		t.Fatalf("a folder that is gone gave %q", got)
	}
	if got := shellFolder(&terminalSessionState{startDir: folder, remote: true}); got != "" {
		t.Fatalf("an SSH shell gave %q", got)
	}
}

func sameFolder(a, b string) bool {
	first, err := os.Stat(a)
	if err != nil {
		return false
	}
	second, err := os.Stat(b)
	return err == nil && os.SameFile(first, second)
}

// From a repository's terminals a workspace starts where their shell is, not in
// the repository's own folder.
func TestWorkspaceFromARepositoryStartsWhereItsShellIs(t *testing.T) {
	s, _, _ := newShellTester(t, repository.Snapshot{})
	t.Cleanup(s.shutdown)
	root := t.TempDir()
	below := filepath.Join(root, "below")
	if err := os.Mkdir(below, 0o755); err != nil {
		t.Fatal(err)
	}
	a := s.activeApp()
	a.state, a.snapshot.Root = stateReady, root
	a.term.sessions = []terminalSessionState{{id: 1, groupID: 1, startDir: below, err: "stopped"}}
	s.terminals.selected = s.activeTab().terminalsKey()
	if got := s.terminals.shownFolder(); got != below {
		t.Fatalf("in the shell's folder: %q", got)
	}
	a.term.sessions[0].startDir = filepath.Join(root, "gone")
	if got := s.terminals.shownFolder(); got != root {
		t.Fatalf("with the shell's folder gone: %q", got)
	}
}

// The folder chosen in Settings goes before that of the shell on show, in the
// workspaces only, and one that is not there counts for nothing.
func TestChosenStartFolder(t *testing.T) {
	data, _ := keptTerminalFolders(t)
	chosen, here := t.TempDir(), t.TempDir()
	s, tt, updated := newShellTester(t, repository.Snapshot{})
	s.pathUserData, s.settings.KeepTerminals, s.settings.TerminalStartFolder = data, false, chosen
	s.pushSettings(s.activeApp())
	s.showTerminals()
	a := s.terminals.space(freeTerminalsRoot).tab.app
	up := func(a *app, count int) {
		t.Helper()
		terminalsWait(t, tt, updated, "the shell", func() bool {
			return len(a.term.sessions) == count && a.term.sessions[count-1].pane != nil
		})
		if got := a.term.sessions[count-1].startDir; !sameFolder(got, chosen) {
			t.Fatalf("shell %d started in %q, want %q", count, got, chosen)
		}
	}
	up(a, 1)
	a.term.sessions[0].agent.Folder = here
	a.newTerminalTab()
	up(a, 2)
	a.splitTerminal(false)
	up(a, 3)
	s.newTerminalSpace()
	space := s.terminals.target.app
	if space == a {
		t.Fatal("no new workspace")
	}
	up(space, 1)
	// A change reaches the workspace that is on show.
	s.activeApp().settings.TerminalStartFolder = ""
	s.pullSettings()
	s.syncTerminals()
	if space.settings.TerminalStartFolder != "" {
		t.Fatal("the workspace kept the setting from before")
	}
	for _, page := range []*app{a, space} {
		for len(page.term.sessions) > 0 {
			page.closeTerminalAt(0)
		}
	}
	awaitClosedTerminals()

	shell := &terminalSessionState{startDir: here}
	a.settings.TerminalStartFolder = filepath.Join(chosen, "gone")
	if got := a.nextShellFolder(shell); got != here {
		t.Fatalf("with the chosen folder gone: %q", got)
	}
	a.settings.TerminalStartFolder, a.term.free = chosen, false
	if got := a.nextShellFolder(shell); got != here {
		t.Fatalf("in a repository: %q", got)
	}
}
