package app

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
	"github.com/egoist/mygo"
)

func newApp(opener repositoryOpener) *app {
	settings := defaultSettings()
	a := &app{
		opener:                      opener,
		gitAvailable:                gitExecutableAvailable,
		detectGit:                   repository.DetectGit,
		update:                      func(fn func()) { fn() },
		repositoryWork:              newRepositoryScope(),
		checkForUpdates:             func() {},
		updateInfo:                  func() appUpdateInfo { return appUpdateInfo{} },
		historyChanges:              newHistoryChangesState(0),
		selectedFile:                -1,
		review:                      newReviewUIState(),
		fileTreeMode:                true,
		filePaneWidth:               450,
		changesPaneWidth:            defaultSidePaneWidth,
		navPaneWidth:                navPaneDefault,
		selectedCommit:              -1,
		selectedRebaseStep:          -1,
		selectedBranchRow:           -1,
		selectedBranch:              -1,
		selectedBranchCommit:        -1,
		selectedBranchCommitFileRow: -1,
		selectedRemoteRow:           -1,
		selectedRemote:              -1,
		selectedRemoteBranchRow:     -1,
		selectedRemoteBranch:        -1,
		selectedStashRow:            -1,
		selectedStash:               -1,
		selectedStashFileRow:        -1,
		selectedTagRow:              -1,
		selectedTag:                 -1,
		selectedWorktreeRow:         -1,
		selectedWorktree:            -1,
		selectedSubmoduleRow:        -1,
		selectedSubmodule:           -1,
		selectedReflogRow:           -1,
		selectedReflog:              -1,
		selectedCommitFileRow:       -1,
		selectedCommitFile:          -1,
		// The whole-window diff's file list starts wide enough for a path.
		diffFullscreenFile:       -1,
		diffFullscreenFilesWidth: 300,
		// Commit message and file/diff panes have independently adjustable heights.
		commitDetailMessage:   commitMessageDetailState{height: commitMessageDefaultHeight},
		commitFilesHeight:     150,
		commitFilesWidth:      300,
		operationCommitsWidth: 320, operationFilesWidth: 240, operationFilesHeight: 110,
		commitListShare:    50,
		commitTree:         commitTreeState{selected: -1, width: 300},
		remoteListWidth:    220,
		stashFilesHeight:   180,
		stashFilesWidth:    300,
		stashDetailMessage: commitMessageDetailState{height: commitMessageDefaultHeight},
		// Branch details keep their own message and file/diff pane sizes.
		branchCommitDetailMessage: commitMessageDetailState{height: commitMessageDefaultHeight},
		branchCommitFilesHeight:   110,
		branchCommitFilesWidth:    300,
		// Give commit metadata (subject/hash/author/time) enough horizontal room
		// to read without cramping CJK labels or burying names in the diff stats.
		// The splitter remains available for further manual adjustment.
		branchCommitsWidth:  360,
		branchCommitsHeight: 220,
		branchHeaderHeight:  96,
		branchLocalHeight:   260,
		branchRemoteSel:     -1,
		// The Graph list starts at about a third of the workspace, wider than
		// History's list so subjects and stats read well, and leaves the rest
		// to the commit details. Its percentage splitter stays draggable and
		// follows window resizing.
		graphListPercent: 36,
		// Both changes sections show their files until a click folds them.
		mergeExpanded:   true,
		stagedExpanded:  true,
		changesExpanded: true,
		// The line between the staged side and the changes starts under the
		// files, so neither side opens with room it does not fill.
		changesTopAuto: true,
		// The line under the merge changes starts under their files too.
		mergeAuto: true,
		// The settings modal starts at the stored values, defaults until the
		// settings file is read.
		settings:          settings,
		diffWrap:          settings.DiffWrap,
		sshSecretBackend:  mygoKeychain{mygo.Secrets},
		sshSessionSecrets: map[string]string{},
		// The file history drawer is wide enough for its three columns.
		fileHistoryWidth:         80,
		fileHistoryCommitPercent: 30,
		fileHistoryFilePercent:   30,
		diffOptions:              repository.DiffOptions{ContextLines: 3},
		compare: comparisonState{
			selected:  -1,
			context:   "3",
			listWidth: 280,
		},
	}
	if prepared, ok := opener.(interface{ forApp(*app) repositoryOpener }); ok {
		a.opener = prepared.forApp(a)
	}
	a.sshTestConnection = a.testSSHConnection
	a.code.paneWidth = defaultSidePaneWidth
	a.code.markdownPreviewPercent = 50
	a.code.selectedRow, a.code.selectedSource = -1, -1
	a.code.searchSelected, a.code.searchSelectedRow = -1, -1
	a.code.list.Selected = &a.code.selectedRow
	a.code.list.Key = func(row int) any { return fileTreeKey(a.code.rows, row) }
	a.code.list.Label = func(row int) string { return fileTreeLabel(a.code.rows, row) }
	a.code.searchList.Selected = &a.code.searchSelectedRow
	a.code.searchList.Key = func(row int) any {
		if row < 0 || row >= len(a.code.searchRows) {
			return row
		}
		item := a.code.searchRows[row]
		if item.isFile() {
			return "file\x00" + item.path
		}
		match := a.code.searchResults[item.match]
		return fmt.Sprintf("%s\x00%d\x00%d", match.Path, match.Line, match.Column)
	}
	a.code.searchList.Label = func(row int) string {
		if row < 0 || row >= len(a.code.searchRows) {
			return ""
		}
		item := a.code.searchRows[row]
		if item.isFile() {
			return item.path
		}
		match := a.code.searchResults[item.match]
		return fmt.Sprintf("%s:%d: %s", match.Path, match.Line, match.Text)
	}
	a.compare.list.Selected = &a.compare.selectedRow
	a.compare.list.Key = func(row int) any {
		return fileTreeKey(a.compare.fileRows, row)
	}
	a.compare.list.Label = func(row int) string {
		return fileTreeLabel(a.compare.fileRows, row)
	}
	a.navList.Selected = &a.navSelected
	a.navList.Key = func(row int) any {
		if section, ok := a.navRow(row); ok {
			return workspaceSectionIDs[section]
		}
		return row
	}
	a.navList.Label = func(row int) string {
		if section, ok := a.navRow(row); ok {
			return tr(a.sectionLabel(section))
		}
		return ""
	}
	a.changeRequests.selected = -1
	a.changeRequests.listWidth = changeRequestDefaultListWidth
	a.issues.listWidth = issueDefaultListWidth
	a.changeRequests.list.Selected = &a.changeRequests.selected
	a.changeRequests.list.Key = func(row int) any {
		if row < 0 || row >= len(a.changeRequests.items) {
			return row
		}
		item := a.changeRequests.items[row]
		return fmt.Sprintf("%s:%d", item.Provider, item.Number)
	}
	a.changeRequests.list.Label = func(row int) string {
		if row < 0 || row >= len(a.changeRequests.items) {
			return ""
		}
		item := a.changeRequests.items[row]
		return fmt.Sprintf("#%d %s", item.Number, item.Title)
	}
	a.actions.selected = -1
	a.actions.listWidth = actionListDefaultWidth
	a.actions.list.Selected = &a.actions.selected
	a.actions.list.Key = func(row int) any {
		runs := a.visibleActionRuns()
		if row < 0 || row >= len(runs) {
			return row
		}
		return runs[row].ID
	}
	a.actions.list.Label = func(row int) string {
		runs := a.visibleActionRuns()
		if row < 0 || row >= len(runs) {
			return ""
		}
		run := runs[row]
		if run.DisplayTitle != "" {
			return run.DisplayTitle
		}
		return run.Name
	}
	a.releases.selected = -1
	a.releases.listWidth = releaseListDefaultWidth
	a.releases.list.Selected = &a.releases.selected
	a.releases.list.Key = func(row int) any {
		if row < 0 || row >= len(a.releases.releases) {
			return row
		}
		return a.releases.releases[row].ID
	}
	a.releases.list.Label = func(row int) string {
		if row < 0 || row >= len(a.releases.releases) {
			return ""
		}
		release := a.releases.releases[row]
		if release.Name != "" {
			return release.Name
		}
		return release.TagName
	}
	a.fileList.Selected = &a.changesSelected
	a.stagedList.Selected = &a.stagedSelected
	a.mergeList.Selected = &a.mergeSelected
	a.fileList.Key = func(row int) any { return changeKey(a.changesRows, row) }
	a.stagedList.Key = func(row int) any { return changeKey(a.stagedRows, row) }
	a.mergeList.Key = func(row int) any { return changeKey(a.mergeRows, row) }
	a.fileList.Label = func(row int) string { return changeLabel(a.changesRows, row) }
	a.stagedList.Label = func(row int) string { return changeLabel(a.stagedRows, row) }
	a.mergeList.Label = func(row int) string { return changeLabel(a.mergeRows, row) }
	a.commitList.Selected = &a.selectedCommit
	a.rebaseStepList.Selected = &a.selectedRebaseStep
	a.rebaseStepList.Key = func(row int) any {
		steps := a.visibleRebaseSteps()
		if row < 0 || row >= len(steps) {
			return row
		}
		step := steps[row]
		return fmt.Sprintf("%s\x00%s\x00%s\x00%d", step.Action, step.Hash, step.UpdateRef, row)
	}
	a.rebaseStepList.Label = func(row int) string {
		steps := a.visibleRebaseSteps()
		if row < 0 || row >= len(steps) {
			return ""
		}
		return rebaseStepLabel(steps[row])
	}
	a.commitList.loadAtEnd(func() bool {
		if isCommitSection(a.workspaceTab) && a.commitQueryFor(a.workspaceTab).narrows() {
			return a.commitQueryFor(a.workspaceTab).loading
		}
		return a.commitsLoading
	}, a.requestMoreCommits)
	a.commitList.Key = func(row int) any {
		commits := a.visibleCommits()
		if row < 0 || row >= len(commits) {
			return row
		}
		return a.commitRowKey(commits, row)
	}
	a.branchList.Selected = &a.selectedBranchRow
	a.branchList.Key = func(row int) any {
		if folder, ok := a.branchFolderAt(row); ok {
			return "folder:" + folder.name
		}
		branch, ok := a.branchAt(row)
		if !ok {
			return row
		}
		return branch.Name
	}
	a.branchList.Label = func(row int) string {
		if folder, ok := a.branchFolderAt(row); ok {
			return folder.name + "/"
		}
		branch, ok := a.branchAt(row)
		if !ok {
			return ""
		}
		return branchDisplay(branch)
	}
	a.branchRemoteList.Selected = &a.branchRemoteSel
	a.branchRemoteList.Key = func(row int) any {
		entry, ok := a.branchRemoteAt(row)
		if !ok {
			return row
		}
		return entry.ref()
	}
	a.branchRemoteList.Label = func(row int) string {
		entry, _ := a.branchRemoteAt(row)
		return entry.ref()
	}
	a.branchCommitList.Selected = &a.selectedBranchCommit
	a.branchCommitList.loadAtEnd(func() bool { return a.branchCommitsLoading || a.branchCommitsLoadingMore }, func() {
		if entry, ok := a.chosenTrackingBranch(); ok {
			a.requestMoreBranchCommits("refs/remotes/" + entry.ref())
			return
		}
		if a.selectedBranch >= 0 && a.selectedBranch < len(a.snapshot.Branches) {
			a.requestMoreBranchCommits(a.snapshot.Branches[a.selectedBranch].Name)
		}
	})
	a.branchCommitList.Key = func(row int) any { return a.commitRowKey(a.branchCommits, row) }
	a.branchCommitFileList.Selected = &a.selectedBranchCommitFileRow
	a.branchCommitFileList.Key = func(row int) any { return fileTreeKey(a.branchCommitFileRows, row) }
	a.branchCommitFileList.Label = func(row int) string { return fileTreeLabel(a.branchCommitFileRows, row) }
	a.remoteList.Selected = &a.selectedRemoteRow
	a.remoteList.Key = func(row int) any {
		remote, ok := a.remoteAt(row)
		if !ok {
			return row
		}
		return remote.Name
	}
	a.remoteList.Label = func(row int) string {
		remote, ok := a.remoteAt(row)
		if !ok {
			return ""
		}
		return remote.Name
	}
	a.remoteBranches.Selected = &a.selectedRemoteBranchRow
	a.remoteBranches.Key = func(row int) any {
		if a.selectedRemote < 0 || a.selectedRemote >= len(a.snapshot.Remotes) {
			return ""
		}
		branch, ok := a.remoteBranchAt(row)
		if !ok {
			return row
		}
		return struct {
			Remote string
			Branch string
		}{a.snapshot.Remotes[a.selectedRemote].Name, branch.Name}
	}
	a.remoteBranches.Label = func(row int) string {
		branch, ok := a.remoteBranchAt(row)
		if !ok {
			return ""
		}
		return branch.Name
	}
	a.stashList.Selected = &a.selectedStashRow
	a.stashList.Key = func(row int) any {
		stash, ok := a.stashAt(row)
		if !ok {
			return row
		}
		return stash.Hash
	}
	a.stashList.Label = func(row int) string {
		stash, ok := a.stashAt(row)
		if !ok {
			return ""
		}
		return stash.Name
	}
	a.initWorktreeChangesList()
	a.initWorktreeCommitsList()
	a.initJournalFileList()
	a.stashFileList.Selected = &a.selectedStashFileRow
	a.stashFileList.Key = func(row int) any { return fileTreeKey(a.stashFileRows, row) }
	a.stashFileList.Label = func(row int) string { return fileTreeLabel(a.stashFileRows, row) }
	a.tagList.Selected = &a.selectedTagRow
	a.tagList.Key = func(row int) any {
		tag, ok := a.tagAt(row)
		if !ok {
			return row
		}
		return tag.Name
	}
	a.tagList.Label = func(row int) string {
		tag, ok := a.tagAt(row)
		if !ok {
			return ""
		}
		return tag.Name
	}
	a.worktreeList.Selected = &a.selectedWorktreeRow
	a.worktreeList.Key = func(row int) any {
		worktree, ok := sourceRow(a.visibleWorktrees(), a.snapshot.Worktrees, row)
		if !ok {
			return row
		}
		return worktree.Path
	}
	a.worktreeList.Label = func(row int) string {
		worktree, ok := sourceRow(a.visibleWorktrees(), a.snapshot.Worktrees, row)
		if !ok {
			return ""
		}
		return worktree.Name
	}
	a.submoduleList.Selected = &a.selectedSubmoduleRow
	a.submoduleList.Key = func(row int) any {
		submodule, ok := sourceRow(a.visibleSubmodules(), a.snapshot.Submodules, row)
		if !ok {
			return row
		}
		return submodule.Path
	}
	a.submoduleList.Label = func(row int) string {
		submodule, ok := sourceRow(a.visibleSubmodules(), a.snapshot.Submodules, row)
		if !ok {
			return ""
		}
		return submodule.Name
	}
	a.reflogList.Selected = &a.selectedReflogRow
	a.reflogList.EndReached = func(int) { a.requestMoreReflog() }
	a.reflogList.Key = func(row int) any {
		rows := a.visibleReflog()
		_, ok := sourceRow(rows, a.snapshot.Reflog, row)
		if !ok {
			return row
		}
		// Source rows move whenever a new reflog record is prepended.
		// Identity therefore uses content plus its duplicate occurrence.
		return reflogRowIdentity(a.snapshot.Reflog, rows[row])
	}
	a.reflogList.Label = func(row int) string {
		entry, ok := sourceRow(a.visibleReflog(), a.snapshot.Reflog, row)
		if !ok {
			return ""
		}
		return entry.Subject
	}
	a.commitFileList.Selected = &a.selectedCommitFileRow
	a.commitFileList.Key = func(row int) any { return fileTreeKey(a.commitFileRows, row) }
	a.commitFileList.Label = func(row int) string { return fileTreeLabel(a.commitFileRows, row) }
	a.diffFullscreenFileList.Selected = &a.diffFullscreenFile
	a.diffFullscreenFileList.Key = func(row int) any {
		if row < 0 || row >= len(a.diffFullscreenRows) {
			return ""
		}
		return a.diffFullscreenRows[row].id
	}
	a.diffFullscreenFileList.Label = func(row int) string {
		if row < 0 || row >= len(a.diffFullscreenRows) {
			return ""
		}
		return a.diffFullscreenRows[row].label
	}
	a.fileHistoryList.Selected = &a.fileHistoryRow
	// The drawer reloads while its lists still draw, so a row can outlive the
	// data it named for one frame; those callbacks must not index past it.
	a.fileHistoryList.Key = func(row int) any {
		if row < 0 || row >= len(a.fileHistoryRows) || a.fileHistoryRows[row] >= len(a.fileHistoryCommits) {
			return row
		}
		return a.fileHistoryCommits[a.fileHistoryRows[row]].Hash
	}
	a.fileHistoryList.Label = func(row int) string {
		if row < 0 || row >= len(a.fileHistoryRows) || a.fileHistoryRows[row] >= len(a.fileHistoryCommits) {
			return ""
		}
		return a.fileHistoryCommits[a.fileHistoryRows[row]].Subject
	}
	a.fileHistoryFileList.Selected = &a.fileHistoryFileRow
	a.fileHistoryFileList.Key = func(row int) any {
		if row < 0 || row >= len(a.fileHistoryFileRows) || a.fileHistoryFileRows[row] >= len(a.fileHistoryFiles) {
			return row
		}
		file := a.fileHistoryFiles[a.fileHistoryFileRows[row]]
		return file.Path + "\x00" + file.Status
	}
	a.fileHistoryFileList.Label = func(row int) string {
		if row < 0 || row >= len(a.fileHistoryFileRows) || a.fileHistoryFileRows[row] >= len(a.fileHistoryFiles) {
			return ""
		}
		return a.fileHistoryFiles[a.fileHistoryFileRows[row]].Path
	}
	a.updateChanged = func(fn func() bool) {
		a.update(func() { fn() })
	}
	// The Overview's Contributors card starts on the last month; a week is too
	// short to tell who is active on most repositories. The menu keeps its order.
	a.cockpit.contributors.period = overviewContributorDefaultRange
	return a
}

