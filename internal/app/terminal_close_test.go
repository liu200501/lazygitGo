package app

import (
	"strings"
	"testing"
	"time"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
	"github.com/egoist/mygo/plugins/terminal"
	"github.com/egoist/mygo/ui/editor"
)

// giveTerminal adds a shell to a page. running says a command is in its
// foreground.
func giveTerminal(t *testing.T, a *app, running map[*terminal.Terminal]bool, busy, remote bool) *terminalSessionState {
	t.Helper()
	peers := make(chan monitoredTerminalPeer, 1)
	pane, err := newMonitoredTerminal(terminal.Options{}, peers)
	if err != nil {
		t.Fatal(err)
	}
	peer := <-peers
	t.Cleanup(func() { _ = pane.Close(); _ = peer.Close() })
	running[pane] = busy
	a.term.nextID++
	a.term.sessions = append(a.term.sessions, terminalSessionState{id: a.term.nextID, groupID: 1, pane: pane, remote: remote})
	return &a.term.sessions[len(a.term.sessions)-1]
}

func fakeRunningTerminals(t *testing.T) map[*terminal.Terminal]bool {
	t.Helper()
	running := map[*terminal.Terminal]bool{}
	original := terminalHasRunningProcess
	terminalHasRunningProcess = func(pane *terminal.Terminal) bool { return running[pane] }
	t.Cleanup(func() { terminalHasRunningProcess = original })
	return running
}

func TestClosingPagesAsksOnceAboutRunningTerminals(t *testing.T) {
	running := fakeRunningTerminals(t)
	s, tt, _ := newShellTester(t, repository.Snapshot{})
	one, two, idle := readyShellTab(s, "/work/one"), readyShellTab(s, "/work/two"), readyShellTab(s, "/work/idle")
	giveTerminal(t, one.app, running, true, false)
	giveTerminal(t, two.app, running, true, false)
	giveTerminal(t, idle.app, running, false, false)

	s.closeTab(idle)
	tt.Frame()
	if s.indexOf(idle) >= 0 {
		t.Fatal("a page with an idle shell did not close at once")
	}

	// Unsaved text is asked about after the terminals, so calling off the first
	// question leaves the text alone.
	state := &editor.State{Buffer: editor.NewBuffer("original")}
	state.Insert("dirty")
	two.app.code.documents = map[string]*codeDocument{"note.txt": {path: "note.txt", state: state}}
	two.app.code.tabs = []string{"note.txt"}
	s.closeAll()
	tt.Frame()
	ask := one.app.confirm
	if s.activeTab() != one || ask == nil || ask.message != trf("%d terminals are running commands.", 2) ||
		!strings.Contains(ask.detail, "one, two") || strings.Contains(ask.detail, "idle") {
		t.Fatalf("closing did not ask about both terminals: %+v", ask)
	}
	one.app.cancelConfirm()
	tt.Frame()
	if s.indexOf(one) < 0 || s.indexOf(two) < 0 || len(one.app.term.sessions) != 1 {
		t.Fatal("calling it off closed something")
	}
	s.closeAll()
	one.app.acceptConfirm()
	tt.Frame()
	if two.app.confirm == nil || two.app.confirm.title != "Unsaved changes" {
		t.Fatalf("the unsaved file was skipped: %+v", two.app.confirm)
	}
	two.app.confirm.alternative()
	tt.Frame()
	if s.indexOf(one) >= 0 || s.indexOf(two) >= 0 {
		t.Fatal("the pages are still open")
	}
}

func TestQuittingAsksAboutARunningTerminal(t *testing.T) {
	oldTray, ready, quit, onClose := appTray, trayReady, quitting, quitOnClose
	t.Cleanup(func() { appTray, trayReady, quitting, quitOnClose = oldTray, ready, quit, onClose })
	running := fakeRunningTerminals(t)
	s := newShell(nil)
	page := readyShellTab(s, t.TempDir()).app
	giveTerminal(t, page, running, true, false)
	window := &trayLifecycleWindow{}
	s.bindWindowClose(window)
	icon := &recordingTray{}
	appTray, trayReady, quitting, quitOnClose = icon, true, false, true
	page.settings.QuitOnClose = true
	window.Close()
	if page.confirm == nil || icon.removals != 0 {
		t.Fatal("quitting did not ask about the running command")
	}
	page.cancelConfirm()
	if icon.removals != 0 {
		t.Fatal("calling it off still quit")
	}
	window.Close()
	page.acceptConfirm()
	if icon.removals != 1 {
		t.Fatal("agreeing did not quit")
	}
}

func TestAnSSHTerminalAlwaysAsksBeforeClosing(t *testing.T) {
	running := fakeRunningTerminals(t)
	h := menuTestApp(t)
	giveTerminal(t, h.app, running, false, true)
	h.app.requestCloseTerminalAt(0)
	if h.app.confirm == nil || h.app.confirm.message != "A command may still be running in this SSH terminal." {
		t.Fatalf("the SSH terminal closed without the question: %+v", h.app.confirm)
	}
	h.app.acceptConfirm()
	if len(h.app.term.sessions) != 0 {
		t.Fatal("agreeing did not close it")
	}
}

func TestCloseAllCountsOnlyTerminalsInUse(t *testing.T) {
	running := fakeRunningTerminals(t)
	h := menuTestApp(t)
	giveTerminal(t, h.app, running, true, false)
	giveTerminal(t, h.app, running, false, false)
	giveTerminal(t, h.app, running, false, true)
	h.app.requestCloseAllTerminals()
	want := tr("1 terminal is running a command.") + "\n" + tr("1 SSH terminal may still be running a command.")
	if h.app.confirm == nil || h.app.confirm.message != want {
		t.Fatalf("got %+v, want %q", h.app.confirm, want)
	}
}

// A shell that has just opened runs what its profile starts, which is nothing
// to ask about; one that was typed in, or taken up again, is.
func TestANewShellClosesWithoutAQuestion(t *testing.T) {
	running := fakeRunningTerminals(t)
	h := menuTestApp(t)
	for _, test := range []struct {
		name   string
		opened time.Time
		typed  bool
		asks   bool
	}{
		{"new", time.Now(), false, false},
		{"typed in", time.Now(), true, true},
		{"opened a while ago", time.Now().Add(-time.Minute), false, true},
		{"taken up again", time.Time{}, false, true},
	} {
		giveTerminal(t, h.app, running, true, false)
		h.app.term.sessions[0].opened, h.app.term.sessions[0].typed = test.opened, test.typed
		h.app.requestCloseTerminalAt(0)
		if asked := h.app.confirm != nil; asked != test.asks {
			t.Errorf("%s: asked %v, want %v", test.name, asked, test.asks)
		}
		if h.app.confirm != nil {
			h.app.acceptConfirm()
		}
		if len(h.app.term.sessions) != 0 {
			t.Fatalf("%s: it did not close", test.name)
		}
	}
}
