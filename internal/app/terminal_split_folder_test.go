package app

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

// A split starts where the shell it was split from is now, and not where that
// one was started.
func TestSplitStartsInTheFolderOfItsShell(t *testing.T) {
	data, _ := keptTerminalFolders(t)
	s, tt, updated := newShellTester(t, repository.Snapshot{})
	s.pathUserData, s.settings.KeepTerminals = data, false
	s.pushSettings(s.activeApp())
	s.showTerminals()
	a := s.terminals.space(freeTerminalsRoot).tab.app
	terminalsWait(t, tt, updated, "the shell", func() bool {
		return len(a.term.sessions) == 1 && a.term.sessions[0].pane != nil && a.term.sessions[0].pane.Text() != ""
	})
	folder := filepath.Join(t.TempDir(), "here")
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
	// The folder is let go before it is deleted.
	for len(a.term.sessions) > 0 {
		a.closeTerminalAt(0)
	}
	awaitClosedTerminals()

	// One that is gone is passed over, and an SSH shell has none here.
	if got := splitFolder(&terminalSessionState{startDir: filepath.Join(folder, "gone")}); got != "" {
		t.Fatalf("a folder that is gone gave %q", got)
	}
	if got := splitFolder(&terminalSessionState{startDir: folder, remote: true}); got != "" {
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
