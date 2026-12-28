package app

import (
	"fmt"
	"image/color"
	"math"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	st "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
	"github.com/FleetingEcho/lazygitGo/internal/workspace"
)

func TestShellStartsOnThePicker(t *testing.T) {
	drawnWindowControls(t)
	s, tt, _ := newShellTester(t, repository.Snapshot{Root: nativePath("/work/project")})

	if len(s.tabs) != 1 || s.tabs[0].repository() {
		t.Fatalf("the window did not start on one picker page: %d tabs", len(s.tabs))
	}
	if s.activeTab() != s.tabs[0] {
		t.Fatal("the picker is not the page on screen")
	}
	wanted := []string{"Home", "New tab", "Check for updates",
		"Minimize window", "Maximize window", "Full screen", "Close window"}
	wanted = append(wanted, "Ready when you are.", "Command line")
	for _, want := range wanted {
		if _, found := tt.Find(want); !found {
			t.Errorf("the window chrome lost %q: %v", want, tt.Texts())
		}
	}
	// The lone picker cannot be closed, so it carries no close control.
	if tt.HasText("Close tab") {
		t.Errorf("the lone picker offers a close control: %v", tt.Texts())
	}
}

func TestShellUpdateButtonAdvertisesAndOpensAnAvailableUpdate(t *testing.T) {
	s, tt, _ := newShellTester(t, repository.Snapshot{Root: nativePath("/work/project")})
	checks := 0
	s.checkForUpdates = func() { checks++ }
	s.availableUpdate = "1.1.0"
	redraw()
	tt.Frame()

	updater, found := tt.Find("Update available")
	if !found {
		t.Fatalf("the title bar did not advertise the update: %v", tt.Texts())
	}
	plus, found := tt.Find("New tab")
	if !found {
		t.Fatal("the title bar lost the new-tab button")
	}
	if updater.X <= plus.X || updater.X < float32(tt.Image().Bounds().Dx())/2 {
		t.Fatalf("the updater is not in the title bar's right area: updater=%+v plus=%+v", updater, plus)
	}
	if err := tt.Click("Update available"); err != nil {
		t.Fatal(err)
	}
	if checks != 1 {
		t.Fatalf("clicking the update icon checked %d times, want 1", checks)
	}
	danger := themeForSettings(s.settings, false).Danger
	if !rectHasColor(tt, "Update available", danger) {
		t.Error("the available-update button has no red reminder badge")
	}
	// The badge belongs over the icon's top-right corner, not in a separate
	// centered slot beside it where it is easy to mistake for ordinary chrome.
	danger = danger.SRGB()
	image := tt.Image()
	badgeVisible := false
	for y := max(int(updater.Y), 0); y < min(int(updater.Y+updater.H/3), image.Bounds().Dy()) && !badgeVisible; y++ {
		for x := max(int(updater.X+updater.W/2), 0); x < min(int(updater.X+updater.W), image.Bounds().Dx()); x++ {
			pixel := color.RGBAModel.Convert(image.At(x, y)).(color.RGBA)
			if colorChannelDelta(pixel.R, danger.R) <= 48 &&
				colorChannelDelta(pixel.G, danger.G) <= 48 &&
				colorChannelDelta(pixel.B, danger.B) <= 48 {
				badgeVisible = true
				break
			}
		}
	}
	if !badgeVisible {
		t.Error("the red reminder badge is not over the update icon's top-right corner")
	}
	s.availableUpdate = ""
	redraw()
	tt.Frame()
	if rectHasColor(tt, "Check for updates", themeForSettings(s.settings, false).Danger) {
		t.Error("the red update badge survived after the available version was cleared")
	}
}

func TestShellBackgroundPageUpdatesDoNotRepaintActiveTab(t *testing.T) {
	s := newShell(pathOpener{})
	repaints := 0
	// Window.Update always repaints, even when its callback changes nothing.
	// RunOnMain only runs the callback; keep those different semantics visible
	// here without needing a native window in the test.
	s.update = func(fn func()) { fn(); repaints++ }
	s.postMain = func(fn func()) { fn() }
	s.invalidate = func() { repaints++ }
	startWithoutTerminals(s)
	first := readyShellTab(s, nativePath("/work/first"))
	second := readyShellTab(s, nativePath("/work/second"))
	s.active = s.indexOf(second)

	first.app.update(func() {
		first.app.snapshot.Files = []repository.File{{Path: "background.txt", Status: "M", Tracked: true}}
	})
	if repaints != 0 {
		t.Fatal("a background page's content update repainted the active tab")
	}
	first.app.update(func() {
		first.app.snapshot.Root = nativePath("/work/renamed")
	})
	if repaints != 1 {
		t.Fatalf("a background tab title change caused %d frames, want 1", repaints)
	}
	second.app.update(func() {})
	if repaints != 2 {
		t.Fatalf("an active page update caused %d total frames, want 2", repaints)
	}
}

// Clicking a pill brings its page to the front, as the strip's tabs do in a
// browser.
func TestShellClickingATabSwitchesPages(t *testing.T) {
	s, tt, _ := newShellTester(t, repository.Snapshot{Root: nativePath("/work/project")})
	first := readyShellTab(s, nativePath("/work/first"))
	second := readyShellTab(s, nativePath("/work/second"))
	s.activate(s.indexOf(first))
	redraw()
	tt.Frame()

	if err := tt.Click("second"); err != nil {
		t.Fatal(err)
	}
	redraw()
	tt.Frame()
	if s.activeTab() != second {
		t.Fatalf("clicking the tab did not switch the page: %s", s.tabTitles())
	}
	if !tt.HasText("second") {
		t.Fatalf("the second page did not draw: %v", tt.Texts())
	}
}

