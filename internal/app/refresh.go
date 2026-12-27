package app

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

// autoRefreshInterval is how often a focused window asks its repository
// whether another app changed it. It is long enough that reading the
// repository costs little, and short enough that a commit made in a terminal
// appears while the user is still looking at the app.
const autoRefreshInterval = 10 * time.Second

// requestQuietRefresh reads the repository in the background and applies what
// changed, without a toast, an error or a selection moving. It does nothing
// while the user is editing a file, filling a form, holding a dialog, picking
// diff lines or resolving a conflict: their work comes first, and the next
// look tries again.
func (a *app) requestQuietRefresh() {
	if a.connectionHeld() {
		// It would hang on a dead connection. The page is read once it is back.
		return
	}
	if a.refreshBusy || a.actionBusy || a.repositoryDetailsLoading {
		// A save that lands during a repository read or action must not be
		// lost. One follow-up read begins when the current work finishes.
		if a.session != nil && a.state == stateReady {
			a.refreshPending = true
		}
		return
	}
	if a.menuShowing {
		a.refreshPending = a.session != nil && a.state == stateReady
		return
	}
	if !a.quietRefreshReady() {
		return
	}
	a.refreshPending = false
	a.refreshToken++
	refreshToken := a.refreshToken
	session := a.session
	// The snapshot the app holds now. A read that started before an action
	// must not land after it and put the old data back.
	generation := a.generation
	sequence := a.snapshotSeq
	remote := a.location.IsRemote()
	root := a.snapshot.Root
	ctx := a.repositoryWork.Context()
	a.refreshBusy = true
	go func() {
		defer a.recoverQuietRefresh(refreshToken)
		snapshot, err := func() (repository.Snapshot, error) {
			if quiet, ok := session.(interface {
				SnapshotQuiet(context.Context) (repository.Snapshot, error)
			}); ok {
				return quiet.SnapshotQuiet(ctx)
			}
			return session.Snapshot(ctx)
		}()
		// A read that fails because .git was deleted is not a transient error.
		gone := err != nil && !remote && root != "" && repositoryGone(ctx, root)
		a.updateChanged(func() bool {
			if refreshToken != a.refreshToken {
				return false
			}
			defer func() {
				a.refreshBusy = false
				if a.refreshPending {
					a.requestQuietRefresh()
				}
			}()
			if generation != a.generation || sequence != a.snapshotSeq {
				return false
			}
			if gone && a.quietRefreshAllowed() {
				a.repositoryRemoved()
				return true
			}
			// A menu opened while this read ran: read again once it closes.
			if a.menuShowing {
				a.refreshPending = true
			}
			if err != nil || !a.quietRefreshAllowed() {
				// A repository that cannot be read is not the user's problem
				// until they ask: the refresh stays quiet, and the next look
				// tries again.
				return false
			}
			was, now := signSnapshotForWorkspace(a.snapshot, remote), signSnapshotForWorkspace(snapshot, remote)
			// Worktree counts can change on their own, for example when the
			// current branch starts tracking a different upstream.
			if was == now && slices.Equal(a.snapshot.Warnings, snapshot.Warnings) && slices.Equal(a.snapshot.Worktrees, snapshot.Worktrees) {
				// Empty directories do not alter the Git signature. Their matching
				// quiet snapshot still completes the operation's refresh cycle.
				a.code.filesOperationRefresh = false
				a.refreshVisibleWorktreeStatuses()
				if remote {
					return a.refreshRemoteQuietDetails()
				}
				return false
			}
			a.applyQuietSnapshot(snapshot, was, now)
			if was.refs != now.refs {
				a.refreshWorktreeStatusesAfterMutation()
			}
			return true
		})
	}()
}

// requestAmbientRefresh starts a refresh only when the repository is idle.
// Focus, show, tab and timer notifications describe the state at this moment;
// a snapshot already in flight is already observing it, so queuing another
// read would only amplify repeated OS focus notifications. Filesystem events
// continue to use requestQuietRefresh directly because a save can land after
// an in-flight snapshot has read the changed file.
func (a *app) requestAmbientRefresh() {
	if a.refreshBusy || a.actionBusy || a.repositoryDetailsLoading || a.automaticWorkHeld() {
		return
	}
	a.requestQuietRefresh()
}

