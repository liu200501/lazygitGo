package app

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"

	"github.com/FleetingEcho/lazygitGo/internal/app/i18n"
	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

// In a rebase Git's HEAD is the other branch, so the sides are named by whose
// they are; in a merge the usual words stay.
func TestConflictSidesAreNamedForARebase(t *testing.T) {
	a := newApp(fakeOpener{})
	a.snapshot.OperationState = &repository.OperationState{Type: repository.OperationTypeMerge}
	if got := a.conflictWord("Keep HEAD"); got != "Keep HEAD" {
		t.Fatalf("a merge says %q", got)
	}
	a.snapshot.OperationState.Type = repository.OperationTypeRebase
	if head, incoming := a.conflictWord("Keep HEAD"), a.conflictWord("Take Incoming"); head != "Keep target branch" || incoming != "Take your commit" {
		t.Fatalf("a rebase says %q and %q", head, incoming)
	}
	for _, text := range []string{
		conflictExplanation(repository.File{Status: "UU"}), conflictExplanation(repository.File{Status: "DU"}),
		conflictExplanation(repository.File{Status: "UD"}), conflictExplanation(repository.File{Status: "AU"}),
		conflictExplanation(repository.File{Status: "UA"}), conflictStageTooltip(1), conflictStageTooltip(2),
		guidedConflictStageExplanation(1).title, guidedConflictStageExplanation(2).full,
		conflictSidesNote("DU", true), conflictSidesNote("UD", false), conflictStatusLabel("DU"),
	} {
		if text == "" || a.conflictWord(text) == text {
			t.Errorf("%q still reads as in a merge", text)
		}
	}
}

func TestRebaseConflictWordsAreTranslated(t *testing.T) {
	for _, word := range rebaseConflictWords {
		for _, language := range []string{"zh-Hans", "zh-Hant", "ja", "ko", "es", "fr"} {
			if _, ok := i18n.Catalog(language)[word]; !ok {
				t.Errorf("%s has no translation of %q", language, word)
			}
		}
	}
}

func TestTakingADeletedSideSaysItDeletesTheFile(t *testing.T) {
	for _, c := range []struct {
		status           string
		current, deletes bool
	}{{"DU", true, true}, {"DU", false, false}, {"UD", true, false}, {"UD", false, true}, {"UU", true, false}} {
		h, _ := changesTestApp(t, sectionedFiles())
		h.app.resolveConflictFile(repository.File{Path: "gone.txt", Status: c.status, HasMergeConflicts: true}, c.current)
		if got := h.app.confirm.confirmLabel == "Delete the file" && strings.Contains(h.app.confirm.detail, "deletes the file"); got != c.deletes {
			t.Errorf("%s current=%v: label %q, detail %q", c.status, c.current, h.app.confirm.confirmLabel, h.app.confirm.detail)
		}
	}
}

// Enter must not stage conflict markers, and Cancel is the button that stands out.
func TestCautiousQuestionTakesEnterAsCancel(t *testing.T) {
	h, _ := changesTestApp(t, sectionedFiles())
	ran := false
	h.app.askConfirm(confirmRequest{title: "Conflict markers remain", confirmLabel: "Stage anyway", warning: true, cautious: true, run: func() { ran = true }})
	h.refresh()
	h.tester.Key(0, ui.KeyEnter)
	h.refresh()
	if ran || h.app.confirm != nil {
		t.Fatalf("Enter: ran=%v, still asking=%v", ran, h.app.confirm != nil)
	}
}