// The close control on the page's own pill puts that page away and brings the
// page beside it to the front, as the × on a browser tab does.
func TestShellTabCloseControlClosesThePage(t *testing.T) {
	s, tt, _ := newShellTester(t, repository.Snapshot{Root: nativePath("/work/project")})
	first := readyShellTab(s, nativePath("/work/first"))
	second := readyShellTab(s, nativePath("/work/second"))
	s.activate(s.indexOf(second))
	redraw()
	tt.Frame()

	if err := tt.Click("Close tab second"); err != nil {
		t.Fatal(err)
	}
	redraw()
	tt.Frame()
	if s.indexOf(second) >= 0 {
		t.Fatalf("the close control left %v", s.tabTitles())
	}
	if s.activeTab() != first {
		t.Fatalf("the window did not move to the neighbour: %v", s.tabTitles())
	}

	// The same control puts the last repository away, leaving the picker.
	if err := tt.Click("Close tab first"); err != nil {
		t.Fatal(err)
	}
	redraw()
	tt.Frame()
	if len(s.tabs) != 1 || s.tabs[0].repository() {
		t.Fatalf("closing the last page from its pill left %v", s.tabTitles())
	}
	if !tt.HasText("Ready when you are.") {
		t.Fatalf("the picker is not on screen after the close: %v", tt.Texts())
	}
}

func tabCenter(t *testing.T, tt *ui.Tester, label string) (float32, float32) {
	t.Helper()
	r, ok := tt.Find(label)
	if !ok {
		t.Fatalf("missing tab control %q", label)
	}
	return r.X + r.W/2, r.Y + r.H/2
}

func middleClickTab(t *testing.T, tt *ui.Tester, label string) {
	t.Helper()
	x, y := tabCenter(t, tt, label)
	tt.PressButton(ui.Point{X: x, Y: y}, 2, 1)
	tt.ReleaseButton(ui.Point{X: x, Y: y}, 2)
}

func TestShellMiddleClickClosesOnlyTheTargetTab(t *testing.T) {
	s, tt, _ := newShellTester(t, repository.Snapshot{})
	home := s.activeTab()
	first := readyShellTab(s, nativePath("/work/first"))
	second := readyShellTab(s, nativePath("/work/second"))
	overview := newSettledShellTab(s, "")
	overview.app.overview = newOverviewState()
	s.tabs = append(s.tabs, overview)
	s.activateTab(first)
	redraw()
	tt.Frame()

	x, y := tabCenter(t, tt, "second")
	tt.PressButton(ui.Point{X: x, Y: y}, 2, 1)
	redraw()
	tt.Frame()
	if len(s.tabs) != 4 || s.activeTab() != first {
		t.Fatal("middle press changed the tabs before release")
	}
	tt.CancelPress()
	redraw()
	tt.Frame()
	tt.PressButton(ui.Point{X: x, Y: y}, 2, 1)
	tx, ty := tabCenter(t, tt, "first")
	tt.ReleaseButton(ui.Point{X: tx, Y: ty}, 2)
	redraw()
	tt.Frame()
	if len(s.tabs) != 4 || s.activeTab() != first {
		t.Fatal("canceled or off-tab release changed the tabs")
	}
	middleClickTab(t, tt, "second")
	if _, visible := tt.Find("second"); visible {
		t.Fatal("the closed repository tab is still visible after release")
	}
	if len(s.tabs) != 3 || s.indexOf(second) >= 0 || s.activeTab() != first {
		t.Fatalf("middle click on inactive repository left %s", s.tabTitles())
	}
	middleClickTab(t, tt, "Overview")
	middleClickTab(t, tt, "Home")
	if len(s.tabs) != 1 || s.activeTab() != first || s.indexOf(overview) >= 0 || s.indexOf(home) >= 0 {
		t.Fatalf("closing inactive Overview and Home left %s", s.tabTitles())
	}
	middleClickTab(t, tt, "Close tab first")
	picker := s.activeTab()
	if len(s.tabs) != 1 || picker == first || !picker.isHome() {
		t.Fatalf("closing over the nested close button left %s", s.tabTitles())
	}
	middleClickTab(t, tt, "Home")
	if len(s.tabs) != 1 || s.activeTab() != picker {
		t.Fatal("middle click closed the last Home tab")
	}
}

// The + button opens the picker, and opening a repository that already has a
// page jumps to that page instead of adding a duplicate.
func TestShellPlusOpensThePickerAndClaimsAnOpenRepository(t *testing.T) {
	s, tt, updated := newShellTester(t, repository.Snapshot{Root: nativePath("/work/project")})
	openShellRepo(t, s, tt, updated, nativePath("/work/project"))
	if len(s.tabs) != 1 || !s.tabs[0].repository() {
		t.Fatalf("the first repository did not take the picker's page: %d tabs", len(s.tabs))
	}

	if err := tt.Click("New tab"); err != nil {
		t.Fatal(err)
	}
	redraw()
	tt.Frame()
	if len(s.tabs) != 2 || s.activeTab().repository() {
		t.Fatalf("+ did not open a picker page: %d tabs", len(s.tabs))
	}

	// The same folder, opened from the new picker, is already on screen: the
	// window switches to its page and puts the spare picker away.
	s.activeApp().path = nativePath("/work/project")
	s.activeApp().beginOpen()
	redraw()
	tt.Frame()
	if len(s.tabs) != 1 {
		t.Fatalf("the duplicate open left %d tabs, want the repository's one", len(s.tabs))
	}
	if !s.activeTab().repository() || s.activeTab().path() != nativePath("/work/project") {
		t.Fatalf("the window did not switch to the open repository: %+v", s.activeTab())
	}

	// A folder that is not open yet becomes the picker's own page.
	if err := tt.Click("New tab"); err != nil {
		t.Fatal(err)
	}
	redraw()
	tt.Frame()
	openShellRepo(t, s, tt, updated, nativePath("/work/another"))
	if len(s.tabs) != 2 || s.activeTab().path() != nativePath("/work/another") {
		t.Fatalf("a new repository did not take the picker's page: %s", s.tabTitles())
	}
}

