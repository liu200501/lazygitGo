package app

import (
	"context"
	"errors"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/FleetingEcho/lazygitGo/internal/termhost"
)

// keptTerminalApp is a repository in a real folder whose shells are kept.
func keptTerminalApp(t *testing.T, data, root string) *harness {
	t.Helper()
	h := menuTestApp(t)
	h.app.pathUserData, h.app.snapshot.Root = data, root
	h.app.settings.KeepTerminals = true
	return h
}

func keptTerminalFolders(t *testing.T) (data, root string) {
	t.Helper()
	if !termhost.Supported {
		t.Skip("shells are not kept here")
	}
	// Terminals that earlier tests made without a process wait for a shell for
	// some seconds, and would take one of this test's.
	terminalShellRegistry.mu.Lock()
	terminalShellRegistry.queue = nil
	terminalShellRegistry.mu.Unlock()
	// A short path, for the socket, whose host's files go a moment after it.
	base, err := os.MkdirTemp("", "kt")
	if err != nil {
		t.Fatal(err)
	}
	data, root = filepath.Join(base, "d"), filepath.Join(base, "r")
	if err := os.MkdirAll(root, 0o755); err != nil {
		t.Fatal(err)
	}
	store := termhost.Store{Dir: filepath.Join(data, "terminals")}
	t.Cleanup(func() {
		for _, info := range store.List(context.Background()) {
			_ = store.Kill(context.Background(), info.Ref)
		}
		for end := time.Now().Add(15 * time.Second); os.RemoveAll(base) != nil; time.Sleep(50 * time.Millisecond) {
			if time.Now().After(end) {
				t.Errorf("the background process keeps %s", base)
				return
			}
		}
	})
	return data, root
}

func waitForKept(t *testing.T, h *harness, count int) {
	t.Helper()
	waitLong(t, h, "the kept shells", func() bool {
		if len(h.app.term.sessions) != count {
			return false
		}
		for _, session := range h.app.term.sessions {
			if session.err != "" {
				t.Fatal(session.err)
			}
			if session.pane == nil || session.kept == nil {
				return false
			}
		}
		return true
	})
}

func waitLong(t *testing.T, h *harness, what string, done func() bool) {
	t.Helper()
	for end := time.Now().Add(20 * time.Second); time.Now().Before(end); time.Sleep(10 * time.Millisecond) {
		h.updates.flushPending()
		h.refresh()
		if done() {
			return
		}
	}
	t.Fatalf("waited too long for %s: %+v", what, h.app.term)
}

