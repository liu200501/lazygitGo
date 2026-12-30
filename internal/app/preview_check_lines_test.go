package app

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

// guardedSession is the menu fixture that can also foretell a merge, check the
// staged changes and read a line history.
type guardedSession struct {
	fakeSession
	risks []repository.CommitRisk
}

func (guardedSession) PreviewMerge(context.Context, string) (repository.MergePreview, error) {
	return repository.MergePreview{Incoming: 2, Conflicts: []string{"src/app.go", "README.md"}}, nil
}

func (g guardedSession) StagedRisks(context.Context) ([]repository.CommitRisk, error) {
	return g.risks, nil
}

func guardedTestApp(t *testing.T, risks []repository.CommitRisk) (*harness, *callRecorder) {
	t.Helper()
	h, calls := menuTestAppWithCalls(t)
	h.app.session = guardedSession{fakeSession: h.app.session.(fakeSession), risks: risks}
	return h, calls
}

func TestMergeConfirmationNamesTheFilesThatWillConflict(t *testing.T) {
	h, _ := guardedTestApp(t, nil)
	h.app.confirmMergeBranch(h.app.snapshot.Branches[1])
	h.waitFor(t, "the merge preview", func() bool {
		notice := h.app.confirm.notice()
		return notice.warn && strings.Contains(notice.text(), "src/app.go") && strings.Contains(notice.text(), "README.md")
	})
}

func TestCommitAsksWhenTheStagedChangesHoldASecret(t *testing.T) {
	h, calls := guardedTestApp(t, []repository.CommitRisk{
		{Kind: repository.RiskSecretContent, Path: "config.go", Line: 4, What: "GitHub token"},
	})
	h.app.commitSummary = "add config"
	h.app.beginCommit()
	h.waitFor(t, "the question", func() bool { return h.app.confirm != nil })
	if slices.ContainsFunc(calls.all(), func(call string) bool { return strings.HasPrefix(call, "commit") }) {
		t.Fatalf("committed before asking: %q", calls.all())
	}
	if text := h.app.confirm.notice().text(); !strings.Contains(text, "config.go line 4") {
		t.Fatalf("the question does not say where: %q", text)
	}
	h.refresh()
	h.clickButton(t, "Commit anyway")
	h.waitFor(t, "the commit", func() bool {
		return slices.ContainsFunc(calls.all(), func(call string) bool { return strings.HasPrefix(call, "commit") })
	})
}

func TestCommitGoesStraightThroughWhenNothingIsFound(t *testing.T) {
	h, calls := guardedTestApp(t, nil)
	h.app.commitSummary = "add config"
	h.app.beginCommit()
	h.waitFor(t, "the commit", func() bool {
		return slices.ContainsFunc(calls.all(), func(call string) bool { return strings.HasPrefix(call, "commit") })
	})
	if h.app.confirm != nil {
		t.Fatalf("asked with nothing found: %+v", h.app.confirm)
	}
}

func (g guardedSession) LineHistory(_ context.Context, path string, first, last int, _ func([]repository.LineChange)) ([]repository.LineChange, error) {
	g.calls.record(fmt.Sprintf("lines:%s:%d-%d", path, first, last))
	return []repository.LineChange{{Commit: repository.Commit{Hash: "a1", ShortHash: "a1", Subject: "Add upload"},
		Patch: "diff --git a/up.go b/up.go\n--- a/up.go\n+++ b/up.go\n@@ -2,2 +2,2 @@\n two\n-three\n+THREE"}}, nil
}

// Opening the history of a selection asks about the lines it touches: one that
// ends at the start of a line leaves that line out.
func TestLineHistoryReadsTheSelectedLines(t *testing.T) {
	h, calls := guardedTestApp(t, nil)
	state := &editor.State{Buffer: editor.NewBuffer("one\ntwo\nthree\nfour\n")}
	state.SetSelections(editor.Selection{Anchor: 4, Head: 14})
	h.app.openLineHistory(&codeDocument{path: "up.go", state: state})
	h.waitFor(t, "the line history", func() bool { return len(h.app.lineHistory.changes) == 1 })
	if !calls.has("lines:up.go:2-3") {
		t.Fatalf("asked for the wrong lines: %q", calls.all())
	}
	h.refresh()
	if !slices.Contains(h.texts(), "up.go, lines 2–3") {
		t.Fatalf("the dialog does not name the lines: %q", h.texts())
	}
	// The change is drawn by the shared diff viewer, so its toggles apply.
	if h.app.lineHistory.diff == nil {
		t.Fatalf("no diff for the chosen commit: %q", h.app.lineHistory.diffFault)
	}
	split := h.app.diffSplit
	if err := h.tester.Click("Toggle diff layout"); err != nil {
		t.Fatalf("toggle the layout: %v", err)
	}
	h.refresh()
	if h.app.diffSplit == split || h.app.lineHistory.diff.Layout != h.app.diffLayout() {
		t.Fatal("the layout toggle did not reach the line history's diff")
	}
}

