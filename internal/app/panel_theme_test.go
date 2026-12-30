package app

import (
	"testing"
	"time"
)

// The background effect shows through the code editor and a diff, and stops
// when it is turned off.
func TestBackgroundEffectShowsThroughCode(t *testing.T) {
	t.Cleanup(func() { setBackdrop(appSettings{}) })
	setBackdrop(appSettings{})
	h := menuTestApp(t)
	useRealCodeWorkspace(t, h, map[string]string{"main.go": "package main\n"})
	openCodePageForTest(t, h, 1)
	document := openRealCodeDocument(t, h, "main.go")
	if theme := document.state.Theme; theme != nil && theme.Transparent {
		t.Fatal("the editor is see-through with no effect")
	}
	set := func(effect string) {
		h.app.settings.BackdropEffect, h.app.settings.BackdropInLight = effect, true
		h.app.settings.RainAmount = maxRainAmount
		setBackdrop(h.app.settings)
		redraw()
		h.refresh()
		h.refresh()
	}
	// The empty part of the editor, below its one line.
	varied := func() bool {
		img := h.tester.Image()
		r, ok := h.tester.Find("Code editor")
		if !ok {
			t.Fatal("no editor shows")
		}
		first := img.RGBAAt(int(r.X+r.W/2), int(r.Y+r.H/2))
		for y := int(r.Y + r.H/3); y < int(r.Y+r.H-20); y++ {
			for x := int(r.X + r.W/3); x < int(r.X+r.W-30); x++ {
				if img.RGBAAt(x, y) != first {
					return true
				}
			}
		}
		return false
	}
	if varied() {
		t.Fatal("something shows in the empty editor with no effect")
	}
	set("rain")
	// It sets in from a dry sky.
	h.tester.Advance(5 * time.Second)
	if !document.state.Theme.Transparent || !varied() {
		t.Fatal("the rain does not show through the editor")
	}
	if a, b := h.app.panelTheme(nil), h.app.panelTheme(nil); a != b {
		t.Fatal("the see-through theme is another each time")
	}
	set("")
	if theme := document.state.Theme; theme != nil && theme.Transparent || varied() {
		t.Fatal("the editor stays see-through without the effect")
	}
}
