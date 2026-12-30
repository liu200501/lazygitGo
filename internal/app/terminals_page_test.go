package app

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
	"github.com/FleetingEcho/lazygitGo/internal/termhost"
	"github.com/egoist/mygo/ui"
)

func terminalsWait(t *testing.T, tt *ui.Tester, updated *updates, what string, done func() bool) {
	t.Helper()
	for end := time.Now().Add(20 * time.Second); time.Now().Before(end); time.Sleep(10 * time.Millisecond) {
		updated.flushPending()
		redraw()
		tt.Frame()
		finishFrames(tt)
		if done() {
			return
		}
	}
	t.Fatalf("waited too long for %s", what)
}

func TestTerminalsPageManagesOpenAndClosedRepositories(t *testing.T) {
	data, root := keptTerminalFolders(t)
	other := filepath.Join(filepath.Dir(root), "other")
	if err := os.MkdirAll(other, 0o755); err != nil {
		t.Fatal(err)
	}
	s, tt, updated := newShellTester(t, repository.Snapshot{})
	t.Cleanup(s.shutdown)
	s.pathUserData, s.settings.KeepTerminals = data, true
	for _, page := range s.tabs {
		s.pushSettings(page.app)
	}
	openShellRepo(t, s, tt, updated, root)
	first := s.activeTab()
	up := func(a *app, count int) func() bool {
		return func() bool {
			if len(a.term.sessions) != count {
				return false
			}
			for _, session := range a.term.sessions {
				if session.err != "" {
					t.Fatal(session.err)
				}
				if session.pane == nil || session.kept == nil {
					return false
				}
			}
			return true
		}
	}
	first.app.openTerminal()
	terminalsWait(t, tt, updated, "the repository's shell", up(first.app, 1))
	pane, ref := first.app.term.sessions[0].pane, first.app.term.sessions[0].keptRef
	s.openTab(other)
	second := s.activeTab()
	terminalsWait(t, tt, updated, "the second repository", func() bool { return second.app.state == stateReady })

	// The page draws the shell the repository has, and starts more there.
	s.activateTab(first)
	s.showTerminals()
	tt.Frame()
	page := s.activeTab()
	if !page.isTerminals() || page.isHome() || s.isPicker(page.app) || page.title() != "Terminals" || s.terminals.target != first {
		t.Fatalf("the page does not show the repository it was opened from: %+v", s.terminals.target)
	}
	if err := tt.Click("New terminal tab"); err != nil {
		t.Fatal(err)
	}
	terminalsWait(t, tt, updated, "a shell opened on the page", up(first.app, 2))
	if first.app.term.sessions[0].pane != pane {
		t.Fatal("the page replaced a shell")
	}
	if tt.HasText("other") && len(s.terminals.entries()) != 2 {
		t.Fatalf("a repository without terminals is listed: %+v", s.terminals.entries())
	}
	second.app.ensureTerminalSession()
	terminalsWait(t, tt, updated, "the other repository's shell", up(second.app, 1))
	redraw()
	tt.Frame()
	if err := tt.Click("Show terminals of other"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if s.terminals.target != second || first.app.term.onPage {
		t.Fatal("the other repository is not on show")
	}
	// Without its last terminal it leaves the list, though the last reading of
	// the background shells still has it, and the next one takes its place.
	s.terminals.running = []termhost.Info{{Root: other, Ref: second.app.term.sessions[0].keptRef}}
	second.app.closeTerminalAt(0)
	redraw()
	tt.Frame()
	if s.terminals.target != first || s.terminals.selected != root || len(s.terminals.entries()) != 2 {
		t.Fatalf("after the last terminal: %q, %+v", s.terminals.selected, s.terminals.entries())
	}

	// Closed, a repository keeps its place in the list and its shells.
	s.closeTab(first)
	s.terminals.selected = root
	terminalsWait(t, tt, updated, "the closed repository", func() bool {
		s.readTerminals()
		return s.terminals.holders[root] != nil && up(s.terminals.holders[root].app, 2)()
	})
	holder := s.terminals.holders[root]
	if s.terminals.target != holder || holder.app.term.sessions[0].keptRef != ref || s.indexOf(holder) >= 0 {
		t.Fatal("the closed repository's shells are not on show")
	}
	entries := s.terminals.entries()
	if len(entries) != 2 || !entries[0].free || entries[1].key != root || entries[1].open || entries[1].count != 2 || s.terminals.count() != 2 {
		t.Fatalf("entries = %+v", entries)
	}
	if holder.terminalsKey() != root || !tt.HasText("not open") {
		t.Fatal("the closed repository is not named, or cannot be opened from the page")
	}
	holder.app.term.sessions[0].pane.Send([]byte("echo from''page\r"))
	terminalsWait(t, tt, updated, "typing on the page", func() bool {
		return strings.Contains(holder.app.term.sessions[0].pane.Text(), "frompage")
	})

	// Open again, the repository's own tab has the very shells, also with the
	// setting off: the page handing them over must not end them.
	s.settings.KeepTerminals = false
	s.pushSettings(page.app)
	s.openTab(root)
	again := s.activeTab()
	terminalsWait(t, tt, updated, "the repository to open again", func() bool { return again.app.state == stateReady && up(again.app, 2)() })
	if again.app.term.sessions[0].keptRef != ref || again.app.term.onPage || len(s.terminals.holders) != 0 || s.terminals.target != nil {
		t.Fatalf("the shells did not move over: %+v", s.terminals.target)
	}
	terminalsWait(t, tt, updated, "the screen to come back", func() bool {
		return strings.Contains(again.app.term.sessions[0].pane.Text(), "frompage")
	})

	// Closing the page ends nothing.
	s.closeTab(page)
	keptEnding.Wait()
	// The other repository's shell, closed above, takes a moment to end.
	terminalsWait(t, tt, updated, "only the repository's shells to be left", func() bool {
		return len(again.app.terminalStore().List(context.Background())) <= 2
	})
	running := again.app.terminalStore().List(context.Background())
	for _, session := range again.app.term.sessions {
		if !slices.ContainsFunc(running, func(info termhost.Info) bool { return info.Ref == session.keptRef }) {
			t.Fatalf("closing the page ended shells: %+v", running)
		}
	}
}

func TestTerminalsPageAsksInsideThePage(t *testing.T) {
	s, tt, _ := newShellTester(t, repository.Snapshot{})
	first := s.activeTab()
	first.app.state = stateReady
	first.app.snapshot.Root = "/work/project"
	first.app.term.sessions = []terminalSessionState{{id: 1, groupID: 1, err: "stopped"}}
	first.app.term.layout = &terminalLayoutNode{sessionID: 1}
	first.app.term.layouts = map[uint64]*terminalLayoutNode{1: first.app.term.layout}
	s.showTerminals()
	tt.Frame()
	if err := tt.Click("Kill all terminals"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if first.app.confirm == nil || !tt.HasText("The terminal will be killed.") || !s.activeApp().modalOpen() {
		t.Fatal("the question is not on the page")
	}
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if first.app.confirm != nil {
		t.Fatal("Escape did not cancel the question")
	}
	s.activateTab(first)
	if first.app.term.onPage || first.app.terminalPageShown() {
		t.Fatal("the repository's tab still leaves its shells to the page")
	}
}

// Ending the only terminals there are leads to General, with a shell ready.
func TestLastTerminalOfTheOnlyRepositoryLeadsToGeneral(t *testing.T) {
	_, root := keptTerminalFolders(t)
	s, tt, updated := newShellTester(t, repository.Snapshot{})
	t.Cleanup(s.shutdown)
	openShellRepo(t, s, tt, updated, root)
	repo := s.activeTab()
	repo.app.term.sessions = []terminalSessionState{{id: 1, groupID: 1, err: "stopped"}}
	repo.app.term.layout = &terminalLayoutNode{sessionID: 1}
	repo.app.term.layouts = map[uint64]*terminalLayoutNode{1: repo.app.term.layout}
	s.showTerminals()
	redraw()
	tt.Frame()
	if s.terminals.target != repo {
		t.Fatal("the repository is not on show")
	}
	repo.app.closeTerminalAt(0)
	redraw()
	tt.Frame()
	terminalsWait(t, tt, updated, "General's shell", func() bool {
		target := s.terminals.target
		return target != nil && target.app.term.free && target.app.terminalSessionCount() == 1 && target.app.term.sessions[0].pane != nil
	})
	if s.terminals.selected != freeTerminalsRoot || len(s.terminals.entries()) != 1 || tt.HasText("No terminals are open.") {
		t.Fatalf("%q is chosen of %+v", s.terminals.selected, s.terminals.entries())
	}
	// From the repository itself the page has nothing of it to show either.
	s.activateTab(repo)
	s.showTerminals()
	redraw()
	tt.Frame()
	if s.terminals.target == repo || len(s.terminals.entries()) != 1 {
		t.Fatal("the empty repository is back")
	}
}
