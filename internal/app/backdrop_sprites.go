package app

import (
	"math"
	"sync"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/shader"
)

type spriteKind uint8

const (
	// spriteFlake is a soft round flake.
	spriteFlake spriteKind = iota
	// spriteGlow is a point of light and the glow round it.
	spriteGlow
	// spritePetal and spriteLeaf lie along angle and are seen from the side as
	// squash goes to 0.
	spritePetal
	spriteLeaf
	// spriteBlossom is a whole flower of five petals, turned and seen aslant
	// as they are.
	spriteBlossom
	// spriteBubble is a clear ball, or only its skin with a squash of 0.
	spriteBubble
	// spriteBank is snow lying on a floor at y, from x for angle DIPs, up to
	// size deep. Gusts wear it down as snowScour tells: soft is how strong the wind is,
	// negative to the left, and squash how far they are.
	spriteBank
	// spriteLantern is a lantern of paper, tilted by angle, over a flame as
	// bright as squash.
	spriteLantern
)

// backdropSprite is one thing that floats in a scene, in the window's DIPs.
type backdropSprite struct {
	kind                             spriteKind
	x, y, size, angle, squash, alpha float32
	tint                             int
	// soft is how blurred a petal or a flower is, in DIPs, and how far out of focus a
	// flake is, from 0 to 1.
	// For a leaf it is leafShape.
	soft float32
	// own is the number of a leaf, no two of which are alike.
	own int
}

// top is how high a bank of snow is at x, as spriteShader draws it.
func (m backdropSprite) top(x float32) float32 {
	at := float64(x - m.x)
	front := 0.62 + 0.17*math.Sin(at*0.0071+0.6) + 0.07*math.Sin(at*0.0163+1) + 0.02*math.Sin(at*0.043+2.1)
	back := 0.8 + 0.14*math.Sin(at*0.0092+3.5) + 0.05*math.Sin(at*0.021+0.4)
	return m.size * float32(max(front, back)*(1-snowScour(at, float64(m.soft), float64(m.squash))))
}

// bounds is the box the sprite shows in.
func (m backdropSprite) bounds() (x0, y0, x1, y1 float32) {
	reach := m.size + 1
	switch m.kind {
	case spriteBank:
		return m.x, m.y - m.size - 1, m.x + m.angle, m.y
	case spriteGlow:
		reach = 6 * m.size
	case spriteLantern:
		reach = 4 * m.size
	case spritePetal, spriteLeaf, spriteBlossom:
		reach = 1.5*m.size + m.soft + 1
	}
	return m.x - reach, m.y - reach, m.x + reach, m.y + reach
}