// fetchWithSetting runs the configured fetch: plain, or with remote-tracking
// pruning when the user turned pruning on.
func (a *app) fetchWithSetting(ctx context.Context, session repository.Session) error {
	if a.settings.FetchPrune {
		return requireBranchRemoteSession(session).FetchPrune(ctx)
	}
	return requireBranchRemoteSession(session).Fetch(ctx)
}

// fetchSuccessMessage names what the fetch did, so the toast matches the
// action the user actually took.
func (a *app) fetchSuccessMessage() string {
	if a.settings.FetchPrune && !a.jjMode() {
		return "Fetched from the remotes and pruned stale branches"
	}
	return "Fetched from the remotes"
}

// fetchAfterOpen fetches once a repository is on screen, so it runs behind the
// pages and costs the opening nothing. A background tab waits until shown.
func (a *app) fetchAfterOpen() {
	if !a.fetchWhenShown {
		a.fetchInBackground()
	}
}

// fetchInBackground fetches every remote when the configured interval has
// elapsed. It stays quiet, and after a failure waits for a fetch by hand. Only
// the tab on screen calls it: when its repository opens, when it is shown, and
// on the refresh timer while the window is focused. A closed tab, and a window
// closed to the tray, fetch nothing.
func (a *app) fetchInBackground() {
	interval := a.settings.AutoFetchInterval
	if interval <= 0 || a.automaticWorkHeld() || a.autoFetchStopped || a.fetching != nil || !a.canFetchAndTag() {
		return
	}
	if a.session == nil || a.state != stateReady || a.actionBusy || a.repositoryDetailsLoading {
		return
	}
	if len(a.snapshot.Remotes) == 0 {
		return
	}
	if !a.lastAutoFetch.IsZero() && time.Since(a.lastAutoFetch) < time.Duration(interval)*time.Minute {
		return
	}
	a.fetchRemotes()
}

// fetchRemotes fetches every remote behind the window, without the limits of
// the automatic fetch: for when the user has just said where to fetch from.
func (a *app) fetchRemotes() {
	if a.fetching != nil {
		a.fetchAgain = true
		return
	}
	a.lastAutoFetch = time.Now()
	session := a.session
	prune := a.settings.FetchPrune
	run := a.newFetchRun("")
	go func() {
		defer a.recoverBackground()
		err := a.performFetch(run, session, prune)
		if err != nil {
			if errors.Is(err, errFetchCancelled) || errors.Is(err, context.Canceled) {
				// Stopped by the user, or by closing the tab or the window.
				return
			}
			// Trying again would only repeat the failure against the server.
			// The command log holds it, and the Branches page says that
			// automatic fetching has stopped. A missing sign-in or access is
			// also announced: nothing will fetch until it is set up.
			a.updateChanged(func() bool {
				a.autoFetchStopped = true
				a.recordFetchFailure(run, err)
				if errors.Is(err, repository.ErrAuthentication) || errors.Is(err, repository.ErrRemoteNotFound) ||
					errors.Is(err, repository.ErrHostKeyVerification) {
					a.notifyError(err)
				}
				return true
			})
			return
		}
		a.updateChanged(func() bool {
			a.lastFetched = time.Now()
			a.requestQuietRefresh()
			return true
		})
	}()
}

// recoverQuietRefresh contains a failed repository read just like the generic
// background boundary, but applies its cleanup only to the read that panicked.
// In particular, a fault from a closed repository must not clear the busy flags
// or report an error over its replacement.
func (a *app) recoverQuietRefresh(refreshToken uint64) {
	r := recover()
	if r == nil {
		return
	}
	reason := describeFault(r)
	a.update(func() {
		if refreshToken != a.refreshToken {
			return
		}
		a.reportBackgroundFault(reason)
	})
}

// menuClosed runs what waited for a context menu to close.
func (a *app) menuClosed() {
	if a.codeFilesDeferred {
		a.codeFilesDeferred = false
		a.requestCodeFiles()
	}
	if a.refreshPending && !a.refreshBusy {
		a.requestQuietRefresh()
	}
}

// quietRefreshReady reports whether a quiet refresh may start now: there is a
// repository to read, and the user is not in the middle of something.
func (a *app) quietRefreshReady() bool {
	return a.session != nil && a.state == stateReady && a.quietRefreshAllowed()
}

