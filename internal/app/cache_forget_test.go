package app

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func writeForgetFixture(t *testing.T, root, path string) string {
	t.Helper()
	dir := filepath.Join(root, "data", workspaceDataDirName, workspaceDataKeysFor(path)[0])
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "x.json"), []byte("{}"), 0o644); err != nil {
		t.Fatal(err)
	}
	return dir
}

func exists(path string) bool { _, err := os.Stat(path); return err == nil }

// Everything kept for a repository goes when it leaves the recent list.
func TestForgettingARepositoryRemovesItsSavedData(t *testing.T) {
	syncCacheCleanup(t)
	s, _, a := readyPaletteShell(t)
	root := t.TempDir()
	a.pathCache, a.pathUserData = filepath.Join(root, "cache"), filepath.Join(root, "data")
	s.pathCache, s.pathUserData = a.pathCache, a.pathUserData
	a.forgetRepositoryRecords = s.forgetRepositoryRecords
	gone, kept := filepath.Join(root, "gone"), filepath.Join(root, "kept")
	goneWorkspace := writeForgetFixture(t, root, gone)
	keptWorkspace := writeForgetFixture(t, root, kept)
	a.recentRepositories = []recentRepository{{Path: gone}, {Path: kept}}

	for _, st := range []*appSettings{&s.settings, &a.settings} {
		st.PinnedBranches = map[string][]string{gone: {"main"}, kept: {"main"}}
		st.RemoteWebURLs = map[string]map[string]string{gone: {"origin": "https://x"}, kept: {"origin": "https://y"}}
		st.HostingBindings = map[string]hostingBinding{gone: {Disabled: true}, kept: {Disabled: true}}
		st.RequestSearches = map[string][]savedRequestSearch{gone: {{}}, kept: {{}}}
		st.FlitDisabledRepositories = []string{gone, kept}
		st.JJGitRepositories = []string{gone, kept}
	}
	s.palette.history.loaded = true
	s.palette.history.Entries = []paletteHistoryEntry{
		{ID: 1, Kind: paletteHistorySearch, Text: "gone", Workspace: gone},
		{ID: 2, Kind: paletteHistorySearch, Text: "kept", Workspace: kept},
	}

	a.forgetRecent(gone, false)

	if exists(goneWorkspace) {
		t.Fatal("the workspace state of the forgotten repository remain")
	}
	if !exists(keptWorkspace) {
		t.Fatal("another repository's saved data was removed")
	}
	if got := s.palette.history.Entries; len(got) != 1 || got[0].Text != "kept" {
		t.Fatalf("palette history = %+v", got)
	}
	st := a.settings
	if len(st.PinnedBranches) != 1 || len(st.RemoteWebURLs) != 1 || len(st.HostingBindings) != 1 || len(st.RequestSearches) != 1 ||
		len(st.FlitDisabledRepositories) != 1 || st.FlitDisabledRepositories[0] != kept ||
		len(st.JJGitRepositories) != 1 || st.JJGitRepositories[0] != kept {
		t.Fatalf("settings still hold the forgotten repository: %+v", st)
	}
	if len(s.settings.PinnedBranches) != 1 {
		t.Fatal("the shared settings still hold the forgotten repository")
	}
}

// A repository another card or an open tab still has keeps what it saved.
func TestForgettingACardKeepsDataOfARepositoryStillOpen(t *testing.T) {
	syncCacheCleanup(t)
	s, _, a := readyPaletteShell(t)
	root := t.TempDir()
	a.pathCache, a.pathUserData = filepath.Join(root, "cache"), filepath.Join(root, "data")
	a.forgetRepositoryRecords = s.forgetRepositoryRecords
	open := a.snapshot.Root
	workspace := writeForgetFixture(t, root, open)
	a.recentRepositories = []recentRepository{{Path: open}}
	a.settings.PinnedBranches = map[string][]string{open: {"main"}}
	s.palette.history.loaded = true
	s.palette.history.Entries = []paletteHistoryEntry{{ID: 1, Kind: paletteHistorySearch, Text: "mine", Workspace: open}}

	a.forgetRecent(open, false)

	if !exists(workspace) || len(a.settings.PinnedBranches) != 1 || len(s.palette.history.Entries) != 1 {
		t.Fatal("the repository is still open in a tab, but its saved data was removed")
	}
}

// Forgetting from the Cache page leaves unsaved editor contents, and nothing else.
func TestForgettingFromTheCachePageKeepsEditorRecovery(t *testing.T) {
	syncCacheCleanup(t)
	root := t.TempDir()
	path := filepath.Join(root, "gone")
	recovery := filepath.Join(root, "data", editorRecoveryDirName, editorRecoveryKeysFor(path)[0]+".json")
	if err := os.MkdirAll(filepath.Dir(recovery), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(recovery, []byte("{}"), 0o644); err != nil {
		t.Fatal(err)
	}
	workspace := writeForgetFixture(t, root, path)
	ownership := repositoryCacheOwnership{cacheDir: filepath.Join(root, "cache"), dataDir: filepath.Join(root, "data"), recents: []recentRepository{}, keepRecovery: true}
	cleanupForgottenRepositories(ownership, []string{path})
	if exists(workspace) {
		t.Fatal("saved data remains")
	}
	if !exists(recovery) {
		t.Fatal("the unsaved editor contents were removed")
	}
}

// Folders nothing owns are removed at startup once they have sat unused.
func TestStartupRemovesOrphanedRepositoryFolders(t *testing.T) {
	root := t.TempDir()
	owned, orphan := filepath.Join(root, "owned"), filepath.Join(root, "orphan")
	ownedWorkspace := writeForgetFixture(t, root, owned)
	orphanWorkspace := writeForgetFixture(t, root, orphan)
	recentWorkspace := writeForgetFixture(t, root, filepath.Join(root, "recent"))
	old := time.Now().Add(-2 * codeSearchOrphanAge)
	for _, dir := range []string{ownedWorkspace, orphanWorkspace} {
		_ = os.Chtimes(dir, old, old)
	}
	ownership := repositoryCacheOwnership{cacheDir: filepath.Join(root, "cache"), dataDir: filepath.Join(root, "data"),
		recents: []recentRepository{{Path: owned}}}
	gcRepositoryFolders(ownership, time.Now())
	if exists(orphanWorkspace) {
		t.Fatal("old orphaned folders remain")
	}
	if !exists(ownedWorkspace) {
		t.Fatal("a listed repository's folders were removed")
	}
	if !exists(recentWorkspace) {
		t.Fatal("a recently used orphan was removed before its time")
	}
}
