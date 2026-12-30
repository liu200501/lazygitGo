package app

import (
	"testing"
	"time"
)

// What is drawn at every step of a drag must not look a folder up on the disk
// each time, and still follow a link that was changed.
func TestDrawnPathsAreReadOnceInAWhile(t *testing.T) {
	path, reads, target := t.TempDir(), 0, "first"
	t.Cleanup(func() {
		readDrawnPath = cleanRepoPath
		drawnPaths.Lock()
		delete(drawnPaths.known, path)
		drawnPaths.Unlock()
	})
	readDrawnPath = func(string) string { reads++; return target }
	for range 100 {
		if got := drawnRepoPath(path); got != "first" {
			t.Fatalf("got %q", got)
		}
	}
	if reads != 1 {
		t.Fatalf("100 frames read the folder %d times", reads)
	}
	target = "second"
	drawnPaths.Lock()
	drawnPaths.known[path] = drawnPath{"first", time.Now().Add(-drawnPathAge)}
	drawnPaths.Unlock()
	if got := drawnRepoPath(path); got != "second" || reads != 2 {
		t.Fatalf("later it is %q after %d reads", got, reads)
	}
}
