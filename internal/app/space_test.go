package app

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestSpaceThemeSurvivesAccentOverride(t *testing.T) {
	for _, name := range []string{"Grok Light", "Grok Dark"} {
		if page := themeForSettings(appSettings{Theme: name, Accent: "Violet"}, false); !spaceTheme(page) {
			t.Errorf("%s lost its sky with an accent override", name)
		}
	}
	for _, name := range []string{"GitHub Light", "High Contrast", "Cyberpunk Dark"} {
		if spaceTheme(themeForSettings(appSettings{Theme: name}, false)) {
			t.Errorf("%s was given a sky", name)
		}
	}
}

func TestSpaceSelectionCarriesItsInk(t *testing.T) {
	for _, name := range []string{"Grok Light", "Grok Dark"} {
		page := themeForSettings(appSettings{Theme: name, Accent: "Violet"}, false)
		if r := colorContrastRatio(page.AccentText, spaceSelection(page)); r < 4.5 {
			t.Errorf("%s chosen row contrast %.2f", name, r)
		}
	}
}

// The chosen row of a list is gray in a Grok theme, also after the theme is
// switched with the list already on screen.
func TestSpaceListSelectionIsGray(t *testing.T) {
	for _, name := range []string{"Grok Light", "Grok Dark"} {
		a, tt := newScreenshotApp(t, false)
		a.settings.Theme = name
		redraw()
		tt.Frame()
		tt.Frame()
		row, ok := tt.Find("Changes")
		if !ok {
			t.Fatal("no Changes row in the sidebar")
		}
		page := themeForSettings(a.settings, false)
		got := listPixel(tt, ui.Point{X: row.X + row.W - 40, Y: row.Y + row.H/2})
		want := spaceSelection(page)
		if got.R != want.R || got.G != want.G || got.B != want.B {
			t.Errorf("%s chosen row is %v, want %v", name, got, want)
		}
	}
}

// The shaders run only on a GPU, which tests do not have, and a mistake in one
// would show as a panic when the user picks an effect.
func TestBackdropShadersCompile(t *testing.T) {
	markShader()
	spriteShader()
	auroraShader()
	auroraShow()
	circuitShader()
	fireworkShader()
	inkHillShader()
	inkShader()
	inkNightShader()
	inkFigureShader()
}

func TestSpaceEffectIsNotNamedAfterDiskSpace(t *testing.T) {
	language := currentLanguage
	t.Cleanup(func() { currentLanguage = language })
	for of, want := range map[string]string{defaultLanguage: "Space", "zh-Hans": "太空"} {
		currentLanguage = of
		if got := backdropNames()[1]; got != want {
			t.Errorf("%s: %q, want %q", of, got, want)
		}
	}
}
