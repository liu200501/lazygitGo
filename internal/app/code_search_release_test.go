package app

import (
	"context"
	"fmt"
	"runtime"
	"sync/atomic"
	"testing"
	"time"

	"github.com/FleetingEcho/flit"
	"github.com/egoist/mygo/ui"
)

// longSearch has the Editor of a test app show the results of a search with
// matches in each of files files. runs counts the searches made, and a search
// waits for gate if there is one.
func longSearch(t *testing.T, files, each int) (h *harness, runs *atomic.Int32, gate *atomic.Pointer[chan struct{}]) {
	t.Helper()
	originalRun, originalRelease := runCodeSearch, releaseMemory
	t.Cleanup(func() { runCodeSearch, releaseMemory = originalRun, originalRelease })
	releaseMemory = func() {}
	runs, gate = &atomic.Int32{}, &atomic.Pointer[chan struct{}]{}
	runCodeSearch = func(_ context.Context, _ string, _ []string, _ flit.Options, limit int) ([]flit.Match, flit.Backend, error) {
		runs.Add(1)
		if wait := gate.Load(); wait != nil {
			<-*wait
		}
		var matches []flit.Match
		for f := range files {
			name := fmt.Sprintf("folder/file-%04d.go", f)
			for i := range each {
				if len(matches) == limit {
					return matches, flit.BackendFlit, nil
				}
				matches = append(matches, flit.Match{Path: name, Line: i + 1, Column: 9, Text: fmt.Sprintf("\t\treturn needle.value(%d, %d)", f, i)})
			}
		}
		return matches, flit.BackendFlit, nil
	}
	h = menuTestApp(t)
	useRealCodeWorkspace(t, h, map[string]string{"needle.txt": "needle\n"})
	h.tester.Key(ui.Cmd|ui.Shift, ui.KeyF)
	h.tester.Type("needle")
	h.tester.Key(0, ui.KeyEnter)
	h.waitFor(t, "the search", func() bool {
		return !h.app.code.searchRunning && len(h.app.code.searchResults) == files*each
	})
	return h, runs, gate
}

func (h *harness) section(section int) {
	h.app.setWorkspaceTab(section)
	h.refresh()
}

func TestLeavingTheEditorClearsItsSearch(t *testing.T) {
	h, runs, gate := longSearch(t, 30, 5)
	c := &h.app.code
	search := func() {
		t.Helper()
		h.app.beginCodeSearch()
		h.waitFor(t, "the search", func() bool { return !c.searchRunning && len(c.searchResults) == 150 })
	}
	cleared := func(when string) {
		t.Helper()
		if c.searchResults != nil || c.searchRows != nil || c.searchRunning {
			t.Fatalf("%s: %d results are held, running %t", when, len(c.searchResults), c.searchRunning)
		}
		if c.searchQuery != "needle" {
			t.Fatalf("%s: the field says %q", when, c.searchQuery)
		}
	}
	h.app.toggleCodeSearchFile("folder/file-0003.go")
	h.section(sectionBranches)
	cleared("another page")

	// Coming back searches for nothing until the user does.
	made := runs.Load()
	h.section(sectionCode)
	h.app.recheckCodeSearch()
	h.refresh()
	cleared("back")
	if runs.Load() != made || !h.tester.HasText("Search your workspace") || h.tester.HasText("No matches found") {
		t.Fatalf("coming back shows %q after %d searches", h.tester.Texts(), runs.Load()-made)
	}
	h.app.code.searchFocus.Focus()
	h.tester.Key(0, ui.KeyEnter)
	h.waitFor(t, "the search again", func() bool { return !c.searchRunning && len(c.searchResults) == 150 })
	if c.searchCollapsed["folder/file-0003.go"] {
		t.Error("a new search has a file folded")
	}

	h.app.releaseHidden()
	cleared("another repository")

	// A search still running brings nothing in later.
	search()
	wait := make(chan struct{})
	gate.Store(&wait)
	h.app.beginCodeSearch()
	h.section(sectionBranches)
	cleared("while searching")
	close(wait)
	gate.Store(nil)
	for range 3 {
		h.updates.awaitUpdate(50 * time.Millisecond)
	}
	cleared("after the late results")
}

// The heap is back to about what it was before the search.
func TestLeavingALongSearchGivesItsMemoryBack(t *testing.T) {
	heap := func() float64 {
		runtime.GC()
		runtime.GC()
		var m runtime.MemStats
		runtime.ReadMemStats(&m)
		return float64(m.HeapAlloc) / 1e6
	}
	h, _, _ := longSearch(t, 3000, 15)
	shown := heap()
	h.section(sectionBranches)
	h.refresh()
	left := heap()
	t.Logf("shown %.1f MB, left %.1f MB", shown, left)
	if shown-left < 8 {
		t.Errorf("leaving gave back %.1f MB of %.1f", shown-left, shown)
	}
}