func TestSecondInstanceOpensOrActivatesRepositoryTab(t *testing.T) {
	s, tt, updated := newShellTester(t, repository.Snapshot{})
	parent := t.TempDir()
	firstPath := filepath.Join(parent, "first")
	openShellRepo(t, s, tt, updated, firstPath)

	// The second process forwards both its path and working directory. Its
	// relative argument must not be resolved against the first app's directory.
	s.openSecondInstance([]string{"./second repository"}, parent)
	second := s.activeApp()
	for range 12 {
		if second.state == stateReady && len(updated.done) == 0 {
			break
		}
		updated.waitForUpdate(t)
		redraw()
		tt.Frame()
	}
	redraw()
	tt.Frame()
	secondPath := filepath.Join(parent, "second repository")
	if len(s.tabs) != 2 || s.active != 1 || second.path != secondPath {
		t.Fatalf("second launch did not open a new repository tab: tabs=%d active=%d path=%q", len(s.tabs), s.active, second.path)
	}

	s.activate(0)
	s.openSecondInstance([]string{filepath.Join(parent, ".", "second repository")}, "/some/other/directory")
	if len(s.tabs) != 2 || s.active != 1 {
		t.Fatalf("an already open repository was duplicated: tabs=%d active=%d", len(s.tabs), s.active)
	}

	s.openSecondInstance(nil, parent)
	if len(s.tabs) != 2 || s.active != 1 {
		t.Fatalf("a plain second launch changed the tabs: tabs=%d active=%d", len(s.tabs), s.active)
	}
}

// A page is recognised by the folder it resolves to, so a path written another
// way is still the same repository.
func TestShellClaimsAReformattedPath(t *testing.T) {
	s, tt, updated := newShellTester(t, repository.Snapshot{Root: nativePath("/work/project")})
	openShellRepo(t, s, tt, updated, nativePath("/work/project"))

	if err := tt.Click("New tab"); err != nil {
		t.Fatal(err)
	}
	redraw()
	tt.Frame()
	s.activeApp().path = nativePath("/work/./project")
	s.activeApp().beginOpen()
	redraw()
	tt.Frame()
	if len(s.tabs) != 1 || !s.activeTab().repository() {
		t.Fatalf("a reformatted path opened a second page: %d tabs", len(s.tabs))
	}
}

func TestShellRemoteWorkspaceIdentityUsesProfileAndPOSIXRoot(t *testing.T) {
	s := newShell(pathOpener{})
	startWithoutTerminals(s)
	first := readyShellTab(s, nativePath("/work/project"))
	first.app.location = workspace.Location{Kind: workspace.SSH, ProfileID: "first", Root: "/work/project"}
	first.app.path = first.app.location.String()

	canonical := "ssh://first/work/project"
	if got := cleanRepoPath("ssh://first/work/./project/../project"); got != canonical {
		t.Fatalf("canonical remote identity = %q, want %q", got, canonical)
	}
	if existing := s.tabForPath("ssh://first/work/./project", nil); existing != first {
		t.Fatalf("canonical remote open did not find its existing tab: %+v", existing)
	}
	if existing := s.tabForPath("ssh://second/work/project", nil); existing != nil {
		t.Fatalf("another server's identical root collided with the first tab: %+v", existing)
	}
	if got := repoName("ssh://first/work/my%20project"); got != "my project" {
		t.Fatalf("remote repository name = %q", got)
	}
}

// The window keeps at most defaultRepositoryTabs repositories; the picker may sit on top, and
// the + button dims when there is no room and no picker to show.
func TestShellLimitsRepositoryPages(t *testing.T) {
	s, tt, _ := newShellTester(t, repository.Snapshot{Root: nativePath("/work/project")})
	for i := range defaultRepositoryTabs {
		readyShellTab(s, fmt.Sprintf(nativePath("/work/repo-%02d"), i))
	}
	s.activate(0)
	redraw()
	tt.Frame()
	if s.repositoryCount() != defaultRepositoryTabs {
		t.Fatalf("the window holds %d repositories, want %d", s.repositoryCount(), defaultRepositoryTabs)
	}

	// With the picker present, + shows it rather than adding one past the cap.
	s.showHome()
	redraw()
	tt.Frame()
	if len(s.tabs) != defaultRepositoryTabs+1 || s.activeTab().repository() {
		// showHome activates the picker, which is not a repository.
		t.Fatalf("+ did not show the existing picker: %d tabs", len(s.tabs))
	}

	// Closing the picker leaves the cap with no room for another.
	s.closeTab(s.tabs[0])
	redraw()
	tt.Frame()
	if s.hasHome() || len(s.tabs) != defaultRepositoryTabs {
		t.Fatalf("the picker did not close: %d tabs", len(s.tabs))
	}
	s.showHome()
	if len(s.tabs) != defaultRepositoryTabs {
		t.Fatalf("a page was added past the cap: %d tabs", len(s.tabs))
	}
	redraw()
	tt.Frame()
	if !tt.HasText("Tab limit reached") {
		t.Fatalf("the cap was refused without telling the user: %v", tt.Texts())
	}

	// With no picker to show and no room for another repository, + does
	// nothing rather than opening one past the cap.
	redraw()
	tt.Frame()
	if err := tt.Click("New tab"); err != nil {
		t.Fatal(err)
	}
	redraw()
	tt.Frame()
	if len(s.tabs) != defaultRepositoryTabs || s.hasHome() {
		t.Fatalf("the disabled + still opened a page: %d tabs", len(s.tabs))
	}
}

