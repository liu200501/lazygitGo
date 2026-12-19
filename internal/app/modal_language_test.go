package app

import "testing"

// Choosing another language builds the window again. Settings stays as drawn
// through it, instead of vanishing and fading back in.
func TestSettingsDoesNotFlashWhenTheLanguageChanges(t *testing.T) {
	modalMotionEnabled = true
	defer func() { modalMotionEnabled, currentLanguage = false, defaultLanguage }()
	s, tt, _ := newShellTester(t, screenshotSnapshot())
	a := s.activeApp()
	a.openSettings()
	frame := func() {
		redraw()
		tt.Frame()
	}
	frame()
	tt.Advance(2 * modalFadeIn)
	// A point beside the dialog, dimmed while it shows.
	inDialog := func() [3]uint32 {
		r, g, b, _ := tt.Image().At(60, 400).RGBA()
		return [3]uint32{r, g, b}
	}
	shown := inDialog()
	for _, language := range []string{"zh-Hans", "ja", "en"} {
		a.settings.Language = language
		a.settingsChanged()
		frame()
		if currentLanguage != normalizeLanguage(language) {
			t.Fatalf("the window is not in %s", language)
		}
		if got := inDialog(); got != shown {
			t.Fatalf("choosing %s redrew the dialog from transparent: %v, was %v", language, got, shown)
		}
		tt.Advance(2 * modalFadeIn)
	}
	// A dialog opened afterwards still fades in.
	a.closeSettings()
	frame()
	a.openSettings()
	frame()
	if inDialog() == shown {
		t.Fatal("opening Settings no longer fades it in")
	}
}
