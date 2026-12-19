package app

import (
	"context"
	s "github.com/egoist/mygo/style"
	"strings"

	"github.com/egoist/mygo/ui"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

// commitHashRow keeps the copy action beside the value it copies. The hash
// yields the remaining width in a narrow pane rather than pushing the icon
// out of reach.
func (a *app) commitHashRow(commit repository.Commit, copyLabel string) {
	a.commitHashRowWith(commit, copyLabel, nil)
}

// commitHashRowWith is commitHashRow with a control at the row's right end.
func (a *app) commitHashRowWith(commit repository.Commit, copyLabel string, trailing func()) {
	services := currentServices()
	a.keyboardBar("hash", ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(4)), func() {
		ui.Text(commit.Hash).Tooltip(commit.Hash).Selectable().
			Style(s.TextColor(s.Palette.TextMuted), s.SingleLine(true), s.Shrink(1), s.MinWidth(0))
		control := navButtonBase().Label(tr(copyLabel)).Tooltip(tr("Copy the full commit hash")).
			Disabled(liveBool(func() bool { return a.actionBusy })).
			OnClick(handler(func() { a.notifyCopied(services, "commit hash", commit.Hash) }))
		control.Style(s.Padding(3), s.NoShrink(true))
		barMember(control)
		control.Children(func() { ui.Icon(copyIcon).Style(s.FontSize(14), s.TextColor(s.Palette.TextMuted)) })
		if trailing != nil {
			ui.Box().Style(s.Grow(1))
			trailing()
		}
	})
}

// commitActionIcons is the action bar of a commit: reset the branch to it,
// tag it, branch from it, or cherry-pick it. Every button has a tooltip, so
// the glyphs are never a guess.
func (a *app) commitActionIcons(commit repository.Commit) {
	a.commitActionIconsWithHistory(commit, true)
}

// commitActionIconsWithHistory hides operations that move or rewrite the
// checked-out branch while the detail pane browses a different branch.
func (a *app) commitActionIconsWithHistory(commit repository.Commit, historyEditable bool) {
	button := func(label, tooltip string, icon *ui.SVG, disabled func() bool, run func()) {
		b := navButtonBase().Label(tr(label)).Tooltip(tr(tooltip)).
			Disabled(liveBool(func() bool { return disabled() || a.actionBusy })).
			OnClick(handler(run))
		b.Style(s.Padding(3))
		barMember(b)
		b.Children(func() { ui.Icon(icon).Style(s.FontSize(14)) })
	}
	offline := func() bool { return a.session == nil }
	if historyEditable && a.canMutateGitWorkspace() {
		button("Reword this commit", "Change this commit's message without adding staged changes",
			editIcon, offline, func() { a.openCommitRewordForm(commit) })
	}
	if a.canMutateGitWorkspace() {
		button("Checkout this commit", "Check out this commit in detached HEAD mode",
			historyIcon, offline, func() { a.confirmCheckoutCommit(commit) })
	}
	if historyEditable && a.canMutateGitWorkspace() {
		button("Soft reset to this commit", "Soft reset: move the branch here, keep the changes staged",
			softResetIcon, offline, func() { a.confirmResetCommit(commit, repository.ResetSoft) })
		button("Mixed reset to this commit", "Mixed reset: move the branch here, keep the changes unstaged",
			mixedResetIcon, offline, func() { a.confirmResetCommit(commit, repository.ResetMixed) })
		button("Hard reset to this commit", "Hard reset: move the branch here and discard every change",
			hardResetIcon, offline, func() { a.confirmResetCommit(commit, repository.ResetHard) })
	}
	if a.canFetchAndTag() {
		button("Create a tag here", "Create a tag at this commit", tagsIcon, offline, func() { a.openCommitTagForm(commit) })
	}
	if a.canMutateGitWorkspace() {
		button("Create a branch here", "Create a branch at this commit and check it out",
			branchIcon, offline, func() { a.openCommitBranchForm(commit) })
		button("Cherry-pick this commit", "Cherry-pick this commit onto the current branch",
			cherryPickIcon, offline, func() { a.confirmCommitActionFor(commit, false) })
	}
	button("Compare commit with HEAD", "H · Compare this commit with HEAD",
		compareIcon, offline, func() { a.compareCommit(commit, false) })
	button("Compare parent with commit", "Shift+H · Compare this commit's first parent with the commit",
		compareParentIcon, func() bool { return offline() || len(commit.Parents) == 0 }, func() { a.compareCommit(commit, true) })
	button("Copy as Markdown", "Copy the commit's details, message and changed files as Markdown",
		copyIcon, offline, func() { a.copyCommitMarkdown(commit) })
}

