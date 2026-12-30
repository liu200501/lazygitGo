package app

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/FleetingEcho/flit"
	"github.com/egoist/mygo/ui"
)

func prepareCodeSearchReplacement(t *testing.T, h *harness, query, replacement string) {
	t.Helper()
	h.app.code.searchQuery = query
	h.app.beginCodeSearch()
	h.waitFor(t, "results before replacement", func() bool {
		return !h.app.code.searchRunning && h.app.code.searchSubmitted == query
	})
	h.app.code.searchReplaceQuery = replacement
}

func readCodeReplacementTestFile(t *testing.T, root, name string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(name)))
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func TestCodeSearchReplaceAllUpdatesCleanBuffersAndClosedFiles(t *testing.T) {
	h := menuTestApp(t)
	root := useRealCodeWorkspace(t, h, map[string]string{
		"closed.txt": "Needle needle\n",
		"open.txt":   "Needle needle\n",
	})
	document := openRealCodeDocument(t, h, "open.txt")
	prepareCodeSearchReplacement(t, h, "needle", "other")
	h.app.code.searchPreserveCase = true
	h.app.startCodeSearchReplaceAll()
	h.waitFor(t, "clean editor and closed-file replacement", func() bool {
		return !h.app.code.searchReplaceRunning && h.app.code.searchReplaceStatus == "4 replacements in 2 files"
	})
	want := "Other other\n"
	if got := readCodeReplacementTestFile(t, root, "closed.txt"); got != want {
		t.Fatalf("closed file = %q, want %q", got, want)
	}
	if got := readCodeReplacementTestFile(t, root, "open.txt"); got != want {
		t.Fatalf("open file on disk = %q, want %q", got, want)
	}
	if got := document.state.Buffer.String(); got != want || document.state.Buffer.Modified() {
		t.Fatalf("open buffer = %q modified=%v, replacement error %q", got, document.state.Buffer.Modified(), h.app.code.searchReplaceError)
	}
	if !document.state.Buffer.Undo() || document.state.Buffer.String() != "Needle needle\n" || !document.state.Buffer.Modified() {
		t.Fatal("Replace All did not make one undoable, explicitly saveable editor edit")
	}
	if got := readCodeReplacementTestFile(t, root, "open.txt"); got != want {
		t.Fatal("undo changed the disk behind the user's back")
	}
}

func TestCodeSearchReplaceAllEditsDirtyBuffersWithoutSaving(t *testing.T) {
	h := menuTestApp(t)
	root := useRealCodeWorkspace(t, h, map[string]string{"dirty.txt": "needle dirty\n", "other.txt": "needle other\n"})
	d := openRealCodeDocument(t, h, "dirty.txt")
	d.state.Insert("unsaved ")
	prepareCodeSearchReplacement(t, h, "needle", "changed")
	h.app.requestCodeSearchReplaceAll()
	if h.app.confirm == nil || h.app.code.searchReplaceRunning {
		t.Fatal("expected confirmation before replacement")
	}
	h.refresh()
	h.tester.Key(0, ui.KeyY)
	h.refresh()
	h.waitFor(t, "mixed replacement", func() bool {
		return !h.app.code.searchReplaceRunning && h.app.code.searchReplaceStatus == "2 replacements in 2 files"
	})
	if got := readCodeReplacementTestFile(t, root, "dirty.txt"); got != "needle dirty\n" {
		t.Fatal("dirty file was saved", got)
	}
	if got := readCodeReplacementTestFile(t, root, "other.txt"); got != "changed other\n" {
		t.Fatal(got)
	}
	if got := d.state.Buffer.String(); got != "unsaved changed dirty\n" || !codeDocumentModified(d) {
		t.Fatal(got)
	}
	if !d.state.Buffer.Undo() || d.state.Buffer.String() != "unsaved needle dirty\n" {
		t.Fatal("one editor undo should restore the draft")
	}
}

func TestCodeSearchReplaceAllAllowsOutOfScopeDirtyBuffers(t *testing.T) {
	h := menuTestApp(t)
	root := useRealCodeWorkspace(t, h, map[string]string{
		"dirty.txt":  "needle dirty\n",
		"scoped.txt": "needle scoped\n",
	})
	document := openRealCodeDocument(t, h, "dirty.txt")
	document.state.Insert("unsaved ")
	prepareCodeSearchReplacement(t, h, "needle", "changed")
	h.app.code.searchInclude = "*.go"
	// The submitted options are the immutable search scope, so resubmit after
	// editing the include filter rather than changing replacement behavior.
	h.app.beginCodeSearch()
	h.waitFor(t, "filtered search", func() bool { return !h.app.code.searchRunning })
	h.app.code.searchReplaceQuery = "changed"
	h.app.code.searchInclude = "scoped.txt"
	h.app.beginCodeSearch()
	h.waitFor(t, "scoped search", func() bool { return !h.app.code.searchRunning })
	h.app.startCodeSearchReplaceAll()
	h.waitFor(t, "out-of-scope replacement", func() bool {
		return !h.app.code.searchReplaceRunning && h.app.code.searchReplaceStatus == "1 replacements in 1 files"
	})
	if got := readCodeReplacementTestFile(t, root, "dirty.txt"); got != "needle dirty\n" {
		t.Fatal("the out-of-scope dirty document caused an unnecessary disk write")
	}
	if got := readCodeReplacementTestFile(t, root, "scoped.txt"); got != "changed scoped\n" {
		t.Fatalf("in-scope file was not replaced: %q", got)
	}
	if got := document.state.Buffer.String(); got != "unsaved needle dirty\n" || !document.state.Buffer.Modified() {
		t.Fatal("out-of-scope replacement discarded unsaved text")
	}
}

