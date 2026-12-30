package space

import (
	"math"
	"testing"

	"github.com/FleetingEcho/lazygitGo/internal/app/effects/draw"
)

// at is the effect at a moment, in a window of a usual size.
func at(t testing.TB, choice Choice, seconds float64) *view {
	t.Helper()
	kept := Chosen
	Chosen = choice
	defer func() { Chosen = kept }()
	return newView(&draw.Canvas{W: 1400, H: 900, Time: seconds, Amount: 1, Dark: true, GPU: true})
}

var (
	flies  = Choice{Forward: true, Speed: usual}
	drifts = Choice{Speed: usual, X: -0.9, Y: 0.45}
	random = Choice{Speed: usual, Random: true}
)

// light is one that light has noted.
type light struct{ x, y, tailX, tailY, size, alpha float64 }

func (v *view) lights() (all []light) {
	for i, r := range v.at {
		d := v.data[i*9:]
		all = append(all, light{r.X + d[0], r.Y + d[1], r.X + d[2], r.Y + d[3], d[4], d[7]})
	}
	return all
}

func TestStarsDriftAndTwinkle(t *testing.T) {
	then, later, end := at(t, drifts, 0), at(t, drifts, 1.0/9), at(t, drifts, 3599)
	for i := range stars[:50] {
		s := &stars[i]
		x0, y0 := then.where(s)
		x1, y1 := later.where(s)
		if x0 == x1 || y0 == y1 || s.shine(0) == s.shine(1) {
			t.Fatalf("a star rested at %v,%v", x0, y0)
		}
		x, y := end.where(s)
		if alpha := s.shine(3599); x < 0 || x > fieldW || y < 0 || y > fieldH || alpha < 0 || alpha > 1 {
			t.Fatalf("a star left the field: %v,%v,%v", x, y, alpha)
		}
	}
}

func TestRandomStarsGoTheirOwnWays(t *testing.T) {
	then, later := at(t, random, 0), at(t, random, 1.0/9)
	headings := map[[2]bool]bool{}
	for i := range stars[:50] {
		s := &stars[i]
		x0, y0 := then.where(s)
		if math.Hypot(x0-s.x, y0-s.y) > 1e-6 {
			t.Fatalf("a star jumped at the start: %v,%v from %v,%v", x0, y0, s.x, s.y)
		}
		x1, y1 := later.where(s)
		headings[[2]bool{x1 > x0, y1 > y0}] = true
	}
	if len(headings) != 4 {
		t.Errorf("stars head %d ways, want all 4 quarters", len(headings))
	}
}

// A nearer star is larger, brighter and faster.
func TestStarsHaveDepth(t *testing.T) {
	for i := 1; i < len(stars); i++ {
		a, b := stars[i-1], stars[i]
		if a.size > b.size {
			a, b = b, a
		}
		if a.size < b.size && (a.speed > b.speed || a.alpha > b.alpha) {
			t.Fatalf("a smaller star is faster or brighter: %+v, %+v", a, b)
		}
	}
}

func TestDriftFillsTheWindow(t *testing.T) {
	meteors, showing := 0, 0
	for step := range 4000 {
		v := at(t, drifts, float64(step)/20)
		v.meteors()
		meteors += max(len(v.at)-showing, 0)
		showing = len(v.at)
		if step%1000 != 0 || step == 0 {
			continue
		}
		v = at(t, drifts, float64(step)/20)
		v.drifts()
		var quarters [4]int
		for _, l := range v.lights() {
			if l.x < -margin || l.y < -margin || l.x > v.c.W+margin || l.y > v.c.H+margin {
				t.Fatalf("a star outside the window: %v,%v", l.x, l.y)
			}
			quarter := 0
			if l.x > v.c.W/2 {
				quarter++
			}
			if l.y > v.c.H/2 {
				quarter += 2
			}
			quarters[quarter]++
		}
		if min(quarters[0], quarters[1], quarters[2], quarters[3]) < 40 {
			t.Errorf("part of the sky is bare at step %d: %v", step, quarters)
		}
	}
	// About one every three seconds.
	if meteors < 40 || meteors > 75 {
		t.Errorf("%d shooting stars in 200 seconds", meteors)
	}
}

// Flying on, every star goes outward from the point ahead, faster and larger as it nears,
// and leaves the window instead of vanishing in it.
func TestStarsComeTowardWhoFlies(t *testing.T) {
	var last []light
	grew := 0
	for step := range 300 {
		v := at(t, flies, 100+float64(step)/30)
		v.nears()
		seen, streaks := v.lights(), 0
		off := func(x, y float64) float64 { return math.Hypot(x-v.x, y-v.y) }
		for i, l := range seen {
			if l.x != l.tailX || l.y != l.tailY {
				streaks++
				if off(l.x, l.y) <= off(l.tailX, l.tailY) {
					t.Fatal("a streak runs ahead of its star")
				}
			}
			if l.size > 2.6 && off(l.x, l.y) < 100 {
				t.Fatalf("a star swells %.0f from the point ahead", off(l.x, l.y))
			}
			if len(last) == len(seen) {
				if was := last[i]; math.Hypot(l.x-was.x, l.y-was.y) < 40 && off(l.x, l.y) > off(was.x, was.y) && l.size >= was.size {
					grew++
				}
			}
		}
		if len(seen) < 300 || len(seen) > 1600 || streaks == 0 {
			t.Fatalf("%d stars and %d streaks show", len(seen), streaks)
		}
		last = seen
	}
	if grew == 0 {
		t.Error("no star comes nearer")
	}
}

// Now and then a rock comes by, never many, and it grows from a speck until it is out of
// the window, without a leap. None comes to stars that only drift, or at rest.
func TestRocksPassNowAndThen(t *testing.T) {
	came, shown := 0, 0
	last := map[float64]rock{}
	const step = 1.0 / 30
	for seconds := step; seconds < 1800; seconds += step {
		rocks := at(t, flies, seconds).rocks()
		seen := map[float64]rock{}
		for _, r := range rocks {
			seen[r.seed] = r
			if was, ok := last[r.seed]; !ok {
				came++
				if r.shows > 0.01 {
					t.Fatalf("a rock is there at once at %.1f", seconds)
				}
			} else if r.radius < was.radius || math.Hypot(r.x-was.x, r.y-was.y) > 60 {
				t.Fatalf("a rock leaps at %.1f: %+v to %+v", seconds, was, r)
			}
		}
		for seed, was := range last {
			if _, ok := seen[seed]; !ok && was.x > 0 && was.y > 0 && was.x < 1400 && was.y < 900 {
				t.Fatalf("a rock vanishes in the window at %.1f: %+v", seconds, was)
			}
		}
		if len(rocks) > 0 {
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
	rests := at(t, flies, 100)
	rests.c.Resting = true
	if len(rests.rocks()) > 0 {
		t.Error("a rock comes while the stars rest")
	}
	for seconds := 1.0; seconds < 600; seconds++ {
		if len(at(t, drifts, seconds).rocks()) > 0 {
			t.Fatal("a rock comes to stars that drift")
		}
	}
}

func BenchmarkSpace(b *testing.B) {
	for name, choice := range map[string]Choice{"forward": flies, "drift": drifts} {
		b.Run(name, func(b *testing.B) {
			b.ReportAllocs()
			seconds := 100.0
			for b.Loop() {
				seconds += 1.0 / Rate
				v := at(b, choice, seconds)
				if choice.Forward {
					v.nears()
					v.dust()
				} else {
					v.drifts()
				}
			}
		})
	}
}
