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
	// The review's own words; Stage and Discard are the default.
	h.app.settings.HunkButtonWording = hunkWordingReview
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

// The buttons stay as the pointer goes to them step by step, rests there, and
// presses slowly: a bar that went away would let the press through to the code.
func TestHunkButtonsStayUnderASlowPointer(t *testing.T) {
	h, calls := changesHunkApp(t, []repository.File{{Path: "app.go", Status: " M", Unstaged: true, Tracked: true}}, twoHunkPatch)
	h.app.settings.HunkButtonWording = hunkWordingReview
	h.waitFor(t, "the diff", func() bool { return h.app.diffState != nil })
	h.tester.Frame()
	area, found := h.tester.Find("New text")
	if !found {
		t.Fatal("no diff text")
	}
	at := ui.Point{X: area.X + area.W/2, Y: area.Y}
	for ; at.Y < area.Y+area.H && !h.tester.HasText("Keep"); at.Y += 6 {
		h.tester.MoveTo(at)
		h.tester.Frame()
	}
	bar, found := h.tester.Find("Keep")
	if !found {
		t.Fatal("no buttons")
	}
	button := ui.Point{X: bar.X + bar.W/2, Y: bar.Y + bar.H/2}
	from := ui.Point{X: at.X, Y: at.Y - 6}
	for step := range 40 {
		part := float32(step+1) / 40
		h.tester.MoveTo(ui.Point{X: from.X + (button.X-from.X)*part, Y: from.Y + (button.Y-from.Y)*part})
		h.tester.Frame()
		if !h.tester.HasText("Keep") {
			t.Fatalf("the buttons went away at step %d", step)
		}
	}
	h.tester.Press(button, 0)
	for range 5 {
		h.tester.Frame()
	}
	h.tester.Release(button)
	h.waitFor(t, "the staged change", func() bool { return findCall(calls, "apply-patch:false:") != "" })
	if _, editing := h.app.diffEditing(); editing {
		t.Fatal("the press went through to the code")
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

// A change's buttons say Stage and Discard unless the setting asks for the
// review's words.
func TestHunkButtonWordsDefaultToGitsOwn(t *testing.T) {
	t.Parallel()
	for wording, want := range map[string][2]string{
		"": {"Stage", "Discard"}, "git": {"Stage", "Discard"}, "other": {"Stage", "Discard"},
		hunkWordingReview: {"Keep", "Revert"},
	} {
		if keep, revert := hunkButtonLabels(wording); keep != want[0] || revert != want[1] {
			t.Errorf("%q: %q / %q, want %v", wording, keep, revert, want)
		}
	}
	if got := defaultSettings().HunkButtonWording; hunkButtonLabelsDefault(got) != "Stage" {
		t.Fatalf("the default wording is %q", got)
	}
}

func hunkButtonLabelsDefault(wording string) string {
	keep, _ := hunkButtonLabels(wording)
	return keep
}
