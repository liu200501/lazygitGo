package app

import (
	"math"
	"testing"

	"github.com/FleetingEcho/lazygitGo/internal/app/effects/draw"
)

// lanternSink keeps where the lanterns are.
type lanternSink struct {
	draw.Sink
	at []draw.Point
}

func (l *lanternSink) ShadeMany(_ string, at []draw.Rect, data []float64, stride int, _ map[string][]float64, _ []*draw.Picture) {
	for i, r := range at {
		l.at = append(l.at, draw.Point{r.X + data[i*stride], r.Y + data[i*stride+1]})
	}
}

// lanternRun is an effect that the user watches, and whose settings change.
type lanternRun struct {
	seconds, speed, amount, w, h float64
	way                          string
	pace                         effectPace
	kept                         lanternPace
}

func (l *lanternRun) next() []draw.Point {
	l.seconds += 1.0 / 30
	l.pace.follow(1, l.seconds, l.speed, 0)
	sink := &lanternSink{}
	l.kept.draw(lanternRise{way: l.way, turn: 1, seconds: l.seconds},
		&draw.Canvas{W: l.w, H: l.h, Time: l.seconds*l.speed + l.pace.ahead, Amount: l.amount, GPU: true, To: sink})
	return sink.at
}

// The sky fills with one lantern after another, at first and when there are to
// be more, and those that are too many rise to the end of their way.
func TestLanternsSetOutOneByOne(t *testing.T) {
	sky, count := &lanternRun{speed: 1, amount: 1, w: 2560, h: 1400, way: "up"}, 0
	run := func(until float64) {
		t.Helper()
		for sky.seconds < until {
			n := len(sky.next())
			if n > count+2 || n < count-3 {
				t.Fatalf("from %d to %d lanterns at once at %.1f seconds", count, n, sky.seconds)
			}
			count = n
		}
	}
	for _, c := range []struct {
		seconds     float64
		least, most int
	}{{3, 1, 1}, {10, 2, 3}, {20, 4, 8}, {30, 8, 14}, {60, 25, 45}, {200, 200, 260}} {
		if run(c.seconds); count < c.least || count > c.most {
			t.Errorf("%d lanterns after %v seconds, want %d to %d", count, c.seconds, c.least, c.most)
		}
	}
	full := count
	sky.amount = 2
	if run(210); count < full+5 || count > full+25 {
		t.Errorf("from %d to %d lanterns 10 seconds after there are to be more", full, count)
	}
	sky.amount = 0.5
	if run(400); count > full/2+2 {
		t.Errorf("%d lanterns are left of %d", count, full)
	}
	sky.amount = 1
	if run(600); count < full-2 {
		t.Errorf("%d lanterns came back, want %d", count, full)
	}
}

// Another speed, or another way to rise, changes what comes and not where lanterns are.
func TestLanternSettingsDoNotMakeThemLeap(t *testing.T) {
	sky := &lanternRun{speed: 1, amount: 1, w: 1280, h: 800, way: "up"}
	for range 300 * 30 {
		sky.next()
	}
	leaps := func(before, after []draw.Point) (count int) {
		for _, a := range after {
			nearest := math.Inf(1)
			for _, b := range before {
				nearest = min(nearest, math.Hypot(a[0]-b[0], a[1]-b[1]))
			}
			if nearest > 8 {
				count++
			}
		}
		return count
	}
	for _, change := range []func(){func() { sky.speed = 3 }, func() { sky.speed = 0.25 }, func() { sky.way = "up-right" }, func() { sky.speed = 1 }, func() { sky.way = "random" }} {
		before := sky.next()
		change()
		after := sky.next()
		if n, gone := leaps(before, after), leaps(after, before); n > 1 || gone > 1 {
			t.Errorf("%d of %d lanterns leap and %d are gone", n, len(after), gone)
		}
		for range 20 * 30 {
			sky.next()
		}
	}
}
