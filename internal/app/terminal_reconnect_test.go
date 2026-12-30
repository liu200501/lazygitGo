package app

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/FleetingEcho/lazygitGo/internal/agents"
	"github.com/FleetingEcho/lazygitGo/internal/termhost"
)

// The end of the process that keeps the shells is told, and each terminal gets
// a new shell by itself, where its agent goes on.
func TestTerminalsComeBackAfterTheirProcessIsGone(t *testing.T) {
	data, root := keptTerminalFolders(t)
	h := keptTerminalApp(t, data, root)
	h.app.openTerminal()
	waitForKept(t, h, 1)
	h.app.newTerminalTab()
	waitForKept(t, h, 2)
	store := h.app.terminalStore()
	var before []termhost.Info
	// A shell has no process until it is started, at the size of its pane.
	waitLong(t, h, "the shells to start", func() bool {
		before = store.List(context.Background())
		return len(before) == 2 && before[0].PID != 0 && before[1].PID != 0
	})
	note := agentNote{Agent: "claude", Conversation: "0b1d5b0c-5d0c-4c39-9a1b-111111111111", Folder: root}
	h.app.term.sessions[0].agent, h.app.term.sessions[1].agent = note, note
	refs := []termhost.Ref{h.app.term.sessions[0].keptRef, h.app.term.sessions[1].keptRef}
	host := 0
	for _, p := range agents.Processes() {
		if p.PID == before[0].PID {
			host = p.Parent
		}
	}
	process, err := os.FindProcess(host)
	if err != nil || host == 0 || host == os.Getpid() {
		t.Fatalf("the process is %d, %v", host, err)
	}
	if err := process.Kill(); err != nil {
		t.Fatal(err)
	}
	waitLong(t, h, "new shells", func() bool {
		for i := range h.app.term.sessions {
			session := &h.app.term.sessions[i]
			if session.keptRef == refs[i] || session.keptRef.ID == "" || session.ended != "" || session.loading {
				return false
			}
		}
		return true
	})
	resumed := 0
	for i := range h.app.term.sessions {
		if strings.Contains(h.app.term.sessions[i].sentInput, note.Conversation) {
			resumed++
		}
	}
	if resumed != 1 {
		t.Errorf("%d terminals took the conversation up", resumed)
	}
	lost := lostSince(store, before, store.List(context.Background()))
	if lost.count != 2 || filepath.Dir(lost.log) != store.Dir {
		t.Errorf("lost %+v", lost)
	}
}

// A terminal that another window took is left to it.
func TestTerminalTakenByAnotherWindowIsNotTakenBack(t *testing.T) {
	data, root := keptTerminalFolders(t)
	h := keptTerminalApp(t, data, root)
	h.app.openTerminal()
	waitForKept(t, h, 1)
	session := &h.app.term.sessions[0]
	conn, err := h.app.terminalStore().Attach(context.Background(), session.keptRef)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	waitLong(t, h, "the terminal to say so", func() bool { return session.ended != "" })
	if want := tr("This terminal is shown in another window."); session.ended != want {
		t.Fatalf("says %q", session.ended)
	}
	attempt := session.attempt
	for end := time.Now().Add(800 * time.Millisecond); time.Now().Before(end); time.Sleep(20 * time.Millisecond) {
		h.updates.flushPending()
		h.refresh()
	}
	if session.attempt != attempt || session.ended == "" {
		t.Error("it was taken back")
	}
}

func TestHostThatEndsWellLosesNothing(t *testing.T) {
	data, root := keptTerminalFolders(t)
	h := keptTerminalApp(t, data, root)
	h.app.openTerminal()
	waitForKept(t, h, 1)
	store := h.app.terminalStore()
	before := store.List(context.Background())
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if hosts, left := store.Stop(ctx); hosts != 1 || len(left) > 0 {
		t.Fatalf("%d hosts, left %v", hosts, left)
	}
	if lost := lostSince(store, before, nil); len(before) != 1 || lost.count != 0 {
		t.Errorf("of %d shells lost %+v", len(before), lost)
	}
}

// Closing the last terminal leaves its host waiting for the next one for a
// while. It has not said yet that it ended, and has lost nothing.
func TestClosingTheLastTerminalLosesNothing(t *testing.T) {
	data, root := keptTerminalFolders(t)
	h := keptTerminalApp(t, data, root)
	h.app.openTerminal()
	waitForKept(t, h, 1)
	store := h.app.terminalStore()
	before := store.List(context.Background())
	if len(before) != 1 {
		t.Fatalf("%d shells", len(before))
	}
	if err := store.Kill(context.Background(), before[0].Ref); err != nil {
		t.Fatal(err)
	}
	waited := false
	for end := time.Now().Add(10 * time.Second); time.Now().Before(end); time.Sleep(10 * time.Millisecond) {
		hosts, running, _ := store.Hosts(context.Background())
		if len(running) > 0 {
			continue
		}
		waited = waited || len(hosts) == 1
		if lost := lostSince(store, before, running); lost.count != 0 {
			t.Fatalf("a terminal that was closed counts as lost: %+v", lost)
		}
		if len(hosts) == 0 {
			break
		}
	}
	if !waited {
		t.Fatal("the host was never seen without shells")
	}
}
