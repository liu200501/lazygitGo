package app

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

// editableSession shows real files of a temporary folder as changed, with the
// index holding what index says.
type editableSession struct {
	fakeSession
	index map[string]string
}

func (e editableSession) IndexText(_ context.Context, path string) (string, error) {
	return e.index[path], nil
}

func (e editableSession) Diff(_ context.Context, file repository.File, _ repository.DiffOptions) (repository.Diff, error) {
	patch := "diff --git a/" + file.Path + " b/" + file.Path + "\n--- a/" + file.Path + "\n+++ b/" + file.Path +
		"\n@@ -1,3 +1,3 @@\n one\n-two\n+TWO\n three\n"
	return repository.Diff{Kind: "Unstaged", Patch: patch, Whole: patch}, nil
}

const (
	editedBefore = "one\ntwo\nthree\n"
	editedAfter  = "one\nTWO\nthree\n"
)

type diffEditFixture struct {
	*harness
	calls *callRecorder
	root  string
}

func newDiffEditFixture(t *testing.T, files ...repository.File) diffEditFixture {
	t.Helper()
	if len(files) == 0 {
		files = []repository.File{
			{Path: "notes.txt", Status: " M", Tracked: true, Unstaged: true},
			{Path: "other.txt", Status: " M", Tracked: true, Unstaged: true},
		}
	}
	root := t.TempDir()
	index := map[string]string{}
	for _, file := range files {
		if !file.Deleted {
			if err := os.WriteFile(filepath.Join(root, file.Path), []byte(editedAfter), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		index[file.Path] = editedBefore
	}
	h, calls := changesTestApp(t, files)
	session := h.app.session.(fakeSession)
	session.snapshot.Root = root
	h.app.snapshot.Root = root
	h.app.session = editableSession{session, index}
	h.app.resetFileDiff()
	h.refresh()
	h.app.beginDiff()
	h.waitFor(t, "the diff", func() bool { return h.app.diffState != nil })
	h.refresh()
	return diffEditFixture{h, calls, root}
}

// edit opens the chosen file for editing through the pencil button.
func (f diffEditFixture) edit(t *testing.T) {
	t.Helper()
	if err := f.tester.Click("Edit in diff"); err != nil {
		t.Fatalf("no button to edit in the diff: %v: %q", err, f.texts())
	}
	f.waitFor(t, "the editable diff", func() bool { f.tester.Frame(); return f.app.diffEdit.diff != nil })
	f.refresh()
}

// replace types over the whole of the open file.
func (f diffEditFixture) replace(text string) {
	buffer := f.app.diffEdit.diff.New
	buffer.Edit(markdownBufferEdit(buffer.String(), text))
	f.refresh()
}

func (f diffEditFixture) disk(t *testing.T, name string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(f.root, name))
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func (f diffEditFixture) staged() []string {
	var staged []string
	for _, call := range f.calls.all() {
		if strings.HasPrefix(call, "stage") || strings.HasPrefix(call, "discard") || strings.HasPrefix(call, "unstage") {
			staged = append(staged, call)
		}
	}
	return staged
}

// Typing changes nothing on disk until saved, and the tab shows a dot meanwhile.
func TestDiffEditSavesOnlyWhenAsked(t *testing.T) {
	f := newDiffEditFixture(t)
	f.edit(t)
	if f.app.unsavedFile("notes.txt") || slices.Contains(f.texts(), "Unsaved changes") {
		t.Fatal("opening the editor already marked the file unsaved")
	}
	f.replace("one\nTWO!\nthree\n")
	if !f.app.unsavedFile("notes.txt") || !slices.Contains(f.texts(), "Unsaved changes") {
		t.Fatalf("no dot for unsaved text: %q", f.texts())
	}
	if got := f.disk(t, "notes.txt"); got != editedAfter {
		t.Fatalf("typing wrote the file: %q", got)
	}
	if !slices.Contains(f.app.dirtyCodePaths(), "notes.txt") {
		t.Fatal("quitting would not ask about the unsaved text")
	}
	f.tester.Key(ui.Cmd, ui.KeyS)
	f.refresh()
	if got := f.disk(t, "notes.txt"); got != "one\nTWO!\nthree\n" {
		t.Fatalf("Cmd+S wrote %q", got)
	}
	if f.app.unsavedFile("notes.txt") || slices.Contains(f.texts(), "Unsaved changes") {
		t.Fatal("the dot stayed after saving")
	}
	if _, editing := f.app.diffEditing(); !editing {
		t.Fatal("saving left the editor, and repainted the diff")
	}
}

// Letters typed into the diff are text, not the Changes page's shortcuts for
// staging, discarding or committing.
func TestDiffEditKeysAreText(t *testing.T) {
	f := newDiffEditFixture(t)
	f.edit(t)
	f.app.diffEdit.diff.Focus()
	f.refresh()
	f.tester.Type("adsc")
	f.tester.Key(0, ui.KeySpace)
	f.refresh()
	if !f.app.unsavedFile("notes.txt") {
		t.Fatal("typing did not reach the file")
	}
	if calls := f.staged(); len(calls) > 0 || f.app.confirm != nil {
		t.Fatalf("typing ran Git actions: %q, confirm %v", calls, f.app.confirm)
	}
}

// Done keeps what was typed: it saves and leaves the editor, with no question.
func TestDiffEditDoneSavesWithoutAsking(t *testing.T) {
	f := newDiffEditFixture(t)
	f.edit(t)
	f.replace("kept\n")
	f.app.finishDiffEdit("notes.txt")
	f.refresh()
	if f.app.confirm != nil {
		t.Fatal("Done asked about unsaved text")
	}
	if _, editing := f.app.diffEditing(); editing || f.disk(t, "notes.txt") != "kept\n" {
		t.Fatalf("Done wrote %q, still editing %v", f.disk(t, "notes.txt"), editing)
	}
}

// Looking at another file keeps the typed text, and its tab, for later; closing
// the tab asks first.
func TestDiffEditSurvivesSwitchingFiles(t *testing.T) {
	f := newDiffEditFixture(t)
	f.edit(t)
	f.replace("mine\n")
	src, ok := f.app.diffFileSource()
	if !ok {
		t.Fatal("no file list")
	}
	src.choose(src.indexOf("other.txt", false))
	f.refresh()
	if path, editing := f.app.diffEditing(); editing {
		t.Fatalf("the other file opened as edited: %q", path)
	}
	if f.app.diffTabs.index("notes.txt") < 0 || !slices.Contains(f.texts(), "Unsaved changes") {
		t.Fatalf("the unsaved file lost its tab or its dot: %+v", f.app.diffTabs.tabs)
	}
	src, _ = f.app.diffFileSource()
	f.app.closeDiffTab(src, "one", "notes.txt", false)
	f.refresh()
	if f.app.confirm == nil || f.app.diffTabs.index("notes.txt") < 0 {
		t.Fatal("closing the tab did not ask first")
	}
	f.app.cancelConfirm()
	src.choose(src.indexOf("notes.txt", false))
	f.waitFor(t, "the editor again", func() bool { f.tester.Frame(); return f.app.diffEditViewer("notes.txt") != nil })
	if got := f.app.diffEdit.diff.New.String(); got != "mine\n" {
		t.Fatalf("came back to %q", got)
	}
}

// Undoing a change, adding another and emptying the file all stay editable.
func TestDiffEditFollowsTheChanges(t *testing.T) {
	f := newDiffEditFixture(t)
	f.edit(t)
	diff := f.app.diffEdit.diff
	count := func() int {
		diff.Refresh()
		f.refresh()
		return len(diff.Hunks())
	}
	if got := count(); got != 1 {
		t.Fatalf("%d changes to start with", got)
	}
	for _, c := range []struct {
		name, text string
		changes    int
	}{
		{"the change typed away", editedBefore, 0},
		{"a second change added", "ONE\ntwo\nthree\nfour\n", 2},
		{"everything deleted", "", 1},
		{"no final newline", "one\ntwo\nthree", 1},
	} {
		f.replace(c.text)
		if got := count(); got != c.changes {
			t.Errorf("%s: %d changes, want %d", c.name, got, c.changes)
		}
		f.app.saveDiffEdit()
		if got := f.disk(t, "notes.txt"); got != c.text {
			t.Errorf("%s: saved %q, want %q", c.name, got, c.text)
		}
		if _, editing := f.app.diffEditing(); !editing {
			t.Errorf("%s: saving left the editor", c.name)
		}
	}
}

// Saving after another program rewrote the file asks instead of overwriting it.
func TestDiffEditDoesNotOverwriteAChangeOnDisk(t *testing.T) {
	f := newDiffEditFixture(t)
	f.edit(t)
	f.replace("mine\n")
	if err := os.WriteFile(filepath.Join(f.root, "notes.txt"), []byte("the agent's\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	f.app.saveDiffEdit()
	f.refresh()
	if f.app.confirm == nil || f.disk(t, "notes.txt") != "the agent's\n" {
		t.Fatalf("overwrote the file: %q", f.disk(t, "notes.txt"))
	}
	if !f.app.unsavedFile("notes.txt") {
		t.Fatal("the typed text was dropped")
	}
}

// Git stages what is on disk, so staging unsaved text asks first.
func TestDiffEditStagingAsksToSave(t *testing.T) {
	f := newDiffEditFixture(t)
	f.edit(t)
	f.replace("mine\n")
	file := f.app.snapshot.Files[0]
	for name, stage := range map[string]func(){
		"one file": func() { f.app.beginStageFile(file, true) },
		"all":      f.app.stageAllShown,
		"selected": func() { f.app.beginBatchStage([]repository.File{file}, true) },
	} {
		stage()
		if f.app.confirm == nil || len(f.staged()) > 0 {
			t.Fatalf("staging %s did not ask first: %q", name, f.staged())
		}
		f.app.cancelConfirm()
	}
	f.app.beginStageFile(file, true)
	f.app.acceptConfirm()
	f.waitFor(t, "the stage", func() bool { return slices.Contains(f.calls.all(), "stage:notes.txt") })
	if got := f.disk(t, "notes.txt"); got != "mine\n" {
		t.Fatalf("staged without saving: %q", got)
	}
}

// Discarding a file warns that unsaved text goes too.
func TestDiffEditDiscardWarnsAboutUnsavedText(t *testing.T) {
	f := newDiffEditFixture(t)
	f.edit(t)
	f.replace("mine\n")
	f.app.confirmDiscardFile(f.app.snapshot.Files[0])
	if f.app.confirm == nil || !strings.Contains(f.app.confirm.detail, "unsaved edits") {
		t.Fatalf("no warning: %+v", f.app.confirm)
	}
}

// Only working-tree text is edited: not the staged side, a deleted file or a
// conflict.
func TestDiffEditIsOfferedOnlyForWorkingTreeText(t *testing.T) {
	for name, file := range map[string]repository.File{
		"staged":   {Path: "a.txt", Status: "M ", Tracked: true, Staged: true},
		"deleted":  {Path: "a.txt", Status: " D", Tracked: true, Unstaged: true, Deleted: true},
		"conflict": {Path: "a.txt", Status: "UU", Tracked: true, Unstaged: true, HasMergeConflicts: true},
	} {
		t.Run(name, func(t *testing.T) {
			h, _ := changesTestApp(t, []repository.File{file})
			h.app.session = editableSession{h.app.session.(fakeSession), nil}
			h.refresh()
			if h.hasNamed("Edit in diff") {
				t.Fatalf("offered to edit a %s file", name)
			}
		})
	}
}

// Other pages show the same files but never edit them.
func TestDiffEditStaysOnTheChangesPage(t *testing.T) {
	f := newDiffEditFixture(t)
	f.edit(t)
	f.replace("mine\n")
	f.app.workspaceTab = sectionHistory
	f.refresh()
	if _, editing := f.app.diffEditing(); editing || f.hasNamed("Edit in diff") {
		t.Fatal("History offers editing")
	}
}

// clickNewText clicks into the new side of the read-only diff, as a user about
// to type does.
func (f diffEditFixture) clickNewText(t *testing.T) {
	t.Helper()
	f.waitFor(t, "the diff's new side", func() bool { f.tester.Frame(); _, ok := f.tester.Find("New text"); return ok })
	side, _ := f.tester.Find("New text")
	f.tester.ClickAt(ui.Point{X: side.X + 150, Y: side.Y + 52})
	for range 8 {
		f.refresh()
		f.tester.Frame()
	}
	_, editing := f.app.diffEditing()
	if !editing || f.app.diffEdit.diff == nil || !f.app.diffEditorFocused() {
		cursor, active := -1, -1
		if f.app.diffState != nil {
			cursor, active = f.app.diffState.Cursor(), int(f.app.diffState.ActiveSide())
		}
		t.Fatalf("the click did not open the editor: editing %v, viewer %v, focused %v; cursor %d side %d at %+v",
			editing, f.app.diffEdit.diff != nil, f.app.diffEditorFocused(), cursor, active, side)
	}
}

// Clicking the new side and typing is all it takes: no button first.
func TestDiffEditStartsWithAClickAndTyping(t *testing.T) {
	for _, split := range []bool{false, true} {
		f := newDiffEditFixture(t)
		if f.app.diffSplit != split {
			f.app.toggleDiffLayout()
			f.refresh()
		}
		f.clickNewText(t)
		if f.app.unsavedFile("notes.txt") {
			t.Fatal("a click alone changed the file")
		}
		f.tester.Type("XY")
		f.refresh()
		if got := f.app.diffEdit.diff.New.String(); !strings.Contains(got, "XY") || !f.app.unsavedFile("notes.txt") {
			t.Fatalf("split %v: typing after the click did nothing: %q", split, got)
		}
		if got := f.disk(t, "notes.txt"); got != editedAfter {
			t.Fatalf("typing wrote the file: %q", got)
		}
		f.tester.Key(ui.Cmd, ui.KeyS)
		f.refresh()
		if got := f.disk(t, "notes.txt"); !strings.Contains(got, "XY") {
			t.Fatalf("split %v: Cmd+S wrote %q", split, got)
		}
	}
}

// With the focus in the editor every key is the editor's: none switches page or
// file, opens a dialog or runs Git.
func TestDiffEditFocusKeepsEveryKey(t *testing.T) {
	f := newDiffEditFixture(t)
	f.clickNewText(t)
	selected, _ := f.app.selectedChange()
	check := func(key string) {
		t.Helper()
		f.refresh()
		now, _ := f.app.selectedChange()
		_, editing := f.app.diffEditing()
		if !editing || !f.app.diffEditorFocused() || f.app.workspaceTab != sectionChanges || now.file.Path != selected.file.Path ||
			f.app.confirm != nil || f.app.keybindingsOpen || f.app.settingsUI.open || f.app.commandPromptOpen ||
			f.app.showCommitForm || f.app.diffFullscreen || f.app.terminalVisible() || len(f.staged()) > 0 {
			t.Fatalf("%s left the editor: editing %v focused %v tab %v file %q confirm %v git %q",
				key, editing, f.app.diffEditorFocused(), f.app.workspaceTab, now.file.Path, f.app.confirm != nil, f.staged())
		}
	}
	for _, text := range strings.Split("abcdefghijklmnopqrstuvwxyzACDPRSUZ0123456789?/[]{}<>,.;:+-=!@#$%^&*", "") {
		f.tester.Type(text)
		check("typing " + text)
	}
	for name, key := range map[string]ui.Key{
		"Space": ui.KeySpace, "Enter": ui.KeyEnter, "Up": ui.KeyUp, "Down": ui.KeyDown, "Left": ui.KeyLeft, "Right": ui.KeyRight,
		"Backspace": ui.KeyBackspace, "Home": ui.KeyHome, "End": ui.KeyEnd,
		"A": ui.KeyA, "C": ui.KeyC, "D": ui.KeyD, "J": ui.KeyJ, "K": ui.KeyK, "Q": ui.KeyQ, "1": ui.Key1,
	} {
		f.tester.Key(0, key)
		check(name)
	}
	// Left at the start of a line would otherwise move to the file list.
	for range 5 {
		f.tester.Key(0, ui.KeyHome)
		f.tester.Key(0, ui.KeyLeft)
	}
	check("Left at the start of a line")
}

// A drag selects text to copy; it does not start editing.
func TestDiffDragDoesNotStartEditing(t *testing.T) {
	f := newDiffEditFixture(t)
	f.waitFor(t, "the diff's new side", func() bool { f.tester.Frame(); _, ok := f.tester.Find("New text"); return ok })
	side, _ := f.tester.Find("New text")
	f.tester.Drag(ui.Point{X: side.X + 60, Y: side.Y + 12}, ui.Point{X: side.X + 160, Y: side.Y + 52})
	for range 4 {
		f.refresh()
		f.tester.Frame()
	}
	if _, editing := f.app.diffEditing(); editing {
		t.Fatal("selecting text by dragging started editing")
	}
}

// The window redraws only what it is told changed: typing alone must bring up
// the unsaved state, without anything else refreshing it.
func TestDiffEditShowsUnsavedAsItIsTyped(t *testing.T) {
	f := newDiffEditFixture(t)
	f.clickNewText(t)
	f.tester.Type("XY")
	for range 4 {
		f.tester.Frame()
	}
	if !slices.ContainsFunc(f.texts(), func(text string) bool { return strings.HasPrefix(text, "Unsaved changes.") }) {
		t.Fatalf("typing did not show the file as unsaved: %q", f.texts())
	}
}

// A deleted file cannot be typed into: after a click in its diff the keys say
// so instead of running page shortcuts.
func TestDiffOfDeletedFileSaysItIsDeleted(t *testing.T) {
	f := newDiffEditFixture(t, repository.File{Path: "gone.txt", Status: " D", Tracked: true, Unstaged: true, Deleted: true})
	f.waitFor(t, "the diff", func() bool { f.tester.Frame(); _, ok := f.tester.Find("Diff"); return ok })
	pane, _ := f.tester.Find("Diff")
	f.tester.ClickAt(ui.Point{X: pane.X + 100, Y: pane.Y + 30})
	for range 4 {
		f.tester.Frame()
	}
	if !f.app.typingInLockedDiff() {
		t.Fatalf("the click was not noticed: focused %v, marked %q", f.app.diffViewerFocused(), f.app.diffEdit.locked)
	}
	for _, key := range []ui.Key{ui.KeyZ, ui.KeyD, ui.KeyC, ui.KeySpace} {
		f.tester.Key(0, key)
		f.tester.Frame()
		if f.app.confirm != nil || f.app.showCommitForm || len(f.staged()) > 0 {
			t.Fatalf("key %v ran a shortcut: confirm %v, git %q", key, f.app.confirm != nil, f.staged())
		}
	}
	f.refresh()
	f.tester.Frame()
	if !f.tester.HasText("This file has been deleted") {
		t.Fatalf("no notification: %q", f.texts())
	}
	if _, editing := f.app.diffEditing(); editing {
		t.Fatal("a deleted file opened for editing")
	}
	f.tester.Key(0, ui.KeyEscape)
	f.tester.Frame()
	if f.app.typingInLockedDiff() {
		t.Fatal("Escape did not give the shortcuts back")
	}
}

// A staged diff cannot be typed into either: the keys say to unstage first.
func TestDiffOfStagedFileSaysToUnstage(t *testing.T) {
	for _, c := range []struct {
		file          repository.File
		title, advice string
	}{
		{repository.File{Path: "kept.txt", Status: "M ", Tracked: true, Staged: true}, "This file is staged", "Unstage it, then edit."},
		{repository.File{Path: "both.txt", Status: "MM", Tracked: true, Staged: true, Unstaged: true}, "These changes are staged", "edit the file under Changes"},
	} {
		f := newDiffEditFixture(t, c.file)
		// The staged row is listed first.
		if change, _ := f.app.selectedChange(); change.diffFile().Unstaged {
			t.Fatalf("%s: expected the staged row to be chosen", c.file.Path)
		}
		f.waitFor(t, "the diff", func() bool { f.tester.Frame(); _, ok := f.tester.Find("Diff"); return ok })
		pane, _ := f.tester.Find("Diff")
		f.tester.ClickAt(ui.Point{X: pane.X + 100, Y: pane.Y + 30})
		for range 4 {
			f.tester.Frame()
		}
		if !f.app.typingInLockedDiff() {
			t.Fatalf("%s: the click was not noticed", c.file.Path)
		}
		f.tester.Key(0, ui.KeyD)
		f.tester.Key(0, ui.KeySpace)
		f.refresh()
		f.tester.Frame()
		if f.app.confirm != nil || len(f.staged()) > 0 {
			t.Fatalf("%s: a key ran a shortcut: confirm %v, git %q", c.file.Path, f.app.confirm != nil, f.staged())
		}
		if !f.tester.HasText(c.title) || !slices.ContainsFunc(f.texts(), func(text string) bool { return strings.Contains(text, c.advice) }) {
			t.Fatalf("%s: wrong notification: %q", c.file.Path, f.texts())
		}
	}
}

// A file changed in the index and in the working tree is listed twice, and the
// header over each diff names that side alone.
func TestFileHeaderNamesOnlyTheChosenSide(t *testing.T) {
	f := newDiffEditFixture(t, repository.File{Path: "both.txt", Status: "MM", Tracked: true, Staged: true, Unstaged: true})
	check := func(want, other string) {
		t.Helper()
		f.refresh()
		f.tester.Frame()
		texts := f.texts()
		if !slices.Contains(texts, want) || slices.Contains(texts, other) || slices.Contains(texts, "MM") {
			t.Fatalf("header of the %s side: %q", want, texts)
		}
	}
	check("Staged", "Unstaged")
	for i, row := range f.app.changeRows {
		if !row.isHeader() && !row.isDirectory() && !row.staged {
			f.app.selectedFile = i
		}
	}
	check("Unstaged", "Staged")
}

// Choosing another file keeps the diff on screen while the next is read, and
// says it is loading only when that takes a while. Nothing acts on the old one.
func TestChangesDiffStaysWhileTheNextIsRead(t *testing.T) {
	now := time.Now()
	clock, after := spinnerClock, spinnerAfter
	spinnerClock, spinnerAfter = func() time.Time { return now }, func(time.Duration, func()) {}
	defer func() { spinnerClock, spinnerAfter = clock, after }()

	f := newDiffEditFixture(t)
	shown := f.app.diffState
	// The read of the next file is held back.
	f.app.keepStaleDiff()
	f.app.diffState, f.app.diffLoading = nil, true
	f.app.changed()
	f.tester.Frame()
	if f.app.staleDiff() != shown || f.tester.HasText("Loading diff…") {
		t.Fatalf("the old diff did not stay: kept %v, %q", f.app.staleDiff() == shown, f.texts())
	}
	if _, ok := f.tester.Find("New text"); !ok {
		t.Fatalf("no diff on screen while loading: %q", f.texts())
	}
	if shown.LineSelection || f.app.lineSelectionAvailable() {
		t.Fatal("lines of the old diff can still be picked")
	}
	now = now.Add(time.Second)
	f.app.changed()
	f.tester.Frame()
	if !f.tester.HasText("Loading diff…") {
		t.Fatalf("a slow read never said it was loading: %q", f.texts())
	}
}

// A temporary tab is replaced by the next file, so one with unsaved text cannot
// become one.
func TestDiffTabWithUnsavedTextStaysKept(t *testing.T) {
	f := newDiffEditFixture(t)
	f.edit(t)
	f.replace("mine\n")
	f.app.flushEdits()
	f.app.setDiffTabKept("notes.txt", false)
	if i := f.app.diffTabs.index("notes.txt"); i < 0 || !f.app.diffTabs.tabs[i].kept {
		t.Fatalf("the unsaved file's tab was released: %+v", f.app.diffTabs.tabs)
	}
}

// The row's counts follow the typed text once typing pauses, not on each key.
func TestDiffEditCountsTypedLinesAfterAPause(t *testing.T) {
	f := newDiffEditFixture(t)
	f.edit(t)
	f.replace(editedBefore + "extra\nmore\n")
	file := f.app.snapshot.Files[0]
	if added, _ := f.app.lineCounts(file); added == 2 {
		t.Fatal("counted before the pause")
	}
	f.waitFor(t, "the pause to pass", func() bool {
		f.tester.Frame()
		added, deleted := f.app.lineCounts(file)
		return added == 2 && deleted == 0
	})
}

// Revert in the editor puts the old lines back and saves the file.
func TestDiffEditRevertDropsTheChangeAndSaves(t *testing.T) {
	f := newDiffEditFixture(t)
	f.edit(t)
	f.replace(editedBefore + "extra\n")
	f.app.diffState.GoToHunk(0)
	f.app.revertChange()
	f.refresh()
	if f.app.unsavedFile("notes.txt") || f.disk(t, "notes.txt") != editedBefore {
		t.Fatalf("reverted file holds %q, unsaved %v", f.disk(t, "notes.txt"), f.app.unsavedFile("notes.txt"))
	}
}

// Keep and Revert belong to the editor's viewer too, including one made again
// from the file after a save, which is not the diff the page first read.
func TestDiffEditViewerOffersKeepAndRevert(t *testing.T) {
	f := newDiffEditFixture(t)
	f.edit(t)
	f.replace(editedBefore + "extra\n")
	viewer := f.app.diffEdit.diff
	if !f.app.reviewHunkActionsAvailable(viewer) {
		t.Fatal("the editor's viewer has no Keep and Revert")
	}
	f.app.diffState = nil
	if !f.app.reviewHunkActionsAvailable(viewer) {
		t.Fatal("a viewer made again from the file has no Keep and Revert")
	}
}

// A refresh while text is unsaved must not bring back the old counts, and
// saving counts at once.
func TestDiffEditCountsSurviveRefreshesAndSaving(t *testing.T) {
	f := newDiffEditFixture(t)
	f.edit(t)
	file := f.app.snapshot.Files[0]
	f.replace(editedBefore + "one\n")
	f.waitFor(t, "the count", func() bool { f.tester.Frame(); a, _ := f.app.lineCounts(file); return a == 1 })
	f.app.snapshotSeq++
	if a, _ := f.app.lineCounts(file); a != 1 {
		t.Fatalf("a refresh brought back Git's count: %d", a)
	}
	f.replace(editedBefore + "one\ntwo\nthree\n")
	f.app.saveDiffEdit()
	if a, _ := f.app.lineCounts(file); a != 3 {
		t.Fatalf("saving did not count at once: %d", a)
	}
}
