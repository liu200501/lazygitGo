package app

import (
	"slices"

	"github.com/egoist/mygo/ui"
)

// This file puts the newer toolbar buttons and menu items in the palette. Each
// command runs the very method its button calls, so the two cannot drift.

// pageCommandSpec is a command that belongs to some pages: it shows only on
// them, ahead of the global commands, and says why it is disabled when what it
// needs is missing.
func pageCommandSpec(id commandID, group commandGroup, label, detail string, keywords []string, glyph *ui.SVG,
	sections []int, need func(*app) string, run func(*app)) commandSpec {
	return commandSpec{
		ID: id, Label: label, Detail: detail, Keywords: keywords, Group: group, Icon: commandIconDefault, Glyph: glyph,
		Resolve: func(ctx commandContext) commandState {
			state := repositoryState(ctx)
			if ctx.App == nil || ctx.App.state != stateReady || !slices.Contains(sections, ctx.App.workspaceTab) {
				state.Visible = false
				return state
			}
			if state.Enabled && need != nil {
				if reason := need(ctx.App); reason != "" {
					state.Enabled = false
					state.DisabledReason = reason
				}
			}
			state.ContextScore = 10000
			return state
		},
		Run: func(ctx commandContext) { run(ctx.App) },
	}
}

// toggleCommandSpec is a global on/off switch; it works from any page.
func toggleCommandSpec(id commandID, label, detail string, keywords []string, glyph *ui.SVG, run func(*app)) commandSpec {
	return commandSpec{
		ID: id, Label: label, Detail: detail, Keywords: keywords, Group: commandGroupApplication, Glyph: glyph,
		Resolve: quietAppState, Run: func(ctx commandContext) { run(ctx.App) },
	}
}

// chosenBranchRef is the branch the Branches page has chosen, local or remote.
func (a *app) chosenBranchRef() string {
	if a.selectedRemoteRef != "" {
		return a.selectedRemoteRef
	}
	if a.selectedBranch >= 0 && a.selectedBranch < len(a.snapshot.Branches) {
		return a.snapshot.Branches[a.selectedBranch].Name
	}
	return ""
}

// toggleReviewMode shows or hides the Changes page's review progress.
func (a *app) toggleReviewMode() {
	a.review.mode = !a.review.mode
	if !a.review.mode {
		// A hidden filter would silently hide files.
		a.review.filter = false
	}
}

// toggleGraphRows switches the Graph between compact one-line rows and roomy
// two-line ones.
func (a *app) toggleGraphRows() {
	a.commitList.keepPlace()
	a.settings.GraphRowsCompact = !a.settings.GraphRowsCompact
	a.saveSettings()
}

// toggleHistoryRows switches the commit list between compact one-line rows and
// roomy ones.
func (a *app) toggleHistoryRows() {
	a.commitList.keepPlace()
	a.settings.HistoryRowsCompact = !a.settings.HistoryRowsCompact
	a.saveSettings()
}

// toggleGraphAllBranches switches the Graph's default between every branch and
// the one checked out, and puts the Graph on the new default.
func (a *app) toggleGraphAllBranches() {
	a.settings.GraphAllBranches = !a.settings.GraphAllBranches
	a.saveSettings()
	a.applyGraphDefaultScope()
}

