// Space: a black sky full of small stars, and before it others that move. They come toward
// you as you fly on, with fine dust that passes closer still and now and then a rock that
// tumbles by, or they drift across the window, with shooting stars.
//
// This is the whole effect in one file, and what the app itself runs for the effect Space.
// Change what you like, and see it in the preview: Chosen is the place to begin.
package space

import (
	"math"

	"github.com/FleetingEcho/lazygitGo/internal/app/effects/draw"
)

// Rate is how many pictures show in a second.
const Rate = 30

// Choice is what the user chooses for the effect.
type Choice struct {
	// Forward has the stars come toward you, and not drift.
	Forward bool
	// Speed is how fast they move.
	Speed float64
	// X and Y are the way they drift. With Random every star takes a way of its own.
	X, Y   float64
	Random bool
	// Ahead and Sway make up for a change of Speed on the way, so that nothing leaps.
	Ahead, Sway float64
}

// Chosen is the choice of now. The app sets it from its Settings.
var Chosen = Choice{Forward: true, Speed: 3, X: -0.9, Y: 0.45}

const (
	// starArea is the area of the window for each star that comes toward you, of which
	// two of three pass outside of what it shows, and dustArea that for a grain of dust.
	starArea, starMost = 800.0, 5000.0
	dustArea, dustMost = 16000.0, 260.0
	// starLasts, dustLasts and rockLasts are how long a thing is on its way, in seconds
	// at a speed of 1, or for a rock at the usual speed.
	starLasts, dustLasts, rockLasts = 36.0, 12.0, 13.0
	// Things set out at a distance of 1, and these are how near they come. The nearer,
	// the larger they are seen.
	starNear, dustNear, rockNear = 0.04, 0.10, 0.07
	// comesUp is how long it takes for all the stars to come out, in seconds.
	comesUp = 7.0
	// margin is how far outside the window a star may still show, by its glow.
	margin = 24.0
	usual  = 3.0
)

// noise is a fixed number from 0 to 1 for each pair.
func noise(a, b int) float64 {
	v := uint64(a)*0x9e3779b97f4a7c15 ^ uint64(b)*0xbf58476d1ce4e5b9
	v ^= v >> 31
	v *= 0x94d049bb133111eb
	v ^= v >> 29
	return float64(v>>11) / (1 << 53)
}

// ease goes from 0 to 1 as x does, slowly at both ends.
func ease(x float64) float64 {
	x = min(max(x, 0), 1)
	return x * x * (3 - 2*x)
}

// Most stars are white; some burn blue, some gold, a few orange.
var (
	nightTints = [4]draw.Color{draw.Hex("#ffffff"), draw.Hex("#bcd2ff"), draw.Hex("#ffe9c4"), draw.Hex("#ffcfa3")}
	dayTints   = [4]draw.Color{draw.Hex("#4a5160"), draw.Hex("#41598c"), draw.Hex("#7d6a45"), draw.Hex("#8a6148")}
)

func tints(c *draw.Canvas) [4]draw.Color {
	if c.Dark {
		return nightTints
	}
	return dayTints
}

// tintOf is the number of a star's color, for a number from 0 to 1.
func tintOf(roll float64) int {
	switch {
	case roll < 0.32:
		return 1
	case roll < 0.46:
		return 2
	case roll < 0.51:
		return 3
	}
	return 0
}

// The sky far off never moves, so it is painted once. It is for dark themes.
const skyW, skyH = 2560, 1600

var sky = draw.NewPicture(skyW, skyH, func(c *draw.Canvas) {
	if !c.Dark {
		return
	}
	// Space is black, with no air to color it.
	c.Box(draw.Rect{W: skyW, H: skyH}, 0, draw.Hex("#030304"))
	for i := range 9000 {
		x, y := skyW*noise(i, 1), skyH*noise(i, 2)
		// They stand closer together in some places than in others.
		many := 0.5 + 0.28*math.Sin(x/310+1.3*math.Sin(y/270)) + 0.22*math.Sin(y/190+x/520+2)
		if noise(i, 3) > 0.25+0.75*many {
			continue
		}
		might := math.Pow(noise(i, 4), 5)
		c.Circle(x, y, 0.55+0.75*might, nightTints[tintOf(noise(i, 5))].Alpha(0.14+0.24*noise(i, 6)+0.6*might))
	}
})

