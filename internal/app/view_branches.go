package app

import (
	"context"
	"errors"
	"slices"
	"strconv"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"

	"github.com/FleetingEcho/lazygitGo/internal/forge"
	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

// beginCreateBranch creates the branch the modal names from the branch it
// chose, and checks it out unless told to stay. The modal itself is the confirmation: it names
// both the branch and its start point before the button creates it.
func (a *app) beginCreateBranch() {
	name := strings.TrimSpace(a.newBranchName)
	if name == "" || a.actionBusy {
		return
	}
	base := strings.TrimSpace(a.newBranchBase)
	if base == "" {
		base = "HEAD"
	}
	stay := a.newBranchStay
	a.beginRepositoryActionMessage(trf("Created branch %s", name), "",
		func(ctx context.Context, session repository.Session) error {
			if stay {
				adder, ok := session.(repository.BranchBackupSession)
				if !ok {
					return errBackupUnsupported
				}
				return adder.AddBranch(ctx, name, base)
			}
			return requireBranchRemoteSession(session).CreateBranch(ctx, name, base)
		}, func() {
			a.newBranchName = ""
			a.newBranchBase = ""
			a.showBranchForm = false
			a.newRequestBranchMade(name)
		})
}

// openBranchForm opens the modal that creates a branch from a local branch,
// starting from base, or from the checked out branch when base is empty.
func (a *app) openBranchForm(base string) {
	if a.actionBusy {
		return
	}
	a.newBranchName = ""
	if base == "" {
		base = a.snapshot.Branch
	}
	if base == "" {
		base = "HEAD"
	}
	a.newBranchBase = base
	a.newBranchStay = false
	a.showBranchForm = true
}

// branchNames lists the local branches the form starts from.
func (a *app) branchNames() []string {
	names := make([]string, 0, len(a.snapshot.Branches))
	for _, branch := range a.snapshot.Branches {
		names = append(names, branch.Name)
	}
	return names
}

// branchFormModal creates a branch from any local branch: the name and the
// branch it starts from are chosen together, and the new branch is checked
// out unless the switch is turned off. Escape and a press outside close it.
func (a *app) branchFormModal() {
	closeForm := func() { a.showBranchForm = false }
	a.actionDialog(func() bool { return a.confirm == nil && a.showBranchForm }, 500, "Create Branch", closeForm, func(_, _ ui.Element) {
		a.dialogHeader(branchIcon, tr("Create Branch"), func() string { return tr("Start a new branch from a local branch.") },
			"Close branch form", closeForm)
		valid := func() bool {
			return strings.TrimSpace(a.newBranchName) != "" && refNameProblem(a.newBranchName) == ""
		}
		ui.Column().Style(s.Gap(4)).Children(func() {
			mutedNote(tr("Branch name"))
			input := textInput(bind(&a.newBranchName)).Placeholder(tr("feature/my-branch"))
			input.OnSubmit(handler(func() {
				if valid() {
					a.beginCreateBranch()
				}
			}))
			recordedField(input.Element).Label(tr("Branch name")).AutoFocus()
			fieldProblem(func() string { return refNameProblem(a.newBranchName) })
			ui.Row().Style(s.Gap(6)).Children(func() {
				offered := a.branchNamePrefixes()
				for _, prefix := range offered {
					compactTextButton(navButton(prefix)).OnClick(handler(func() {
						a.newBranchName = withBranchPrefix(a.newBranchName, prefix, offered)
					}))
				}
			})
		})
		ui.Column().Style(s.Gap(4)).Children(func() {
			mutedNote(tr("From branch"))
			names := a.branchNames()
			if a.newBranchBase != "" && !slices.Contains(names, a.newBranchBase) {
				names = append([]string{a.newBranchBase}, names...)
			}
			recordedInput(selectField(bind(&a.newBranchBase), names)).Label(tr("Base branch")).Style(s.Grow(1))
		})
		checkout := bindFunc(func() bool { return !a.newBranchStay }, func(on bool) { a.newBranchStay = !on })
		recordedInput(ui.Checkbox(checkout, tr("Check out the new branch")))
		ui.Row().Style(s.Align(s.Center), s.Gap(12)).Children(func() {
			ui.Text(live(func() string {
				if a.newBranchStay {
					return tr("You stay on the current branch, and your files do not change.")
				}
				return tr("The new branch starts at this branch and is checked out.")
			})).Style(s.TextColor(s.Palette.TextMuted), smallText(1), s.Grow(1), s.Shrink(1))
			dialogSecondaryButton(tr("Cancel")).OnClick(handler(closeForm))
			navPrimaryButton(tr("Create")).Label(tr("Create branch")).Disabled(liveBool(func() bool { return a.actionBusy || !valid() })).
				OnClick(handler(a.beginCreateBranch))
		})
	})
}

func (a *app) beginRenameBranch() {
	if a.selectedBranch < 0 || a.selectedBranch >= len(a.snapshot.Branches) {
		return
	}
	oldName := a.snapshot.Branches[a.selectedBranch].Name
	newName := strings.TrimSpace(a.renameBranch)
	a.beginRepositoryActionMessage(trf("Renamed %s to %s", oldName, newName), "",
		func(ctx context.Context, session repository.Session) error {
			return requireBranchRemoteSession(session).RenameBranch(ctx, oldName, newName)
		}, func() {
			// The branch list is read after the action, so until it arrives
			// the row still has the old name and the choice would be lost.
			for i := range a.snapshot.Branches {
				if a.snapshot.Branches[i].Name == oldName {
					a.snapshot.Branches[i].Name = newName
					a.branchRowsVersion++
				}
			}
			a.selectedBranch = selectedBranchIndex(a.snapshot.Branches, newName)
			a.syncBranchRow()
			a.renameBranch = ""
			a.showRenameForm = false
		})
}

func (a *app) confirmMergeSelectedBranch() {
	if a.selectedBranch < 0 || a.selectedBranch >= len(a.snapshot.Branches) {
		return
	}
	a.confirmMergeBranch(a.snapshot.Branches[a.selectedBranch])
}

func (a *app) confirmMergeBranch(branch repository.Branch) {
	a.confirmMergeInto(branch, a.snapshot.Branch)
}

// checkoutBlocked says why a branch cannot be checked out here for a merge or a
// rebase: another worktree has it.
func (a *app) checkoutBlocked(name string) bool {
	if name == a.snapshot.Branch {
		return false
	}
	worktree, ok := a.branchWorktree(name)
	if !ok || worktree.Missing {
		return false
	}
	a.notify("", trf("%s is checked out in another worktree", name), trf("Open it there to change it: %s", worktree.Path))
	return true
}

// confirmMergeInto asks to merge a branch into another one. Git merges only into
// the checked-out branch, so any other is checked out first.
func (a *app) confirmMergeInto(branch repository.Branch, into string) {
	if a.actionBusy || a.session == nil {
		return
	}
	// Git refuses to start a merge while another is waiting to be committed, or
	// during a rebase, a cherry-pick or a revert: say so now, not after Merge.
	if a.snapshot.Operation != "" {
		a.notify("", "Finish the current operation first",
			"Commit or abort the merge or other operation in progress, then start this merge.")
		return
	}
	if a.checkoutBlocked(into) {
		return
	}
	currentBranch, switches := into, into != a.snapshot.Branch
	request := confirmRequest{
		title:        "Merge Branch",
		message:      trf("Merge %s into %s?", branchDisplay(branch), currentBranch),
		detail:       "Git will create a merge commit when a fast-forward is not possible.",
		confirmLabel: "Merge",
	}
	chosen := new(int)
	// What the preview found, and the ways past it the user ticked. They are
	// ticked as soon as the preview finds something in the way: both keep every
	// file, so they are the safe way through.
	var result repository.MergePreview
	var failure error
	previewDone := false
	stash, moveAside := new(bool), new(bool)
	request.choiceChips = true
	if _, ok := a.session.(repository.MergeMethodSession); ok {
		// Each choice says what it does, so the general line is not needed.
		request.detail = ""
		request.choice, request.choiceLabel = chosen, "Merge method"
		// In the order of repository.MergeMethod.
		request.choices = []confirmChoice{
			{"Default", "Fast-forward if possible, otherwise a merge commit"},
			{"Fast-forward only", "No merge commit; refused if the branches have diverged"},
			{"Merge commit", "Always record a merge commit"},
			{"Squash", "Stage the changes to commit as one; nothing else may be staged"},
			{"Squash (unrelated histories)", "For a fork without the upstream history: only the incoming code is staged as one change; no upstream commit enters your history"},
			{"No commit", "Merge, but stop before the merge commit: the result is staged for you to review, and committing finishes the merge"},
		}
	}
	if switches {
		request.detail = trf("This checks out %s first, and you stay on it.", into)
	}
	request.run = func() {
		method := repository.MergeMethod(*chosen)
		done := trf("Merged %s into %s", branchDisplay(branch), currentBranch)
		if method == repository.MergeSquash {
			done = trf("Squashed %s into %s; commit the staged changes to finish", branchDisplay(branch), currentBranch)
		}
		if method == repository.MergeSquashUnrelated {
			done = trf("Squashed %s into %s (unrelated histories); commit the staged changes to finish", branchDisplay(branch), currentBranch)
		}
		if method == repository.MergeNoCommit {
			done = trf("Merged %s into %s without committing; review the staged changes and commit to finish", branchDisplay(branch), currentBranch)
		}
		options := repository.MergeOptions{AutoStash: *stash && len(result.LocalChanges) > 0}
		if *moveAside {
			options.MoveAside = slices.Clone(result.Untracked)
		}
		if len(options.MoveAside) > 0 {
			done += " " + trf("%d untracked files were moved to .git/%s", len(options.MoveAside), repository.MergeBackupDirName)
		}
		var squashed string
		merge := func(ctx context.Context, session repository.Session) error {
			if switches {
				if err := requireBranchRemoteSession(session).CheckoutBranch(ctx, into); err != nil {
					return err
				}
			}
			if withOptions, ok := session.(repository.MergeOptionsSession); ok && (options.AutoStash || len(options.MoveAside) > 0) {
				_, err := withOptions.MergeBranchWithOptions(ctx, branch.Name, method, options)
				return err
			}
			if methods, ok := session.(repository.MergeMethodSession); ok && method != repository.MergeDefault {
				return methods.MergeBranchWith(ctx, branch.Name, method)
			}
			return requireBranchRemoteSession(session).MergeBranch(ctx, branch.Name)
		}
		a.beginRepositoryActionMessage(done, "",
			func(ctx context.Context, session repository.Session) error {
				if err := merge(ctx, session); err != nil {
					return err
				}
				if messages, ok := session.(repository.SquashMessageSession); ok && method == repository.MergeSquash {
					// A message that cannot be read only leaves the box empty.
					squashed, _ = messages.SquashMessage(ctx)
				}
				return nil
			}, func() {
				if squashed != "" {
					a.seedSquashMessage(branch.Name, squashed)
				}
			})
	}
	var preview func()
	var foretell func(context.Context) (repository.MergePreview, error)
	if previews, ok := a.session.(repository.MergePreviewSession); ok && !switches {
		foretell = func(ctx context.Context) (repository.MergePreview, error) {
			return previews.PreviewMerge(ctx, branch.Name)
		}
	}
	if previews, ok := a.session.(repository.MergePreviewIntoSession); ok && switches {
		foretell = func(ctx context.Context) (repository.MergePreview, error) {
			return previews.PreviewMergeInto(ctx, into, branch.Name)
		}
	}
	if foretell != nil {
		request.options = func() {
			if switches {
				return // what is in the way is in the way of the checkout too
			}
			ui.Show(live(func() bool { return previewDone && len(result.LocalChanges)+len(result.Untracked) > 0 }), func() {
				ui.Column().Style(s.Width(s.Fill), s.Gap(8)).Children(func() {
					confirmSectionLabel("Get past what is in the way")
					ui.Show(live(func() bool { return len(result.LocalChanges) > 0 }), func() {
						confirmOptionCard(stash, "Stash my uncommitted changes", func() string {
							return trf("%d files are stashed, the merge runs, then they are put back. Conflicts stay in the files and the stash is kept.", len(result.LocalChanges))
						})
					})
					ui.Show(live(func() bool { return len(result.Untracked) > 0 }), func() {
						confirmOptionCard(moveAside, "Move the untracked files aside", func() string {
							return trf("%d files are moved to .git/%s before the merge. Nothing is deleted.", len(result.Untracked), repository.MergeBackupDirName)
						})
					})
				})
			})
		}
		request.notice = func() confirmNotice {
			if !previewDone {
				return confirmNotice{title: tr("Checking for conflicts…"), busy: true}
			}
			if failure != nil {
				return confirmNotice{title: trf("Conflicts could not be checked: %s", safeError(failure)), warn: true}
			}
			if switches && len(result.LocalChanges)+len(result.Untracked) > 0 {
				blocked := mergeBlockedNotice(result)
				blocked.title = tr("Uncommitted changes are in the way of switching branches. Commit or stash them first.")
				return blocked
			}
			return mergePreviewNotice(result, repository.MergeMethod(*chosen))
		}
		// The check runs beside the open dialog and never delays it. Merging or
		// closing the dialog cancels it, which also stops its git processes.
		ctx, cancel := context.WithCancel(a.repositoryWork.Context())
		request.cancelCheck = cancel
		run := request.run
		request.run = func() {
			cancel()
			run()
		}
		preview = func() {
			go func() {
				defer a.recoverBackground()
				defer cancel()
				found, err := foretell(ctx)
				if ctx.Err() != nil {
					return
				}
				a.update(func() {
					result, failure, previewDone = found, err, true
					*stash, *moveAside = len(found.LocalChanges) > 0, len(found.Untracked) > 0
					// With nothing to merge there is nothing to confirm. The
					// dialog on screen is this one: closing it cancels ctx.
					if a.confirm != nil && err == nil && found.Incoming == 0 {
						a.confirm.disabled, a.confirm.settled = true, true
					}
					if a.confirm != nil && switches && len(found.LocalChanges)+len(found.Untracked) > 0 {
						a.confirm.disabled = true
					}
				})
			}()
		}
	}
	a.askConfirm(request)
	if preview != nil {
		preview()
	}
}

// mergePreviewNotice says what the merge would do by the chosen method, and
// whether that is something to warn about.
func mergePreviewNotice(preview repository.MergePreview, method repository.MergeMethod) confirmNotice {
	switch {
	case preview.Incoming == 0:
		return confirmNotice{title: tr("Already merged: there is nothing to merge.")}
	case len(preview.LocalChanges)+len(preview.Untracked) > 0:
		return mergeBlockedNotice(preview)
	case preview.FastForward:
		return confirmNotice{title: trf("No conflicts: a fast-forward is possible. Incoming commits: %d", preview.Incoming)}
	case preview.Unrelated && method != repository.MergeSquashUnrelated:
		return confirmNotice{title: tr("These histories have no common ancestor, so a plain merge is refused. Choose Squash (unrelated histories), or sync the upstream code from the repository's upstream source."), warn: true}
	case method == repository.MergeFastForwardOnly:
		return confirmNotice{title: tr("The branches have diverged, so Git will refuse a fast-forward."), warn: true}
	case len(preview.Conflicts) == 0:
		return confirmNotice{title: trf("No conflicts expected. Incoming commits: %d", preview.Incoming)}
	}
	return confirmNotice{title: trf("Files that will conflict: %d", len(preview.Conflicts)), items: preview.Conflicts, warn: true}
}

// mergeBlockedNotice lists what Git would refuse to merge over. Conflicts are
// still named in the title because they need attention as well.
func mergeBlockedNotice(preview repository.MergePreview) confirmNotice {
	var items []string
	for _, path := range preview.LocalChanges {
		items = append(items, trf("Uncommitted changes: %s", path))
	}
	for _, path := range preview.Untracked {
		items = append(items, trf("Untracked file in the way: %s", path))
	}
	title := trf("%d uncommitted and %d untracked files are in the way. Git refuses to merge over them unless you choose an option below.",
		len(preview.LocalChanges), len(preview.Untracked))
	if len(preview.Conflicts) > 0 {
		title += " " + trf("Files that will conflict: %d", len(preview.Conflicts))
	}
	return confirmNotice{title: title, items: items, warn: true}
}

func (a *app) confirmDeleteSelectedBranch() {
	if a.selectedBranch < 0 || a.selectedBranch >= len(a.snapshot.Branches) {
		return
	}
	a.confirmDeleteBranch(a.snapshot.Branches[a.selectedBranch])
}

func (a *app) confirmDeleteBranch(branch repository.Branch) {
	if a.actionBusy || a.session == nil {
		return
	}
	a.askConfirm(confirmRequest{
		title:        "Delete Branch",
		message:      trf("Delete branch %s?", branchDisplay(branch)),
		detail:       "A branch that is not merged will ask for one more confirmation before its commits are discarded.",
		confirmLabel: "Delete",
		destructive:  true,
		run:          func() { a.deleteBranchOrAskForce(branch) },
	})
}

// deleteBranchOrAskForce deletes a branch that is merged. One that is not holds
// commits no other branch has, so instead of failing it asks again, naming the
// consequence, and deletes only if the user confirms that too.
func (a *app) deleteBranchOrAskForce(branch repository.Branch) {
	if a.actionBusy || a.session == nil {
		return
	}
	del := func() {
		a.guardDeleteBranch(branch.Name, func() {
			a.beginRepositoryActionMessage(trf("Deleted branch %s", branchDisplay(branch)), "",
				func(ctx context.Context, session repository.Session) error {
					return deleteMergedBranch(ctx, session, branch.Name)
				}, nil)
		})
	}
	checker, ok := a.session.(repository.BranchMergeSession)
	if !ok {
		del()
		return
	}
	generation := a.generation
	ctx := a.repositoryWork.Context()
	go func() {
		defer a.recoverBackground()
		unmerged, err := checker.BranchUnmerged(ctx, branch.Name)
		if err == nil && unmerged && branchSquashMerged(ctx, checker, branch.Name) {
			unmerged = false // its changes are in the default branch
		}
		a.update(func() {
			if generation != a.generation {
				return
			}
			// A failed check falls back to the plain delete, which makes the same
			// check itself and reports what it finds.
			if err == nil && unmerged {
				a.confirmForceDeleteBranch(branch)
				return
			}
			del()
		})
	}()
}

// confirmForceDeleteBranch asks before deleting a branch whose commits are not
// merged anywhere, which leaves them reachable only through the reflog.
func (a *app) confirmForceDeleteBranch(branch repository.Branch) {
	if a.actionBusy || a.session == nil {
		return
	}
	a.askConfirm(confirmRequest{
		title:        "Force Delete Branch",
		message:      trf("Force delete branch %s?", branchDisplay(branch)),
		detail:       "Commits that are not merged into HEAD or its upstream are discarded with the branch.",
		confirmLabel: "Force delete",
		destructive:  true,
		run: func() {
			a.guardDeleteBranch(branch.Name, func() {
				a.beginRepositoryActionMessage(trf("Force deleted branch %s", branchDisplay(branch)), "",
					func(ctx context.Context, session repository.Session) error {
						return requireBranchRemoteSession(session).DeleteBranch(ctx, branch.Name, true)
					}, nil)
			})
		},
	})
}

// confirmUpdateFromBase brings the checked-out branch up to date with the
// remote's default branch in one step: fetch, keep a backup, rebase. A conflict
// stops the rebase for the conflict resolver, and the backup keeps the old tip.
func (a *app) confirmUpdateFromBase(branch repository.Branch) {
	if a.actionBusy || a.session == nil || !branch.Head || branch.DetachedHead {
		return
	}
	if _, ok := a.session.(repository.BaseUpdateSession); !ok {
		return
	}
	a.askConfirm(confirmRequest{
		title:        "Update Branch",
		message:      trf("Update %s from the default branch?", branchDisplay(branch)),
		detail:       "Fetches the remote, saves the current tip as a backup/ branch, then rebases onto the remote's default branch. Conflicts open in the resolver. Push afterwards with Force push with lease.",
		confirmLabel: "Update",
		run: func() {
			a.beginRepositoryActionMessage(trf("Updated %s from the default branch", branchDisplay(branch)), "",
				func(ctx context.Context, session repository.Session) error {
					updater, ok := session.(repository.BaseUpdateSession)
					if !ok {
						return errors.New("this repository cannot update from the default branch")
					}
					_, err := updater.UpdateBranchFromBase(ctx, "")
					return err
				}, nil)
		},
	})
}

// confirmUpdateRequestBranch updates a pull or merge request's source branch
// from its target: it fetches the remote, checks the branch out (creating it
// from the remote when it is not local), then runs the same backup-and-rebase
// as the Branches menu. Uncommitted changes can block the checkout.
func (a *app) confirmUpdateRequestBranch(item forge.ChangeRequest, remote string) {
	if !a.canMutateGitWorkspace() || a.actionBusy || a.session == nil || remote == "" || item.SourceBranch == "" || item.TargetBranch == "" {
		return
	}
	if _, ok := a.session.(repository.BaseUpdateSession); !ok {
		return
	}
	source, base := item.SourceBranch, remote+"/"+item.TargetBranch
	checkedOut := a.snapshot.Branch == source
	local := checkedOut
	for _, branch := range a.snapshot.Branches {
		if branch.Name == source {
			local = true
			break
		}
	}
	detail := "Fetches the remote, saves the current tip as a backup/ branch, then rebases onto the request's target branch. Conflicts open in the resolver. Push afterwards with Force push with lease."
	if !checkedOut {
		detail = "Checks the branch out first, then fetches the remote, saves its tip as a backup/ branch and rebases it onto the request's target branch. Uncommitted changes can block the checkout. Push afterwards with Force push with lease."
	}
	a.askConfirm(confirmRequest{
		title:        "Update Branch",
		message:      trf("Update %s from %s?", source, item.TargetBranch),
		detail:       detail,
		confirmLabel: "Update",
		run: func() {
			a.beginRepositoryActionMessage(trf("Updated %s from %s", source, item.TargetBranch), "",
				func(ctx context.Context, session repository.Session) error {
					branches := requireBranchRemoteSession(session)
					if !checkedOut {
						if !local {
							if err := branches.FetchRemote(ctx, remote); err != nil {
								return err
							}
						}
						if err := branches.CheckoutBranch(ctx, source); err != nil {
							return err
						}
					}
					updater, ok := session.(repository.BaseUpdateSession)
					if !ok {
						return errors.New("this repository cannot update a branch")
					}
					_, err := updater.UpdateBranchFromBase(ctx, base)
					return err
				}, nil)
		},
	})
}

func (a *app) checkoutBranch(name string) {
	a.confirmAttention("Checkout", name, "This changes the checked-out branch and working-tree files. Uncommitted changes may be carried across or prevent checkout.", func() {
		a.beginRepositoryActionMessage(trf("Checked out %s", name), "",
			func(ctx context.Context, session repository.Session) error {
				return requireBranchRemoteSession(session).CheckoutBranch(ctx, name)
			}, nil)
	})
}

// beginPullBranch brings a branch's latest upstream changes in: the checked
// out branch pulls, while another branch takes the commits its upstream has
// gained without leaving the working tree alone.
func (a *app) beginPullBranch(branch repository.Branch) {
	message := trf("Pulled latest %s", branchDisplay(branch))
	if branch.Head {
		message = trf("Pulled latest into %s", branchDisplay(branch))
	}
	a.confirmAttention("Pull", branch.Name, "This integrates upstream changes and may change branch history or working-tree files. Conflicts may require resolution.", func() {
		a.beginRepositoryActionMessage(message, "",
			func(ctx context.Context, session repository.Session) error {
				return requireBranchRemoteSession(session).PullBranch(ctx, branch.Name)
			}, nil)
	})
}

// beginFastForwardBranch moves a branch to its upstream when only new commits
// are in the way, as Lazygit's fast-forward does.
func (a *app) beginFastForwardBranch(branch repository.Branch) {
	a.confirmAttention("Fast-forward", branch.Name, "This integrates upstream changes and may change branch history or working-tree files. Conflicts may require resolution.", func() {
		a.beginRepositoryActionMessage(trf("Fast-forwarded %s", branchDisplay(branch)), "",
			func(ctx context.Context, session repository.Session) error {
				return requireBranchRemoteSession(session).FastForwardBranch(ctx, branch.Name)
			}, nil)
	})
}

func (a *app) beginUnsetUpstream(branch repository.Branch) {
	if a.actionBusy || a.session == nil || branch.UpstreamRemote == "" {
		return
	}
	a.confirmAttention("Unset upstream", branch.Name, "This changes branch tracking configuration and affects future pulls and pushes.", func() {
		a.beginRepositoryActionMessage(trf("%s no longer tracks %s/%s", branch.Name, branch.UpstreamRemote, branch.UpstreamBranch), "",
			func(ctx context.Context, session repository.Session) error {
				return requireBranchRemoteSession(session).UnsetUpstream(ctx, branch.Name)
			}, nil)
	})
}

func (a *app) unsetSelectedUpstream() {
	if a.selectedBranch >= 0 && a.selectedBranch < len(a.snapshot.Branches) {
		a.beginUnsetUpstream(a.snapshot.Branches[a.selectedBranch])
	}
}

// confirmRebaseOntoBranch asks before replaying the current branch onto the
// chosen one, because the rebase rewrites the commits the branch has that the
// chosen one lacks.
func (a *app) confirmRebaseOntoBranch(branch repository.Branch) {
	a.confirmRebaseOf(a.snapshot.Branch, branch)
}

// confirmRebaseOf asks to rebase a local branch onto another one, checking it out
// first when it is not.
func (a *app) confirmRebaseOf(moved string, branch repository.Branch) {
	if a.actionBusy || a.session == nil || a.checkoutBlocked(moved) {
		return
	}
	currentBranch, switches := moved, moved != a.snapshot.Branch
	detail := trf("The commits %s has that %s lacks are replayed on top of it, with new hashes.", currentBranch, branchDisplay(branch))
	if switches {
		detail += "\n\n" + trf("This checks out %s first, and you stay on it.", moved)
	} else if a.markedBaseCommit.Hash != "" {
		detail = trf("Only commits above marked base %s are replayed with git rebase --onto %s %s.", a.markedBaseCommit.Hash, branchDisplay(branch), a.markedBaseCommit.Hash)
	}
	a.askConfirm(confirmRequest{
		title:        "Rebase Branch",
		message:      trf("Rebase %s onto %s?", currentBranch, branchDisplay(branch)),
		detail:       detail,
		confirmLabel: "Rebase",
		run: func() {
			a.beginRepositoryActionMessage(trf("Rebased %s onto %s", currentBranch, branchDisplay(branch)), "",
				func(ctx context.Context, session repository.Session) error {
					if switches {
						branches := requireBranchRemoteSession(session)
						if err := branches.CheckoutBranch(ctx, moved); err != nil {
							return err
						}
						return branches.RebaseOntoBranch(ctx, branch.Name)
					}
					return a.rebaseOntoBranch(ctx, session, branch.Name)
				}, func() {
					if !switches {
						a.clearMarkedRebaseBase()
					}
				})
		},
	})
}

// confirmForceCheckoutBranch asks before checking a branch out over work that
// would be thrown away, as Lazygit's force checkout does.
func (a *app) confirmForceCheckoutBranch(branch repository.Branch) {
	if a.actionBusy || a.session == nil {
		return
	}
	a.askConfirm(confirmRequest{
		title:        "Force Checkout",
		message:      trf("Check out %s and discard what is in the way?", branchDisplay(branch)),
		detail:       forceCheckoutDetail(),
		confirmLabel: "Force checkout",
		destructive:  true,
		run: func() {
			a.beginRepositoryActionMessage(trf("Force checked out %s", branchDisplay(branch)), "",
				func(ctx context.Context, session repository.Session) error {
					return requireBranchRemoteSession(session).ForceCheckoutBranch(ctx, branch.Name)
				}, nil)
		},
	})
}

// branchRowMenu is the right-click menu for a local branch row. Actions
// address the clicked branch even when it is not the selected one.
// branchDisplay names a branch for the user: lazygit only fills DisplayName
// for a detached HEAD ("(HEAD detached at 123asdf)"), so a normal branch falls
// back to its name, as lazygit's own presentation does (gui/presentation).
func branchDisplay(branch repository.Branch) string {
	if branch.DisplayName != "" {
		return branch.DisplayName
	}
	return branch.Name
}

func (a *app) visibleBranches() []int {
	return filteredCached(&a.branchVisibleCache, a.snapshotSeq, len(a.snapshot.Branches), a.branchSearch, func(source int) string {
		branch := a.snapshot.Branches[source]
		return strings.Join([]string{branch.Name, branch.DisplayName, branch.Subject,
			branch.UpstreamRemote, branch.UpstreamBranch}, "\x00")
	})
}

func (a *app) branchRowMenu(m *ui.Menu, at int, services uiServices) {
	branch, ok := a.branchAt(at)
	if !ok {
		return
	}
	if a.branchSelection[branch.Name] && a.branchSelectionCount() > 1 {
		a.branchBatchMenu(m)
		return
	}
	if !a.canMutateGitWorkspace() {
		m.Item(tr("Open in graph")).OnClick(handler(func() {
			a.openBranchInGraph(branch.Name)
		}))
		if a.jjMode() {
			a.jjBookmarkMenu(m, branch)
		}
		m.Item(tr("Copy branch name")).OnClick(handler(func() {
			a.notifyCopied(services, "branch name", branch.Name)
		}))
		return
	}
	// item adds one entry that works on the row clicked, whichever was chosen.
	item := func(m *ui.Menu, label string, disabled bool, run func()) *ui.MenuItem {
		return m.Item(label).Disabled(disabled).OnClick(handler(func() {
			a.selectBranchRow(at)
			run()
		}))
	}
	busy, detached := a.actionBusy, branch.DetachedHead
	noRemote := len(a.snapshot.Remotes) == 0

	if !branch.Head {
		item(m, tr("Checkout"), busy, func() { a.checkoutBranch(branch.Name) }).
			Shortcut(a.menuKey("Branches", 0, ui.KeySpace))
		item(m, tr("Merge into current"), busy, func() { a.confirmMergeBranch(branch) }).
			Shortcut(a.menuKey("Branches", ui.Shift, ui.KeyM))
		item(m, tr("Rebase current onto this"), busy || a.snapshot.Branch == "", func() { a.confirmRebaseOntoBranch(branch) })
		m.Separator()
	}
	if branch.Head {
		item(m, tr("Push"), busy, a.confirmPush)
	} else {
		item(m, tr("Push"), busy || noRemote, func() { a.confirmPushBranch(branch) })
	}
	if branch.UpstreamRemote != "" {
		item(m, tr("Pull latest"), busy, func() { a.beginPullBranch(branch) })
	}
	if branch.Head || !detached {
		m.Submenu(tr("Sync"), func(sub *ui.Menu) {
			if branch.UpstreamRemote != "" {
				item(sub, tr("Fast-forward"), busy, func() { a.beginFastForwardBranch(branch) })
			}
			if branch.Head {
				item(sub, tr("Push with tags"), busy, a.confirmPushFollowTags)
				item(sub, tr("Force push with lease"), busy, a.confirmForcePushWithLease)
				isDefault := slices.ContainsFunc(a.snapshot.Remotes, func(remote repository.Remote) bool {
					return remote.Name == branch.UpstreamRemote && remote.DefaultBranch == branch.Name
				})
				update := item(sub, tr("Rebase onto latest (with backup)"), busy || noRemote || detached || isDefault, func() { a.confirmUpdateFromBase(branch) })
				if isDefault {
					update.Tooltip(tr("This is the default branch; pull it instead"))
				}
			}
			if branch.Head || branch.UpstreamRemote != "" {
				sub.Separator()
			}
			item(sub, tr("Set upstream…"), busy || detached || !a.hasRemoteBranches(), func() { a.openSetUpstream(branch) })
			if branch.UpstreamRemote != "" {
				item(sub, tr("Unset upstream"), busy, func() { a.beginUnsetUpstream(branch) }).
					Shortcut(a.menuKey("Branches", 0, ui.KeyU))
			}
		})
	}
	if !detached && !noRemote && !a.gerritProject() {
		m.Submenu(tr("Pull request"), func(sub *ui.Menu) {
			item(sub, tr("Show pull request"), a.lookingForRequest || !a.canLookForRequests(), func() { a.showBranchRequest(branch.Name) })
			item(sub, tr("New pull request…"), false, func() { a.openNewRequestFrom(repository.RequestBranch{Local: branch.Name}) })
			if branch.Head {
				item(sub, tr("Open pull request in browser"), busy, a.confirmOpenPullRequest)
			}
		})
	}
	m.Separator()

	item(m, tr("Open in graph"), false, func() { a.openBranchInGraph(branch.Name) })
	webURL := a.branchWebURL(branch.UpstreamRemote, branch.UpstreamBranch)
	item(m, tr("Open on remote"), webURL == "" || branch.UpstreamGone, func() { a.openWebPage(services, webURL) }).Tooltip(webURL)
	m.Submenu(tr("Compare"), func(sub *ui.Menu) {
		item(sub, tr("Compare with current branch"), branch.Head, func() { a.compareBranchWithCurrent(branch.Name) })
		item(sub, tr("Compare with upstream"), branch.UpstreamRemote == "" || branch.UpstreamGone, func() { a.compareBranchWithUpstream(branch) })
		item(sub, tr("Check merge conflicts against"), detached, func() { a.openBranchMergeCheck(branch.Name) })
	})
	m.Submenu(tr("Copy"), func(sub *ui.Menu) {
		item(sub, tr("Copy branch name"), false, func() { a.notifyCopied(services, "branch name", branch.Name) })
		item(sub, tr("Copy web URL"), webURL == "" || branch.UpstreamGone, func() { a.notifyCopied(services, "web URL", webURL) })
		if !branch.UpstreamGone {
			a.copyDeepLinkItem(sub, services, a.branchDeepLink(branch.UpstreamRemote, branch.UpstreamBranch))
		}
	})
	m.Submenu(tr("Create"), func(sub *ui.Menu) {
		item(sub, tr("Check out new branch from here"), busy, func() { a.openBranchForm(branch.Name) })
		item(sub, tr("Create new branch from here"), busy || detached, func() { a.openCreateBranchHereForm(branch.Name) })
		item(sub, tr("Create a tag here"), busy || !a.canFetchAndTag(), func() { a.tagBranchTip(branch) })
		item(sub, tr("Backup"), busy || detached, func() { a.openBackupBranchForm(branch.Name) })
		if branch.Head {
			item(sub, tr("Move unpushed commits to new branch"), busy, a.openMoveCommitsForm)
		} else if !detached {
			sub.Separator()
			a.branchWorktreeMenuItem(sub, branch.Name, "", func() { a.selectBranchRow(at) })
		}
	})
	m.Separator()

	item(m, tr("Rename"), busy, func() {
		a.renameBranch = branch.Name
		a.showRenameForm = true
	})
	if _, ok := a.branchToolsSession(); ok && !detached {
		item(m, tr("Edit note…"), busy, func() { a.openBranchNote(branch.Name) })
	}
	pin := tr("Pin to top")
	if a.branchPinned(branch.Name) {
		pin = tr("Unpin")
	}
	m.Item(pin).OnClick(handler(func() { a.togglePinnedBranch(branch.Name) }))
	m.Item(tr("Select for batch actions")).Disabled(busy).OnClick(handler(func() {
		a.toggleBranchForBatch(branch.Name)
	}))

	upstream := branch.UpstreamRemote != "" && branch.UpstreamBranch != "" && !branch.UpstreamGone
	if a.snapshot.Branch != "" && (!branch.Head || upstream) || !branch.Head {
		m.Separator()
		m.Submenu(tr("Reset"), func(sub *ui.Menu) {
			if a.snapshot.Branch != "" {
				ref := "refs/heads/" + branch.Name
				if branch.Head {
					ref = "refs/remotes/" + branch.UpstreamRemote + "/" + branch.UpstreamBranch
				}
				a.resetToRefItems(sub, ref, branch.Head)
			}
			if !branch.Head {
				sub.Separator()
				item(sub, tr("Force checkout"), busy, func() { a.confirmForceCheckoutBranch(branch) })
			}
		})
	}
	if !branch.Head {
		m.Submenu(tr("Delete"), func(sub *ui.Menu) {
			item(sub, tr("Delete branch"), busy, func() { a.confirmDeleteBranch(branch) }).
				Shortcut(a.menuKey("Branches", 0, ui.KeyD))
			item(sub, tr("Force delete branch"), busy, func() { a.confirmForceDeleteBranch(branch) })
			if remote, found := a.remoteCounterpart(branch); found {
				sub.Separator()
				item(sub, tr("Delete remote branch"), busy, func() { a.confirmDeleteRemoteBranch(remote.remote, remote.branch) })
				item(sub, tr("Delete local and remote branch"), busy, func() { a.confirmDeleteLocalAndRemote(branch, remote, false) })
				item(sub, tr("Force delete local and remote branch"), busy, func() { a.confirmDeleteLocalAndRemote(branch, remote, true) })
			}
		})
	}
}

func (a *app) branchesView() {
	ui.Watch(uiRevision().Get, func(_, _ int) {
		if len(a.snapshot.Branches) > 0 {
			a.ensureBranchTips()
		}
	})
	ui.Show(live(func() bool { return a.branchFullscreen }), func() {
		ui.Box().Style(s.Grow(1))
	}, func() {
		ui.Column().Style(s.Grow(1), s.MinWidth(0), s.MinHeight(0), s.Gap(10)).Children(func() {
			// Three columns: the branches, the selected branch's commits, and the
			// commit chosen from them. The branch, which both columns are about,
			// has its header over the two of them.
			a.collapsibleContentPaneSplit(a.sideListWidth(), &a.workspacePaneCollapsed[sectionBranches],
				"Expand list pane", a.branchListView, a.branchPageView)
		})
	})
}

// branchPageMinSideBySide is the narrowest page that still holds the commit
// list and its details side by side.
const branchPageMinSideBySide = float32(640)

func (a *app) branchPageView() {
	type page struct {
		remote, local string
		unborn        bool
		// bookmark is a remote bookmark's jj state: the page shows it, so a
		// change of it (tracking) must build the page again.
		bookmark repository.JJBookmarkState
	}
	ui.DynamicOn(live(func() page {
		if entry, ok := a.chosenTrackingBranch(); ok {
			return page{remote: entry.ref(), bookmark: entry.branch.JJBookmark}
		}
		if a.selectedBranch >= 0 && a.selectedBranch < len(a.snapshot.Branches) {
			branch := a.snapshot.Branches[a.selectedBranch]
			return page{local: branch.Name, unborn: branch.Head && a.snapshot.Unborn}
		}
		return page{}
	}), func(shown page) {
		if shown.remote != "" {
			if entry, ok := a.chosenTrackingBranch(); ok {
				a.remoteBranchPage(entry)
			}
			return
		}
		// The card has no bottom padding of its own: the lane's panes carry it, so a
		// collapsed rail can run to the card's edge (collapsiblePaneSplitInCard).
		islandCard(ui.Column().Style(s.Grow(1), s.MinWidth(0), s.MinHeight(0), s.Padding(16, 16, 0, 16))).Children(func() {
			if shown.local == "" {
				a.emptyRegion("empty-branch", tr("Select a branch"),
					ui.Column().Style(s.Grow(1), s.Align(s.Center), s.Justify(s.Center), s.Gap(8))).Children(func() {
					emptyMark(branchesIcon, "Select a branch")
				})
				return
			}
			// Before the first commit there is no summary, list or diff to lay out.
			if shown.unborn {
				const message = "No commits yet. Make the first commit in Changes."
				a.emptyRegion("unborn-branch", tr(message),
					ui.Column().Style(s.Grow(1), s.Align(s.Center), s.Justify(s.Center), s.Gap(8))).Children(func() {
					emptyMark(historyIcon, message)
				})
				return
			}
			// The branch is read again by name: its marks change under the page.
			branch := func() repository.Branch {
				for _, b := range a.snapshot.Branches {
					if b.Name == shown.local {
						return b
					}
				}
				return repository.Branch{Name: shown.local}
			}
			a.branchPagePanes(func() {
				ui.DynamicOn(live(branch), a.branchHeaderView)
			}, branch)
		})
	})
}

// branchPagePanes lays a branch's summary over its commits and the chosen one.
func (a *app) branchPagePanes(header func(), branch func() repository.Branch) {
	paneSplitVerticalLined(&a.branchHeaderHeight, func() {
		ui.ScrollView().Label(tr("Branch summary")).Style(s.Grow(1), s.MinHeight(0), s.Width(s.Fill)).Children(func() {
			content := ui.Column().Style(s.Width(s.Fill), s.Gap(10), s.Padding(0, 12, 8, 0))
			size := content.Size()
			// The summary is as high as its content, up to a limit, until the
			// divider is dragged: a branch with one line does not leave a gap.
			ui.Watch(func() float32 { return size.Get().Height }, func(height, _ float32) {
				a.fitBranchHeader(height)
			})
			content.Children(header)
		})
	}, func() {
		lower := a.stackingPane(&a.branchCommitsStacked)
		type lane struct {
			stacked, tabbed, head bool
		}
		lower.Children(func() {
			ui.DynamicOn(live(func() lane {
				return lane{a.branchCommitsStacked || a.commitsStacked(), a.commitsStacked(), branch().Head}
			}), func(l lane) {
				current := ui.Untrack(branch)
				a.readBranchCommits(current)
				commits := func() { a.branchCommitsView(current) }
				detail := func() { a.branchCommitDetailView(current) }
				if l.stacked {
					// Side by side, a narrow window leaves the commits a sliver
					// and the detail cramped, so the two stack instead, as they
					// do where the user wants them to.
					collapsiblePaneSplitVerticalLined(&a.branchCommitsHeight, &a.branchCommitsCollapsed,
						"Expand commit list", aboveDivider(commits), detail)
					return
				}
				collapsiblePaneSplitInCard(&a.branchCommitsWidth, &a.branchCommitsCollapsed,
					"Expand commit list", commits, detail)
			})
		})
	}).Style(s.Grow(1), s.MinHeight(0))
}

// aboveDivider keeps a list's last line clear of the divider under it.
func aboveDivider(list func()) func() {
	return func() {
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.MinWidth(0), s.MinHeight(0), s.Padding(0, 0, 8, 0)).Children(list)
	}
}

