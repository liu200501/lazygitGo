// Sky lanterns: lanterns of paper rise into the night, each over a flame of its own. The
// sky fills with one after another, most of them far off, small and dim, and all lean with
// the same slow wind.
//
// This is the whole effect in one file, and what the app itself runs for the effect Sky
// lanterns. Change what you like, and see it in the preview: Way is the place to begin.
package lanterns

import (
	"cmp"
	"math"
	"slices"

	"github.com/FleetingEcho/lazygitGo/internal/app/effects/draw"
)

// Rate is how many pictures show in a second.
const Rate = 30

// Way is where the lanterns rise to: "up", "up-left", "up-right" or "random", where the
// wind turns now and then. The app sets it from its Settings.
var Way = "up"

// Keep is for the app, whose user may change Settings while lanterns rise. It remembers
// when each one set out and which way, so that none leaps. Without it, as here, all are
// where they would be had nothing ever changed.
var Keep struct {
	// Count is how many lanterns to go through where there are to be want.
	Count func(want int) int
	// SetsOut is when lantern i first sets out.
	SetsOut func(i int) float64
	// Gone reports that lantern i does not show on a turn.
	Gone func(i, want, turn int) bool
	// Lean is the way lantern i took as it set out on a turn, which take tells once.
	Lean func(i, turn int, take func() float64) float64
}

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

// The colors of the paper, for a dark theme and for a light one.
var (
	nightPaper = [4]draw.Color{draw.Hex("#ff9c40"), draw.Hex("#ffb257"), draw.Hex("#ff8136"), draw.Hex("#ffc56c")}
	dayPaper   = [4]draw.Color{draw.Hex("#e07a1c"), draw.Hex("#e8912f"), draw.Hex("#d8601a"), draw.Hex("#eba83c")}
)

// span is a number for the farthest lantern of a depth, and one for the nearest.
type span [2]float64

func (s span) at(near float64) float64 { return s[0] + (s[1]-s[0])*near }

// depth is a layer of the sky. All that tells the eye how far off a lantern is comes from
// its place in one of these: its size, its pace, how strongly it shows, how far it swings
// on its own, and how far the wind takes it.
type depth struct{ size, pace, alpha, sway, wind span }

// depths are from far to near.
var depths = [3]depth{
	{size: span{2.4, 4.2}, pace: span{9, 12}, alpha: span{0.42, 0.62}, sway: span{1.5, 3}, wind: span{10, 16}},
	{size: span{7, 12.5}, pace: span{15, 22}, alpha: span{0.8, 0.94}, sway: span{6, 10}, wind: span{34, 50}},
	{size: span{14.5, 17.5}, pace: span{27, 30}, alpha: span{0.92, 0.96}, sway: span{14, 20}, wind: span{70, 90}},
}

const (
	// lanternArea is the area of the window for each lantern.
	lanternArea = 15000.0
	// nearFirst is how many of the first are near enough to be seen well.
	nearFirst = 5
)

// depthOf is the layer of lantern i, and how near it is within that, from 0 to 1. Most
// are far off.
func depthOf(i int) (look depth, near float64) {
	const far, middle = 0.66, 0.295
	at := noise(i, 1)
	switch {
	case i < nearFirst:
		return depths[2], 0.9 - 0.2*float64(i)
	case at < far:
		return depths[0], at / far
	case at < far+middle:
		return depths[1], (at - far) / middle
	}
	return depths[2], (at - far - middle) / (1 - far - middle)
}

// SetsOut is when lantern i first sets out, in seconds: the second a while after the
// first, some ten within half a minute, and then more and more of them.
func SetsOut(i int) float64 {
	const slow, soon = 11.0, 0.5
	if i == 0 {
		return 0.2
	}
	root := math.Sqrt(float64(i) + soon)
	return slow*(root-math.Sqrt(soon)) + 0.7*slow/2/root*(noise(i, 4)-0.5)
}

// leanOf is how far to the right a lantern goes for each step it rises, by when it sets
// out. At random the wind turns slowly.
func leanOf(setsOut float64, seed int) float64 {
	const lean, turns = 0.75, 50.0
	switch Way {
	case "up-right":
		return lean
	case "up-left":
		return -lean
	case "random":
		turn := math.Floor(setsOut / turns)
		before, after := 2*noise(int(turn)+seed, 700)-1, 2*noise(int(turn)+1+seed, 700)-1
		return lean * (before + (after-before)*ease((setsOut/turns-turn)*2-1))
	}
	return 0
}