// commitRowMenu adds the commit actions to a row's context menu, so they are
// reachable without the hover bar.
func (a *app) commitRowMenu(m *ui.Menu, commit repository.Commit, services uiServices) {
	a.commitRowMenuWithHistory(m, commit, services, true)
}

// commitRowMenuWithHistory includes actions that rewrite the checked-out
// branch only in a view of that branch's history. A different branch can be
// browsed without checkout, where its commits still support the commit-local
// actions but not a rebase or reset of the branch that happens to be current.
func (a *app) commitRowMenuWithHistory(m *ui.Menu, commit repository.Commit, services uiServices, historyEditable bool) {
	// item adds one entry; what it does is shown as soon as it has run.
	item := func(m *ui.Menu, label string, disabled bool, run func()) *ui.MenuItem {
		return m.Item(label).Disabled(disabled).OnClick(handler(run))
	}
	keyed := func(it *ui.MenuItem, mods ui.Modifiers, key ui.Key) {
		it.Shortcut(a.menuKey("History and graph", mods, key))
	}
	busy := a.actionBusy
	canMutate := a.canMutateGitWorkspace()
	historyEditable = historyEditable && canMutate
	if a.workspaceTab == sectionGraph {
		label := tr("Highlight this branch")
		if a.graphTraceHash() == commit.Hash {
			label = tr("Stop highlighting")
		}
		item(m, label, false, func() { a.toggleGraphTrace(commit.Hash) })
	}
	commits := a.workspaceTab == sectionHistory || a.workspaceTab == sectionGraph
	if canMutate && (commits || a.workspaceTab == sectionBranches) {
		if commits {
			m.Submenu(tr("Custom Patch"), func(sub *ui.Menu) {
				keyed(item(sub, tr("Add all files to Custom Patch"), busy, func() { a.beginAddCustomPatchCommit(commit) }), ui.Ctrl, ui.KeyB)
				if len(a.customPatch.entries) > 0 {
					keyed(item(sub, tr("Review Custom Patch"), busy, a.openCustomPatchBuilder), ui.Shift, ui.KeyB)
				}
			})
		}
		toggle := item(m, tr("Toggle batch selection"), busy, func() { a.toggleCommitForBatch(commit) })
		if commits {
			keyed(toggle, ui.Ctrl, ui.KeySpace)
		}
		if a.commitSelecting() && a.commitSelection[commit.Hash] {
			a.commitBatchMenu(m, services)
		}
		m.Separator()
	}

	// Always listed: an entry that vanishes leaves the user guessing, so a commit
	// that cannot be edited shows why instead.
	if a.jjMode() && commit.ChangeID() != "" {
		a.jjRevisionMenu(m, commit)
	} else {
		editReason := ""
		switch {
		case !historyEditable:
			editReason = tr("Only commits on the checked-out branch can be edited. Check out the branch that contains this commit first.")
		case a.snapshot.Operation != "":
			editReason = tr("Finish or abort the operation in progress first.")
		case a.snapshot.Branch == "":
			editReason = tr("HEAD is detached. Check out a branch to edit its commits.")
		}
		edit := item(m, tr("Edit commit message"), busy || editReason != "", func() { a.openCommitRewordForm(commit) })
		if editReason != "" {
			edit.Tooltip(editReason)
		}
	}
	m.Separator()

	m.Submenu(tr("Copy"), func(sub *ui.Menu) {
		item(sub, tr("Copy commit hash"), false, func() { a.notifyCopied(services, "commit hash", commit.Hash) })
		item(sub, tr("Copy short hash"), false, func() { a.notifyCopied(services, "short hash", commit.ShortHash) })
		item(sub, tr("Copy subject"), false, func() { a.notifyCopied(services, "subject", commit.Subject) })
		item(sub, tr("Copy commit message"), a.session == nil, func() { a.copyCommitMessage(services, commit) })
		item(sub, tr("Copy author"), commit.AuthorName == "" && commit.AuthorEmail == "", func() {
			a.notifyCopied(services, "author", strings.TrimSpace(commit.AuthorName+" <"+commit.AuthorEmail+">"))
		})
		sub.Separator()
		webURL := a.commitWebURL(commit)
		item(sub, tr("Copy web URL"), webURL == "", func() { a.notifyCopied(services, "web URL", webURL) })
		item(sub, tr("Copy patch"), a.session == nil, func() { a.copyCommitPatch(services, commit) })
	})
	webURL := a.commitWebURL(commit)
	item(m, tr("Open on remote"), webURL == "", func() { a.openWebPage(services, webURL) }).Tooltip(webURL)
	if a.workspaceTab == sectionHistory || a.workspaceTab == sectionGraph {
		reveal, target := "Show in Graph", sectionGraph
		if a.workspaceTab == sectionGraph {
			reveal, target = "Show in History", sectionHistory
		}
		item(m, tr(reveal), !a.sectionVisible(target), func() { a.showCommitInOtherView(commit) })
	}
	item(m, tr("Show in Branches"), a.session == nil || !a.sectionVisible(sectionBranches), func() { a.showCommitInBranches(commit) })
	m.Separator()
	if historyEditable {
		m.Submenu(tr("Rewrite history"), func(sub *ui.Menu) {
			markLabel := tr("Mark as base commit for rebase")
			if a.markedBaseCommit.Hash == commit.Hash {
				markLabel = tr("Cancel marked base commit")
			}
			item(sub, markLabel, busy || a.snapshot.Operation != "", func() { a.markRebaseBase(commit) })
			if a.markedBaseCommit.Hash != "" {
				item(sub, tr("Open Rebase TODO"), busy, a.openRebaseWorkspace)
			}
			sub.Separator()
			keyed(item(sub, tr("Edit commit (pause rebase)"), busy, func() { a.confirmEditCommit(commit) }), 0, ui.KeyE)
			item(sub, tr("Reword commit"), busy, func() { a.openCommitRewordForm(commit) })
			item(sub, tr("Change author"), busy, func() { a.openCommitAttributeForm(commit, commitAttributeAuthor) })
			item(sub, tr("Reset author to me"), busy, func() { a.confirmResetCommitAuthor(commit) })
			item(sub, tr("Add co-author"), busy, func() { a.openCommitAttributeForm(commit, commitAttributeCoAuthor) })
			keyed(item(sub, tr("Drop commit"), busy, func() { a.confirmDropCommit(commit) }), 0, ui.KeyD)
			sub.Separator()
			keyed(item(sub, tr("Amend with staged changes"), busy, func() { a.confirmAmendCommit(commit) }), ui.Shift, ui.KeyA)
			item(sub, tr("Create fixup commit from staged changes"), busy, func() { a.confirmCreateFixupCommit(commit) })
			item(sub, tr("Apply fixups from this commit through HEAD"), busy, func() { a.confirmApplyFixupCommits(commit) })
			sub.Separator()
			keyed(item(sub, tr("Squash into older commit"), busy, func() { a.confirmCombineCommit(commit, repository.CombineSquash) }), 0, ui.KeyS)
			keyed(item(sub, tr("Fixup into older commit"), busy, func() { a.confirmCombineCommit(commit, repository.CombineFixup) }), 0, ui.KeyF)
			sub.Separator()
			keyed(item(sub, tr("Move commit toward HEAD"), busy, func() { a.confirmMoveCommit(commit, repository.MoveCommitNewer) }), ui.Ctrl, ui.KeyK)
			keyed(item(sub, tr("Move commit toward older history"), busy, func() { a.confirmMoveCommit(commit, repository.MoveCommitOlder) }), ui.Ctrl, ui.KeyJ)
		})
	}
	// Git's checkout, branch, worktree, bisect and cherry-pick have no place
	// in a jj repository, so they are left out instead of greyed.
	jj := a.jjMode()
	if !jj {
		item(m, tr("Checkout to this commit (detached)"), busy || !canMutate, func() { a.confirmCheckoutCommit(commit) })
		item(m, tr("Checkout as a new branch"), busy || !canMutate, func() { a.checkoutCommitAsBranch(commit) })
	}
	if historyEditable {
		m.Submenu(tr("Reset"), func(sub *ui.Menu) {
			if a.canUndoLatestCommit(commit) {
				item(sub, tr("Undo latest commit and keep changes staged"), busy, func() { a.confirmUndoLatestCommit(commit, repository.ResetSoft) })
				item(sub, tr("Undo latest commit and keep changes unstaged"), busy, func() { a.confirmUndoLatestCommit(commit, repository.ResetMixed) })
				sub.Separator()
			}
			item(sub, tr("Soft reset to this commit"), busy, func() { a.confirmResetCommit(commit, repository.ResetSoft) })
			item(sub, tr("Mixed reset to this commit"), busy, func() { a.confirmResetCommit(commit, repository.ResetMixed) })
			item(sub, tr("Hard reset to this commit"), busy, func() { a.confirmResetCommit(commit, repository.ResetHard) })
		})
	}
	if !jj {
		m.Separator()
	}
	m.Submenu(tr("Create"), func(sub *ui.Menu) {
		item(sub, tr("Create a tag here"), busy || !a.canFetchAndTag(), func() { a.openCommitTagForm(commit) })
		if !jj {
			item(sub, tr("Create a branch here"), busy || !canMutate, func() { a.openCommitBranchForm(commit) })
			item(sub, tr("Create worktree here"), busy || !canMutate, func() { a.beginWorktreeAtCommit(commit) })
		}
		item(sub, tr("Export as mailbox patch"), busy, func() { a.openExportPatchForm([]repository.Commit{commit}) })
	})
	if !jj {
		m.Submenu(tr("Bisect"), func(sub *ui.Menu) {
			if a.snapshot.Bisect != nil && a.snapshot.Bisect.Active {
				item(sub, tr("Mark commit good (bisect)"), busy, func() { a.confirmBisectMark("good", commit.Hash) })
				keyed(item(sub, tr("Mark commit bad (bisect)"), busy, func() { a.confirmBisectMark("bad", commit.Hash) }), 0, ui.KeyB)
				keyed(item(sub, tr("Skip commit (bisect)"), busy, func() { a.confirmBisectMark("skip", commit.Hash) }), 0, ui.KeyK)
			} else {
				keyed(item(sub, tr("Start bisect from this commit"), busy || !canMutate, func() { a.openBisectStartForm(commit) }), 0, ui.KeyB)
			}
		})
		m.Separator()
		item(m, tr("Cherry-pick onto current branch"), busy || !canMutate, func() { a.confirmCommitActionFor(commit, false) })
		item(m, tr("Revert commit"), busy || !canMutate, func() { a.confirmCommitActionFor(commit, true) })
		m.Separator()
	}
	m.Submenu(tr("Compare"), func(sub *ui.Menu) {
		keyed(item(sub, tr("Compare commit with HEAD"), a.session == nil, func() { a.compareCommit(commit, false) }), 0, ui.KeyH)
		keyed(item(sub, tr("Compare first parent with commit"), a.session == nil || len(commit.Parents) == 0,
			func() { a.compareCommit(commit, true) }), ui.Shift, ui.KeyH)
	})
}

