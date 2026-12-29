package app

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/FleetingEcho/lazygitGo/internal/forge"
	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

// activeTab is the page on screen, nil while the window has none.
func (s *shell) activeTab() *tab {
	if s.active < 0 || s.active >= len(s.tabs) {
		return nil
	}
	return s.tabs[s.active]
}

// activeApp is the app of the page on screen.
func (s *shell) activeApp() *app {
	if t := s.activeTab(); t != nil {
		return t.app
	}
	return nil
}

// activeTabID identifies the page without making its app state part of a UI
// key. Tests manually assembled tabs may have no ID; their position still
// distinguishes them until the normal constructor assigns one.
func (s *shell) activeTabID() uint64 {
	t := s.activeTab()
	if t == nil {
		return 0
	}
	if t.id == 0 {
		// Only test fixtures construct tabs directly. Keep an unidentified page
		// from colliding with the no-page value or another fixture at this index.
		return ^uint64(s.active)
	}
	return t.id
}

// indexOf finds a page after the tabs moved, so a queued action still names
// the page the user chose rather than the place it used to hold.
func (s *shell) indexOf(t *tab) int {
	for i, candidate := range s.tabs {
		if candidate == t {
			return i
		}
	}
	return -1
}

// tabOf finds the page an app belongs to.
func (s *shell) tabOf(a *app) *tab {
	for _, t := range s.tabs {
		if t.app == a {
			return t
		}
	}
	return nil
}

// hasHome reports whether the window already has the picker open, which the
// + button shows instead of adding a second one.
func (s *shell) hasHome() bool {
	for _, t := range s.tabs {
		if t.isHome() {
			return true
		}
	}
	return false
}

// repositoryCount is the number of pages that read a repository, which the cap
// counts; the picker is always allowed on top.
func (s *shell) repositoryCount() int {
	count := 0
	for _, t := range s.tabs {
		if t.repository() {
			count++
		}
	}
	return count
}

// activate switches the window to a page, carrying the preferences across.
func (s *shell) activate(i int) {
	if i < 0 || i >= len(s.tabs) {
		return
	}
	leaving := s.activeApp()
	// The page leaving saves the keys typed into its panes: it gets no frame
	// of its own once the switch is made.
	if prev := leaving; prev != nil {
		prev.flushEdits()
		if prev != s.tabs[i].app {
			// Only the visible tab draws the graph, whose layout is made again
			// on demand. commitKeysFor can retain an entire old list.
			prev.forgetGraphLayout()
			prev.commitKeys, prev.commitKeysFor = nil, nil
			prev.releaseHidden()
			prev.leaveHomePicture()
		}
	}
	s.pullSettings()
	s.active = i
	s.pushSettings(s.tabs[i].app)
	// A hidden Workbench holds no work; the one coming forward reads what is stale.
	if leaving != nil && leaving != s.tabs[i].app {
		leaving.workbenchHidden()
	}
	s.tabs[i].app.workbenchShown()
	// Terminals may show the Home image where the page before did not.
	s.tabs[i].app.syncWindowPicture()
	s.syncTerminals()
	if s.tabs[i].isTerminals() || s.tabs[i].isHome() {
		s.readTerminals()
	}
	s.refreshTitle()
	s.invalidate()
	s.tabs[i].app.showCodeFiles()
	// Index reads follow the repository and window lifecycle: switching back
	// to a hidden page revalidates its index before it is offered to search.
	s.tabs[i].app.resumeCodeSearchIndex()
	if leaving != s.tabs[i].app {
		s.tabs[i].app.tellDisconnected()
	}
	// The page coming in may have been hidden while its repository moved:
	// read it again so it shows what Git holds now.
	s.refreshForegroundTab()
}

// activateTab is activate for a page that may have moved.
func (s *shell) activateTab(t *tab) {
	if i := s.indexOf(t); i >= 0 {
		s.activate(i)
	}
}

