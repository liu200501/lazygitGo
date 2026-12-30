package app

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
	"github.com/FleetingEcho/lazygitGo/internal/workbench"
)

// workbenchSyncFixture gives repo an origin that is one commit ahead of main.
func workbenchSyncFixture(t *testing.T) (repo, origin string) {
	t.Helper()
	repo, _ = workbenchFixture(t)
	origin = filepath.Join(filepath.Dir(repo), "origin.git")
	workbenchGit(t, repo, "commit", "-q", "--allow-empty", "-m", "theirs")
	workbenchGit(t, repo, "clone", "-q", "--bare", repo, origin)
	workbenchGit(t, repo, "reset", "-q", "--hard", "HEAD~1")
	workbenchGit(t, repo, "remote", "add", "origin", origin)
	workbenchGit(t, repo, "fetch", "-q", "origin")
	workbenchGit(t, repo, "branch", "-q", "--set-upstream-to=origin/main", "main")
	return repo, origin
}

func TestWorkbenchPullShowsResultsAndRetriesOnlyFailures(t *testing.T) {
	repo, origin := workbenchSyncFixture(t)
	missing := filepath.Join(filepath.Dir(repo), "missing")
	s, tt, updated := newShellTester(t, repository.Snapshot{})
	w := showTestWorkbench(t, s, tt, updated, repo)
	a := s.activeApp()
	upstream := workbenchGitOut(t, origin, "rev-parse", "main")

	good := w.repos[0]
	a.syncWorkbenchRepos(w, []*workbench.Repo{&good, {Path: missing}}, true)
	batch := w.sync
	redraw()
	tt.Frame()
	// Asking again while it runs shows the same run.
	a.syncWorkbenchRepos(w, []*workbench.Repo{&good}, false)
	if w.sync != batch {
		t.Fatal("a second run replaced the running one")
	}
	waitWorkbench(t, updated, tt, func() bool { return !batch.running() })
	if got := workbenchGitOut(t, repo, "rev-parse", "HEAD"); got != upstream {
		t.Fatalf("HEAD is %s, want %s", got, upstream)
	}
	if item := batch.items[0]; item.state != wbSyncDone || item.result != (workbench.SyncResult{Outcome: workbench.SyncUpdated, Commits: 1}) {
		t.Fatalf("the pulled repository = %+v", item)
	}
	if item := batch.items[1]; item.state != wbSyncFailed || item.problem == "" {
		t.Fatalf("the missing repository = %+v", item)
	}
	if _, ok := tt.Find("Retry failed"); !ok {
		t.Fatal("the results do not offer to retry")
	}

	// Closed, the retry reports in a notification that brings it back.
	batch.open = false
	workbenchGit(t, filepath.Dir(repo), "clone", "-q", origin, missing)
	a.retryWorkbenchSync(w, batch)
	if batch.left != 1 {
		t.Fatalf("the retry runs %d repositories, want only the failed one", batch.left)
	}
	for batch.running() {
		updated.waitForUpdate(t)
	}
	if batch.items[1].state != wbSyncDone || batch.items[0].result.Outcome != workbench.SyncUpdated {
		t.Fatalf("after the retry = %+v, %+v", batch.items[0], batch.items[1])
	}
	redraw()
	tt.Frame()
	if err := tt.Click("Show results"); err != nil {
		t.Fatal(err)
	}
	if !batch.open {
		t.Fatal("the notification did not show the results")
	}
	w.sched.Wait()
}

func TestWorkbenchSyncStopsAndSurvivesAHiddenPage(t *testing.T) {
	repo, _ := workbenchSyncFixture(t)
	s, tt, updated := newShellTester(t, repository.Snapshot{})
	w := showTestWorkbench(t, s, tt, updated, repo)
	a := s.activeApp()
	head := workbenchGitOut(t, repo, "rev-parse", "HEAD")

	a.workbenchHidden()
	a.syncWorkbenchRepos(w, []*workbench.Repo{&w.repos[0]}, false)
	batch := w.sync
	for batch.running() {
		updated.waitForUpdate(t)
	}
	if batch.items[0].state != wbSyncDone || workbenchGitOut(t, repo, "rev-parse", "HEAD") != head {
		t.Fatalf("a fetch of a hidden page = %+v", batch.items[0])
	}
	if state := w.repos[0].Meta.State(time.Now().Unix(), workbenchTTL); state != workbench.StateStale {
		t.Fatalf("the repository will not be read again: %v", state)
	}

	// Stopped before it starts, a repository is left alone.
	items := []*wbSyncItem{{path: repo}, {path: repo}, {path: repo}, {path: repo}, {path: repo}, {path: repo}}
	batch = &workbenchSync{pull: true, items: items}
	w.sync = batch
	// Git cannot update files under this lock, however far the first ones got.
	if err := os.WriteFile(filepath.Join(repo, ".git", "index.lock"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	a.runWorkbenchSync(w, batch, items)
	w.stopSync()
	for batch.running() {
		updated.waitForUpdate(t)
	}
	if _, _, _, stopped := batch.counts(); stopped == 0 {
		t.Fatalf("nothing was stopped: %s", batch.summary())
	}
	if workbenchGitOut(t, repo, "rev-parse", "HEAD") != head {
		t.Fatal("a stopped pull moved the branch")
	}
}
