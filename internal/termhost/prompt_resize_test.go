//go:build !windows

package termhost

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/plugins/terminal"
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

// fish has its prompt drawn anew for every width, and nothing of the old one
// stays: a prompt cut short for a narrow terminal is whole again in a wide one.
func TestFishPromptTakesTheWidth(t *testing.T) {
	fish, err := exec.LookPath("fish")
	if err != nil {
		t.Skip("no fish")
	}
	home := t.TempDir()
	if err := os.MkdirAll(filepath.Join(home, "fish"), 0o700); err != nil {
		t.Fatal(err)
	}
	config := "set -g fish_greeting\nfunction fish_prompt\n  printf 'top-%s-%s\\n> ' $COLUMNS (string repeat -n (math $COLUMNS - 12) x)\nend\n"
	if err := os.WriteFile(filepath.Join(home, "fish", "config.fish"), []byte(config), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("XDG_CONFIG_HOME", home)
	t.Setenv("XDG_DATA_HOME", home)
	_ = os.Unsetenv("fish_handle_reflow")
	conn, err := testStore(t).OpenShell(context.Background(), "root", os.TempDir(), []string{fish})
	w := show(t, conn, err)
	at := func(cols int) string {
		t.Helper()
		if err := conn.ResizePixels(cols, 16, 8, 16); err != nil {
			t.Fatal(err)
		}
		w.waitFor(t, fmt.Sprintf("top-%d-", cols))
		time.Sleep(sizeRest)
		return strings.TrimSpace(w.Text())
	}
	wide := at(100)
	if status, known := w.ShellStatus(), conn.Marks; !known || status.Phase != terminal.ShellIdle {
		t.Skip("this fish does not mark its prompt")
	}
	for range 3 {
		if narrow := at(40); strings.Count(narrow, "top-") != 1 {
			t.Fatalf("the prompt is there twice: %q", narrow)
		}
		if again := at(100); again != wide {
			t.Fatalf("the prompt is %q, was %q", again, wide)
		}
	}
}
