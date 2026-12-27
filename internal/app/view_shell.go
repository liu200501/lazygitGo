package app

import (
	"fmt"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// The workspace sections, in tab order; the indices match a.workspaceTab and
// the digit shortcuts.
const (
	sectionCode = iota
	sectionChanges
	sectionHistory
	sectionGraph
	sectionBranches
	sectionStash
	sectionTags
	sectionWorktrees
	sectionAgents
	sectionSubmodules
	sectionReflog
	sectionCompare
	sectionOverview
	sectionPullRequests
	sectionTerminal
	sectionActions
	sectionReleases
	workspaceSectionCount
)

var workspaceSections = []string{
	"Editor", "Changes", "History", "Graph", "Branches", "Stash", "Tags",
	"Worktrees", "Agent tasks", "Submodules", "Reflog", "Compare refs", "Overview",
	"Pull Request", "Terminal", "GitHub Actions", "Releases",
}

// workspaceSectionIDs are the stable names of the sections the settings
// store, in the order of workspaceSections. A stored id keeps working if the
// sections are ever reordered.
var workspaceSectionIDs = []string{
	"code", "changes", "history", "graph", "branches", "stash", "tags",
	"worktrees", "agents", "submodules", "reflog", "compare", "overview",
	"pull-requests", "terminal-page", "actions", "releases",
}

// defaultVisibleSections shows every workspace section on a fresh install
// except Agents, a specialist task workbench, and Terminal, which the dock
// already offers on every page. Settings turns them on. Users can
// still hide other specialist sections in Settings.
var defaultVisibleSections = slices.DeleteFunc(slices.Clone(workspaceSectionIDs),
	func(id string) bool { return id == "agents" || id == "terminal-page" })

// defaultSectionOrder places the new Overview first without renumbering or
// rewriting any pre-existing section enum. Non-empty legacy orders append it
// during migration instead of changing the user's established relative order.
func defaultSectionOrder() []string {
	return append([]string{"overview"}, slices.DeleteFunc(slices.Clone(workspaceSectionIDs),
		func(id string) bool { return id == "overview" })...)
}

// navPaneDefault is the section sidebar's width, until its divider moves it.
const navPaneDefault = 172

// uiFaultHook lets a test inject a fault while a frame builds, to prove the
// boundary below contains it. It is nil in the running app.
var uiFaultHook func()

// view is a window showing this page alone, as tests build one. The app's own
// window draws its pages inside the shell (shell.view).
func (a *app) view() {
	newUI()
	a.attachUI()
	installWindowKeys()
	followSettings(func() *app { return a })
	toastViewport(0)
	ui.DynamicOn(func() string { trackUI(); return normalizeLanguage(a.settings.Language) }, func(language string) {
		currentLanguage = language
		a.frame(0)
	})
}

// followSettings keeps the window's theme, fonts and text language to the
// settings of the page on show.
func followSettings(current func() *app) {
	window := ui.Current()
	window.Root().Lang(func() string {
		trackUI()
		if a := current(); a != nil {
			return cjkTextLanguage(normalizeLanguage(a.settings.Language))
		}
		return ""
	})
	ui.Watch(func() string {
		trackUI()
		if a := current(); a != nil {
			return themeSignature(a.settings)
		}
		return ""
	}, func(_, _ string) {
		if a := current(); a != nil {
			window.SetThemes(themeForSettingsCached(a.settings, false), themeForSettingsCached(a.settings, true))
		}
	})
	ui.Watch(func() int { return uiRevision().Get() }, func(_, _ int) {
		if a := current(); a != nil {
			quitOnClose = a.settings.QuitOnClose
			a.applyBufferFonts()
			a.syncHomeBackground()
		}
	})
}

// frame is one page. A fault while it is made or follows its state must not
// close the window: the safe screen takes the page's place.
func (a *app) frame(topInset float32) {
	a.attachUI()
	ui.Column().Style(s.Grow(1), s.Width(s.Fill), s.MinHeight(0)).Children(func() {
		ui.DynamicOn(func() bool { trackUI(); return a.crash != "" }, func(crashed bool) {
			if crashed {
				a.crashView(nil)
				return
			}
			ui.Errored(func(err error, reset func()) {
				a.recoverView(err)
				a.crashView(reset)
			}, func() {
				if uiFaultHook != nil {
					uiFaultHook()
				}
				a.bodyView(topInset)
			})
		})
	})
}

// pageKind is which of the pages an app shows.
func (a *app) pageKind() int {
	switch {
	case a.state == stateReady:
		return 1
	case a.overview != nil:
		return 2
	}
	return 0
}

// bodyView makes the page. topInset is the room the window's own chrome takes
// above it, so the notifications and macOS's native window controls stay clear
// of overlays. The dialogs are made once here and show themselves.
func (a *app) bodyView(topInset float32) {
	window := ui.Current()
	buttonSink = a
	a.keyWindow = window
	a.services = currentServices()
	a.installShortcutObserver()
	a.registerShortcuts()
	type notificationSurface struct {
		page, section, logTab int
		workspace, editorFile string
	}
	ui.Watch(live(func() notificationSurface {
		surface := notificationSurface{page: a.pageKind(), section: a.workspaceTab, logTab: -1, workspace: a.notificationWorkspace()}
		if a.commandLogOpen {
			surface.logTab = a.commandLogTab()
		}
		if a.workspaceTab == sectionCode {
			surface.editorFile = a.code.active
		}
		return surface
	}), func(_, previous notificationSurface) {
		if previous != (notificationSurface{}) {
			a.dismissToasts(window)
		}
	})
	ui.Watch(func() int { return uiRevision().Get() }, func(_, _ int) { a.followState(window) })
	ui.AfterFrame(safeEvent0(func() {
		a.keyboardTextFocus = window.FocusTakesText()
		a.afterKeyboardFrame()
		// What was queued with no change of state to follow, as before the
		// page was first made.
		a.flushToasts(window)
	}))
	overlayTopInset := s.Top(0)
	if systemWindowControls {
		// AppKit keeps its traffic lights above window-relative overlays.
		// Follow the native title bar, whose height can arrive after this view
		// is built, and leave its divider clear too. Other platforms keep the
		// overlays at the window's top edge.
		overlayTopInset = s.Dynamic(func() s.Attr {
			return s.Top(max(float32(titleBarHeight), window.TitleBar().Get().Height) + 1)
		})
	}
	root := ui.Column().Style(s.Grow(1), s.Width(s.Fill), s.MinHeight(0))
	root.OnKey(safeEventBool(a.helpKeyFromText))
	root.Children(func() {
		ui.DynamicOn(func() int { trackUI(); return a.pageKind() }, func(kind int) {
			switch kind {
			case 1:
				a.appView(overlayTopInset)
			case 2:
				a.overviewView()
			default:
				a.welcomeView(topInset)
			}
		})
	})
	a.branchFullscreenView(overlayTopInset)
	a.diffFullscreenView(overlayTopInset)
	a.requestDiffFullscreen(overlayTopInset)
	a.commitActionModals()
	a.rebasePlanModal()
	a.branchFormModal()
	a.branchNoteModal()
	a.backupBranchModal()
	a.backupStashedModal()
	a.stackSyncModal()
	a.repositoryPerformanceModal()
	a.moveCommitsModal()
	a.recoveryModal()
	a.stashFormModal()
	a.stashRenameModal()
	a.reflogFilterModal()
	a.listFilterModals()
	// Below the forms and confirmations it opens.
	a.remoteManagerModal()
	a.remoteFormModal()
	a.forkRemoteModal()
	a.remoteWebURLFormModal()
	a.commitFormModal()
	a.commitPatternModal()
	a.tagFormModal()
	a.worktreeFormModal()
	a.agentTaskFormModal()
	a.worktreeMoveFormModal()
	a.worktreeLockFormModal()
	a.worktreeRepairFormModal()
	a.worktreePruneFormModal()
	a.submoduleFormModal()
	a.submoduleEditModal()
	a.homeWorktreesModal()
	a.overviewPickerModal()
	ui.DynamicOn(live(func() *overviewState { return a.pickerEdit }), func(o *overviewState) {
		if o != nil {
			a.overviewSetupModal(o)
		}
	})
	a.recentRenameModal()
	a.codeFileFormModal()
	a.codeWorkspaceFolderModal()
	a.codeLanguageDialogView()
	a.codeLanguagePickerView()
	a.terminalRenameModal()
	a.cloneModal()
	a.cleanForkModal()
	a.bisectFormModal()
	a.pushDialog()
	a.exportPatchFormModal()
	a.sshWorkspaceModal()
	a.hostingAccessModal()
	a.hostingToolPathsModal()
	a.changeRequestFilterModal()
	a.requestSearchModal()
	a.actionDispatchModal()
	a.releaseEditModal()
	a.releaseAssetReplaceModal()
	a.releaseDownloadModal()
	a.changeRequestDisplayOptions()
	a.patchPreviewModal()
	a.customPatchModal()
	a.customPatchHistoryModal()
	a.changeCourierModal()
	a.commandLogModal()
	a.commandPromptModal()
	a.settingsModal()
	a.themeEditorModal()
	a.keybindingsModal()
	a.docsModal()
	a.commitFilterModal()
	a.branchListFilterModal()
	a.historyChangesModal()
	a.lineHistoryModal()
	a.commitDescriptionModal()
	a.authorCardModal(false)
	a.confirmModal()
	a.sshHostKeyModal()
	// Last of the dialogs: the switch that raises it sits in Settings and in
	// the recovery dialog, and the notice must show above both.
	a.safetyJournalWarningModal()
}

// followState is the page's upkeep after a change of its state: what a view
// that runs once cannot do as it draws.
func (a *app) followState(window *ui.Context) {
	a.applyPendingRecent()
	if a.state == stateReady {
		a.flushEdits()
		if a.paneMax.on && (a.paneMax.section != a.workspaceTab || a.paneMax.drawer != a.fileHistoryOpen) {
			// Another section was opened: its panes were never folded.
			a.restoreMaximizedPane()
		}
		if a.graphMax.on && a.workspaceTab != sectionGraph {
			a.restoreMaximizedGraph()
		}
		a.syncNavSelection()
	}
	// The clock of the status bar's tooltip follows what the bar shows,
	// whichever code started the work.
	if !a.working() {
		a.actionStarted = time.Time{}
	} else if a.actionStarted.IsZero() {
		a.actionStarted = time.Now()
	}
	a.flushToasts(window)
}

// working reports whether the status bar shows work going on.
func (a *app) working() bool {
	return a.customCommandRunning || a.actionBusy && a.fileMutation.phase != fileMutationChecking
}

// recoverView records a fault in the page and tells the command log.
func (a *app) recoverView(fault any) {
	if a.crash != "" {
		return
	}
	a.crash = describeFault(fault)
	if a.commandLog != nil {
		a.commandLog.Note("Unexpected UI failure: " + a.crash)
	}
}

// describeFault turns a recovered value into a line worth showing.
func describeFault(r any) string {
	if err, ok := r.(error); ok {
		return safeError(err)
	}
	return fmt.Sprintf("%v", r)
}

// crashView is the safe screen a fault falls back to. It keeps the window
// usable: the repository can be put aside and another opened, or the page made
// again once the cause has passed. retry, when given, is how.
func (a *app) crashView(retry func()) {
	again := handler(func() {
		a.crash = ""
		if retry != nil {
			retry()
		}
	})
	faultScreen("The fault was contained, and the repository was not changed by it. "+
		"Go back to the picker, or try drawing the window again.", a.crash, func() {
		navPrimaryButton(tr("Back to repositories")).OnClick(handler(func() {
			a.closeRepository()
			again()
		}))
		navButton(tr("Try again")).OnClick(safeEvent0(again))
	})
}

// faultScreen is the safe screen of a page or of the window's chrome.
func faultScreen(note, fault string, buttons func()) {
	centered := s.TextAlign(s.Center)
	ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Grow(1), s.Align(s.Center), s.Justify(s.Center),
		s.Gap(14), s.Padding(28)).Children(func() {
		ui.Box().Style(s.Width(52), s.Height(52), s.Radius(14), s.Align(s.Center), s.Justify(s.Center),
			s.Background(s.Palette.Danger.Alpha(0.14))).Children(func() {
			ui.Icon(conflictIcon).Style(s.FontSize(26), s.TextColor(s.Palette.Danger))
		})
		ui.Text(tr("This window hit an unexpected problem")).Style(s.FontSize(21), s.FontWeight(s.Bold), centered)
		if note != "" {
			ui.Text(tr(note)).Style(s.TextColor(s.Palette.TextMuted), centered, s.MaxWidth(560))
		}
		ui.Text(fault).Style(s.TextColor(s.Palette.Danger), centered, s.MaxWidth(560)).Selectable()
		ui.Row().Style(s.Gap(8)).Children(buttons)
	})
}

