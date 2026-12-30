package app

import (
	"os"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

// Measure the first rendered frame for each milestone with no saved Overview results.
func TestOverviewOpenTimings(t *testing.T) {
	path := os.Getenv("LAZYGITGO_BENCH_REPO")
	if path == "" {
		t.Skip("set LAZYGITGO_BENCH_REPO to a checkout")
	}
	a := newApp(repository.Opener{})
	a.pathUserData, a.pathCache = t.TempDir(), t.TempDir()
	a.settings.AutoFetchInterval = 0
	a.startSectionOnce = sectionOverview + 1
	a.settings.RestoreWorkspace = false
	a.path = path
	h := &harness{app: a, updates: newUpdates(), tester: ui.NewTester(a.view, 1280, 800)}
	defer h.tester.Close()
	a.update = h.updates.update
	h.tester.Frame()
	start := time.Now()
	a.beginOpen()
	a.changed()
	h.refresh()
	defer func() {
		a.repositoryWork.Cancel()
		a.stopRepositoryWatch()
		closeRepositorySession(a.session)
	}()
	seen := map[string]bool{}
	mark := func(name string, ready bool) {
		if ready && !seen[name] {
			seen[name] = true
			t.Log(name, time.Since(start))
		}
	}
	h.waitFor(t, "overview", func() bool {
		if a.state == stateError {
			t.Fatal(a.errMessage)
		}
		mark("workspace", a.openingPreview != nil || a.state == stateReady)
		if a.state != stateReady {
			return false
		}
		mark("ready", true)
		mark("commits", len(a.snapshot.Commits) > 0 || !a.repositoryDetailsLoading)
		mark("details", !a.repositoryDetailsLoading)
		mark("heat", a.cockpit.insights.heatLoaded)
		mark("languages", a.cockpit.insights.langLoaded)
		mark("contributors", a.cockpit.contributors.loaded)
		mark("years", a.cockpit.insights.heatFirstKnown)
		return len(seen) == 8
	})
	t.Log("status", a.performance.statusRead, "files", len(a.snapshot.Files))
}
