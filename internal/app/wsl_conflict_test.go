package app

import (
	"context"
	"errors"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

const wslConflictText = "first\n<<<<<<< HEAD\nours\n=======\ntheirs\n>>>>>>> topic\nlast\n"

// wslConflictLog records, in order, the recovery calls and file writes of a
// save. The first of them waits for release, standing in for a slow wsl.exe.
type wslConflictLog struct {
	mu       sync.Mutex
	events   []string
	release  chan struct{}
	released sync.Once
	writeErr error
}

func (l *wslConflictLog) add(event string) {
	l.mu.Lock()
	l.events = append(l.events, event)
	l.mu.Unlock()
}

func (l *wslConflictLog) open() { l.released.Do(func() { close(l.release) }) }

func (l *wslConflictLog) all() []string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return slices.Clone(l.events)
}

type wslConflictSession struct {
	fakeSession
	log *wslConflictLog
}

func (s wslConflictSession) ListFileRecovery(context.Context) ([]repository.FileRecoveryRecord, error) {
	return nil, nil
}

func (s wslConflictSession) CaptureFileRecoveryState(ctx context.Context, _ string) (repository.FileRecoveryState, error) {
	<-s.log.release
	s.log.add("capture")
	return repository.FileRecoveryState{}, ctx.Err()
}

func (s wslConflictSession) ArchiveFileRecovery(context.Context, repository.FileRecoveryArchive) (repository.FileRecoveryRecord, error) {
	s.log.add("archive")
	return repository.FileRecoveryRecord{OperationID: "one"}, nil
}

func (s wslConflictSession) RecordFileRecoveryAfter(context.Context, string, repository.FileRecoveryState) (repository.FileRecoveryRecord, error) {
	s.log.add("record")
	return repository.FileRecoveryRecord{}, nil
}

func (s wslConflictSession) ReadFileRecovery(context.Context, string) (repository.FileRecoveryRecord, error) {
	return repository.FileRecoveryRecord{}, nil
}

func (s wslConflictSession) RestoreFileRecovery(context.Context, string) error { return nil }

func wslConflictHarness(t *testing.T) (*harness, *wslConflictLog) {
	t.Helper()
	originalRead, originalWrite, originalRoot := readWorkingFile, writeWorkingFile, isWSLConflictRoot
	t.Cleanup(func() {
		readWorkingFile, writeWorkingFile, isWSLConflictRoot = originalRead, originalWrite, originalRoot
	})
	log := &wslConflictLog{release: make(chan struct{})}
	readWorkingFile = func(string) ([]byte, error) { return []byte(wslConflictText), nil }
	writeWorkingFile = func(_ string, data []byte) error {
		log.add("write " + string(data))
		return log.writeErr
	}
	isWSLConflictRoot = func(string) bool { return true }

	h, _ := changesTestAppIn(t, []repository.File{
		{Path: "conflict.txt", Status: "UU", Unstaged: true, HasMergeConflicts: true},
	}, 1600, 900)
	h.waitFor(t, "the conflict read", func() bool {
		return !h.app.diffLoading && h.app.conflictState != nil
	})
	h.app.session = wslConflictSession{fakeSession: h.app.session.(fakeSession), log: log}
	// Runs before the harness closes, so a failed test leaves no worker behind.
	t.Cleanup(func() {
		log.open()
		h.app.waitConflictWrite()
	})
	return h, log
}

func waitWSLConflictSave(t *testing.T, h *harness) {
	t.Helper()
	h.waitFor(t, "the background conflict save", func() bool {
		return !h.app.actionBusy && (h.app.conflictState == nil || !h.app.conflictState.remoteSave.running)
	})
}

// archivedThenWritten is the order of a first save of text.
func archivedThenWritten(text string) []string {
	return []string{"capture", "archive", "write " + text, "capture", "record"}
}

