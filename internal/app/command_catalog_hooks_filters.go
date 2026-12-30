package app

// hookAndFilterCommandSpecs are the palette's way into the hooks and into the
// filter every page of a list has, so neither has to be found by its button.
func hookAndFilterCommandSpecs() []commandSpec {
	run := func(f func(*app)) func(commandContext) { return func(ctx commandContext) { f(ctx.App) } }
	hooksPage := func(a *app) { a.openSettingsSection(settingsPageHooks) }
	filtering := func(need func(*app) bool, reason string) func(commandContext) commandState {
		return func(ctx commandContext) commandState {
			state := repositoryState(ctx)
			if state.Enabled && !need(ctx.App) {
				state.Enabled, state.DisabledReason = false, reason
			}
			return state
		}
	}
	return []commandSpec{
		{ID: "hooks/open", Label: "Open hooks", Detail: "See, turn on and edit the checks that run before a push, a commit or a branch deletion",
			Keywords: []string{"hooks", "checks", "pre-push", "pre-commit", "rules", "settings"}, Group: commandGroupApplication, Glyph: hookIcon,
			Resolve: appState, Run: run(hooksPage)},
		{ID: "hooks/add", Label: "Add a hook", Detail: "Choose a preset check or start from your own rules",
			Keywords: []string{"hooks", "add", "new", "preset", "rule", "check"}, Group: commandGroupApplication, Glyph: hookIcon,
			Resolve: appState, Run: run(func(a *app) {
				hooksPage(a)
				a.closeHookForm()
				a.settingsUI.hookForm.gallery = true
			})},
		{ID: "hooks/import", Label: "Import hooks", Detail: "Add hooks from JSON copied from another computer or written by an AI",
			Keywords: []string{"hooks", "import", "json", "paste", "ai"}, Group: commandGroupApplication, Glyph: importIcon,
			Resolve: appState, Run: run(func(a *app) {
				hooksPage(a)
				a.closeHookForm()
				a.settingsUI.hookForm.importing = true
			})},
		{ID: "hooks/copy-prompt", Label: "Copy the AI prompt for hooks", Detail: "Copy a prompt that teaches an AI to write hooks for lazygitGo",
			Keywords: []string{"hooks", "ai", "prompt", "llm", "copy"}, Group: commandGroupApplication, Glyph: sparkIcon,
			Resolve: appState, Run: run((*app).copyHookPrompt)},
		{ID: "hooks/copy", Label: "Copy hooks as JSON", Detail: "Copy every hook to the clipboard, to share or keep",
			Keywords: []string{"hooks", "export", "json", "copy", "backup"}, Group: commandGroupApplication, Glyph: copyIcon,
			Resolve: appState, Run: run((*app).copyHooks)},
		{ID: "hooks/test", Label: "Test hooks on this branch", Detail: "Run the enabled hooks on the checked out branch and see what they would say",
			Keywords: []string{"hooks", "test", "run", "check", "dry run"}, Group: commandGroupApplication, Glyph: playIcon,
			Resolve: filtering((*app).hooksAvailable, "Hooks need a checked out branch in a Git repository"),
			Run: run(func(a *app) {
				hooksPage(a)
				a.openHookTest(nil)
			})},
		{ID: "hooks/git-install", Label: "Run hooks in Git too", Detail: "Install the hooks as Git hooks in this repository, so commits and pushes made on the command line or by an agent are checked",
			Keywords: []string{"hooks", "git hooks", "pre-push", "commit-msg", "install", "agent", "command line", "cli"}, Group: commandGroupApplication, Glyph: hookIcon,
			Resolve: func(ctx commandContext) commandState {
				state := repositoryState(ctx)
				if _, ok := ctx.App.gitHooksSession(); state.Enabled && !ok {
					state.Enabled, state.DisabledReason = false, "Git hooks need a local Git repository"
				}
				return state
			}, Run: run(func(a *app) {
				hooksPage(a)
				a.confirmInstallAllInGit()
			})},
		{ID: "hooks/git-remove", Label: "Remove Git hooks", Detail: "Take lazygitGo's hook files out of this repository's Git hooks",
			Keywords: []string{"hooks", "git hooks", "uninstall", "remove", "pre-push", "commit-msg"}, Group: commandGroupApplication, Glyph: hookIcon,
			Resolve: func(ctx commandContext) commandState {
				state := repositoryState(ctx)
				if _, ok := ctx.App.gitHooksSession(); state.Enabled && !ok {
					state.Enabled, state.DisabledReason = false, "Git hooks need a local Git repository"
				}
				return state
			}, Run: run(func(a *app) {
				hooksPage(a)
				a.confirmRemoveAllFromGit()
			})},
		{ID: "hooks/toggle", Label: "Turn hooks on or off", Detail: "Switch every hook off or back on without losing them",
			Keywords: []string{"hooks", "disable", "enable", "toggle", "off"}, Group: commandGroupApplication, Glyph: hookIcon,
			Resolve: appState, Run: run(func(a *app) {
				a.settings.HooksOff = !a.settings.HooksOff
				a.settingsChanged()
			})},

		{ID: "filter/open", Label: "Filter this page", Detail: "Narrow the list on this page: commits, branches, stashes, tags, worktrees, submodules, the reflog or requests",
			Keywords: []string{"filter", "search", "narrow", "find", "badge"}, Group: commandGroupNavigation, Glyph: filterIcon,
			Resolve: filtering((*app).pageHasFilter, "This page has no filter"), Run: run((*app).openPageFilter)},
		{ID: "filter/clear", Label: "Clear this page's filters", Detail: "Remove every filter in force on this page and show everything again",
			Keywords: []string{"filter", "clear", "reset", "remove", "all"}, Group: commandGroupNavigation, Glyph: closeIcon,
			Resolve: filtering((*app).pageFilterActive, "No filter is in force on this page"), Run: run((*app).clearPageFilter)},
	}
}

