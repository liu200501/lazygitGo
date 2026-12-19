package app

import (
	"image/color"
	"testing"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
	"github.com/egoist/mygo/ui"
)

func TestBinaryImageChangeShowsBeforeAfterAndFullscreen(t *testing.T) {
	oldData := testPNG(t, 2, 3, color.RGBA{R: 255, A: 255})
	newData := testPNG(t, 4, 5, color.RGBA{B: 255, A: 255})
	a := newApp(fakeOpener{
		result: openResult{snapshot: repository.Snapshot{Root: "/work/project", Branch: "main", Files: []repository.File{{
			Path: "picture.png", Status: " M", Tracked: true, Unstaged: true,
		}}}},
		patch: testBinaryImagePatch,
		mediaPair: repository.MediaPair{
			Old: repository.MediaBlob{Present: true, Data: oldData},
			New: repository.MediaBlob{Present: true, Data: newData},
		},
	})
	a.workspaceTab = sectionChanges
	h := &harness{app: a, updates: newUpdates()}
	h.tester = ui.NewTester(a.view, 1100, 760)
	t.Cleanup(h.tester.Close)
	a.update = h.updates.update
	a.path = "/work/project"
	openFixture(t, h.tester)
	h.settle(t)
	h.waitFor(t, "the old and new image previews", func() bool { return a.diffMedia != nil && !a.diffLoading })
	if a.diffState != nil || a.diffError != "" {
		t.Fatalf("binary preview state = diff %v, error %q", a.diffState != nil, a.diffError)
	}
	for _, want := range []string{"Before", "After", "2 × 3", "4 × 5"} {
		if !h.tester.HasText(want) {
			t.Errorf("media review has no %q: %q", want, h.texts())
		}
	}
	h.app.openDiffFullscreen()
	h.refresh()
	if !a.diffFullscreen || !h.tester.HasText("Before") || !h.tester.HasText("After") {
		t.Fatal("fullscreen did not retain the media comparison")
	}
}
