package app

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// The Code sidebar shows whether the repository is indexed, and a click on an
// unindexed one starts the index.
func TestCodeSearchIndexButtonShowsStateAndBuilds(t *testing.T) {
	requireCodeSearchIndex(t)
	h := menuTestApp(t)
	h.app.snapshot.Root = t.TempDir()
	h.app.setWorkspaceTab(sectionCode)
	h.app.pathCache = t.TempDir()
	h.tester.Resize(1100, 800)
	h.refresh()
	if _, ok := h.tester.Find("Code search is not indexed"); !ok {
		t.Fatal("an unindexed repository does not say so")
	}
	h.app.code.searchIndex.status = codeSearchIndexReady
	h.app.code.searchIndex.documents = 12
	h.refresh()
	if _, ok := h.tester.Find("Code search index is ready"); !ok {
		t.Fatal("an indexed repository does not say so")
	}
	h.app.code.searchIndex.status = codeSearchIndexUnavailable
	h.refresh()
	if _, ok := h.tester.Find("Code search index is too large"); !ok {
		t.Fatal("a too-large repository does not say so")
	}

	// Clicking while there is no index asks to build one.
	h.app.code.searchIndex.status = codeSearchIndexMissing
	h.app.code.filesLoaded = false
	h.app.startCodeSearchIndex()
	if !h.app.code.filesLoading && !h.app.code.filesLoaded {
		t.Fatal("starting the index did not read the file list first")
	}
}

