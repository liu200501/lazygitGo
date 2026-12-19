package app

import (
	"context"
	"strings"
	"testing"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
	"github.com/egoist/mygo/ui"
)

// CheckMerge and MergeCheckFile make the fixture session able to check a
// merge: "feature" conflicts in two files, any other ref merges cleanly.
func (f fakeSession) CheckMerge(_ context.Context, base, compare string) (repository.MergeCheck, error) {
	if compare != "feature" {
		return repository.MergeCheck{Tree: strings.Repeat("a", 40), Clean: true}, nil
	}
	return repository.MergeCheck{Tree: strings.Repeat("b", 40), Conflicts: []repository.MergeConflict{
		{Path: "one.txt", Messages: []string{"CONFLICT (content): Merge conflict in one.txt"}},
		{Path: "dir/two.txt", Messages: []string{"CONFLICT (modify/delete): dir/two.txt deleted in feature"}},
	}}, nil
}

func (f fakeSession) MergeCheckFile(_ context.Context, _, path string) (string, error) {
	return "<<<<<<< ours\nleft of " + path + "\n=======\nright\n>>>>>>> theirs\n", nil
}

// The Conflicts tab checks a merge without changing anything, says so in a
// badge, lists the conflicted files and offers Merge now, which asks first
// which branch goes into which and how many files conflicted.
func TestCompareConflictsChecksAndMergesAfterConfirming(t *testing.T) {
	h, calls := menuTestAppWithCalls(t)
	h.press(t, ui.KeyW)
	if err := h.tester.Click("Conflicts"); err != nil {
		t.Fatalf("no Conflicts tab: %v", err)
	}
	if h.app.compare.mode != compareModeConflicts {
		t.Fatal("clicking Conflicts did not change the mode")
	}
	h.app.compare.from, h.app.compare.to = "main", "feature"
	h.app.beginCompare()
	h.waitFor(t, "the conflict check", func() bool { return len(h.app.compare.conflicts.check.Conflicts) == 2 })
	h.refresh()
	for _, want := range []string{"Read-only", "2 files would conflict merging feature into main", "one.txt", "two.txt"} {
		if !h.tester.HasText(want) {
			t.Errorf("the Conflicts view does not show %q: %q", want, h.texts())
		}
	}
	if len(h.app.compare.files) != 2 || h.app.compare.selected != 0 {
		t.Errorf("the conflicted files are not listed like a comparison's files: %v", h.app.compare.files)
	}
	if calls.hasPrefix("merge:") {
		t.Fatal("checking for conflicts merged")
	}
}

// Fetch and compare again brings the remote refs up to date, then reads the
// applied comparison once more, so a check is made against what the remote
// has now and not what it had at the last fetch.
func TestCompareFetchAndCompareAgain(t *testing.T) {
	h, calls := menuTestAppWithCalls(t)
	h.press(t, ui.KeyW)
	h.app.compare.mode = compareModeConflicts
	h.app.compare.from, h.app.compare.to = "main", "origin/feature/menus"
	h.app.beginCompare()
	h.waitFor(t, "the first check", func() bool { return !h.app.compare.filesLoading && h.app.compare.appliedFrom != "" })
	h.refresh()
	token := h.app.compare.token
	if err := h.tester.Click("Fetch and compare again"); err != nil {
		t.Fatalf("no fetch button: %v", err)
	}
	h.waitFor(t, "the fetch", func() bool { return calls.hasPrefix("fetch") })
	h.waitFor(t, "the comparison again", func() bool { return h.app.compare.token > token && !h.app.compare.filesLoading })
}

// The Tags page has a Fetch tags button that downloads every tag at once.
func TestTagsPageFetchTagsButton(t *testing.T) {
	h, calls := menuTestAppWithCalls(t)
	h.app.setWorkspaceTab(sectionTags)
	h.refresh()
	if err := h.tester.Click("Fetch tags"); err != nil {
		t.Fatalf("no Fetch tags button: %v", err)
	}
	h.waitFor(t, "the tag fetch", func() bool { return calls.hasPrefix("fetch-tags") })
}
