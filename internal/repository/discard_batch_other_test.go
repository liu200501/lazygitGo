//go:build !windows

package repository

import (
	"os"
	"path/filepath"
	"testing"
)

// lockDiscardTestFile makes the containing directory unwritable on POSIX
// systems, so removing a child fails even though the file itself is writable.
func lockDiscardTestFile(t *testing.T, path string) {
	t.Helper()
	dir := filepath.Dir(path)
	if err := os.Chmod(dir, 0o500); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(dir, 0o700) })
}