// startAutoRefresh starts the timer that keeps the pages current with their
// repositories. It runs only while the window is visible and focused, so a
// window in the tray costs nothing, and it stops when the window closes.
func (s *shell) startAutoRefresh() {
	if s.window == nil || s.refreshStop != nil {
		return
	}
	stop := make(chan struct{})
	s.refreshStop = stop
	go func() {
		defer recoverBackgroundLog()
		ticker := time.NewTicker(autoRefreshInterval)
		defer ticker.Stop()
		for {
			select {
			case <-stop:
				return
			case <-ticker.C:
				// A tick starts an asynchronous read and sets no signal by
				// itself: what changes shows when the read lands.
				s.postMain(func() { s.autoRefreshTick(nativeWindowActivity(s.window)) })
			}
		}
	}()
}

// autoRefreshTick reads the active page's repository again if the user can
// see the window. It runs on the main thread, where the state lives.
func (s *shell) autoRefreshTick(activity windowActivity) {
	s.syncTrayMenu(false)
	s.recoverMissedWake()
	s.watchRequests(time.Now())
	// Recover a missed native notification before doing any repository work.
	// Entering the foreground already refreshes the active tab.
	if !s.setWindowActivity(activity) && activity == windowForeground {
		s.refreshActiveTab()
	}
}

// setWindowActivity reports a transition so that a timer tick which discovers
// focus does not immediately repeat the refresh started here.
func (s *shell) setWindowActivity(activity windowActivity) bool {
	if activity == s.windowActivity {
		return false
	}
	s.windowActivity = activity
	if activity == windowHidden {
		// Closed to the tray, nothing is fetched on the app's own account.
		for _, t := range s.tabs {
			if t.app != nil && t.app.fetching != nil && !t.app.fetching.manual {
				t.app.cancelFetch(false)
			}
		}
		s.refreshAllOnFocus = true
		s.syncTrayMenu(false)
		if s.authorAvatars != nil {
			s.authorAvatars.beginFrame(false)
		}
	}
	if activity != windowForeground {
		s.syncRepositoryWatches()
		return true
	}

	s.clearNoticesAfter(noticeSeenAfter)
	active := s.activeApp()
	if active != nil {
		if active.settingsUI.open {
			// The user may come back from the system's own login settings.
			active.readLoginStart()
		}
		active.resumeCodeSearchIndex()
		active.recheckGitReady()
		active.recheckInboxTool()
	}
	if s.refreshAllOnFocus {
		s.refreshAllOnFocus = false
		for _, t := range s.tabs {
			if t.app != nil && t.app != active {
				t.app.requestAmbientRefresh()
			}
		}
	}
	s.refreshForegroundTab()
	return true
}

func (s *shell) syncRepositoryWatches() {
	active := s.activeApp()
	for _, t := range s.tabs {
		if t.app != nil && t.app != active && t.app.onCard == nil {
			t.app.stopRepositoryWatch()
		}
	}
	if active != nil {
		active.syncRepositoryWatch()
	}
	if card := s.terminals.card.app; card != nil {
		card.syncRepositoryWatch()
	}
}

// refreshActiveTab reads the repository of the page on screen again.
func (s *shell) refreshActiveTab() {
	if a := s.activeApp(); a != nil {
		a.fetchInBackground()
		a.requestAmbientRefresh()
		if a.code.lazy && !a.code.filesTruncated {
			a.requestCodeFiles()
		}
		s.retryConnection(a)
		if !s.sleep.held {
			a.checkHostingPage(false)
		}
	}
	if card := s.terminals.card.app; card != nil {
		card.requestAmbientRefresh()
		if card.code.lazy && !card.code.filesTruncated {
			card.requestCodeFiles()
		}
		if !s.sleep.held {
			card.checkHostingPage(false)
		}
	}
}

// refreshForegroundTab catches up the active tab before attaching its watch.
// An in-flight snapshot may have read the repository before the switch back.
func (s *shell) refreshForegroundTab() {
	if a := s.activeApp(); a != nil {
		a.showCodeFiles()
		if a.state == stateEmpty {
			// A worktree added meanwhile has to restore its card's button,
			// which cannot be clicked to find out while it is disabled.
			a.scanRecentFolders()
		}
		if a.cancelRepositoryWatch == nil && a.foregroundRepositoryWatcher() != nil {
			a.requestQuietRefresh()
		} else {
			a.requestAmbientRefresh()
		}
		a.fetchWhenShown = false
		a.fetchInBackground()
		s.retryConnection(a)
		if !s.sleep.held {
			a.checkHostingPage(true)
		}
	}
	s.refreshCard()
	s.syncRepositoryWatches()
}