// pageHasFilter reports whether the open page has a filter the palette can open.
func (a *app) pageHasFilter() bool {
	switch a.workspaceTab {
	case sectionGraph, sectionHistory, sectionBranches, sectionReflog, sectionTags, sectionStash,
		sectionWorktrees, sectionSubmodules, sectionPullRequests:
		return true
	case sectionCompare:
		return a.canFilterCompareCommits()
	case sectionIssues:
		return a.canFilterIssues()
	}
	return false
}

// openPageFilter opens the filter of the page that is showing.
func (a *app) openPageFilter() {
	switch a.workspaceTab {
	case sectionGraph, sectionHistory:
		a.openCommitFilter(a.workspaceTab)
	case sectionBranches:
		a.openCommitFilter(sectionBranches)
	case sectionCompare:
		if a.canFilterCompareCommits() {
			a.openCommitFilter(sectionCompare)
		}
	case sectionReflog:
		a.openReflogFilter()
	case sectionPullRequests:
		a.openChangeRequestFilters()
	case sectionIssues:
		a.openIssueFilters()
	default:
		if state, spec, ok := a.pageListFilter(); ok {
			state.draft = state.applied.clone()
			state.open = true
			_ = spec
		}
	}
}

// pageListFilter is the filter state and spec of a tags, stash, worktrees or
// submodules page.
func (a *app) pageListFilter() (*listFilterState, listFilterSpec, bool) {
	switch a.workspaceTab {
	case sectionTags:
		return &a.tagFilterState, a.tagFilterSpec(), true
	case sectionStash:
		return &a.stashFilterState, a.stashFilterSpec(), true
	case sectionWorktrees:
		return &a.worktreeFilterState, a.worktreeFilterSpec(), true
	case sectionSubmodules:
		return &a.submoduleFilterState, a.submoduleFilterSpec(), true
	}
	return nil, listFilterSpec{}, false
}

// pageFilterActive reports whether a filter is in force on the open page.
func (a *app) pageFilterActive() bool {
	switch a.workspaceTab {
	case sectionGraph:
		return len(commitFilterParts(a.graphFilter.applied)) > 0
	case sectionHistory:
		return len(commitFilterParts(a.historyFilter.applied)) > 0
	case sectionBranches:
		return len(commitFilterParts(a.branchFilter)) > 0 || len(a.branchListFilterApplied.parts()) > 0
	case sectionCompare:
		return a.canFilterCompareCommits() && a.compare.commitFilter.narrows()
	case sectionReflog:
		return len(a.reflogFilterApplied.parts()) > 0
	case sectionPullRequests:
		return len(a.changeRequests.filters.parts()) > 0
	case sectionIssues:
		return len(a.issues.filters.applied.parts()) > 0
	}
	if state, spec, ok := a.pageListFilter(); ok {
		return len(state.parts(spec)) > 0
	}
	return false
}

// clearPageFilter removes the filters in force on the open page.
func (a *app) clearPageFilter() {
	switch a.workspaceTab {
	case sectionGraph, sectionHistory:
		a.clearCommitFilter(a.workspaceTab)
	case sectionBranches:
		a.clearCommitFilter(sectionBranches)
		a.clearBranchListFilter()
	case sectionCompare:
		a.clearCommitFilter(sectionCompare)
	case sectionReflog:
		a.clearReflogFilter()
	case sectionPullRequests:
		a.clearChangeRequestFilters()
	case sectionIssues:
		a.clearIssueFilters()
	default:
		if state, spec, ok := a.pageListFilter(); ok {
			a.clearListFilter(state, spec)
		}
	}
}
