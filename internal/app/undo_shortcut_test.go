package app

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

func undoApp(t *testing.T) *app {
	t.Helper()
	_, session := newAddAddConflict(t)
	a := newApp(fileRecoveryOpener{session: session})
	a.session = session
	a.snapshot.HeadHash = "head-now"
	return a
}

func indexRecord(id, summary, head string) repository.OperationRecord {
	return repository.OperationRecord{
		Version: 1, ID: id, Kind: repository.OperationStage, Summary: summary,
		Status: repository.OperationSucceeded, UndoKind: repository.UndoRestoreIndex,
		HeadAfter: head, IndexBefore: "a", IndexAfter: "b",
	}
}

func lastToastTitle(a *app) string {
	if len(a.pendingToasts) == 0 {
		return ""
	}
	return a.pendingToasts[len(a.pendingToasts)-1].title
}

func TestCtrlZNamesTheExactChangeItWillUndo(t *testing.T) {
	a := undoApp(t)
	a.snapshot.Operations = []repository.OperationRecord{
		indexRecord("00000000000000000000000000000002", "Stage new.txt", "head-now"),
		indexRecord("00000000000000000000000000000001", "Stage old.txt", "head-now"),
	}
	a.offerUndo()
	if a.confirm == nil {
		t.Fatal("Ctrl+Z asked nothing")
	}
	if !strings.Contains(a.confirm.message, "Stage new.txt") || strings.Contains(a.confirm.message, "old.txt") {
		t.Fatalf("Ctrl+Z must name the newest change: %q", a.confirm.message)
	}
	if !strings.Contains(a.confirm.detail, "files are not changed") {
		t.Fatalf("a staging undo must say it leaves files alone: %q", a.confirm.detail)
	}
}

func TestCtrlZSkipsRecordsThatAnotherHeadMadeStale(t *testing.T) {
	a := undoApp(t)
	a.snapshot.Operations = []repository.OperationRecord{
		indexRecord("00000000000000000000000000000002", "Stage after-pull.txt", "head-now"),
		indexRecord("00000000000000000000000000000001", "Stage before-pull.txt", "an-older-head"),
	}
	record, ok := a.latestUndoableRecord()
	if !ok || record.Summary != "Stage after-pull.txt" {
		t.Fatalf("latest = %#v, %v", record, ok)
	}
	a.snapshot.Operations = a.snapshot.Operations[1:]
	if record, ok := a.latestUndoableRecord(); ok {
		t.Fatalf("a record from before the HEAD moved is offered: %#v", record)
	}
}

func TestCtrlZSkipsUndoneAndUnrecoverableRecords(t *testing.T) {
	a := undoApp(t)
	undone := indexRecord("00000000000000000000000000000003", "Stage undone.txt", "head-now")
	undone.UndoneAt = 5
	failed := indexRecord("00000000000000000000000000000002", "Stage failed.txt", "head-now")
	failed.Status = repository.OperationFailed
	good := indexRecord("00000000000000000000000000000001", "Stage good.txt", "head-now")
	a.snapshot.Operations = []repository.OperationRecord{undone, failed, good}
	if record, ok := a.latestUndoableRecord(); !ok || record.Summary != "Stage good.txt" {
		t.Fatalf("latest = %#v, %v", record, ok)
	}
}

func TestCtrlZWithNothingToUndoSaysSoInsteadOfAskingAVagueQuestion(t *testing.T) {
	a := undoApp(t)
	enabled := repository.SafetyJournalEnabled()
	repository.SetSafetyJournalEnabled(true)
	defer repository.SetSafetyJournalEnabled(enabled)
	a.offerUndo()
	if a.confirm != nil {
		t.Fatalf("Ctrl+Z opened a confirmation with nothing to undo: %#v", a.confirm)
	}
	if got := lastToastTitle(a); got != tr("Nothing to undo") {
		t.Fatalf("toast = %q, want Nothing to undo", got)
	}
}

func TestCtrlZExplainsWhyWhenTheSafetyJournalIsEssential(t *testing.T) {
	a := undoApp(t)
	enabled := repository.SafetyJournalEnabled()
	repository.SetSafetyJournalEnabled(false)
	defer repository.SetSafetyJournalEnabled(enabled)
	a.offerUndo()
	if len(a.pendingToasts) == 0 || !strings.Contains(a.pendingToasts[len(a.pendingToasts)-1].description, tr("No recent change can be undone safely. Commit, stash, checkout, merge and similar actions are recorded only with the full safety journal.")) {
		t.Fatalf("toast = %#v", a.pendingToasts)
	}
}