func TestCodeSearchReplaceAllLeavesLateEditorEditsAuthoritative(t *testing.T) {
	h := menuTestApp(t)
	root := useRealCodeWorkspace(t, h, map[string]string{"open.txt": "needle\n"})
	document := openRealCodeDocument(t, h, "open.txt")
	options := flit.Options{Query: "needle", CaseSensitive: true}
	changes, err := flit.PlanReplacement(document.state.Buffer.String(), options, "changed", false)
	if err != nil {
		t.Fatal(err)
	}
	planned := codeSearchReplaceOpenDocument{
		document: document, state: document.state, generation: document.generation,
		version: document.state.Buffer.Version(), changes: changes,
	}
	document.state.Insert("newer user edit ")
	outcome := codeSearchReplaceOutcome{
		open: []codeSearchReplaceOpenDocument{planned}, pending: make(map[*codeDocument]int),
		root: root, generation: h.app.generation,
	}
	h.app.code.searchReplaceRunning = true
	h.app.code.searchReplaceToken++
	h.app.applyCodeSearchReplaceOpenDocuments(context.Background(), h.app.code.searchReplaceToken, false, outcome)
	if got := document.state.Buffer.String(); got != "newer user edit needle\n" {
		t.Fatalf("replacement overwrote a newer editor version: %q", got)
	}
	if h.app.code.searchReplaceError == "" {
		t.Fatal("late editor edit was silently skipped without a partial-failure report")
	}
	if got := readCodeReplacementTestFile(t, root, "open.txt"); got != "needle\n" {
		t.Fatalf("late buffer edit leaked to disk: %q", got)
	}
}

func TestCodeSearchReplaceAllReportsClosedFileWriteFailure(t *testing.T) {
	h := menuTestApp(t)
	root := useRealCodeWorkspace(t, h, map[string]string{"closed.txt": "needle\n"})
	prepareCodeSearchReplacement(t, h, "needle", "changed")
	originalWrite := writeWorkingFile
	writeWorkingFile = func(string, []byte) error { return errors.New("disk full") }
	t.Cleanup(func() { writeWorkingFile = originalWrite })
	h.app.startCodeSearchReplaceAll()
	h.waitFor(t, "replacement write failure", func() bool { return !h.app.code.searchReplaceRunning })
	if h.app.code.searchReplaceError == "" || h.app.code.searchReplaceStatus != "No matches to replace" {
		t.Fatalf("write failure was not reported honestly: status=%q error=%q", h.app.code.searchReplaceStatus, h.app.code.searchReplaceError)
	}
	if got := readCodeReplacementTestFile(t, root, "closed.txt"); got != "needle\n" {
		t.Fatalf("failed write changed content: %q", got)
	}
}

func TestCodeSearchReplaceAllConfirmationIsRequiredAndCancellable(t *testing.T) {
	h := menuTestApp(t)
	root := useRealCodeWorkspace(t, h, map[string]string{"source.txt": "needle needle\n"})
	prepareCodeSearchReplacement(t, h, "needle", "changed")
	h.tester.Key(ui.Cmd|ui.Shift, ui.KeyH)
	h.refresh()

	if err := h.tester.Click("Replace All"); err != nil {
		t.Fatalf("open Replace All confirmation: %v", err)
	}
	h.refresh()
	request := h.app.confirm
	if request == nil {
		t.Fatal("Replace All wrote without its confirmation")
	}
	if request.title != "Replace All" || request.message != "Replace all matches in the selected files?" ||
		request.confirmLabel != "Replace All" || !request.destructive {
		t.Fatalf("Replace All confirmation = %+v", request)
	}
	if !h.tester.HasText("Files on disk will change. Unsaved tabs will stay unsaved. Use Undo in each tab to revert its edits.") {
		t.Fatalf("confirmation omits the disk-write warning: %q", h.texts())
	}
	if h.app.code.searchReplaceRunning || readCodeReplacementTestFile(t, root, "source.txt") != "needle needle\n" {
		t.Fatal("asking for confirmation already changed the file")
	}

	// Escape cancels the modal without starting any disk work.
	h.tester.Key(0, ui.KeyEscape)
	h.refresh()
	if h.app.confirm != nil || h.app.code.searchReplaceRunning {
		t.Fatal("cancelling the confirmation did not abandon replacement")
	}
	if got := readCodeReplacementTestFile(t, root, "source.txt"); got != "needle needle\n" {
		t.Fatalf("cancelled replacement changed the file: %q", got)
	}

	if err := h.tester.Click("Replace All"); err != nil {
		t.Fatalf("reopen Replace All confirmation: %v", err)
	}
	h.refresh()
	h.tester.Key(0, ui.KeyY)
	h.refresh()
	h.waitFor(t, "confirmed replacement", func() bool {
		return !h.app.code.searchReplaceRunning && h.app.code.searchReplaceStatus == "2 replacements in 1 files"
	})
	if got := readCodeReplacementTestFile(t, root, "source.txt"); got != "changed changed\n" {
		t.Fatalf("confirmed file = %q, want %q", got, "changed changed\n")
	}
	if h.app.code.searchReplaceError != "" {
		t.Fatalf("confirmed replacement reported an error: %q", h.app.code.searchReplaceError)
	}
}