// stackingPane hosts a commit list and its detail at the bottom of a card, and
// turns flag on while it is too narrow for the two side by side.
func (a *app) stackingPane(flag *bool) ui.Element {
	lower := ui.Column().Style(s.Grow(1), s.MinWidth(0), s.MinHeight(0), s.Width(s.Fill), s.Dynamic(func() s.Attr {
		trackUI()
		if *flag || a.commitsStacked() {
			return s.Padding(cardRailGap+cardPaneTop, 0, 0, 0)
		}
		// Side by side, the panes carry the rest (collapsiblePaneSplitInCard).
		return s.Padding(cardRailGap, 0, 0, 0)
	}))
	size := lower.Size()
	// A band holds the layout still when the window sits at the threshold.
	ui.Watch(func() float32 { return size.Get().Width }, func(width, _ float32) {
		stacked := *flag
		switch {
		case width <= 0:
		case width < branchPageMinSideBySide:
			stacked = true
		case width > branchPageMinSideBySide+40:
			stacked = false
		}
		if stacked != *flag {
			*flag = stacked
			redraw()
		}
	})
	return lower
}

// branchSummaryMin and branchSummaryMax bound the height the summary fits to.
const (
	branchSummaryMin float32 = 56
	branchSummaryMax float32 = 220
)