func TestKeptTerminalsComeBackWithTheRepository(t *testing.T) {
	data, root := keptTerminalFolders(t)
	h := keptTerminalApp(t, data, root)
	h.app.openTerminal()
	waitForKept(t, h, 1)
	h.app.splitTerminalBelow()
	waitForKept(t, h, 2)
	h.app.newTerminalTab()
	waitForKept(t, h, 3)
	h.app.term.sessions[1].name = "server"
	h.app.term.groupNames = map[uint64]string{2: "second tab"}
	h.app.term.layouts[1].percent = 30
	pane := h.app.term.sessions[1].pane
	pane.Send([]byte("echo mar''ked\r"))
	waitLong(t, h, "the command's output", func() bool { return strings.Contains(pane.Text(), "marked") })
	refs := []termhost.Ref{h.app.term.sessions[0].keptRef, h.app.term.sessions[1].keptRef, h.app.term.sessions[2].keptRef}

	if h.app.terminalUse(h.app.terminalEndsWithTab).total != 0 {
		t.Error("closing the tab counts shells that it does not end")
	}
	h.app.shutdown()

	h = keptTerminalApp(t, data, root)
	h.app.restoreKeptTerminals()
	waitForKept(t, h, 3)
	term := &h.app.term
	for i, ref := range refs {
		if term.sessions[i].keptRef != ref {
			t.Fatalf("shell %d is %+v, want %+v", i, term.sessions[i].keptRef, ref)
		}
	}
	split := term.layouts[1]
	if term.sessions[1].name != "server" || term.groupNames[2] != "second tab" || !term.panelOpen || term.active != 2 ||
		split == nil || !split.below || split.percent != 30 || split.first.sessionID != 1 || split.second.sessionID != 2 {
		t.Fatalf("the layout did not come back: %+v, split %+v", term, split)
	}
	back := term.sessions[1].pane
	waitLong(t, h, "the scrollback", func() bool { return strings.Contains(back.Text(), "marked") })

	// An explicit close ends the shell; the others stay.
	h.app.closeTerminalAt(1)
	keptEnding.Wait()
	list := h.app.terminalStore().List(context.Background())
	waitLong(t, h, "the closed shell to end", func() bool {
		list = h.app.terminalStore().List(context.Background())
		return len(list) == 2
	})
	for _, info := range list {
		if info.Ref == refs[1] {
			t.Fatal("the wrong shell was ended")
		}
	}

	// Without its file a repository still finds its shells.
	h.app.shutdown()
	if err := os.Remove(keptTerminalsFile(h.app.terminalStore(), root)); err != nil {
		t.Fatal(err)
	}
	h = keptTerminalApp(t, data, root)
	h.app.restoreKeptTerminals()
	waitForKept(t, h, 2)

	// With the setting off, closing the repository ends them as it did before.
	h.app.settings.KeepTerminals = false
	if h.app.terminalUse(h.app.terminalEndsWithTab).total != 2 {
		t.Error("closing the tab does not count the shells it ends")
	}
	h.app.shutdown()
	keptEnding.Wait()
	waitLong(t, h, "every shell to end", func() bool { return len(h.app.terminalStore().List(context.Background())) == 0 })
}

func TestKeptTerminalsBelongToTheirRepository(t *testing.T) {
	data, root := keptTerminalFolders(t)
	h := keptTerminalApp(t, data, root)
	h.app.openTerminal()
	waitForKept(t, h, 1)
	h.app.shutdown()
	other := keptTerminalApp(t, data, filepath.Dir(root))
	other.app.restoreKeptTerminals()
	if n := len(other.app.term.sessions); n != 0 {
		t.Fatalf("another repository took %d shells", n)
	}
}

// A shell that does not answer may still be at work: it is not replaced.
func TestUnreachableKeptTerminalIsNotReplaced(t *testing.T) {
	data, _ := keptTerminalFolders(t)
	store := termhost.Store{Dir: filepath.Join(data, "terminals")}
	if err := os.MkdirAll(store.Dir, 0o700); err != nil {
		t.Fatal(err)
	}
	l, err := net.Listen("unix", filepath.Join(store.Dir, "mute-1.sock"))
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	conn, err := openKeptTerminal(context.Background(), store, termhost.Ref{Host: "mute-1.sock", ID: "1"}, true, "root", data, nil, nil)
	if conn != nil || !errors.Is(err, errKeptUnreachable) {
		t.Fatalf("conn = %v, err = %v", conn, err)
	}
}

func TestKeptLayoutLeavesOutShellsThatAreGone(t *testing.T) {
	saved := &keptLayout{Percent: 40, First: &keptLayout{Session: 1}, Second: &keptLayout{Below: true, Percent: 70,
		First: &keptLayout{Session: 2}, Second: &keptLayout{Session: 3}}}
	layout := saved.restore(map[uint64]bool{1: true, 3: true})
	if layout == nil || layout.percent != 40 || layout.first.sessionID != 1 || layout.second.sessionID != 3 {
		t.Fatalf("layout = %+v", layout)
	}
	twice := &keptLayout{First: &keptLayout{Session: 1}, Second: &keptLayout{Session: 1}}
	if layout := twice.restore(map[uint64]bool{1: true}); layout == nil || layout.sessionID != 1 {
		t.Fatalf("one shell shows twice: %+v", layout)
	}
}
