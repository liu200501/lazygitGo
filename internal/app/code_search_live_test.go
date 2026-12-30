//go:build linux || darwin || freebsd || netbsd || openbsd || illumos || windows

package app

import (
	"testing"

	"github.com/FleetingEcho/flit"
)

func TestFlitCompactionKeepsSearchAvailable(t *testing.T) {
	h := menuTestApp(t)
	h.app.pathCache = t.TempDir()
	root := useRealCodeWorkspace(t, h, map[string]string{"main.go": "original"})
	state := &h.app.code.searchIndex
	h.waitFor(t, "live index", func() bool { return state.live != nil && !state.busy })
	old := state.live
	writeCodeTestFile(t, root, "main.go", "updated needle")
	h.app.flitChanged("main.go")
	if state.busy || state.rebuildScheduled || state.status != flit.StatusReady {
		t.Fatal("save invalidated the base")
	}
	state.compact = true
	state.requested = false
	h.app.ensureCodeSearchIndex()
	if h.app.codeSearchIndexDirectory() == "" {
		t.Fatal("search disabled during compaction")
	}
	h.waitFor(t, "compaction", func() bool { return state.live != old && !state.busy })
	got, err := searchLiveIndex(t, state, []string{"main.go"}, flit.Options{Query: "needle"})
	if err != nil || len(got) != 1 || !state.live.Info().Updated.After(old.Info().Updated) {
		t.Fatalf("bad generation: %v %v", got, err)
	}
	h.app.resetCodeSearchIndex()
}