// quietRefreshAllowed reports whether a snapshot landing now would not
// disturb the user. Reading a commit, a diff or a file's history is not in
// the way: the refresh keeps those choices. Typing, holding a dialog, picking
// diff lines or resolving a conflict is.
func (a *app) quietRefreshAllowed() bool {
	if a.session == nil || a.state != stateReady || a.actionBusy || a.repositoryDetailsLoading {
		return false
	}
	if a.menuShowing || a.fileEditing || a.modalOpenExceptDiffFullscreen() {
		return false
	}
	if a.blameState != nil || a.blameLoading {
		return false
	}
	// Picking diff lines is a stage in progress: the pane holds the range and
	// the diff behind it, so a refreshed diff would drop it.
	if a.lineSelectMode {
		return false
	}
	if _, ok := a.selectedLineCount(); ok {
		return false
	}
	// Text typed into the conflict editor is written at the top of the next
	// frame, so a refresh landing before then would drop it. A local resolved
	// hunk is written at once; a remote hunk holds actionBusy until its stamped
	// save lands. A change another app makes to an otherwise idle conflict can
	// therefore be taken while the pane is open.
	if a.conflictView != nil && a.conflictView.Buffer != nil && a.conflictView.Buffer.Modified() {
		return false
	}
	return true
}

// applyQuietSnapshot makes snapshot the app's, keeping what the user chose.
// was and now are the signs of the snapshot it replaces and of snapshot, read
// once by the caller. Only the lists a change can move are rebuilt: a commit's
// files and a stash's files are keyed by the commit and the stash, so they read
// again on their own when their choice moves, and never for a snapshot that
// left them alone.
func (a *app) applyQuietSnapshot(snapshot repository.Snapshot, was, now snapshotSigns) {
	operationRefreshed := a.code.filesOperationRefresh
	a.code.filesOperationRefresh = false
	old := a.snapshot
	refsChanged := was.refs != now.refs
	filesChanged := was.files != now.files
	codeFilesChanged := was.codeFiles != now.codeFiles
	visibleCount := 0
	checkout := a.refreshCodeAfterCheckout(old, snapshot)
	if refsChanged && !checkout && a.session != nil && old.Root == snapshot.Root && isCommitSection(a.workspaceTab) &&
		!a.commitQueryFor(a.workspaceTab).narrows() {
		// Never replace a reader's long history by the snapshot's first page
		// while its preserved range is being re-read.
		visibleCount = len(a.visibleCommits())
	}
	if visibleCount > repository.SnapshotCommitLimit {
		snapshot.Commits = append([]repository.Commit(nil), old.Commits...)
	}
	selected := a.captureSelection("")

	if !refsChanged {
		// The read returns each snapshot's first page; the pages below them
		// are the ones the lists paged in, and nothing about them changed.
		snapshot.Commits = old.Commits
		snapshot.Reflog = old.Reflog
	} else {
		snapshot.Reflog = keepReflogPages(old.Reflog, snapshot.Reflog)
	}
	branchChanged := a.snapshot.Branch != snapshot.Branch
	if branchChanged || a.snapshot.Root != snapshot.Root {
		a.commitSelection = nil
	}
	a.fileRecoveryRefreshSeq++
	a.snapshot = snapshot
	a.snapshotSeq++
	if branchChanged {
		// A branch that moved updates the Home card, wherever it moved from.
		a.noteRecentBranch(snapshot)
	}
	a.cockpitRepositoryMoved(old)
	if refsChanged && !checkout {
		a.refreshCodeBlameAfterRepositoryMutation()
	}
	if codeFilesChanged && a.code.filesLoaded && !checkout && !operationRefreshed {
		a.code.filesLoaded = false
		a.requestCodeFiles()
	}
	if refsChanged {
		a.resetCommitPaging(snapshot)
		a.resetReflogPaging(snapshot)
	}
	a.restoreSelection(selected)

	if refsChanged && visibleCount > repository.SnapshotCommitLimit {
		a.reloadVisibleCommitHistory(visibleCount)
	}
	if refsChanged {
		// The branch browse is a read of its own, against a branch that
		// moved: ask for it again, keeping the commit and the file the user
		// was reading.
		// Left for another page, it is read as that page is shown again.
		if a.branchCommitsBranch != "" {
			a.branchCommitsKeep = commitHashAt(a.branchCommits, a.selectedBranchCommit)
			if a.resume.branchCommitPending {
				// The commit to come back to is still being read.
				a.branchCommitsKeep = a.resume.BranchCommit
			}
			if a.selectedBranchCommitFile >= 0 && a.selectedBranchCommitFile < len(a.branchCommitFiles) {
				a.branchCommitFilesKeepPath = a.branchCommitFiles[a.selectedBranchCommitFile].Path
			}
			a.branchCommitsBranch = ""
		}
		// A narrowed list is a snapshot of Git's search, so each filtered
		// page is read again for the changed commits to show.
		if a.historyFilter.narrows() {
			if checkout {
				a.runCommitFilter(sectionHistory, selected.commit)
			} else {
				a.runCommitFilterMode(sectionHistory, selected.commit, false)
			}
		}
		if a.graphFilter.narrows() {
			if checkout {
				a.runCommitFilter(sectionGraph, selected.commit)
			} else {
				a.runCommitFilterMode(sectionGraph, selected.commit, false)
			}
		}
	}
	if refsChanged || filesChanged {
		a.checkLanguageServerFiles()
	}
	if filesChanged {
		a.refreshCleanCodeDocuments()
		if a.location.IsRemote() {
			// Git reported a change, but only the remote service can read its new
			// details; never fall back to fileSignature's host os.Stat here.
			a.refreshRemoteQuietDetails()
		} else if selected.path == "" || fileSignature(old, selected.path) != fileSignature(snapshot, selected.path) {
			// A file can be saved again without its status changing, and the
			// diff on screen is then out of date: revalidate it without replacing
			// the readable pane with a spinner. A changed result paints once.
			a.requestQuietFileDiff()
		}
	}
}

