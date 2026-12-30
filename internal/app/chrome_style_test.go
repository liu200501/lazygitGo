package app

import "testing"

// A swatch of another theme must not reset the surface style in use.
func TestPreviewThemeKeepsTheSurfaceStyle(t *testing.T) {
	s := defaultSettings()
	s.Theme = "Cyberpunk Dark"
	s.ButtonBorders = "on"
	themeForSettingsCached(s, true)
	want := currentChrome()
	if !want.borders {
		t.Fatalf("the chosen surface style has borders on: %+v", want)
	}
	previewTheme(appSettings{Theme: "Nord"}, true)
	if got := currentChrome(); got != want {
		t.Fatalf("a preview changed the surface style: %+v -> %+v", want, got)
	}
}
