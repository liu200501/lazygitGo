package app

import (
	"slices"
	"testing"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

// Verify against the commits themselves, independently of the lane algorithm.
// At each boundary the next row must receive exactly the edges that left it.
func checkGraphParents(t *testing.T, commits []repository.Commit, layout *graphLayoutData, filtered bool) {
	t.Helper()
	type edge struct{ child, parent string }
	at := commitIndex(commits)
	incoming := map[int]edge{}
	outgoing := map[int]edge{}
	for i, c := range commits {
		row := layout.row(commits, i)
		if row.hash != c.Hash || row.merge != (len(c.Parents) > 1) || row.pos != layout.dots[i].pos {
			t.Fatalf("row %d has the wrong dot for %s", i, c.Hash)
		}
		expected := map[string]int{}
		for _, parent := range c.Parents {
			if !filtered || at[parent] > i {
				expected[parent]++
			}
		}
		for _, p := range row.pipes {
			if p.from == graphStartHash || p.to == "" {
				continue
			}
			e := edge{p.from, p.to}
			if p.kind == graphPipeStarts {
				if p.from != c.Hash || p.fromPos != row.pos || expected[p.to] == 0 {
					t.Fatalf("row %d started an unexpected edge %+v", i, p)
				}
				expected[p.to]--
			} else {
				if incoming[p.fromPos] != e {
					t.Fatalf("row %d received %+v at lane %d, want %+v", i, e, p.fromPos, incoming[p.fromPos])
				}
				delete(incoming, p.fromPos)
			}
			if p.kind == graphPipeTerminates {
				if p.to != c.Hash || p.toPos != row.pos {
					t.Fatalf("row %d ended the wrong edge %+v", i, p)
				}
			} else {
				if other, exists := outgoing[p.toPos]; exists {
					t.Fatalf("row %d: %+v and %+v share lane %d", i, other, e, p.toPos)
				}
				outgoing[p.toPos] = e
			}
		}
		if len(incoming) > 0 {
			t.Fatalf("row %d lost edges %+v", i, incoming)
		}
		for parent, n := range expected {
			if n != 0 {
				t.Fatalf("row %d missed parent %s", i, parent)
			}
		}
		incoming, outgoing = outgoing, incoming
	}
	if filtered && len(incoming) > 0 {
		t.Fatalf("edges left the filtered list: %+v", incoming)
	}
}

func TestGraphFilteredParentsReconnectAndInvalidateOnReplacement(t *testing.T) {
	a := newApp(fakeOpener{})
	a.pathUserData = t.TempDir()
	a.graphFilter.applied = repository.CommitFilter{Query: "fix"}
	commits := []repository.Commit{
		{Hash: "merge", Parents: []string{"hidden", "side", "base"}},
		{Hash: "side", Parents: []string{"base"}},
		{Hash: "other", Parents: []string{"missing"}},
		{Hash: "base", Parents: []string{"older"}},
	}
	for _, page := range [][]repository.Commit{commits[:3], commits} {
		layout, _ := a.graphLayoutFor(page)
		checkGraphParents(t, page, layout, true)
	}
	if !slices.Equal(commits[0].Parents, []string{"hidden", "side", "base"}) {
		t.Fatal("graph edited real parents")
	}
	updated := slices.Clone(commits)
	updated[1] = repository.Commit{Hash: "hidden", Parents: []string{"base"}}
	a.publishCommitFilter(sectionGraph, "", 100, false, updated, nil)
	layout, _ := a.graphLayoutFor(updated)
	checkGraphParents(t, updated, layout, true)
	checkGraphParents(t, commits, newGraphLayout(commits), false)
}

func TestGraphTabSwitchRetainsResultsAndSelection(t *testing.T) {
	a, b := newApp(fakeOpener{}), newApp(fakeOpener{})
	a.pathUserData, b.pathUserData = t.TempDir(), t.TempDir()
	a.workspaceTab = sectionGraph
	a.graphFilter.applied = repository.CommitFilter{Branch: "main"}
	a.graphFilter.matches = []repository.Commit{{Hash: "tip", Parents: []string{"base"}}, {Hash: "base"}}
	a.historyFilter.matches = []repository.Commit{{Hash: "other"}}
	a.selectedCommit = 1
	layout, _ := a.graphLayoutFor(a.graphFilter.matches)
	layout.row(a.graphFilter.matches, 0)
	sh := &shell{invalidate: func() {}, tabs: []*tab{{app: a}, {app: b}}}
	sh.activate(1)
	if a.graphLayoutCache.layout != nil {
		t.Fatal("hidden tab kept its layout")
	}
	sh.activate(0)
	if a.selectedCommit != 1 || len(a.visibleCommits()) != 2 || a.visibleCommits()[1].Hash != "base" || len(a.historyFilter.matches) != 1 {
		t.Fatal("tab lost its selection or either list")
	}
	rebuilt, _ := a.graphLayoutFor(a.visibleCommits())
	checkGraphParents(t, a.visibleCommits(), rebuilt, false)
}

func TestLineHistorySelectionAndChangedTextFollowCommit(t *testing.T) {
	a := newApp(fakeOpener{})
	a.pathUserData = t.TempDir()
	change := repository.LineChange{Commit: repository.Commit{Hash: "selected"}, Patch: "--- a/name\n+++ b/name\n@@ -2,2 +2,2 @@ header\n unchanged\n-old value\n+New value"}
	a.lineHistory.changes = []repository.LineChange{change}
	a.lineHistory.diffHash = change.Commit.Hash
	a.showLineChanges(nil, []repository.LineChange{{Commit: repository.Commit{Hash: "writer"}}, change})
	if a.lineHistory.selected != 1 || a.lineHistory.diffHash != "selected" {
		t.Fatal("blame insertion changed the selected commit")
	}
	for needle, want := range map[string]bool{"unchanged": false, "header": false, "name": false, "old value": true, "new value": true} {
		if lineChangeMatches(change, needle) != want {
			t.Errorf("wrong result for %q", needle)
		}
	}
}

func TestLineHistoryDistinguishesBranchesAndAmbiguousFuzzyPaths(t *testing.T) {
	h, _ := guardedTestApp(t, nil)
	a := h.app
	a.snapshot.Branches = []repository.Branch{{Name: "origin/topic"}}
	a.snapshot.Remotes = []repository.Remote{{Name: "origin", Branches: []repository.RemoteBranch{{Name: "topic"}}}}
	branches := a.lineHistoryBranchChoices()
	if len(branches) != 3 || branches[1].branch != "refs/heads/origin/topic" || branches[2].branch != "refs/remotes/origin/topic" {
		t.Fatalf("branches: %+v", branches)
	}
	if got := a.filterBranchChoices("origin/topic", true); !slices.Equal(got, []string{"origin/topic", "refs/remotes/origin/topic"}) {
		t.Fatalf("graph branches: %q", got)
	}
	a.code.files, a.code.filesLoaded = []string{"pkg/a/upload.go", "pkg/b/upload.go"}, true
	a.lineHistory = lineHistoryState{open: true, pathDraft: "pug", firstDraft: "2"}
	if len(a.lineHistoryFileChoices()) != 2 {
		t.Fatal("fixture must match two paths")
	}
	a.searchLineHistory()
	if a.lineHistory.err == "" || a.lineHistory.loading {
		t.Fatal("an ambiguous path started reading one arbitrary file")
	}
}
