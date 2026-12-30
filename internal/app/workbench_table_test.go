package app

import (
	"testing"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
	"github.com/FleetingEcho/lazygitGo/internal/workbench"
)

func TestWorkbenchSummaryNamesTheWorstNewsFirst(t *testing.T) {
	const now = 1000
	fresh := func(st workbench.Status) *workbench.Worktree {
		st.At = now
		return &workbench.Worktree{Status: st}
	}
	cases := []struct {
		name          string
		wt            *workbench.Worktree
		ahead, behind int32
		want          string
	}{
		{"conflicts beat changes", fresh(workbench.Status{Changed: 2, Conflicts: 1}), 3, 0, "Conflicts"},
		{"changes beat behind", fresh(workbench.Status{Changed: 1}), 0, 2, "Changed"},
		{"behind beats ahead", fresh(workbench.Status{}), 1, 1, "Behind"},
		{"ahead", fresh(workbench.Status{}), 2, 0, "Ahead"},
		{"clean", fresh(workbench.Status{}), 0, 0, "Clean"},
		{"never read", &workbench.Worktree{}, 0, 0, "Unknown"},
		{"missing", &workbench.Worktree{Missing: true}, 0, 0, "Missing"},
	}
	for _, c := range cases {
		if got := wbSummarize(c.wt, true, c.ahead, c.behind, now).id; got != c.want {
			t.Errorf("%s: got %q, want %q", c.name, got, c.want)
		}
	}
	if got := wbSummarize(nil, false, 0, 0, now).id; got != "" {
		t.Errorf("a branch with no worktree and nothing to push or pull says %q", got)
	}
}

func TestWorkbenchColumnsDropFromTheLeastUseful(t *testing.T) {
	w := newWorkbenchState(workbenchMemory{})
	shown := func(window float32) (out []string) {
		for _, id := range wbColumnPriority {
			if w.colShown(id, window) {
				out = append(out, id)
			}
		}
		return out
	}
	if got := shown(2400); len(got) != len(wbColumns) {
		t.Errorf("a wide window should show every column, got %v", got)
	}
	narrow := shown(500)
	if len(narrow) < 2 || narrow[0] != "status" || narrow[1] != "last" {
		t.Errorf("status and the last commit always stay, got %v", narrow)
	}
	if len(narrow) >= len(wbColumns) {
		t.Errorf("a narrow window should drop columns, got %v", narrow)
	}
}

func TestWorkbenchSortsByStatusAndUpstream(t *testing.T) {
	const now = 1000
	repo := func(id string, st workbench.Status) workbench.Repo {
		st.At = now
		return workbench.Repo{ID: id, Path: "/" + id, Branches: []workbench.Branch{{Name: "main", Upstream: "origin/main"}},
			Worktrees: []workbench.Worktree{{Path: "/" + id, Main: true, Branch: "main", Status: st}}}
	}
	w := newWorkbenchState(workbenchMemory{})
	w.repos = []workbench.Repo{
		repo("a-changed", workbench.Status{Changed: 2}),
		repo("b-clean", workbench.Status{}),
		repo("c-ahead", workbench.Status{Ahead: 3}),
		repo("d-clean", workbench.Status{}),
	}
	w.rebuild()
	order := func() (out []string) {
		for _, item := range w.nodes() {
			out = append(out, item.key.repo)
		}
		return out
	}
	w.toggleSort("status")
	if got := order(); got[0] != "b-clean" || got[1] != "d-clean" || got[3] != "a-changed" {
		t.Errorf("status ascending: %v", got)
	}
	w.toggleSort("updown")
	if got := order(); got[3] != "c-ahead" {
		t.Errorf("upstream ascending: %v", got)
	}
}

