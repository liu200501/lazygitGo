package app

import (
	"errors"
	"image"
	"image/color"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

func TestPickerUsesASolidThemeBackground(t *testing.T) {
	a := newApp(fakeOpener{})
	a.settings.Theme = "System"
	tt := ui.NewTester(a.view, 1280, 800)
	t.Cleanup(tt.Close)
	tt.SetDark(true)
	redraw()
	tt.Frame()

	theme := themeForSettings(a.settings, true)
	want := color.RGBA{R: theme.Background.R, G: theme.Background.G, B: theme.Background.B, A: theme.Background.A}
	for _, point := range []image.Point{{X: 40, Y: 120}, {X: 40, Y: 700}, {X: 1240, Y: 400}} {
		got := color.RGBAModel.Convert(tt.Image().At(point.X, point.Y))
		if got != want {
			t.Errorf("picker background at %v = %v, want solid theme background %v", point, got, want)
		}
	}
}

func TestPickerRemoteActionsFollowThePathForm(t *testing.T) {
	a, tt, _ := recentTester(t, recentRepository{Path: "/work/project"})
	a.openWorkbenchTab = func() {}
	for _, stacked := range []bool{false, true} {
		a.pickerStacked = stacked
		redraw()
		tt.Frame()
		browse, found := tt.Find("Browse folder")
		if !found {
			t.Fatal("the repository path action is missing")
		}
		for _, label := range []string{"SSH or Docker", "Workbench"} {
			button, found := tt.Find(label)
			if !found || button.Y < browse.Y+browse.H || button.H < 38 {
				t.Errorf("stacked=%t: invalid %s target after Browse: %+v", stacked, label, button)
			}
		}
	}
}

func TestPickerCreatesMissingFolderThenOffersGitInitialization(t *testing.T) {
	root := filepath.Join(t.TempDir(), "new", "workspace")
	opener := &recordedOpener{
		notRepository: true,
		snapshot:      repository.Snapshot{Root: root, Branch: "main"},
	}
	a := newApp(opener)
	a.state = stateEmpty
	updated := newUpdates()
	a.update = updated.update
	tt := ui.NewTester(a.view, 1280, 800)
	t.Cleanup(tt.Close)
	redraw()
	tt.Frame()

	a.gitAvailable = func() bool { return true }

	a.path = root
	a.openFromPicker()
	redraw()
	tt.Frame()
	if a.confirm == nil || !tt.HasText("Create workspace folder?") || !tt.HasText(root) {
		t.Fatalf("missing path did not open the creation modal: confirm=%+v texts=%q", a.confirm, tt.Texts())
	}
	if _, err := os.Stat(root); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("folder was created before confirmation: %v", err)
	}
	if err := tt.Click("Cancel"); err != nil {
		t.Fatal(err)
	}
	redraw()
	tt.Frame()
	if _, err := os.Stat(root); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("cancel created the folder: %v", err)
	}

	a.openFromPicker()
	redraw()
	tt.Frame()
	if err := tt.Click("Create"); err != nil {
		t.Fatal(err)
	}
	waitForEditorOnlyOpen(t, a, tt, updated)
	if info, err := os.Stat(root); err != nil || !info.IsDir() {
		t.Fatalf("created workspace folder: info=%v err=%v", info, err)
	}
	if !tt.HasText("Folder created") || !tt.HasText("Initialize Git") {
		t.Fatalf("new empty folder has no Git initialization notification: %q", tt.Texts())
	}

	if err := tt.Click("Initialize Git"); err != nil {
		t.Fatal(err)
	}
	for range 12 {
		if a.state == stateReady && !a.editorOnlyWorkspace() && len(updated.done) == 0 {
			break
		}
		updated.waitForUpdate(t)
		redraw()
		tt.Frame()
	}
	if a.state != stateReady || a.editorOnlyWorkspace() {
		t.Fatalf("Git initialization did not upgrade the workspace: state=%v session=%T err=%q", a.state, a.session, a.errMessage)
	}
	if len(opener.inited) != 1 || opener.inited[0] != root {
		t.Fatalf("initialized %v, want %q", opener.inited, root)
	}
}

