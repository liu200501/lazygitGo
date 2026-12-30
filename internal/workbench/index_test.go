package workbench

import (
	"fmt"
	"reflect"
	"runtime"
	"strings"
	"testing"
)

const testNow = 10_000

func fresh() Stamp { return Stamp{At: testNow - 5} }

func fixtureRepos() []Repo {
	alpha := Repo{
		ID: "/w/alpha/.git", Path: "/w/alpha",
		Worktrees: []Worktree{
			{Path: "/w/alpha", Branch: "main", Main: true, Status: Status{Stamp: fresh()}},
			{Path: "/w/alpha-promo", Branch: "rel_1-0_promo", Status: Status{Changed: 3, Stamp: fresh()}},
			{Path: "/w/alpha-gadget", Branch: "rel_1-0_1234567_gadget", Status: Status{Changed: 26, Stamp: Stamp{At: 1}}},
		},
		Branches: []Branch{
			{Name: "main", Commit: 500},
			{Name: "rel_1-0_promo", Commit: 400},
			{Name: "rel_1-0_1234567_gadget", Commit: 300},
			{Name: "old_1234567_attempt", Commit: 100},
		},
	}
	beta := Repo{
		ID: "/w/beta/.git", Path: "/w/beta",
		Worktrees: []Worktree{
			{Path: "/w/beta", Branch: "main", Main: true, Status: Status{Untracked: 1, Stamp: fresh()}},
			{Path: "/w/beta-detached", Detached: true},
		},
		Branches: []Branch{
			{Name: "main", Commit: 450},
			{Name: "fix_1234567", Commit: 900},
			{Name: "fix_7654321", Commit: 800},
		},
	}
	gamma := Repo{
		ID: "/w/gamma/.git", Path: "/w/gamma", Name: "Zeta Tools",
		Worktrees: []Worktree{{Path: "/w/gamma", Branch: "feature/1234567", Main: true}},
		Branches:  []Branch{{Name: "feature/1234567", Commit: 50}},
	}
	repos := []Repo{alpha, beta, gamma}
	for i := range repos {
		repos[i].Link()
	}
	return repos
}

func search(ix *Index, q string, f Filter) Results {
	var r Results
	f.Now = testNow
	ix.Search(q, f, &r)
	return r
}

func branchNames(ix *Index, r Results) []string {
	var out []string
	for _, i := range r.Branches {
		repo, b := ix.Branch(i)
		out = append(out, repo.DisplayName()+":"+b.Name)
	}
	return out
}

func TestSearchByTicketFindsBranchesWorktreesAcrossViews(t *testing.T) {
	ix := NewIndex(fixtureRepos(), 60)
	r := search(ix, "1234567", Filter{})
	if len(r.Worktrees) != 2 || len(r.Branches) != 4 || len(r.Repos) != 0 {
		t.Fatalf("counts: worktrees %d branches %d repos %d", len(r.Worktrees), len(r.Branches), len(r.Repos))
	}
	got := branchNames(ix, r)
	// The most recent commit comes first among rows with the ticket.
	if got[0] != "beta:fix_1234567" {
		t.Fatalf("order: %v", got)
	}
	// The branch that has a worktree reports it; the one without does not.
	for _, i := range r.Branches {
		repo, b := ix.Branch(i)
		wt := ix.BranchWorktree(i)
		switch repo.DisplayName() + ":" + b.Name {
		case "alpha:rel_1-0_1234567_gadget":
			if wt == nil || wt.Path != "/w/alpha-gadget" {
				t.Errorf("worktree of the gadget branch: %+v", wt)
			}
		case "alpha:old_1234567_attempt":
			if wt != nil {
				t.Errorf("a branch without a checkout must have no worktree: %+v", wt)
			}
		}
	}
}

func TestSearchMatchesAllWordsInAnyOrderIgnoringCase(t *testing.T) {
	ix := NewIndex(fixtureRepos(), 60)
	if r := search(ix, "ALPHA gadget", Filter{}); len(r.Worktrees) != 1 || len(r.Branches) != 1 {
		t.Fatalf("two words: %+v", r)
	}
	if r := search(ix, "gadget alpha", Filter{}); len(r.Worktrees) != 1 {
		t.Fatal("order of words must not matter")
	}
	if r := search(ix, "alpha 7654321", Filter{}); len(r.Branches) != 0 {
		t.Fatalf("every word must match in the same row: %v", branchNames(ix, r))
	}
	if r := search(ix, "zeta", Filter{}); len(r.Repos) != 1 || len(r.Worktrees) != 1 {
		t.Fatalf("a name the user gave must be searchable: %+v", r)
	}
	if r := search(ix, "   ", Filter{}); len(r.Repos) != 3 || len(r.Worktrees) != 6 || len(r.Branches) != 8 {
		t.Fatalf("blank query keeps everything: %+v", r)
	}
}

