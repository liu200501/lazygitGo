package app

import (
	"testing"
	"time"
)

// Moving between History and Graph crossfades, then settles on the new one.
func TestCommitModeSwitchCrossfades(t *testing.T) {
	modalMotionEnabled = true
	t.Cleanup(func() { modalMotionEnabled = false })
	h, _ := historyHarness(t)
	h.app.setWorkspaceTab(sectionHistory)
	h.tester.Resize(1600, 900)
	for range 6 {
		h.refresh()
	}
	h.tester.Advance(time.Second)
	h.app.toggleCommitMode()
	h.refresh()
	if !h.tester.Animating() {
		t.Fatal("the switch did not animate")
	}
	h.tester.Advance(commitModeFade * 3)
	h.refresh()
	if h.tester.Animating() {
		t.Fatal("the crossfade did not finish")
	}
	if _, ok := h.tester.AccessNamed("Compact rows"); !ok {
		t.Fatal("the Graph is not showing after the switch")
	}
}

// The panels of the page must not go see-through on the way in: the window
// flashed, and the background effect went out with them.
func TestCommitPagesOpenWithoutAFlash(t *testing.T) {
	modalMotionEnabled = true
	t.Cleanup(func() {
		modalMotionEnabled = false
		setBackdrop(appSettings{})
	})
	a, tt, _ := newScreenshotHarness(t, true)
	// most is the largest share of the page's foot that changes in a frame.
	most := func(section int) float64 {
		a.setWorkspaceTab(section)
		redraw()
		var last []byte
		share := 0.0
		for range 15 {
			tt.Advance(16 * time.Millisecond)
			img := tt.Image()
			scale := img.Rect.Dx() / 1280
			var now []byte
			for y := 560 * scale; y < 740*scale; y++ {
				from := img.PixOffset(180*scale, y)
				now = append(now, img.Pix[from:from+4*1080*scale]...)
			}
			changed := 0
			for i := 0; i < len(last); i += 4 {
				if now[i] != last[i] {
					changed++
				}
			}
			share = max(share, float64(changed)/float64(len(now)/4))
			last = now
		}
		return share
	}
	for _, effect := range []string{"", "snow"} {
		a.settings.BackdropEffect = effect
		a.settingsChanged()
		steps := []int{sectionTags, sectionGraph, sectionTags, sectionHistory}
		if effect != "" {
			steps = append(steps, sectionGraph, sectionHistory)
		}
		for _, section := range steps {
			if share := most(section); share > 0.1 {
				t.Errorf("effect %q: %.0f%% of the page changed at once opening %s", effect, 100*share, workspaceSectionIDs[section])
			}
		}
	}
}