func TestCreatedFolderDoesNotOfferGitWhenGitIsUnavailable(t *testing.T) {
	root := filepath.Join(t.TempDir(), "workspace")
	opener := &recordedOpener{notRepository: true}
	a := newApp(opener)
	a.state = stateEmpty
	updated := newUpdates()
	a.update = updated.update
	tt := ui.NewTester(a.view, 1280, 800)
	t.Cleanup(tt.Close)
	redraw()
	tt.Frame()

	a.gitAvailable = func() bool { return false }

	a.path = root
	a.openFromPicker()
	redraw()
	tt.Frame()
	if err := tt.Click("Create"); err != nil {
		t.Fatal(err)
	}
	waitForEditorOnlyOpen(t, a, tt, updated)
	updated.pump(t, tt, "the missing Git explanation", func() bool { return tt.HasText("Set up Git") })
	if tt.HasText("Use Git in this folder?") {
		t.Fatalf("Git initialization was offered without Git on PATH: %q", tt.Texts())
	}
	if !tt.HasText("Git is not installed") || !tt.HasText("Set up Git") {
		t.Fatalf("missing Git was not explained with a download link: %q", tt.Texts())
	}
}

// While a repository opens, the picker is not shown as a working form: the
// whole page becomes one loading screen, with a way back if it takes too long.
func TestPickerShowsOnlyTheLoadingPageWhileOpening(t *testing.T) {
	release := make(chan struct{})
	a := newApp(fakeOpener{
		release: release,
		result:  openResult{snapshot: repository.Snapshot{Root: "/w/slow", Branch: "main"}},
	})
	a.state = stateEmpty
	a.recentRepositories = []recentRepository{{Path: "/w/slow", LastOpened: timeNow()}}
	updated := newUpdates()
	a.update = updated.update
	tt := ui.NewTester(a.view, 1280, 800)
	t.Cleanup(tt.Close)
	redraw()
	tt.Frame()

	if err := tt.Click("/w/slow"); err != nil {
		t.Fatal(err)
	}
	redraw()
	tt.Frame()
	texts := strings.Join(tt.Texts(), " ")
	for _, gone := range []string{"Ready when you are.", "Browse folder", "Recent repositories"} {
		if strings.Contains(texts, gone) {
			t.Fatalf("the picker still shows %q while opening: %v", gone, tt.Texts())
		}
	}
	if _, found := tt.Find("Opening repository"); a.state != stateLoading || !found || tt.HasText("Reading branches, changes and history…") {
		t.Fatalf("the loading page is missing: state=%v texts=%v", a.state, tt.Texts())
	}

	// Cancel stops the open and puts the picker back.
	if err := tt.Click("Cancel"); err != nil {
		t.Fatal(err)
	}
	redraw()
	tt.Frame()
	if a.state != stateEmpty {
		t.Fatalf("Cancel left state %v, want the picker", a.state)
	}
	if !strings.Contains(strings.Join(tt.Texts(), " "), "Ready when you are.") {
		t.Fatalf("the picker did not come back after Cancel: %v", tt.Texts())
	}

	// Escape is the keyboard way back from the loading page.
	a.state = stateLoading
	redraw()
	tt.Frame()
	tt.Key(0, ui.KeyEscape)
	redraw()
	tt.Frame()
	if a.state != stateEmpty {
		t.Fatalf("Escape left state %v, want the picker", a.state)
	}
	close(release)
}

func TestRecentCardMoreMenuKeepsRepositoryActions(t *testing.T) {
	a, tt, _ := recentTester(t, recentRepository{Path: "/work/project", LastOpened: timeNow()})
	a.openTab = func(string, openPolicy) {}
	redraw()
	tt.Frame()
	if err := tt.Click("More actions /work/project"); err != nil {
		t.Fatal(err)
	}
	redraw()
	tt.Frame()
	for _, action := range []string{
		"Open", "Open in editor", "Open in new tab", "Open worktree",
		"Copy path", "Rename", "Remove from list",
	} {
		if !tt.HasText(action) {
			t.Errorf("the More menu lost %q: %v", action, tt.Menu())
		}
	}
}

// A card's More menu keeps removal available without a permanent trash icon.
func TestRecentCardMoreMenuRemovesTheEntry(t *testing.T) {
	a, tt, _ := recentTester(t,
		recentRepository{Path: "/w/keep", LastOpened: timeNow()},
		recentRepository{Path: "/w/hide", LastOpened: timeNow()},
	)
	if err := tt.Click("More actions /w/hide"); err != nil {
		t.Fatalf("open the card actions: %v", err)
	}
	redraw()
	tt.Frame()
	if err := chooseMenuPath(tt, "Remove from list"); err != nil {
		t.Fatalf("remove from the card actions: %v", err)
	}
	// The removal is deferred to the next build pass.
	redraw()
	tt.Frame()
	redraw()
	tt.Frame()
	texts := strings.Join(tt.Texts(), " ")
	if strings.Contains(texts, "/w/hide") {
		t.Fatalf("the More menu did not remove the entry: %v", tt.Texts())
	}
	if !strings.Contains(texts, "/w/keep") {
		t.Fatalf("the other entry went with it: %v", tt.Texts())
	}
	if len(a.recentRepositories) != 1 {
		t.Fatalf("history not updated: %+v", a.recentRepositories)
	}
	if a.state != stateEmpty {
		t.Fatalf("removing an entry must not open it: state=%v", a.state)
	}
}