// view is a picture of the window as it is laid out.
type view struct {
	c *draw.Canvas
	Choice
	// gone is how far the stars have moved, and x and y the point ahead, which sways a
	// little, as the way there is never quite straight.
	gone, x, y float64
	// at and data are the lights to draw, see starShader.
	at   []draw.Rect
	data []float64
}

func newView(c *draw.Canvas) *view {
	v := &view{c: c, Choice: Chosen, at: make([]draw.Rect, 0, 1200), data: make([]float64, 0, 1200*9)}
	v.gone = c.Time*v.Speed + v.Ahead
	v.x = c.W * (0.5 + 0.055*math.Sin(v.gone*0.031) + 0.02*math.Sin(v.gone*0.073+1))
	v.y = c.H * (0.47 + 0.05*math.Sin(v.gone*0.023+2))
	return v
}

func Effect(c *draw.Canvas) {
	v := newView(c)
	if c.Dark {
		shows := ease(c.Time / 3.5)
		if c.Resting {
			shows = 1
		}
		k := max(c.W/skyW, c.H/skyH)
		c.Draw(sky, draw.Rect{W: skyW, H: skyH}, draw.Rect{W: skyW * k, H: skyH * k}, shows, false)
	}
	if v.Forward {
		v.nears()
		v.dust()
	} else {
		v.drifts()
		v.meteors()
	}
	if len(v.at) > 0 {
		values := map[string][]float64{}
		for i, name := range []string{"White", "Blue", "Gold", "Orange"} {
			ink := tints(c)[i]
			values[name] = []float64{float64(ink.R) / 255, float64(ink.G) / 255, float64(ink.B) / 255}
		}
		c.ShadeMany(starShader, v.at, v.data, 9, values)
	}
	if c.Dark && c.GPU {
		for _, r := range v.rocks() {
			reach := rockReach * r.radius
			c.Shade(rockShader, draw.Rect{X: r.x - reach, Y: r.y - reach, W: 2 * reach, H: 2 * reach},
				map[string][]float64{"Shows": {r.shows}, "Spin": {r.spinA, r.spinB}, "Seed": {r.seed}})
		}
	}
}

// out is how far star i has come out, the bright ones first.
func (v *view) out(i int, might float64) float64 {
	if v.c.Resting || v.c.Time >= comesUp {
		return 1
	}
	return ease((v.c.Time/comesUp*1.4 - noise(i, 9)*(1.1-might)) / 0.4)
}

// past is where a thing is seen that set out at x and y from the point ahead and has
// come as near as z.
func (v *view) past(x, y, z float64) draw.Point { return draw.Point{v.x + x/z, v.y + y/z} }

// clear keeps a thing off the point ahead: one that came straight on would swell before
// you and vanish.
func (v *view) clear(x, y, near float64) (float64, float64) {
	least := near * 1.25 * math.Sqrt(v.c.W*v.c.W+v.c.H*v.c.H) / 2
	if off := max(math.Sqrt(x*x+y*y), 0.01); off < least {
		return x / off * least, y / off * least
	}
	return x, y
}

func (v *view) outside(p draw.Point, room float64) bool {
	return p[0] < -room || p[1] < -room || p[0] > v.c.W+room || p[1] > v.c.H+room
}

