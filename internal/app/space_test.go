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

func TestSpaceStarsDriftAndTwinkle(t *testing.T) {
	for _, star := range spaceStars[:50] {
		x0, y0 := star.at(0, defaultStarDirection)
		x1, y1 := star.at(1, defaultStarDirection)
		a0, a1 := star.shine(0), star.shine(1)
		if x0 == x1 || y0 == y1 || a0 == a1 {
			t.Fatalf("a star rested: %v,%v,%v then %v,%v,%v", x0, y0, a0, x1, y1, a1)
		}
		x, y := star.at(3599, defaultStarDirection)
		alpha := star.shine(3599)
		if x < 0 || x > spaceWidth || y < 0 || y > spaceHeight || alpha < 0 || alpha > 1 {
			t.Fatalf("a star left the field: %v,%v,%v", x, y, alpha)
		}
	}
}

func TestRandomStarsGoTheirOwnWays(t *testing.T) {
	random := starDirectionFor("random")
	headings := map[[2]bool]bool{}
	for _, star := range spaceStars[:50] {
		x0, y0 := star.at(0, random)
		if x0 != star.x || y0 != star.y {
			t.Fatalf("a star jumped at the start: %v,%v from %v,%v", x0, y0, star.x, star.y)
		}
		x1, y1 := star.at(1, random)
		headings[[2]bool{x1 > x0, y1 > y0}] = true
	}
	if len(headings) != 4 {
		t.Errorf("stars head %d ways, want all 4 quarters", len(headings))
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
	starShader()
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

func TestSpaceMomentFillsItsWindow(t *testing.T) {
	sheet := ui.Rect{W: 1400, H: 900}
	meteors, showing := 0, 0
	for step := range 4000 {
		now := spaceMoment{sheet: sheet, seconds: float64(step) / 20, pace: 3, way: defaultStarDirection}
		seen := len(now.meteors(nil))
		meteors += max(seen-showing, 0)
		showing = seen
		if step%1000 != 0 {
			continue
		}
		var quarters [4]int
		for _, seen := range now.layOut(nil) {
			if seen.x < -spaceMargin || seen.y < -spaceMargin || seen.x > sheet.W+spaceMargin || seen.y > sheet.H+spaceMargin {
				t.Fatalf("a star outside the window: %v,%v", seen.x, seen.y)
			}
			quarter := 0
			if seen.x > sheet.W/2 {
				quarter++
			}
			if seen.y > sheet.H/2 {
				quarter += 2
			}
			quarters[quarter]++
		}
		if min(quarters[0], quarters[1], quarters[2], quarters[3]) < 40 {
			t.Errorf("part of the sky is bare at step %d: %v", step, quarters)
		}
	}
	// About one every three seconds.
	t.Log("shooting stars in 200 seconds:", meteors)
	if meteors < 40 || meteors > 75 {
		t.Errorf("%d shooting stars in 200 seconds", meteors)
	}
}
