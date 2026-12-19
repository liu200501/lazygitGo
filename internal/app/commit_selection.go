package app

import (
	"context"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

// Batch selection belongs to one list: History and the Graph show the same
// commits and share it, and the Branches page has one for each branch.
func (a *app) commitBatchScope() string {
	switch a.workspaceTab {
	case sectionBranches:
		return "branch:" + a.branchCommitsBranch
	case sectionReflog:
		return "reflog"
	}
	return ""
}

// checkoutName names what a cherry-pick or a revert changes: the checked-out
// branch, or HEAD while it is detached.
func (a *app) checkoutName() string {
	if a.snapshot.Branch != "" {
		return a.snapshot.Branch
	}
	return "HEAD"
}

// batchCommits are the commits of the list the page shows.
func (a *app) batchCommits() []repository.Commit {
	switch a.workspaceTab {
	case sectionBranches:
		return a.branchCommits
	case sectionReflog:
		// The reflog visits a commit more than once; it is one choice.
		var commits []repository.Commit
		seen := map[string]bool{}
		for _, source := range a.visibleReflog() {
			if entry := a.snapshot.Reflog[source]; !seen[entry.Hash] {
				seen[entry.Hash] = true
				commits = append(commits, entry)
			}
		}
		return commits
	}
	return a.visibleCommits()
}

func (a *app) batchList() *listState {
	switch a.workspaceTab {
	case sectionBranches:
		return &a.branchCommitList
	case sectionReflog:
		return &a.reflogList
	}
	return &a.commitList
}

// commitSelecting reports batch mode on the list the page shows.
func (a *app) commitSelecting() bool {
	return a.commitSelectionMode && a.commitSelectionScope == a.commitBatchScope()
}

// startCommitSelection turns batch mode on for the list the page shows,
// leaving behind what was checked on another.
func (a *app) startCommitSelection() {
	if scope := a.commitBatchScope(); a.commitSelectionScope != scope {
		a.commitSelectionScope, a.commitSelection = scope, nil
	}
	a.commitSelectionMode = true
}

// batchCanRewrite reports whether the chosen commits are of the checked-out
// branch, the only ones an action may rewrite.
func (a *app) batchCanRewrite() bool {
	switch a.workspaceTab {
	case sectionBranches:
		return a.branchCommitsBranch == a.snapshot.Branch
	case sectionReflog:
		return false
	}
	return true
}

func (a *app) selectedCommitsForBatch() []repository.Commit {
	if !a.commitSelecting() {
		return nil
	}
	var selected []repository.Commit
	for _, commit := range a.batchCommits() {
		if a.commitSelection[commit.Hash] {
			selected = append(selected, commit)
		}
	}
	return selected
}

// commitListElement is the commit list History and the Graph share.
func (a *app) commitListElement(row func(repository.Commit, ui.ListRow)) {
	a.selectableCommitList(&a.commitList, a.visibleCommits, row)
}

// selectableCommitList is a list of commits that batch selection works on. Its
// highlight stays on the commit looked at, the checked ones being tinted (see
// checkedTint). Batch rows get visible breathing room; ordinary history keeps
// its original compact layout.
func (a *app) selectableCommitList(state *listState, items func() []repository.Commit, row func(repository.Commit, ui.ListRow)) {
	ui.DynamicOn(live(a.commitSelecting), func(batch bool) {
		list := a.keyboardList(state, items, commitRowKey,
			func(item repository.Commit, r ui.ListRow) { row(item, r) })
		list.Style(s.Grow(1), s.MinHeight(0))
		if batch {
			list.Style(s.Gap(4))
		}
	})
}

// commitRowIdentity is what a commit row shows that can change.
type commitRowIdentity struct{ hash, subject, author, tags string }

func commitRowKey(commit repository.Commit) commitRowIdentity {
	return commitRowIdentity{commit.Hash, commit.Subject, commit.AuthorName, strings.Join(commit.Tags(), "\n")}
}

// cancelCommitSelection leaves batch mode and discards every checked commit;
// the independent commit-detail cursor stays where it is.
func (a *app) cancelCommitSelection() {
	a.batchList().keepPlace()
	a.commitSelectionMode = false
	a.commitSelection = nil
}

// commitSelectionModeButton reveals the commit checkboxes only while batch
// selection is wanted. Leaving the mode also clears its selection, so hidden
// commits can never be acted on accidentally.
func (a *app) commitSelectionModeButton() {
	batchModeButton("Select multiple commits", "Show or hide commit selection checkboxes", a.commitSelecting,
		func() bool { return a.actionBusy }, func() {
			if a.commitSelecting() {
				a.cancelCommitSelection()
			} else {
				a.batchList().keepPlace()
				a.startCommitSelection()
			}
		})
}

// batchModeButton turns a list's checkboxes on and off.
func batchModeButton(label, tooltip string, mode, busy func() bool, toggle func()) {
	on := liveBool(mode)
	button := navButton("").Label(tr(label)).Tooltip(tr(tooltip)).Disabled(liveBool(busy))
	button.Style(s.Padding(3, 5), restyled(func(t *ui.Theme) s.Attr {
		if on() {
			return s.Background(t.Accent.Alpha(0.14))
		}
		return s.Hover(s.Background(t.SurfaceHover))
	}))
	button.OnClick(handler(toggle))
	button.Children(func() {
		// While the mode is on, the button leaves it: an X says so.
		ui.DynamicOn(on, func(active bool) {
			if active {
				ui.Icon(closeIcon).Style(s.FontSize(13), s.TextColor(s.Palette.Accent))
				return
			}
			ui.Icon(selectCommitsIcon).Style(s.FontSize(13))
		})
	})
}

func (a *app) commitSelectionCheckbox(commit repository.Commit) {
	ui.Show(live(a.commitSelecting), func() {
		checked := bindFunc(func() bool { return a.commitSelection[commit.Hash] }, func(on bool) {
			if a.commitSelection[commit.Hash] != on {
				a.toggleCommitForBatch(commit)
			}
		})
		recordedInput(ui.Checkbox(checked, "")).Label(tr("Select commit for batch actions")).
			Disabled(liveBool(func() bool { return a.actionBusy }))
	})
}

// toggleCommitForBatch also enters selection mode for the context menu and
// Ctrl+Space, keeping those alternatives usable without the toolbar button.
func (a *app) toggleCommitForBatch(commit repository.Commit) {
	a.startCommitSelection()
	if a.commitSelection == nil {
		a.commitSelection = map[string]bool{}
	}
	a.commitSelection[commit.Hash] = !a.commitSelection[commit.Hash]
}

func (a *app) commitSelectionBar() {
	ui.Show(live(a.commitSelecting), func() {
		count := func() int { return len(a.selectedCommitsForBatch()) }
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).Children(func() {
			ui.Text(live(func() string { return trf("%d selected", count()) })).Style(s.SingleLine(true), s.Grow(1))
			services := currentServices()
			batch := compactTextButton(navButton(tr("Batch actions")))
			batch.PopoverMenuButton(func(m *ui.Menu) { a.commitBatchMenu(m, services) })
			keepStopArrows(batch)
			batch.Disabled(liveBool(func() bool { return a.actionBusy || count() == 0 }))
			iconButton("Clear selection", "Exit batch selection and clear every selected commit", closeIcon,
				func() bool { return a.actionBusy }, a.cancelCommitSelection)
		})
	})
}

