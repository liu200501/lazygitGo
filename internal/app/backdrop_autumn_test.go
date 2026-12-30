package app

import (
	"math"
	"testing"

	"github.com/egoist/mygo/ui"
)

// autumnAt is the falling leaves as the user has them, seconds after they began.
func autumnAt(tune backdropTune, seconds float64) sceneMoment {
	choice := sceneChoiceOf(appSettings{BackdropTunes: map[string]backdropTune{"leaves": tune}}, "leaves")
	return sceneMoment{choice: *choice, sheet: ui.Rect{W: 1280, H: 800}, seconds: seconds}
}

// Across the ground leaves come to lie on it. From below they grow as they come nearer,
// and none lies anywhere.
func TestLeavesFallInTwoViews(t *testing.T) {
	resting := func(tune backdropTune) (count int) {
		before := map[int]backdropSprite{}
		for _, m := range autumnAt(tune, 200).choice.scene.layOut(autumnAt(tune, 200), nil) {
			before[m.own] = m
		}
		for _, m := range autumnAt(tune, 200.5).choice.scene.layOut(autumnAt(tune, 200.5), nil) {
			if was, ok := before[m.own]; ok && math.Abs(float64(m.y-was.y)) < 0.01 && m.size == was.size {
				count++
			}
		}
		return count
	}
	if lying := resting(backdropTune{}); lying < 20 {
		t.Errorf("%d leaves lie on the ground", lying)
	}
	if lying := resting(backdropTune{Below: true}); lying > 0 {
		t.Errorf("%d leaves lie in the air", lying)
	}
	small, large := math.Inf(1), 0.0
	last := map[int]backdropSprite{}
	for seconds := 100.0; seconds < 104; seconds += 0.1 {
		now := map[int]backdropSprite{}
		for _, m := range autumnAt(backdropTune{Below: true}, seconds).leavesTowards(nil) {
			now[m.own] = m
			small, large = min(small, float64(m.size)), max(large, float64(m.size))
			// One that is much smaller has set out anew.
			if was, ok := last[m.own]; ok && m.size < was.size && m.size > 0.5*was.size {
				t.Fatalf("a leaf shrinks from %.2f to %.2f", was.size, m.size)
			}
		}
		last = now
	}
	if large < 3*small {
		t.Errorf("leaves are %.1f to %.1f large, so none seems to come near", small, large)
	}
}

// They come in flurries, and at any time some are far and some near, soon after the start
// and in a large window too.
func TestLeavesFromBelowComeInFlurriesAndLayers(t *testing.T) {
	for _, sheet := range []ui.Rect{{W: 1280, H: 800}, {W: 2560, H: 1440}} {
		now := autumnAt(backdropTune{Below: true}, 0)
		now.sheet, now.pace = sheet, &effectPace{}
		seen := map[int]float32{}
		var setOut [60]int
		for now.seconds = 0.1; now.seconds < 60; now.seconds += 0.1 {
			sprites := now.leavesTowards(nil)
			for _, m := range sprites {
				if was, ok := seen[m.own]; !ok || m.size < 0.7*was {
					setOut[int(now.seconds)]++
				}
				seen[m.own] = m.size
			}
			if now.seconds > 14 && len(sprites) > 5 {
				// They are sorted by size.
				if far, near := sprites[len(sprites)/10], sprites[len(sprites)-1]; near.size < 2.8*far.size {
					t.Errorf("at %.1f leaves are only %.1f to %.1f large", now.seconds, far.size, near.size)
				}
			}
		}
		most, quiet := 0, 0
		for _, count := range setOut[17:51] {
			most = max(most, count)
		}
		for _, count := range setOut[17:51] {
			if count <= most/4 {
				quiet++
			}
		}
		if most < 5 || quiet < 8 {
			t.Errorf("no flurries in a window %.0f wide: %v set out in each second", sheet.W, setOut)
		}
	}
}

// A gust quickens what falls and a lull holds it up, but nothing goes against the wind.
func TestGustsNeverBlowBack(t *testing.T) {
	for time := 0.0; time < 120; time += 0.01 {
		if quick := (blows(time+0.01) - blows(time)) / 0.01; math.Abs(quick) > 1 {
			t.Fatalf("a gust of %.2f at %.2f", quick, time)
		}
	}
	for name, depths := range map[string]flutterDepths{"petals": petalDepths, "leaves": leafDepths} {
		for at, depth := range depths {
			if depth.gust[0] > depth.speed[0] || depth.gust[1] > depth.speed[1] {
				t.Errorf("gusts blow %s of depth %d back", name, at)
			}
		}
	}
}

// Only the picture of the view that shows is held, and none once another effect does.
func TestAutumnHoldsOnePicture(t *testing.T) {
	before := shadersRun
	shadersRun = func(*ui.Painter) bool { return true }
	t.Cleanup(func() { shadersRun = before; setBackdrop(appSettings{}) })
	settings := appSettings{BackdropEffect: "leaves"}
	setBackdrop(settings)
	var held *ui.Bitmap
	for _, below := range []bool{false, true} {
		ui.RenderDraw(320, 200, 1, func(p *ui.Painter, r ui.Rect) {
			now := autumnAt(backdropTune{Below: below}, 20)
			now.sheet = r
			paintAutumn(p, r, now, now.choice.scene.night, 1)
		})
		view := autumnPictures.view
		if view == nil || view == held || autumnPictures.bough.canvas == nil || (autumnPictures.across.canvas != nil) != below {
			t.Fatalf("no picture of its own, from below %v", below)
		}
		if w, h := view.Size(); w*10 != h*16 || view.Bytes() > 10<<20 {
			t.Errorf("the picture is %d by %d, %d bytes", w, h, view.Bytes())
		}
		held = view
	}
	settings.BackdropEffect = "snow"
	setBackdrop(settings)
	if autumnPictures.view != nil || autumnPictures.bough.canvas != nil || autumnPictures.across.canvas != nil {
		t.Error("the pictures are held though it snows")
	}
}

// What the CPU does for each picture of the effect.
func BenchmarkFlutter(b *testing.B) {
	for name, tune := range map[string]backdropTune{"petals": {}, "leaves": {}, "leaves from below": {Below: true}} {
		scene := "leaves"
		if name == "petals" {
			scene = name
		}
		b.Run(name, func(b *testing.B) {
			choice := sceneChoiceOf(appSettings{BackdropTunes: map[string]backdropTune{scene: tune}}, scene)
			now := sceneMoment{choice: *choice, sheet: ui.Rect{W: 1920, H: 1200}, seconds: 100, pace: &effectPace{}}
			var sprites []backdropSprite
			b.ReportAllocs()
			for b.Loop() {
				now.seconds += 1.0 / 30
				sprites = choice.scene.layOut(now, sprites[:0])
			}
			b.ReportMetric(float64(len(sprites)), "things")
		})
	}
}