// cycleTab moves through the pages, wrapping at either end.
func (s *shell) cycleTab(delta int) {
	if len(s.tabs) < 2 {
		return
	}
	i := (s.active + delta) % len(s.tabs)
	if i < 0 {
		i += len(s.tabs)
	}
	s.activate(i)
}

// refreshTitle names the active page in the window's title, so the task bar
// and the window list tell the windows apart.
func (s *shell) refreshTitle() {
	if s.window == nil {
		return
	}
	title := appName
	if t := s.activeTab(); t != nil && t.repository() {
		if name := t.title(); name != "" {
			title = name + " — " + appName
		}
	}
	// The tray shows the same repository state, so it follows the same hook.
	s.syncTrayMenu(false)
	if title == s.title {
		return
	}
	s.title = title
	s.window.SetTitle(title)
}

// cleanRepoPath resolves a folder the same way each time, so "/work/repo",
// "/work/./repo" and a symbolic link to it are recognised as one repository.
func cleanRepoPath(path string) string {
	path = strings.TrimSpace(path)
	if path == "" {
		return ""
	}
	if remote, ok := canonicalRemoteReference(path); ok {
		return remote
	}
	if abs, err := filepath.Abs(path); err == nil {
		path = abs
	}
	path = repository.CanonicalWorkspacePath(path)
	if resolved, err := filepath.EvalSymlinks(path); err == nil {
		path = resolved
	}
	return filepath.Clean(path)
}

// tabForPath finds the page that already reads a repository, leaving out the
// page that is asking (a picker named after the folder it points at).
func (s *shell) tabForPath(path string, except *app) *tab {
	want := cleanRepoPath(path)
	if want == "" {
		return nil
	}
	// A folder inside a checkout opens that checkout, so it finds the tab of
	// the checkout too, instead of opening the same worktree a second time.
	top := enclosingCheckout(want)
	var inside *tab
	for _, t := range s.tabs {
		if t.app == except || !t.repository() {
			continue
		}
		have := cleanRepoPath(t.path())
		if have == want {
			return t
		}
		if inside == nil && top != "" && have == top {
			inside = t
		}
	}
	return inside
}

// enclosingCheckout is the nearest folder at or above a local path that holds
// a .git (a folder for a repository, a file for a linked worktree). It reads
// no more than the folders up to it, and says "" for anything else.
func enclosingCheckout(path string) string {
	if _, remote := canonicalRemoteReference(path); remote {
		return ""
	}
	for dir := path; ; {
		if _, err := os.Lstat(filepath.Join(dir, ".git")); err == nil {
			return dir
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return ""
		}
		dir = parent
	}
}

// isPicker reports whether a page is the picker: not reading a repository, and
// not on its way to one.
func (s *shell) isPicker(a *app) bool {
	return a != nil && a.overview == nil && a.workbench == nil && a.terminals == nil && a.state != stateReady && a.state != stateLoading
}

// claimOpen is the hook beginOpen calls first. It reports whether the window
// took the open over: the repository already has a tab, which is switched to
// (and the picker that led there is put away), or the window has reached its
// cap. Otherwise the open runs in the page that asked.
func (s *shell) claimOpen(from *app, path string) bool {
	s.releaseCardFolder(path)
	if existing := s.tabForPath(path, from); existing != nil {
		picker := s.isPicker(from)
		s.request(func() {
			if picker {
				if t := s.tabOf(from); t != nil {
					s.closeTab(t)
				}
			}
			s.activateTab(existing)
		})
		return true
	}
	if s.isPicker(from) && s.repositoryCount() >= s.repositoryLimit() {
		s.notifyTabLimit(from)
		return true
	}
	return false
}