var spriteShader = sync.OnceValue(func() *shader.Shader {
	return shader.MustCompile(`package main

var Tints [4]vec4
var Strength float

` + snowScourSource + leafSource + `
func edge(d float) float {
	return clamp(0.5-d*pixelScale(), 0, 1)
}

// petal is how much of a petal is at u, which runs from its foot at x -1 to its
// notched tip at 1, and its color. unit is u's length in DIPs.
func petal(u vec2, unit, soft float, tint vec3) vec4 {
	h := clamp((u.x+1)/2, 0, 1)
	side := abs(u.y)
	wide := 0.92 * pow(h, 0.58) * sqrt(max(1-pow(h, 5), 0))
	notch := 1 - 0.17*(1-smoothstep(0, 0.2, side))
	blur := 0.6/pixelScale() + soft
	v := 1 - smoothstep(-blur, blur, (side-wide)*unit*0.8)
	v *= 1 - smoothstep(-blur, blur, (u.x-notch)*unit)
	v *= smoothstep(-blur, blur, (u.x+1)*unit)
	// Deep at the foot, pale to the rim, with faint veins.
	color := mix(tint*vec3(0.93, 0.5, 0.64), tint, smoothstep(0.0, 0.46, h))
	color = mix(color, vec3(1), 0.45*smoothstep(0.5, 1, h)+0.2*smoothstep(0.6, 1, side/max(wide, 0.01)))
	color *= 1 - 0.06*smoothstep(0.8, 1, cos(atan2(u.y, u.x+1.5)*42))*smoothstep(4, 9, unit)
	return vec4(color, v)
}

func Fragment(dst vec4, pos vec2) vec4 {
	kind := int(instanceData(0) + 0.5)
	size := instanceData(3)
	turn := instanceData(4)
	squash := instanceData(5)
	p := pos - vec2(instanceData(1), instanceData(2))
	d := length(p)
	v := 0.0
	color := vec3(0)
	fire := 0.0
	if kind == 0 {
		v = 1 - smoothstep(size*0.35*(1-instanceData(8)), size, d)
	} else if kind == 1 {
		v = exp(-d*d/(size*size)) + 0.3*exp(-d*d/(size*size*6))
		v *= 1 - smoothstep(4.5*size, 6*size, d)
	} else if kind == 5 {
		rim := 1 - smoothstep(0.2, 1.1, abs(d-size+0.6))
		lit := 0.55 - 0.45*dot(p, vec2(0.6, 0.8))/max(d, 0.01)
		spot := length(p + vec2(0.36, 0.42)*size)
		v = rim*(0.35+0.65*lit) + squash*(0.08*edge(d-size)+0.9*exp(-spot*spot/(0.03*size*size+0.1)))
	} else if kind == 6 {
		// Two drifts, one behind the other. The top is bright and the snow below
		// it dim, for what is written over it to stay easy to read.
		front := (0.62 + 0.17*sin(p.x*0.0071+0.6) + 0.07*sin(p.x*0.0163+1) + 0.02*sin(p.x*0.043+2.1)) * size
		back := (0.8 + 0.14*sin(p.x*0.0092+3.5) + 0.05*sin(p.x*0.021+0.4)) * size
		worn := 1 - snowScour(p.x, instanceData(8), squash)
		front *= worn
		back *= worn
		under := vec2(front, back) + p.y
		v = edge(-under.y) * (0.2 + 0.3*exp(-max(under.y, 0)/9))
		v = max(v, edge(-under.x)*(0.36+0.64*exp(-max(under.x, 0)/10)))
		v *= smoothstep(0, 0.6, back)
	} else if kind == 7 {
		c := cos(turn)
		k := sin(turn)
		u := vec2(c*p.x+k*p.y, c*p.y-k*p.x) / size
		paper := Tints[int(instanceData(7)+0.5)].rgb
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
		lit := exp(-glow*glow*0.62) * squash
		color = mix(paper*vec3(0.86, 0.62, 0.5), mix(paper, vec3(1, 0.94, 0.72), 0.6), clamp(lit*1.15, 0, 1))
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
		tall := (0.62 + 0.3*far) * squash
		up := (1.13 - u.y) / tall
		across := u.x + turn*up*0.25
		thin := (0.21 + 0.15*far) * sqrt(clamp(up, 0, 1)) * (1 - clamp(up, 0, 1)) * 2.1
		soft := 0.03 + 0.6/(size*pixelScale())
		flame := (1 - smoothstep(-soft, soft, abs(across)-thin)) * smoothstep(0, 0.12, up) * (1 - smoothstep(0.88, 1, up))
		heart := (1 - smoothstep(-soft, soft, abs(across)-0.6*thin)) * smoothstep(0.02, 0.14, up) * (1 - smoothstep(0.55, 0.8, up))
		near := length((u - vec2(0, 0.93)) * vec2(1.5, 1))
		color = mix(color, vec3(1, 0.86, 0.5), 0.75*exp(-near*near*9)*squash)
		color = mix(color, vec3(1, 0.8, 0.3), flame)
		color = mix(color, vec3(1, 0.98, 0.88), heart)
		fire = max(flame, 0.6*exp(-near*near*9))
		halo := (0.3*exp(-dot(u, u)*0.36) + 0.2*exp(-glow*glow*0.9)) * squash * (1 - smoothstep(3, 4, length(u)))
		v = inside + halo*(1-inside)
		color = mix(paper, color, inside)
	} else {
		c := cos(turn)
		k := sin(turn)
		q := vec2(c*p.x+k*p.y, c*p.y-k*p.x)
		flat := max(squash, 0.12)
		u := vec2(q.x, q.y/flat) / size
		if kind == 2 {
			// Seen from the side it is a bent sliver.
			u.y = (q.y - (1-flat)*0.22*size*(u.x*u.x-0.35)) / size / flat
			tone := Tints[int(instanceData(7)+0.5)].rgb
			got := petal(u, size, instanceData(8), tone)
			// It is a little bowl: the light falls on one side of it, and as it
			// tips over, its far rim shows from within, in the shade.
			across := clamp(u.y/0.8, -1, 1)
			lit := 0.5 - 0.5*across*c + 0.25*u.x*k
			color = got.rgb * mix(vec3(0.74, 0.62, 0.70), vec3(1.04, 1.02, 1.02), clamp(lit, 0, 1))
			tipped := 1 - flat
			back := petal(vec2(u.x*1.06, (q.y+0.34*tipped*size*(1-u.x*u.x*0.7))/size/max(flat*0.8, 0.1)), size, instanceData(8), tone)
			color = mix(back.rgb*vec3(0.80, 0.60, 0.70), color, got.a)
			v = max(got.a, back.a*smoothstep(0.1, 0.35, tipped))
		} else if kind == 4 {
			turnBy := atan2(u.y, u.x)
			fifth := 6.2831853 / 5
			near := turnBy - fifth*floor(turnBy/fifth+0.5)
			r := length(u)
			got := petal(vec2(cos(near)*r*2.1-1.12, sin(near)*r*1.75), size*0.5, instanceData(8), Tints[int(instanceData(7)+0.5)].rgb)
			color = got.rgb
			v = got.a
			// The threads in its middle, each with a dot at its end.
			thread := abs(fract(turnBy/6.2831853*13)-0.5) * r * 0.48
			lines := (1 - smoothstep(0.01, 0.035, thread)) * step(r, 0.34)
			color = mix(color, vec3(0.86, 0.3, 0.46), 0.6*lines)
			color = mix(color, vec3(1, 0.82, 0.4), 1-smoothstep(0.03, 0.07, length(vec2(thread, r-0.36))))
			middle := 1 - smoothstep(0.06, 0.11, r)
			color = mix(color, vec3(0.8, 0.28, 0.42), middle)
			v = max(v, middle)
		} else {
			// It curls, the more the farther it is tipped.
			tipped := 1 - flat
			u.y = (q.y - tipped*0.24*size*(u.x*u.x-0.3)) / size / flat
			tone := Tints[int(instanceData(7)+0.5)].rgb
			own := instanceData(9)
			sun := vec2(c*0.6-k*0.8, -c*0.8-k*0.6)
			got := vec4(0)
			if instanceData(8) > 0.5 {
				got = beech(u, 0.7/pixelScale()/size, tone, own, sun, 1)
			} else {
				got = maple(u, 0.7/pixelScale()/size, tone, own, sun, 1)
			}
			color = got.rgb * (1.02 + 0.34*dot(u, sun) + 0.22*tipped*sun.y)
			v = got.a
		}
	}
	tint := Tints[int(instanceData(7)+0.5)]
	if kind == 2 || kind == 3 || kind == 4 || kind == 7 {
		tint = vec4(color, 1)
	}
	return vec4(min(tint.rgb, vec3(1)), 1) * min(v, 1) * min(instanceData(6)*Strength*(1+0.7*fire), 1)
}
`)
})

