package app

import (
	"context"
	"net"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/FleetingEcho/lazygitGo/internal/agents"
	"github.com/FleetingEcho/lazygitGo/internal/termhost"
)

// A host too busy to answer keeps its shells on the list; one that is gone does not.
func TestReadKeepsShellsOfASilentHost(t *testing.T) {
	if !termhost.Supported {
		t.Skip("not supported here")
	}
	dir, err := os.MkdirTemp("", "th")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(dir)
	l, err := net.Listen("unix", filepath.Join(dir, "mute-1.sock"))
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer cancel()
	original := findTerminalAgents
	findTerminalAgents = func([]int, []string, map[int]agents.Held) map[int]agents.Running {
		return map[int]agents.Running{7: {Kind: agents.Kind{ID: "claude"}, PID: 70}}
	}
	t.Cleanup(func() { findTerminalAgents = original })
	before := []termhost.Info{{Ref: termhost.Ref{Host: "mute-1.sock", ID: "1"}, PID: 7}, {Ref: termhost.Ref{Host: "gone-1.sock", ID: "2"}}}
	st := &terminalsState{}
	running, found, _ := st.readShells(ctx, termhost.Store{Dir: dir}, before, nil, nil, map[int]string{})
	if len(running) != 1 || running[0].Ref != before[0].Ref {
		t.Fatalf("running = %+v, want the shell of the silent host", running)
	}
	// Its screen was not read, which does not say that its agent is at rest.
	st.running = running
	entry := agentEntry{ref: running[0].Ref, run: found[7]}
	if got := st.agentReading(entry, &agentStatus{}); !got.Skip {
		t.Errorf("an unread screen reads as %+v", got)
	}
	st.running[0].Unread, st.running[0].Screen = false, "a prompt"
	if got := st.agentReading(entry, &agentStatus{}); got.Skip || got.State != agents.Idle {
		t.Errorf("a prompt reads as %+v", got)
	}
}