// A tab's menu names its repository; the pill and the picker's card take the
// one name, and it is written down for the next start.
func TestShellTabMenuRenamesTheRepository(t *testing.T) {
	s, tt, updated := newShellTester(t, repository.Snapshot{Root: nativePath("/work/project")})
	openShellRepo(t, s, tt, updated, nativePath("/work/project"))
	repo := s.activeTab()
	if err := tt.Click("New tab"); err != nil {
		t.Fatal(err)
	}
	redraw()
	tt.Frame()
	picker := s.activeTab()
	updated.waitForHistory(t, picker.app)
	redraw()
	tt.Frame()

	if err := tt.RightClick("project"); err != nil {
		t.Fatal(err)
	}
	redraw()
	tt.Frame()
	if !tt.HasText("Rename tab") {
		t.Fatalf("the tab menu lost Rename tab: %v", tt.Texts())
	}
	if err := tt.Click("Rename tab"); err != nil {
		t.Fatal(err)
	}
	redraw()
	tt.Frame()
	redraw()
	tt.Frame()
	if s.activeTab() != repo {
		t.Fatalf("renaming did not bring the page forward: %s", s.tabTitles())
	}
	if !repo.app.showRenameRecent || !repo.app.renameRecentFromTab {
		t.Fatal("Rename tab opened no tab rename modal")
	}
	for _, want := range []string{"Rename tab", "Tab name", "Save name"} {
		if !tt.HasText(want) {
			t.Fatalf("the rename modal is missing %q: %v", want, tt.Texts())
		}
	}

	tt.Type("Client site")
	redraw()
	tt.Frame()
	if err := tt.Click("Save name"); err != nil {
		t.Fatal(err)
	}
	// The pill takes the name from the click alone, with no redraw asked for.
	tt.Frame()
	if _, ok := tt.Find("Close tab Client site"); !ok {
		t.Fatalf("the pill was not redrawn with the new name: %v", tt.Texts())
	}
	redraw()
	tt.Frame()
	redraw()
	tt.Frame()

	if got := repo.title(); got != "Client site" {
		t.Fatalf("the pill still shows %q", got)
	}
	if got := picker.app.recentNameFor(nativePath("/work/project")); got != "Client site" {
		t.Fatalf("the picker's copy kept %q, want Client site", got)
	}
	if err := tt.Click("Home"); err != nil {
		t.Fatal(err)
	}
	redraw()
	tt.Frame()
	if !tt.HasText("Client site") {
		t.Fatalf("the card did not take the tab's name: %v", tt.Texts())
	}
	stored := loadRecentRepositories(s.pathUserData)
	if len(stored) == 0 || stored[0].Name != "Client site" || stored[0].Path != nativePath("/work/project") {
		t.Fatalf("the name did not reach the store: %+v", stored)
	}
}

// A tab's right-click menu pins it, closes the others, and closes the pages to
// its right, as Chrome's does.
func TestShellTabMenuPinsAndCloses(t *testing.T) {
	s, tt, _ := newShellTester(t, repository.Snapshot{Root: nativePath("/work/project")})
	first := readyShellTab(s, nativePath("/work/first"))
	second := readyShellTab(s, nativePath("/work/second"))
	s.activate(s.indexOf(second))
	redraw()
	tt.Frame()

	if err := tt.RightClick("second"); err != nil {
		t.Fatal(err)
	}
	redraw()
	tt.Frame()
	for _, label := range []string{
		"Pin tab", "Close tab", "Close other tabs", "Close tabs to the right",
		"Close all tabs", "Copy repository path",
	} {
		if !tt.HasText(label) {
			t.Errorf("the tab menu lost %q: %v", label, tt.Texts())
		}
	}

	if err := tt.Click("Pin tab"); err != nil {
		t.Fatal(err)
	}
	redraw()
	tt.Frame()
	if !second.pinned || s.tabs[0] != second {
		t.Fatalf("pinning did not move the tab to the front: %v", s.tabTitles())
	}
	if s.activeTab() != second {
		t.Fatal("pinning changed the page on screen")
	}

	// Close other tabs from the unpinned page: the pinned one stays.
	if err := tt.RightClick("first"); err != nil {
		t.Fatal(err)
	}
	redraw()
	tt.Frame()
	if err := tt.Click("Close other tabs"); err != nil {
		t.Fatal(err)
	}
	redraw()
	tt.Frame()
	if len(s.tabs) != 2 || s.hasHome() || s.tabs[0] != second || s.tabs[1] != first {
		t.Fatalf("close other tabs kept %v", s.tabTitles())
	}

	// Close tabs to the right from the pinned page.
	if err := tt.RightClick("second"); err != nil {
		t.Fatal(err)
	}
	redraw()
	tt.Frame()
	if err := tt.Click("Close tabs to the right"); err != nil {
		t.Fatal(err)
	}
	redraw()
	tt.Frame()
	if len(s.tabs) != 1 || s.tabs[0] != second || s.activeTab() != second {
		t.Fatalf("close tabs to the right left %v", s.tabTitles())
	}
}

