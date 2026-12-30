package app

import (
	"math"
	"sync"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/shader"
)

// The power lines are a few energy conduits that cross the window, now and then
// stepping aside at an angle. Bolts of plasma travel through them, each with two
// strands of light wound round it, and rings turn about the relays on the way,
// which charge as a bolt comes near and let it go again.
//
// For the flow to look smooth the light has no hard edge anywhere: fine or
// sharp marks that move by about their own length from one picture to the next
// seem to stutter, however steadily they are drawn. It also shows twice as many
// pictures as the other effects.
//
// The cables are laid out once for a window; a picture only tells the shader
// the time, and only the pixels next to a cable are worked out.

const (
	// circuitRate is how many pictures of it show in a second.
	circuitRate = 60
	// circuitApart is how far one light follows another of the same strength
	// along a cable, in DIPs. The shader has it too.
	circuitApart = 900.0
	// circuitGlow is how far the light reaches beside its cable.
	circuitGlow = 34
)

// circuitPart is a piece of a cable with one bend, from x for long DIPs, in
// DIPs from the window's corner.
type circuitPart struct {
	x, y, long float32
	// bend is how far in it steps aside, by rise.
	bend, rise float32
	// from is how far along its cable it begins, and to where it ends.
	from, to float32
	// pace and phase are those of the lights: how many pass in a second, and
	// how far on they began.
	pace, phase float32
	tint        int
	// station is how far in there is one, 0 for none.
	station float32
}

// circuitBoard is the board last laid out.
var circuitBoard struct {
	w, h   float32
	amount float64
	parts  []circuitPart
}

var circuitShader = sync.OnceValue(func() *shader.Shader {
	return shader.MustCompile(`package main

// Tints are the two colors of the cables and that of a light's head.
var Tints [4]vec4
var Strength float
var Seconds float

// ramp goes from 0 to 1 a DIP, bending over about k.
func ramp(x, k float) float {
	return max(x, 0) + k*log(1+exp(-min(abs(x)/k, 30)))
}

// lit is how bright the light is at a place gone of the way from one bolt to
// the next, and near how close to its head that is.
func lit(gone float) vec2 {
	behind := (1 - gone) * 900
	ahead := gone * 900
	front := exp(-ahead*ahead/90)
	return vec2(max(exp(-behind/120), front), min(exp(-behind/16)+front, 1))
}

// arc is a ring of radius at r, in n pieces that have turned by turn.
func arc(p vec2, r, radius, n, turn float) float {
	piece := smoothstep(-0.25, 0.25, sin(atan2(p.y, p.x)*n+turn))
	return piece * exp(-(r-radius)*(r-radius)/0.7)
}

func Fragment(dst vec4, pos vec2) vec4 {
	at := pos - vec2(instanceData(0), instanceData(1))
	long := instanceData(2)
	bend := instanceData(3)
	rise := instanceData(4)
	station := instanceData(8)
	tint := Tints[int(instanceData(9)+0.5)].rgb
	x := at.x
	high := abs(rise)
	// Away from the bend, which is most of it, the cable lies flat.
	aside := 0.0
	slope := 0.0
	if x > bend+high+24 {
		aside = high
	} else if x > bend-24 {
		aside = ramp(x-bend, 2) - ramp(x-bend-high, 2)
		slope = 1/(1+exp(clamp(-(x-bend)/2, -30, 30))) - 1/(1+exp(clamp(-(x-bend-high)/2, -30, 30)))
	}
	off := (at.y - aside*sign(rise)) / sqrt(1+slope*slope)
	d := abs(off)
	p := vec2(x-station, at.y)
	r := length(p)
	relay := station > 0 && r < 34
	// No light reaches further.
	if d >= 34 && !relay {
		return vec4(0)
	}
	// Quads meet without a seam, each with half of the pixel they share.
	inside := clamp(x*pixelScale()+0.5, 0, 1) * clamp((long-x)*pixelScale()+0.5, 0, 1)
	along := instanceData(5) + x + aside*0.4142
	flow := instanceData(7) - Seconds*instanceData(6)
	place := along/900 + flow
	one := lit(fract(place))
	v := one.x * 0.2 * exp(-d*0.12) * smoothstep(34, 14, d)
	// All but the glow keeps close to the cable.
	if d < 18 {
		// The two rails of the conduit, with the bolt between them.
		v += (0.15 + 0.55*one.x) * exp(-(d-5)*(d-5)/0.3)
		v += one.x * 0.8 * exp(-d*d/(1.2+2.4*one.x))
		v += one.y * 0.5 * exp(-d*d/40)
		// A faint stream runs on between the bolts.
		wave := 0.5 + 0.5*sin(6.2831853*6*place)
		v += 0.2 * wave * wave * wave * exp(-d*d/1.2)
		// Two strands wind round the bolt, the far side of each dimmer.
		if one.x > 0.003 {
			turn := along*0.115 - Seconds*2.4
			wide := 11 * smoothstep(0.02, 0.5, one.x)
			first := off - sin(turn)*wide
			second := off + sin(turn)*wide
			lean := 1 + wide*wide*0.0132*cos(turn)*cos(turn)
			depth := 0.5 + 0.35*cos(turn)
			v += one.x * 0.75 * (depth*exp(-first*first/(0.7*lean)) + (1-depth)*exp(-second*second/(0.7*lean)))
		}
	}
	v *= inside
	white := one.y * exp(-d*d/9) * 0.9
	if relay {
		// A relay: a core, with rings turning about it either way. A bolt
		// charges it, and leaves a ring that spreads.
		here := fract((instanceData(5)+station)/900 + flow)
		near := here * 900
		gone := (1 - here) * 900
		charge := max(exp(-near/70), exp(-gone/110))
		v *= smoothstep(9, 12, r)
		if r < 21 {
			v += (0.3 + 0.6*charge) * arc(p, r, 11, 3, Seconds*0.9)
			v += (0.16 + 0.5*charge) * arc(p, r, 17, 2, -Seconds*0.6)
			v += (0.22 + 0.7*charge) * exp(-(r-5)*(r-5)/0.6)
		}
		v += (0.2 + 0.8*charge) * exp(-r*r/(2+7*charge))
		v += charge * 0.22 * exp(-r*0.1) * smoothstep(34, 18, r)
		ring := 11 + gone*0.12
		v += 0.45 * exp(-gone/60) * exp(-(r-ring)*(r-ring)/3) * smoothstep(34, 24, r)
		white = mix(charge*exp(-r*r/9)*0.9, white, smoothstep(7, 12, r))
	}
	return vec4(mix(tint, Tints[2].rgb, white), 1) * min(v, 1) * Strength
}
`)
})