// pickerErrorView shows a failed open beside the path form while the recent
// list remains available.
func (a *app) pickerErrorView() {
	ui.Column().Style(s.MaxWidth(720), s.Width(s.Fill), s.AlignSelf(s.Center), s.Gap(6),
		s.Padding(16, 18), s.Background(s.Palette.Danger.Alpha(0.1)),
		s.BorderWidth(1), s.BorderColor(s.Palette.Danger.Alpha(0.45)),
		themed(func(t *ui.Theme) s.Attr { return s.Radius(t.Radius + 4) })).Children(func() {
		ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
			ui.Icon(abortIcon).Style(s.FontSize(16), s.TextColor(s.Palette.Danger))
			ui.Text(tr("Could not open repository")).Style(s.FontSize(16), s.FontWeight(s.Bold), s.TextColor(s.Palette.Danger))
		})
		ui.Text(live(func() string { return a.errMessage })).Style(s.TextColor(s.Palette.TextMuted))
	})
}

// loadingView is the whole picker while a repository opens: the field, the
// history and the shortcuts step aside for one quiet page with the way out.
func (a *app) loadingView() {
	ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill), s.Background(s.Palette.Background)).Children(func() {
		a.homeBackgroundView()
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Align(s.Center), s.Justify(s.Center),
			s.Gap(16), s.Padding(28)).Children(func() {
			ui.Box().Style(s.Width(80), s.Height(80), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
				appLogo(80)
			})
			ui.Text(tr("Opening repository")).Style(s.FontSize(22), s.FontWeight(s.Bold))
			path := live(func() string { return a.path })
			ui.Text(path).Style(s.TextColor(s.Palette.TextMuted), s.MaxWidth(660), s.TextAlign(s.Center),
				s.SingleLine(true)).Tooltip(path).Hidden(liveBool(func() bool { return a.path == "" }))
			ui.Row().Style(s.Align(s.Center), s.Gap(10)).Children(func() {
				ui.Spinner().Label(tr("Opening repository"))
				ui.Text(tr("Reading branches, changes and history…")).Style(s.TextColor(s.Palette.TextMuted))
			})
			navButton(tr("Cancel")).Tooltip(tr("Cancel (Escape) — stop opening and go back to the picker")).
				OnClick(handler(a.cancelLoading))
		})
	})
}

