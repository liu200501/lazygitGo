package app

import (
	"fmt"
	"testing"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

// A page switch compares this key in development as well as in production.
// It must stay O(1): formatting the app itself would walk its Editor model on
// the UI thread, and a large repository can make the new-tab click seem frozen.
func TestShellActiveTabKeyDoesNotInspectRepository(t *testing.T) {
	s := newShell(pathOpener{})
	home := s.newTab("")
	repo := s.newTab("/work/large-repository")
	repo.app.state = stateReady
	repo.app.snapshot = repository.Snapshot{Root: "/work/large-repository", Files: largeChangeFiles(5000)}
	paths := make([]string, 20000)
	for i := range paths {
		paths[i] = fmt.Sprintf("pkg%02d/sub%03d/file%05d.go", i%23, i%211, i)
	}
	repo.app.code.replaceFiles(paths)
	s.tabs = []*tab{home, repo}
	s.active = 0
	homeKey := s.activeTabID()
	s.active = 1
	repoKey := s.activeTabID()
	if homeKey == 0 || repoKey == 0 || homeKey == repoKey {
		t.Fatalf("tab keys are not distinct nonzero IDs: Home=%d repository=%d", homeKey, repoKey)
	}

	if allocations := testing.AllocsPerRun(1000, func() {
		if got := s.activeTabID(); got != repoKey {
			t.Fatalf("repository key changed from %d to %d", repoKey, got)
		}
	}); allocations != 0 {
		t.Fatalf("reading a tab key allocated %.0f times; it must not traverse repository state", allocations)
	}
	s.active = 0
	if got := s.activeTabID(); got != homeKey {
		t.Fatalf("Home key changed from %d to %d", homeKey, got)
	}
	s.active = 1
	if got := s.activeTabID(); got != repoKey {
		t.Fatalf("repository key changed across activation from %d to %d", repoKey, got)
	}
}
