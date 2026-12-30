package app

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/FleetingEcho/flit"
	"github.com/egoist/mygo/ui/mdeditor"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func stubCodeWorkspace(t *testing.T, files map[string]string) map[string]string {
	t.Helper()
	originalList, originalRead, originalWrite := listCodeFiles, readWorkingFile, writeWorkingFile
	originalCheckedWrite := writeWorkingFileChecked
	t.Cleanup(func() {
		listCodeFiles, readWorkingFile, writeWorkingFile = originalList, originalRead, originalWrite
		writeWorkingFileChecked = originalCheckedWrite
	})
	listCodeFiles = func(string) ([]string, error) {
		paths := make([]string, 0, len(files))
		for path := range files {
			paths = append(paths, path)
		}
		sort.Strings(paths)
		return paths, nil
	}
	readWorkingFile = func(name string) ([]byte, error) {
		path := strings.TrimPrefix(filepath.ToSlash(name), "/work/project/")
		content, ok := files[path]
		if !ok {
			return nil, errors.New("file not found")
		}
		return []byte(content), nil
	}
	written := make(map[string]string)
	writeWorkingFile = func(name string, data []byte) error {
		path := strings.TrimPrefix(filepath.ToSlash(name), "/work/project/")
		content := string(data)
		written[path] = content
		files[path] = content
		return nil
	}
	writeWorkingFileChecked = func(name string, data []byte, expected localFileStamp, known bool) error {
		if known {
			path := strings.TrimPrefix(filepath.ToSlash(name), "/work/project/")
			content, ok := files[path]
			if !ok {
				return errors.New("file not found")
			}
			if stampLocalFile([]byte(content)) != expected {
				return errLocalFileModified
			}
		}
		return writeWorkingFile(name, data)
	}
	return written
}

func openCodePageForTest(t *testing.T, h *harness, fileCount int) {
	t.Helper()
	h.app.setWorkspaceTab(sectionCode)
	h.refresh()
	h.waitFor(t, "the Code file index", func() bool {
		return h.app.code.filesLoaded && !h.app.code.filesLoading && len(h.app.code.files) == fileCount
	})
	h.refresh()
}

func waitForCodeDocument(t *testing.T, h *harness, path string) *codeDocument {
	t.Helper()
	h.waitFor(t, "the Code document", func() bool {
		document := h.app.code.documents[path]
		return document != nil && !document.loading && document.state != nil
	})
	h.refresh()
	return h.app.code.documents[path]
}

func TestCodePreviewCacheKeepsRecentFilesAndOpenEdits(t *testing.T) {
	files := map[string]string{"pinned.txt": "pinned", "edited.txt": "original"}
	for i := range maxCachedCodePreviews + 2 {
		files[fmt.Sprintf("preview-%d.txt", i)] = fmt.Sprintf("preview %d", i)
	}
	stubCodeWorkspace(t, files)
	h := menuTestApp(t)
	openCodePageForTest(t, h, len(files))
	a := h.app

	a.openPinnedCodeFile("pinned.txt", 0)
	pinned := waitForCodeDocument(t, h, "pinned.txt")
	a.openCodeFile("edited.txt", 0)
	edited := waitForCodeDocument(t, h, "edited.txt")
	edited.state.Buffer.Edit(markdownBufferEdit("original", "unsaved"))

	for i := range maxCachedCodePreviews + 2 {
		path := fmt.Sprintf("preview-%d.txt", i)
		a.openCodeFile(path, 0)
		waitForCodeDocument(t, h, path)
	}
	if a.code.documents["preview-0.txt"] != nil || len(a.code.cachedPreviews) != maxCachedCodePreviews {
		t.Fatalf("preview cache did not evict the oldest file: %d cached", len(a.code.cachedPreviews))
	}
	if a.code.documents["pinned.txt"] != pinned || a.code.documents["edited.txt"] != edited ||
		!slices.Contains(a.code.tabs, "pinned.txt") || !slices.Contains(a.code.tabs, "edited.txt") ||
		!codeDocumentModified(edited) || edited.state.Buffer.String() != "unsaved" {
		t.Fatal("preview replacement lost an open file or its edits")
	}
	recentPath := fmt.Sprintf("preview-%d.txt", maxCachedCodePreviews)
	recent := a.code.documents[recentPath]
	a.openCodeFile(recentPath, 0)
	if recent == nil || a.activeCodeDocument() != recent || recent.loading {
		t.Fatal("reopening a recent preview did not reuse its editor")
	}

	files["preview-0.txt"] = "changed on disk"
	a.openCodeFile("preview-0.txt", 0)
	reloaded := waitForCodeDocument(t, h, "preview-0.txt")
	if got := reloaded.state.Buffer.String(); got != "changed on disk" {
		t.Fatalf("reopening an evicted preview read %q", got)
	}
}

func TestCodePreviewCacheDropsOversizeDetachedRead(t *testing.T) {
	stubCodeWorkspace(t, map[string]string{"large.txt": "", "current.txt": "current"})
	originalRead := readWorkingFile
	started, release := make(chan struct{}), make(chan struct{})
	t.Cleanup(func() {
		select {
		case <-release:
		default:
			close(release)
		}
	})
	readWorkingFile = func(name string) ([]byte, error) {
		if filepath.Base(name) == "large.txt" {
			close(started)
			<-release
			return []byte(strings.Repeat("x\n", maxCachedCodePreviewBytes/2+1)), nil
		}
		return originalRead(name)
	}
	h := menuTestApp(t)
	openCodePageForTest(t, h, 2)
	h.app.openCodeFile("large.txt", 0)
	select {
	case <-started:
	case <-time.After(4 * time.Second):
		t.Fatal("the large preview read did not start")
	}
	h.app.openCodeFile("current.txt", 0)
	current := waitForCodeDocument(t, h, "current.txt")
	close(release)
	h.waitFor(t, "the oversized preview to be evicted", func() bool {
		return h.app.code.documents["large.txt"] == nil
	})
	if h.app.activeCodeDocument() != current || len(h.app.code.cachedPreviews) != 0 {
		t.Fatal("the detached read changed the active editor or stayed in the cache")
	}
}

// Opening a file puts its editor in the pane before the asynchronous read.
// Filling that same State when the read finishes never replaces the pane.
func TestCodeDocumentKeepsItsEditorWhileLoading(t *testing.T) {
	stubCodeWorkspace(t, map[string]string{"main.go": "package main\n"})
	started := make(chan struct{}, 1)
	release := make(chan struct{})
	readWorkingFile = func(string) ([]byte, error) {
		started <- struct{}{}
		<-release
		return []byte("package main\n"), nil
	}
	h := menuTestApp(t)
	openCodePageForTest(t, h, 1)
	h.app.openCodeFile("main.go", 0)
	document := h.app.activeCodeDocument()
	if document == nil || document.state == nil || document.state.Buffer == nil {
		t.Fatal("opening a file did not create its editor synchronously")
	}
	h.refresh()
	if _, ok := h.tester.Find(tr("Code editor")); !ok || h.tester.HasText(tr("Loading file…")) {
		t.Fatalf("the file read replaced the editor with a loading pane: %q", h.texts())
	}
	<-started
	close(release)
	h.waitFor(t, "the file contents", func() bool { return !document.loading })
	h.refresh()
	if h.app.activeCodeDocument().state != document.state || document.state.Buffer.String() != "package main\n" {
		t.Fatalf("the read did not fill the same editor: state=%p text=%q", document.state, document.state.Buffer.String())
	}
}

func TestCodePageInitiallyHasNoSelectedFile(t *testing.T) {
	stubCodeWorkspace(t, map[string]string{
		".editorconfig":  "root = true\n",
		".gitattributes": "* text=auto\n",
	})
	h := menuTestApp(t)
	openCodePageForTest(t, h, 2)
	if h.app.code.selectedRow != -1 || h.app.code.selectedSource != -1 {
		t.Fatalf("the initial explorer selected row %d from source %d", h.app.code.selectedRow, h.app.code.selectedSource)
	}
	if h.app.code.active != "" || len(h.app.code.tabs) != 0 {
		t.Fatalf("the initial Editor opened %q with tabs %v", h.app.code.active, h.app.code.tabs)
	}
}

func TestCodePageOpensFiltersAndClosesPersistentTabs(t *testing.T) {
	written := stubCodeWorkspace(t, map[string]string{
		"main.go":              "package main\n",
		"internal/app/edit.go": "package app\n// editor\n",
	})
	h := menuTestApp(t)
	openCodePageForTest(t, h, 2)
	if !h.tester.HasText("main.go") || !h.tester.HasText("internal/app") || h.tester.HasText("edit.go") {
		t.Fatalf("the explorer does not start with collapsed directories: %q", h.texts())
	}

	h.tester.Key(ui.Cmd, ui.KeyP)
	if !h.tester.Focused("Quick open") {
		t.Fatal("Ctrl+P did not focus Quick open")
	}
	h.tester.Type("iaed")
	h.tester.Key(0, ui.KeyEnter)
	document := waitForCodeDocument(t, h, "internal/app/edit.go")
	if h.app.code.active != document.path || len(h.app.code.tabs) != 1 || h.app.code.preview != document.path {
		t.Fatalf("quick open selected %q with tabs %q", h.app.code.active, h.app.code.tabs)
	}
	document.state.Insert("/* kept */\n")
	h.refresh()
	h.refresh()
	if h.app.code.preview != "" {
		t.Fatalf("editing left %q as a temporary preview tab", h.app.code.preview)
	}
	if len(written) != 0 || !document.state.Buffer.Modified() {
		t.Fatal("typing saved the buffer implicitly")
	}
	h.tester.Key(ui.Cmd, ui.KeyS)
	if got := written[document.path]; !strings.Contains(got, "/* kept */") || document.state.Buffer.Modified() {
		t.Fatalf("explicit save failed: %q", got)
	}

	h.app.openCodeFile("main.go", 0)
	mainDocument := waitForCodeDocument(t, h, "main.go")
	if len(h.app.code.tabs) != 2 || h.app.code.active != "main.go" {
		t.Fatalf("opening a second file lost the tabs: %q", h.app.code.tabs)
	}
	h.app.openCodeFile(document.path, 0)
	h.refresh()
	if h.app.code.documents[document.path] != document || h.app.activeCodeDocument().state != document.state {
		t.Fatal("switching tabs replaced the document's persistent editor state")
	}
	if !strings.Contains(document.state.Buffer.String(), "/* kept */") {
		t.Fatal("switching tabs lost the edited buffer")
	}

	h.app.closeCodeFile(document.path)
	h.refresh()
	if len(h.app.code.tabs) != 1 || h.app.activeCodeDocument() != mainDocument {
		t.Fatalf("closing a tab chose the wrong remaining document: %+v", h.app.code)
	}
}