// fitBranchHeader sets the summary's height to its content's, unless the user
// has set it by dragging the divider.
func (a *app) fitBranchHeader(content float32) {
	if content <= 0 || a.branchHeaderManual {
		return
	}
	if a.branchHeaderAuto != 0 && a.branchHeaderHeight != a.branchHeaderAuto {
		a.branchHeaderManual = true
		return
	}
	want := min(max(content+6, branchSummaryMin), branchSummaryMax)
	a.branchHeaderAuto = want
	if want != a.branchHeaderHeight {
		a.branchHeaderHeight = want
		redraw()
	}
}

func (a *app) branchFullscreenView(topInset s.Attr) {
	valid := func() bool {
		return a.state == stateReady && a.workspaceTab == sectionBranches &&
			a.selectedBranch >= 0 && a.selectedBranch < len(a.snapshot.Branches)
	}
	ui.Watch(uiRevision().Get, func(_, _ int) {
		if a.branchFullscreen && !valid() {
			a.branchFullscreen = false
			redraw()
		}
	})
	modalOverlay(func() bool { return a.branchFullscreen && valid() }, func() {
		panel := ui.Column().Modal().Style(s.Position(s.Absolute), s.Left(0), topInset, s.Right(0), s.Bottom(0),
			s.Padding(islandGap/2), themed(func(t *ui.Theme) s.Attr { return s.Background(islandBackdrop(t)) }))
		modalEnterGrow(panel)
		a.registerTerminalModalShortcuts(panel)
		a.registerPaletteModalShortcuts(panel)
		if !a.settings.DisableShortcuts {
			panel.OnShortcut(0, ui.KeyF6, handler(func() { a.cycleKeyboardPane(1) }))
			panel.OnShortcut(ui.Shift, ui.KeyF6, handler(func() { a.cycleKeyboardPane(-1) }))
		}
		panel.OverlayShortcut(0, ui.KeyEscape, handler(a.escapeBranchFullscreen))
		panel.Children(a.branchPageView)
	})
}

