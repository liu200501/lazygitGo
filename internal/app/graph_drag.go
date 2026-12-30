package app

import (
	"github.com/egoist/mygo/ui"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

// Dragging a branch's row in the Graph, or one of its labels, onto another
// branch's row asks to merge the one dragged into the one it is dropped on, and
// offers to rebase it there instead. Any two branches do: the one that changes is
// checked out first when it is not, which the dialog says.

// graphBranchDrag is the branch being dragged and the commit it is on. A row
// without a branch drags an empty one, so that a drop can say what is missing.
type graphBranchDrag struct {
	ref    repository.CommitRef
	commit string
	// hint is where the row dragged says what a drop would ask: its copy covers
	// the row under it. A label is small, and leaves that to the row: nil.
	hint *ui.Signal[string]
}

func (a *app) graphDragAllowed() bool {
	return a.session != nil && !a.actionBusy && a.canMutateGitWorkspace()
}

func (a *app) checkedOutRef(ref repository.CommitRef) bool {
	return ref.Kind == repository.CommitRefBranch && ref.Name == a.snapshot.Branch
}

// graphDropTarget is the branch of commit a dragged one would be joined with:
// the checked-out one if it is there, else a local one before a remote one.
func (a *app) graphDropTarget(dragged graphBranchDrag, commit repository.Commit) (target repository.CommitRef, ok bool) {
	if dragged.commit == commit.Hash || dragged.ref.Name == "" {
		return target, false
	}
	return a.graphBranchOf(commit)
}

// graphBranchOf is the branch a whole commit row stands for.
func (a *app) graphBranchOf(commit repository.Commit) (target repository.CommitRef, ok bool) {
	rank := func(ref repository.CommitRef) int {
		switch {
		case a.checkedOutRef(ref):
			return 3
		case ref.Kind == repository.CommitRefBranch:
			return 2
		case ref.Kind == repository.CommitRefRemote:
			return 1
		}
		return 0
	}
	for _, ref := range commit.Refs() {
		if rank(ref) > 0 && (!ok || rank(ref) > rank(target)) {
			target, ok = ref, true
		}
	}
	return target, ok
}

// graphDropHint says on the row under the pointer what a drop there asks.
func (a *app) graphDropHint(dragged graphBranchDrag, commit repository.Commit) string {
	target, ok := a.graphDropTarget(dragged, commit)
	switch {
	case !ok:
		return ""
	case target.Kind == repository.CommitRefBranch:
		return trf("Merge %s into %s?", dragged.ref.Name, target.Name)
	case dragged.ref.Kind == repository.CommitRefBranch:
		return trf("Rebase %s onto %s?", dragged.ref.Name, target.Name)
	}
	return tr("One of the two has to be a local branch")
}

func (a *app) dropGraphBranch(dragged graphBranchDrag, commit repository.Commit) {
	target, ok := a.graphDropTarget(dragged, commit)
	if dragged.commit == commit.Hash || !a.graphDragAllowed() {
		return
	}
	if !ok {
		a.notify("", "Drop a branch on another branch", "Both rows need a branch label to merge or rebase.")
		return
	}
	if a.snapshot.Operation != "" {
		a.notify("", "Finish the current operation first",
			"Commit or abort the merge or other operation in progress, then try again.")
		return
	}
	branch := func(ref repository.CommitRef) repository.Branch {
		return repository.Branch{Name: ref.Name, DisplayName: ref.Name}
	}
	local := dragged.ref.Kind == repository.CommitRefBranch
	switch {
	case target.Kind == repository.CommitRefBranch:
		a.confirmMergeInto(branch(dragged.ref), target.Name)
		if local {
			a.offerInstead("Rebase instead", func() { a.confirmRebaseOf(dragged.ref.Name, branch(target)) })
		}
	case local:
		// Only a push changes a remote branch, so there is nothing to merge into.
		a.confirmRebaseOf(dragged.ref.Name, branch(target))
	default:
		a.notify("", "One of the two has to be a local branch", "Drop the remote branch on a local one, or check it out first.")
	}
}

// offerInstead gives the open confirmation another way to go.
func (a *app) offerInstead(label string, run func()) {
	request := a.confirm
	if request == nil {
		return
	}
	request.alternativeLabel = tr(label)
	request.alternative = func() {
		if request.cancelCheck != nil {
			request.cancelCheck()
		}
		run()
	}
}