func TestEmptyQueryKeepsReadOrder(t *testing.T) {
	ix := NewIndex(fixtureRepos(), 60)
	r := search(ix, "", Filter{})
	first, _ := ix.Branch(r.Branches[0])
	if first.DisplayName() != "alpha" {
		t.Fatalf("read order lost: %s", first.DisplayName())
	}
}

func TestCheckoutFilter(t *testing.T) {
	ix := NewIndex(fixtureRepos(), 60)
	none := search(ix, "1234567", Filter{Checkout: NoWorktree})
	if got := branchNames(ix, none); len(got) != 2 {
		t.Fatalf("no worktree: %v", got)
	}
	checked := search(ix, "1234567", Filter{Checkout: CheckedOut})
	if got := branchNames(ix, checked); len(got) != 2 {
		t.Fatalf("checked out: %v", got)
	}
}

func TestRepoScopeLimitsEveryView(t *testing.T) {
	ix := NewIndex(fixtureRepos(), 60)
	r := search(ix, "1234567", Filter{RepoID: "/w/beta/.git"})
	if len(r.Branches) != 1 || len(r.Worktrees) != 0 || len(r.Repos) != 0 {
		t.Fatalf("scope: %+v", r)
	}
}

func TestDirtyFilterNeverTreatsUnknownOrStaleAsClean(t *testing.T) {
	ix := NewIndex(fixtureRepos(), 60)
	r := search(ix, "", Filter{DirtyOnly: true})
	if len(r.Worktrees) != 3 {
		t.Fatalf("dirty worktrees: %d", len(r.Worktrees))
	}
	// gamma's and detached's statuses were never read; gadget's is stale.
	// alpha main and beta main are fresh. Stale-but-dirty is shown, not hidden.
	if r.Unconfirmed != 3 {
		t.Fatalf("unconfirmed: %d, want 3 (two never read, one stale)", r.Unconfirmed)
	}
	if again := search(ix, "gadget", Filter{DirtyOnly: true}); again.Unconfirmed != 1 || len(again.Worktrees) != 1 {
		t.Fatalf("scoped: %+v", again)
	}
}

func TestSearchReusesResultStorage(t *testing.T) {
	ix := NewIndex(fixtureRepos(), 60)
	var r Results
	ix.Search("1234567", Filter{Now: testNow}, &r)
	ix.Search("", Filter{Now: testNow}, &r)
	allocs := testing.AllocsPerRun(50, func() { ix.Search("1234567", Filter{Now: testNow}, &r) })
	if allocs > 4 {
		t.Fatalf("a search allocated %v times", allocs)
	}
}

func TestMoreThanTheTokenLimitIsIgnoredNotAnError(t *testing.T) {
	ix := NewIndex(fixtureRepos(), 60)
	r := search(ix, "a b c d e f g h i j k l 1234567", Filter{})
	if len(r.Branches) != 0 {
		t.Fatal("the extra words are dropped and the first eight still apply")
	}
}

// synthetic builds the size the design targets: tens of repositories, a few
// linked worktrees each and a few dozen branches.
func synthetic(repos, worktrees, branches int) []Repo {
	out := make([]Repo, repos)
	for r := range out {
		repo := &out[r]
		repo.ID = fmt.Sprintf("/work/project-%02d/.git", r)
		repo.Path = fmt.Sprintf("/work/project-%02d", r)
		repo.Meta = Stamp{At: testNow}
		for w := 0; w < worktrees; w++ {
			branch := fmt.Sprintf("rel_1-0_%07d_topic", 1000000+r*1000+w)
			repo.Worktrees = append(repo.Worktrees, Worktree{
				Path: fmt.Sprintf("/work/project-%02d-wt%d", r, w), Branch: branch, Main: w == 0,
				Head:   "0123456789ab",
				Status: Status{Changed: int32(w), Stamp: Stamp{At: testNow}}})
		}
		for b := 0; b < branches; b++ {
			name := fmt.Sprintf("feature/%07d_work_item", 2000000+r*1000+b)
			if b < worktrees {
				name = repo.Worktrees[b].Branch
			}
			repo.Branches = append(repo.Branches, Branch{Name: name, Commit: int64(1_700_000_000 + b), Upstream: "origin/main"})
		}
		repo.Link()
	}
	return out
}

func BenchmarkSearchTicket(b *testing.B) {
	ix := NewIndex(synthetic(30, 6, 70), 60)
	var r Results
	f := Filter{Now: testNow}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		ix.Search("2015003", f, &r)
	}
}

