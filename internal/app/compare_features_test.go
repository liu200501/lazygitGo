package app

import (
	"context"
	"strings"
	"testing"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
	"github.com/egoist/mygo/ui"
)

type compareFeaturesSession struct {
	compareSidesSession
	reviewed map[string]bool
	picked   map[string]bool
}

func (s *compareFeaturesSession) WorktreeStateCommit(context.Context, string) (string, error) {
	return "state", nil
}

func (s *compareFeaturesSession) PinRevisions(_ context.Context, from, to string) (string, string, error) {
	return "pin-" + from, "pin-" + to, nil
}

func (s *compareFeaturesSession) ComparedReviewed(context.Context, string, string) (map[string]bool, error) {
	found := map[string]bool{}
	for path := range s.reviewed {
		found[path] = true
	}
	return found, nil
}

func (s *compareFeaturesSession) SetComparedReviewed(_ context.Context, _, _, path string, reviewed bool) error {
	s.calls.record("compare-reviewed:" + path)
	return nil
}

func (s *compareFeaturesSession) EquivalentCommits(context.Context, string, string) (map[string]bool, error) {
	return s.picked, nil
}

func (s *compareFeaturesSession) MoreCompareCommits(_ context.Context, exclude, include string, skip int) ([]repository.Commit, bool, error) {
	s.calls.record("compare-more:" + exclude + ":" + include)
	return []repository.Commit{{Hash: "a0", ShortHash: "a0", Subject: "oldest"}}, false, nil
}

func (s *compareFeaturesSession) SearchCompareCommits(_ context.Context, exclude, include string, filter repository.CommitFilter, skip int) ([]repository.Commit, bool, error) {
	s.calls.record("compare-search:" + exclude + ":" + include + ":" + filter.Path)
	if include == "pin-main" {
		return []repository.Commit{{Hash: "b1", ShortHash: "b1", Subject: "other"}}, false, nil
	}
	if skip > 0 {
		return []repository.Commit{{Hash: "a0", ShortHash: "a0", Subject: "oldest"}}, false, nil
	}
	return []repository.Commit{{Hash: "a1", ShortHash: "a1", Subject: "first change"}}, true, nil
}

func compareFeaturesApp(t *testing.T, to string) (*harness, *callRecorder) {
	t.Helper()
	h, calls := menuTestAppWithCalls(t)
	h.app.session = &compareFeaturesSession{
		compareSidesSession: compareSidesSession{
			fakeSession: fakeSession{snapshot: h.app.snapshot, calls: calls},
			comparison: repository.CommitComparison{
				MergeBase: "base",
				Ahead: []repository.Commit{{Hash: "a2", ShortHash: "a2", Subject: "second change"},
					{Hash: "a1", ShortHash: "a1", Subject: "first change"}},
				AheadMore: true,
				Behind:    []repository.Commit{{Hash: "b1", ShortHash: "b1", Subject: "other"}},
			},
		},
		reviewed: map[string]bool{"compare-one.txt": true},
		picked:   map[string]bool{"a2": true, "b1": true},
	}
	h.press(t, ui.KeyW)
	h.app.compare.from, h.app.compare.to = "main", to
	h.app.beginCompare()
	h.waitFor(t, "the comparison and its marks", func() bool {
		return len(h.app.compare.files) == 2 && h.app.compare.reviewed != nil && len(h.app.compare.commits.equivalent) == 2
	})
	h.refresh()
	return h, calls
}

