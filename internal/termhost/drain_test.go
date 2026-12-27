package termhost

import (
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

// The end of what a program writes just before it ends is not cut off.
func TestLongLastOutputIsWhole(t *testing.T) {
	store, ctx := testStore(t), context.Background()
	file := filepath.Join(t.TempDir(), "long.txt")
	var text strings.Builder
	for i := range 60000 {
		fmt.Fprintf(&text, "line %d of a long text\n", i)
	}
	if err := os.WriteFile(file, []byte(text.String()+"the very end\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	command := []string{"cat", file}
	if runtime.GOOS == "windows" {
		command = []string{"cmd.exe", "/c", "type", file}
	}
	conn, err := store.Open(ctx, "root", os.TempDir(), command)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	conn.Bind(func(int, int) {}, func() {})
	if err := conn.Resize(80, 24); err != nil {
		t.Fatal(err)
	}
	all, _ := io.ReadAll(conn)
	if !strings.Contains(string(all), "the very end") {
		t.Errorf("%d bytes, which end in %q", len(all), all[max(0, len(all)-80):])
	}
	if code, ok := conn.ExitStatus(); code != 0 || !ok {
		t.Errorf("exit %d, %v", code, ok)
	}
}

func TestDrainWaitsForAReaderThatIsHeldUp(t *testing.T) {
	d := newDrain()
	_, _ = d.read(func([]byte) (int, error) { return 1, nil }, nil)
	rested := make(chan struct{})
	go func() { d.rest(); close(rested) }()
	select {
	case <-rested:
		t.Fatal("closed while its output was not taken")
	case <-time.After(3 * restQuiet):
	}
	_, _ = d.read(func([]byte) (int, error) { return 0, io.EOF }, nil)
	select {
	case <-rested:
	case <-time.After(time.Second):
		t.Fatal("waits after the end")
	}
}

// A host whose socket was removed makes it again: its shells are to be found.
func TestHostKeepsItsSocket(t *testing.T) {
	store, ctx := testStore(t), context.Background()
	w := open(t, store)
	shell := store.List(ctx)[0].PID
	for range 2 {
		if err := os.Remove(store.Path(w.conn.Host)); err != nil {
			t.Fatal(err)
		}
		until(t, "the socket", func() bool {
			list := store.List(ctx)
			return len(list) == 1 && list[0].PID == shell
		})
	}
}

// Each host has a log of its own, and only a few of those gone stay.
func TestHostLogs(t *testing.T) {
	store := testStore(t)
	if err := os.MkdirAll(store.Dir, 0o700); err != nil {
		t.Fatal(err)
	}
	for i := range 9 {
		path := store.logPath(fmt.Sprintf("old-%d.sock", i))
		if err := os.WriteFile(path, []byte("why"), 0o600); err != nil {
			t.Fatal(err)
		}
		at := time.Now().Add(-time.Duration(i) * time.Hour)
		_ = os.Chtimes(path, at, at)
	}
	open(t, store)
	files, _ := filepath.Glob(filepath.Join(store.Dir, "host-*.log"))
	if len(files) != logsKept+1 {
		t.Errorf("%d logs: %v", len(files), files)
	}
	if _, err := os.Stat(store.logPath("old-0.sock")); err != nil {
		t.Error("the newest is gone")
	}
}
