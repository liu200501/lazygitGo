package app

import (
	"slices"
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

func filteredStageFiles() []repository.File {
	return []repository.File{
		{Path: "pkg/file1.txt", Status: " M", Tracked: true, Unstaged: true},
		{Path: "pkg/file2.txt", Status: " M", Tracked: true, Unstaged: true},
		{Path: "pkg/file20.txt", Status: " M", Tracked: true, Unstaged: true},
		{Path: "pkg/other.txt", Status: "M ", Tracked: true, Staged: true},
		{Path: "pkg/file21.txt", Status: "M ", Tracked: true, Staged: true},
	}
}

// With a search in the box, the header actions reach the files it shows and no
// others: Stage All with "file2" typed must leave file1.txt unstaged.
func TestHeaderStageAllActsOnlyOnTheFilesTheSearchShows(t *testing.T) {
	h, calls := changesTestApp(t, filteredStageFiles())
	h.app.fileSearch = "file2"
	h.settle(t)
	if err := h.tester.Click("Stage matching changes"); err != nil {
		t.Fatal(err)
	}
	h.waitFor(t, "the shown files to be staged", func() bool { return calls.has("stage-files:pkg/file2.txt,pkg/file20.txt") })
	if calls.has("stage-all") {
		t.Fatalf("Stage All reached the hidden files: %v", calls.all())
	}
	h.settle(t)
	if err := h.tester.Click("Unstage matching changes"); err != nil {
		t.Fatal(err)
	}
	h.waitFor(t, "the shown staged file to be unstaged", func() bool { return calls.has("unstage-files:pkg/file21.txt") })
	if calls.has("unstage-all") {
		t.Fatalf("Unstage All reached the hidden files: %v", calls.all())
	}
}

// Without a search or a filter the actions are Stage All and Unstage All, as
// before.
func TestHeaderStageAllWithoutAFilterStagesEverything(t *testing.T) {
	h, calls := changesTestApp(t, filteredStageFiles())
	if err := h.tester.Click("Stage all changes"); err != nil {
		t.Fatal(err)
	}
	h.waitFor(t, "stage all", func() bool { return calls.has("stage-all") })
	if slices.ContainsFunc(calls.all(), func(call string) bool { return len(call) > 12 && call[:12] == "stage-files:" }) {
		t.Fatalf("an unfiltered Stage All named files: %v", calls.all())
	}
}

// The "a" key follows the same rule, and decides between staging and
// unstaging by what the list shows.
func TestStageAllKeyActsOnlyOnTheFilesTheSearchShows(t *testing.T) {
	h, calls := changesTestApp(t, filteredStageFiles())
	h.app.fileSearch = "file1"
	h.settle(t)
	if err := h.tester.Click("pkg/file1.txt"); err != nil {
		t.Fatal(err)
	}
	h.settle(t)
	// "file1" shows file1.txt unstaged and nothing staged: the key stages.
	h.press(t, ui.KeyA)
	h.waitFor(t, "the shown file to be staged", func() bool { return calls.has("stage-files:pkg/file1.txt") })
	if calls.has("unstage-all") || calls.has("stage-all") {
		t.Fatalf("the key reached the hidden files: %v", calls.all())
	}
}