func TestCodePreviewTabIsReusedUntilDoubleClicked(t *testing.T) {
	stubCodeWorkspace(t, map[string]string{
		"first.go":  "package first\n",
		"second.go": "package second\n",
		"third.go":  "package third\n",
	})
	h := menuTestApp(t)
	openCodePageForTest(t, h, 3)

	if err := h.tester.Click("Open first.go"); err != nil {
		t.Fatal(err)
	}
	waitForCodeDocument(t, h, "first.go")
	first := h.app.code.documents["first.go"]
	if err := h.tester.Click("Open second.go"); err != nil {
		t.Fatal(err)
	}
	waitForCodeDocument(t, h, "second.go")
	if len(h.app.code.tabs) != 1 || h.app.code.tabs[0] != "second.go" || h.app.code.documents["first.go"] != first {
		t.Fatalf("second preview did not replace the first: tabs=%q documents=%v", h.app.code.tabs, h.app.code.documents)
	}
	h.app.openCodeFile("first.go", 0)
	h.refresh()
	if current := h.app.activeCodeDocument(); current != first || current.state != first.state || first.loading {
		t.Fatalf("revisit root=%q path=%q current=%p first=%p cached=%p loading=%v loaded=%v tab=%q", h.app.snapshot.Root, current.path, current, first, h.app.code.documents["first.go"], first.loading, first.loaded, h.app.code.tabs)
	}
	h.app.openCodeFile("second.go", 0)
	waitForCodeDocument(t, h, "second.go")

	// A second quick click on the same row is its double-click and pins it.
	doubleClickAt(t, h.tester, "Open second.go")
	if h.app.code.preview != "" {
		t.Fatalf("double-click left %q as the preview tab", h.app.code.preview)
	}
	if err := h.tester.Click("Open third.go"); err != nil {
		t.Fatal(err)
	}
	waitForCodeDocument(t, h, "third.go")
	if len(h.app.code.tabs) != 2 || h.app.code.tabs[0] != "second.go" || h.app.code.tabs[1] != "third.go" {
		t.Fatalf("opening after pinning produced tabs %q", h.app.code.tabs)
	}

	// The preview tab itself can also be double-clicked to keep it open.
	doubleClickAt(t, h.tester, "Editor tab third.go")
	if h.app.code.preview != "" {
		t.Fatalf("double-clicking the tab left %q as the preview", h.app.code.preview)
	}

	// Double-clicking a kept tab makes it temporary again; the temporary tab
	// there was closes, and the next file replaces this one.
	h.app.openCodeFile("first.go", 0)
	waitForCodeDocument(t, h, "first.go")
	if err := h.tester.Click("Editor tab third.go"); err != nil {
		t.Fatal(err)
	}
	doubleClickAt(t, h.tester, "Editor tab third.go")
	h.refresh()
	if h.app.code.preview != "third.go" || !slices.Equal(h.app.code.tabs, []string{"second.go", "third.go"}) || h.app.code.active != "third.go" {
		t.Fatalf("unpinning left tabs %q, preview %q, showing %q", h.app.code.tabs, h.app.code.preview, h.app.code.active)
	}
	h.app.openCodeFile("first.go", 0)
	waitForCodeDocument(t, h, "first.go")
	if !slices.Equal(h.app.code.tabs, []string{"second.go", "first.go"}) {
		t.Fatalf("the next file produced tabs %q", h.app.code.tabs)
	}
}

