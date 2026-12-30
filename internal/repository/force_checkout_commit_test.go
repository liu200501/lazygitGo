package repository

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestForceCheckoutCommitOverwritesWhatBlocksAPlainCheckout(t *testing.T) {
	t.Parallel()
	f := newCheckoutUndoFixture(t)
	commit := Commit{Hash: f.featureSHA, ShortHash: f.featureSHA[:7]}
	if err := os.WriteFile(filepath.Join(f.dir, "a.txt"), []byte("local edit\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := f.session.CheckoutCommit(context.Background(), commit); err == nil {
		t.Fatal("a plain checkout should refuse to overwrite the edit")
	}
	if err := f.session.ForceCheckoutCommit(context.Background(), commit); err != nil {
		t.Fatal(err)
	}
	if got := strings.TrimSpace(gitOutput(t, f.dir, "rev-parse", "HEAD")); got != f.featureSHA {
		t.Fatalf("HEAD = %s, want %s", got, f.featureSHA)
	}
	runGitExpectFailure(t, f.dir, "symbolic-ref", "-q", "HEAD")
	if got, err := os.ReadFile(filepath.Join(f.dir, "a.txt")); err != nil || string(got) != "feature contents\n" {
		t.Fatalf("a.txt = %q, %v; want the commit's contents", got, err)
	}
	if _, err := os.Stat(filepath.Join(f.dir, "local.bin")); err != nil {
		t.Fatalf("untracked file must stay: %v", err)
	}
}
