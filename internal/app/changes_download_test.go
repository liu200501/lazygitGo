package app

import (
	"context"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

type changesDownloadSession struct{ fakeSession }

func (s changesDownloadSession) ChangesPatch(_ context.Context, side repository.ChangesSide, to io.Writer, files ...repository.File) error {
	names := []string{map[repository.ChangesSide]string{repository.StagedSide: "staged", repository.UnstagedSide: "unstaged", repository.BothSides: "both"}[side]}
	for _, file := range files {
		names = append(names, file.Path)
	}
	_, err := io.WriteString(to, strings.Join(names, " "))
	return err
}

func TestChangesDownloadAsPatch(t *testing.T) {
	// A window of its own for each: the notice of a saved patch lies over the
	// menu, and its button would open the desktop's file manager.
	download := func(t *testing.T, want, name string, choose func(*harness)) {
		t.Helper()
		h, _ := menuTestAppWithCalls(t)
		h.app.session = changesDownloadSession{h.app.session.(fakeSession)}
		target := filepath.Join(t.TempDir(), "saved.patch")
		dialog := &saveDialog{path: target, done: make(chan struct{})}
		stubSaveDialog(t, dialog)
		choose(h)
		<-dialog.done
		h.waitFor(t, "the patch is written", func() bool {
			content, err := os.ReadFile(target)
			return err == nil && string(content) == want
		})
		if got := filepath.Base(dialog.opts.DefaultPath); got != name {
			t.Errorf("the dialog offered %q, want %q", got, name)
		}
	}
	for item, want := range map[string][2]string{
		"Staged changes as patch":                  {"staged", "staged.patch"},
		"Unstaged changes as patch":                {"unstaged", "changes.patch"},
		"All staged and unstaged changes as patch": {"both", "all-changes.patch"},
	} {
		t.Run(item, func(t *testing.T) {
			download(t, want[0], want[1], func(h *harness) {
				if err := h.tester.Click("More actions"); err != nil {
					t.Fatal(err)
				}
				h.chooseMenuItem(t, "Download")
				h.chooseMenuItem(t, item)
			})
		})
	}
	t.Run("one file", func(t *testing.T) {
		download(t, "unstaged two.txt", "two.txt.patch", func(h *harness) {
			h.rightClick(t, "two.txt")
			h.chooseMenuItem(t, "Download as patch")
		})
	})
}
