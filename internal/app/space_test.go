package app

import (
	"math"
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
	deepSkyShader()
	deepSkyShow()
	rockShader()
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

// Flying on, every star goes outward from the point ahead, faster and larger as it nears,
// and leaves the window instead of vanishing in it. Another speed does not have them leap.
func TestStarsComeTowardWhoFlies(t *testing.T) {
	now := spaceMoment{sheet: ui.Rect{W: 1400, H: 900}, seconds: 100, pace: 3, flies: true}
	type place struct{ x, y, size, off float64 }
	var last map[int]place
	grew := 0
	for range 300 {
		places := map[int]place{}
		cx, cy := now.flightTo(now.seconds * now.pace)
		seen, streaks := now.fly(nil, nil)
		if len(seen) < 300 || len(seen) > 1600 || len(streaks) == 0 || len(streaks) > len(seen) {
			t.Fatalf("%d stars and %d streaks show", len(seen), len(streaks))
		}
		for _, m := range streaks {
			if math.Hypot(float64(m.bx)-cx, float64(m.by)-cy) <= math.Hypot(float64(m.ax)-cx, float64(m.ay)-cy) {
				t.Fatal("a streak runs ahead of its star")
			}
		}
		// The largest are the nearest, and none of those may be about to vanish.
		for i, star := range seen {
			off := math.Hypot(float64(star.x)-cx, float64(star.y)-cy)
			places[i] = place{float64(star.x), float64(star.y), float64(star.star.size), off}
			if star.star.size > 2.6 && off < 100 {
				t.Fatalf("a star swells %.0f from the point ahead", off)
			}
		}
		if last != nil && len(places) == len(last) {
			for i, p := range places {
				if was := last[i]; math.Hypot(p.x-was.x, p.y-was.y) < 40 && p.off > was.off && p.size >= was.size {
					grew++
				}
			}
		}
		last = places
		now.seconds += 1.0 / 30
	}
	if grew == 0 {
		t.Error("no star comes nearer")
	}
	var pace effectPace
	pace.follow(1, 100, 3, 0)
	before := 100*3 + pace.ahead
	pace.follow(1, 100, 5, 0)
	if after := 100*5 + pace.ahead; math.Abs(after-before) > 1e-9 {
		t.Errorf("another speed leaps from %.2f to %.2f", before, after)
	}
}

func BenchmarkStarFlight(b *testing.B) {
	now := spaceMoment{sheet: ui.Rect{W: 1920, H: 1200}, seconds: 100, pace: 3, flies: true}
	var seen []spaceSeen
	var marks []backdropMark
	b.ReportAllocs()
	for b.Loop() {
		now.seconds += 1.0 / 30
		seen, marks = now.fly(seen[:0], marks[:0])
	}
	b.ReportMetric(float64(len(seen)), "stars")
	b.ReportMetric(float64(len(marks)), "streaks")
}

// The night sky behind the stars is painted once for a window, and not kept once another
// effect shows.
func TestDeepSkyIsPaintedOnce(t *testing.T) {
	before := shadersRun
	shadersRun = func(*ui.Painter) bool { return true }
	t.Cleanup(func() { shadersRun = before; setBackdrop(appSettings{}) })
	setBackdrop(appSettings{BackdropEffect: "stars"})
	var held *ui.Canvas
	for i, w := range []float32{300, 300, 310} {
		ui.RenderDraw(320, 200, 1, func(p *ui.Painter, _ ui.Rect) {
			sheet := ui.Rect{W: w, H: 200}
			drawDeepSky(p, sheet, spaceMoment{sheet: sheet, seconds: 10})
		})
		if deepSky.canvas == nil || i > 0 && deepSky.canvas != held {
			t.Fatalf("painted anew for a window %.0f wide", w)
		}
		held = deepSky.canvas
	}
	setBackdrop(appSettings{BackdropEffect: "rain"})
	if deepSky.canvas != nil {
		t.Error("it is held though it rains")
	}
}

// Now and then a rock comes by, never many, and it grows from a speck until it is out of
// the window, without a leap. None comes to stars that only drift, or at rest.
func TestRocksPassNowAndThen(t *testing.T) {
	now := spaceMoment{sheet: ui.Rect{W: 1400, H: 900}, pace: defaultStarSpeed, flies: true}
	came, shown := 0, 0
	last := map[float32]spaceRock{}
	const step = 1.0 / 30
	for now.seconds = step; now.seconds < 1800; now.seconds += step {
		rocks, count := now.rocks()
		seen := map[float32]spaceRock{}
		for _, rock := range rocks[:count] {
			seen[rock.seed] = rock
			if was, ok := last[rock.seed]; !ok {
				came++
				if rock.shows > 0.01 {
					t.Fatalf("a rock is there at once at %.1f", now.seconds)
				}
			} else if rock.radius < was.radius || math.Hypot(float64(rock.x-was.x), float64(rock.y-was.y)) > 60 {
				t.Fatalf("a rock leaps at %.1f: %+v to %+v", now.seconds, was, rock)
			}
		}
		for seed, was := range last {
			if _, ok := seen[seed]; !ok && was.x > 0 && was.y > 0 && was.x < 1400 && was.y < 900 {
				t.Fatalf("a rock vanishes in the window at %.1f: %+v", now.seconds, was)
			}
		}
		if count > 0 {
			shown++
		}
		last = seen
	}
	if came < 25 || came > 65 {
		t.Errorf("%d rocks in half an hour", came)
	}
	if share := float64(shown) * step / 1800; share > 0.45 {
		t.Errorf("rocks show for %.0f%% of the time", share*100)
	}
	now.seconds = 0
	if _, count := now.rocks(); count > 0 {
		t.Error("a rock comes while the stars rest")
	}
	now.flies = false
	for now.seconds = 1; now.seconds < 600; now.seconds++ {
		if _, count := now.rocks(); count > 0 {
			t.Fatal("a rock comes to stars that drift")
		}
	}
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
