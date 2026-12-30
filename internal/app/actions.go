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

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui/editor"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
	"github.com/FleetingEcho/lazygitGo/internal/workspace"
)

// gitExecutableAvailable reports whether the picker can offer initialization.
func gitExecutableAvailable() bool {
	return repository.GitAvailable()
}

// openPolicy controls whether a plain folder opens in the Editor.
type openPolicy uint8

const (
	openGitOnly openPolicy = iota
	openAllowPlainEditor
)

func (a *app) beginOpen() {
	a.beginOpenWithPolicy(openGitOnly)
}

func (a *app) beginOpenWithPolicy(policy openPolicy) {
	a.beginOpenWithCommit(policy, repository.Commit{})
}

func (a *app) beginOpenWithCommit(policy openPolicy, commit repository.Commit) {
	a.errMissingPath = ""
	a.openTerminalOnReady, a.filesToOpenOnReady, a.runOnReady, a.noticeOnReady = false, nil, "", nil
	path := strings.TrimSpace(a.path)
	if _, remote := canonicalRemoteReference(path); !remote && path != "" {
		path = repository.CanonicalWorkspacePath(path)
		a.path = path
	}
	if path == "" {
		a.state = stateError
		a.errMessage = "Choose a repository folder first."
		return
	}

	// Check a remembered local worktree before reclaiming its existing tab.
	// Otherwise a deleted checkout would just activate that tab's stale page,
	// bypassing the gentle error handling below. Remote paths are not local
	// filesystem paths and must continue through their SSH opener.
	if _, remote := canonicalRemoteReference(path); !remote && a.recentWorktree(path) {
		if _, err := os.Stat(path); errors.Is(err, os.ErrNotExist) {
			a.showMissingRecentWorktree(path)
			return
		}
	}

	// A file is not a workspace. Say so in a dialog and leave the page as it
	// was, rather than loading and then failing.
	if _, remote := canonicalRemoteReference(path); !remote {
		if info, err := os.Stat(path); err == nil && !info.IsDir() {
			a.askConfirm(confirmRequest{
				title:        "This is a file, not a folder",
				message:      "A workspace has to be a folder. Choose the folder that holds this file instead.",
				detail:       path,
				confirmLabel: "OK",
				warning:      true,
			})
			return
		}
	}

	// A folder that is gone fails the same way after the workspace has been
	// shown for a moment, which reads as a flash. Say so at once instead.
	if _, remote := canonicalRemoteReference(path); !remote {
		if err := localFolderMissing(path); err != nil {
			a.openingPreview = nil
			a.state = stateError
			a.errMessage = safeError(fmt.Errorf("open repository: %w", err))
			a.errMissingPath = path
			return
		}
	}

	// A window with tabs takes the open over when the repository already has
	// a page, or when the window is full: the hook reports it, and nothing of
	// this page's own read starts.
	if commit.Hash == "" && a.claimOpen != nil && a.claimOpen(path) {
		return
	}

	a.saveWorkspacePosition()
	a.resume = workspaceResume{}
	a.overviewCommitTarget = commit
	a.stopRepositoryWatch()
	a.repositoryWork.Cancel()
	if a.cancelOpen != nil {
		a.cancelOpen()
	}
	// Opening another location transfers ownership away from the old session.
	// Remote implementations use Close to cancel I/O and release SSH channels.
	closeRepositorySession(a.session)
	a.session = nil
	a.closePlainRemote()
	if location, err := workspace.Parse(path); err == nil {
		a.location = location
	} else {
		a.location = workspace.Location{}
	}

	ctx, cancel := context.WithCancel(context.Background())
	a.cancelOpen = cancel
	a.generation++
	generation := a.generation
	a.openingPreview = a.newOpeningPreview(path)
	a.state = stateLoading
	a.errMessage = ""
	resumeDir := ""
	if a.settings.RestoreWorkspace && a.startSectionOnce == 0 && commit.Hash == "" {
		resumeDir = a.pathUserData
		a.openingPreview.restore = savedSectionOf(resumeDir, path)
	}
	a.syncNavSelection()

	go func() {
		defer a.recoverBackground()
		a.openRepository(ctx, path, generation, policy, resumeDir)
	}()
}

// newOpeningPreview is the placeholder view for a folder being opened. It uses
// up the hint that the folder is known not to be a Git repository.
func (a *app) newOpeningPreview(path string) *openingWorkspace {
	preview := &openingWorkspace{root: path, started: time.Now(), plain: a.openPlainNext}
	a.openPlainNext = false
	return preview
}

// openRepository puts a real repository's working tree on screen as soon as
// its core read completes, then fills history and ancillary data in a second
// read. Sessions that do not offer the progressive path keep their original
// one-snapshot behavior, including the fakes used by actions and UI tests.
func (a *app) openRepository(ctx context.Context, path string, generation uint64, policy openPolicy, resumeDir string) {
	started := time.Now()
	session, err := a.opener.Open(ctx, path)
	if err != nil && errors.Is(err, repository.ErrNotRepository) && a.openPlainRemote(ctx, path, generation) {
		// A folder on an SSH host that holds no repository opens in the Editor.
		return
	}
	if err != nil {
		a.update(func() {
			plain := policy != openGitOnly && errors.Is(err, repository.ErrNotRepository)
			missingGit := gitMissingOnOpen(err)
			if missingGit {
				// Without Git nothing can be a repository, but the folder is
				// still fine to browse and edit.
				plain = true
			}
			if plain && generation == a.generation {
				if location, parseErr := workspace.Parse(path); parseErr == nil && !location.IsRemote() && (!missingGit || plainFolderExists(path)) {
					a.cancelOpen = nil
					a.installOpenedRepository(nil, repository.Snapshot{Root: cleanRepoPath(path)})
					created := cleanRepoPath(a.createdFolderGitOfferPath) == cleanRepoPath(path)
					a.createdFolderGitOfferPath = ""
					if created && !missingGit {
						a.notifyCreatedFolderGitOffer(path)
					}
					a.checkGitAfterOpen(!created || missingGit)
					if !missingGit && plainFolderHasJJ(path) {
						a.notifyTranslated("info", "A jj repository without Git",
							"This folder has a .jj directory that Git cannot read, so it opens as a plain folder.")
					}
					return
				}
			}
			a.setOpenError(path, generation, err)
		})
		return
	}
	progressive, ok := session.(repository.ProgressiveSession)
	if !ok {
		readStart := time.Now()
		snapshot, err := readBeforeInstall(session, func() (repository.Snapshot, error) {
			return session.Snapshot(ctx)
		})
		readTime := time.Since(readStart)
		resume := loadWorkspacePosition(resumeDir, session, snapshot, path)
		waitOpeningSkeleton(ctx, started)
		a.update(func() {
			if generation != a.generation {
				closeRepositorySession(session)
				return
			}
			if err != nil {
				closeRepositorySession(session)
				a.setOpenError(path, generation, err)
				return
			}
			a.cancelOpen = nil
			a.performance.statusRead = readTime
			a.resume = resume
			a.installOpenedRepository(session, snapshot)
			a.checkGitAfterOpen(false)
			a.followLinkTarget()
			a.fetchAfterOpen()
		})
		return
	}

	// The history does not wait for the status, which is the slower of the two
	// in a large repository.
	if prefetch, ok := session.(repository.CommitPrefetchSession); ok {
		prefetch.PrefetchCommits(ctx)
	}
	var resume workspaceResume
	var resumeRoot string
	if identified, ok := session.(workspaceSession); ok && resumeDir != "" {
		resumeRoot = identified.Workspace().Root
		resume = loadWorkspacePosition(resumeDir, session, repository.Snapshot{Root: resumeRoot}, path)
		section := resume.Section
		a.update(func() {
			if generation == a.generation && a.openingPreview != nil && a.openingPreview.restore != section {
				a.openingPreview.restore = section
				a.syncNavSelection()
			}
		})
	}
	opening, canDeferFileStats := session.(repository.OpeningFileStatsSession)
	coreStart := time.Now()
	core, coreErr := readBeforeInstall(session, func() (repository.Snapshot, error) {
		if canDeferFileStats {
			return opening.OpeningSnapshot(ctx)
		}
		return progressive.CoreSnapshot(ctx)
	})
	coreTime := time.Since(coreStart)
	if resumeRoot == "" || resumeRoot != core.Root {
		resume = loadWorkspacePosition(resumeDir, session, core, path)
	}
	branchFromCore := core.Head == "" && core.HeadHash != "" && core.Branch != ""
	coreReady := make(chan uint64, 1)
	byPart, streams := session.(repository.PartDetailsSession)
	streams = streams && byPart.StreamsDetails()
	waitOpeningSkeleton(ctx, started)
	a.update(func() {
		if generation != a.generation {
			closeRepositorySession(session)
			coreReady <- 0
			return
		}
		if coreErr != nil {
			closeRepositorySession(session)
			a.setOpenError(path, generation, coreErr)
			coreReady <- 0
			return
		}
		a.performance.statusRead = coreTime
		a.resume = resume
		a.installOpenedRepository(session, core)
		if canDeferFileStats && core.FileStatsDeferred {
			a.loadOpeningFileStats(a.repositoryWork.Context(), opening, core.Files, generation)
		}
		a.checkGitAfterOpen(false)
		a.repositoryDetailsLoading = true
		a.knownDetails().streamed = streams
		a.readShownSection()
		if branchFromCore && !a.graphFilter.defaulted && !a.resume.active {
			a.openDefaultCommitFilters(core.Branch)
		}
		coreReady <- a.snapshotSeq
	})
	coreSequence := <-coreReady
	if coreSequence == 0 {
		return
	}

	showCommits := func(commits []repository.Commit) {
		a.updateChanged(func() bool {
			if generation != a.generation || coreSequence != a.snapshotSeq ||
				!a.repositoryDetailsLoading || a.actionBusy {
				return false
			}
			a.snapshot.Commits = commits
			a.resetCommitPaging(a.snapshot)
			if isCommitSection(a.workspaceTab) && !a.commitQueryFor(a.workspaceTab).narrows() && a.selectedCommit < 0 {
				a.commitList.Choose(0)
			}
			return true
		})
	}
	var details repository.Snapshot
	var detailsErr error
	if streams {
		details, detailsErr = byPart.DetailsByPart(ctx, core, showCommits, func(part repository.SnapshotPart, read repository.Snapshot) {
			a.updateChanged(func() bool { return a.showReadPart(part, read, generation, coreSequence) })
		})
	} else {
		details, detailsErr = readWorkspaceDetails(ctx, progressive, core, showCommits)
	}
	a.update(func() {
		if generation != a.generation {
			return
		}
		a.cancelOpen = nil
		if !a.repositoryDetailsLoading {
			return
		}
		a.repositoryDetailsLoading = false
		defer func() {
			a.fetchAfterOpen()
			if a.changeRequests.waitingDetails {
				a.changeRequests.waitingDetails = false
				a.changeRequests.loading = false
				a.refreshChangeRequests()
			}
			if a.releases.waitingDetails {
				a.releases.waitingDetails = false
				a.releases.loading = false
				a.refreshGitHubReleases()
			}
			if a.actions.waitingDetails {
				a.actions.waitingDetails = false
				a.actions.loading = false
				a.refreshGitHubActions()
			}
			a.loadWaitingRequests()
			a.followLinkTarget()
			if a.refreshPending {
				a.requestQuietRefresh()
			}
		}()
		// An action reads a complete replacement snapshot. Its sequence change
		// (or still-running state) makes this older deferred read irrelevant.
		if coreSequence != a.snapshotSeq || a.actionBusy {
			return
		}
		if detailsErr != nil {
			err := fmt.Errorf("load repository details: %w", detailsErr)
			a.actionError = safeError(err)
			a.actionFailure = nil
			a.notifyError(err)
			return
		}
		selected := a.captureSelection("")
		hadCommitPage := len(a.snapshot.Commits) > 0
		if len(a.snapshot.Commits) > len(details.Commits) {
			// The reader may have paged below the first page while details
			// were loading. Keep those commits and add the initial totals.
			all := append([]repository.Commit(nil), a.snapshot.Commits...)
			copy(all, details.Commits)
			details.Commits = all
		}
		// So may the reader of a reflog that was shown before the rest.
		moreReflog := len(a.snapshot.Reflog) > len(details.Reflog)
		if moreReflog {
			details.Reflog = a.snapshot.Reflog
		}
		a.knownDetails().all = true
		a.snapshot = a.snapshot.WithDetails(details)
		// The lightweight core has no worktree metadata. Now that the current
		// checkout is known, retain its identity on its recent-repository card.
		a.rememberOpened(a.path)
		if !branchFromCore && !a.resume.active {
			a.applyLateCommitFilters(a.snapshot)
		}
		a.snapshotSeq++
		if !hadCommitPage {
			a.resetCommitPaging(a.snapshot)
		}
		if !moreReflog {
			a.resetReflogPaging(a.snapshot)
		}
		a.restoreSelection(selected)
		a.resumeBranch()
	})
}

