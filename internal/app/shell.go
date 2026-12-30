package app

import (
	"encoding/json"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/FleetingEcho/lazygitGo/internal/agents"
	"github.com/FleetingEcho/lazygitGo/internal/forge"
	"github.com/FleetingEcho/lazygitGo/internal/repository"
	"github.com/egoist/mygo"
	st "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// The window chrome: one title bar over the tabs' pages. The bar is drawn by
// the app, because the system's is hidden (mygo.WindowOptions.TitleBarStyle),
// so its controls and the tabs share one row.
const (
	// How many repositories one window holds is the user's choice between these.
	leastRepositoryTabs   = 5
	mostRepositoryTabs    = 100
	defaultRepositoryTabs = 50

	titleBarHeight float32 = 40
	tabPillHeight  float32 = 26
	tabStripGap    float32 = 4
	// tabMinWidth still shows most of a name. Tabs that do not fit at it scroll.
	tabMinWidth float32 = 104
	tabMaxWidth float32 = 208
	// tabNarrowWidth is where a pill gives up its title so its close control
	// still fits: ten repositories and a picker at the window's smallest
	// width leave about that much room each.
	tabNarrowWidth float32 = 76
	// tabTinyWidth is where a pill has no room for its title or close control.
	tabTinyWidth float32 = 34
	// Pinned tabs show their project name and size to it: at least
	// pinnedTabMinWidth, at most tabMaxWidth, with the strip's overall shrink
	// still protecting the title bar's controls.
	pinnedTabMinWidth float32 = 56
	pinnedTabWidth    float32 = 46
	// tabListRoom is what the button that lists all tabs takes with its gap.
	tabListRoom       float32 = 36
	windowControlSize float32 = 32
	// windowControlsRoom is the room the drawn controls take: the four
	// buttons, their gaps, and the bar's trailing padding.
	windowControlsRoom float32 = 4*windowControlSize + 3*2 + 10
	// titleBarReserved is the room the bar's fixed parts take: its padding,
	// the + and update buttons, the window controls, and their gaps.
	titleBarReserved float32 = 252
)

// windowCornerRadius rounds the app's surface inside its transparent window.
// Windows rounds the window itself, at its own radius and only when it is not
// maximized, so a second, rounder corner inside it leaves a dark sliver there.
var windowCornerRadius = surfaceCornerRadius(runtime.GOOS)

// surfaceRadius is the surface's corner radius, which a window that fills the
// screen does not have: rounded corners there leave blank corners of the
// screen. The window's state changes with its size.
func (s *shell) surfaceRadius() st.Attr {
	size := ui.Current().Size()
	return st.Dynamic(func() st.Attr {
		trackUI()
		size.Get()
		if windowCornerRadius > 0 && (s.isFullScreen() || s.isMaximized()) {
			return st.Radius(0)
		}
		// With square corners on, the window follows: no rounded outline.
		return st.Radius(chromeRadius(windowCornerRadius))
	})
}

func surfaceCornerRadius(goos string) float32 {
	if goos == "windows" {
		return 0
	}
	return 12
}

// systemWindowControls reports whether the platform draws the window controls
// itself, on the left as macOS's traffic lights: true there, where MyGo keeps
// them, and false on Linux and Windows, where the bar draws its own on the
// right. A test swaps it to check the macOS layout on any platform.
var systemWindowControls = runtime.GOOS == "darwin"

// tab is one page of the window: a repository, or the picker that opens one.
// It wraps an app of its own, so each page keeps its own reads, forms and
// terminal without touching its neighbours.
type tab struct {
	app    *app
	id     uint64
	pinned bool
}

// repository reports whether the tab holds a repository, rather than the
// picker. A failed open falls back to the picker, so the tab that showed its
// error can be used to try another folder.
func (t *tab) repository() bool {
	if t.app == nil {
		return false
	}
	return t.app.state == stateReady || t.app.state == stateLoading
}

// isOverview reports whether the tab is the cross-repository Overview page.
// It holds no repository, yet it is not the picker either: the picker's
// bookkeeping (one per window, replaced by the repository it opens) must not
// apply to it.
func (t *tab) isOverview() bool {
	return t != nil && t.app != nil && t.app.overview != nil && !t.isWorkbench()
}

// isWorkbench reports whether the tab is the Workbench page. Like the Overview
// it holds no repository and is not the picker.
func (t *tab) isWorkbench() bool {
	return t != nil && t.app != nil && t.app.workbench != nil
}

// isHome reports whether the tab is the picker: neither a repository, the
// Overview nor Workbench.
func (t *tab) isHome() bool {
	return t != nil && !t.repository() && !t.ownPage()
}

// path is the repository the tab reads, or the folder its picker points at:
// the folder lets a failed open keep its name and its way back.
func (t *tab) path() string {
	if t.app == nil {
		return ""
	}
	if t.app.location.Valid() {
		return t.app.location.String()
	}
	if t.app.state == stateReady {
		if root := strings.TrimSpace(t.app.snapshot.Root); root != "" {
			return root
		}
	}
	return strings.TrimSpace(t.app.path)
}

// linkedWorktree reports the opened checkout's identity, not merely whether
// its repository has other worktrees. Core-only snapshots do not guess: the
// indicator appears when the details identify the current worktree.
func (t *tab) linkedWorktree() bool {
	return t != nil && t.app != nil && t.app.state == stateReady && t.app.openedLinkedWorktree()
}

func (a *app) openedLinkedWorktree() bool {
	for _, worktree := range a.snapshot.Worktrees {
		if worktree.Current {
			return !worktree.Main
		}
	}
	return false
}

// title is the name the tab pill shows: the name the repository was given,
// its folder while it has none, or Home. A linked checkout says so in the
// title itself rather than relying on an ambiguous icon alone.
func (t *tab) title() string {
	if t.isTerminals() {
		return tr("Terminals")
	}
	if t.isWorkbench() {
		return tr("Workbench")
	}
	if t.isOverview() {
		if def := t.app.overview.cur(); def != nil && strings.TrimSpace(def.Name) != "" {
			return def.Name
		}
		return tr("Overview")
	}
	title := tr("Home")
	if path := t.path(); path != "" {
		title = repoName(path)
		if t.app != nil {
			if name := t.app.recentNameFor(path); name != "" {
				title = name
			}
		}
	}
	if t.linkedWorktree() {
		title += " · " + tr("Worktree")
	}
	return title
}

// tooltip names the page under the pointer, so a pinned tab, which hides its
// title, still says where it goes.
func (t *tab) tooltip() string {
	if t.isTerminals() {
		return tr("Terminals — the terminals of every repository")
	}
	if t.isWorkbench() {
		return tr("Workbench — find worktrees and branches across your repositories")
	}
	if t.isOverview() {
		return tr("Overview — recent changes across your repositories")
	}
	if !t.repository() {
		if path := strings.TrimSpace(t.path()); path != "" {
			return path + " · " + tr("not open")
		}
		return tr("Home — open a repository")
	}
	path := t.path()
	if t.linkedWorktree() {
		path += " · " + tr("Linked worktree")
		if owner := t.app.openedMainWorktreePath(); owner != "" {
			path += "\n" + tr("Main worktree") + ": " + owner
		}
	}
	if t.pinned {
		path += " · " + tr("Pinned")
	}
	return path
}

// windowActivity determines when the shell may refresh repositories.
type windowActivity uint8

const (
	windowHidden windowActivity = iota
	windowBackground
	windowForeground
)

func nativeWindowActivity(win *mygo.Window) windowActivity {
	// Some platforms still report a minimized window as visible.
	if !win.IsVisible() || win.IsMinimized() {
		return windowHidden
	}
	if win.IsFocused() {
		return windowForeground
	}
	return windowBackground
}

// shell is the window around the tabs: it owns the frame, the shared
// preferences, and the strip that switches pages. Closing a tab shuts its app
// down; the settings and the history keep their home in the shell.
type shell struct {
	uiState

	nativeHelpItem *mygo.MenuItem
	window         *mygo.Window
	opener         repositoryOpener
	update         func(func())
	postMain       func(func())
	invalidate     func()

	settings       appSettings
	settingsLoaded bool
	pathUserData   string
	pathCache      string
	authorAvatars  *authorAvatarStore

	tabs      []*tab
	active    int
	nextTabID uint64

	// workbenchMemory is what the Workbench page reopens with: its search, view,
	// filters and chosen rows survive closing the tab.
	workbenchMemory workbenchMemory
	terminals       terminalsState

	// tabFocus holds each tab pill's focus handle, so Up from a page's top
	// row and Left and Right along the strip can move the focus to a pill.
	// tabReturn is the page button Down goes back to.
	tabFocus map[*tab]*ui.Element
	// tabScroll is where the tabs that do not fit are scrolled to.
	tabScroll    *ui.ScrollState
	tabReturn    int
	tabReturnApp *app

	// The shell-level palette overlays the active page without taking ownership
	// of repository records or ordinary application safety forms.
	palette commandPaletteState
	// activity is the Activity Center overlay across every open repository.
	activity              activityCenterState
	notificationHistories map[string]*notificationHistory
	// notices are the system's notifications.
	notices *desktopNotices
	// noticeCommanded is when a command last had one shown, and
	// stopNoticeCommands ends taking them.
	noticeCommanded    time.Time
	stopNoticeCommands func()
	// work is what goes on in all tabs.
	work *workTracker
	// fileDragOver tracks whether files or folders are currently dragged over
	// the window so the drop cue can appear without rebuilding the page.
	fileDragOver bool
	// pending are the changes a menu, a shortcut or a click asked for while a
	// frame was reading the tabs; they run once the frame is built.
	pending []func()
	// deepLinks are the lazygitgo:// links not followed yet.
	deepLinks deepLinkState

	windowActivity windowActivity
	sleep          sleepWatch
	windowShortcut *windowShortcut
	// Refresh the other tabs too when the user returns from the tray.
	refreshAllOnFocus bool
	// refreshStop ends the auto-refresh timer when the window closes.
	refreshStop chan struct{}
	// resourceStop ends the resource monitor with the window.
	resourceStop chan struct{}
	// resourceFollow refreshes the readout along with the window's frames.
	resourceFollow resourceFollow
	// traySignature is what the tray menu last showed.
	traySignature string
	// availableUpdate is the version the updater's last automatic check
	// found. checkForUpdates opens its native window; both are seams so the
	// shell's UI tests do not need a running MyGo application.
	availableUpdate string
	lastUpdateCheck time.Time
	updaterEnabled  bool
	checkForUpdates func()
	stopUpdateWatch func()
	packageUpdate   packageUpdateState

	// crash is a fault caught while drawing the chrome. The title bar falls
	// back to a safe screen rather than taking the window with it.
	crash string
	title string

	// tabColorTab names the tab whose color panel is open, nil while the
	// palette picker is closed; tabColorOpen follows the popover's own
	// open state.
	tabColorTab  *tab
	tabColorOpen bool

	// tabsSaved is what the open-tabs file last held, so a frame writes only
	// when the tabs changed.
	tabsSaved string

	// layout is the pane sizes and folds every page shares, by layoutField key;
	// layoutDirty says the file is behind, and layoutTimer waits to write it.
	layout      map[string]json.RawMessage
	layoutDirty bool
	layoutTimer *time.Timer
}

// newShell builds the window's frame without a window yet: a test builds one
// on its own, and the real app hands it a mygo.Window right after.
func newShell(opener repositoryOpener) *shell {
	s := &shell{
		opener:                opener,
		update:                func(fn func()) { fn() },
		invalidate:            func() {},
		checkForUpdates:       func() {},
		settings:              defaultSettings(),
		settingsLoaded:        true,
		notificationHistories: make(map[string]*notificationHistory),
	}
	s.terminals.shell = s
	s.terminals.card.init(s)
	s.notices = newDesktopNotices(func(fn func()) { s.update(fn) })
	s.notices.told = s.noticeShown
	s.work = newWorkTracker()
	s.work.awakeOff = func() bool { return s.currentSettings().KeepAwakeOff }
	s.work.ended = s.operationFinished
	// Tests without a native window retain their update collector. The real
	// window replaces this with one that does not set the revision itself.
	s.postMain = func(fn func()) { s.update(fn) }
	s.windowShortcut = &windowShortcut{system: globalShortcuts, post: func(fn func()) { s.update(fn) }}
	return s
}

// loadPreferences reads the settings and resolves the directory the history
// lives in. It runs once the window exists, because MyGo resolves that
// directory from the application.
func (s *shell) loadPreferences() {
	s.settings = defaultSettings()
	if s.window != nil {
		if dir, err := mygo.App.Path(mygo.PathUserData); err == nil {
			s.pathUserData = dir
		}
		if dir, err := mygo.App.Path(mygo.PathCache); err == nil {
			s.pathCache = dir
			// Reading the authors of a huge history takes long: keep the list.
			repository.SetAuthorCacheDirectory(filepath.Join(dir, "authors"))
		}
	}
	if s.pathUserData != "" {
		s.settings = normalizeSettings(loadAppSettings(s.pathUserData))
		_ = applySoftwareProxy(s.settings.SoftwareProxy)
		s.loadLayout()
		setCodeSearchIndexLimitGiB(s.settings.CodeSearchIndexLimitGiB)
		applyHostingToolPaths(s.settings)
		applyContainerPaths(s.settings)
		useCustomEffects(s.pathUserData)
		setBackdrop(s.settings)
		repository.SetJJPath(s.settings.JJPath)
		_ = repository.SetGitPath(s.settings.GitPath)
		_ = repository.SetGitLFSPath(s.settings.GitLFSPath)
	}
	s.settingsLoaded = true
	applyResourceReadout(s.settings)
	setWorkingColor(s.settings)
	currentLanguage = normalizeLanguage(s.settings.Language)
	quitOnClose = s.settings.QuitOnClose
}

// start fills the window with its first page: the picker, or the repository
// the app was launched with.
func (s *shell) start(path string) {
	defer s.readTerminals()
	path = strings.TrimSpace(path)
	if path == "" && s.restoreTabs() {
		s.startCacheGC()
		return
	}
	t := s.newTab(path)
	s.tabs = []*tab{t}
	s.active = 0
	s.pushSettings(t.app)
	if resolved := s.launchAddress(path); resolved != "" {
		t.app.path = resolved
		t.app.beginOpenWithPolicy(openAllowPlainEditor)
	} else if path != "" {
		t.app.openAddress(openAllowPlainEditor)
	}
	s.startCacheGC()
}

// startCacheGC readies what a launch does in the background: the process that
// keeps terminals, and the bound of repository cache storage, once per launch. The history
// read itself is asynchronous, so the GC loads the stored cards on its own
// goroutine instead of treating the not-yet-loaded in-memory list as empty.
func (s *shell) startCacheGC() {
	a := s.activeApp()
	if a == nil || (s.pathCache == "" && s.pathUserData == "") {
		return
	}
	a.prepareKeeper()
	ownership := repositoryCacheOwnership{cacheDir: s.pathCache, dataDir: s.pathUserData}
	if a.cacheOpenRoots != nil {
		ownership.roots = a.cacheOpenRoots()
	}
	cacheCleanupAsync(func() {
		defer a.recoverBackground()
		gcRepositoryCaches(ownership, time.Now())
	})
}

// newTab makes a page of its own around the shared preferences. The hooks let
// the app ask the window for another tab, or give itself up, without knowing
// there is a shell at all: an app built by a test keeps them nil.
func (s *shell) newTab(path string) *tab {
	a := newApp(s.opener)
	a.notificationHistories = s.notificationHistories
	a.notices = s.notices
	a.work = s.work
	a.window = s.window
	a.authorAvatars = s.authorAvatars
	a.windowShortcut = s.windowShortcut
	// Run every page's callbacks on the UI thread, but paint only when that
	// page is active or its tab metadata changed. Window.Update cannot make
	// that distinction: it repaints the visible page after every callback,
	// including no-op and stale results belonging to a background page.
	a.update = func(fn func()) {
		s.postMain(func() {
			s.updateAppChanged(a, func() bool {
				fn()
				return true
			})
		})
	}
	a.updateChanged = func(fn func() bool) {
		s.postMain(func() { s.updateAppChanged(a, fn) })
	}
	a.pathUserData = s.pathUserData
	a.pathCache = s.pathCache
	a.path = path
	a.checkForUpdates = func() { s.checkForUpdates() }
	a.focusChromeAbove = func(button int) { s.focusTabPill(a, button) }
	a.installTerminalCommand = func() { s.installCLICommandFromPalette(a) }
	a.updateInfo = s.updateInfo
	a.openTab = func(path string, policy openPolicy) {
		s.request(func() { s.openTabWithPolicy(path, policy) })
	}
	a.openOverviewCommitTab = func(path string, commit repository.Commit) {
		s.request(func() { s.openOverviewCommitTab(path, commit) })
	}
	a.openRequestTab = func(path string, item forge.ChangeRequest) {
		s.request(func() { s.openRequestTab(path, item) })
	}
	a.openTerminalTab = func(path string) {
		s.request(func() { s.openTabWithPolicyAndTerminal(path, openGitOnly, true) })
	}
	a.openTabRunning = func(path, command string) {
		s.request(func() {
			s.openTabWithPolicy(path, openGitOnly)
			if t := s.tabForPath(path, nil); t != nil {
				t.app.runWhenReady(command)
			}
		})
	}
	a.openEditorTab = func(path string) {
		s.request(func() { s.openEditorTab(path) })
	}
	a.openEditorFile = func(path, file string) {
		s.request(func() { s.openEditorFile(path, file) })
	}
	a.openHomeTab = func() {
		s.request(s.showHome)
	}
	a.openOverviewTab = func(id string, intent overviewIntent) {
		s.request(func() { s.showOverview(id, intent) })
	}
	a.openWorkbenchTab = func() { s.request(s.showWorkbench) }
	a.openTerminalsPage = func() { s.request(s.showTerminals) }
	a.terminalAddress = s.terminalAddress
	a.terminalsRunning = s.terminals.count
	a.otherTerminals = s.otherTerminals
	a.terminalShells = s.terminals.shellsToMeasure
	a.agentKindOf = func(id uint64) agents.Kind {
		for _, entry := range s.terminals.agentEntries() {
			if entry.session == id && entry.tab != nil && entry.tab.app == a {
				return entry.run.Kind
			}
		}
		return agents.Kind{}
	}
	a.agentMarkOf = func(match func(*terminalSessionState) bool) agentMark {
		return s.terminals.shellMark(func(entry agentEntry) bool {
			if entry.tab == nil || entry.tab.app != a {
				return false
			}
			_, session := a.terminalSessionByID(entry.session)
			return session != nil && match(session)
		})
	}
	a.terminalNotifies = func(session uint64, title, body string) { s.programNotifies(a, session, title, body) }
	a.releaseTerminals = s.dropTerminalsHolder
	a.terminalsEnded = s.terminalsEnded
	a.bringBackTerminals = s.bringBackTerminals
	a.terminalPrefixDoes = s.prefixDoes
	a.terminalsLeft = s.terminalsLeft
	a.cardOf = func() *terminalsCard { return &s.terminals.card }
	a.shareSettings = func() { s.shareCardSettings(a) }
	a.showOwnTab = func() {
		if t := s.tabOf(a); t != nil {
			s.request(func() { s.activateTab(t) })
		} else if t := s.terminals.card.tabOf(a); t != nil && s.adoptCardFolder(t, false) {
			if s.terminals.card.app == a {
				s.openCardTab()
			} else {
				s.request(func() { s.activateTab(t) })
			}
		}
	}
	a.workbenchRemember = func(m workbenchMemory) { s.workbenchMemory = m }
	a.workbenchIsOpen = func(path string) bool {
		for _, t := range s.tabs {
			if t != nil && t.repository() && t.path() == path {
				return true
			}
		}
		return false
	}
	a.claimOpen = s.claimHook(a)
	a.closeTab = func() { s.closeTabFor(a) }
	a.onRecentRenamed = func(path, name string) { s.spreadRecentName(a, path, name) }
	a.onRecentInMore = func(path string, inMore bool) {
		for _, t := range s.tabs {
			if t != nil && t.app != nil && t.app != a {
				t.app.setRecentInMore(path, inMore)
			}
		}
	}
	a.onRecentTabColor = func(path, hex string) {
		for _, t := range s.tabs {
			if t != nil && t.app != nil && t.app != a {
				t.app.setRecentTabColor(path, hex)
			}
		}
	}
	a.onHostingAccessChanged = func() { s.spreadHostingAccess(a) }
	a.onIssueTrackersChanged = func() { s.spreadIssueTrackers(a) }
	a.onGitToolsChanged = func() { s.spreadGitTools(a) }
	a.onSettingsReplaced = func(languageServers bool) { s.spreadSettings(a, languageServers) }
	a.latestSettings = func() appSettings { s.pullSettings(); return s.settings }
	a.cacheOpenRoots = func() []string {
		roots := make([]string, 0, len(s.tabs))
		for _, t := range s.tabs {
			if t != nil && t.app != nil && t.app.snapshot.Root != "" {
				roots = append(roots, t.app.snapshot.Root)
			}
		}
		return roots
	}
	a.forgetRepositoryRecords = s.forgetRepositoryRecords
	a.onCachesCleared = func() {
		for _, t := range s.tabs {
			if t != nil && t.app != nil {
				// Reset without resuming here: an explicit clear must not
				// immediately rebuild the active repository's index. Search
				// and tab activation revalidate on demand.
				t.app.resetCodeSearchIndex()
			}
		}
	}
	a.onFlitPreferenceChanged = func(root string) {
		for _, t := range s.tabs {
			if t == nil || t.app == nil || t.app.currentFlitRepositoryRoot() != root {
				continue
			}
			// propagate the preference here as well as through the next
			// pushSettings: a non-visible tab must also stop its builders now.
			t.app.settings.FlitDisabledRepositories = append([]string(nil), a.settings.FlitDisabledRepositories...)
			t.app.settings.FlitStoppedRepositories = append([]string(nil), a.settings.FlitStoppedRepositories...)
			t.app.resetCodeSearchIndex()
		}
	}
	a.shellOverlayOpen = func() bool { return s.palette.open || s.activity.open }
	a.showActivityCenter = func() { s.openActivityCenter() }
	a.showContributors = s.openContributorsSearching
	a.showCommandPalette = func() { s.openCommandPalette() }
	a.showFileSearch = func() { s.openCommandPaletteWithQuery("/") }
	a.recordHistorySearch = func(query repository.HistoryChangeQuery) {
		s.recordPaletteHistory(a, paletteHistoryEntry{Kind: paletteHistoryCode, Text: query.Text, CodeQuery: &query})
	}
	a.recordLineHistory = func(path string, first, last int, ref string) {
		text := lineReference(path, first, last)
		if ref != "" {
			text += " · " + ref
		}
		s.loadPaletteHistory(a)
		entries := s.palette.history.Entries
		if count := len(entries); count > 0 && entries[count-1].Kind == paletteHistoryLines && entries[count-1].Text == text &&
			entries[count-1].Workspace == paletteHistoryWorkspace(a) {
			return
		}
		s.recordPaletteHistory(a, paletteHistoryEntry{Kind: paletteHistoryLines, Text: text,
			Lines: &paletteLineQuery{Path: path, First: first, Last: last, Ref: ref}})
	}
	a.showLineHistoryRecent = func() {
		s.openCommandPalette()
		if !s.palette.open {
			return
		}
		s.togglePaletteHistory(true)
		s.palette.history.kind = paletteHistoryLines
	}
	a.invokeCommand = func(id commandID) commandInvokeResult { return s.invokeCommand(id) }
	a.resolveCommand = s.commandStateFor
	a.openActivityTarget = func(target activityTarget) activityOpenResult {
		return (activityFeed{}).Open(s.commandContext(), target)
	}
	foreground := func() bool {
		return s.windowActivity == windowForeground && (s.activeApp() == a || a.onCard != nil)
	}
	a.repositoryWatchActive = foreground
	a.sleeping = func() bool { return s.sleep.held }
	a.reconnectRemote = func() { s.reconnectPage(a) }
	a.externalRefresh = func() {
		if foreground() {
			a.requestQuietRefresh()
		}
	}
	a.code.searchIndexActive = foreground
	a.loadHistory()
	s.pushSettings(a)
	s.nextTabID++
	return &tab{app: a, id: s.nextTabID}
}

// claimHook is what beginOpen asks of the window for a page in the strip.
func (s *shell) claimHook(a *app) func(string) bool {
	return func(path string) bool {
		if s.claimOpen(a, path) {
			return true
		}
		// beginOpen asks this before it closes the previous session, giving its
		// transfer queue a cancellation signal before the SSH client goes away.
		a.shutdownRemoteTransfers()
		return false
	}
}

// updateAppChanged paints page content only when its tab is active. A hidden
// page still updates its model, and a changed tab title or repository state
// paints the strip; activation paints the rest of the stored page.
func (s *shell) updateAppChanged(a *app, fn func() bool) {
	t := s.tabOf(a)
	repository, path, title := false, "", ""
	if t != nil {
		repository, path, title = t.repository(), t.path(), t.title()
	}
	filesWereLoading := a.code.filesLoading
	changed := a.updateSafely(fn)
	if shown := s.terminals.target; s.activeApp() == a || a.onCard != nil || a.cardOnly || shown != nil && shown.app == a {
		// File listing can finish while the palette is showing its results
		// over a page other than the Editor.
		mode, _ := commandQueryMode(s.palette.query)
		paletteFilesReady := filesWereLoading && !a.code.filesLoading &&
			s.palette.open && s.palette.target == nil && (mode == '^' || mode == '/' && !s.palette.filesChangedOnly)
		if changed || paletteFilesReady {
			s.invalidate()
		}
		return
	}
	if changed && t != nil && s.indexOf(t) >= 0 &&
		(t.repository() != repository || t.path() != path || t.title() != title) {
		s.refreshTitle()
		s.invalidate()
	}
}

// view draws the window: the title bar, then the active tab's page.
func (s *shell) view() {
	window := ui.Current()
	newUI()
	s.attachUI()
	// CornerRadius only rounds native frameless windows on macOS and Windows.
	// Clear the root instead, then clip the app surface on every platform;
	// keeping the native hidden-title-bar frame preserves its resize edges.
	window.Root().Style(st.Background(st.Transparent))
	installWindowKeys()
	// Every tooltip is a small card: roomy padding, a hairline border, a soft
	// shadow, and a width that wraps long explanations.
	window.SetTooltipStyle(st.Of(st.Padding(8, 12), st.Radius(chromeRadius(10)), st.BorderWidth(1), st.BorderColor(st.Palette.Border),
		st.Background(st.Palette.Surface), st.TextColor(st.Palette.Text), st.MaxWidth(340),
		st.Shadow(st.BoxShadow{Y: 8, Blur: 24, Color: st.RGBA(0, 0, 0, 0.28)})))
	followSettings(s.activeApp)
	ui.AfterFrame(safeEvent0(s.followResourceFrame))
	s.registerShortcuts()
	// The notifications start on the page's own top edge, below the title bar
	// and its divider.
	chrome := max(float32(titleBarHeight), ui.Untrack(window.TitleBar().Get).Height) + 1
	toastViewport(chrome)
	ui.Watch(live(s.activeApp), safeEvent2(func(_, previous *app) {
		if previous != nil {
			previous.dismissToasts(window)
		}
	}))
	ui.Watch(func() int { return uiRevision().Get() }, safeEvent2(func(_, _ int) { s.followState() }))
	drawn := ""
	ui.DynamicOn(func() string {
		trackUI()
		if a := s.activeApp(); a != nil {
			return normalizeLanguage(a.settings.Language)
		}
		return normalizeLanguage(s.settings.Language)
	}, func(language string) {
		modalsRebuilding = drawn != "" && drawn != language
		defer func() { modalsRebuilding = false }()
		drawn, currentLanguage = language, language
		s.chromeView(chrome)
	})
}