// keepReflogPages is page, the newest entries as read again, followed by the
// older ones already paged in below them, so that a reader far down stays there.
func keepReflogPages(old, page []repository.Commit) []repository.Commit {
	if len(page) == 0 || len(old) <= len(page) {
		return page
	}
	same := func(a, b repository.Commit) bool {
		return a.ReflogID() == b.ReflogID() && a.Subject == b.Subject && a.UnixTimestamp == b.UnixTimestamp
	}
	for added := range len(page) {
		if held := len(page) - added; slices.EqualFunc(page[added:], old[:held], same) {
			return slices.Concat(page, old[held:])
		}
	}
	return page
}

// readHistoryTopologically switches the session to reading commits with parents
// after their children, which the Graph needs, and re-reads the pages already
// held in that order. Until the Graph is opened the lists read in Git's default
// order, so a history of a million commits shows its first page at once.
func (a *app) readHistoryTopologically() {
	switcher, ok := a.session.(interface{ SetTopologicalHistory(bool) })
	if !ok || a.historyTopological {
		return
	}
	a.historyTopological = true
	switcher.SetTopologicalHistory(true)
	if count := len(a.snapshot.Commits); count > 0 {
		a.reloadVisibleCommitHistory(count)
	}
}

// reloadVisibleCommitHistory reloads only the range the user has already
// paged through. The visible old range remains in place until the coherent
// replacement arrives; failures do not truncate it or move the reader's view.
func (a *app) reloadVisibleCommitHistory(count int) {
	session := a.session
	generation := a.generation
	token := a.commitsToken
	a.commitsLoading = true
	a.commitsError = ""
	ctx := a.snapshot.ReadContext(a.repositoryWork.Context())
	go func() {
		defer a.recoverBackground()
		commits, err := requireHistorySession(session).RecentCommits(ctx, count, 0)
		a.updateChanged(func() bool {
			if generation != a.generation || token != a.commitsToken {
				return false
			}
			a.commitsLoading = false
			if err != nil {
				a.commitsError = safeError(err)
				return isCommitSection(a.workspaceTab)
			}
			if isCommitSection(a.workspaceTab) && !a.commitQueryFor(a.workspaceTab).narrows() {
				index := a.selectedCommit
				hash := commitHashAt(a.snapshot.Commits, index)
				changeID := commitChangeIDAt(a.snapshot.Commits, index)
				a.selectedCommit = selectedRevisionIndex(commits, hash, changeID, index)
			}
			a.snapshot.Commits = commits
			a.commitsMore = len(commits) == count

			return isCommitSection(a.workspaceTab)
		})
	}()
}

