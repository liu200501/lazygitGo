package app

import (
	"fmt"
	"slices"
	"testing"
)

func TestHiddenLargeTabReleasesItsFilesAndReadsThemAgain(t *testing.T) {
	var release []func()
	old := scheduleCodeRelease
	scheduleCodeRelease = func(run func()) { release = append(release, run) }
	defer func() { scheduleCodeRelease = old }()
	paths := make([]string, codeReleaseMinFiles)
	for i := range paths {
		paths[i] = fmt.Sprintf("f%06d", i)
	}
	a := newApp(fakeOpener{})
	a.state = stateReady
	a.snapshot.Root = t.TempDir()
	updates := newUpdates()
	a.update = updates.update
	defer a.repositoryWork.Cancel()
	load := func() {
		a.code.replaceFiles(slices.Clone(paths))
		a.code.filesLoaded = true
	}
	load()

	// A hidden tab gives its files up at once.
	a.hideCodeFiles()
	if a.code.files != nil || a.code.rows != nil || a.code.filesLoaded || len(release) != 0 {
		t.Fatalf("the hidden tab kept %d files and %d rows", len(a.code.files), len(a.code.rows))
	}
	a.showCodeFiles()
	if !a.code.filesLoading {
		t.Fatal("showing the tab did not read its files again")
	}
	updates.waitForUpdate(t)

	// A busy tab keeps them, and gives them up once the work is over.
	load()
	a.code.searchRunning = true
	a.hideCodeFiles()
	if len(a.code.files) != len(paths) || len(release) != 1 {
		t.Fatal("a searching tab gave up its files")
	}
	a.code.searchRunning = false
	go release[0]()
	updates.waitForUpdate(t)
	if a.code.files != nil {
		t.Fatal("the files were kept after the search ended")
	}
	a.showCodeFiles()
	updates.waitForUpdate(t)

	// Shown again before the retry: nothing is given away.
	load()
	a.code.searchRunning = true
	a.hideCodeFiles()
	a.showCodeFiles()
	a.code.searchRunning = false
	go release[1]()
	updates.waitForUpdate(t)
	if len(a.code.files) != len(paths) {
		t.Fatal("a tab shown again still gave up its files")
	}
}
