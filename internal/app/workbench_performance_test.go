package app

import (
	"context"
	"fmt"
	"maps"
	"path/filepath"
	"testing"
	"time"

	"github.com/FleetingEcho/lazygitGo/internal/workbench"
)

func TestWorkbenchQualifiersUseShortestDistinctSuffix(t *testing.T) {
	repos := []workbench.Repo{
		{ID: "a", Path: "/one/client/project"},
		{ID: "b", Path: "/two/client/project"},
		{ID: "c", Path: "/three/lib/project"},
		{ID: "d", Path: "/one/client/other"},
		{ID: "e", Path: "/client/project"},
	}
	want := map[string]string{"a": filepath.Join("one", "client"), "b": filepath.Join("two", "client"), "c": "lib", "e": "/client/project"}
	if got := workbenchQualifiers(repos); !maps.Equal(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}

func TestWorkbenchRefillsQueueAndPromotesVisibleReads(t *testing.T) {
	a := newApp(fakeOpener{})
	a.pathUserData = t.TempDir()
	updates := make(chan func(), 64)
	a.update = func(f func()) { updates <- f }
	w := newWorkbenchState(workbenchMemory{})
	a.workbench = w
	w.visible = true
	w.store = workbench.NewStore("")
	w.sched = workbench.NewScheduler(1, 1)
	w.ensureScheduler()
	t.Cleanup(a.stopWorkbench)
	for range 5 {
		repo, _ := workbenchFixture(t)
		w.repos = append(w.repos, workbench.Repo{Path: repo, ID: repo})
	}
	w.rebuild()
	// Fill the only background slot while a worker is occupied.
	started, release := make(chan struct{}), make(chan struct{})
	w.sched.Submit(workbench.Job{Key: "gate", Run: func(ctx context.Context, _ uint64) {
		close(started)
		select {
		case <-release:
		case <-ctx.Done():
		}
	}})
	<-started
	for _, r := range w.repos {
		a.queueWorkbenchRepo(r.Path, workbench.PriorityBackground)
	}
	if len(w.waiting) != 4 {
		t.Fatalf("overflow = %d, want 4", len(w.waiting))
	}
	w.list.visible = func() (int, int) { return 3, 5 }
	w.sel = 4
	a.updateWorkbenchViewport(w)
	selected := w.currentKey().repo
	visible := w.nodes()[3].key.repo
	if w.reads["repo:"+selected].priority != workbench.PrioritySelected || w.reads["repo:"+visible].priority != workbench.PriorityVisible {
		t.Fatal("viewport did not promote pending reads")
	}
	close(release)
	w.sched.Wait()
	(<-updates)()
	if w.repos[w.repoIndexByPath(selected)].Meta.At == 0 {
		t.Fatal("selected repository did not finish first")
	}
	for w.sched.Pending() > 0 || len(updates) > 0 {
		w.sched.Wait()
		for len(updates) > 0 {
			(<-updates)()
		}
	}
	if len(w.reads) != 0 || len(w.waiting) != 0 {
		t.Fatalf("unfinished reads %d, waiting %d", len(w.reads), len(w.waiting))
	}
	for _, r := range w.repos {
		if r.Meta.At == 0 || len(r.Worktrees) == 0 || r.Worktrees[0].Status.At == 0 {
			t.Fatalf("missing result for %s: %+v", r.Path, r)
		}
	}
}

func BenchmarkWorkbenchRebuild(b *testing.B) {
	for _, n := range []int{100, 500, 1000} {
		b.Run(fmt.Sprint(n), func(b *testing.B) {
			w := newWorkbenchState(workbenchMemory{})
			for i := range n {
				path := fmt.Sprintf("/work/project-%05d", i)
				r := workbench.Repo{ID: path, Path: path, Worktrees: []workbench.Worktree{{Path: path, Main: true, Branch: "main"}}}
				for j := range 20 {
					r.Branches = append(r.Branches, workbench.Branch{Name: fmt.Sprintf("feature-%d", j)})
				}
				r.Link()
				w.repos = append(w.repos, r)
			}
			w.rebuild()
			b.ReportAllocs()
			for b.Loop() {
				w.rebuild()
			}
		})
	}
}

func TestWorkbenchStatusUpdatesSearchWithoutRebuildingKeys(t *testing.T) {
	a := newApp(fakeOpener{})
	w := newWorkbenchState(workbenchMemory{query: "dirty"})
	a.workbench = w
	w.store = workbench.NewStore("")
	w.ensureScheduler()
	t.Cleanup(a.stopWorkbench)
	const path = "/work/example"
	w.repos = []workbench.Repo{{Path: path, ID: path, Worktrees: []workbench.Worktree{{Main: true, Path: path}}}}
	w.rebuild()
	ix := w.index
	if len(w.results.Worktrees) != 0 {
		t.Fatal("unread worktree matched dirty")
	}
	status := workbench.Status{Changed: 2}
	status.Succeeded(time.Now().Unix())
	a.finishWorkbenchStatus(w, w.sched.Gen(), path, status, nil)
	if w.index != ix || len(w.results.Worktrees) != 1 {
		t.Fatal("status change should update results with the same index")
	}
}