// The Terminals page pins as a repository's does, and outlives the others.
func TestShellPinsTheTerminalsTab(t *testing.T) {
	data, _ := keptTerminalFolders(t)
	s, tt, _ := newShellTester(t, repository.Snapshot{Root: nativePath("/work/project")})
	t.Cleanup(s.shutdown)
	s.pathUserData = data
	repo := readyShellTab(s, nativePath("/work/first"))
	s.showTerminals()
	page := s.activeTab()
	click := func(label string) {
		t.Helper()
		redraw()
		tt.Frame()
		if err := tt.Click(label); err != nil {
			t.Fatal(err)
		}
		redraw()
		tt.Frame()
	}
	s.activateTab(repo)
	redraw()
	tt.Frame()
	if err := tt.RightClick("Terminals"); err != nil {
		t.Fatal(err)
	}
	redraw()
	tt.Frame()
	if tt.HasText("Rename tab") || tt.HasText("Tab color") {
		t.Fatalf("the Terminals tab has neither a name nor a color of its own: %v", tt.Texts())
	}
	click("Pin tab")
	if !page.pinned || s.tabs[0] != page {
		t.Fatalf("not pinned to the front: %v", s.tabTitles())
	}
	s.closeOthers(repo)
	if s.indexOf(page) != 0 || len(s.tabs) != 2 {
		t.Fatalf("closing the others left %v", s.tabTitles())
	}
	s.togglePin(page)
	if page.pinned {
		t.Fatal("still pinned")
	}
}

// Closing the last repository leaves the picker in its place, so a window
// never ends up with no page.
func TestShellClosingTheLastPageLeavesThePicker(t *testing.T) {
	s, tt, _ := newShellTester(t, repository.Snapshot{Root: nativePath("/work/project")})
	repo := readyShellTab(s, nativePath("/work/first"))
	s.closeTab(s.tabs[0]) // the picker, with another page left
	redraw()
	tt.Frame()
	if len(s.tabs) != 1 || s.activeTab() != repo {
		t.Fatalf("closing the picker left %v", s.tabTitles())
	}

	s.closeTab(repo)
	redraw()
	tt.Frame()
	if len(s.tabs) != 1 || s.tabs[0].repository() {
		t.Fatalf("closing the last repository did not leave the picker: %v", s.tabTitles())
	}
	if !tt.HasText("Ready when you are.") {
		t.Fatalf("the picker is not on screen after closing: %v", tt.Texts())
	}
}

// The tab keys add a picker, move through the pages, and close the active one.
func TestShellTabShortcuts(t *testing.T) {
	s, tt, updated := newShellTester(t, repository.Snapshot{Root: nativePath("/work/project")})
	openShellRepo(t, s, tt, updated, nativePath("/work/project"))

	// There is no picker beside the repository, so Ctrl+T adds one.
	tt.Key(ui.Cmd, ui.KeyT)
	redraw()
	tt.Frame()
	if len(s.tabs) != 2 || s.activeTab().repository() {
		t.Fatalf("Ctrl+T did not open the picker: %v", s.tabTitles())
	}

	// Ctrl+Tab moves to the next page and wraps.
	tt.Key(ui.Ctrl, ui.KeyTab)
	redraw()
	tt.Frame()
	if !s.activeTab().repository() {
		t.Fatalf("Ctrl+Tab did not move to the repository: %v", s.tabTitles())
	}
	tt.Key(ui.Ctrl, ui.KeyTab)
	redraw()
	tt.Frame()
	if s.activeTab().repository() {
		t.Fatalf("Ctrl+Tab did not wrap to the picker: %v", s.tabTitles())
	}

	// Ctrl+W closes the picker, leaving the repository.
	tt.Key(ui.Cmd, ui.KeyW)
	redraw()
	tt.Frame()
	if len(s.tabs) != 1 || !s.activeTab().repository() {
		t.Fatalf("Ctrl+W did not close the picker: %v", s.tabTitles())
	}
	// The last repository gives way to a fresh picker.
	tt.Key(ui.Cmd, ui.KeyW)
	redraw()
	tt.Frame()
	if len(s.tabs) != 1 || s.tabs[0].repository() {
		t.Fatalf("Ctrl+W did not leave the picker: %v", s.tabTitles())
	}
}

// The window shares its preferences: a theme chosen in one page reaches every
// page the window switches to.
func TestShellSharesSettingsAcrossPages(t *testing.T) {
	t.Cleanup(func() { currentLanguage = defaultLanguage })
	s, tt, _ := newShellTester(t, repository.Snapshot{Root: nativePath("/work/project")})
	first := readyShellTab(s, nativePath("/work/first"))
	second := readyShellTab(s, nativePath("/work/second"))
	s.activate(s.indexOf(first))
	redraw()
	tt.Frame()

	first.app.settings.Theme = "Dracula"
	first.app.settings.Language = "zh-Hans"
	s.activate(s.indexOf(second))
	redraw()
	tt.Frame()
	if second.app.settings.Theme != "Dracula" {
		t.Fatalf("the second page kept theme %q", second.app.settings.Theme)
	}
	if s.settings.Theme != "Dracula" {
		t.Fatalf("the window kept theme %q", s.settings.Theme)
	}
	if !tt.HasText("主页") {
		t.Fatalf("the chrome did not take the chosen language: %v", tt.Texts())
	}
}