// drawSprites paints the sprites that show in r.
func drawSprites(p *ui.Painter, r ui.Rect, sprites []backdropSprite, tints [4]s.Color, strength float32) {
	clipPaint(p, r, panelRadius(p, r, backdropSheetOr(r)), func() { batchSprites(p, r, sprites, tints, strength) })
}

// batchSprites paints them all at once, where p has a clip of its own.
func batchSprites(p *ui.Painter, r ui.Rect, sprites []backdropSprite, tints [4]s.Color, strength float32) {
	fast := shadersRun(p)
	markBatch.rects, markBatch.data = markBatch.rects[:0], markBatch.data[:0]
	for _, m := range sprites {
		x0, y0, x1, y1 := m.bounds()
		if x1 < r.X || y1 < r.Y || x0 > r.X+r.W || y0 > r.Y+r.H {
			continue
		}
		if !fast {
			m.draw(p, tints[m.tint].Alpha(min(m.alpha*strength, 1)))
			continue
		}
		x, y := batchQuad(p.Scale(), x0, y0, x1, y1)
		markBatch.data = append(markBatch.data, float32(m.kind), m.x-x, m.y-y, m.size, m.angle, m.squash, m.alpha, float32(m.tint), m.soft, float32(rainNoise(m.own, 61)))
	}
	if len(markBatch.rects) > 0 {
		spriteShader().DrawInstances(p, shader.Instances{Rects: markBatch.rects, Data: markBatch.data, Stride: 10},
			shader.Options{Uniforms: map[string]any{"Tints": tintValues(tints), "Strength": strength}})
	}
}