func readWorkspaceDetails(ctx context.Context, session repository.ProgressiveSession, core repository.Snapshot, publish func([]repository.Commit)) (repository.Snapshot, error) {
	if workspace, ok := session.(repository.WorkspaceDetailsSession); ok {
		return workspace.WorkspaceDetails(ctx, core, publish)
	}
	if history, ok := session.(repository.ProgressiveCommitSession); ok && publish != nil {
		return history.DetailsSnapshotWithCommitPage(ctx, publish)
	}
	return session.DetailsSnapshot(ctx)
}

// deferredStatsFiles is how many changed files make an action show its list
// before counting their lines.
const deferredStatsFiles = 500

// A quiet refresh or action can replace the open's file list while counts are
// running. Only publish into the original list, even if details arrived first.
// A count still running for an earlier list is stopped.
// loadActionFileStats counts the changed lines after an action on one file.
// The files the action did not touch keep the counts the list already had, so
// staging a hunk of one file reads one file's diff, not every changed file's.
func (a *app) loadActionFileStats(ctx context.Context, session repository.OpeningFileStatsSession, old repository.Snapshot, keepPath string, generation uint64) {
	files := a.snapshot.Files
	if keepPath == "" || old.FileStatsDeferred || len(old.Files) == 0 {
		a.loadOpeningFileStats(ctx, session, files, generation)
		return
	}
	before := make(map[string]repository.File, len(old.Files))
	for _, file := range old.Files {
		before[file.Path] = file
	}
	reused := slices.Clone(files)
	var need []string
	for i, file := range reused {
		previous, known := before[file.Path]
		if file.Path == keepPath || !known || previous.Status != file.Status || previous.Staged != file.Staged ||
			previous.Unstaged != file.Unstaged || previous.Tracked != file.Tracked || previous.PreviousPath != file.PreviousPath {
			need = append(need, file.Path)
			if file.PreviousPath != "" {
				need = append(need, file.PreviousPath)
			}
			continue
		}
		reused[i] = previous
	}
	if len(need) == 0 || len(need) > len(files)/2 {
		a.loadOpeningFileStats(ctx, session, files, generation)
		return
	}
	if a.fileStatsCancel != nil {
		a.fileStatsCancel()
	}
	ctx, cancel := context.WithCancel(ctx)
	a.fileStatsCancel = cancel
	go func() {
		defer a.recoverBackground()
		defer cancel()
		filled, err := session.OpeningFileStats(repository.WithStatPaths(ctx, need), files)
		stopped := ctx.Err() != nil
		a.updateChanged(func() bool {
			current := a.snapshot.Files
			if stopped || a.generation != generation || !a.snapshot.FileStatsDeferred ||
				len(current) == 0 || len(files) != len(current) || &current[0] != &files[0] {
				return false
			}
			if err != nil {
				a.notifyError(err)
				return true
			}
			wanted := make(map[string]bool, len(need))
			for _, path := range need {
				wanted[path] = true
			}
			merged := slices.Clone(reused)
			for i := range merged {
				if wanted[merged[i].Path] {
					merged[i] = filled[i]
				}
			}
			a.snapshot.Files = merged
			a.snapshot.FileStatsDeferred = false
			return true
		})
	}()
}

func (a *app) loadOpeningFileStats(ctx context.Context, session repository.OpeningFileStatsSession, files []repository.File, generation uint64) {
	if a.fileStatsCancel != nil {
		a.fileStatsCancel()
	}
	ctx, cancel := context.WithCancel(ctx)
	a.fileStatsCancel = cancel
	go func() {
		defer a.recoverBackground()
		defer cancel()
		filled, err := session.OpeningFileStats(ctx, files)
		// Asked here: the update may run after this goroutine has ended, which
		// cancels the context.
		stopped := ctx.Err() != nil
		a.updateChanged(func() bool {
			current := a.snapshot.Files
			if stopped || a.generation != generation || !a.snapshot.FileStatsDeferred ||
				len(current) == 0 || len(files) != len(current) || &current[0] != &files[0] {
				return false
			}
			if err != nil {
				a.notifyError(err)
				return true
			}
			a.snapshot.Files = filled
			a.snapshot.FileStatsDeferred = false
			return true
		})
	}()
}

// plainFolderExists guards the editor-only fallback taken when Git is missing,
// where nothing else has confirmed the path is a folder.
func plainFolderExists(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.IsDir()
}

