package app

import (
	"context"
	"errors"
	"slices"
	"strings"

	s "github.com/egoist/mygo/style"

	"github.com/egoist/mygo/ui"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

type remoteBranchRow struct {
	source int
	branch repository.RemoteBranch
}

func (a *app) visibleRemotes() []int {
	return filteredCached(&a.remoteVisibleCache, a.snapshotSeq, len(a.snapshot.Remotes), a.remoteFilter, func(source int) string {
		remote := a.snapshot.Remotes[source]
		return strings.Join(append([]string{remote.Name}, remote.URLs...), "\x00")
	})
}

func (a *app) remoteAt(row int) (repository.Remote, bool) {
	return sourceRow(a.visibleRemotes(), a.snapshot.Remotes, row)
}

func (a *app) selectRemoteRow(row int) {
	selectFilteredRow(a.visibleRemotes(), row, &a.selectedRemoteRow, &a.selectedRemote)
	a.resetRemoteBranchChoice()
}

func (a *app) syncRemoteRow() {
	syncFilteredRow(a.visibleRemotes(), &a.selectedRemoteRow, &a.selectedRemote)
	a.syncRemoteBranchRow()
}

// visibleRemoteBranches returns the selected remote's branches narrowed by
// the quick search. Each row retains its source index because repository
// actions must address the unfiltered branch slice.
func (a *app) visibleRemoteBranches() []remoteBranchRow {
	if a.selectedRemote < 0 || a.selectedRemote >= len(a.snapshot.Remotes) {
		return nil
	}
	query := strings.ToLower(strings.TrimSpace(a.remoteBranchFilter))
	branches := a.snapshot.Remotes[a.selectedRemote].Branches
	rows := make([]remoteBranchRow, 0, len(branches))
	for i, branch := range branches {
		if query == "" || strings.Contains(strings.ToLower(branch.Name), query) {
			rows = append(rows, remoteBranchRow{source: i, branch: branch})
		}
	}
	return rows
}

// remoteBranchAt returns the branch the list row names in the selected
// remote. The list asks for keys and labels before it knows the selection is
// valid, so an out-of-range read reports false instead of panicking.
func (a *app) remoteBranchAt(row int) (repository.RemoteBranch, bool) {
	rows := a.visibleRemoteBranches()
	if row < 0 || row >= len(rows) {
		return repository.RemoteBranch{}, false
	}
	return rows[row].branch, true
}

func (a *app) selectRemoteBranchRow(row int) {
	a.selectedRemoteBranchRow = row
	a.selectedRemoteBranch = -1
	rows := a.visibleRemoteBranches()
	if row >= 0 && row < len(rows) {
		a.selectedRemoteBranch = rows[row].source
	}
}

// syncRemoteBranchRow keeps the filtered list on the source branch chosen by
// snapshot restoration. If that branch is hidden, the first match becomes the
// active checkout target instead of leaving an invisible choice behind.
func (a *app) syncRemoteBranchRow() {
	rows := a.visibleRemoteBranches()
	for row, branch := range rows {
		if branch.source == a.selectedRemoteBranch {
			a.selectedRemoteBranchRow = row
			return
		}
	}
	a.selectRemoteBranchRow(0)
}

func (a *app) beginFetchRemote(remote repository.Remote) {
	if a.actionBusy || a.session == nil || a.fetchBusy() {
		return
	}
	run := a.newFetchRun(remote.Name)
	run.manual = true
	a.beginRepositoryActionMessage(trf("Fetched remote %s", remote.Name), "",
		func(_ context.Context, session repository.Session) error {
			return a.reportFetchFailure(run, a.performFetch(run, session, false))
		}, nil)
}

func (a *app) openAddRemote() {
	a.remoteOriginalName = ""
	a.remoteOriginalURL = ""
	a.remoteName = ""
	a.remoteURL = ""
	a.showRemoteForm = true
}

func (a *app) openEditRemote(remote repository.Remote) {
	a.remoteOriginalName = remote.Name
	a.remoteOriginalURL = ""
	if len(remote.URLs) > 0 {
		a.remoteOriginalURL = remote.URLs[0]
	}
	a.restoreRemoteEdit()
	a.showRemoteForm = true
}

// restoreRemoteEdit only resets the form. The configured Git remote remains
// untouched unless the user subsequently confirms Save changes.
func (a *app) restoreRemoteEdit() {
	if a.remoteOriginalName == "" {
		return
	}
	a.remoteName = a.remoteOriginalName
	a.remoteURL = a.remoteOriginalURL
}

// removeEditedRemote removes the remote the edit form is open on, after the
// usual confirmation: the way back to having none.
func (a *app) removeEditedRemote() {
	for _, remote := range a.snapshot.Remotes {
		if remote.Name == a.remoteOriginalName {
			a.confirmRemoveRemote(remote)
			return
		}
	}
}

// selectedRemoteForAction is the remote the Remotes shortcuts act on: the
// remote of the chosen remote branch, since the Branches page lists remote
// branches rather than remotes. The old remotes list's selection is the
// fallback for the places that still set it.
func (a *app) selectedRemoteForAction() (repository.Remote, bool) {
	if entry, ok := a.chosenTrackingBranch(); ok {
		return entry.remote, true
	}
	if a.selectedRemote >= 0 && a.selectedRemote < len(a.snapshot.Remotes) {
		return a.snapshot.Remotes[a.selectedRemote], true
	}
	return repository.Remote{}, false
}

func (a *app) editSelectedRemote() {
	if remote, ok := a.selectedRemoteForAction(); ok {
		a.openEditRemote(remote)
	}
}

func (a *app) fetchSelectedRemote() {
	if remote, ok := a.selectedRemoteForAction(); ok {
		a.beginFetchRemote(remote)
	}
}

func (a *app) beginUpdateRemote() {
	oldName := a.remoteOriginalName
	newName := strings.TrimSpace(a.remoteName)
	url := strings.TrimSpace(a.remoteURL)
	if oldName == "" {
		return
	}
	a.confirmAttention("Edit remote", oldName+" → "+newName+"\n"+url, "This changes the remote destination used by future fetches, pulls, and pushes.", func() {
		a.beginRepositoryActionMessage(trf("Updated remote %s", newName), "",
			func(ctx context.Context, session repository.Session) error {
				return requireBranchRemoteSession(session).UpdateRemote(ctx, oldName, newName, url)
			}, func() {
				// A changed address is fetched at once: its branches are what
				// the user wants to see next.
				a.autoFetchStopped = false
				a.fetchRemotes()
				a.moveRemoteWebURLOverride(oldName, newName)
				a.selectedRemote = selectedRemoteIndex(a.snapshot.Remotes, newName)
				a.syncRemoteRow()
				a.remoteOriginalName = ""
				a.remoteOriginalURL = ""
				a.remoteName = ""
				a.remoteURL = ""
				a.showRemoteForm = false
			})
	})
}

func (a *app) beginAddRemote() {
	name := strings.TrimSpace(a.remoteName)
	url := strings.TrimSpace(a.remoteURL)
	a.beginRepositoryActionMessage(trf("Added remote %s", name), "",
		func(ctx context.Context, session repository.Session) error {
			return requireBranchRemoteSession(session).AddRemote(ctx, name, url)
		}, func() {
			// A remote's branches show only once fetched.
			a.autoFetchStopped = false
			a.fetchRemotes()
			a.selectedRemote = selectedRemoteIndex(a.snapshot.Remotes, name)
			a.remoteManager.selected = name
			a.syncRemoteRow()
			a.remoteOriginalName = ""
			a.remoteOriginalURL = ""
			a.remoteName = ""
			a.remoteURL = ""
			a.showRemoteForm = false
		})
}

// resetRemoteBranchChoice starts the selected remote's branch list at its
// first branch, or at no branch when the selection names none. A list reports
// a change before its selection is known to be valid, so the index is checked
// here rather than trusted.
func (a *app) resetRemoteBranchChoice() {
	a.remoteBranchFilter = ""
	a.selectedRemoteBranch, a.selectedRemoteBranchRow = -1, -1
	if a.selectedRemote < 0 || a.selectedRemote >= len(a.snapshot.Remotes) {
		return
	}
	if len(a.snapshot.Remotes[a.selectedRemote].Branches) > 0 {
		a.selectedRemoteBranch, a.selectedRemoteBranchRow = 0, 0
	}
}

// currentRemoteBranchSelection is the remote branch chosen on the Branches
// page, the one the remote-branch shortcuts act on.
func (a *app) currentRemoteBranchSelection() (repository.Remote, repository.RemoteBranch, bool) {
	entry, ok := a.chosenTrackingBranch()
	return entry.remote, entry.branch, ok
}

// openRemoteBranchCheckout asks for the name of the local branch that will
// follow the remote one, then creates it and checks it out.
func (a *app) openRemoteBranchCheckout(remote repository.Remote, branch repository.RemoteBranch) {
	if a.actionBusy || a.session == nil || a.confirm != nil {
		return
	}
	// The local branch that follows it already is the one meant.
	for _, local := range a.snapshot.Branches {
		if local.UpstreamRemote == remote.Name && local.UpstreamBranch == branch.Name && !local.Head {
			a.checkoutBranch(local.Name)
			return
		}
	}
	a.remoteLocalBranch = branch.Name
	problem := func() string {
		name := strings.TrimSpace(a.remoteLocalBranch)
		if slices.ContainsFunc(a.snapshot.Branches, func(b repository.Branch) bool { return b.Name == name }) {
			return trf("A local branch named %s already exists.", name)
		}
		return refNameProblem(name)
	}
	invalid := func() bool { return strings.TrimSpace(a.remoteLocalBranch) == "" || problem() != "" }
	var request *confirmRequest
	name := bindFunc(func() string { return a.remoteLocalBranch }, func(value string) {
		a.remoteLocalBranch = value
		if request != nil {
			request.disabled = invalid()
		}
	})
	a.askConfirm(confirmRequest{
		title:        "Checkout as local branch",
		message:      trf("Create a local branch that follows %s and check it out.", remote.Name+"/"+branch.Name),
		detail:       "This changes the checked-out branch and working-tree files. Uncommitted changes may be carried across or prevent checkout.",
		confirmLabel: "Checkout",
		disabled:     invalid(), settled: true,
		fields: func() {
			recordedField(textInput(name).Element).Label(tr("Local branch name")).Style(s.Width(s.Fill)).AutoFocus()
			fieldProblem(problem)
		},
		run: func() {
			localName := strings.TrimSpace(a.remoteLocalBranch)
			a.beginRepositoryActionMessage(trf("Checked out %s/%s", remote.Name, branch.Name), "",
				func(ctx context.Context, session repository.Session) error {
					return requireBranchRemoteSession(session).CheckoutRemoteBranch(ctx, remote.Name, branch.Name, localName)
				}, nil)
		},
	})
	request = a.confirm
}

func (a *app) beginSetUpstream(remote repository.Remote, branch repository.RemoteBranch) {
	localBranch := a.currentBranchName()
	if a.actionBusy || a.session == nil || localBranch == "" {
		return
	}
	a.confirmAttention("Set upstream", localBranch+" → "+remote.Name+"/"+branch.Name, "This changes branch tracking configuration and affects future pulls and pushes.", func() {
		a.beginRepositoryActionMessage(trf("%s now tracks %s/%s", localBranch, remote.Name, branch.Name), "",
			func(ctx context.Context, session repository.Session) error {
				return requireBranchRemoteSession(session).SetUpstream(ctx, remote.Name, branch.Name, localBranch)
			}, nil)
	})
}

func (a *app) setSelectedRemoteBranchUpstream() {
	if remote, branch, ok := a.currentRemoteBranchSelection(); ok {
		a.beginSetUpstream(remote, branch)
	}
}

// checkoutSelectedRemoteBranch does what the Checkout button of the chosen
// remote branch does: check it out as a local branch. Shift+Space is the
// detached checkout (confirmCheckoutSelectedRemoteBranch).
func (a *app) checkoutSelectedRemoteBranch() {
	remote, branch, ok := a.currentRemoteBranchSelection()
	if !ok {
		return
	}
	// A local branch that follows it is checked out as it is; without one, the
	// dialog that names the new branch is the question.
	for _, local := range a.snapshot.Branches {
		if local.UpstreamRemote == remote.Name && local.UpstreamBranch == branch.Name && !local.Head {
			a.checkoutByKey(local.Name, func() { a.checkoutBranch(local.Name) })
			return
		}
	}
	a.openRemoteBranchCheckout(remote, branch)
}

func (a *app) confirmCheckoutRemoteBranch(remote repository.Remote, branch repository.RemoteBranch) {
	qualifiedName := remote.Name + "/" + branch.Name
	a.confirmCheckoutCommit(repository.Commit{
		Hash:      qualifiedName,
		ShortHash: qualifiedName,
		Subject:   qualifiedName,
	})
}

func (a *app) confirmCheckoutSelectedRemoteBranch() {
	if remote, branch, ok := a.currentRemoteBranchSelection(); ok {
		a.confirmCheckoutRemoteBranch(remote, branch)
	}
}

func remoteLocalBranch(remote repository.Remote, branch repository.RemoteBranch) repository.Branch {
	return repository.Branch{Name: remote.Name + "/" + branch.Name, DisplayName: remote.Name + "/" + branch.Name}
}

func (a *app) confirmMergeSelectedRemoteBranch() {
	if remote, branch, ok := a.currentRemoteBranchSelection(); ok {
		a.confirmMergeBranch(remoteLocalBranch(remote, branch))
	}
}

func (a *app) confirmRebaseSelectedRemoteBranch() {
	if remote, branch, ok := a.currentRemoteBranchSelection(); ok {
		a.confirmRebaseOntoBranch(remoteLocalBranch(remote, branch))
	}
}

func (a *app) confirmDeleteRemoteBranch(remote repository.Remote, branch repository.RemoteBranch) {
	if a.actionBusy || a.session == nil {
		return
	}
	qualifiedName := remote.Name + "/" + branch.Name
	detail := trf("This deletes the branch on the remote. Local branch %s is kept, but anyone tracking the remote branch will lose it.", branch.Name)
	label := "Delete"
	if isRemoteDefault(remote, branch) {
		detail, label = defaultBranchWarning(remote, branch), "Delete anyway"
	}
	a.askConfirm(confirmRequest{
		title:        "Delete Remote Branch",
		message:      trf("Delete %s on %s?", qualifiedName, remote.Name),
		detail:       detail,
		confirmLabel: label,
		destructive:  true,
		run: func() {
			a.beginRepositoryActionMessage(trf("Deleted remote branch %s", qualifiedName), "",
				func(ctx context.Context, session repository.Session) error {
					return remoteDeleteError(requireBranchRemoteSession(session).DeleteRemoteBranch(ctx, remote.Name, branch.Name), remote.Name, branch.Name)
				}, nil)
		},
	})
}

func (a *app) confirmDeleteSelectedRemoteBranch() {
	if remote, branch, ok := a.currentRemoteBranchSelection(); ok {
		a.confirmDeleteRemoteBranch(remote, branch)
	}
}

func (a *app) copySelectedRemoteBranch(services uiServices) {
	if remote, branch, ok := a.currentRemoteBranchSelection(); ok {
		a.notifyCopied(services, "remote branch", remote.Name+"/"+branch.Name)
	}
}

// remoteBranchRowMenu keeps every action on the branch named by its filtered
// row.
func (a *app) remoteBranchRowMenu(m *ui.Menu, at int, services uiServices, remote repository.Remote, branch repository.RemoteBranch) {
	m.Item(tr("Checkout as local branch")).Shortcut(a.menuKey("Remote branches", 0, ui.KeySpace)).Disabled(a.actionBusy).OnClick(handler(func() {
		a.selectRemoteBranchRow(at)
		a.openRemoteBranchCheckout(remote, branch)
	}))
	m.Item(tr("Checkout detached")).Shortcut(a.menuKey("Remote branches", ui.Shift, ui.KeySpace)).Disabled(a.actionBusy).OnClick(handler(func() {
		a.selectRemoteBranchRow(at)
		a.confirmCheckoutRemoteBranch(remote, branch)
	}))
	if a.snapshot.Branch != "" {
		qualified := remoteLocalBranch(remote, branch)
		m.Separator()
		m.Item(tr("Merge into current")).Shortcut(a.menuKey("Remote branches", ui.Shift, ui.KeyM)).Disabled(a.actionBusy).OnClick(handler(func() {
			a.selectRemoteBranchRow(at)
			a.confirmMergeBranch(qualified)
		}))
		m.Item(tr("Rebase current onto this")).Shortcut(a.menuKey("Remote branches", 0, ui.KeyR)).Disabled(a.actionBusy).OnClick(handler(func() {
			a.selectRemoteBranchRow(at)
			a.confirmRebaseOntoBranch(qualified)
		}))
		if localBranch := a.currentBranchName(); localBranch != "" {
			m.Item(trf("Set as upstream of %s", localBranch)).Shortcut(a.menuKey("Remote branches", 0, ui.KeyU)).Disabled(a.actionBusy).OnClick(handler(func() {
				a.selectRemoteBranchRow(at)
				a.beginSetUpstream(remote, branch)
			}))
		}
	}
	if a.requestCreateInApp() {
		m.Separator()
		m.Item(tr("New pull request…")).OnClick(handler(func() {
			a.openNewRequestFrom(repository.RequestBranch{Remote: remote.Name, Branch: branch.Name})
		}))
	}
	m.Separator()
	m.Item(tr("Copy full branch name")).Shortcut(a.menuKey("Remote branches", 0, ui.KeyC)).OnClick(handler(func() {
		a.notifyCopied(services, "remote branch", remote.Name+"/"+branch.Name)
	}))
	m.Separator()
	m.Item(tr("Remove from list")).Disabled(a.actionBusy || a.jjMode()).OnClick(handler(func() {
		a.selectRemoteBranchRow(at)
		a.confirmForgetRemoteBranch(remote, branch)
	}))
	m.Item(tr("Delete remote branch")).Shortcut(a.menuKey("Remote branches", ui.Shift, ui.KeyD)).Disabled(a.actionBusy).OnClick(handler(func() {
		a.selectRemoteBranchRow(at)
		a.confirmDeleteRemoteBranch(remote, branch)
	}))
}

func (a *app) confirmRemoveSelectedRemote() {
	if remote, ok := a.selectedRemoteForAction(); ok {
		a.confirmRemoveRemote(remote)
	}
}

func (a *app) confirmRemoveRemote(remote repository.Remote) {
	if a.actionBusy || a.session == nil {
		return
	}
	a.askConfirm(confirmRequest{
		title:        "Remove Remote",
		message:      trf("Remove remote %s?", remote.Name),
		detail:       "Local commits and branches are kept, but remote-tracking refs will be removed.",
		confirmLabel: "Remove",
		destructive:  true,
		run: func() {
			a.beginRepositoryActionMessage(trf("Removed remote %s", remote.Name), "",
				func(ctx context.Context, session repository.Session) error {
					return requireBranchRemoteSession(session).RemoveRemote(ctx, remote.Name)
				}, func() {
					a.autoFetchStopped = false
					a.moveRemoteWebURLOverride(remote.Name, "")
					if a.remoteOriginalName == remote.Name {
						a.showRemoteForm = false
					}
				})
		},
	})
}

// remoteRowMenu is the right-click menu for a remote row.
func (a *app) remoteRowMenu(m *ui.Menu, at int, services uiServices) {
	remote, ok := a.remoteAt(at)
	if !ok {
		return
	}
	m.Item(tr("Fetch remote")).Shortcut(a.menuKey("Remotes", 0, ui.KeyF)).Disabled(a.actionBusy).OnClick(handler(func() {
		a.selectRemoteRow(at)
		a.beginFetchRemote(remote)
	}))
	m.Item(tr("Edit remote")).Shortcut(a.menuKey("Remotes", 0, ui.KeyE)).Disabled(a.actionBusy).OnClick(handler(func() {
		a.selectRemoteRow(at)
		a.openEditRemote(remote)
	}))
	if len(remote.URLs) > 0 {
		if _, ok := forkRemoteURL(remote.URLs[0], "owner"); ok {
			m.Item(tr("Add fork remote")).Disabled(a.actionBusy).OnClick(handler(func() {
				a.selectRemoteRow(at)
				a.forkRemoteBase, a.forkRemoteOwner, a.showForkRemote = remote.URLs[0], "", true
			}))
		}
	}
	m.Separator()
	webURL := a.remoteWebAddress(remote)
	m.Item(tr("Open in browser")).Tooltip(webURL).Shortcut(a.menuKey("Remotes", 0, ui.KeyO)).Disabled(webURL == "").OnClick(handler(func() {
		a.selectRemoteRow(at)
		a.openRemoteWebURL(services, remote)
	}))
	m.Item(tr("Copy web URL")).Shortcut(a.menuKey("Remotes", 0, ui.KeyC)).Disabled(webURL == "").OnClick(handler(func() {
		a.selectRemoteRow(at)
		a.copyRemoteWebURL(services, remote)
	}))
	m.Item(tr("Edit web URL")).Shortcut(a.menuKey("Remotes", ui.Shift, ui.KeyO)).OnClick(handler(func() {
		a.selectRemoteRow(at)
		a.openEditRemoteWebURL(remote)
	}))
	m.Separator()
	if len(remote.URLs) > 0 {
		m.Item(tr("Copy URL")).OnClick(handler(func() {
			a.notifyCopied(services, "remote URL", remote.URLs[0])
		}))
		m.Separator()
	}
	m.Item(tr("Remove remote")).Shortcut(a.menuKey("Remotes", ui.Shift, ui.KeyD)).Disabled(a.actionBusy).OnClick(handler(func() {
		a.selectRemoteRow(at)
		a.confirmRemoveRemote(remote)
	}))
}

func (a *app) remoteFormModal() {
	// The title follows what the form opened for.
	ui.DynamicOn(live(func() bool { return a.remoteOriginalName != "" }), func(editing bool) {
		title, subtitle, label := "Add Remote", "Connect a repository with a short name. You can add several remotes.", "Add"
		if editing {
			title, subtitle, label = "Edit Remote", "Change this remote's name or fetch URL.", "Save"
		}
		covered := func() bool { return a.publish.open || a.confirm != nil }
		a.repositoryFormModalUnder(&a.showRemoteForm, covered, 560, title, subtitle, remotesIcon, func() {
			invalid := func() bool {
				return a.actionBusy || strings.TrimSpace(a.remoteName) == "" || strings.TrimSpace(a.remoteURL) == ""
			}
			// Enter in either field submits, as the button does.
			submit := handler(func() {
				switch {
				case invalid():
				case editing:
					a.beginUpdateRemote()
				default:
					a.beginAddRemote()
				}
			})
			ui.Column().Style(s.Gap(10)).Children(func() {
				name := textInput(bind(&a.remoteName)).Placeholder(tr("origin"))
				name.OnSubmit(safeEvent0(submit))
				recordedField(name.Element).Label(tr("Remote name")).AutoFocus()
				address := textInput(bind(&a.remoteURL)).Placeholder(tr("git@example.com:team/project.git"))
				address.OnSubmit(safeEvent0(submit))
				recordedField(address.Element).Label(tr("Remote URL"))
			})
			busy := liveBool(func() bool { return a.actionBusy })
			ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
				if !editing {
					dialogSecondaryButton(tr("Create online…")).
						Tooltip(tr("Create a repository on GitHub, GitLab or Gitea and add it here")).
						Disabled(busy).OnClick(handler(func() {
						a.showRemoteForm = false
						a.openPublishRepository()
					}))
				}
				if editing {
					dialogSecondaryButton(tr("Remove remote")).Style(s.TextColor(s.Palette.Danger)).
						Disabled(busy).OnClick(handler(a.removeEditedRemote))
					// Only an edited form has anything to restore.
					ui.Show(live(func() bool {
						return a.remoteName != a.remoteOriginalName || a.remoteURL != a.remoteOriginalURL
					}), func() {
						dialogSecondaryButton(tr("Restore original")).
							Tooltip(tr("Restore the remote name and fetch URL saved in Git.")).
							Disabled(busy).OnClick(handler(a.restoreRemoteEdit))
					})
				}
				ui.Spacer()
				dialogSecondaryButton(tr("Cancel")).Disabled(busy).OnClick(handler(func() { a.showRemoteForm = false }))
				navPrimaryButton(tr(label)).Disabled(liveBool(invalid)).OnClick(safeEvent0(submit))
			})
		}, nil, nil)
	})
}