func (a *app) closeBranchFullscreen() { a.branchFullscreen = false }

func (a *app) escapeBranchFullscreen() {
	if a.showRenameForm {
		a.showRenameForm = false
	} else {
		a.closeBranchFullscreen()
	}
}

// branchListView is the first column: the local branches. It takes the
// keyboard as the section opens, so the arrows choose a branch and the other
// columns follow.
func (a *app) branchListView() {
	islandCard(ui.Column().Style(s.Grow(1), s.MinWidth(0), s.MinHeight(0), s.Gap(8), s.Padding(12))).Children(func() {
		header := ui.Row().Style(s.Width(s.Fill), s.MinWidth(0), s.Align(s.Center), s.Gap(4))
		busy := func() bool { return a.actionBusy }
		header.Children(func() {
			ui.Icon(branchesIcon).Style(s.FontSize(14), s.TextColor(s.Palette.Accent), s.NoShrink(true))
			ui.Text(tr(a.sectionLabel(sectionBranches))).Style(s.FontWeight(s.Bold), s.MinWidth(0), s.SingleLine(true))
			stale := func() int { return len(a.staleGoneBranches()) }
			syncUnavailable := func() bool { return a.actionBusy || len(a.snapshot.Branches) == 0 }
			sync := buttonAction(tr("Sync stack"), tr("Preview frozen per-branch updates and preview-OID-leased publishes"), cloudSyncIcon, 14, 6, 4,
				syncUnavailable, a.openStackSync)
			sync.show = a.canMutateGitWorkspace
			selection := selectionAction("Select multiple branches", 3, func() bool { return a.branchSelectionMode },
				busy, a.branchSelectionModeButton, a.toggleBranchSelectionMode)
			selection.show = a.canMutateGitWorkspace
			headerActions([]headerAction{
				refreshAction(listRefresh{label: "Refresh branches", tooltip: "Read the branches again; the remote ones only change with a fetch",
					busy: busy, run: func() {
						a.beginRefresh()
						a.requestBranchTips(true)
					}}, 1),
				{
					rank: 6,
					show: func() bool { return a.canMutateGitWorkspace() && stale() > 0 },
					button: func() {
						ui.DynamicOn(live(stale), func(n int) {
							if n > 0 {
								flatIconButton(trf("Delete %d stale branch%s", n, pluralS(n)),
									tr("Delete branches whose upstream is gone"), trashIcon, 14, 6, busy, a.confirmDeleteStaleBranches)
							}
						})
					},
					menu: func(m *ui.Menu) *ui.MenuItem {
						return m.Item(trf("Delete %d stale branch%s", stale(), pluralS(stale()))).Disabled(busy()).
							OnClick(handler(a.confirmDeleteStaleBranches))
					},
					icon: trashIcon,
				},
				sync,
				selection,
				{rank: 5, button: a.branchSortButton, menu: func(m *ui.Menu) *ui.MenuItem {
					return m.Submenu(tr("Sort branches"), a.branchSortMenu)
				}, icon: sortAscendingIcon},
				filterAction("Filter branches by name, remote, author, last commit and state",
					func() bool { return a.branchListFilterApplied.active() }, a.openBranchListFilter),
			}, nil, func() { paneCollapseButton(&a.workspacePaneCollapsed[sectionBranches], "Collapse list pane") })
		})
		ui.Show(live(func() bool {
			if len(a.snapshot.Branches) > 0 {
				return false
			}
			for _, r := range a.snapshot.Remotes {
				if len(r.Branches) > 0 {
					return false
				}
			}
			return true
		}), func() {
			ui.Show(live(func() bool { return a.sectionReading(sectionBranches) }), func() {
				// The branches arrive with the deferred details; saying "No
				// branches" until then would read as an empty repository.
				loadingPane("Loading branches", "Reading the repository's branches…")
			}, func() {
				ui.Column().Style(s.Grow(1), s.Align(s.Center), s.Justify(s.Center), s.Gap(8)).Children(func() { emptyMark(branchesIcon, "No branches") })
			})
		}, func() {
			filterBadgeRow(func() []string {
				if a.branchListFilterApplied.active() {
					return a.branchListFilterApplied.parts()
				}
				return nil
			}, func() { clearFilterButton("Clear every filter and show all branches", a.clearBranchListFilter) })
			ui.Show(live(a.canMutateGitWorkspace), a.branchSelectionBar)
			a.branchSearchField(func() {
				a.syncBranchRow()
				a.resetBranchCommits()
				a.showRenameForm = false
			})
			ui.Show(live(func() bool {
				lists := a.branchLists()
				return len(lists.locals) == 0 && len(lists.remotes) == 0 && !a.showEmptyRemoteGroup()
			}), func() {
				listSearchEmpty("No branches match this search")
			}, a.branchListsPane)
			ui.Show(live(func() bool {
				return a.fetching != nil ||
					a.canFetchAndTag() && len(a.snapshot.Remotes) > 0 && a.fetchStatus().text() != ""
			}), a.fetchStatusLine)
			// Notes and conflict marks are read when the page opens, and again
			// when the repository has been.
			ui.DynamicOn(live(func() uint64 { return a.snapshotSeq }), func(uint64) {
				a.loadBranchNotes()
				a.loadBranchConflicts()
				a.loadSquashMerged()
			})
			// A chosen local branch that is still listed keeps its highlight when
			// a search or a refresh changes the rows.
			ui.Watch(uiRevision().Get, func(_, _ int) {
				if a.selectedBranchRow < 0 && a.branchRemoteSel < 0 && a.selectedRemoteRef == "" {
					a.syncBranchRow()
					if a.selectedBranchRow >= 0 {
						redraw()
					}
				}
			})
		})
	})
}

