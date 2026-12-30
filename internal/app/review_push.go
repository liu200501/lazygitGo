package app

import (
	"context"
	"slices"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/FleetingEcho/lazygitGo/internal/forge"
	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

// gerritProject says the open repository is reviewed on Gerrit, known from its
// configuration before the list has loaded.
func (a *app) gerritProject() bool {
	if provider := a.changeRequests.provider; provider != "" {
		return provider == forge.Gerrit
	}
	account, bound := a.boundHostingAccount()
	return bound && account.Provider == hostingProviderGerrit
}

// canPushForReview says the repository can send changes to Gerrit. The push
// signs in as Git does, so a token that only reads does not stop it.
func (a *app) canPushForReview() bool {
	_, ok := a.session.(repository.ReviewPushSession)
	return ok && !a.jjMode() && a.canMutateGitWorkspace() && a.gerritProject()
}

// reviewRemote is the remote on the Gerrit server: the one git-review names
// "gerrit" first, then the one requests are read from.
func (a *app) reviewRemote() string {
	account, bound := a.boundHostingAccount()
	var names []string
	for _, remote := range a.snapshot.Remotes {
		host := hostingHostname(a.remoteWebAddress(remote))
		if !bound || host == hostingHostname(account.URL) || slices.Contains(account.Aliases, host) {
			names = append(names, remote.Name)
		}
	}
	for _, name := range []string{"gerrit", a.requestRemoteName()} {
		if slices.Contains(names, name) {
			return name
		}
	}
	if len(names) > 0 {
		return names[0]
	}
	return a.requestRemoteName()
}

// reviewPushTargets are the remote's branches, the usual main ones first.
func (a *app) reviewPushTargets(remote string) []string {
	var targets []string
	for _, r := range a.snapshot.Remotes {
		if r.Name != remote {
			continue
		}
		for _, branch := range r.Branches {
			if branch.Name == "HEAD" {
				continue
			}
			targets = append(targets, branch.Name)
		}
	}
	slices.SortStableFunc(targets, func(x, y string) int { return mainBranchRank(x) - mainBranchRank(y) })
	return targets
}

func mainBranchRank(name string) int {
	switch name {
	case "main":
		return 0
	case "master":
		return 1
	}
	return 2
}

// openReviewPush asks which branch the new commits are reviewed for, and shows
// them, before pushing them to Gerrit. The push takes what was shown, never
// what is checked out by then.
func (a *app) openReviewPush() {
	session, ok := a.session.(repository.ReviewPushSession)
	if !ok || a.actionBusy || a.confirm != nil || !a.canPushForReview() {
		return
	}
	remote := a.reviewRemote()
	targets := a.reviewPushTargets(remote)
	if len(targets) == 0 {
		a.notify("info", "Push for review", tr("No branch of the Gerrit remote is known here. Fetch it first."))
		return
	}
	var (
		target  string
		review  repository.ReviewPush
		request *confirmRequest
		cancel  context.CancelFunc = func() {}
		reading int
	)
	loading := confirmNotice{title: tr("Loading commits"), busy: true}
	notice := loading
	branch, generation, parent := a.snapshot.Branch, a.generation, a.repositoryWork.Context()
	read := func() {
		cancel()
		ctx, stop := context.WithTimeout(parent, 30*time.Second)
		cancel = stop
		reading++
		token, chosen := reading, target
		notice, request.disabled = loading, true
		go func() {
			defer a.recoverBackground()
			defer stop()
			if chosen == "" {
				if chosen = session.ReviewTarget(ctx, remote); !slices.Contains(targets, chosen) {
					chosen = targets[0]
				}
			}
			found, err := session.ReviewPush(ctx, remote, chosen)
			a.update(func() {
				if a.generation != generation || a.confirm != request || token != reading {
					return
				}
				target = chosen
				if err != nil {
					notice = confirmNotice{title: safeError(err), warn: true}
					return
				}
				review, notice = found, reviewPushNotice(found)
				request.disabled = found.Total == 0
			})
		}()
	}
	a.askConfirm(confirmRequest{
		title:        "Push for review",
		message:      "Each commit becomes a change on Gerrit. The target branch itself does not move until the change is submitted.",
		confirmLabel: "Push",
		disabled:     true,
		settled:      true,
		icon:         pushIcon,
		cancelCheck:  func() { cancel() },
		notice:       func() confirmNotice { return notice },
		fields: func() {
			muted := s.TextColor(s.Palette.TextMuted)
			ui.Row().Style(s.Gap(6), s.Align(s.Center), s.Wrap(true)).Children(func() {
				ui.Text(tr("From")).Style(muted)
				pillBadge(branch).Style(s.SingleLine(true), s.MaxWidth(220), s.MinWidth(0)).Label(branch).Tooltip(branch)
				ui.Text(tr("into")).Style(muted)
				pillBadge(remote).Style(s.SingleLine(true), s.MaxWidth(140), s.MinWidth(0)).Label(remote).Tooltip(remote)
				branchField("Target branch", func() string { return target }, func(v string) {
					if v != "" && v != target {
						target = v
						read()
					}
				}, func() []string { return targets })
			})
		},
		run: func() { a.pushForReview(branch, review) },
	})
	request = a.confirm
	read()
}

func reviewPushNotice(r repository.ReviewPush) confirmNotice {
	if r.Total == 0 {
		return confirmNotice{title: tr("There is nothing to review: the target branch has all of these commits.")}
	}
	n := confirmNotice{title: trf("Commits to review: %d", r.Total)}
	missing := 0
	for _, commit := range r.Commits {
		row := commit.Hash[:min(8, len(commit.Hash))] + "  " + commit.Subject
		if !commit.ChangeID {
			missing++
			row += " · " + tr("no Change-Id")
		}
		n.items = append(n.items, row)
	}
	if r.Total > len(r.Commits) {
		n.items = append(n.items, trf("Only the first %d commits are shown", len(r.Commits)))
	}
	if missing > 0 {
		// A server can be set to do without, so this warns and does not stop.
		n.warn = true
		n.title += "\n" + trf("Commits without a Change-Id: %d. Gerrit usually refuses them. Install its commit-msg hook, then amend them.", missing)
	}
	return n
}

func (a *app) pushForReview(branch string, review repository.ReviewPush) {
	a.guardPushRequest(repository.PushHookRequest{
		Branch: branch, Remote: review.Remote, Target: "refs/for/" + review.Target, Head: review.Head,
	}, func() {
		a.beginRepositoryActionMessage(trf("Pushed to %s for review", review.Target), "", func(ctx context.Context, session repository.Session) error {
			return session.(repository.ReviewPushSession).PushForReview(ctx, review)
		}, a.refreshChangeRequests)
	})
}