func BenchmarkSearchAllRowsEmptyQuery(b *testing.B) {
	ix := NewIndex(synthetic(30, 6, 70), 60)
	var r Results
	f := Filter{Now: testNow}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		ix.Search("", f, &r)
	}
}

func BenchmarkSearchCommonWords(b *testing.B) {
	ix := NewIndex(synthetic(30, 6, 70), 60)
	var r Results
	f := Filter{Now: testNow}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		ix.Search("project work", f, &r)
	}
}

func BenchmarkBuildIndex(b *testing.B) {
	repos := synthetic(30, 6, 70)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		NewIndex(repos, 60)
	}
}

func heapInUse() uint64 {
	runtime.GC()
	runtime.GC()
	var m runtime.MemStats
	runtime.ReadMemStats(&m)
	return m.HeapAlloc
}

// TestIndexMemoryStaysSmall guards the size of the whole in-memory index for
// 30 repositories, 180 worktrees and 2,100 branches. The bound is generous on
// purpose; it exists to catch an accidental order-of-magnitude regression, such
// as storing a file list or a copy of every string per row.
func TestIndexMemoryStaysSmall(t *testing.T) {
	before := heapInUse()
	repos := synthetic(30, 6, 70)
	ix := NewIndex(repos, 60)
	after := heapInUse()
	used := int64(after) - int64(before)
	r, w, b := ix.Counts()
	t.Logf("%d repos, %d worktrees, %d branches: %.2f MiB heap", r, w, b, float64(used)/(1<<20))
	if used > 4<<20 {
		t.Fatalf("index uses %d bytes, want under 4 MiB", used)
	}
	runtime.KeepAlive(ix)
	runtime.KeepAlive(repos)
}

func TestIndexSearchTimeIsSmall(t *testing.T) {
	ix := NewIndex(synthetic(30, 6, 70), 60)
	result := testing.Benchmark(func(b *testing.B) {
		var r Results
		for i := 0; i < b.N; i++ {
			ix.Search("2015003", Filter{Now: testNow}, &r)
		}
	})
	perOp := result.NsPerOp()
	t.Logf("search over 2,100 branches: %d ns/op, %d allocs/op", perOp, result.AllocsPerOp())
	if perOp > 2_000_000 {
		t.Fatalf("a search took %d ns; the target is far below 20 ms", perOp)
	}
}

func TestBranchFiltersAreAppliedToBranchesAndTheWorktreesThatHaveThem(t *testing.T) {
	const now = int64(300 * 86400)
	stamp := Stamp{At: now - 5}
	repos := []Repo{{
		ID: "r", Path: "/w/r",
		Worktrees: []Worktree{
			{Path: "/w/r", Branch: "main", Main: true, Status: Status{Changed: 1, Stamp: stamp}},
			{Path: "/w/r-wt", Branch: "feat", Status: Status{Stamp: stamp}},
		},
		Branches: []Branch{
			{Name: "main", Upstream: "origin/main", Commit: now - 3600},
			{Name: "feat", Upstream: "origin/feat", Ahead: 2, Commit: now - 40*86400},
			{Name: "old", Commit: now - 200*86400},
			{Name: "gone", Upstream: "origin/gone", Gone: true, Commit: now - 86400},
		},
	}}
	repos[0].Link()
	ix := NewIndex(repos, 60)
	names := func(f Filter) []string {
		f.Now = now
		var r Results
		ix.Search("", f, &r)
		var out []string
		for _, i := range r.Branches {
			_, b := ix.Branch(i)
			out = append(out, b.Name)
		}
		return out
	}
	for _, c := range []struct {
		name string
		f    Filter
		want string
	}{
		{"local only", Filter{Upstream: LocalOnly}, "old"},
		{"gone", Filter{Upstream: UpstreamGone}, "gone"},
		{"unpushed", Filter{Sync: Unpushed}, "feat"},
		{"in sync", Filter{Sync: InSync}, "main"},
		{"old", Filter{Age: Older90Days}, "old"},
		{"week", Filter{Age: Within7Days}, "main,gone"},
		{"changed", Filter{DirtyOnly: true}, "main"},
		{"clean", Filter{CleanOnly: true}, "feat"},
	} {
		if got := strings.Join(names(c.f), ","); got != c.want {
			t.Errorf("%s: %q, want %q", c.name, got, c.want)
		}
	}
	// The worktree that has the unpushed branch is the one kept.
	var r Results
	ix.Search("", Filter{Sync: Unpushed, Now: now}, &r)
	if len(r.Worktrees) != 1 {
		t.Fatalf("worktrees %v", r.Worktrees)
	}
	if _, wt := ix.Worktree(r.Worktrees[0]); wt.Branch != "feat" {
		t.Fatalf("kept %q", wt.Branch)
	}
}