// lantern is one of the moment.
type lantern struct {
	x, y, size float64
	// tilt is how it hangs, in radians, and flame how high its flame burns.
	tilt, flame, alpha float64
	paper              draw.Color
}

// rising are the lanterns that are under way, the near ones last, as they hang in front.
func rising(c *draw.Canvas) (all []lantern) {
	t, w, h := c.Time, c.W, c.H
	paper := dayPaper
	if c.Dark {
		paper = nightPaper
	}
	want := int(w * h / lanternArea * c.Amount)
	count := want
	if Keep.Count != nil {
		count = Keep.Count(want)
	}
	for i := range count {
		look, near := depthOf(i)
		size := look.size.at(near)
		// Its flame is the first of it to be hidden, and its glow the last.
		below := 2.6 * size
		cycle := (h + 2*below) / look.pace.at(near)
		at := cycle * noise(i, 4)
		if !c.Resting {
			if Keep.SetsOut != nil {
				at = t - Keep.SetsOut(i)
			} else {
				at = t - SetsOut(i)
			}
		}
		turn := int(math.Floor(at / cycle))
		if Keep.Gone != nil && Keep.Gone(i, want, turn) || turn < 0 {
			continue
		}
		up := at/cycle - float64(turn)
		beat, phase := 0.25+0.2*noise(i, 6), 2*math.Pi*noise(i, 8)
		wind := math.Sin(0.06*t + 1.3*up)
		// One that is under way keeps to the way it set out on.
		take := func() float64 { return leanOf(t-up*cycle, c.Seed) }
		lean := 0.0
		if Keep.Lean != nil {
			lean = Keep.Lean(i, turn, take)
		} else {
			lean = take()
		}
		// They set out from further upwind too, for the sky to be as full on that side.
		drift := lean * (h + 2*below)
		x := (noise(i, 20+turn)*1.1-0.05)*(w+math.Abs(drift)) - max(drift, 0) + up*drift
		all = append(all, lantern{
			x: x + look.wind.at(near)*wind + look.sway.at(near)*math.Sin(beat*t+phase), y: h + below - up*(h+2*below),
			size: size * (1.12 - 0.3*up), tilt: 0.2*lean + 0.05*wind + 0.09*math.Cos(beat*t+phase),
			flame: 0.9 + 0.06*math.Sin(5.1*t+phase) + 0.04*math.Sin(11.3*t+3*phase),
			alpha: look.alpha.at(near) * (1 - 0.4*up), paper: paper[i%4]})
	}
	slices.SortStableFunc(all, func(a, b lantern) int { return cmp.Compare(a.size, b.size) })
	return all
}

func Effect(c *draw.Canvas) {
	var at []draw.Rect
	var data []float64
	for _, l := range rising(c) {
		if !c.GPU {
			l.plain(c)
			continue
		}
		reach := 4*l.size + 1
		x, y := math.Floor(l.x-reach), math.Floor(l.y-reach)
		at = append(at, draw.Rect{X: x, Y: y, W: math.Ceil(2*reach) + 1, H: math.Ceil(2*reach) + 1})
		data = append(data, l.x-x, l.y-y, l.size, l.tilt, l.flame, l.alpha, float64(l.paper.R)/255, float64(l.paper.G)/255, float64(l.paper.B)/255)
	}
	if len(at) > 0 {
		c.ShadeMany(lanternShader, at, data, 9, nil)
	}
}

// plain draws a lantern where no shaders run.
func (l lantern) plain(c *draw.Canvas) {
	ink := l.paper.Alpha(l.alpha)
	c.Circle(l.x, l.y, 2.2*l.size, ink.Alpha(0.12))
	c.Box(draw.Rect{X: l.x - 0.8*l.size, Y: l.y - 1.2*l.size, W: 1.6 * l.size, H: 2.4 * l.size}, 0.6*l.size, ink)
	wide, tall := 0.3*l.size, 0.6*l.size*l.flame
	c.Box(draw.Rect{X: l.x - wide/2, Y: l.y + 1.1*l.size - tall, W: wide, H: tall}, wide/2, draw.Hex("#fff3c4").Alpha(l.alpha))
}

