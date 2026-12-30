package app

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

// The tabs of the commit details while they are below the list, where one
// after the other they have the room they would not have together.
const (
	commitTabInfo = iota
	commitTabChanges
	commitTabFiles
)

// commitsStacked says the commit details of the Graph, History, Branches and
// Worktrees are below the list. The card beside the terminals is too narrow to gain from it.
func (a *app) commitsStacked() bool {
	return a.settings.CommitsStacked && a.onCard == nil
}

// toggleCommitsStacked moves the details below the list, or back beside it.
func (a *app) toggleCommitsStacked() {
	a.commitList.keepPlace()
	a.settings.CommitsStacked = !a.settings.CommitsStacked
	// What is open stays open.
	switch {
	case !a.settings.CommitsStacked:
		a.commitFilesTab = 0
		if a.commitDetailTab == commitTabFiles {
			a.commitFilesTab = 1
		}
	case a.commitFilesTab == 1:
		a.commitDetailTab = commitTabFiles
	case a.commitDetailTab == commitTabFiles:
		a.commitDetailTab = commitTabChanges
	}
	a.saveSettings()
}

// commitPagePanes is the list of History or the Graph with the details of the
// chosen commit, beside it or below it. Each arrangement keeps its divider.
func (a *app) commitPagePanes(section int, list func()) {
	collapsed := &a.workspacePaneCollapsed[section]
	ui.DynamicOn(live(a.commitsStacked), func(stacked bool) {
		if !stacked {
			a.collapsibleContentPaneSplit(a.graphListWidth(), collapsed, "Expand list pane", list, a.commitDetailPane)
			return
		}
		collapsiblePaneSplitWithAxis(collapsed, "Expand list pane", true,
			railInset{side: islandGap / 2, top: islandGap / 2}, a.commitDetailTabsPane,
			paneSplitter{value: &a.commitListShare, percent: true, draw: func(v *float32, hide, pad func(func()) func()) {
				paneSplitVerticalPercent(v, hide(list), pad(a.commitDetailTabsPane))
			}})
	})
}

// commitsStackedAction is the header button that moves the details.
func (a *app) commitsStackedAction(rank int) headerAction {
	return headerAction{
		rank: rank, icon: stackedPanesIcon, on: a.commitsStacked,
		show: func() bool { return a.onCard == nil },
		menu: menuToggle("Details below the list", a.toggleCommitsStacked),
		button: func() {
			button := navButton("").Label(tr("Details below the list")).Checked(liveBool(a.commitsStacked))
			button.Tooltip(live(func() string {
				if a.commitsStacked() {
					return tr("Show the commit details beside the list")
				}
				return tr("Show the commit details below the list")
			}))
			button.Style(iconButtonSize(), iconFrame(), classicBevel(true), restyled(func(t *ui.Theme) s.Attr {
				if a.commitsStacked() {
					return s.Of(s.Background(onColor(t)), s.BorderWidth(1), s.BorderColor(onColor(t)),
						s.TextColor(t.AccentText), s.Hover(s.Background(onHover(t))))
				}
				return s.Hover(s.Background(t.SurfaceHover))
			}))
			button.OnClick(handler(a.toggleCommitsStacked))
			button.Children(func() { ui.Icon(stackedPanesIcon).Style(s.FontSize(14)) })
		},
	}
}

// commitDetailTabsPane is commitDetailPane in tabs. What it shows is read as
// it is there, so a tab opens at once.
func (a *app) commitDetailTabsPane() {
	state := a.historyCommitDetailViewState()
	state.tabbed = true
	islandCard(ui.Column().Style(s.Grow(1), s.MinWidth(0), s.MinHeight(0), s.Gap(8), s.Padding(8, 16, 12, 16))).Children(func() {
		a.commitDetailBody(a.selectedVisibleCommit, "Select a commit",
			func(commit repository.Commit) { a.commitActionBar(commit, true) }, state)
	})
}

// commitDetailTabs is the body of commitDetailTabsPane for a chosen commit.
func (a *app) commitDetailTabs(chosen func() (repository.Commit, bool), actions func(repository.Commit), state commitDetailViewState) {
	ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8), s.Margin(0, 0, 4, 0)).Children(func() {
		tab := bind(&a.commitDetailTab)
		// The page can be made before its repository is open.
		ui.DynamicOn(live(a.commitTreeAvailable), func(tree bool) {
			names := []string{tr("Commit"), tr("Changes")}
			if tree {
				names = append(names, tr("Files at this commit"))
			}
			tabs := ui.Tabs(tab, names...)
			if tree {
				tabs.Choice(commitTabFiles).Tooltip(tr("Every file the repository had at this commit, changed by it or not"))
			}
			recordedInput(tabs.Element).Label(tr("Commit details"))
		})
		ui.Box().Style(s.Grow(1), s.MinWidth(0))
		a.expandDiffButton()
	})
	ui.DynamicOn(live(func() int {
		if a.commitDetailTab == commitTabFiles && !a.commitTreeAvailable() {
			return commitTabChanges
		}
		return a.commitDetailTab
	}), func(tab int) {
		switch tab {
		case commitTabFiles:
			a.commitTreeTab(chosen)
		case commitTabChanges:
			a.diffViewOptionsWith(a.commitDetailsLayoutControl, false)
			a.customPatchBar()
			ui.DynamicOn(live(func() bool {
				commit, _ := chosen()
				return commit.IsInternalRecoveryMetadata()
			}), func(internal bool) {
				if internal {
					internalRecoveryMetadataNotice()
					return
				}
				a.commitFilesAndDiff(chosen, state)
			})
		default:
			a.commitDetailHeader(chosen, actions, state, true)
			ui.Column().Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0)).Children(func() {
				a.commitDescriptionView(chosen, state, lazyScroll(&state.message.scroll), false)
			})
		}
	})
}

// commitFilesTabs is what the details beside the list have under the message:
// the changed files with their diff, or every file of the commit.
func (a *app) commitFilesTabs(chosen func() (repository.Commit, bool), state commitDetailViewState) {
	if !state.tree || a.onCard != nil {
		a.commitFilesAndDiff(chosen, state)
		return
	}
	ui.Column().Style(s.Width(s.Fill), s.Grow(1), s.MinWidth(0), s.MinHeight(0), s.Gap(12)).Children(func() {
		ui.Show(live(a.commitTreeAvailable), func() {
			tabs := ui.Tabs(bind(&a.commitFilesTab), tr("Changes"), tr("Files at this commit"))
			tabs.Choice(1).Tooltip(tr("Every file the repository had at this commit, changed by it or not"))
			recordedInput(tabs.Element).Label(tr("Commit files")).Style(s.NoShrink(true))
		})
		ui.DynamicOn(live(func() int {
			if !a.commitTreeAvailable() {
				return 0
			}
			return a.commitFilesTab
		}), func(tab int) {
			if tab == 1 {
				a.commitTreeTab(chosen)
				return
			}
			a.commitFilesAndDiff(chosen, state)
		})
	})
}

// showCommitTabOf opens the tab that holds a pane the keyboard goes to.
func (a *app) showCommitTabOf(pane string) {
	switch pane {
	case "commit-files", "history-diff", "branch-files", "branch-diff", "worktree-files", "worktree-diff":
		if a.commitsStacked() && a.commitDetailTab != commitTabChanges {
			a.commitDetailTab = commitTabChanges
			redraw()
		}
		if !a.commitsStacked() && a.commitFilesTab != 0 {
			a.commitFilesTab = 0
			redraw()
		}
	}
}
