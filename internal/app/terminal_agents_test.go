package app

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"testing"
	"time"

	"github.com/FleetingEcho/lazygitGo/internal/agents"
	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

const standInName = "codex"

// standInAgent is a program that waits for its input to end, named as an agent.
func standInAgent(t *testing.T, dir string) (command, quit string) {
	t.Helper()
	if runtime.GOOS != "windows" {
		// This program under another name (TestMain): macOS ends a copy of its own.
		self, err := os.Executable()
		if err != nil {
			t.Fatal(err)
		}
		file := filepath.Join(dir, standInName)
		if err := os.Link(self, file); err != nil {
			t.Skip(err)
		}
		return "'" + file + "'\r", "\x04"
	}
	path, err := exec.LookPath("cmd.exe")
	if err != nil {
		t.Skip(err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(dir, standInName+".exe")
	if err := os.WriteFile(file, data, 0o755); err != nil {
		t.Fatal(err)
	}
	return "& '" + file + "'\r", "exit\r"
}

func TestTerminalsPageFindsAgentsAndGoesToThem(t *testing.T) {
	for _, keep := range []bool{true, false} {
		name := "in this process"
		if keep {
			name = "in the background"
		}
		t.Run(name, func(t *testing.T) {
			data, root := keptTerminalFolders(t)
			other := filepath.Join(filepath.Dir(root), "other")
			if err := os.MkdirAll(other, 0o755); err != nil {
				t.Fatal(err)
			}
			run, quit := standInAgent(t, filepath.Dir(root))
			s, tt, updated := newShellTester(t, repository.Snapshot{})
			t.Cleanup(s.shutdown)
			s.pathUserData, s.settings.KeepTerminals = data, keep
			s.pushSettings(s.activeApp())
			openShellRepo(t, s, tt, updated, root)
			page := s.activeTab()
			up := func(a *app, count int) func() bool {
				return func() bool {
					return len(a.term.sessions) == count && !slices.ContainsFunc(a.term.sessions, func(session terminalSessionState) bool {
						return session.pane == nil || session.pane.Text() == "" || !keep && session.shellPID == 0
					})
				}
			}
			page.app.openTerminal()
			terminalsWait(t, tt, updated, "the first shell", up(page.app, 1))
			page.app.newTerminalTab()
			terminalsWait(t, tt, updated, "the second shell", up(page.app, 2))
			first := page.app.term.sessions[0].id
			page.app.term.sessions[0].pane.Send([]byte(run))

			s.showTerminals()
			found := func(count int) func() bool {
				return func() bool { s.readTerminals(); return len(s.terminals.agentEntries()) == count }
			}
			terminalsWait(t, tt, updated, "the agent", found(1))
			agent := s.terminals.agentEntries()[0]
			if agent.run.ID != "codex" || agent.session != first || page.app.activeTerminal().id == first {
				t.Fatalf("agent = %+v", agent)
			}
			if err := tt.Click("Codex"); err != nil {
				t.Fatal(err)
			}
			tt.Frame()
			finishFrames(tt)
			if page.app.activeTerminal().id != first || !page.app.terminalFocused() {
				t.Fatal("choosing the agent does not lead to its terminal")
			}

			target := page.app
			if keep {
				// From another repository's terminals to one that is not open.
				s.openTab(other)
				second := s.activeTab()
				terminalsWait(t, tt, updated, "the other repository", func() bool { return second.app.state == stateReady })
				page.app.showTerminalSession(page.app.term.sessions[1].id)
				s.closeTab(page)
				s.showTerminals()
				terminalsWait(t, tt, updated, "the agent of a closed repository", found(1))
				// The other repository has no terminals, so the one that has is on show.
				if s.terminals.target == nil || s.terminals.target != s.terminals.holders[root] {
					t.Fatalf("the page shows %+v", s.terminals.target)
				}
				if err := tt.Click("Codex"); err != nil {
					t.Fatal(err)
				}
				tt.Frame()
				holder := s.terminals.holders[root]
				if holder == nil || s.terminals.target != holder || holder.app.activeTerminal().keptRef != agent.ref {
					t.Fatal("choosing the agent does not lead to the closed repository's terminal")
				}
				target = holder.app
				terminalsWait(t, tt, updated, "its shells", up(target, 2))
			}
			_, session := target.terminalSessionByID(target.activeTerminal().id)
			session.pane.Send([]byte(quit))
			terminalsWait(t, tt, updated, "the agent to end", found(0))
		})
	}
}

func TestWindowsShellCandidatesAreThisProcessesShells(t *testing.T) {
	got := windowsShellCandidates(7, []agents.Process{{PID: 1, Parent: 7, Name: "pwsh.exe"}, {PID: 2, Parent: 7, Name: "git.exe"},
		{PID: 3, Parent: 1, Name: "cmd.exe"}, {PID: 4, Parent: 7, Name: "CMD.EXE"}})
	if !slices.Equal(got, []int{1, 4}) {
		t.Fatalf("candidates = %v", got)
	}
}

// A scan that hangs keeps what is known, and no second one piles up behind it.
func TestAgentScanThatHangsHoldsUpNothing(t *testing.T) {
	release, calls := make(chan struct{}), 0
	original := findTerminalAgents
	findTerminalAgents = func([]int, []string, map[int]agents.Held) map[int]agents.Running {
		calls++
		<-release
		return map[int]agents.Running{}
	}
	t.Cleanup(func() { findTerminalAgents = original })
	st := &terminalsState{}
	for range 2 {
		if _, scanned := st.scanAgents([]int{1}, nil, nil); scanned {
			t.Fatal("a scan that hangs gave an answer")
		}
	}
	close(release)
	for end := time.Now().Add(5 * time.Second); st.scanning.Load() != 0; time.Sleep(time.Millisecond) {
		if time.Now().After(end) {
			t.Fatal("the scan did not end")
		}
	}
	if calls != 1 {
		t.Fatalf("%d scans ran side by side", calls)
	}
	if _, scanned := st.scanAgents([]int{1}, nil, nil); !scanned {
		t.Fatal("no scan after the one that hung")
	}
}
