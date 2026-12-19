package app

import (
	"strings"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

// A merge ends in the ordinary commit box: Git's own merge message is put in it
// when the merge stops, and committing concludes the merge. There is no
// separate Continue for a merge.

// mergeInProgress reports whether the repository is in the middle of a merge.
func (a *app) mergeInProgress() bool {
	state := a.snapshot.OperationState
	return state != nil && state.Type == repository.OperationTypeMerge
}

// commitBlockedByOperation says an operation other than a merge is stopped, as
// a rebase, a cherry-pick or a revert is: its commit is made by Continue, and an
// ordinary one is refused while it lasts.
func (a *app) commitBlockedByOperation() bool {
	return a.snapshot.Operation != "" && !a.mergeInProgress()
}

// mergeCommitReady reports whether the merge can be committed now: every
// conflict is resolved, even if the resolutions left the index equal to HEAD,
// which still commits as a merge.
func (a *app) mergeCommitReady() bool {
	return a.mergeInProgress() && !hasConflictedFiles(a.snapshot.Files)
}

// seedMergeMessage fills the commit box with Git's prepared merge message once
// per merge, unless the user has already typed one. When the merge ends, a
// message still as it was filled in is taken out again.
func (a *app) seedMergeMessage() {
	state := a.snapshot.OperationState
	if state == nil || state.Type != repository.OperationTypeMerge {
		if a.mergeSeededFor != "" && a.commitSummary+"\n"+a.commitBody == a.mergeSeededText {
			a.commitSummary, a.commitBody = "", ""
		}
		a.mergeSeededFor, a.mergeSeededText = "", ""
		return
	}
	if a.mergeSeededFor == state.IncomingSHA {
		return
	}
	a.mergeSeededFor = state.IncomingSHA
	if strings.TrimSpace(a.commitSummary) != "" || strings.TrimSpace(a.commitBody) != "" {
		return
	}
	summary, body, _ := strings.Cut(mergeCommitMessage(state.MergeMessage), "\n")
	a.commitSummary, a.commitBody = summary, strings.TrimSpace(body)
	a.mergeSeededText = a.commitSummary + "\n" + a.commitBody
}

// operationGuidance is the line under an interrupted operation's conflict count.
func (a *app) operationGuidance() string {
	if a.mergeInProgress() {
		return tr("Resolve each file and mark it resolved, then commit to finish the merge.")
	}
	return tr("Resolve each file and mark it resolved, then Continue.")
}
