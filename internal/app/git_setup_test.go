package app

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

// gitSetupHarness drives one window whose Git probe the test controls.
type gitSetupHarness struct {
	a       *app
	tt      *ui.Tester
	updated *updates
	probed  chan struct{}
}

func newGitSetupApp(t *testing.T, opener repositoryOpener, info repository.GitInfo) *gitSetupHarness {
	t.Helper()
	h := &gitSetupHarness{probed: make(chan struct{}, 8)}
	h.a = newApp(opener)
	h.a.pathUserData = t.TempDir()
	h.a.state = stateEmpty
	h.a.gitAvailable = func() bool { return true }
	h.a.detectGit = func(context.Context) repository.GitInfo {
		defer func() { h.probed <- struct{}{} }()
		return info
	}
	h.updated = newUpdates()
	h.a.update = h.updated.update
	h.tt = ui.NewTester(h.a.view, 1280, 800)
	t.Cleanup(h.tt.Close)
	h.tt.Frame()
	return h
}

// settle applies the Git probe's result: the probe answers, then its update
// is queued, then it is run and drawn.
func (h *gitSetupHarness) settle(t *testing.T) {
	t.Helper()
	select {
	case <-h.probed:
	case <-time.After(5 * time.Second):
		t.Fatal("Git was never probed")
	}
	for deadline := time.Now().Add(2 * time.Second); time.Now().Before(deadline); time.Sleep(2 * time.Millisecond) {
		if h.updated.flushPending() {
			break
		}
	}
	redraw()
	h.tt.Frame()
	h.tt.Frame()
}

// openPlain opens a folder with no repository and applies the Git check.
func (h *gitSetupHarness) openPlain(t *testing.T, root string) {
	t.Helper()
	h.a.path = root
	h.a.beginOpenWithPolicy(openAllowPlainEditor)
	waitForEditorOnlyOpen(t, h.a, h.tt, h.updated)
	h.settle(t)
}

func TestParseGitVersion(t *testing.T) {
	for text, want := range map[string]repository.GitVersionInfo{
		"git version 2.39.0":                   {Major: 2, Minor: 39},
		"git version 2.37.1 (Apple Git-137.1)": {Major: 2, Minor: 37, Patch: 1},
		"git version 2.43.0.windows.1":         {Major: 2, Minor: 43},
	} {
		got, ok := repository.ParseGitVersion(text)
		if !ok || got != want {
			t.Errorf("ParseGitVersion(%q) = %v, %v; want %v", text, got, ok, want)
		}
	}
	if _, ok := repository.ParseGitVersion("not git"); ok {
		t.Error("unparsable output was accepted")
	}
	if !repository.GitInfoFromVersionOutput("git version 2.20.1").TooOld {
		t.Error("2.20.1 should be too old")
	}
	if repository.GitInfoFromVersionOutput("git version 2.45.2").TooOld {
		t.Error("2.45.2 should not be too old")
	}
	if info := repository.GitInfoFromVersionOutput("garbage"); !info.Installed || info.VersionKnown || info.TooOld {
		t.Errorf("unreadable version must not block or nag: %+v", info)
	}
}

func TestPlainFolderOffersGitAndNeverShowIsPermanent(t *testing.T) {
	h := newGitSetupApp(t, &recordedOpener{notRepository: true}, healthyGit)
	h.openPlain(t, t.TempDir())
	if !h.tt.HasText("Use Git in this folder?") || !h.tt.HasText("Never show again") {
		t.Fatalf("plain folder did not offer Git: %q", h.tt.Texts())
	}
	if h.a.settings.GitInitOfferHidden {
		t.Fatal("showing the offer must not hide it")
	}

	// Closing normally changes nothing: the next folder offers again.
	again := newGitSetupApp(t, &recordedOpener{notRepository: true}, healthyGit)
	again.openPlain(t, t.TempDir())
	if !again.tt.HasText("Use Git in this folder?") {
		t.Fatal("a normally closed offer must show again next time")
	}

	// Never show again is saved, and silences the notification.
	again.a.hideGitInitOffer()
	if !again.a.settings.GitInitOfferHidden {
		t.Fatal("never show again was not recorded")
	}
	silent := newGitSetupApp(t, &recordedOpener{notRepository: true}, healthyGit)
	silent.a.settings.GitInitOfferHidden = true
	silent.openPlain(t, t.TempDir())
	if silent.tt.HasText("Use Git in this folder?") {
		t.Fatalf("offer appeared after never show again: %q", silent.tt.Texts())
	}
}

