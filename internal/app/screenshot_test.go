package app

// Screenshot harness: runs only when MYGO_SHOTS is set. Renders representative
// app states with the fake session and writes PNGs for visual review:
//
//	MYGO_SHOTS=/tmp/lazygit-shots go test ./internal/app -run TestScreenshot
//
// The files land under $MYGO_SHOTS/<name>.png.

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/FleetingEcho/flit"
	"github.com/FleetingEcho/lazygitGo/internal/repository"
	"github.com/egoist/mygo/plugins/terminal"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
)

// screenshotConflictFile is a Go file mid-merge: three conflicts, the middle
// one with the ancestor the diff3 style writes.
const screenshotConflictFile = `package repository

func (s *gitSession) Diff(ctx context.Context, file File) (Diff, error) {
	if err := ctx.Err(); err != nil {
		return Diff{}, err
	}
<<<<<<< HEAD
	patch, err := s.git.Diff.GetDiff(file.Staged)
	if err != nil {
		return Diff{}, fmt.Errorf("read diff: %w", err)
	}
||||||| base
	patch := s.git.Diff.WorktreeFileDiff(file.Path)
=======
	patch := s.git.Diff.GetDiff(false, file.Path)
>>>>>>> feature/session

	return Diff{Patch: patch, Kind: "Staged"}, nil
}

func (s *gitSession) Stage(ctx context.Context, file File) error {
<<<<<<< HEAD
	if err := s.git.WorkingTree.StageFile(file.Path); err != nil {
		return fmt.Errorf("stage %s: %w", file.Path, err)
	}
	return nil
=======
	return s.git.WorkingTree.StageFiles([]string{file.Path})
>>>>>>> feature/session
}
`

// screenshotEditableFile is a new file shown by the retained in-pane editor,
// entered directly by this fixture after its redundant header button was removed.
const screenshotEditableFile = `{
    "data_source": [
        "data_timestamp",
        "data_version"
    ],
    "Event": [
        "event_action",
        "event_assignee",
        "event_cat",
        "event_count",
        "event_creation_time"
    ],
    "Incident": [
        "incident_id",
        "incident_name",
        "incident_status"
    ]
}
`

func newScreenshotHarness(t *testing.T, dark bool) (*app, *ui.Tester, *updates) {
	t.Helper()
	return newScreenshotHarnessFor(t, dark, screenshotSnapshot())
}

// newScreenshotHarnessFor opens a repository with the given snapshot, for the
// states the default snapshot does not cover, such as a stopped merge.
func newScreenshotHarnessFor(t *testing.T, dark bool, snapshot repository.Snapshot) (*app, *ui.Tester, *updates) {
	t.Helper()
	a := newApp(screenshotOpener{snapshot: snapshot})
	// The app now ships on Tokyo Night; the light and dark shots still come
	// from System, so the pair shows both appearances.
	a.settings.Theme = "System"
	a.workspaceTab = sectionChanges
	a.path = "/work/project"
	tt := ui.NewTester(a.view, 1280, 800)
	t.Cleanup(tt.Close)
	tt.SetDark(dark)
	// The updates of the app run on the test goroutine, as MyGo runs them on
	// the UI loop: building a frame from the goroutine that asked for the
	// update races with the frame the test builds.
	updated := newUpdates()
	a.update = updated.update
	openFixture(t, tt)
	// Wait for the open to land before the states the subtests set up.
	for range 8 {
		if a.state == stateReady && len(updated.done) == 0 {
			break
		}
		updated.waitForUpdate(t)
		redraw()
		tt.Frame()
	}
	// The first frame of the Changes section asks for the chosen file's
	// diff, or reads a conflicted file instead, so wait for that read to
	// land too.
	settleShot(t, tt, updated, func() bool {
		return a.diffState != nil || a.diffMedia != nil || a.diffError != "" || a.conflictState != nil
	})
	return a, tt, updated
}

func newScreenshotApp(t *testing.T, dark bool) (*app, *ui.Tester) {
	t.Helper()
	a, tt, _ := newScreenshotHarness(t, dark)
	return a, tt
}