// tintValues are colors as a shader takes an array of them.
func tintValues(tints [4]s.Color) []float32 {
	values := make([]float32, 0, 16)
	for _, c := range tints {
		values = append(values, float32(c.R)/255, float32(c.G)/255, float32(c.B)/255, 1)
	}
	return values
}

// draw paints the sprite simply, where there is no GPU to run spriteShader.
func (m backdropSprite) draw(p *ui.Painter, ink s.Color) {
	disc := func(size float32, ink s.Color) {
		p.Fill(ui.Rect{X: m.x - size, Y: m.y - size, W: 2 * size, H: 2 * size}, ink, size)
	}
	switch m.kind {
	case spriteFlake:
		if m.soft > 0 {
			const rings = 6
			for i := range rings {
				disc(m.size*float32(i+1)/rings, ink.Alpha(1.0/rings))
			}
			return
		}
		disc(m.size*0.75, ink)
	case spriteGlow:
		disc(m.size*2.6, ink.Alpha(0.16))
		disc(m.size*0.9, ink)
	case spriteLantern:
		disc(m.size*2.2, ink.Alpha(0.12))
		p.Fill(ui.Rect{X: m.x - m.size*0.8, Y: m.y - m.size*1.2, W: 1.6 * m.size, H: 2.4 * m.size}, ink, m.size*0.6)
		// The flame in its foot.
		wide, tall := m.size*0.3, m.size*0.6*m.squash
		p.Fill(ui.Rect{X: m.x - wide/2, Y: m.y + m.size*1.1 - tall, W: wide, H: tall}, s.Hex("#fff3c4").Alpha(m.alpha), wide/2)
	case spriteBubble:
		p.Border(ui.Rect{X: m.x - m.size, Y: m.y - m.size, W: 2 * m.size, H: 2 * m.size}, ink.Alpha(0.7), 1, m.size)
	case spriteBank:
		const wide = 3
		for x := m.x; x < m.x+m.angle; x += wide {
			top := m.top(x + wide/2)
			p.Fill(ui.Rect{X: x, Y: m.y - top, W: wide, H: top}, ink.Alpha(0.3), 0)
		}
	case spriteBlossom:
		for i := range 5 {
			sin, cos := math.Sincos(float64(m.angle) + 2*math.Pi/5*float64(i))
			size := m.size * 0.36
			p.Fill(ui.Rect{X: m.x + float32(cos)*m.size*0.5 - size, Y: m.y + (float32(sin)*m.size*0.5-size)*m.squash, W: 2 * size, H: 2 * size * m.squash}, ink, size*m.squash)
		}
	default:
		sin, cos := math.Sincos(float64(m.angle))
		dx, dy := float32(cos)*m.size*0.6, float32(sin)*m.size*0.6
		p.StrokePolyline([][2]float32{{m.x - dx, m.y - dy}, {m.x + dx, m.y + dy}}, max(m.size*0.8*m.squash, 1), ink)
	}
}