// The window's own controls are labels first, and clicking them without a
// window (as a test builds one) must be harmless.
func TestShellWindowControlsAreDrawn(t *testing.T) {
	drawnWindowControls(t)
	_, tt, _ := newShellTester(t, repository.Snapshot{Root: nativePath("/work/project")})
	for _, label := range []string{"Minimize window", "Maximize window", "Full screen", "Close window"} {
		if _, found := tt.Find(label); !found {
			t.Errorf("the window lost the %q control", label)
		}
		if err := tt.Click(label); err != nil {
			t.Fatalf("click %q: %v", label, err)
		}
	}
}

// On macOS the system keeps its traffic lights on the left, so the bar leaves
// them their room and draws no controls of its own.
func TestShellMakesRoomForMacOSWindowControls(t *testing.T) {
	was := systemWindowControls
	systemWindowControls = true
	defer func() { systemWindowControls = was }()

	s, tt, _ := newShellTester(t, repository.Snapshot{Root: nativePath("/work/project")})
	tt.SetTitleBar(ui.TitleBar{Height: 28, Left: 72})
	for _, label := range []string{"Minimize window", "Maximize window", "Full screen", "Close window"} {
		if _, found := tt.Find(label); found {
			t.Errorf("the macOS bar still draws the %q control", label)
		}
	}
	first, found := tt.Find(s.tabs[0].title())
	if !found {
		t.Fatal("the macOS bar lost its first tab")
	}
	if first.X < 72 {
		t.Errorf("the first tab starts at %v, inside the traffic lights' room of 72", first.X)
	}
	if plus, found := tt.Find("New tab"); found {
		if width := float32(tt.Image().Bounds().Dx()); plus.X+plus.W > width {
			t.Errorf("the + runs past the window: %v+%v > %v", plus.X, plus.W, width)
		}
	}
}

// The app's mark is in the Home tab alone, not in a repository's.
func TestShellShowsTheAppMarkInTheHomeTabOnly(t *testing.T) {
	s, tt, _ := newShellTester(t, repository.Snapshot{Root: nativePath("/work/project")})
	// What a tab draws is one name to assistive technology, so the mark is
	// told by its orange branch.
	marked := func(label string) bool {
		t.Helper()
		tab, found := tt.Find(label)
		if !found {
			t.Fatalf("the bar has no %q tab", label)
		}
		return areaHasColor(tt, ui.Rect{X: tab.X, Y: tab.Y, W: 30, H: tab.H}, st.Hex("#f5a742"))
	}
	readyShellTab(s, nativePath("/work/project"))
	redraw()
	tt.Frame()
	hostedShot(t, "home-tab-both", tt)
	if !marked("Home") {
		t.Error("the Home tab lacks the app's mark")
	}
	if marked("project") {
		t.Error("a repository's tab shows the app's mark")
	}
}

// The window asks the platform for its controls: macOS keeps its traffic
// lights, and Linux and Windows leave them to the bar.
func TestWindowOptionsFollowThePlatformControls(t *testing.T) {
	was := systemWindowControls
	defer func() { systemWindowControls = was }()

	systemWindowControls = true
	mac := appWindowOptions(nil)
	if !mac.Transparent || mac.Frameless {
		t.Error("the window must expose rounded root corners without giving up its native resizing frame")
	}
	if mac.HideWindowButtons {
		t.Error("macOS asked for its traffic lights to be hidden")
	}
	if mac.TrafficLightPosition == nil {
		t.Fatal("macOS did not place its traffic lights in the bar")
	}
	if y := mac.TrafficLightPosition.Y; y < 0 || float32(y)+macOSWindowButtonHeight > titleBarHeight {
		t.Errorf("the traffic lights' Y %d falls outside the %v-tall bar", y, titleBarHeight)
	}

	systemWindowControls = false
	other := appWindowOptions(nil)
	if !other.HideWindowButtons {
		t.Error("the app's own controls did not replace the system's")
	}
	if other.TrafficLightPosition != nil {
		t.Error("a platform without traffic lights was given a position for them")
	}
}

func TestShellSurfaceClipsAllWindowCorners(t *testing.T) {
	drawnWindowControls(t)
	// Rounded corners are the look under test; square corners have their own.
	previous := currentChrome()
	setChrome(chromeStyle{shadows: true})
	t.Cleanup(func() { setChrome(previous) })
	sh, tt, _ := newShellTester(t, repository.Snapshot{Root: nativePath("/work/rounded")})
	// Square corners are on by default; this is the look with them off.
	sh.settings.SquareCorners = "off"
	if a := sh.activeApp(); a != nil {
		a.settings.SquareCorners = "off"
	}
	redraw()
	tt.Frame()
	image := tt.Image()
	width, height := image.Bounds().Dx(), image.Bounds().Dy()
	for name, point := range map[string][2]int{
		"top left": {0, 0}, "top right": {width - 1, 0},
		"bottom left": {0, height - 1}, "bottom right": {width - 1, height - 1},
	} {
		// Windows rounds the window itself, so the surface reaches its corners.
		want := uint8(0)
		if windowCornerRadius == 0 {
			want = 0xff
		}
		if alpha := image.RGBAAt(point[0], point[1]).A; alpha != want {
			t.Errorf("%s corner alpha = %d, want %d", name, alpha, want)
		}
	}
	// A circular corner ends at its radius; macOS's continuous corner, as
	// MyGo draws it there, eases out over about 1.53 times the radius.
	reach := float64(windowCornerRadius)
	if runtime.GOOS == "darwin" {
		reach *= 1.528665
	}
	if alpha := image.RGBAAt(int(math.Ceil(reach)), 0).A; alpha != 0xff {
		t.Errorf("surface after the corner's curve has alpha %d, want opaque", alpha)
	}
}