// launchPath is the repository a launch from the terminal opens: the first
// argument that is not a flag, since a bundle on macOS passes -psn_… and
// other platforms pass their own switches.
// argsWithTerminalDefault adds "." to a command line that names no
// repository when it was typed in a terminal, so `lazygitGo` alone opens the
// current directory. Flags alone do not name one, and neither does any other
// launch.
func argsWithTerminalDefault(args []string, fromTerminal bool) []string {
	if !fromTerminal || len(args) == 0 {
		return args
	}
	for _, arg := range args[1:] {
		if arg != "" && !strings.HasPrefix(arg, "-") {
			return args
		}
	}
	return append(slices.Clone(args), ".")
}

func launchPath(args []string) string {
	workingDir, _ := os.Getwd()
	return launchPathFrom(workingDir, args)
}

func launchPathFrom(workingDir string, args []string) string {
	// The system starts the app with a link alone. Anything beside it came out of
	// the link, by a quote in it, and must not open a path.
	if slices.ContainsFunc(args, isDeepLink) {
		return ""
	}
	for _, arg := range args {
		if arg == "" || strings.HasPrefix(arg, "-") {
			continue
		}
		// What only the SSH dialog or an error can answer goes on as typed: the
		// window reads it again with the saved profiles (openLaunchAddress).
		address := readAddress(arg)
		if address.path == "" {
			return strings.TrimSpace(arg)
		}
		if address.path != strings.TrimSpace(arg) {
			if _, remote := canonicalRemoteReference(address.path); remote {
				return address.path
			}
			return repository.CanonicalWorkspacePath(address.path)
		}
		if inside, ok := wslArgument(workingDir, arg); ok {
			return repository.CanonicalWorkspacePath(inside)
		}
		// SSH references are already absolute workspace identities. Resolving
		// them as native paths would turn ssh:// into a local ssh:/ path.
		if remote, ok := canonicalRemoteReference(arg); ok {
			return remote
		}
		// Resolve a terminal path while the caller's working directory is
		// unambiguous. The initial tab, errors, and recent list then all use
		// the same repository name, including when the argument contains spaces.
		// A second instance supplies its working directory explicitly because
		// the existing app's working directory is unrelated to the caller's.
		if workingDir != "" && !filepath.IsAbs(arg) {
			return repository.CanonicalWorkspacePath(filepath.Join(workingDir, arg))
		}
		absolute, err := filepath.Abs(arg)
		if err != nil {
			return arg
		}
		return repository.CanonicalWorkspacePath(absolute)
	}
	return ""
}

// defaultSidePaneWidth is the starting width of the left pane of Changes and of
// the Editor's file list, kept equal so switching between them does not shift.
const defaultSidePaneWidth float32 = 370
