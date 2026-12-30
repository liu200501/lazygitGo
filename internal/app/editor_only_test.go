package app

import (
	"context"
	"errors"
	"github.com/FleetingEcho/lazygitGo/internal/app/i18n"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

func waitForEditorOnlyOpen(t *testing.T, a *app, tt *ui.Tester, updated *updates) {
	t.Helper()
	for range 12 {
		if a.state == stateReady && len(updated.done) == 0 {
			break
		}
		updated.waitForUpdate(t)
		redraw()
		tt.Frame()
	}
	redraw()
	tt.Frame()
	if a.state != stateReady || !a.editorOnlyWorkspace() {
		t.Fatalf("plain folder did not become Editor-only: state=%v session=%T err=%q", a.state, a.session, a.errMessage)
	}
}

func TestHomeAutomaticallyOpensPlainFolderAndExplainsEditorMode(t *testing.T) {
	for _, source := range []string{"path field", "Browse", "recent card"} {
		t.Run(source, func(t *testing.T) {
			opener := &recordedOpener{notRepository: true}
			a := newApp(opener)
			// Do not read this machine's saved settings or probe its Git: the
			// offer must not depend on whether the developer hid it earlier.
			a.pathUserData = t.TempDir()
			a.gitAvailable = func() bool { return true }
			a.detectGit = func(context.Context) repository.GitInfo { return healthyGit }
			root := t.TempDir()
			if source == "recent card" {
				a.recentRepositories = []recentRepository{{Path: root, LastOpened: timeNow()}}
			}
			updated := newUpdates()
			a.update = updated.update
			tt := ui.NewTester(a.view, 1280, 800)
			t.Cleanup(tt.Close)
			tt.Frame()
			switch source {
			case "Browse":
				started, release := holdRepositoryFolderDialog(t)
				if err := tt.Click("Browse folder"); err != nil {
					t.Fatal(err)
				}
				<-started
				release <- []string{root}
			case "recent card":
				if err := tt.Click(root); err != nil {
					t.Fatal(err)
				}
			default:
				if err := tt.Click("Folder path"); err != nil {
					t.Fatal(err)
				}
				tt.Type(root)
				tt.Key(0, ui.KeyEnter)
			}
			waitForEditorOnlyOpen(t, a, tt, updated)
			if a.snapshot.Root != cleanRepoPath(root) || !slices.Equal(a.visibleSections(), []int{sectionCode}) ||
				len(opener.inited) != 0 || a.offerInitPath != "" {
				t.Fatalf("unexpected Home fallback: root=%q, sections=%v, initialized=%v, offer=%q",
					a.snapshot.Root, a.visibleSections(), opener.inited, a.offerInitPath)
			}
			updated.pump(t, tt, "the offer to use Git", func() bool { return tt.HasText("Use Git in this folder?") })
			if !tt.HasText("Use Git in this folder?") || !tt.HasText("Never show again") {
				t.Fatalf("Home opened a plain folder without offering Git: %q", tt.Texts())
			}
		})
	}
}

func TestHomeEditorModeOpensPlainFolderWithoutInitialization(t *testing.T) {
	opener := &recordedOpener{notRepository: true}
	a := newApp(opener)
	a.state = stateEmpty
	root := t.TempDir()
	updated := newUpdates()
	a.update = updated.update
	tt := ui.NewTester(a.view, 1280, 800)
	t.Cleanup(tt.Close)
	tt.Frame()

	if !tt.HasText("Ready when you are.") || tt.HasText("Open mode") {
		t.Fatalf("Home still offers a Git/Editor mode choice: %q", tt.Texts())
	}
	visibleBefore := slices.Clone(a.settings.VisibleSections)
	orderBefore := slices.Clone(a.settings.SectionOrder)
	a.path = root
	a.openFromPicker()
	waitForEditorOnlyOpen(t, a, tt, updated)
	if tt.HasText("Opened in Editor mode") {
		t.Fatal("the automatic fallback notification appeared in explicit Editor mode")
	}

	if got, want := a.snapshot.Root, cleanRepoPath(root); got != want {
		t.Fatalf("plain root = %q, want %q", got, want)
	}
	if a.workspaceTab != sectionCode || !slices.Equal(a.visibleSections(), []int{sectionCode}) {
		t.Fatalf("plain workspace sections = %v, active = %d", a.visibleSections(), a.workspaceTab)
	}
	a.setWorkspaceTab(sectionHistory)
	if a.workspaceTab != sectionCode {
		t.Fatal("a hidden Git section opened in the plain workspace")
	}
	if !slices.Equal(a.settings.VisibleSections, visibleBefore) || !slices.Equal(a.settings.SectionOrder, orderBefore) {
		t.Fatal("plain-folder visibility changed the saved Git section preferences")
	}
	if len(opener.inited) != 0 || len(a.recentRepositories) != 1 || !a.recentRepositories[0].EditorOnly {
		t.Fatalf("plain open initialized Git or filed its card incorrectly: init=%v recents=%v", opener.inited, a.recentRepositories)
	}
	if _, err := os.Stat(filepath.Join(root, ".git")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("plain open created .git or could not check it: %v", err)
	}
}

func TestEditorRecentFolderReopensWithoutGitInitialization(t *testing.T) {
	root := t.TempDir()
	opener := &recordedOpener{notRepository: true}
	a := newApp(opener)
	a.state = stateEmpty
	a.recentRepositories = []recentRepository{{Path: root, LastOpened: timeNow(), EditorOnly: true}}
	updated := newUpdates()
	a.update = updated.update
	tt := ui.NewTester(a.view, 1280, 800)
	t.Cleanup(tt.Close)
	tt.Frame()
	if err := tt.Click(root); err != nil {
		t.Fatal(err)
	}
	waitForEditorOnlyOpen(t, a, tt, updated)
	if a.snapshot.Root != cleanRepoPath(root) || len(opener.inited) != 0 {
		t.Fatalf("Editor recent reopened with the wrong policy: root=%q init=%v", a.snapshot.Root, opener.inited)
	}
}

func TestPickerRecentListMixesRepositoriesAndFolders(t *testing.T) {
	a, tt, _ := recentTester(t,
		recentRepository{Path: "/work/shared", LastOpened: timeNow()},
		recentRepository{Path: "/work/shared", LastOpened: timeNow(), EditorOnly: true},
		recentRepository{Path: "/work/notes", LastOpened: timeNow(), EditorOnly: true},
	)
	if len(a.visibleRecent) != 2 {
		t.Fatalf("one path was listed twice: %v", a.visibleRecent)
	}
	if tt.HasText("Open mode") {
		t.Fatalf("Home still splits repositories from folders: %q", tt.Texts())
	}
	if !tt.HasText("Recent repositories") || !tt.HasText("/work/notes") || !tt.HasText("/work/shared") {
		t.Fatalf("Home did not list every recent workspace: %q", tt.Texts())
	}
	if err := tt.Click("More actions /work/notes"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if err := chooseMenuPath(tt, "Remove from list"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	tt.Frame()
	if len(a.recentRepositories) != 2 {
		t.Fatalf("removal did not preserve the other cards: %+v", a.recentRepositories)
	}
}

func TestRecentHistoryPersistenceKeepsSamePathInBothHomeModes(t *testing.T) {
	dir := t.TempDir()
	stored := []recentRepository{
		{Path: "/work/shared", LastOpened: 20},
		{Path: "/work/shared", LastOpened: 10, EditorOnly: true},
	}
	if err := saveRecentRepositories(dir, stored); err != nil {
		t.Fatal(err)
	}
	loaded := loadRecentRepositories(dir)
	if len(loaded) != 2 || loaded[0].EditorOnly || !loaded[1].EditorOnly {
		t.Fatalf("history lost its per-mode identity: %+v", loaded)
	}
	merged := mergeRecentHistory(stored[:1], loaded, nil)
	if len(merged) != 2 {
		t.Fatalf("loading discarded one mode for the same path: %+v", merged)
	}
}

func TestHomeEditorModeStillOpensGitRepositoryWorkspace(t *testing.T) {
	root := t.TempDir()
	a := newApp(fakeOpener{result: openResult{snapshot: repository.Snapshot{Root: root, Branch: "main"}}})
	updated := newUpdates()
	a.update = updated.update
	a.path = root
	a.beginOpenWithPolicy(openAllowPlainEditor)
	for range 8 {
		if a.state == stateReady && len(updated.done) == 0 {
			break
		}
		updated.waitForUpdate(t)
	}
	if a.state != stateReady || a.session == nil || a.editorOnlyWorkspace() {
		t.Fatalf("Editor request discarded a real Git session: state=%v session=%T", a.state, a.session)
	}
	// History is a mode of the Graph page, not a separate sidebar row.
	if got := a.visibleSections(); len(got) != len(defaultVisibleSections)-1 || slices.Contains(got, sectionHistory) {
		t.Fatalf("Git workspace did not show the default sections: %v", got)
	}
}

func TestPlainEditorFallbackDoesNotHideOtherOpenErrors(t *testing.T) {
	a := newApp(fakeOpener{result: openResult{err: errors.New("permission denied")}})
	updated := newUpdates()
	a.update = updated.update
	a.path = t.TempDir()
	a.beginOpenWithPolicy(openAllowPlainEditor)
	for range 8 {
		if a.state == stateError && len(updated.done) == 0 {
			break
		}
		updated.waitForUpdate(t)
	}
	if a.state != stateError || a.session != nil || !strings.Contains(a.errMessage, "permission denied") {
		t.Fatalf("non-Git error fell back incorrectly: state=%v session=%T err=%q", a.state, a.session, a.errMessage)
	}
}

func TestShellCLIPlainFolderPoliciesAndDeduplication(t *testing.T) {
	opener := &recordedOpener{notRepository: true}
	s := newShell(opener)
	s.invalidate = func() {}
	updated := newUpdates()
	s.update = updated.update
	t.Cleanup(s.shutdown)
	parent := t.TempDir()
	first := filepath.Join(parent, "first")
	if err := os.Mkdir(first, 0o755); err != nil {
		t.Fatal(err)
	}
	s.start(first)
	tt := ui.NewTester(s.view, 1280, 800)
	t.Cleanup(tt.Close)
	waitForEditorOnlyOpen(t, s.activeApp(), tt, updated)
	if len(s.tabs) != 1 {
		t.Fatalf("initial CLI open made %d tabs, want 1", len(s.tabs))
	}

	second := filepath.Join(parent, "second folder")
	if err := os.Mkdir(second, 0o755); err != nil {
		t.Fatal(err)
	}
	s.openSecondInstance([]string{"./second folder"}, parent)
	waitForEditorOnlyOpen(t, s.activeApp(), tt, updated)
	if len(s.tabs) != 2 || s.activeApp().snapshot.Root != cleanRepoPath(second) {
		t.Fatalf("relative second-instance open failed: tabs=%d root=%q", len(s.tabs), s.activeApp().snapshot.Root)
	}
	s.activate(0)
	s.openSecondInstance([]string{filepath.Join(parent, ".", "second folder")}, t.TempDir())
	if len(s.tabs) != 2 || s.active != 1 {
		t.Fatalf("an open plain folder was duplicated: tabs=%d active=%d", len(s.tabs), s.active)
	}

	third := filepath.Join(parent, "third")
	if err := os.Mkdir(third, 0o755); err != nil {
		t.Fatal(err)
	}
	s.openTab(third)
	thirdApp := s.activeApp()
	for range 8 {
		if thirdApp.state == stateEmpty && thirdApp.offerInitPath != "" && len(updated.done) == 0 {
			break
		}
		updated.waitForUpdate(t)
		tt.Frame()
	}
	if thirdApp.state != stateEmpty || thirdApp.offerInitPath != third || thirdApp.editorOnlyWorkspace() {
		t.Fatalf("ordinary internal tab accepted a plain folder: state=%v offer=%q", thirdApp.state, thirdApp.offerInitPath)
	}
}

func TestPlainFolderEditorTreeSearchSaveAndChrome(t *testing.T) {
	root := t.TempDir()
	writeCodeTestFile(t, root, "note.txt", "first plain-folder-needle\n")
	writeCodeTestFile(t, root, "nested/other.txt", "other\n")
	if err := os.Mkdir(filepath.Join(root, "empty"), 0o755); err != nil {
		t.Fatal(err)
	}

	originalRequires := codeSearchRequiresIndex
	codeSearchRequiresIndex = false
	t.Cleanup(func() { codeSearchRequiresIndex = originalRequires })
	a := newApp(repository.Opener{})
	h := &harness{app: a, updates: newUpdates()}
	a.update = h.updates.update
	a.path = root
	t.Cleanup(a.shutdown)
	h.tester = ui.NewTester(a.view, 1280, 800)
	t.Cleanup(h.tester.Close)
	a.beginOpenWithPolicy(openAllowPlainEditor)
	waitForEditorOnlyOpen(t, a, h.tester, h.updates)
	openCodePageForTest(t, h, 2)

	texts := strings.Join(h.texts(), " ")
	for _, want := range []string{filepath.Base(root), "note.txt", "empty", "Editor", "Keyboard shortcuts"} {
		if !strings.Contains(texts, want) {
			t.Errorf("plain Editor is missing %q: %q", want, h.texts())
		}
	}
	for _, gone := range []string{"Changes", "History", "Clean", "Fetch", "Git setup", "Command log"} {
		if h.tester.HasText(gone) {
			t.Errorf("plain Editor exposes Git control %q: %q", gone, h.texts())
		}
	}
	h.tester.Key(0, ui.Key2)
	h.tester.Key(0, ui.KeyF5)
	h.tester.Key(ui.Ctrl, ui.KeyL)
	h.refresh()
	if a.workspaceTab != sectionCode || a.commandLogOpen || a.actionBusy {
		t.Fatalf("Git shortcuts remained active: tab=%d log=%v busy=%v", a.workspaceTab, a.commandLogOpen, a.actionBusy)
	}

	h.rightClick(t, "note.txt")
	if h.tester.HasText("View File History") {
		t.Fatalf("plain file menu offers Git history: %q", h.texts())
	}
	h.tester.Key(0, ui.KeyEscape)
	h.refresh()

	h.tester.Key(ui.Cmd|ui.Shift, ui.KeyF)
	if !h.tester.Focused("Search in files") {
		t.Fatalf("workspace search did not receive focus: %q", h.texts())
	}
	h.tester.Type("plain-folder-needle")
	h.tester.Key(0, ui.KeyEnter)
	h.waitFor(t, "plain-folder search results", func() bool {
		return h.updates.flushPending() == false && !a.code.searchRunning && len(a.code.searchResults) == 1
	})
	if got := a.code.searchResults[0].Path; got != "note.txt" {
		t.Fatalf("plain-folder search result = %q, want note.txt", got)
	}

	h.app.openCodeFile("note.txt", 0)
	doc := waitForCodeDocument(t, h, "note.txt")
	doc.state.Insert("edited\n")
	h.refresh()
	h.tester.Key(ui.Cmd, ui.KeyS)
	h.refresh()
	if doc.state.Buffer.Modified() || doc.saveError != "" {
		t.Fatalf("plain-folder save failed: modified=%v err=%q", doc.state.Buffer.Modified(), doc.saveError)
	}
	assertCodeFileContent(t, root, "note.txt", "edited\nfirst plain-folder-needle\n")
	if _, err := os.Stat(filepath.Join(root, ".git")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("editing a plain folder initialized Git: %v", err)
	}
}

func TestPlainFolderTerminalUsesWorkspaceRoot(t *testing.T) {
	root := t.TempDir()
	a := newApp(fakeOpener{})
	a.state = stateReady
	a.snapshot.Root = root
	a.location.Root = root
	a.path = root
	updated := newUpdates()
	a.update = updated.update
	t.Cleanup(a.shutdown)
	starts, calls := captureTerminalOptions(t)

	a.openTerminal()
	options := receiveTerminalOptions(t, starts)
	if options.Dir != root {
		t.Fatalf("terminal directory = %q, want %q", options.Dir, root)
	}
	for range 8 {
		if calls.Load() == 1 && len(a.term.sessions) == 1 && a.term.sessions[0].pane != nil {
			break
		}
		updated.waitForUpdate(t)
	}
	if calls.Load() != 1 || len(a.term.sessions) != 1 || a.term.sessions[0].pane == nil {
		t.Fatalf("plain-folder terminal did not start once: calls=%d sessions=%+v", calls.Load(), a.term.sessions)
	}
}

func TestEditorOnlyHomeStringsAreLocalized(t *testing.T) {
	keys := []string{
		"Open a folder",
		"Browse, search, edit files, and use a terminal — no Git repository required.",
		"Open mode",
		"Git repository",
		"Folder",
		"Recent repositories",
		"Search recent folders",
		"No folders match your search",
		"Open this folder in your editor",
		"Open a folder to begin",
		"Browse, search, and edit files or use a terminal without initializing Git.",
		"Workspace folder",
		"This folder has no files",
		"Terminal: open a Git repository or folder path directly in lazygitGo",
	}
	for _, language := range languageChoices[1:] {
		for _, key := range keys {
			if translated := i18n.Catalog(language.Code)[key]; translated == "" || translated == key {
				t.Errorf("%s has no translation for %q", language.Code, key)
			}
		}
	}
}