// showHome shows the picker: the tab that already holds it, or a new one when
// the window has room. The + button and Ctrl+T lead here.
func (s *shell) showHome() {
	for i, t := range s.tabs {
		if t.isHome() {
			s.activate(i)
			return
		}
	}
	if s.repositoryCount() >= s.repositoryLimit() {
		s.notifyTabLimit(s.activeApp())
		return
	}
	t := s.newTab("")
	s.tabs = append(s.tabs, t)
	s.activate(s.indexOf(t))
}

// Keep existing Overview requests on the single Workbench tab.
func (s *shell) showOverview(id string, intent overviewIntent) {
	s.showWorkbench()
	a := s.activeApp()
	o := a.workbench.groups
	if id != "" && (o.all || id != o.config.Active) {
		a.selectWorkbenchGroup(id)
	}
	a.showTimeline(nil)
	if intent == overviewCreate {
		a.newOverview()
	} else if intent == overviewEdit {
		a.openOverviewSetup()
	}
	s.invalidate()
}

// openSecondInstance handles a command forwarded to the running app. A plain
// launch only restores the window; a path uses the caller's working directory
// and opens the repository once in the existing tab set.
func (s *shell) openSecondInstance(args []string, workingDir string) {
	if path := launchPathFrom(workingDir, args); path != "" {
		if resolved := s.launchAddress(path); resolved != "" {
			s.openTabWithPolicy(resolved, openAllowPlainEditor)
		} else {
			s.showHome()
			if t := s.activeTab(); t.isHome() {
				t.app.path = path
				t.app.openAddress(openAllowPlainEditor)
			}
		}
	}
	if s.window != nil {
		unhideApplication()
		s.window.Show()
		s.window.Focus()
	}
}

// launchAddress is the workspace a path from launchPathFrom names, or empty
// when it takes Home to say what is wrong with it or to ask how to connect.
func (s *shell) launchAddress(path string) string {
	if !strings.Contains(path, "://") {
		return path
	}
	return resolveAddress(path, s.settings.SSHProfiles).path
}

// openTab opens a repository in a page of its own, for the picker's "Open in
// new tab". An already open repository is switched to instead of duplicated.
func (s *shell) openTab(path string) {
	s.openTabWithPolicy(path, openGitOnly)
}

// openEditorTab opens a repository in a page of its own, starting on the
// editor. One already open is switched to.
func (s *shell) openEditorTab(path string) {
	path = strings.TrimSpace(path)
	if path == "" {
		return
	}
	s.releaseCardFolder(path)
	if existing := s.tabForPath(path, nil); existing != nil {
		s.activateTab(existing)
		return
	}
	if s.repositoryCount() >= s.repositoryLimit() {
		s.notifyTabLimit(s.activeApp())
		return
	}
	t := s.newTab(path)
	s.tabs = append(s.tabs, t)
	s.activate(s.indexOf(t))
	if !t.app.sectionVisible(sectionCode) {
		t.app.setSectionVisible(sectionCode, true)
		t.app.saveSettings()
	}
	t.app.startSectionOnce = sectionCode + 1
	t.app.beginOpenWithPolicy(openAllowPlainEditor)
}

// openEditorFile shows a file in the editor of its repository's tab, opening
// the tab first when there is none.
func (s *shell) openEditorFile(path, file string) {
	s.openEditorTab(path)
	t := s.tabForPath(path, nil)
	if t == nil {
		return
	}
	if a := t.app; a.state == stateReady {
		a.openGitFileInBuiltInEditor(a.snapshot.Root, file)
	} else {
		a.startFileOnce = file
	}
}

func (s *shell) openTabWithPolicy(path string, policy openPolicy) {
	s.openTabWithPolicyAndTerminal(path, policy, false)
}

func (s *shell) openOverviewCommitTab(path string, commit repository.Commit) {
	s.releaseCardFolder(path)
	existing := s.tabForPath(path, nil)
	if existing != nil && existing.app.editorOnlyWorkspace() {
		existing = s.tabForPath(path, existing.app)
	}
	if existing != nil && !existing.app.editorOnlyWorkspace() {
		a := existing.app
		a.overviewCommitTarget = commit
		s.activateTab(existing)
		if a.state == stateReady {
			a.openOverviewCommitInHistory(commit)
		}
		return
	}
	if s.repositoryCount() >= s.repositoryLimit() {
		s.notifyTabLimit(s.activeApp())
		return
	}
	t := s.newTab(path)
	s.tabs = append(s.tabs, t)
	s.activate(s.indexOf(t))
	t.app.beginOpenWithCommit(openGitOnly, commit)
}

