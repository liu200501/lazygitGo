package app

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/FleetingEcho/flit"
)

func TestEnsureCodeSearchIndexRemovesLegacyOverBudgetIndex(t *testing.T) {
	requireCodeSearchIndex(t)
	root, originalPaths := t.TempDir(), []string{"pkg/sample.go"}
	writeCodeTestFile(t, root, originalPaths[0], "package sample")
	a := newApp(nil)
	a.pathCache = t.TempDir()
	directory := codeSearchIndexDirectory(a.pathCache, root)
	ctx := context.Background()
	if _, err := flit.Build(ctx, root, originalPaths, nil, directory); err != nil {
		t.Fatal(err)
	}
	previous := flit.SourceLimit()
	flit.SetSourceLimit(64 << 10)
	t.Cleanup(func() { flit.SetSourceLimit(previous) })
	writeCodeTestFile(t, root, "huge.dat", strings.Repeat("x", 64<<10+1))
	manifest, err := flit.LoadManifest(directory)
	if err != nil {
		t.Fatal(err)
	}
	// Emulate the large manifest published by a release without the budget.
	manifest.SourceBytes = flit.SourceLimit() + 1
	encoded, err := json.Marshal(manifest)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(directory, flit.ManifestFile), encoded, 0o600); err != nil {
		t.Fatal(err)
	}
	previousSchedule := scheduleCodeSearchIndexRefresh
	scheduleCodeSearchIndexRefresh = func(time.Duration, func()) func() bool { return func() bool { return true } }
	t.Cleanup(func() { scheduleCodeSearchIndexRefresh = previousSchedule })
	updated := newUpdates()
	a.update = updated.update
	a.snapshot.Root = root
	a.code.filesLoaded = true
	a.code.files = []string{"huge.dat", "pkg/sample.go"}

	// Nothing indexes before the Editor page is opened.
	a.ensureCodeSearchIndex()
	if a.code.searchIndex.busy || a.code.searchIndex.status != flit.StatusMissing {
		t.Fatalf("indexing started without the Editor page: status=%d", a.code.searchIndex.status)
	}
	a.code.searchIndexWanted = true
	a.ensureCodeSearchIndex()
	for attempts := 0; attempts < 4 && (a.code.searchIndex.busy || a.code.searchIndex.status == flit.StatusChecking); attempts++ {
		updated.waitForUpdate(t)
	}
	if a.code.searchIndex.status != flit.StatusUnavailable {
		t.Fatalf("over-budget status = %v, err=%q", a.code.searchIndex.status, a.code.searchIndex.err)
	}
	if _, statErr := os.Stat(directory); !os.IsNotExist(statErr) {
		t.Fatalf("legacy over-budget directory still occupies disk: %v", statErr)
	}
	// The terminal over-budget state must not rearm a new build every 30s.
	a.ensureCodeSearchIndex()
	if a.code.searchIndex.busy {
		t.Fatal("over-budget repository started another indexing pass")
	}
}
