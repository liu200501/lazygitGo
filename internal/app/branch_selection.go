package app

import (
	"context"
	"fmt"
	s "github.com/egoist/mygo/style"
	"slices"
	"strings"

	"github.com/egoist/mygo/ui"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

// Batch selection on the Branches page: checkboxes on the local and remote
// rows, a bar that counts what is chosen, and delete actions over the set.
// Every deletion asks first and names the branches it will remove.

// selectedLocalBranches are the checked local branches, in list order.
func (a *app) selectedLocalBranches() []repository.Branch {
	if !a.canMutateGitWorkspace() || !a.branchSelectionMode {
		return nil
	}
	var selected []repository.Branch
	for _, branch := range a.snapshot.Branches {
		if a.branchSelection[branch.Name] {
			selected = append(selected, branch)
		}
	}
	return selected
}

// selectedRemoteBranches are the checked remote branches, in list order.
func (a *app) selectedRemoteBranches() []remoteBranchEntry {
	if !a.canMutateGitWorkspace() || !a.branchSelectionMode {
		return nil
	}
	var selected []remoteBranchEntry
	for _, remote := range a.snapshot.Remotes {
		for _, branch := range remote.Branches {
			entry := remoteBranchEntry{remote: remote, branch: branch}
			if branch.Name != "HEAD" && a.remoteBranchSelection[entry.ref()] {
				selected = append(selected, entry)
			}
		}
	}
	return selected
}

func (a *app) branchSelectionCount() int {
	return len(a.selectedLocalBranches()) + len(a.selectedRemoteBranches())
}

// cancelBranchSelection leaves batch mode and forgets every checked branch.
func (a *app) cancelBranchSelection() {
	a.branchSelectionMode = false
	a.branchSelection = nil
	a.remoteBranchSelection = nil
}

// toggleBranchForBatch also enters batch mode, so the context menu works
// without the toolbar button.
func (a *app) toggleBranchForBatch(name string) {
	a.branchSelectionMode = true
	if a.branchSelection == nil {
		a.branchSelection = map[string]bool{}
	}
	a.branchSelection[name] = !a.branchSelection[name]
}

func (a *app) toggleRemoteBranchForBatch(ref string) {
	a.branchSelectionMode = true
	if a.remoteBranchSelection == nil {
		a.remoteBranchSelection = map[string]bool{}
	}
	a.remoteBranchSelection[ref] = !a.remoteBranchSelection[ref]
}

// branchSelectionModeButton shows or hides the checkboxes. Hiding them also
// clears the selection, so a branch that cannot be seen is never acted on.
func (a *app) branchSelectionModeButton() {
	on := func() bool { return a.branchSelectionMode }
	button := navButton("").Label(tr("Select multiple branches")).Tooltip(tr("Show or hide branch selection checkboxes")).
		Disabled(liveBool(func() bool { return a.actionBusy }))
	button.Style(iconButtonSize(), iconFrame(), classicBevel(true), restyled(func(t *ui.Theme) s.Attr {
		if on() {
			return s.Background(t.Accent.Alpha(0.14))
		}
		return s.Hover(s.Background(t.SurfaceHover))
	}))
	button.OnClick(handler(a.toggleBranchSelectionMode))
	button.Children(func() {
		// While the mode is on, the button leaves it: an X says so.
		ui.Show(live(on), func() {
			ui.Icon(closeIcon).Style(s.FontSize(13), s.TextColor(s.Palette.Accent))
		}, func() {
			ui.Icon(selectCommitsIcon).Style(s.FontSize(13))
		})
	})
}

func (a *app) branchSelectionCheckbox(selected func() bool, toggle func()) {
	if !a.canMutateGitWorkspace() || !a.branchSelectionMode {
		return
	}
	checked := bindFunc(selected, func(bool) { toggle() })
	recordedInput(ui.Checkbox(checked, "")).Label(tr("Select branch for batch actions")).
		Disabled(liveBool(func() bool { return a.actionBusy }))
}

// branchSelectionBar counts the chosen branches and offers the batch actions.
func (a *app) branchSelectionBar() {
	ui.Show(live(func() bool { return a.branchSelectionMode }), func() {
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(4)).Children(func() {
			ui.Text(live(func() string { return trf("%d selected", a.branchSelectionCount()) })).Style(s.SingleLine(true), s.Grow(1))
			batch := compactTextButton(navButton(tr("Batch actions")))
			batch.PopoverMenuButton(safeEvent(a.branchBatchMenu))
			keepStopArrows(batch)
			batch.Disabled(liveBool(func() bool { return a.actionBusy || a.branchSelectionCount() == 0 }))
			iconButton("Clear selection", "Exit batch selection and clear every selected branch", closeIcon,
				func() bool { return a.actionBusy }, a.cancelBranchSelection)
		})
	})
}