// createWorkspaceFolder creates only after the picker confirmation. It then
// follows the normal plain-folder open path so the new folder is immediately
// usable in Editor mode while Git remains an explicit choice.
func (a *app) createWorkspaceFolder(path string, policy openPolicy) {
	path = cleanRepoPath(path)
	if path == "" {
		return
	}
	a.state = stateLoading
	a.errMessage = ""
	a.createdFolderGitOfferPath = ""
	a.generation++
	generation := a.generation
	go func() {
		defer a.recoverBackground()
		creator, ok := a.opener.(workspaceFolderCreator)
		var err error
		if !ok {
			err = errors.New("this workspace source cannot create local folders")
		} else {
			err = creator.CreateWorkspaceFolder(context.Background(), path)
		}
		empty := false
		if err == nil {
			entries, readErr := os.ReadDir(path)
			empty = readErr == nil && len(entries) == 0
		}
		gitAvailable := empty && a.gitAvailable != nil && a.gitAvailable()
		a.update(func() {
			if generation != a.generation {
				return
			}
			if err != nil {
				a.state = stateError
				a.errMessage = safeError(fmt.Errorf("create workspace folder: %w", err))
				return
			}
			a.path = path
			if gitAvailable {
				a.createdFolderGitOfferPath = path
			}
			a.beginOpenWithPolicy(policy)
		})
	}()
}

// notifyCreatedFolderGitOffer gives an empty folder a one-click path from the
// Editor workspace to a full repository with every Git feature enabled.
func (a *app) notifyCreatedFolderGitOffer(path string) {
	path = cleanRepoPath(path)
	a.notifyToast(appToast{
		kind:        "info",
		title:       "Folder created",
		description: tr("Initialize Git to enable changes, history, branches, worktrees, and the other repository features."),
		action:      "Initialize Git",
		onAction: func() {
			if !a.editorOnlyWorkspace() || cleanRepoPath(a.path) != path {
				return
			}
			a.offerInitPath = path
			a.initializeRepository()
		},
		timeout: 8 * time.Second,
	})
}

// showMissingRecentWorktree keeps the picker useful when its checkout was
// removed outside lazygitGo. The recent card remains available for cleanup.
func (a *app) showMissingRecentWorktree(path string) {
	a.state = stateEmpty
	a.path = ""
	a.errMessage = ""
	a.offerInitPath = ""
	a.notify("warning", tr("Open worktree"), tr("Repository folder no longer exists")+"\n"+path)
}

// setOpenError handles a failed initial or core read on the UI loop.
func (a *app) setOpenError(path string, generation uint64, err error) {
	if generation != a.generation {
		return
	}
	a.openingPreview = nil
	a.openTerminalOnReady, a.filesToOpenOnReady, a.runOnReady, a.noticeOnReady = false, nil, "", nil
	a.startSectionOnce = 0
	a.overviewCommitTarget, a.requestTarget = repository.Commit{}, nil
	a.cancelOpen = nil
	a.createdFolderGitOfferPath = ""
	if errors.Is(err, os.ErrNotExist) && a.recentWorktree(path) {
		a.showMissingRecentWorktree(path)
		return
	}
	if errors.Is(err, repository.ErrNotRepository) {
		if location, parseErr := workspace.Parse(path); parseErr == nil && location.IsRemote() {
			a.state = stateEmpty
			a.errMessage = ""
			a.offerInitPath = ""
			a.openSSHWorkspacePicker()
			// Recovery already knows its folder: select the identity without
			// starting /home only to cancel it for the repository read below.
			a.selectSSHWorkspaceProfileAndBrowse(location.ProfileID, false)
			a.ssh.workspaceRoot = location.Root
			a.loadSSHFolder(location.Root, false, false)
			return
		}
		// The folder is plain: offer to make it a repository instead of
		// showing Git's own message.
		a.state = stateEmpty
		a.errMessage = ""
		a.offerInitPath = path
		return
	}
	a.state = stateError
	a.errMessage = safeError(err)
	a.errMissingPath = ""
	if errors.Is(err, os.ErrNotExist) {
		a.errMissingPath = path
		return
	}
	a.warnWithoutWSLGit(path)
}

// installOpenedRepository establishes the state shared by legacy and core
// opening. The sequence changes even for the core so deferred or quiet reads
// from an older snapshot cannot land over it.
func (a *app) installOpenedRepository(session repository.Session, snapshot repository.Snapshot) {
	a.stopRepositoryWatch()
	a.repositoryWatchRetryAt = time.Time{}
	a.repositoryWork.Replace()
	if preview := a.openingPreview; preview != nil && preview.choice != 0 && session != nil {
		a.startSectionOnce = preview.choice
		a.overviewCommitTarget, a.requestTarget = repository.Commit{}, nil
	}
	a.openingPreview = nil
	a.state = stateReady
	a.session = session
	a.historyTopological = false
	if deferrer, ok := session.(interface{ SetDeferCommitStats(bool) }); ok {
		deferrer.SetDeferCommitStats(true)
	}
	var commandLog *repository.CommandLog
	if session != nil {
		commandLog = session.CommandLog()
	}
	a.attachRepositoryCommandLog(commandLog)
	a.commandLogVisible.Store(false)
	a.commandLogOpen = false
	a.lastAutoFetch, a.lastFetched = time.Time{}, time.Time{}
	a.fetching, a.fetchAgain, a.fetchNoticeClosed = nil, false, false
	a.resetLFS()
	a.prSetupBusy = false
	a.confirm = nil
	a.commitSelectionMode = false
	a.commitSelection = nil
	a.cancelTagSelection()
	a.cancelStashSelection()
	a.cancelChangeSelection(false)
	a.cancelChangeSelection(true)
	a.keyboardCopied = nil
	a.keyboardSectionKnown = false
	a.fileRecoveryRefreshSeq++
	a.snapshot = snapshot
	a.snapshotSeq++
	a.repositoryDetailsLoading = false
	a.location = openedLocation(session, snapshot, a.path)
	a.adoptRemoteRepositorySettings()
	a.loadUserIdentity()
	a.path = a.location.String()
	if a.releaseTerminals != nil && !a.cardOnly {
		a.releaseTerminals(a.snapshot.Root)
	}
	a.restoreKeptTerminals()
	if !a.settings.RestoreWorkspace || a.startSectionOnce != 0 || a.overviewCommitTarget.Hash != "" || a.requestTarget != nil || a.editorOnlyWorkspace() {
		a.resume = workspaceResume{}
	}
	// The repository just opened may have its issues elsewhere.
	if a.workspaceTab == sectionIssues && !a.sectionVisible(sectionIssues) {
		a.workspaceTab = sectionChanges
	}
	a.ensureVisibleSection()
	if a.editorOnlyWorkspace() {
		a.rememberOpenedFolder(a.path)
	} else {
		a.rememberOpened(a.path)
	}
	a.resetRepositoryState(snapshot)
	if a.editorOnlyWorkspace() {
		// Plain folders borrow the local Editor without creating or guessing a
		// Git session. Their one visible section is independent of preferences.
		a.startSectionOnce = 0
		a.workspaceTab = sectionCode
		a.syncNavSelection()
	} else {
		switch start := a.repositoryStartSection(); {
		case a.overviewCommitTarget.Hash != "":
			a.openOverviewCommitInHistory(a.overviewCommitTarget)
		case a.requestTarget != nil:
			item := *a.requestTarget
			a.requestTarget = nil
			a.showRequest(item)
		case a.resume.active:
			a.resumeWorkspace(start)
		case start == sectionCode:
			if a.startSectionOnce == sectionCode+1 {
				a.setWorkspaceTab(sectionCode)
			}
		case start == sectionOverview:
			a.workspaceTab = sectionOverview
			a.syncNavSelection()
			a.prepareCockpit()
		default:
			a.setWorkspaceTab(start)
		}
		a.startSectionOnce = 0
		if file := a.startFileOnce; file != "" {
			a.startFileOnce = ""
			a.openGitFileInBuiltInEditor(a.snapshot.Root, file)
		}
		if a.newWorktreeOnce && a.canMutateGitWorkspace() {
			a.beginNewWorktree()
		}
		a.newWorktreeOnce = false
		a.syncRepositoryWatch()
		if !a.cardOnly {
			a.suggestRepositoryPerformance()
		}
	}
	if len(snapshot.Warnings) > 0 {
		// The repository opened with some optional data unavailable (see the
		// load log). Say so once, at the moment it happened, rather than on
		// every refresh.
		a.notify("error", "Repository opened with limited data", strings.Join(snapshot.Warnings, "; "))
	}
	a.refreshWindowTitle()
	a.finishOpeningTerminalIfRequested()
	if files := a.filesToOpenOnReady; files != nil {
		a.filesToOpenOnReady = nil
		// The folder was opened for a file, not asked for: do not index it.
		a.holdFirstCodeSearchIndex()
		a.showDroppedFiles(files)
	}
}

