package app

import (
	"context"
	"testing"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
	"github.com/egoist/mygo/ui"
)

// compareSidesSession has commits on both sides of a comparison and resolves
// refs to pins, as a Git session does.
type compareSidesSession struct {
	fakeSession
	comparison repository.CommitComparison
	pins       map[string]string
}

func (s *compareSidesSession) CompareCommits(context.Context, string, string, int) (repository.CommitComparison, error) {
	return s.comparison, nil
}

func (s *compareSidesSession) PinRevisions(_ context.Context, from, to string) (string, string, error) {
	return s.pins[from], s.pins[to], nil
}

func compareSidesApp(t *testing.T) (*harness, *callRecorder, *compareSidesSession) {
	t.Helper()
	h, calls := menuTestAppWithCalls(t)
	session := &compareSidesSession{
		fakeSession: fakeSession{snapshot: h.app.snapshot, calls: calls},
		comparison: repository.CommitComparison{
			Ahead:  []repository.Commit{{Hash: "a2", ShortHash: "a2", Subject: "second"}, {Hash: "a1", ShortHash: "a1", Subject: "first"}},
			Behind: []repository.Commit{{Hash: "b1", ShortHash: "b1", Subject: "other"}},
		},
		pins: map[string]string{"main": "pin-main", "feature": "pin-feature"},
	}
	h.app.session = session
	h.press(t, ui.KeyW)
	h.app.compare.from, h.app.compare.to = "main", "feature"
	h.app.beginCompare()
	h.waitFor(t, "the comparison", func() bool { return len(h.app.compare.files) == 2 && !h.app.compare.filesLoading })
	return h, calls, session
}

// An option change reads the same comparison again, so the tab and the chosen
// file stay, even when a second change replaces a read still in flight.
func TestCompareOptionChangeKeepsTheFileAndTab(t *testing.T) {
	h, calls, _ := compareSidesApp(t)
	a := h.app
	a.compare.tab = compareTabFiles
	a.chooseCompareTab()
	a.selectCompareSource(1)
	h.refresh()

	a.toggleDiffWhitespace()
	a.refreshAppliedCompare()
	h.waitFor(t, "the comparison again", func() bool { return len(a.compare.files) == 2 && a.compare.diffState != nil })
	if a.compare.tab != compareTabFiles || a.compare.selected != 1 {
		t.Errorf("tab %d, file %d; want the Files tab and the second file", a.compare.tab, a.compare.selected)
	}
	if !calls.has("compare-file-diff:pin-main:pin-feature:compare-two.txt:true:3") {
		t.Errorf("the chosen file was not read again: %q", calls.all())
	}

	// Other refs are another comparison: it starts at its own beginning.
	a.swapCompare()
	h.waitFor(t, "the swapped comparison", func() bool { return len(a.compare.files) == 2 && !a.compare.filesLoading })
	if a.compare.tab != compareTabAhead || a.compare.selected != 0 {
		t.Errorf("tab %d, file %d after swapping; want the first of each", a.compare.tab, a.compare.selected)
	}
}

func TestCompareRefreshKeepsTheChosenCommit(t *testing.T) {
	h, _, session := compareSidesApp(t)
	a := h.app
	a.compare.commits.selected = 1
	session.comparison.Ahead = append([]repository.Commit{{Hash: "a3", ShortHash: "a3", Subject: "third"}}, session.comparison.Ahead...)
	a.refreshAppliedCompare()
	h.waitFor(t, "the refreshed comparison", func() bool { return len(a.compare.commits.comparison.Ahead) == 3 })
	if commit, ok := a.compareCommitsSelected(); !ok || commit.Hash != "a1" {
		t.Errorf("chosen commit %q, want a1", commit.Hash)
	}
}

// The list and the diffs are read from the same commits, however the refs move
// in between; a refresh follows them.
func TestCompareReadsDiffsFromTheCommitsItListed(t *testing.T) {
	h, calls, session := compareSidesApp(t)
	a := h.app
	if !calls.has("compare-files:pin-main:pin-feature:false:3") {
		t.Fatalf("the files were not listed between the pinned commits: %q", calls.all())
	}
	session.pins = map[string]string{"main": "pin-main", "feature": "moved"}
	a.compare.tab = compareTabFiles
	a.chooseCompareTab()
	a.selectCompareSource(1)
	h.waitFor(t, "the diff", func() bool { return a.compare.diffState != nil })
	if !calls.has("compare-file-diff:pin-main:pin-feature:compare-two.txt:false:3") {
		t.Errorf("the diff followed the moved ref: %q", calls.all())
	}
	if shown, ok := a.compareShownDiff(); !ok || shown.subtitle != "main → feature" {
		t.Errorf("subtitle %q, want the refs' names", shown.subtitle)
	}
	a.refreshAppliedCompare()
	h.waitFor(t, "the moved ref", func() bool { return calls.has("compare-files:pin-main:moved:false:3") })
}

// Comparing from another page shows a diff, whatever the page was last used for.
func TestCompareFromElsewhereLeavesTheConflictsMode(t *testing.T) {
	h := menuTestApp(t)
	a := h.app
	starts := map[string]struct {
		run  func()
		mode compareMode
	}{
		"commit":   {func() { a.compareCommit(a.snapshot.Commits[0], false) }, compareModeExact},
		"branch":   {func() { a.compareBranchWithCurrent("feature") }, compareModeBranch},
		"worktree": {func() { a.compareSelectedWorktree() }, compareModeExact},
		"tag": {func() {
			a.runTagAction(repository.Tag{}, repository.TagDetails{HeadHash: "h", Commit: repository.Commit{Hash: "t"}}, tagActionCompare)
		}, compareModeExact},
	}
	a.snapshot.Worktrees = []repository.Worktree{{Name: "feature", Path: "/feature", Head: "abcd"}}
	a.selectedWorktreeRow, a.selectedWorktree = 0, 0
	for name, start := range starts {
		a.closeCompare()
		a.compare.mode = compareModeConflicts
		start.run()
		if a.compare.mode != start.mode || !a.compare.filesLoading {
			t.Errorf("%s: mode %d, loading %v; want mode %d being read", name, a.compare.mode, a.compare.filesLoading, start.mode)
		}
	}
}