// initPromptView offers to adopt a folder that holds no Git repository yet:
// initialize it here, choose another folder, or leave it as it is.
func (a *app) initPromptView() {
	ui.Column().Style(s.MaxWidth(720), s.Width(s.Fill), s.AlignSelf(s.Center), s.Gap(10), s.Padding(18),
		s.Background(s.Palette.Warning.Alpha(0.1)), s.BorderWidth(1), s.BorderColor(s.Palette.Warning.Alpha(0.5)),
		themed(func(t *ui.Theme) s.Attr { return s.Radius(t.Radius + 4) })).Children(func() {
		ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
			ui.Icon(conflictIcon).Style(s.FontSize(17), s.TextColor(s.Palette.Warning))
			ui.Text(tr("This folder is not a Git repository")).Style(s.FontSize(16), s.FontWeight(s.Bold))
		})
		ui.Text(live(func() string {
			return trf("%s has no Git repository yet. Initialize one here to manage its changes, or pick another folder.", a.offerInitPath)
		})).Style(s.TextColor(s.Palette.TextMuted))
		ui.Row().Style(s.Align(s.Center), s.Gap(8), s.Wrap(true)).Children(func() {
			iconTextButton("Initialize repository", "Create a Git repository in this folder",
				initRepoIcon, true, a.initializeRepository)
			iconTextButton("Choose another folder", "Pick a different folder",
				folderOpenIcon, false, a.chooseAnotherFolder)
			iconTextButton("Not now", "Leave the folder alone and stay on the picker",
				closeIcon, false, a.dismissInitOffer)
		})
	})
}

// appView is the workspace chrome once a repository is open: a compact
// header, the section sidebar beside the active section, and a status bar,
// each an island floating on the window's backdrop with the rest of the panes.
func (a *app) appView(overlayTopInset s.Attr) {
	root := ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill), s.Grow(1),
		themed(func(t *ui.Theme) s.Attr { return s.Background(islandBackdrop(t)) }))
	a.observeClicks(root).Children(func() {
		// A page covered by a full-window view takes no keys.
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Padding(islandGap/2)).
			Hidden(liveBool(func() bool { return a.diffFullscreen && !a.diffZen || a.branchFullscreen })).
			Children(func() {
				a.headerView()
				a.mainArea()
				a.statusBar()
			})
	})
	a.fileHistoryDrawer(overlayTopInset)
}

// mainArea docks the terminal on any workspace edge. Maximizing temporarily
// gives it the whole content area without changing the size restored later.
func (a *app) mainArea() {
	ui.Column().Style(s.Grow(1), s.Width(s.Fill), s.MinHeight(0)).Children(func() {
		ui.DynamicOn(func() string {
			trackUI()
			switch {
			// The Terminal page shows the same shells, and a shell has one view.
			case !a.term.panelOpen || a.terminalPageShown():
				return ""
			case a.term.panelMaximized:
				return "max"
			}
			return a.terminalDock()
		}, func(dock string) {
			switch dock {
			case "":
				a.workspaceView()
			case "max":
				a.terminalPaneView()
			default:
				a.dockedTerminal(dock)
			}
		})
	})
}

// dockedTerminal splits the workspace and the terminal. The split holds the
// size of its first pane; the settings hold the terminal's.
func (a *app) dockedTerminal(dock string) {
	// Mount the real split at its final size, including while a shell starts,
	// so the workspace doesn't reflow through an empty intermediate dock.
	terminalFirst := dock == terminalDockTop || dock == terminalDockLeft
	other := func(v float32) float32 {
		if terminalFirst {
			return v
		}
		return 100 - v
	}
	first, second := a.workspaceView, a.terminalPaneView
	if terminalFirst {
		first, second = second, first
	}
	a.term.shown = other(a.term.percent)
	ui.Watch(func() float32 { trackUI(); return a.term.percent }, func(v, _ float32) { a.term.shown = other(v) })
	ui.Watch(func() float32 { trackUI(); return a.term.shown }, func(v, _ float32) { a.term.percent = other(v) })
	if dock == terminalDockLeft || dock == terminalDockRight {
		paneSplitPercent(&a.term.shown, first, second)
	} else {
		paneSplitVerticalPercent(&a.term.shown, first, second)
	}
}

// workspaceView is the section sidebar beside the active section, its width
// set by the divider between them.
func (a *app) workspaceView() {
	content := func() {
		ui.Column().Style(s.Grow(1), s.Height(s.Fill), s.MinWidth(0)).Children(a.contentView)
	}
	ui.DynamicOn(func() bool { trackUI(); return a.editorOnlyWorkspace() }, func(editorOnly bool) {
		// A plain folder has one section, so a sidebar listing it only costs
		// width. It appears as soon as the folder becomes a repository.
		if editorOnly {
			content()
			return
		}
		collapsiblePaneSplitSidebar(&a.navPaneWidth, &a.navPaneCollapsed,
			"Expand workspace sidebar", a.navView, content)
	})
}

func (a *app) headerView() {
	a.headerViewWithID("toolbar")
}

// headerViewWithID gives the full-window diff its own repository toolbar.
// Its distinct keyboard-pane id keeps focus inside the fullscreen view while
// leaving Fetch, Pull, Push and the other repository actions available.
func (a *app) headerViewWithID(keyboardID string) {
	// A service callback is safe to keep for this window's lifetime. This one
	// deliberately targets the user's desktop, never a remote SSH browser.
	if a.openExternalURL == nil {
		a.openExternalURL = currentServices().OpenURL
	}
	header := islandCard(ui.Row().Style(s.Align(s.Center), s.Gap(10), s.Padding(6, 14))).Focusable()
	a.keyboardPane(keyboardID, header).Label(tr("Repository header"))
	header.Children(func() {
		if keyboardID == "fullscreen-toolbar" {
			// The full-window diff offers the way back where the eye starts.
			iconButton("Restore diff view", "Restore diff view", chevronLeftIcon, nil, a.closeDiffFullscreen)
		}
		a.headerSummary()
		ui.Row().Style(s.Grow(1), s.Justify(s.End), s.Align(s.Center), s.Gap(6)).Children(a.headerButtons)
	})
}

