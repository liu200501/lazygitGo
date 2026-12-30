package app

import (
	"context"
	"errors"
	"strings"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

// pickChoices are the options a cherry-pick or a revert is confirmed with. The
// parent of a merge commit is the dialog's choice; the rest are cards.
type pickChoices struct {
	noCommit, recordOrigin bool
	parent                 int
}

func (a *app) pickParentLabel(hash string) string {
	short := hash[:min(7, len(hash))]
	for _, commit := range a.snapshot.Commits {
		if commit.Hash == hash {
			return short + " · " + shorten(commit.Subject, 72)
		}
	}
	return short
}

// addPickOptions puts the options in the request, when the session has them. A
// commit is only asked for its parent when it is a merge on its own.
func (a *app) addPickOptions(request *confirmRequest, commits []repository.Commit, revert bool) *pickChoices {
	chosen := &pickChoices{}
	if _, ok := a.session.(repository.PickOptionsSession); !ok {
		return chosen
	}
	if len(commits) == 1 && len(commits[0].Parents) > 1 {
		request.choice, request.choiceLabel = &chosen.parent, "Compare the merge commit with"
		for i, parent := range commits[0].Parents {
			request.choices = append(request.choices, confirmChoice{trf("Changes against parent %d", i+1), a.pickParentLabel(parent)})
		}
	}
	request.options = func() {
		confirmOptionCard(&chosen.noCommit, "Do not commit", func() string {
			return tr("The changes are staged for you to review, edit and commit yourself.")
		})
		if !revert {
			confirmOptionCard(&chosen.recordOrigin, "Record the original commit", func() string {
				if chosen.noCommit {
					return tr("Only used when the cherry-pick makes the commit.")
				}
				return tr("Adds “cherry picked from commit …” to the message (-x).")
			})
		}
	}
	return chosen
}

func (c *pickChoices) options() repository.PickOptions {
	options := repository.PickOptions{NoCommit: c.noCommit, RecordOrigin: c.recordOrigin && !c.noCommit}
	if c.parent > 0 {
		options.Mainline = c.parent + 1
	}
	return options
}

func commitLines(commits []repository.Commit) string {
	lines := make([]string, 0, len(commits))
	for _, commit := range commits {
		lines = append(lines, commit.ShortHash+" "+commit.Subject)
	}
	return strings.Join(lines, "\n")
}

// confirmCherryPickCommits asks before applying the commits, newest first as
// the history lists them, onto the checked-out branch.
func (a *app) confirmCherryPickCommits(commits []repository.Commit, then func()) {
	if a.actionBusy || a.session == nil || len(commits) == 0 {
		return
	}
	request := confirmRequest{
		title:   "Cherry-pick Commit",
		message: trf("Cherry-pick %d commits onto %s?", len(commits), a.checkoutName()),
		detail: commitLines(commits) + "\n\n" +
			tr("Commits are applied oldest first. If a conflict occurs, resolve it and continue, or abort the operation."),
		confirmLabel: "Cherry-pick",
	}
	done := trf("Cherry-picked %d commits", len(commits))
	if len(commits) == 1 {
		request.message = trf("Cherry-pick %s onto %s?", commits[0].ShortHash, a.checkoutName())
		request.detail = commits[0].Subject
		done = trf("Cherry-picked %s", commits[0].ShortHash)
	}
	chosen := a.addPickOptions(&request, commits, false)
	request.run = func() {
		options := chosen.options()
		if options.NoCommit {
			done = tr("Staged the cherry-picked changes; commit them to finish")
		}
		a.beginRepositoryActionMessage(done, "", func(ctx context.Context, session repository.Session) error {
			if options != (repository.PickOptions{}) {
				picker, ok := session.(repository.PickOptionsSession)
				if !ok {
					return errors.New("this repository cannot cherry-pick with options")
				}
				return picker.CherryPickWith(ctx, commits, options)
			}
			if len(commits) == 1 {
				return requireHistorySession(session).CherryPickCommit(ctx, commits[0])
			}
			return requireHistorySession(session).CherryPickCommits(ctx, commits)
		}, then)
	}
	a.askConfirm(request)
}

// confirmRevertCommits asks before adding one commit that undoes each of the
// commits, newest first, so a later change is not reverted onto its base.
func (a *app) confirmRevertCommits(commits []repository.Commit, then func()) {
	if a.actionBusy || a.session == nil || len(commits) == 0 {
		return
	}
	request := confirmRequest{
		title:   "Revert Selected Commits",
		message: trf("Revert %d selected commits on %s?", len(commits), a.checkoutName()),
		detail: commitLines(commits) + "\n\n" +
			tr("A new commit undoes each one, newest first. If a conflict occurs, resolve it and continue, or abort the operation."),
		confirmLabel: "Revert",
	}
	done := trf("Reverted %d commits", len(commits))
	if len(commits) == 1 {
		request.title = "Revert Commit"
		request.message = trf("Create a commit on %s that reverts %s?", a.checkoutName(), commits[0].ShortHash)
		request.detail = commits[0].Subject
		done = trf("Reverted %s", commits[0].ShortHash)
	}
	chosen := a.addPickOptions(&request, commits, true)
	request.run = func() {
		options := chosen.options()
		if options.NoCommit {
			done = tr("Staged the reverted changes; commit them to finish")
		}
		a.beginRepositoryActionMessage(done, "", func(ctx context.Context, session repository.Session) error {
			if options != (repository.PickOptions{}) {
				picker, ok := session.(repository.PickOptionsSession)
				if !ok {
					return errors.New("this repository cannot revert with options")
				}
				return picker.RevertWith(ctx, commits, options)
			}
			if len(commits) == 1 {
				return requireHistorySession(session).RevertCommit(ctx, commits[0])
			}
			return requireHistorySession(session).RevertCommits(ctx, commits)
		}, then)
	}
	a.askConfirm(request)
}
