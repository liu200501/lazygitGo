package app

import (
	"os"
	"testing"
	"time"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

// However the last terminal of the Terminals page is closed, a new one takes
// its place and a notification says so. A shell that quits at once is not
// started over and over.
func TestClosingTheLastTerminalOpensANewOne(t *testing.T) {
	data, _ := keptTerminalFolders(t)
	s, tt, updated := newShellTester(t, repository.Snapshot{})
	t.Cleanup(s.shutdown)
	s.pathUserData, s.settings.KeepTerminals = data, false
	s.pushSettings(s.activeApp())
	s.showTerminals()
	a := s.terminals.space(freeTerminalsRoot).tab.app
	up := func() bool { return len(a.term.sessions) == 1 && a.term.sessions[0].pane != nil }
	terminalsWait(t, tt, updated, "the first shell", up)
	const one = "The previous terminal was killed. A new one has been opened."
	told := func() (count int) {
		for _, text := range tt.Texts() {
			if text == one {
				count++
			}
		}
		return count
	}
	for name, end := range map[string]func(){
		"pane": func() { a.requestCloseTerminalByID(a.term.sessions[0].id) },
		"all":  a.requestCloseAllTerminals,
		"tab": func() {
			a.askCloseTerminalGroup(a.term.sessions[0].groupID)
			run := a.confirm.run
			a.cancelConfirm()
			run()
		},
		"exit": func() {
			a.term.sessions[0].typed = true
			a.term.sessions[0].pane.Send([]byte("exit 0\r"))
		},
	} {
		for range 40 {
			tt.Advance(200 * time.Millisecond)
			tt.Frame()
		}
		if tt.HasText(one) {
			t.Fatalf("the notification before %s stays", name)
		}
		old := a.term.sessions[0].pane
		end()
		redraw()
		terminalsWait(t, tt, updated, "the shell after "+name, func() bool {
			time.Sleep(10 * time.Millisecond)
			return up() && a.term.sessions[0].pane != old && tt.HasText(one)
		})
		if tt.HasText("No terminals are open.") || told() != 1 {
			t.Fatalf("%s: %d notifications; %q", name, told(), tt.Texts())
		}
	}
	if dir := os.Getenv("MYGO_SHOTS"); dir != "" {
		saveScreenshot(t, dir, "terminals-refilled", tt)
	}
	a.term.sessions[0].typed, a.term.sessions[0].opened = false, time.Now()
	a.term.exited = true
	a.closeTerminalAt(0)
	a.term.exited = false
	for range 5 {
		redraw()
		tt.Frame()
	}
	if len(a.term.sessions) != 0 || !tt.HasText("No terminals are open.") {
		t.Fatal("a shell that quits at once was started again")
	}
}
