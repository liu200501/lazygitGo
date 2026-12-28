package app

import (
	"math"
	"sync"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/shader"
)

// Who flies on among the stars meets more than those: fine dust, which passes closer and
// faster than any star, and now and then a rock that tumbles by.

const (
	// dustLasts is flightLasts for a grain of dust, and dustArea flightArea.
	dustLasts, dustArea, dustMost = 12.0, 16000.0, 260
	// dustNear is how near a grain comes, and dustStreak for how long, in seconds, it
	// blurs, so that it does not seem to skip along.
	dustNear, dustStreak = 0.10, 0.025
)

// dust adds the grains that show in the window at the moment to seen, and what they blur
// to marks. flightStars has room for dustMost of them.
func (now spaceMoment) dust(seen []spaceSeen, marks []backdropMark) ([]spaceSeen, []backdropMark) {
	w, h := float64(now.sheet.W), float64(now.sheet.H)
	drift := now.seconds*now.pace + now.ahead
	cx, cy := now.flightTo(drift)
	clear := dustNear * 1.25 * math.Hypot(w, h) / 2
	for i := range min(int(w*h/dustArea), dustMost) {
		turns := drift/dustLasts + rainNoise(i, 5101)
		turn := int(math.Floor(turns))
		on := turns - math.Floor(turns)
		z := 1 - (1-dustNear)*on
		of := func(k int) float64 { return rainNoise(i+turn*6101, 5110+k) }
		sx, sy := (of(0)-0.5)*w, (of(1)-0.5)*h
		if off := math.Hypot(sx, sy); off < clear {
			off = max(off, 0.01)
			sx, sy = sx/off*clear, sy/off*clear
		}
		x, y := cx+sx/z, cy+sy/z
		if x < float64(now.sheet.X) || x > float64(now.sheet.X)+w || y < float64(now.sheet.Y) || y > float64(now.sheet.Y)+h {
			continue
		}
		// It is too fine to see until it is near.
		alpha := (0.12 + 0.22*of(2)) * easeIn((on-0.25)/0.45)
		if now.seconds > 0 {
			alpha *= easeIn(now.seconds / starsOut)
		}
		if alpha <= 0.01 {
			continue
		}
		flightStars = append(flightStars, spaceStar{size: float32(0.55 + 0.45*of(3)), tint: 2 * int(2*of(4))})
		seen = append(seen, spaceSeen{&flightStars[len(flightStars)-1], float32(x), float32(y), float32(alpha)})
		back := min(z+(1-dustNear)*dustStreak*now.pace/dustLasts, 1)
		tx, ty := cx+sx/back, cy+sy/back
		if math.Hypot(x-tx, y-ty) > 3 {
			marks = append(marks, backdropMark{kind: markTrail, ax: float32(tx), ay: float32(ty), bx: float32(x), by: float32(y),
				width: 1, alpha: float32(0.6 * alpha)})
		}
	}
	return seen, marks
}

// spaceRock is a rock of the moment.
type spaceRock struct {
	x, y, radius float32
	// shows is how far it has come out of the dark, spinA and spinB how it has turned,
	// and seed what shape it has.
	shows, spinA, spinB, seed float32
}

// rockTurns are the times between the rocks of two series that run side by side, in
// seconds at the usual speed, so that they come at no regular time. In rockSkips of the
// turns none comes. Each is rockLasts on its way.
var rockTurns = [...]float64{47, 71}

const rockLasts, rockSkips, rockNear = 13.0, 0.25, 0.07

// rocks are those of the moment, the farthest first.
func (now spaceMoment) rocks() (rocks [len(rockTurns)]spaceRock, count int) {
	// None while the sky rests, and none before the stars are out.
	if !now.flies || now.seconds == 0 {
		return rocks, 0
	}
	w, h := float64(now.sheet.W), float64(now.sheet.H)
	drift := now.seconds*now.pace + now.ahead
	run := drift / defaultStarSpeed
	cx, cy := now.flightTo(drift)
	for series, every := range rockTurns {
		turn := int(math.Floor(run / every))
		of := func(k int) float64 { return rainNoise(turn, 5200+30*series+k) }
		began := (float64(turn) + of(0)*(1-rockLasts/every)) * every
		on := (run - began) / rockLasts
		if on <= 0 || on >= 1 || of(1) < rockSkips || began < starsOut {
			continue
		}
		z := 1 - (1-rockNear)*on
		// It goes by to one side, and is out of the window before it is as near as it gets.
		sin, cos := math.Sincos(2 * math.Pi * of(2))
		aside := 0.13 + 0.12*of(3)
		x, y := cx+cos*aside*w/z, cy+sin*aside*h/z
		radius := (4.2 + 7.5*of(4)*of(4)) * min(max(h/900, 0.7), 1.6) / z
		if reach := radius * rockReach; x+reach < float64(now.sheet.X) || x-reach > float64(now.sheet.X)+w || y+reach < float64(now.sheet.Y) || y-reach > float64(now.sheet.Y)+h {
			continue
		}
		rock := spaceRock{x: float32(x), y: float32(y), radius: float32(radius), shows: float32(easeIn(on / 0.35)),
			spinA: float32(6*of(5) + (on*rockLasts)*(0.25+0.35*of(6))), spinB: float32(6*of(7) + (on*rockLasts)*(0.12+0.25*of(8))), seed: float32(40 * of(9))}
		rocks[count] = rock
		count++
	}
	if count == 2 && rocks[0].radius > rocks[1].radius {
		rocks[0], rocks[1] = rocks[1], rocks[0]
	}
	return rocks, count
}

// rockReach is how far from its middle a rock may bulge, in radii.
const rockReach = 1.4

// rockShader draws a rock: a lump with dents, lit by a sun off to one side.
var rockShader = sync.OnceValue(func() *shader.Shader {
	return shader.MustCompile(`package main

var Shows float
var Dim float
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
	return vec4(clamp(c*Dim, 0, 1), 1) * (cover * Shows)
}
`)
})

// drawRocks paints the rocks of the moment that show in r. They hide the stars behind
// them.
func (now spaceMoment) drawRocks(p *ui.Painter, r ui.Rect, dim float32) {
	if !shadersRun(p) {
		return
	}
	rocks, count := now.rocks()
	for _, rock := range rocks[:count] {
		reach := rock.radius * rockReach
		box := ui.Rect{X: rock.x - reach, Y: rock.y - reach, W: 2 * reach, H: 2 * reach}
		if box.X > r.X+r.W || box.Y > r.Y+r.H || box.X+box.W < r.X || box.Y+box.H < r.Y {
			continue
		}
		clipPaint(p, r, panelRadius(p, r, now.sheet), func() {
			rockShader().Draw(p, box, shader.Options{Uniforms: map[string]any{"Shows": rock.shows, "Dim": dim, "Spin": []float32{rock.spinA, rock.spinB}, "Seed": rock.seed}})
		})
	}
}