func TestLinkedWorktreeTabAndHeaderShowTheirIdentity(t *testing.T) {
	h := menuTestApp(t)
	tester := h.tester
	repositoryTab := &tab{app: h.app}
	main := repository.Worktree{Name: "project", Path: nativePath("/work/project"), Branch: "main", Current: true, Main: true}
	linked := repository.Worktree{Name: "feature", Path: nativePath("/work/feature"), Branch: "feature"}
	h.app.snapshot.Worktrees = []repository.Worktree{main, linked}
	redraw()
	tester.Frame()
	if got := repositoryTab.title(); got != "project" {
		t.Fatalf("main-repository tab title = %q, want project", got)
	}
	if strings.Contains(repositoryTab.tooltip(), "Linked worktree") || tester.HasText("Linked worktree") {
		t.Fatal("the main repository is mislabeled as a linked worktree")
	}

	main.Current = false
	linked.Current = true
	h.app.snapshot.Root = linked.Path
	h.app.snapshot.Branch = linked.Branch
	h.app.snapshot.Worktrees = []repository.Worktree{main, linked}
	h.app.path = linked.Path
	h.app.location = workspace.Location{Kind: workspace.Local, Root: linked.Path}
	redraw()
	tester.Frame()
	if got := repositoryTab.title(); got != "feature · Worktree" {
		t.Fatalf("linked-worktree tab title = %q", got)
	}
	if !strings.Contains(repositoryTab.tooltip(), "Linked worktree") || !tester.HasText("Linked worktree") {
		t.Fatalf("linked-worktree identity is not visible: tooltip=%q texts=%v", repositoryTab.tooltip(), tester.Texts())
	}
	if !strings.Contains(repositoryTab.tooltip(), "Main worktree: "+nativePath("/work/project")) ||
		!tester.HasText("Main worktree · project") {
		t.Fatalf("linked-worktree owner is not visible: tooltip=%q texts=%v", repositoryTab.tooltip(), tester.Texts())
	}
	// The Main worktree badge opens that worktree in a tab of its own.
	var openedMain string
	h.app.openTab = func(path string, _ openPolicy) { openedMain = path }
	if err := tester.Click("Main worktree: " + nativePath("/work/project")); err != nil {
		t.Fatal(err)
	}
	if openedMain != nativePath("/work/project") {
		t.Fatalf("clicking the main worktree badge opened %q", openedMain)
	}
	h.app.openTab = nil
	repositoryTab.pinned = true
	if tooltip := repositoryTab.tooltip(); !strings.Contains(tooltip, "Linked worktree") || !strings.Contains(tooltip, "Pinned") {
		t.Fatalf("pinned linked-worktree tooltip = %q", tooltip)
	}

	linked.Branch = ""
	h.app.snapshot.Branch = "(no branch)"
	h.app.snapshot.Head = "0123456789abcdef0123456789abcdef01234567"
	h.app.snapshot.Worktrees = []repository.Worktree{main, linked}
	redraw()
	tester.Frame()
	_, placeholder := tester.Find("(no branch)")
	if placeholder || !tester.HasText("Worktree · detached 0123456") {
		t.Fatalf("detached linked-worktree identity is unclear: %v", tester.Texts())
	}

	main.Current = true
	linked.Current = false
	h.app.snapshot.Root = main.Path
	h.app.snapshot.Worktrees = []repository.Worktree{main, linked}
	h.app.path = main.Path
	h.app.location = workspace.Location{Kind: workspace.Local, Root: main.Path}
	redraw()
	tester.Frame()
	if tester.HasText("Worktree · detached 0123456") || !tester.HasText("detached 0123456") ||
		tester.HasText("Main worktree · project") {
		t.Fatalf("detached main-worktree identity is unclear: %v", tester.Texts())
	}
}

// A tab's right-click menu sets a background color; the history remembers it
// for the next opening, and reset returns the tab to the theme's colors.
func TestShellTabColorRemembersAcrossOpens(t *testing.T) {
	s, tt, _ := newShellTester(t, repository.Snapshot{Root: nativePath("/work/project")})
	// The fake commits its repository into the history the way the real open
	// path does before a user can color its tab.
	tab := readyShellTab(s, nativePath("/work/project"))
	tab.app.recentRepositories = []recentRepository{{Path: nativePath("/work/project")}}
	redraw()
	tt.Frame()
	if err := tt.RightClick("project"); err != nil {
		t.Fatal(err)
	}
	redraw()
	tt.Frame()
	if err := tt.Click("Tab color"); err != nil {
		t.Fatal(err)
	}
	redraw()
	tt.Frame()
	if err := tt.Click("Red"); err != nil {
		t.Fatal(err)
	}
	redraw()
	tt.Frame()
	want := formatCustomAccent(accentChoices["Red"])
	hex, ok := tab.app.recentTabColorHex(nativePath("/work/project"))
	if !ok || hex != want {
		t.Fatalf("remembered tab color = %q (ok=%v), want %q", hex, ok, want)
	}
	// A reader of the stored history sees the same color.
	loaded := loadRecentRepositories(tab.app.dataDir())
	if len(loaded) == 0 || loaded[0].TabColor != want {
		t.Fatalf("the history did not keep the tab color: %#v", loaded)
	}
	// A fresh app reading the history back picks the color up again, as the
	// next start does.
	reopened := &app{}
	reopened.recentRepositories = loadRecentRepositories(tab.app.dataDir())
	if hex, ok := reopened.recentTabColorHex(nativePath("/work/project")); !ok || hex != want {
		t.Fatalf("reopening lost the remembered tab color: %q (ok=%v)", hex, ok)
	}
	// Reset returns the tab to the theme's own background.
	if err := tt.RightClick("project"); err != nil {
		t.Fatal(err)
	}
	redraw()
	tt.Frame()
	if err := tt.Click("Tab color"); err != nil {
		t.Fatal(err)
	}
	redraw()
	tt.Frame()
	if err := tt.Click("Reset tab color"); err != nil {
		t.Fatal(err)
	}
	redraw()
	tt.Frame()
	if _, ok := tab.app.recentTabColorHex(nativePath("/work/project")); ok {
		t.Fatal("reset did not clear the remembered tab color")
	}
}

