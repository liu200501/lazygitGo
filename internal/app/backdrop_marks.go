package app

import (
	"math"
	"sync"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/shader"
)

// The background effects are made of marks and stars, laid out once for a moment
// and drawn by every panel that shows a part of them: on a GPU in one call for
// each panel, so that hundreds cost hardly more than one.

type markKind uint8

const (
	// markLine is a round-ended line from a to b.
	markLine markKind = iota
	// markTrail is a line that fades out from its head at b to its tail at a.
	markTrail
	// markRipple is a ring round a, b.x and b.y in radius, turned by width.
	markRipple
	// markBlur is a line out of focus, brightest along its middle.
	markBlur
)

// backdropMark is one line or ring, in the window's DIPs.
type backdropMark struct {
	kind           markKind
	ax, ay, bx, by float32
	width, alpha   float32
}

// bounds is the box the mark shows in.
func (m backdropMark) bounds() (x0, y0, x1, y1 float32) {
	if m.kind == markRipple {
		return m.ax - m.bx - 1, m.ay - m.by - 1, m.ax + m.bx + 1, m.ay + m.by + 1
	}
	pad := m.width/2 + 1
	return min(m.ax, m.bx) - pad, min(m.ay, m.by) - pad, max(m.ax, m.bx) + pad, max(m.ay, m.by) + pad
}

// markShader draws marks. A ring shows only where the slope of the water
// catches the light: along the near side, less along the far one, and not at
// the ends, where it faces neither way. An even outline reads as a hoop.
var markShader = sync.OnceValue(func() *shader.Shader {
	return shader.MustCompile(`package main

var Ink vec4

func Fragment(dst vec4, pos vec2) vec4 {
	a := vec2(instanceData(1), instanceData(2))
	b := vec2(instanceData(3), instanceData(4))
	light := instanceData(6)
	width := instanceData(5)
	away := 0.0
	blur := instanceData(0) > 2.5
	if instanceData(0) > 1.5 && !blur {
		q := (pos - a) / b
		l := max(length(q), 0.001)
		away = abs(l-1) * l / max(length(q/b), 0.001)
		facing := q.y / l
		light *= facing * facing * (0.75 + 0.25*sin(3*atan2(q.y, q.x)+width))
		if facing < 0 {
			light *= 0.55
		}
		width = 0.6 + 0.4*max(facing, 0)
	} else {
		along := b - a
		t := clamp(dot(pos-a, along)/max(dot(along, along), 0.0001), 0, 1)
		away = length(pos - a - along*t)
		if instanceData(0) > 0.5 && !blur {
			light *= t * t
		}
	}
	cover := clamp(0.5+(width/2-away)*pixelScale(), 0, 1)
	if blur {
		cover = 1 - smoothstep(0, width/2, away)
	}
	return vec4(Ink.rgb, 1) * min(Ink.a*light, 1) * cover
}
`)
})

// starShader draws stars: a small bright heart, a halo, and for the brightest
// the fine cross a lens gives them.
var starShader = sync.OnceValue(func() *shader.Shader {
	return shader.MustCompile(`package main

var Tints [4]vec4
var Strength float

func Fragment(dst vec4, pos vec2) vec4 {
	p := pos - vec2(instanceData(0), instanceData(1))
	size := instanceData(2)
	halo := instanceData(3)
	cross := instanceData(4)
	d := length(p)
	v := exp(-d * d / (size * size))
	if halo > 0 {
		v += 0.22 * exp(-d*d/(halo*halo))
	}
	if cross > 0 {
		q := abs(p)
		thin := 0.35
		v += 0.55 * exp(-q.y*q.y/(thin*thin)) * pow(max(1-q.x/cross, 0), 2)
		v += 0.55 * exp(-q.x*q.x/(thin*thin)) * pow(max(1-q.y/cross, 0), 2)
	}
	tint := Tints[int(instanceData(6)+0.5)]
	return vec4(tint.rgb, 1) * min(v, 1) * min(instanceData(5)*Strength, 1)
}
`)
})

// markBatch holds what one draw passes to the GPU, kept to be filled again.
// Only the UI loop paints.
var markBatch struct {
	rects []ui.Rect
	data  []float32
}