// branchHeaderView is what the branch is and what can be done to it: the
// actions, the rename form, and the upstream state.
func (a *app) branchHeaderView(branch repository.Branch) {
	if !a.canMutateGitWorkspace() {
		ui.Text(branchDisplay(branch)).Style(s.FontSize(18), s.FontWeight(s.Bold), s.SingleLine(true))
		jjBookmarkBadges(branch.JJBookmark, false, nil)
		if branch.Subject != "" {
			ui.Text(branch.Subject).Style(s.TextColor(s.Palette.TextMuted))
		}
		return
	}
	busy := func() bool { return a.actionBusy }
	services := currentServices()
	// The name, the Current mark, where the branch stands against its upstream and
	// the actions share a row (wrapping when the pane is narrow), not a row each.
	ui.Row().Style(s.Width(s.Fill), s.MinWidth(0), s.Align(s.Center), s.Gap(8), s.Wrap(true)).Children(func() {
		ui.Text(branchDisplay(branch)).Style(s.FontSize(18), s.FontWeight(s.Bold), s.SingleLine(true)).
			Tooltip(branchDisplay(branch)).
			OnPointer(safeEvent(onDoubleClick(func() { a.notifyCopied(services, "title", branchDisplay(branch)) })))
		// The rename button sits by the name, so a long note after the badges
		// cannot push it onto a row of its own.
		// Beside the title, the button is a little smaller than the toolbar's.
		flatIconButton("Rename", "Rename", editIcon, 12, 3, busy, func() {
			a.showRenameForm = true
			a.renameBranch = branch.Name
		}).Style(s.Width(22), s.Height(22))
		if branch.Head {
			pillBadge(tr("Current"))
		}
		a.branchDistanceBadges(branch)
		if branch.Head {
			return
		}
		ui.Spacer()
		if branch.UpstreamRemote != "" {
			syncIconButton("Pull latest", "Pull latest", pullIcon, busy, func() { a.beginPullBranch(branch) })
		}
		iconButton("Rebase onto this", "Rebase onto this", rebaseIcon, busy, func() { a.confirmRebaseOntoBranch(branch) })
		iconButton("Merge into current", "Merge into current", mergeIcon, busy, a.confirmMergeSelectedBranch)
		primaryIconButton("Checkout", "Checkout", branchIcon, busy, func() { a.checkoutBranch(branch.Name) })
		iconButton("Delete", "Delete", trashIcon, busy, a.confirmDeleteSelectedBranch)
	})
	ui.Show(live(func() bool { return a.showRenameForm }), func() {
		invalid := func() bool {
			return a.actionBusy || strings.TrimSpace(a.renameBranch) == "" || refNameProblem(a.renameBranch) != ""
		}
		ui.Row().Style(s.Gap(8), s.Align(s.End)).Children(func() {
			field := textInput(bind(&a.renameBranch))
			field.AutoFocus()
			field.OnSubmit(handler(func() {
				if !invalid() {
					a.beginRenameBranch()
				}
			}))
			recordedField(field.Element).Label(tr("New branch name")).Style(s.Grow(1))
			navButton(tr("Cancel")).Disabled(liveBool(busy)).OnClick(handler(func() { a.showRenameForm = false }))
			navPrimaryButton(tr("Rename")).Disabled(liveBool(invalid)).OnClick(handler(a.beginRenameBranch))
		})
		fieldProblem(func() string { return refNameProblem(a.renameBranch) })
	})
	a.branchNoteView(branch.Name)
	if branch.Subject != "" {
		ui.Text(branch.Subject).Style(s.TextColor(s.Palette.TextMuted))
	}
}

