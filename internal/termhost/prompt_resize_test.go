//go:build !windows

package termhost

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"
)

// A new size clears zsh's prompt, for zsh to draw it anew. It does not when
// its window has its old size again by the time it looks.
func TestPromptStaysWhenTheSizeGoesThereAndBack(t *testing.T) {
	zsh, err := exec.LookPath("zsh")
	if err != nil {
		t.Skip("no zsh")
	}
	home := t.TempDir()
	if err := os.WriteFile(filepath.Join(home, ".zshrc"), []byte("PS1='ready> '\nunset HISTFILE\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("ZDOTDIR", home)
	store := testStore(t)
	conn, err := store.OpenShell(context.Background(), "root", os.TempDir(), []string{zsh})
	w := show(t, conn, err)
	if err := conn.ResizePixels(80, 24, 8, 16); err != nil {
		t.Fatal(err)
	}
	w.waitFor(t, "ready>")
	for _, other := range []size{{100, 24, 8, 16}, {80, 30, 8, 16}, {100, 30, 8, 16}} {
		for range 10 {
			_ = conn.ResizePixels(other.cols, other.rows, other.cellW, other.cellH)
			_ = conn.ResizePixels(80, 24, 8, 16)
			time.Sleep(150 * time.Millisecond)
			w.waitFor(t, "ready>")
			if cols, rows := w.Size(); cols != 80 || rows != 24 {
				t.Fatalf("the size stays %dx%d", cols, rows)
			}
		}
	}
}