func TestSearchReplacePreviewShowsTheMatchAndItsReplacement(t *testing.T) {
	theme := &ui.Theme{}
	texts := func(spans []ui.Span) []string {
		var out []string
		for _, span := range spans {
			out = append(out, span.Text)
		}
		return out
	}
	options := flit.Options{Query: "perform"}
	got := texts(codeSearchReplacePreviewSpansAt("to perform a read", options, "performAAA", false, theme, 3))
	if !slices.Equal(got, []string{"to ", "perform", "performAAA", " a read"}) {
		t.Fatalf("literal preview = %q", got)
	}
	got = texts(codeSearchReplacePreviewSpansAt("Perform it", options, "do", true, theme, 0))
	if !slices.Equal(got, []string{"Perform", "Do", " it"}) {
		t.Fatalf("preserve-case preview = %q", got)
	}
	regex := flit.Options{Query: `(\w+)\(\)`, RegularExpr: true}
	got = texts(codeSearchReplacePreviewSpansAt("call foo() now", regex, "$1(1)", false, theme, 5))
	if !slices.Equal(got, []string{"call ", "foo()", "foo(1)", " now"}) {
		t.Fatalf("regex preview = %q", got)
	}
	got = texts(codeSearchReplacePreviewSpansAt("drop me", options, "", false, theme, -1))
	if !slices.Equal(got, []string{"drop me"}) {
		t.Fatalf("a line without a match changed: %q", got)
	}
	got = texts(codeSearchReplacePreviewSpansAt("x perform", options, "", false, theme, 2))
	if !slices.Equal(got, []string{"x ", "perform"}) {
		t.Fatalf("an empty replacement should only strike the match: %q", got)
	}
}

func TestClickingAMatchWithReplaceOpenShowsADiffOfTheReplacement(t *testing.T) {
	h := menuTestApp(t)
	useRealCodeWorkspace(t, h, map[string]string{"source.txt": "one needle\ntwo needle\n"})
	h.app.code.searchQuery = "needle"
	h.app.code.searchReplaceOpen = true
	h.app.code.searchReplaceQuery = "thread"
	h.app.beginCodeSearch()
	h.waitFor(t, "search results", func() bool { return !h.app.code.searchRunning && len(h.app.code.searchResults) == 2 })

	h.app.openCodeSearchMatch(h.app.code.searchResults[0])
	c := h.app.code.comparison
	if c == nil || !strings.Contains(c.title, "source.txt") {
		t.Fatalf("no replacement preview opened: %+v", c)
	}
	if c.state.Old.String() != "one needle\ntwo needle\n" || c.state.New.String() != "one thread\ntwo thread\n" {
		t.Fatalf("preview diff = %q → %q", c.state.Old.String(), c.state.New.String())
	}

	h.app.code.comparison = nil
	h.app.code.searchReplaceOpen = false
	h.app.openCodeSearchMatch(h.app.code.searchResults[0])
	if h.app.code.comparison != nil {
		t.Fatal("a click opened the preview while the replace field was closed")
	}
	// Keep the asynchronous read inside this test's workspace-stub lifetime.
	waitForCodeDocument(t, h, "source.txt")
}

func TestReplaceAllOnlyReadsTheFilesThatMatched(t *testing.T) {
	h := menuTestApp(t)
	files := map[string]string{"hit.txt": "needle\n"}
	for i := range 40 {
		files[fmt.Sprintf("other%02d.txt", i)] = "nothing here\n"
	}
	root := useRealCodeWorkspace(t, h, files)
	originalRead := readWorkingFile
	var read []string
	readWorkingFile = func(name string) ([]byte, error) {
		read = append(read, name)
		return originalRead(name)
	}
	t.Cleanup(func() { readWorkingFile = originalRead })
	prepareCodeSearchReplacement(t, h, "needle", "thread")
	read = nil
	h.app.startCodeSearchReplaceAll()
	h.waitFor(t, "replacement", func() bool { return !h.app.code.searchReplaceRunning })
	if got := readCodeReplacementTestFile(t, root, "hit.txt"); got != "thread\n" {
		t.Fatalf("hit.txt = %q", got)
	}
	if len(read) > 2 {
		t.Fatalf("Replace All read %d files for a single match: %v", len(read), read)
	}
	if h.app.code.searchError != "" {
		t.Fatalf("the search after replacing reported %q", h.app.code.searchError)
	}
}
