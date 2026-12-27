package app

import (
	"context"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

// pathOpener opens a repository rooted at the folder it was asked for, so a
// window with several pages can name each of them.
type pathOpener struct{ snapshot repository.Snapshot }

func (pathOpener) Init(context.Context, string) error { return nil }

func (o pathOpener) Open(_ context.Context, path string) (repository.Session, error) {
	snapshot := o.snapshot
	snapshot.Root = path
	return fakeSession{snapshot: snapshot}, nil
}

// newSettledShellTab constructs a test page without the unrelated asynchronous
// stored-history read. Tests that exercise history use the real newTab path.
func newSettledShellTab(s *shell, root string) *tab {
	dataDir := s.pathUserData
	s.pathUserData = ""
	t := s.newTab(root)
	s.pathUserData = dataDir
	t.app.pathUserData = dataDir
	t.app.historyLoaded = true
	return t
}

// startWithoutTerminals opens the window without the first look at the terminals,
// which is made on a goroutine, for a test whose updates run where they are sent
// from.
func startWithoutTerminals(s *shell) {
	s.terminals.reading = true
	s.start("")
	s.terminals.reading = false
}

// readyShellTab adds a page already reading a repository, without a read on a
// goroutine: a test that is not about opening starts from a settled window.
func readyShellTab(s *shell, root string) *tab {
	t := newSettledShellTab(s, root)
	t.app.state = stateReady
	t.app.path = root
	t.app.snapshot = repository.Snapshot{Root: root, Branch: "main"}
	s.tabs = append(s.tabs, t)
	return t
}

// tabTitles names the pages for a failure message.
func (s *shell) tabTitles() string {
	titles := make([]string, 0, len(s.tabs))
	for _, t := range s.tabs {
		title := t.title()
		if t.pinned {
			title += "*"
		}
		titles = append(titles, title)
	}
	return strings.Join(titles, ", ")
}

// legacyWorkflowPreferences documents the settings carried by interaction
// fixtures written before Overview. Fresh-profile behavior is tested explicitly.
func legacyWorkflowPreferences(settings appSettings) appSettings {
	settings.OpenRepositoriesOnOverview = false
	settings.SectionOrder = append([]string(nil), workspaceSectionIDs...)
	return settings
}

// newShellTester builds a tabbed window on the picker, with its updates run on
// the test goroutine as MyGo runs them on the UI loop.
func newShellTester(t *testing.T, snapshot repository.Snapshot) (*shell, *ui.Tester, *updates) {
	t.Helper()
	s := newShell(pathOpener{snapshot: snapshot})
	s.setWindowActivity(windowForeground)
	s.settings = legacyWorkflowPreferences(s.settings)
	s.pathUserData = t.TempDir()
	updated := newUpdates()
	// As the window's own: run the callback, then show what it changed.
	s.update = func(fn func()) {
		updated.update(func() {
			fn()
			redraw()
		})
	}
	s.invalidate = redraw
	s.start("")
	tt := ui.NewTester(s.view, 1280, 800)
	t.Cleanup(tt.Close)
	redraw()
	tt.Frame()
	if a := s.activeApp(); a != nil && a.historyLoading {
		updated.waitForUpdate(t)
	}
	return s, tt, updated
}

// openShellRepo opens path from the active page and waits for the read to
// land, as a click on a card would.
func openShellRepo(t *testing.T, s *shell, tt *ui.Tester, updated *updates, path string) {
	t.Helper()
	a := s.activeApp()
	a.path = path
	a.beginOpen()
	for range 12 {
		if a.state == stateReady && len(updated.done) == 0 {
			break
		}
		updated.waitForUpdate(t)
		redraw()
		redraw()
		tt.Frame()
	}
	redraw()
	tt.Frame()
	if a.state != stateReady {
		t.Fatalf("the repository did not open: state=%v err=%q", a.state, a.errMessage)
	}
}

// A fresh window opens on the picker: one page, the tab chrome, and the
// window's own controls, since the system's are hidden.
// drawnWindowControls makes the window draw its own controls for the test, as
// it does everywhere but macOS, where the system's traffic lights stand in
// for them (TestShellMakesRoomForMacOSWindowControls).
func drawnWindowControls(t *testing.T) {
	t.Helper()
	was := systemWindowControls
	systemWindowControls = false
	t.Cleanup(func() { systemWindowControls = was })
}

// fixedSessionOpener opens the session it holds.
type fixedSessionOpener struct{ session repository.Session }

func (o fixedSessionOpener) Open(context.Context, string) (repository.Session, error) {
	return o.session, nil
}

func (fixedSessionOpener) Init(context.Context, string) error { return nil }