// lanternShader draws a lantern: lit paper with its seams, the open foot, the flame that
// stands in it, and the light round it all.
const lanternShader = `package main

var Strength float

func edge(d float) float {
	return clamp(0.5-d*pixelScale(), 0, 1)
}

func Fragment(dst vec4, pos vec2) vec4 {
	p := pos - vec2(instanceData(0), instanceData(1))
	size := instanceData(2)
	turn := instanceData(3)
	burns := instanceData(4)
	c := cos(turn)
	k := sin(turn)
	u := vec2(c*p.x+k*p.y, c*p.y-k*p.x) / size
	paper := vec3(instanceData(6), instanceData(7), instanceData(8))
	// Paper that is widest over its middle and narrows to an open foot, which
	// is seen a little from below.
	h := (u.y + 1.3) / 2.35
	dome := 1 - clamp(h/0.42, 0, 1)
	wide := 0.98 * sqrt(max(1-dome*dome, 0)) * (1 - 0.36*smoothstep(0.38, 1, h))
	mouth := (length((u-vec2(0, 1.05))/vec2(0.627, 0.2)) - 1) * 0.2
	inside := edge((abs(u.x)-wide)*size) * edge((h-1)*2.35*size) * edge(-h*2.35*size)
	open := edge(mouth * size)
	inside = max(inside, open)
	glow := length(u - vec2(0, 0.95))
	lit := exp(-glow*glow*0.62) * burns
	color := mix(paper*vec3(0.86, 0.62, 0.5), mix(paper, vec3(1, 0.94, 0.72), 0.6), clamp(lit*1.15, 0, 1))
	// Seams, and paper that turns away at the sides.
	ribs := abs(fract(u.x/max(wide, 0.05)*1.5+0.5) - 0.5)
	big := smoothstep(4, 8, size)
	color *= 1 - 0.13*big*(1-smoothstep(0.02, 0.09, ribs))
	color *= 1 - 0.2*smoothstep(0.55, 1, abs(u.x)/max(wide, 0.05))
	// The far side shows through the foot, dark round the flame, in a ring.
	color = mix(color, paper*mix(0.42, 0.85, exp(-u.x*u.x*9)), 0.9*open)
	ring := 1 - smoothstep(0.02, 0.05+0.5/(size*pixelScale()), abs(mouth))
	color = mix(color, mix(paper, vec3(1, 0.9, 0.62), 0.55), 0.75*ring*big)
	// The flame stands in the foot. It flickers with its light and bends a
	// little against the tilt. Far off it is larger, for it to be seen.
	far := 1 - smoothstep(7, 22, size)
	tall := (0.62 + 0.3*far) * burns
	up := (1.13 - u.y) / tall
	across := u.x + turn*up*0.25
	thin := (0.21 + 0.15*far) * sqrt(clamp(up, 0, 1)) * (1 - clamp(up, 0, 1)) * 2.1
	soft := 0.03 + 0.6/(size*pixelScale())
	flame := (1 - smoothstep(-soft, soft, abs(across)-thin)) * smoothstep(0, 0.12, up) * (1 - smoothstep(0.88, 1, up))
	heart := (1 - smoothstep(-soft, soft, abs(across)-0.6*thin)) * smoothstep(0.02, 0.14, up) * (1 - smoothstep(0.55, 0.8, up))
	near := length((u - vec2(0, 0.93)) * vec2(1.5, 1))
	color = mix(color, vec3(1, 0.86, 0.5), 0.75*exp(-near*near*9)*burns)
	color = mix(color, vec3(1, 0.8, 0.3), flame)
	color = mix(color, vec3(1, 0.98, 0.88), heart)
	fire := max(flame, 0.6*exp(-near*near*9))
	halo := (0.3*exp(-dot(u, u)*0.36) + 0.2*exp(-glow*glow*0.9)) * burns * (1 - smoothstep(3, 4, length(u)))
	v := inside + halo*(1-inside)
	color = mix(paper, color, inside)
	return vec4(min(color, vec3(1)), 1) * min(v, 1) * min(instanceData(5)*Strength*(1+0.7*fire), 1)
}
`
