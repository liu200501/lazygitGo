package app

import (
	"github.com/FleetingEcho/lazygitGo/internal/repository"
	"os"
	"path/filepath"
	"testing"
)

func writeSized(t *testing.T, path string, size int) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, make([]byte, size), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestCacheInventoryMeasuresEveryStore(t *testing.T) {
	cache, data, logs, repo := t.TempDir(), t.TempDir(), t.TempDir(), t.TempDir()
	writeSized(t, filepath.Join(cache, codeSearchCacheDirName, "a", "shard"), 1000)
	writeSized(t, filepath.Join(cache, avatarCacheDirName, "x.png"), 200)
	writeSized(t, filepath.Join(cache, authorsCacheDirName, "k.json"), 30)
	writeSized(t, filepath.Join(cache, legacyCodeSearchCacheDirName, "old.idx"), 40)
	writeSized(t, filepath.Join(data, editorRecoveryDirName, "r.json"), 5)
	writeSized(t, filepath.Join(data, toolsDirName, "lsp", "bin"), 600)
	writeSized(t, filepath.Join(data, customEffectDir, "a"+customEffectFile), 50)
	writeSized(t, filepath.Join(data, workspaceDataDirName, "k", "filters.json"), 7)
	writeSized(t, filepath.Join(data, "settings.json"), 80)
	writeSized(t, filepath.Join(data, "recent-repositories.json"), 20)
	writeSized(t, filepath.Join(repo, ".git", "lazygitgo", "journal", "j"), 90)
	writeSized(t, filepath.Join(logs, "crash.log"), 3)

	got := cacheRoots{cache: cache, data: data, logs: logs, repositories: []string{repo}}.measure()
	want := map[string]int64{"flit": 1000, "avatars": 200, "authors": 30, "legacy-index": 40,
		"recovery": 5, "tools": 600, "effects": 50, "workspaces": 7, "settings": 100, "journals": 90, "logs": 3}
	for id, size := range want {
		if got[id] != size {
			t.Errorf("%s = %d, want %d", id, got[id], size)
		}
	}
	for _, entry := range cacheEntries {
		if _, ok := want[entry.id]; !ok {
			t.Errorf("row %q has no expected size in this test", entry.id)
		}
	}
}

func TestClearCacheRemovesOnlyTheRegenerableFolders(t *testing.T) {
	cache := t.TempDir()
	writeSized(t, filepath.Join(cache, authorsCacheDirName, "k.json"), 30)
	writeSized(t, filepath.Join(cache, codeSearchCacheDirName, "0123456789abcdef0123456789abcdef", "working.flit"), 4)
	writeSized(t, filepath.Join(cache, "unrelated", "keep"), 9)
	authors, _ := cacheEntryByID("authors")
	recovery, _ := cacheEntryByID("recovery")
	if freed := clearCacheFolder(cache, recovery); freed != 0 {
		t.Fatalf("a kept store was cleared: %d", freed)
	}
	if freed := clearCacheFolder(cache, authors); freed != 30 {
		t.Fatalf("freed %d, want 30", freed)
	}
	if _, err := os.Stat(filepath.Join(cache, codeSearchCacheDirName)); err != nil {
		t.Fatal("clearing one store removed another")
	}
	if freed := clearRegenerableCaches(cache); freed != 4 {
		t.Fatalf("Clear cache freed %d, want the 4 that remained", freed)
	}
	if _, err := os.Stat(filepath.Join(cache, "unrelated", "keep")); err != nil {
		t.Fatal("Clear cache removed a folder it does not own")
	}
}

func TestCacheTotalsSeparateWhatCanBeClearedFromWhatIsKept(t *testing.T) {
	usage := cacheUsageState{indexBytes: 10, avatarBytes: 5,
		bytes: map[string]int64{"authors": 5, "recovery": 100, "tools": 1000}}
	if usage.totalBytes() != 20 {
		t.Fatalf("total = %d, want 20", usage.totalBytes())
	}
	if usage.keptBytes() != 1100 {
		t.Fatalf("kept = %d, want 1100", usage.keptBytes())
	}
}