// fileState names one file as the working-tree signature does: its status and
// the size and time on disk, or "!" when it is not there.
func fileState(root string, file repository.File) string {
	var b strings.Builder
	fmt.Fprintf(&b, "%+v\x00", file)
	info, err := os.Stat(filepath.Join(root, file.Path))
	if err != nil {
		b.WriteString("!")
	} else {
		fmt.Fprintf(&b, "%d:%d", info.Size(), info.ModTime().UnixNano())
	}
	return b.String()
}

// fileSignature names one file of the working tree as filesSignature does: its
// status and the size and time on disk. A file that is no longer changed has an
// empty signature.
func fileSignature(snapshot repository.Snapshot, path string) string {
	for _, file := range snapshot.Files {
		if file.Path == path {
			return fileState(snapshot.Root, file)
		}
	}
	return ""
}

// snapshotSigns names the working tree, refs and durable recovery data that a
// read found.
type snapshotSigns struct {
	files      string
	refs       string
	codeFiles  string
	operations string
	recovery   string
}

// signSnapshot identifies which parts of the local workspace need refreshing.
// Worktree status is compared directly when these signatures match.
func signSnapshot(snapshot repository.Snapshot) snapshotSigns {
	return snapshotSigns{
		files: filesSignature(snapshot), refs: refsSignature(snapshot), codeFiles: codeFilesSignature(snapshot),
		operations: operationsSignature(snapshot), recovery: recoverySignature(snapshot),
	}
}

// operationsSignature and recoverySignature cover their durable records only.
// Unlike relative stash recency, every field is stable until the journal or a
// recovery ref actually changes.
func operationsSignature(snapshot repository.Snapshot) string {
	var b strings.Builder
	for _, record := range snapshot.Operations {
		fmt.Fprintf(&b, "%d\x00%s\x00%s\x00%s\x00%s\x00%t\x00%d\x00%d\x00%d\x00%s\x00%s\x00%s\x00%s\x00%s\x00%s\x00%s\x00%s\x00%s\x00%s\x00%s\x00%s\x00",
			record.Version, record.ID, record.Kind, record.Summary, record.Status, record.Partial,
			record.CreatedAt, record.FinishedAt, record.UndoneAt, record.Worktree,
			record.Branch, record.BranchAfter, record.HeadBefore, record.HeadAfter,
			record.BeforeState, record.AfterState, record.StashAfter, record.ObjectID,
			record.RefName, record.Message, record.UndoKind)
		fmt.Fprintf(&b, "%s\x00%s\x00%t\x00", record.Error, record.ActiveOperation, record.RebasePaused)
		if record.HistoryPatch != nil {
			fmt.Fprintf(&b, "%+v\x00", *record.HistoryPatch)
		}
		writeWorkSnapshotSignature(&b, record.Snapshot)
	}
	return b.String()
}

func recoverySignature(snapshot repository.Snapshot) string {
	var b strings.Builder
	for i := range snapshot.WorkSnapshots {
		writeWorkSnapshotSignature(&b, &snapshot.WorkSnapshots[i])
	}
	return b.String()
}

func writeWorkSnapshotSignature(b *strings.Builder, snapshot *repository.WorkSnapshot) {
	if snapshot == nil {
		b.WriteString("nil\x00")
		return
	}
	fmt.Fprintf(b, "%s\x00%s\x00%s\x00%s\x00%d\x00",
		snapshot.ID, snapshot.Hash, snapshot.Kind, snapshot.Name, snapshot.CreatedAt)
}

// codeFilesSignature names only changes that can alter the Code explorer's
// paths. Saving an already tracked file changes its Git status, size and mtime,
// but not the tree; rebuilding the index for every keystroke would make the
// list flicker and lose its stable scroll state.
func codeFilesSignature(snapshot repository.Snapshot) string {
	var b strings.Builder
	for _, file := range snapshot.Files {
		if file.Tracked && !file.Added && !file.Deleted && file.PreviousPath == "" {
			continue
		}
		fmt.Fprintf(&b, "%s\x00%s\x00%t\x00%t\x00%t\x00",
			file.Path, file.PreviousPath, file.Tracked, file.Added, file.Deleted)
	}
	return b.String()
}