// canUndoLatestCommit limits single-commit undo to the current branch tip.
// General reset actions remain available for intentionally rewinding further.
func (a *app) canUndoLatestCommit(commit repository.Commit) bool {
	if a.snapshot.Operation != "" || a.snapshot.HeadHash == "" ||
		a.snapshot.HeadHash != commit.Hash || len(commit.Parents) == 0 {
		return false
	}
	for _, branch := range a.snapshot.Branches {
		if branch.Head {
			return !branch.DetachedHead
		}
	}
	return false
}

// confirmUndoLatestCommit removes only HEAD, leaving its changes in the index
// or working tree. Existing conflicts need user resolution before any reset.
func (a *app) confirmUndoLatestCommit(commit repository.Commit, mode repository.ResetMode) {
	if a.actionBusy || a.session == nil || !a.canUndoLatestCommit(commit) ||
		(mode != repository.ResetSoft && mode != repository.ResetMixed) {
		return
	}
	for _, file := range a.snapshot.Files {
		if file.HasMergeConflicts {
			a.notify("error", "Cannot undo the latest commit", tr("Resolve the current merge conflicts in Changes, then try again."))
			return
		}
	}
	detail := "Only this commit is removed; its changes stay staged."
	success := trf("Undid %s; changes are staged", commit.ShortHash)
	if mode == repository.ResetMixed {
		detail = "Only this commit is removed; its changes stay unstaged in Changes."
		success = trf("Undid %s; changes are unstaged", commit.ShortHash)
	}
	branch := a.snapshot.Branch
	a.askConfirm(confirmRequest{
		title:        "Undo Latest Commit",
		message:      trf("Undo only %s and keep its changes?", commit.ShortHash),
		detail:       commit.Subject + "\n\n" + tr(detail),
		confirmLabel: "Undo commit",
		run: func() {
			a.beginRepositoryActionMessage(success, "", func(ctx context.Context, session repository.Session) error {
				return requireHistorySession(session).UndoLatestCommit(ctx, branch, commit, mode)
			}, nil)
		},
	})
}