func TestWSLConflictPickArchivesBeforeWritingOffTheUIThread(t *testing.T) {
	h, log := wslConflictHarness(t)

	// Returning at all shows the pick did not wait for the recovery calls.
	h.app.resolveConflictSide(conflictIncoming)
	if !h.app.actionBusy || !h.app.conflictView.ReadOnly {
		t.Fatal("the pane is not locked while the pick is saved")
	}
	if events := log.all(); len(events) != 0 {
		t.Fatalf("the file was touched before its recovery capture: %q", events)
	}
	log.open()
	waitWSLConflictSave(t, h)
	if got, want := log.all(), archivedThenWritten("first\ntheirs\nlast\n"); !slices.Equal(got, want) {
		t.Fatalf("save order = %q, want %q", got, want)
	}
	if h.app.conflictView.ReadOnly || h.app.conflictView.Buffer.String() != "first\ntheirs\nlast\n" {
		t.Fatal("the saved pick did not reach the pane")
	}
}

func TestWSLConflictFailedPickRollsBack(t *testing.T) {
	h, log := wslConflictHarness(t)
	log.writeErr = errors.New("disk full")
	log.open()

	h.app.resolveConflictSide(conflictCurrent)
	waitWSLConflictSave(t, h)
	if h.app.conflictState.text() != wslConflictText || len(h.app.conflictState.regions) != 1 {
		t.Fatalf("failed pick was not rolled back: %q", h.app.conflictState.text())
	}
	if h.app.conflictView.ReadOnly {
		t.Fatal("failed pick left the editor read-only")
	}
}

func TestWSLConflictSavesTextTypedDuringTheFirstSave(t *testing.T) {
	for _, leave := range []bool{false, true} {
		name := "pane kept"
		if leave {
			name = "pane left"
		}
		t.Run(name, func(t *testing.T) {
			h, log := wslConflictHarness(t)
			h.app.conflictView.Insert("one\n")
			h.app.syncConflictEdits()
			first := h.app.conflictView.Buffer.String()
			h.app.conflictView.Insert("two\n")
			h.app.syncConflictEdits()
			latest := h.app.conflictView.Buffer.String()
			if leave {
				h.app.resetFileDiff()
			}
			log.open()
			waitWSLConflictSave(t, h)

			want := []string{"capture", "archive", "write " + first, "capture", "record", "write " + latest}
			if got := log.all(); !slices.Equal(got, want) {
				t.Fatalf("save order = %q, want %q", got, want)
			}
			if !leave && h.app.conflictView.Buffer.Modified() {
				t.Fatal("the latest text was written but still shows as unsaved")
			}
		})
	}
}

func TestWSLConflictFailedFirstSaveDropsQueuedText(t *testing.T) {
	h, log := wslConflictHarness(t)
	log.writeErr = errors.New("disk full")
	h.app.conflictView.Insert("one\n")
	h.app.syncConflictEdits()
	h.app.conflictView.Insert("two\n")
	h.app.syncConflictEdits()
	h.app.resetFileDiff()
	log.open()
	waitWSLConflictSave(t, h)

	writes := 0
	for _, event := range log.all() {
		if strings.HasPrefix(event, "write ") {
			writes++
		}
	}
	if writes != 1 {
		t.Fatalf("writes after a failed save = %d, want only the failed one: %q", writes, log.all())
	}
}

func TestWSLConflictCloseWaitsForTheSave(t *testing.T) {
	h, log := wslConflictHarness(t)
	h.app.conflictView.Insert("one\n")
	h.app.syncConflictEdits()
	h.app.conflictView.Insert("two\n")
	latest := h.app.conflictView.Buffer.String()
	go log.open()
	// Closing cancels the repository's work first; the save must still finish.
	h.app.shutdown()

	events := log.all()
	if len(events) == 0 || events[len(events)-1] != "write "+latest {
		t.Fatalf("closing did not leave the latest text on disk: %q", events)
	}
}
