package workbench

import "testing"

func TestMergeFollowsConfigOrderAndAddsPlaceholders(t *testing.T) {
	cfg := Config{Repos: []RepoConfig{{Path: "/b", Name: "Bee"}, {Path: "/new"}, {Path: "/a"}}}
	cached := []Repo{
		{ID: "/a/.git", Path: "/a", Worktrees: []Worktree{{Path: "/a", Branch: "main", Main: true}},
			Branches: []Branch{{Name: "main"}}},
		{ID: "/b/.git", Path: "/b"},
		{ID: "/gone/.git", Path: "/gone"},
	}
	got := Merge(cfg, cached)
	if len(got) != 3 || got[0].Path != "/b" || got[1].Path != "/new" || got[2].Path != "/a" {
		t.Fatalf("order or membership: %+v", got)
	}
	if got[0].Name != "Bee" || got[0].DisplayName() != "Bee" {
		t.Fatalf("the user's name must win: %+v", got[0])
	}
	if got[1].ID != "/new" || got[1].Meta.State(100, 60) != StateUnknown {
		t.Fatalf("a repository not cached yet is a placeholder: %+v", got[1])
	}
	if got[2].Branches[0].WT != 0 {
		t.Fatalf("merged repositories are linked: %+v", got[2].Branches)
	}
}

func TestUniqueKeepsTheFirstOfEachIdentityAndTheSliceWhenNothingRepeats(t *testing.T) {
	same := []Repo{{ID: "x", Path: "/x"}, {ID: "y", Path: "/y"}}
	if got := Unique(same); &got[0] != &same[0] {
		t.Fatal("with no repeats the original slice must be returned")
	}
	dup := []Repo{{ID: "x", Path: "/x"}, {ID: "y", Path: "/y"}, {ID: "x", Path: "/x-linked"}}
	got := Unique(dup)
	if len(got) != 2 || got[0].Path != "/x" || got[1].Path != "/y" {
		t.Fatalf("got %+v", got)
	}
}

func TestCloneReposIsIndependent(t *testing.T) {
	orig := []Repo{{ID: "x", Worktrees: []Worktree{{Path: "/x"}}, Branches: []Branch{{Name: "main"}}}}
	cp := CloneRepos(orig)
	cp[0].Worktrees[0].Path = "/changed"
	cp[0].Branches[0].Name = "changed"
	if orig[0].Worktrees[0].Path != "/x" || orig[0].Branches[0].Name != "main" {
		t.Fatal("a clone shares its slices with the original")
	}
}
