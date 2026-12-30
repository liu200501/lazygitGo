package app

import (
	"slices"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
	st "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// followState is the window's upkeep after a change of state: the changes a
// click or a menu queued, then what follows the tabs.
func (s *shell) followState() {
	queued := len(s.pending) > 0
	s.applyPending()
	s.followDeepLinks()
	// First, as the terminals take the settings the page has just changed.
	s.pullSettings()
	s.pullLayout(s.terminals.card.app)
	s.syncTerminals()
	if s.authorAvatars != nil {
		s.authorAvatars.beginFrame(s.windowActivity != windowHidden)
	}
	s.persistTabs()
	s.refreshTitle()
	s.refreshNativeHelpEnabled()
	if queued {
		redraw()
	}
}

func (s *shell) chromeView(chrome float32) {
	ui.Column().Style(st.Width(st.Fill), st.Height(st.Fill), st.Grow(1)).Children(func() {
		ui.DynamicOn(func() bool { trackUI(); return s.crash != "" }, func(crashed bool) {
			if crashed {
				s.crashView(nil)
				return
			}
			ui.Errored(func(err error, reset func()) {
				reportViewFault(err)
				s.recoverView(err)
				s.crashView(reset)
			}, func() { s.surfaceView(chrome) })
		})
	})
}

func (s *shell) surfaceView(chrome float32) {
	ui.Column().Style(st.Width(st.Fill), st.Height(st.Fill), s.surfaceRadius(), st.Overflow(st.Clip),
		st.Background(st.Palette.Background)).
		OnFileDragOver(safeEvent(func(over bool) {
			if s.fileDragOver != over {
				s.fileDragOver = over
				redraw()
			}
		})).
		OnFileDrop(safeEvent(func(paths []string) {
			s.fileDragOver = false
			s.dropPaths(paths)
			redraw()
		})).
		Children(func() {
			s.titleBarView()
			ui.Divider()
			ui.Column().Style(st.Grow(1), st.Width(st.Fill), st.MinHeight(0)).Children(func() {
				// A pointer key makes the remake inspector print both pointees to
				// compare them. An app owns repository-scale Editor and index state,
				// so that development check can freeze a large tab as it leaves the screen.
				ui.DynamicOn(func() uint64 { trackUI(); return s.activeTabID() }, func(_ uint64) {
					if a := s.activeApp(); a != nil {
						a.frame(chrome)
					}
				})
			})
			s.fileDropOverlayView()
		})
	// Shell overlays are made after the page, so they cover the full window
	// while existing app safety modals retain opening priority.
	s.commandPaletteView()
	s.activityCenterView()
	s.packageUpdateView()
}

// recoverView records a fault in the chrome, as the app records one in a page.
func (s *shell) recoverView(fault any) {
	if s.crash != "" {
		return
	}
	s.crash = describeFault(fault)
	if a := s.activeApp(); a != nil && a.commandLog != nil {
		a.commandLog.Note("Unexpected window chrome failure: " + s.crash)
	}
}

// crashView keeps the window useful when its chrome failed: the message, and
// a way to try again.
func (s *shell) crashView(retry func()) {
	ui.Column().Style(st.Width(st.Fill), st.Height(st.Fill), s.surfaceRadius(), st.Overflow(st.Clip),
		st.Background(st.Palette.Background)).Children(func() {
		faultScreen("", s.crash, func() {
			ui.PrimaryButton(tr("Try again")).OnClick(handler(func() {
				s.crash = ""
				if retry != nil {
					retry()
				}
			}))
			if a := s.activeApp(); a != nil {
				navButton(tr("Export diagnostics")).OnClick(handler(a.exportDiagnostics))
			}
		})
	})
}

// applyPending runs what the last frame asked for, in the order it was asked.
func (s *shell) applyPending() {
	for len(s.pending) > 0 {
		fn := s.pending[0]
		s.pending = s.pending[1:]
		fn()
	}
}

// request queues a change to the window's pages and asks for the frame that
// applies it.
func (s *shell) request(fn func()) {
	s.pending = append(s.pending, fn)
	s.invalidate()
}

func cloneHostingConfiguration(accounts []hostingAccount, bindings map[string]hostingBinding) ([]hostingAccount, map[string]hostingBinding) {
	accounts = append([]hostingAccount(nil), accounts...)
	for index := range accounts {
		accounts[index].Aliases = append([]string(nil), accounts[index].Aliases...)
	}
	clonedBindings := make(map[string]hostingBinding, len(bindings))
	for path, binding := range bindings {
		clonedBindings[path] = binding
	}
	return accounts, clonedBindings
}

// spreadIssueTrackers shares the issue trackers and which repository uses
// which. The slices and maps are replaced on every change, never written to.
func (s *shell) spreadIssueTrackers(source *app) {
	if source == nil {
		return
	}
	s.settings.IssueTrackers, s.settings.IssueChoices = source.settings.IssueTrackers, source.settings.IssueChoices
	s.settings.HiddenIssuePages = source.settings.HiddenIssuePages
	s.settings.HostingAccounts, _ = cloneHostingConfiguration(source.settings.HostingAccounts, nil)
	for _, tab := range s.tabs {
		if tab == nil || tab.app == nil || tab.app == source {
			continue
		}
		tab.app.settings.IssueTrackers, tab.app.settings.IssueChoices = source.settings.IssueTrackers, source.settings.IssueChoices
		tab.app.settings.HiddenIssuePages = source.settings.HiddenIssuePages
		tab.app.settings.HostingAccounts, _ = cloneHostingConfiguration(source.settings.HostingAccounts, nil)
		if tab.app.session != nil {
			tab.app.leaveHiddenIssues()
		}
	}
}

// spreadHostingAccess shares profile edits with every open page. Tokens never
// pass through settings; the keychain is addressed by the same profile ID.
func (s *shell) spreadHostingAccess(source *app) {
	if source == nil {
		return
	}
	accounts, bindings := cloneHostingConfiguration(source.settings.HostingAccounts, source.settings.HostingBindings)
	s.settings.HostingAccounts, s.settings.HostingBindings = accounts, bindings
	// Replaced on every change, never written to.
	s.settings.HostingRoutes = source.settings.HostingRoutes
	s.settings.HostingToolPaths = source.settings.HostingToolPaths
	s.settings.GitPath, s.settings.GitLFSPath = source.settings.GitPath, source.settings.GitLFSPath
	if s.notices != nil {
		s.notices.watch.retry()
	}
	s.spreadIssueTrackers(source)
	// Those read for the card alone have requests and issues on show too.
	for _, tab := range slices.Concat(s.tabs, s.terminals.card.folders) {
		if tab == nil || tab.app == nil || tab.app == source {
			continue
		}
		tab.app.settings.HostingAccounts, tab.app.settings.HostingBindings = cloneHostingConfiguration(accounts, bindings)
		tab.app.settings.HostingRoutes = source.settings.HostingRoutes
		tab.app.settings.HostingToolPaths = source.settings.HostingToolPaths
		tab.app.settings.GitPath, tab.app.settings.GitLFSPath = source.settings.GitPath, source.settings.GitLFSPath
		if tab.app.session != nil {
			if tab.app.changeRequests.loaded || tab.app.changeRequests.loading || tab.app.workspaceTab == sectionPullRequests {
				tab.app.reloadChangeRequestsAfterAccessChange()
			} else {
				tab.app.applyHostingAccess(tab.app.session)
			}
			tab.app.reloadIssuesAfterAccessChange()
		}
	}
}

// spreadGitTools gives every other tab the git-lfs path the source tab saved
// and has each reload its repository. PATH is shared by the whole process, so
// the reload is what makes pages that failed before show their real state.
func (s *shell) spreadGitTools(source *app) {
	if source == nil {
		return
	}
	s.settings.GitPath, s.settings.GitLFSPath = source.settings.GitPath, source.settings.GitLFSPath
	for _, tab := range s.tabs {
		if tab == nil || tab.app == nil || tab.app == source {
			continue
		}
		tab.app.settings.GitPath, tab.app.settings.GitLFSPath = source.settings.GitPath, source.settings.GitLFSPath
		if tab.app.session != nil {
			tab.app.requestQuietRefresh()
		}
	}
}

// pullSettings takes the preferences the active page edited, so the chrome and
// the next page it switches to share them.
func (s *shell) pullSettings() {
	a := s.activeApp()
	if a == nil {
		return
	}
	s.settings = a.settings
	s.settingsLoaded = a.settingsLoaded
	s.pullLayout(a)
	applyResourceReadout(s.settings)
	setWorkingColor(s.settings)
	// The safety journal switch is the window's, read by every tab's session.
	repository.SetSafetyLevel(a.settings.safetyLevel())
	repository.SetJJEnabled(!a.settings.DisableJJ)
	repository.SetFastReads(!a.settings.FastModeOff)
}

// pushSettings gives a page the window's preferences, with the toggles the
// settings modal mirrors into an app.
func (s *shell) pushSettings(a *app) {
	if a == nil {
		return
	}
	orderChanged := a.settings.GraphTopological != s.settings.GraphTopological
	a.settings = s.settings
	if orderChanged && a.graphFilter.narrows() {
		a.reloadGraphOrder()
	}
	a.settingsLoaded = s.settingsLoaded
	a.pathUserData = s.pathUserData
	a.pathCache = s.pathCache
	a.diffSplit = s.settings.DiffSplit
	a.diffWrap = s.settings.DiffWrap
	diffConnectors.Store(!s.settings.DiffConnectorsOff)
	diffMovedLines.Store(s.settings.ShowMovedLines)
	diffFoldFunctions.Store(s.settings.DiffFoldFunctions)
	singleFolderFoldingOff.Store(s.settings.NoFoldSingleFolders)
	if a.workbench == nil {
		a.commitDetailsLayout = s.settings.CommitDetailsLayout
	}
	a.ignoreUntracked = s.settings.IgnoreUntracked
	s.pushLayout(a)
	a.ensureVisibleSection()
}