// resetBranchCommits drops what the branch browse read, so the next frame
// reads the branch then selected again. An action changed the commits, and a
// read still in flight must not land on the new state.
func (a *app) resetBranchCommits() {
	a.branchCommitsKeep = ""
	a.resume.branchCommitPending = false
	a.branchCommitDetailMessage.reset()
	a.branchCommitsToken++
	a.branchCommitToken++
	a.branchCommits = nil
	a.branchCommitsBranch = ""
	a.branchCommitsLoading = false
	a.branchCommitsLoadingMore = false
	a.branchCommitsError = ""
	a.branchCommitsMoreError = ""
	a.branchCommitsMore = false
	a.branchCommitsLimit = 0
	a.selectedBranchCommit = -1
	a.branchCommitFiles = nil
	a.branchCommitFilesHash = ""
	a.selectedBranchCommitFileRow = -1
	a.selectedBranchCommitFile = -1
	a.branchCommitFilesLoading = false
	a.branchCommitFilesError = ""
	a.branchCommitDiffState = nil
	a.branchCommitDiffMedia = nil
	a.branchCommitDiffHash = ""
	a.branchCommitDiffPath = ""
	a.branchCommitDiffPatch = ""
	a.branchCommitDiffLoading = false
	a.branchCommitDiffError = ""
}

// branchCommitsKey names the read a branch browse holds open: the branch,
// and the filter narrowing it when one does. A different key means the
// column must read the branch again.
func (a *app) branchCommitsKey(branch string) string {
	if !commitFilterNarrows(a.branchFilter) {
		return branch
	}
	f := a.branchFilter
	return strings.Join([]string{branch, f.Query, f.Author, f.Path, f.Since.Format(time.RFC3339), f.Until.Format(time.RFC3339),
		f.Base, string(f.Walk), strconv.FormatBool(f.Symmetric), strconv.FormatBool(f.NoMerges), f.Raw}, "\x00")
}

// requestBranchCommits reads the commits of branch when another branch's are
// on screen. It runs while the section draws, so it must never start a second
// read of the branch it already holds or is reading.
func (a *app) requestBranchCommits(branch string) {
	key := a.branchCommitsKey(branch)
	if branch == "" || a.session == nil || a.branchCommitsBranch == key {
		return
	}
	filter := a.branchFilter
	filter.Branch = branch
	filter.Limit = repository.SnapshotCommitLimit
	filtered := commitFilterNarrows(a.branchFilter)
	session := a.session
	repositoryGeneration := a.generation
	ctx := a.snapshot.ReadContext(a.branchPageContext())
	// A quiet refresh names the commit it keeps chosen; a user asking for
	// another branch leaves both empty, and the list starts at its top.
	keep := a.branchCommitsKeep
	if a.resume.branchCommitPending && keep == a.resume.BranchCommit && !a.resume.ofBranch(branch) {
		// The user went to another branch before the page was shown.
		keep = ""
	}
	if keep != "" {
		// Preserve the whole range already paged through on a quiet refresh,
		// rather than replacing it with the first page.
		filter.Limit = max(filter.Limit, a.branchCommitsLimit, len(a.branchCommits))
	}
	a.branchCommitsKeep = ""
	a.branchCommitsBranch = key
	a.branchCommitsLoading = true
	a.branchCommitsError = ""
	a.branchCommitsMoreError = ""
	a.branchCommitsMore = false
	a.branchCommitsLimit = filter.Limit
	a.branchCommitsLoadingMore = false
	a.branchCommitsToken++
	token, moves := a.branchCommitsToken, a.branchCommitList.moves
	a.branchCommitDetailMessage.reset()
	if keep == "" {
		a.branchCommits = nil
		a.selectedBranchCommit = -1
		a.resume.branchCommitPending = false
	}
	a.branchCommitToken++
	a.branchCommitFiles = nil
	a.branchCommitFilesHash = ""
	a.selectedBranchCommitFileRow = -1
	a.selectedBranchCommitFile = -1
	a.branchCommitFilesLoading = false
	a.branchCommitFilesError = ""
	a.branchCommitDiffState = nil
	a.branchCommitDiffMedia = nil
	a.branchCommitDiffHash = ""
	a.branchCommitDiffPath = ""
	a.branchCommitDiffPatch = ""
	a.branchCommitDiffLoading = false
	a.branchCommitDiffError = ""

	go func() {
		defer a.recoverBackground()
		var commits []repository.Commit
		var err error
		if filtered {
			commits, err = requireCommitSearchSession(session).SearchCommits(ctx, filter)
		} else {
			commits, err = requireBranchCommitsSession(session).BranchCommits(ctx, branch, filter.Limit)
		}
		a.updateChanged(func() bool {
			if repositoryGeneration != a.generation || token != a.branchCommitsToken {
				return false
			}
			a.branchCommitsLoading = false
			if err != nil {
				a.branchCommitsError = safeError(err)
				a.notify("error", "Could not load branch commits", safeError(err))
				return a.workspaceTab == sectionBranches
			}
			a.branchCommits = commits
			a.branchCommitsMore = len(commits) >= filter.Limit
			// A quiet refresh keeps the commit the user was reading, by
			// hash: the list moved because the branch did, not because they
			// chose another commit.
			if keep != "" {
				a.selectedBranchCommit = selectedCommitIndex(commits, keep)
				if keep == a.resume.BranchCommit && a.resume.branchCommitPending {
					a.resume.branchCommitPending = false
					a.resumeBranchCommit(commits)
				}
			}
			if a.selectedBranchCommit < 0 && len(commits) > 0 {
				a.selectedBranchCommit = 0
			}
			a.showRevealedBranchCommit(commits)
			if a.workspaceTab == sectionBranches && keep == "" {
				// Only a newly chosen branch or filter set starts at its top.
				a.branchCommitList.settle(moves, 0, s.Start)
			}
			return a.workspaceTab == sectionBranches
		})
	}()
}

// requestMoreBranchCommits increases the branch's query limit while keeping
// the selected commit and scroll position. Filtering has no Git offset, so the
// larger response replaces the prefix with one coherent ordered list.
func (a *app) requestMoreBranchCommits(branch string) {
	if a.workspaceTab != sectionBranches || a.session == nil || branch == "" ||
		a.branchCommitsLoading || a.branchCommitsLoadingMore || !a.branchCommitsMore {
		return
	}
	session := a.session
	repositoryGeneration := a.generation
	ctx := a.snapshot.ReadContext(a.branchPageContext())
	token := a.branchCommitsToken
	key := a.branchCommitsKey(branch)
	selectedHash := commitHashAt(a.branchCommits, a.selectedBranchCommit)
	limit := a.branchCommitsLimit + repository.SnapshotCommitLimit
	filter := a.branchFilter
	filter.Branch = branch
	filter.Limit = limit
	filtered := commitFilterNarrows(a.branchFilter)
	a.branchCommitsLoadingMore = true
	a.branchCommitsMoreError = ""

	go func() {
		defer a.recoverBackground()
		var commits []repository.Commit
		var err error
		if filtered {
			commits, err = requireCommitSearchSession(session).SearchCommits(ctx, filter)
		} else {
			commits, err = requireBranchCommitsSession(session).BranchCommits(ctx, branch, limit)
		}
		a.updateChanged(func() bool {
			if repositoryGeneration != a.generation || token != a.branchCommitsToken || key != a.branchCommitsKey(branch) {
				return false
			}
			a.branchCommitsLoadingMore = false
			if err != nil {
				a.branchCommitsMoreError = safeError(err)
				return a.workspaceTab == sectionBranches
			}
			a.branchCommits = commits
			a.branchCommitsLimit = limit
			a.branchCommitsMore = len(commits) >= limit
			if selectedHash != "" {
				a.selectedBranchCommit = selectedCommitIndex(commits, selectedHash)
			}
			return a.workspaceTab == sectionBranches
		})
	}()
}

func (a *app) requestBranchCommitMessage(commit repository.Commit) {
	a.requestCommitMessage(&a.branchCommitDetailMessage, commit, func() bool {
		return a.workspaceTab == sectionBranches
	})
}

// requestBranchCommitFiles lists the files the chosen commit changed, unless
// the column already holds them. It is asked for while the column draws, so a
// read an action dropped starts again on the next frame instead of leaving the
// column loading forever. The files and the diff read the commit's own hashes,
// so neither touches the working tree.
func (a *app) requestBranchCommitFiles(commit repository.Commit) {
	if a.session == nil || a.branchCommitFilesHash == commit.Hash {
		return
	}
	session := a.session
	repositoryGeneration := a.generation
	ctx := a.branchPageContext()
	// A quiet refresh keeps the file the user was reading within the commit.
	keepPath := a.branchCommitFilesKeepPath
	a.branchCommitFilesKeepPath = ""
	a.branchCommitToken++
	token := a.branchCommitToken
	a.branchCommitFilesHash = commit.Hash
	a.branchCommitFilesLoading = true
	a.branchCommitFilesError = ""
	// Keep the last painted files and diff while this branch's next commit
	// loads. The shared detail renderer shows progress beside that content.
	a.branchCommitDiffLoading = false
	a.branchCommitDiffError = ""

	go func() {
		defer a.recoverBackground()
		files, err := requireHistorySession(session).CommitFiles(ctx, commit)
		a.updateChanged(func() bool {
			if token != a.branchCommitToken {
				return false
			}
			if repositoryGeneration != a.generation {
				// An action rewrote the repository: drop the request so
				// the next frame reads the commit again.
				a.branchCommitFilesHash = ""
				a.branchCommitFilesLoading = false
				return a.workspaceTab == sectionBranches
			}
			if a.branchCommitFilesHash != commit.Hash {
				return false
			}
			a.branchCommitFilesLoading = false
			if err != nil {
				a.branchCommitFilesError = safeError(err)
				return a.workspaceTab == sectionBranches
			}
			a.branchCommitFiles = files
			if keepPath != "" {
				for i, file := range files {
					if file.Path == keepPath {
						a.selectedBranchCommitFile = i
						return a.workspaceTab == sectionBranches
					}
				}
			}
			if len(files) > 0 {
				a.selectedBranchCommitFile = 0
			}
			return a.workspaceTab == sectionBranches
		})
	}()
}