// openRequestTab shows a pull request in its repository's tab, opening the tab
// first when there is none.
func (s *shell) openRequestTab(path string, item forge.ChangeRequest) {
	s.releaseCardFolder(path)
	existing := s.tabForPath(path, nil)
	if existing != nil && existing.app.editorOnlyWorkspace() {
		existing = s.tabForPath(path, existing.app)
	}
	if existing != nil && !existing.app.editorOnlyWorkspace() {
		s.activateTab(existing)
		if a := existing.app; a.state == stateReady {
			a.showRequest(item)
		} else {
			a.requestTarget = &item
		}
		return
	}
	if s.repositoryCount() >= s.repositoryLimit() {
		s.notifyTabLimit(s.activeApp())
		return
	}
	t := s.newTab(path)
	s.tabs = append(s.tabs, t)
	s.activate(s.indexOf(t))
	t.app.requestTarget = &item
	t.app.beginOpenWithPolicy(openGitOnly)
}

// openTabWithPolicyAndTerminal applies a terminal request to the actual
// destination tab. Starting it before a successful open would use an empty or
// previous repository root, so the app defers it until installation succeeds.
func (s *shell) openTabWithPolicyAndTerminal(path string, policy openPolicy, showTerminal bool) {
	path = strings.TrimSpace(path)
	if path == "" {
		return
	}
	s.releaseCardFolder(path)
	if existing := s.tabForPath(path, nil); existing != nil {
		s.activateTab(existing)
		if showTerminal {
			existing.app.openTerminalWhenReady()
		}
		return
	}
	if s.repositoryCount() >= s.repositoryLimit() {
		s.notifyTabLimit(s.activeApp())
		return
	}
	t := s.newTab(path)
	s.tabs = append(s.tabs, t)
	s.activate(s.indexOf(t))
	t.app.beginOpenWithPolicy(policy)
	if showTerminal {
		t.app.openTerminalWhenReady()
	}
}

// prepareTabsShutdown flushes pending editors without removing any page. Only
// after every page reports success may its final synchronous teardown run. A
// failed save therefore leaves the complete set of tabs and sessions intact.
func (s *shell) prepareTabsShutdown(tabs []*tab, run func()) {
	if len(tabs) == 0 {
		run()
		return
	}
	candidate := tabs[0]
	if candidate == nil || candidate.app == nil {
		s.prepareTabsShutdown(tabs[1:], run)
		return
	}
	candidate.app.prepareShutdown(func(ok bool) {
		if !ok {
			return
		}
		s.prepareTabsShutdown(tabs[1:], run)
	})
}

// shutdownApp performs final teardown after prepareTabsShutdown succeeds. The
// transfer queue closes off the UI thread; Main joins outstanding closes on exit.
func (s *shell) shutdownApp(a *app) {
	if a == nil {
		return
	}
	a.stopWorkbench()
	if a.terminals != nil {
		s.closeTerminalsPage()
	}
	a.shutdownRemoteTransfers()
	a.shutdown()
	s.work.drop(a)
}

// closeTabFor gives up the page an app belongs to, as the app's crash screen
// and its "Back to repositories" ask.
func (s *shell) closeTabFor(a *app) {
	if t := s.tabOf(a); t != nil {
		s.request(func() { s.closeTab(t) })
		return
	}
	if c := &s.terminals.card; a.cardOnly {
		s.request(func() {
			if c.app == a {
				c.release(false)
			}
			c.folders = slices.DeleteFunc(c.folders, func(t *tab) bool { return t.app == a })
			c.open = false
			c.showTerminals()
			s.shutdownApp(a)
		})
		return
	}
	s.prepareTabsShutdown([]*tab{{app: a}}, func() { s.shutdownApp(a) })
}

