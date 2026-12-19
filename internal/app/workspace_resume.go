package app

import (
	"slices"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

// Store navigation only. No document text, diffs, commands, or checked boxes
// are needed to return to a view. Resolve identities against fresh data.
type workspacePosition struct {
	Section                            string
	History, Graph, BranchFilter       repository.CommitFilter
	HistoryDefault, GraphDefault       bool
	Branch, RemoteBranch, BranchSearch string
	BranchList                         branchListFilter
	Commit, FirstCommit, CommitFile    string
	Row, FirstRow                      int
	File, FileSearch                   string
	Staged, IgnoreUntracked            bool
	FileStatus                         changesStatusFilter
	FirstChange, FirstStaged           int
	DiffY                              *float64
	Code                               string
	Line, Column                       int
	CodeY                              float64
}

type workspaceResume struct {
	workspacePosition
	active, branchPending bool
	branchCommitPending   bool
	commitToken           uint64
}

func loadWorkspacePosition(dir string, session repository.Session, snapshot repository.Snapshot, path string) workspaceResume {
	if dir == "" || snapshot.Root == "" {
		return workspaceResume{}
	}
	location := openedLocation(session, snapshot, path)
	mode, ok := session.(interface{ JJ() bool })
	file := workspaceFile(dir, location.String(), ok && mode.JJ(), "position")
	var p workspacePosition
	if readWorkspaceData(file, &p) != nil || !slices.Contains(workspaceSectionIDs, p.Section) {
		return workspaceResume{}
	}
	return workspaceResume{workspacePosition: p, active: true}
}

func (a *app) saveWorkspacePosition() {
	if !a.settings.RestoreWorkspace || a.state != stateReady || a.session == nil || a.editorOnlyWorkspace() ||
		a.workspaceTab < 0 || a.workspaceTab >= len(workspaceSectionIDs) {
		return
	}
	path := a.workspaceDataPath("position")
	if path == "" {
		return
	}
	selected := a.captureSelection("")
	p := workspacePosition{
		Section:        workspaceSectionIDs[a.workspaceTab],
		History:        pageCommitFilter(a.historyFilter.applied, sectionHistory),
		Graph:          pageCommitFilter(a.graphFilter.applied, sectionGraph),
		HistoryDefault: a.historyFilter.defaulted || a.historyFilter.pending,
		GraphDefault:   a.graphFilter.defaulted || a.graphFilter.pending,
		BranchFilter:   pageCommitFilter(a.branchFilter, sectionBranches),
		Branch:         selected.branch, RemoteBranch: a.selectedRemoteRef, BranchSearch: a.branchSearch, BranchList: a.branchListFilterApplied,
		File: selected.path, Staged: selected.staged, FileSearch: a.fileSearch, FileStatus: a.fileStatusFilter, IgnoreUntracked: a.ignoreUntracked,
	}
	saveDiff := func(state *editor.DiffState) {
		if state != nil && state.ViewportHeight() > 0 {
			y := state.ScrollY()
			p.DiffY = &y
		}
	}
	switch a.workspaceTab {
	case sectionHistory, sectionGraph:
		p.Row, p.Commit = a.selectedCommit, selected.commit
		p.FirstRow, _ = a.commitList.Visible()
		p.FirstCommit = commitHashAt(a.visibleCommits(), p.FirstRow)
		if p.Commit != "" && a.commitFilesHash == p.Commit && a.selectedCommitFile >= 0 && a.selectedCommitFile < len(a.commitFiles) {
			p.CommitFile = a.commitFiles[a.selectedCommitFile].Path
			if a.commitDiffHash == p.Commit && a.commitDiffPath == p.CommitFile {
				saveDiff(a.commitDiffState)
			}
		}
	case sectionBranches:
		p.Row = a.selectedBranchCommit
		p.Commit = commitHashAt(a.branchCommits, p.Row)
		p.FirstRow, _ = a.branchCommitList.Visible()
		p.FirstCommit = commitHashAt(a.branchCommits, p.FirstRow)
		if p.Commit != "" && a.branchCommitFilesHash == p.Commit && a.selectedBranchCommitFile >= 0 && a.selectedBranchCommitFile < len(a.branchCommitFiles) {
			p.CommitFile = a.branchCommitFiles[a.selectedBranchCommitFile].Path
			if a.branchCommitDiffHash == p.Commit && a.branchCommitDiffPath == p.CommitFile {
				saveDiff(a.branchCommitDiffState)
			}
		}
	case sectionChanges:
		p.FirstChange, _ = a.fileList.Visible()
		p.FirstStaged, _ = a.stagedList.Visible()
		if row, ok := a.selectedChange(); ok && a.diffKey == row.file.Path+"\x00"+row.sideKey() {
			saveDiff(a.diffState)
		}
	case sectionCode:
		if doc := a.activeCodeDocument(); doc != nil && doc.loaded && !doc.readOnly && !doc.binary && doc.state != nil {
			pos := doc.state.CursorPos()
			p.Code, p.Line, p.Column, p.CodeY = doc.path, pos.Line+1, pos.Col, doc.state.ScrollY()
		}
	}
	if err := writeWorkspaceData(path, p); err != nil && a.commandLog != nil {
		a.commandLog.Note(tr("Could not save workspace position") + " " + safeError(err))
	}
}

func (a *app) resumeWorkspace(fallback int) {
	p := &a.resume
	target := slices.Index(workspaceSectionIDs, p.Section)
	if target < 0 || !a.sectionVisible(target) {
		target = fallback
		p.Commit, p.DiffY = "", nil
	}
	a.fileSearch, a.ignoreUntracked = p.FileSearch, p.IgnoreUntracked
	if p.FileStatus <= changesStatusUntracked {
		a.fileStatusFilter = p.FileStatus
	}
	a.branchFilter = pageCommitFilter(p.BranchFilter, sectionBranches)
	a.branchSearch, a.branchListFilterApplied = p.BranchSearch, p.BranchList
	a.changeRows = a.changeRowsFrom(a.snapshot.Files)
	a.selectedFile = changeRowIndex(a.changeRows, p.File, p.Staged)
	if a.selectedFile < 0 {
		a.selectedFile = firstChangeFile(a.changeRows)
	}
	if target == sectionChanges {
		sections := a.changeSectionsOf(a.changeRows)
		queueScroll(&a.fileList, p.FirstChange, len(sections.changes))
		queueScroll(&a.stagedList, p.FirstStaged, len(sections.staged))
	}
	a.setWorkspaceTab(target)
	p.branchPending = true
	a.resumeBranch()
	if target == sectionGraph && p.Commit != "" {
		a.graphHeadSeen = a.snapshot.HeadHash
	}
	a.prepareResumeQuery(sectionHistory, p.History, p.HistoryDefault)
	a.prepareResumeQuery(sectionGraph, p.Graph, p.GraphDefault)
	// Keep the shared opening read when both pages follow the same branch.
	h, g := &a.historyFilter, &a.graphFilter
	if h.defaulted && g.defaulted && h.applied == g.applied {
		h.limit, g.limit = max(h.limit, g.limit), max(h.limit, g.limit)
		a.runCommitFilterQueries("", true, sectionHistory, sectionGraph)
	} else {
		for _, section := range []int{sectionHistory, sectionGraph} {
			if a.commitQueryFor(section).narrows() {
				a.runCommitFilter(section, "")
			}
		}
	}
	if isCommitSection(target) && p.Commit != "" {
		p.commitToken = a.commitQueryFor(target).token
	}
}

// A progressive open has no branch rows until the details snapshot arrives.
func (a *app) resumeBranch() {
	p := &a.resume
	if !p.branchPending || len(a.snapshot.Branches) == 0 && len(a.snapshot.Remotes) == 0 {
		return
	}
	p.branchPending = false
	a.selectedBranch = selectedBranchIndex(a.snapshot.Branches, p.Branch)
	a.selectedRemoteRef = p.RemoteBranch
	a.syncBranchRow()
	if a.workspaceTab != sectionBranches || p.Section != workspaceSectionIDs[sectionBranches] {
		return
	}
	branch := a.selectedRemoteRef
	if branch == "" && a.selectedBranch >= 0 && a.selectedBranch < len(a.snapshot.Branches) {
		branch = a.snapshot.Branches[a.selectedBranch].Name
	}
	if p.Commit != "" && branch != "" && (branch == p.Branch || branch == p.RemoteBranch) {
		a.branchCommitsKeep = p.Commit
		p.branchCommitPending = true
		a.branchCommitsLimit = p.pageLimit()
	}
}

// Avoid unbounded log reads even if a position file was damaged.
func (p workspacePosition) pageLimit() int {
	const maxDepth = 5000
	row := min(maxDepth-repository.SnapshotCommitLimit, max(0, p.Row, p.FirstRow))
	return row + repository.SnapshotCommitLimit
}

func (a *app) prepareResumeQuery(target int, filter repository.CommitFilter, follow bool) {
	p := &a.resume
	q := a.commitQueryFor(target)
	filter = pageCommitFilter(filter, target)
	if follow {
		ref := a.followedRef()
		if ref == "" && a.snapshot.HeadHash != "" {
			ref = a.snapshot.Branch
			if a.snapshot.Head != "" {
				ref = "HEAD"
			}
		}
		filter = repository.CommitFilter{Branch: ref}
		q.defaulted, q.pending = ref != "", ref == ""
	}
	q.applied, q.draft, q.headHash = filter, filter, a.snapshot.HeadHash
	q.limit = repository.SnapshotCommitLimit
	// A cleared History normally uses the first snapshot page. Read the
	// requested depth directly when the selected commit may be further down.
	resuming := target == a.workspaceTab && p.Commit != ""
	q.all = filter.Branch == "" && (target == sectionGraph || resuming)
	if resuming {
		q.limit = p.pageLimit()
	}
}

func queueScroll(list *listState, row, count int) {
	if count == 0 || row <= 0 {
		return
	}
	// The old element may still be attached until the next frame.
	list.pending, list.pendingRow, list.pendingAlign = true, min(row, count-1), s.Start
}

func (a *app) resumeCommit(target int, commits []repository.Commit, list *listState) bool {
	p := &a.resume
	if a.workspaceTab != target || p.Section != workspaceSectionIDs[target] || p.Commit == "" {
		return false
	}
	index := selectedCommitIndexNear(commits, p.Commit, p.Row)
	if commitHashAt(commits, index) != p.Commit {
		return false
	}
	list.Choose(index)
	first := selectedCommitIndexNear(commits, p.FirstCommit, p.FirstRow)
	if commitHashAt(commits, first) != p.FirstCommit {
		first = index
	}
	queueScroll(list, first, len(commits))
	if target == sectionBranches {
		a.branchCommitFilesKeepPath = p.CommitFile
	} else if p.CommitFile != "" {
		a.historyDiffTarget = &historyDiffTarget{hash: p.Commit, path: p.CommitFile}
	}
	return true
}

func (a *app) resumeDiff(state *editor.DiffState, element ui.Element) {
	p := &a.resume
	if p.DiffY == nil || state.ViewportHeight() <= 0 || workspaceSectionIDs[a.workspaceTab] != p.Section {
		return
	}
	switch a.workspaceTab {
	case sectionChanges:
		row, ok := a.selectedChange()
		if state != a.diffState || !ok || row.file.Path != p.File || row.staged != p.Staged {
			return
		}
	case sectionHistory, sectionGraph:
		if state != a.commitDiffState || a.commitDiffHash != p.Commit || a.commitDiffPath != p.CommitFile {
			return
		}
	case sectionBranches:
		if state != a.branchCommitDiffState || a.branchCommitDiffHash != p.Commit || a.branchCommitDiffPath != p.CommitFile {
			return
		}
	default:
		return
	}
	leaveDiffScrolled(state)
	state.SetScrollY(max(0, *p.DiffY))
	p.DiffY = nil
	element.Repaint()
}
