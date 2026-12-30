package termhost

import (
	"context"
	"net"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// Windows ask every host for its shells all the time. One that has none ends
// all the same.
func TestAnEmptyHostEndsWhileItIsAsked(t *testing.T) {
	dir, err := os.MkdirTemp("", "th")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(dir)
	name := "x-1.sock"
	l, err := net.Listen("unix", filepath.Join(dir, name))
	if err != nil {
		t.Skip(err)
	}
	served := make(chan error, 1)
	go func() { served <- serve(l, 300*time.Millisecond, startPseudoTerminal) }()
	store := Store{Dir: dir}
	limit := time.After(10 * time.Second)
	asked := 0
	for {
		if conn, _, _, err := store.ask(context.Background(), name, request{Op: opList}); err == nil {
			conn.Close()
			asked++
		}
		select {
		case <-served:
			if asked == 0 {
				t.Fatal("it was never asked")
			}
			return
		case <-limit:
			t.Fatal("it stays as long as it is asked")
		case <-time.After(50 * time.Millisecond):
		}
	}
}