// nears lays out the stars that come toward you. Each keeps its own line past the window:
// far off it is faint and all but stands still, and it grows and quickens as it nears.
func (v *view) nears() {
	c := v.c
	for i := range int(min(c.W*c.H/starArea, starMost) * min(c.Amount, 2)) {
		// A star sets out again and again, each time on another line.
		turns := v.gone/starLasts + noise(i, 11)
		turn := math.Floor(turns)
		on := turns - turn
		z := 1 - (1-starNear)*on
		n := i + int(turn)*7919
		x, y := v.clear((noise(n, 12)-0.5)*c.W*1.16, (noise(n, 13)-0.5)*c.H*1.16, starNear)
		at := v.past(x, y, z)
		if v.outside(at, margin) {
			continue
		}
		// Most are faint and a few bright.
		might := noise(n, 14)
		might *= might * math.Sqrt(might)
		alpha := min((0.22+0.78*might)*(0.50+0.34/z), 1) * ease(on/0.16) * v.out(i, might)
		if z > 0.4 {
			// Only far off do they twinkle.
			alpha *= 1 - 0.35*(z-0.4)/0.6*(0.5+0.5*math.Sin(v.twinkle()*(0.5+1.3*noise(n, 15))+7*noise(n, 16)))
		}
		// Those that pass close by draw a very short streak, as they would to the eye.
		tail := at
		if z < 0.24 {
			tail = v.past(x, y, z+0.04*v.Speed/starLasts)
		}
		size := min((0.50+0.75*might)*(0.80+0.24/z), 2.7)
		halo := 0.0
		if size > 1.25 {
			halo = 3.2 * size
		}
		v.light(at, tail, size, halo, 0, alpha, tintOf(noise(n, 17)))
	}
}

// twinkle is the time that the stars twinkle by. It follows the speed only in part: at
// that itself they would flicker.
func (v *view) twinkle() float64 { return v.c.Time*math.Sqrt(v.Speed) + v.Sway }

// dust lays out the dust, which is too fine to see until it is near.
func (v *view) dust() {
	c := v.c
	for i := range int(min(c.W*c.H/dustArea, dustMost) * c.Amount) {
		turns := v.gone/dustLasts + noise(i, 31)
		turn := math.Floor(turns)
		on := turns - turn
		z := 1 - (1-dustNear)*on
		n := i + int(turn)*6101
		x, y := v.clear((noise(n, 32)-0.5)*c.W, (noise(n, 33)-0.5)*c.H, dustNear)
		if at := v.past(x, y, z); !v.outside(at, 0) {
			v.light(at, v.past(x, y, min(z+0.025*v.Speed/dustLasts, 1)), 0.55+0.45*noise(n, 34), 0, 0,
				(0.12+0.22*noise(n, 35))*ease((on-0.25)/0.45)*v.out(i, 0.5), 2*int(2*noise(n, 35)))
		}
	}
}

// The stars that drift lie on a field that is larger than most windows and comes round at
// its edges, one in every driftArea of it.
const fieldW, fieldH, driftArea = 3840.0, 2400.0, 1700.0

// star is one that drifts.
type star struct {
	// x and y are its place on the field, and size is the radius of its heart. halo is
	// how far its glow reaches, and cross its rays; most have neither.
	x, y, size, alpha, halo, cross float64
	tint                           int
	speed                          float64
	// pulse is how fast it twinkles, from phase on, and depth how much of its light comes
	// and goes.
	pulse, phase, depth float64
}

// How large, bright and fast a star is all follow from how near it is, in four depths
// apart from each other: the faint ones all but stand still behind those that pass.
var stars = func() []star {
	const many = fieldW * fieldH / driftArea
	stars := make([]star, int(math.Floor(many)))
	for i := range stars {
		near := noise(i, 63)
		s := star{x: fieldW * noise(i, 61), y: fieldH * noise(i, 62), pulse: 0.5 + 1.3*noise(i, 64), phase: 2 * math.Pi * noise(i, 65), tint: tintOf(noise(i, 66))}
		switch roll := noise(i, 67); {
		case roll < 0.012:
			s.size, s.alpha, s.speed, s.depth = 1.9+0.5*near, 1, 11+3*near, 0.3
			s.halo, s.cross = 7+2*near, 13+6*near
		case roll < 0.060:
			s.size, s.alpha, s.speed, s.depth = 1.3+0.3*near, 0.85+0.1*near, 6+2*near, 0.4
			s.halo = 4 + near
		case roll < 0.250:
			s.size, s.alpha, s.speed, s.depth = 0.9+0.2*near, 0.55+0.25*near, 2.8+near, 0.5
		default:
			s.size, s.alpha, s.speed, s.depth = 0.6+0.15*near, 0.24+0.26*near, 0.8+0.6*near, 0.55
		}
		stars[i] = s
	}
	return stars
}()