// headerCheckout is what the header says about the checkout.
type headerCheckout struct {
	root, owner, branch, branchTooltip, operation, ahead, behind string
	warning                                                      string
	editorOnly, linked, jj, jjGit                                bool
	changes                                                      int
}

func (a *app) headerCheckout() (headerCheckout, repository.Branch) {
	h := headerCheckout{root: a.snapshot.Root, editorOnly: a.editorOnlyWorkspace()}
	var head repository.Branch
	if h.editorOnly {
		return h, head
	}
	h.linked = a.openedLinkedWorktree()
	h.jj = a.jjMode()
	if session, ok := a.session.(interface{ JJColocatedGit() bool }); ok {
		h.jjGit = session.JJColocatedGit()
	}
	if !a.canMutateGitWorkspace() {
		h.warning = strings.Join(a.snapshot.Warnings, "\n")
	}
	if h.linked {
		h.owner = a.openedMainWorktreePath()
	}
	h.branch = a.snapshot.Branch
	// Git calls a detached HEAD "(no branch)". Name the checkout's actual
	// kind instead, and keep its commit visible rather than losing detachment.
	if a.snapshot.Head != "" && (h.branch == "" || h.branch == "(no branch)") {
		shortHead := a.snapshot.Head
		if len(shortHead) > 7 {
			shortHead = shortHead[:7]
		}
		h.branch = trf("detached %s", shortHead)
		h.branchTooltip = trf("detached %s", a.snapshot.Head)
		if h.linked {
			h.branch = tr("Worktree") + " · " + h.branch
		}
	} else if h.branch == "" && h.linked {
		h.branch = tr("Worktree")
	}
	h.changes = a.snapshot.ChangeCount()
	h.operation = a.snapshot.Operation
	headBranches := a.snapshot.Branches
	if a.snapshot.HeadBranch != nil {
		// The core snapshot is read with every refresh and knows the current
		// branch's counts long before (and no staler than) the branch list.
		headBranches = []repository.Branch{*a.snapshot.HeadBranch}
	}
	for _, b := range headBranches {
		if !b.Head {
			continue
		}
		ahead, behind, known := aheadBehind(b)
		if !known {
			continue
		}
		head = b
		if n, show := count(ahead); show {
			h.ahead = n
		}
		if n, show := count(behind); show {
			h.behind = n
		}
	}
	return h, head
}

func (a *app) headerSummary() {
	ui.Row().Style(s.Align(s.Center), s.Gap(10), s.MinWidth(0)).Children(func() {
		ui.DynamicOn(func() headerCheckout {
			trackUI()
			h, _ := a.headerCheckout()
			return h
		}, func(h headerCheckout) {
			base := filepath.Base(h.root)
			if base == "." || base == string(filepath.Separator) || base == "" {
				base = h.root
			}
			ui.Text(base).Style(s.FontSize(16), s.FontWeight(s.Bold)).Tooltip(h.root)
			if h.editorOnly {
				return
			}
			if h.linked {
				ui.Badge(tr("Linked worktree")).Tooltip(h.root)
				if h.owner != "" {
					owner := tr("Main worktree") + " · " + repoName(h.owner)
					badge := ui.Badge(owner).Style(s.SingleLine(true), s.MaxWidth(240), s.MinWidth(0)).
						Label(tr("Main worktree") + ": " + h.owner)
					richTooltip(badge, richTip{Title: owner, Mono: []string{h.owner}, Font: a.settings.BufferFont})
				}
			}
			if h.jj {
				badge := repoModeButton(tr("Jujutsu-repo"), s.Palette.Accent,
					tr("jj reads this repository. Git actions that change history or the working copy are turned off."))
				badge.PopoverMenuButton(a.jjRepositoryMenu)
			}
			if h.jjGit {
				badge := repoModeButton(tr("Git-repo"), s.Palette.Text,
					tr("Git reads this repository; jj is set up in it too."))
				badge.PopoverMenuButton(func(m *ui.Menu) {
					item := m.Item(tr("Open with jj")).Disabled(a.actionBusy || a.snapshot.Operation != "").
						OnClick(handler(func() { a.openRepositoryWith(false) }))
					if a.snapshot.Operation != "" {
						item.Tooltip(tr("Finish or abort the operation in progress first."))
					}
				})
			}
			ui.Text(tr("●")).Style(s.TextColor(s.Palette.Success))
			ui.Text(h.branch).Style(s.FontWeight(s.Bold)).Tooltip(h.branchTooltip)
			if h.warning != "" {
				ui.Badge(tr("jj warning")).Style(s.TextColor(s.Palette.Warning)).Tooltip(h.warning)
			} else if h.changes == 0 {
				ui.Badge(tr("Clean"))
			} else {
				ui.Badge(trf("%d changed", h.changes))
			}
			if h.operation != "" {
				ui.Badge(strings.ToUpper(h.operation))
			}
			_, head := a.headerCheckout()
			size := ui.Untrack(func() float32 { return ui.Current().Theme().FontSize }) - 1
			if h.ahead != "" {
				aheadCountView(h.ahead, head, s.TextColor(s.Palette.Success), size)
			}
			if h.behind != "" {
				behindCountView(h.behind, head, s.TextColor(s.Palette.Warning), size)
			}
		})
	})
}