// confirmResetCommit asks before moving the branch, spelling out what the
// selected mode keeps in the index and working tree.
func (a *app) confirmResetCommit(commit repository.Commit, mode repository.ResetMode) {
	if a.actionBusy || a.session == nil {
		return
	}
	title := "Soft Reset"
	message := trf("Move %s to %s?", a.snapshot.Branch, commit.ShortHash)
	detail := "The commits after it are dropped, and their changes stay staged."
	button := "Soft reset"
	actionMessage := trf("Soft reset to %s", commit.ShortHash)
	destructive := false
	switch mode {
	case repository.ResetMixed:
		title = "Mixed Reset"
		detail = "The commits after it are dropped, and their changes stay in the working tree unstaged."
		button = "Mixed reset"
		actionMessage = trf("Mixed reset to %s", commit.ShortHash)
	case repository.ResetHard:
		title = "Hard Reset"
		message = trf("Move %s to %s and discard every change?", a.snapshot.Branch, commit.ShortHash)
		detail = "The commits after it, the staged changes, and the working tree changes are lost."
		button = "Hard reset"
		actionMessage = trf("Hard reset to %s", commit.ShortHash)
		destructive = true
	}
	a.askConfirm(confirmRequest{
		title:        title,
		message:      message,
		detail:       commit.Subject + "\n\n" + detail,
		confirmLabel: button,
		destructive:  destructive,
		run: func() {
			a.beginRepositoryActionMessage(actionMessage, "",
				func(ctx context.Context, session repository.Session) error {
					return requireHistorySession(session).ResetToCommit(ctx, commit, mode)
				}, nil)
		},
	})
}