// beginFetchRemoteBranchToLocal fetches one remote branch into the local branch
// of the same name, creating it when there is none, and stays where it is.
func (a *app) beginFetchRemoteBranchToLocal(remote repository.Remote, branch repository.RemoteBranch) {
	if a.actionBusy || a.session == nil {
		return
	}
	remoteName, branchName := remote.Name, branch.Name
	a.beginRepositoryActionMessage(trf("Fetched %s/%s into local branch %s", remoteName, branchName, branchName), "",
		func(ctx context.Context, session repository.Session) error {
			fetcher, ok := session.(repository.RemoteBranchFetchSession)
			if !ok {
				return errors.New("this repository cannot fetch a single branch here")
			}
			return fetcher.FetchRemoteBranchToLocal(ctx, remoteName, branchName)
		}, nil)
}

// confirmFetchAndCheckoutRemoteBranch fetches a remote branch and switches to
// its local branch in one step.
func (a *app) confirmFetchAndCheckoutRemoteBranch(remote repository.Remote, branch repository.RemoteBranch) {
	if a.actionBusy || a.session == nil {
		return
	}
	remoteName, branchName := remote.Name, branch.Name
	a.askConfirm(confirmRequest{
		title:        tr("Fetch and check out"),
		message:      trf("Fetch %s/%s and check it out?", remoteName, branchName),
		detail:       tr("This changes the checked-out branch and working-tree files. Uncommitted changes may be carried across or prevent checkout."),
		confirmLabel: tr("Fetch and check out"),
		run: func() {
			a.beginRepositoryActionMessage(trf("Fetched and checked out %s/%s", remoteName, branchName), "",
				func(ctx context.Context, session repository.Session) error {
					fetcher, ok := session.(repository.RemoteBranchFetchSession)
					if !ok {
						return errors.New("this repository cannot fetch a single branch here")
					}
					return fetcher.FetchAndCheckoutRemoteBranch(ctx, remoteName, branchName)
				}, nil)
		},
	})
}