// With a third answer, Y would stand for one of them unsaid.
func TestYDoesNotOverwriteAFileChangedOnDisk(t *testing.T) {
	f := newDiffEditFixture(t)
	f.edit(t)
	f.replace("mine\n")
	if err := os.WriteFile(filepath.Join(f.root, "notes.txt"), []byte("theirs\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	f.app.saveDiffEdit()
	f.refresh()
	f.tester.Key(0, ui.KeyY)
	f.refresh()
	if f.app.confirm == nil || f.disk(t, "notes.txt") != "theirs\n" {
		t.Fatalf("Y answered the question; disk %q", f.disk(t, "notes.txt"))
	}
	if f.tester.HasText(trf("Press %s to confirm", "Y")) {
		t.Fatal("the dialog still offers Y")
	}
}

func TestWorkingTextKeepsNumbers(t *testing.T) {
	for message, want := range map[string]string{
		"Stashed 5 files":                      "Stashing 5 files",
		"Discarded changes to 12 files":        "Discarding changes to 12 files",
		"Saved a copy of 3 files in a stash":   "Stashing 3 files",
		"Stashed 2 files, keeping them staged": "Stashing 2 files",
		"Discarded changes to 7up.txt":         "Discarding changes to 7up.txt",
	} {
		if got := workingDescription(message); got != want {
			t.Errorf("%q runs as %q, want %q", message, got, want)
		}
	}
}

func TestWorkingTextNamesTheStep(t *testing.T) {
	a := newApp(fakeOpener{})
	a.actionBusy = true
	a.startAction("Committed fix")
	a.actionStep = repository.StepRecoveryPoint
	if got := a.workingText(); got != "Committing fix · Saving a recovery point…" {
		t.Fatalf("working text = %q", got)
	}
	a.actionStep = repository.StepGit
	if got := a.workingText(); got != "Committing fix…" {
		t.Fatalf("working text = %q", got)
	}
}

func chooseChange(t *testing.T, h *harness, match func(changeRow) bool) {
	t.Helper()
	for i, row := range h.app.changeRows {
		if match(row) {
			h.app.selectedFile = i
			h.app.resetFileDiff()
			h.refresh()
			return
		}
	}
	t.Fatal("no such row")
}

func folderFiles() []repository.File {
	files := []repository.File{{Path: "root.txt", Status: " M", Unstaged: true, Tracked: true}}
	for _, name := range []string{"src/a.txt", "src/b.txt", "src/sub/c.txt", "srcs/d.txt"} {
		files = append(files, repository.File{Path: name, Status: " M", Unstaged: true, Tracked: true})
	}
	return files
}

// A chosen folder is what the keys act on, not the file still shown beside it.
func TestKeysActOnTheChosenFolder(t *testing.T) {
	h, calls := changesTestApp(t, folderFiles())
	h.app.fileTreeMode = true
	h.app.changeRows = h.app.changeRowsFrom(h.app.snapshot.Files)
	chooseChange(t, h, func(r changeRow) bool { return r.isFile() && r.file.Path == "root.txt" })
	chooseChange(t, h, func(r changeRow) bool { return r.directory == "src" })
	h.app.discardChosen()
	if h.app.confirm == nil || !strings.Contains(h.app.confirm.message, "3") {
		t.Fatalf("d asks %+v, want the folder's 3 files", h.app.confirm)
	}
	h.app.cancelConfirm()
	h.app.toggleStageSelected()
	h.waitFor(t, "staging", func() bool { return !h.app.actionBusy })
	var staged []string
	for _, call := range calls.calls {
		if !strings.HasPrefix(call, "diff:") && strings.Contains(call, ".txt") {
			staged = append(staged, call)
		}
	}
	got := strings.Join(staged, "\n")
	if !strings.Contains(got, "src/sub/c.txt") || strings.Contains(got, "root.txt") || strings.Contains(got, "srcs/d.txt") {
		t.Fatalf("Space acted on %q, want the folder's files", staged)
	}
}

// Space after Space works through the list instead of following the file.
func TestStagingWithTheKeyboardMovesToTheNextFile(t *testing.T) {
	dir, session := newStagingRepo(t)
	h := newFileRecoveryApp(t, dir, session)
	h.app.confirm = nil
	chooseChange(t, h, func(r changeRow) bool { return r.isFile() && r.file.Path == "a.txt" })
	h.app.toggleStageSelected()
	h.waitFor(t, "a.txt staged", func() bool { return !h.app.actionBusy })
	if change, ok := h.app.selectedChange(); !ok || change.file.Path != "new.txt" || change.staged {
		t.Fatalf("chosen after staging: %+v", change)
	}
	h.app.toggleStageSelected()
	h.waitFor(t, "new.txt staged", func() bool { return !h.app.actionBusy })
	if got := runGitIn(t, dir, "status", "--porcelain=v1"); got != "M  a.txt\nA  new.txt\n" {
		t.Fatalf("status = %q", got)
	}
}

func TestDiscardKeyActsOnThePickedLines(t *testing.T) {
	h, _ := twoHunkChangesApp(t, unstagedTrackedFile())
	clickDiffLine(t, h, editor.DiffLineRange{Side: editor.DiffNew, Start: 1, End: 1})
	for _, press := range []func(){h.app.discardChosen, func() {
		for _, command := range diffKeyboardCommands() {
			if command.keys == "d" {
				command.run(h.app, h.app.diffState)
			}
		}
	}} {
		press()
		if h.app.confirm == nil || h.app.confirm.title != tr("Discard Lines") {
			t.Fatalf("d asks %+v, want the picked line", h.app.confirm)
		}
		h.app.cancelConfirm()
	}
}

// What is not recorded cannot be undone. Ctrl+Z says so when it offers an older
// action in its place.
func TestUndoSaysWhenTheLatestChangeIsNotRecorded(t *testing.T) {
	dir, session := newStagingRepo(t)
	h := newFileRecoveryApp(t, dir, session)
	h.app.confirm = nil
	chooseChange(t, h, func(r changeRow) bool { return r.isFile() && r.file.Path == "a.txt" })
	h.app.toggleStageSelected()
	h.waitFor(t, "the recorded staging", func() bool { return !h.app.actionBusy })
	repository.SetSafetyLevel(repository.SafetyOff)
	// Records are dated to the second.
	time.Sleep(1100 * time.Millisecond)
	chooseChange(t, h, func(r changeRow) bool { return r.isFile() && r.file.Path == "new.txt" })
	h.app.toggleStageSelected()
	h.waitFor(t, "staging", func() bool { return !h.app.actionBusy })
	h.app.confirmUndo()
	h.waitFor(t, "the question", func() bool { return h.app.confirm != nil })
	if h.app.confirm.notice == nil || !strings.Contains(h.app.confirm.notice().title, "new.txt") {
		t.Fatalf("an older action is offered without a word: %+v", h.app.confirm)
	}
}

func TestDiscardNoticeOffersUndo(t *testing.T) {
	dir, session := newStagingRepo(t)
	essentialLevel(t)
	h := newFileRecoveryApp(t, dir, session)
	h.app.confirm = nil
	chooseChange(t, h, func(r changeRow) bool { return r.isFile() && r.file.Path == "a.txt" })
	h.app.confirmDiscardSelected()
	h.app.acceptConfirm()
	h.waitFor(t, "the discard", func() bool { return !h.app.actionBusy })
	h.refresh()
	if !h.tester.HasText(tr("Undo") + " (Ctrl+Z)") {
		t.Fatalf("no Undo on the notice: %q", h.texts())
	}
	h.app.confirmUndo()
	h.waitFor(t, "the question", func() bool { return h.app.confirm != nil })
	if h.app.confirm.notice != nil {
		t.Fatal("a recorded discard is reported as lost")
	}
	h.app.acceptConfirm()
	h.waitFor(t, "the undo", func() bool { return !h.app.actionBusy })
	if got, _ := os.ReadFile(filepath.Join(dir, "a.txt")); string(got) != "changed\n" {
		t.Fatalf("a.txt = %q", got)
	}
}

// A stash asks about typed text as staging does, on top of its own form.
func TestStashingAsksToSaveUnsavedText(t *testing.T) {
	f := newDiffEditFixture(t)
	f.edit(t)
	f.replace("typed\n")
	f.app.openStashForm()
	f.refresh()
	f.app.beginStashChanges()
	f.refresh()
	if f.app.confirm == nil || f.app.confirm.confirmLabel != tr("Save and stash") || !strings.Contains(f.app.confirm.detail, "notes.txt") {
		t.Fatalf("asked %+v", f.app.confirm)
	}
	if !f.app.showStashForm || !f.tester.HasText("Optional — a timestamped message is used") && !f.tester.HasText(tr("Leave the message empty for a timestamped name.")) {
		t.Fatal("the form closed under the question")
	}
	f.app.acceptConfirm()
	f.waitFor(t, "the stash", func() bool { return !f.app.actionBusy })
	if f.disk(t, "notes.txt") != "typed\n" {
		t.Fatalf("notes.txt = %q", f.disk(t, "notes.txt"))
	}
}

// A file with CRLF line endings gets a viewer of its own for editing, which
// must have the buttons on its changes like any other.
func TestEditingAFileWithCRLFOffersItsChanges(t *testing.T) {
	f := newDiffEditFixture(t)
	if err := os.WriteFile(filepath.Join(f.root, "notes.txt"), []byte("one\r\nTWO\r\nthree\r\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	f.app.startDiffEdit()
	f.waitFor(t, "the editor", func() bool { f.refresh(); return f.app.diffEdit.diff != nil })
	f.refresh()
	if viewer := f.app.diffEdit.diff; viewer == f.app.diffState || !viewer.HunkActions || viewer.RenderHunkActions == nil {
		t.Fatalf("own viewer=%v, buttons=%v", viewer != f.app.diffState, viewer.HunkActions)
	}
}

func TestAmendNamesTheCommitAtOnce(t *testing.T) {
	h, _ := changesTestApp(t, sectionedFiles())
	h.app.snapshot.HeadHash = "c1c1c1c1"
	h.app.commitSummary = "Better words"
	h.app.commitStaged(false, true)
	if h.app.confirm == nil || !strings.Contains(h.app.confirm.message, "c1c1c1c") || !strings.Contains(h.app.confirm.message, "Initial commit") ||
		!strings.Contains(h.app.confirm.detail, "Better words") {
		t.Fatalf("asked %+v", h.app.confirm)
	}
}

func TestLongLinesGetSmallHunkButtons(t *testing.T) {
	h, _ := twoHunkChangesApp(t, unstagedTrackedFile())
	h.app.reviewWidth = 600
	state := h.app.diffState
	state.New = editor.NewBuffer("short\n" + strings.Repeat("x", 200) + "\n")
	if h.app.hunkBarOverCode(editor.DiffHunk{NewStart: 0, NewEnd: 1}) {
		t.Error("a short line needs no small buttons")
	}
	if !h.app.hunkBarOverCode(editor.DiffHunk{NewStart: 1, NewEnd: 2}) {
		t.Error("the words cover the end of a long line")
	}
}

// A stash is brought back from the Stash page. Ctrl+Z must not offer the
// staging before it as if that were the latest change.
func TestUndoAfterAStashPointsToTheStash(t *testing.T) {
	dir, session := newStagingRepo(t)
	h := newFileRecoveryApp(t, dir, session)
	repository.SetSafetyLevel(repository.SafetyEssential)
	h.app.confirm = nil
	chooseChange(t, h, func(r changeRow) bool { return r.isFile() && r.file.Path == "a.txt" })
	h.app.toggleStageSelected()
	h.waitFor(t, "the staging", func() bool { return !h.app.actionBusy })
	time.Sleep(1100 * time.Millisecond) // records are dated to the second
	h.app.stashStagedChanges()
	h.waitFor(t, "the stash", func() bool { return !h.app.actionBusy })
	if hint, ok := h.app.undoHint(); ok {
		t.Fatalf("the empty page offers %q", hint)
	}
	h.app.offerUndo()
	if h.app.confirm != nil && (h.app.confirm.notice == nil || !strings.Contains(h.app.confirm.notice().title, "stash")) {
		t.Fatalf("an older action is offered without a word: %+v", h.app.confirm)
	}
}

// Only one face of each button is drawn: the words or the icon.
func TestHunkButtonsDrawOneFace(t *testing.T) {
	for name, c := range map[string]struct {
		line  string
		small bool
	}{"short": {"x", false}, "long": {strings.Repeat("x", 300), true}} {
		t.Run(name, func(t *testing.T) {
			patch := "diff --git a/app.go b/app.go\n--- a/app.go\n+++ b/app.go\n@@ -1,2 +1,2 @@\n one\n-two\n+" + c.line + "\n"
			h, _ := changesHunkApp(t, unstagedTrackedFile(), patch)
			h.waitFor(t, "the diff", func() bool { return h.app.diffState != nil })
			h.app.hunkMode = true
			h.app.changed()
			h.refresh()
			h.refresh()
			keep, _ := hunkButtonLabels(h.app.settings.HunkButtonWording)
			if h.app.reviewWidth == 0 {
				t.Fatal("the viewer's width is not known")
			}
			if worded := slices.Contains(h.texts(), tr(keep)); worded == c.small {
				t.Fatalf("worded buttons = %v: %q", worded, h.texts())
			}
		})
	}
}

// A discard too goes on to the next file, not to the top of the list.
func TestDiscardingWithTheKeyboardMovesToTheNextFile(t *testing.T) {
	dir, session := newStagingRepo(t)
	essentialLevel(t)
	for _, name := range []string{"m.txt", "z.txt"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("x\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	runGitIn(t, dir, "add", "a.txt")
	h := newFileRecoveryApp(t, dir, session)
	h.app.confirm = nil
	chooseChange(t, h, func(r changeRow) bool { return r.isFile() && r.file.Path == "m.txt" })
	h.app.discardChosen()
	h.app.acceptConfirm()
	h.waitFor(t, "the discard", func() bool { return !h.app.actionBusy })
	if change, ok := h.app.selectedChange(); !ok || change.file.Path != "new.txt" || change.staged {
		t.Fatalf("chosen after discarding: %+v", change)
	}
}
