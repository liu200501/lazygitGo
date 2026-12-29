package app

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

// quietTempDir is a data folder a page's background work may still be writing
// into when the test ends; it is removed afterwards, retrying while that settles.
func quietTempDir(t *testing.T) string {
	t.Helper()
	dir, err := os.MkdirTemp("", "restore-tabs-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		for i := 0; i < 50; i++ {
			if os.RemoveAll(dir) == nil {
				return
			}
			time.Sleep(20 * time.Millisecond)
		}
	})
	return dir
}

// updateQueue stands in for the window's main thread. A page finishes its
// background work by posting an update, and in the app those run one at a time
// on the main thread; without a window the shell would run them on whichever
// goroutine posted them and race with the test reading its tabs. Queued, they
// run only when the test drains them.
type updateQueue chan func()

func queueUpdates(s *shell) updateQueue {
	q := make(updateQueue, 4096)
	s.update = func(fn func()) { q <- fn }
	return q
}

// settleUpdates runs the queued updates, including those they queue in turn,
// until none has arrived for a while.
func settleUpdates(t *testing.T, q updateQueue) {
	t.Helper()
	quiet := 0
	for deadline := time.Now().Add(10 * time.Second); time.Now().Before(deadline); {
		select {
		case fn := <-q:
			fn()
			quiet = 0
		case <-time.After(25 * time.Millisecond):
			if quiet++; quiet >= 8 {
				return
			}
		}
	}
	t.Fatal("page updates did not settle")
}

func restoreTestShell(t *testing.T, on bool) (*shell, string, updateQueue) {
	t.Helper()
	dir := quietTempDir(t)
	s := newShell(pathOpener{snapshot: repository.Snapshot{Branch: "main"}})
	s.pathUserData = dir
	s.settings.RestoreTabs = on
	return s, dir, queueUpdates(s)
}

func TestRestoreTabsIsOffByDefaultAndWritesNothing(t *testing.T) {
	if defaultSettings().RestoreTabs {
		t.Fatal("restoring tabs must be off until the user turns it on")
	}
	s, dir, done := restoreTestShell(t, false)
	repo := t.TempDir()
	s.start(repo)
	settleUpdates(t, done)
	s.persistTabs()
	if _, err := os.Stat(filepath.Join(dir, "open-tabs.json")); err == nil {
		t.Fatal("the open-tabs file must not exist while the setting is off")
	}
}

func TestPinnedTabsAreSavedAndReopenedWhenRestoreTabsIsOff(t *testing.T) {
	s, dir, done := restoreTestShell(t, false)
	pinned, plain := t.TempDir(), t.TempDir()
	s.start(pinned)
	s.openTabWithPolicy(plain, openAllowPlainEditor)
	settleUpdates(t, done)
	s.tabs[0].pinned = true
	s.persistTabs()
	path := filepath.Join(dir, "open-tabs.json")
	saved := loadSavedTabs(path)
	if len(saved) != 1 || saved[0].Path != pinned || !saved[0].Pinned {
		t.Fatalf("only the pinned tab must be saved while reopening every tab is off, got %+v", saved)
	}

	next := newShell(pathOpener{snapshot: repository.Snapshot{Branch: "main"}})
	next.pathUserData = dir
	next.settings.RestoreTabs = false
	nextDone := queueUpdates(next)
	next.start("")
	settleUpdates(t, nextDone)
	if len(next.tabs) != 1 || next.tabs[0].path() != pinned || !next.tabs[0].pinned {
		t.Fatalf("pinned tab was not restored with RestoreTabs off: tabs=%d active=%d", len(next.tabs), next.active)
	}

	// Unpinning the last pinned tab leaves nothing to remember next time.
	s.tabs[0].pinned = false
	s.tabsSaved = ""
	s.persistTabs()
	if _, err := os.Stat(path); err == nil {
		t.Fatal("the open-tabs file must be removed once no pinned tab is left")
	}
}

func TestOpenTabsAreSavedAndReopenedWhenOn(t *testing.T) {
	s, dir, done := restoreTestShell(t, true)
	first, second := t.TempDir(), t.TempDir()
	s.start(first)
	s.openTabWithPolicy(second, openAllowPlainEditor)
	settleUpdates(t, done)
	s.tabs[0].pinned = true
	s.persistTabs()
	saved := loadSavedTabs(filepath.Join(dir, "open-tabs.json"))
	if len(saved) != 2 || saved[0].Path != first || !saved[0].Pinned || saved[1].Path != second || !saved[1].Active {
		t.Fatalf("saved = %+v", saved)
	}

	next := newShell(pathOpener{snapshot: repository.Snapshot{Branch: "main"}})
	next.pathUserData = dir
	next.settings.RestoreTabs = true
	nextDone := queueUpdates(next)
	next.start("")
	settleUpdates(t, nextDone)
	if len(next.tabs) != 2 || next.tabs[0].path() != first || !next.tabs[0].pinned || next.active != 1 {
		t.Fatalf("restored tabs = %d active=%d", len(next.tabs), next.active)
	}
}

func TestRestoreSkipsMissingFoldersAndNeverRestoresWhenOff(t *testing.T) {
	s, dir, done := restoreTestShell(t, true)
	keep := t.TempDir()
	data := `[{"path":"` + filepath.ToSlash(filepath.Join(dir, "gone")) + `"},{"path":"` + filepath.ToSlash(keep) + `","active":true},{"path":"` + filepath.ToSlash(keep) + `"}]`
	if err := os.WriteFile(filepath.Join(dir, "open-tabs.json"), []byte(data), 0o600); err != nil {
		t.Fatal(err)
	}
	if saved := loadSavedTabs(filepath.Join(dir, "open-tabs.json")); len(saved) != 1 || filepath.Clean(saved[0].Path) != keep {
		t.Fatalf("missing and duplicate entries must be dropped: %+v", saved)
	}
	s.settings.RestoreTabs = false
	s.start("")
	settleUpdates(t, done)
	if len(s.tabs) != 1 || s.tabs[0].repository() {
		t.Fatal("with the setting off the app starts at the picker")
	}
	if err := os.WriteFile(filepath.Join(dir, "open-tabs.json"), []byte("{not json"), 0o600); err != nil {
		t.Fatal(err)
	}
	if saved := loadSavedTabs(filepath.Join(dir, "open-tabs.json")); saved != nil {
		t.Fatalf("a damaged file gives no tabs: %+v", saved)
	}
}
