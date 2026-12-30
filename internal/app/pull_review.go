package app

import (
	"context"
	"time"

	"github.com/egoist/mygo/ui"

	s "github.com/egoist/mygo/style"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

// pullAsConfigured is a pull that follows the repository's own settings.
const pullAsConfigured repository.PullStrategy = 0

// pullReviewAvailable says a pull can look at the remote first.
func (a *app) pullReviewAvailable() bool {
	return a.pushReviewAvailable()
}

// confirmPull asks the remote before it pulls. When the remote has commits this
// branch lacks, the dialog lists them, and says what each way of bringing them
// in does when the branch has commits of its own; when it has none, a plain
// question stands in.
func (a *app) confirmPull() {
	if a.settings.PullWithoutAsking {
		if a.actionBusy || a.session == nil || a.confirm != nil || a.pushReview.open {
			return
		}
		a.pullNow()
		return
	}
	if a.pullReviewAvailable() {
		a.openPullReview()
		return
	}
	a.confirmPullPlain()
}

// confirmPullPlain is the plain question a pull asks when there is nothing to
// look over.
func (a *app) confirmPullPlain() {
	a.confirmAttention("Pull", a.snapshot.Branch,
		"This integrates upstream changes into the current branch and working tree. Git may merge or rebase, and conflicts may require resolution.", a.pullNow)
}

// pullNow pulls as the repository is configured, with nothing asked first.
func (a *app) pullNow() {
	a.beginRepositoryActionMessage(tr("Pulled the latest changes"), "", func(ctx context.Context, s repository.Session) error { return requireBranchRemoteSession(s).Pull(ctx) }, nil)
}

// pullChecking says a pull is asking the remote what it has, before any
// dialog shows.
func (a *app) pullChecking() bool {
	trackUI()
	p := &a.pushReview
	return p.open && p.pull && p.loading
}

func (a *app) openPullReview() {
	if a.actionBusy || a.session == nil || a.confirm != nil || a.pushReview.open {
		return
	}
	session, ok := a.session.(repository.PushReviewSession)
	if !ok {
		a.confirmPullPlain()
		return
	}
	token := a.pushReview.token + 1
	// The dialog stays out of sight while the remote is asked: it opens only
	// when there is something to show, and a short answer takes its place
	// otherwise, so a large window never fills with a dialog that closes again.
	a.pushReview = pushReviewState{open: true, loading: true, quiet: true, pull: true, token: token, commit: pushAllCommits}
	d := &a.pushReview.detail
	d.selectedRow, d.selected = -1, -1
	d.filesHeight, d.filesWidth = 150, 300
	d.fileList.Selected = &d.selectedRow
	d.fileList.Key = func(row int) any { return fileTreeKey(d.fileRows, row) }
	d.fileList.Label = func(row int) string { return fileTreeLabel(d.fileRows, row) }
	a.readPullReview(token, session)
}

// readPullReview asks the remote what it has, then decides: nothing new falls
// back to the plain question, anything else opens the dialog.
func (a *app) readPullReview(token uint64, session repository.PushReviewSession) {
	generation := a.generation
	ctx := a.repositoryWork.Context()
	current := func() bool {
		return a.pushReview.open && a.pushReview.pull && a.pushReview.token == token && a.generation == generation
	}
	go func() {
		defer a.recoverBackground()
		review, err := session.PushReview(ctx)
		var fetchErr error
		if err == nil && review.CanPull {
			fetchCtx, cancel := context.WithTimeout(ctx, time.Minute)
			fetchErr = session.FetchForPush(fetchCtx, review)
			cancel()
			if fetchErr == nil {
				review, err = session.PushReview(ctx)
			}
		}
		a.update(func() {
			if !current() {
				return
			}
			// Anything the review cannot say (no upstream, a detached HEAD, an
			// unreadable branch) is for the plain pull to report.
			if err != nil || !review.CanPull {
				a.closePushReview()
				a.confirmPullPlain()
				return
			}
			if review.BehindTotal == 0 {
				a.closePushReview()
				if fetchErr != nil {
					a.sayRemoteUnchecked(review, fetchErr)
				} else {
					a.sayNothingToPull(review)
				}
				return
			}
			p := &a.pushReview
			a.showPushReview(review)
			p.tab, p.loading, p.quiet = 1, false, false
			if fetchErr != nil {
				p.fetchError = safeError(fetchErr)
			}
		})
	}()
}

// sayNothingToPull is the short answer when the remote has nothing this branch
// lacks. A branch ahead of it says so, since that is for a push.
func (a *app) sayNothingToPull(review repository.PushReview) {
	request := confirmRequest{
		title:         "Nothing to pull",
		message:       trf("%s has no commits that %s does not have.", review.Remote+"/"+review.Target, review.Branch),
		confirmLabel:  "OK",
		informational: true,
		icon:          pushIcon,
	}
	if review.Total > 0 {
		request.detail = trf("%s is %d commits ahead. Push to publish them.", review.Branch, review.Total)
	}
	a.askConfirm(request)
}

// sayRemoteUnchecked tells why the remote could not be asked, so whether there is
// something to pull is not known. The pull itself may still work: it can ask for
// a password, which the look before it does not.
func (a *app) sayRemoteUnchecked(review repository.PushReview, fetchErr error) {
	reason, known := a.remoteAccessToast(fetchErr, a.openGitCommandLog)
	if !known {
		reason, known = a.gitFailureToast(fetchErr, a.openGitCommandLog)
	}
	if !known {
		reason = appToast{title: "The remote could not be checked", description: safeError(fetchErr)}
	}
	request := confirmRequest{
		title:        reason.title,
		message:      reason.description,
		detail:       trf("Whether there is something to pull is not known. As of the last fetch, %s has no commits that %s does not have.", review.Remote+"/"+review.Target, review.Branch),
		confirmLabel: "Pull anyway",
		warning:      true,
		icon:         pushIcon,
		run:          a.pullNow,
	}
	if reason.action != "" && reason.action != "View log" {
		request.alternativeLabel, request.alternative = reason.action, reason.onAction
	}
	a.askConfirm(request)
}

// runReviewedPull brings the remote's commits in the way the user chose: the
// branch's own setting for a plain pull, or a merge or a rebase.
func (a *app) runReviewedPull(strategy repository.PullStrategy) {
	if a.actionBusy || !a.pushReview.open || a.pushReview.loading {
		return
	}
	a.closePushReview()
	a.beginRepositoryActionMessage(tr("Pulled the latest changes"), "", func(ctx context.Context, session repository.Session) error {
		branch := requireBranchRemoteSession(session)
		if strategy == pullAsConfigured {
			return branch.Pull(ctx)
		}
		return branch.PullWithStrategy(ctx, strategy)
	}, nil)
}

// pullWarnings are what the reader should know before pulling.
func (a *app) pullWarnings() []string {
	r := a.pushReview.review
	var warnings []string
	if r.Total > 0 && r.BehindTotal > 0 {
		warnings = append(warnings, trf("This branch has %d commits the remote does not, and the remote has %d this branch does not. Rebase replays yours on top of the remote's. Merge joins the two with a merge commit.", r.Total, r.BehindTotal))
	}
	rewritten := 0
	for _, commit := range r.Behind {
		if commit.Rewritten {
			rewritten++
		}
	}
	if rewritten > 0 && rewritten == r.BehindTotal {
		warnings = append(warnings, tr("The remote's commits are older versions of yours, as after a rebase or an amend. Pulling brings them back; a force push would replace them instead."))
	}
	if r.BehindTotal > len(r.Behind) {
		warnings = append(warnings, trf("Only the newest %d of %d remote commits are listed.", len(r.Behind), r.BehindTotal))
	}
	return warnings
}

func (a *app) pullFooter() {
	ready := func() bool { p := &a.pushReview; return !p.loading && p.err == "" && !a.actionBusy }
	diverged := func() bool { return a.pushReview.review.Total > 0 }
	ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).Children(func() {
		ui.Spacer()
		dialogSecondaryButton(tr("Cancel")).OnClick(handler(a.closePushReview))
		ui.Show(live(diverged), func() {
			dialogSecondaryButton(tr("Pull (merge)")).Disabled(liveBool(func() bool { return !ready() })).
				Tooltip(tr("Join the remote's commits with yours in a merge commit")).
				OnClick(handler(func() { a.runReviewedPull(repository.PullMerge) }))
			navPrimaryButton(tr("Pull (rebase)")).Disabled(liveBool(func() bool { return !ready() })).
				Tooltip(tr("Replay your commits on top of the remote's. This rewrites your local commits")).
				OnClick(handler(func() { a.runReviewedPull(repository.PullRebase) }))
		}, func() {
			navPrimaryButton(tr("Pull")).Disabled(liveBool(func() bool { return !ready() })).
				OnClick(handler(func() { a.runReviewedPull(pullAsConfigured) }))
		})
	})
}