// rememberTabColor ignores an unparseable color instead of storing it.
func TestRememberTabColorRejectsBadHex(t *testing.T) {
	a := newApp(pathOpener{})
	dir := t.TempDir()
	a.pathUserData = dir
	a.recentRepositories = []recentRepository{{Path: nativePath("/work/project"), TabColor: ""}}
	a.rememberTabColor(nativePath("/work/project"), "not-a-color")
	if got := a.recentRepositories[0].TabColor; got != "" {
		t.Fatalf("an invalid color was stored: %q", got)
	}
	a.rememberTabColor(nativePath("/work/project"), "#c56f6f")
	if got := a.recentRepositories[0].TabColor; got != "#c56f6f" {
		t.Fatalf("valid color was not stored: %q", got)
	}
	// Forgetting a path with no remembered color is a no-op.
	before := a.historyRevision
	a.forgetTabColor(nativePath("/work/nowhere"))
	if a.historyRevision != before {
		t.Fatal("forgetting an unknown path bumped the history revision")
	}
}

// A repository reopened through the real install path keeps its remembered
// tab color: the rebuild in rememberOpened must not drop it.
func TestShellTabColorSurvivesFullReopen(t *testing.T) {
	s, tt, updated := newShellTester(t, repository.Snapshot{Root: nativePath("/work/project"), Branch: "main"})
	tab := readyShellTab(s, nativePath("/work/project"))
	tab.app.recentRepositories = []recentRepository{{Path: nativePath("/work/project"), TabColor: "#c56f6f"}}
	s.activate(s.indexOf(tab))
	redraw()
	tt.Frame()
	openShellRepo(t, s, tt, updated, nativePath("/work/project"))
	for _, repo := range tab.app.recentRepositories {
		if cleanRepoPath(repo.Path) == nativePath("/work/project") {
			if repo.TabColor != "#c56f6f" {
				t.Fatalf("a full reopen dropped the tab color: %q", repo.TabColor)
			}
			return
		}
	}
	t.Fatal("the repository lost its recent entry after reopening")
}

// The window's views read their signals in bindings and write none as they are
// made, through the pages and tabs a window goes through.
func TestShellViewsFollowTheirSignals(t *testing.T) {
	s, tt, updated := newShellTester(t, repository.Snapshot{Root: nativePath("/work/project"), Branch: "main"})
	openShellRepo(t, s, tt, updated, nativePath("/work/project"))
	if !tt.HasText("Fetch") || !tt.HasText("Workspace") {
		t.Fatalf("the repository page did not draw: %v", tt.Texts())
	}
	tt.Key(ui.Cmd, ui.KeyT)
	tt.Frame()
	if len(s.tabs) != 2 || s.activeTab().repository() {
		t.Fatalf("the new-tab shortcut left %v", s.tabTitles())
	}
	tt.Key(ui.Ctrl, ui.KeyTab)
	tt.Frame()
	if !s.activeTab().repository() {
		t.Fatalf("the next-tab shortcut left %v", s.tabTitles())
	}
	tt.Key(ui.Cmd, ui.KeyW)
	tt.Frame()
	if len(s.tabs) != 1 || s.activeTab().repository() {
		t.Fatalf("the close-tab shortcut left %v", s.tabTitles())
	}
	requireClean(t, tt)
}

// With square corners on, the window's own outline is square too: its corners
// are filled, not cut away.
func TestShellSurfaceIsSquareWithSquareCorners(t *testing.T) {
	drawnWindowControls(t)
	previous := currentChrome()
	setChrome(chromeStyle{square: true, shadows: true})
	t.Cleanup(func() { setChrome(previous) })
	s, tt, _ := newShellTester(t, repository.Snapshot{Root: nativePath("/work/square")})
	s.activeApp().settings.SquareCorners = "on"
	s.activeApp().settingsChanged()
	redraw()
	tt.Frame()
	image := tt.Image()
	width, height := image.Bounds().Dx(), image.Bounds().Dy()
	for name, point := range map[string][2]int{
		"top left": {0, 0}, "top right": {width - 1, 0},
		"bottom left": {0, height - 1}, "bottom right": {width - 1, height - 1},
	} {
		if alpha := image.RGBAAt(point[0], point[1]).A; alpha != 0xff {
			t.Errorf("%s corner alpha = %d, want 255", name, alpha)
		}
	}
}
