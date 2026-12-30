package app

import (
	"slices"
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

// A right click on Home's Terminals ends every shell its count is of, those kept
// in the background and those that are not, once that is confirmed.
func TestHomeEndsAllTerminals(t *testing.T) {
	data, root := keptTerminalFolders(t)
	s, tt, updated := newShellTester(t, repository.Snapshot{})
	t.Cleanup(s.shutdown)
	s.pathUserData, s.settings.KeepTerminals = data, true
	s.pushSettings(s.activeApp())
	openShellRepo(t, s, tt, updated, root)
	repo := s.activeTab().app
	repo.openTerminal()
	terminalsWait(t, tt, updated, "the kept shell", func() bool { return repo.terminalSessionCount() == 1 && repo.term.sessions[0].kept != nil })
	repo.settings.KeepTerminals = false
	repo.newTerminalTab()
	terminalsWait(t, tt, updated, "the other shell", func() bool { return repo.terminalSessionCount() == 2 && repo.term.sessions[1].pane != nil })
	if repo.term.sessions[1].kept != nil {
		t.Fatal("the second shell is kept too")
	}
	repo.settings.KeepTerminals = true
	s.showHome()
	terminalsWait(t, tt, updated, "Home", func() bool { return s.activeTab().isHome() && s.terminals.count() == 2 })
	home := s.activeApp()
	ask := func() {
		t.Helper()
		at, ok := tt.Find("Terminals")
		if !ok {
			t.Fatalf("no Terminals on Home: %q", tt.Texts())
		}
		tt.RightClickAt(ui.Point{X: at.X + at.W/2, Y: at.Y + at.H/2})
		terminalsWait(t, tt, updated, "the menu", func() bool { return tt.HasText("End all terminals") })
		cardShot(t, tt, "home-terminals-menu")
		if err := tt.Click("End all terminals"); err != nil {
			t.Fatal(err)
		}
		terminalsWait(t, tt, updated, "the question", func() bool { return home.confirm != nil && tt.HasText("Terminals to end: 2") })
		cardShot(t, tt, "home-terminals-confirm")
	}
	ask()
	if err := tt.Click("Cancel"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if repo.terminalSessionCount() != 2 {
		t.Fatal("Cancel ended a shell")
	}
	ask()
	if err := tt.Click("End all"); err != nil {
		t.Fatal(err)
	}
	keptEnding.Wait()
	terminalsWait(t, tt, updated, "the shells to end", func() bool { return s.terminals.count() == 0 })
	if repo.terminalSessionCount() != 0 || !s.activeTab().isHome() || slices.ContainsFunc(s.tabs, (*tab).isTerminals) {
		t.Errorf("%d shells are left, Home in front %v", repo.terminalSessionCount(), s.activeTab().isHome())
	}
}