func TestCompareCommitsSearchHidePickedAndLoadMore(t *testing.T) {
	h, calls := compareFeaturesApp(t, "feature")
	a := h.app
	if !h.tester.HasText("Only in feature · 1+ (+1 picked)") || !h.tester.HasText("Picked") {
		t.Errorf("picked commits are not told apart: %q", h.texts())
	}
	a.compare.commits.selected = 1
	a.compare.commitSearch = "FIRST"
	h.refresh()
	if shown := a.compareCommitsShown(); len(shown) != 1 || shown[0].Hash != "a1" || a.compare.commits.selected != 0 {
		t.Errorf("the search shows %v, row %d", shown, a.compare.commits.selected)
	}
	a.compare.commitSearch = ""
	h.refresh()
	if commit, _ := a.compareCommitsSelected(); commit.Hash != "a1" {
		t.Errorf("clearing the search chose %q, want a1 still", commit.Hash)
	}
	a.compare.commits.hideEquivalent = true
	if shown := a.compareCommitsShown(); len(shown) != 1 || shown[0].Hash != "a1" {
		t.Errorf("hiding the picked commits shows %v", shown)
	}
	a.compare.commits.hideEquivalent = false
	h.refresh()
	if err := h.tester.Click("Load more"); err != nil {
		t.Fatal(err)
	}
	h.waitFor(t, "the next commits", func() bool { return len(a.compareCommitsShown()) == 3 })
	if a.compareCommitsMore() || !calls.has("compare-more:pin-main:pin-feature") {
		t.Errorf("more %v, calls %q", a.compareCommitsMore(), calls.all())
	}
}

func TestCompareCommitsTakeTheFilterDialog(t *testing.T) {
	h, calls := compareFeaturesApp(t, "feature")
	a := h.app
	hashes := func() string {
		var found []string
		for _, commit := range a.compareCommitsShown() {
			found = append(found, commit.Hash)
		}
		return strings.Join(found, " ")
	}
	if err := h.tester.Click("Filter commits"); err != nil {
		t.Fatal(err)
	}
	h.refresh()
	if !a.filterOpen || a.filterTarget != sectionCompare || h.tester.HasText("Only on one side") {
		t.Fatalf("open %v for %d: %q", a.filterOpen, a.filterTarget, h.texts())
	}
	a.commitFilterDraft().Path = "src/a.go"
	a.applyCommitFilter()
	h.waitFor(t, "the matches", func() bool { return hashes() == "a1" })
	h.refresh()
	if !calls.has("compare-search:pin-main:pin-feature:src/a.go") || !h.tester.HasText("src/a.go") || a.historyFilter.applied.Path != "" {
		t.Errorf("calls %q, texts %q", calls.all(), h.texts())
	}
	a.loadMoreCompareCommits()
	h.waitFor(t, "the next matches", func() bool { return hashes() == "a1 a0" })
	a.compare.tab = compareTabBehind
	a.chooseCompareTab()
	h.waitFor(t, "the other side's matches", func() bool { return hashes() == "b1" })
	if !calls.has("compare-search:pin-feature:pin-main:src/a.go") {
		t.Errorf("calls %q", calls.all())
	}
	a.compare.tab = compareTabAhead
	a.chooseCompareTab()
	h.waitFor(t, "the first side again", func() bool { return hashes() == "a1" })
	a.beginCompare()
	h.waitFor(t, "the same filter after a refresh", func() bool { return hashes() == "a1" })
	a.clearCommitFilter(sectionCompare)
	h.refresh()
	if commit, _ := a.compareCommitsSelected(); hashes() != "a2 a1" || commit.Hash != "a1" {
		t.Errorf("cleared: %q, chosen %q", hashes(), commit.Hash)
	}
}

func TestCompareFilesAreMarkedReviewed(t *testing.T) {
	h, calls := compareFeaturesApp(t, "feature")
	a := h.app
	a.compare.tab = compareTabFiles
	a.chooseCompareTab()
	h.refresh()
	if !h.tester.HasText("1/2 reviewed") {
		t.Fatalf("no review progress: %q", h.texts())
	}
	a.selectNextUnreviewedCompared()
	h.refresh()
	if a.compare.selected != 1 {
		t.Fatalf("the next unreviewed file is %d, want 1", a.compare.selected)
	}
	if err := h.tester.Click("Mark reviewed compare-two.txt"); err != nil {
		t.Fatal(err)
	}
	h.waitFor(t, "the mark", func() bool { return a.compare.reviewed["compare-two.txt"] })
	if !calls.has("compare-reviewed:compare-two.txt") || a.nextUnreviewedCompareRow() != -1 {
		t.Errorf("calls %q, next row %d", calls.all(), a.nextUnreviewedCompareRow())
	}
}

