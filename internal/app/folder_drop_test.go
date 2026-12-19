package app

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

func waitForTabReady(t *testing.T, tester *ui.Tester, updated *updates, a *app) {
	t.Helper()
	for range 25 {
		tester.Frame()
		if a.state == stateReady && !a.repositoryDetailsLoading && len(updated.done) == 0 {
			return
		}
		if a.state == stateError {
			t.Fatalf("tab %q failed to open: %s", a.path, a.errMessage)
		}
		updated.waitForUpdate(t)
	}
	t.Fatalf("tab %q did not become ready (state=%v)", a.path, a.state)
}

func TestShellFileDropOnHomeOpensNewTab(t *testing.T) {
	parent := t.TempDir()
	runGitIn(t, parent, "init", "--initial-branch=main", "repo-one")
	runGitIn(t, parent, "init", "--initial-branch=main", "repo-two")
	repoOne := filepath.Join(parent, "repo-one")
	repoTwo := filepath.Join(parent, "repo-two")
	plainFile := filepath.Join(parent, "readme.txt")
	if err := os.WriteFile(plainFile, []byte("hello"), 0o644); err != nil {
		t.Fatal(err)
	}

	s := newShell(repository.Opener{})
	updated := newUpdates()
	s.update = updated.update
	s.postMain = updated.update
	s.invalidate = func() {}
	t.Cleanup(s.shutdown)

	s.start("")
	tester := ui.NewTester(s.view, 1000, 700)
	t.Cleanup(tester.Close)
	if len(s.tabs) != 1 || !s.tabs[0].isHome() {
		t.Fatalf("expected initial Home tab, got %d tabs", len(s.tabs))
	}

	// Hovering files over the window activates the drop overlay; leaving clears it.
	if !tester.DragFiles(ui.Point{X: 400, Y: 320}) {
		t.Fatal("window did not accept dragged files over Home")
	}
	tester.Frame()
	if !s.fileDragOver || !tester.HasText("Drop a file to open it, or a folder for a new tab") {
		t.Fatalf("drop overlay missing while dragging over window (fileDragOver=%v)", s.fileDragOver)
	}
	tester.DragFilesOut()
	tester.Frame()
	if s.fileDragOver || tester.HasText("Drop a file to open it, or a folder for a new tab") {
		t.Fatalf("drop overlay remained after drag left window (fileDragOver=%v)", s.fileDragOver)
	}

	// Dropping a folder onto Home opens it in a new tab while keeping Home.
	if !tester.DropFiles(ui.Point{X: 400, Y: 320}, repoOne) {
		t.Fatal("window did not handle dropped folder")
	}
	if len(s.tabs) != 2 {
		t.Fatalf("got %d tabs after first drop, want 2 (Home + repo-one)", len(s.tabs))
	}
	if !s.tabs[0].isHome() {
		t.Fatal("Home tab was replaced instead of opening a new tab")
	}
	waitForTabReady(t, tester, updated, s.activeApp())
	if got := repoName(s.activeApp().snapshot.Root); got != "repo-one" {
		t.Fatalf("active tab root = %q, want repo-one", got)
	}

	// Dropping the same folder again switches to it instead of duplicating.
	s.showHome()
	tester.Frame()
	if !tester.DropFiles(ui.Point{X: 400, Y: 320}, repoOne) {
		t.Fatal("window did not handle repeat drop")
	}
	if len(s.tabs) != 2 {
		t.Fatalf("repeat drop created duplicate tab: got %d tabs, want 2", len(s.tabs))
	}
	if got := repoName(s.activeApp().snapshot.Root); got != "repo-one" {
		t.Fatalf("repeat drop active tab = %q, want repo-one", got)
	}

	// Dropping a mix of folder and file opens the folder in another new tab.
	if !tester.DropFiles(ui.Point{X: 400, Y: 320}, plainFile, repoTwo) {
		t.Fatal("window did not handle mixed folder+file drop")
	}
	if len(s.tabs) != 3 {
		t.Fatalf("got %d tabs after mixed drop, want 3", len(s.tabs))
	}
	waitForTabReady(t, tester, updated, s.activeApp())
	if got := repoName(s.activeApp().snapshot.Root); got != "repo-two" {
		t.Fatalf("mixed drop active tab = %q, want repo-two", got)
	}

	// A file dropped on Home opens in an open repository, in its Editor.
	s.showHome()
	tester.Frame()
	if !tester.DropFiles(ui.Point{X: 400, Y: 320}, plainFile) {
		t.Fatal("window did not handle file-only drop")
	}
	tester.Frame()
	a := s.activeApp()
	if len(s.tabs) != 3 || a == nil || a.workspaceTab != sectionCode || a.code.active != externalCodePrefix+plainFile {
		t.Fatalf("the file did not open in the Editor: %d tabs, %+v", len(s.tabs), tester.Texts())
	}
}