// confirmCheckoutCommit makes the detached-HEAD consequence explicit before
// checking out a historical or reflog commit.
func (a *app) confirmCheckoutCommit(commit repository.Commit) {
	if a.actionBusy || a.session == nil {
		return
	}
	if a.warnUncommittedChanges(commit) {
		return
	}
	a.askConfirm(confirmRequest{
		title:        "Checkout Commit",
		message:      trf("Check out %s in detached HEAD mode?", commit.ShortHash),
		detail:       commit.Subject + "\n\nCreate a branch afterward to keep commits made from this point.",
		confirmLabel: "Checkout commit",
		run: func() {
			a.beginRepositoryActionMessage(trf("Checked out %s", commit.ShortHash), "",
				func(ctx context.Context, session repository.Session) error {
					return requireHistorySession(session).CheckoutCommit(ctx, commit)
				}, nil)
		},
	})
}

// warnUncommittedChanges stops a checkout of commit while the working tree has
// changes: they would be carried along or block it, and a detached HEAD is no
// place to leave work half done. It says so before anything moves, offers the
// way to the changes, and reports whether it did.
func (a *app) warnUncommittedChanges(commit repository.Commit) bool {
	changed := len(a.snapshot.Files)
	if changed == 0 {
		return false
	}
	a.askConfirm(confirmRequest{
		title:        "Uncommitted Changes",
		message:      trf("You have %d changed files.", changed),
		detail:       trf("Commit or stash them first, then come back and check out %s.", commit.ShortHash),
		confirmLabel: "Show changes",
		warning:      true,
		run:          func() { a.setWorkspaceTab(sectionChanges) },
	})
	return true
}