// headerButtons are the toolbar's actions. The command palette leads, then the
// repository, workspace and application actions, each non-empty group divided
// from the one before it.
func (a *app) headerButtons() {
	editorOnly := func() bool { return a.editorOnlyWorkspace() }
	action := func(id string) func() bool {
		return func() bool { return !editorOnly() && a.headerActionVisible(id) }
	}
	// A plain folder leads with the one-click way to turn Git on.
	gitInit := func() bool { return editorOnly() && !a.location.IsRemote() }
	palette := func() bool { return a.showCommandPalette != nil && a.headerActionVisible("palette") }
	editorVisible := func() bool {
		return a.headerActionVisible("editor") && a.snapshot.Root != "" &&
			(!a.location.IsRemote() || effectiveEditorCommand(a.settings.EditorCommand) == builtInEditorCommand)
	}
	theme := func() bool { return a.headerActionVisible("theme") }
	settings := func() bool { return a.headerActionVisible("settings") }
	groups := []func() bool{
		gitInit,
		palette,
		func() bool { return !editorOnly() && a.anyHeaderActionVisible("fetch", "pull", "push") },
		func() bool { return action("refresh")() || editorVisible() },
		func() bool { return a.anyHeaderActionVisible("theme", "settings") },
	}
	group := func(i int, buttons func()) {
		ui.Show(liveBool(func() bool {
			return groups[i]() && slices.ContainsFunc(groups[:i], func(g func() bool) bool { return g() })
		}),
			toolbarSeparator)
		buttons()
	}
	shown := func(when func() bool, button func()) { ui.Show(liveBool(when), button) }
	noRemote := func() bool { return a.actionBusy || len(a.snapshot.Remotes) == 0 }
	remoteButton := func(id, label, tip string, icon *ui.SVG, run func()) {
		shown(action(id), func() {
			iconButton(label, tip, icon, noRemote, run).
				Tooltip(live(func() string { return noRemoteTip(a, tr(tip)) }))
		})
	}
	group(0, func() {
		shown(gitInit, func() {
			iconButton("Initialize Git", "Not a Git repository yet. Click to initialize Git here and unlock the Git features.",
				gitInitIcon, nil, a.confirmInitGit)
		})
	})
	group(1, func() {
		shown(palette, func() {
			iconButton("Command Palette", "Search commands ("+cmdShortcutChord()+"+Shift+P)", searchIcon, nil, a.showCommandPalette)
		})
	})
	group(2, func() {
		shown(a.canFetchAndTag, func() { remoteButton("fetch", "Fetch", "Fetch from the remotes", fetchIcon, a.beginFetch) })
		shown(a.canSyncCurrentBranch, func() {
			remoteButton("pull", "Pull", "Pull from the upstream branch", pullIcon, a.confirmPull)
			a.pushButton(action("push"))
		})
	})
	group(3, func() {
		shown(action("refresh"), func() {
			iconButton("Refresh", "Refresh (F5)", refreshIcon, func() bool { return a.actionBusy }, a.beginRefresh)
		})
		shown(editorVisible, a.editorButton)
	})
	group(4, func() {
		shown(theme, a.themeButton)
		shown(settings, func() { iconButton("Settings", "Settings (Ctrl+,)", settingsIcon, nil, a.openSettings) })
	})
}

// pushButton is the header's Push. Unlike Fetch and Pull it stays usable in a
// repository with no remote yet, where pressing it asks for one.
func (a *app) pushButton(shown func() bool) {
	ui.Show(liveBool(shown), func() {
		disabled := func() bool { return a.actionBusy || len(a.snapshot.Remotes) == 0 && !a.pushNeedsRemote() }
		iconButton("Push", "Push to the remote", pushIcon, disabled, a.confirmPush).
			Tooltip(live(func() string {
				if a.pushNeedsRemote() {
					return tr("Add a remote to push this repository and share it.")
				}
				return noRemoteTip(a, tr("Push to the remote"))
			}))
	})
}

// editorOnlyWorkspace identifies a plain local folder. It deliberately does
// not alter the saved Git section visibility or order preferences.
func (a *app) editorOnlyWorkspace() bool {
	return a.state == stateReady && a.session == nil
}

// sectionVisible reports whether the sidebar shows a section. A stored id
// that names no section is ignored; normalizeVisibleSections keeps at least
// one, so the workspace never wakes up without a pane.
func (a *app) sectionVisible(section int) bool {
	if section < 0 || section >= len(workspaceSectionIDs) {
		return false
	}
	if a.editorOnlyWorkspace() {
		return section == sectionCode
	}
	if section == sectionHistory && a.overviewCommitTarget.Hash != "" {
		return true
	}
	if a.jjMode() && jjUnsupportedSection(section) {
		return false
	}
	return slices.Contains(a.settings.VisibleSections, workspaceSectionIDs[section])
}

// jjUnsupportedSection names the pages that manage Git state jj has no
// counterpart for, and Pull Request, which jj repositories do not offer.
func jjUnsupportedSection(section int) bool {
	return section == sectionStash || section == sectionWorktrees || section == sectionSubmodules ||
		section == sectionPullRequests || section == sectionActions || section == sectionReleases
}

// sectionLabel is the untranslated sidebar name of a page. A jj repository
// has bookmarks and an operation log where Git has branches and a reflog.
func (a *app) sectionLabel(section int) string {
	if a.jjMode() {
		switch section {
		case sectionBranches:
			return "Bookmarks"
		case sectionReflog:
			return "Operation log"
		}
	}
	return workspaceSections[section]
}

// orderedSections lists every page in the user's chosen order.
func (a *app) orderedSections() []int {
	sections := make([]int, 0, len(workspaceSectionIDs))
	for _, id := range normalizeSectionOrder(a.settings.SectionOrder) {
		sections = append(sections, slices.Index(workspaceSectionIDs, id))
	}
	return sections
}

// visibleSections lists the sections the sidebar shows, in the user's order.
func (a *app) visibleSections() []int {
	sections := make([]int, 0, len(workspaceSectionIDs))
	for _, section := range a.orderedSections() {
		if a.sectionVisible(section) {
			sections = append(sections, section)
		}
	}
	return sections
}

// moveWorkspaceSection moves a page to the target's position. Visibility is
// independent, so disabled pages can be arranged before they are enabled.
func (a *app) moveWorkspaceSection(source, target string) bool {
	order := normalizeSectionOrder(a.settings.SectionOrder)
	from, to := slices.Index(order, source), slices.Index(order, target)
	if from < 0 || to < 0 || from == to {
		return false
	}
	order = slices.Delete(order, from, from+1)
	order = slices.Insert(order, to, source)
	a.settings.SectionOrder = order
	a.syncNavSelection()
	return true
}

// navRow maps a sidebar row to the section it shows. The row is out of range
// while a settings change has just removed it.
func (a *app) navRow(row int) (int, bool) {
	visible := a.visibleSections()
	if row < 0 || row >= len(visible) {
		return 0, false
	}
	return visible[row], true
}

// syncNavSelection points the sidebar list at the row of the active section,
// so a change to the visible sections does not leave it on another one.
func (a *app) syncNavSelection() {
	for row, section := range a.visibleSections() {
		if section == a.workspaceTab {
			a.navSelected = row
			return
		}
	}
	a.navSelected = 0
}

// setSectionVisible hides or shows a sidebar section. The last visible one
// cannot be hidden, so the workspace always has a pane to show.
func (a *app) setSectionVisible(section int, visible bool) {
	if section < 0 || section >= len(workspaceSectionIDs) {
		return
	}
	id := workspaceSectionIDs[section]
	shown := slices.DeleteFunc(slices.Clone(a.settings.VisibleSections),
		func(shown string) bool { return shown == id })
	if visible {
		shown = append(shown, id)
	} else if len(a.visibleSections()) <= 1 {
		return
	}
	a.settings.VisibleSections = normalizeVisibleSections(shown)
	a.ensureVisibleSection()
}

// ensureVisibleSection switches away from a section the settings hide, as
// when a stored file or a reset takes the active one out of the sidebar.
func (a *app) ensureVisibleSection() {
	if a.sectionVisible(a.workspaceTab) {
		a.syncNavSelection()
		return
	}
	if visible := a.visibleSections(); len(visible) > 0 {
		a.setWorkspaceTab(visible[0])
	}
}

