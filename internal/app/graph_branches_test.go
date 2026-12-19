package app

import (
	"slices"
	"testing"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

func TestBranchesHoldingACommit(t *testing.T) {
	commit := func(hash string, parents []string, refs ...repository.CommitRef) repository.Commit {
		return repository.Commit{Hash: hash, Parents: parents, Marks: &repository.CommitMarks{Refs: refs}}
	}
	branch := func(name string) repository.CommitRef {
		return repository.CommitRef{Name: name, Kind: repository.CommitRefBranch}
	}
	remote := func(name string) repository.CommitRef {
		return repository.CommitRef{Name: name, Kind: repository.CommitRefRemote}
	}
	// main merged topic; old grew from main before that and kept going.
	commits := []repository.Commit{
		commit("merge", []string{"m2", "t2"}, branch("main"), remote("origin/main"), remote("origin/HEAD")),
		commit("o1", []string{"m1"}, branch("old"), repository.CommitRef{Name: "v1", Kind: repository.CommitRefTag}),
		commit("t2", []string{"t1"}, remote("origin/topic")),
		commit("t1", []string{"m1"}),
		commit("m2", []string{"m1"}),
		commit("m1", []string{"m0"}),
		commit("m0", nil),
	}
	for hash, want := range map[string][]string{
		"merge": {"main"},
		// Made on the topic branch, then merged.
		"t1": {"origin/topic", "main"},
		// Every branch grew from it: main first.
		"m1":      {"main", "old", "origin/topic"},
		"o1":      {"old"},
		"missing": nil,
	} {
		var got []string
		for _, ref := range branchesHolding(commits, hash) {
			got = append(got, ref.Name)
		}
		if !slices.Equal(got, want) {
			t.Errorf("branches holding %s = %q, want %q", hash, got, want)
		}
	}
}

func TestHighlightingShowsTheCommitsBranches(t *testing.T) {
	h, _ := historyHarness(t)
	h.app.workspaceTab = sectionGraph
	h.app.graphFilter.applied, h.app.graphFilter.defaulted = repository.CommitFilter{}, false
	h.app.snapshot.Commits = traceHistory()
	h.app.snapshotSeq++
	h.app.graphTrace.hash = "t1"
	for range 4 {
		h.refresh()
	}
	want := branchesHolding(h.app.visibleCommits(), "t1")
	if len(want) == 0 {
		t.Fatal("the fixture names no branch for t1")
	}
	if !h.tester.HasText("On branch") || !h.tester.HasText(want[0].Name) {
		t.Fatalf("the highlighted commit's branch %q is not shown: %q", want[0].Name, h.texts())
	}
}