func moreCommandSpecs() []commandSpec {
	branches := []int{sectionBranches}
	commits := []int{sectionHistory, sectionGraph}
	worktrees := []int{sectionWorktrees}
	return []commandSpec{
		// Global switches.
		toggleCommandSpec("settings/diff-moved-lines", "Toggle moved-line notes",
			"Mark lines that moved within a file in diffs, when there are any",
			[]string{"diff", "moved", "move", "lines", "notes"}, diffMovedLinesIcon, (*app).toggleDiffMovedLines),
		toggleCommandSpec("settings/diff-fold-functions", "Fold diffs by function",
			"Show each changed function of a diff as one line with its name, to open one at a time",
			[]string{"diff", "function", "method", "fold", "collapse", "outline"}, diffFoldFunctionsIcon, (*app).toggleDiffFoldFunctions),
		toggleCommandSpec("settings/diff-connectors", "Toggle diff connectors",
			"Show or hide the bands joining the sides of a side-by-side diff",
			[]string{"diff", "connectors", "bands", "split"}, diffConnectorsIcon, (*app).toggleDiffConnectors),
		toggleCommandSpec("settings/graph-rows", "Toggle compact graph rows",
			"Show the Graph as one-line rows, or as roomy rows with avatars and details",
			[]string{"graph", "compact", "roomy", "rows", "density"}, graphIcon, (*app).toggleGraphRows),
		toggleCommandSpec("settings/commits-stacked", "Toggle commit details below the list",
			"Show commit details below the commit list, or beside it",
			[]string{"graph", "history", "layout", "top", "bottom", "stacked", "vertical", "details"}, stackedPanesIcon, (*app).toggleCommitsStacked),
		toggleCommandSpec("settings/graph-all-branches", "Toggle opening the Graph on every branch",
			"Open the Graph on all branches, or on the branch checked out",
			[]string{"graph", "all", "branches", "current", "default", "scope", "filter"}, graphIcon, (*app).toggleGraphAllBranches),
		toggleCommandSpec("settings/conflict-resolver", "Toggle side-by-side conflict resolver",
			"Switch conflicted files between the resolver and the plain markers editor",
			[]string{"conflict", "resolver", "markers", "merge"}, diffSplitIcon, (*app).toggleConflictResolver),
		pageCommandSpec("changes/review-mode", commandGroupChanges, "Toggle review mode",
			"Show review progress and mark files reviewed",
			[]string{"review", "reviewed", "progress"}, markReviewedIcon, []int{sectionChanges}, nil, (*app).toggleReviewMode),

		// Branches.
		pageCommandSpec("branches/filter", commandGroupBranches, "Filter branches",
			"Filter by name, remote, author, last commit and state",
			[]string{"branches", "filter", "search", "author", "remote"}, filterIcon, branches,
			func(a *app) string {
				if len(a.snapshot.Branches) == 0 {
					return "This repository has no branches"
				}
				return ""
			}, (*app).openBranchListFilter),
		pageCommandSpec("branches/sync-stack", commandGroupBranches, "Sync stack",
			"Preview frozen per-branch updates and preview-OID-leased publishes",
			[]string{"stack", "stacked", "sync", "publish", "push"}, cloudSyncIcon, branches,
			func(a *app) string {
				if len(a.snapshot.Branches) == 0 {
					return "This repository has no branches"
				}
				return ""
			}, (*app).openStackSync),
		pageCommandSpec("branches/open-in-graph", commandGroupBranches, "Open the chosen branch in the graph",
			"Show the Graph narrowed to this branch",
			[]string{"graph", "branch", "history", "show"}, graphIcon, branches,
			func(a *app) string {
				if a.chosenBranchRef() == "" {
					return "Choose a branch first"
				}
				return ""
			}, func(a *app) {
				if a.selectedRemoteRef != "" {
					a.openBranchInGraph("refs/remotes/" + a.selectedRemoteRef)
					return
				}
				a.openBranchInGraph(a.chosenBranchRef())
			}),

		// Commit lists.
		pageCommandSpec("history/filter-commits", commandGroupHistory, "Filter commits",
			"Narrow the list by message, hash, author and branch",
			[]string{"commits", "filter", "search", "author", "branch"}, filterIcon, append(slices.Clone(commits), sectionBranches), nil,
			func(a *app) { a.openCommitFilter(a.workspaceTab) }),
		pageCommandSpec("history/checkout-as-branch", commandGroupHistory, "Checkout the chosen commit as a new branch",
			"Create a branch at the commit and check it out, so HEAD is not detached",
			[]string{"checkout", "branch", "new", "commit", "detached"}, branchIcon, commits,
			func(a *app) string {
				if _, ok := a.selectedVisibleCommit(); !ok {
					return "Choose a commit first"
				}
				return ""
			}, func(a *app) {
				if commit, ok := a.selectedVisibleCommit(); ok {
					a.checkoutCommitAsBranch(commit)
				}
			}),

		// Worktrees.
		pageCommandSpec("worktrees/new-temporary", commandGroupWorktrees, "New temporary worktree",
			"Check out a throwaway worktree beside this repository",
			[]string{"worktree", "temporary", "temp", "scratch", "new"}, worktreesIcon, worktrees, nil, (*app).beginTemporaryWorktree),
		pageCommandSpec("worktrees/compare", commandGroupWorktrees, "Compare the chosen worktree",
			"Compare the current worktree with this one, including its uncommitted changes",
			[]string{"worktree", "compare", "diff"}, compareIcon, worktrees,
			func(a *app) string {
				worktree, ok := a.selectedWorktreeValue()
				switch {
				case !ok:
					return "Choose a worktree first"
				case worktree.Current:
					return "This is the current worktree"
				case worktree.Head == "":
					return "This worktree has no commit to compare"
				}
				return ""
			}, (*app).compareSelectedWorktree),
		pageCommandSpec("worktrees/copy-path", commandGroupWorktrees, "Copy the chosen worktree's path",
			"Copy the worktree's folder path to the clipboard",
			[]string{"worktree", "copy", "path", "folder"}, copyIcon, worktrees,
			func(a *app) string {
				if _, ok := a.selectedWorktreeValue(); !ok {
					return "Choose a worktree first"
				}
				return ""
			}, func(a *app) {
				if worktree, ok := a.selectedWorktreeValue(); ok {
					a.notifyCopied(a.services, "worktree path", worktree.Path)
				}
			}),
	}
}