// navView is the section sidebar: a keyboard-navigable list that switches the
// workspace pane.
func (a *app) navView() {
	a.syncNavSelection()
	a.navList.Chosen = func(row int) {
		if section, ok := a.navRow(row); ok {
			a.setWorkspaceTab(section)
		}
	}
	islandCard(ui.Column().Style(s.Grow(1), s.Height(s.Fill), s.Gap(2), s.Padding(10, 6))).Children(func() {
		ui.Row().Style(s.Align(s.Center), s.Padding(2, 8)).Children(func() {
			ui.Text(tr("Workspace")).Style(s.TextColor(s.Palette.TextMuted), s.Grow(1))
			paneCollapseButton(&a.navPaneCollapsed, "Collapse workspace sidebar")
		})
		a.keyboardList(&a.navList, a.visibleSections, func(section int) int { return section },
			func(section int, row ui.ListRow) {
				// Double-clicking a section's row refreshes its data. The
				// handler goes on the row itself, before the list's own one:
				// a pointer handler on a child would take the click from the
				// list, and single clicks would no longer choose the section.
				switch section {
				case sectionActions:
					row.Element().OnPointer(safeEvent(onDoubleClick(a.refreshGitHubActions)))
				case sectionReleases:
					row.Element().OnPointer(safeEvent(onDoubleClick(a.refreshGitHubReleases)))
				}
				ui.Row().Style(s.Gap(8), s.Padding(7, 10), s.Align(s.Center)).Children(func() {
					ui.Icon(sectionIcons[section]).Style(s.FontSize(14), s.Dynamic(func() s.Attr {
						if row.Selected() {
							return s.TextColor(s.Palette.AccentText)
						}
						return s.TextColor(s.Palette.TextMuted)
					}))
					ui.Text(live(func() string { return tr(a.sectionLabel(section)) })).Style(s.Grow(1), s.SingleLine(true))
					ui.Show(liveBool(func() bool { return a.sectionCountShown(section) && a.sectionCount(section) > 0 }), func() {
						ui.Badge(live(func() string { return strconv.Itoa(a.sectionCount(section)) }))
					})
				})
			}).Style(s.Grow(1), s.MinHeight(0))
	})
}

// setWorkspaceTab switches the active section, closes the commit form, and
// loads on-demand details the new section shows. History and Graph read the
// chosen commit's details as the pane draws, so they need nothing here.
func (a *app) setWorkspaceTab(tab int) {
	if tab < 0 || tab >= len(workspaceSectionIDs) || !a.sectionVisible(tab) {
		return
	}
	previous := a.workspaceTab
	if tab != previous && (previous == sectionWorktrees || previous == sectionAgents) {
		a.clearWorktreeStatuses()
	}
	// History may show a filtered list while the Graph shows every commit,
	// so the same index names different commits in the two sections. Carry
	// the chosen commit across by hash rather than by position.
	selectedHash := commitHashAt(a.visibleCommits(), a.selectedCommit)
	a.workspaceTab = tab
	if tab == sectionHistory {
		a.revealHistoryDayForHash(selectedHash)
	}
	if tab != previous && isCommitSection(previous) {
		a.leaveCommitList(previous, tab)
	}
	if tab == sectionGraph {
		a.readHistoryTopologically()
	}
	if tab == sectionAgents && a.agents.loadedRepo != a.agentRepositoryID() && !a.agents.loading {
		a.refreshAgentTasks()
	}
	if tab == sectionOverview && previous != sectionOverview {
		a.prepareCockpit()
	}
	if tab == sectionPullRequests && !a.changeRequests.loaded && !a.changeRequests.loading {
		a.showChangeRequests()
	}
	if tab == sectionActions && !a.actions.loaded && !a.actions.loading {
		a.loadGitHubActions(false)
	}
	if tab == sectionReleases && !a.releases.loaded && !a.releases.loading {
		a.loadGitHubReleases(false)
	}
	if tab == sectionTerminal && previous != sectionTerminal && a.terminalPageShown() {
		a.ensureTerminalSession()
	}
	a.syncNavSelection()
	a.showCommitForm = false
	a.showCommitPattern = false
	if isCommitSection(tab) {
		commits := a.visibleCommits()
		// The first page can finish loading while another section is open.
		// Select its first commit if there is no valid choice to carry over.
		if isCommitSection(previous) || a.selectedCommit < 0 || a.selectedCommit >= len(commits) {
			a.commitList.Choose(selectedCommitIndex(commits, selectedHash))
		}
	}
}

// isCommitSection reports whether a workspace section lists commits.
func isCommitSection(tab int) bool {
	return tab == sectionHistory || tab == sectionGraph
}

// countableSections are the sidebar tabs that have a count to show.
var countableSections = []int{sectionChanges, sectionBranches, sectionStash, sectionTags,
	sectionWorktrees, sectionAgents, sectionSubmodules}

// Only Changes shows its count unless the user asks for more.
var defaultCountSections = []string{workspaceSectionIDs[sectionChanges]}

// normalizeCountSections keeps the known countable ids once each. Only nil
// falls back to the default: an empty list is the choice to show no counts.
func normalizeCountSections(chosen []string) []string {
	if chosen == nil {
		return slices.Clone(defaultCountSections)
	}
	normalized := []string{}
	for _, section := range countableSections {
		if id := workspaceSectionIDs[section]; slices.Contains(chosen, id) {
			normalized = append(normalized, id)
		}
	}
	return normalized
}

func (a *app) sectionCountShown(section int) bool {
	return slices.Contains(a.settings.CountSections, workspaceSectionIDs[section])
}

func (a *app) setSectionCountShown(section int, shown bool) {
	id := workspaceSectionIDs[section]
	chosen := slices.DeleteFunc(append([]string{}, a.settings.CountSections...),
		func(other string) bool { return other == id })
	if shown {
		chosen = append(chosen, id)
	}
	a.settings.CountSections = normalizeCountSections(chosen)
}

// sectionCount is the badge a sidebar section shows, 0 for none. History and
// Pull Request keep their counts on their list headers, where filters and paging give
// the number its proper context.
func (a *app) sectionCount(section int) int {
	switch section {
	case sectionChanges:
		return len(a.snapshot.Files)
	case sectionBranches:
		return len(a.snapshot.Branches)
	case sectionStash:
		return len(a.snapshot.Stashes)
	case sectionTags:
		return len(a.snapshot.Tags)
	case sectionWorktrees:
		return len(a.snapshot.Worktrees)
	case sectionAgents:
		count := 0
		for _, task := range a.agents.tasks {
			if agentTaskActive(task) {
				count++
			}
		}
		return count
	case sectionSubmodules:
		return len(a.snapshot.Submodules)
	}
	return 0
}

func (a *app) contentView() {
	type content struct {
		section int
		bisect  bool
	}
	ui.DynamicOn(func() content {
		trackUI()
		return content{a.workspaceTab, a.snapshot.Bisect != nil && a.snapshot.Bisect.Active}
	}, func(key content) {
		if !key.bisect {
			a.workspaceContentView(key.section)
			return
		}
		ui.Column().Style(s.Grow(1), s.MinHeight(0), s.Gap(10)).Children(func() {
			a.bisectBanner()
			a.workspaceContentView(key.section)
		})
	})
}