func (a *app) commitBatchMenu(m *ui.Menu, services uiServices) {
	selected := a.selectedCommitsForBatch()
	if len(selected) == 0 {
		return
	}
	jj := a.jjMode()
	if !jj {
		m.Item(tr("Cherry-pick onto current branch")).Disabled(a.actionBusy).OnClick(handler(func() {
			a.confirmBatchCommits("", true)
		}))
	}
	m.Item(tr("Export as mailbox patches")).Disabled(a.actionBusy).OnClick(handler(func() {
		a.openExportPatchForm(selected)
	}))
	if !jj {
		m.Item(tr("Revert on current branch")).Disabled(a.actionBusy).OnClick(handler(func() {
			a.confirmRevertSelectedCommits()
		}))
	} else if a.workspaceTab != sectionReflog {
		m.Item(tr("Parallelize")).Disabled(a.actionBusy || len(selected) < 2).OnClick(handler(func() {
			action := repository.JJAction{Kind: repository.JJParallelize}
			for _, commit := range selected {
				action.Revisions = append(action.Revisions, commit.Hash)
			}
			a.offerJJAction("Parallelize", trf("%d changes", len(selected)), action)
			// The rewritten changes get new hashes, so the checks go.
			if request := a.confirm; request != nil {
				run := request.run
				request.run = func() {
					a.commitSelection = nil
					run()
				}
			}
		}))
	}
	m.Separator()
	m.Item(tr("Copy commit hashes")).OnClick(handler(func() {
		hashes := make([]string, 0, len(selected))
		for _, commit := range selected {
			hashes = append(hashes, commit.Hash)
		}
		a.notifyCopied(services, "commit hashes", strings.Join(hashes, "\n"))
	}))
	m.Item(tr("Copy as a list")).OnClick(handler(func() {
		lines := make([]string, 0, len(selected))
		for _, commit := range selected {
			lines = append(lines, commit.ShortHash+" "+commit.Subject)
		}
		a.notifyCopied(services, "commit list", strings.Join(lines, "\n"))
	}))
	m.Item(tr("Create tags")).Disabled(a.actionBusy).OnClick(handler(func() {
		a.openBatchCommitAttributeForm(commitAttributeTagPrefix)
	}))
	// The reflog's entries are places the branch has been, not a run of its
	// commits to rewrite.
	// jj rewrites history with its own actions, not Git's.
	if a.workspaceTab == sectionReflog || jj {
		return
	}
	m.Separator()
	// Another branch's commits may be copied, not rewritten.
	rewrite := a.batchCanRewrite()
	m.Item(tr("Add co-author")).Disabled(a.actionBusy || !rewrite).OnClick(handler(func() {
		a.openBatchCommitAttributeForm(commitAttributeCoAuthor)
	}))
	m.Item(tr("Change author")).Disabled(a.actionBusy || !rewrite).OnClick(handler(func() {
		a.openBatchCommitAttributeForm(commitAttributeAuthor)
	}))
	m.Item(tr("Reset author")).Disabled(a.actionBusy || !rewrite).OnClick(handler(func() {
		a.confirmResetBatchCommitAuthor()
	}))
	m.Separator()
	for _, entry := range []struct {
		label  string
		action repository.CommitRangeAction
	}{
		{"Squash", repository.RangeSquash},
		{"Fixup", repository.RangeFixup},
		{"Move toward HEAD", repository.RangeMoveNewer},
		{"Move toward older history", repository.RangeMoveOlder},
		{"Drop", repository.RangeDrop},
	} {
		m.Item(tr(entry.label)).Disabled(a.actionBusy || !rewrite || len(selected) < 2).OnClick(handler(func() {
			a.confirmBatchCommits(entry.action, false)
		}))
	}
}

