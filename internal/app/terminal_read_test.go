package app

import (
	"context"
	"net"
	"os"
	"path/filepath"
	"testing"
	"time"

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
	before := []termhost.Info{{Ref: termhost.Ref{Host: "mute-1.sock", ID: "1"}}, {Ref: termhost.Ref{Host: "gone-1.sock", ID: "2"}}}
	st := &terminalsState{}
	running, _, _ := st.readShells(ctx, termhost.Store{Dir: dir}, before, nil, map[int]string{})
	if len(running) != 1 || running[0].Ref != before[0].Ref {
		t.Fatalf("running = %+v, want the shell of the silent host", running)
	}
}
