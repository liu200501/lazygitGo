package app

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func TestCoverRectFillsTheSheet(t *testing.T) {
	sheet := ui.Rect{X: 10, Y: 20, W: 400, H: 200}
	for _, c := range []struct {
		w, h int
		want ui.Rect
	}{
		{100, 50, sheet},
		{100, 100, ui.Rect{X: 10, Y: -80, W: 400, H: 400}},
		{400, 100, ui.Rect{X: -190, Y: 20, W: 800, H: 200}},
	} {
		if got := coverRect(c.w, c.h, sheet); got != c.want {
			t.Errorf("%dx%d lies at %v, want %v", c.w, c.h, got, c.want)
		}
	}
}

// The Home image shows behind an open repository, and through its code, only
// while the switch in Settings is on.
func TestHomeImageShowsInOpenRepositories(t *testing.T) {
	t.Cleanup(func() { currentPicture.Store(nil); setBackdrop(appSettings{}); currentLanguage = defaultLanguage })
	setBackdrop(appSettings{})
	h := menuTestApp(t)
	useRealCodeWorkspace(t, h, map[string]string{"main.go": "package main\n\nfunc main() {\n\tprintln(\"hello\")\n}\n"})
	openCodePageForTest(t, h, 1)
	document := openRealCodeDocument(t, h, "main.go")
	a := h.app
	a.pathUserData = t.TempDir()
	path := os.Getenv("MYGO_PICTURE")
	if path == "" {
		path = filepath.Join(t.TempDir(), "home.png")
		writeHomeBackgroundPNG(t, path)
	}
	bitmap, err := readHomeBackground(path)
	if err != nil {
		t.Fatal(err)
	}
	a.settings.HomeBackgroundPath, a.settings.HomeBackgroundOpacity = path, 0.8
	a.settingsUI.homeBackgroundPath, a.settingsUI.homeBackground = path, bitmap
	refresh := func() {
		redraw()
		for range 4 {
			h.refresh()
		}
	}
	refresh()
	pixel := func() [3]int {
		r, ok := h.tester.Find("Code editor")
		if !ok {
			t.Fatal("no editor shows")
		}
		c := h.tester.Image().RGBAAt(int(r.X+r.W*0.7), int(r.Y+r.H*0.7))
		return [3]int{int(c.R), int(c.G), int(c.B)}
	}
	far := func(a, b [3]int) bool {
		sum := 0
		for i := range a {
			sum += max(a[i]-b[i], b[i]-a[i])
		}
		return sum > 24
	}
	plain := pixel()
	if currentPicture.Load() != nil {
		t.Fatal("the image shows in a repository before it is asked to")
	}
	flip := func() {
		a.trySetting(settingsPageAppearance, "Home image in tabs")
		refresh()
		h.tester.Advance(time.Second)
		if err := h.tester.Click("Show in open repositories"); err != nil {
			t.Fatal(err)
		}
		if shots := os.Getenv("MYGO_SHOTS"); shots != "" && a.settings.HomeBackgroundInTabs {
			currentLanguage = "zh-Hans"
			a.settings.Language = "zh-Hans"
			refresh()
			saveScreenshot(t, shots, "picture-setting-zh", h.tester)
			a.closeSettings()
			refresh()
			h.tester.Advance(time.Second)
			saveScreenshot(t, shots, "picture-tab-zh", h.tester)
			currentLanguage = defaultLanguage
			a.settings.Language = defaultLanguage
		}
		a.closeSettings()
		refresh()
		h.tester.Advance(time.Second)
	}
	flip()
	if !loadAppSettings(a.dataDir()).HomeBackgroundInTabs {
		t.Error("the choice is not kept")
	}
	if theme := document.state.Theme; theme == nil || !theme.Transparent {
		t.Error("the editor hides the image")
	}
	shown := pixel()
	if !far(shown, plain) {
		t.Errorf("the image does not show through the code: %v, and %v without it", shown, plain)
	}
	// Turning the image off altogether takes it from here too.
	a.settings.HomeBackgroundDisabled = true
	a.settingsChanged()
	refresh()
	if currentPicture.Load() != nil || far(pixel(), plain) {
		t.Error("an image turned off still shows")
	}
	a.settings.HomeBackgroundDisabled = false
	a.settingsUI.homeBackgroundPath, a.settingsUI.homeBackground = path, bitmap
	a.settingsChanged()
	refresh()
	if !far(pixel(), plain) {
		t.Error("the image does not come back")
	}
	flip()
	if currentPicture.Load() != nil || far(pixel(), plain) {
		t.Error("the image stays after the switch is off")
	}
	if theme := document.state.Theme; theme != nil && theme.Transparent {
		t.Error("the editor stays see-through")
	}
}

// A tab that has yet to read the image goes on with the one that shows, and does
// not have it blink away.
func TestHomeImageStaysWhileATabReadsIt(t *testing.T) {
	t.Cleanup(func() { currentPicture.Store(nil) })
	path := filepath.Join(t.TempDir(), "home.png")
	writeHomeBackgroundPNG(t, path)
	bitmap, err := readHomeBackground(path)
	if err != nil {
		t.Fatal(err)
	}
	first, second := newApp(fakeOpener{}), newApp(fakeOpener{})
	for _, a := range []*app{first, second} {
		a.settings.HomeBackgroundPath, a.settings.HomeBackgroundInTabs = path, true
	}
	first.settingsUI.homeBackgroundPath, first.settingsUI.homeBackground = path, bitmap
	if !first.syncWindowPicture() || first.syncWindowPicture() {
		t.Error("only the first call changes anything")
	}
	if second.syncWindowPicture() || currentPicture.Load() == nil {
		t.Error("the image goes while another tab reads it")
	}
	second.settings.HomeBackgroundPath = "another.png"
	if !second.syncWindowPicture() || currentPicture.Load() != nil {
		t.Error("the old image waits for another one")
	}
}
