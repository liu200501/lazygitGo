package app

import (
	"context"
	"errors"
	"net"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/FleetingEcho/lazygitGo/internal/sshworkspace"
	"github.com/FleetingEcho/lazygitGo/internal/workspace"
	"github.com/egoist/mygo/plugins/terminal"
	"github.com/egoist/mygo/ui"
)

type endingRemoteConn struct {
	*monitoredRemoteTerminalConn
	code     int
	reported bool
}

func (c *endingRemoteConn) ExitStatus() (int, bool) { return c.code, c.reported }

// remoteEndingApp opens an SSH terminal whose shell ends as conn says when the
// returned peer is closed.
func remoteEndingApp(t *testing.T, code int, reported bool) (*harness, func() net.Conn, *error) {
	t.Helper()
	original := connectRemoteTerminal
	t.Cleanup(func() { connectRemoteTerminal = original })
	peers := make(chan net.Conn, 4)
	var refuse error
	connectRemoteTerminal = func(context.Context, remoteWorkspaceClient, string) (remoteTerminalConnection, error) {
		if refuse != nil {
			return nil, refuse
		}
		side, peer := net.Pipe()
		peers <- peer
		return &endingRemoteConn{&monitoredRemoteTerminalConn{&monitoredTerminalConn{Conn: side, closed: make(chan struct{})}}, code, reported}, nil
	}
	h := menuTestApp(t)
	h.app.location = workspace.Location{Kind: workspace.SSH, ProfileID: "test", Root: "/srv/repo"}
	h.app.snapshot.Root = "/srv/repo"
	h.app.session = sshProviderSession{Session: fakeSession{}, client: &sshworkspace.Client{}}
	h.app.openTerminal()
	h.waitFor(t, "the SSH terminal", func() bool {
		return len(h.app.term.sessions) == 1 && h.app.term.sessions[0].pane != nil
	})
	h.refresh()
	return h, func() net.Conn { return <-peers }, &refuse
}

func TestALostSSHConnectionKeepsTheTerminal(t *testing.T) {
	h, peer, refuse := remoteEndingApp(t, 0, false)
	pane := h.app.term.sessions[0].pane
	_ = peer().Close()
	h.waitFor(t, "the lost connection", func() bool {
		return len(h.app.term.sessions) == 1 && h.app.term.sessions[0].ended != ""
	})
	h.refresh()
	if !h.tester.HasText(tr("The connection to the SSH host was lost.")) || h.app.term.sessions[0].pane != pane {
		t.Fatal("the output or the reason is gone")
	}
	if h.app.terminalUse(nil).busy() {
		t.Fatal("a shell that ended still counts as in use")
	}

	// A host that is still away leaves the output and says why.
	*refuse = errors.New("host is away")
	if err := h.tester.Click(tr("Reconnect")); err != nil {
		t.Fatal(err)
	}
	h.waitFor(t, "the refused connection", func() bool { return !h.app.term.sessions[0].loading })
	h.refresh()
	if !h.tester.HasText("host is away") || h.app.term.sessions[0].pane != pane {
		t.Fatalf("a failed reconnect lost the output: %q", h.texts())
	}

	*refuse = nil
	if err := h.tester.Click(tr("Reconnect")); err != nil {
		t.Fatal(err)
	}
	h.waitFor(t, "the new shell", func() bool { return h.app.term.sessions[0].pane != pane })
	h.refresh()
	next := peer()
	t.Cleanup(func() { _ = next.Close() })
	if h.app.term.sessions[0].ended != "" || h.tester.HasText(tr("Reconnect")) {
		t.Fatal("the bar stayed over the new shell")
	}
}

func TestAShellThatExitsNormallyStillCloses(t *testing.T) {
	h, peer, _ := remoteEndingApp(t, 0, true)
	_ = peer().Close()
	h.waitFor(t, "the closed terminal", func() bool { return len(h.app.term.sessions) == 0 })
}

func TestAShellThatFailsToStartKeepsItsError(t *testing.T) {
	for _, typed := range []bool{false, true} {
		var options terminal.Options
		original := newTerminal
		peers := make(chan monitoredTerminalPeer, 1)
		newTerminal = func(o terminal.Options) (*terminal.Terminal, error) {
			options = o
			return newMonitoredTerminal(terminal.Options{}, peers)
		}
		t.Cleanup(func() { newTerminal = original })
		h := menuTestApp(t)
		h.app.openTerminal()
		h.waitFor(t, "the terminal", func() bool {
			return len(h.app.term.sessions) == 1 && h.app.term.sessions[0].pane != nil
		})
		h.refresh()
		peer := <-peers
		t.Cleanup(func() { _ = peer.Close() })
		if typed {
			options.OnKey(0, ui.KeyX)
		}
		options.OnExit(127)
		if typed {
			h.waitFor(t, "the closed terminal", func() bool { return len(h.app.term.sessions) == 0 })
			continue
		}
		h.waitFor(t, "the reason", func() bool { return h.app.term.sessions[0].ended != "" })
		h.refresh()
		if !h.tester.HasText(trf("The shell exited with code %d.", 127)) {
			t.Fatalf("the exit code is not shown: %q", h.texts())
		}
	}
}

func TestTerminalLinksFollowTheShellsDirectory(t *testing.T) {
	root := t.TempDir()
	web := filepath.Join(root, "web")
	for _, name := range []string{"src/a.ts", "web/src/a.ts", "go.mod"} {
		file := filepath.Join(root, name)
		if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(file, nil, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	for _, test := range []struct{ cwd, link, want string }{
		{"", "src/a.ts:3", "src/a.ts"},
		{web, "src/a.ts:3", "web/src/a.ts"},
		{web, "../go.mod", "go.mod"},
		// Printed from the top of the repository, as git diff --stat does.
		{web, "go.mod", "go.mod"},
	} {
		path, _, ok := terminalFileLink(root, test.cwd, test.link)
		if !ok || path != filepath.Join(root, test.want) {
			t.Errorf("%q in %q = %q, %v; want %q", test.link, test.cwd, path, ok, test.want)
		}
	}
}

func TestCtrlFReachesTheShell(t *testing.T) {
	h, _, _ := monitoredTerminalTestApp(t)
	h.tester.Key(ui.Ctrl, ui.KeyF)
	h.refresh()
	if h.app.activeTerminal().searchOpen || !h.app.activeTerminal().typed {
		t.Fatal("Ctrl+F was taken from the shell")
	}
	if slices.Contains(boundWindowKeys(h.app.keyWindow), boundKey{ui.Ctrl, ui.KeyF}) {
		t.Fatal("Ctrl+F is still a window shortcut")
	}
}