// resetRepositoryState clears everything a frame would read from the
// repository that was open before, so a new one starts with its own choices.
func (a *app) resetRepositoryState(snapshot repository.Snapshot) {
	a.bisectRun = bisectRunUI{}
	a.bisectStashed = false
	a.savedFilters = savedFilterUI{}
	a.jjDraft = jjDraft{}
	a.resetHistoryChanges()
	a.shutdownLocalTransfers()
	a.resetRebaseWorkspace()
	// The first frame of the Changes section chooses its first file and
	// reads its diff, so nothing here reads the old repository's rows.
	a.changeRows = nil
	a.selectedFile = -1
	// The commit list starts at the page the snapshot carries; more pages
	// exist only when that page filled.
	a.resetCommitPaging(snapshot)
	a.resetReflogPaging(snapshot)
	// A new repository's filters are its own: an old filter's branch and its
	// authors belong to the repository that was open before. Each commit
	// page then starts on the branch checked out, which reading the two
	// gives it; the empty snapshot of a closed repository has no branch to
	// default to, and keeps every commit.
	a.historyFilter.reset()
	a.clearHistoryFolds()
	a.graphFilter.reset()
	if !a.resume.active {
		a.applyDefaultCommitFilters(snapshot)
	}
	a.filterOpen = false
	a.authorsToken++
	a.authors = nil
	a.authorsLoading = false
	a.authorsError = ""
	a.branchFilter = repository.CommitFilter{}
	a.branchFilterDraft = repository.CommitFilter{}
	// A new repository shows every change and both sections open.
	a.fileSearch = ""
	a.ignoreUntracked = false
	a.changesFiltersOpen = false
	a.review.reset()
	a.fileStatusFilter = changesStatusAll
	a.fileTreeCollapsed = nil
	a.closeBlameTab()
	a.blameReturn, a.blameTabPending = nil, nil
	a.resetCode()
	a.stagedExpanded, a.changesExpanded = true, true
	a.resetFileDiff()
	a.closeFileHistory()
	a.selectedCommit = -1
	if len(snapshot.Commits) > 0 {
		a.selectedCommit = 0
	}
	// A new repository has not shown its HEAD yet: the Graph scrolls to it and selects it.
	a.graphHeadSeen, a.graphHeadWanted = "", ""
	for _, list := range []*listState{&a.commitList, &a.branchCommitList, &a.reflogList, &a.fileList, &a.stagedList, &a.mergeList,
		&a.branchList, &a.branchRemoteList, &a.stashList, &a.tagList, &a.worktreeList, &a.submoduleList} {
		list.forgetPlace()
	}
	a.branchSearch = ""
	a.selectedBranchRow, a.selectedBranch, a.selectedRemoteRef, a.branchRemoteSel = -1, -1, "", -1
	a.branchGroupCollapsed = [2]bool{}
	a.branchGroupsCache.valid = false
	a.autoFetchStopped = false
	if len(snapshot.Branches) > 0 {
		a.selectedBranchRow, a.selectedBranch = 0, 0
	}
	a.remoteFilter = ""
	a.selectedRemoteRow, a.selectedRemote = -1, -1
	a.selectedRemoteBranchRow, a.selectedRemoteBranch = -1, -1
	a.remoteBranchFilter = ""
	if len(snapshot.Remotes) > 0 {
		a.selectedRemoteRow, a.selectedRemote = 0, 0
		if len(snapshot.Remotes[0].Branches) > 0 {
			a.selectedRemoteBranch, a.selectedRemoteBranchRow = 0, 0
		}
	}
	a.stashFilter = ""
	a.selectedStashRow, a.selectedStash = -1, -1
	if len(snapshot.Stashes) > 0 {
		a.selectedStashRow, a.selectedStash = 0, 0
	}
	a.resetStashDetails()
	a.selectedTag = -1
	a.selectedTagRow = -1
	a.tagFilter = ""
	if len(snapshot.Tags) > 0 {
		a.selectedTag, a.selectedTagRow = 0, 0
	}
	a.worktreeFilter = ""
	a.clearWorktreeStatuses()
	a.selectedWorktreeRow, a.selectedWorktree = -1, -1
	if len(snapshot.Worktrees) > 0 {
		a.selectedWorktreeRow, a.selectedWorktree = 0, 0
	}
	a.submoduleFilter = ""
	a.selectedSubmoduleRow, a.selectedSubmodule = -1, -1
	if len(snapshot.Submodules) > 0 {
		a.selectedSubmoduleRow, a.selectedSubmodule = 0, 0
	}
	a.reflogFilter = ""
	a.reflogFilterApplied, a.reflogFilterDraft = reflogFilter{}, reflogFilter{}
	a.resetListFilters()
	a.reflogFilterOpen = false
	a.reflogFilterSeq++
	a.selectedReflogRow, a.selectedReflog = -1, -1
	if len(snapshot.Reflog) > 0 {
		a.selectedReflogRow, a.selectedReflog = 0, 0
	}
	a.resetBranchCommits()
	a.resetCommitDetails()
	a.stackSync.reset()
	a.performance.reset()
	a.closeHealth()
	a.resetComparison()
	a.resetChangeRequests()
	a.resetGitHubActions()
	a.resetGitHubReleases()
	a.resetNewRequest()
	a.resetIssues()
	a.resetCustomPatch()
	a.resetChangeCourier()
}

// resetCommitPaging starts the commit list at the page a snapshot carries:
// another page exists only when that page filled. A page read in flight is
// dropped, because the snapshot replaced the list it was reading for.
func (a *app) resetCommitPaging(snapshot repository.Snapshot) {
	a.commitsMore = len(snapshot.Commits) >= repository.SnapshotCommitLimit
	a.commitsLoading = false
	a.commitsError = ""
	a.commitsToken++
}

// resetReflogPaging starts Reflog at the page carried by a replacement
// snapshot, dropping an older page read so it cannot append after a reset.
func (a *app) resetReflogPaging(snapshot repository.Snapshot) {
	a.reflogMore = len(snapshot.Reflog) >= repository.SnapshotCommitLimit
	a.reflogLoading = false
	a.reflogError = ""
	a.reflogToken++
}

// resetFileDiff drops the working-tree diff and anything reading one.
func (a *app) resetFileDiff() {
	if a.cancelDiff != nil {
		a.cancelDiff()
		a.cancelDiff = nil
	}
	a.keepStaleDiff()
	a.diffGeneration++
	a.diffKey = ""
	a.diffKind = ""
	a.diffPatch = ""
	a.diffState = nil
	a.diffResumeHunk = nil
	a.diffMedia = nil
	a.diffLoading = false
	a.diffError = ""
	a.conflictState = nil
	a.conflictView = nil
	a.conflictStages = repository.ConflictStages{}
	a.conflictStageViews = [3]*editor.State{}
	a.conflictStageTab = 3
	a.conflictSides = nil
	a.conflictScrollTo = -1
	a.conflictSaveError = ""
	a.conflictSaveVersion = 0
	a.conflictDiffState = nil
	a.conflictDiffPatch = ""
	a.conflictResolver = nil
	a.resetFileEdit()
	a.lineSelectMode = false
	a.clearMultipleLineSelection()
}

// keepStaleDiff remembers the diff on screen before it is dropped. It is only
// to look at: what stages, selects or edits goes by diffState, which is empty
// until the new diff arrives, and its own controls are taken off it here.
func (a *app) keepStaleDiff() {
	diff := a.diffState
	if diff == nil || diff == a.diffEdit.diff || diff.Editable {
		return
	}
	diff.LineSelection, diff.OnLineSelection = false, nil
	diff.Annotations, diff.RenderAnnotation = nil, nil
	a.diffStale, a.diffStaleGeneration = diff, a.generation
}

// staleDiff is the previous diff, while the next one of the same repository is
// being read.
func (a *app) staleDiff() *editor.DiffState {
	if !a.diffLoading || a.diffStaleGeneration != a.generation {
		return nil
	}
	return a.diffStale
}

// beginDiff reads the chosen change's diff again, as an action that rewrote
// the working tree needs.
func (a *app) beginDiff() {
	a.blameGeneration++
	a.blameState = nil
	a.blameLoading = false
	a.blameError = ""
	a.resetFileDiff()
	a.requestFileDiff()
}

// requestFileDiff reads the diff of the chosen change unless the pane already
// shows or is reading it. The detail pane asks on every frame, so a filter, a
// folded section or an action that moved the choice re-reads the diff without
// a click.
func (a *app) requestFileDiff() { a.requestFileDiffMode(false) }

// requestQuietFileDiff conservatively rereads the displayed diff without
// replacing it with a spinner. It publishes only changed output.
func (a *app) requestQuietFileDiff() { a.requestFileDiffMode(true) }