// filesSignature names the working tree: its changes, the operation Git is in
// the middle of, and the size and time of every changed file. The stat is what
// catches a file saved again when its status alone did not move.
func filesSignature(snapshot repository.Snapshot) string {
	var b strings.Builder
	fmt.Fprintf(&b, "%s\x00%s\x00", snapshot.Root, snapshot.Operation)
	if snapshot.OperationState != nil {
		fmt.Fprintf(&b, "%+v\x00", *snapshot.OperationState)
	}
	for _, file := range snapshot.Files {
		b.WriteString(fileState(snapshot.Root, file))
		b.WriteString("\x00")
	}
	return b.String()
}

// refsSignature names the refs and the lists built from them: the commits, the
// branches, the tags, the stashes, the remotes, the worktrees and the
// submodules. A stash's recency is a relative time, so it is left out: it
// would change on every read without the repository changing.
func refsSignature(snapshot repository.Snapshot) string {
	var b strings.Builder
	fmt.Fprintf(&b, "%s\x00%s\x00", snapshot.Branch, snapshot.Head)
	commits := snapshot.Commits
	if len(commits) > repository.SnapshotCommitLimit {
		commits = commits[:repository.SnapshotCommitLimit]
	}
	for _, commit := range commits {
		fmt.Fprintf(&b, "%s\x00%s\x00%s\x00%s\x00%s\x00%d\x00%v\x00%v\x00",
			commit.Hash, commit.ShortHash, commit.Subject, commit.AuthorName,
			commit.AuthorEmail, commit.UnixTimestamp, commit.Tags(), commit.Parents)
	}
	for _, branch := range snapshot.Branches {
		fmt.Fprintf(&b, "%+v\x00", branch)
	}
	for _, remote := range snapshot.Remotes {
		fmt.Fprintf(&b, "%s\x00%v\x00%v\x00", remote.Name, remote.URLs, remote.PushURLs)
		for _, branch := range remote.Branches {
			fmt.Fprintf(&b, "%s\x00%s\x00%+v\x00", branch.Name, branch.RemoteName, branch.JJBookmark)
		}
	}
	for _, stash := range snapshot.Stashes {
		fmt.Fprintf(&b, "%d\x00%s\x00%s\x00", stash.Index, stash.Name, stash.Hash)
	}
	for _, tag := range snapshot.Tags {
		fmt.Fprintf(&b, "%s\x00%s\x00", tag.Name, tag.Message)
	}
	for _, worktree := range snapshot.Worktrees {
		// File edits and status reads can change these fields between reads
		// of the same refs. Keep the values in the displayed snapshot.
		worktree.Staged, worktree.Modified, worktree.Untracked = 0, 0, 0
		worktree.Ahead, worktree.Behind = 0, 0
		worktree.StatusDeferred = false
		fmt.Fprintf(&b, "%+v\x00", worktree)
	}
	for _, submodule := range snapshot.Submodules {
		fmt.Fprintf(&b, "%+v\x00", submodule)
	}
	reflog := snapshot.Reflog
	if len(reflog) > repository.SnapshotCommitLimit {
		reflog = reflog[:repository.SnapshotCommitLimit]
	}
	for _, commit := range reflog {
		fmt.Fprintf(&b, "%s\x00%s\x00", commit.ReflogID(), commit.Subject)
	}
	// Bisect lives in the gitdir rather than a ref, but its banner belongs
	// to the workspace view just like the operation in progress. Without
	// this, a bisect started from the terminal never repaints the UI.
	fmt.Fprintf(&b, "%+v\x00", snapshot.Bisect)
	return b.String()
}

// repositoryGone is a seam for the check that a repository's .git is gone.
var repositoryGone = repository.RepositoryGone

// repositoryRemoved handles .git being deleted under an open repository. The
// folder is still there, so it stays open as a plain folder: the Git features
// go away with the repository, and the offer to initialize one again follows.
func (a *app) repositoryRemoved() {
	a.notifyTranslated("info", "Git repository removed",
		"The .git folder is gone, so Git features are turned off for this folder.")
	a.beginOpenWithPolicy(openAllowPlainEditor)
}