func TestScreenshot(t *testing.T) {
	dir := os.Getenv("MYGO_SHOTS")
	if dir == "" {
		t.Skip("set MYGO_SHOTS to a directory to write screenshots")
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}

	t.Run("batch-commits-light", func(t *testing.T) {
		a, tt, updated := newScreenshotHarness(t, false)
		a.workspaceTab = sectionHistory
		a.commitSelectionMode = true
		a.commitSelection = map[string]bool{}
		for i, commit := range a.visibleCommits() {
			if i > 0 && i < 3 {
				a.commitSelection[commit.Hash] = true
			}
		}
		tt.MoveTo(ui.Point{X: 0, Y: 0})
		redraw()
		tt.Frame()
		settleShot(t, tt, updated, func() bool { return !a.commitFilesLoading && !a.diffLoading })
		saveScreenshot(t, dir, "batch-commits-light", tt)
	})

	t.Run("batch-commits-empty-dark", func(t *testing.T) {
		a, tt, updated := newScreenshotHarness(t, true)
		a.workspaceTab = sectionHistory
		a.commitSelectionMode = true
		a.commitSelection = map[string]bool{}
		tt.MoveTo(ui.Point{X: 0, Y: 0})
		redraw()
		tt.Frame()
		settleShot(t, tt, updated, func() bool { return !a.commitFilesLoading && !a.diffLoading })
		saveScreenshot(t, dir, "batch-commits-empty-dark", tt)
	})

	t.Run("keyboard-diff-review-dark", func(t *testing.T) {
		a, tt, updated := newScreenshotHarness(t, true)
		a.workspaceTab = sectionHistory
		a.selectedCommit = 0
		redraw()
		tt.Frame()
		settleShot(t, tt, updated, func() bool { return a.commitDiffState != nil })
		tt.Key(0, ui.KeyF6)
		redraw()
		tt.Frame()
		tt.Key(0, ui.KeyF6)
		redraw()
		tt.Frame()
		saveScreenshot(t, dir, "keyboard-diff-review-dark", tt)
	})

	t.Run("empty-light", func(t *testing.T) {
		a := newApp(screenshotOpener{snapshot: repository.Snapshot{}})
		a.settings.Theme = "System"
		tt := ui.NewTester(a.view, 1280, 800)
		t.Cleanup(tt.Close)
		tt.SetDark(false)
		redraw()
		tt.Frame()
		saveScreenshot(t, dir, "01-empty-light", tt)
	})

	t.Run("home-populated-light", func(t *testing.T) {
		a := newApp(fakeOpener{})
		a.settings.Theme = "System"
		a.recentRepositories = []recentRepository{
			{Path: "/work/projects/fsoc-ui", Branch: "connector-tools-test", LastOpened: timeNow()},
			{Path: "/work/projects/lazygitgo", Branch: "main", LastOpened: timeNow() - 14*3600},
			{
				Path:     "/work/worktrees/lazygitgo-typography-window",
				Worktree: true, WorktreeName: "lazygitgo-typography-window", RepositoryPath: "/work/projects/lazygitgo",
				LastOpened: timeNow() - 14*3600,
			},
			{Path: "/work/projects/admin-console", Branch: "feature/campaign", LastOpened: timeNow() - 23*3600},
		}
		tt := ui.NewTester(a.view, 1280, 800)
		t.Cleanup(tt.Close)
		tt.SetDark(false)
		redraw()
		tt.Frame()
		saveScreenshot(t, dir, "01a-home-populated-light", tt)
	})

	t.Run("home-editor-light", func(t *testing.T) {
		a := newApp(fakeOpener{})
		a.settings.Theme = "System"
		a.recentRepositories = []recentRepository{
			{Path: "/work/client/project", Branch: "main", LastOpened: timeNow()},
			{Path: "/work/notes", LastOpened: timeNow(), EditorOnly: true},
			{Path: "/work/writing", Name: "Writing", LastOpened: timeNow() - 3600, EditorOnly: true},
		}
		tt := ui.NewTester(a.view, 1280, 800)
		t.Cleanup(tt.Close)
		tt.SetDark(false)
		redraw()
		tt.Frame()
		saveScreenshot(t, dir, "01b-home-editor-light", tt)
	})

	t.Run("home-editor-dark", func(t *testing.T) {
		a := newApp(fakeOpener{})
		a.settings.Theme = "System"
		tt := ui.NewTester(a.view, 1280, 800)
		t.Cleanup(tt.Close)
		tt.SetDark(true)
		redraw()
		tt.Frame()
		saveScreenshot(t, dir, "01b-home-editor-dark", tt)
	})

	t.Run("plain-editor-dark", func(t *testing.T) {
		root := filepath.Join(t.TempDir(), "Plain Notes")
		writeCodeTestFile(t, root, "README.md", "# Plain Notes\n\nEdit, search, and save without Git.\n")
		writeCodeTestFile(t, root, "notes/today.txt", "A local workspace\n")
		writeCodeTestFile(t, root, "notes/ideas.txt", "No repository required\n")
		a := newApp(fakeOpener{})
		a.settings.Theme = "System"
		updated := newUpdates()
		a.update = updated.update
		a.installOpenedRepository(nil, repository.Snapshot{Root: root})
		t.Cleanup(a.shutdown)
		tt := ui.NewTester(a.view, 1280, 800)
		t.Cleanup(tt.Close)
		tt.SetDark(true)
		h := &harness{app: a, tester: tt, updates: updated}
		openCodePageForTest(t, h, 3)
		a.openCodeFile("README.md", 0)
		waitForCodeDocument(t, h, "README.md")
		redraw()
		tt.Frame()
		saveScreenshot(t, dir, "01c-plain-editor-dark", tt)
	})

	t.Run("changes-light", func(t *testing.T) {
		a, tt := newScreenshotApp(t, false)
		a.review.files["ui/appevents.go"] = true
		redraw()
		tt.Frame()
		saveScreenshot(t, dir, "02-changes-light", tt)
	})

	t.Run("changes-dark", func(t *testing.T) {
		a, tt := newScreenshotApp(t, true)
		a.review.files["ui/appevents.go"] = true
		redraw()
		tt.Frame()
		saveScreenshot(t, dir, "03-changes-dark", tt)
	})

	t.Run("changes-filters-dark", func(t *testing.T) {
		a, tt := newScreenshotApp(t, true)
		a.ignoreUntracked = true
		a.changesFiltersOpen = true
		redraw()
		tt.Frame()
		saveScreenshot(t, dir, "03b-changes-filters-dark", tt)
	})

	t.Run("blame-dark", func(t *testing.T) {
		a, tt, updated := newScreenshotHarness(t, true)
		a.beginBlame()
		settleShot(t, tt, updated, func() bool { return a.blameState != nil })
		saveScreenshot(t, dir, "blame-dark", tt)
	})

	for _, appearance := range []struct {
		name string
		dark bool
	}{{"media-review-light", false}, {"media-review-dark", true}} {
		t.Run(appearance.name, func(t *testing.T) {
			snapshot := screenshotSnapshot()
			snapshot.Files = []repository.File{{Path: "picture.png", Status: " M", Tracked: true, Unstaged: true}}
			a, tt, updated := newScreenshotHarnessFor(t, appearance.dark, snapshot)
			settleShot(t, tt, updated, func() bool { return a.diffMedia != nil && !a.diffLoading })
			saveScreenshot(t, dir, appearance.name, tt)
		})
	}

	t.Run("panes-collapsed-dark", func(t *testing.T) {
		a, tt := newScreenshotApp(t, true)
		a.navPaneCollapsed = true
		a.filePaneCollapsed = true
		redraw()
		tt.Frame()
		saveScreenshot(t, dir, "55-panes-collapsed-dark", tt)
	})

	// Double-clicking the repository path copies it and the bar says so in
	// its place for a moment, without a toast over the work.
	t.Run("status-path-copied-light", func(t *testing.T) {
		a, tt := newScreenshotApp(t, false)
		path, ok := tt.Find(a.snapshot.Root)
		if !ok {
			t.Fatalf("the status bar shows no repository path: %v", tt.Texts())
		}
		tt.ClickAt(ui.Point{X: path.X + 4, Y: path.Y + path.H/2})
		tt.ClickAt(ui.Point{X: path.X + 4, Y: path.Y + path.H/2})
		redraw()
		tt.Frame()
		saveScreenshot(t, dir, "52-status-path-copied-light", tt)
	})

	// The palette a fresh install starts on.
	t.Run("changes-tokyo-night", func(t *testing.T) {
		a, tt := newScreenshotApp(t, true)
		a.settings.Theme = defaultTheme
		redraw()
		tt.Frame()
		saveScreenshot(t, dir, "02b-changes-tokyo-night", tt)
	})

	t.Run("directory-selection-tokyo-night", func(t *testing.T) {
		a, tt := newScreenshotApp(t, true)
		a.settings.Theme = defaultTheme
		selected := false
		for i, row := range a.changeRows {
			if row.isDirectory() && row.directory == "internal/repository" {
				a.selectedFile = i
				selected = true
				break
			}
		}
		if !selected {
			t.Fatal("the grouped fixture has no internal/repository directory")
		}
		redraw()
		tt.Frame()
		saveScreenshot(t, dir, "02c-directory-selection-tokyo-night", tt)
	})

	t.Run("code-workspace-dark", func(t *testing.T) {
		stubCodeWorkspace(t, map[string]string{
			"README.md":                 "# lazygitGo\n\nPrecise commits. Visual history.\n",
			"internal/app/code.go":      "package app\n\nimport \"fmt\"\n\n// codeDocument owns one persistent editor buffer.\ntype codeDocument struct {\n\tpath  string\n\ttitle string\n}\n\nfunc (d *codeDocument) Label() string {\n\treturn fmt.Sprintf(\"%s — %s\", d.title, d.path)\n}\n",
			"internal/app/view_code.go": "package app\n\nfunc (a *app) codeView() {\n\t// Render the repository explorer and editor tabs.\n}\n",
		})
		a, tt, updated := newScreenshotHarness(t, true)
		a.setWorkspaceTab(sectionCode)
		settleShot(t, tt, updated, func() bool { return a.code.filesLoaded && !a.code.filesLoading })
		a.openCodeFile("internal/app/code.go", 0)
		settleShot(t, tt, updated, func() bool {
			document := a.code.documents["internal/app/code.go"]
			return document != nil && document.state != nil
		})
		a.openCodeFile("README.md", 0)
		settleShot(t, tt, updated, func() bool {
			document := a.code.documents["README.md"]
			return document != nil && document.state != nil
		})
		a.openCodeFile("internal/app/code.go", 8)
		settleShot(t, tt, updated, func() bool {
			document := a.code.documents["internal/app/code.go"]
			return document != nil && document.state != nil
		})
		a.setAllFileTreeDirectories(codeFileTreeScope, a.code.files, false)
		a.syncCodeTree()
		redraw()
		tt.Frame()
		saveScreenshot(t, dir, "67-code-workspace-dark", tt)

		a.settings.ExternalEditors = []editorPreset{{Name: "Fleet", Command: "fleet --project {{filename}}"}}
		if err := tt.Click("Open repository in external editor"); err != nil {
			t.Fatal(err)
		}
		saveScreenshot(t, dir, "68b-code-external-editor-dark", tt)
		tt.Key(0, ui.KeyEscape)
		redraw()
		tt.Frame()

		if err := tt.RightClick("Editor tab internal/app/code.go"); err != nil {
			t.Fatal(err)
		}
		saveScreenshot(t, dir, "69-code-tab-menu-dark", tt)
		tt.Key(0, ui.KeyEscape)
		redraw()
		tt.Frame()
		if err := tt.RightClick("Open internal/app/code.go"); err != nil {
			t.Fatal(err)
		}
		saveScreenshot(t, dir, "70-code-explorer-menu-dark", tt)
		tt.Key(0, ui.KeyEscape)
		redraw()
		tt.Frame()

		a.openCodeFileForm(codeFileFormNewFile, "internal/app", "")
		a.code.fileFormName = "new_file.go"
		saveScreenshot(t, dir, "71-code-new-file-dark", tt)
		a.closeCodeFileForm()
		redraw()
		tt.Frame()

		source, ok := tt.Find("Open README.md")
		if !ok {
			t.Fatal("the drag fixture has no README source")
		}
		target, ok := tt.Find("Collapse directory internal/app")
		if !ok {
			t.Fatal("the drag fixture has no destination folder")
		}
		tt.Press(ui.Point{X: source.X + source.W/2, Y: source.Y + source.H/2}, 0)
		tt.MoveTo(ui.Point{X: target.X + target.W/2, Y: target.Y + target.H/2})
		saveScreenshot(t, dir, "72-code-drag-dark", tt)
		tt.Key(0, ui.KeyEscape)
		tt.Release(ui.Point{X: target.X + target.W/2, Y: target.Y + target.H/2})
		redraw()
		tt.Frame()

		a.openCodeWorkspaceFolder("internal/app")
		redraw()
		tt.Frame()
		saveScreenshot(t, dir, "83-code-nested-workspace-dark", tt)

		a.code.sidebar = codeSidebarSearch
		a.code.searchQuery, a.code.searchSubmitted = "code", "code"
		a.code.searchFolder = "internal/app"
		a.code.searchFolderDraft = "internal/app"
		a.code.searchSubmittedOptions = flit.Options{Query: "code", Folder: "internal/app"}
		a.code.searchInclude = "**/*.go"
		a.code.searchExclude = "**/*_test.go"
		a.code.searchBackend = flit.BackendFlit
		a.code.searchResults = []flit.Match{
			{Path: "internal/app/code.go", Line: 5, Column: 4, Text: "// codeDocument owns one persistent editor buffer."},
			{Path: "internal/app/code.go", Line: 6, Column: 6, Text: "type codeDocument struct {"},
			{Path: "internal/app/view_code.go", Line: 3, Column: 14, Text: "func (a *app) codeView() {"},
			{Path: "internal/app/view_code.go", Line: 4, Column: 15, Text: "// Render the code explorer and editor tabs."},
		}
		a.code.searchResults = flit.Rank(a.code.searchResults, a.code.searchSubmittedOptions)
		a.code.searchSelected = 0
		a.rebuildCodeSearchRows()
		saveScreenshot(t, dir, "68-code-search-dark", tt)

		a.stopGoLanguageServer()
		a.lsp.goServer = newFakeLanguageServerConnection()
		a.lsp.goDocs = make(map[string]uint64)
		redraw()
		tt.Frame()
		status, ok := tt.Find("Language servers")
		if !ok {
			t.Fatal("the running language server has no status icon")
		}
		tt.MoveTo(ui.Point{X: status.X + status.W/2, Y: status.Y + status.H/2})
		redraw()
		tt.Frame()
		saveScreenshot(t, dir, "74-code-language-servers-dark", tt)
		tt.Key(0, ui.KeyEscape)
		redraw()
		tt.Frame()

		a.code.sidebar = codeSidebarFiles
		a.code.filter = "vcgo"
		a.syncCodeTree()
		redraw()
		tt.Frame()
		saveScreenshot(t, dir, "76-code-quick-open-fzf-dark", tt)

		a.code.filter = "README.md"
		a.syncCodeTree()
		a.code.filter = ""
		a.syncCodeTree()
		a.sectionSearch[sectionCode].Focus()
		redraw()
		tt.Frame()
		saveScreenshot(t, dir, "75-code-clear-filter-dark", tt)
	})

	t.Run("code-french-language-server-recovery-light", func(t *testing.T) {
		stubCodeWorkspace(t, map[string]string{"main.cpp": "int main() { return 0; }\n"})
		a, tt, updated := newScreenshotHarness(t, false)
		a.settings.Language = "fr"
		a.settings.LanguageServers = map[string]languageServerSettings{
			"go":     {Disabled: true},
			"clangd": {Path: "/work/tools/missing-clangd"},
		}
		a.setWorkspaceTab(sectionCode)
		settleShot(t, tt, updated, func() bool { return a.code.filesLoaded && !a.code.filesLoading })
		a.openCodeFile("main.cpp", 0)
		settleShot(t, tt, updated, func() bool {
			document := a.code.documents["main.cpp"]
			return document != nil && document.state != nil && a.lsp.additional["clangd"] != nil
		})
		server := a.lsp.additional["clangd"]
		server.missing = false
		server.error = "External server exited"
		redraw()
		tt.Frame()
		if _, ok := tt.Find("Serveurs de langage"); !ok {
			t.Fatal("the failed external language server has no status icon")
		}
		a.code.languageServersOpen = true
		tt.MoveTo(ui.Point{X: 0, Y: 0})
		redraw()
		tt.Frame()
		if _, ok := tt.Find("Installer la version gérée clangd"); !ok {
			t.Fatalf("the translated recovery menu has no managed-install action: %q", tt.Texts())
		}
		saveScreenshot(t, dir, "84-code-french-language-server-recovery-light", tt)
	})

	t.Run("terminal-dock-light", func(t *testing.T) {
		original := newTerminal
		peers := make(chan monitoredTerminalPeer, 3)
		newTerminal = func(options terminal.Options) (*terminal.Terminal, error) {
			return newMonitoredTerminal(options, peers)
		}
		defer func() { newTerminal = original }()
		a, tt, updated := newScreenshotHarness(t, false)
		a.openTerminal()
		redraw()
		tt.Frame()
		settleShot(t, tt, updated, func() bool { return a.term.sessions[0].pane != nil })
		first := <-peers
		defer first.Close()
		tt.Advance(250 * time.Millisecond)
		redraw()
		tt.Frame()
		saveScreenshot(t, dir, "66-terminal-dock-light", tt)
		if err := tt.Click("New terminal tab"); err != nil {
			t.Fatal(err)
		}
		redraw()
		tt.Frame()
		settleShot(t, tt, updated, func() bool { return a.activeTerminal().pane != nil })
		second := <-peers
		defer second.Close()
		redraw()
		tt.Frame()
		saveScreenshot(t, dir, "73-terminal-tabs-light", tt)
		if err := tt.Click("Maximize terminal"); err != nil {
			t.Fatal(err)
		}
		redraw()
		tt.Frame()
		saveScreenshot(t, dir, "74-terminal-maximized-light", tt)
		tt.Advance(250 * time.Millisecond)
		redraw()
		tt.Frame()
		if err := tt.Click("Restore terminal size"); err != nil {
			t.Fatal(err)
		}
		tt.Advance(250 * time.Millisecond)
		redraw()
		tt.Frame()
		saveScreenshot(t, dir, "75-terminal-restored-light", tt)
		if err := tt.Click("Split terminal right"); err != nil {
			t.Fatal(err)
		}
		redraw()
		tt.Frame()
		settleShot(t, tt, updated, func() bool {
			return len(a.term.sessions) == 3 && a.term.sessions[2].pane != nil
		})
		third := <-peers
		defer third.Close()
		redraw()
		tt.Frame()
		tab, found := tt.Find("Terminal tab 2")
		if !found {
			t.Fatal("the second terminal tab is missing")
		}
		tt.RightClickAt(ui.Point{X: tab.X + tab.W/2, Y: tab.Y + tab.H/2})
		saveScreenshot(t, dir, "76-terminal-tab-menu-light", tt)
		if !tt.HasText("Rename tab") || !tt.HasText("Close terminal tab") {
			t.Fatalf("the terminal tab menu did not open: %q", tt.Texts())
		}
		tt.Key(0, ui.KeyEscape)
		redraw()
		tt.Frame()
		if err := tt.Click("Close terminal tab 2"); err != nil {
			t.Fatal(err)
		}
		redraw()
		tt.Frame()
		saveScreenshot(t, dir, "77-terminal-close-tab-confirmation-light", tt)
		if err := tt.Click("Cancel"); err != nil {
			t.Fatal(err)
		}
		redraw()
		tt.Frame()
	})

	t.Run("terminal-dock-directions-light", func(t *testing.T) {
		stubCodeWorkspace(t, map[string]string{
			"internal/app/code.go": "package app\n\nfunc editorWithTerminal() {\n\t// Keep editing while the same shell runs beside the source.\n}\n",
		})
		original := newTerminal
		peers := make(chan monitoredTerminalPeer, 1)
		newTerminal = func(options terminal.Options) (*terminal.Terminal, error) {
			return newMonitoredTerminal(options, peers)
		}
		defer func() { newTerminal = original }()
		a, tt, updated := newScreenshotHarness(t, false)
		a.setWorkspaceTab(sectionCode)
		settleShot(t, tt, updated, func() bool { return a.code.filesLoaded && !a.code.filesLoading })
		a.openCodeFile("internal/app/code.go", 0)
		settleShot(t, tt, updated, func() bool {
			document := a.code.documents["internal/app/code.go"]
			return document != nil && document.state != nil
		})
		a.openTerminal()
		redraw()
		tt.Frame()
		settleShot(t, tt, updated, func() bool { return a.term.sessions[0].pane != nil })
		peer := <-peers
		defer peer.Close()
		if _, found := tt.Find("Dismiss notification"); found {
			if err := tt.Click("Dismiss notification"); err != nil {
				t.Fatal(err)
			}
			redraw()
			tt.Frame()
		}
		for _, dock := range []string{terminalDockRight, terminalDockTop, terminalDockLeft, terminalDockBottom} {
			a.setTerminalDock(dock)
			tt.Advance(250 * time.Millisecond)
			redraw()
			tt.Frame()
			saveScreenshot(t, dir, "87-terminal-"+dock+"-editor-light", tt)
		}
		a.setTerminalDock(terminalDockRight)
		tt.Advance(250 * time.Millisecond)
		redraw()
		tt.Frame()
		if err := tt.Click("Terminal position"); err != nil {
			t.Fatal(err)
		}
		redraw()
		tt.Frame()
		saveScreenshot(t, dir, "88-terminal-position-menu-light", tt)
		tt.Key(0, ui.KeyEscape)
		redraw()
		tt.Frame()
		a.openSettingsSection(settingsPageWorkspace)
		redraw()
		tt.Frame()
		saveScreenshot(t, dir, "89-toolbar-visibility-settings-light", tt)
		tt.Scroll(ui.Point{X: 700, Y: 480}, 0, 500)
		redraw()
		tt.Frame()
		saveScreenshot(t, dir, "89-terminal-position-settings-light", tt)
		a.closeSettings()
		a.settings.HiddenHeaderActions = []string{"pull", "push", "theme"}
		a.settings.HiddenStatusActions = []string{"activity", "pull-requests", "keyboard-shortcuts"}
		redraw()
		tt.Frame()
		saveScreenshot(t, dir, "90-toolbar-visibility-light", tt)
		for _, action := range headerToolbarActions {
			a.settings.HiddenHeaderActions = append(a.settings.HiddenHeaderActions, action.id)
		}
		for _, action := range statusToolbarActions {
			a.settings.HiddenStatusActions = append(a.settings.HiddenStatusActions, action.id)
		}
		redraw()
		tt.Frame()
		saveScreenshot(t, dir, "91-toolbar-all-hidden-light", tt)
	})

	t.Run("terminal-split-dark", func(t *testing.T) {
		original := newTerminal
		peers := make(chan monitoredTerminalPeer, terminalSessionLimit)
		newTerminal = func(options terminal.Options) (*terminal.Terminal, error) {
			return newMonitoredTerminal(options, peers)
		}
		defer func() { newTerminal = original }()
		a, tt, updated := newScreenshotHarness(t, true)
		a.openTerminal()
		redraw()
		tt.Frame()
		settleShot(t, tt, updated, func() bool { return a.term.sessions[0].pane != nil })
		first := <-peers
		defer first.Close()
		tt.Advance(250 * time.Millisecond)
		redraw()
		tt.Frame()
		if err := tt.Click("Split terminal right"); err != nil {
			t.Fatal(err)
		}
		redraw()
		tt.Frame()
		settleShot(t, tt, updated, func() bool { return a.term.sessions[1].pane != nil })
		second := <-peers
		defer second.Close()
		saveScreenshot(t, dir, "56-terminal-split-dark", tt)
		if _, err := second.Write([]byte("build finished: needle in scrollback\r\n")); err != nil {
			t.Fatal(err)
		}
		if err := tt.Click("Search terminal 2"); err != nil {
			t.Fatal(err)
		}
		redraw()
		tt.Frame()
		tt.Type("needle")
		settleShot(t, tt, updated, func() bool { return a.term.sessions[1].searchStatus.Total == 1 })
		saveScreenshot(t, dir, "64-terminal-search-dark", tt)
		a.closeActiveTerminalSearch()
		redraw()
		tt.Frame()
		grip, found := tt.Find("Resize terminal split 1")
		if !found {
			t.Fatal("the terminal divider grip is missing")
		}
		tt.MoveTo(ui.Point{X: grip.X + grip.W/2, Y: grip.Y + grip.H/2})
		redraw()
		tt.Frame()
		saveScreenshot(t, dir, "60-terminal-divider-hover-dark", tt)
		tt.MoveTo(ui.Point{X: 0, Y: 0})
		redraw()
		tt.Frame()
		if err := tt.Click("Rename terminal 2"); err != nil {
			t.Fatal(err)
		}
		redraw()
		tt.Frame()
		saveScreenshot(t, dir, "61-terminal-rename-dark", tt)
		tt.Type("Build output")
		if err := tt.Click("Save name"); err != nil {
			t.Fatal(err)
		}
		redraw()
		tt.Frame()
		saveScreenshot(t, dir, "67-terminal-independent-names-dark", tt)
		a.term.layout.below = true
		redraw()
		tt.Frame()
		saveScreenshot(t, dir, "59-terminal-split-below-dark", tt)

		firstTab, _ := tt.Find("Select terminal 1")
		secondTab, _ := tt.Find("Select terminal 2")
		tt.Press(ui.Point{X: firstTab.X + 30, Y: firstTab.Y + firstTab.H/2}, 0)
		tt.MoveTo(ui.Point{X: secondTab.X + 30, Y: secondTab.Y + secondTab.H/2})
		redraw()
		tt.Frame()
		saveScreenshot(t, dir, "57-terminal-drag-placeholder-dark", tt)
		tt.Release(ui.Point{X: secondTab.X + 30, Y: secondTab.Y + secondTab.H/2})
		redraw()
		tt.Frame()
		if err := tt.Click("More terminal actions"); err != nil {
			t.Fatal(err)
		}
		redraw()
		tt.Frame()
		if err := tt.Click("Close all terminals"); err != nil {
			t.Fatal(err)
		}
		redraw()
		tt.Frame()
		saveScreenshot(t, dir, "58-terminal-close-all-confirmation-dark", tt)
		if err := tt.Click("Cancel"); err != nil {
			t.Fatal(err)
		}
		redraw()
		tt.Frame()
		for index := 2; index < terminalSessionLimit; index++ {
			if err := tt.Click("Split terminal right"); err != nil {
				t.Fatal(err)
			}
			redraw()
			tt.Frame()
			settleShot(t, tt, updated, func() bool {
				return len(a.term.sessions) > index && a.term.sessions[index].pane != nil
			})
			peer := <-peers
			defer peer.Close()
		}
		saveScreenshot(t, dir, "62-terminal-six-cards-dark", tt)
		a.resetTerminal()
	})

	t.Run("terminal-mixed-splits-dark", func(t *testing.T) {
		original := newTerminal
		peers := make(chan monitoredTerminalPeer, terminalSessionLimit)
		newTerminal = func(options terminal.Options) (*terminal.Terminal, error) {
			return newMonitoredTerminal(options, peers)
		}
		defer func() { newTerminal = original }()
		a, tt, updated := newScreenshotHarness(t, true)
		var opened []monitoredTerminalPeer
		defer func() {
			for _, peer := range opened {
				_ = peer.Close()
			}
		}()
		a.openTerminal()
		redraw()
		tt.Frame()
		settleShot(t, tt, updated, func() bool { return a.term.sessions[0].pane != nil })
		opened = append(opened, <-peers)
		tt.Advance(250 * time.Millisecond)
		redraw()
		tt.Frame()
		split := func(label string) {
			t.Helper()
			count := a.terminalSessionCount()
			if err := tt.Click(label); err != nil {
				t.Fatal(err)
			}
			redraw()
			tt.Frame()
			settleShot(t, tt, updated, func() bool {
				return a.terminalSessionCount() == count+1 && a.activeTerminal().pane != nil
			})
			opened = append(opened, <-peers)
			redraw()
			tt.Frame()
		}
		split("Split terminal right")
		if err := tt.Click("Focus terminal 1"); err != nil {
			t.Fatal(err)
		}
		redraw()
		tt.Frame()
		split("Split terminal below")
		if err := tt.Click("Focus terminal 2"); err != nil {
			t.Fatal(err)
		}
		redraw()
		tt.Frame()
		split("Split terminal right")
		saveScreenshot(t, dir, "63-terminal-mixed-splits-dark", tt)
		a.resetTerminal()
	})

	// Selected lines in the diff turn its caption into the action that moves
	// just them, leaving the rest of the file where it is.
	t.Run("line-selection-light", func(t *testing.T) {
		a, tt, updated := newScreenshotHarness(t, false)
		settleShot(t, tt, updated, func() bool {
			return a.diffState != nil && a.diffPatch != "" && !a.diffLoading
		})
		a.diffState.SetSelectedLines(editor.DiffLineRange{Side: editor.DiffNew, Start: 1, End: 2}, true)
		redraw()
		tt.Frame()
		saveScreenshot(t, dir, "36-line-selection-light", tt)
	})

	// A file git does not know is shown as the patch that adds it, and its
	// lines are picked like any other file's.
	t.Run("new-file-line-selection-light", func(t *testing.T) {
		a, tt, updated := newScreenshotHarness(t, false)
		for i, row := range a.changeRows {
			if !row.isHeader() && row.file.Path == "docs/notes.md" {
				a.selectedFile = i
			}
		}
		settleShot(t, tt, updated, func() bool {
			return a.diffState != nil && a.diffPatch != "" && !a.diffLoading
		})
		a.diffState.SetSelectedLines(editor.DiffLineRange{Side: editor.DiffNew, Start: 4, End: 5}, true)
		redraw()
		tt.Frame()
		saveScreenshot(t, dir, "37-new-file-lines-light", tt)
	})

	// Independent clicks mark only their own changes; the context line between
	// them stays outside both the selection and its patch.
	t.Run("line-selection-mode-light", func(t *testing.T) {
		a, tt, updated := newScreenshotHarness(t, false)
		settleShot(t, tt, updated, func() bool {
			return a.diffState != nil && a.diffPatch != "" && !a.diffLoading
		})
		if err := tt.Click("Select changes"); err != nil {
			t.Fatalf("enter the multi-line mode: %v", err)
		}
		redraw()
		tt.Frame()
		for _, line := range []editor.DiffLineRange{
			{Side: editor.DiffNew, Start: 1, End: 1},
			{Side: editor.DiffNew, Start: 3, End: 3},
		} {
			// The editor sets its native range before reporting each gutter click.
			a.diffState.SetSelectedLines(line, true)
			a.extendLineSelection(a.diffState, line)
			redraw()
			tt.Frame()
		}
		saveScreenshot(t, dir, "40-lines-mode-light", tt)
	})

	t.Run("history-light", func(t *testing.T) {
		a, tt := newScreenshotApp(t, false)
		a.workspaceTab = sectionHistory
		saveScreenshot(t, dir, "04-history-light", tt)
	})

	t.Run("graph-light", func(t *testing.T) {
		a, tt, updated := newScreenshotHarness(t, false)
		a.workspaceTab = sectionGraph
		settleShot(t, tt, updated, func() bool {
			return !a.commitDiffLoading && a.commitDiffState != nil
		})
		saveScreenshot(t, dir, "05-graph-light", tt)
	})

	t.Run("graph-dark", func(t *testing.T) {
		a, tt, updated := newScreenshotHarness(t, true)
		a.workspaceTab = sectionGraph
		settleShot(t, tt, updated, func() bool {
			return !a.commitDiffLoading && a.commitDiffState != nil
		})
		saveScreenshot(t, dir, "06-graph-dark", tt)
	})

	t.Run("branches-light", func(t *testing.T) {
		a, tt, updated := newScreenshotHarness(t, false)
		a.selectedBranch = 1
		a.workspaceTab = sectionBranches
		redraw()
		tt.Frame()
		settleShot(t, tt, updated, func() bool {
			return !a.branchCommitsLoading && a.branchCommitDiffState != nil
		})
		saveScreenshot(t, dir, "07-branches-light", tt)
	})

	t.Run("branches-chinese-light", func(t *testing.T) {
		t.Cleanup(func() { currentLanguage = defaultLanguage })
		a, tt, updated := newScreenshotHarness(t, false)
		a.settings.Language = "zh-Hans"
		a.selectedBranch = 1
		a.workspaceTab = sectionBranches
		redraw()
		tt.Frame()
		settleShot(t, tt, updated, func() bool {
			return !a.branchCommitsLoading && a.branchCommitDiffState != nil
		})
		saveScreenshot(t, dir, "62-branches-chinese-light", tt)
	})

	// The plus beside Local branches opens one modal naming the new branch
	// and the branch it starts from.
	t.Run("branch-create-modal-light", func(t *testing.T) {
		a, tt, _ := newScreenshotHarness(t, false)
		a.workspaceTab = sectionBranches
		a.openBranchForm("main")
		a.newBranchName = "feature/login"
		redraw()
		tt.Frame()
		saveScreenshot(t, dir, "33-branch-create-modal-light", tt)
	})

	t.Run("worktree-create-modal-light", func(t *testing.T) {
		a, tt := newScreenshotApp(t, false)
		a.settings.VisibleSections = append([]string(nil), workspaceSectionIDs...)
		a.workspaceTab = sectionWorktrees
		a.beginNewWorktree()
		redraw()
		tt.Frame()
		saveScreenshot(t, dir, "54-worktree-create-modal-light", tt)
	})

	t.Run("stash-light", func(t *testing.T) {
		a, tt, updated := newScreenshotHarness(t, false)
		a.workspaceTab = sectionStash
		redraw()
		tt.Frame()
		settleShot(t, tt, updated, func() bool {
			return !a.stashFilesLoading && a.stashDiffState != nil
		})
		saveScreenshot(t, dir, "08-stash-light", tt)
	})

	t.Run("safety-journal-light", func(t *testing.T) {
		a, tt := newScreenshotApp(t, false)
		a.workspaceTab = sectionJournal
		a.snapshot.Operations = []repository.OperationRecord{
			{ID: "0a4b529ee5b54fc98e4d1c18aa3d2f61", Kind: repository.OperationStage, Summary: "Stage all changes", Branch: "main", Status: repository.OperationSucceeded, CreatedAt: time.Date(2026, 11, 10, 9, 50, 0, 0, time.Local).Unix(), UndoKind: repository.UndoRestoreIndex},
			{ID: "0b4b529ee5b54fc98e4d1c18aa3d2f62", Kind: repository.OperationUnstage, Summary: "Unstage internal/app/icons.go", Branch: "main", Status: repository.OperationSucceeded, CreatedAt: time.Date(2026, 11, 10, 9, 48, 0, 0, time.Local).Unix(), UndoKind: repository.UndoRestoreIndex},
			{ID: "0c4b529ee5b54fc98e4d1c18aa3d2f63", Kind: repository.OperationCommit, Summary: "Commit tidy the icons", Branch: "main", Status: repository.OperationSucceeded, CreatedAt: time.Date(2026, 11, 10, 9, 45, 0, 0, time.Local).Unix(), UndoKind: repository.UndoResetHead},
			{ID: "d14b529ee5b54fc98e4d1c18aa3d2f67", Kind: repository.OperationReset, Summary: "hard reset to 8f24c10", Status: repository.OperationSucceeded, CreatedAt: time.Date(2026, 11, 10, 9, 42, 0, 0, time.Local).Unix(), HeadBefore: "8f24c10a1b2c3d4e", HeadAfter: "51c93a7f1e2d3c4b", UndoKind: repository.UndoResetHead, Snapshot: &repository.WorkSnapshot{ID: "snapshot"}},
			{ID: "b8f763ad1c224edcb29a18e06a441f5d", Kind: repository.OperationPatchApply, Summary: "Apply patch", Status: repository.OperationSucceeded, CreatedAt: time.Date(2026, 11, 10, 9, 36, 0, 0, time.Local).Unix(), UndoKind: repository.UndoReversePatch},
			{ID: "324437c49c9848d8b7ce52aa2ab19e2f", Kind: repository.OperationRebase, Summary: "Rebase onto upstream/main", Status: repository.OperationInterrupted, CreatedAt: time.Date(2026, 11, 10, 9, 28, 0, 0, time.Local).Unix()},
		}
		redraw()
		tt.Frame()
		saveScreenshot(t, dir, "80-safety-journal-light", tt)
	})

	t.Run("change-courier-light", func(t *testing.T) {
		a, tt := newScreenshotApp(t, false)
		a.courier.open = true
		a.courier.source = "Custom Patch · 2 files"
		a.courier.patchText = screenshotPatch
		a.courier.destinations = []repository.Worktree{{Path: "/work/review", Name: "review", Branch: "review/docs"}}
		a.courier.destination = "/work/review"
		a.courier.preview = &repository.PatchPreview{Clean: true, Text: screenshotPatch, Files: []repository.PatchFile{{Path: "one.txt", Additions: 2, Deletions: 1}, {Path: "docs/guide.md", Additions: 8, Deletions: 2}}, Additions: 10, Deletions: 3}
		saveScreenshot(t, dir, "81-change-courier-light", tt)
	})

	// The same page in the palette the app ships with.
	t.Run("stash-tokyo-night", func(t *testing.T) {
		a, tt, updated := newScreenshotHarness(t, true)
		a.settings.Theme = defaultTheme
		a.workspaceTab = sectionStash
		redraw()
		tt.Frame()
		settleShot(t, tt, updated, func() bool {
			return !a.stashFilesLoading && a.stashDiffState != nil
		})
		saveScreenshot(t, dir, "35-stash-tokyo-night", tt)
	})

	// The plus beside Saved work opens one modal naming the stash and
	// choosing whether untracked files come with it; an empty name falls
	// back to a timestamped one.
	t.Run("stash-changes-modal-light", func(t *testing.T) {
		a, tt := newScreenshotApp(t, false)
		a.workspaceTab = sectionStash
		a.openStashForm()
		redraw()
		tt.Frame()
		saveScreenshot(t, dir, "34-stash-changes-modal-light", tt)
	})

	t.Run("tags-light", func(t *testing.T) {
		a, tt, updated := newScreenshotHarness(t, false)
		a.settings.VisibleSections = append([]string(nil), workspaceSectionIDs...)
		a.workspaceTab = sectionTags
		settleShot(t, tt, updated, func() bool {
			return a.tagDetails.detail.Name != "" && !a.tagDetails.loading &&
				!a.commitFilesLoading && !a.commitDiffLoading
		})
		saveScreenshot(t, dir, "09-tags-light", tt)
	})

	t.Run("worktrees-light", func(t *testing.T) {
		a, tt := newScreenshotApp(t, false)
		a.settings.VisibleSections = append([]string(nil), workspaceSectionIDs...)
		a.workspaceTab = sectionWorktrees
		saveScreenshot(t, dir, "10-worktrees-light", tt)
	})

	t.Run("menu-file-row", func(t *testing.T) {
		a, tt, updated := newScreenshotHarness(t, false)
		file, ok := tt.Find("main.go")
		if !ok {
			t.Fatal("the fixture has no main.go row")
		}
		// Aim at the visible name, not the label's center, which is beneath
		// the change statistics drawn over the remaining row width.
		tt.RightClickAt(ui.Point{X: file.X + 8, Y: file.Y + file.H/2})
		redraw()
		tt.Frame()
		// The menu selects the row it acts on, whose diff then lands.
		settleShot(t, tt, updated, func() bool {
			return a.diffState != nil && !a.diffLoading
		})
		saveScreenshot(t, dir, "11-menu-file-row", tt)
		tt.CloseMenu()
	})

	t.Run("file-history-light", func(t *testing.T) {
		a, tt, updated := newScreenshotHarness(t, false)
		a.workspaceTab = sectionHistory
		settleShot(t, tt, updated, func() bool {
			return len(a.commitFiles) > 0
		})
		a.openFileHistory("internal/repository/session.go")
		settleShot(t, tt, updated, func() bool {
			return len(a.fileHistoryCommits) > 0 && len(a.fileHistoryFiles) > 0 && a.fileHistoryDiffState != nil
		})
		saveScreenshot(t, dir, "14-file-history-light", tt)
		tt.Resize(720, 800)
		redraw()
		tt.Frame()
		saveScreenshot(t, dir, "14b-file-history-narrow-light", tt)
	})

	t.Run("file-history-dark", func(t *testing.T) {
		a, tt, updated := newScreenshotHarness(t, true)
		a.workspaceTab = sectionHistory
		settleShot(t, tt, updated, func() bool {
			return len(a.commitFiles) > 0
		})
		a.openFileHistory("main.go")
		settleShot(t, tt, updated, func() bool {
			return len(a.fileHistoryCommits) > 0 && len(a.fileHistoryFiles) > 0 && a.fileHistoryDiffState != nil
		})
		saveScreenshot(t, dir, "16-file-history-dark", tt)
		if err := tt.Click("Collapse file history commits"); err != nil {
			t.Fatal(err)
		}
		redraw()
		tt.Frame()
		if err := tt.Click("Collapse changed files"); err != nil {
			t.Fatal(err)
		}
		redraw()
		tt.Frame()
		saveScreenshot(t, dir, "16b-file-history-collapsed-dark", tt)
	})

	t.Run("settings-light", func(t *testing.T) {
		a, tt := newScreenshotApp(t, false)
		a.openSettings()
		redraw()
		tt.Frame()
		saveScreenshot(t, dir, "17-settings-light", tt)
	})

	for _, dark := range []bool{false, true} {
		name := map[bool]string{false: "light", true: "dark"}[dark]
		t.Run("settings-terminal-"+name, func(t *testing.T) {
			a, tt := newScreenshotApp(t, dark)
			a.settings.RestoreTerminals = true
			a.settings.Language = map[bool]string{false: "", true: "zh-Hans"}[dark]
			a.openSettings()
			a.settingsUI.page = settingsPageTerminal
			redraw()
			tt.Frame()
			saveScreenshot(t, dir, "17c-settings-terminal-"+name, tt)
			tt.Scroll(ui.Point{X: 700, Y: 400}, 0, 2000)
			redraw()
			tt.Frame()
			saveScreenshot(t, dir, "17d-settings-terminal-end-"+name, tt)
		})
	}

	t.Run("settings-narrow-light", func(t *testing.T) {
		a, tt := newScreenshotApp(t, false)
		a.openSettings()
		tt.Resize(720, 800)
		redraw()
		tt.Frame()
		saveScreenshot(t, dir, "17b-settings-narrow-light", tt)
	})

	t.Run("settings-language-menu-light", func(t *testing.T) {
		a, tt := newScreenshotApp(t, false)
		a.openSettings()
		redraw()
		tt.Frame()
		if err := tt.Click("English"); err != nil {
			t.Fatal(err)
		}
		redraw()
		tt.Frame()
		saveScreenshot(t, dir, "60-settings-language-menu-light", tt)
	})

	t.Run("settings-french-light", func(t *testing.T) {
		a, tt := newScreenshotApp(t, false)
		a.settings.Language = "fr"
		a.openSettings()
		redraw()
		tt.Frame()
		saveScreenshot(t, dir, "61-settings-french-light", tt)
	})

	t.Run("settings-dark", func(t *testing.T) {
		a, tt := newScreenshotApp(t, true)
		a.settings.Theme = "Tokyo Night"
		a.openSettings()
		redraw()
		tt.Frame()
		saveScreenshot(t, dir, "18-settings-dark", tt)
	})

	for _, themeName := range []string{"GitHub Light", "High Contrast Light", "High Contrast"} {
		t.Run("changes-"+strings.ToLower(strings.ReplaceAll(themeName, " ", "-")), func(t *testing.T) {
			a, tt := newScreenshotApp(t, false)
			a.settings.Theme = themeName
			a.review.files["ui/appevents.go"] = true
			redraw()
			tt.Frame()
			saveScreenshot(t, dir, "theme-"+strings.ToLower(strings.ReplaceAll(themeName, " ", "-")), tt)
		})
	}

	t.Run("theme-menu-light-to-dark", func(t *testing.T) {
		a, tt := newScreenshotApp(t, false)
		tt.Resize(1280, 900)
		a.settings.Theme = "GitHub Light"
		redraw()
		tt.Frame()
		if err := tt.Click("Theme"); err != nil {
			t.Fatal(err)
		}
		redraw()
		tt.Frame()
		saveScreenshot(t, dir, "theme-menu-light-to-dark", tt)
	})

	t.Run("settings-search-exclusions-dark", func(t *testing.T) {
		a, tt := newScreenshotApp(t, true)
		a.settings.SearchExcludedDirectories = []string{"cooked", "dist", "node_modules"}
		a.openSettings()
		redraw()
		tt.Frame()
		if err := tt.Click("Editor settings"); err != nil {
			t.Fatal(err)
		}
		redraw()
		tt.Frame()
		saveScreenshot(t, dir, "77-settings-search-exclusions-dark", tt)
	})

	t.Run("settings-custom-editor-dark", func(t *testing.T) {
		a, tt := newScreenshotApp(t, true)
		a.settingsUI.page = settingsPageEditor
		a.openSettings()
		redraw()
		tt.Frame()
		if err := tt.Click("Add custom editor"); err != nil {
			t.Fatal(err)
		}
		a.settingsUI.customEditorFormName = "Fleet"
		a.settingsUI.customEditorFormCommand = "fleet --project {{filename}}"
		redraw()
		tt.Frame()
		saveScreenshot(t, dir, "78-settings-custom-editor-dark", tt)
	})

	t.Run("settings-language-server-catalog-dark", func(t *testing.T) {
		a, tt := newScreenshotApp(t, true)
		a.settingsUI.page = settingsPageEditor
		a.openSettings()
		redraw()
		tt.Frame()
		tt.Scroll(ui.Point{X: 700, Y: 480}, 0, 1800)
		redraw()
		tt.Frame()
		saveScreenshot(t, dir, "79-settings-language-server-catalog-dark", tt)
	})

	t.Run("settings-go-language-server-catalog-dark", func(t *testing.T) {
		a, tt := newScreenshotApp(t, true)
		a.settingsUI.page = settingsPageEditor
		a.openSettings()
		a.lsp.catalogQuery = "gopls"
		a.lsp.catalogSelected = goLanguageServerID
		redraw()
		tt.Frame()
		tt.Scroll(ui.Point{X: 700, Y: 480}, 0, 1800)
		redraw()
		tt.Frame()
		tt.Scroll(ui.Point{X: 700, Y: 480}, 0, 300)
		redraw()
		tt.Frame()
		saveScreenshot(t, dir, "80-settings-go-language-server-catalog-dark", tt)
	})

	t.Run("settings-french-language-server-catalog-light", func(t *testing.T) {
		a, tt := newScreenshotApp(t, false)
		a.settings.Language = "fr"
		a.settings.LanguageServers = map[string]languageServerSettings{"clangd": {}}
		a.settingsUI.page = settingsPageEditor
		a.openSettings()
		a.lsp.catalogQuery = "clangd"
		a.lsp.catalogSelected = "clangd"
		redraw()
		tt.Frame()
		tt.Scroll(ui.Point{X: 700, Y: 480}, 0, 1800)
		redraw()
		tt.Frame()
		saveScreenshot(t, dir, "83-settings-french-language-server-catalog-light", tt)
	})

	t.Run("settings-custom-language-server-dark", func(t *testing.T) {
		a, tt := newScreenshotApp(t, true)
		a.settingsUI.page = settingsPageEditor
		a.lsp.catalogQuery = "ty"
		a.openSettings()
		a.lsp.customForm = customLanguageServerForm{
			Open: true, Name: "ty", Description: "Astral Python language server",
			Path: "ty, /opt/python/ty", Arguments: "server", Probe: "--version",
			Extensions: ".py=python, .pyi=python", DownloadURL: "https://pypi.org/project/ty/", Enabled: true,
		}
		redraw()
		tt.Frame()
		tt.Scroll(ui.Point{X: 700, Y: 480}, 0, 1800)
		redraw()
		tt.Frame()
		tt.Scroll(ui.Point{X: 700, Y: 480}, 0, -300)
		redraw()
		tt.Frame()
		saveScreenshot(t, dir, "81-settings-custom-language-server-form-dark", tt)

		a.lsp.customForm.Open = false
		a.settings.LanguageServers = map[string]languageServerSettings{
			"custom-ty": {
				Path: "ty, /opt/python/ty", Arguments: []string{"server"}, ProbeArguments: []string{"--version"},
				Custom: &customLanguageServerDefinition{
					Name: "ty", Description: "Astral Python language server", DownloadURL: "https://pypi.org/project/ty/",
					Extensions: map[string]string{".py": "python", ".pyi": "python"},
				},
			},
		}
		a.loadGoLanguageServerDraft()
		a.lsp.catalogQuery = "ty"
		redraw()
		tt.Frame()
		tt.Scroll(ui.Point{X: 700, Y: 480}, 0, 1800)
		redraw()
		tt.Frame()
		saveScreenshot(t, dir, "82-settings-custom-language-server-card-dark", tt)
	})

	t.Run("settings-font-menu-dark", func(t *testing.T) {
		a, tt := newScreenshotApp(t, true)
		a.openSettings()
		redraw()
		tt.Frame()
		if err := tt.Click("Text & fonts settings"); err != nil {
			t.Fatal(err)
		}
		redraw()
		tt.Frame()
		saveScreenshot(t, dir, "65-settings-typography-groups-dark", tt)
		tt.Scroll(ui.Point{X: 700, Y: 400}, 0, 240)
		redraw()
		tt.Frame()
		if err := tt.Click("Search buffer fonts"); err != nil {
			t.Fatal(err)
		}
		redraw()
		tt.Frame()
		tt.Key(ui.Cmd, ui.KeyA)
		tt.Type("mono")
		redraw()
		tt.Frame()
		saveScreenshot(t, dir, "65-settings-font-menu-dark", tt)
	})

	// The accent row is a pick, not a name: the chosen color repaints the
	// dialog itself, so the choice is visible before it is left.
	t.Run("settings-accent-tokyo-night", func(t *testing.T) {
		a, tt := newScreenshotApp(t, true)
		a.settings.Theme = defaultTheme
		a.settings.Accent = "#7c3aed"
		a.openSettings()
		redraw()
		tt.Frame()
		saveScreenshot(t, dir, "49-settings-accent-tokyo-night", tt)
		if err := tt.Click("Custom accent color"); err != nil {
			t.Fatal(err)
		}
		redraw()
		tt.Frame()
		saveScreenshot(t, dir, "49b-settings-custom-accent-tokyo-night", tt)
	})

	// Notifications sit at the window's top right, under the tab bar, with
	// the newest highest: the place the eye goes for what just happened.
	t.Run("notifications-top-right-tokyo-night", func(t *testing.T) {
		s, tt, _, home := newShellShot(t, true, defaultTheme)
		s.activate(s.indexOf(home))
		home.app.notify("success", "Copied commit hash", "9f2c1ab4e7d8c3f0")
		home.app.notify("error", "Git action failed",
			"fatal: Could not read from remote repository.")
		redraw()
		tt.Frame()
		saveScreenshot(t, dir, "51-notifications-top-right-tokyo-night", tt)
	})

	// The command log is text the pointer can select, so a failure can be
	// pasted elsewhere without copying the whole record.
	t.Run("command-log-selection-tokyo-night", func(t *testing.T) {
		a, tt := newScreenshotApp(t, true)
		a.settings.Theme = defaultTheme
		output := "remote: OTP verification is required to access the repository.\n" +
			"remote: Use: ssh git@git.example.com verify_device\n" +
			"remote:\n" +
			"fatal: Could not read from remote repository.\n\n" +
			"Please make sure you have the correct access rights\n" +
			"and the repository exists."
		log := repository.NewCommandLog()
		log.BeginUserCommand("git push")(output, false)
		a.commandLog = log
		a.openCommandLog()
		redraw()
		tt.Frame()
		first, firstOK := tt.Find("remote: OTP verification is required to access the repository.")
		last, lastOK := tt.Find("and the repository exists.")
		if !firstOK || !lastOK {
			t.Fatalf("the log does not show its output: %v", tt.Texts())
		}
		tt.Press(ui.Point{X: first.X + first.W*0.05, Y: first.Y + first.H*0.2}, 0)
		tt.MoveTo(ui.Point{X: last.X + last.W*0.62, Y: last.Y + last.H*0.6})
		tt.Release(ui.Point{X: last.X + last.W*0.62, Y: last.Y + last.H*0.6})
		saveScreenshot(t, dir, "50-command-log-selection-tokyo-night", tt)
	})

	// Page chips show enabled and disabled sections directly.
	t.Run("settings-sections-light", func(t *testing.T) {
		a, tt := newScreenshotApp(t, false)
		a.openSettings()
		redraw()
		tt.Frame()
		if err := tt.Click("Workspace settings"); err != nil {
			t.Fatalf("open Workspace settings: %v", err)
		}
		redraw()
		tt.Frame()
		if err := tt.Click("Show Tags"); err != nil {
			t.Fatalf("toggle the Tags chip: %v", err)
		}
		redraw()
		tt.Frame()
		saveScreenshot(t, dir, "32-settings-sections-light", tt)
		tt.SetDark(true)
		redraw()
		tt.Frame()
		saveScreenshot(t, dir, "32-settings-sections-dark", tt)
		a.moveWorkspaceSection("tags", "code")
		redraw()
		tt.Frame()
		saveScreenshot(t, dir, "32-settings-sections-reordered", tt)
		tt.Resize(1000, 760)
		redraw()
		tt.Frame()
		saveScreenshot(t, dir, "32-settings-sections-narrow", tt)
	})

	// The behavior block, where the switch that turns every shortcut off
	// sits beside the diff and untracked-file preferences.
	t.Run("settings-behavior-light", func(t *testing.T) {
		a, tt := newScreenshotApp(t, false)
		a.openSettings()
		redraw()
		tt.Frame()
		if err := tt.Click("Behavior settings"); err != nil {
			t.Fatalf("open Behavior settings: %v", err)
		}
		redraw()
		tt.Frame()
		saveScreenshot(t, dir, "55-settings-behavior-light", tt)
		if err := tt.Click("Background fetch interval"); err != nil {
			t.Fatal(err)
		}
		redraw()
		tt.Frame()
		saveScreenshot(t, dir, "55b-background-fetch-selector-light", tt)
		if err := tt.Click("Custom fetch interval"); err != nil {
			t.Fatal(err)
		}
		redraw()
		tt.Frame()
		saveScreenshot(t, dir, "55c-background-fetch-custom-light", tt)
	})

	// The version row and the button that opens the releases page; nothing is
	// checked or compared.
	t.Run("settings-updates-light", func(t *testing.T) {
		a, tt := newScreenshotApp(t, false)
		a.openSettings()
		redraw()
		tt.Frame()
		if err := tt.Click("Updates settings"); err != nil {
			t.Fatalf("open Updates settings: %v", err)
		}
		redraw()
		tt.Frame()
		saveScreenshot(t, dir, "57-settings-updates-light", tt)
	})

	// The shortcut reference is one list for every gesture, filterable and
	// switchable off.
	t.Run("keybindings-light", func(t *testing.T) {
		a, tt := newScreenshotApp(t, false)
		a.openKeybindings()
		redraw()
		tt.Frame()
		saveScreenshot(t, dir, "26-keybindings-light", tt)
	})

	t.Run("current-keybindings-light", func(t *testing.T) {
		a, tt := newScreenshotApp(t, false)
		a.settings.VisibleSections = append([]string(nil), workspaceSectionIDs...)
		a.workspaceTab = sectionBranches
		a.openCurrentKeybindings()
		redraw()
		tt.Frame()
		saveScreenshot(t, dir, "26b-current-keybindings-light", tt)
	})

	t.Run("changes-split-light", func(t *testing.T) {
		a, tt := newScreenshotApp(t, false)
		a.toggleDiffLayout()
		redraw()
		tt.Frame()
		saveScreenshot(t, dir, "15-changes-split-light", tt)
	})

	// The commit action bar shows on the row the pointer or the choice is on;
	// choosing a commit in the history puts it there.
	t.Run("history-actions-light", func(t *testing.T) {
		a, tt, updated := newScreenshotHarness(t, false)
		a.workspaceTab = sectionHistory
		redraw()
		tt.Frame()
		if err := tt.Click("Add native file diffs and staging"); err != nil {
			t.Fatal(err)
		}
		settleShot(t, tt, updated, func() bool {
			return a.commitDiffState != nil && !a.commitDiffLoading
		})
		saveScreenshot(t, dir, "20-history-actions-light", tt)
	})

	// A stopped merge: the banner above the two sections, and the resolution
	// toolbar of the conflicted file in the pane.
	t.Run("conflict-light", func(t *testing.T) {
		originalRead := readWorkingFile
		t.Cleanup(func() { readWorkingFile = originalRead })
		readWorkingFile = func(string) ([]byte, error) { return []byte(screenshotConflictFile), nil }

		snapshot := screenshotSnapshot()
		snapshot.Operation = "merge"
		snapshot.Files = []repository.File{
			{Path: "internal/repository/session.go", Status: "UU", Unstaged: true, Tracked: true, HasMergeConflicts: true},
			{Path: "main.go", Status: " M", Unstaged: true, Tracked: true, LinesAdded: 2},
			{Path: "docs/notes.md", Status: "??", Unstaged: true, Added: true},
		}
		a, tt, updated := newScreenshotHarnessFor(t, false, snapshot)
		settleShot(t, tt, updated, func() bool {
			return a.conflictState != nil && len(updated.done) == 0
		})
		saveScreenshot(t, dir, "21-conflict-light", tt)
	})

	// The same conflicted file reviewed rather than edited: the diff of the
	// current side against the incoming one, with the toggle back to the
	// markers.
	t.Run("conflict-review-light", func(t *testing.T) {
		originalRead := readWorkingFile
		t.Cleanup(func() { readWorkingFile = originalRead })
		readWorkingFile = func(string) ([]byte, error) { return []byte(screenshotConflictFile), nil }

		snapshot := screenshotSnapshot()
		snapshot.Operation = "merge"
		snapshot.Files = []repository.File{
			{Path: "internal/repository/session.go", Status: "UU", Unstaged: true, Tracked: true, HasMergeConflicts: true},
			{Path: "main.go", Status: " M", Unstaged: true, Tracked: true, LinesAdded: 2},
			{Path: "docs/notes.md", Status: "??", Unstaged: true, Added: true},
		}
		a, tt, updated := newScreenshotHarnessFor(t, false, snapshot)
		settleShot(t, tt, updated, func() bool {
			return a.conflictState != nil && len(updated.done) == 0
		})
		if err := tt.Click("Review both sides"); err != nil {
			t.Fatal(err)
		}
		settleShot(t, tt, updated, func() bool {
			return a.conflictReview && a.conflictDiffState != nil && len(updated.done) == 0
		})
		saveScreenshot(t, dir, "22-conflict-review-light", tt)
	})

	// The file pane's editor: an untracked file shown as text that is saved
	// as it is typed, with the diff it replaces a Done click away.
	t.Run("file-edit-light", func(t *testing.T) {
		originalRead, originalWrite := readWorkingFile, writeWorkingFile
		t.Cleanup(func() {
			readWorkingFile, writeWorkingFile = originalRead, originalWrite
		})
		readWorkingFile = func(string) ([]byte, error) { return []byte(screenshotEditableFile), nil }
		writeWorkingFile = func(string, []byte) error { return nil }

		snapshot := screenshotSnapshot()
		snapshot.Files = []repository.File{
			{Path: "examples/server/analytics/core/data_mapping.json", Status: "??", Unstaged: true, Added: true},
		}
		a, tt, updated := newScreenshotHarnessFor(t, false, snapshot)
		a.openFileEdit()
		settleShot(t, tt, updated, func() bool {
			return !a.fileEditLoading && a.fileEditState != nil
		})
		if done, ok := tt.Find("Done"); ok {
			tt.ClickAt(ui.Point{X: done.X + done.W/2, Y: done.Y + done.H + 120})
			redraw()
			tt.Frame()
		}
		saveScreenshot(t, dir, "54-file-edit-light", tt)
	})

	// The full-window diff, with the shrink icon at its top right.
	t.Run("diff-fullscreen-light", func(t *testing.T) {
		a, tt := newScreenshotApp(t, false)
		a.openDiffFullscreen()
		redraw()
		tt.Frame()
		saveScreenshot(t, dir, "22-diff-fullscreen-light", tt)
	})

	t.Run("diff-fullscreen-dark", func(t *testing.T) {
		a, tt := newScreenshotApp(t, true)
		a.openDiffFullscreen()
		redraw()
		tt.Frame()
		saveScreenshot(t, dir, "23-diff-fullscreen-dark", tt)
	})

	// The whole-window diff lists the files of the pane it reads, so another
	// one is a click away, and a line between them is dragged.
	t.Run("diff-fullscreen-files-light", func(t *testing.T) {
		a, tt, updated := newScreenshotHarness(t, false)
		a.workspaceTab = sectionHistory
		settleShot(t, tt, updated, func() bool {
			return a.commitDiffState != nil && !a.commitDiffLoading
		})
		a.openDiffFullscreen()
		redraw()
		tt.Frame()
		saveScreenshot(t, dir, "41-diff-files-light", tt)
		if err := tt.Click("Collapse changed files"); err != nil {
			t.Fatal(err)
		}
		redraw()
		tt.Frame()
		saveScreenshot(t, dir, "41b-diff-files-collapsed-light", tt)
	})

	t.Run("diff-fullscreen-files-tokyo-night", func(t *testing.T) {
		a, tt, updated := newScreenshotHarness(t, true)
		a.settings.Theme = defaultTheme
		a.workspaceTab = sectionChanges
		settleShot(t, tt, updated, func() bool {
			return a.diffState != nil && a.diffPatch != "" && !a.diffLoading
		})
		a.openDiffFullscreen()
		redraw()
		tt.Frame()
		saveScreenshot(t, dir, "42-diff-files-tokyo-night", tt)
	})

	t.Run("picker-light", func(t *testing.T) {
		tt := newPickerShot(t, false, "")
		saveScreenshot(t, dir, "12-picker-light", tt)
	})

	t.Run("picker-dark", func(t *testing.T) {
		tt := newPickerShot(t, true, "")
		saveScreenshot(t, dir, "19-picker-dark", tt)
	})

	// A chosen photograph is soft enough to keep the launcher's text and
	// controls readable, and its Settings preview reuses the same bitmap.
	t.Run("picker-background-dark", func(t *testing.T) {
		a, tt := newBackgroundPickerShot(t)
		saveScreenshot(t, dir, "58-picker-background-dark", tt)
		a.openSettings()
		redraw()
		tt.Frame()
		saveScreenshot(t, dir, "59-settings-background-dark", tt)
	})

	t.Run("picker-empty-light", func(t *testing.T) {
		a := newApp(screenshotOpener{snapshot: repository.Snapshot{}})
		a.settings.Theme = "System"
		tt := ui.NewTester(a.view, 1280, 800)
		t.Cleanup(tt.Close)
		tt.SetDark(false)
		redraw()
		tt.Frame()
		saveScreenshot(t, dir, "12b-picker-empty-light", tt)
	})

	// Narrow windows retain the complete path field, Browse action, search
	// field, recent cards, and configured-editor shortcuts.
	t.Run("picker-narrow-dark", func(t *testing.T) {
		a := newApp(screenshotOpener{snapshot: repository.Snapshot{}})
		a.recentRepositories = []recentRepository{
			{Path: "/work/projects/lazygitgo", LastOpened: timeNow()},
			{Path: "/work/project", LastOpened: timeNow() - 3*3600},
		}
		tt := ui.NewTester(a.view, 720, 900)
		t.Cleanup(tt.Close)
		tt.SetDark(true)
		redraw()
		tt.Frame()
		saveScreenshot(t, dir, "19b-picker-narrow-dark", tt)
	})

	t.Run("picker-no-search-results-light", func(t *testing.T) {
		a := newApp(screenshotOpener{snapshot: repository.Snapshot{}})
		a.recentRepositories = []recentRepository{{Path: "/work/project", LastOpened: timeNow()}}
		a.recentFilter = "missing"
		tt := ui.NewTester(a.view, 1280, 800)
		t.Cleanup(tt.Close)
		tt.SetDark(false)
		redraw()
		tt.Frame()
		saveScreenshot(t, dir, "38b-picker-no-search-results-light", tt)
	})

	// Two folders of the same name are told apart by the name each card was
	// given: the first shows its own, the second its folder's.
	t.Run("picker-names-light", func(t *testing.T) {
		a := newApp(screenshotOpener{snapshot: repository.Snapshot{}})
		a.settings.Theme = "System"
		a.recentRepositories = []recentRepository{
			{Path: "/work/client/project", LastOpened: timeNow(), Name: "Client site"},
			{Path: "/work/other/project", LastOpened: timeNow() - 3*3600},
		}
		tt := ui.NewTester(a.view, 1280, 800)
		t.Cleanup(tt.Close)
		tt.SetDark(false)
		saveScreenshot(t, dir, "38-picker-names-light", tt)
	})

	// The card's More menu opens one modal that names the card alone; the
	// folder's own name is offered as the placeholder.
	t.Run("picker-rename-light", func(t *testing.T) {
		a := newApp(screenshotOpener{snapshot: repository.Snapshot{}})
		a.settings.Theme = "System"
		a.recentRepositories = []recentRepository{
			{Path: "/work/client/project", LastOpened: timeNow()},
			{Path: "/work/other/project", LastOpened: timeNow() - 3*3600},
		}
		a.openRecentRename("/work/client/project")
		tt := ui.NewTester(a.view, 1280, 800)
		t.Cleanup(tt.Close)
		tt.SetDark(false)
		saveScreenshot(t, dir, "39-picker-rename-light", tt)
	})

	// While a repository opens the picker steps aside for one loading page.
	t.Run("loading-light", func(t *testing.T) {
		a := newApp(screenshotOpener{snapshot: screenshotSnapshot()})
		a.settings.Theme = "System"
		a.state = stateLoading
		a.path = "/tmp/lazygit_repo"
		tt := ui.NewTester(a.view, 1280, 800)
		t.Cleanup(tt.Close)
		tt.SetDark(false)
		saveScreenshot(t, dir, "24-loading-light", tt)
	})

	// A folder with no Git repository is offered adoption instead of an
	// error, and can still be left alone.
	t.Run("init-prompt-light", func(t *testing.T) {
		a := newApp(screenshotOpener{snapshot: screenshotSnapshot()})
		a.settings.Theme = "System"
		a.recentRepositories = []recentRepository{
			{Path: "/work/design-docs", LastOpened: timeNow()},
		}
		a.offerInitPath = "/work/design-docs"
		tt := ui.NewTester(a.view, 1280, 800)
		t.Cleanup(tt.Close)
		tt.SetDark(false)
		saveScreenshot(t, dir, "25-init-prompt-light", tt)
	})

	// A wrong path must not hide the repositories the user can pick instead.
	t.Run("picker-error-light", func(t *testing.T) {
		tt := newPickerShot(t, false, "not a Git repository")
		saveScreenshot(t, dir, "13-picker-error-light", tt)
	})

	// The commit filter, over the History list it narrows.
	t.Run("history-filter-light", func(t *testing.T) {
		a, tt, updated := newScreenshotHarness(t, false)
		a.workspaceTab = sectionHistory
		a.openCommitFilter(sectionHistory)
		settleShot(t, tt, updated, func() bool {
			return !a.authorsLoading && len(a.authors) > 0
		})
		saveScreenshot(t, dir, "27-history-filter-light", tt)
	})

	t.Run("history-filter-dark", func(t *testing.T) {
		a, tt, updated := newScreenshotHarness(t, true)
		a.workspaceTab = sectionHistory
		a.openCommitFilter(sectionHistory)
		settleShot(t, tt, updated, func() bool {
			return !a.authorsLoading && len(a.authors) > 0
		})
		saveScreenshot(t, dir, "28-history-filter-dark", tt)
	})

	// A narrowed History list, with the filter's chip and match count.
	t.Run("history-filtered-light", func(t *testing.T) {
		a, tt, updated := newScreenshotHarness(t, false)
		a.workspaceTab = sectionHistory
		a.historyFilter.applied = repository.CommitFilter{Query: "native"}
		a.historyFilter.draft = a.historyFilter.applied
		a.historyFilter.limit = repository.SnapshotCommitLimit
		a.runCommitFilter(sectionHistory, "")
		settleShot(t, tt, updated, func() bool {
			return !a.historyFilter.loading && len(a.historyFilter.matches) > 0
		})
		saveScreenshot(t, dir, "29-history-filtered-light", tt)
	})

	// The Graph has the same filter, kept apart from History's: its lanes
	// narrow while History stays whole.
	t.Run("graph-filtered-light", func(t *testing.T) {
		a, tt, updated := newScreenshotHarness(t, false)
		a.workspaceTab = sectionGraph
		a.graphFilter.applied = repository.CommitFilter{Query: "graph"}
		a.graphFilter.draft = a.graphFilter.applied
		a.graphFilter.limit = repository.SnapshotCommitLimit
		a.runCommitFilter(sectionGraph, "")
		settleShot(t, tt, updated, func() bool {
			return !a.graphFilter.loading && len(a.graphFilter.matches) > 0
		})
		saveScreenshot(t, dir, "53-graph-filtered-light", tt)
	})

	// The branch commit list's filter has no branch choice.
	t.Run("branch-filter-light", func(t *testing.T) {
		a, tt, updated := newScreenshotHarness(t, false)
		a.selectedBranch = 1
		a.workspaceTab = sectionBranches
		a.openCommitFilter(sectionBranches)
		settleShot(t, tt, updated, func() bool {
			return !a.authorsLoading && len(a.authors) > 0 && !a.branchCommitsLoading
		})
		saveScreenshot(t, dir, "30-branch-filter-light", tt)
	})

	// The author popup of a repository with many authors must scroll
	// rather than run off the window.
	t.Run("history-filter-authors-light", func(t *testing.T) {
		a, tt, updated := newScreenshotHarness(t, false)
		a.workspaceTab = sectionHistory
		a.openCommitFilter(sectionHistory)
		settleShot(t, tt, updated, func() bool { return !a.authorsLoading })
		authors := make([]string, 0, 40)
		for i := range 40 {
			authors = append(authors, fmt.Sprintf("Contributor %02d", i))
		}
		a.authors = authors
		a.authorsLoading = false
		redraw()
		tt.Frame()
		if err := tt.Click("Filter by author"); err != nil {
			t.Fatal(err)
		}
		redraw()
		tt.Frame()
		saveScreenshot(t, dir, "31-history-filter-authors-light", tt)
	})

	// The window's own chrome: one title bar with the tabs it reads at once,
	// the + that opens a picker, and the window controls.
	t.Run("shell-changes-light", func(t *testing.T) {
		_, tt, _, _ := newShellShot(t, false, "System")
		saveScreenshot(t, dir, "43-shell-light", tt)
	})

	t.Run("shell-changes-narrow-light", func(t *testing.T) {
		_, tt, _, _ := newShellShot(t, false, "System")
		tt.Resize(960, 640)
		redraw()
		tt.Frame()
		saveScreenshot(t, dir, "43b-shell-narrow-light", tt)
	})

	t.Run("shell-changes-tokyo-night", func(t *testing.T) {
		_, tt, _, _ := newShellShot(t, true, defaultTheme)
		saveScreenshot(t, dir, "44-shell-tokyo-night", tt)
	})

	t.Run("shell-update-available-tokyo-night", func(t *testing.T) {
		s, tt, _, _ := newShellShot(t, true, defaultTheme)
		s.availableUpdate = "1.1.0"
		redraw()
		tt.Frame()
		saveScreenshot(t, dir, "63-shell-update-available-tokyo-night", tt)
	})

	t.Run("shell-kanagawa-wave", func(t *testing.T) {
		_, tt, _, _ := newShellShot(t, true, "Nord")
		saveScreenshot(t, dir, "44a-shell-kanagawa-wave", tt)
	})

	t.Run("shell-rose-pine-dawn", func(t *testing.T) {
		_, tt, _, _ := newShellShot(t, false, "Sky")
		saveScreenshot(t, dir, "44aa-shell-rose-pine-dawn", tt)
	})

	t.Run("shell-changes-collapsed-tokyo-night", func(t *testing.T) {
		s, tt, _, _ := newShellShot(t, true, defaultTheme)
		a := s.activeApp()
		a.navPaneCollapsed = true
		a.workspacePaneCollapsed[sectionHistory] = true
		redraw()
		tt.Frame()
		saveScreenshot(t, dir, "44b-shell-collapsed-tokyo-night", tt)
	})

	t.Run("shell-history-collapsed-tokyo-night", func(t *testing.T) {
		s, tt, _, _ := newShellShot(t, true, defaultTheme)
		a := s.activeApp()
		a.workspaceTab = sectionHistory
		a.filePaneCollapsed = true
		redraw()
		tt.Frame()
		saveScreenshot(t, dir, "44c-shell-history-collapsed-tokyo-night", tt)
	})

	t.Run("shell-picker-tokyo-night", func(t *testing.T) {
		s, tt, _, home := newShellShot(t, true, defaultTheme)
		home.app.recentRepositories = []recentRepository{
			{Path: "/tmp/lazygit_repo", LastOpened: timeNow()},
			{Path: "/work/project", LastOpened: timeNow() - 3*3600},
			{Path: "/work/design-docs", LastOpened: timeNow() - 40*86400},
		}
		s.activate(s.indexOf(home))
		saveScreenshot(t, dir, "45-shell-picker-tokyo-night", tt)
	})

	// The tab's own menu, as Chrome opens it: rename, pin, close, close the
	// neighbours, and the repository's path.
	t.Run("shell-tab-menu-tokyo-night", func(t *testing.T) {
		_, tt, _, _ := newShellShot(t, true, defaultTheme)
		if err := tt.RightClick("project"); err != nil {
			t.Fatal(err)
		}
		saveScreenshot(t, dir, "46-shell-tab-menu-tokyo-night", tt)
	})

	// Naming a tab: the same modal the picker's cards use, saying the tab
	// and the card share the name.
	t.Run("shell-tab-rename-tokyo-night", func(t *testing.T) {
		_, tt, _, _ := newShellShot(t, true, defaultTheme)
		if err := tt.RightClick("project"); err != nil {
			t.Fatal(err)
		}
		redraw()
		tt.Frame()
		if err := tt.Click("Rename tab"); err != nil {
			t.Fatal(err)
		}
		redraw()
		tt.Frame()
		saveScreenshot(t, dir, "48-shell-tab-rename-tokyo-night", tt)
	})

	// A page's dialog draws over the page, under the tabs that stay reachable
	// to say where the dialog belongs.
	t.Run("shell-settings-tokyo-night", func(t *testing.T) {
		s, tt, _, _ := newShellShot(t, true, defaultTheme)
		s.activeApp().openSettings()
		saveScreenshot(t, dir, "47-shell-settings-tokyo-night", tt)
	})
}