func TestCodeWorkspaceSearchOpensTheMatchedLine(t *testing.T) {
	files := map[string]string{
		"main.go":              "package main\n// Needle here\n",
		"internal/app/edit.go": "package app\n// first\n// needle again\n",
	}
	stubCodeWorkspace(t, files)
	root := t.TempDir()
	for path, content := range files {
		name := filepath.Join(root, filepath.FromSlash(path))
		if err := os.MkdirAll(filepath.Dir(name), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(name, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	readWorkingFile = os.ReadFile
	h := menuTestApp(t)
	h.app.snapshot.Root = root
	// An installed gopls would start in the folder and still hold it when the
	// test removes it, which Windows refuses.
	h.app.settings.LanguageServers = map[string]languageServerSettings{"go": {Disabled: true}}
	openCodePageForTest(t, h, 2)
	h.tester.Key(ui.Cmd|ui.Shift, ui.KeyF)
	if !h.tester.Focused("Search in files") {
		t.Fatal("Ctrl+Shift+F did not focus workspace search")
	}
	h.tester.Type("needle")
	h.tester.Key(0, ui.KeyEnter)
	h.waitFor(t, "workspace results", func() bool {
		return !h.app.code.searchRunning && len(h.app.code.searchResults) == 2
	})
	h.refresh()
	if h.app.code.searchSelected != 0 {
		t.Fatalf("the first result is not selected: %d", h.app.code.searchSelected)
	}
	if got := len(h.app.code.searchRows); got != 4 {
		t.Fatalf("two file groups and two matches produced %d rows, want 4", got)
	}
	if err := h.tester.Click("Collapse file results internal/app/edit.go"); err != nil {
		t.Fatalf("collapse a file group: %v; texts=%q", err, h.texts())
	}
	h.refresh()
	if got := len(h.app.code.searchRows); got != 3 {
		t.Fatalf("collapsing one file left %d rows, want 3", got)
	}
	if err := h.tester.Click("Expand file results internal/app/edit.go"); err != nil {
		t.Fatalf("expand a file group: %v; texts=%q", err, h.texts())
	}
	h.refresh()

	// Shallower files rank first, so main.go leads and F3 moves on to edit.go.
	h.press(t, ui.KeyF3)
	waitForCodeDocument(t, h, "internal/app/edit.go")
	if err := h.tester.Click("Open internal/app/edit.go:3:4: // needle again"); err != nil {
		t.Fatalf("click a search match: %v; texts=%q", err, h.texts())
	}
	document := waitForCodeDocument(t, h, "internal/app/edit.go")
	if got := document.state.CursorPos().Line; got != 2 {
		t.Fatalf("search opened line %d, want zero-based line 2", got)
	}
	if got := document.state.CursorPos().Col; got != 9 {
		t.Fatalf("search opened byte column %d, want the match end at zero-based column 9", got)
	}
	selection := document.state.Selection()
	if got := document.state.SelectedText(); got != "needle" {
		t.Fatalf("search selected %q, want the complete match", got)
	}
	if selection.Head-selection.Anchor != len("needle") || selection.Head != document.state.Cursor() {
		t.Fatalf("search selection = %+v, cursor = %d, want a forward match selection with its caret at the end", selection, document.state.Cursor())
	}
	if h.app.code.active != "internal/app/edit.go" {
		t.Fatalf("search opened %q", h.app.code.active)
	}
}

func TestCodeWorkspaceSearchSelectsTheRequestedRepeatedMatch(t *testing.T) {
	h := menuTestApp(t)
	useRealCodeWorkspace(t, h, map[string]string{"source.txt": "needle and needle\n"})
	h.app.code.searchQuery = "needle"
	h.app.focusCodeSearch()
	h.app.beginCodeSearch()
	h.waitFor(t, "both same-line matches", func() bool {
		return !h.app.code.searchRunning && len(h.app.code.searchResults) == 2
	})
	h.refresh()

	if err := h.tester.Click("Open source.txt:1:12: needle and needle"); err != nil {
		t.Fatalf("click the second same-line match: %v; texts=%q", err, h.texts())
	}
	document := waitForCodeDocument(t, h, "source.txt")
	if got := document.state.SelectedText(); got != "needle" {
		t.Fatalf("second match selected %q", got)
	}
	if got := document.state.CursorPos(); got.Line != 0 || got.Col != len("needle and needle") {
		t.Fatalf("second match cursor = %+v, want the second match's end", got)
	}
	if start := document.state.Selection().Anchor; start != len("needle and ") {
		t.Fatalf("second match starts at byte %d, want %d", start, len("needle and "))
	}

	if err := h.tester.Click("Open source.txt:1:1: needle and needle"); err != nil {
		t.Fatalf("click the first same-line match: %v; texts=%q", err, h.texts())
	}
	if got := document.state.SelectedText(); got != "needle" {
		t.Fatalf("first match selected %q", got)
	}
	selection := document.state.Selection()
	if selection.Anchor != 0 || selection.Head != len("needle") || document.state.CursorPos().Col != len("needle") {
		t.Fatalf("first match selection = %+v, cursor = %+v", selection, document.state.CursorPos())
	}
}

func TestCodeSearchEmptyStateShowsHelpfulGuidance(t *testing.T) {
	h := menuTestApp(t)
	useRealCodeWorkspace(t, h, map[string]string{"nested/workspace/main.go": "package main\n"})
	if !h.app.openCodeWorkspaceFolder("nested/workspace") {
		t.Fatal("the workspace folder was rejected")
	}
	h.app.code.sidebar = codeSidebarSearch
	h.refresh()

	for _, text := range []string{
		"Search your workspace",
		"Type to find text across files. Use the options above to refine your search.",
	} {
		if !h.tester.HasText(text) {
			t.Fatalf("the search empty state is missing guidance %q: %q", text, h.texts())
		}
	}
	if _, found := h.tester.Find("External"); found {
		t.Fatal("the search empty state still shows the External action")
	}
}

// The search backend is an implementation detail: the UI must not badge it,
// even when the backend changes mid-session. The state is still tracked so a
// fresh search never inherits a stale backend.
func TestCodeSearchBackendStaysInternalAndSurfacesNoBadges(t *testing.T) {
	badgeTexts := []string{
		"Flit", "Go scanner", "Build index", "Update index",
		"Search powered by", "Search index", "at a time",
	}
	h := menuTestApp(t)
	assertNoBadges := func(stage string) {
		t.Helper()
		for _, text := range badgeTexts {
			if _, found := h.tester.Find(text); found {
				t.Fatalf("%s exposed the backend detail %q", stage, text)
			}
			if h.tester.HasText(text) {
				t.Fatalf("%s exposed the backend detail %q in %q", stage, text, h.texts())
			}
		}
	}

	useRealCodeWorkspace(t, h, map[string]string{"source.txt": "needle\n"})
	h.app.code.sidebar = codeSidebarSearch
	h.app.code.searchQuery = "needle"
	h.app.beginCodeSearch()
	h.waitFor(t, "the first search", func() bool { return !h.app.code.searchRunning })
	h.refresh()
	if h.app.code.searchBackend != flit.BackendScan {
		t.Fatalf("search backend = %v, want Go", h.app.code.searchBackend)
	}
	assertNoBadges("the first search")

	h.app.beginCodeSearch()
	if h.app.code.searchBackend != flit.BackendNone {
		t.Fatal("a new search retained the previous search's backend")
	}
	h.waitFor(t, "the native fallback search", func() bool { return !h.app.code.searchRunning })
	h.refresh()
	if h.app.code.searchBackend != flit.BackendScan {
		t.Fatalf("fallback backend = %v, want Go", h.app.code.searchBackend)
	}
	assertNoBadges("the native fallback search")

	h.app.code.searchQuery = ""
	h.app.beginCodeSearch()
	h.refresh()
	if h.app.code.searchBackend != flit.BackendNone {
		t.Fatal("clearing the query retained the backend state")
	}
	assertNoBadges("the cleared search")
}

func TestCodeSearchDebouncesTypingAndClearsOptionsWhenEmptied(t *testing.T) {
	originalSchedule := scheduleCodeSearch
	t.Cleanup(func() { scheduleCodeSearch = originalSchedule })
	var timers []func()
	var delays []time.Duration
	scheduleCodeSearch = func(delay time.Duration, run func()) {
		delays = append(delays, delay)
		timers = append(timers, run)
	}

	h := menuTestApp(t)
	useRealCodeWorkspace(t, h, map[string]string{
		"first.txt":  "needle\n",
		"second.txt": "Needle\n",
	})
	h.tester.Key(ui.Cmd|ui.Shift, ui.KeyF)
	h.tester.Type("wrong")
	h.refresh()
	h.tester.Key(ui.Cmd, ui.KeyA)
	h.tester.Type("needle")
	h.refresh()
	if len(timers) != 2 || len(delays) != 2 || delays[0] != codeSearchDebounceDelay || delays[1] != codeSearchDebounceDelay {
		t.Fatalf("debounce scheduling = %d timers with delays %v", len(timers), delays)
	}
	if h.app.code.searchSubmitted != "" || h.app.code.searchRunning {
		t.Fatal("typing started a search before the debounce elapsed")
	}

	// A callback from superseded input must neither search the newer query
	// early nor repaint a window whose state it leaves untouched.
	repaint := true
	h.app.updateChanged = func(fn func() bool) {
		h.app.update(func() { repaint = fn() })
	}
	timers[0]()
	h.updates.waitForUpdate(t)
	if repaint {
		t.Fatal("a stale debounce callback repainted the window")
	}
	if h.app.code.searchSubmitted != "" || h.app.code.searchRunning {
		t.Fatal("a stale debounce callback started a search")
	}
	timers[1]()
	h.updates.waitForUpdate(t)
	h.waitFor(t, "the debounced repository search", func() bool {
		return !h.app.code.searchRunning && len(h.app.code.searchResults) == 2
	})

	h.app.code.searchCaseSensitive = true
	h.app.code.searchWholeWord = true
	h.app.code.searchRegularExpr = true
	h.app.code.searchInclude = "*.go"
	h.app.code.searchExclude = "vendor"
	h.app.code.searchFiltersOpen = true
	if err := h.tester.Click("Search in files"); err != nil {
		t.Fatal(err)
	}
	h.tester.Key(ui.Cmd, ui.KeyA)
	h.tester.Key(0, ui.KeyBackspace)
	h.refresh()
	if h.app.code.searchQuery != "" || h.app.code.searchSubmitted != "" || h.app.code.searchRunning || len(h.app.code.searchResults) != 0 {
		t.Fatal("clearing the query did not immediately clear the submitted search")
	}
	if h.app.code.searchCaseSensitive || h.app.code.searchWholeWord || h.app.code.searchRegularExpr || h.app.code.searchFiltersOpen ||
		h.app.code.searchInclude != "" || h.app.code.searchExclude != "" {
		t.Fatal("clearing the query left search options highlighted or active")
	}
}

func TestCodeSearchHidesBackendsAndExposesVSCodeReplaceControls(t *testing.T) {
	h := menuTestApp(t)
	useRealCodeWorkspace(t, h, map[string]string{"match.txt": "Needle needle\n"})
	h.tester.Key(ui.Cmd|ui.Shift, ui.KeyF)
	h.refresh()
	for _, implementationDetail := range []string{"Build index", "Update index", "Delete search index", "500 at a time", "Flit"} {
		if _, found := h.tester.Find(implementationDetail); found || h.tester.HasText(implementationDetail) {
			t.Fatalf("search exposes implementation detail %q: %q", implementationDetail, h.texts())
		}
	}
	if _, found := h.tester.Find("Replace All"); found {
		t.Fatal("replace controls are visible before the user expands them")
	}
	h.app.code.searchFiltersOpen = true
	h.tester.Key(ui.Cmd|ui.Shift, ui.KeyH)
	h.refresh()
	if !h.app.code.searchReplaceOpen {
		t.Fatal("the replace shortcut did not expand replacement")
	}
	if _, found := h.tester.Find("Replace in files"); !found {
		t.Fatal("the replace input is missing")
	}
	searchBox, searchOK := h.tester.Find("Search in files")
	includeBox, includeOK := h.tester.Find("Files to include")
	excludeBox, excludeOK := h.tester.Find("Files to exclude")
	replaceBox, replaceOK := h.tester.Find("Replace in files")
	replaceAll, replaceAllOK := h.tester.Find("Replace All")
	if !searchOK || !includeOK || !excludeOK || !replaceOK || !replaceAllOK {
		t.Fatal("the expanded search, filter, and replace controls are incomplete")
	}
	if includeBox.Y < searchBox.Y+searchBox.H || excludeBox.Y < includeBox.Y+includeBox.H ||
		replaceBox.Y < excludeBox.Y+excludeBox.H {
		t.Fatalf("search inputs are not ordered Search, include, exclude, replace: search=%+v include=%+v exclude=%+v replace=%+v",
			searchBox, includeBox, excludeBox, replaceBox)
	}
	if replaceBox.X <= searchBox.X {
		t.Fatalf("the replace field has no leading action icon: search=%+v replace=%+v", searchBox, replaceBox)
	}
	if replaceBox.Y < searchBox.Y+searchBox.H {
		t.Fatalf("replace overlaps the search row: search=%+v replace=%+v", searchBox, replaceBox)
	}
	if replaceAll.W > 34 || replaceAll.H > 26 {
		t.Fatalf("Replace All is still a variable-width text button: %+v", replaceAll)
	}
	if _, found := h.tester.Find("Run search"); found {
		t.Fatal("expanding replacement restored the removed find button")
	}
	if _, found := h.tester.Find("Preserve case"); !found {
		t.Fatal("preserve case is missing")
	}
	if err := h.tester.Click("Preserve case"); err != nil {
		t.Fatal(err)
	}
	if !h.app.code.searchPreserveCase {
		t.Fatal("preserve case did not toggle")
	}
}

func TestCodeSearchIconButtonsExplanatoryTooltips(t *testing.T) {
	h := menuTestApp(t)
	useRealCodeWorkspace(t, h, map[string]string{"source.txt": "needle\n"})
	h.app.code.searchQuery = "needle"
	h.app.beginCodeSearch()
	h.waitFor(t, "the search before tooltip checks", func() bool { return !h.app.code.searchRunning })
	h.app.focusCodeReplace()
	h.refresh()

	assertTooltip := func(t *testing.T, label, tooltip string) {
		t.Helper()
		// Removing the previous hover also hides its tooltip, making the
		// before/after comparison specific to this control.
		h.tester.MoveTo(ui.Point{X: 0, Y: 0})
		h.refresh()
		target, found := h.tester.Find(label)
		if !found {
			t.Fatalf("missing search control %q", label)
		}
		countTip := func() int {
			count := 0
			for _, text := range h.texts() {
				if text == tooltip {
					count++
				}
			}
			return count
		}
		before := countTip()
		h.tester.MoveTo(ui.Point{X: target.X + target.W/2, Y: target.Y + target.H/2})
		h.tester.Advance(650 * time.Millisecond)
		h.refresh()
		if after := countTip(); after <= before {
			t.Fatalf("%q did not reveal tooltip %q: %q", label, tooltip, h.texts())
		}
	}

	for _, control := range []struct {
		label, tooltip string
	}{
		{"Toggle replace", "Show or hide replace"},
		{"Match case", "Match case"},
		{"Match whole word", "Match whole word"},
		{"Use regular expression", "Use regular expression"},
		{"File filters", "Show or hide include and exclude globs"},
		{"Preserve case", "Preserve case"},
		{"Replace All", "Replace all matches in the selected files"},
		{"Clear", "Clear"},
	} {
		t.Run(control.label, func(t *testing.T) {
			assertTooltip(t, control.label, control.tooltip)
		})
	}

	t.Run("Replace All while disabled", func(t *testing.T) {
		// An edited query no longer matches the submitted search, which
		// disables Replace All until the query is submitted again.
		h.tester.Click("Search in files")
		h.tester.Type(" later edit")
		h.refresh()
		if h.app.code.searchQuery == h.app.code.searchSubmitted {
			t.Fatal("the test did not put Replace All into its disabled state")
		}
		assertTooltip(t, "Replace All", "Replace all matches in the selected files")
		_ = h.tester.Click("Replace All")
		h.refresh()
		if h.app.confirm != nil || h.app.code.searchReplaceRunning {
			t.Fatal("showing the disabled tooltip enabled replacement")
		}
	})
}

func TestCodeSearchCompletesAllResultsWithoutScrolling(t *testing.T) {
	originalRun := runCodeSearch
	t.Cleanup(func() { runCodeSearch = originalRun })
	runCodeSearch = func(_ context.Context, _ string, _ []string, _ flit.Options, limit int) ([]flit.Match, flit.Backend, error) {
		count := min(750, limit)
		matches := make([]flit.Match, count)
		for i := range matches {
			matches[i] = flit.Match{Path: fmt.Sprintf("file-%04d.txt", i), Line: 1, Column: 1, Text: "needle"}
		}
		return matches, flit.BackendScan, nil
	}

	h := menuTestApp(t)
	useRealCodeWorkspace(t, h, map[string]string{"needle.txt": "needle\n"})
	h.tester.Key(ui.Cmd|ui.Shift, ui.KeyF)
	h.tester.Type("needle")
	h.tester.Key(0, ui.KeyEnter)
	h.waitFor(t, "the first search page", func() bool {
		return len(h.app.code.searchResults) >= flit.PageSize
	})
	h.waitFor(t, "the complete search without scrolling", func() bool {
		return !h.app.code.searchRunning && len(h.app.code.searchResults) == 750
	})
	if h.app.code.searchHasMore || !h.tester.HasText("750 matches in 750 files") {
		t.Fatalf("the completed search did not publish its full count: results=%d hasMore=%v texts=%v",
			len(h.app.code.searchResults), h.app.code.searchHasMore, h.tester.Texts())
	}
}

func TestCodeSearchCompletesInOneFollowUpScanAndPreservesVisibleState(t *testing.T) {
	originalRun := runCodeSearch
	t.Cleanup(func() { runCodeSearch = originalRun })
	limits := make(chan int, 2)
	runCodeSearch = func(_ context.Context, _ string, _ []string, _ flit.Options, limit int) ([]flit.Match, flit.Backend, error) {
		limits <- limit
		count := min(750, limit)
		matches := make([]flit.Match, count)
		for i := range matches {
			matches[i] = flit.Match{Path: fmt.Sprintf("file-%04d.txt", i), Line: 1, Column: 1, Text: "needle"}
		}
		return matches, flit.BackendScan, nil
	}

	h := menuTestApp(t)
	useRealCodeWorkspace(t, h, map[string]string{"needle.txt": "needle\n"})
	h.tester.Key(ui.Cmd|ui.Shift, ui.KeyF)
	h.tester.Type("needle")
	h.tester.Key(0, ui.KeyEnter)
	h.waitFor(t, "the visible first search page", func() bool {
		return h.app.code.searchLoadingMore && len(h.app.code.searchResults) == flit.PageSize
	})
	if got := <-limits; got != flit.PageSize {
		t.Fatalf("initial result limit = %d, want %d", got, flit.PageSize)
	}
	if !h.tester.HasText("500+ matches in 500+ files") {
		t.Fatalf("the partial counts are not identified as lower bounds: %v", h.tester.Texts())
	}
	h.app.code.searchSelected = 42
	h.app.toggleCodeSearchFile("file-0001.txt")

	// Completion requires no scrolling and performs one full scan, not a third
	// scan at a still larger page cap.
	h.waitFor(t, "the completed search", func() bool {
		return !h.app.code.searchRunning && len(h.app.code.searchResults) == 750
	})
	if got := <-limits; got != flit.AllResults {
		t.Fatalf("follow-up result limit = %d, want %d", got, flit.AllResults)
	}
	select {
	case got := <-limits:
		t.Fatalf("completion unexpectedly triggered another scan with limit %d", got)
	default:
	}
	if h.app.code.searchSelected != 42 || !h.app.code.searchCollapsed["file-0001.txt"] {
		t.Fatal("completing the search reset the visible selection or folding")
	}
	for _, row := range h.app.code.searchRows {
		if row.path == "file-0001.txt" && !row.isFile() {
			t.Fatalf("completion repainted the stale expanded rows after the user collapsed file-0001.txt")
		}
	}
	if h.app.code.searchHasMore || !h.tester.HasText("750 matches in 750 files") {
		t.Fatal("the completed search did not publish its exact full count")
	}
}

func TestCodeSearchCompletionReachesFilesBeyondMatchHeavyFiles(t *testing.T) {
	h := menuTestApp(t)
	useRealCodeWorkspace(t, h, map[string]string{
		"a-heavy.txt": strings.Repeat("needle\n", 1000),
		"z-light.txt": "needle\n",
	})
	h.tester.Key(ui.Cmd|ui.Shift, ui.KeyF)
	h.tester.Type("needle")
	h.tester.Key(0, ui.KeyEnter)
	h.waitFor(t, "the completed search", func() bool {
		return !h.app.code.searchRunning && len(h.app.code.searchResults) == 1001
	})
	paths := make(map[string]bool)
	for _, match := range h.app.code.searchResults {
		paths[match.Path] = true
	}
	if !paths["z-light.txt"] {
		t.Fatalf("loading more returned %d matches but still omitted the later matching file; paths = %v", len(h.app.code.searchResults), paths)
	}
	foundRow := false
	for _, row := range h.app.code.searchRows {
		foundRow = foundRow || row.path == "z-light.txt"
	}
	if !foundRow {
		t.Fatal("the refreshed result list does not include the newly discovered file")
	}
}

func TestCodeSearchCompletionKeepsResultsAndClearCancels(t *testing.T) {
	originalRun := runCodeSearch
	t.Cleanup(func() { runCodeSearch = originalRun })
	started := make(chan struct{})
	cancelled := make(chan struct{})
	runCodeSearch = func(ctx context.Context, _ string, _ []string, _ flit.Options, limit int) ([]flit.Match, flit.Backend, error) {
		if limit == flit.PageSize {
			matches := make([]flit.Match, flit.PageSize)
			for i := range matches {
				matches[i] = flit.Match{Path: fmt.Sprintf("file-%04d.txt", i), Line: 1, Column: 1, Text: "needle"}
			}
			return matches, flit.BackendScan, nil
		}
		close(started)
		<-ctx.Done()
		close(cancelled)
		return nil, flit.BackendNone, ctx.Err()
	}

	h := menuTestApp(t)
	useRealCodeWorkspace(t, h, map[string]string{"needle.txt": "needle\n"})
	h.tester.Key(ui.Cmd|ui.Shift, ui.KeyF)
	h.tester.Type("needle")
	h.tester.Key(0, ui.KeyEnter)
	h.waitFor(t, "the visible first search page", func() bool {
		return h.app.code.searchLoadingMore && len(h.app.code.searchResults) == flit.PageSize
	})
	select {
	case <-started:
	case <-time.After(2 * time.Second):
		t.Fatal("the completing search did not start")
	}
	h.refresh()
	if len(h.app.code.searchResults) != flit.PageSize || !h.app.code.searchLoadingMore || !h.tester.HasText("500+ matches in 500+ files") {
		t.Fatal("completing the search discarded the visible results")
	}
	if h.tester.HasText("Searching files…") {
		t.Fatal("loading another page replaced the result list with the initial-search spinner")
	}

	if err := h.tester.Click("Clear"); err != nil {
		t.Fatal(err)
	}
	select {
	case <-cancelled:
	case <-time.After(2 * time.Second):
		t.Fatal("clearing the query did not cancel the next-page search")
	}
	h.updates.waitForUpdate(t)
	h.refresh()
	if h.app.code.searchRunning || h.app.code.searchLoadingMore || h.app.code.searchHasMore || len(h.app.code.searchResults) != 0 {
		t.Fatalf("the cancelled reload left search state behind: running=%v loadingMore=%v hasMore=%v results=%d",
			h.app.code.searchRunning, h.app.code.searchLoadingMore, h.app.code.searchHasMore, len(h.app.code.searchResults))
	}
}

func TestCodeSearchEditingCancelsActiveWorkAndStartsLatestQuery(t *testing.T) {
	originalRun, originalSchedule := runCodeSearch, scheduleCodeSearch
	t.Cleanup(func() {
		runCodeSearch = originalRun
		scheduleCodeSearch = originalSchedule
	})
	started := make(chan string, 4)
	cancelled := make(chan string, 4)
	runCodeSearch = func(ctx context.Context, _ string, _ []string, options flit.Options, _ int) ([]flit.Match, flit.Backend, error) {
		started <- options.Query
		if strings.HasPrefix(options.Query, "old") {
			<-ctx.Done()
			cancelled <- options.Query
			return nil, flit.BackendNone, ctx.Err()
		}
		return []flit.Match{{Path: "fresh.txt", Line: 1, Column: 1, Text: "fresh"}}, flit.BackendScan, nil
	}
	var timers []func()
	scheduleCodeSearch = func(_ time.Duration, run func()) {
		timers = append(timers, run)
	}
	waitSignal := func(signals <-chan string, want, action string) {
		t.Helper()
		select {
		case got := <-signals:
			if got != want {
				t.Fatalf("%s signal = %q, want %q", action, got, want)
			}
		case <-time.After(2 * time.Second):
			t.Fatalf("timed out waiting for %s %q", action, want)
		}
	}

	h := menuTestApp(t)
	useRealCodeWorkspace(t, h, map[string]string{"fresh.txt": "fresh\n"})
	h.tester.Key(ui.Cmd|ui.Shift, ui.KeyF)
	h.tester.Type("old")
	h.refresh()
	timers[0]()
	h.updates.waitForUpdate(t)
	waitSignal(started, "old", "starting")
	repaint := true
	h.app.updateChanged = func(fn func() bool) {
		h.app.update(func() { repaint = fn() })
	}

	if err := h.tester.Click("Clear"); err != nil {
		t.Fatal(err)
	}
	if h.app.code.searchRunning || h.app.code.searchQuery != "" || h.app.code.searchSubmitted != "" || h.tester.HasText("Searching files…") {
		t.Fatalf("Clear left the old search active: running=%v query=%q submitted=%q texts=%q",
			h.app.code.searchRunning, h.app.code.searchQuery, h.app.code.searchSubmitted, h.texts())
	}
	waitSignal(cancelled, "old", "cancellation")
	h.updates.waitForUpdate(t)
	if repaint {
		t.Fatal("a cancelled search repainted the window")
	}

	h.tester.Type("old-again")
	h.refresh()
	timers[1]()
	h.updates.waitForUpdate(t)
	waitSignal(started, "old-again", "starting")
	repaint = true
	h.tester.Key(ui.Cmd, ui.KeyA)
	h.tester.Type("fresh")
	h.refresh()
	if h.app.code.searchRunning || len(timers) != 3 {
		t.Fatalf("replacement text did not immediately stop the old search and schedule the new one: running=%v timers=%d",
			h.app.code.searchRunning, len(timers))
	}
	waitSignal(cancelled, "old-again", "cancellation")
	h.updates.waitForUpdate(t)
	if repaint {
		t.Fatal("a superseded search repainted the window")
	}
	timers[2]()
	h.updates.waitForUpdate(t)
	waitSignal(started, "fresh", "starting")
	h.waitFor(t, "the replacement query", func() bool {
		return !h.app.code.searchRunning && len(h.app.code.searchResults) == 1 && h.app.code.searchSubmitted == "fresh"
	})
}

func TestCodeSearchClearCancelsNativeFileScan(t *testing.T) {
	originalRead := flit.ReadFile
	t.Cleanup(func() { flit.ReadFile = originalRead })
	started := make(chan struct{})
	var firstRead sync.Once
	readPaths := make(chan string, 64)
	flit.ReadFile = func(ctx context.Context, filename string) ([]byte, bool) {
		readPaths <- filename
		firstRead.Do(func() { close(started) })
		<-ctx.Done()
		return nil, false
	}

	h := menuTestApp(t)
	files := map[string]string{}
	for i := range 50 {
		files[fmt.Sprintf("file%02d.txt", i)] = "needle\n"
	}
	useRealCodeWorkspace(t, h, files)
	h.tester.Key(ui.Cmd|ui.Shift, ui.KeyF)
	h.tester.Type("needle")
	h.tester.Key(0, ui.KeyEnter)
	select {
	case <-started:
	case <-time.After(2 * time.Second):
		t.Fatal("the native search did not reach its first file")
	}
	// Give every worker of the parallel scan time to block in its first read.
	time.Sleep(200 * time.Millisecond)

	if err := h.tester.Click("Clear"); err != nil {
		t.Fatal(err)
	}
	h.updates.waitForUpdate(t)
	h.refresh()
	if got, most := len(readPaths), min(runtime.GOMAXPROCS(0), 8); got < 1 || got > most {
		t.Fatalf("clearing the query allowed the native scan to read %d files, want at most the %d workers", got, most)
	}
	if h.app.code.searchRunning || h.app.code.searchCancel != nil || h.app.code.searchSubmitted != "" || len(h.app.code.searchResults) != 0 {
		t.Fatalf("the cancelled native search retained work or results: running=%v cancel=%v submitted=%q results=%d",
			h.app.code.searchRunning, h.app.code.searchCancel != nil, h.app.code.searchSubmitted, len(h.app.code.searchResults))
	}
}

func TestCodeSearchOptionButtonsResubmitWithImmutableOptions(t *testing.T) {
	h := menuTestApp(t)
	useRealCodeWorkspace(t, h, map[string]string{
		"first.txt":  "needle needlefish\n",
		"second.txt": "Needle\n",
	})
	h.tester.Key(ui.Cmd|ui.Shift, ui.KeyF)
	h.tester.Type("needle")
	h.tester.Key(0, ui.KeyEnter)
	h.waitFor(t, "the initial case-insensitive search", func() bool {
		return !h.app.code.searchRunning && len(h.app.code.searchResults) == 3
	})
	h.refresh()
	if !h.tester.HasText("3 matches in 2 files") {
		t.Fatalf("search summary does not include its distinct file count: %q", h.texts())
	}

	if err := h.tester.Click("Match case"); err != nil {
		t.Fatal(err)
	}
	h.waitFor(t, "the case-sensitive search", func() bool {
		return !h.app.code.searchRunning && len(h.app.code.searchResults) == 2
	})
	if !h.app.code.searchCaseSensitive || !h.app.code.searchSubmittedOptions.CaseSensitive {
		t.Fatal("Match case did not become part of the submitted search options")
	}
	if err := h.tester.Click("Match whole word"); err != nil {
		t.Fatal(err)
	}
	h.waitFor(t, "the whole-word search", func() bool { return !h.app.code.searchRunning })
	if !h.app.code.searchWholeWord || !h.app.code.searchSubmittedOptions.WholeWord {
		t.Fatal("Match whole word did not become part of the submitted search options")
	}
	if err := h.tester.Click("Use regular expression"); err != nil {
		t.Fatal(err)
	}
	h.waitFor(t, "the regular-expression search", func() bool { return !h.app.code.searchRunning })
	if !h.app.code.searchRegularExpr || !h.app.code.searchSubmittedOptions.RegularExpr {
		t.Fatal("Use regular expression did not become part of the submitted search options")
	}

	theme := &ui.Theme{Warning: s.RGB(250, 204, 21)}
	spans := codeSearchMatchHighlightSpans("before ra_playbook after", flit.Options{
		Query: "ra_(playbook|p)", RegularExpr: true, CaseSensitive: true,
	}, theme)
	if len(spans) != 3 || spans[1].Text != "ra_playbook" || spanPlain(spans[1]) {
		t.Fatalf("variable-length regex highlighting = %+v", spans)
	}
	repeated := codeSearchMatchHighlightSpansAt("needle and needle", flit.Options{
		Query: "needle", CaseSensitive: true,
	}, theme, len("needle and "))
	if len(repeated) != 2 || repeated[0].Text != "needle and " || repeated[1].Text != "needle" || spanPlain(repeated[1]) {
		t.Fatalf("the second same-line occurrence is not highlighted independently: %+v", repeated)
	}
}

func TestCodeSearchCompactScopeAndDisclosedFilters(t *testing.T) {
	h := menuTestApp(t)
	root := useRealCodeWorkspace(t, h, map[string]string{
		"root.txt":              "needle\n",
		"nested/deep/inside.go": "// needle\n",
		"nested/other/skip.go":  "// needle\n",
	})
	h.tester.Key(ui.Cmd|ui.Shift, ui.KeyF)
	h.tester.Type("needle")
	scope, scopeOK := h.tester.Find("Change workspace folder")
	tabs, tabsOK := h.tester.Find("Code sidebar")
	if !scopeOK || !tabsOK || scope.Y+scope.H > tabs.Y {
		t.Fatalf("the compact workspace header is not above Files / Search: scope=%+v tabs=%+v", scope, tabs)
	}
	for _, label := range []string{"Open repository in external editor", "Refresh files", "Collapse file explorer"} {
		control, found := h.tester.Find(label)
		if !found || control.Y+control.H/2 != scope.Y+scope.H/2 {
			t.Fatalf("%s is not pinned to the workspace header: scope=%+v control=%+v found=%v", label, scope, control, found)
		}
	}
	if !slices.Contains(h.texts(), filepath.Base(root)) {
		t.Fatalf("the compact workspace header does not show the repository name %q: %q", filepath.Base(root), h.texts())
	}
	query, queryOK := h.tester.Find("Search in files")
	matchCase, matchCaseOK := h.tester.Find("Match case")
	filters, filtersOK := h.tester.Find("File filters")
	if !queryOK || !matchCaseOK || !filtersOK {
		t.Fatal("the compact search row is missing a control")
	}
	if _, found := h.tester.Find("Run search"); found {
		t.Fatal("the redundant search icon button is still present")
	}
	if matchCase.X != query.X {
		t.Fatalf("the search options are not aligned with the query: query=%+v match=%+v", query, matchCase)
	}
	if matchCase.Y < query.Y+query.H {
		t.Fatalf("the search options overlap the query: query=%+v match=%+v", query, matchCase)
	}
	if filters.Y+filters.H/2 != matchCase.Y+matchCase.H/2 {
		t.Fatalf("the search options are not on one aligned toolbar: match=%+v filters=%+v", matchCase, filters)
	}
	if matchCase.W > 24 || matchCase.H > 24 {
		t.Fatalf("search option buttons did not shrink: match=%+v", matchCase)
	}
	if _, found := h.tester.Find("Files to include"); found {
		t.Fatal("advanced file filters consume space before they are requested")
	}
	// Enter explicitly runs the query; typing retains its debounced automatic
	// search, so no separate find button is needed.
	h.tester.Key(0, ui.KeyEnter)
	h.refresh()
	h.waitFor(t, "the initial repository search", func() bool {
		return !h.app.code.searchRunning && len(h.app.code.searchResults) == 3
	})
	h.refresh()
	if err := h.tester.Click("Change workspace folder"); err != nil {
		t.Fatal(err)
	}
	h.refresh()
	if _, found := h.tester.Find("Workspace folder"); !found || !h.app.code.workspaceFormOpen {
		t.Fatal("clicking the workspace path did not open its editor dialog")
	}
	h.tester.Type("nested/deep/")
	h.refresh()
	if h.app.code.searchFolder != "" || len(h.app.code.searchResults) != 3 {
		t.Fatalf("an unsubmitted folder draft changed the workspace: folder=%q results=%d",
			h.app.code.searchFolder, len(h.app.code.searchResults))
	}
	h.tester.Key(0, ui.KeyEnter)
	h.waitFor(t, "the deep-folder search", func() bool {
		return !h.app.code.searchRunning && len(h.app.code.searchResults) == 1
	})
	if got := h.app.code.searchFolder; got != "nested/deep" {
		t.Fatalf("normalized search folder = %q", got)
	}
	if h.app.code.workspaceFormOpen {
		t.Fatal("the workspace dialog stayed open after a valid submission")
	}
	if got := h.app.code.searchResults[0].Path; got != "nested/deep/inside.go" {
		t.Fatalf("deep-folder search returned %q", got)
	}
	if h.app.code.searchSubmittedOptions.Include != "" {
		t.Fatal("the independent folder path leaked into the include glob")
	}
	if got := h.app.code.visiblePaths; !slices.Equal(got, []string{"nested/deep/inside.go"}) {
		t.Fatalf("the Explorer did not adopt the opened workspace folder: %q", got)
	}
	for _, row := range h.app.code.rows {
		if row.path == "nested" || row.path == "root.txt" || row.path == "nested/other" || row.path == "nested/other/skip.go" {
			t.Fatalf("the Explorer still shows an ancestor or outside path: %+v", row)
		}
	}
	h.refresh()
	if err := h.tester.Click("Change workspace folder"); err != nil {
		t.Fatal(err)
	}
	h.refresh()
	h.tester.Key(ui.Cmd, ui.KeyA)
	h.tester.Key(0, ui.KeyBackspace)
	h.tester.Key(0, ui.KeyEnter)
	h.waitFor(t, "the restored repository search", func() bool {
		return !h.app.code.searchRunning && len(h.app.code.searchResults) == 3
	})
	h.refresh()
	if err := h.tester.Click("File filters"); err != nil {
		t.Fatal(err)
	}
	h.refresh()
	if _, found := h.tester.Find("Files to include"); !found {
		t.Fatal("the filter disclosure did not reveal Files to include")
	}
	if _, found := h.tester.Find("Replace All"); found {
		t.Fatal("replace exposed itself without the user's disclosure")
	}

	h.tester.Click("Change workspace folder")
	h.refresh()
	h.tester.Type("../outside")
	h.tester.Key(0, ui.KeyEnter)
	h.refresh()
	if h.app.code.searchRunning || h.app.code.searchError == "" || h.app.code.searchFolder != "" || len(h.app.code.searchResults) != 3 {
		t.Fatalf("an outside-folder draft was not rejected: running=%v error=%q folder=%q results=%d",
			h.app.code.searchRunning, h.app.code.searchError, h.app.code.searchFolder, len(h.app.code.searchResults))
	}
	if !h.app.code.workspaceFormOpen || !h.tester.HasText("Workspace folder must stay inside the repository") {
		t.Fatal("the workspace dialog did not preserve and explain the invalid draft")
	}
	h.tester.Key(0, ui.KeyEscape)
	h.refresh()
	if h.app.code.workspaceFormOpen || h.app.code.searchFolderDraft != h.app.code.searchFolder {
		t.Fatal("Escape did not close the dialog and restore the committed workspace")
	}
}

func TestCodeCheckoutRefreshesFilesDocumentsAndSearchWithoutDiscardingEdits(t *testing.T) {
	h := menuTestApp(t)
	root := useRealCodeWorkspace(t, h, map[string]string{
		"main.go":  "package main // old branch\n",
		"dirty.go": "package dirty // needle old\n",
		"old.go":   "package old\n",
	})
	clean := openRealCodeDocument(t, h, "main.go")
	dirty := openRealCodeDocument(t, h, "dirty.go")
	dirty.state.Insert("// unsaved editor text\n")
	oldTabs := append([]string(nil), h.app.code.tabs...)
	h.app.code.searchQuery = "needle"
	h.app.beginCodeSearch()
	h.waitFor(t, "the old-branch search", func() bool {
		return !h.app.code.searchRunning && len(h.app.code.searchResults) == 1
	})

	writeCodeTestFile(t, root, "main.go", "package main // new branch\n")
	writeCodeTestFile(t, root, "feature.go", "package feature // needle new\n")
	if err := os.Remove(filepath.Join(root, "old.go")); err != nil {
		t.Fatal(err)
	}
	oldSnapshot := h.app.snapshot
	newSnapshot := oldSnapshot
	newSnapshot.Branch, newSnapshot.Head = "feature", "new-head"
	h.app.snapshot = newSnapshot
	if !h.app.refreshCodeAfterCheckout(oldSnapshot, newSnapshot) {
		t.Fatal("the branch change did not trigger Code reconciliation")
	}
	h.waitFor(t, "the new branch's complete Editor state", func() bool {
		return h.app.code.filesLoaded && !h.app.code.filesLoading && len(h.app.code.files) == 3 &&
			clean.state != nil && strings.Contains(clean.state.Buffer.String(), "new branch") &&
			!h.app.code.searchRunning && len(h.app.code.searchResults) == 2
	})
	searchedPaths := []string{h.app.code.searchResults[0].Path, h.app.code.searchResults[1].Path}
	slices.Sort(searchedPaths)
	if !slices.Equal(searchedPaths, []string{"dirty.go", "feature.go"}) {
		t.Fatalf("search used stale paths or contents: %q", searchedPaths)
	}
	if got := dirty.state.Buffer.String(); !strings.Contains(got, "unsaved editor text") || !dirty.state.Buffer.Modified() {
		t.Fatalf("checkout changed the dirty buffer: %q", got)
	}
	if dirty.branchNotice == "" {
		t.Fatal("the retained dirty buffer has no previous-branch warning")
	}
	if h.app.code.active != "dirty.go" || !slices.Equal(h.app.code.tabs, oldTabs) {
		t.Fatalf("checkout changed active tab or tabs: active=%q tabs=%q, want %q", h.app.code.active, h.app.code.tabs, oldTabs)
	}
	h.app.saveCodeDocument(dirty)
	if dirty.branchNotice != "" || dirty.state.Buffer.Modified() {
		t.Fatal("explicitly saving retained edits did not accept them on the new branch")
	}
}

func TestCodeClearingFileFilterRevealsTheOpenDocument(t *testing.T) {
	h := menuTestApp(t)
	useRealCodeWorkspace(t, h, map[string]string{
		"CM_VERSION":             "other\n",
		"nested/deep/edge.tsx":   "export const edge = true\n",
		"nested/deep/other.tsx":  "export const other = true\n",
		"nested/deep/hidden.tsx": "export const hidden = true\n",
	})
	document := openRealCodeDocument(t, h, "nested/deep/edge.tsx")
	if document == nil {
		t.Fatal("the active document did not open")
	}

	// Leave another file selected and the active document's folders folded, as
	// happens after browsing a large repository before using Quick open.
	for row, item := range h.app.code.rows {
		if item.path == "CM_VERSION" {
			h.app.selectCodeRow(row)
			break
		}
	}
	for _, directory := range []string{"nested", "nested/deep"} {
		h.app.fileTreeCollapsed[fileTreeCollapseKey(codeFileTreeScope, directory)] = true
	}
	h.app.syncCodeTree()
	h.refresh()

	h.tester.Key(ui.Cmd, ui.KeyP)
	h.tester.Type("CM_VERSION")
	h.refresh()
	if h.app.code.appliedFilter != "CM_VERSION" || h.app.selectedCodePath() != "CM_VERSION" {
		t.Fatalf("filter did not select its visible file: filter=%q selected=%q", h.app.code.appliedFilter, h.app.selectedCodePath())
	}
	h.tester.Key(ui.Cmd, ui.KeyA)
	h.tester.Key(0, ui.KeyBackspace)
	h.refresh()

	if h.app.code.filter != "" || h.app.code.appliedFilter != "" {
		t.Fatalf("clear left filter=%q applied=%q", h.app.code.filter, h.app.code.appliedFilter)
	}
	if got := h.app.selectedCodePath(); got != "nested/deep/edge.tsx" {
		t.Fatalf("clearing Quick open selected %q, want the open document", got)
	}
	for _, directory := range []string{"nested", "nested/deep"} {
		if h.app.fileTreeCollapsed[fileTreeCollapseKey(codeFileTreeScope, directory)] {
			t.Fatalf("clearing Quick open left %q collapsed", directory)
		}
	}
	if h.app.code.selectedRow < 0 || h.app.code.selectedRow >= len(h.app.code.rows) ||
		h.app.code.rows[h.app.code.selectedRow].path != document.path {
		t.Fatal("the open document is not the selected row that paints the active background")
	}
	access, ok := h.tester.AccessNamed("Open nested/deep/edge.tsx")
	if !ok || access.Offscreen {
		t.Fatalf("the selected open document was not revealed: ok=%v access=%+v", ok, access)
	}
	if !h.tester.Focused("Quick open") {
		t.Fatal("revealing the open document stole focus from the empty filter")
	}
}

func TestCodeMarkdownPreviewSplitsAndTracksUnsavedEdits(t *testing.T) {
	h := menuTestApp(t)
	useRealCodeWorkspace(t, h, map[string]string{
		"guide.md": "# Original\n\nA **live preview**.\n",
		"main.go":  "package main\n",
	})
	document := openRealCodeDocument(t, h, "guide.md")
	if err := h.tester.Click("Toggle Markdown preview"); err != nil {
		t.Fatalf("Markdown has no preview toggle: %v; texts=%q", err, h.texts())
	}
	h.refresh()
	if field, ok := h.tester.AccessByRole(ui.RoleTextField, "Markdown preview"); !ok || !field.ReadOnly {
		t.Fatal("the side-by-side preview must be read-only until editing is chosen")
	}
	source, sourceOK := h.tester.Find("Code editor")
	preview, previewOK := h.tester.Find("Markdown preview")
	if !sourceOK || !previewOK || source.W <= 0 || preview.W <= 0 || source.X+source.W > preview.X {
		t.Fatalf("source and preview are not side by side: source=%+v/%v preview=%+v/%v",
			source, sourceOK, preview, previewOK)
	}
	if _, found := h.tester.Find("Undo"); found {
		t.Fatal("the read-only preview offers undo")
	}
	sidePreview := preview
	if err := h.tester.Click("Edit Markdown preview"); err != nil {
		t.Fatalf("the preview has no edit toggle: %v", err)
	}
	h.refresh()
	if _, found := h.tester.Find("Code editor"); found {
		t.Fatal("the source stayed visible while editing in the preview")
	}
	if full, ok := h.tester.Find("Markdown preview"); !ok || full.W <= sidePreview.W {
		t.Fatalf("the preview did not take the full width: %+v (side by side %+v)", full, sidePreview)
	}
	if _, found := h.tester.Find("Edit Markdown preview"); found {
		t.Fatal("the edit button stayed beside the back button")
	}
	if _, found := h.tester.Find("Back to the side-by-side preview"); !found {
		t.Fatal("editing has no back button")
	}
	if !h.app.settings.MarkdownEditing {
		t.Fatal("entering the editor was not remembered")
	}
	if field, ok := h.tester.AccessByRole(ui.RoleTextField, "Markdown preview"); !ok || !strings.Contains(field.Value, "A live preview.") {
		t.Fatalf("the Markdown preview is not rendered: %q", h.texts())
	}

	document.state.Buffer.Set("# Updated\n\nUnsaved **rendered edit**.\n")
	h.refresh()
	if field, ok := h.tester.AccessByRole(ui.RoleTextField, "Markdown preview"); !ok ||
		!strings.Contains(field.Value, "Unsaved rendered edit.") || !document.state.Buffer.Modified() {
		t.Fatalf("the preview did not track the unsaved buffer: modified=%v texts=%q",
			document.state.Buffer.Modified(), h.texts())
	}
	if err := h.tester.Click("Markdown preview"); err != nil {
		t.Fatal(err)
	}
	before := document.state.Buffer.String()
	h.tester.Type("Visual edit")
	after := document.state.Buffer.String()
	if !strings.Contains(after, "Visual edit") || !strings.HasSuffix(after, "\n") {
		t.Fatalf("visual edits did not reach the existing Markdown buffer: %q", after)
	}
	if err := h.tester.Click("Undo"); err != nil {
		t.Fatal(err)
	}
	if got := document.state.Buffer.String(); got != before {
		t.Fatalf("preview undo = %q, want %q", got, before)
	}
	if err := h.tester.Click("Redo"); err != nil {
		t.Fatal(err)
	}
	if got := document.state.Buffer.String(); got != after {
		t.Fatalf("preview redo = %q, want %q", got, after)
	}
	h.tester.Key(ui.Cmd, ui.KeyS)
	data, err := os.ReadFile(filepath.Join(h.app.snapshot.Root, "guide.md"))
	if err != nil || string(data) != document.state.Buffer.String() || document.state.Buffer.Modified() {
		t.Fatalf("the normal save missed the visual edit: saved=%q err=%v modified=%v", data, err, document.state.Buffer.Modified())
	}
	document.readOnly = true
	h.refresh()
	if field, ok := h.tester.AccessByRole(ui.RoleTextField, "Markdown preview"); !ok || !field.ReadOnly {
		t.Fatal("the visual editor must respect read-only files")
	}
	if err := h.tester.Click("Toggle Markdown preview"); err != nil {
		t.Fatal(err)
	}
	h.refresh()
	if _, found := h.tester.Find("Markdown preview"); found {
		t.Fatal("the preview remained visible after its toggle was switched off")
	}

	openRealCodeDocument(t, h, "main.go")
	if _, found := h.tester.Find("Toggle Markdown preview"); found {
		t.Fatal("a non-Markdown document has a Markdown preview toggle")
	}
}

func TestCodeMarkdownPreviewExportsUnsavedSource(t *testing.T) {
	h := menuTestApp(t)
	const original = "# Guide\n\nOriginal text.\n"
	useRealCodeWorkspace(t, h, map[string]string{"guide.md": original})
	document := openRealCodeDocument(t, h, "guide.md")
	if err := h.tester.Click("Toggle Markdown preview"); err != nil {
		t.Fatal(err)
	}
	document.state.Buffer.Set("# Guide\n\nUnsaved __text__.\n\n\n")
	h.refresh()
	choose := func(label string) {
		t.Helper()
		if err := h.tester.Click("Export"); err != nil {
			t.Fatal(err)
		}
		h.requireMenuLabels(t, "Copy", "Download as Markdown", "Download as HTML")
		h.chooseMenuItem(t, label)
	}

	want := document.state.Buffer.String()
	choose("Copy")
	if got := h.tester.Clipboard(); got != want {
		t.Errorf("copied Markdown = %q, want %q", got, want)
	}
	if !containsText(h.texts(), "Copied Markdown") {
		t.Error("copy did not report success")
	}

	document.readOnly = true
	h.refresh()
	dialog := &saveDialog{path: filepath.Join(t.TempDir(), "export.md"), done: make(chan struct{})}
	stubSaveDialog(t, dialog)
	choose("Download as Markdown")
	h.waitFor(t, "the Markdown save notification", func() bool {
		return containsText(h.texts(), "Saved Markdown")
	})
	if got := dialog.opts.DefaultPath; got != "guide.md" {
		t.Errorf("suggested export path = %q, want guide.md", got)
	}
	if data, err := os.ReadFile(dialog.path); err != nil || string(data) != want {
		t.Errorf("downloaded Markdown = %q, err = %v, want %q", data, err, want)
	}
	if data, err := os.ReadFile(filepath.Join(h.app.snapshot.Root, "guide.md")); err != nil || string(data) != original || !document.state.Buffer.Modified() {
		t.Fatalf("export changed the original file or cleared unsaved edits: %q, err = %v", data, err)
	}
}

func TestCodeMarkdownPreviewStaysOnForEveryMarkdownFile(t *testing.T) {
	h := menuTestApp(t)
	useRealCodeWorkspace(t, h, map[string]string{
		"one.md":  "# First\n",
		"two.md":  "# Second\n",
		"main.go": "package main\n",
	})
	openRealCodeDocument(t, h, "one.md")
	if err := h.tester.Click("Toggle Markdown preview"); err != nil {
		t.Fatal(err)
	}
	h.refresh()
	openRealCodeDocument(t, h, "main.go")
	h.refresh()
	if _, found := h.tester.Find("Markdown preview"); found {
		t.Fatal("a non-Markdown file shows the Markdown preview")
	}
	openRealCodeDocument(t, h, "two.md")
	h.refresh()
	if _, found := h.tester.Find("Markdown preview"); !found {
		t.Fatal("the preview did not stay on for the next Markdown file")
	}
}

func TestCodeLanguageServersUseAnIconWithAHoverStatusList(t *testing.T) {
	h := menuTestApp(t)
	useRealCodeWorkspace(t, h, map[string]string{
		"src/edge.tsx":   "export const edge = true\n",
		"src/styles.css": ":root { color: green; }\n",
	})
	// Install neither processes nor prompts in this view test; the two running
	// connections below model servers that already exist in the background.
	for _, id := range []string{"go", "typescript", "css", "tailwind", "eslint", "oxlint"} {
		h.app.settings.LanguageServers[id] = languageServerSettings{Disabled: true}
	}
	openRealCodeDocument(t, h, "src/edge.tsx")
	openRealCodeDocument(t, h, "src/styles.css")
	openRealCodeDocument(t, h, "src/edge.tsx")
	for _, id := range []string{"typescript", "css"} {
		h.app.settings.LanguageServers[id] = languageServerSettings{}
		profile, _ := languageServerProfileByID(id)
		h.app.lsp.additional[id] = &managedLanguageServer{
			profile: profile, connection: newFakeLanguageServerConnection(), documents: make(map[string]uint64),
		}
	}
	h.refresh()

	if h.tester.HasText("TypeScript Language Server") || h.tester.HasText("VS Code CSS Language Server") {
		t.Fatalf("language-server names still occupy the editor toolbar: %q", h.texts())
	}
	button, ok := h.tester.Find("Language servers")
	if !ok {
		t.Fatalf("the compact language-server status button is missing: %q", h.texts())
	}
	h.tester.MoveTo(ui.Point{X: button.X + button.W/2, Y: button.Y + button.H/2})
	h.refresh()
	for _, label := range []string{"TypeScript Language Server", "VS Code CSS Language Server", "Running"} {
		if !h.tester.HasText(label) {
			t.Errorf("the hover panel does not show %q: %q", label, h.texts())
		}
	}
	h.tester.Key(0, ui.KeyEscape)
	h.refresh()
	if h.tester.HasText("TypeScript Language Server") || h.app.code.languageServersOpen {
		t.Fatal("Escape did not close the language-server status panel")
	}
}

func TestCodeLanguageServerShowsAnalysisProgressBesideTheIcon(t *testing.T) {
	h := menuTestApp(t)
	useRealCodeWorkspace(t, h, map[string]string{"src/main.rs": "fn main() {}\n"})
	for _, profile := range languageServerProfiles {
		h.app.settings.LanguageServers[profile.ID] = languageServerSettings{Disabled: true}
	}
	openRealCodeDocument(t, h, "src/main.rs")

	profile, _ := languageServerProfileByID("rust")
	server := &managedLanguageServer{
		profile: profile, connection: newFakeLanguageServerConnection(), sequence: 7,
		documents: make(map[string]uint64),
	}
	h.app.settings.LanguageServers["rust"] = languageServerSettings{}
	h.app.lsp.additional["rust"] = server
	h.refresh()

	notify := func(method, params string) {
		t.Helper()
		h.app.handleManagedLanguageServerNotification(server, 7, method, json.RawMessage(params))
		h.updates.waitForUpdate(t)
		h.refresh()
	}
	notify("$/progress", `{"token":"rust-analyzer","value":{"kind":"begin","title":"Roots Scanned"}}`)
	if !h.tester.HasText("Analyzing…") {
		t.Fatalf("analysis progress is not shown beside the language-server icon: %q", h.texts())
	}
	notify("$/progress", `{"token":"rust-analyzer","value":{"kind":"end"}}`)
	if h.tester.HasText("Analyzing…") {
		t.Fatal("completed analysis remained beside the language-server icon")
	}

	notify("experimental/serverStatus", `{"health":"ok","quiescent":false,"message":"indexing workspace"}`)
	if !h.tester.HasText("Analyzing…") {
		t.Fatal("Rust Analyzer's busy server status is not visible")
	}
	notify("experimental/serverStatus", `{"health":"ok","quiescent":true}`)
	if h.tester.HasText("Analyzing…") {
		t.Fatal("Rust Analyzer's quiescent status still looks busy")
	}

	notify("experimental/serverStatus", `{"health":"error","quiescent":true,"message":"workspace load failed"}`)
	if server.error != "workspace load failed" {
		t.Fatalf("Rust Analyzer's unhealthy status was lost: %q", server.error)
	}
	notify("experimental/serverStatus", `{"health":"ok","quiescent":true}`)
	if server.error != "" {
		t.Fatalf("Rust Analyzer's recovered status kept its old error: %q", server.error)
	}
}

func TestCodeLanguageServerNotificationsRepaintOnlyVisibleChanges(t *testing.T) {
	h := menuTestApp(t)
	h.app.workspaceTab = sectionCode
	profile, _ := languageServerProfileByID("rust")
	server := &managedLanguageServer{profile: profile, sequence: 7, connection: newFakeLanguageServerConnection()}
	h.app.lsp.additional = map[string]*managedLanguageServer{profile.ID: server}
	repaint := false
	h.app.updateChanged = func(fn func() bool) {
		h.app.update(func() { repaint = fn() })
	}
	notify := func(wantRepaint bool, sequence uint64, method, params string) {
		t.Helper()
		repaint = !wantRepaint
		h.app.handleManagedLanguageServerNotification(server, sequence, method, json.RawMessage(params))
		h.updates.waitForUpdate(t)
		if repaint != wantRepaint {
			t.Fatalf("%s %s repaint = %v, want %v", method, params, repaint, wantRepaint)
		}
	}

	begin := `{"token":"rust-analyzer","value":{"kind":"begin","title":"Roots Scanned"}}`
	notify(true, 7, "$/progress", begin)
	notify(false, 7, "$/progress", begin)
	notify(false, 7, "$/progress", `{"token":"second-root","value":{"kind":"begin","title":"More roots"}}`)
	notify(false, 7, "$/progress", `{"token":"second-root","value":{"kind":"end"}}`)
	notify(false, 6, "$/progress", `{"token":"obsolete","value":{"kind":"begin"}}`)

	busy := `{"health":"ok","quiescent":false,"message":"indexing workspace"}`
	notify(true, 7, "experimental/serverStatus", busy)
	notify(false, 7, "experimental/serverStatus", busy)
	// The progress token ends, but the busy server keeps the same visible
	// Analyzing state, so there is no frame to request.
	notify(false, 7, "$/progress", `{"token":"rust-analyzer","value":{"kind":"end"}}`)
	notify(false, 7, "$/progress", `{"token":"rust-analyzer","value":{"kind":"end"}}`)

	h.app.workspaceTab = sectionChanges
	notify(false, 7, "experimental/serverStatus", `{"health":"ok","quiescent":true}`)
	h.app.workspaceTab = sectionCode
	notify(false, 7, "experimental/serverStatus", `{"health":"ok","quiescent":true}`)
	unhealthy := `{"health":"error","quiescent":true,"message":"workspace load failed"}`
	notify(true, 7, "experimental/serverStatus", unhealthy)
	notify(false, 7, "experimental/serverStatus", unhealthy)
	notify(true, 7, "experimental/serverStatus", `{"health":"ok","quiescent":true}`)

	// Workspace errors produce a global toast even when Code is hidden, but
	// duplicate and stale copies of that notification remain no-ops.
	h.app.workspaceTab = sectionChanges
	workspaceError := `{"type":1,"message":"errors loading workspace"}`
	notify(true, 7, "window/showMessage", workspaceError)
	notify(false, 7, "window/showMessage", workspaceError)
	notify(false, 6, "window/showMessage", workspaceError)
}

func TestCodeLanguageServerOffersDownloadInsteadOfErrorWhenMissing(t *testing.T) {
	originalLookPath := languageServerLookPath
	t.Cleanup(func() { languageServerLookPath = originalLookPath })
	languageServerLookPath = func(string) (string, error) { return "", exec.ErrNotFound }

	h := menuTestApp(t)
	useRealCodeWorkspace(t, h, map[string]string{"src/main.tsx": "export const app = true\n"})
	for _, profile := range languageServerProfiles {
		h.app.settings.LanguageServers[profile.ID] = languageServerSettings{Disabled: true}
	}
	openRealCodeDocument(t, h, "src/main.tsx")
	profile, _ := languageServerProfileByID("tailwind")
	h.app.settings.LanguageServers["tailwind"] = languageServerSettings{}
	h.app.lsp.additional["tailwind"] = &managedLanguageServer{profile: profile, missing: true}
	h.refresh()

	button, found := h.tester.Find("Language servers")
	if !found {
		t.Fatal("the missing language server has no status button")
	}
	h.tester.MoveTo(ui.Point{X: button.X + button.W/2, Y: button.Y + button.H/2})
	h.refresh()
	_, hasError := h.tester.Find("Error")
	// The Download button is all that says so.
	if h.tester.HasText("Download required") || hasError {
		t.Fatalf("missing language server is not presented as downloadable: %q", h.texts())
	}
	if _, found := h.tester.Find("Download Tailwind CSS Language Server"); !found {
		t.Fatalf("missing language server has no direct download action: %q", h.texts())
	}
}

func TestCodeSearchHighlightSpansMarkTheMatchedSourceText(t *testing.T) {
	theme := &ui.Theme{Warning: s.RGB(250, 204, 21)}
	spans := codeSearchHighlightSpans("before Needle after", "needle", false, theme)
	if len(spans) != 3 || spans[0].Text != "before " || spans[1].Text != "Needle" || spans[2].Text != " after" {
		t.Fatalf("unexpected highlighted spans: %+v", spans)
	}
	if spanPlain(spans[1]) {
		t.Fatal("the matched text has no background highlight")
	}

	// Unicode simple folding may change a match's UTF-8 byte length. Highlight
	// the full source rune, not a prefix calculated from the query's bytes.
	spans = codeSearchHighlightSpans("a ſ b", "s", false, theme)
	if len(spans) != 3 || spans[1].Text != "ſ" {
		t.Fatalf("Unicode case folding highlighted the wrong bytes: %+v", spans)
	}
	if spans = codeSearchHighlightSpans("Needle", "needle", true, theme); len(spans) != 1 || !spanPlain(spans[0]) {
		t.Fatalf("a case-sensitive mismatch was highlighted: %+v", spans)
	}
}

func TestBuiltInEditorRevealsAFileAfterTheCodeIndexLoads(t *testing.T) {
	files := map[string]string{
		"main.go":              "package main\n",
		"internal/app/edit.go": "package app\n",
	}
	stubCodeWorkspace(t, files)
	started := make(chan struct{})
	release := make(chan struct{})
	released := false
	defer func() {
		if !released {
			close(release)
		}
	}()
	listCodeFiles = func(string) ([]string, error) {
		close(started)
		<-release
		return []string{"internal/app/edit.go", "main.go"}, nil
	}
	h := menuTestApp(t)
	h.app.setSectionVisible(sectionCode, false)
	h.app.code.filter = "does-not-match"
	h.app.workspacePaneCollapsed[sectionCode] = true
	h.app.fileTreeCollapsed = make(map[string]bool)
	h.app.fileTreeCollapsed[fileTreeCollapseKey(codeFileTreeScope, "internal")] = true
	h.app.fileTreeCollapsed[fileTreeCollapseKey(codeFileTreeScope, "internal/app")] = true

	h.app.openBuiltInEditor("/work/project/internal/app/edit.go", 0)
	select {
	case <-started:
	case <-time.After(5 * time.Second):
		t.Fatal("the Code file index did not start")
	}
	if h.app.code.pendingReveal != "internal/app/edit.go" {
		t.Fatalf("pending reveal = %q", h.app.code.pendingReveal)
	}
	close(release)
	released = true
	h.waitFor(t, "the delayed explorer reveal", func() bool {
		return h.app.code.filesLoaded && h.app.code.pendingReveal == "" &&
			h.app.selectedCodePath() == "internal/app/edit.go"
	})
	if h.app.workspaceTab != sectionCode || !h.app.sectionVisible(sectionCode) {
		t.Fatal("Built-in did not make Code the active, visible section")
	}
	if h.app.code.filter != "" || h.app.workspacePaneCollapsed[sectionCode] {
		t.Fatal("the old explorer filter or collapsed pane still hides the file")
	}
	for _, directory := range []string{"internal", "internal/app"} {
		if h.app.fileTreeCollapsed[fileTreeCollapseKey(codeFileTreeScope, directory)] {
			t.Fatalf("parent %q stayed collapsed", directory)
		}
	}
}

func TestCodePageRetainsDocumentsAcrossSectionsAndRejectsStaleReads(t *testing.T) {
	stubCodeWorkspace(t, map[string]string{"main.go": "package main\n"})
	h := menuTestApp(t)
	openCodePageForTest(t, h, 1)
	h.app.openCodeFile("main.go", 0)
	document := waitForCodeDocument(t, h, "main.go")
	h.app.setWorkspaceTab(sectionChanges)
	h.refresh()
	h.app.setWorkspaceTab(sectionCode)
	h.refresh()
	if h.app.code.documents["main.go"] != document || h.app.activeCodeDocument() != document {
		t.Fatal("switching workspace sections discarded the Code document")
	}

	originalRead := readWorkingFile
	started := make(chan struct{})
	release := make(chan struct{})
	finished := make(chan struct{})
	readWorkingFile = func(string) ([]byte, error) {
		close(started)
		<-release
		close(finished)
		return []byte("stale"), nil
	}
	document.state = nil
	repaint := true
	published := make(chan struct{}, 1)
	h.app.updateChanged = func(fn func() bool) {
		h.app.update(func() { repaint = fn() })
		select {
		case published <- struct{}{}:
		default:
		}
	}
	h.app.requestCodeDocument(document)
	select {
	case <-started:
	case <-time.After(5 * time.Second):
		t.Fatal("the replacement read did not start")
	}
	h.app.resetCode()
	close(release)
	select {
	case <-finished:
	case <-time.After(5 * time.Second):
		t.Fatal("the released stale read did not finish")
	}
	select {
	case <-published:
	case <-time.After(5 * time.Second):
		t.Fatal("the stale read did not publish its completion")
	}
	// The target callback is now queued even if an older blame notification
	// supplied the wake-up that waitForUpdate consumes.
	h.updates.waitForUpdate(t)
	if len(h.app.code.documents) != 0 || h.app.code.active != "" {
		t.Fatal("a read from the old repository repopulated reset Code state")
	}
	if repaint {
		t.Fatal("a stale document read repainted the window")
	}
	readWorkingFile = originalRead
}

func TestCodeLargeTreeIsReusedAcrossStableFrames(t *testing.T) {
	files := make(map[string]string, 1500)
	for directory := range 50 {
		for file := range 30 {
			files[fmt.Sprintf("src/dir%02d/file%03d.go", directory, file)] = "package src\n"
		}
	}
	stubCodeWorkspace(t, files)
	h := menuTestApp(t)
	openCodePageForTest(t, h, 1500)
	if len(h.app.code.rows) != 1 {
		t.Fatalf("initial folders are not collapsed: %d rows", len(h.app.code.rows))
	}
	h.app.setAllFileTreeDirectories(codeFileTreeScope, h.app.code.files, false)
	h.app.syncCodeTree()
	h.refresh()
	if len(h.app.code.rows) != 1551 {
		t.Fatalf("expanded tree has %d rows", len(h.app.code.rows))
	}
	rows := h.app.code.rows
	for range 3 {
		h.refresh()
	}
	if len(h.app.code.rows) != len(rows) || &h.app.code.rows[0] != &rows[0] {
		t.Fatal("stable frames rebuilt and re-sorted the large explorer tree")
	}

	if err := h.tester.Click("Collapse directory src"); err != nil {
		t.Fatal(err)
	}
	h.refresh()
	if len(h.app.code.rows) != 1 || h.app.code.rows[0].path != "src" {
		t.Fatalf("folding did not rebuild the large tree: %+v", h.app.code.rows)
	}
	if err := h.tester.Click("Expand directory src"); err != nil {
		t.Fatal(err)
	}
	h.refresh()
	if len(h.app.code.rows) != 1551 {
		t.Fatalf("expanding restored %d rows, want 1,551", len(h.app.code.rows))
	}
	rows = h.app.code.rows
	h.app.code.filter = "dir49/file029"
	h.refresh()
	if len(h.app.code.rows) != 1 || h.app.code.rows[0].path != "src/dir49/file029.go" {
		t.Fatalf("Quick open did not show the fzf-ranked file directly: %+v", h.app.code.rows)
	}
	if &h.app.code.rows[0] == &rows[0] {
		t.Fatal("a filter change reused stale large-tree rows")
	}
}

func TestCodePageRetainsTwentyIndependentTabBuffers(t *testing.T) {
	files := make(map[string]string, 20)
	for index := range 20 {
		files[fmt.Sprintf("src/file%02d.go", index)] = "package src\n"
	}
	stubCodeWorkspace(t, files)
	h := menuTestApp(t)
	openCodePageForTest(t, h, 20)
	documents := make(map[string]*codeDocument, 20)
	for index := range 20 {
		name := fmt.Sprintf("src/file%02d.go", index)
		h.app.openCodeFile(name, 0)
		documents[name] = waitForCodeDocument(t, h, name)
		documents[name].state.Insert(fmt.Sprintf("// independent buffer %02d\n", index))
	}
	h.refresh()
	if len(h.app.code.tabs) != 20 || len(h.app.code.documents) != 20 {
		t.Fatalf("20 open files produced tabs=%d documents=%d", len(h.app.code.tabs), len(h.app.code.documents))
	}
	for index := range 20 {
		name := fmt.Sprintf("src/file%02d.go", index)
		document := h.app.code.documents[name]
		if document != documents[name] || document.state != documents[name].state {
			t.Fatalf("tab %q replaced its persistent editor state", name)
		}
		if want := fmt.Sprintf("// independent buffer %02d\n", index); !strings.Contains(document.state.Buffer.String(), want) {
			t.Fatalf("tab %q contains %q, missing %q", name, document.state.Buffer.String(), want)
		}
	}
	h.app.openCodeFile("src/file07.go", 0)
	h.refresh()
	if h.app.activeCodeDocument() != documents["src/file07.go"] {
		t.Fatal("switching among 20 tabs did not retain the selected document")
	}
}

func BenchmarkBuildCodeTree1500Files(b *testing.B) {
	paths := make([]string, 0, 1500)
	for directory := range 50 {
		for file := range 30 {
			paths = append(paths, fmt.Sprintf("src/dir%02d/file%03d.go", directory, file))
		}
	}
	b.ReportAllocs()
	for b.Loop() {
		_ = buildFileTreeRowsWithDirectories(paths, nil, true, nil, codeFileTreeScope)
	}
}

func TestCodePageReportsBinaryAndUnreadableFiles(t *testing.T) {
	stubCodeWorkspace(t, map[string]string{
		"picture.png": string(testPNG(t, 9, 6, color.RGBA{B: 255, A: 255})),
		"blob.bin":    "before\x00after",
		"broken.go":   "package broken\n",
	})
	h := menuTestApp(t)
	openCodePageForTest(t, h, 3)
	h.app.openCodeFile("picture.png", 0)
	h.waitFor(t, "the image preview", func() bool {
		document := h.app.code.documents["picture.png"]
		return document != nil && !document.loading && document.imagePreview != nil
	})
	h.refresh()
	if !h.tester.HasText("9 × 6") || !h.tester.HasText("This file is binary and cannot be edited here.") {
		t.Fatalf("the image preview is missing its dimensions or read-only explanation: %q", h.texts())
	}

	h.app.openCodeFile("blob.bin", 0)
	h.waitFor(t, "the binary check", func() bool {
		document := h.app.code.documents["blob.bin"]
		return document != nil && !document.loading && document.binary
	})
	h.refresh()
	if !h.tester.HasText("This file is binary") {
		t.Fatalf("the binary file has no explanation: %q", h.texts())
	}

	originalRead := readWorkingFile
	readWorkingFile = func(string) ([]byte, error) { return nil, errors.New("permission denied") }
	h.app.openCodeFile("broken.go", 0)
	h.waitFor(t, "the failed read", func() bool {
		document := h.app.code.documents["broken.go"]
		return document != nil && !document.loading && document.loadError != ""
	})
	h.refresh()
	if !h.tester.HasText("The file could not be read.") || !h.tester.HasText("permission denied") {
		t.Fatalf("the read error is not shown: %q", h.texts())
	}
	readWorkingFile = originalRead
}

func TestCodeMarkdownEditingCarriesToNextMarkdownFiles(t *testing.T) {
	h := menuTestApp(t)
	useRealCodeWorkspace(t, h, map[string]string{
		"one.md": "# First\n",
		"two.md": "# Second\n",
	})
	openRealCodeDocument(t, h, "one.md")
	if err := h.tester.Click("Toggle Markdown preview"); err != nil {
		t.Fatal(err)
	}
	h.refresh()
	if err := h.tester.Click("Edit Markdown preview"); err != nil {
		t.Fatal(err)
	}
	h.refresh()

	openRealCodeDocument(t, h, "two.md")
	h.refresh()
	if _, found := h.tester.Find("Code editor"); found {
		t.Fatal("the next Markdown file did not open straight into the full-width editor")
	}
	if field, ok := h.tester.AccessByRole(ui.RoleTextField, "Markdown preview"); !ok || field.ReadOnly {
		t.Fatal("the next Markdown file's preview is not editable")
	}
	if err := h.tester.Click("Back to the side-by-side preview"); err != nil {
		t.Fatal(err)
	}
	h.refresh()
	if _, found := h.tester.Find("Code editor"); !found {
		t.Fatal("back did not restore the source")
	}
	openRealCodeDocument(t, h, "one.md")
	h.refresh()
	if _, found := h.tester.Find("Code editor"); !found {
		t.Fatal("leaving the editor did not carry to the other Markdown files")
	}
}

func TestCodeMarkdownEditorDoesNotSlideWhenTheFileChanges(t *testing.T) {
	h := menuTestApp(t)
	useRealCodeWorkspace(t, h, map[string]string{
		"one.md": "# First\n",
		"two.md": "# Second\n",
	})
	openRealCodeDocument(t, h, "one.md")
	if err := h.tester.Click("Toggle Markdown preview"); err != nil {
		t.Fatal(err)
	}
	h.refresh()
	if err := h.tester.Click("Edit Markdown preview"); err != nil {
		t.Fatal(err)
	}
	h.refresh()

	paneCollapseDuration = 200 * time.Millisecond
	t.Cleanup(func() { paneCollapseDuration = 0 })
	openRealCodeDocument(t, h, "two.md")
	h.refresh()
	if _, found := h.tester.Find("Code editor"); found {
		t.Fatal("the source slid back in when the file changed")
	}
}

func TestMarkdownLocalLinksOpenAsCodeTabs(t *testing.T) {
	h := menuTestApp(t)
	root := useRealCodeWorkspace(t, h, map[string]string{
		"docs/guide.md":     "# Guide\n",
		"docs/sibling.md":   "# Sibling\n",
		"src/basics/one.rs": "fn main() {}\n",
	})
	openRealCodeDocument(t, h, "docs/guide.md")
	base := filepath.Join(root, "docs")
	open := h.app.openMarkdownLocalLink(base)

	open("sibling.md") // beside the document
	waitForCodeDocument(t, h, "docs/sibling.md")
	open("src/basics/one.rs") // from the repository root, as READMEs name files
	document := waitForCodeDocument(t, h, "src/basics/one.rs")
	if h.app.activeCodeDocument() != document {
		t.Fatal("the linked file is not the active tab")
	}
	if len(h.app.code.documents) < 3 {
		t.Fatalf("links did not open their own tabs: %d open", len(h.app.code.documents))
	}
}

// Files dropped on the Markdown preview are copied beside the document and
// named in its source by relative links: they reach the file, and so the diff.
func TestCodeMarkdownDroppedFilesReachTheSource(t *testing.T) {
	for _, c := range []struct {
		name string
		set  *mdeditor.ImageSettings
	}{
		{"after the dialog", nil},
		{"copied without asking", &mdeditor.ImageSettings{CopyDropped: true, Folder: "assets", NameByContent: true, AddWithoutAsking: true}},
		{"left where they are", &mdeditor.ImageSettings{AddWithoutAsking: true}},
		// Asked each time, the dialog offers what was chosen before.
		{"left where they are after the dialog", &mdeditor.ImageSettings{}},
	} {
		t.Run(c.name, func(t *testing.T) {
			testCodeMarkdownDroppedFiles(t, c.set)
		})
	}
}

func testCodeMarkdownDroppedFiles(t *testing.T, settings *mdeditor.ImageSettings) {
	h := menuTestApp(t)
	h.app.settings.MarkdownImages = settings
	copied := settings == nil || settings.CopyDropped
	root := useRealCodeWorkspace(t, h, map[string]string{"docs/guide.md": "# Guide\n\nText.\n"})
	document := openRealCodeDocument(t, h, "docs/guide.md")
	h.tester.Click("Toggle Markdown preview")
	h.refresh()
	h.tester.Click("Edit Markdown preview")
	h.refresh()
	// The caret is where the user last clicked: below the text, which is where
	// a drop ends up with the caret in an empty paragraph under what it adds.
	h.tester.Click("Markdown preview")
	h.refresh()

	outside := t.TempDir()
	var png8 bytes.Buffer
	if err := png.Encode(&png8, image.NewRGBA(image.Rect(0, 0, 8, 8))); err != nil {
		t.Fatal(err)
	}
	picture := filepath.Join(outside, "shot.png")
	note := filepath.Join(outside, "notes.txt")
	if err := os.WriteFile(picture, png8.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(note, []byte("hello"), 0o644); err != nil {
		t.Fatal(err)
	}
	preview, ok := h.tester.Find("Markdown preview")
	if !ok {
		t.Fatal("the Markdown preview is not shown")
	}
	if !h.tester.DropFiles(ui.Point{X: preview.X + preview.W/2, Y: preview.Y + preview.H/2}, picture, note) {
		t.Fatal("the preview did not take the dropped files")
	}
	settle := func() {
		for range 30 {
			time.Sleep(20 * time.Millisecond)
			h.refresh()
		}
	}
	settle()
	if settings == nil || !settings.AddWithoutAsking {
		h.tester.Click("Add")
		settle()
	}

	// Copies are announced; files left where they are are not. The notice comes
	// from the goroutine that copied, as a queued update.
	for len(h.updates.done) > 0 {
		h.updates.waitForUpdate(t)
	}
	h.refresh()
	h.refresh()
	if said := h.tester.HasText("Files added"); said != copied {
		t.Errorf("announced the copy = %v, want %v: %q", said, copied, h.tester.Texts())
	}

	got := document.state.Buffer.String()
	if strings.Contains(got, "<p></p>") {
		t.Errorf("the editor's empty paragraph below the files reached the source:\n%s", got)
	}
	links := []string{"![shot](", "[notes.txt]("}
	if copied {
		links = []string{"![shot](assets/shot.png)", "[notes.txt](assets/notes.txt)"}
	}
	for _, link := range links {
		if !strings.Contains(got, link) {
			t.Errorf("the source has no %s:\n%s", link, got)
		}
	}
	for _, name := range []string{"shot.png", "notes.txt"} {
		_, err := os.Stat(filepath.Join(root, "docs", "assets", name))
		if copied && err != nil {
			t.Errorf("%s was not copied beside the document: %v", name, err)
		}
		if !copied && err == nil {
			t.Errorf("%s was copied although the files were to stay where they are", name)
		}
	}
}

func TestCodeExplorerContextMenuHighlightsRow(t *testing.T) {
	stubCodeWorkspace(t, map[string]string{"alpha.txt": "a", "src/beta.txt": "b"})
	h := menuTestApp(t)
	openCodePageForTest(t, h, 2)
	for _, label := range []string{"Open alpha.txt", "Collapse directory src"} {
		if _, ok := h.tester.Find(label); !ok && label == "Collapse directory src" {
			label = "Expand directory src"
		}
		row, ok := h.tester.Find(label)
		if !ok {
			t.Fatalf("missing %s: %v", label, h.texts())
		}
		pixel := func() color.RGBA { h.refresh(); return h.tester.Image().RGBAAt(int(row.X+4), int(row.Y+row.H/2)) }
		before := pixel()
		if err := h.tester.RightClick(label); err != nil {
			t.Fatal(err)
		}
		h.tester.MoveTo(ui.Point{X: row.X + row.W + 20, Y: row.Y + row.H})
		during := pixel()
		h.tester.Key(0, ui.KeyEscape)
		after := pixel()
		if during == before || during == after {
			t.Errorf("%s background before=%v during=%v after=%v", label, before, during, after)
		}
	}
}

func TestCodeSearchWithoutAnIndexExplainsInsteadOfSearching(t *testing.T) {
	originalRead := flit.ReadFile
	t.Cleanup(func() { flit.ReadFile = originalRead })
	reads := 0
	flit.ReadFile = func(ctx context.Context, filename string) ([]byte, bool) {
		reads++
		return originalRead(ctx, filename)
	}
	h := menuTestApp(t)
	useRealCodeWorkspace(t, h, map[string]string{"source.txt": "needle\n"})
	codeSearchRequiresIndex = true
	h.app.code.searchIndex.status = flit.StatusMissing
	h.app.code.searchQuery = "needle"
	h.app.beginCodeSearch()
	h.waitFor(t, "the refused search", func() bool { return !h.app.code.searchRunning })
	if reads != 0 || len(h.app.code.searchResults) != 0 {
		t.Fatalf("search without an index read %d files and returned %d matches", reads, len(h.app.code.searchResults))
	}
	if h.app.code.searchError != "" || !strings.Contains(h.app.code.searchNotice, "index") {
		t.Fatalf("search error = %q, notice = %q; want a calm explanation about the index", h.app.code.searchError, h.app.code.searchNotice)
	}
}