// round brings a place back into a field of a size.
func round(v, size float64) float64 { return v - size*math.Floor(v/size) }

// where is the place of a star on the field.
func (v *view) where(s *star) (x, y float64) {
	t := 3 * v.gone
	dx, dy := t*s.speed*v.X, t*s.speed*v.Y
	if v.Random {
		// A way of the star's own, and two slow swings that bend it.
		sin, cos := math.Sincos(s.phase * 7.13)
		swing := 18 * math.Sqrt(s.speed/5)
		dx = t*s.speed*cos + swing*(math.Sin(t*0.21+s.phase)-math.Sin(s.phase))
		dy = t*s.speed*sin + swing*(math.Sin(t*0.17+s.phase*3)-math.Sin(s.phase*3))
	}
	return round(s.x+dx, fieldW), round(s.y+dy, fieldH)
}

// shine is how bright a star is. Two waves out of step never settle into a beat, as air
// does not.
func (s *star) shine(t float64) float64 {
	wave := math.Sin(t*s.pulse+s.phase) * math.Sin(t*s.pulse*0.37+s.phase*2.3)
	return s.alpha * (1 - s.depth*(0.5+0.5*wave))
}

// drifts lays out the stars that drift.
func (v *view) drifts() {
	t := v.twinkle()
	for i := range int(float64(len(stars)) * min(v.c.Amount, 1)) {
		s := &stars[i]
		x, y := v.where(s)
		// The far edge comes round to show before the near one.
		if x > fieldW-margin {
			x -= fieldW
		}
		if y > fieldH-margin {
			y -= fieldH
		}
		if at := (draw.Point{x, y}); !v.outside(at, margin) {
			v.light(at, at, s.size, s.halo, s.cross, s.shine(t)*v.out(i, s.alpha), s.tint)
		}
	}
}

// meteorTurns are the seconds between the shooting stars of a few series that run side by
// side, so that they come at no regular time. Each lasts meteorTime.
var meteorTurns = []float64{6, 8.5, 13}

const meteorTime = 0.9

// meteors lays out the shooting stars: none while the sky rests, and none before the stars
// are out.
func (v *view) meteors() {
	if v.c.Resting {
		return
	}
	for series, every := range meteorTurns {
		turn := math.Floor(v.c.Time / every)
		of := func(k int) float64 { return noise(int(turn), 100+20*series+k) }
		began := (turn + of(0)*(1-meteorTime/every)) * every
		on := (v.c.Time - began) / meteorTime
		if on <= 0 || on >= 1 || of(1) > 0.85 || began < comesUp {
			continue
		}
		sin, cos := math.Sincos((18 + 20*of(2)) * math.Pi / 180)
		// Those of the same time fall the same way, as in a shower.
		aside := 0.38
		if noise(int(began/45), 99) < 0.5 {
			cos, aside = -cos, 0.62
		}
		// Most are slight, a few long and bright.
		might := of(3) * of(3)
		head := (300 + 320*might) * on
		tail := max(head-(125+95*might)*math.Sin(math.Pi*min(on+0.2, 1)), 0)
		x, y := v.c.W*(aside+0.8*(of(4)-0.5)), v.c.H*0.6*of(5)
		v.light(draw.Point{x + head*cos, y + head*sin}, draw.Point{x + tail*cos, y + tail*sin}, 1.1+0.5*might, 0, 0, (0.85+0.15*might)*math.Sin(math.Pi*on), 0)
	}
}