// canClose reports whether closing a page would leave the window with a page:
// the last picker stays, and a lone repository leaves a fresh picker behind.
func (s *shell) canClose(t *tab) bool {
	return len(s.tabs) > 1 || t.repository() || t.ownPage()
}

// closeTab closes a page. The last page is never dropped to nothing: a lone
// repository leaves the picker behind, and a lone picker stays.
func (s *shell) closeTab(t *tab) {
	s.confirmClosingTabs([]*tab{t}, func() { s.closeTabConfirmed(t) })
}

// confirmCodeTabs visits each affected repository, showing its unsaved prompt
// before any page is removed. Cancelling leaves every page intact.
func (s *shell) confirmCodeTabs(tabs []*tab, run func()) {
	for index, candidate := range tabs {
		if s.indexOf(candidate) < 0 || len(candidate.app.dirtyCodePaths()) == 0 {
			continue
		}
		s.activate(s.indexOf(candidate))
		candidate.app.confirmCodeChanges(candidate.app.dirtyCodePaths(), func() {
			s.confirmCodeTabs(tabs[index+1:], run)
		})
		s.invalidate()
		return
	}
	run()
}

func (s *shell) closeTabConfirmed(t *tab) {
	if s.indexOf(t) < 0 {
		return
	}
	if len(s.tabs) == 1 && !t.repository() && !t.ownPage() {
		return
	}
	s.prepareTabsShutdown([]*tab{t}, func() {
		i := s.indexOf(t)
		if i < 0 {
			return
		}
		if len(s.tabs) == 1 {
			s.shutdownApp(t.app)
			s.tabs[0] = s.newTab("")
			s.active = 0
			s.pushSettings(s.tabs[0].app)
			s.refreshTitle()
			s.invalidate()
			return
		}
		wasActive := s.activeTab()
		s.shutdownApp(t.app)
		s.tabs = append(s.tabs[:i], s.tabs[i+1:]...)
		s.reindex(wasActive)
		if s.activeTab() != wasActive {
			s.refreshForegroundTab()
		}
		s.invalidate()
	})
}

// closeOthers closes every page that can be closed besides t, keeping pinned
// pages as Chrome does.
func (s *shell) closeOthers(t *tab) {
	var closing []*tab
	for _, candidate := range s.tabs {
		if candidate != t && !candidate.pinned {
			closing = append(closing, candidate)
		}
	}
	s.confirmClosingTabs(closing, func() { s.closeOthersConfirmed(t) })
}

func (s *shell) closeOthersConfirmed(t *tab) {
	if s.indexOf(t) < 0 {
		return
	}
	var closing []*tab
	for _, candidate := range s.tabs {
		if candidate != t && !candidate.pinned {
			closing = append(closing, candidate)
		}
	}
	s.prepareTabsShutdown(closing, func() {
		wasActive := s.activeTab()
		targets := make(map[*tab]bool, len(closing))
		for _, candidate := range closing {
			targets[candidate] = true
		}
		kept := make([]*tab, 0, len(s.tabs))
		for _, candidate := range s.tabs {
			if !targets[candidate] {
				kept = append(kept, candidate)
				continue
			}
			s.shutdownApp(candidate.app)
		}
		s.tabs = kept
		s.reindex(wasActive)
		// The page that led here stays on screen when the one it replaced was
		// the page the user was reading.
		if wasActive != nil && s.indexOf(wasActive) < 0 {
			s.activate(s.indexOf(t))
		}
		s.invalidate()
	})
}

// closeRight closes the pages after t that can be closed, leaving pinned ones.
func (s *shell) closeRight(t *tab) {
	index := s.indexOf(t)
	if index < 0 {
		return
	}
	var closing []*tab
	for _, candidate := range s.tabs[index+1:] {
		if !candidate.pinned {
			closing = append(closing, candidate)
		}
	}
	s.confirmClosingTabs(closing, func() { s.closeRightConfirmed(t) })
}

