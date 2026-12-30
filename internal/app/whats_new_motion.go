package app

import (
	"math"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// The motion of the What's new card on Home: its rows slide in one after
// another, a light runs round its edge and the stars by its title twinkle. It
// lasts a few seconds and stops, so a Home left open draws nothing; the pointer
// coming over the card plays it again. Where the system asks for less motion the
// card keeps still.

const (
	newsRowIn   = 420 * time.Millisecond
	newsRowStep = 110 * time.Millisecond
	newsLap     = 2400 * time.Millisecond
	newsLaps    = 2
	newsFade    = 500 * time.Millisecond
)

// newsMotion is when the motion under way began, for how many laps, and whether
// it has ended. The first paint after it is asked for starts it.
type newsMotion struct {
	start time.Time
	laps  int
	over  bool
}

// at is how far the motion is: the laps run, and how strong it shows, 0 once it
// is over.
func (m newsMotion) at(now time.Time) (lap, strength float32) {
	elapsed, length := now.Sub(m.start), time.Duration(m.laps)*newsLap
	if m.start.IsZero() || elapsed < 0 || elapsed >= length {
		return 0, 0
	}
	strength = min(1, float32(elapsed)/float32(newsFade), float32(length-elapsed)/float32(newsFade))
	return float32(elapsed) / float32(newsLap), strength
}

// newsPhase is the motion at this frame, asking for the next one while it runs.
func (a *app) newsPhase(p *ui.Painter) (lap, strength float32) {
	if p.ReduceMotion() || !modalMotionEnabled {
		return 0, 0
	}
	if a.newsIntro.start.IsZero() {
		a.newsIntro = newsMotion{start: p.Now(), laps: max(a.newsIntro.laps, 1)}
	}
	if p.Now().Sub(a.newsIntro.start) < time.Duration(a.newsIntro.laps)*newsLap {
		p.AnimationFrame()
	} else {
		a.newsIntro.over = true
	}
	return a.newsIntro.at(p.Now())
}

// newsCardMotion runs the light round the card's edge.
func (a *app) newsCardMotion(card ui.Element) {
	card.OnHover(safeEvent(func(in bool) {
		// One under way goes on: starting again would make the light jump.
		if in && a.newsIntro.over {
			a.newsIntro = newsMotion{laps: 1}
			card.Repaint()
		}
	}))
	card.DrawOver(safeDraw(func(p *ui.Painter, r ui.Rect) {
		lap, strength := a.newsPhase(p)
		if strength == 0 {
			return
		}
		theme := p.Theme()
		radius := float32(8)
		if theme.Radius <= 0 {
			radius = 0
		}
		edge := roundedPath(ui.Rect{X: r.X + 0.75, Y: r.Y + 0.75, W: r.W - 1.5, H: r.H - 1.5}, chromeRadius(radius))
		light := func(c s.Color, alpha float32) s.Color { return c.Alpha(alpha * strength) }
		violet, warm := s.Hex("#a78bfa"), s.Hex("#f9a8d4")
		sweep := ui.ConicGradient{Angle: float32(math.Mod(float64(lap)*360, 360)), Oklab: true, Stops: []ui.GradientStop{
			{Color: light(theme.Accent, 0), At: 0},
			{Color: light(theme.Accent, 0), At: 0.55},
			{Color: light(theme.Accent, 0.9), At: 0.78},
			{Color: light(violet, 1), At: 0.9},
			{Color: light(warm, 1), At: 0.985},
			{Color: light(warm, 0), At: 1},
		}}
		// A wide faint stroke under a thin bright one glows.
		p.StrokePathConicGradient(edge, 5, ui.ConicGradient{Angle: sweep.Angle, Oklab: true, Stops: []ui.GradientStop{
			{Color: light(violet, 0), At: 0}, {Color: light(violet, 0), At: 0.7}, {Color: light(violet, 0.28), At: 0.97}, {Color: light(violet, 0), At: 1},
		}})
		p.StrokePathConicGradient(edge, 1.75, sweep)
	}))
}

// newsSparkle draws the two stars by the card's title.
func (a *app) newsSparkle() ui.Element {
	return ui.Box().Style(s.Width(16), s.Height(16), s.NoShrink(true)).Draw(safeDraw(func(p *ui.Painter, r ui.Rect) {
		lap, strength := a.newsPhase(p)
		star := func(x, y, size float32, phase float64, color s.Color) {
			// At rest a star is whole; twinkling, it shrinks and comes back.
			wave := float32(0.5 - 0.5*math.Cos(2*math.Pi*(float64(lap)*2+phase)))
			size *= 1 - 0.55*wave*strength
			cx, cy, waist := r.X+x, r.Y+y, size*0.16
			var path ui.Path
			path.MoveTo(cx, cy-size).QuadTo(cx+waist, cy-waist, cx+size, cy).QuadTo(cx+waist, cy+waist, cx, cy+size).
				QuadTo(cx-waist, cy+waist, cx-size, cy).QuadTo(cx-waist, cy-waist, cx, cy-size).Close()
			p.FillPath(&path, color)
		}
		star(6.5, 9, 6.2, 0, p.Theme().Accent)
		star(13, 3.6, 2.9, 0.5, s.Hex("#a78bfa"))
	}))
}

// roundedPath is the outline of a box, from the middle of its top.
func roundedPath(r ui.Rect, radius float32) *ui.Path {
	const k = 0.5523
	c, right, bottom := radius*(1-k), r.X+r.W, r.Y+r.H
	path := new(ui.Path)
	path.MoveTo(r.X+r.W/2, r.Y).LineTo(right-radius, r.Y).CubeTo(right-c, r.Y, right, r.Y+c, right, r.Y+radius).
		LineTo(right, bottom-radius).CubeTo(right, bottom-c, right-c, bottom, right-radius, bottom).
		LineTo(r.X+radius, bottom).CubeTo(r.X+c, bottom, r.X, bottom-c, r.X, bottom-radius).
		LineTo(r.X, r.Y+radius).CubeTo(r.X, r.Y+c, r.X+c, r.Y, r.X+radius, r.Y).Close()
	return path
}