func (a *app) requestFileDiffMode(quiet bool) {
	change, ok := a.detailChange()
	if a.session == nil || !ok {
		if !quiet {
			a.resetFileDiff()
		}
		return
	}
	file := change.diffFile()
	key := file.Path + "\x00" + change.sideKey()
	if file.HasMergeConflicts {
		// A conflicted file is resolved, not diffed: the pane shows the
		// file itself, so the read is keyed by its path alone.
		key = "conflict\x00" + file.Path
	}
	if a.diffKey == key && !quiet {
		return
	}
	if quiet && ((a.diffKey != "" && a.diffKey != key) || a.diffLoading || a.cancelDiff != nil) {
		return
	}

	session := a.session
	repositoryGeneration := a.generation
	if a.cancelDiff != nil {
		// A newer file replaces the old read, not just its publication.
		a.cancelDiff()
	}
	previousTextDiff := quiet && a.diffState != nil
	previousPatch, previousKind := a.diffPatch, a.diffKind
	previousWhole := a.diffWhole
	ctx, cancel := context.WithCancel(a.repositoryWork.Context())
	a.cancelDiff = cancel
	a.diffGeneration++
	generation := a.diffGeneration
	a.diffKey = key
	if !quiet {
		a.diffLoading = true
		a.diffResumeHunk = nil
		a.diffError = ""
		a.keepStaleDiff()
		a.diffState = nil
		a.diffMedia = nil
		a.conflictState = nil
		a.conflictView = nil
		a.conflictStages = repository.ConflictStages{}
		a.conflictStageViews = [3]*editor.State{}
		a.conflictStageTab = 3
		a.conflictSides = nil
		a.conflictSaveError = ""
		a.conflictSaveVersion = 0
		a.conflictDiffState = nil
		a.conflictDiffPatch = ""
		a.conflictResolver = nil
	}

	if file.HasMergeConflicts {
		a.requestConflictFileMode(file, generation, quiet)
		return
	}

	// Settings belong to the UI thread. Carry the options this request used
	// into its worker rather than reading app fields there.
	layout, wrap := a.diffLayout(), a.diffWrap
	options := a.diffOptions
	whole := a.diffWholeFile
	go func() {
		defer a.recoverBackground()
		defer cancel()
		diff, options, tooLarge, err := readWholeDiff(options, whole, func(options repository.DiffOptions) (repository.Diff, error) {
			return requireWorkingTreeDiffSession(session).Diff(ctx, file, options)
		})
		if err == nil && ctx.Err() != nil {
			err = ctx.Err()
		}
		// Quiet reloads used to parse and lay out the complete patch before
		// discovering these same bytes. Reuse only an existing textual state;
		// binary media and patchless buffers still take their original paths.
		reused := quiet && previousTextDiff && err == nil && diff.Patch != "" &&
			diff.Patch == previousPatch && diff.Whole == previousWhole && diff.Kind == previousKind
		var state *editor.DiffState
		var media *mediaReview
		if err == nil && !reused {
			state, err = buildDiffState(layout, wrap, file, diff, options)
			if err == nil && state == nil && isMediaPath(file.Path) {
				media, err = loadMediaReview(ctx, session, repository.MediaRequest{Source: repository.MediaWorkingTree, File: file})
			}
			if err == nil && state != nil {
				state.LineSelection = canonicalDiffOptions(options) && diffSupportsLineStaging(file, diff.Kind)
				if state.LineSelection {
					// Clicks on the numbers are reported back so the mode
					// that picks a range can extend it. The state is passed
					// along because a newer diff may have replaced this one
					// by the time a click lands.
					state.OnLineSelection = safeEvent(func(clicked editor.DiffLineRange) {
						a.extendLineSelection(state, clicked)
						a.changed()
					})
				}
			}
		}
		a.updateChanged(func() bool {
			if generation != a.diffGeneration || repositoryGeneration != a.generation {
				return false
			}
			a.cancelDiff = nil
			a.diffLoading = false
			a.diffStale = nil
			if tooLarge && !quiet {
				a.diffWholeFile = false
				a.notify("warning", tr("Too large to show whole"), tr("The usual lines around each change are shown instead."))
			}
			resumeHunk := a.diffResumeHunk
			a.diffResumeHunk = nil
			pendingKeep := a.keepPending
			a.keepPending = nil
			if err != nil {
				message := safeError(err)
				if quiet && a.diffError == message && a.diffKind == "" && a.diffPatch == "" && a.diffState == nil && sameMediaReview(a.diffMedia, media) {
					return false
				}
				a.diffError = message
				if quiet {
					a.diffKind = ""
					a.diffPatch = ""
					a.diffState = nil
					a.diffMedia = nil
				}
				return true
			}
			if quiet && a.diffError == "" && a.diffKind == diff.Kind && a.diffPatch == diff.Patch && a.diffWhole == diff.Whole &&
				(diff.Patch != "" || samePatchlessDiffText(a.diffState, diff.OldText, diff.NewText)) &&
				sameMediaReview(a.diffMedia, media) {
				a.runPendingKeep(pendingKeep, a.diffState)
				return false
			}
			a.diffError = ""
			a.diffKind = diff.Kind
			a.diffPatch, a.diffWhole = diff.Patch, diff.Whole
			// Hunks follows the viewer's signals on MyGo 1.0, so select
			// the hunk on the UI thread after validating the read.
			if state != nil {
				if count := len(state.Hunks()); count > 0 {
					start := 0
					if resumeHunk != nil {
						start = min(*resumeHunk, count-1)
					}
					state.GoToHunk(start)
				}
			}
			a.diffState = state
			a.diffMedia = media
			a.runPendingKeep(pendingKeep, state)
			return true
		})
	}()
}

func samePatchlessDiffText(state *editor.DiffState, oldText, newText string) bool {
	if state == nil {
		return oldText == "" && newText == ""
	}
	return state.Old.String() == oldText && state.New.String() == newText
}

func (a *app) beginBlame() {
	change, ok := a.selectedChange()
	if a.session == nil || !ok || change.file.Deleted {
		return
	}

	// Blame opens as a tab beside the file's diff. Its content is the editor's
	// own document of the file, with its full-file blame gutter, commit
	// details and the step back to the version before each change, so the two
	// workspaces show one and the same blame. The Editor is not switched to.
	a.closeBlame()
	path := change.file.Path
	if !validCodeRelativePath(path) {
		return
	}
	a.openCodeDocumentLocation(path, "", false, 0, 0, false)
	document := a.code.documents[path]
	if document == nil {
		return
	}
	a.keepCodeTab(path)
	document.blameEnabled = true
	if document.state != nil {
		document.state.HoverDelay = codeBlameHoverDelay
	}
	if document.loaded {
		a.requestCodeBlame(document)
		a.showFullCodeBlame(document)
	} else {
		// The file is still being read: the gutter turns on once it has loaded.
		document.pendingFullBlame = true
	}
	a.blameTabPath = path
	a.blameTabShown = true
	a.blameTabCommit = ""
	a.blameTabScope = ""
	if source, ok := a.diffFileSource(); ok {
		a.blameTabScope = source.scope
	}
	a.keyboardFocus = "code-editor"
}

func (a *app) beginFileAction(stage bool) {
	change, ok := a.selectedChange()
	if a.actionBusy || a.session == nil || !ok {
		return
	}
	a.beginStageFile(change.file, stage)
}

func (a *app) beginRepositoryAction(
	keepPath string,
	action func(context.Context, repository.Session) error,
	onSuccess func(),
) {
	a.beginRepositoryActionMessage("", keepPath, action, onSuccess)
}