func (a *app) branchBatchMenu(m *ui.Menu) {
	services := currentServices()
	chosen := a.selectedLocalBranches()
	local, remote := a.deletableSelectedBranches(), a.selectedRemoteBranches()
	names := make([]string, 0, len(chosen))
	unpinned := 0
	for _, branch := range chosen {
		if branch.DetachedHead {
			continue
		}
		names = append(names, branch.Name)
		if !a.branchPinned(branch.Name) {
			unpinned++
		}
	}
	m.Item(tr("Push branches")).Disabled(a.actionBusy || len(names) == 0 || len(a.snapshot.Remotes) == 0).OnClick(handler(func() {
		a.confirmPushBranches(names)
	}))
	m.Item(tr("Copy branch names")).OnClick(handler(func() {
		all := slices.Clone(names)
		for _, entry := range remote {
			all = append(all, entry.ref())
		}
		a.notifyCopied(services, "branch names", strings.Join(all, "\n"))
	}))
	pin := tr("Pin to top")
	if unpinned == 0 && len(names) > 0 {
		pin = tr("Unpin")
	}
	m.Item(pin).Disabled(len(names) == 0).OnClick(handler(func() { a.setBranchesPinned(names, unpinned > 0) }))
	m.Separator()
	m.Item(tr("Delete branches")).Disabled(a.actionBusy || len(local) == 0).OnClick(handler(func() {
		a.confirmDeleteSelectedBranches(false)
	}))
	m.Item(tr("Force delete branches")).Disabled(a.actionBusy || len(local) == 0).OnClick(handler(func() {
		a.confirmDeleteSelectedBranches(true)
	}))
	m.Separator()
	m.Item(tr("Delete remote branches")).Disabled(a.actionBusy || len(remote) == 0).OnClick(handler(func() {
		a.confirmDeleteSelectedRemoteBranches()
	}))
}

// deletableSelectedBranches are the checked local branches except the
// checked-out one, which Git will not delete.
func (a *app) deletableSelectedBranches() []repository.Branch {
	var out []repository.Branch
	for _, branch := range a.selectedLocalBranches() {
		if !branch.Head {
			out = append(out, branch)
		}
	}
	return out
}

// branchNameList names what a confirmation is about, without letting a long
// selection grow the dialog without bound.
func branchNameList(names []string) string {
	const shown = 12
	if len(names) <= shown {
		return strings.Join(names, "\n")
	}
	return strings.Join(names[:shown], "\n") + "\n" + trf("… and %d more", len(names)-shown)
}

func (a *app) confirmDeleteSelectedBranches(force bool) {
	branches := a.deletableSelectedBranches()
	if len(branches) == 0 || a.actionBusy || a.session == nil {
		return
	}
	names := make([]string, 0, len(branches))
	for _, branch := range branches {
		names = append(names, branch.Name)
	}
	skippedCurrent := len(a.selectedLocalBranches()) != len(branches)
	title, label := "Delete Branches", "Delete"
	message := trf("Delete %d branch%s?", len(names), pluralS(len(names)))
	note := "Branches that are not fully merged are not deleted yet: you are asked about them next. The others are deleted."
	done := tr("Deleted the merged branches")
	if force {
		title, label = "Force Delete Branches", "Force delete"
		message = trf("Force delete %d branch%s?", len(names), pluralS(len(names)))
		note = "Commits that are not merged into HEAD or its upstream are discarded with each branch."
		done = trf("Force deleted %d branch%s", len(names), pluralS(len(names)))
	}
	// Branches Git refused only for being unmerged are not failures: they are
	// offered for a force delete once the merged ones are gone.
	var unmerged []string
	detail := branchNameList(names) + "\n\n" + tr(note)
	if skippedCurrent {
		detail += "\n" + tr("The checked-out branch is skipped.")
	}
	a.askConfirm(confirmRequest{
		title:        title,
		message:      message,
		detail:       detail,
		confirmLabel: label,
		destructive:  true,
		run: func() {
			a.guardDeleteBranches(names, func(names []string) {
				if force { // a hook may have kept some
					done = trf("Force deleted %d branch%s", len(names), pluralS(len(names)))
				}
				a.beginRepositoryActionMessage(done, "", func(ctx context.Context, session repository.Session) error {
					var failures []string
					unmerged = nil
					for _, name := range names {
						remove := deleteMergedBranch
						if force {
							remove = func(ctx context.Context, session repository.Session, name string) error {
								return requireBranchRemoteSession(session).DeleteBranch(ctx, name, true)
							}
						}
						if err := remove(ctx, session, name); err != nil {
							if !force && isUnmergedBranchError(err) {
								unmerged = append(unmerged, name)
								continue
							}
							failures = append(failures, name+": "+safeError(err))
						}
					}
					if len(failures) > 0 {
						// Other refusals are reported with the unmerged ones.
						for _, name := range unmerged {
							failures = append(failures, name+": not fully merged")
						}
						unmerged = nil
					}
					return batchDeleteError("branch", len(names), failures)
				}, func() {
					a.cancelBranchSelection()
					if len(unmerged) > 0 {
						a.confirmForceDeleteBranchNames(unmerged)
					}
				})
			})
		},
	})
}

