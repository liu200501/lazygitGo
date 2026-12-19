package app

import (
	"strings"
	"testing"
	"time"
)

// A commit whose lines were not counted has an info badge beside its count; it
// offers to count them only when the commit has up to 5000 files.
func TestInfoBadgeOffersToCountALargeCommitsLinesOnlyUpToFiveThousandFiles(t *testing.T) {
	h, session := openHugeCommit(t, 1200, 1200)
	if _, found := h.tester.AccessNamed("Lines not counted"); !found {
		t.Fatalf("no info badge beside the file count: %q", h.texts())
	}
	// Pointing at the badge opens its explanation.
	if err := h.tester.Click("Lines not counted"); err != nil {
		t.Fatal(err)
	}
	h.waitFor(t, "the count of files", func() bool { return h.app.largeCommitFor(h.app.commitFilesHash).counted })
	h.refresh()
	if !h.tester.HasText("This commit changes 1200 files. The diff is too big to calculate, so their lines are not shown.") {
		t.Fatalf("the badge does not explain itself: %q", h.texts())
	}
	if err := h.tester.Click("Count the lines of all 1200 files"); err != nil {
		t.Fatalf("no button to count the lines: %v", err)
	}
	h.waitFor(t, "the lines counted", func() bool {
		return session.loadAll.Load() == 1 && !h.app.largeCommitFor(h.app.commitFilesHash).skipped
	})
	if len(h.app.commitFiles) != 1200 || h.app.commitFiles[0].LinesAdded != 2 {
		t.Fatalf("files=%d first=%+v", len(h.app.commitFiles), h.app.commitFiles[0])
	}
}

func TestNoButtonIsEverOfferedForMoreThanFiveThousandFiles(t *testing.T) {
	h, session := openHugeCommit(t, 100000, 600)
	if err := h.tester.Click("Lines not counted"); err != nil {
		t.Fatal(err)
	}
	h.waitFor(t, "the count of files", func() bool { return h.app.largeCommitFor(h.app.commitFilesHash).counted })
	h.refresh()
	if !h.tester.HasText("This commit changes 100000 files. The diff is too big to calculate, so their lines are not shown.") {
		t.Fatalf("the badge does not explain itself: %q", h.texts())
	}
	for _, text := range h.texts() {
		if strings.HasPrefix(text, "Count the lines of all") {
			t.Fatalf("a button was offered for a commit of 100000 files: %q", text)
		}
	}
	if session.loadAll.Load() != 0 {
		t.Fatal("the lines of a huge commit were loaded")
	}
}

// The list of a huge commit is shown whole and a frame of it stays quick.
func TestAHugeCommitsFileListIsWholeAndQuick(t *testing.T) {
	h, _ := openHugeCommit(t, 100000, 100000)
	if len(h.app.commitFiles) != 100000 {
		t.Fatalf("the list was cut to %d", len(h.app.commitFiles))
	}
	if !h.tester.HasText("100000") {
		t.Fatalf("the header does not count every file: %q", h.texts())
	}
	start := time.Now()
	for i := 0; i < 3; i++ {
		h.refresh()
	}
	// A frame takes about 0.1s here and several times that under the race detector
	// on a busy CI runner; building every row would take far longer than this.
	if per := time.Since(start) / 3; per > 5*time.Second {
		t.Fatalf("a frame of a 100000-file list takes %v", per)
	}
}

// Opening a file of a commit too big to count shows that file's lines on its
// row, and the commit keeps a running total of the files opened.
func TestOpeningFilesOfAHugeCommitCountsTheirLinesAndKeepsATotal(t *testing.T) {
	h, _ := openHugeCommit(t, 3000, 3)
	hash := h.app.commitFilesHash
	patch := "--- a/x\n+++ b/x\n@@ -1 +1,3 @@\n-a\n+b\n+c\n+d\n"
	h.app.noteFileLines(hash, &h.app.commitFiles, h.app.commitFiles[0].Path, patch)
	h.app.noteFileLines(hash, &h.app.commitFiles, h.app.commitFiles[1].Path, "@@ -1,2 +1 @@\n-a\n-b\n+c\n")
	// Opening the same file again does not count it twice.
	h.app.noteFileLines(hash, &h.app.commitFiles, h.app.commitFiles[0].Path, patch)
	state := h.app.largeCommitFor(hash)
	if state.opened != 2 || state.addedLines != 4 || state.deletedLines != 3 {
		t.Fatalf("opened=%d +%d −%d, want 2 files, +4 −3", state.opened, state.addedLines, state.deletedLines)
	}
	first := h.app.commitFiles[0]
	if first.LinesSkipped || first.LinesAdded != 3 || first.LinesDeleted != 1 {
		t.Fatalf("the opened file's row was not given its lines: %+v", first)
	}
	if !h.app.commitFiles[2].LinesSkipped {
		t.Fatal("a file that was not opened lost its not-counted mark")
	}
	h.refresh()
	h.refresh()
	if !h.tester.HasText("+4") || !h.tester.HasText("−3") {
		t.Fatalf("the running total is not shown beside the badge: %q", h.texts())
	}
	if _, found := h.tester.AccessNamed("Diff statistics for " + first.Path + ": 3 additions, 1 deletions"); !found {
		t.Fatalf("the opened file's row does not show its lines: %q", h.texts())
	}
	if _, found := h.tester.AccessNamed("Lines not counted"); !found {
		t.Fatal("the info badge went away while files are still uncounted")
	}
}