// beginRepositoryActionMessage runs an action and, when it succeeds, says so
// with message: the silent actions are the ones whose own pane already
// shows the result, while a push or a delete deserves a notification.
func (a *app) beginRepositoryActionMessage(
	message string,
	keepPath string,
	action func(context.Context, repository.Session) error,
	onSuccess func(),
) {
	successDetail := a.actionDetail
	a.actionDetail = ""
	kind, undoable := a.actionKind, a.actionUndoable
	a.actionKind, a.actionUndoable = workOther, false
	if a.actionBusy || a.session == nil {
		a.actionPlan = ""
		return
	}

	if a.latestChange.stashed {
		a.latestChange = latestChange{} // the stash may be put back by this one
	}
	a.invalidateCodeBlameForRepositoryMutation()
	session := a.session
	commandLog := a.commandLog
	repositoryGeneration := a.generation
	actionStart := commandLog.Marker()
	mutationSerial := a.fileMutation.serial
	// The lists keep their place by what they show, not by index: an action
	// or a refresh that moves a row must not move the user's choice with it.
	selected := a.captureSelection(keepPath)
	selectedCommitHash := selected.commit
	previousOperations := make(map[string]bool, len(a.snapshot.Operations))
	for _, record := range a.snapshot.Operations {
		previousOperations[record.ID] = true
	}
	a.actionBusy = true
	a.startAction(message)
	if kind == workOther {
		kind = workKindOf(message)
	}
	work := a.beginWork(kind, finishedOperation{message: message})
	a.actionWork = work
	startedAction = &actionRun{app: a, started: a.actionStarted}
	a.actionError = ""
	a.actionFailure = nil
	ctx := a.repositoryWork.Context()
	reportStep := a.actionStepReporter(a.actionStarted)
	// Counting the changed lines reads every changed file. With many of them
	// the list is shown as soon as the status is read, and counted after.
	opening, deferStats := session.(repository.OpeningFileStatsSession)
	deferStats = deferStats && len(a.snapshot.Files) >= deferredStatsFiles

	go func() {
		defer a.finishFileMutationAsync(mutationSerial, repositoryGeneration)
		defer a.recoverBackground()
		defer a.abandonWork(work)
		classifier, _ := session.(repository.PermissionClassifier)
		if classifier != nil {
			classifier.ForgetPermission()
		}
		err := action(repository.WithActionSteps(ctx, reportStep), session)
		reportStep(actionStepReading)
		if classifier != nil {
			// A git command refused for ownership becomes an error the window
			// can offer to repeat with sudo, whichever action ran it.
			err = classifier.ClassifyPermission(err)
		}
		actionEnd := commandLog.Marker()
		snapshotFailed := false
		var snapshot repository.Snapshot
		read := false
		readSnapshot := func(ctx context.Context) (repository.Snapshot, error) {
			if deferStats {
				return opening.OpeningSnapshot(ctx)
			}
			if progressive, ok := session.(repository.ProgressiveSession); ok {
				return progressive.CoreSnapshot(ctx)
			}
			return session.Snapshot(ctx)
		}
		if err == nil {
			var snapshotErr error
			snapshot, snapshotErr = readSnapshot(ctx)
			if snapshotErr != nil {
				err = snapshotErr
				snapshotFailed = true
			} else {
				read = true
			}
		} else if left, snapshotErr := readSnapshot(ctx); snapshotErr == nil {
			// A command that stops on a conflict exits with an error while it
			// leaves the working tree changed: a merge, rebase, cherry-pick or
			// revert waiting to be resolved. Read what it left, so the Changes
			// section shows the conflict rather than the state before the
			// action, and switching to it after the error needs no refresh.
			snapshot = left
			read = true
		}
		work.land()
		a.update(func() {
			if repositoryGeneration != a.generation {
				work.cancel()
				return
			}
			if snapshotFailed {
				work.finish(nil)
			} else {
				work.finish(err)
			}
			a.actionBusy = false
			defer func() {
				a.finishFileMutation(mutationSerial)
				if a.refreshPending && !a.repositoryDetailsLoading {
					a.requestQuietRefresh()
				}
			}()
			if read {
				a.repositoryDetailsLoading = false
				if a.snapshot.Branch != snapshot.Branch {
					a.commitSelection = nil
				}
				oldSnapshot := a.snapshot
				if _, ok := session.(repository.ProgressiveSession); ok {
					snapshot = snapshot.WithDetails(oldSnapshot)
				}
				a.fileRecoveryRefreshSeq++
				a.snapshot = snapshot
				a.snapshotSeq++
				a.cockpitRepositoryMoved(oldSnapshot)
				a.loadUserIdentity()
				checkout := a.refreshCodeAfterCheckout(oldSnapshot, snapshot)
				a.refreshCleanCodeDocuments()
				a.checkLanguageServerFiles()
				a.refreshCodeBlameAfterRepositoryMutation()
				a.resetCommitPaging(snapshot)
				a.resetReflogPaging(snapshot)
				a.restoreSelection(selected)
				a.revealMovedChange(selected, oldSnapshot.Files)
				// Branch details are refreshed with the deferred snapshot below.
				// Legacy full-snapshot implementations retain their reset.
				if _, progressive := session.(repository.ProgressiveSession); !progressive {
					a.resetBranchCommits()
				}
				a.resetCommitDetails()
				if deferStats && a.snapshot.FileStatsDeferred {
					a.loadActionFileStats(ctx, opening, oldSnapshot, keepPath, repositoryGeneration)
				}
				// A narrowed commit list is a snapshot of Git's search, so each
				// page that is filtered must be read again for the action's
				// commits to show.
				if a.historyFilter.narrows() {
					if checkout {
						a.runCommitFilter(sectionHistory, selectedCommitHash)
					} else {
						a.runCommitFilterMode(sectionHistory, selectedCommitHash, false)
					}
				}
				if a.graphFilter.narrows() {
					if checkout {
						a.runCommitFilter(sectionGraph, selectedCommitHash)
					} else {
						a.runCommitFilterMode(sectionGraph, selectedCommitHash, false)
					}
				}
				a.beginDiff()
				a.resetStashDetails()
			}
			cancelled := errors.Is(err, errFetchCancelled)
			if partial, ok := repository.AsPartialStage(err); ok {
				a.notifySkippedFiles(partial.Files)
			} else if err != nil && !cancelled {
				a.actionError = safeError(err)
				start, end := actionStart, actionEnd
				if snapshotFailed {
					start = actionEnd
					end = commandLog.Marker()
				}
				if snapshotFailed {
					a.notifyDoneButNotRead(message, err, a.markActionFailure(commandLog, start, end, err))
				} else {
					a.recordActionFailure(commandLog, start, end, err)
				}
			}
			if (err == nil || snapshotFailed) && onSuccess != nil {
				onSuccess()
			}
			if err == nil {
				if undoable {
					a.notifyUndoableDetail(tr(message), successDetail)
				} else {
					a.notifyRepositorySuccessDetail(message, successDetail, previousOperations)
				}
			}
			if read {
				if progressive, ok := session.(repository.ProgressiveSession); ok {
					a.refreshActionDetails(progressive)
				} else {
					a.refreshWorktreeStatusesAfterMutation()
				}
			}
		})
	}()
}

// refreshActionDetails refreshes the ancillary information that is not needed
// to show the accepted action's updated files. It can never replace the live
// core. Sequence, repository generation, and a newer accepted action guard
// against publishing an older workspace over the current one.
func (a *app) refreshActionDetails(session repository.ProgressiveSession) {
	generation := a.generation
	sequence := a.snapshotSeq
	a.repositoryDetailsLoading = true
	ctx := a.repositoryWork.Context()
	core := a.snapshot
	commandStart := a.commandLog.Marker()
	go func() {
		defer a.recoverBackground()
		details, err := readWorkspaceDetails(ctx, session, core, nil)
		a.updateChanged(func() bool {
			if generation != a.generation || sequence != a.snapshotSeq {
				return false
			}
			a.repositoryDetailsLoading = false
			defer a.loadWaitingRequests()
			if a.actionBusy {
				return false
			}
			if errors.Is(err, context.Canceled) {
				return false // the repository is being left, for a new worktree say
			}
			if err != nil {
				a.recordActionFailure(a.commandLog, commandStart, a.commandLog.Marker(), fmt.Errorf("load repository details: %w", err))
				if a.refreshPending {
					a.requestQuietRefresh()
				}
				return true
			}
			a.knownDetails().all = true
			current := a.snapshot
			next := current.WithDetails(details)
			a.applyQuietSnapshot(next,
				snapshotSigns{refs: refsSignature(current)},
				snapshotSigns{refs: refsSignature(next)})
			a.refreshWorktreeStatusesAfterMutation()
			if stashHashesChanged(current.Stashes, a.snapshot.Stashes) {
				// Stashes are numbered from the newest: a read made before this
				// list arrived named the old numbers, so it may hold another
				// stash's files. Read the chosen stash again by its new number.
				a.resetStashDetails()
			}
			if a.refreshPending && !a.repositoryDetailsLoading {
				a.requestQuietRefresh()
			}
			return true
		})
	}()
}

// recordActionFailure binds the error and its View log action to one command
// ID. Even ancillary publication errors must not lead to an unrelated log row.
func (a *app) recordActionFailure(log *repository.CommandLog, start, end uint64, err error) {
	if err != nil {
		a.notifyError(err, a.markActionFailure(log, start, end, err))
	}
}

// markActionFailure keeps err for the status bar, and finds its command.
func (a *app) markActionFailure(log *repository.CommandLog, start, end uint64, err error) commandLogFailureTarget {
	a.actionError = safeError(err)
	a.actionFailure = nil
	target := commandLogFailureTarget{log: log}
	if a.commandLog != nil {
		target.id = log.FailRange(start, end, safeError(err))
	}
	if target.id != 0 {
		selected := target
		a.actionFailure = &selected
	}
	return target
}

// notifyDoneButNotRead tells of an action that worked, after which the
// repository could not be read. Called a failure, it would be done twice.
func (a *app) notifyDoneButNotRead(message string, err error, target commandLogFailureTarget) {
	details := []string{tr("The action itself is done, so do not repeat it. What you see may be out of date.")}
	if message != "" {
		details = append(details, tr(message))
	}
	a.notifyToast(appToast{
		kind:        "warning",
		title:       "It worked, but the page could not be updated",
		description: strings.Join(append(details, safeError(err)), "\n"),
		action:      "Refresh",
		onAction:    a.beginRefresh,
		moreActions: []appToastAction{{label: "View log", onAction: a.openFailedCommandAction(&target)}},
		timeout:     14 * time.Second,
	})
}

