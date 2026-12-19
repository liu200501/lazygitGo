package app

import (
	"github.com/egoist/mygo/ui"
	"testing"
	"time"
)

// A quick read never shows its spinner; a slow one shows it after the delay and
// keeps it for a minimum time, so it does not blink.
func TestLoadingVisibleWaitsAndHolds(t *testing.T) {
	now := time.Unix(1000, 0)
	spinnerClock = func() time.Time { return now }
	t.Cleanup(func() { spinnerClock = time.Now })
	a := &app{}
	step := func(d time.Duration) { now = now.Add(d) }

	// A read that ends within the delay: never visible.
	if a.loadingVisible("k", true) {
		t.Fatal("the spinner showed the moment the read began")
	}
	step(100 * time.Millisecond)
	if a.loadingVisible("k", true) {
		t.Fatal("the spinner showed before its delay")
	}
	step(50 * time.Millisecond)
	if a.loadingVisible("k", false) {
		t.Fatal("a quick read left a spinner behind")
	}

	// A slow read: shown after the delay, held after the read ends.
	a.loadingVisible("k", true)
	step(spinnerDelay + time.Millisecond)
	if !a.loadingVisible("k", true) {
		t.Fatal("a slow read never showed its spinner")
	}
	step(100 * time.Millisecond)
	if !a.loadingVisible("k", false) {
		t.Fatal("the spinner went before its minimum time")
	}
	step(spinnerMinShown)
	if a.loadingVisible("k", false) {
		t.Fatal("the spinner stayed past its minimum time")
	}
	// And it starts over for the next read.
	if a.loadingVisible("k", true) {
		t.Fatal("the next read's spinner skipped its delay")
	}
}

// A loading pane stays empty until its read proves slow, the second time as
// much as the first: switching between quick reads never flickers.
func TestLoadingPaneWaitsEveryTime(t *testing.T) {
	reading := true
	tt := ui.NewTester(func() {
		newUI()
		ui.Show(live(func() bool { return reading }), func() { loadingPane("Loading diff", "Loading diff…") })
	}, 300, 200)
	t.Cleanup(tt.Close)
	for read := 1; read <= 2; read++ {
		reading = true
		redraw()
		tt.Frame()
		if tt.HasText(tr("Loading diff…")) {
			t.Fatalf("read %d showed loading at once: %v", read, tt.Texts())
		}
		tt.Advance(spinnerDelay)
		tt.Frame()
		if !tt.HasText(tr("Loading diff…")) {
			t.Fatalf("read %d never showed loading: %v", read, tt.Texts())
		}
		reading = false
		redraw()
		tt.Frame()
		tt.Advance(time.Second)
	}
}
