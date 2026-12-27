package app

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/egoist/mygo/plugins/terminal"

	"github.com/FleetingEcho/lazygitGo/internal/termhost"
)

const restoredConversation = "01a2af05-c092-7d31-8a65-0a7aeddc027a"

func waitForShells(t *testing.T, h *harness, count int) {
	t.Helper()
	waitLong(t, h, "the shells", func() bool {
		if len(h.app.term.sessions) != count {
			return false
		}
		for _, session := range h.app.term.sessions {
			if session.err != "" {
				t.Fatal(session.err)
			}
			// Until it has shown something a shell may not have started.
			if session.pane == nil || session.pane.Text() == "" {
				return false
			}
		}
		return true
	})
}

// Only one of two terminals takes up a conversation that both are said to have.
func TestRestoredTerminalsShareNoConversation(t *testing.T) {
	data, root := keptTerminalFolders(t)
	h := keptTerminalApp(t, data, root)
	h.app.settings.RestoreTerminals = true
	note := agentNote{Agent: "pi", Conversation: restoredConversation, Folder: root}
	keep := keptTerminals{Root: root}
	for id := range uint64(2) {
		keep.Sessions = append(keep.Sessions, keptTerminal{Session: id + 1, Group: id + 1, Dir: root, agentNote: note})
	}
	content, err := json.Marshal(keep)
	if err == nil {
		err = replaceKeptFile(keptTerminalsFile(h.app.terminalStore(), root), content)
	}
	if err != nil {
		t.Fatal(err)
	}
	h.app.settings.ResumeAgentsOff = false
	var lines []string
	newTerminalBefore := newTerminal
	newTerminal = func(terminal.Options) (*terminal.Terminal, error) { return nil, errors.New("none here") }
	t.Cleanup(func() { newTerminal = newTerminalBefore })
	h.app.restoreKeptTerminals()
	for _, session := range h.app.term.sessions {
		lines = append(lines, session.resume)
	}
	if want := []string{"pi --session " + restoredConversation, "pi"}; !slices.Equal(lines, want) {
		t.Fatalf("typed %q, want %q", lines, want)
	}
}

// Terminals come back with new shells once theirs are gone, kept or not.
func TestTerminalsAreRestored(t *testing.T) {
	for _, keep := range []bool{false, true} {
		data, root := keptTerminalFolders(t)
		folder := filepath.Join(root, "sub")
		if err := os.MkdirAll(folder, 0o755); err != nil {
			t.Fatal(err)
		}
		open := func(restore bool) *harness {
			h := keptTerminalApp(t, data, root)
			h.app.settings.KeepTerminals, h.app.settings.RestoreTerminals = keep, restore
			h.app.settings.ResumeAgentsOff = false
			return h
		}
		h := open(true)
		h.app.openTerminal()
		waitForShells(t, h, 1)
		h.app.splitTerminalBelow()
		waitForShells(t, h, 2)
		h.app.term.sessions[0].name = "build"
		h.app.term.sessions[1].agent = agentNote{Agent: "claude", Conversation: restoredConversation, Folder: folder}
		h.app.shutdown()
		if keep {
			// As the computer's restart would.
			store := h.app.terminalStore()
			for _, info := range store.List(context.Background()) {
				if err := store.Kill(context.Background(), info.Ref); err != nil {
					t.Fatal(err)
				}
			}
			waitLong(t, h, "the shells to end", func() bool { return len(store.List(context.Background())) == 0 })
		}

		h = open(false)
		h.app.restoreKeptTerminals()
		if n := len(h.app.term.sessions); n != 0 {
			t.Fatalf("%d terminals came back with the setting off", n)
		}

		h = open(true)
		h.app.restoreKeptTerminals()
		if got := h.app.term.sessions[1]; got.resume != "claude --resume "+restoredConversation || got.startDir != folder {
			t.Fatalf("restored %+v", got)
		}
		// The line is typed here only to see it: no agent is to start.
		h.app.term.sessions[1].resume = "echo resu''med"
		waitForShells(t, h, 2)
		first, second := h.app.term.sessions[0], h.app.term.sessions[1]
		if first.name != "build" || !h.app.term.panelOpen || h.app.term.layout == nil || !h.app.term.layout.below || (second.kept != nil) != keep {
			t.Fatalf("the layout did not come back: %+v", h.app.term)
		}
		waitLong(t, h, "the agent's line", func() bool { return strings.Contains(second.pane.Text(), "resumed") })
		if keep {
			// Connected to again, a shell is not typed into.
			h.app.shutdown()
			h = open(true)
			h.app.restoreKeptTerminals()
			waitForKept(t, h, 2)
			if got := h.app.term.sessions[1]; got.keptRef != second.keptRef || got.typed || got.resume != "" {
				t.Fatalf("shell %+v", got)
			}
		}
		// Closed by the user, they are gone for good.
		h.app.closeTerminalAt(1)
		h.app.closeTerminalAt(0)
		keptEnding.Wait()
		if _, err := os.Stat(keptTerminalsFile(h.app.terminalStore(), root)); !os.IsNotExist(err) {
			t.Fatalf("the file stays: %v", err)
		}
		h.app.shutdown()
	}
}

func TestReplacementOfAShell(t *testing.T) {
	h := menuTestApp(t)
	saved := keptTerminal{Ref: termhost.Ref{Host: "a.sock", ID: "1"}, Session: 3, Group: 2, Dir: filepath.Join(t.TempDir(), "gone"),
		agentNote: agentNote{Agent: "claude", Conversation: restoredConversation}}
	if got := h.app.replacement(saved); got.startDir != "" || got.resume != "" || got.keptRef != saved.Ref || got.id != 3 || got.groupID != 2 {
		t.Fatalf("without its folder: %+v", got)
	}
	saved.Dir = t.TempDir()
	h.app.settings.ResumeAgentsOff = true
	if got := h.app.replacement(saved); got.startDir != saved.Dir || got.resume != "" {
		t.Fatalf("with resuming off: %+v", got)
	}
}

// While the computer shuts down the file is left as it was.
func TestShutdownKeepsTheTerminalsFile(t *testing.T) {
	h := menuTestApp(t)
	h.app.pathUserData, h.app.snapshot.Root = t.TempDir(), t.TempDir()
	h.app.settings.RestoreTerminals = true
	h.app.term.sessions = []terminalSessionState{{id: 1, groupID: 1}}
	h.app.saveKeptTerminals()
	file := keptTerminalsFile(h.app.terminalStore(), h.app.snapshot.Root)
	before, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	old := systemEnding
	systemEnding = func() bool { return true }
	t.Cleanup(func() { systemEnding = old })
	h.app.closeTerminalAt(0)
	if after, err := os.ReadFile(file); err != nil || string(after) != string(before) {
		t.Fatalf("%q, %v", after, err)
	}
}