// newBackgroundPickerShot builds Home with a decoded, persisted image already
// installed, so the fixture measures rendering rather than asynchronous I/O.
func newBackgroundPickerShot(t *testing.T) (*app, *ui.Tester) {
	t.Helper()
	a := newApp(screenshotOpener{snapshot: repository.Snapshot{}})
	a.settings.Theme = "System"
	a.recentRepositories = []recentRepository{
		{Path: "/tmp/lazygit_repo", LastOpened: timeNow()},
		{Path: "/work/project", LastOpened: timeNow() - 3*3600},
		{Path: "/work/design-docs", LastOpened: timeNow() - 40*86400},
	}
	path := filepath.Join(t.TempDir(), "home-background.png")
	writeHomeBackgroundPNG(t, path)
	bitmap, err := readHomeBackground(path)
	if err != nil {
		t.Fatal(err)
	}
	a.settings.HomeBackgroundPath = path
	a.settingsUI.homeBackgroundPath = path
	a.settingsUI.homeBackground = bitmap
	tt := ui.NewTester(a.view, 1280, 800)
	t.Cleanup(tt.Close)
	tt.SetDark(true)
	redraw()
	tt.Frame()
	return a, tt
}

// newPickerShot renders the homepage picker on a short history, with the
// optional message of a failed open above it.
func newPickerShot(t *testing.T, dark bool, errMessage string) *ui.Tester {
	t.Helper()
	a := newApp(screenshotOpener{snapshot: repository.Snapshot{}})
	a.settings.Theme = "System"
	a.recentRepositories = []recentRepository{
		{Path: "/tmp/lazygit_repo", LastOpened: timeNow()},
		{Path: "/work/project", LastOpened: timeNow() - 3*3600},
		{Path: "/work/design-docs", LastOpened: timeNow() - 40*86400},
	}
	if errMessage != "" {
		a.state = stateError
		a.errMessage = errMessage
	}
	tt := ui.NewTester(a.view, 1280, 800)
	t.Cleanup(tt.Close)
	tt.SetDark(dark)
	redraw()
	tt.Frame()
	return tt
}
