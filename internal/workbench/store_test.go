package workbench

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestTicketOf(t *testing.T) {
	cases := map[string]string{
		"rel_1-0_1234567_gadget": "1234567",
		"fix_1234567":            "1234567",
		"feature/1234567":        "1234567",
		"1275450: fix the thing": "1275450",
		"main":                   "",
		"rel_1-0_watch":          "",
		"abc1234567":             "", // glued to letters: not a ticket
		"1234567abc":             "",
		"fix_12345678":           "", // eight digits: not a ticket
		"fix_12345":              "", // five digits
		"v2_123456_and_7654321":  "123456",
		"":                       "",
	}
	for input, want := range cases {
		if got := TicketOf(input); got != want {
			t.Errorf("TicketOf(%q) = %q, want %q", input, got, want)
		}
	}
}

func TestStampStates(t *testing.T) {
	var s Stamp
	if got := s.State(100, 60); got != StateUnknown {
		t.Fatalf("never read: %v", got)
	}
	s.Succeeded(100)
	if got := s.State(130, 60); got != StateFresh {
		t.Fatalf("recent: %v", got)
	}
	if got := s.State(200, 60); got != StateStale {
		t.Fatalf("old: %v", got)
	}
	if got := s.State(200, 0); got != StateFresh {
		t.Fatalf("zero ttl never goes stale: %v", got)
	}
	s.Failed("boom", false)
	if got := s.State(110, 60); got != StateFailed || s.At != 100 {
		t.Fatalf("failure keeps the earlier time: state %v at %d", got, s.At)
	}
	s.Failed("", true)
	if got := s.State(110, 60); got != StateTimedOut {
		t.Fatalf("timeout: %v", got)
	}
	s.Succeeded(120)
	if got := s.State(121, 60); got != StateFresh || s.Err != "" || s.TimedOut {
		t.Fatalf("success clears the error: %v", got)
	}
}

