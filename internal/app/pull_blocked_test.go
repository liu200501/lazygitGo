package app

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

type blockedPullSession struct {
	fakeSession
	blocked *repository.PullBlockedError
	kept    bool
}

func (s blockedPullSession) Pull(context.Context) error {
	return fmt.Errorf("pull: %w", s.blocked)
}

func (s blockedPullSession) PullWithAutostash(context.Context, repository.PullStrategy) (bool, error) {
	s.calls.record("autostash")
	return s.kept, nil
}

func TestBlockedPullOffersToSetChangesAside(t *testing.T) {
	for _, kept := range []bool{false, true} {
		h, calls := menuTestAppWithCalls(t)
		h.app.session = blockedPullSession{h.app.session.(fakeSession), &repository.PullBlockedError{Local: []string{"src/a.txt"}}, kept}
		h.app.pullNow()
		h.waitFor(t, "the question", func() bool { return h.app.confirm != nil })
		if c := h.app.confirm; !strings.Contains(c.message, "src/a.txt") || c.alternativeLabel != "Commit first" {
			t.Fatalf("asked %+v", c)
		}
		h.app.acceptConfirm()
		want := "Pulled, and your changes are back"
		if kept {
			want = "Pulled, but your changes conflict"
		}
		h.waitFor(t, "the notice", func() bool { return h.tester.HasText(want) })
		if !calls.has("autostash") {
			t.Fatal("the pull did not set the changes aside")
		}
	}
}

// A stash of tracked changes does not move an untracked file out of the way.
func TestPullBlockedByUntrackedFilesOffersNoStash(t *testing.T) {
	h, _ := menuTestAppWithCalls(t)
	h.app.session = blockedPullSession{h.app.session.(fakeSession), &repository.PullBlockedError{Untracked: []string{"new.txt"}}, false}
	h.app.pullNow()
	h.waitFor(t, "the question", func() bool { return h.app.confirm != nil })
	if c := h.app.confirm; c.confirmLabel != "Open Changes" || c.alternativeLabel != "" || !strings.Contains(c.message, "new.txt") {
		t.Fatalf("asked %+v", c)
	}
}

// Files that differ only in line endings leave the list as they are staged.
func TestStagingSaysWhichFilesHadNothingToStage(t *testing.T) {
	dir, session := newStagingRepo(t)
	// The attribute converts as core.autocrlf does, which the test environment sets.
	if err := os.WriteFile(filepath.Join(dir, ".git", "info", "attributes"), []byte("b.txt text\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "b.txt"), []byte("same\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	runGitIn(t, dir, "add", "b.txt")
	runGitIn(t, dir, "commit", "-m", "b", "--", "b.txt")
	if err := os.WriteFile(filepath.Join(dir, "b.txt"), []byte("same\r\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	h := newFileRecoveryApp(t, dir, session)
	h.app.confirm = nil
	if len(h.app.snapshot.Files) != 3 {
		t.Fatalf("listed %+v, want 3 files", h.app.snapshot.Files)
	}
	h.app.beginBatchStage(h.app.snapshot.Files, true)
	h.waitFor(t, "the stage", func() bool { return !h.app.actionBusy })
	h.refresh()
	if !h.tester.HasText("Staged 2 files; 1 had nothing to stage") {
		t.Fatalf("texts %q, error %q, status %q", h.texts(), h.app.actionError, runGitIn(t, dir, "status", "--porcelain=v1"))
	}
}
