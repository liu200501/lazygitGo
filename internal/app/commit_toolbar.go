package app

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

// The actions over a commit's details: a few by name, the rest in a menu.

// toolbarTextButton is a button of that row. label is its full name, for a
// screen reader, and text the short one it shows. trailing, when set, follows
// the text, as the arrow of a menu does.
func toolbarTextButton(label, text, tooltip string, icon, trailing *ui.SVG) ui.Element {
	button := navButtonBase().Label(tr(label)).Tooltip(tr(tooltip))
	button.Style(s.Height(iconButtonHeight), s.Padding(0, 8), s.Gap(5), s.NoShrink(true), s.Align(s.Center), s.Justify(s.Center),
		iconFrame(), classicBevel(true))
	barMember(button)
	return button.Children(func() {
		if icon != nil {
			ui.Icon(icon).Style(s.FontSize(14), s.NoShrink(true))
		}
		ui.Text(tr(text)).Style(smallText(1), s.SingleLine(true))
		if trailing != nil {
			ui.Icon(trailing).Style(s.FontSize(11), s.NoShrink(true))
		}
	})
}

// toolbarActionButton is a toolbarTextButton that acts on the repository.
func (a *app) toolbarActionButton(label, text, tooltip string, icon *ui.SVG, run func()) {
	toolbarTextButton(label, text, tooltip, icon, nil).
		Disabled(liveBool(func() bool { return a.session == nil || a.actionBusy })).OnClick(handler(run))
}

// commitMoreButton opens the actions that have no button of their own.
func (a *app) commitMoreButton(build func(*ui.Menu)) {
	more := toolbarTextButton("More commit actions", "More", "More commit actions", nil, chevronDownIcon).
		Disabled(liveBool(func() bool { return a.session == nil || a.actionBusy }))
	more.PopoverMenuButton(safeEvent(build))
	keepStopArrows(more)
}

func toolbarMenuItem(m *ui.Menu, label string, icon *ui.SVG, run func()) *ui.MenuItem {
	item := m.Item(tr(label)).OnClick(handler(run))
	if icon != nil {
		item.Icon(headerMenuIcon(icon))
	}
	return item
}

// commitActionBar has the everyday actions of a commit by name and the others
// in a menu. historyEditable is false while the pane shows another branch than
// the checked-out one: what moves or rewrites the latter is then left out.
func (a *app) commitActionBar(commit repository.Commit, historyEditable bool) {
	if a.canMutateGitWorkspace() {
		a.toolbarActionButton("Cherry-pick this commit", "Cherry-pick", "Cherry-pick this commit onto the current branch",
			cherryPickIcon, func() { a.confirmCommitActionFor(commit, false) })
		a.toolbarActionButton("Create a branch here", "New branch", "Create a branch at this commit and check it out",
			branchIcon, func() { a.openCommitBranchForm(commit) })
	}
	a.toolbarActionButton("Compare commit with HEAD", "Compare", "H · Compare this commit with HEAD",
		compareIcon, func() { a.compareCommit(commit, false) })
	a.commitMoreButton(func(m *ui.Menu) { a.commitMoreMenu(m, commit, historyEditable) })
}

func (a *app) commitMoreMenu(m *ui.Menu, commit repository.Commit, historyEditable bool) {
	mutate := a.canMutateGitWorkspace()
	if mutate && historyEditable {
		toolbarMenuItem(m, "Reword this commit", editIcon, func() { a.openCommitRewordForm(commit) })
	}
	if mutate {
		toolbarMenuItem(m, "Checkout this commit", historyIcon, func() { a.confirmCheckoutCommit(commit) }).
			Tooltip(tr("Check out this commit in detached HEAD mode"))
	}
	if a.canFetchAndTag() {
		toolbarMenuItem(m, "Create a tag here", tagsIcon, func() { a.openCommitTagForm(commit) })
	}
	if mutate && historyEditable {
		m.Submenu(tr("Reset"), func(sub *ui.Menu) {
			toolbarMenuItem(sub, "Soft reset to this commit", softResetIcon, func() { a.confirmResetCommit(commit, repository.ResetSoft) }).
				Tooltip(tr("Soft reset: move the branch here, keep the changes staged"))
			toolbarMenuItem(sub, "Mixed reset to this commit", mixedResetIcon, func() { a.confirmResetCommit(commit, repository.ResetMixed) }).
				Tooltip(tr("Mixed reset: move the branch here, keep the changes unstaged"))
			toolbarMenuItem(sub, "Hard reset to this commit", hardResetIcon, func() { a.confirmResetCommit(commit, repository.ResetHard) }).
				Tooltip(tr("Hard reset: move the branch here and discard every change"))
		})
	}
	if mutate || a.canFetchAndTag() {
		m.Separator()
	}
	toolbarMenuItem(m, "Compare parent with commit", compareParentIcon, func() { a.compareCommit(commit, true) }).
		Disabled(len(commit.Parents) == 0).Tooltip(tr("Shift+H · Compare this commit's first parent with the commit"))
	toolbarMenuItem(m, "Copy as Markdown", copyIcon, func() { a.copyCommitMarkdown(commit) }).
		Tooltip(tr("Copy the commit's details, message and changed files as Markdown"))
}
