package app

import (
	"os"
	"path/filepath"
	"slices"
	"time"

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
	BranchCommit, BranchCommitFile     string
	BranchCommitRow                    int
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
	// filterTokens name the first reads of the filters History and the Graph
	// come back with. One that fails names a revision that is gone.
	filterTokens map[int]uint64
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
	if p.BranchCommit == "" && p.Section == workspaceSectionIDs[sectionBranches] {
		// Written before the branch's commit was kept from every page.
		p.BranchCommit, p.BranchCommitRow, p.BranchCommitFile = p.Commit, p.Row, p.CommitFile
	}
	p.dropDeepCommits()
	return workspaceResume{workspacePosition: p, active: true}
}

// savedSectionOf is the page the repository at path was left on, "" when that is
// not known. It is asked before Git has named the repository, so that the first
// frame already shows the page the open ends on; loadWorkspacePosition has the
// last word.
func savedSectionOf(dir, path string) string {
	section, newest := "", time.Time{}
	for _, root := range slices.Compact([]string{path, filepath.ToSlash(path), filepath.FromSlash(path)}) {
		// Whether jj reads the repository is not known yet: the latest counts.
		for _, jj := range []bool{false, true} {
			file := workspaceFile(dir, root, jj, "position")
			info, err := os.Stat(file)
			if err != nil || !info.ModTime().After(newest) {
				continue
			}
			var p workspacePosition
			if readWorkspaceData(file, &p) == nil && slices.Contains(workspaceSectionIDs, p.Section) {
				section, newest = p.Section, info.ModTime()
			}
		}
	}
	return section
}