func TestToolbarGitButtonConfirmsThenInitializes(t *testing.T) {
	opener := &recordedOpener{notRepository: true}
	h := newGitSetupApp(t, opener, healthyGit)
	h.a.settings.GitInitOfferHidden = true
	h.openPlain(t, t.TempDir())
	if err := h.tt.Click("Initialize Git"); err != nil {
		t.Fatalf("toolbar git button missing: %v (%q)", err, h.tt.Texts())
	}
	h.settle(t)
	if h.a.confirm == nil || !h.tt.HasText("Initialize Git here?") {
		t.Fatalf("clicking the button did not ask first: %q", h.tt.Texts())
	}
	if len(opener.inited) != 0 {
		t.Fatal("Git was initialized before the user confirmed")
	}
	h.a.acceptConfirm()
	// Init runs in the background and reports through the update queue.
	h.updated.waitForUpdate(t)
	if len(opener.inited) != 1 {
		t.Fatalf("confirm did not initialize: %v", opener.inited)
	}
}

func TestMissingGitShowsDownloadInsteadOfInitialize(t *testing.T) {
	h := newGitSetupApp(t, &recordedOpener{notRepository: true}, repository.GitInfo{})
	var opened string
	h.a.openExternalURL = func(url string) { opened = url }
	h.openPlain(t, t.TempDir())
	if !h.tt.HasText("Git is not installed") || !h.tt.HasText("Set up Git") {
		t.Fatalf("missing Git was not explained: %q", h.tt.Texts())
	}
	if h.tt.HasText("Use Git in this folder?") {
		t.Fatal("offered to initialize without Git")
	}
	h.a.confirmInitGit()
	h.settle(t)
	if !h.a.gitReady.open {
		t.Fatalf("button without Git did not offer the download: %+v", h.a.confirm)
	}
	h.updated.pump(t, h.tt, "the setup", func() bool { return h.tt.HasText("Download Git") })
	if err := h.tt.Click("Download Git"); err != nil {
		t.Fatal(err)
	}
	if opened != repository.GitDownloadURL {
		t.Fatalf("download link = %q, want %q", opened, repository.GitDownloadURL)
	}
}

func TestOldGitAsksToUpgradeOnEveryOpen(t *testing.T) {
	old := repository.GitInfo{Installed: true, VersionKnown: true, TooOld: true, Version: repository.GitVersionInfo{Major: 2, Minor: 20}}
	for range 2 {
		h := newGitSetupApp(t, &recordedOpener{notRepository: true}, old)
		h.a.settings.GitInitOfferHidden = true
		h.openPlain(t, t.TempDir())
		if h.a.confirm == nil || !h.tt.HasText("Git needs an upgrade") {
			t.Fatalf("old Git did not ask to upgrade: %q", h.tt.Texts())
		}
	}
}

func TestOpeningAFileShowsAnErrorModal(t *testing.T) {
	opener := &recordedOpener{}
	h := newGitSetupApp(t, opener, healthyGit)
	file := filepath.Join(t.TempDir(), "note.txt")
	if err := os.WriteFile(file, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	h.a.path = file
	h.a.beginOpen()
	redraw()
	h.tt.Frame()
	if h.a.confirm == nil || !h.tt.HasText("This is a file, not a folder") || !h.tt.HasText(file) {
		t.Fatalf("a file path did not raise the error modal: %q", h.tt.Texts())
	}
	if h.a.state == stateLoading || len(opener.opened) != 0 {
		t.Fatalf("a file was opened as a workspace: state=%v opened=%v", h.a.state, opener.opened)
	}
}

// failingSnapshotSession reads like a repository whose .git was deleted.
type failingSnapshotSession struct{ fakeSession }

func (failingSnapshotSession) Snapshot(context.Context) (repository.Snapshot, error) {
	return repository.Snapshot{}, errors.New("fatal: not a git repository")
}

func TestDeletedGitFolderTurnsGitFeaturesOff(t *testing.T) {
	root := t.TempDir()
	opener := &recordedOpener{notRepository: true}
	h := newGitSetupApp(t, opener, healthyGit)
	h.a.updateChanged = func(fn func() bool) {
		h.updated.update(func() { fn() })
	}
	old := repositoryGone
	repositoryGone = func(context.Context, string) bool { return true }
	t.Cleanup(func() { repositoryGone = old })

	h.a.state = stateReady
	h.a.path = root
	h.a.snapshot = repository.Snapshot{Root: root, Branch: "main"}
	h.a.session = failingSnapshotSession{fakeSession{snapshot: h.a.snapshot}}
	h.a.requestQuietRefresh()
	h.updated.waitForUpdate(t)
	// The reopen reads the folder again and finds it plain.
	for range 12 {
		if h.a.editorOnlyWorkspace() {
			break
		}
		h.updated.waitForUpdate(t)
	}
	redraw()
	h.tt.Frame()
	if !h.a.editorOnlyWorkspace() || h.a.session != nil {
		t.Fatalf("a repository whose .git vanished kept its Git features: state=%v session=%T", h.a.state, h.a.session)
	}
	if !h.tt.HasText("Git repository removed") {
		t.Fatalf("the change was not explained: %q", h.tt.Texts())
	}
}