// isUnmergedBranchError reports whether Git refused a delete only because the
// branch has commits that are merged nowhere.
func isUnmergedBranchError(err error) bool {
	return err != nil && strings.Contains(err.Error(), "is not fully merged")
}

// confirmForceDeleteBranchNames asks before force deleting branches a batch
// delete kept for being unmerged, which leaves their commits reachable only
// through the reflog. The hooks have judged them already.
func (a *app) confirmForceDeleteBranchNames(names []string) {
	if len(names) == 0 || a.actionBusy || a.session == nil {
		return
	}
	names = slices.Clone(names)
	a.askConfirm(confirmRequest{
		title:   "Force Delete Branches",
		message: trf("Force delete %d branch%s?", len(names), pluralS(len(names))),
		detail: branchNameList(names) + "\n\n" + tr("These branches are not fully merged, so they were not deleted yet.") + "\n" +
			tr("Commits that are not merged into HEAD or its upstream are discarded with each branch."),
		confirmLabel: "Force delete",
		destructive:  true,
		run: func() {
			a.beginRepositoryActionMessage(trf("Force deleted %d branch%s", len(names), pluralS(len(names))), "",
				func(ctx context.Context, session repository.Session) error {
					var failures []string
					for _, name := range names {
						if err := requireBranchRemoteSession(session).DeleteBranch(ctx, name, true); err != nil {
							failures = append(failures, name+": "+safeError(err))
						}
					}
					return batchDeleteError("branch", len(names), failures)
				}, nil)
		},
	})
}

func (a *app) confirmDeleteSelectedRemoteBranches() {
	entries := a.selectedRemoteBranches()
	if len(entries) == 0 || a.actionBusy || a.session == nil {
		return
	}
	names := make([]string, 0, len(entries))
	for _, entry := range entries {
		names = append(names, entry.ref())
	}
	a.askConfirm(confirmRequest{
		title:        "Delete Remote Branches",
		message:      trf("Delete %d remote branch%s?", len(entries), pluralS(len(entries))),
		detail:       branchNameList(names) + "\n\n" + tr("This deletes the branches on the remote. Local branches are kept, but anyone tracking them will lose them."),
		confirmLabel: "Delete remote branches",
		destructive:  true,
		run: func() {
			a.beginRepositoryActionMessage(trf("Deleted %d remote branch%s", len(entries), pluralS(len(entries))), "",
				func(ctx context.Context, session repository.Session) error {
					var failures []string
					for _, entry := range entries {
						err := requireBranchRemoteSession(session).DeleteRemoteBranch(ctx, entry.remote.Name, entry.branch.Name)
						if err = remoteDeleteError(err, entry.remote.Name, entry.branch.Name); err != nil {
							failures = append(failures, entry.ref()+": "+safeError(err))
						}
					}
					return batchDeleteError("remote branch", len(entries), failures)
				}, a.cancelBranchSelection)
		},
	})
}

// batchDeleteError reports the deletions Git refused, each with its own reason,
// so a branch checked out in a worktree and an unmerged one read differently.
// The others were deleted: one failure does not stop the rest.
func batchDeleteError(kind string, total int, failures []string) error {
	if len(failures) == 0 {
		return nil
	}
	plural := kind + "s"
	if strings.HasSuffix(kind, "ch") {
		plural = kind + "es"
	}
	if len(failures) == total {
		return fmt.Errorf("could not delete the %d %s:\n%s", total, plural, strings.Join(failures, "\n"))
	}
	return fmt.Errorf("could not delete %d of %d %s; the rest were deleted:\n%s",
		len(failures), total, plural, strings.Join(failures, "\n"))
}

func (a *app) toggleBranchSelectionMode() {
	if a.branchSelectionMode {
		a.cancelBranchSelection()
	} else {
		a.branchSelectionMode = true
	}
}
