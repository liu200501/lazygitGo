package app

import (
	"fmt"
	"runtime"
	"testing"
	"weak"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

func TestLeavingACommitPageCutsItsList(t *testing.T) {
	restore := releaseMemory
	released := 0
	releaseMemory = func() { released++ }
	t.Cleanup(func() { releaseMemory = restore })

	commits := make([]repository.Commit, 5000)
	for i := range commits {
		commits[i].Hash = fmt.Sprintf("c%d", i)
	}
	a := newApp(fakeOpener{})
	stopped := false
	a.historyFilter = commitQuery{
		applied: repository.CommitFilter{Branch: "main"},
		matches: commits, limit: 6400, loading: true, token: 7, cancel: func() { stopped = true },
	}
	a.selectedCommit = 2500
	a.commitSelection = map[string]bool{"c5": true, "c3000": true}
	a.leaveCommitList(sectionHistory, sectionChanges)
	q := &a.historyFilter
	if len(q.matches) != commitListKept || cap(q.matches) >= len(commits) {
		t.Fatalf("kept %d commits in room for %d", len(q.matches), cap(q.matches))
	}
	if !stopped || q.limit != commitListKept || !q.more || q.loading || q.token != 8 {
		t.Fatalf("stopped=%v limit=%d more=%v loading=%v token=%d", stopped, q.limit, q.more, q.loading, q.token)
	}
	if a.selectedCommit != -1 || !a.commitSelection["c5"] || a.commitSelection["c3000"] {
		t.Fatalf("selected=%d checked=%v", a.selectedCommit, a.commitSelection)
	}
	if released != 1 {
		t.Fatalf("memory released %d times", released)
	}

	// A read past what is kept ends even where the list is still short.
	stopped = false
	a.historyFilter = commitQuery{matches: commits[:800], limit: 1600, loading: true, cancel: func() { stopped = true }}
	a.leaveCommitList(sectionHistory, sectionChanges)
	if !stopped || a.historyFilter.loading || a.historyFilter.limit != 800 || !a.historyFilter.more {
		t.Fatalf("stopped=%v query=%+v", stopped, a.historyFilter.limit)
	}

	// The repository's own list is shared with the Graph.
	a.historyFilter = commitQuery{}
	a.snapshot.Commits, a.commitsLoading = commits, true
	a.leaveCommitList(sectionHistory, sectionGraph)
	if len(a.snapshot.Commits) != len(commits) || !a.commitsLoading {
		t.Fatal("the list the Graph shows was cut")
	}
	a.leaveCommitList(sectionGraph, sectionChanges)
	if len(a.snapshot.Commits) != commitListKept || a.commitsLoading || !a.commitsMore {
		t.Fatalf("kept %d, loading %v", len(a.snapshot.Commits), a.commitsLoading)
	}
}

// Leaving while a long list is being read ends Git's work, and coming back
// reads nothing: the newest commits are there, from the top.
func TestReturningToACommitPageReadsNothing(t *testing.T) {
	restore := releaseMemory
	releaseMemory = func() {}
	t.Cleanup(func() { releaseMemory = restore })

	const total, deep = 6000, 4000
	row := func(i int) repository.Commit {
		return repository.Commit{Hash: fmt.Sprintf("%040d", i), ShortHash: fmt.Sprintf("%07d", i), Subject: fmt.Sprintf("Commit %d", i)}
	}
	session := &pagedCommitSession{
		fakeSession: fakeSession{snapshot: repository.Snapshot{Root: "/work/project", Branch: "main", Commits: []repository.Commit{row(0)}}},
		total:       total,
	}
	a := newApp(fixedSessionOpener{session: session})
	h := &harness{app: a, updates: newUpdates()}
	h.tester = ui.NewTester(a.view, 1280, 800)
	t.Cleanup(h.tester.Close)
	a.update = h.updates.update
	a.path = "/work/project"
	openFixture(t, h.tester)
	h.settle(t)

	a.setWorkspaceTab(sectionHistory)
	h.settle(t)
	a.historyFilter.limit = total
	a.historyFilter.applied = repository.CommitFilter{Branch: "main"}
	a.runCommitFilter(sectionHistory, "")
	h.waitFor(t, "the whole list", func() bool { return len(a.historyFilter.matches) == total })
	a.commitList.Choose(deep)
	a.commitList.ScrollTo(deep, style.Center)
	h.refresh()
	old := weak.Make(&a.historyFilter.matches[0])

	a.setWorkspaceTab(sectionChanges)
	h.refresh()
	h.settle(t)
	for range 3 {
		h.refresh()
		runtime.GC()
	}
	if old.Value() != nil {
		t.Error("the list the page held is still referenced")
	}

	a.setWorkspaceTab(sectionHistory)
	for range 4 {
		h.refresh()
		h.settle(t)
	}
	if a.historyFilter.loading || len(a.historyFilter.matches) != commitListKept || a.selectedCommit != 0 {
		t.Fatalf("loading=%v rows=%d selected=%d", a.historyFilter.loading, len(a.historyFilter.matches), a.selectedCommit)
	}
}

func TestCommitFileRowsAreMadeOnceWhileUnchanged(t *testing.T) {
	files := []repository.CommitFile{{Path: "a.go"}, {Path: "b.go"}}
	paths := []string{"a.go", "b.go"}
	a := newApp(fakeOpener{})
	rows := a.fileTreeRows(fileTreeCommitScope, paths)

	var cache commitFileRowsCache
	first := cache.get("one", files, rows)
	if fmt.Sprint(first) != fmt.Sprint(commitFileRows("one", files, rows)) {
		t.Fatalf("cached rows differ: %v", first)
	}
	if allocs := testing.AllocsPerRun(10, func() { cache.get("one", files, rows) }); allocs != 0 {
		t.Fatalf("unchanged rows were made again: %v allocations", allocs)
	}
	files[1].LinesAdded = 3
	if got := cache.get("one", files, rows); fmt.Sprint(got) != fmt.Sprint(commitFileRows("one", files, rows)) {
		t.Fatalf("a changed file was not picked up: %v", got)
	}
	for _, shorter := range [][]fileTreeRow{rows[:1], rows, nil} {
		if got := cache.get("two", files, shorter); fmt.Sprint(got) != fmt.Sprint(commitFileRows("two", files, shorter)) {
			t.Fatalf("rows did not follow the tree: %v", got)
		}
	}
}
