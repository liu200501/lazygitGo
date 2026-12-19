package app

import (
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

// Pointing at a change on the Changes page offers Keep and Revert: Keep stages
// just that change, and Revert asks before discarding it.
func TestChangesDiffOffersKeepAndRevertOnEachChange(t *testing.T) {
	h, calls := changesHunkApp(t, []repository.File{{Path: "app.go", Status: " M", Unstaged: true, Tracked: true}}, twoHunkPatch)
	h.waitFor(t, "the diff", func() bool { return h.app.diffState != nil })
	h.tester.Frame()
	if !h.app.diffState.HunkActions {
		t.Fatal("the diff does not show Keep and Revert")
	}
	// The bar sits on the change under the pointer: sweep the diff for one.
	area, found := h.tester.Find("New text")
	if !found {
		t.Fatal("no diff text")
	}
	for y := area.Y; y < area.Y+area.H && !h.tester.HasText("Keep"); y += 6 {
		h.tester.MoveTo(ui.Point{X: area.X + area.W/2, Y: y})
		h.tester.Frame()
	}
	if !h.tester.HasText("Keep") || !h.tester.HasText("Revert") {
		t.Fatalf("the change has no Keep and Revert: %q", h.texts())
	}
	if err := h.tester.Click("Keep"); err != nil {
		t.Fatal(err)
	}
	h.waitFor(t, "the staged change", func() bool { return findCall(calls, "apply-patch:false:") != "" })
	if sent := findCall(calls, "apply-patch:false:"); !strings.Contains(sent, "+TWO") {
		t.Fatalf("Keep staged a different change:\n%s", sent)
	}
}

// With the whole file shown there is no single change to act on.
func TestChangesDiffOffersNoKeepWhileShowingTheWholeFile(t *testing.T) {
	h, _ := changesHunkApp(t, []repository.File{{Path: "app.go", Status: " M", Unstaged: true, Tracked: true}}, twoHunkPatch)
	h.waitFor(t, "the diff", func() bool { return h.app.diffState != nil })
	h.app.diffWholeFile = true
	h.app.changed()
	h.tester.Frame()
	if h.app.reviewHunkActionsAvailable(h.app.diffState) {
		t.Fatal("Keep and Revert are offered on the whole file")
	}
}