func TestCompareReadsTheWorkingTreeAsACommit(t *testing.T) {
	h, calls := compareFeaturesApp(t, compareWorkingTree)
	if !calls.has("compare-files:base:pin-state:false:3") {
		t.Errorf("the working tree's state was not compared: %q", calls.all())
	}
	if !h.tester.HasText("Shows what merging Working tree into main would bring in.") {
		t.Errorf("the working tree is not named: %q", h.texts())
	}
}

type compareImageSession struct{ fakeSession }

func (compareImageSession) CompareFiles(context.Context, string, string, repository.DiffOptions) ([]repository.CommitFile, error) {
	return []repository.CommitFile{{Path: "pic.png", Status: "M"}}, nil
}

func (compareImageSession) CompareFileDiff(context.Context, string, string, repository.CommitFile, repository.DiffOptions) (repository.Diff, error) {
	return repository.Diff{}, nil
}

func TestCompareShowsPictures(t *testing.T) {
	h, _ := menuTestAppWithCalls(t)
	h.app.session = compareImageSession{fakeSession{snapshot: h.app.snapshot,
		mediaPair: repository.MediaPair{New: repository.MediaBlob{Present: true, Data: []byte("no picture")}}}}
	h.press(t, ui.KeyW)
	h.app.beginCompare()
	h.waitFor(t, "the picture's sides", func() bool { return h.app.compare.diffMedia != nil })
	h.refresh()
	if !h.tester.HasText("Before") || !h.tester.HasText("After") || h.tester.HasText("No textual diff") {
		t.Errorf("the two sides are not shown: %q", h.texts())
	}
	if shown, ok := h.app.compareShownDiff(); !ok || shown.media == nil {
		t.Error("the whole-window view has no picture")
	}
}

func TestCompareRefChoicesRankRecentAndFindCommits(t *testing.T) {
	h := menuTestApp(t)
	a := h.app
	a.snapshot.Remotes = nil
	a.snapshot.Tags = nil
	a.snapshot.Branches = []repository.Branch{{Name: "a-fix"}, {Name: "prefix"}, {Name: "fix-later"}, {Name: "team/fix"}, {Name: "fix"}}
	a.snapshotSeq++
	if got := strings.Join(a.compareRefChoices("fix", true), " "); got != "fix team/fix fix-later a-fix prefix" {
		t.Errorf("ranked %q", got)
	}
	a.rememberCompareRefs("prefix", strings.Repeat("a", 40))
	a.rememberCompareRefs("HEAD", "gone")
	if got := a.compareRefChoices("", false); got[0] != "prefix" || got[1] != "HEAD" {
		t.Errorf("recent refs are not first, or a gone one is listed: %q", got)
	}
	a.snapshot.Commits = []repository.Commit{{Hash: "c0ffee00", ShortHash: "c0ffee", Subject: "Teach the parrot HEAD~9"}}
	if got, ok := a.compareBestChoice("the parrot"); !ok || got != "c0ffee00" {
		t.Errorf("a title chose %q", got)
	}
	if got, ok := a.compareBestChoice("HEAD~9"); ok {
		t.Errorf("a written revision became %q", got)
	}
}

func TestCompareStartsFromTheMainBranch(t *testing.T) {
	h := menuTestApp(t)
	a := h.app
	a.snapshot.Remotes = nil
	for _, test := range []struct {
		name, branch, want string
		branches           []repository.Branch
		remotes            []repository.Remote
	}{
		{"on a feature", "work", "main", []repository.Branch{{Name: "work", Head: true}, {Name: "main"}}, nil},
		{"on main", "main", "", []repository.Branch{{Name: "main", Head: true}, {Name: "work"}}, nil},
		{"no main branch", "work", "", []repository.Branch{{Name: "work", Head: true}}, nil},
		{"main only on the remote", "work", "origin/trunk", []repository.Branch{{Name: "work", Head: true}},
			[]repository.Remote{{Name: "origin", DefaultBranch: "trunk", Branches: []repository.RemoteBranch{{Name: "trunk", RemoteName: "origin"}}}}},
	} {
		a.snapshot.Branch, a.snapshot.Branches, a.snapshot.Remotes = test.branch, test.branches, test.remotes
		a.snapshotSeq++
		if got := a.compareDefaultBase(); got != test.want {
			t.Errorf("%s: starts from %q, want %q", test.name, got, test.want)
		}
	}
}
