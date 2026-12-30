package app

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/FleetingEcho/flit"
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
	h.app.code.searchIndex.status = flit.StatusReady
	h.app.code.searchIndex.documents = 12
	h.refresh()
	if _, ok := h.tester.Find("Code search index is ready"); !ok {
		t.Fatal("an indexed repository does not say so")
	}
	h.app.code.searchIndex.status = flit.StatusUnavailable
	h.refresh()
	if _, ok := h.tester.Find("Code search index is too large"); !ok {
		t.Fatal("a too-large repository does not say so")
	}

	// Clicking while there is no index asks to build one.
	h.app.code.searchIndex.status = flit.StatusMissing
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
	a.code.searchIndex = codeSearchIndexState{status: flit.StatusChecking, busy: true, cancel: cancel}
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
	if _, found := h.tester.Find("Large folder, not indexed"); !found {
		t.Fatal("the truncated listing does not say it has no index")
	}
}

func TestCodeSearchIndexClickAsksThenStopsAndRestarts(t *testing.T) {
	if !flit.Supported() {
		t.Skip("Flit is unavailable on this platform")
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
	a.code.searchIndex = codeSearchIndexState{status: flit.StatusChecking, busy: true, cancel: cancel}
	a.setWorkspaceTab(sectionCode)
	h.refresh()
	if err := h.tester.Click("Building the code search index"); err != nil {
		t.Fatal(err)
	}
	h.refresh()
	if a.codeSearchIndexStopped() || ctx.Err() != nil || !h.tester.HasText("Stop indexing this repository?") {
		t.Fatal("a click stopped the build without asking")
	}
	if err := h.tester.Click("Stop"); err != nil {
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
	if err := h.tester.Click("Start"); err != nil {
		t.Fatal(err)
	}
	if a.codeSearchIndexStopped() {
		t.Fatal("confirming did not lift the stop")
	}
	h.waitFor(t, "the restarted index", func() bool { return a.codeSearchIndexDirectory() != "" })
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
	if !flit.Supported() {
		t.Skip("Flit is unavailable on this platform")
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
	a.code.searchIndex.status = flit.StatusReady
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
	a.code.searchIndex.status = flit.StatusReady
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

func TestReindexRemovesTheOldIndexAndBuildsAgain(t *testing.T) {
	h := menuTestApp(t)
	h.app.pathCache = t.TempDir()
	useRealCodeWorkspace(t, h, map[string]string{"a.txt": "needle\n"})
	a := h.app
	h.waitFor(t, "index", func() bool { return a.code.searchIndex.status == flit.StatusReady })
	defer a.resetCodeSearchIndex()
	directory := codeSearchIndexDirectory(a.pathCache, a.snapshot.Root)
	marker := filepath.Join(directory, "old-generation-marker")
	if err := os.WriteFile(marker, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	a.reindexCodeSearch()
	h.waitFor(t, "fresh index", func() bool {
		_, gone := os.Stat(marker)
		return os.IsNotExist(gone) && a.code.searchIndex.status == flit.StatusReady && a.code.searchIndex.built > 0
	})
}

func TestIndexingAnOversizedRepositoryAnywayLiftsItsLimitOnly(t *testing.T) {
	t.Cleanup(func() { setCodeSearchIndexLimitGiB(0) })
	h := menuTestApp(t)
	h.app.pathCache = t.TempDir()
	root := useRealCodeWorkspace(t, h, map[string]string{"a.txt": "needle\n"})
	resolved, err := flit.ResolveRoot(root)
	if err != nil {
		t.Fatal(err)
	}
	flit.SetSourceLimit(1)
	if got := flit.SourceLimitFor(resolved); got != 1 {
		t.Fatalf("limit before = %d", got)
	}
	h.app.indexOversizedRepository()
	if got := flit.SourceLimitFor(resolved); got <= 1<<40 {
		t.Fatalf("limit after = %d, want it lifted", got)
	}
	if got := flit.SourceLimitFor(resolved + "-other"); got != 1 {
		t.Fatalf("another repository's limit = %d, want unchanged", got)
	}
}

func TestAlreadyIndexedDialogListsTheFilesLeftOut(t *testing.T) {
	h := menuTestApp(t)
	h.app.code.smartSkips = []string{"third_party"}
	h.app.code.searchIndex.status = flit.StatusReady
	h.app.code.searchIndex.oversized = "data/huge.json (200 MiB)\nlogs/all.log (150 MiB)"
	h.app.showCodeSearchIndexReady()
	h.refresh()
	for _, want := range []string{"third_party", "data/huge.json (200 MiB)", "logs/all.log (150 MiB)"} {
		if !h.tester.HasText(want) {
			t.Fatalf("the dialog does not list %q: %q", want, h.texts())
		}
	}
}