// checkoutCommitAsBranch goes to commit on a branch of its own, so HEAD is not
// detached: the name is asked for in the new-branch form, which creates the
// branch at the commit and checks it out.
func (a *app) checkoutCommitAsBranch(commit repository.Commit) {
	if a.actionBusy || a.session == nil || a.warnUncommittedChanges(commit) {
		return
	}
	a.openBranchForm(commit.Hash)
}

// openCommitTagForm asks for a tag name for commit, then creates the tag.
func (a *app) openCommitTagForm(commit repository.Commit) {
	if a.actionBusy || a.session == nil {
		return
	}
	a.commitTagCommit = commit
	a.commitTagName = ""
	a.commitTagMessage = ""
	a.commitTagAnnotated = false
	a.showCommitTagForm = true
}

func (a *app) beginCommitTag() {
	name := strings.TrimSpace(a.commitTagName)
	if name == "" || (a.commitTagAnnotated && strings.TrimSpace(a.commitTagMessage) == "") {
		return
	}
	commit := a.commitTagCommit
	annotated := a.commitTagAnnotated
	message := strings.TrimSpace(a.commitTagMessage)
	// The form is the decision, and a tag is removed with one click.
	a.beginRepositoryActionMessage(trf("Tagged %s as %s", commit.ShortHash, name), "",
		func(ctx context.Context, session repository.Session) error {
			return session.CreateTag(ctx, name, commit.Hash, message, annotated)
		}, func() {
			a.showCommitTagForm = false
			a.commitTagName = ""
			a.commitTagMessage = ""
			a.wantTag = name
			a.chooseWantedTag()
		})
}

// openCommitBranchForm asks for a branch name to start at commit.
func (a *app) openCommitBranchForm(commit repository.Commit) {
	if a.actionBusy || a.session == nil {
		return
	}
	a.commitBranchCommit = commit
	a.commitBranchName = ""
	a.showCommitBranchForm = true
}

// beginCommitBranch creates the branch at the commit and checks it out, as
// "create a branch from here" does in Git clients.
func (a *app) beginCommitBranch() {
	name := strings.TrimSpace(a.commitBranchName)
	if name == "" {
		return
	}
	commit := a.commitBranchCommit
	a.askConfirm(confirmRequest{
		title:        "Create Branch",
		message:      trf("Create branch %s at %s and check it out?", name, commit.ShortHash),
		detail:       "The working tree switches to the new branch.",
		confirmLabel: "Create branch",
		run: func() {
			a.beginRepositoryActionMessage(trf("Checked out new branch %s", name), "",
				func(ctx context.Context, session repository.Session) error {
					if err := requireBranchRemoteSession(session).CreateBranch(ctx, name, commit.Hash); err != nil {
						return err
					}
					return requireBranchRemoteSession(session).CheckoutBranch(ctx, name)
				}, func() {
					a.showCommitBranchForm = false
					a.commitBranchName = ""
					a.selectedBranch = selectedBranchIndex(a.snapshot.Branches, name)
					a.syncBranchRow()
				})
		},
	})
}