// light notes a point of light at a place, with a streak to its tail.
func (v *view) light(at, tail draw.Point, size, halo, cross, alpha float64, tint int) {
	if alpha < 0.01 {
		return
	}
	if !v.c.GPU {
		ink := tints(v.c)[tint]
		v.c.Circle(at[0], at[1], 0.85*size, ink.Alpha(alpha))
		if math.Hypot(at[0]-tail[0], at[1]-tail[1]) > 3 {
			v.c.Line(size, ink.Alpha(0.35*alpha), at, tail)
		}
		return
	}
	reach := max(2.5*size, 2.2*halo, cross) + 1
	x, y := math.Floor(min(at[0], tail[0])-reach), math.Floor(min(at[1], tail[1])-reach)
	v.at = append(v.at, draw.Rect{X: x, Y: y, W: math.Ceil(max(at[0], tail[0])+reach) - x, H: math.Ceil(max(at[1], tail[1])+reach) - y})
	v.data = append(v.data, at[0]-x, at[1]-y, tail[0]-x, tail[1]-y, size, halo, cross, alpha, float64(tint))
}

// starShader draws a star: a small bright heart, a halo round the brighter ones, for the
// brightest the fine cross that a lens gives them, and the streak.
const starShader = `package main

var Strength float
var White vec3
var Blue vec3
var Gold vec3
var Orange vec3

func Fragment(dst vec4, pos vec2) vec4 {
	p := pos - vec2(instanceData(0), instanceData(1))
	back := vec2(instanceData(2), instanceData(3)) - vec2(instanceData(0), instanceData(1))
	size := instanceData(4)
	halo := instanceData(5)
	cross := instanceData(6)
	d := dot(p, p)
	v := exp(-d / (size * size))
	if halo > 0 {
		v += 0.22 * exp(-d/(halo*halo))
	}
	if cross > 0 {
		q := abs(p)
		v += 0.55 * exp(-q.y*q.y/0.12) * pow(max(1-q.x/cross, 0), 2)
		v += 0.55 * exp(-q.x*q.x/0.12) * pow(max(1-q.y/cross, 0), 2)
	}
	long := dot(back, back)
	if long > 9 {
		on := clamp(dot(p, back)/long, 0, 1)
		off := p - back*on
		v += 0.7 * (1 - on) * (1 - on) * exp(-dot(off, off)/(0.5*size*size))
	}
	tint := White
	if instanceData(8) > 2.5 {
		tint = Orange
	} else if instanceData(8) > 1.5 {
		tint = Gold
	} else if instanceData(8) > 0.5 {
		tint = Blue
	}
	return vec4(tint, 1) * min(v, 1) * min(instanceData(7)*Strength, 1)
}
`

// rock is one of the moment.
type rock struct {
	x, y, radius float64
	// shows is how far it has come out of the dark, spinA and spinB how it has turned,
	// and seed what shape it has.
	shows, spinA, spinB, seed float64
}

// rockTurns are the seconds between the rocks of two series, as meteorTurns are. In a
// quarter of the turns none comes.
var rockTurns = []float64{47, 71}

// rockReach is how far from its middle a rock may bulge, in radii.
const rockReach = 1.4

// rocks are those that pass now, which hide the stars behind them.
func (v *view) rocks() (rocks []rock) {
	c := v.c
	if c.Resting || !v.Forward {
		return nil
	}
	run := v.gone / usual
	for series, every := range rockTurns {
		turn := math.Floor(run / every)
		of := func(k int) float64 { return noise(int(turn), 50+20*series+k) }
		began := (turn + of(0)*(1-rockLasts/every)) * every
		on := (run - began) / rockLasts
		if on <= 0 || on >= 1 || of(1) < 0.25 || began < comesUp {
			continue
		}
		z := 1 - (1-rockNear)*on
		// It goes by to one side, and leaves the window before it is as near as it gets.
		sin, cos := math.Sincos(2 * math.Pi * of(2))
		aside := 0.13 + 0.12*of(3)
		at := v.past(cos*aside*c.W, sin*aside*c.H, z)
		r := rock{x: at[0], y: at[1], radius: (4.2 + 7.5*of(4)*of(4)) * min(max(c.H/900, 0.7), 1.6) / z, shows: ease(on / 0.35),
			spinA: 6*of(5) + on*rockLasts*(0.25+0.35*of(6)), spinB: 6*of(7) + on*rockLasts*(0.12+0.25*of(8)), seed: 40 * of(9)}
		if !v.outside(at, rockReach*r.radius) {
			rocks = append(rocks, r)
		}
	}
	return rocks
}