func TestConfigAddRemoveRestore(t *testing.T) {
	dir := t.TempDir()
	a, b := filepath.Join(dir, "a"), filepath.Join(dir, "b")
	for _, p := range []string{a, b} {
		if err := os.Mkdir(p, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	var c Config
	if !c.Add(a) || c.Add(a) || !c.Add(b) {
		t.Fatal("add should report only real changes")
	}
	if !c.Remove(a) || c.Remove(a) {
		t.Fatal("remove should report only real changes")
	}
	if !c.IsRemoved(a) || len(c.Repos) != 1 {
		t.Fatalf("removed repository must be remembered: %+v", c)
	}
	if !c.Add(a) || c.IsRemoved(a) {
		t.Fatal("adding by hand brings a removed path back")
	}
	c.Remove(a)
	if !c.Restore(a) || c.IsRemoved(a) || len(c.Repos) != 1 {
		t.Fatal("restore forgets the removal without adding the repository")
	}
}

func TestConfigNormalizeDropsBlanksAndRepeats(t *testing.T) {
	c := Config{
		Repos:   []RepoConfig{{Path: " /x "}, {Path: ""}, {Path: "/x"}, {Path: "/y", Favorite: true}},
		Removed: []string{"/y", "/z", "/z", " "},
	}
	c.Normalize()
	if len(c.Repos) != 2 || c.Repos[0].Path != "/x" || c.Repos[1].Path != "/y" {
		t.Fatalf("repos: %+v", c.Repos)
	}
	if len(c.Removed) != 1 || c.Removed[0] != "/z" {
		t.Fatalf("a path still followed is not also removed: %+v", c.Removed)
	}
}

func sampleCache() Cache {
	repo := Repo{
		ID: "/r/.git", Path: "/r",
		Worktrees: []Worktree{
			{Path: "/r", Branch: "main", Main: true, Status: Status{Changed: 2, Stamp: Stamp{At: 50}}},
			{Path: "/r wt/with space", Branch: "fix_1234567", Locked: true},
		},
		Branches: []Branch{
			{Name: "main", Commit: 300, Upstream: "origin/main"},
			{Name: "fix_1234567", Commit: 200, Upstream: "origin/main"},
			{Name: "old", Commit: 10, Upstream: "origin/gone", Gone: true},
		},
		Meta: Stamp{At: 60},
	}
	repo.Link()
	return Cache{SavedAt: 70, Repos: []Repo{repo}}
}

func TestCacheRoundTripKeepsDataAndRelinks(t *testing.T) {
	store := NewStore(t.TempDir())
	if err := store.SaveCache(sampleCache()); err != nil {
		t.Fatal(err)
	}
	got := store.LoadCache()
	if len(got.Repos) != 1 {
		t.Fatalf("repos: %d", len(got.Repos))
	}
	repo := got.Repos[0]
	if repo.Worktrees[1].Path != "/r wt/with space" || !repo.Worktrees[1].Locked {
		t.Fatalf("worktree lost: %+v", repo.Worktrees[1])
	}
	if repo.Worktrees[0].Status.Changed != 2 || repo.Worktrees[0].Status.At != 50 {
		t.Fatalf("status lost: %+v", repo.Worktrees[0].Status)
	}
	if repo.Branches[1].WT != 1 || repo.Branches[2].WT != -1 {
		t.Fatalf("branches are not linked after loading: %+v", repo.Branches)
	}
	if repo.Worktrees[1].Commit != 200 {
		t.Fatalf("worktree commit time not derived: %d", repo.Worktrees[1].Commit)
	}
}

func TestRefreshingFlagIsNeverSaved(t *testing.T) {
	store := NewStore(t.TempDir())
	cache := sampleCache()
	cache.Repos[0].Meta.Refreshing = true
	if err := store.SaveCache(cache); err != nil {
		t.Fatal(err)
	}
	if store.LoadCache().Repos[0].Meta.Refreshing {
		t.Fatal("a runtime flag came back from disk")
	}
}

func TestDamagedOrOutdatedCacheIsEmptyAndConfigSurvives(t *testing.T) {
	dir := t.TempDir()
	store := NewStore(dir)
	var config Config
	config.Repos = []RepoConfig{{Path: "/keep", Favorite: true}}
	if err := store.SaveConfig(config); err != nil {
		t.Fatal(err)
	}
	if err := store.SaveCache(sampleCache()); err != nil {
		t.Fatal(err)
	}
	cachePath := filepath.Join(dir, dirName, cacheFile)

	if err := os.WriteFile(cachePath, []byte("{not json"), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := store.LoadCache(); len(got.Repos) != 0 || got.Version != FormatVersion {
		t.Fatalf("damaged cache must read as empty: %+v", got)
	}
	if err := os.WriteFile(cachePath, []byte(`{"version":99,"repos":[{"id":"x","p":"x"}]}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := store.LoadCache(); len(got.Repos) != 0 {
		t.Fatalf("a cache from another format version must be dropped: %+v", got)
	}
	if got := store.LoadConfig(); len(got.Repos) != 1 || !got.Repos[0].Favorite {
		t.Fatalf("the config must survive a bad cache: %+v", got)
	}

	if err := store.SaveCache(sampleCache()); err != nil {
		t.Fatal(err)
	}
	if err := store.ResetCache(); err != nil {
		t.Fatal(err)
	}
	if err := store.ResetCache(); err != nil {
		t.Fatalf("resetting a missing cache is not an error: %v", err)
	}
	if got := store.LoadCache(); len(got.Repos) != 0 {
		t.Fatal("reset cache should be empty")
	}
	if got := store.LoadConfig(); len(got.Repos) != 1 {
		t.Fatal("reset must keep the config")
	}
}

func TestWritesAreAtomicAndLeaveNoTempFiles(t *testing.T) {
	dir := t.TempDir()
	store := NewStore(dir)
	for i := 0; i < 5; i++ {
		if err := store.SaveCache(sampleCache()); err != nil {
			t.Fatal(err)
		}
		if err := store.SaveConfig(Config{Repos: []RepoConfig{{Path: "/p"}}}); err != nil {
			t.Fatal(err)
		}
	}
	entries, err := os.ReadDir(filepath.Join(dir, dirName))
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if strings.HasSuffix(e.Name(), ".tmp") {
			t.Fatalf("temporary file left behind: %s", e.Name())
		}
	}
	if len(entries) != 2 {
		t.Fatalf("expected the two files only, got %d", len(entries))
	}
}

func TestStoreWithoutDirectoryKeepsNothing(t *testing.T) {
	store := NewStore("")
	if err := store.SaveConfig(Config{}); err != nil {
		t.Fatal(err)
	}
	if err := store.SaveCache(sampleCache()); err != nil {
		t.Fatal(err)
	}
	if len(store.LoadCache().Repos) != 0 || len(store.LoadConfig().Repos) != 0 {
		t.Fatal("a store without a directory must stay empty")
	}
}

func TestLinkSharesUpstreamStrings(t *testing.T) {
	repo := Repo{
		Worktrees: []Worktree{{Path: "/r", Branch: "a"}},
		Branches: []Branch{
			{Name: "a", Upstream: strings.Clone("origin/main")},
			{Name: "b", Upstream: strings.Clone("origin/main")},
		},
	}
	repo.Link()
	if repo.Branches[0].WT != 0 || repo.Branches[1].WT != -1 {
		t.Fatalf("link: %+v", repo.Branches)
	}
	if unsafeStringData(repo.Branches[0].Upstream) != unsafeStringData(repo.Branches[1].Upstream) {
		t.Fatal("equal upstream names should share one allocation")
	}
}

func TestNicknamesAreUniqueIgnoringCaseAndSurviveAMerge(t *testing.T) {
	c := Config{Repos: []RepoConfig{{Path: "/w/a"}, {Path: "/w/b"}}}
	if err := c.SetNick("/w/a", "  Billing "); err != nil {
		t.Fatal(err)
	}
	if err := c.SetNick("/w/b", "billing"); err != ErrNickTaken {
		t.Fatalf("a repeated nickname was accepted: %v", err)
	}
	if err := c.SetNick("/w/a", "billing"); err != nil {
		t.Fatalf("a repository keeps its own nickname: %v", err)
	}
	if err := c.SetNick("/w/b", ""); err != nil {
		t.Fatal(err)
	}
	if got := Merge(c, nil)[0].Nick; got != "billing" {
		t.Fatalf("merged nick %q", got)
	}
}

func TestConfigAddPaths(t *testing.T) {
	root := CleanPath(t.TempDir())
	a, b, c := filepath.Join(root, "a"), filepath.Join(root, "b"), filepath.Join(root, "c")
	cfg := Config{Repos: []RepoConfig{{Path: a, Nick: "alpha"}}, Removed: []string{b, c}}
	added := cfg.AddPaths([]string{"", a, b, b + "/.", a})
	if len(added) != 1 || added[0].Path != b || len(cfg.Repos) != 2 || cfg.Repos[0].Nick != "alpha" || len(cfg.Removed) != 1 || cfg.Removed[0] != c {
		t.Fatalf("added %v config %+v", added, cfg)
	}
}

func TestConfigRemovePaths(t *testing.T) {
	cfg := Config{Repos: []RepoConfig{{Path: "a"}, {Path: "b", Favorite: true}, {Path: "c"}}, Removed: []string{"d"}}
	removed := cfg.RemovePaths(map[string]bool{"a": true, "c": true, "missing": true})
	if strings.Join(removed, ",") != "a,c" || strings.Join(cfg.Removed, ",") != "d,a,c" || len(cfg.Repos) != 1 || !cfg.Repos[0].Favorite {
		t.Fatalf("removed %v config %+v", removed, cfg)
	}
}