// With no repository open, a dropped file opens the folder that holds it and
// then the file, whatever else that folder is.
func TestDroppedFileOpensItsFolderFirst(t *testing.T) {
	folder := t.TempDir()
	file := filepath.Join(folder, "notes.txt")
	if err := os.WriteFile(file, []byte("notes"), 0o600); err != nil {
		t.Fatal(err)
	}
	s := newShell(repository.Opener{})
	updated := newUpdates()
	s.update = updated.update
	s.postMain = updated.update
	s.invalidate = func() {}
	t.Cleanup(s.shutdown)
	s.start("")
	tester := ui.NewTester(s.view, 1000, 700)
	t.Cleanup(tester.Close)
	if !tester.DropFiles(ui.Point{X: 400, Y: 320}, file) {
		t.Fatal("window did not handle the drop")
	}
	a := s.activeApp()
	waitForTabReady(t, tester, updated, a)
	tester.Frame()
	if a.workspaceTab != sectionCode || a.code.active != "notes.txt" {
		t.Fatalf("section %d, open file %q", a.workspaceTab, a.code.active)
	}
	// Only the file was asked for: its folder is not indexed until the user says.
	if !a.codeSearchIndexStopped() || a.code.searchIndex.busy {
		t.Fatalf("the folder of a dropped file is being indexed: %+v", a.code.searchIndex)
	}
}

