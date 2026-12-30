package app

import (
	"context"
	"errors"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

// lfsFake is what a fake repository's Git LFS answers.
type lfsFake struct {
	mu       sync.Mutex
	status   repository.LFSStatus
	patterns []repository.LFSPattern
	files    []repository.LFSFile
	locks    []repository.LFSLock
	locksErr error
	plan     repository.LFSPrunePlan
	// started and stopped follow a transfer, which runs until it is cancelled.
	started chan struct{}
	stopped chan struct{}
}

type lfsTestSession struct {
	fakeSession
	fake *lfsFake
}

func (s lfsTestSession) LFSStatus(context.Context) (repository.LFSStatus, error) {
	return s.fake.status, nil
}

func (s lfsTestSession) LFSPatterns(context.Context) ([]repository.LFSPattern, error) {
	return s.fake.patterns, nil
}

func (s lfsTestSession) LFSFiles(context.Context) ([]repository.LFSFile, error) {
	return s.fake.files, nil
}

func (s lfsTestSession) TrackLFS(_ context.Context, track repository.LFSTrack) error {
	kind := "pattern"
	if track.File {
		kind = "file"
	}
	if track.Lockable {
		kind += "+lockable"
	}
	s.calls.record("lfs-track:" + kind + ":" + track.Pattern)
	return nil
}

func (s lfsTestSession) UntrackLFS(_ context.Context, pattern repository.LFSPattern) error {
	s.calls.record("lfs-untrack:" + pattern.Pattern)
	return nil
}

func (s lfsTestSession) InstallLFS(context.Context) error {
	s.calls.record("lfs-install")
	return nil
}

func (s lfsTestSession) TransferLFS(ctx context.Context, _ repository.LFSTransfer, report func(repository.LFSProgress)) error {
	report(repository.LFSProgress{Phase: "Downloading", Percent: 50, Done: 1, Total: 2, Size: "4 MB"})
	close(s.fake.started)
	<-ctx.Done()
	close(s.fake.stopped)
	return ctx.Err()
}

func (s lfsTestSession) PreviewLFSPrune(context.Context) (repository.LFSPrunePlan, error) {
	s.calls.record("lfs-prune-preview")
	return s.fake.plan, nil
}

func (s lfsTestSession) PruneLFS(_ context.Context, plan repository.LFSPrunePlan, verify bool, _ func(repository.LFSProgress)) error {
	if verify {
		s.calls.record("lfs-prune-verified:" + strings.Join(plan.Objects, ","))
	} else {
		s.calls.record("lfs-prune:" + strings.Join(plan.Objects, ","))
	}
	return nil
}

func (s lfsTestSession) LFSLocks(context.Context) ([]repository.LFSLock, error) {
	s.calls.record("lfs-locks")
	s.fake.mu.Lock()
	defer s.fake.mu.Unlock()
	return slices.Clone(s.fake.locks), s.fake.locksErr
}

func (s lfsTestSession) KnownLFSLocks(context.Context) ([]repository.LFSLock, error) {
	return nil, nil
}

func (s lfsTestSession) LockLFS(_ context.Context, path string) error {
	s.calls.record("lfs-lock:" + path)
	s.fake.mu.Lock()
	defer s.fake.mu.Unlock()
	s.fake.locks = append(s.fake.locks, repository.LFSLock{ID: "9", Path: path, Owner: "me", Ours: true})
	return nil
}

func (s lfsTestSession) UnlockLFS(_ context.Context, lock repository.LFSLock, force bool) error {
	if force {
		s.calls.record("lfs-force-unlock:" + lock.ID)
	} else {
		s.calls.record("lfs-unlock:" + lock.Path)
	}
	return nil
}

var readyLFS = repository.LFSStatus{Installed: true, Version: "3.4.0", Filters: true, Hooks: true, Server: "https://git.example.com/x/info/lfs"}

func lfsTestApp(t *testing.T, fake *lfsFake) (*harness, *callRecorder) {
	t.Helper()
	h, calls := menuTestAppWithCalls(t)
	h.app.settings.AutoFetchInterval = 0
	h.app.session = lfsTestSession{h.app.session.(fakeSession), fake}
	h.refresh()
	return h, calls
}

func (h *harness) openLFSForTest(t *testing.T, page int) {
	t.Helper()
	h.app.openLFSPage(page)
	h.waitFor(t, "Git LFS to be read", func() bool { return !h.app.lfs.loading && !h.app.lfs.locksLoading })
	h.refresh()
	h.refresh()
}

func (h *harness) requireText(t *testing.T, wants ...string) {
	t.Helper()
	for _, want := range wants {
		if !h.tester.HasText(want) {
			t.Fatalf("missing %q in %q", want, h.texts())
		}
	}
}

func TestLFSDialogStates(t *testing.T) {
	fake := &lfsFake{}
	h, calls := lfsTestApp(t, fake)
	h.openLFSForTest(t, lfsOverview)
	h.requireText(t, "git-lfs was not found", "Set path")
	issueShot(t, h, "lfs-missing")
	// The path dialog opens on top, and Escape closes it alone.
	h.clickButton(t, "Set path")
	h.refresh()
	if !h.app.gitLFSPathDialog.open || !h.app.lfs.open {
		t.Fatal("the path dialog replaced the Git LFS dialog")
	}
	h.tester.Key(0, ui.KeyEscape)
	h.refresh()
	if h.app.gitLFSPathDialog.open || !h.app.lfs.open {
		t.Fatalf("Escape closed the wrong dialog: path %t, lfs %t", h.app.gitLFSPathDialog.open, h.app.lfs.open)
	}
	h.tester.Key(0, ui.KeyEscape)
	h.refresh()
	if h.app.lfs.open {
		t.Fatal("Escape did not close the Git LFS dialog")
	}

	// Installed, but neither set up nor with a server.
	fake.status = repository.LFSStatus{Installed: true, Version: "3.4.0"}
	h.openLFSForTest(t, lfsOverview)
	h.requireText(t, "3.4.0", "Not set up: Git would commit large files as they are", "No file of this checkout is in Git LFS")
	h.clickButton(t, "Set up")
	h.waitForCall(t, calls, "lfs-install")
	h.openLFSForTest(t, lfsPatterns)
	h.requireText(t, "Nothing is tracked yet")
	h.openLFSForTest(t, lfsFiles)
	h.requireText(t, "Track a pattern, then add and commit files that match it.")
	h.openLFSForTest(t, lfsLocks)
	h.requireText(t, "No server to ask")

	fake.status, fake.locksErr = readyLFS, repository.ErrLFSLocking
	h.openLFSForTest(t, lfsLocks)
	h.requireText(t, "The server does not offer file locking, or your account has no access to it.", "Try again")
	fake.locksErr = nil
	h.openLFSForTest(t, lfsLocks)
	h.requireText(t, "No file is locked")
}

func TestLFSPatternsTrackAndUntrack(t *testing.T) {
	fake := &lfsFake{status: readyLFS, patterns: []repository.LFSPattern{{Pattern: "*.psd", Source: "art/.gitattributes", Lockable: true}}}
	h, calls := lfsTestApp(t, fake)
	h.openLFSForTest(t, lfsPatterns)
	h.requireText(t, "*.psd", "art/.gitattributes", "Lockable", lfsTrackEffect)
	issueShot(t, h, "lfs-patterns")

	h.app.lfs.pattern = `"bad"`
	h.refresh()
	h.requireText(t, "Git LFS cannot use this pattern. Leave out quotes and a leading exclamation mark, and end a folder with /**.")
	h.app.submitLFSPattern()
	h.app.lfs.pattern, h.app.lfs.lockable = " *.fbx ", true
	h.refresh()
	h.clickButton(t, "Track")
	h.waitForCall(t, calls, "lfs-track:pattern+lockable:*.fbx")
	h.waitFor(t, "the action to end", func() bool { return !h.app.actionBusy && !h.app.lfs.loading })
	h.refresh()

	h.clickButton(t, "Stop tracking")
	h.waitConfirm(t, "Stop tracking with Git LFS")
	if !strings.Contains(h.app.confirm.detail, "History is not rewritten") || !h.app.lfs.open {
		t.Fatalf("question = %+v", h.app.confirm)
	}
	h.app.acceptConfirm()
	h.waitForCall(t, calls, "lfs-untrack:*.psd")
}

func TestLFSPruneAsksWithThePreview(t *testing.T) {
	fake := &lfsFake{status: readyLFS}
	h, calls := lfsTestApp(t, fake)
	h.openLFSForTest(t, lfsOverview)
	h.app.previewLFSPrune()
	h.waitForCall(t, calls, "lfs-prune-preview")
	h.waitFor(t, "the preview", func() bool { return !h.app.lfs.checking })
	if h.app.confirm != nil {
		t.Fatal("asked to delete nothing")
	}

	fake.plan = repository.LFSPrunePlan{Objects: []string{"aa", "bb"}, Size: "12 MB"}
	h.app.previewLFSPrune()
	h.waitConfirm(t, "Prune LFS files")
	h.requireText(t, "Delete 2 old LFS files (12 MB) from this computer?", "Ask the server first", "Delete without asking")
	issueShot(t, h, "lfs-prune")
	for _, call := range calls.all() {
		if call == "lfs-prune:aa,bb" || call == "lfs-prune-verified:aa,bb" {
			t.Fatal("deleted before the answer")
		}
	}
	h.app.acceptConfirm()
	h.waitForCall(t, calls, "lfs-prune-verified:aa,bb")
}

func TestLFSTransferShowsProgressAndStops(t *testing.T) {
	fake := &lfsFake{status: readyLFS, started: make(chan struct{}), stopped: make(chan struct{})}
	h, _ := lfsTestApp(t, fake)
	system := newWorkClock()
	h.app.work = system.workTracker
	h.openLFSForTest(t, lfsOverview)
	issueShot(t, h, "lfs-overview")
	h.clickButton(t, "Pull LFS files")
	<-fake.started
	h.waitFor(t, "the progress", func() bool { return h.app.lfs.run != nil && h.app.lfs.run.progress.Total == 2 })
	h.refresh()
	h.requireText(t, "Downloading LFS files · 50% · 1/2 · 4 MB")
	// The Dock icon shows it too, and the computer stays awake.
	system.pass(workBarDelay)
	system.wantBar(t, mygo.ProgressNormal, 0.5)
	if system.system.held != 1 {
		t.Fatalf("%d held during a transfer", system.system.held)
	}
	// Closing the dialog leaves it running, and it can be found again.
	h.app.closeLFS()
	h.refresh()
	if h.app.lfs.run == nil || !h.app.actionBusy {
		t.Fatal("closing the dialog stopped the transfer")
	}
	h.app.openLFS()
	h.refresh()
	h.clickButton(t, "Cancel the Git LFS action")
	select {
	case <-fake.stopped:
	case <-time.After(5 * time.Second):
		t.Fatal("Cancel did not reach the transfer")
	}
	h.waitFor(t, "the action to end", func() bool { return !h.app.actionBusy })
	if h.app.lfs.run != nil || h.app.actionError != "" {
		t.Fatalf("after cancel: run %v, error %q", h.app.lfs.run, h.app.actionError)
	}
	system.wantBar(t, mygo.ProgressNone, 0)
	if system.system.held != 0 {
		t.Fatal("the computer is still kept awake")
	}
}

func TestLFSLocksNameTheirOwner(t *testing.T) {
	fake := &lfsFake{status: readyLFS, files: []repository.LFSFile{{Path: "one.txt", Size: 2048, Local: true}, {Path: "far.bin", Size: 10}},
		locks: []repository.LFSLock{
			{ID: "7", Path: "one.txt", Owner: "Alice", LockedAt: time.Now().Add(-time.Hour)},
			{ID: "8", Path: "mine.bin", Owner: "Me", Ours: true},
		}}
	h, calls := lfsTestApp(t, fake)
	h.openLFSForTest(t, lfsLocks)
	h.requireText(t, "one.txt", "mine.bin", "Yours")
	issueShot(t, h, "lfs-locks")
	h.clickButton(t, "Force unlock… one.txt")
	h.waitConfirm(t, "Force unlock")
	if h.app.confirm.message != "Break the lock of Alice on one.txt?" || !h.app.confirm.destructive {
		t.Fatalf("question = %+v", h.app.confirm)
	}
	h.app.acceptConfirm()
	h.waitForCall(t, calls, "lfs-force-unlock:7")
	h.waitFor(t, "the action to end", func() bool { return !h.app.actionBusy && !h.app.lfs.loading })
	h.refresh()
	h.clickButton(t, "Unlock file mine.bin")
	h.waitForCall(t, calls, "lfs-unlock:mine.bin")
	h.waitFor(t, "the action to end", func() bool { return !h.app.actionBusy && !h.app.lfs.loading })

	h.app.showLFSPage(lfsFiles)
	h.refresh()
	h.refresh()
	h.requireText(t, "2 files, 2.1 kB. 1 not downloaded.", "Not downloaded")
	issueShot(t, h, "lfs-files")
	h.app.lfs.query = "FAR"
	if shown := h.app.lfsShownFiles(); len(shown) != 1 || shown[0].Path != "far.bin" {
		t.Fatalf("search = %+v", shown)
	}
	h.app.closeLFS()
	h.refresh()

	// The changed file somebody else holds is told of, from what is known.
	before := len(calls.all())
	const warning = "Alice locked this file when the server was last asked. A push that changes it may be refused."
	h.app.selectedFile = slices.IndexFunc(h.app.changeRows, func(row changeRow) bool { return row.file.Path == "one.txt" })
	h.app.beginDiff()
	h.refresh()
	h.settle(t)
	h.requireText(t, warning)
	issueShot(t, h, "lfs-warning")
	h.app.requestQuietRefresh()
	h.settle(t)
	if slices.Contains(calls.all()[before:], "lfs-locks") {
		t.Fatal("a refresh asked the server for locks")
	}
	h.app.resetLFS()
	h.refresh()
	if h.tester.HasText(warning) {
		t.Fatal("the locks of a repository outlive it")
	}
}

func TestLFSFileMenu(t *testing.T) {
	h, calls := lfsTestApp(t, &lfsFake{status: readyLFS})
	h.rightClick(t, "one.txt")
	h.chooseMenuItem(t, "Git LFS")
	h.requireMenuLabels(t, "Track every *.txt with Git LFS", "Track this file with Git LFS", "Lock file", "Manage Git LFS")
	h.chooseMenuItem(t, "Track this file with Git LFS")
	h.waitConfirm(t, "Track with Git LFS")
	if !strings.Contains(h.app.confirm.detail, ".gitattributes") || !strings.Contains(h.app.confirm.detail, "from now on") {
		t.Fatalf("detail = %q", h.app.confirm.detail)
	}
	h.app.acceptConfirm()
	h.waitForCall(t, calls, "lfs-track:file:one.txt")
	h.waitFor(t, "the action to end", func() bool { return !h.app.actionBusy })
	h.settle(t)

	h.rightClick(t, "one.txt")
	h.chooseMenuItem(t, "Git LFS")
	h.chooseMenuItem(t, "Lock file")
	h.waitForCall(t, calls, "lfs-lock:one.txt")
	h.waitFor(t, "the lock to be known", func() bool { lock, ok := h.app.lfsLock("one.txt"); return ok && lock.Ours && !h.app.actionBusy })
	h.settle(t)
	h.rightClick(t, "one.txt")
	h.chooseMenuItem(t, "Git LFS")
	h.requireMenuLabels(t, "Unlock file", "Force unlock…")
}

func TestLFSExtensionPattern(t *testing.T) {
	for name, want := range map[string]string{
		"a/b.psd": "*.psd", "x.tar.gz": "*.gz", "Makefile": "", ".gitignore": "", "a.": "", "a.b/c": "",
		"x.[ab]": "", "x.a b": "", "x.*": "", `x."q`: "", "-x.PSD": "*.PSD",
	} {
		if got := lfsExtensionPattern(name); got != want {
			t.Errorf("pattern of %q = %q, want %q", name, got, want)
		}
	}
}

type jjLFSSession struct{ lfsTestSession }

func (jjLFSSession) JJ() bool { return true }
func (jjLFSSession) Capabilities() repository.RepositoryCapabilities {
	return repository.RepositoryCapabilities{}
}

func TestLFSIsRefusedInJJ(t *testing.T) {
	h, calls := lfsTestApp(t, &lfsFake{status: readyLFS})
	h.app.session = jjLFSSession{h.app.session.(lfsTestSession)}
	h.app.openLFS()
	h.refresh()
	h.requireText(t, "Git LFS cannot be managed in a jj repository: jj does not run Git's LFS filters.")
	h.app.installLFS()
	h.app.lockLFS("one.txt")
	h.app.previewLFSPrune()
	h.settle(t)
	for _, call := range calls.all() {
		if strings.HasPrefix(call, "lfs-") {
			t.Fatalf("jj repository was changed: %q", call)
		}
	}
}

func TestLFSErrorsAreExplained(t *testing.T) {
	err := lfsError{errors.Join(errors.New("detail"), repository.ErrLFSLockDirty)}
	if !strings.Contains(safeError(err), "uncommitted changes") || !errors.Is(err, repository.ErrLFSLockDirty) {
		t.Fatalf("error = %q", safeError(err))
	}
}
