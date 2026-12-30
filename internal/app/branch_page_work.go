package app

import "context"

// branchPageWork is the context of what the Branches page reads.
type branchPageWork struct {
	ctx    context.Context
	cancel context.CancelFunc
}

// branchPageContext is ended as the Branches page is left, or its repository.
func (a *app) branchPageContext() context.Context {
	if work := &a.branchPage; work.ctx == nil || work.ctx.Err() != nil {
		work.ctx, work.cancel = context.WithCancel(a.repositoryWork.Context())
	}
	return a.branchPage.ctx
}

// stopSectionReads ends what a section still reads for itself as it is left.
func (a *app) stopSectionReads(section int) {
	switch section {
	case sectionWorktrees:
		a.clearWorktreeStatuses()
		a.stopWorktreeCommits()
	case sectionBranches:
		a.stopBranchReads()
	case sectionGraph, sectionHistory:
		a.stopGraphReads()
	}
}

// stopBranchReads ends the reads of the Branches page. What was read stays, and
// what was not is asked for again when the page is next shown.
func (a *app) stopBranchReads() {
	if a.branchPage.cancel == nil {
		return
	}
	a.branchPage.cancel()
	a.branchPage = branchPageWork{}

	if a.branchCommitsLoading {
		if hash := commitHashAt(a.branchCommits, a.selectedBranchCommit); hash != "" {
			a.branchCommitsKeep = hash
		} else if a.resume.branchCommitPending {
			a.branchCommitsKeep = a.resume.BranchCommit
		}
		a.branchCommitsBranch = ""
	}
	if a.branchCommitsLoading || a.branchCommitsLoadingMore {
		a.branchCommitsToken++
		a.branchCommitsLoading, a.branchCommitsLoadingMore = false, false
	}
	if a.branchCommitFilesLoading || a.branchCommitDiffLoading {
		a.branchCommitToken++
	}
	if a.branchCommitFilesLoading {
		a.branchCommitFilesHash, a.branchCommitFilesLoading = "", false
	}
	if a.branchCommitDiffLoading {
		a.branchCommitDiffHash, a.branchCommitDiffPath, a.branchCommitDiffLoading = "", "", false
	}
	if a.branchCommitDetailMessage.loading {
		a.branchCommitDetailMessage.reset()
	}
	if a.branchTipsLoading {
		a.branchTipsToken++
		a.branchTipsLoading = false
	}

	tools := &a.branchTools
	if tools.notesLoading {
		tools.notesRun++
		tools.notesLoading = false
	}
	if tools.conflictsLoading {
		// Not cancelBranchConflicts, after which the scan is not run again.
		tools.conflictsRun++
		tools.conflictsLoading, tools.conflictsCancel = false, nil
	}
	if tools.squashLoading {
		tools.squashRun++
		tools.squashLoading, tools.squashSeq = false, 0
	}
}
