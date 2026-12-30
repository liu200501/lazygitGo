package app

import (
	"context"
	"errors"
	"path"
	"slices"
	"strings"
	"sync/atomic"

	"github.com/egoist/mygo/ui"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

// The pages of the Git LFS dialog.
const (
	lfsOverview = iota
	lfsPatterns
	lfsFiles
	lfsLocks
)

// lfsRun is the Git LFS action in progress. Its figures are the UI thread's.
type lfsRun struct {
	cancel   context.CancelFunc
	byUser   atomic.Bool
	progress repository.LFSProgress
}

// lfsUIState is the Git LFS dialog and what is known of the repository's locks,
// which the Changes page warns with whether the dialog was opened or not.
type lfsUIState struct {
	open bool
	page int
	// token tells the reads of one opening or refresh from those before.
	token   uint64
	cancel  context.CancelFunc
	loading bool
	err     string
	status  repository.LFSStatus

	patterns []repository.LFSPattern
	files    []repository.LFSFile
	// filesErr is why the files could not be listed while the rest was read.
	filesErr string
	query    string

	pattern  string
	lockable bool

	locks []repository.LFSLock
	// locksAsked is set once the server was asked, and locksErr is its refusal.
	locksAsked   bool
	locksLoading bool
	locksErr     error

	// checking is the preview a prune starts with.
	checking bool
	run      *lfsRun
}

func (a *app) lfsSession() (repository.LFSSession, bool) {
	session, ok := a.session.(repository.LFSSession)
	return session, ok
}

// lfsUnavailable is why this repository's Git LFS cannot be managed, or "".
func (a *app) lfsUnavailable() string {
	if !a.canMutateGitWorkspace() {
		return tr("Git LFS cannot be managed in a jj repository: jj does not run Git's LFS filters.")
	}
	if _, ok := a.lfsSession(); !ok {
		return tr("Git LFS cannot be managed in this workspace.")
	}
	return ""
}

func (a *app) openLFS() { a.openLFSPage(lfsOverview) }

func (a *app) openLFSPage(page int) {
	if a.session == nil {
		return
	}
	a.lfs.open, a.lfs.page = true, page
	a.lfs.query, a.lfs.pattern, a.lfs.lockable = "", "", false
	a.lfs.locksAsked, a.lfs.locksErr = false, nil
	a.loadLFS()
	a.showLFSPage(page)
}

// closeLFS leaves a running action alone: the header still tells of it, and
// opening the dialog again shows how far it is.
func (a *app) closeLFS() {
	a.lfs.open = false
	if a.lfs.cancel != nil {
		a.lfs.cancel()
		a.lfs.cancel = nil
	}
	a.lfs.token++
	a.lfs.loading, a.lfs.locksLoading, a.lfs.checking = false, false, false
}

// resetLFS forgets everything read from the repository being left.
func (a *app) resetLFS() {
	a.closeLFS()
	a.lfs = lfsUIState{token: a.lfs.token}
}

func (a *app) showLFSPage(page int) {
	a.lfs.page = page
	if page == lfsLocks && !a.lfs.locksAsked {
		a.loadLFSLocks()
	}
}

// loadLFS reads what the dialog shows, except the locks: those need the server.
func (a *app) loadLFS() {
	session, ok := a.lfsSession()
	if !ok || !a.canMutateGitWorkspace() || !a.lfs.open {
		return
	}
	if a.lfs.cancel != nil {
		a.lfs.cancel()
	}
	ctx, cancel := context.WithCancel(a.repositoryWork.Context())
	a.lfs.cancel = cancel
	a.lfs.token++
	token, generation := a.lfs.token, a.generation
	interrupted := a.lfs.locksLoading
	a.lfs.loading, a.lfs.locksLoading, a.lfs.checking, a.lfs.err = true, false, false, ""
	if interrupted {
		a.lfs.locksAsked = false
		a.showLFSPage(a.lfs.page)
	}
	go func() {
		defer a.recoverBackground()
		status, err := session.LFSStatus(ctx)
		var patterns []repository.LFSPattern
		var files []repository.LFSFile
		var filesErr error
		if err == nil && status.Installed {
			if patterns, err = session.LFSPatterns(ctx); err == nil {
				files, filesErr = session.LFSFiles(ctx)
			}
		}
		a.updateChanged(func() bool {
			if token != a.lfs.token || generation != a.generation {
				return false
			}
			a.lfs.loading, a.lfs.err, a.lfs.filesErr = false, "", ""
			if err != nil {
				a.lfs.err = lfsProblem(err)
				return true
			}
			a.lfs.status, a.lfs.patterns, a.lfs.files = status, patterns, files
			if filesErr != nil {
				a.lfs.filesErr = lfsProblem(filesErr)
			}
			return true
		})
	}()
}

// loadLFSLocks asks the server who holds what.
func (a *app) loadLFSLocks() {
	session, ok := a.lfsSession()
	if !ok || !a.canMutateGitWorkspace() || a.lfs.locksLoading {
		return
	}
	ctx, cancel := context.WithCancel(a.repositoryWork.Context())
	previous := a.lfs.cancel
	a.lfs.cancel = func() {
		cancel()
		if previous != nil {
			previous()
		}
	}
	token, generation := a.lfs.token, a.generation
	a.lfs.locksLoading, a.lfs.locksAsked, a.lfs.locksErr = true, true, nil
	go func() {
		defer a.recoverBackground()
		defer cancel()
		locks, err := session.LFSLocks(ctx)
		a.updateChanged(func() bool {
			if token != a.lfs.token || generation != a.generation {
				return false
			}
			a.lfs.locksLoading, a.lfs.locksErr = false, err
			if err == nil {
				a.lfs.locks = locks
			}
			return true
		})
	}()
}

// loadKnownLFSLocks reads the server's last answer from the disk once a
// repository that uses Git LFS has opened. It never uses the network, and no
// refresh repeats it: later answers replace it.
func (a *app) loadKnownLFSLocks() {
	session, ok := a.lfsSession()
	if !ok || !a.canMutateGitWorkspace() || a.location.IsRemote() || a.path == "" {
		return
	}
	root, ctx, generation := cleanRepoPath(a.path), a.repositoryWork.Context(), a.generation
	go func() {
		defer a.recoverBackground()
		if !repositoryUsesGitLFS(root) {
			return
		}
		locks, err := session.KnownLFSLocks(ctx)
		if err != nil || len(locks) == 0 {
			return
		}
		a.updateChanged(func() bool {
			if generation != a.generation || a.lfs.locksAsked {
				return false
			}
			a.lfs.locks = locks
			return true
		})
	}()
}

// lfsLock is the lock known to be on a file.
func (a *app) lfsLock(name string) (repository.LFSLock, bool) {
	at := slices.IndexFunc(a.lfs.locks, func(lock repository.LFSLock) bool { return lock.Path == name })
	if at < 0 {
		return repository.LFSLock{}, false
	}
	return a.lfs.locks[at], true
}

// lfsLockWarning says that somebody else holds the lock on a changed file.
func (a *app) lfsLockWarning(file repository.File) string {
	lock, ok := a.lfsLock(file.Path)
	if !ok && file.PreviousPath != "" {
		lock, ok = a.lfsLock(file.PreviousPath)
	}
	if !ok || lock.Ours {
		return ""
	}
	return trf("%s locked this file when the server was last asked. A push that changes it may be refused.", lfsOwner(lock))
}

func lfsOwner(lock repository.LFSLock) string {
	if lock.Owner == "" {
		return tr("Somebody else")
	}
	return lock.Owner
}

// lfsError is a failure in the words of lfsProblem.
type lfsError struct{ err error }

func (e lfsError) Error() string { return lfsProblem(e.err) }
func (e lfsError) Unwrap() error { return e.err }

func lfsProblem(err error) string {
	switch {
	case errors.Is(err, repository.ErrLFSMissing):
		return tr("git-lfs is not installed where this repository is.")
	case errors.Is(err, repository.ErrLFSNoServer):
		return tr("This repository has no server for LFS files. Add a remote first.")
	case errors.Is(err, repository.ErrLFSLocking):
		return tr("The server does not offer file locking, or your account has no access to it.")
	case errors.Is(err, repository.ErrLFSLockDirty):
		return tr("The file has uncommitted changes, so its lock was kept. Commit or discard them, or force the unlock.")
	case errors.Is(err, repository.ErrLFSPruneChanged):
		return tr("The files to delete changed since the preview, so nothing was deleted. Prune again to see them.")
	case errors.Is(err, repository.ErrLFSHookExists):
		return tr("A Git hook that is not from Git LFS is in the way, and it was kept. Run \"git lfs update --manual\" to see what to add to it.")
	case errors.Is(err, repository.ErrLFSPattern):
		return tr("Git LFS cannot use this pattern. Leave out quotes and a leading exclamation mark, and end a folder with /**.")
	}
	return safeError(err)
}

// runLFS runs one Git LFS action with a way to stop it, and reads the dialog
// again after it, whatever came of it.
func (a *app) runLFS(message string, action func(context.Context, repository.LFSSession, func(repository.LFSProgress)) error, done func()) {
	a.runLFSWork(workOther, message, action, done)
}

// runLFSWork is runLFS for an action of a kind the Dock icon or taskbar button
// shows, which the message does not tell.
func (a *app) runLFSWork(kind workKind, message string, action func(context.Context, repository.LFSSession, func(repository.LFSProgress)) error, done func()) {
	lfs, ok := a.lfsSession()
	if !ok || a.actionBusy || !a.canMutateGitWorkspace() {
		return
	}
	ctx, cancel := context.WithCancel(a.repositoryWork.Context())
	run := &lfsRun{cancel: cancel}
	a.lfs.run = run
	keep := ""
	if change, ok := a.selectedChange(); ok {
		keep = change.file.Path
	}
	a.actionKind = kind
	a.beginRepositoryActionMessage(message, keep, func(context.Context, repository.Session) error {
		defer cancel()
		err := action(ctx, lfs, func(progress repository.LFSProgress) {
			a.updateChanged(func() bool {
				if a.lfs.run != run {
					return false
				}
				run.progress = progress
				a.actionWork.progress(float64(progress.Percent)/100, progress.Total > 0)
				return true
			})
		})
		a.updateChanged(func() bool {
			if a.lfs.run != run {
				return false
			}
			a.lfs.run = nil
			a.loadLFS()
			return true
		})
		switch {
		case err == nil:
			return nil
		case run.byUser.Load():
			a.update(func() { a.notifyTranslated("info", "Git LFS", "Stopped. What was already transferred is kept.") })
			// The action ends quietly, as a cancelled fetch does.
			return errFetchCancelled
		}
		return lfsError{err}
	}, done)
}

func (a *app) cancelLFS() {
	if run := a.lfs.run; run != nil {
		run.byUser.Store(true)
		run.cancel()
	}
}

func (a *app) trackLFS(track repository.LFSTrack) {
	a.runLFS(trf("Git LFS now tracks %s", track.Pattern), func(ctx context.Context, lfs repository.LFSSession, _ func(repository.LFSProgress)) error {
		return lfs.TrackLFS(ctx, track)
	}, func() { a.lfs.pattern = "" })
}

// lfsTrackEffect is what tracking does and does not do, told before each.
const lfsTrackEffect = "This adds a line to .gitattributes, to be committed with your files. It affects files added or changed from now on: versions already committed stay in Git, and history is not rewritten."

func (a *app) confirmTrackLFS(track repository.LFSTrack) {
	a.askConfirm(confirmRequest{
		title: "Track with Git LFS", message: trf("Keep %s in Git LFS?", track.Pattern), detail: lfsTrackEffect,
		confirmLabel: "Track", run: func() { a.trackLFS(track) },
	})
}

func (a *app) submitLFSPattern() {
	pattern := strings.TrimSpace(a.lfs.pattern)
	if a.actionBusy || repository.CheckLFSPattern(pattern) != nil {
		return
	}
	a.trackLFS(repository.LFSTrack{Pattern: pattern, Lockable: a.lfs.lockable})
}

func (a *app) confirmUntrackLFS(pattern repository.LFSPattern) {
	a.askConfirm(confirmRequest{
		title:   "Stop tracking with Git LFS",
		message: trf("Stop keeping %s in Git LFS?", pattern.Pattern),
		detail:  "The line is removed from .gitattributes. History is not rewritten: versions already in Git LFS stay there, and each file moves back into Git when it is next changed and committed.",

		confirmLabel: "Stop tracking",
		run: func() {
			a.runLFS(trf("Git LFS no longer tracks %s", pattern.Pattern), func(ctx context.Context, lfs repository.LFSSession, _ func(repository.LFSProgress)) error {
				return lfs.UntrackLFS(ctx, pattern)
			}, nil)
		},
	})
}

func (a *app) installLFS() {
	a.runLFS(tr("Git LFS is set up in this repository"), func(ctx context.Context, lfs repository.LFSSession, _ func(repository.LFSProgress)) error {
		return lfs.InstallLFS(ctx)
	}, nil)
}

func (a *app) transferLFS(kind repository.LFSTransfer) {
	message := map[repository.LFSTransfer]string{
		repository.LFSFetch:   tr("Downloaded the LFS files"),
		repository.LFSPull:    tr("Downloaded the LFS files and put them in place"),
		repository.LFSPush:    tr("Uploaded the branch's LFS files"),
		repository.LFSPushAll: tr("Uploaded the LFS files of every branch and tag"),
	}[kind]
	work := map[repository.LFSTransfer]workKind{
		repository.LFSFetch: workFetch, repository.LFSPull: workPull, repository.LFSPush: workPush, repository.LFSPushAll: workPush,
	}[kind]
	a.runLFSWork(work, message, func(ctx context.Context, lfs repository.LFSSession, report func(repository.LFSProgress)) error {
		return lfs.TransferLFS(ctx, kind, report)
	}, nil)
}

// previewLFSPrune finds what a prune would delete, and asks with the result.
func (a *app) previewLFSPrune() {
	session, ok := a.lfsSession()
	if !ok || a.actionBusy || a.lfs.checking || !a.canMutateGitWorkspace() {
		return
	}
	a.lfs.checking = true
	token, ctx, generation := a.lfs.token, a.repositoryWork.Context(), a.generation
	go func() {
		defer a.recoverBackground()
		plan, err := session.PreviewLFSPrune(ctx)
		a.updateChanged(func() bool {
			if token != a.lfs.token || generation != a.generation {
				return false
			}
			a.lfs.checking = false
			switch {
			case err != nil:
				a.notifyError(lfsError{err})
			case len(plan.Objects) == 0:
				a.notifyTranslated("info", "Nothing to prune", "Every LFS file on this computer is in use, recent or not pushed yet.")
			default:
				a.confirmLFSPrune(plan)
			}
			return true
		})
	}()
}

func (a *app) confirmLFSPrune(plan repository.LFSPrunePlan) {
	message := trf("Delete %d old LFS files from this computer?", len(plan.Objects))
	if plan.Size != "" {
		message = trf("Delete %d old LFS files (%s) from this computer?", len(plan.Objects), plan.Size)
	}
	choice := 0
	a.askConfirm(confirmRequest{
		title: "Prune LFS files", message: message,
		detail:       "Nothing was deleted yet. These versions are not used by the current checkout, a recent commit or a commit that is not pushed. They are downloaded again when needed, if the server still has them.",
		confirmLabel: "Prune", destructive: true,
		choice: &choice, choiceLabel: "Before deleting", choices: []confirmChoice{
			{"Ask the server first", "Delete only when the server confirms that it has the files"},
			{"Delete without asking", "Faster and works offline, but a file the server lost is gone"},
		},
		run: func() {
			verify := choice == 0
			a.runLFS(tr("Pruned the old LFS files"), func(ctx context.Context, lfs repository.LFSSession, report func(repository.LFSProgress)) error {
				return lfs.PruneLFS(ctx, plan, verify, report)
			}, nil)
		},
	})
}

func (a *app) lockLFS(name string) {
	generation := a.generation
	a.runLFS(trf("Locked %s", name), func(ctx context.Context, lfs repository.LFSSession, _ func(repository.LFSProgress)) error {
		if err := lfs.LockLFS(ctx, name); err != nil {
			return err
		}
		a.refreshLFSLocks(ctx, lfs, generation)
		return nil
	}, nil)
}

func (a *app) unlockLFS(lock repository.LFSLock, force bool) {
	generation := a.generation
	a.runLFS(trf("Unlocked %s", lock.Path), func(ctx context.Context, lfs repository.LFSSession, _ func(repository.LFSProgress)) error {
		if err := lfs.UnlockLFS(ctx, lock, force); err != nil {
			return err
		}
		a.refreshLFSLocks(ctx, lfs, generation)
		return nil
	}, nil)
}

// refreshLFSLocks reads the locks again after one changed, so the menus and the
// warning follow. The change itself is done, whatever this meets.
func (a *app) refreshLFSLocks(ctx context.Context, lfs repository.LFSSession, generation uint64) {
	locks, err := lfs.LFSLocks(ctx)
	a.updateChanged(func() bool {
		if generation != a.generation {
			return false
		}
		a.lfs.locksAsked, a.lfs.locksErr = true, err
		if err == nil {
			a.lfs.locks = locks
		}
		return true
	})
}

func (a *app) confirmForceUnlockLFS(lock repository.LFSLock) {
	message := trf("Break the lock of %s on %s?", lfsOwner(lock), lock.Path)
	detail := "They may still be changing the file, and are not told. Two versions of a binary file cannot be merged, so ask them first. The server may refuse if you may not do this."
	if lock.Ours {
		message = trf("Give back your lock on %s?", lock.Path)
		detail = "Git LFS does not check for uncommitted changes this way. Others can then lock and change the file while your version is not pushed."
	}
	a.askConfirm(confirmRequest{
		title: "Force unlock", message: message, detail: detail, confirmLabel: "Force unlock", destructive: true,
		run: func() { a.unlockLFS(lock, true) },
	})
}

// lfsExtensionPattern is the pattern for every file of this one's kind, or ""
// when the name has no extension a pattern can be made of.
func lfsExtensionPattern(name string) string {
	base := path.Base(name)
	extension := path.Ext(base)
	if len(extension) < 2 || extension == base || strings.ContainsAny(extension, "*?[]\\\" \t") {
		return ""
	}
	return "*" + extension
}

// lfsFileMenu offers what Git LFS can do with one changed file.
func (a *app) lfsFileMenu(menu *ui.Menu, file repository.File) {
	if a.lfsUnavailable() != "" {
		return
	}
	menu.Submenu("Git LFS", func(sub *ui.Menu) {
		if !file.Deleted {
			if pattern := lfsExtensionPattern(file.Path); pattern != "" {
				sub.Item(trf("Track every %s with Git LFS", pattern)).Disabled(a.actionBusy).
					OnClick(handler(func() { a.confirmTrackLFS(repository.LFSTrack{Pattern: pattern}) }))
			}
			sub.Item(tr("Track this file with Git LFS")).Disabled(a.actionBusy).
				OnClick(handler(func() { a.confirmTrackLFS(repository.LFSTrack{Pattern: file.Path, File: true}) }))
			sub.Separator()
		}
		switch lock, locked := a.lfsLock(file.Path); {
		case locked && lock.Ours:
			sub.Item(tr("Unlock file")).Disabled(a.actionBusy).OnClick(handler(func() { a.unlockLFS(lock, false) }))
			sub.Item(tr("Force unlock…")).Disabled(a.actionBusy).OnClick(handler(func() { a.confirmForceUnlockLFS(lock) }))
		case locked:
			sub.Item(trf("Locked by %s", lfsOwner(lock))).Disabled(true)
			sub.Item(tr("Force unlock…")).Disabled(a.actionBusy).OnClick(handler(func() { a.confirmForceUnlockLFS(lock) }))
		case !file.Deleted:
			sub.Item(tr("Lock file")).Disabled(a.actionBusy).OnClick(handler(func() { a.lockLFS(file.Path) }))
		}
		sub.Separator()
		sub.Item(tr("Manage Git LFS")).OnClick(handler(a.openLFS))
	})
}

func lfsCommandSpecs() []commandSpec {
	command := func(id commandID, label, detail string, keywords []string, glyph *ui.SVG, run func(*app)) commandSpec {
		return commandSpec{
			ID: id, Label: label, Detail: detail, Keywords: append(keywords, "lfs", "large", "binary"),
			Group: commandGroupRepository, Icon: commandIconDefault, Glyph: glyph,
			Resolve: repositoryStateAllowBusy, Run: func(ctx commandContext) { run(ctx.App) },
		}
	}
	return []commandSpec{
		command("lfs/manage", "Manage Git LFS", "Tracked patterns, large files and file locks",
			[]string{"track", "untrack", "pull", "fetch", "push", "prune", "install"}, fileArchiveIcon, (*app).openLFS),
		command("lfs/locks", "Show Git LFS locks", "See who holds which file, and lock or unlock",
			[]string{"lock", "unlock", "owner"}, lockIcon, func(a *app) { a.openLFSPage(lfsLocks) }),
	}
}