// rockShader draws a rock: a lump with dents, lit by a sun off to one side. It walks along
// the line of sight until it meets the rock.
const rockShader = `package main

var Strength float
var Shows float
var Spin vec2
var Seed float

func hash(p vec3) float {
	q := fract(p * 0.1031)
	q += dot(q, q.zyx+31.32)
	return fract((q.x + q.y) * q.z)
}

func noise(p vec3) float {
	i := floor(p)
	f := fract(p)
	f = f * f * (3 - 2*f)
	near := mix(mix(hash(i), hash(i+vec3(1, 0, 0)), f.x), mix(hash(i+vec3(0, 1, 0)), hash(i+vec3(1, 1, 0)), f.x), f.y)
	far := mix(mix(hash(i+vec3(0, 0, 1)), hash(i+vec3(1, 0, 1)), f.x), mix(hash(i+vec3(0, 1, 1)), hash(i+vec3(1, 1, 1)), f.x), f.y)
	return mix(near, far, f.z)
}

// spun is a point as the rock has it, which tumbles.
func spun(p vec3) vec3 {
	a := vec3(p.x*cos(Spin.x)+p.z*sin(Spin.x), p.y, p.z*cos(Spin.x)-p.x*sin(Spin.x))
	return vec3(a.x, a.y*cos(Spin.y)-a.z*sin(Spin.y), a.y*sin(Spin.y)+a.z*cos(Spin.y))
}

// away is about how far a point is from the rock.
func away(at vec3) float {
	p := spun(at)
	lump := length(p*vec3(0.86, 1.12, 1.0)) - 0.88
	lump += (noise(p*1.5+Seed) - 0.5) * 0.62
	// Dents where something struck it.
	lump += smoothstep(0.62, 0.80, noise(p*2.7+Seed+9)) * 0.10
	lump += (noise(p*6+Seed) - 0.5) * 0.09
	return lump * 0.62
}

func Fragment(dst vec4, pos vec2) vec4 {
	q := (pos/rectSize()*2 - 1) * 1.4
	if length(q) > 1.4 {
		return vec4(0)
	}
	pixel := 2.8 / rectSize().x / pixelScale()
	far := 0.0
	least := 9.0
	hit := false
	for i := 0; i < 34; i++ {
		if !hit && far < 2.9 {
			d := away(vec3(q.x, q.y, far-1.45))
			least = min(least, d)
			if d < 0.004 {
				hit = true
			} else {
				far += d
			}
		}
	}
	cover := 1.0
	if !hit {
		cover = 1 - smoothstep(0.004, 0.004+pixel, least)
	}
	if cover <= 0 {
		return vec4(0)
	}
	at := vec3(q.x, q.y, far-1.45)
	d := away(at)
	n := normalize(vec3(away(at+vec3(0.02, 0, 0))-d, away(at+vec3(0, 0.02, 0))-d, away(at+vec3(0, 0, 0.02))-d))
	p := spun(at)
	grain := noise(p*17+Seed)*0.6 + noise(p*34+Seed)*0.4
	face := mix(vec3(0.34, 0.30, 0.27), vec3(0.52, 0.48, 0.43), noise(p*3+Seed+4)) * (0.70 + 0.60*grain)
	sun := max(dot(n, normalize(vec3(-0.70, -0.55, -0.35))), 0)
	// Its dark side has only the light of the stars.
	c := face * (vec3(1.0, 0.94, 0.84)*sun*1.25 + vec3(0.045, 0.060, 0.100))
	return vec4(clamp(c, 0, 1), 1) * (cover * Shows * Strength)
}
`