func TestTruncatedPlainFolderSkipsCodeSearchIndex(t *testing.T) {
	h := menuTestApp(t)
	a := h.app
	a.session = nil
	a.snapshot.Root = t.TempDir()
	a.pathCache = t.TempDir()
	previous := listPlainCodeFiles
	t.Cleanup(func() { listPlainCodeFiles = previous })
	listPlainCodeFiles = func(string) (plainFileList, error) {
		return plainFileList{Paths: []string{"first.txt"}, Truncated: true}, nil
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	a.code.searchIndex = codeSearchIndexState{status: codeSearchIndexChecking, busy: true, cancel: cancel}
	a.setWorkspaceTab(sectionCode)
	a.ensureCodeFiles()
	h.waitFor(t, "the truncated file list", func() bool { return a.code.filesLoaded })
	a.startCodeSearchIndex()
	a.invalidateCodeSearchIndex()
	h.refresh()
	state := a.code.searchIndex
	if !a.code.filesTruncated || ctx.Err() == nil || state.busy || state.requested || state.rebuildScheduled || state.refreshScheduled {
		t.Fatalf("the truncated listing left indexing active: truncated=%v, state=%+v", a.code.filesTruncated, state)
	}
	if _, found := h.tester.Find("Building the code search index"); found {
		t.Fatal("the truncated listing still appears to be indexing")
	}
	if _, found := h.tester.Find("Code search index is not available"); !found {
		t.Fatal("the truncated listing does not say it has no index")
	}
}

func TestCodeSearchIndexClickAsksThenStopsAndRestarts(t *testing.T) {
	if !codeSearchIndexingSupported() {
		t.Skip("Zoekt is unavailable on this platform")
	}
	h := menuTestApp(t)
	a := h.app
	a.snapshot.Root = t.TempDir()
	a.pathCache = t.TempDir()
	if err := os.WriteFile(filepath.Join(a.snapshot.Root, "main.txt"), []byte("searchable content"), 0o600); err != nil {
		t.Fatal(err)
	}
	a.code.replaceFiles([]string{"main.txt"})
	a.code.filesLoaded = true
	t.Cleanup(a.resetCodeSearchIndex)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	a.code.searchIndex = codeSearchIndexState{status: codeSearchIndexChecking, busy: true, cancel: cancel}
	a.setWorkspaceTab(sectionCode)
	h.refresh()
	if err := h.tester.Click("Building the code search index"); err != nil {
		t.Fatal(err)
	}
	h.refresh()
	if a.codeSearchIndexStopped() || ctx.Err() != nil || !h.tester.HasText("Stop indexing this repository?") {
		t.Fatal("a click stopped the build without asking")
	}
	if err := h.tester.Click("Stop indexing"); err != nil {
		t.Fatal(err)
	}
	h.refresh()
	if !a.codeSearchIndexStopped() || ctx.Err() == nil {
		t.Fatal("confirming did not stop the index build")
	}
	a.resumeCodeSearchIndex()
	a.invalidateCodeSearchIndex()
	a.ensureCodeSearchIndex()
	if state := a.code.searchIndex; state.busy || state.refreshScheduled || state.rebuildScheduled {
		t.Fatalf("background refresh restarted a stopped index: %+v", state)
	}
	h.tester.Advance(time.Second)
	if err := h.tester.Click("Code search indexing is stopped"); err != nil {
		t.Fatal(err)
	}
	h.refresh()
	if !a.codeSearchIndexStopped() || !h.tester.HasText("Start indexing this repository?") {
		t.Fatal("a click started indexing without asking")
	}
	if err := h.tester.Click("Start indexing"); err != nil {
		t.Fatal(err)
	}
	if a.codeSearchIndexStopped() {
		t.Fatal("confirming did not lift the stop")
	}
	h.waitFor(t, "the restarted index", func() bool { return a.codeSearchIndexDirectory() != "" })
}

// A huge folder's first index waits for the user: the icon says it is stopped,
// and starting it by hand builds it.
func TestHugeFolderIsNotIndexedUnasked(t *testing.T) {
	requireCodeSearchIndex(t)
	previous := codeSearchIndexHugeBytes
	codeSearchIndexHugeBytes = 4
	t.Cleanup(func() { codeSearchIndexHugeBytes = previous })
	h := menuTestApp(t)
	a := h.app
	a.snapshot.Root = t.TempDir()
	a.pathCache = t.TempDir()
	if err := os.WriteFile(filepath.Join(a.snapshot.Root, "main.txt"), []byte("searchable content"), 0o600); err != nil {
		t.Fatal(err)
	}
	a.code.replaceFiles([]string{"main.txt"})
	a.code.filesLoaded = true
	t.Cleanup(a.resetCodeSearchIndex)
	a.setWorkspaceTab(sectionCode)
	h.refresh()
	h.waitFor(t, "the held index", a.codeSearchIndexStopped)
	h.refresh()
	if _, ok := h.tester.Find("Code search indexing is stopped"); !ok {
		t.Fatal("the icon does not say the folder is not being indexed")
	}
	a.startCodeSearchIndexAgain()
	h.waitFor(t, "the asked-for index", func() bool { return a.code.searchIndex.status == codeSearchIndexReady })
	if a.codeSearchIndexStopped() {
		t.Fatal("the index the user asked for was held again")
	}
}

// A large repository's first build says it may take a while and how to stop it,
// once.
func TestLargeRepositoryIndexNoticeIsShownOnce(t *testing.T) {
	h := menuTestApp(t)
	a := h.app
	a.snapshot.Root = t.TempDir()
	a.noticeHugeCodeSearchIndex(codeSearchIndexHugeFiles - 1)
	if len(a.pendingToasts) != 0 {
		t.Fatal("a small repository got the notice")
	}
	a.noticeHugeCodeSearchIndex(codeSearchIndexHugeFiles)
	a.noticeHugeCodeSearchIndex(codeSearchIndexHugeFiles)
	if len(a.pendingToasts) != 1 || a.pendingToasts[0].onAction == nil {
		t.Fatalf("toasts = %+v", a.pendingToasts)
	}
}

// Opening a repository does not read its files or start the search index: that
// waits until the user enters the Code page, so a codebase nobody searches is
// never indexed.
func TestOpeningARepositoryDoesNotStartTheSearchIndex(t *testing.T) {
	h := menuTestApp(t)
	a := h.app
	a.snapshot.Root = t.TempDir()
	a.code.filesLoaded, a.code.filesLoading = false, false
	a.code.searchIndexWanted = false
	h.refresh()
	h.tester.Advance(3 * time.Second)
	if a.code.filesLoading || a.code.filesLoaded || a.code.searchIndex.busy || a.code.searchIndex.requested {
		t.Fatalf("a repository nobody searched was prepared for indexing: loading %v, loaded %v, index %+v",
			a.code.filesLoading, a.code.filesLoaded, a.code.searchIndex)
	}
}

// The Code page, a code search and the index button each mark the index wanted.
func TestEnteringCodeOrSearchingWantsTheSearchIndex(t *testing.T) {
	h := menuTestApp(t)
	a := h.app
	a.code.searchIndexWanted = false
	a.beginCodeSearch()
	if !a.code.searchIndexWanted {
		t.Fatal("searching code did not ask for the index")
	}
	a.code.searchIndexWanted = false
	a.startCodeSearchIndex()
	if !a.code.searchIndexWanted {
		t.Fatal("the index button did not ask for the index")
	}
	a.code.searchIndexWanted = false
	a.setWorkspaceTab(sectionCode)
	h.refresh()
	if !a.code.searchIndexWanted {
		t.Fatal("entering the Code page did not ask for the index")
	}
}

// A stopped index has a Start indexing button on the Search tab, which asks
// before it starts anything.
func TestStoppedIndexOffersAStartButtonThatAsks(t *testing.T) {
	if !codeSearchIndexingSupported() {
		t.Skip("Zoekt is unavailable on this platform")
	}
	h := menuTestApp(t)
	a := h.app
	a.snapshot.Root = t.TempDir()
	a.pathCache = t.TempDir()
	a.code.replaceFiles([]string{"main.txt"})
	a.code.filesLoaded = true
	t.Cleanup(a.resetCodeSearchIndex)
	a.setWorkspaceTab(sectionCode)
	h.refresh()
	a.stopCodeSearchIndex()
	h.refresh()
	if h.tester.HasText("Indexing is stopped") {
		t.Fatal("the banner shows on the Files tab")
	}
	a.code.sidebar = codeSidebarSearch
	h.refresh()
	if !h.tester.HasText("Indexing is stopped") {
		t.Fatal("a stopped index has no banner on the Search tab")
	}
	if err := h.tester.Click("Start indexing"); err != nil {
		t.Fatal(err)
	}
	h.refresh()
	if !h.tester.HasText("Start indexing this repository?") || !a.codeSearchIndexStopped() {
		t.Fatal("the button did not ask first")
	}
}

// Clicking the icon of a repository that is already indexed starts nothing: it
// says so in a dialog with Cancel, OK and a close button.
func TestClickingTheReadyIndexIconOnlyShowsAStatement(t *testing.T) {
	requireCodeSearchIndex(t)
	h := menuTestApp(t)
	a := h.app
	a.snapshot.Root = t.TempDir()
	a.pathCache = t.TempDir()
	a.setWorkspaceTab(sectionCode)
	a.code.searchIndex.status = codeSearchIndexReady
	a.code.searchIndex.documents = 12
	h.refresh()
	requestedBefore, busyBefore := a.code.searchIndex.requested, a.code.searchIndex.busy
	if err := h.tester.Click("Code search index is ready"); err != nil {
		t.Fatal(err)
	}
	h.refresh()
	if !h.tester.HasText("This repository is already indexed") || h.tester.HasText("Cancel") || !h.tester.HasText("Close") {
		t.Fatalf("no statement dialog: %q", h.texts())
	}
	if a.code.searchIndex.busy != busyBefore || a.code.searchIndex.requested != requestedBefore {
		t.Fatal("the click started a build")
	}
	if err := h.tester.Click("OK"); err != nil {
		t.Fatal(err)
	}
	h.refresh()
	if h.tester.HasText("This repository is already indexed") {
		t.Fatal("OK did not close the dialog")
	}
}

// Switching back to a tab revalidates its index quietly: an index that was
// ready keeps saying so instead of showing the build animation again.
func TestRevalidatingAReadyIndexIsNotShownAsBuilding(t *testing.T) {
	requireCodeSearchIndex(t)
	h := menuTestApp(t)
	a := h.app
	a.snapshot.Root = t.TempDir()
	a.pathCache = t.TempDir()
	a.setWorkspaceTab(sectionCode)
	a.code.searchIndex.status = codeSearchIndexReady
	a.code.searchIndex.documents = 12
	a.code.searchIndex.busy = true
	h.refresh()
	if _, ok := h.tester.Find("Code search index is ready"); !ok {
		t.Fatal("a ready index being checked is shown as building")
	}
	if _, ok := h.tester.Find("Building the code search index"); ok {
		t.Fatal("the build animation shows for a check")
	}
}
