package app

import (
	"testing"
	"time"
)

// Collapsing a pane slides the details beside it over to the edge in steps. The
// details never jump: the pane turns into its rail as it narrows, so nothing
// appears at the end of the slide.
func TestCollapsingAPaneSlidesWithoutJumping(t *testing.T) {
	paneCollapseDuration = 200 * time.Millisecond
	t.Cleanup(func() { paneCollapseDuration = 0 })

	h, _ := historyHarness(t)
	h.waitFor(t, "the commit's files", func() bool { return len(h.app.commitFiles) > 0 })
	for range 2 {
		h.refresh()
	}
	detailsX := func() float32 {
		r, ok := h.tester.Find("Commit files")
		if !ok {
			t.Fatalf("the details are gone: %q", h.tester.Texts())
		}
		return r.X
	}
	start := detailsX()
	if err := h.tester.Click("Collapse list pane"); err != nil {
		t.Fatal(err)
	}
	var xs []float32
	for range 30 {
		redraw()
		h.tester.Frame()
		xs = append(xs, detailsX())
		h.tester.Advance(8 * time.Millisecond)
	}
	h.tester.Advance(time.Second)
	h.refresh()
	h.refresh()
	end := detailsX()
	xs = append(xs, end)
	if !(end < start-100) {
		t.Fatalf("the details did not move over: start=%.0f end=%.0f", start, end)
	}
	for i := 1; i < len(xs); i++ {
		if xs[i] > xs[i-1]+0.5 {
			t.Fatalf("the details moved back while the pane collapsed: %v", xs)
		}
		if xs[i-1]-xs[i] > (start-end)*0.6 {
			t.Fatalf("the details jumped %.0f DIPs in one step: %v", xs[i-1]-xs[i], xs)
		}
	}
	// A slide has steps in between, not a jump from the start to the end.
	steps := 0
	for _, x := range xs {
		if x < start-2 && x > end+2 {
			steps++
		}
	}
	if steps < 2 {
		t.Fatalf("the pane did not slide: %v", xs)
	}
	if !h.tester.HasText("Expand list pane") || h.tester.HasText("Collapse list pane") {
		t.Fatalf("only the rail should remain: %q", h.tester.Texts())
	}

	// And back: the details slide out again, without a jump.
	if err := h.tester.Click("Expand list pane"); err != nil {
		t.Fatal(err)
	}
	xs = xs[:0]
	for range 30 {
		redraw()
		h.tester.Frame()
		xs = append(xs, detailsX())
		h.tester.Advance(8 * time.Millisecond)
	}
	h.tester.Advance(time.Second)
	h.refresh()
	xs = append(xs, detailsX())
	for i := 1; i < len(xs); i++ {
		if xs[i] < xs[i-1]-0.5 || xs[i]-xs[i-1] > (start-end)*0.6 {
			t.Fatalf("expanding was not a smooth slide: %v", xs)
		}
	}
	if got := detailsX(); got < start-1 || got > start+1 {
		t.Fatalf("the details did not return to where they were: start=%.0f got=%.0f", start, got)
	}
}

// Toggling a pane again and again, whatever stage its slide has reached, ends
// with it where the last toggle says, and the details never leave the screen
// or pass where they were.
func TestTogglingAPaneRepeatedlyKeepsItsPlace(t *testing.T) {
	paneCollapseDuration = 200 * time.Millisecond
	t.Cleanup(func() { paneCollapseDuration = 0 })

	h, _ := historyHarness(t)
	h.waitFor(t, "the commit's files", func() bool { return len(h.app.commitFiles) > 0 })
	for range 2 {
		h.refresh()
	}
	detailsX := func() float32 {
		r, ok := h.tester.Find("Commit files")
		if !ok {
			t.Fatalf("the details are gone: %q", h.tester.Texts())
		}
		return r.X
	}
	start := detailsX()
	waits := []time.Duration{0, 20, 60, 100, 140, 190, 230, 15, 80, 120}
	presses := 0
	for i := 0; i < 40; i++ {
		// Whichever button can be pressed turns the pane around; mid-slide the
		// pane may be too narrow for either, and then there is nothing to press.
		pressed := false
		for _, label := range []string{"Collapse list pane", "Expand list pane"} {
			if h.tester.Click(label) == nil {
				pressed = true
				presses++
				break
			}
		}
		_ = pressed
		wait := waits[i%len(waits)] * time.Millisecond
		for elapsed := time.Duration(0); elapsed <= wait; elapsed += 10 * time.Millisecond {
			redraw()
			h.tester.Frame()
			if x := detailsX(); x > start+1 || x < 0 {
				t.Fatalf("toggle %d: the details are at %.0f, started at %.0f", i, x, start)
			}
			h.tester.Advance(10 * time.Millisecond)
		}
	}
	// Once it settles it is open or shut, in step with the turns made, never
	// stuck between.
	h.tester.Advance(time.Second)
	h.refresh()
	h.refresh()
	open := presses%2 == 0
	got := detailsX()
	switch {
	case open && (got < start-1 || got > start+1 || !h.tester.HasText("Collapse list pane") || h.tester.HasText("Expand list pane")):
		t.Fatalf("after %d turns the pane should be open: start=%.0f got=%.0f %q", presses, start, got, h.tester.Texts())
	case !open && (got > start-100 || !h.tester.HasText("Expand list pane") || h.tester.HasText("Collapse list pane")):
		t.Fatalf("after %d turns the pane should be shut: start=%.0f got=%.0f %q", presses, start, got, h.tester.Texts())
	}
}
