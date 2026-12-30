package app

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

func TestRealAppConflictUseCurrentRestartRestoreUnresolved(t *testing.T) {
	dir, session := newFileRecoveryConflict(t, conflictVersions{
		name: "conflict.txt",
		base: []byte("before\nbase\nafter\n"), current: []byte("before\ncurrent\nafter\n"), incoming: []byte("before\nincoming\nafter\n"),
	})
	path := "conflict.txt"
	originalFile := readRecoveryFile(t, dir, path)
	if !bytes.Contains(originalFile, []byte("<<<<<<<")) {
		t.Fatalf("real merge left no markers: %q", originalFile)
	}
	originalIndex := runGitIn(t, dir, "ls-files", "--stage", "-z", "--", path)
	if got := strings.Count(originalIndex, "\x00"); got != 3 {
		t.Fatalf("original index has %d stages, want 3: %q", got, originalIndex)
	}
	h := newFileRecoveryApp(t, dir, session)
	h.app.confirm = nil
	if err := h.tester.Click("Use current " + path); err != nil {
		t.Fatalf("whole-file Use current entry: %v; texts=%q", err, h.texts())
	}
	h.confirmAttentionForTest(t)
	h.waitFor(t, "Use current and durable after-state", func() bool {
		return !h.app.actionBusy && h.app.actionError == "" && !hasConflictedFiles(h.app.snapshot.Files) && len(h.app.snapshot.FileRecoveries) == 1
	})
	if got := readRecoveryFile(t, dir, path); !bytes.Equal(got, []byte("before\ncurrent\nafter\n")) {
		t.Fatalf("Use current wrote %q", got)
	}
	record := h.app.snapshot.FileRecoveries[0]
	if !fileRecoveryHasUnresolved(record) || !record.After.Index.Stage0.Present || record.After.Index.Stage1.Present {
		t.Fatalf("whole-file stage did not preserve Initial/After separation: %#v", record)
	}

	// Unrelated staged and unstaged work must neither block nor be reverted by
	// the recovered path's exact worktree/index CAS.
	other := filepath.Join(dir, "unrelated.txt")
	if err := os.WriteFile(other, []byte("staged other\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	runGitIn(t, dir, "add", "--", "unrelated.txt")
	otherIndex := runGitIn(t, dir, "show", ":unrelated.txt")
	if err := os.WriteFile(other, []byte("staged other\nnew unstaged work\x00\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	otherWorktree := readRecoveryFile(t, dir, "unrelated.txt")
	if closer, ok := session.(interface{ Close() error }); ok {
		if err := closer.Close(); err != nil {
			t.Fatal(err)
		}
	}

	reopened, err := (repository.Opener{}).Open(context.Background(), dir)
	if err != nil {
		t.Fatal(err)
	}
	restarted := newFileRecoveryApp(t, dir, reopened)
	restarted.waitFor(t, "reopened durable recovery", func() bool {
		return len(restarted.app.snapshot.FileRecoveries) == 1
	})
	restarted.tester.Frame()
	// Use current can equal HEAD, in which case Git correctly removes the path
	// from Staged Changes. The Operation-context recovery entry remains.
	if err := restarted.tester.Click("Conflict recovery"); err != nil {
		t.Fatalf("Operation recovery entry missing after restart: %v; texts=%q", err, restarted.texts())
	}
	restarted.refresh()
	restarted.waitFor(t, "the preview of the conflict", func() bool {
		return restarted.app.journal.preview != nil && !restarted.app.journal.loading
	})
	restarted.refresh()
	if err := restarted.tester.Click("Restore unresolved"); err != nil {
		t.Fatalf("recovery-panel restore entry: %v; texts=%q", err, restarted.texts())
	}
	restarted.tester.Frame()
	if restarted.app.confirm == nil {
		t.Fatal("restoring unresolved work did not ask for destructive confirmation")
	}
	if err := restarted.tester.Click("Restore unresolved"); err != nil {
		t.Fatalf("confirm Restore unresolved: %v; texts=%q", err, restarted.texts())
	}
	restarted.waitFor(t, "Restore Unresolved after restart", func() bool {
		return !restarted.app.actionBusy && restarted.app.actionError == "" && hasConflictedFiles(restarted.app.snapshot.Files)
	})
	if got := readRecoveryFile(t, dir, path); !bytes.Equal(got, originalFile) {
		t.Fatalf("restored marker bytes = %q, want %q", got, originalFile)
	}
	if got := runGitIn(t, dir, "ls-files", "--stage", "-z", "--", path); got != originalIndex {
		t.Fatalf("restored unmerged index = %q, want %q", got, originalIndex)
	}
	if got := readRecoveryFile(t, dir, "unrelated.txt"); !bytes.Equal(got, otherWorktree) {
		t.Fatalf("unrelated worktree changed: %q", got)
	}
	if got := runGitIn(t, dir, "show", ":unrelated.txt"); got != otherIndex {
		t.Fatalf("unrelated index changed: %q, want %q", got, otherIndex)
	}
	stored := onlyRecoveryRecord(t, reopened)
	if stored.Status != repository.FileRecoveryRestored || stored.Progress != repository.FileRecoveryIndexRestored {
		t.Fatalf("restore did not finish its durable journal: %#v", stored)
	}
}

func TestRealAppConflictHunksThenStagedRestoreOriginalUnresolved(t *testing.T) {
	stable := "stable 1\nstable 2\nstable 3\nstable 4\nstable 5\nstable 6\nstable 7\nstable 8\n"
	dir, session := newFileRecoveryConflict(t, conflictVersions{
		name:     "conflict.txt",
		base:     []byte("before\nbase one\n" + stable + "base two\nafter\n"),
		current:  []byte("before\ncurrent one\n" + stable + "current two\nafter\n"),
		incoming: []byte("before\nincoming one\n" + stable + "incoming two\nafter\n"),
	})
	path := "conflict.txt"
	originalFile := readRecoveryFile(t, dir, path)
	originalIndex := runGitIn(t, dir, "ls-files", "--stage", "-z", "--", path)
	h := newFileRecoveryApp(t, dir, session)
	h.waitFor(t, "real two-hunk conflict editor", func() bool {
		return h.app.conflictState != nil && len(h.app.conflictState.regions) == 2
	})
	h.refresh()
	if err := h.tester.Click("Use current"); err != nil {
		t.Fatalf("first conflict hunk: %v; texts=%q", err, h.texts())
	}
	h.waitFor(t, "initial hunk recovery", func() bool {
		return len(h.app.snapshot.FileRecoveries) == 1
	})
	first := onlyRecoveryRecord(t, session)
	if first.After.Index.Stage0.Present || first.After.Index.Stage1.Present == false {
		t.Fatalf("hunk selection unexpectedly changed the index: %#v", first.After.Index)
	}
	h.refresh()
	if err := h.tester.Click("Use incoming"); err != nil {
		t.Fatalf("second conflict hunk: %v; texts=%q", err, h.texts())
	}
	h.waitFor(t, "updated hunk after-state", func() bool {
		record := onlyRecoveryRecord(t, session)
		return len(record.Journal) >= 3 && record.UpdatedAt >= first.UpdatedAt
	})
	second := onlyRecoveryRecord(t, session)
	if second.OperationID != first.OperationID {
		t.Fatal("successive hunks created a new initial recovery instead of advancing the original")
	}
	wantMixed := []byte("before\ncurrent one\n" + stable + "incoming two\nafter\n")
	if got := readRecoveryFile(t, dir, path); !bytes.Equal(got, wantMixed) {
		t.Fatalf("mixed hunk result = %q, want %q", got, wantMixed)
	}
	h.refresh()
	if err := h.tester.Click("Mark resolved"); err != nil {
		t.Fatalf("mark mixed resolution staged: %v; texts=%q", err, h.texts())
	}
	h.waitFor(t, "staged mixed resolution", func() bool {
		return !h.app.actionBusy && h.app.actionError == "" && !hasConflictedFiles(h.app.snapshot.Files)
	})
	staged := onlyRecoveryRecord(t, session)
	if staged.OperationID != first.OperationID || !staged.After.Index.Stage0.Present || !fileRecoveryHasUnresolved(staged) {
		t.Fatalf("staging replaced the original unresolved record: %#v", staged)
	}
	h.refresh()
	if err := h.tester.Click("Restore unresolved " + path); err != nil {
		t.Fatalf("staged-row recovery entry: %v; texts=%q", err, h.texts())
	}
	h.refresh()
	if err := h.tester.Click("Restore unresolved"); err != nil {
		t.Fatalf("confirm staged-row restore: %v; texts=%q", err, h.texts())
	}
	h.waitFor(t, "restore original multi-hunk conflict", func() bool {
		return !h.app.actionBusy && h.app.actionError == "" && hasConflictedFiles(h.app.snapshot.Files)
	})
	if got := readRecoveryFile(t, dir, path); !bytes.Equal(got, originalFile) {
		t.Fatalf("restored original markers = %q, want %q", got, originalFile)
	}
	if got := runGitIn(t, dir, "ls-files", "--stage", "-z", "--", path); got != originalIndex {
		t.Fatalf("restored original stages = %q, want %q", got, originalIndex)
	}
}

func TestRealAppUnstageResolvedConflictReturnsItToChangesWithoutRestoringTheConflict(t *testing.T) {
	dir, session := newFileRecoveryConflict(t, conflictVersions{
		name: "conflict.txt",
		base: []byte("base\n"), current: []byte("current\n"), incoming: []byte("incoming\n"),
	})
	path := "conflict.txt"
	h := newFileRecoveryApp(t, dir, session)
	h.app.confirm = nil
	if err := h.tester.Click("Use incoming " + path); err != nil {
		t.Fatalf("whole-file Use incoming entry: %v; texts=%q", err, h.texts())
	}
	h.confirmAttentionForTest(t)
	h.waitFor(t, "resolved conflict staged with recovery", func() bool {
		return !h.app.actionBusy && h.app.actionError == "" && !hasConflictedFiles(h.app.snapshot.Files) && len(h.app.snapshot.FileRecoveries) == 1
	})
	h.refresh()
	if err := h.tester.Click("Unstage " + path); err != nil {
		t.Fatalf("unstage resolved conflict: %v; texts=%q", err, h.texts())
	}
	h.refresh()
	if h.app.confirm != nil {
		t.Fatalf("unstaging a resolved conflict opened a confirmation: %#v", h.app.confirm)
	}
	h.waitFor(t, "unstaged file back in Changes", func() bool {
		if h.app.actionBusy || h.app.actionError != "" {
			return false
		}
		for _, file := range h.app.snapshot.Files {
			if file.Path == path {
				return file.Unstaged && !file.Staged && !file.HasMergeConflicts
			}
		}
		return false
	})
	if got := readRecoveryFile(t, dir, path); string(got) != "incoming\n" {
		t.Fatalf("unstaging changed the resolved file: %q", got)
	}
	if out := runGitIn(t, dir, "ls-files", "-u", "--", path); out != "" {
		t.Fatalf("unstaging put the conflict back: %q", out)
	}
}

func TestRealAppFileRecoveryAfterStateChangedPreservesNewWork(t *testing.T) {
	dir, session := newFileRecoveryConflict(t, conflictVersions{
		name: "conflict.txt", base: []byte("base\n"), current: []byte("current\n"), incoming: []byte("incoming\n"),
	})
	file := recoveryConflictFile(t, session, "conflict.txt")
	if err := runFileRecoveryMutation(context.Background(), session, file.Path, func() error {
		return requireChangesSession(session).ResolveConflict(context.Background(), file, true)
	}); err != nil {
		t.Fatal(err)
	}
	record := onlyRecoveryRecord(t, session)
	afterIndex := runGitIn(t, dir, "ls-files", "--stage", "-z", "--", file.Path)
	newer := []byte("newer user work\x00\n")
	if err := os.WriteFile(filepath.Join(dir, file.Path), newer, 0o644); err != nil {
		t.Fatal(err)
	}
	other := filepath.Join(dir, "other.txt")
	if err := os.WriteFile(other, []byte("independent work\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	err := session.(repository.FileRecoverySession).RestoreFileRecovery(context.Background(), record.OperationID)
	var conflict *repository.FileRecoveryConflictError
	if !errors.Is(err, repository.ErrFileRecoveryAfterStateChanged) || !errors.As(err, &conflict) || conflict.Component != "worktree" {
		t.Fatalf("after-CAS error = %#v", err)
	}
	if got := readRecoveryFile(t, dir, file.Path); !bytes.Equal(got, newer) {
		t.Fatalf("CAS overwrote new work: %q", got)
	}
	if got := runGitIn(t, dir, "ls-files", "--stage", "-z", "--", file.Path); got != afterIndex {
		t.Fatal("CAS failure changed the recovered path's index")
	}
	if got := readRecoveryFile(t, dir, "other.txt"); string(got) != "independent work\n" {
		t.Fatalf("unrelated work changed: %q", got)
	}
	stored, err := session.(repository.FileRecoverySession).ReadFileRecovery(context.Background(), record.OperationID)
	if err != nil || stored.Status != repository.FileRecoveryInterrupted || stored.Progress != repository.FileRecoveryPending {
		t.Fatalf("failed CAS did not leave Retry state: %#v, %v", stored, err)
	}
	if stored.After.Worktree.Digest != record.After.Worktree.Digest || stored.After.Index.Stage0.OID != record.After.Index.Stage0.OID {
		t.Fatal("failed CAS replaced the saved after-state")
	}

	a := newApp(fileRecoveryOpener{session: session})
	a.snapshot.FileRecoveries = []repository.FileRecoveryRecord{stored}
	a.session = session
	a.state = stateReady
	a.settings.VisibleSections = defaultVisibleSections
	h := &harness{app: a, updates: newUpdates()}
	a.update = h.updates.update
	a.openActivityRecovery()
	h.tester = ui.NewTester(a.view, 1000, 800)
	t.Cleanup(h.tester.Close)
	h.refresh()
	h.waitFor(t, "the kept conflict", func() bool { return a.journal.preview != nil && !a.journal.loading })
	h.refresh()
	tester := h.tester
	if _, found := tester.Find("Retry"); !found {
		t.Fatalf("interrupted recovery has no Retry UI: %q", tester.Texts())
	}
}

func TestRealAppInterruptedIndexRecoveryRetriesFromPanel(t *testing.T) {
	dir, session := newFileRecoveryConflict(t, conflictVersions{
		name: "conflict.txt", base: []byte("base\n"), current: []byte("current\n"), incoming: []byte("incoming\n"),
	})
	path := "conflict.txt"
	originalFile := readRecoveryFile(t, dir, path)
	originalIndex := runGitIn(t, dir, "ls-files", "--stage", "-z", "--", path)
	file := recoveryConflictFile(t, session, path)
	if err := runFileRecoveryMutation(context.Background(), session, path, func() error {
		return requireChangesSession(session).ResolveConflict(context.Background(), file, true)
	}); err != nil {
		t.Fatal(err)
	}
	record := onlyRecoveryRecord(t, session)
	// Model a crash after the real file phase and its durable transition, but
	// before update-index. No public production hook is added for this test.
	if err := os.WriteFile(filepath.Join(dir, path), originalFile, 0o644); err != nil {
		t.Fatal(err)
	}
	manifest := filepath.Join(dir, ".git", "lazygitgo", "file-recovery", "v2", "manifest", record.OperationID+".json")
	data, err := os.ReadFile(manifest)
	if err != nil {
		t.Fatal(err)
	}
	var interrupted repository.FileRecoveryRecord
	if err := json.Unmarshal(data, &interrupted); err != nil {
		t.Fatal(err)
	}
	interrupted.Status = repository.FileRecoveryRestoring
	interrupted.Progress = repository.FileRecoveryWorktreeRestored
	interrupted.Attempts = 1
	interrupted.Error = ""
	interrupted.Journal = append(interrupted.Journal, repository.FileRecoveryJournalEntry{
		Time: time.Now().UnixNano(), Attempt: 1, Event: "worktree-restored",
	})
	data, err = json.MarshalIndent(interrupted, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(manifest, append(data, '\n'), 0o600); err != nil {
		t.Fatal(err)
	}
	reopened, err := (repository.Opener{}).Open(context.Background(), dir)
	if err != nil {
		t.Fatal(err)
	}
	h := newFileRecoveryApp(t, dir, reopened)
	h.waitFor(t, "interrupted recovery discovery", func() bool {
		return len(h.app.snapshot.FileRecoveries) == 1 && h.app.snapshot.FileRecoveries[0].Status == repository.FileRecoveryInterrupted
	})
	h.refresh()
	if err := h.tester.Click("Conflict recovery"); err != nil {
		t.Fatalf("open interrupted recovery: %v; texts=%q", err, h.texts())
	}
	h.refresh()
	if !h.tester.HasText("Interrupted · index pending") {
		t.Fatalf("atomic index interruption is not explained: %q", h.texts())
	}
	h.waitFor(t, "the preview of the conflict", func() bool { return h.app.journal.preview != nil && !h.app.journal.loading })
	h.refresh()
	if err := h.tester.Click("Retry"); err != nil {
		t.Fatalf("Retry button: %v; texts=%q", err, h.texts())
	}
	h.refresh()
	if err := h.tester.Click("Retry restore"); err != nil {
		t.Fatalf("confirm Retry: %v; texts=%q", err, h.texts())
	}
	h.waitFor(t, "Retry completes the index phase", func() bool {
		return !h.app.actionBusy && h.app.actionError == "" && hasConflictedFiles(h.app.snapshot.Files)
	})
	if got := readRecoveryFile(t, dir, path); !bytes.Equal(got, originalFile) {
		t.Fatalf("Retry rewrote the already restored worktree: %q", got)
	}
	if got := runGitIn(t, dir, "ls-files", "--stage", "-z", "--", path); got != originalIndex {
		t.Fatalf("Retry did not restore the original index: %q", got)
	}
	stored := onlyRecoveryRecord(t, reopened)
	if stored.Status != repository.FileRecoveryRestored || len(stored.Journal) == 0 || stored.Journal[len(stored.Journal)-1].Event != "index-restored" {
		t.Fatalf("Retry journal = %#v", stored)
	}
}