func (a *app) beginRefresh() {
	if a.connectionLost() {
		a.reconnect()
		return
	}
	if a.workspaceTab == sectionOverview {
		// The Overview's own reads are not part of the repository snapshot.
		a.refreshCockpit()
	}
	selectedPath := ""
	if row, ok := a.selectedChange(); ok {
		selectedPath = row.file.Path
	}
	busy := a.actionBusy
	a.beginRepositoryAction(selectedPath, func(context.Context, repository.Session) error {
		return nil
	}, nil)
	if !busy && a.actionBusy {
		// It ends without a message, and this only names it while it runs.
		a.actionDoing = tr("Refreshing")
	}
}

// repositorySelection is what the sections show, named rather than indexed:
// the chosen file and the side of the working tree it is on, then the chosen
// commit, branch, stash, tag, remote, worktree and submodule. A snapshot read
// after an action, or a background refresh, puts it back so the lists move
// under the data rather than under the user.
type reflogSelection struct {
	hash      string
	subject   string
	timestamp int64
}

type repositorySelection struct {
	path     string
	staged   bool
	branch   string
	commit   string
	changeID string
	// commitRow is where that commit was, to tell apart rows that show the
	// same hash (a rebase lists its pending picks beside the real commits).
	commitRow    int
	remote       string
	remoteBranch string
	stash        string
	tag          string
	worktree     string
	submodule    string
	reflog       reflogSelection
	// next is the row to move to when the action takes the file at path out
	// of its section.
	next *stageNext
}

// captureSelection names what the sections show now. A caller naming a file
// keeps that file, as a row's icon does; otherwise the chosen file is kept on
// the side of the working tree it is on.
func (a *app) captureSelection(keepPath string) repositorySelection {
	selected := repositorySelection{path: keepPath}
	if next := a.stageNext; next != nil && next.from == keepPath {
		selected.next = next
	}
	a.stageNext = nil
	if row, ok := a.selectedChange(); ok {
		if selected.path == "" {
			selected.path, selected.staged = row.file.Path, row.staged
		} else if row.file.Path == selected.path {
			selected.staged = row.staged
		}
	}
	if a.selectedBranch >= 0 && a.selectedBranch < len(a.snapshot.Branches) {
		selected.branch = a.snapshot.Branches[a.selectedBranch].Name
	}
	selected.commit = commitHashAt(a.visibleCommits(), a.selectedCommit)
	if !isCommitSection(a.workspaceTab) || !a.commitQueryFor(a.workspaceTab).applied.OnlyCommit {
		selected.changeID = commitChangeIDAt(a.visibleCommits(), a.selectedCommit)
	}
	selected.commitRow = a.selectedCommit
	if a.selectedRemote >= 0 && a.selectedRemote < len(a.snapshot.Remotes) {
		selected.remote = a.snapshot.Remotes[a.selectedRemote].Name
		branches := a.snapshot.Remotes[a.selectedRemote].Branches
		if a.selectedRemoteBranch >= 0 && a.selectedRemoteBranch < len(branches) {
			selected.remoteBranch = branches[a.selectedRemoteBranch].Name
		}
	}
	if a.selectedStash >= 0 && a.selectedStash < len(a.snapshot.Stashes) {
		selected.stash = a.snapshot.Stashes[a.selectedStash].Hash
	}
	if a.selectedTag >= 0 && a.selectedTag < len(a.snapshot.Tags) {
		selected.tag = a.snapshot.Tags[a.selectedTag].Name
	}
	if a.selectedWorktree >= 0 && a.selectedWorktree < len(a.snapshot.Worktrees) {
		selected.worktree = a.snapshot.Worktrees[a.selectedWorktree].Path
	}
	if a.selectedSubmodule >= 0 && a.selectedSubmodule < len(a.snapshot.Submodules) {
		selected.submodule = a.snapshot.Submodules[a.selectedSubmodule].Path
	}
	if a.selectedReflog >= 0 && a.selectedReflog < len(a.snapshot.Reflog) {
		entry := a.snapshot.Reflog[a.selectedReflog]
		selected.reflog = reflogSelection{entry.ReflogID(), entry.Subject, entry.UnixTimestamp}
	}
	return selected
}

// restoreSelection puts the choices captureSelection named back on the
// snapshot the app now holds, rebuilding the Changes rows around them.
func (a *app) restoreSelection(selected repositorySelection) {
	a.changeRows = a.changeRowsFrom(a.snapshot.Files)
	a.selectedFile = changeRowIndex(a.changeRows, selected.path, selected.staged)
	if a.selectedFile < 0 {
		a.selectedFile = firstChangeFile(a.changeRows)
	}
	a.selectedBranch = selectedBranchIndex(a.snapshot.Branches, selected.branch)
	a.syncBranchRow()
	commits := a.visibleCommits()
	a.selectedCommit = a.commitRowAfter(commits, selected.commit, selectedRevisionIndex(commits, selected.commit, selected.changeID, selected.commitRow))
	a.selectedRemote = selectedRemoteIndex(a.snapshot.Remotes, selected.remote)
	if a.selectedRemote >= 0 {
		a.selectedRemoteBranch = selectedRemoteBranchIndex(a.snapshot.Remotes[a.selectedRemote].Branches, selected.remoteBranch)
	} else {
		a.selectedRemoteBranch = -1
	}
	a.syncRemoteRow()
	a.selectedStash = selectedStashIndex(a.snapshot.Stashes, selected.stash)
	a.syncStashRow()
	a.selectedTag = selectedTagIndex(a.snapshot.Tags, selected.tag)
	a.chooseWantedTag()
	a.syncTagRow()
	a.selectedWorktree = selectedWorktreeIndex(a.snapshot.Worktrees, selected.worktree)
	a.syncWorktreeRow()
	a.selectedSubmodule = selectedSubmoduleIndex(a.snapshot.Submodules, selected.submodule)
	a.syncSubmoduleRow()
	a.selectedReflog = selectedReflogIndex(a.snapshot.Reflog, selected.reflog)
	a.syncReflogRow()
}

func selectedBranchIndex(branches []repository.Branch, name string) int {
	for i, branch := range branches {
		if branch.Name == name {
			return i
		}
	}
	if len(branches) > 0 {
		return 0
	}
	return -1
}

func commitChangeIDAt(commits []repository.Commit, index int) string {
	if index >= 0 && index < len(commits) {
		return commits[index].ChangeID()
	}
	return ""
}

func selectedRevisionIndex(commits []repository.Commit, hash, changeID string, near int) int {
	index := selectedCommitIndexNear(commits, hash, near)
	if changeID == "" || commitHashAt(commits, index) == hash {
		return index
	}
	match := -1
	for i, commit := range commits {
		if commit.ChangeID() == changeID {
			if match >= 0 {
				// Divergence is ambiguous. Keep the previous row where possible.
				if near >= 0 && near < len(commits) && commits[near].ChangeID() != changeID {
					return near
				}
				return -1
			}
			match = i
		}
	}
	if match >= 0 {
		return match
	}
	return index
}

// selectedCommitIndexNear is selectedCommitIndex for a list that may show one
// hash twice: of the rows with the hash, the one nearest where the choice was.
func selectedCommitIndexNear(commits []repository.Commit, hash string, near int) int {
	best, distance := -1, 0
	for i, commit := range commits {
		if commit.Hash != hash {
			continue
		}
		if d := max(i-near, near-i); best < 0 || d < distance {
			best, distance = i, d
		}
	}
	if best >= 0 {
		return best
	}
	return selectedCommitIndex(commits, hash)
}

func selectedCommitIndex(commits []repository.Commit, hash string) int {
	for i, commit := range commits {
		if commit.Hash == hash {
			return i
		}
	}
	if len(commits) > 0 {
		return 0
	}
	return -1
}

func selectedRemoteIndex(remotes []repository.Remote, name string) int {
	for i, remote := range remotes {
		if remote.Name == name {
			return i
		}
	}
	if len(remotes) > 0 {
		return 0
	}
	return -1
}

func selectedRemoteBranchIndex(branches []repository.RemoteBranch, name string) int {
	for i, branch := range branches {
		if branch.Name == name {
			return i
		}
	}
	if len(branches) > 0 {
		return 0
	}
	return -1
}

func selectedStashIndex(stashes []repository.Stash, hash string) int {
	for i, stash := range stashes {
		if stash.Hash == hash {
			return i
		}
	}
	if len(stashes) > 0 {
		return 0
	}
	return -1
}

func selectedTagIndex(tags []repository.Tag, name string) int {
	for i, tag := range tags {
		if tag.Name == name {
			return i
		}
	}
	if len(tags) > 0 {
		return 0
	}
	return -1
}

func selectedWorktreeIndex(worktrees []repository.Worktree, path string) int {
	for i, worktree := range worktrees {
		if worktree.Path == path {
			return i
		}
	}
	if len(worktrees) > 0 {
		return 0
	}
	return -1
}

func selectedSubmoduleIndex(submodules []repository.Submodule, path string) int {
	for i, submodule := range submodules {
		if submodule.Path == path {
			return i
		}
	}
	if len(submodules) > 0 {
		return 0
	}
	return -1
}