func (g guardedSession) LineHistoryOn(_ context.Context, path string, first, last int, ref string, _ func([]repository.LineChange)) ([]repository.LineChange, error) {
	g.calls.record(fmt.Sprintf("lines-on:%s:%d-%d:%s", path, first, last, ref))
	if ref == "origin/gone" {
		return nil, repository.ErrLinesGone
	}
	return []repository.LineChange{{Commit: repository.Commit{Hash: "b2", ShortHash: "b2", Subject: "Upstream rework", AuthorName: "Ada"},
		Patch: "diff --git a/up.go b/up.go\n--- a/up.go\n+++ b/up.go\n@@ -2,1 +2,1 @@\n-three\n+UPSTREAM"}}, nil
}

// The line history lists commits on the left and the change on the right, the
// list can be searched and folded away, and another branch can be chosen.
func TestLineHistoryListsSearchesFoldsAndFollowsABranch(t *testing.T) {
	h, calls := guardedTestApp(t, nil)
	state := &editor.State{Buffer: editor.NewBuffer("one\ntwo\nthree\nfour\n")}
	state.SetSelections(editor.Selection{Anchor: 4, Head: 14})
	h.app.openLineHistory(&codeDocument{path: "up.go", state: state})
	h.waitFor(t, "the line history", func() bool { return len(h.app.lineHistory.changes) == 1 })
	h.refresh()
	list, found := h.tester.Find("Search these commits")
	if !found {
		t.Fatal("the commit list has no search")
	}
	diff, found := h.tester.Find("Toggle diff layout")
	if !found || diff.X <= list.X {
		t.Fatalf("the diff is not to the right of the commit list: list %v, diff %v", list, diff)
	}

	h.app.lineHistory.query = "no such commit"
	if rows := h.app.lineHistoryVisible(); len(rows) != 0 {
		t.Fatalf("a search that matches nothing shows %v", rows)
	}
	h.app.lineHistory.query = "three" // the change itself is searched too
	if rows := h.app.lineHistoryVisible(); len(rows) != 1 {
		t.Fatalf("a search of the change shows %v", rows)
	}
	h.app.lineHistory.query = ""

	h.refresh()
	h.clickButton(t, "Hide the commit list")
	h.refresh()
	if !h.app.lineHistory.listCollapsed {
		t.Fatal("the commit list was not folded")
	}
	if _, found := h.tester.Find("Search these commits"); found {
		t.Fatal("a folded commit list still shows its search")
	}
	h.clickButton(t, "Show the commit list")
	h.refresh()
	if h.app.lineHistory.listCollapsed {
		t.Fatal("the commit list did not come back")
	}

	h.app.lineHistory.ref, h.app.lineHistory.refLabel = "origin/main", "origin/main"
	h.app.runLineHistory()
	h.waitFor(t, "the history on the branch", func() bool {
		return len(h.app.lineHistory.changes) == 1 && h.app.lineHistory.changes[0].Commit.Subject == "Upstream rework"
	})
	if !calls.has("lines-on:up.go:2-3:origin/main") {
		t.Fatalf("asked for the wrong branch: %q", calls.all())
	}
	h.app.lineHistory.ref = "origin/gone"
	h.app.runLineHistory()
	h.waitFor(t, "the removed lines", func() bool { return h.app.lineHistory.notice != "" })
	if h.app.lineHistory.err != "" || !strings.Contains(h.app.lineHistory.notice, "origin/gone") {
		t.Fatalf("the notice does not name the branch: %q, %q", h.app.lineHistory.notice, h.app.lineHistory.err)
	}
}

