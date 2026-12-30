package repository

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

// A worktree's sparse folders can be read, extended and removed again, and a
// non-ASCII folder survives the round trip.
func TestSparseCheckoutCanBeChangedAfterTheWorktreeExists(t *testing.T) {
	dir, session := recoveryRepository(t)
	for _, name := range []string{"kept/a.txt", "文档/b.txt"} {
		if err := os.MkdirAll(filepath.Join(dir, filepath.Dir(name)), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, name), []byte("x\n"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	runGit(t, dir, "add", ".")
	runGit(t, dir, "commit", "-m", "folders")
	ctx := context.Background()
	tree := filepath.Join(t.TempDir(), "tree")
	if err := session.CreateWorktree(ctx, WorktreeCreateOptions{Path: tree, Base: "HEAD", Detach: true, SparsePaths: []string{"kept"}}); err != nil {
		t.Fatal(err)
	}
	check := func(want []string, present bool) {
		t.Helper()
		got, err := session.SparseCheckoutPaths(ctx, tree)
		if err != nil || !slices.Equal(got, want) {
			t.Fatalf("paths = %q, %v; want %q", got, err, want)
		}
		if _, err := os.Stat(filepath.Join(tree, "文档", "b.txt")); (err == nil) != present {
			t.Fatalf("folder present = %v, want %v", err == nil, present)
		}
	}
	check([]string{"kept"}, false)
	if err := session.SetSparseCheckout(ctx, tree, []string{"kept", "文档"}); err != nil {
		t.Fatal(err)
	}
	check([]string{"kept", "文档"}, true)
	if err := session.SetSparseCheckout(ctx, tree, nil); err != nil {
		t.Fatal(err)
	}
	check(nil, true)
}