func (s *shell) closeRightConfirmed(t *tab) {
	i := s.indexOf(t)
	if i < 0 {
		return
	}
	var closing []*tab
	for _, candidate := range s.tabs[i+1:] {
		if !candidate.pinned {
			closing = append(closing, candidate)
		}
	}
	s.prepareTabsShutdown(closing, func() {
		wasActive := s.activeTab()
		targets := make(map[*tab]bool, len(closing))
		for _, candidate := range closing {
			targets[candidate] = true
		}
		kept := make([]*tab, 0, len(s.tabs))
		for _, candidate := range s.tabs {
			if targets[candidate] {
				s.shutdownApp(candidate.app)
				continue
			}
			kept = append(kept, candidate)
		}
		s.tabs = kept
		s.reindex(wasActive)
		if s.activeTab() != wasActive {
			s.refreshForegroundTab()
		}
		s.invalidate()
	})
}

// closeAll closes every page and leaves the picker in the window.
func (s *shell) closeAll() {
	s.confirmClosingTabs(append([]*tab(nil), s.tabs...), s.closeAllConfirmed)
}

func (s *shell) closeAllConfirmed() {
	closing := append([]*tab(nil), s.tabs...)
	s.prepareTabsShutdown(closing, func() {
		for _, t := range closing {
			if s.indexOf(t) >= 0 {
				s.shutdownApp(t.app)
			}
		}
		s.tabs = nil
		s.active = 0
		t := s.newTab("")
		s.tabs = []*tab{t}
		s.pushSettings(t.app)
		s.refreshTitle()
		s.invalidate()
	})
}

// reindex points the window at the page that was active before pages went
// away, or at the nearest one that is left.
func (s *shell) reindex(active *tab) {
	if i := s.indexOf(active); i >= 0 {
		s.active = i
	} else if s.active >= len(s.tabs) {
		s.active = len(s.tabs) - 1
	}
	if s.active < 0 {
		s.active = 0
	}
	s.pushSettings(s.activeApp())
	s.activeApp().showCodeFiles()
	s.refreshTitle()
}

// togglePin pins a page to the front, or lets it back among the others.
func (s *shell) togglePin(t *tab) {
	i := s.indexOf(t)
	if i < 0 {
		return
	}
	wasActive := s.activeTab()
	s.pullSettings()
	t.pinned = !t.pinned
	pinned := make([]*tab, 0, len(s.tabs))
	for _, candidate := range s.tabs {
		if candidate.pinned {
			pinned = append(pinned, candidate)
		}
	}
	for _, candidate := range s.tabs {
		if !candidate.pinned {
			pinned = append(pinned, candidate)
		}
	}
	s.tabs = pinned
	s.active = s.indexOf(t)
	if t != wasActive {
		s.refreshForegroundTab()
	} else {
		s.syncRepositoryWatches()
	}
	s.invalidate()
}

// hasOtherClosable reports whether "Close other tabs" would close anything.
func (s *shell) hasOtherClosable(t *tab) bool {
	for _, candidate := range s.tabs {
		if candidate != t && !candidate.pinned {
			return true
		}
	}
	return false
}

// hasClosableRight reports whether "Close tabs to the right" would close
// anything.
func (s *shell) hasClosableRight(t *tab) bool {
	i := s.indexOf(t)
	if i < 0 {
		return false
	}
	for j := i + 1; j < len(s.tabs); j++ {
		if !s.tabs[j].pinned {
			return true
		}
	}
	return false
}

// repositoryLimit is how many repositories the window may hold. A lower choice
// closes none that are open.
func (s *shell) repositoryLimit() int {
	if a := s.activeApp(); a != nil {
		return normalizeRepositoryLimit(a.settings.RepositoryLimit)
	}
	return normalizeRepositoryLimit(s.settings.RepositoryLimit)
}

func normalizeRepositoryLimit(limit int) int {
	if limit == 0 {
		return defaultRepositoryTabs
	}
	return min(max(limit, leastRepositoryTabs), mostRepositoryTabs)
}

// notifyTabLimit explains why another repository cannot open.
func (s *shell) notifyTabLimit(a *app) {
	if a == nil {
		return
	}
	a.notify("error", "Tab limit reached",
		trf("lazygitGo keeps up to %d repositories open at once. Close a tab before opening another.",
			s.repositoryLimit()))
	s.invalidate()
}