// batchQuad adds a quad over a box, on whole pixels, and returns its corner.
func batchQuad(scale, x0, y0, x1, y1 float32) (x, y float32) {
	floor := func(v float32) float32 { return float32(math.Floor(float64(v*scale))) / scale }
	x, y = floor(x0), floor(y0)
	markBatch.rects = append(markBatch.rects, ui.Rect{X: x, Y: y, W: floor(x1) + 1/scale - x, H: floor(y1) + 1/scale - y})
	return x, y
}

// drawMarks paints the marks that show in r.
func drawMarks(p *ui.Painter, r ui.Rect, marks []backdropMark, ink s.Color) {
	fast := shadersRun(p)
	markBatch.rects, markBatch.data = markBatch.rects[:0], markBatch.data[:0]
	clipPaint(p, r, 0, func() {
		for _, m := range marks {
			x0, y0, x1, y1 := m.bounds()
			if x1 < r.X || y1 < r.Y || x0 > r.X+r.W || y0 > r.Y+r.H {
				continue
			}
			if !fast {
				m.draw(p, ink)
				continue
			}
			x, y := batchQuad(p.Scale(), x0, y0, x1, y1)
			bx, by := m.bx-x, m.by-y
			if m.kind == markRipple {
				bx, by = m.bx, m.by
			}
			markBatch.data = append(markBatch.data, float32(m.kind), m.ax-x, m.ay-y, bx, by, m.width, m.alpha)
		}
		if len(markBatch.rects) > 0 {
			sh := markShader()
			sh.DrawInstances(p, shader.Instances{Rects: markBatch.rects, Data: markBatch.data, Stride: 7},
				shader.Options{Uniforms: map[string]any{"Ink": ink}})
		}
	})
}

// rippleRing is the points of a circle, round which a ripple is drawn.
var rippleRing = func() (points [21][2]float32) {
	for i := range points {
		sin, cos := math.Sincos(2 * math.Pi * float64(i) / float64(len(points)-1))
		points[i] = [2]float32{float32(cos), float32(sin)}
	}
	return points
}()

// draw paints one mark as markShader does, where there is no GPU to run it.
func (m backdropMark) draw(p *ui.Painter, ink s.Color) {
	switch m.kind {
	case markLine:
		p.StrokePolyline([][2]float32{{m.ax, m.ay}, {m.bx, m.by}}, m.width, ink.Alpha(m.alpha))
	case markBlur:
		for _, share := range [...]float32{1, 0.66, 0.33} {
			p.StrokePolyline([][2]float32{{m.ax, m.ay}, {m.bx, m.by}}, m.width*share, ink.Alpha(m.alpha/3))
		}
	case markTrail:
		const parts = 8
		at := func(i int) [2]float32 {
			t := float32(i) / parts
			return [2]float32{m.ax + (m.bx-m.ax)*t, m.ay + (m.by-m.ay)*t}
		}
		for i := range parts {
			t := (float32(i) + 0.5) / parts
			p.StrokePolyline([][2]float32{at(i), at(i + 1)}, m.width, ink.Alpha(m.alpha*t*t))
		}
	case markRipple:
		for i := 1; i < len(rippleRing); i++ {
			a, b := rippleRing[i-1], rippleRing[i]
			facing := (a[1] + b[1]) / 2
			light := m.alpha * facing * facing
			if facing < 0 {
				light *= 0.55
			}
			light *= 0.75 + 0.25*float32(math.Sin(2*math.Pi*float64(i)/float64(len(rippleRing)-1)*3+float64(m.width)))
			if light < 0.03 {
				continue
			}
			// The segments stop short of each other by their round ends, which
			// would show as beads where they overlap.
			width := 0.6 + 0.4*max(facing, 0)
			x0, y0, x1, y1 := m.ax+m.bx*a[0], m.ay+m.by*a[1], m.ax+m.bx*b[0], m.ay+m.by*b[1]
			length := float32(math.Hypot(float64(x1-x0), float64(y1-y0)))
			short := min(0.4*width/max(length, 0.01), 0.4)
			dx, dy := (x1-x0)*short, (y1-y0)*short
			p.StrokePolyline([][2]float32{{x0 + dx, y0 + dy}, {x1 - dx, y1 - dy}}, width, ink.Alpha(light))
		}
	}
}