// circuitParts lays out the board for a window of w by h.
func circuitParts(w, h float32, amount float64) []circuitPart {
	var parts []circuitPart
	// More of it is a closer board.
	size := 225 / math.Pow(amount, 0.7)
	for lane := 0; float64(lane)*size < float64(h); lane++ {
		noise := func(k int) float64 { return rainNoise(lane+2, 800+k) }
		long := 560 + 460*noise(4)
		x, from := -long*noise(5), 0.0
		y := (float64(lane) + 0.25 + 0.5*noise(6)) * size
		part := circuitPart{long: float32(long), pace: float32((95 + 55*noise(2)) / circuitApart), phase: float32(noise(3))}
		if lane%2 == 1 {
			part.tint = 1
		}
		for turn := 0; x < float64(w); turn++ {
			rise := math.Copysign(16+34*noise(7+turn%13), noise(21+turn%11)-0.5)
			part.x, part.y, part.from, part.rise = float32(x), float32(y), float32(from), float32(rise)
			part.bend = float32(long * (0.3 + 0.35*noise(33+turn%9)))
			part.station = 0
			if noise(43+turn%6) > 0.45 {
				part.station = float32(long * 0.14)
			}
			x, y, from = x+long, y+rise, from+long+math.Abs(rise)*(math.Sqrt2-1)
			part.to = float32(from)
			parts = append(parts, part)
		}
	}
	return parts
}

func paintCircuit(p *ui.Painter, r ui.Rect, now sceneMoment, tints [4]s.Color, strength float32) {
	sheet, board := now.sheet, &circuitBoard
	if board.parts == nil || board.w != sheet.W || board.h != sheet.H || board.amount != now.choice.amount {
		board.w, board.h, board.amount = sheet.W, sheet.H, now.choice.amount
		board.parts = circuitParts(sheet.W, sheet.H, now.choice.amount)
	}
	seconds := math.Mod(now.run(), 7200)
	fast := p.Accelerated()
	markBatch.rects, markBatch.data = markBatch.rects[:0], markBatch.data[:0]
	clipPaint(p, r, panelRadius(p, r, sheet), func() {
		for _, part := range board.parts {
			x, y := sheet.X+part.x, sheet.Y+part.y
			left, right := x-circuitGlow, x+part.long+1
			top, foot := min(y, y+part.rise)-circuitGlow, max(y, y+part.rise)+circuitGlow
			if right < r.X || foot < r.Y || left > r.X+r.W || top > r.Y+r.H {
				continue
			}
			if !fast {
				part.draw(p, x, y, seconds, tints[part.tint], strength)
				continue
			}
			qx, qy := batchQuad(p.Scale(), left, top, right, foot)
			markBatch.data = append(markBatch.data, x-qx, y-qy, part.long, part.bend, part.rise, part.from, part.pace, part.phase, part.station, float32(part.tint))
		}
		if len(markBatch.rects) > 0 {
			circuitShader().DrawInstances(p, shader.Instances{Rects: markBatch.rects, Data: markBatch.data, Stride: 10},
				shader.Options{Uniforms: map[string]any{"Tints": tintValues(tints), "Strength": strength, "Seconds": float32(seconds)}})
		}
	})
}

// draw paints the part, which begins at x and y, simply, where there is no GPU
// to run circuitShader.
func (part circuitPart) draw(p *ui.Painter, x, y float32, seconds float64, tint s.Color, strength float32) {
	high := abs32(part.rise)
	// at is the place along DIPs on, as measured on the cable.
	at := func(along float32) [2]float32 {
		aside := min(max((along-part.bend)/math.Sqrt2, 0), high)
		return [2]float32{x + along - aside*(math.Sqrt2-1), y + aside*float32(math.Copysign(1, float64(part.rise)))}
	}
	line := func(from, to, width float32, ink s.Color) {
		points := [][2]float32{at(from)}
		for _, corner := range [...]float32{part.bend, part.bend + high*math.Sqrt2} {
			if corner > from && corner < to {
				points = append(points, at(corner))
			}
		}
		p.StrokePolyline(append(points, at(to)), width, ink)
	}
	whole := part.to - part.from
	line(0, whole, 1, tint.Alpha(0.2*strength))
	const tail = 90
	first := math.Mod(seconds*float64(part.pace)-float64(part.phase), 1)*circuitApart - float64(part.from)
	first += math.Ceil(-first/circuitApart) * circuitApart
	for head := float32(first); head-tail < whole; head += circuitApart {
		if from, to := max(head-tail, 0), min(head, whole); to > from {
			line(from, to, 2, tint.Alpha(0.7*strength))
		}
	}
}