func TestSearchFindsWhatTheRowsShow(t *testing.T) {
	now := int64(1000)
	repos := []Repo{{
		ID: "/r", Path: "/r", Name: "app",
		Branches: []Branch{{Name: "main", Upstream: "origin/main", WT: 0}, {Name: "topic", WT: -1}},
		Worktrees: []Worktree{
			{Path: "/r", Main: true, Branch: "main", Head: "abc1234", Status: Status{Changed: 2, Stamp: Stamp{At: now}}},
			{Path: "/r-wt", Branch: "topic", Head: "def5678", Status: Status{Stamp: Stamp{At: now}}},
		},
	}}
	ix := NewIndex(repos, 60)
	var out Results
	count := func(q string) (int, int) {
		ix.Search(q, Filter{Now: now}, &out)
		return len(out.Worktrees), len(out.Branches)
	}
	for _, c := range []struct {
		q        string
		wts, brs int
	}{
		{"abc1234", 1, 0},
		{"linked", 1, 0},
		{"main checkout", 1, 0},
		{"dirty", 1, 1},
		{"clean", 1, 0},
		{"origin/main", 1, 1},
		{"local only", 0, 1},
		{"not checked out", 0, 1},
	} {
		if w, b := count(c.q); w != c.wts || b != c.brs {
			t.Errorf("%q: %d worktrees, %d branches; want %d, %d", c.q, w, b, c.wts, c.brs)
		}
	}
}

func TestReindexMatchesFreshIndexAfterRepositoryChanges(t *testing.T) {
	repos := fixtureRepos()
	ix := NewIndex(repos, 60)
	// The next repository's offsets move even though its own data is unchanged.
	repos[0].Worktrees = []Worktree{{Path: "/w/alpha", Main: true, Branch: "new-branch"}}
	repos[0].Branches = []Branch{{Name: "new-branch"}}
	repos[0].Link()
	if len(ix.Repo(0).Branches) != 4 {
		t.Fatal("pending refresh invalidated old branch positions")
	}
	repos[2].Nick = "new-nick"
	ix = Reindex(ix, repos, 60)
	repos[1].Worktrees[0].Status = Status{Stamp: fresh()}
	repos[0].Branches = []Branch{{Name: "replacement"}}
	ix = Reindex(ix, repos, 60)
	want := NewIndex(repos, 60)
	for _, q := range []string{"", "main", "new-nick", "new-branch", "replacement", "fix_1234567", "beta"} {
		for _, f := range []Filter{{}, {DirtyOnly: true}, {CleanOnly: true}} {
			if !reflect.DeepEqual(search(ix, q, f), search(want, q, f)) {
				t.Errorf("reindexed results differ for %q %+v", q, f)
			}
		}
	}
}

func TestReindexFollowsRepositoriesByIDAcrossReorderInsertRemove(t *testing.T) {
	repos := fixtureRepos()
	ix := NewIndex(repos, 60)
	oldKeys := map[string]string{}
	for i := range repos {
		oldKeys[repos[i].ID] = ix.rps[i].key
	}
	// Pin-style reorder, a removal and an insertion shift every position.
	added := Repo{ID: "added", Path: "/w/added", Name: "added",
		Worktrees: []Worktree{{Path: "/w/added", Main: true, Branch: "added-branch"}},
		Branches:  []Branch{{Name: "added-branch"}}}
	added.Link()
	next := []Repo{added, repos[2], repos[0]}
	next = append(next, repos[3:]...)
	ix2 := Reindex(ix, next, 60)
	for i := range next {
		if k, ok := oldKeys[next[i].ID]; ok && ix2.rps[i].key != k {
			t.Errorf("repo %s did not reuse its search key", next[i].ID)
		}
	}
	want := NewIndex(next, 60)
	for _, q := range []string{"", "main", "added", "alpha", "beta", "origin"} {
		for _, f := range []Filter{{}, {DirtyOnly: true}, {CleanOnly: true}} {
			if !reflect.DeepEqual(search(ix2, q, f), search(want, q, f)) {
				t.Errorf("results differ for %q %+v", q, f)
			}
		}
	}
	for i := range ix2.wts {
		if ix2.repos[ix2.wts[i].repo].Worktrees[ix2.wts[i].wt].Path != want.repos[want.wts[i].repo].Worktrees[want.wts[i].wt].Path {
			t.Fatalf("worktree row %d points at the wrong repository", i)
		}
	}
}