// requestBranchCommitFileDiff reads the diff of the file chosen in the chosen
// commit, unless it is already the one on screen.
func (a *app) requestBranchCommitFileDiff(commit repository.Commit, file repository.CommitFile) {
	if a.session == nil || (a.branchCommitDiffHash == commit.Hash && a.branchCommitDiffPath == file.Path) {
		return
	}
	session := a.session
	repositoryGeneration := a.generation
	ctx := a.branchPageContext()
	a.branchCommitToken++
	token := a.branchCommitToken
	a.branchCommitDiffHash = commit.Hash
	a.branchCommitDiffPath = file.Path
	a.branchCommitDiffLoading = true
	a.branchCommitDiffError = ""

	layout, wrap := a.diffLayout(), a.diffWrap
	options := a.diffOptions
	whole := a.diffWholeFile
	go func() {
		defer a.recoverBackground()
		diff, used, tooLarge, err := readWholeDiff(options, whole, func(options repository.DiffOptions) (repository.Diff, error) {
			return requireHistorySession(session).CommitFileDiff(ctx, commit, file, options)
		})
		var state *editor.DiffState
		var media *mediaReview
		if err == nil {
			state, err = buildDiffState(layout, wrap, repository.File{Path: file.Path}, diff, used)
			if err == nil && state == nil && isMediaPath(file.Path) {
				media, err = loadMediaReview(ctx, session, repository.MediaRequest{
					Source: repository.MediaCommit, Commit: commit, CommitFile: file,
				})
			}
		}
		a.updateChanged(func() bool {
			if token != a.branchCommitToken {
				return false
			}
			if repositoryGeneration != a.generation {
				a.branchCommitDiffHash = ""
				a.branchCommitDiffPath = ""
				a.branchCommitDiffPatch = ""
				a.branchCommitDiffLoading = false
				return a.workspaceTab == sectionBranches
			}
			if a.branchCommitDiffHash != commit.Hash || a.branchCommitDiffPath != file.Path {
				return false
			}
			a.branchCommitDiffLoading = false
			if err != nil {
				a.branchCommitDiffError = safeError(err)
				return a.workspaceTab == sectionBranches
			}
			a.showWholeFileResult(state, used, tooLarge)
			a.branchCommitDiffPatch = diff.Patch
			a.noteFileLines(commit.Hash, &a.branchCommitFiles, file.Path, diff.Patch)
			a.branchCommitDiffState = state
			a.branchCommitDiffMedia = media
			return a.workspaceTab == sectionBranches
		})
	}()
}

// readBranchCommits reads the branch's commits while its page shows. It is the
// page's work and not the list's: the chosen commit is open beside a list that
// is collapsed too.
func (a *app) readBranchCommits(branch repository.Branch) {
	ui.Watch(uiRevision().Get, func(_, _ int) {
		type read struct {
			branch   string
			loading  bool
			count    int
			selected int
		}
		state := func() read {
			return read{a.branchCommitsBranch, a.branchCommitsLoading, len(a.branchCommits), a.selectedBranchCommit}
		}
		before := state()
		a.requestBranchCommits(branch.Name)
		// A branch opens on its newest commit, and the details open with it.
		if len(a.branchCommits) > 0 && (a.selectedBranchCommit < 0 || a.selectedBranchCommit >= len(a.branchCommits)) {
			a.selectedBranchCommit = 0
		}
		if state() != before {
			redraw()
		}
	})
}

// branchCommitsView lists the commits of the selected branch: reading another
// branch's history never checks it out.
func (a *app) branchCommitsView(branch repository.Branch) {
	filtered := func() bool { return a.branchFilterActive() }
	ui.Column().Style(s.Grow(1), s.MinWidth(0), s.MinHeight(0), s.Gap(6)).Children(func() {
		ui.Row().Style(s.Align(s.Center), s.Gap(4), s.Padding(0, 6, 0, 0)).Children(func() {
			ui.Icon(branchIcon).Style(s.FontSize(13), s.TextColor(s.Palette.Accent))
			ui.Text(tr("Commits")).Style(s.FontWeight(s.Bold))
			ui.DynamicOn(live(func() int {
				switch {
				case a.branchCommitsLoading && len(a.branchCommits) > 0:
					return 1
				case len(a.branchCommits) > 0:
					return 2
				}
				return 0
			}), func(state int) {
				switch state {
				case 1:
					afterDelay(func() { ui.Spinner().Label(tr("Loading commits")) })
				case 2:
					commitCountBadge(func() (int, bool) { return len(a.branchCommits), a.branchCommitsMore })
				}
			})
			headerActions([]headerAction{
				refreshAction(a.repositoryRefresh("Refresh commits", "Reload the commit list"), 1),
				a.commitSelectionAction(2),
				filterAction("Search this branch's commits", filtered, func() { a.openCommitFilter(sectionBranches) }),
				a.commitsStackedAction(3),
			}, nil, func() { paneCollapseButton(&a.branchCommitsCollapsed, "Collapse commit list") })
		})
		filterBadgeRow(func() []string {
			if filtered() {
				return commitFilterParts(a.branchFilter)
			}
			return nil
		}, func() {
			clearFilterButton("Clear every filter and show all commits", func() { a.clearCommitFilter(sectionBranches) })
		})
		// Clear of the pane's divider, as the header above it is.
		ui.Show(live(a.commitSelecting), func() {
			ui.Row().Style(s.Padding(0, 6, 0, 0)).Children(a.commitSelectionBar)
		})
		ui.DynamicOn(live(func() int {
			switch {
			case a.branchCommitsError != "":
				return 1
			case a.branchCommitsLoading && len(a.branchCommits) == 0:
				return 2
			case len(a.branchCommits) == 0 && filtered():
				return 3
			case len(a.branchCommits) == 0:
				return 4
			}
			return 0
		}), func(state int) {
			switch state {
			case 1:
				// Forgetting what was read makes the page read the branch afresh.
				navButton(tr("Load again")).OnClick(handler(func() { a.branchCommitsBranch = "" }))
			case 2:
				message := "Reading the branch's history…"
				if ui.Untrack(filtered) {
					message = "Searching commits…"
				}
				loadingPane("Loading commits", message)
			case 3:
				ui.Column().Style(s.Grow(1), s.Align(s.Center), s.Justify(s.Center), s.Gap(8), s.Padding(20)).Children(func() {
					ui.Icon(filterIcon).Style(s.FontSize(22), s.TextColor(s.Palette.TextMuted))
					ui.Text(tr("No commits match the filter.")).Style(s.FontWeight(s.Bold), s.TextAlign(s.Center))
					navButton(tr("Clear filters")).OnClick(handler(func() { a.clearCommitFilter(sectionBranches) }))
				})
			case 4:
				a.emptyRegion("empty-branch-commits", tr("No commits on this branch yet."), ui.Column().Style(s.Grow(1), s.Align(s.Center), s.Justify(s.Center), s.Gap(8))).
					Children(func() {
						emptyMark(historyIcon, "No commits on this branch yet.")
					})
			default:
				ui.DynamicOn(live(a.commitSubjectsFace), func(commitSubjectsFace) {
					a.selectableCommitList(&a.branchCommitList, func() []repository.Commit { return a.branchCommits },
						func(commit repository.Commit, row ui.ListRow) { a.branchCommitRow(commit, row, branch.Head) })
				})
				a.branchCommitListFooter()
			}
		})
	})
}

func (a *app) branchCommitRow(commit repository.Commit, row ui.ListRow, head bool) {
	secondary := themed(func(t *ui.Theme) s.Attr { return s.TextColor(secondaryRowColor(t, row)) })
	element := ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Align(s.Center), themed(func(t *ui.Theme) s.Attr {
		return s.Padding(6, 8+scrollbarGutter(t), 6, 8)
	}))
	element.Children(func() {
		a.commitSelectionCheckbox(commit)
		a.authorAvatarSized(commit, a.avatarSize)
		ui.Column().Style(s.Gap(2), s.Grow(1), s.MinWidth(0)).Children(func() {
			a.commitSubjectText(commit, row)
			ui.Row().Style(s.Gap(8), s.MinWidth(0)).Children(func() {
				ui.Text(commit.ShortHash).Style(secondary, s.SingleLine(true), s.MinWidth(0))
				a.commitAuthorText(commit, row.Selected, secondary, s.MinWidth(0)).Tooltip(commit.AuthorName)
				if relTime(commit.UnixTimestamp) != "" {
					ui.Text(live(func() string { return relTime(commit.UnixTimestamp) })).
						Style(secondary, s.SingleLine(true), s.MinWidth(0))
				}
			})
		})
		a.commitDiffStatBlocks(commit, row.Selected)
	})
	a.commitRowInput(element, commit, row, func(m *ui.Menu, services uiServices) {
		// History edits move the checked-out branch, so offer those only
		// while this list shows it. Every other action uses commit directly.
		a.commitRowMenuWithHistory(m, commit, services, head)
	})
}

// branchCommitListFooter makes older-history progress and failure visible
// below the same list whose EndReached callback requested it.
func (a *app) branchCommitListFooter() {
	type footer struct {
		loading, more bool
		err           string
	}
	ui.DynamicOn(live(func() footer {
		return footer{a.branchCommitsLoadingMore, a.branchCommitsMore, a.branchCommitsMoreError}
	}), func(state footer) {
		switch {
		case state.loading:
			afterDelay(func() {
				ui.Row().Style(s.Gap(8), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
					ui.Spinner().Label(tr("Loading older commits"))
					mutedNote(tr("Loading older commits…"))
				})
			})
		case state.err != "":
			ui.Column().Style(s.Gap(2)).Children(func() {
				ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
					ui.Text(tr("Could not load older commits.")).Style(s.TextColor(s.Palette.Danger), smallText(1), s.Grow(1))
					navButton(tr("Retry")).OnClick(handler(func() { a.requestMoreBranchCommits(a.shownBranchName()) }))
				})
				ui.Text(state.err).Style(s.TextColor(s.Palette.TextMuted), smallText(2), s.SingleLine(true)).Tooltip(state.err)
			})
		case !state.more:
			mutedNote(tr("Beginning of history"))
		}
	})
}

func (a *app) selectBranchCommitFileRow(row int) {
	chooseFileTreeRow(a.branchCommitFileRows, row, &a.selectedBranchCommitFileRow, &a.selectedBranchCommitFile)
	if a.selectedBranchCommitFile >= 0 {
		return
	}
	a.branchCommitToken++
	a.branchCommitDiffHash = ""
	a.branchCommitDiffPath = ""
	a.branchCommitDiffPatch = ""
	a.branchCommitDiffState = nil
	a.branchCommitDiffMedia = nil
	a.branchCommitDiffLoading = false
	a.branchCommitDiffError = ""
}

