package app

import (
	"slices"
	"testing"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

func localBranchNames(a *app) []string {
	var names []string
	for _, source := range a.branchLists().locals {
		names = append(names, a.snapshot.Branches[source].Name)
	}
	return names
}

func TestBranchSortOrdersOnceAndStaysStable(t *testing.T) {
	h := branchPageHarness(t)
	h.app.snapshot.Branches = []repository.Branch{{Name: "main", Head: true}, {Name: "Zeta"}, {Name: "alpha"}, {Name: "beta"}}
	h.app.snapshotSeq++
	h.app.branchRowsVersion++
	if got, want := localBranchNames(h.app), []string{"main", "Zeta", "alpha", "beta"}; !slices.Equal(got, want) {
		t.Fatalf("default order = %v, want Git's %v", got, want)
	}

	h.app.setBranchSort(branchSortName)
	if got, want := localBranchNames(h.app), []string{"alpha", "beta", "main", "Zeta"}; !slices.Equal(got, want) {
		t.Fatalf("name order = %v, want %v", got, want)
	}
	if h.app.settings.BranchSort != branchSortName {
		t.Fatal("the order was not kept in the settings")
	}

	// A frame that changes nothing reuses the sorted rows instead of sorting again.
	first := &h.app.branchLists().locals[0]
	h.refresh()
	if &h.app.branchLists().locals[0] != first {
		t.Fatal("an idle frame rebuilt the branch rows")
	}

	h.app.setBranchSort(branchSortGit)
	if got, want := localBranchNames(h.app), []string{"main", "Zeta", "alpha", "beta"}; !slices.Equal(got, want) {
		t.Fatalf("back to default = %v, want %v", got, want)
	}
}

func TestBranchSortByLastCommitUsesTipsAndTiesKeepGitOrder(t *testing.T) {
	h := branchPageHarness(t)
	h.app.snapshot.Branches = []repository.Branch{{Name: "main", Head: true}, {Name: "old"}, {Name: "new"}, {Name: "same-a"}, {Name: "same-b"}}
	h.app.snapshotSeq++
	h.app.setBranchSort(branchSortRecent)
	// Until the tips arrive the order is Git's.
	h.app.branchTips = nil
	h.app.branchRowsVersion++
	if got := localBranchNames(h.app); !slices.Equal(got, []string{"main", "old", "new", "same-a", "same-b"}) {
		t.Fatalf("order before the tips = %v", got)
	}
	h.app.branchTips = map[string]repository.BranchTip{
		"main": {Unix: 200}, "old": {Unix: 100}, "new": {Unix: 300}, "same-a": {Unix: 100}, "same-b": {Unix: 100},
	}
	h.app.branchRowsVersion++
	if got, want := localBranchNames(h.app), []string{"new", "main", "old", "same-a", "same-b"}; !slices.Equal(got, want) {
		t.Fatalf("recent order = %v, want %v", got, want)
	}
}

func BenchmarkBranchSortRebuild(b *testing.B) {
	a := newApp(fakeOpener{})
	for i := range 20_000 {
		a.snapshot.Branches = append(a.snapshot.Branches, repository.Branch{Name: "feature/" + string(rune('a'+i%26)) + "-" + itoa(i)})
	}
	a.settings.BranchSort = branchSortName
	b.ReportAllocs()
	for b.Loop() {
		a.branchRowsVersion++
		_ = a.branchLists()
	}
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var digits []byte
	for ; n > 0; n /= 10 {
		digits = append([]byte{byte('0' + n%10)}, digits...)
	}
	return string(digits)
}
