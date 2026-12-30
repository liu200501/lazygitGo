package app

import "github.com/FleetingEcho/lazygitGo/internal/repository"

// recentCommandSpecs are commands for features that began as buttons and
// menus on a page: the palette reaches them from anywhere, and a command that
// has no page to act on says why it is unavailable.
func recentCommandSpecs() []commandSpec {
	repo := func(need func(*app) string) func(commandContext) commandState {
		return func(ctx commandContext) commandState {
			state := repositoryState(ctx)
			if state.Enabled && need != nil {
				if reason := need(ctx.App); reason != "" {
					state.Enabled, state.DisabledReason = false, reason
				}
			}
			return state
		}
	}
	window := func(need func(*app) string) func(commandContext) commandState {
		return func(ctx commandContext) commandState {
			state := appState(ctx)
			if state.Enabled && need != nil {
				if reason := need(ctx.App); reason != "" {
					state.Enabled, state.DisabledReason = false, reason
				}
			}
			return state
		}
	}
	remotes := func(a *app) string {
		if len(a.snapshot.Remotes) == 0 {
			return "This repository has no remotes"
		}
		return ""
	}
	inSection := func(section int, reason string) func(*app) string {
		return func(a *app) string {
			if a.workspaceTab != section {
				return reason
			}
			return ""
		}
	}
	shownShell := func(a *app) string {
		if active := a.activeTerminal(); !a.terminalVisible() || active == nil || active.pane == nil {
			return "Open the terminal first"
		}
		return ""
	}
	run := func(f func(*app)) func(commandContext) { return func(ctx commandContext) { f(ctx.App) } }
	return []commandSpec{
		// Application.
		{ID: "app/check-updates", Label: "Check for updates", Detail: "Look for a newer lazygitGo release",
			Keywords: []string{"update", "upgrade", "release", "version", "latest"}, Group: commandGroupApplication, Glyph: updateIcon,
			Resolve: shellState, Run: func(ctx commandContext) { ctx.Shell.checkForUpdates() }},
		{ID: "app/export-diagnostics", Label: "Export diagnostics", Detail: "Save crash logs and version details as a text file. Nothing is sent",
			Keywords: []string{"crash", "diagnostics", "log", "report", "bug", "error", "support"}, Group: commandGroupApplication, Glyph: logIcon,
			Resolve: appState, Run: run((*app).exportDiagnostics)},
		{ID: "app/report-problem", Label: "Report a problem", Detail: "Write a bug report about lazygitGo, then open it on GitHub",
			Keywords: []string{"feedback", "bug", "issue", "report", "problem", "support", "github"}, Group: commandGroupApplication, Glyph: logIcon,
			Resolve: appState, Run: run(func(a *app) { a.reportProblem("", "") })},
		{ID: "command-log/notifications", Label: "Open notification history", Detail: "Show the notifications lazygitGo has raised, in the Command Log",
			Keywords: []string{"notifications", "history", "messages", "toasts", "log"}, Group: commandGroupApplication, Glyph: logIcon,
			Resolve: appState, Run: run(func(a *app) {
				a.openCommandLog()
				a.commandLogNotifications = true
			})},
		{ID: "command-log/clear", Label: "Clear command log", Detail: "Remove every recorded command and its output",
			Keywords: []string{"clear", "empty", "command", "log", "history"}, Group: commandGroupApplication, Glyph: clearHistoryIcon,
			Resolve: appState, Run: run(func(a *app) { a.confirmClearCommandLog(len(a.commandLogVisibleEntries())) })},
		{ID: "diff/fullscreen", Label: "Open the diff full screen", Detail: "Read the shown diff over the whole window",
			Keywords: []string{"diff", "fullscreen", "full", "screen", "maximize", "read"}, Group: commandGroupApplication, Glyph: fullscreenIcon,
			Resolve: window(func(a *app) string {
				if _, ok := a.activeDiff(); !ok {
					return "Open a diff first"
				}
				return ""
			}), Run: run((*app).openDiffFullscreen)},
		{ID: "diff/zen", Label: "Open the diff in Zen mode", Detail: "Read the shown diff with nothing else on screen",
			Keywords: []string{"diff", "zen", "focus", "read", "modal"}, Group: commandGroupApplication, Glyph: zenIcon,
			Resolve: window(func(a *app) string {
				if _, ok := a.activeDiff(); !ok {
					return "Open a diff first"
				}
				return ""
			}), Run: run((*app).openDiffZen)},
		{ID: "terminal/new", Label: "New terminal", Detail: "Open another shell in the terminal panel",
			Keywords: []string{"terminal", "shell", "new", "tab", "console"}, Group: commandGroupApplication, Glyph: terminalIcon,
			Resolve: window(func(a *app) string {
				if !a.terminalVisible() {
					return "Open the terminal first"
				}
				if a.terminalSessionCount() >= terminalSessionLimit {
					return "The terminal is at its limit of shells"
				}
				return ""
			}), Run: run((*app).newTerminalTab)},
		{ID: "terminal/search", Label: "Search the terminal scrollback", Detail: "Find text in the active terminal",
			Keywords: []string{"terminal", "search", "find", "scrollback", "output"}, Group: commandGroupApplication, Glyph: searchIcon,
			Resolve: window(func(a *app) string {
				if a.activeTerminal() == nil {
					return "No terminal is open"
				}
				return ""
			}), Run: run((*app).openTerminalSearch)},
		{ID: "terminal/split-right", Label: "Split terminal right", Detail: "Open another independent terminal to the right",
			Keywords: []string{"terminal", "split", "right", "pane", "shell"}, Group: commandGroupApplication, Glyph: splitIcon,
			Resolve: window(shownShell), Run: run((*app).splitTerminalRight)},
		{ID: "terminal/split-below", Label: "Split terminal below", Detail: "Open another independent terminal below",
			Keywords: []string{"terminal", "split", "below", "down", "pane", "shell"}, Group: commandGroupApplication, Glyph: splitBelowIcon,
			Resolve: window(shownShell), Run: run((*app).splitTerminalBelow)},
		{ID: "terminal/swap-next", Label: "Swap the terminal with the split after it", Detail: "Change the places of two splits of the tab",
			Keywords: []string{"terminal", "split", "swap", "move", "pane"}, Group: commandGroupApplication, Glyph: splitIcon,
			Resolve: window(terminalSplitState), Run: run(func(a *app) { a.swapSplit(1) })},
		{ID: "terminal/swap-previous", Label: "Swap the terminal with the split before it", Detail: "Change the places of two splits of the tab",
			Keywords: []string{"terminal", "split", "swap", "move", "pane"}, Group: commandGroupApplication, Glyph: splitIcon,
			Resolve: window(terminalSplitState), Run: run(func(a *app) { a.swapSplit(-1) })},
		{ID: "terminal/maximize", Label: "Maximize or restore the terminal", Detail: "Give the terminal panel the whole page, or its old size back",
			Keywords: []string{"terminal", "maximize", "restore", "full", "size"}, Group: commandGroupApplication, Glyph: expandIcon,
			Resolve: window(func(a *app) string {
				if !a.term.panelOpen || a.terminalPageShown() {
					return "Open the terminal panel first"
				}
				return ""
			}), Run: run((*app).toggleTerminalMaximized)},
		{ID: "terminal/close-all", Label: "Close all terminals", Detail: "End every shell of this repository",
			Keywords: []string{"terminal", "close", "kill", "all", "shell", "exit"}, Group: commandGroupApplication, Glyph: trashIcon,
			Resolve: window(func(a *app) string {
				if a.terminalSessionCount() == 0 {
					return "No terminal is open"
				}
				return ""
			}), Run: run(func(a *app) {
				// The page has its own way, which leaves a fresh shell there.
				if a.terminalPageShown() {
					a.requestKillAllTerminals()
				} else {
					a.requestCloseAllTerminals()
				}
			})},

		// Editor.
		{ID: "code/search-in-files", Label: "Search in files", Detail: "Search the contents of the workspace in the Editor",
			Keywords: []string{"search", "find", "files", "contents", "grep", "editor"}, Group: commandGroupNavigation, Glyph: searchIcon,
			Resolve: window(nil), Run: run(func(a *app) {
				a.setWorkspaceTab(sectionCode)
				a.code.sidebar = codeSidebarSearch
				a.code.searchFocus.Focus()
			})},
		{ID: "code/reopen-closed-tab", Label: "Reopen Closed Tab", Detail: "Open the editor tab closed last, where it was",
			Keywords: []string{"reopen", "closed", "tab", "undo close", "editor"}, Group: commandGroupNavigation, Glyph: fileCodeIcon,
			Resolve: window(func(a *app) string {
				if len(a.code.closedTabs) == 0 {
					return "No closed tab to reopen"
				}
				return ""
			}), Run: run(func(a *app) {
				a.setWorkspaceTab(sectionCode)
				a.reopenClosedCodeTab()
			})},
		{ID: "code/compare-with-saved", Label: "Compare with Saved File", Detail: "Show the unsaved text of the open file beside the file on disk",
			Keywords: []string{"compare", "diff", "saved", "disk", "unsaved", "editor"}, Group: commandGroupNavigation, Glyph: fileCodeIcon,
			Resolve: window(func(a *app) string {
				if a.workspaceTab != sectionCode || !codeSavedComparable(a.activeCodeDocument()) {
					return "Open a file in the Editor first"
				}
				return ""
			}), Run: run(func(a *app) { a.compareWithSaved(a.activeCodeDocument()) })},
		{ID: "code/go-to-symbol", Label: "Go to symbol in the open file", Detail: "List the functions, types and other symbols of the open file",
			Keywords: []string{"symbol", "symbols", "outline", "function", "go to", "language server"}, Group: commandGroupNavigation, Glyph: fileBracesIcon,
			Resolve: window(func(a *app) string {
				if a.workspaceTab != sectionCode || a.activeCodeDocument() == nil {
					return "Open a file in the Editor first"
				}
				return ""
			}), Run: run(func(a *app) { a.openLanguageSymbols(a.activeCodeDocument()) })},
		{ID: "code/go-to-workspace-symbol", Label: "Go to symbol in the workspace", Detail: "Find a function, type or other symbol of any file by name",
			Keywords: []string{"symbol", "symbols", "workspace", "project", "function", "type", "go to", "language server"}, Group: commandGroupNavigation, Glyph: searchIcon,
			Resolve: window(func(a *app) string {
				if a.workspaceTab != sectionCode {
					return "Open the Editor first"
				}
				return ""
			}), Run: run((*app).openWorkspaceSymbols)},

		// Git.
		{ID: "tags/fetch", Label: "Fetch tags", Detail: "Fetch every tag the remotes have (git fetch --tags)",
			Keywords: []string{"tags", "fetch", "download", "remote"}, Group: commandGroupTags, Glyph: fetchIcon,
			Resolve: repo(remotes), Run: run((*app).beginFetchTags)},
		{ID: "branches/force-push-lease", Label: "Force push with lease", Detail: "Replace the remote branch with the current one, unless someone else pushed to it",
			Keywords: []string{"force", "push", "lease", "rewrite", "remote"}, Group: commandGroupBranches, Glyph: pushIcon,
			Resolve: repo(func(a *app) string {
				if a.snapshot.Branch == "" {
					return "No branch is checked out"
				}
				return remotes(a)
			}), Run: run((*app).confirmForcePushWithLease)},
		{ID: "branches/backup", Label: "Create a backup branch", Detail: "Keep a copy of the chosen branch before rewriting it",
			Keywords: []string{"backup", "copy", "branch", "safety", "snapshot"}, Group: commandGroupBranches, Glyph: branchIcon,
			Resolve: repo(func(a *app) string {
				if a.workspaceTab != sectionBranches || a.chosenBranchRef() == "" {
					return "Choose a branch first"
				}
				return ""
			}), Run: run(func(a *app) { a.openBackupBranchForm(a.chosenBranchRef()) })},
		{ID: "branches/delete-stale", Label: "Delete stale branches", Detail: "Delete local branches whose upstream is gone",
			Keywords: []string{"delete", "stale", "gone", "prune", "clean", "branches"}, Group: commandGroupBranches, Glyph: trashIcon,
			Resolve: repo(func(a *app) string {
				if len(a.staleGoneBranches()) == 0 {
					return "No branch has lost its upstream"
				}
				return ""
			}), Run: run((*app).confirmDeleteStaleBranches)},
		{ID: "branches/move-commits", Label: "Move unpushed commits to a new branch", Detail: "Put the commits the upstream lacks on a new branch and reset this one",
			Keywords: []string{"move", "commits", "new", "branch", "unpushed", "ahead"}, Group: commandGroupBranches, Glyph: branchIcon,
			Resolve: repo(nil), Run: run((*app).openMoveCommitsForm)},
		{ID: "history/export-patches", Label: "Export the chosen commit as a mailbox patch", Detail: "Write the commit as a git format-patch file",
			Keywords: []string{"export", "patch", "mailbox", "format-patch", "mbox"}, Group: commandGroupHistory, Glyph: overviewExportIcon,
			Resolve: repo(func(a *app) string {
				if a.workspaceTab != sectionHistory && a.workspaceTab != sectionGraph {
					return "Open History or Graph first"
				}
				if _, ok := a.selectedVisibleCommit(); !ok {
					return "Choose a commit first"
				}
				return ""
			}), Run: run(func(a *app) {
				if commit, ok := a.selectedVisibleCommit(); ok {
					a.openExportPatchForm([]repository.Commit{commit})
				}
			})},
		{ID: "history/rebase-plan", Label: "Open the rebase plan", Detail: "Review the rebase that is paused or being prepared",
			Keywords: []string{"rebase", "plan", "todo", "interactive", "continue"}, Group: commandGroupHistory, Glyph: rebaseIcon,
			Resolve: repo(func(a *app) string {
				if a.rebaseDraft == nil && a.activeRebaseState() == nil {
					return "No rebase is in progress"
				}
				return ""
			}), Run: run(func(a *app) {
				if a.rebaseDraft != nil {
					a.openDraftRebasePlan()
				} else {
					a.openActiveRebasePlan()
				}
			})},
		{ID: "history/filter-reflog", Label: "Filter the reflog", Detail: "Narrow the reflog by action, message, author and date",
			Keywords: []string{"reflog", "filter", "search", "recover"}, Group: commandGroupHistory, Glyph: filterIcon,
			Resolve: repo(inSection(sectionReflog, "Open the Reflog first")), Run: run((*app).openReflogFilter)},
		{ID: "changes/discard-unstaged", Label: "Discard unstaged changes", Detail: "Restore every tracked file to what the index holds; staged changes and untracked files stay",
			Keywords: []string{"discard", "restore", "unstaged", "reset", "revert", "changes"}, Group: commandGroupChanges, Glyph: trashIcon,
			Resolve: repo(func(a *app) string {
				if !hasUnstagedFiles(a.snapshot.Files) {
					return "There are no unstaged changes"
				}
				return ""
			}), Run: run((*app).confirmDiscardUnstaged)},
	}
}