func selectedReflogIndex(entries []repository.Commit, selected reflogSelection) int {
	for i, entry := range entries {
		if entry.ReflogID() == selected.hash && entry.Subject == selected.subject &&
			entry.UnixTimestamp == selected.timestamp {
			return i
		}
	}
	if len(entries) > 0 {
		return 0
	}
	return -1
}

// chooseRepositoryFolder is the native directory chooser. Tests answer it
// without opening a desktop dialog.
var chooseRepositoryFolder = func(options mygo.OpenDialogOptions) ([]string, error) {
	return mygo.Dialog.Open(options)
}

func (a *app) browse() {
	generation := a.generation
	policy := a.pickerOpenPolicy()
	defaultPath := a.path
	if a.location.IsRemote() {
		defaultPath = ""
	} else if location, err := workspace.Parse(defaultPath); err == nil && location.IsRemote() {
		defaultPath = ""
	}
	options := mygo.OpenDialogOptions{
		Parent:      a.window,
		Title:       tr("Open Git Repository"),
		DefaultPath: defaultPath,
		ButtonLabel: tr("Open"),
		Directory:   true,
	}
	go func() {
		defer a.recoverBackground()
		paths, err := chooseRepositoryFolder(options)
		a.updateChanged(func() bool {
			if generation != a.generation {
				return false
			}
			if err != nil {
				a.state = stateError
				a.errMessage = safeError(err)
				return true
			}
			if len(paths) == 0 {
				return false
			}
			a.path = paths[0]
			a.beginOpenWithPolicy(policy)
			return true
		})
	}()
}

// cancelLoading stops the open in flight and puts the picker back, for a read
// that takes longer than the user wants to wait.
func (a *app) cancelLoading() {
	a.openingPreview = nil
	if a.cancelOpen != nil {
		a.cancelOpen()
		a.cancelOpen = nil
	}
	a.generation++
	a.state = stateEmpty
	a.errMessage = ""
	a.offerInitPath = ""
}

// initializeRepository adopts the folder the picker offered: it makes a Git
// repository there, then opens it like any other.
func (a *app) initializeRepository() {
	path := a.offerInitPath
	if path == "" {
		return
	}
	a.offerInitPath = ""
	a.state = stateLoading
	a.errMessage = ""
	a.generation++
	generation := a.generation
	go func() {
		defer a.recoverBackground()
		err := a.opener.Init(context.Background(), path)
		a.update(func() {
			if generation != a.generation {
				return
			}
			if err != nil {
				a.state = stateError
				a.errMessage = safeError(err)
				return
			}
			a.path = path
			a.beginOpen()
		})
	}()
}

// dismissInitOffer leaves a plain folder alone, back on the picker.
func (a *app) dismissInitOffer() {
	a.offerInitPath = ""
}

// chooseAnotherFolder drops the init offer and opens the folder dialog, for a
// folder that turned out to be the wrong one.
func (a *app) chooseAnotherFolder() {
	a.offerInitPath = ""
	a.browse()
}

// closeRepository puts the open repository aside: in a window with tabs that
// is closing the page, and on its own it leaves the picker in place.
func (a *app) closeRepository() {
	if a.closeTab != nil {
		// The shell performs the same preparation immediately before removing
		// the tab. Keeping its confirmation flow here avoids prompting twice.
		a.closeTab()
		return
	}
	a.confirmCodeChanges(a.dirtyCodePaths(), func() {
		a.prepareShutdown(func(ok bool) {
			if ok {
				a.shutdown()
			}
		})
	})
}

// prepareShutdown flushes local editors synchronously. For SSH it leaves the
// workspace and session untouched until every dirty or in-flight Changes-pane
// save has completed, then reports whether closing may proceed. Concurrent
// callers join the same save rather than starting duplicate writes.
func (a *app) prepareShutdown(done func(bool)) {
	if done == nil {
		done = func(bool) {}
	}
	preparation := &a.code.shutdown
	if preparation.running {
		preparation.callbacks = append(preparation.callbacks, done)
		return
	}

	// Home/profile operations and their callbacks belong to this page too.
	// They are independent of the repository save and can be retired now.
	a.closeSSHWorkspacePicker()
	a.respondSSHHostKey(false)
	if !a.location.IsRemote() {
		a.flushEdits()
		a.waitConflictWrite()
		done(true)
		return
	}

	preparation.running = true
	preparation.callbacks = append(preparation.callbacks, done)
	a.saveRemoteFileEditsWithClient(a.code.remoteFileEdit.client, func(ok bool) {
		preparation.running = false
		callbacks := preparation.callbacks
		preparation.callbacks = nil
		for _, callback := range callbacks {
			callback(ok)
		}
	})
}

// shutdown releases everything the open repository held, leaving the app on
// the picker, so another repository can be opened without restarting.
func (a *app) shutdown() {
	a.saveWorkspacePosition()
	a.resume = workspaceResume{}
	a.openTerminalOnReady, a.filesToOpenOnReady, a.runOnReady, a.noticeOnReady = false, nil, "", nil
	a.stopOverview()
	a.generation++
	a.repositoryWork.Cancel()
	if a.customCommandCancel != nil {
		a.customCommandCancel()
		a.customCommandCancel = nil
	}
	for _, done := range []<-chan struct{}{a.customCommandDone, a.bisectRun.done} {
		if done == nil {
			continue
		}
		// Cancellation and joining are different operations. The UI must not
		// return from shutdown while context cancellation is still unwinding
		// a descendant. Every successful job closes this channel before exit.
		select {
		case <-done:
		case <-time.After(4 * time.Second):
			a.commandLog.Note(tr("The command did not stop in time; shutdown reached its wait limit."))
		}
	}
	a.customCommandDone = nil
	a.customCommandRunning = false
	a.customCommandSeq++
	a.stopRepositoryWatch()
	if a.cancelOpen != nil {
		a.cancelOpen()
		a.cancelOpen = nil
	}
	a.generation++
	a.invalidateHomeBackgroundWork()
	// The pane's editors are written before their state goes, as closing the
	// window leaves no frame to save them.
	a.flushEdits()
	a.waitConflictWrite()
	a.actionBusy = false
	a.actionError = ""
	a.actionFailure = nil
	a.fileMutation.serial++
	a.fileMutation.phase = fileMutationIdle
	a.repositoryDetailsLoading = false
	a.refreshToken++
	a.refreshBusy = false
	a.refreshPending = false
	a.resetTerminal()
	a.diffFullscreen = false
	a.diffZen = false
	// What a maximized pane folded away is not left folded.
	a.restoreMaximizedPane()
	a.restoreMaximizedGraph()
	a.branchFullscreen = false
	a.closeAllForms()
	a.resetRepositoryState(repository.Snapshot{})
	a.commandLog.SetListener(nil)
	a.commandLogVisible.Store(false)
	closeRepositorySession(a.session)
	a.session = nil
	a.closePlainRemote()
	a.location = workspace.Location{}
	a.commandLog = nil
	a.commandLogOpen = false
	a.confirm = nil
	a.pendingToasts = nil
	a.snapshot = repository.Snapshot{}
	a.state = stateEmpty
	a.path = ""
	a.errMessage = ""
	a.offerInitPath = ""
	a.refreshWindowTitle()
}

// finishOpeningTerminalIfRequested starts the shell only after the requested
// worktree has supplied a real root. Failed, replaced and closed opens clear it.
func (a *app) finishOpeningTerminalIfRequested() {
	if tell := a.noticeOnReady; tell != nil {
		a.noticeOnReady = nil
		tell()
	}
	if command := a.runOnReady; command != "" {
		a.runOnReady, a.openTerminalOnReady = "", false
		a.openTerminal()
		a.sendTerminalLine(command)
		return
	}
	if !a.openTerminalOnReady {
		return
	}
	a.openTerminalOnReady = false
	a.openTerminal()
}

// refreshWindowTitle names the repository in the window's title when the app
// owns the window. A page of a tabbed window leaves the title to the shell,
// which names whichever page is on screen.
func (a *app) refreshWindowTitle() {
	if a.window == nil || a.closeTab != nil {
		return
	}
	title := appName
	if a.state == stateReady && a.snapshot.Root != "" {
		title = repoName(a.snapshot.Root) + " — " + appName
	}
	a.window.SetTitle(title)
}

// stashHashesChanged reports whether two stash lists differ in which stash sits
// at which number.
func stashHashesChanged(before, after []repository.Stash) bool {
	if len(before) != len(after) {
		return true
	}
	for i := range before {
		if before[i].Hash != after[i].Hash {
			return true
		}
	}
	return false
}

// plainFolderHasJJ reports a .jj directory in a folder that did not open as a
// repository.
func plainFolderHasJJ(path string) bool {
	info, err := os.Stat(filepath.Join(cleanRepoPath(path), ".jj"))
	return err == nil && info.IsDir()
}