func (a *app) saveWorkspacePosition() {
	if !a.settings.RestoreWorkspace || a.cardOnly || a.state != stateReady || a.session == nil || a.editorOnlyWorkspace() ||
		a.workspaceTab < 0 || a.workspaceTab >= len(workspaceSectionIDs) {
		return
	}
	path := a.workspaceDataPath("position")
	if path == "" {
		return
	}
	if a.onCard != nil {
		// The card has it on another section than its own tab.
		defer func(shown int) { a.workspaceTab = shown }(a.workspaceTab)
		a.workspaceTab = a.onCard.before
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
	if a.resume.branchPending {
		// It closes before the branches were read.
		p.Branch, p.RemoteBranch = a.resume.Branch, a.resume.RemoteBranch
	}
	saveDiff := func(state *editor.DiffState) {
		if state != nil && state.ViewportHeight() > 0 {
			y := state.ScrollY()
			p.DiffY = &y
		}
	}
	if branch := a.shownBranchName(); a.resume.branchPending || a.resume.branchCommitPending {
		// It closes before the commit was back: the next time has it again.
		p.BranchCommit, p.BranchCommitRow, p.BranchCommitFile = a.resume.BranchCommit, a.resume.BranchCommitRow, a.resume.BranchCommitFile
	} else if branch != "" && a.branchCommitsBranch == a.branchCommitsKey(branch) {
		p.BranchCommitRow = a.selectedBranchCommit
		p.BranchCommit = commitHashAt(a.branchCommits, p.BranchCommitRow)
		if p.BranchCommit != "" && a.branchCommitFilesHash == p.BranchCommit && a.selectedBranchCommitFile >= 0 && a.selectedBranchCommitFile < len(a.branchCommitFiles) {
			p.BranchCommitFile = a.branchCommitFiles[a.selectedBranchCommitFile].Path
		}
	}
	switch a.workspaceTab {
	case sectionHistory, sectionGraph:
		query := a.commitQueryFor(a.workspaceTab)
		if was := a.resume; was.commitToken != 0 && was.commitToken == query.token && query.matches == nil && was.Section == p.Section {
			// It closes before the commit was back.
			p.Row, p.Commit, p.CommitFile, p.DiffY = was.Row, was.Commit, was.CommitFile, was.DiffY
			p.FirstRow, p.FirstCommit = was.FirstRow, was.FirstCommit
			break
		}
		p.Row, p.Commit = a.selectedCommit, selected.commit
		p.FirstRow, _ = a.commitList.Visible()
		p.FirstCommit = commitHashAt(a.visibleCommits(), p.FirstRow)
		if p.Commit != "" && a.commitFilesHash == p.Commit && a.selectedCommitFile >= 0 && a.selectedCommitFile < len(a.commitFiles) {
			p.CommitFile = a.commitFiles[a.selectedCommitFile].Path
			if a.commitDiffHash == p.Commit && a.commitDiffPath == p.CommitFile {
				saveDiff(a.commitDiffState)
			}
		}
		if query.narrows() {
			// A window of a long list counts its rows from the window's top.
			p.Row, p.FirstRow = p.Row+query.base, p.FirstRow+query.base
		}
	case sectionBranches:
		p.Row, p.Commit, p.CommitFile = p.BranchCommitRow, p.BranchCommit, p.BranchCommitFile
		p.FirstRow, _ = a.branchCommitList.Visible()
		p.FirstCommit = commitHashAt(a.branchCommits, p.FirstRow)
		if p.CommitFile != "" && a.branchCommitDiffHash == p.Commit && a.branchCommitDiffPath == p.CommitFile {
			saveDiff(a.branchCommitDiffState)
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
		} else if a.resume.Code != "" {
			// It closes before the file was back.
			p.Code, p.Line, p.Column, p.CodeY = a.resume.Code, a.resume.Line, a.resume.Column, a.resume.CodeY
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
		if p.File != "" {
			// The file is no longer changed: the lists start at their top.
			p.FirstChange, p.FirstStaged = 0, 0
		}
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
	p.filterTokens = map[int]uint64{}
	for _, section := range []int{sectionHistory, sectionGraph} {
		if q := a.commitQueryFor(section); !q.defaulted && commitFilterNarrows(q.applied) {
			p.filterTokens[section] = q.token
		}
	}
}

// dropResumeFilter opens target's page as a new repository does when the filter
// it came back with cannot be read: the branch it names was deleted since. It
// reports false for any other read.
func (a *app) dropResumeFilter(target int) bool {
	p, q := &a.resume, a.commitQueryFor(target)
	if token := p.filterTokens[target]; token == 0 || token != q.token {
		return false
	}
	delete(p.filterTokens, target)
	if p.Section == workspaceSectionIDs[target] {
		p.Commit, p.CommitFile, p.DiffY, p.commitToken = "", "", nil, 0
	}
	if target == sectionGraph && a.settings.GraphAllBranches {
		a.openGraphAllBranches()
		return true
	}
	q.matches, q.base = nil, 0
	a.prepareResumeQuery(target, repository.CommitFilter{}, true)
	if q.narrows() {
		a.runCommitFilter(target, "")
	} else if a.workspaceTab == target {
		a.commitList.Choose(selectedCommitIndex(a.visibleCommits(), ""))
		a.commitList.ScrollTo(0, s.Start)
	}
	return true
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
	if a.resumeBranchGone() {
		// What narrowed the lists went with the branch, and could hide this one.
		a.selectedBranch, a.selectedRemoteRef = mainBranchIndex(a.snapshot), ""
		a.branchSearch, a.branchListFilterApplied = "", branchListFilter{}
		a.branchFilter = repository.CommitFilter{}
		p.BranchCommit, p.BranchCommitFile, p.BranchCommitRow = "", "", 0
	}
	a.syncBranchRow()
	branch := a.selectedRemoteRef
	if branch == "" && a.selectedBranch >= 0 && a.selectedBranch < len(a.snapshot.Branches) {
		branch = a.snapshot.Branches[a.selectedBranch].Name
	}
	// On another page the commit waits for the branch's page to be shown.
	if p.BranchCommit != "" && branch != "" && (branch == p.Branch || branch == p.RemoteBranch) {
		a.branchCommitsKeep = p.BranchCommit
		p.branchCommitPending = true
		a.branchCommitsLimit = pageLimit(p.BranchCommitRow, p.branchFirstRow())
	}
}

// resumeBranchGone says the branch to come back to was deleted or renamed.
func (a *app) resumeBranchGone() bool {
	if a.resume.RemoteBranch != "" {
		_, ok := a.chosenTrackingBranch()
		return !ok
	}
	return a.resume.Branch != "" && !slices.ContainsFunc(a.snapshot.Branches, func(branch repository.Branch) bool {
		return branch.Name == a.resume.Branch
	})
}

// mainBranchIndex is the repository's main branch: the one a remote names as its
// default, else main or master, else the one checked out.
func mainBranchIndex(snapshot repository.Snapshot) int {
	var names []string
	for _, remote := range snapshot.Remotes {
		if remote.Name == "origin" {
			names = append([]string{remote.DefaultBranch}, names...)
		} else {
			names = append(names, remote.DefaultBranch)
		}
	}
	for _, name := range append(names, "main", "master") {
		if index := slices.IndexFunc(snapshot.Branches, func(branch repository.Branch) bool {
			return name != "" && branch.Name == name
		}); index >= 0 {
			return index
		}
	}
	if index := slices.IndexFunc(snapshot.Branches, func(branch repository.Branch) bool { return branch.Head }); index >= 0 {
		return index
	}
	return min(0, len(snapshot.Branches)-1)
}

// resumeDepth is how many commits down a list the chosen one is come back to.
// The list is read from its top to that commit, so a deeper one would make
// opening a repository slow: the list starts at its newest commit instead.
const resumeDepth = 500

// dropDeepCommits forgets a place deeper than resumeDepth, whether it is the
// chosen commit or the rows scrolled to: the list then starts at its top.
func (p *workspacePosition) dropDeepCommits() {
	deep := p.FirstRow >= resumeDepth
	if p.BranchCommitRow >= resumeDepth || deep && p.Section == workspaceSectionIDs[sectionBranches] {
		p.BranchCommit, p.BranchCommitFile, p.BranchCommitRow = "", "", 0
	}
	if deep || p.Row >= resumeDepth {
		p.Commit, p.CommitFile, p.Row, p.DiffY = "", "", 0, nil
	}
	if p.Commit == "" {
		p.FirstCommit, p.FirstRow = "", 0
	}
}

// pageLimit is how many commits to read to have both rows.
func pageLimit(row, firstRow int) int {
	return min(resumeDepth, max(0, row, firstRow)) + repository.SnapshotCommitLimit
}

// branchFirstRow is the row the branch's commits were scrolled to, which is
// kept for the page that was open alone.
func (p workspacePosition) branchFirstRow() int {
	if p.Section != workspaceSectionIDs[sectionBranches] {
		return 0
	}
	return p.FirstRow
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
		q.limit = pageLimit(p.Row, p.FirstRow)
	}
}

func queueScroll(list *listState, row, count int) {
	if count == 0 || row <= 0 {
		return
	}
	// The old element may still be attached until the next frame.
	list.queue(min(row, count-1), s.Start)
}

// ofBranch says the position was on the branch whose commits are read by name.
func (p workspacePosition) ofBranch(name string) bool {
	if p.RemoteBranch != "" {
		return name == "refs/remotes/"+p.RemoteBranch
	}
	return name == p.Branch
}

// resumeBranchCommit chooses the commit the branch's page had open.
func (a *app) resumeBranchCommit(commits []repository.Commit) {
	p := &a.resume
	if a.resumeCommit(sectionBranches, commits, &a.branchCommitList) {
		return
	}
	index := selectedCommitIndexNear(commits, p.BranchCommit, p.BranchCommitRow)
	if commitHashAt(commits, index) != p.BranchCommit {
		return
	}
	a.branchCommitList.Choose(index)
	queueScroll(&a.branchCommitList, index, len(commits))
	a.branchCommitFilesKeepPath = p.BranchCommitFile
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
