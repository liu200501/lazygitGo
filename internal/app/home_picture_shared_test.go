package app

import (
	"path/filepath"
	"testing"

	"github.com/egoist/mygo/ui"
)

// The button that leaves only the background on Home is there as soon as there is
// one, in a tab just opened too, which does not read the image again.
func TestHomeClearButtonIsThereWithEveryBackground(t *testing.T) {
	forgetSharedHomeBackground()
	t.Cleanup(func() {
		currentPicture.Store(nil)
		forgetSharedHomeBackground()
		setBackdrop(appSettings{})
	})
	path := filepath.Join(t.TempDir(), "home.png")
	writeHomeBackgroundPNG(t, path)
	decodes := 0
	original := decodeHomeBackground
	decodeHomeBackground = func(data []byte) (*ui.Bitmap, error) {
		decodes++
		return original(data)
	}
	t.Cleanup(func() { decodeHomeBackground = original })
	s, tt, updated := newShellTester(t, screenshotSnapshot())
	const button = "Show only the background"
	see := func(when string, want bool) {
		t.Helper()
		redraw()
		tt.Frame()
		if _, ok := tt.Find(button); ok != want {
			t.Errorf("%s: the button shows: %v, want %v", when, ok, want)
		}
	}
	open := func() {
		s.tabs = append(s.tabs, newSettledShellTab(s, ""))
		s.activate(len(s.tabs) - 1)
	}
	see("with nothing behind Home", false)

	a := s.activeApp()
	a.settings.HomeBackgroundPath = path
	redraw()
	tt.Frame()
	terminalsWait(t, tt, updated, "the image", func() bool { return a.settingsUI.homeBackground != nil })
	see("with an image", true)
	for range 3 {
		open()
		see("in a new tab", true)
		if s.activeApp().settingsUI.homeBackgroundPending != "" {
			t.Error("the new tab reads the image itself")
		}
	}
	if decodes != 1 {
		t.Errorf("the image was decoded %d times", decodes)
	}
	// Only the tab on show has a hold on it, so that no other keeps an old one.
	for i, tab := range s.tabs {
		if held := tab.app.settingsUI.homeBackground != nil; held != (i == s.active) {
			t.Errorf("tab %d of %d holds the image: %v", i, len(s.tabs), held)
		}
	}
	// An effect alone is enough, and so is an image with it.
	set := func(effect, image string) {
		a := s.activeApp()
		a.settings.BackdropEffect, a.settings.BackdropInLight, a.settings.HomeBackgroundPath = effect, true, image
		a.settingsChanged()
		redraw()
		tt.Frame()
	}
	set("rain", path)
	see("with an image and an effect", true)
	set("rain", "")
	see("with an effect", true)
	open()
	see("with an effect in a new tab", true)
	set("", "")
	see("with neither", false)
	if lastHomePicture.Load() != nil || sharedHomeBackground.bitmap != nil {
		t.Error("an image that was removed stays in memory")
	}
}

// Once the graphics card has the picture, only a small copy stays in the app's
// memory, which makes the same picture again.
func TestHomePictureLetsItsPixelsGo(t *testing.T) {
	path := filepath.Join(t.TempDir(), "home.png")
	writeHomeBackgroundPNG(t, path)
	bitmap, err := readHomeBackground(path)
	if err != nil {
		t.Fatal(err)
	}
	w, h := bitmap.Size()
	if size := len(sharedHomeBackground.packed); size == 0 || size > w*h*4/8 {
		t.Fatalf("the copy of a %dx%d picture takes %d bytes", w, h, size)
	}
	shot := func() (img [][3]uint8) {
		tt := ui.NewTester(func() { ui.Image(bitmap) }, 640, 360)
		defer tt.Close()
		tt.Frame()
		screen := tt.Image()
		for y := 10; y < 360; y += 50 {
			for x := 10; x < 640; x += 50 {
				c := screen.RGBAAt(x, y)
				img = append(img, [3]uint8{c.R, c.G, c.B})
			}
		}
		return img
	}
	before := shot()
	releaseHomePixels(bitmap)
	if sharedHomeBackground.packed != nil {
		t.Error("the copy is kept twice")
	}
	releaseHomePixels(bitmap)
	for i, c := range shot() {
		for channel := range c {
			if d := int(c[channel]) - int(before[i][channel]); d < -6 || d > 6 {
				t.Fatalf("pixel %d is %v, and was %v", i, c, before[i])
			}
		}
	}
}