// A Git-only open still offers initialization and can open the new repository.
func TestGitOnlyPlainFolderOffersInitialization(t *testing.T) {
	opener := &recordedOpener{
		notRepository: true,
		snapshot:      repository.Snapshot{Root: "/w/plain", Branch: "main"},
	}
	a := newApp(opener)
	a.state = stateEmpty
	a.path = "/w/plain"
	updated := newUpdates()
	a.update = updated.update
	tt := ui.NewTester(a.view, 1280, 800)
	t.Cleanup(tt.Close)
	redraw()
	tt.Frame()

	a.beginOpen()
	for range 8 {
		if a.state == stateEmpty && a.offerInitPath != "" {
			break
		}
		updated.waitForUpdate(t)
		redraw()
		tt.Frame()
	}
	redraw()
	tt.Frame()
	if a.offerInitPath != "/w/plain" {
		t.Fatalf("a plain folder raised no offer: state=%v offer=%q err=%q",
			a.state, a.offerInitPath, a.errMessage)
	}
	texts := strings.Join(tt.Texts(), " ")
	for _, want := range []string{"This folder is not a Git repository", "/w/plain", "Initialize repository"} {
		if !strings.Contains(texts, want) {
			t.Errorf("the offer does not say %q: %v", want, tt.Texts())
		}
	}

	if err := tt.Click("Initialize repository"); err != nil {
		t.Fatal(err)
	}
	for range 8 {
		if a.state == stateReady && len(updated.done) == 0 {
			break
		}
		updated.waitForUpdate(t)
		redraw()
		tt.Frame()
	}
	if a.state != stateReady {
		t.Fatalf("initializing did not open the repository: state=%v err=%q", a.state, a.errMessage)
	}
	if len(opener.inited) != 1 || opener.inited[0] != "/w/plain" {
		t.Fatalf("initialized %v, want the offered folder", opener.inited)
	}
	if a.path != "/w/plain" {
		t.Fatalf("opened %q, want the initialized folder", a.path)
	}
}

// Not now leaves the folder alone and keeps the picker on screen.
func TestPlainFolderCanBeLeftAlone(t *testing.T) {
	a, tt, _ := recentTester(t, recentRepository{Path: "/w/plain", LastOpened: timeNow()})
	a.offerInitPath = "/w/plain"
	redraw()
	tt.Frame()
	if err := tt.Click("Not now"); err != nil {
		t.Fatal(err)
	}
	redraw()
	tt.Frame()
	if a.offerInitPath != "" {
		t.Fatalf("the offer survived Not now: %q", a.offerInitPath)
	}
	if a.state != stateEmpty {
		t.Fatalf("Not now changed the state: %v", a.state)
	}
	if !strings.Contains(strings.Join(tt.Texts(), " "), "Ready when you are.") {
		t.Fatalf("the picker is gone: %v", tt.Texts())
	}
}

// A failed initialization explains itself instead of leaving the page blank.
func TestInitializationFailureIsShown(t *testing.T) {
	opener := &recordedOpener{
		notRepository: true,
		initErr:       errors.New("permission denied"),
	}
	a := newApp(opener)
	a.offerInitPath = "/w/plain"
	updated := newUpdates()
	a.update = updated.update
	tt := ui.NewTester(a.view, 1280, 800)
	t.Cleanup(tt.Close)
	redraw()
	tt.Frame()

	if err := tt.Click("Initialize repository"); err != nil {
		t.Fatal(err)
	}
	for range 8 {
		if a.state == stateError && len(updated.done) == 0 {
			break
		}
		updated.waitForUpdate(t)
		redraw()
		tt.Frame()
	}
	redraw()
	tt.Frame()
	if a.state != stateError || !strings.Contains(a.errMessage, "permission denied") {
		t.Fatalf("init failure state=%v message=%q", a.state, a.errMessage)
	}
	if !strings.Contains(strings.Join(tt.Texts(), " "), "permission denied") {
		t.Fatalf("the failure is not on screen: %v", tt.Texts())
	}
}