// commitActionModals draws the small name forms the commit actions open, over
// the workspace.
func (a *app) commitActionModals() {
	a.commitAttributeModal()
	a.commitRewordModal()
	// The question a form's submit asked is drawn over the workspace instead
	// of the form, so the two overlays never compete for the click that
	// answers it; cancelling brings the form back as it was.
	shown := func(open func() bool) func() bool {
		return func() bool { return a.confirm == nil && !a.commitAttribute.open && !a.showCommitRewordForm && open() }
	}
	closeForms := func() { a.showCommitTagForm, a.showCommitBranchForm = false, false }
	dialog := func(open func() bool, body func()) {
		modalOverlay(shown(open), func() {
			back := modalBackdrop()
			modalEnter(back)
			a.registerTerminalModalShortcuts(back)
			back.OverlayShortcut(0, ui.KeyEscape, handler(closeForms))
			back.Children(func() {
				panel := ui.Column().Role(ui.RoleDialog).Style(s.Width(480), s.MaxWidth(s.Percent(92)),
					s.Padding(20), s.Gap(12), s.Background(s.Palette.Background), s.BorderWidth(1),
					s.BorderColor(s.Palette.Border), themed(func(t *ui.Theme) s.Attr { return s.Radius(t.Radius + 4) }))
				panel.OnPressOutside(handler(closeForms))
				panel.Children(body)
			})
		})
	}
	header := func(icon *ui.SVG, title, at string, commit repository.Commit, closeLabel string) {
		ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
			ui.Icon(icon).Style(s.FontSize(18), s.TextColor(s.Palette.Accent))
			ui.Column().Style(s.Gap(1), s.Grow(1), s.MinWidth(0)).Children(func() {
				ui.Text(tr(title)).Style(s.FontSize(17), s.FontWeight(s.Bold))
				ui.Text(trf(at, commit.ShortHash, commitSubject(commit))).Tooltip(commit.Subject).
					Style(s.TextColor(s.Palette.TextMuted), smallText(1), s.SingleLine(true))
			})
			iconButton(closeLabel, "Escape", closeIcon, nil, closeForms)
		})
	}
	busy := func() bool { return a.actionBusy }
	buttons := func(label string, invalid func() bool, run func()) {
		ui.Row().Style(s.Justify(s.End), s.Gap(8)).Children(func() {
			dialogSecondaryButton(tr("Cancel")).Disabled(liveBool(busy)).OnClick(handler(closeForms))
			navPrimaryButton(tr(label)).Disabled(liveBool(func() bool { return busy() || invalid() })).OnClick(handler(run))
		})
	}
	dialog(func() bool { return a.showCommitTagForm }, func() {
		header(tagsIcon, "Create a tag", "at %s · %s", a.commitTagCommit, "Close the tag form")
		name := ui.TextInput(bind(&a.commitTagName)).Placeholder(tr("v1.2.0"))
		recordedField(name.Element).Label(tr("Tag name")).AutoFocus()
		name.OnSubmit(handler(a.beginCommitTag))
		recordedInput(ui.Checkbox(bind(&a.commitTagAnnotated), tr("Annotated tag")))
		ui.Show(live(func() bool { return a.commitTagAnnotated }), func() {
			message := ui.TextInput(bind(&a.commitTagMessage))
			recordedField(message.Element).Label(tr("Tag message"))
			message.OnSubmit(handler(a.beginCommitTag))
		})
		buttons("Create tag", func() bool {
			return strings.TrimSpace(a.commitTagName) == "" ||
				(a.commitTagAnnotated && strings.TrimSpace(a.commitTagMessage) == "")
		}, a.beginCommitTag)
	})
	dialog(func() bool { return !a.showCommitTagForm && a.showCommitBranchForm }, func() {
		header(branchIcon, "Create a branch here", "start at %s · %s", a.commitBranchCommit, "Close the branch form")
		name := ui.TextInput(bind(&a.commitBranchName)).Placeholder(tr("feature/my-work"))
		recordedField(name.Element).Label(tr("Branch name")).AutoFocus()
		name.OnSubmit(handler(a.beginCommitBranch))
		ui.Text(tr("The branch is created at this commit and checked out.")).
			Style(s.TextColor(s.Palette.TextMuted), smallText(1))
		buttons("Create and checkout", func() bool { return strings.TrimSpace(a.commitBranchName) == "" }, a.beginCommitBranch)
	})
}
