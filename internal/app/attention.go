package app

import (
	"context"
	"slices"
	"strings"
	"time"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

// beginFetch is the single repository-fetch entry shared by toolbar,
// keyboard and Command Catalog actions.
func (a *app) beginFetch() {
	if !a.canFetchAndTag() || a.actionBusy || a.session == nil || a.fetchBusy() {
		return
	}
	run, prune := a.newFetchRun(""), a.settings.FetchPrune
	run.manual = true
	a.beginRepositoryActionMessage(tr(a.fetchSuccessMessage()), "", func(_ context.Context, session repository.Session) error {
		return a.reportFetchFailure(run, a.performFetch(run, session, prune))
	}, func() {
		a.lastFetched, a.lastAutoFetch, a.autoFetchStopped = time.Now(), time.Now(), false
	})
}

// reversibleWithoutConfirmation names the attention actions that run at once:
// each is undone with Undo or by one opposite action, and loses nothing.
var reversibleWithoutConfirmation = map[string]bool{"Stash": true, "Checkout": true}

// confirmAttention is shared by every entry point for operations that need
// review. Capture their targets before opening the modal, rather than reading
// the current row or form again after the user confirms.
func (a *app) confirmAttention(title, target, detail string, run func()) {
	if a.actionBusy || a.session == nil {
		return
	}
	if reversibleWithoutConfirmation[title] {
		// What these do can be taken back (Undo for a checkout, a stash pop,
		// deleting a tag), and the form or menu the user just used was the
		// decision: a second dialog only slows them down.
		run()
		return
	}
	a.askConfirm(confirmRequest{
		title:        title,
		message:      target,
		detail:       tr(detail),
		confirmLabel: "Continue",
		destructive:  title == "Amend commit",
		run:          run,
	})
}

// pushNeedsRemote is whether the checked-out branch has no upstream and the
// repository no remote to give it one.
func (a *app) pushNeedsRemote() bool {
	if len(a.snapshot.Remotes) > 0 || !a.noRemoteBranches() {
		return false
	}
	for _, branch := range a.snapshot.Branches {
		if branch.Head {
			return !branch.DetachedHead && branch.UpstreamRemote == ""
		}
	}
	return false
}

func (a *app) confirmPush() {
	if a.actionBusy || a.session == nil || a.confirm != nil {
		return
	}
	// A new local repository has nowhere to push: ask for the remote first.
	if a.pushNeedsRemote() {
		a.openAddRemote()
		return
	}
	if a.settings.PushWithoutAsking {
		// No window; the push still goes through the hooks (guardPush).
		a.pushBranches(nil)
		return
	}
	if a.pushReviewAvailable() {
		a.openPushReview(false)
		return
	}
	session := a.session
	generation := a.generation
	// Preflight only gathers preview information. It must not mark an actual
	// push as running before its confirmation has even appeared.
	var stack, foreign []string
	a.confirmAttention("Push", a.snapshot.Branch,
		"This publishes local commits to the remote branch. Review the destination and commits before continuing.",
		func() { a.pushBranches(stack) })
	request := a.confirm
	request.disabled = true
	parent := a.repositoryWork.Context()
	go func() {
		defer a.recoverBackground()
		ctx, cancel := context.WithTimeout(parent, 10*time.Second)
		defer cancel()
		discovered, _ := requireBranchRemoteSession(session).StackedBranches(ctx)
		others, _ := requireBranchRemoteSession(session).UnpushedForeignAuthors(ctx)
		a.update(func() {
			// A close, accepted confirmation, or a different repository invalidates
			// this preview. In particular, cancellation cannot open it again.
			if generation != a.generation || a.confirm != request {
				return
			}
			stack, foreign = discovered, others
			a.completePushConfirmation(request, discovered)
			a.addForeignAuthorsNotice(request, foreign)
		})
	}()
}

// addForeignAuthorsNotice tells which other email addresses the push would
// publish, so a private address is noticed before it is public.
func (a *app) addForeignAuthorsNotice(request *confirmRequest, emails []string) {
	if len(emails) == 0 {
		return
	}
	shown := emails
	if len(shown) > 5 {
		shown = append(append([]string(nil), shown[:5]...), trf("and %d more", len(emails)-5))
	}
	request.detail += "\n\n" + tr("These commits are by other email addresses than the one in your Git configuration:") +
		"\n" + strings.Join(shown, "\n")
}

func (a *app) completePushConfirmation(request *confirmRequest, stack []string) {
	request.disabled = false
	if len(stack) == 0 {
		return
	}
	request.detail = trf("This pushes %d stacked branch%s below %s first, then %s itself.", len(stack), pluralS(len(stack)), a.snapshot.Branch, a.snapshot.Branch) +
		"\n\n" + strings.Join(stack, " → ") + " → " + a.snapshot.Branch +
		"\n\n" + tr("Each push publishes that branch's unpushed commits. Nothing is force-pushed.")
}

// pushBranches is called only by the accepted confirmation, with the preview
// finished. Its actionBusy/Working transition therefore describes real work.
func (a *app) pushBranches(stack []string) {
	requests := make([]repository.PushHookRequest, 0, len(stack)+1)
	for _, name := range append(slices.Clone(stack), a.snapshot.Branch) {
		requests = append(requests, repository.PushHookRequest{Branch: name})
	}
	a.guardPushRequests(requests, func() { a.pushBranchesNow(stack) })
}

func (a *app) pushBranchesNow(stack []string) {
	if len(stack) == 0 {
		a.beginRepositoryActionMessage(tr("Pushed the branch"), "", func(ctx context.Context, s repository.Session) error { return requireBranchRemoteSession(s).Push(ctx) }, a.requestPushed)
		return
	}
	branch := a.snapshot.Branch
	a.beginRepositoryActionMessage(trf("Pushed %s and %d stacked branch%s", branch, len(stack), pluralS(len(stack))), "", func(ctx context.Context, s repository.Session) error {
		if err := requireBranchRemoteSession(s).PushStack(ctx, stack); err != nil {
			return err
		}
		if err := requireBranchRemoteSession(s).Push(ctx); err != nil {
			return &repository.StackPushError{Branch: branch, Pushed: stack, Err: err}
		}
		return nil
	}, a.requestPushed)
}

// confirmPushFollowTags pushes the branch carrying the tags that point at the
// pushed commits, like git push --follow-tags.
func (a *app) confirmPushFollowTags() {
	if a.pushReviewAvailable() {
		a.openPushReview(true)
		return
	}
	a.confirmAttention("Push with tags", a.snapshot.Branch,
		"This publishes the branch like a normal push, and also pushes the tags that point at the commits being pushed.", func() {
			a.guardPush(a.snapshot.Branch, false, true, func() {
				a.beginRepositoryActionMessage(tr("Pushed the branch with its tags"), "", func(ctx context.Context, s repository.Session) error {
					return requireBranchRemoteSession(s).PushFollowTags(ctx)
				}, a.requestPushed)
			})
		})
}

func pluralS(n int) string {
	if n == 1 {
		return ""
	}
	// These source strings give Spanish and French the same regular -s
	// plural suffix as English. Chinese and Japanese translations keep the
	// placeholder for formatting compatibility but must not display it.
	switch currentLanguage {
	case defaultLanguage, "es", "fr":
		return "s"
	default:
		return ""
	}
}

func (a *app) confirmPullStrategy(strategy repository.PullStrategy) {
	title := "Pull with merge"
	detail := "Fetch the upstream branch and merge it into the current branch. This creates a merge commit when needed, and conflicts may require resolution. It does not change your Git configuration."
	if strategy == repository.PullRebase {
		title = "Pull with rebase"
		detail = "Fetch the upstream branch and replay your local commits onto its tip. This rewrites your local commit history, and conflicts may require resolution. It does not change your Git configuration."
	}
	a.confirmAttention(title, a.snapshot.Branch, detail, func() {
		a.beginRepositoryActionMessage(tr("Pulled the latest changes"), "", func(ctx context.Context, s repository.Session) error {
			return requireBranchRemoteSession(s).PullWithStrategy(ctx, strategy)
		}, nil)
	})
}

func (a *app) confirmContinueOperation() {
	if a.actionBusy || a.session == nil || hasConflictedFiles(a.snapshot.Files) ||
		!a.operationCan(repository.OperationActionContinue) {
		return
	}
	operation := a.snapshot.Operation
	expected := snapshotOperationFingerprint(a.snapshot)
	state := a.snapshot.OperationState
	historyPatch := state != nil && state.HistoryPatch != nil
	request := confirmRequest{
		title:        "Continue Operation",
		message:      trf("Continue the %s?", operation),
		detail:       "Git will carry on with the resolved files and finish or resume the operation.",
		confirmLabel: "Continue",
	}
	// A merge ends in a commit: the user words it here, from Git's own message.
	var message *string
	if state != nil && state.Type == repository.OperationTypeMerge {
		message = new(string)
		*message = mergeCommitMessage(state.MergeMessage)
		request.title, request.message = "Commit Merge", trf("Finish the %s with this message:", operation)
		request.detail, request.confirmLabel = "Ctrl/Cmd+Enter commits. A blank message keeps Git's own.", "Commit merge"
		request.input, request.inputLabel = message, "Merge commit message"
	}
	request.run = func() {
		text := ""
		if message != nil {
			text = strings.TrimSpace(*message)
		}
		{
			a.beginRepositoryActionMessage(tr("Continued the operation"), "", func(ctx context.Context, session repository.Session) error {
				if operations, ok := session.(repository.OperationSession); ok && text != "" {
					return operations.DriveOperation(ctx, repository.OperationDriveOptions{
						Action: repository.OperationActionContinue, ExpectedFingerprint: expected, Message: text,
					})
				}
				return driveOperation(ctx, session, repository.OperationActionContinue, expected)
			}, func() {
				if historyPatch {
					a.clearCustomPatch()
				}
			})
		}
	}
	// Only a merge needs words from the user; rebase, cherry-pick and revert
	// continue on the click itself.
	if message == nil {
		request.run()
		return
	}
	a.askConfirm(request)
}

// mergeCommitMessage is Git's prepared merge message without the comment lines
// it adds for the conflicts, which a commit would strip anyway.
func mergeCommitMessage(raw string) string {
	var kept []string
	for _, line := range strings.Split(raw, "\n") {
		if !strings.HasPrefix(line, "#") {
			kept = append(kept, line)
		}
	}
	return strings.TrimSpace(strings.Join(kept, "\n"))
}