// workspaceContentView makes the page of a section. It is made anew each time
// the section is opened; what must last is kept in the app.
func (a *app) workspaceContentView(section int) {
	switch section {
	case sectionChanges:
		a.collapsibleContentPaneSplit(&a.filePaneWidth, &a.filePaneCollapsed,
			"Expand file list", a.filesView, a.fileDetailsView)
	case sectionHistory:
		a.historyView()
	case sectionGraph:
		a.graphView()
	case sectionBranches:
		a.branchesView()
	case sectionStash:
		a.stashView()
	case sectionTags:
		a.tagsView()
	case sectionWorktrees:
		a.worktreesView()
	case sectionAgents:
		a.agentsView()
	case sectionSubmodules:
		a.submodulesView()
	case sectionReflog:
		a.reflogView()
	case sectionCode:
		a.codeView()
	case sectionCompare:
		a.comparePage()
	case sectionOverview:
		a.cockpitView()
	case sectionPullRequests:
		a.changeRequestsView()
	case sectionTerminal:
		a.terminalPageView()
	case sectionActions:
		a.actionsView()
	case sectionReleases:
		a.releasesView()
	}
}

// pathCopiedFor is how long the status bar shows "Copied" in place of the
// repository path after a double click copies it.
const pathCopiedFor = 500 * time.Millisecond

// fullPathLevels is the deepest path the status bar writes out in full.
const fullPathLevels = 5

