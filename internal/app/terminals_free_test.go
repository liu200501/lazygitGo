package app

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/FleetingEcho/lazygitGo/internal/agents"
	"github.com/FleetingEcho/lazygitGo/internal/repository"
	"github.com/FleetingEcho/lazygitGo/internal/termhost"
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
					sessions := s.terminals.space(freeTerminalsRoot).tab.app.term.sessions
					return len(sessions) == count && sessions[count-1].pane != nil && (sessions[count-1].kept != nil) == keep
				}
			}
			s.showTerminals()
			terminalsWait(t, tt, updated, "the first shell", up(s, 1))
			free := s.terminals.space(freeTerminalsRoot).tab
			if dir := free.app.term.sessions[0].startDir; dir != home {
				t.Fatalf("the shell started in %q", dir)
			}
			if s.terminals.target != free || !tt.HasText("Workspace") || tt.HasText("Open repository") {
				t.Fatal("the page does not show the free terminals")
			}
			if err := tt.Click("New terminal tab"); err != nil {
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
			if s.terminals.space(freeTerminalsRoot).tab.app.term.sessions[0].keptRef != ref {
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

// The + button makes a workspace in the folder on show, which stays until it is
// closed and then takes its shells along.
func TestTerminalWorkspaces(t *testing.T) {
	data, dir := keptTerminalFolders(t)
	start := func() (*shell, *ui.Tester, *updates) {
		s, tt, updated := newShellTester(t, repository.Snapshot{})
		s.pathUserData, s.settings.KeepTerminals = data, true
		s.pushSettings(s.activeApp())
		s.showTerminals()
		return s, tt, updated
	}
	s, tt, updated := start()
	s.terminals.space(freeTerminalsRoot).Dir = dir
	for i := range 2 {
		tt.Frame()
		if err := tt.Click("New workspace"); err != nil {
			t.Fatal(err)
		}
		terminalsWait(t, tt, updated, "the workspace's shell", func() bool {
			target := s.terminals.target
			return len(s.terminals.spaces) == i+2 && target != nil && target.app.terminalSessionCount() == 1 && target.app.term.sessions[0].kept != nil
		})
	}
	first, second := s.terminals.spaces[1], s.terminals.spaces[2]
	if first.Dir != dir || second.Dir != dir || first.title() != repoName(dir) || second.title() != repoName(dir)+" 2" || s.terminals.selected != second.Root {
		t.Fatalf("workspaces = %+v, %+v", first, second)
	}
	if first.Color == "" || first.Color == second.Color {
		t.Fatalf("the workspaces have the colors %q and %q", first.Color, second.Color)
	}
	if err := tt.Click("Terminal settings"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !tt.HasText("Default terminal position") {
		t.Fatal("the terminal settings are not open")
	}
	tt.Key(0, ui.KeyEscape)
	redraw()
	tt.Frame()
	s.terminals.renameSpace(second.Root)
	redraw()
	tt.Frame()
	second.tab.app.term.renameName = "Notes"
	if err := tt.Click("Save name"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !tt.HasText("Notes") || s.activeApp().modalOpen() {
		t.Fatal("the workspace was not renamed")
	}
	if dir := os.Getenv("MYGO_SHOTS"); dir != "" {
		saveScreenshot(t, dir, "workspaces", tt)
	}
	s.shutdown()

	s, tt, updated = start()
	t.Cleanup(s.shutdown)
	tt.Frame()
	if spaces := s.terminals.spaces; len(spaces) != 3 || spaces[2].Name != "Notes" || spaces[2].Dir != dir {
		t.Fatalf("workspaces after a restart = %+v", spaces)
	}
	root := s.terminals.spaces[2].Root
	rightClick := func(label, item string) {
		t.Helper()
		if err := tt.RightClick(label); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
		if dir := os.Getenv("MYGO_SHOTS"); dir != "" {
			saveScreenshot(t, dir, "menu", tt)
		}
		if err := tt.Click(item); err != nil {
			t.Fatal(err)
		}
		redraw()
		tt.Frame()
	}
	rightClick("Show terminals of Notes", "Change color")
	if s.terminals.coloring != root || !tt.HasText("Change color") {
		t.Fatal("no palette")
	}
	s.activeApp().setColorOf(&s.terminals, root, "#ff8800")
	s.terminals.coloring = ""
	redraw()
	tt.Frame()
	if data, err := os.ReadFile(terminalSpacesFile(s.activeApp().terminalStore())); err != nil || !strings.Contains(string(data), "#ff8800") {
		t.Fatalf("the color is not saved: %s %v", data, err)
	}
	if err := tt.Click("Show terminals of Notes"); err != nil {
		t.Fatal(err)
	}
	terminalsWait(t, tt, updated, "its shell to come back", func() bool {
		target := s.terminals.target
		return target != nil && target.terminalsKey() == root && target.app.terminalSessionCount() == 1 && target.app.term.sessions[0].kept != nil
	})
	s.requestCloseSpace(s.terminals.selected)
	redraw()
	terminalsWait(t, tt, updated, "the workspace to close", func() bool { return len(s.terminals.spaces) == 2 })
	keptEnding.Wait()
	// The shell is told to end, and leaves the list as it has.
	terminalsWait(t, tt, updated, "the closed workspace's shell to end", func() bool {
		return !slices.ContainsFunc(s.activeApp().terminalStore().List(context.Background()), func(info termhost.Info) bool { return info.Root == root })
	})
}

// The workspace that is always there is renamed like the others, and is not
// closed.
func TestFirstWorkspaceIsRenamed(t *testing.T) {
	data, _ := keptTerminalFolders(t)
	start := func() (*shell, *ui.Tester) {
		s, tt, _ := newShellTester(t, repository.Snapshot{})
		s.pathUserData, s.settings.KeepTerminals = data, false
		s.pushSettings(s.activeApp())
		s.showTerminals()
		redraw()
		tt.Frame()
		return s, tt
	}
	s, tt := start()
	rename := func(from, to, want string) {
		t.Helper()
		if err := tt.RightClick("Show terminals of " + from); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
		if tt.HasText("Close workspace") {
			t.Fatal("it can be closed")
		}
		if dir := os.Getenv("MYGO_SHOTS"); dir != "" {
			saveScreenshot(t, dir, "menu-first", tt)
		}
		if err := tt.Click("Rename"); err != nil {
			t.Fatal(err)
		}
		redraw()
		tt.Frame()
		a := s.terminals.space(freeTerminalsRoot).tab.app
		if a.term.renameName != from {
			t.Fatalf("the form has %q", a.term.renameName)
		}
		a.term.renameName = to
		if err := tt.Click("Save name"); err != nil {
			t.Fatal(err)
		}
		redraw()
		tt.Frame()
		if space := s.terminals.space(freeTerminalsRoot); space.Name != want || a.modalOpen() {
			t.Fatalf("renamed %q to %q: %+v", from, to, space)
		}
	}
	// Its own name follows the language, and is not kept.
	rename("Workspace", "Workspace", "")
	rename("Workspace", "Scratch", "Scratch")
	s.shutdown()
	s, tt = start()
	t.Cleanup(s.shutdown)
	rename("Scratch", "", "")
	if !tt.HasText("Show terminals of Workspace") {
		t.Fatalf("no name of its own again: %q", tt.Texts())
	}
}

// A repository's row has the actions of its tab, open or not.
func TestTerminalsRowMenuOfARepository(t *testing.T) {
	_, root := keptTerminalFolders(t)
	other := filepath.Join(filepath.Dir(root), "other")
	if err := os.MkdirAll(other, 0o755); err != nil {
		t.Fatal(err)
	}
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
	page := s.activeTab()
	if a, b := page.app.shownColorOf(&s.terminals, root), page.app.shownColorOf(&s.terminals, freeTerminalsRoot); a == b {
		t.Fatal("two rows have one color")
	}
	choose := func(item string) {
		t.Helper()
		if err := tt.RightClick("Show terminals of " + repo.title()); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
		if dir := os.Getenv("MYGO_SHOTS"); dir != "" {
			saveScreenshot(t, dir, "menu-repository", tt)
		}
		if err := tt.Click(item); err != nil {
			t.Fatal(err)
		}
		updated.flushPending()
		redraw()
		tt.Frame()
		tt.Frame()
	}
	choose("Rename")
	page.app.renameRecentName = "Mine"
	if err := tt.Click("Save name"); err != nil {
		t.Fatal(err)
	}
	redraw()
	tt.Frame()
	if repo.title() != "Mine" {
		t.Fatalf("the repository is called %q", repo.title())
	}
	choose("New worktree")
	if s.activeTab() != repo || !repo.app.showWorktreeForm {
		t.Fatal("no form for a new worktree")
	}
	s.newWorktreeIn(other)
	terminalsWait(t, tt, updated, "the form in the repository opened for it", func() bool {
		return s.activeTab() != repo && s.activeTab().app.showWorktreeForm
	})

	s.showTerminals()
	redraw()
	tt.Frame()
	before, _ := tt.Find("Agents")
	card, _ := tt.AccessNamed("Terminals by repository")
	tt.Drag(ui.Point{X: 60, Y: card.Bounds.Y + card.Bounds.H/2}, ui.Point{X: 60, Y: card.Bounds.Y + card.Bounds.H/2 + 120})
	redraw()
	tt.Frame()
	if after, _ := tt.Find("Agents"); after.Y < before.Y+80 {
		t.Fatalf("the lists were not resized: %g to %g, share %g", before.Y, after.Y, s.terminals.listShare)
	}
}
