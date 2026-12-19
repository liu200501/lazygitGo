package app

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

// git add can succeed and leave a file unstaged, as with two names that differ
// only in letter case. The fake session's status never changes, which is that.
func TestStageThatLeavesFilesUnstagedDoesNotReportSuccess(t *testing.T) {
	h, calls := menuTestAppWithCalls(t)
	h.app.setWorkspaceTab(sectionChanges)
	h.tester.Frame()
	h.app.stageAllShown()
	h.waitFor(t, "the stage notice", func() bool { return h.tester.HasText("Not staged: 1 files") })
	if h.tester.HasText("Staged all changes") {
		t.Fatalf("a stage that left a file reported success, calls = %v", calls.calls)
	}
}

type unreadableFilesSession struct{ fakeSession }

func (unreadableFilesSession) StageAll(context.Context) error {
	return &repository.PartialStageError{Files: []string{"a.bin", "b.bin", "c.bin", "d.bin", "e.bin", "f.bin", "g.bin"}}
}

// Files Git could not read are named in a notice, not shown as a failed action.
func TestStageAllNamesTheFilesItCouldNotRead(t *testing.T) {
	h := menuTestApp(t)
	h.app.session = unreadableFilesSession{h.app.session.(fakeSession)}
	h.app.stageAllShown()
	h.waitFor(t, "the stage", func() bool { return !h.app.actionBusy })
	h.refresh()
	shown := strings.Join(h.texts(), "\n")
	for _, want := range []string{"Not staged: 7 files", "a.bin", "e.bin", "…"} {
		if !strings.Contains(shown, want) {
			t.Fatalf("no %q in %q", want, shown)
		}
	}
	if h.app.actionError != "" || strings.Contains(shown, "f.bin") {
		t.Fatalf("error %q, texts %q", h.app.actionError, shown)
	}
}

// manyFilesSession lists many files and holds their line counts until let go.
type manyFilesSession struct {
	fakeSession
	files   []repository.File
	release chan struct{}
}

func (manyFilesSession) StageAll(context.Context) error { return nil }

func (s manyFilesSession) OpeningSnapshot(context.Context) (repository.Snapshot, error) {
	snapshot := s.snapshot
	snapshot.Files, snapshot.FileStatsDeferred = slices.Clone(s.files), true
	return snapshot, nil
}

func (s manyFilesSession) OpeningFileStats(ctx context.Context, files []repository.File) ([]repository.File, error) {
	select {
	case <-s.release:
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	filled := slices.Clone(files)
	filled[0].LinesAdded = 7
	return filled, nil
}

func TestActionOnManyFilesShowsThemBeforeCountingLines(t *testing.T) {
	h := menuTestApp(t)
	files := make([]repository.File, deferredStatsFiles)
	for i := range files {
		files[i] = repository.File{Path: fmt.Sprintf("f%04d.txt", i), Status: "A ", Staged: true, Added: true}
	}
	session := manyFilesSession{h.app.session.(fakeSession), files, make(chan struct{})}
	h.app.session = session
	h.app.snapshot.Files = files
	h.app.stageAllShown()
	h.waitFor(t, "the list", func() bool { return !h.app.actionBusy })
	if !h.app.snapshot.FileStatsDeferred || len(h.app.snapshot.Files) != len(files) {
		t.Fatalf("waited for the counts: deferred %v, %d files", h.app.snapshot.FileStatsDeferred, len(h.app.snapshot.Files))
	}
	close(session.release)
	h.waitFor(t, "the counts", func() bool { return !h.app.snapshot.FileStatsDeferred })
	if h.app.snapshot.Files[0].LinesAdded != 7 {
		t.Fatalf("counts: %+v", h.app.snapshot.Files[0])
	}
}