// shortPath is path as it is up to fullPathLevels folders deep, and the last two
// folders of a deeper one, with "..." for the rest.
func shortPath(path string) string {
	separator := "/"
	if !strings.Contains(path, "/") && strings.Contains(path, `\`) {
		separator = `\`
	}
	parts := strings.FieldsFunc(path, func(r rune) bool { return r == '/' || r == '\\' })
	if len(parts) <= fullPathLevels {
		return path
	}
	return "..." + separator + strings.Join(parts[len(parts)-2:], separator)
}

// repositoryPathView shows the open repository's folder at the bar's left, as
// a badge, shortened by shortPath when it is deep, with the whole path in a tooltip. A
// click copies it and puts "Copied" in its place for half a second.
func (a *app) repositoryPathView() {
	window := ui.Current()
	copied := func() bool { return !a.pathCopiedAt.IsZero() }
	copyPath := handler(func() {
		window.WriteClipboard(a.snapshot.Root)
		at := window.Now()
		a.pathCopiedAt = at
		window.After(pathCopiedFor, safeEvent0(func() {
			if a.pathCopiedAt == at {
				a.pathCopiedAt = time.Time{}
				redraw()
			}
		}))
	})
	ui.Show(liveBool(func() bool { return a.snapshot.Root != "" }), func() {
		// The badge is built anew when the path stops or starts being shortened.
		deep := func() bool { return shortPath(a.snapshot.Root) != a.snapshot.Root }
		ui.DynamicOn(live(deep), func(shortened bool) { a.repositoryPathBadge(shortened, copied, copyPath) })
	})
}

// repositoryPathBadge is the badge itself. Only a shortened path has a tooltip:
// one shown in full would only be said twice.
func (a *app) repositoryPathBadge(shortened bool, copied func() bool, copyPath func()) {
	button := navButtonBase().Style(s.Align(s.Center), s.Gap(6), s.MinWidth(0), s.Padding(2, 9), s.Radius(999),
		s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Hover(s.Background(s.Palette.SurfaceHover))).
		Label(tr("Copy repository path")).OnClick(safeEvent0(copyPath))
	if shortened {
		// Only the path: with no title, the icon gives the tip its colour alone.
		richTooltipFunc(button, tr("Repo path"), func() richTip {
			return richTip{Icon: folderIcon, Mono: []string{a.snapshot.Root}, Borderless: true}
		})
	}
	button.Children(func() {
		ui.Icon(folderIcon).Style(s.FontSize(12), s.NoShrink(true), s.TextColor(s.Palette.Accent))
		ui.Text(live(func() string {
			if copied() {
				return tr("Copied")
			}
			return shortPath(a.snapshot.Root)
		})).Style(s.TextColor(s.Palette.TextMuted), s.SingleLine(true), s.MinWidth(0), s.Shrink(1), s.MaxWidth(520))
		ui.Icon(copyIcon).Style(s.FontSize(11), s.NoShrink(true), s.TextColor(s.Palette.TextMuted))
	})
}

func (a *app) statusBar() {
	bar := islandCard(ui.Row().Style(s.Align(s.Center), s.Gap(8), s.Padding(4, 12))).PopoverMenu(a.statusBarMenu)
	radius := themed(func(t *ui.Theme) s.Attr { return s.Radius(t.Radius) })
	bar.Children(func() {
		a.repositoryPathView()
		// The error has only the room the path and the buttons leave, so a
		// long one is cut short instead of pushing the buttons off the window.
		ui.Row().Style(s.Grow(1), s.Basis(0), s.MinWidth(0), s.Align(s.Center)).Children(func() {
			ui.DynamicOn(func() string { trackUI(); return a.actionError }, func(message string) {
				if message == "" {
					return
				}
				// The error is one line here, whatever Git printed: a long message
				// left the bar to wrap, and its height pushed the workspace off the
				// top of the window. The whole message is in the command log, which
				// the button beside it opens.
				line := statusErrorLine(message)
				button := navButtonBase().Style(s.Padding(1, 3), s.MinWidth(0), s.Shrink(1), radius, s.Hover(s.Background(s.Palette.Danger.Alpha(0.08)))).
					Label(tr("Command log") + ": " + line).
					OnClick(handler(func() { a.openFailedCommand(a.actionFailure) }))
				richTooltip(button, richTip{Title: tr("Command log"), Body: shorten(message, 400)})
				button.Children(func() {
					ui.Text(line).Style(s.TextColor(s.Palette.Danger), s.SingleLine(true), s.MinWidth(0), s.Shrink(1), s.MaxWidth(520))
				})
			})
		})
		buttons := ui.Row().Style(s.NoShrink(true), s.Justify(s.End), s.Align(s.Center), s.Gap(8)).Focusable()
		a.keyboardPane("status", buttons).Children(func() {
			shown := func(when func() bool, button func()) { ui.Show(liveBool(when), button) }
			action := func(id string) func() bool {
				return func() bool { return a.statusActionVisible(id) }
			}
			repositoryAction := func(id string) func() bool {
				return func() bool { return !a.editorOnlyWorkspace() && a.statusActionVisible(id) }
			}
			a.resourceUsageView()
			// One for the window, as in VS Code, and not one a column: it tells
			// of the file the focused column shows.
			shown(func() bool { return a.workspaceTab == sectionCode && a.activeCodeDocument() != nil }, a.codeLanguageServersButton)
			shown(a.codeLanguageModeShown, a.codeLanguageModeButton)
			shown(a.working, func() {
				// The island's ordinary text is muted by design. Ongoing work
				// must not disappear into it: use a quiet but clearly tinted
				// patch for both the shape and the high-contrast text/spinner.
				badge := ui.Row().Style(s.Align(s.Center), s.Gap(6), s.Padding(2, 6), radius,
					s.Background(s.Palette.Warning.Alpha(0.14))).Children(func() {
					ui.Spinner().Style(s.TextColor(s.Palette.Warning)).Label(tr("Working"))
					ui.Text(tr("Working…")).Style(s.FontWeight(s.Bold), s.TextColor(s.Palette.Warning))
				})
				// What is running is read only as the tip shows: the command
				// log is copied for it.
				richTooltipFunc(badge, tr("Working in the background"), a.workingTip)
			})
			// What is used while working comes first; setting up and help after.
			shown(action("terminal"), a.terminalButton)
			shown(repositoryAction("activity"), func() {
				iconButton("Activity & recovery", "Review repository operations and safely restore supported actions",
					historyIcon, nil, a.openActivityRecovery)
			})
			shown(repositoryAction("pull-requests"), a.hostingSettingsButton)
			shown(action("keyboard-shortcuts"), func() {
				iconButton("Keyboard shortcuts", "Keyboard shortcuts (F1)", keyboardIcon, nil, a.openKeybindings)
			})
			shown(action("docs"), func() {
				iconButton("Documentation", "Documentation: features and how to use them", compassIcon, nil, a.openDocs)
			})
			shown(repositoryAction("command-log"), func() {
				button := navButtonBase().Style(s.Align(s.Center), s.Gap(5), s.Padding(2, 7), radius,
					s.Hover(s.Background(s.Palette.SurfaceHover))).
					Label(tr("Command log")).Tooltip(tr("Every Git command and its output (Ctrl+L)")).
					OnClick(handler(a.openCommandLog))
				button.Children(func() {
					ui.Icon(logIcon).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
					ui.Text(tr("Command log")).Style(themed(func(t *ui.Theme) s.Attr { return s.FontSize(t.FontSize - 1) }))
				})
			})
		})
	})
}

// statusErrorLine picks the one line an action's error shows in the status
// bar: Git's own fatal or error line when it has one, else the first line
// that says anything. The whole message waits in the command log.
func statusErrorLine(text string) string {
	first := ""
	for _, line := range strings.Split(text, "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		if first == "" {
			first = line
		}
		lower := strings.ToLower(line)
		if strings.HasPrefix(lower, "fatal:") || strings.HasPrefix(lower, "error:") {
			return shorten(line, 140)
		}
	}
	return shorten(first, 140)
}

// recentRenameModal names a recent repository's card, or its tab.
func (a *app) recentRenameModal() {
	closeModal := func() {
		a.showRenameRecent = false
		a.renameRecentFromTab = false
		a.renameRecentPath = ""
		a.renameRecentName = ""
	}
	modalOverlay(func() bool { return a.showRenameRecent }, func() {
		titleKey := "Rename repository"
		subtitleKey := "Give this card a name of its own."
		fieldKey := "Card name"
		noteKey := "This name is only the card's label; the folder and the repository are not renamed."
		if a.renameRecentFromTab {
			titleKey = "Rename tab"
			subtitleKey = "Give this tab a name of its own."
			fieldKey = "Tab name"
			noteKey = "This name labels the repository in its tab and in the recent list; the folder is not renamed."
		}
		small := themed(func(t *ui.Theme) s.Attr { return s.FontSize(t.FontSize - 1) })
		muted := s.TextColor(s.Palette.TextMuted)
		back := modalBackdrop()
		modalEnter(back)
		a.registerTerminalModalShortcuts(back)
		back.OverlayShortcut(0, ui.KeyEscape, handler(closeModal))
		back.Children(func() {
			panel := ui.Column().Role(ui.RoleDialog).Label(tr(titleKey))
			panel.Style(s.Width(500), s.MaxWidth(s.Percent(92)), s.Padding(22), s.Gap(16),
				s.Background(s.Palette.Background), s.BorderWidth(1), s.BorderColor(s.Palette.Border),
				themed(func(t *ui.Theme) s.Attr { return s.Radius(t.Radius + 4) }))
			panel.OnPressOutside(handler(closeModal))
			panel.Children(func() {
				ui.Row().Style(s.Align(s.Center), s.Gap(10)).Children(func() {
					ui.Box().Style(s.Width(34), s.Height(34), s.Radius(9), s.Align(s.Center), s.Justify(s.Center),
						s.Background(s.Palette.Accent.Alpha(0.14))).Children(func() {
						ui.Icon(editIcon).Style(s.FontSize(18), s.TextColor(s.Palette.Accent))
					})
					ui.Column().Style(s.Gap(2), s.Grow(1)).Children(func() {
						ui.Text(tr(titleKey)).Style(s.FontSize(17), s.FontWeight(s.Bold))
						ui.Text(tr(subtitleKey)).Style(muted, small)
					})
					iconButton("Close rename form", "Escape", closeIcon, nil, closeModal)
				})
				ui.Column().Style(s.Gap(4)).Children(func() {
					ui.Text(tr(fieldKey)).Style(muted, small)
					input := ui.TextInput(bind(&a.renameRecentName))
					input.Placeholder(repoName(a.renameRecentPath))
					input.OnSubmit(handler(a.beginRenameRecent))
					recordedField(input.Label(tr(fieldKey))).AutoFocus()
				})
				ui.Text(tr(noteKey)).Style(muted, small)
				ui.Row().Style(s.Align(s.Center), s.Gap(12)).Children(func() {
					ui.Text(trf("Up to %d characters. Leave it empty to show the folder name again.", recentNameLimit)).
						Style(muted, small, s.Grow(1))
					dialogSecondaryButton(tr("Cancel")).OnClick(handler(closeModal))
					navPrimaryButton(tr("Save name")).OnClick(handler(a.beginRenameRecent))
				})
			})
		})
	})
}

// noRemoteTip explains a disabled Pull or Push: with no remote there is
// nothing to pull from or push to.
func noRemoteTip(a *app, tip string) string {
	if len(a.snapshot.Remotes) == 0 {
		return tr("This repository has no remote yet. Add one in Remotes first.")
	}
	return tip
}

// jjMode reports whether jj reads the open repository.
func (a *app) jjMode() bool {
	session, ok := a.session.(interface{ JJ() bool })
	return ok && session.JJ()
}

// repoModeButton is the header's badge of the tool that reads a repository. It
// opens a menu, so it is drawn as a button: filled, with a caret, and darker
// under the pointer.
func repoModeButton(label string, color s.Color, tooltip string) ui.Element {
	button := ui.ButtonBase().Label(label).Tooltip(tooltip).Style(s.NoShrink(true), s.Align(s.Center), s.Gap(6),
		s.Padding(3, 10, 3, 14), s.Radius(999), s.BorderWidth(1), s.BorderColor(color.Alpha(0.5)),
		s.Background(color.Alpha(0.12)), s.Hover(s.Background(color.Alpha(0.4)), s.BorderColor(color)))
	button.Children(func() {
		ui.Text(label).Style(smallText(1), s.FontWeight(s.Bold), s.TextColor(color), s.SingleLine(true))
		ui.Icon(chevronDownIcon).Style(s.FontSize(12), s.TextColor(color))
	})
	return button
}