func TestWorkbenchPinnedRepositoriesComeFirst(t *testing.T) {
	repo := func(id string) workbench.Repo {
		return workbench.Repo{ID: id, Path: "/" + id, Worktrees: []workbench.Worktree{{Path: "/" + id, Main: true}}}
	}
	w := newWorkbenchState(workbenchMemory{})
	w.store = workbench.NewStore(t.TempDir())
	w.repos = []workbench.Repo{repo("a"), repo("b"), repo("c")}
	w.config.Repos = []workbench.RepoConfig{{Path: "/a"}, {Path: "/b"}, {Path: "/c"}}
	w.rebuild()
	a := &app{}
	a.setWorkbenchPinned(w, []string{"/c"}, true)
	var got []string
	for _, item := range w.nodes() {
		got = append(got, item.key.repo)
	}
	if got[0] != "c" || got[1] != "a" || got[2] != "b" {
		t.Fatalf("pinned first: %v", got)
	}
	if !w.config.Repos[2].Favorite {
		t.Fatal("pin not kept in the configuration")
	}
}

func TestWorkbenchSilentRefreshShowsNoSpinner(t *testing.T) {
	repo, _ := workbenchFixture(t)
	s, tt, updated := newShellTester(t, repository.Snapshot{})
	w := showTestWorkbench(t, s, tt, updated, repo)
	a := s.activeApp()
	// Make every read stale, then refresh the way the five-minute timer does.
	for i := range w.repos {
		w.repos[i].Meta.At = 1
		for j := range w.repos[i].Worktrees {
			w.repos[i].Worktrees[j].Status.At = 1
		}
	}
	a.refreshWorkbenchWith(false, workbench.PriorityBackground, 45)
	for i := range w.repos {
		if w.repos[i].Meta.Refreshing {
			t.Fatal("a silent refresh showed a spinner on a repository")
		}
	}
	w.sched.Wait()
	if w.tick == nil {
		t.Fatal("the silent refresh was not armed")
	}
}

func TestWorkbenchReadsLinkedWorktreeStatusOnlyWhenOpened(t *testing.T) {
	repo, _ := workbenchFixture(t)
	s, tt, updated := newShellTester(t, repository.Snapshot{})
	w := showTestWorkbench(t, s, tt, updated, repo)
	a := s.activeApp()
	linked := func() *workbench.Worktree {
		for i := range w.repos[0].Worktrees {
			if !w.repos[0].Worktrees[i].Main {
				return &w.repos[0].Worktrees[i]
			}
		}
		t.Fatal("no linked worktree in the fixture")
		return nil
	}
	// Close the repository, forget what was read, and look again: only its own
	// folder is read.
	w.mem.expanded[workbenchKey{repo: w.repos[0].ID, kind: wbRepo}.expandID()] = false
	linked().Status = workbench.Status{}
	a.wantBranchData()
	w.sched.Wait()
	if linked().Status.Refreshing || linked().Status.At != 0 {
		t.Fatal("a closed repository's linked worktree was read")
	}
	w.mem.expanded[workbenchKey{repo: w.repos[0].ID, kind: wbRepo}.expandID()] = true
	a.wantBranchData()
	if !linked().Status.Refreshing {
		t.Fatal("opening the repository did not read its linked worktree")
	}
}

func TestWorkbenchCurrentBranchComesFirst(t *testing.T) {
	repo, _ := workbenchFixture(t)
	s, tt, updated := newShellTester(t, repository.Snapshot{})
	w := showTestWorkbench(t, s, tt, updated, repo)
	if len(w.results.Branches) < 2 {
		t.Skip("fixture has too few branches")
	}
	_, first := w.index.Branch(w.results.Branches[0])
	if wt := w.index.BranchWorktree(w.results.Branches[0]); wt == nil || !wt.Main {
		t.Fatalf("first branch %s is not the current one", first.Name)
	}
}

func TestWorkbenchOpensTheFirstRepositoryOnEntry(t *testing.T) {
	repo, _ := workbenchFixture(t)
	s, tt, updated := newShellTester(t, repository.Snapshot{})
	w := showTestWorkbench(t, s, tt, updated, repo)
	first := w.nodes()[0].key
	w.mem.expanded[first.expandID()] = false
	w.itemsOK = false
	s.activeApp().workbenchShown()
	if !w.expanded(first) {
		t.Fatal("the first repository was not opened on entering the page")
	}
}