func TestClearSafetyJournalKeepsRunningOperations(t *testing.T) {
	gitDir := t.TempDir()
	dir := filepath.Join(gitDir, "lazygitgo", "journal")
	done, running := "0123456789abcdef0123456789abcdef", "fedcba9876543210fedcba9876543210"
	writeText := func(name, text string) {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	writeText(done+".json", `{"version":1,"id":"`+done+`","status":"succeeded"}`)
	writeText(done+".before", "copy")
	writeText(running+".json", `{"version":1,"id":"`+running+`","status":"running","rebase_paused":true}`)
	freed, kept := repository.ClearSafetyJournal(gitDir)
	if freed == 0 || kept != 1 {
		t.Fatalf("freed %d, kept %d", freed, kept)
	}
	if _, err := os.Stat(filepath.Join(dir, done+".json")); err == nil {
		t.Fatal("a finished entry stayed")
	}
	if _, err := os.Stat(filepath.Join(dir, done+".before")); err == nil {
		t.Fatal("its before copy stayed")
	}
	if _, err := os.Stat(filepath.Join(dir, running+".json")); err != nil {
		t.Fatal("a paused rebase's entry was deleted")
	}
}

func TestSafetyJournalDeletionAsksFirst(t *testing.T) {
	syncCacheCleanup(t)
	h := menuTestApp(t)
	h.app.cacheUsage.bytes = map[string]int64{"journals": 2048}
	h.app.confirmClearJournals()
	if h.app.confirm == nil || h.app.confirm.title != "Clear Git safety journals" || !h.app.confirm.destructive {
		t.Fatalf("no destructive confirmation: %+v", h.app.confirm)
	}
}

func TestClearEverythingAsksFirstAndKeepsWork(t *testing.T) {
	syncCacheCleanup(t)
	h := menuTestApp(t)
	cache, data := t.TempDir(), t.TempDir()
	h.app.pathCache, h.app.pathUserData = cache, data
	writeSized(t, filepath.Join(cache, authorsCacheDirName, "k.json"), 30)
	writeSized(t, filepath.Join(data, workspaceDataDirName, "k", "filters.json"), 7)
	writeSized(t, filepath.Join(data, editorRecoveryDirName, "r.json"), 5)
	writeSized(t, filepath.Join(data, toolsDirName, "lsp", "bin"), 6)
	writeSized(t, filepath.Join(data, "settings.json"), 8)
	h.app.openClearEverything()
	if h.app.confirm == nil || !h.app.confirm.destructive {
		t.Fatalf("no destructive confirmation: %+v", h.app.confirm)
	}
	if _, err := os.Stat(filepath.Join(cache, authorsCacheDirName)); err != nil {
		t.Fatal("deleted before the confirmation")
	}
	h.app.clearEverything()
	h.waitFor(t, "the clearing to finish", func() bool { return !h.app.cacheCleanupBusy })
	for _, gone := range []string{filepath.Join(cache, authorsCacheDirName), filepath.Join(data, workspaceDataDirName)} {
		if _, err := os.Stat(gone); err == nil {
			t.Errorf("%s was kept", gone)
		}
	}
	for _, kept := range []string{filepath.Join(data, editorRecoveryDirName, "r.json"), filepath.Join(data, toolsDirName, "lsp", "bin"), filepath.Join(data, "settings.json")} {
		if _, err := os.Stat(kept); err != nil {
			t.Errorf("%s was deleted", kept)
		}
	}
}

func TestOpeningTheEditorRemovesIndexesFromEarlierVersions(t *testing.T) {
	original := cacheCleanupAsync
	cacheCleanupAsync = func(fn func()) { fn() }
	t.Cleanup(func() { cacheCleanupAsync = original })
	cache := t.TempDir()
	writeSized(t, filepath.Join(cache, legacyCodeSearchCacheDirName, "abc", "old.idx"), 50)
	writeSized(t, filepath.Join(cache, codeSearchCacheDirName, "abc", "flit.idx"), 50)
	removeLegacyCodeSearchIndexes(cache)
	if _, err := os.Stat(filepath.Join(cache, legacyCodeSearchCacheDirName)); !os.IsNotExist(err) {
		t.Fatalf("the earlier version's indexes were kept: %v", err)
	}
	if _, err := os.Stat(filepath.Join(cache, codeSearchCacheDirName, "abc", "flit.idx")); err != nil {
		t.Fatalf("the current index was removed: %v", err)
	}
}
