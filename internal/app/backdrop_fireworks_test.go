package app

import (
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func TestFireworksFollowOneAnother(t *testing.T) {
	sheet := ui.Rect{W: 1280, H: 800}
	scene := backdropScenes["fireworks"]
	const rate = 10
	var kinds [fireworkComet + 1]bool
	flowers, dark, longest, most := 0, 0, 0, 0
	var sparks []fireworkSpark
	for step := range 600 * rate {
		now := sceneMoment{sheet: sheet, seconds: float64(step) / rate, choice: sceneChoice{scene: scene, speed: 1, amount: 1}}
		sparks = now.layOutFireworks(sparks[:0], scene.night)
		most = max(most, len(sparks))
		open := false
		for _, m := range sparks {
			if m.tail < 0 || m.head < 0 || m.head > 1 || m.width <= 0 {
				t.Fatalf("at %v: %+v", now.seconds, m)
			}
			if m.glow {
				open = true
			} else if m.bx < -sheet.W*0.2 || m.bx > sheet.W*1.2 || m.by > sheet.H+1 {
				t.Fatalf("at %v a spark is far outside the window: %+v", now.seconds, m)
			}
		}
		if step == 0 && !open {
			t.Error("the sky is dark where the effect stands still")
		}
		if open {
			flowers++
			dark = 0
		} else if dark++; dark > longest {
			longest = dark
		}
	}
	for show := range 8 {
		now := sceneMoment{sheet: sheet, choice: sceneChoice{speed: 1, amount: 1}}
		now.fireworkProgram(show, scene.night, func(opens float64, shell fireworkShell) {
			kinds[shell.kind] = true
			if opens < shell.climbs || opens+5.5 > fireworkShowEnd {
				t.Errorf("show %d: a shell opens at %.1f, too near its ends", show, opens)
			}
		})
	}
	for kind, seen := range kinds {
		if !seen {
			t.Errorf("no firework of kind %d", kind)
		}
	}
	t.Logf("a flower is open %d%% of the time, the longest dark lasts %.1fs, at most %d sparks", flowers*100/(600*rate), float64(longest)/rate, most)
	if longest > 9*rate {
		t.Errorf("nothing for %v seconds", longest/rate)
	}
	if most > 7000 {
		t.Errorf("%d sparks at once", most)
	}
}

func TestRandomFireworksNeverEndOrRepeat(t *testing.T) {
	sheet := ui.Rect{W: 1280, H: 800}
	scene := backdropScenes["fireworks"]
	// sky is what is in it at a moment.
	sky := func(seconds, amount float64, seed int) []fireworkSpark {
		now := sceneMoment{sheet: sheet, seconds: seconds, choice: sceneChoice{scene: scene, speed: 1, amount: amount, random: true, seed: seed}}
		return now.layOutFireworks(nil, scene.night)
	}
	for seed := range 5 {
		if len(sky(0, 1, seed*7919)) < 40 {
			t.Error("the sky is dark where the effect stands still")
		}
	}
	const rate = 10
	// An hour in, as at the start, and at the most the user can ask for.
	for _, from := range []float64{0, 3600, 1e6} {
		dark, longest, most := 0, 0, 0
		for step := range 300 * rate {
			sparks := sky(from+float64(step)/rate, 1, 42)
			most = max(most, len(sparks))
			if len(sparks) > 0 {
				dark = 0
			} else if dark++; dark > longest {
				longest = dark
			}
		}
		t.Logf("from %v: the longest dark lasts %.1fs, at most %d sparks", from, float64(longest)/rate, most)
		if longest > 6*rate || most > 7000 {
			t.Errorf("from %v: dark for %d tenths, %d sparks", from, longest, most)
		}
	}
	if slices.Equal(sky(100, 1, 1), sky(100, 1, 2)) {
		t.Error("two runs of the app show the same")
	}
	// No shell comes again: each has a place of its own.
	places := map[float64]bool{}
	now := sceneMoment{sheet: sheet, choice: sceneChoice{speed: 1, amount: 1, random: true}}
	now.fireworksAtRandom(5000, scene.night, func(_ float64, shell fireworkShell) { places[shell.x] = true })
	now.fireworksAtRandom(9000, scene.night, func(_ float64, shell fireworkShell) {
		if places[shell.x] {
			t.Error("a shell came again")
		}
	})
}

// Both shows begin with an empty sky at any speed, and the first shell climbs
// before anything is open. At random too, none is left from before the beginning.
func TestFireworksBeginWithAnEmptySky(t *testing.T) {
	scene := backdropScenes["fireworks"]
	for _, random := range []bool{false, true} {
		for _, amount := range []float64{minTune, 1, maxTune} {
			for _, speed := range []float64{minTune, 1, maxTune} {
				for seed := range 30 {
					now := sceneMoment{sheet: ui.Rect{W: 1280, H: 800}, choice: sceneChoice{scene: scene, speed: speed, amount: amount, random: random, seed: seed}}
					lit := func(seconds float64) (sparks, open int) {
						now.seconds = seconds
						for _, spark := range now.layOutFireworks(nil, scene.night) {
							if spark.glow {
								open++
							}
							sparks++
						}
						return sparks, open
					}
					name := fmt.Sprintf("random %v, amount %v, speed %v", random, amount, speed)
					for _, at := range []float64{0.03, 0.4, 0.8} {
						if sparks, _ := lit(at); sparks != 0 {
							t.Fatalf("%s: %d sparks after %v seconds", name, sparks, at)
						}
					}
					if _, open := lit(1.3); open != 0 {
						t.Fatalf("%s: a shell is open after 1.3 seconds", name)
					}
					if sparks, _ := lit(2); sparks == 0 {
						t.Fatalf("%s: nothing in the sky after 2 seconds", name)
					}
					if sparks, _ := lit(0); sparks == 0 {
						t.Fatalf("%s: standing still, it shows nothing", name)
					}
				}
			}
		}
	}
}

// The festival opens when it is chosen, however long another effect has run, and
// goes on when only its look changes.
func TestFireworksOpenWhenChosen(t *testing.T) {
	t.Cleanup(func() { setBackdrop(appSettings{}) })
	a, tt, _ := newScreenshotHarness(t, true)
	run := func(seconds int) {
		redraw()
		tt.Frame()
		for range seconds * 30 {
			tt.Advance(time.Second / 30)
		}
	}
	var chosen time.Time
	choose := func(effect string) {
		a.settings.BackdropEffect = effect
		a.settingsChanged()
		chosen = a.keyWindow.Now()
	}
	// The show is as far along as the time since it was chosen.
	check := func(when string) {
		t.Helper()
		at, want := backdropClock.seconds, a.keyWindow.Now().Sub(chosen).Seconds()
		if at < want-0.3 || at > want+0.3 {
			t.Errorf("%s the show is at %.1f seconds, want %.1f", when, at, want)
		}
	}
	for _, before := range []string{"rain", "aurora", ""} {
		choose(before)
		run(7)
		choose("fireworks")
		run(1)
		check("after " + before)
	}
	a.settings.BackdropTunes = map[string]backdropTune{"fireworks": {Amount: 2}}
	a.settingsChanged()
	run(2)
	check("with another amount")

	// It opens on a dark sky and has its first shells soon after.
	scene := backdropScenes["fireworks"]
	sky := func(since float64) int {
		now := sceneMoment{sheet: ui.Rect{W: 1280, H: 800}, seconds: since, choice: sceneChoice{scene: scene, speed: 1, amount: 1}}
		return len(now.layOutFireworks(nil, scene.night))
	}
	if sky(0.05) != 0 || sky(6) == 0 {
		t.Errorf("the show opens with %d sparks and has %d after six seconds", sky(0.05), sky(6))
	}
}

// The finale is the most there is to lay out for one picture.
func BenchmarkLayOutFireworksFinale(b *testing.B) {
	scene := backdropScenes["fireworks"]
	var sparks []fireworkSpark
	b.ReportAllocs()
	for i := range b.N {
		now := sceneMoment{sheet: ui.Rect{W: 1280, H: 800}, seconds: fireworkLast + float64(i%20)/10, choice: sceneChoice{scene: scene, speed: 1, amount: 1}}
		sparks = now.layOutFireworks(sparks[:0], scene.night)
	}
}