// A file too large for the editor is not read, and a pipe is not waited on.
func TestEditorRefusesLargeFilesAndPipes(t *testing.T) {
	folder := t.TempDir()
	large := filepath.Join(folder, "huge.log")
	if err := os.WriteFile(large, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	// A sparse file: it takes no room on disk.
	if err := os.Truncate(large, 3_000_000_000); err != nil {
		t.Fatal(err)
	}
	if size, err := editorFileSize(large, editorLimit(large)); err != nil || size != 3_000_000_000 {
		t.Fatalf("size = %d, err = %v", size, err)
	}
	if runtime.GOOS != "windows" {
		if _, err := editorFileSize(os.DevNull, maxEditorTextBytes); err == nil {
			t.Fatal("a device was taken for a file")
		}
	}
	h := &harness{}
	h.app, h.tester, h.updates = realCommandHarness(t)
	h.app.showDroppedFiles([]string{large})
	h.waitFor(t, "the large file's answer", func() bool {
		document := h.app.code.documents[externalCodePrefix+large]
		return document != nil && !document.loading
	})
	h.refresh()
	document := h.app.code.documents[externalCodePrefix+large]
	if document.tooLarge == 0 || document.state.Buffer.LineCount() > 1 || !h.tester.HasText("This file is too large to open here.") {
		t.Fatalf("tooLarge %d, %q", document.tooLarge, h.tester.Texts())
	}
}

func TestEditorLineLimit(t *testing.T) {
	line := strings.Repeat("a", maxEditorLineBytes)
	for content, want := range map[string]bool{
		"":                           false,
		line:                         false,
		line + "\n" + line:           false,
		line + "a":                   true,
		"first\n" + line + "a\nlast": true,
	} {
		if got := hasHugeLine([]byte(content)); got != want {
			t.Errorf("hasHugeLine of %d bytes = %v, want %v", len(content), got, want)
		}
	}
}

// A folder of countless folders and one of countless files are both bounded.
func TestPlainFolderScanIsBounded(t *testing.T) {
	root := t.TempDir()
	for i := range 60 {
		if err := os.MkdirAll(filepath.Join(root, fmt.Sprintf("d%02d", i), "deeper"), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	found, err := scanPlainCodeFolder(root, 5)
	if err != nil || !found.Truncated || len(found.ExtraDirectories) > 25 {
		t.Fatalf("err %v, truncated %v, %d directories", err, found.Truncated, len(found.ExtraDirectories))
	}
	entries, more, err := readDirUpTo(root, 3)
	if err != nil || !more || len(entries) != 3 {
		t.Fatalf("%d entries, more %v, %v", len(entries), more, err)
	}
}

func TestExternalOpenQueueColdLaunchAndRunning(t *testing.T) {
	parent := t.TempDir()
	runGitIn(t, parent, "init", "--initial-branch=main", "dock-one")
	runGitIn(t, parent, "init", "--initial-branch=main", "dock-two")
	dockOne := filepath.Join(parent, "dock-one")
	dockTwo := filepath.Join(parent, "dock-two")

	q := &externalOpenQueue{}
	// Simulate macOS delivering a Dock-dropped folder before the window is ready.
	q.enqueue(dockOne)

	s := newShell(repository.Opener{})
	updated := newUpdates()
	s.update = updated.update
	s.postMain = updated.update
	s.invalidate = func() {}
	t.Cleanup(func() {
		q.detach(s)
		s.shutdown()
	})

	s.start("")
	tester := ui.NewTester(s.view, 1000, 700)
	t.Cleanup(tester.Close)
	if queued := q.attach(s); len(queued) > 0 {
		s.openExternalPaths(queued)
	}
	if len(s.tabs) != 2 {
		t.Fatalf("cold launch Dock drop created %d tabs, want 2", len(s.tabs))
	}
	waitForTabReady(t, tester, updated, s.activeApp())
	if got := repoName(s.activeApp().snapshot.Root); got != "dock-one" {
		t.Fatalf("cold launch active tab = %q, want dock-one", got)
	}

	// Simulate dropping another folder onto the Dock icon while running.
	q.enqueue(dockTwo)
	updated.waitForUpdate(t)
	if len(s.tabs) != 3 {
		t.Fatalf("running Dock drop created %d tabs, want 3", len(s.tabs))
	}
	waitForTabReady(t, tester, updated, s.activeApp())
	if got := repoName(s.activeApp().snapshot.Root); got != "dock-two" {
		t.Fatalf("running Dock drop active tab = %q, want dock-two", got)
	}
}

func TestMacOSBundleDeclaresFolderDropSupport(t *testing.T) {
	_, source, _, _ := runtime.Caller(0)
	root := filepath.Join(filepath.Dir(source), "..", "..")
	data, err := os.ReadFile(filepath.Join(root, "mygo.json"))
	if err != nil {
		t.Fatal(err)
	}
	var config struct {
		MacOS struct {
			InfoPlist struct {
				CFBundleDocumentTypes []struct {
					CFBundleTypeName   string   `json:"CFBundleTypeName"`
					CFBundleTypeRole   string   `json:"CFBundleTypeRole"`
					LSHandlerRank      string   `json:"LSHandlerRank"`
					LSItemContentTypes []string `json:"LSItemContentTypes"`
				} `json:"CFBundleDocumentTypes"`
			} `json:"infoPlist"`
		} `json:"macos"`
	}
	if err := json.Unmarshal(data, &config); err != nil {
		t.Fatal(err)
	}
	found := false
	for _, doc := range config.MacOS.InfoPlist.CFBundleDocumentTypes {
		if slices.Contains(doc.LSItemContentTypes, "public.folder") {
			found = true
			if doc.CFBundleTypeRole != "Viewer" {
				t.Errorf("CFBundleTypeRole = %q, want Viewer", doc.CFBundleTypeRole)
			}
			if doc.LSHandlerRank != "Alternate" {
				t.Errorf("LSHandlerRank = %q, want Alternate", doc.LSHandlerRank)
			}
		}
	}
	if !found {
		t.Fatal("mygo.json macos.infoPlist.CFBundleDocumentTypes does not declare public.folder")
	}
}

// A file dropped anywhere on the Editor, over its text or its tab bar, opens.
func TestDroppingAFileOnTheEditorOpensIt(t *testing.T) {
	root := filepath.Join(t.TempDir(), "repo")
	runGitIn(t, filepath.Dir(root), "init", "--initial-branch=main", "repo")
	inside := filepath.Join(root, "inside.txt")
	outside := filepath.Join(t.TempDir(), "outside.txt")
	for _, path := range []string{inside, outside} {
		if err := os.WriteFile(path, []byte("text\n"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	s := newShell(repository.Opener{})
	updated := newUpdates()
	s.update = updated.update
	s.postMain = updated.update
	s.invalidate = func() {}
	s.start(root)
	tester := ui.NewTester(s.view, 1280, 800)
	t.Cleanup(func() { s.shutdown() })
	waitForTabReady(t, tester, updated, s.activeApp())
	a := s.activeApp()
	a.setWorkspaceTab(sectionCode)
	tester.Frame()

	// Over the empty editor, then over a file's text and over its tab bar.
	for _, at := range []struct {
		point ui.Point
		file  string
		key   string
	}{
		{ui.Point{X: 800, Y: 400}, inside, "inside.txt"},
		{ui.Point{X: 800, Y: 400}, outside, externalCodePrefix + outside},
		{ui.Point{X: 900, Y: 90}, inside, "inside.txt"},
	} {
		if !tester.DropFiles(at.point, at.file) {
			t.Fatalf("the drop of %s was not taken", at.file)
		}
		tester.Frame()
		if a.code.active != at.key || len(s.tabs) != 1 {
			t.Fatalf("after dropping %s: active %q, window tabs %d", at.file, a.code.active, len(s.tabs))
		}
		updated.flushPending()
		tester.Frame()
	}
}