// Closing a repository returns this window to the picker, where another one
// can be opened, and clears the old one's snapshot.
func TestClosingRepositoryReturnsToThePicker(t *testing.T) {
	h := menuTestApp(t)
	h.app.closeRepository()
	h.refresh()
	if h.app.state != stateEmpty {
		t.Fatalf("closing left state %v, want the picker", h.app.state)
	}
	if h.app.session != nil || h.app.snapshot.Root != "" {
		t.Fatalf("the closed repository is still held: session=%v root=%q",
			h.app.session != nil, h.app.snapshot.Root)
	}
	if h.app.path != "" {
		t.Fatalf("the closed repository's path survived: %q", h.app.path)
	}
	texts := strings.Join(h.texts(), " ")
	for _, want := range []string{"Ready when you are.", nativePath("/work/project")} {
		if !strings.Contains(texts, want) {
			t.Errorf("the picker does not show %q after closing: %v", want, h.texts())
		}
	}

	// The same window opens another repository afterwards.
	h.app.path = "/work/second"
	openFixture(t, h.tester)
	h.settle(t)
	if h.app.state != stateReady {
		t.Fatalf("the window could not open another repository: state=%v err=%q",
			h.app.state, h.app.errMessage)
	}
}

// A card's menu opens its repository in a tab of its own; the picker no
// longer grows whole windows, which the window's own + and tabs replace.
func TestPickerOffersNewTab(t *testing.T) {
	a, tt, _ := recentTester(t, recentRepository{Path: "/w/one", LastOpened: timeNow()})
	var opened []string
	a.openTab = func(path string, policy openPolicy) {
		if policy != openAllowPlainEditor {
			t.Errorf("Home opened a new tab using policy %v", policy)
		}
		opened = append(opened, path)
	}
	redraw()
	tt.Frame()

	if tt.HasText("New window") {
		t.Fatalf("the picker still offers a new window: %v", tt.Texts())
	}
	if err := tt.RightClick("/w/one"); err != nil {
		t.Fatal(err)
	}
	redraw()
	tt.Frame()
	if !tt.HasText("Open in new tab") {
		t.Fatalf("a card's menu offers no new tab: %v", tt.Texts())
	}
	if err := tt.Click("Open in new tab"); err != nil {
		t.Fatal(err)
	}
	if len(opened) != 1 || opened[0] != "/w/one" {
		t.Fatalf("the card opened %v, want its repository in a new tab", opened)
	}
}

// Daily Git and utility actions have direct buttons. Settings stays in the
// workspace header; terminal, shortcuts and the command log share the bottom
// island. The terminal icon is the only entry to its persistent bottom dock.
func TestWorkspaceUtilityButtonsHaveDirectHomes(t *testing.T) {
	h := menuTestApp(t)
	for _, label := range []string{"Fetch", "Pull", "Push", "Refresh", "Theme", "Settings"} {
		if _, found := h.tester.Find(label); !found {
			t.Errorf("the workspace lost the header action %q", label)
		}
	}
	settings, _ := h.tester.Find("Settings")
	if more, found := h.tester.Find("More actions"); found && more.Y == settings.Y {
		t.Error("the workspace header still has the redundant More actions button")
	}
	log, found := h.tester.Find("Command log")
	if !found {
		t.Fatal("the status bar lost the command log")
	}
	terminal, found := h.tester.Find("Toggle terminal")
	if !found {
		t.Error("the status bar lost the docked Terminal button")
	} else if terminal.Y+terminal.H/2 != log.Y+log.H/2 {
		t.Errorf("the Terminal button is not centered in the bottom island: button=%+v log=%+v", terminal, log)
	}
	for _, label := range []string{"Keyboard shortcuts"} {
		button, found := h.tester.Find(label)
		if !found {
			t.Errorf("the status bar lost %q", label)
			continue
		}
		if button.Y+button.H/2 != log.Y+log.H/2 {
			t.Errorf("%q is not centered in the bottom island: button=%+v log=%+v", label, button, log)
		}
	}
}

func TestWorkspaceUtilityButtonsExecute(t *testing.T) {
	h := menuTestApp(t)

	if err := h.tester.Click("Keyboard shortcuts"); err != nil {
		t.Fatal(err)
	}
	h.refresh()
	if !h.app.keybindingsOpen {
		t.Fatal("the status-bar shortcut button did not open the reference")
	}
	if err := h.tester.Click("Done"); err != nil {
		t.Fatal(err)
	}
	h.refresh()

	if err := h.tester.Click("Settings"); err != nil {
		t.Fatal(err)
	}
	h.refresh()
	if !h.app.settingsUI.open {
		t.Fatal("the header settings button did not open settings")
	}
}
