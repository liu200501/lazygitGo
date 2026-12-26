package app

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/FleetingEcho/lazygitGo/internal/agents"
	"github.com/FleetingEcho/lazygitGo/internal/repository"
	"github.com/egoist/mygo/ui"
)

// Without any repository the Terminals page has a shell ready to use, which
// outlives the page, and with the setting on the window too.
func TestTerminalsPageWorksWithoutARepository(t *testing.T) {
	for _, keep := range []bool{true, false} {
		t.Run(fmt.Sprintf("keep=%t", keep), func(t *testing.T) {
			data, _ := keptTerminalFolders(t)
			home, err := os.UserHomeDir()
			if err != nil {
				t.Skip(err)
			}
			start := func() (*shell, *ui.Tester, *updates) {
				s, tt, updated := newShellTester(t, repository.Snapshot{})
				s.pathUserData, s.settings.KeepTerminals = data, keep
				s.pushSettings(s.activeApp())
				return s, tt, updated
			}
			s, tt, updated := start()
			up := func(s *shell, count int) func() bool {
				return func() bool {
					sessions := s.terminals.free.app.term.sessions
					return len(sessions) == count && sessions[count-1].pane != nil && (sessions[count-1].kept != nil) == keep
				}
			}
			s.showTerminals()
			terminalsWait(t, tt, updated, "the first shell", up(s, 1))
			free := s.terminals.free
			if dir := free.app.term.sessions[0].startDir; dir != home {
				t.Fatalf("the shell started in %q", dir)
			}
			if s.terminals.target != free || !tt.HasText("without a repository") || tt.HasText("Open repository") {
				t.Fatal("the page does not show the free terminals")
			}
			if err := tt.Click("New general terminal"); err != nil {
				t.Fatal(err)
			}
			terminalsWait(t, tt, updated, "one more shell", up(s, 2))
			pane := free.app.term.sessions[0].pane
			terminalsWait(t, tt, updated, "typing", func() bool {
				if pane.Text() == "" {
					return false
				}
				pane.Send([]byte("echo free''shell\r"))
				time.Sleep(200 * time.Millisecond)
				return strings.Contains(pane.Text(), "freeshell")
			})

			// Leaving the page, or closing it, ends none of them.
			s.closeTab(s.activeTab())
			if s.terminals.count() != 2 || free.app.term.onPage {
				t.Fatalf("%d shells are left after the page closed", s.terminals.count())
			}
			s.showTerminals()
			tt.Frame()
			if s.terminals.target != free || free.app.term.sessions[0].pane != pane {
				t.Fatal("the page does not find its shells again")
			}
			if ends := free.app.terminalUse(free.app.terminalEndsWithTab).total; keep && ends != 0 || !keep && ends != 2 {
				t.Fatalf("%d shells end with the window", ends)
			}
			ref := free.app.term.sessions[0].keptRef
			s.shutdown()
			keptEnding.Wait()
			if running := len(free.app.terminalStore().List(context.Background())); keep && running != 2 || !keep && running != 0 {
				t.Fatalf("%d shells run on", running)
			}
			if !keep {
				return
			}
			s, tt, updated = start()
			t.Cleanup(s.shutdown)
			s.showTerminals()
			terminalsWait(t, tt, updated, "the shells of the window before", up(s, 2))
			if s.terminals.free.app.term.sessions[0].keptRef != ref {
				t.Fatal("the shells were replaced")
			}
		})
	}
}

// The two lists share the height evenly, whatever is in them.
func TestTerminalsPageListsHaveHalfEach(t *testing.T) {
	s, tt, _ := newShellTester(t, repository.Snapshot{})
	t.Cleanup(s.shutdown)
	tt.Resize(1200, 760)
	first := s.activeTab()
	first.app.state, first.app.snapshot.Root = stateReady, "/work/project"
	s.terminals.found = map[int]agents.Running{}
	for i := range 40 {
		first.app.term.sessions = append(first.app.term.sessions, terminalSessionState{id: uint64(i + 1), groupID: 1, shellPID: i + 1, err: "stopped"})
		s.terminals.found[i+1] = agents.Running{ID: "codex", Name: "Codex"}
	}
	first.app.term.layout = &terminalLayoutNode{sessionID: 1}
	first.app.term.layouts = map[uint64]*terminalLayoutNode{1: first.app.term.layout}
	s.showTerminals()
	redraw()
	tt.Frame()
	redraw()
	tt.Frame()
	if dir := os.Getenv("MYGO_SHOTS"); dir != "" {
		saveScreenshot(t, dir, "terminals-page", tt)
	}
	search, _ := tt.AccessNamed("Go to a terminal or agent")
	add, _ := tt.AccessNamed("New general terminal")
	if gap := add.Bounds.X - (search.Bounds.X + search.Bounds.W); gap < 3 {
		t.Errorf("the buttons are %g apart", gap)
	}
	card, _ := tt.AccessNamed("Terminals by repository")
	agentsTitle, ok := tt.Find("Agents")
	if middle := card.Bounds.Y + card.Bounds.H/2; !ok || card.Bounds.H < 400 || agentsTitle.Y < middle || agentsTitle.Y > middle+40 {
		t.Fatalf("the agents start at %g of the card %+v", agentsTitle.Y, card.Bounds)
	}
}

func TestFolderOfFileIsItsRepository(t *testing.T) {
	root := t.TempDir()
	deep := filepath.Join(root, "repo", "a", "b")
	if err := os.MkdirAll(deep, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(root, "repo", ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	if got := folderOfFile(filepath.Join(deep, "x.go")); got != filepath.Join(root, "repo") {
		t.Fatal(got)
	}
}