// confirmRevertSelectedCommits adds one commit that undoes each selected
// commit, newest first, so a later change is not reverted onto its base.
func (a *app) confirmRevertSelectedCommits() {
	selected := a.selectedCommitsForBatch()
	if a.actionBusy || a.session == nil || len(selected) == 0 {
		return
	}
	lines := make([]string, 0, len(selected))
	for _, commit := range selected {
		lines = append(lines, commit.ShortHash+" "+commit.Subject)
	}
	a.askConfirm(confirmRequest{
		title: "Revert Selected Commits", message: trf("Revert %d selected commits on %s?", len(selected), a.checkoutName()),
		detail:       strings.Join(lines, "\n") + "\n\n" + tr("A new commit undoes each one, newest first. If a conflict occurs, resolve it and continue, or abort the operation."),
		confirmLabel: "Revert",
		run: func() {
			a.beginRepositoryActionMessage(trf("Reverted %d commits", len(selected)), "", func(ctx context.Context, s repository.Session) error {
				return requireHistorySession(s).RevertCommits(ctx, selected)
			}, func() { a.commitSelection = nil })
		},
	})
}

func (a *app) confirmBatchCommits(action repository.CommitRangeAction, cherry bool) {
	if a.actionBusy || a.session == nil {
		return
	}
	selected := a.selectedCommitsForBatch()
	if len(selected) == 0 {
		return
	}
	lines := make([]string, 0, len(selected))
	for _, commit := range selected {
		lines = append(lines, commit.ShortHash+" "+commit.Subject)
	}
	label := "Cherry-pick"
	if !cherry {
		label = map[repository.CommitRangeAction]string{
			repository.RangeSquash:    "Squash",
			repository.RangeFixup:     "Fixup",
			repository.RangeDrop:      "Drop",
			repository.RangeMoveNewer: "Move toward HEAD",
			repository.RangeMoveOlder: "Move toward older history",
		}[action]
	}
	detail := tr("Rewriting requires consecutive commits on the current branch. Squash and fixup keep the oldest selected commit; fixup keeps only its message. Later commits receive new hashes.")
	if cherry {
		detail = tr("Commits are applied oldest first. If a conflict occurs, resolve it and continue, or abort the operation.")
	}
	// Say which branch the action changes.
	title, button := "Batch Commit Action", "Apply"
	message := trf("Apply this action to %d selected commits on %s?", len(selected), a.checkoutName())
	if cherry {
		title, button = "Cherry-pick Commit", "Cherry-pick"
		message = trf("Cherry-pick %d commits onto %s?", len(selected), a.checkoutName())
	}
	a.askConfirm(confirmRequest{
		title: title, message: message,
		detail:       tr(label) + "\n" + strings.Join(lines, "\n") + "\n\n" + detail,
		confirmLabel: button, destructive: !cherry,
		run: func() {
			a.beginRepositoryActionMessage(tr("Applied batch commit action"), "", func(ctx context.Context, s repository.Session) error {
				if cherry {
					return requireHistorySession(s).CherryPickCommits(ctx, selected)
				}
				return requireHistorySession(s).EditCommitRange(ctx, selected, action)
			}, func() { a.commitSelection = nil })
		},
	})
}

func (a *app) confirmForcePushWithLease() {
	if a.actionBusy || a.session == nil || a.snapshot.Branch == "" {
		return
	}
	// The dialog shows what a force push would remove.
	if a.pushReviewAvailable() {
		a.openPushReview(false)
		return
	}
	branch := a.snapshot.Branch
	a.askConfirm(confirmRequest{
		title: "Force Push with Lease", message: trf("Force-push %s with a lease?", branch),
		detail:       tr("This replaces published branch history. Git refuses if the remote branch differs from your remote-tracking reference. Review fetched changes before confirming."),
		confirmLabel: "Force push with lease", destructive: true,
		run: func() {
			a.beginRepositoryActionMessage(tr("Force-pushed the branch with a lease"), "", func(ctx context.Context, s repository.Session) error {
				return requireBranchRemoteSession(s).ForcePushWithLease(ctx)
			}, nil)
		},
	})
}

func (a *app) toggleSelectedCommitForBatch() {
	if a.actionBusy {
		return
	}
	if commit, ok := a.selectedVisibleCommit(); ok {
		a.toggleCommitForBatch(commit)
	}
}
