package workbench

import (
	"context"
	"path/filepath"
	"testing"
	"time"
)

// A fault in one check ends the scan with an error, rather than the app, and
// does not leave the other workers waiting.
func TestDiscoverReturnsWorkerFault(t *testing.T) {
	gitAvailable(t)
	root := t.TempDir()
	for _, name := range []string{"one", "two", "three"} {
		newRepo(t, filepath.Join(root, name))
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	_, err := (Git{}).DiscoverWith(ctx, root, DiscoverOptions{Found: func(Repo) { panic("boom") }})
	if err == nil || ctx.Err() != nil {
		t.Fatalf("err = %v, context %v", err, ctx.Err())
	}
}