func (a *app) branchCommitDetailViewState() commitDetailViewState {
	return commitDetailViewState{
		scope:          fileTreeBranchScope,
		tree:           true,
		message:        &a.branchCommitDetailMessage,
		requestMessage: a.requestBranchCommitMessage,
		filesHash:      &a.branchCommitFilesHash, filesLoading: &a.branchCommitFilesLoading, filesError: &a.branchCommitFilesError,
		files: &a.branchCommitFiles, fileRows: &a.branchCommitFileRows, fileList: &a.branchCommitFileList,
		selectedFileRow: &a.selectedBranchCommitFileRow, selectedFile: &a.selectedBranchCommitFile,
		filesHeight: &a.branchCommitFilesHeight, filesWidth: &a.branchCommitFilesWidth, filesCollapsed: &a.branchCommitFilesCollapsed,
		diffLoading: &a.branchCommitDiffLoading, diffError: &a.branchCommitDiffError, diffPath: &a.branchCommitDiffPath,
		diffState: &a.branchCommitDiffState, diffMedia: &a.branchCommitDiffMedia,
		requestDetails: a.requestBranchCommitFiles, requestDiff: a.requestBranchCommitFileDiff,
		selectFileRow: a.selectBranchCommitFileRow,
	}
}

// branchCommitDetailView is the third column. Its independent branch data is
// bound into the same detail body History, Graph, and Reflog render.
func (a *app) branchCommitDetailView(branch repository.Branch) {
	ui.Watch(uiRevision().Get, func(_, _ int) { a.branchDetailIsHead = branch.Head })
	room, view := s.PaddingStart(16), a.branchCommitDetailViewState()
	if view.tabbed = ui.Untrack(a.commitsStacked); view.tabbed {
		// Under the list, it keeps clear of the divider and the card's bottom.
		room = s.Padding(10, 0, 12, 0)
	}
	ui.Column().Style(s.Grow(1), s.MinWidth(0), s.MinHeight(0), s.Gap(10), room).Children(func() {
		a.commitDetailBody(func() (repository.Commit, bool) {
			if a.selectedBranchCommit >= 0 && a.selectedBranchCommit < len(a.branchCommits) {
				return a.branchCommits[a.selectedBranchCommit], true
			}
			return repository.Commit{}, false
		}, "Select a commit to see its files and diff.",
			func(commit repository.Commit) { a.commitActionBar(commit, branch.Head) },
			view)
	})
}

// unpushedCommitCount reports how many commits the checked-out branch is
// ahead of its upstream, when Git can tell.
func (a *app) unpushedCommitCount() (int, bool) {
	for _, branch := range a.snapshot.Branches {
		if !branch.Head {
			continue
		}
		ahead, _, known := aheadBehind(branch)
		if !known {
			return 0, false
		}
		count, err := strconv.Atoi(ahead)
		if err != nil {
			return 0, false
		}
		return count, true
	}
	return 0, false
}

// openMoveCommitsForm opens the dialog for moving the branch's unpushed
// commits onto a new branch.
func (a *app) openMoveCommitsForm() {
	if a.actionBusy || a.session == nil {
		return
	}
	a.moveCommitsName = ""
	a.showMoveCommitsForm = true
}

func (a *app) moveCommitsModal() {
	closeForm := func() { a.showMoveCommitsForm = false }
	a.actionDialog(func() bool { return a.confirm == nil && a.showMoveCommitsForm }, 500, "Move Commits", closeForm, func(_, _ ui.Element) {
		a.dialogHeader(branchIcon, tr("Move Unpushed Commits"), func() string {
			if count, known := a.unpushedCommitCount(); known {
				return trf("%d commit%s move; %s returns to its fork point.", count, pluralS(count), a.snapshot.Branch)
			}
			return tr("The current branch returns to where it forked from its upstream.")
		}, "Close branch form", closeForm)
		named := func() bool { return strings.TrimSpace(a.moveCommitsName) != "" }
		ui.Column().Style(s.Gap(4)).Children(func() {
			mutedNote(tr("New branch name"))
			input := textInput(bind(&a.moveCommitsName)).Placeholder(tr("feature/my-branch"))
			input.OnSubmit(handler(func() {
				if named() {
					a.beginMoveCommitsToNewBranch()
				}
			}))
			recordedField(input.Element).Label(tr("New branch name")).AutoFocus()
		})
		ui.Row().Style(s.Align(s.Center), s.Gap(12)).Children(func() {
			mutedNote(tr("Tracked edits must be committed or stashed first. Untracked files stay untouched.")).Style(s.Grow(1), s.Shrink(1))
			dialogSecondaryButton(tr("Cancel")).OnClick(handler(closeForm))
			navPrimaryButton(tr("Move")).Label(tr("Move commits")).Disabled(liveBool(func() bool { return a.actionBusy || !named() })).
				OnClick(handler(a.beginMoveCommitsToNewBranch))
		})
	})
}

func (a *app) beginMoveCommitsToNewBranch() {
	name := strings.TrimSpace(a.moveCommitsName)
	if name == "" || a.actionBusy {
		return
	}
	a.showMoveCommitsForm = false
	a.askConfirm(confirmRequest{
		title:        "Move Unpushed Commits",
		message:      trf("Move the unpushed commits from %s to %s?", a.snapshot.Branch, name),
		detail:       tr("The current branch is reset to where it forked from its upstream; the unpushed commits land on the new branch, which is checked out. Uncommitted changes stay in the working tree."),
		confirmLabel: "Move",
		run: func() {
			a.beginRepositoryActionMessage(trf("Moved unpushed commits to %s", name), "",
				func(ctx context.Context, session repository.Session) error {
					_, err := requireHistorySession(session).MoveUnpushedCommits(ctx, name)
					return err
				}, func() {
					a.moveCommitsName = ""
				})
		},
	})
}

// staleGoneBranches lists local branches whose upstream is gone on the
// remote and that carry no unpushed work of their own. They are the residue
// left behind when the merge happens on the server.
func (a *app) staleGoneBranches() []repository.Branch {
	var stale []repository.Branch
	for _, branch := range a.snapshot.Branches {
		if branch.Head || !branch.UpstreamGone {
			continue
		}
		if ahead, _, known := aheadBehind(branch); known {
			if n, err := strconv.Atoi(ahead); err == nil && n > 0 {
				continue
			}
		}
		stale = append(stale, branch)
	}
	return stale
}

func (a *app) confirmDeleteStaleBranches() {
	stale := a.staleGoneBranches()
	if len(stale) == 0 || a.actionBusy || a.session == nil {
		return
	}
	names := make([]string, 0, len(stale))
	for _, branch := range stale {
		names = append(names, branch.Name)
	}
	a.askConfirm(confirmRequest{
		title:        "Delete Stale Branches",
		message:      trf("Delete %d local branch%s whose upstream is gone?", len(stale), pluralS(len(stale))),
		detail:       strings.Join(names, ", ") + "\n\n" + tr("Branches that are not fully merged are skipped; deletions can be undone from the Safety Journal."),
		confirmLabel: "Delete",
		destructive:  true,
		run:          func() { a.deleteMergedBranches(names, tr("Deleted stale branches")) },
	})
}

// moveCommitsModal preserves existing files while committing only the branch
// movement. Tracked edits are rejected before Git runs; untracked work must
// survive even when the fork point bears a file of the same name.

// branchDistanceBadges are the badges, drawn in the caller's row, saying how far a branch is from its
// upstream and, for a local branch, from the default branch the Overview's
// Branch health compares with: the first can read zero for a branch that is far
// behind the second. The sentences are in each badge's tooltip.
func (a *app) branchDistanceBadges(branch repository.Branch) {
	insights := &a.cockpit.insights
	ui.Watch(uiRevision().Get, func(_, _ int) {
		// A failed read is not repeated.
		if insights.healthErr == "" {
			a.loadCockpitBranchHealth()
		}
	})
	upstream := ""
	if branch.UpstreamRemote != "" {
		upstream = branch.UpstreamRemote
		if branch.UpstreamBranch != "" {
			upstream += "/" + branch.UpstreamBranch
		}
	}
	if upstream != "" {
		tip := trf("Tracks %s", upstream)
		if ahead, behind, known := aheadBehind(branch); known {
			if ahead != "0" {
				tip += "\n" + aheadTooltip(branch)
			}
			if behind != "0" {
				tip += "\n" + behindTooltip(branch)
			}
			branchDistanceBadge(upstream, ahead, behind, tip)
		} else {
			pillBadge(upstream).Tooltip(tip)
			if note := upstreamUnknown(branch); note != "" {
				ui.Text(note).Style(s.TextColor(s.Palette.TextMuted))
			}
		}
	}
	type distance struct {
		base  string
		entry repository.BranchHealthEntry
	}
	ui.DynamicOn(live(func() distance {
		if !insights.healthLoaded || insights.healthGeneration != a.generation {
			return distance{}
		}
		found, ok := insights.health.Distances[branch.Name]
		name := insights.health.Default
		if ok && name != branch.Name && name != upstream && found.Ahead >= 0 && found.Behind >= 0 {
			return distance{name, found}
		}
		return distance{}
	}), func(d distance) {
		if d.base == "" {
			return
		}
		ahead, behind := strconv.Itoa(d.entry.Ahead), strconv.Itoa(d.entry.Behind)
		tip := trf("Compared with %s: ahead %s · behind %s", d.base, ahead, behind)
		if d.entry.Ahead > 0 {
			tip += "\n" + trf("Commits on this branch that %s does not have.", d.base)
		}
		if d.entry.Behind > 0 {
			tip += "\n" + trf("Commits on %s that this branch does not have.", d.base)
		}
		branchDistanceBadge(d.base, ahead, behind, tip)
	})
}

// branchDistanceBadge is the counts as coloured arrows and the ref they are
// counted against: green for commits ahead, amber for commits behind, and the
// plain text color for a side with none. The colors lean toward the text color,
// which deepens them on a light theme and lifts them on a dark one.
func branchDistanceBadge(ref, ahead, behind, tip string) {
	count := func(icon *ui.SVG, n string, color s.Color) {
		ink := themed(func(t *ui.Theme) s.Attr {
			if n == "0" {
				return s.TextColor(t.Text)
			}
			return s.TextColor(t.Resolve(color).Mix(t.Text, 0.3))
		})
		ui.Row().Style(s.Align(s.Center), s.Gap(2)).Children(func() {
			ui.Icon(icon).Style(smallText(1), ink)
			ui.Text(n).Style(smallText(1), s.FontWeight(s.Bold), ink)
		})
	}
	ui.Row().Tooltip(tip).Label(trf("Compared with %s: ahead %s · behind %s", ref, ahead, behind)).
		Style(s.Align(s.Center), s.Gap(8), s.Padding(3, 9), s.BorderWidth(1), themed(func(t *ui.Theme) s.Attr {
			return s.Of(s.Radius(chromeRadius(t.Radius+4)), s.BorderColor(t.Border.Mix(t.Text, 0.25)))
		})).Children(func() {
		count(arrowUpIcon, ahead, s.Palette.Success)
		count(arrowDownIcon, behind, s.Palette.Warning)
		ui.Text(ref).Style(smallText(1), s.SingleLine(true))
	})
}