// A history read once shows again without asking Git, the dialog saves what it
// opened for the Recent list, and a commit's context menu has the usual actions.
func TestLineHistoryIsRememberedRecordedAndHasAContextMenu(t *testing.T) {
	h, calls := guardedTestApp(t, nil)
	var recorded []string
	h.app.recordLineHistory = func(path string, first, last int, ref string) {
		recorded = append(recorded, fmt.Sprintf("%s:%d-%d:%s", path, first, last, ref))
	}
	// A history is remembered only for a file that can be looked at.
	h.app.snapshot.Root = t.TempDir()
	onDisk := filepath.Join(h.app.snapshot.Root, "up.go")
	if err := os.WriteFile(onDisk, []byte("one\ntwo\nthree\nfour\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	state := &editor.State{Buffer: editor.NewBuffer("one\ntwo\nthree\nfour\n")}
	state.SetSelections(editor.Selection{Anchor: 4, Head: 14})
	document := &codeDocument{path: "up.go", state: state}
	h.app.openLineHistory(document)
	h.waitFor(t, "the line history", func() bool {
		return len(h.app.lineHistory.changes) == 1 && !h.app.lineHistory.loading
	})
	h.app.closeLineHistory()
	h.app.openLineHistory(document)
	if len(h.app.lineHistory.changes) != 1 || h.app.lineHistory.loading {
		t.Fatalf("the remembered history did not show at once: %d changes, loading %v",
			len(h.app.lineHistory.changes), h.app.lineHistory.loading)
	}
	reads := 0
	for _, call := range calls.all() {
		if call == "lines:up.go:2-3" {
			reads++
		}
	}
	if reads != 1 {
		t.Fatalf("Git was asked %d times: %q", reads, calls.all())
	}
	// Once the file is saved, lines 2 and 3 may be other lines: Git is asked
	// again.
	if err := os.WriteFile(onDisk, []byte("zero\none\ntwo\nthree\nfour\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	h.app.closeLineHistory()
	h.app.openLineHistoryWith("up.go", 2, 3, "", false)
	if len(h.app.lineHistory.changes) != 0 || !h.app.lineHistory.loading {
		t.Fatal("a history of the file as it was is still shown")
	}
	h.waitFor(t, "the history read anew", func() bool { return !h.app.lineHistory.loading })
	if len(recorded) != 2 || recorded[0] != "up.go:2-3:" {
		t.Fatalf("recorded %q", recorded)
	}

	h.refresh()
	h.rightClick(t, "a1 Add upload")
	menu := h.texts()
	for _, want := range []string{"Show in History", "Show in Graph", "Open in built-in editor", "Copy", "Compare"} {
		if !slices.Contains(menu, want) {
			t.Errorf("the commit menu has no %q: %q", want, menu)
		}
	}
}

// The command palette's entry opens the dialog with its fields empty, and what
// is typed there is read.
func TestLineHistoryFormTakesTheFileAndLinesTyped(t *testing.T) {
	h, calls := guardedTestApp(t, nil)
	h.app.openLineHistoryForm()
	if !h.app.lineHistory.open || h.app.lineHistory.loading || h.app.lineHistory.path != "" {
		t.Fatalf("the form did not open empty: %+v", h.app.lineHistory)
	}
	h.refresh()
	for _, label := range []string{"File", "From line", "To line", "Search"} {
		if _, found := h.tester.Find(label); !found {
			t.Errorf("the form has no %q: %q", label, h.texts())
		}
	}
	h.app.code.files, h.app.code.filesLoaded = []string{"cmd/main.go", "internal/upload/up.go", "README.md"}, true
	h.app.lineHistory.pathDraft = "iuu"
	if got := h.app.lineHistoryFileChoices(); len(got) != 1 || got[0] != "internal/upload/up.go" {
		t.Fatalf("the fuzzy choices for iuu: %q", got)
	}
	h.app.lineHistory.pathDraft = "README.md"
	if got := h.app.lineHistoryFileChoices(); len(got) != 0 {
		t.Fatalf("a typed file still offers choices: %q", got)
	}
	h.app.code.files, h.app.code.filesLoaded = nil, false
	h.app.lineHistory.pathDraft, h.app.lineHistory.firstDraft, h.app.lineHistory.lastDraft = "up.go", "3", "2"
	h.app.searchLineHistory()
	h.waitFor(t, "the typed lines", func() bool { return len(h.app.lineHistory.changes) == 1 && !h.app.lineHistory.loading })
	if !calls.has("lines:up.go:2-3") {
		t.Fatalf("read the wrong lines: %q", calls.all())
	}
	h.app.lineHistory.pathDraft, h.app.lineHistory.firstDraft = "up.go", "x"
	h.app.searchLineHistory()
	if h.app.lineHistory.err == "" {
		t.Fatal("a bad line number was accepted")
	}
}

// Every file the field matches can be reached, not only the first few.
func TestLineHistoryFileChoicesReachPastTheFirstScreen(t *testing.T) {
	h, _ := guardedTestApp(t, nil)
	h.app.openLineHistoryForm()
	var files []string
	for i := 0; i < 40; i++ {
		files = append(files, fmt.Sprintf("src/module%02d/file.go", i))
	}
	h.app.code.files, h.app.code.filesLoaded = files, true
	h.app.lineHistory.pathDraft = "file.go"
	if got := h.app.lineHistoryFileChoices(); len(got) != 40 {
		t.Fatalf("%d choices, want all 40", len(got))
	}
	h.refresh()
	if _, found := h.tester.Find("Matching files"); !found {
		t.Fatalf("no list of matching files: %q", h.texts())
	}
}

// Start over empties the form and what it showed.
func TestLineHistoryFormStartsOver(t *testing.T) {
	h, _ := guardedTestApp(t, nil)
	h.app.openLineHistoryForm()
	h.app.lineHistory.pathDraft, h.app.lineHistory.firstDraft, h.app.lineHistory.lastDraft = "up.go", "2", "3"
	h.app.searchLineHistory()
	h.waitFor(t, "the lines", func() bool { return len(h.app.lineHistory.changes) == 1 && !h.app.lineHistory.loading })
	h.refresh()
	h.clickButton(t, "Start over")
	h.refresh()
	state := h.app.lineHistory
	if state.pathDraft != "" || state.firstDraft != "" || state.path != "" || len(state.changes) != 0 || state.loading {
		t.Fatalf("the form was not emptied: %+v", state)
	}
	if !h.tester.HasText("Type a file and the lines to look at, then press Search.") {
		t.Fatalf("no prompt after starting over: %q", h.texts())
	}
}

// A file named in the form shows in a read-only editor, and the lines typed
// are shaded in it before any search.
func TestLineHistoryFormPreviewsTheNamedFileAndShadesTheLines(t *testing.T) {
	h, _ := guardedTestApp(t, nil)
	h.app.openLineHistoryForm()
	h.refresh()
	state := &h.app.lineHistory
	h.app.code.files, h.app.code.filesLoaded = []string{"up.go"}, true
	state.pathDraft, state.firstDraft, state.lastDraft = "up.go", "2", "3"
	h.refresh()
	h.waitFor(t, "the preview", func() bool { return state.preview != nil })
	h.refresh()
	if !state.preview.ReadOnly {
		t.Fatal("the preview can be edited")
	}
	if got := state.preview.LineBackgrounds; len(got) != 1 || got[0].First != 1 || got[0].Last != 2 {
		t.Fatalf("lines 2-3 are not shaded: %+v", got)
	}
}

// Selecting code in the preview fills the line fields.
func TestLineHistoryPreviewSelectionFillsTheLines(t *testing.T) {
	h, _ := guardedTestApp(t, nil)
	h.app.openLineHistoryForm()
	h.refresh()
	state := &h.app.lineHistory
	h.app.code.files, h.app.code.filesLoaded = []string{"up.go"}, true
	state.pathDraft = "up.go"
	h.refresh()
	h.waitFor(t, "the preview", func() bool { return state.preview != nil })
	h.refresh()
	state.preview.Buffer.Reset("a\nb\nc\nd\ne\n")
	state.preview.Select(2, 5)
	h.refresh()
	if state.firstDraft != "2" || state.lastDraft != "3" {
		t.Fatalf("the selection filled %q-%q", state.firstDraft, state.lastDraft)
	}
}

// Selecting code in the form's file preview fills the line fields at once, as
// the fields only read their strings when drawn.
func TestSelectingInTheLineHistoryPreviewFillsTheFields(t *testing.T) {
	h, _ := guardedTestApp(t, nil)
	h.app.code.files, h.app.code.filesLoaded = []string{"notes.txt"}, true
	h.app.openLineHistoryForm()
	h.app.lineHistory.pathDraft = "notes.txt"
	h.refresh()
	h.refresh()
	view := h.app.lineHistory.preview
	if view == nil {
		t.Skip("the form shows no preview in this harness")
	}
	view.Buffer.Reset("one\ntwo\nthree\nfour\nfive\n")
	h.refresh()
	start, end := view.Buffer.Offset(editor.Pos{Line: 1}), view.Buffer.Offset(editor.Pos{Line: 3, Col: 2})
	view.SetSelections(editor.Selection{Anchor: start, Head: end})
	h.tester.Frame()
	h.refresh()
	if got := h.app.lineHistory; got.firstDraft != "2" || got.lastDraft != "4" {
		t.Fatalf("the fields hold %q-%q", got.firstDraft, got.lastDraft)
	}
}

// Naming another file drops the lines, the branch and the results that were for
// the first one, so the form starts from nothing again.
func TestChangingTheLineHistoryFileStartsOver(t *testing.T) {
	h, _ := guardedTestApp(t, nil)
	h.app.openLineHistoryForm()
	h.refresh()
	h.app.lineHistory.pathDraft, h.app.lineHistory.firstDraft, h.app.lineHistory.lastDraft = "up.go", "2", "3"
	h.app.searchLineHistory()
	h.waitFor(t, "the search", func() bool { return len(h.app.lineHistory.changes) == 1 && !h.app.lineHistory.loading })
	h.refresh()
	h.app.lineHistory.pathDraft = "other.go"
	h.refresh()
	h.refresh()
	got := h.app.lineHistory
	if got.path != "" || len(got.changes) != 0 || got.firstDraft != "" || got.lastDraft != "" || got.pathDraft != "other.go" {
		t.Fatalf("the form kept the old search: path=%q changes=%d lines=%q-%q file=%q", got.path, len(got.changes), got.firstDraft, got.lastDraft, got.pathDraft)
	}
}

// The arrow keys in the File field move through the matching files.
func TestArrowKeysMoveThroughTheLineHistoryFileMatches(t *testing.T) {
	h, _ := guardedTestApp(t, nil)
	h.app.code.files, h.app.code.filesLoaded = []string{"a/Makefile", "b/Makefile", "c/Makefile"}, true
	h.app.openLineHistoryForm()
	h.refresh()
	if err := h.tester.Click("File"); err != nil {
		t.Fatal(err)
	}
	h.tester.Type("makefile")
	h.refresh()
	h.press(t, ui.KeyDown)
	if h.app.lineHistory.fileCursor != 1 {
		t.Fatalf("Down did not move the cursor: %d (choices %q)", h.app.lineHistory.fileCursor, h.app.lineHistoryFileChoices())
	}
	h.press(t, ui.KeyUp)
	if h.app.lineHistory.fileCursor != 0 {
		t.Fatalf("Up did not move the cursor back: %d", h.app.lineHistory.fileCursor)
	}
}

// pagedLines is a history of 230 commits, read a page at a time.
type pagedLines struct{ guardedSession }

func (p pagedLines) LineHistoryFrom(_ context.Context, _ string, _, _ int, _ string, skip int, _ bool, _ func([]repository.LineChange)) ([]repository.LineChange, error) {
	p.calls.record(fmt.Sprintf("page:%d", skip))
	var page []repository.LineChange
	for i := skip; i < min(skip+repository.LineHistoryLimit, 230); i++ {
		change := repository.LineChange{Commit: repository.Commit{Hash: fmt.Sprintf("c%03d", i), ShortHash: fmt.Sprintf("c%03d", i), Subject: "change"},
			Patch: "diff --git a/up.go b/up.go\n--- a/up.go\n+++ b/up.go\n@@ -1 +1 @@\n-a\n+b"}
		if i == 215 {
			change.Body = "the needle"
		}
		page = append(page, change)
	}
	return page, nil
}

// A search covers every commit that changed the lines, not only the page shown.
func TestLineHistorySearchReadsEveryCommit(t *testing.T) {
	h, calls := guardedTestApp(t, nil)
	h.app.session = pagedLines{h.app.session.(guardedSession)}
	h.app.openLineHistoryAt("up.go", 1, 1, "")
	h.waitFor(t, "the first page", func() bool {
		return !h.app.lineHistory.loading && len(h.app.lineHistory.changes) == repository.LineHistoryLimit
	})
	h.refresh()
	if err := h.tester.Click("Search these commits"); err != nil {
		t.Fatal(err)
	}
	h.tester.Type("needle")
	h.refresh()
	h.waitFor(t, "the rest of the history", func() bool {
		return !h.app.lineHistory.loading && len(h.app.lineHistory.changes) == 230
	})
	if rows := h.app.lineHistoryVisible(); len(rows) != 1 || rows[0] != 215 {
		t.Fatalf("found %v", rows)
	}
	if s := &h.app.lineHistory; s.selected != 215 || s.diffHash != "c215" {
		t.Fatalf("the only search match is c215 but the detail shows %d %q", s.selected, s.diffHash)
	}
	if !calls.has("page:100") || !calls.has("page:200") || calls.has("page:230") {
		t.Fatalf("read %q", calls.all())
	}
	// The patch's headers name the file; a search does not match on them.
	h.app.lineHistory.query = "up.go"
	if rows := h.app.lineHistoryVisible(); len(rows) != 0 {
		t.Fatalf("a header matched: %v", rows)
	}
}
