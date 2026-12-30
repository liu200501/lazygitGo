package app

import (
	"testing"
	"time"
)

// Following activity: frames show the figures at most once a second, and one
// timer shows them again once the window is quiet.
func TestTheReadoutFollowsTheFrames(t *testing.T) {
	var f resourceFollow
	start := time.Unix(1000, 0)
	at := func(d time.Duration) time.Time { return start.Add(d) }

	show, settle := f.frame(at(0))
	if !show || !settle {
		t.Fatalf("first frame: show %t, settle %t", show, settle)
	}
	f.shownAt = at(0)
	if show, settle = f.frame(at(500 * time.Millisecond)); show || settle {
		t.Fatalf("a frame within the second: show %t, settle %t", show, settle)
	}
	if show, settle = f.frame(at(1500 * time.Millisecond)); !show || settle {
		t.Fatalf("a frame a second later: show %t, settle %t", show, settle)
	}
	f.shownAt = at(1500 * time.Millisecond)
	if wait := f.settle(at(2 * time.Second)); wait != 1500*time.Millisecond {
		t.Fatalf("settling after a later frame waits %v", wait)
	}
	if wait := f.settle(at(3500 * time.Millisecond)); wait != 0 {
		t.Fatalf("a quiet window still waits %v", wait)
	}
	// The settled figures' own frame starts nothing.
	if show, settle = f.frame(at(3550 * time.Millisecond)); show || settle {
		t.Fatalf("its own frame: show %t, settle %t", show, settle)
	}
	if _, settle = f.frame(at(5 * time.Second)); !settle {
		t.Fatal("activity after a rest starts no timer")
	}
}

func TestAnUnchangedReadoutIsNotShownAgain(t *testing.T) {
	a := resourceSnapshot{CPUPercent: 3.1, HaveCPU: true, RSSBytes: 80_000_000}
	b := a
	b.CPUPercent, b.RSSBytes = 3.3, 80_000_100
	if resourceShownAs(a) != resourceShownAs(b) {
		t.Fatal("figures that read the same count as a change")
	}
	b.CPUPercent = 9
	if resourceShownAs(a) == resourceShownAs(b) {
		t.Fatal("a different processor share counts as no change")
	}
}

func TestTheRefreshChoiceIsKept(t *testing.T) {
	settings := defaultSettings()
	settings.ResourceRefresh = "sometimes"
	if got := normalizeSettings(settings).ResourceRefresh; got != resourceFollowsActivity {
		t.Fatalf("an unknown choice reads as %q", got)
	}
	settings.ResourceRefresh = resourceRefreshLive
	defer applyResourceReadout(defaultSettings())
	applyResourceReadout(normalizeSettings(settings))
	if !resourceLive.Load() {
		t.Fatal("the live choice was not passed on")
	}
}