func newStagingRepo(t *testing.T) (string, repository.Session) {
	t.Helper()
	previous := repository.SafetyJournalEnabled()
	repository.SetSafetyJournalEnabled(true)
	t.Cleanup(func() { repository.SetSafetyJournalEnabled(previous) })
	dir := t.TempDir()
	runGitIn(t, dir, "init", "--initial-branch=main")
	runGitIn(t, dir, "config", "user.name", "Desktop Test")
	runGitIn(t, dir, "config", "user.email", "desktop@example.com")
	if err := os.WriteFile(filepath.Join(dir, "a.txt"), []byte("base\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	runGitIn(t, dir, "add", "a.txt")
	runGitIn(t, dir, "commit", "-m", "base")
	if err := os.WriteFile(filepath.Join(dir, "a.txt"), []byte("changed\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "new.txt"), []byte("brand new\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	session, err := (repository.Opener{}).Open(context.Background(), dir)
	if err != nil {
		t.Fatal(err)
	}
	return dir, session
}

func TestCtrlZPrefersTheNewerOfAJournalEntryAndAConflictResolution(t *testing.T) {
	a := undoApp(t)
	a.snapshot.OperationState = &repository.OperationState{Type: repository.OperationTypeMerge, Fingerprint: "m"}
	recovery := repository.FileRecoveryRecord{
		OperationID: "00000000000000000000000000000009", Path: "conflict.txt", CreatedAt: 200,
		Status: repository.FileRecoveryReady, Progress: repository.FileRecoveryPending,
		Initial: repository.FileRecoveryState{Index: repository.FileRecoveryIndex{Stage1: repository.FileRecoveryIndexEntry{Present: true}}},
	}
	a.snapshot.FileRecoveries = []repository.FileRecoveryRecord{recovery}
	older := indexRecord("00000000000000000000000000000001", "Stage old.txt", "head-now")
	older.CreatedAt = 100
	a.snapshot.Operations = []repository.OperationRecord{older}

	a.offerUndo()
	if a.confirm == nil || a.confirm.message != "conflict.txt" || !strings.Contains(a.confirm.title, "Conflict") {
		t.Fatalf("a newer conflict resolution should be undone first: %#v", a.confirm)
	}

	a.confirm = nil
	newer := indexRecord("00000000000000000000000000000002", "Stage newer.txt", "head-now")
	newer.CreatedAt = 300
	a.snapshot.Operations = []repository.OperationRecord{newer, older}
	a.offerUndo()
	if a.confirm == nil || !strings.Contains(a.confirm.message, "Stage newer.txt") {
		t.Fatalf("a newer stage should be undone first: %#v", a.confirm)
	}

	a.confirm = nil
	a.snapshot.Operations = nil
	a.snapshot.OperationState = nil
	a.offerUndo()
	if a.confirm != nil && a.confirm.message == "conflict.txt" {
		t.Fatal("a conflict resolution is offered after its operation ended")
	}
}

func TestCtrlZNamesEverySmallKindOfChange(t *testing.T) {
	for _, test := range []struct {
		kind, undo, summary, detail string
	}{
		{repository.OperationStage, repository.UndoRestoreIndex, "Stage selected changes", "files are not changed"},
		{repository.OperationUnstage, repository.UndoRestoreIndex, "Unstage selected changes", "files are not changed"},
		{repository.OperationIgnore, repository.UndoRestoreFile, "Ignore new.txt", "Only this one change"},
		{repository.OperationExclude, repository.UndoRestoreFile, "Exclude new.txt", "Only this one change"},
		{repository.OperationDiscard, repository.UndoRestorePaths, "Discard a.txt", "Only this one change"},
		{repository.OperationTagCreate, repository.UndoRestoreRef, "Create tag v1", "Only this one change"},
		{repository.OperationTagDelete, repository.UndoRestoreRef, "Delete tag v1", "Only this one change"},
	} {
		t.Run(test.kind, func(t *testing.T) {
			a := undoApp(t)
			record := indexRecord("00000000000000000000000000000001", test.summary, "head-now")
			record.Kind, record.UndoKind = test.kind, test.undo
			a.snapshot.Operations = []repository.OperationRecord{record}
			a.offerUndo()
			if a.confirm == nil || a.confirm.message != trf("Undo %s?", test.summary) {
				t.Fatalf("dialog = %#v, want it to name %q", a.confirm, test.summary)
			}
			if !strings.Contains(a.confirm.detail, test.detail) {
				t.Fatalf("detail %q does not explain the scope (%q)", a.confirm.detail, test.detail)
			}
		})
	}
}

// Staging and the other Changes-page actions are recorded whatever the switch
// says, so their notice offers Undo with the journal off too.
func TestUndoNoticeIsOfferedForChangesActionsWhileTheSafetyJournalIsOff(t *testing.T) {
	a := undoApp(t)
	enabled := repository.SafetyJournalEnabled()
	repository.SetSafetyJournalEnabled(false)
	defer repository.SetSafetyJournalEnabled(enabled)
	a.notifyUndoable("Staged x")
	if len(a.pendingToasts) != 1 || a.pendingToasts[0].onAction == nil {
		t.Fatalf("no Undo notice for a recorded Changes-page action: %#v", a.pendingToasts)
	}
}
