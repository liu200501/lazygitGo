package app

// What a page read to show, such as a diff with its highlighting and pictures,
// is let go of once the page is no longer on screen. Drawing the page again
// finds it missing and reads it again. The user's choices and whatever holds
// edits stay.

// releaseSectionData is called as a page of the repository is left.
func (a *app) releaseSectionData(section int) {
	switch section {
	case sectionCode:
		a.dropCodeSearch()
	case sectionChanges:
		a.releaseFileDiff()
	case sectionReflog:
		a.clearCommitDiff()
		a.cutReflog(commitListKept)
	case sectionHistory, sectionGraph, sectionTags:
		a.clearCommitDiff()
	case sectionBranches:
		a.branchCommitToken++
		a.branchCommitDiffHash, a.branchCommitDiffPath, a.branchCommitDiffPatch = "", "", ""
		a.branchCommitDiffState, a.branchCommitDiffMedia = nil, nil
		a.branchCommitDiffLoading, a.branchCommitDiffError = false, ""
		a.cutBranchCommits(commitListKept)
	case sectionStash:
		a.stashDiffHash, a.stashDiffPath, a.stashDiffPatch = "", "", ""
		a.stashDiffState, a.stashDiffMedia = nil, nil
		a.stashDiffLoading, a.stashDiffError = false, ""
	case sectionWorktrees:
		state := &a.worktreeChanges
		state.token++
		state.diffHash, state.diffPath, state.diffPatch = "", "", ""
		state.diffState, state.diffMedia = nil, nil
		state.diffLoading, state.diffError = false, ""
		a.cutWorktreeCommits(commitListKept)
	case sectionCompare:
		a.clearCompareDiff()
		a.resetCompareCommitDiff()
	case sectionJournal:
		a.dropJournalDiff()
	case sectionPullRequests:
		a.changeRequests.diffCache = nil
		a.commentPictures.clear()
	case sectionIssues:
		a.commentPictures.clear()
	}
	a.filePathsMemo, a.fileTreeRowsMemo = nil, nil
}

// releaseFileDiff drops the diff of the working tree, unless it is being edited
// or worked on.
func (a *app) releaseFileDiff() {
	if a.fileEditing || a.conflictState != nil || a.lineSelectMode || a.actionBusy || a.diffEdit.diff != nil {
		return
	}
	if row, ok := a.detailChange(); ok && (a.diffEdit.on[row.file.Path] || a.unsavedFile(row.file.Path)) {
		return
	}
	a.resetFileDiff()
	a.diffStale = nil
}

// releaseHidden is called as the app's tab is hidden: nothing of it is on
// screen, so every page gives up what it read.
func (a *app) releaseHidden() {
	a.keepReadingPlace()
	a.hideCommitLists()
	a.hideCodeFiles()
	a.releaseMarkdownPictures()
	a.releaseLanguageFiles()
	a.lineHistoryCache, a.lineHistoryOrder = nil, nil
	for section := range workspaceSectionIDs {
		a.releaseSectionData(section)
	}
	releaseMemory()
}
