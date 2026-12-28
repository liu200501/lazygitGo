package app

import (
	"context"
	"errors"
	"net/url"
	"slices"
	"strings"

	"github.com/egoist/mygo/ui"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

// webProvider is the hosting service behind a repository's web address: a
// well-known host, else the configured account of that host. Empty is a host
// nothing is known of.
func (a *app) webProvider(web string) string {
	host := hostingHostname(web)
	if provider := publicHostingServers[publicHostingServer(host)]; provider != "" {
		return provider
	}
	for _, account := range a.settings.HostingAccounts {
		if host != "" && hostingHostname(account.URL) == host {
			return account.Provider
		}
	}
	return ""
}

// branchWebURL is a remote branch's page on its hosting site, or empty when the
// remote has no web address or the site no such page.
func (a *app) branchWebURL(remoteName, branch string) string {
	if remoteName == "" || branch == "" {
		return ""
	}
	for _, remote := range a.snapshot.Remotes {
		if remote.Name != remoteName {
			continue
		}
		web := strings.TrimRight(a.remoteWebAddress(remote), "/")
		if web == "" {
			return ""
		}
		path := escapePathKeepingSlashes(branch)
		switch a.webProvider(web) {
		case hostingProviderGitHub:
			return web + "/tree/" + path
		case hostingProviderGitea:
			return web + "/src/branch/" + path
		case hostingProviderBitbucket:
			if bitbucketServerWebBase(web) {
				return web + "/browse?at=" + url.QueryEscape("refs/heads/"+branch)
			}
			return web + "/branch/" + path
		case hostingProviderGerrit:
			return ""
		}
		return web + "/-/tree/" + path
	}
	return ""
}

func (a *app) hasRemoteBranches() bool {
	return slices.ContainsFunc(a.snapshot.Remotes, func(remote repository.Remote) bool { return len(remote.Branches) > 0 })
}

func (a *app) compareBranchWithUpstream(branch repository.Branch) {
	if branch.UpstreamRemote == "" || branch.UpstreamBranch == "" {
		return
	}
	a.showComparison("refs/remotes/"+branch.UpstreamRemote+"/"+branch.UpstreamBranch, "refs/heads/"+branch.Name, compareModeBranch)
}

// withRefCommit reads the commit a ref is on now and hands it over, so that
// what is confirmed and what is done are the same commit.
func (a *app) withRefCommit(ref string, use func(repository.Commit)) {
	if a.actionBusy || a.session == nil {
		return
	}
	reader, ok := a.session.(repository.RefCommitSession)
	if !ok {
		return
	}
	generation, ctx := a.generation, a.repositoryWork.Context()
	go func() {
		defer a.recoverBackground()
		commit, err := reader.RefCommit(ctx, ref)
		a.update(func() {
			if generation != a.generation {
				return
			}
			if err != nil {
				a.notifyError(err)
				return
			}
			use(commit)
		})
	}()
}

func (a *app) tagBranchTip(branch repository.Branch) {
	ref := "refs/heads/" + branch.Name
	if branch.DetachedHead {
		ref = "HEAD"
	}
	a.withRefCommit(ref, a.openCommitTagForm)
}

// resetToRefItems moves the checked-out branch to a ref: another branch, or its
// own upstream.
func (a *app) resetToRefItems(m *ui.Menu, ref string, upstream bool) {
	labels := []string{"Soft reset current branch to this", "Mixed reset current branch to this", "Hard reset current branch to this"}
	if upstream {
		labels = []string{"Soft reset to upstream", "Mixed reset to upstream", "Hard reset to upstream"}
	}
	for i, mode := range []repository.ResetMode{repository.ResetSoft, repository.ResetMixed, repository.ResetHard} {
		m.Item(tr(labels[i])).Disabled(a.actionBusy || a.snapshot.Operation != "").OnClick(handler(func() {
			a.withRefCommit(ref, func(commit repository.Commit) { a.confirmResetCommit(commit, mode) })
		}))
	}
}

// openSetUpstream asks which remote branch a local branch follows.
func (a *app) openSetUpstream(branch repository.Branch) {
	if a.actionBusy || a.session == nil || a.confirm != nil {
		return
	}
	entries := map[string]remoteBranchEntry{}
	var choices []contributorBranchChoice
	for _, remote := range a.snapshot.Remotes {
		for _, candidate := range remote.Branches {
			if candidate.Name == "HEAD" {
				continue
			}
			entry := remoteBranchEntry{remote: remote, branch: candidate}
			entries[entry.ref()] = entry
			choices = append(choices, contributorBranchChoice{branch: entry.ref(), label: entry.ref()})
		}
	}
	// What it follows now, else the remote branch of its own name.
	name := ""
	if entry, ok := a.remoteCounterpart(branch); ok {
		name = entry.ref()
	}
	valid := func() bool { _, ok := entries[name]; return ok }
	var request *confirmRequest
	choose := func(ref string) {
		name = strings.TrimSpace(ref)
		if request != nil {
			request.disabled = !valid()
		}
		redraw()
	}
	a.askConfirm(confirmRequest{
		title:        "Set upstream",
		message:      trf("Choose the remote branch %s follows.", branch.Name),
		detail:       "This changes branch tracking configuration and affects future pulls and pushes.",
		confirmLabel: "Set upstream",
		disabled:     !valid(), settled: true,
		// Enter picks a branch in the list.
		multiline: true,
		fields: func() {
			a.branchPickerWith(branchPickerSpec{
				fill: true, height: 32, shown: func() string { return name },
				label: tr("Remote branch"), placeholder: tr("Choose a remote branch"),
				choices: func() []contributorBranchChoice { return choices },
				text:    func(choice contributorBranchChoice) string { return choice.branch },
				choose:  func(ref, _ string) { choose(ref) },
				typed:   choose, limit: 50,
			})
		},
		run: func() {
			entry, ok := entries[name]
			if !ok {
				return
			}
			a.beginRepositoryActionMessage(trf("%s now tracks %s/%s", branch.Name, entry.remote.Name, entry.branch.Name), "",
				func(ctx context.Context, session repository.Session) error {
					return requireBranchRemoteSession(session).SetUpstream(ctx, entry.remote.Name, entry.branch.Name, branch.Name)
				}, nil)
		},
	})
	request = a.confirm
}

// confirmPushBranches publishes several branches, each to where its own
// settings send it.
func (a *app) confirmPushBranches(names []string) {
	if a.actionBusy || a.session == nil || len(names) == 0 {
		return
	}
	requests := make([]repository.PushHookRequest, 0, len(names))
	for _, name := range names {
		requests = append(requests, repository.PushHookRequest{Branch: name})
	}
	a.askConfirm(confirmRequest{
		title:        "Push branches",
		message:      trf("Push %d branches?", len(names)),
		detail:       branchNameList(names) + "\n\n" + tr("They are pushed one after another, and a refused push stops the rest."),
		confirmLabel: "Push",
		run: func() {
			a.guardPushRequests(requests, func() {
				a.beginRepositoryActionMessage(trf("Pushed %d branches", len(names)), "", func(ctx context.Context, session repository.Session) error {
					return requireBranchRemoteSession(session).PushStack(ctx, names)
				}, a.requestPushed)
			})
		},
	})
}

// confirmPushUpTo shows which commits a push that stops at commit sends.
func (a *app) confirmPushUpTo(commit repository.Commit) {
	if a.actionBusy || a.session == nil {
		return
	}
	pusher, ok := a.session.(repository.PushUpToSession)
	if !ok {
		return
	}
	generation, ctx := a.generation, a.repositoryWork.Context()
	go func() {
		defer a.recoverBackground()
		push, err := pusher.PreviewPushUpTo(ctx, commit.Hash)
		a.update(func() {
			if generation != a.generation {
				return
			}
			if err != nil {
				a.notifyError(err)
				return
			}
			a.askPushUpTo(push)
		})
	}()
}

func (a *app) askPushUpTo(push repository.PushUpTo) {
	detail := trf("%d later commits stay local.", push.Kept)
	if push.Kept == 0 {
		detail = tr("This is the latest commit, so the whole branch is pushed.")
	}
	a.askConfirm(confirmRequest{
		title:        "Push Up to This Commit",
		message:      trf("Push %d commits to %s?", push.Total, push.Remote+"/"+push.Target),
		detail:       detail,
		confirmLabel: "Push",
		notice: func() confirmNotice {
			return confirmNotice{title: tr("Commits to push"), items: push.Subjects, commitRows: true}
		},
		run: func() {
			a.guardPushRequest(repository.PushHookRequest{
				Branch: push.Branch, Head: push.Hash, Remote: push.Remote, Target: push.Target,
			}, func() {
				a.beginRepositoryActionMessage(trf("Pushed %d commits", push.Total), "", func(ctx context.Context, session repository.Session) error {
					pusher, ok := session.(repository.PushUpToSession)
					if !ok {
						return errors.New("this repository cannot push part of a branch")
					}
					return pusher.PushUpTo(ctx, push)
				}, a.requestPushed)
			})
		},
	})
}

// beginRebaseFrom opens the rebase plan of commit and every later one, to
// reorder, squash or drop before anything runs.
func (a *app) beginRebaseFrom(commit repository.Commit) {
	if a.actionBusy || a.session == nil || a.snapshot.Operation != "" || len(commit.Parents) == 0 {
		return
	}
	target := commit.Parents[0]
	a.rebasePlanError = ""
	var prepared repository.RebasePlan
	a.beginRepositoryActionMessage("", "", func(ctx context.Context, session repository.Session) error {
		plans, err := a.rebasePlans(session)
		if err != nil {
			return err
		}
		// A marked base belongs to a rebase onto another branch, not to this one.
		prepared, err = plans.PrepareRebasePlan(ctx, repository.RebasePlanOptions{TargetRef: target})
		if err == nil && !slices.ContainsFunc(prepared.Steps, func(step repository.OperationStep) bool {
			return step.Hash != "" && (strings.HasPrefix(commit.Hash, step.Hash) || strings.HasPrefix(step.Hash, commit.Hash))
		}) {
			// The Graph lists other branches' commits too, and a plan leaves
			// merges out.
			return errors.New(tr("The rebase plan does not include this commit. It is a merge, or not on the current branch."))
		}
		return err
	}, func() {
		a.rebaseDraft = &prepared
		a.rebaseModalOpen = true
		a.openDraftRebasePlan()
	})
}

// checkoutableBranchesAt are the local branches on the commit other than the
// checked-out one.
func (a *app) checkoutableBranchesAt(commit repository.Commit) []string {
	var names []string
	for _, ref := range commit.Refs() {
		if ref.Kind == repository.CommitRefBranch && !a.checkedOutRef(ref) {
			names = append(names, ref.Name)
		}
	}
	return names
}

// commitRefsMenu offers what can be done with each branch and tag on the commit.
func (a *app) commitRefsMenu(m *ui.Menu, commit repository.Commit, services uiServices) {
	refs := slices.DeleteFunc(slices.Clone(commit.Refs()), func(ref repository.CommitRef) bool {
		return ref.Kind == repository.CommitRefHead || ref.Name == "" || strings.HasSuffix(ref.Name, "/HEAD")
	})
	if len(refs) == 0 {
		return
	}
	m.Submenu(tr("Branches and tags"), func(sub *ui.Menu) {
		for _, ref := range refs {
			sub.Submenu(ref.Name, func(one *ui.Menu) { a.commitRefMenu(one, ref, services) })
		}
	})
}

func (a *app) commitRefMenu(m *ui.Menu, ref repository.CommitRef, services uiServices) {
	busy := a.actionBusy || !a.canMutateGitWorkspace()
	item := func(label string, disabled bool, run func()) {
		m.Item(tr(label)).Disabled(disabled).OnClick(handler(run))
	}
	join := func(branch repository.Branch) {
		item("Merge into current", busy, func() { a.confirmMergeBranch(branch) })
		item("Rebase current onto this", busy || a.snapshot.Branch == "", func() { a.confirmRebaseOntoBranch(branch) })
	}
	switch ref.Kind {
	case repository.CommitRefBranch:
		at := slices.IndexFunc(a.snapshot.Branches, func(b repository.Branch) bool { return b.Name == ref.Name })
		if at >= 0 && !a.checkedOutRef(ref) {
			branch := a.snapshot.Branches[at]
			item("Checkout", busy, func() { a.checkoutBranch(branch.Name) })
			join(branch)
			m.Separator()
			item("Delete branch", busy, func() { a.confirmDeleteBranch(branch) })
			m.Separator()
		}
		item("Show in Branches", !a.sectionVisible(sectionBranches), func() { a.revealBranch(ref.Name) })
		item("Copy branch name", false, func() { a.notifyCopied(services, "branch name", ref.Name) })
	case repository.CommitRefRemote:
		for _, remote := range a.snapshot.Remotes {
			for _, branch := range remote.Branches {
				if entry := (remoteBranchEntry{remote: remote, branch: branch}); entry.ref() == ref.Name {
					item("Checkout as local branch", busy, func() { a.openRemoteBranchCheckout(remote, branch) })
					join(remoteLocalBranch(remote, branch))
					m.Separator()
				}
			}
		}
		item("Copy branch name", false, func() { a.notifyCopied(services, "branch name", ref.Name) })
	case repository.CommitRefTag:
		for _, tag := range a.snapshot.Tags {
			if tag.Name == ref.Name {
				a.pushTagItem(m, tag.Name)
				item("Delete tag", a.actionBusy || !a.canFetchAndTag(), func() { a.confirmDeleteTag(tag) })
				m.Separator()
				break
			}
		}
		item("Copy tag name", false, func() { a.notifyCopied(services, "tag name", ref.Name) })
	}
}

// pushTagItem offers to push the tag to the only remote, or to one of several.
func (a *app) pushTagItem(m *ui.Menu, name string) {
	remotes := a.snapshot.Remotes
	disabled := a.actionBusy || !a.canFetchAndTag() || len(remotes) == 0
	if len(remotes) < 2 {
		m.Item(tr("Push tag")).Disabled(disabled).OnClick(handler(func() { a.confirmPushTag(name, remotes[0].Name) }))
		return
	}
	m.Submenu(tr("Push tag to"), func(sub *ui.Menu) {
		for _, remote := range remotes {
			sub.Item(remote.Name).Disabled(disabled).OnClick(handler(func() { a.confirmPushTag(name, remote.Name) }))
		}
	})
}
