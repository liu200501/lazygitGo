package app

import (
	"math"
	"sync"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/shader"
)

// The ink landscape is a wash painting: ridge behind ridge, each dark along its
// top and lost in the mist at its foot, and water in front, under a low warm sun.
// By night it is not that picture turned round, which would look like a negative:
// the moon is out, the sky holds a little of its light, and the hills stand before it as shadows, the
// nearer the darker, with pale mist at their feet.
//
// The hills never move, so they are painted once, on a canvas. Only the mist
// that drifts over them is worked out for each picture, with now and then a
// flight of birds, and a boat on the water.

// inkRate is how many pictures of it show in a second.
const inkRate = 15

const inkW, inkH = 1536, 768

// inkViewW and inkViewH are the size of the canvas for the water and the mist,
// which are soft and can be enlarged.
const inkViewW, inkViewH = 1152, 576

const (
	// inkFlight is how often birds come by, and inkCrossing how long they take
	// to cross the window, in seconds.
	inkFlight, inkCrossing = 48.0, 34.0
)

var inkHills = sync.OnceValue(func() *ui.Canvas { return ui.NewCanvas(inkW, inkH) })

// inkAspect is the shape of the window that inkHills was painted for, and
// inkNight whether for a dark theme.
var (
	inkAspect float32
	inkNight  bool
)

const inkNoise = `
func hash(p vec2) float {
	q := fract(p * vec2(0.1031, 0.1130))
	q += dot(q, q.yx+33.33)
	return fract((q.x + q.y) * q.x)
}

func noise(p vec2) float {
	i := floor(p)
	f := fract(p)
	f = f * f * (3 - 2*f)
	return mix(mix(hash(i), hash(i+vec2(1, 0)), f.x), mix(hash(i+vec2(0, 1)), hash(i+vec2(1, 1)), f.x), f.y)
}

// turn leans p over, so that the squares noise is made of line up with nothing.
func turn(p vec2) vec2 {
	return vec2(p.x*0.8-p.y*0.6, p.x*0.6+p.y*0.8)
}

// fog is how thick the drifting mist is at q.
func fog(q vec2, aspect, near, seconds float) float {
	// The far ranges and the water share one mist, or it would show their edges.
	near = 0.8 * smoothstep(0.5, 0.66, near)
	drift := seconds * (0.018 + 0.014*near)
	p := vec2(q.x*aspect*1.3, q.y*4.6+near*5)
	p += 0.5 * vec2(noise(turn(p*0.9)+7), noise(turn(p*0.9)+19))
	a := turn(p + vec2(-drift, 0))
	b := turn(turn(p*2.1 + vec2(-drift*1.7, drift*0.4)))
	c := turn(turn(turn(p*4.3 + vec2(-drift*2.6, 3))))
	return smoothstep(0.34, 0.72, noise(a)*0.56+noise(b)*0.3+noise(c)*0.14)
}
`

// inkWaves is the water, which starts at the far shore. Its ripples run closer
// together and flatter the farther off they are.
const inkWaves = `
const shore = 0.7

// ripples is how the water stands at q, from 0 to 1, as it flows by.
func ripples(q vec2, aspect, seconds float) float {
	off := q.y - shore
	row := log(off+0.035) * 17
	x := (q.x - 0.5) * aspect / (off + 0.11)
	a := noise(vec2(x*1.5-seconds*0.16, row*1.4-seconds*0.22))
	b := noise(vec2(x*3.1+seconds*0.11+9, row*2.7-seconds*0.34+4))
	c := noise(vec2(x*0.7-seconds*0.05+21, row*0.6+seconds*0.05))
	return a*0.45 + b*0.35 + c*0.2
}
`

// inkRanges are the ranges of hills, the farthest first: where across the window
// each gathers, how far it spreads, how high it rises and where its foot is. They
// stand left and right by turns, about one great peak, and leave the water open.
var inkRanges = []float32{
	0.60, 0.30, 0.26, 0.70,
	0.24, 0.17, 0.29, 0.70,
	0.80, 0.20, 0.22, 0.70,
	0.45, 0.26, 0.12, 0.70,
	0.99, 0.22, 0.24, 0.745,
	0.00, 0.24, 0.27, 0.80,
	0.97, 0.17, 0.16, 0.825,
}

// inkHillShader paints how dark the ink is in red, or by night how light the
// place is, and where there is a hill in blue. Green is how near that hill is,
// and on the water how much of the hills it mirrors.
var inkHillShader = sync.OnceValue(func() *shader.Shader {
	return shader.MustCompile(`package main

var Aspect float
var Night float
var Ranges [7]vec4
` + inkNoise + `
// crags is the height at x of peaks that stand one to each unit of the way.
func crags(x, seed float) float {
	best := 0.0
	for k := 0; k < 3; k++ {
		i := floor(x) + float(k) - 1
		at := i + 0.5 + 0.6*(hash(vec2(i, seed))-0.5)
		tall := 0.25 + 0.75*pow(hash(vec2(i, seed+7)), 1.4)
		d := (x - at) / (0.34 + 0.42*hash(vec2(i, seed+13)))
		// One side is steeper than the other.
		d *= 1 + (hash(vec2(i, seed+19))-0.5)*0.7*sign(d)
		best = max(best, tall*max(1.12-sqrt(d*d+0.0144), 0))
	}
	return best
}

func Fragment(dst vec4, pos vec2) vec4 {
	q := pos / rectSize()
	x := q.x * Aspect
	soft := 0.7 / rectSize().y
	// By night there is light in the sky low down, and in the mist. The water,
	// from the far shore on, gives it back and darkens toward the viewer.
	level := (q.y - 0.68) / 0.36
	glow := exp(-level * level)
	shore := step(0.7, q.y)
	ink := Night * mix(0.72*glow, 0.14+0.5*exp((0.7-q.y)/0.1), shore)
	near := 0.0
	land := 0.0
	for l := 0; l < 7; l++ {
		n := float(l) / 6
		seed := float(l)*17 + 3
		place := Ranges[l]
		off := (q.x - place.x) / place.y
		gather := exp(-off * off)

		along := x*mix(3.2, 2, n) + float(l)*5.3
		bent := along + 0.1*(noise(vec2(along*3.1, seed+3))-0.5) + 0.035*(noise(vec2(along*11, seed+4))-0.5)
		shape := 0.6*crags(bent, seed) + 0.42*crags(bent*2.3+4, seed+40) + 0.16*noise(vec2(along*1.1, seed+60))
		broken := abs(noise(vec2(along*7, seed+70))-0.5)*0.11 + abs(noise(vec2(along*19, seed+71))-0.5)*0.05 + abs(noise(vec2(along*52, seed+72))-0.5)*0.022
		rise := (0.16 + 0.84*gather) * place.z
		body := shape*rise + 0.22*gather*place.z
		tall := body + broken*(0.35+shape)*rise
		// The near ranges end in the water; the far ones run on into the mist.
		by := step(0.6, n)
		body -= 0.045 * by
		tall -= 0.045 * by
		thin := mix(smoothstep(0.01, 0.07, tall), step(0, tall), by)
		if n > 0.75 {
			// Trees along the crest.
			tall += smoothstep(0.45, 0.7, noise(vec2(x*7, seed+80))) * (0.009*noise(vec2(x*70, seed+81)) + 0.004*noise(vec2(x*190, seed+82))) * smoothstep(0, 0.05, tall)
		}
		cover := smoothstep(-soft, soft, q.y-place.w+tall) * thin * smoothstep(place.w+soft, place.w-soft, q.y)

		// The wash pools along the crest and thins on its way down. It follows
		// the body of the hill, or each stone of the crest would draw a streak.
		deep := max(q.y-place.w+body+0.02*rise, 0)
		fall := (mix(0.05, 0.085, n) + 0.16*body) * (0.75 + 0.5*noise(vec2(x*2.3, seed+95)))
		wash := 0.6*exp(-deep/fall)*(0.72+0.56*noise(vec2(x*6+deep*7, q.y*8+seed)))
		wash += 0.2 * exp(-max(q.y-place.w+tall, 0)/0.006)
		// Dry strokes down the slopes, leaning one way and the other.
		lean := (noise(vec2(along*1.7, seed+97)) - 0.5) * 46
		fold := smoothstep(0.56, 0.84, noise(vec2(x*30+deep*lean, deep*11+seed)))
		wash += 0.17 * fold * exp(-deep/(fall*1.3)) * (1 - exp(-deep/0.02)) * mix(0.5, 1, n)
		wash *= mix(0.3, 1, pow(n, 1.2)) * mix(smoothstep(place.w+0.01, place.w-0.12, q.y), 1, 0.45*by)

		// A shadow, lost in the mist as it nears its foot.
		shade := mix(0.47, 0.05, pow(n, 0.7)) * (1 - 0.16*fold*exp(-deep/0.12))
		shade += 0.05 * exp(-max(q.y-place.w+tall, 0)/0.005)
		shade = mix(shade, 0.56*glow, exp(-max(place.w-q.y, 0)/0.05)*mix(0.6, 0.15, by))
		wash = mix(wash, shade, Night)

		ink = mix(ink, wash, cover)
		keep := near
		// The water under a hill mirrors it, a little drawn out.
		sunk := q.y - place.w
		mirror := step(0, sunk) * thin * smoothstep(tall+0.015, tall-0.03, sunk*1.25) * exp(-max(sunk, 0)/0.09) * mix(0.4, 0.9, n)
		near = mix(max(near*step(0.5, 1-land), mirror), n, cover)
		if land > 0.5 && cover < 0.5 {
			near = keep
		}
		land = max(land, cover)
	}
	return vec4(clamp(ink, 0, 1), near, land, 1)
}
`)
})

// inkShader shows the hills through the mist that drifts between them, and the sun
// behind them.
var inkShader = sync.OnceValue(func() *shader.Shader {
	return shader.MustCompile(`package main

var Tints [4]vec4
var Seconds float
var Aspect float
var Strength float
` + inkNoise + inkWaves + `
func Fragment(dst vec4, pos vec2) vec4 {
	q := pos / rectSize()
	hills := image0Sample(q * image0Size())
	near := hills.g
	water := step(shore, q.y) * (1 - hills.b)
	wave := 0.0
	if water > 0 {
		wave = ripples(q, Aspect, Seconds)
		sway := (wave - 0.5) * (0.012 + 0.09*(q.y-shore))
		seen := image0Sample((q + vec2(sway, 0)) * image0Size())
		near = mix(seen.g, 0.8, seen.b)
	}
	thick := fog(q, Aspect, near*hills.b+0.5*water, Seconds)
	ink := hills.r * (1 - 0.86*thick)
	// The far hills in it are pale, and the brush adds the ripples.
	lines := smoothstep(0.57, 0.66, wave) * smoothstep(0.78, 0.67, wave)
	fore := smoothstep(shore, shore+0.03, q.y)
	ink = mix(ink, 0.05*(1-fore*0.6)+near*0.3*(0.65+0.7*wave)+lines*0.15*fore, water)
	tint := mix(Tints[0].rgb, Tints[1].rgb, near)
	a := clamp(ink*0.74*Strength, 0, 1)
	// The mist catches a little light where the hills stand.
	veil := thick * 0.055 * (1 - 0.7*water) * Strength * smoothstep(0.2, 0.5, q.y) * smoothstep(1, 0.75, q.y)
	c := vec4(Tints[0].rgb, 1) * veil
	c = vec4(tint, 1)*a + c*(1-a)
	// The sun stands behind all that. The hills hide it and most of its glow.
	strength := min(Strength, 1)
	away := length((q - vec2(0.735, 0.2)) * vec2(Aspect, 1))
	sun := (0.34*exp(-away*away*22) + 0.1*exp(-away*3.5)) * strength * mix(1, 0.35, hills.b)
	soft := 0.6 / (pixelScale() * rectSize().y)
	disc := (1 - smoothstep(0.052-soft, 0.052+soft, away)) * (1 - hills.b) * strength
	sun = mix(sun, 0.95-0.3*thick, disc)
	if water > 0 {
		// It lies on the water in pieces, below where it stands.
		off := q.y - shore
		path := (q.x - 0.735) * Aspect / (0.05 + 0.3*off)
		sun += exp(-path*path) * smoothstep(0.5, 0.68, wave) * 0.55 * smoothstep(-0.005, 0.02, off) * strength
	}
	c += vec4(Tints[2].rgb, 1) * clamp(sun, 0, 1) * (1 - c.a)
	grain := (fract(sin(dot(dst.xy, vec2(12.9898, 78.233)))*43758.5453) - 0.5) / 200
	return clamp(c+grain*min(c.a*12, 1), 0, 1)
}
`)
})

// inkNightShader shows the same hills by moonlight.
var inkNightShader = sync.OnceValue(func() *shader.Shader {
	return shader.MustCompile(`package main

var Tints [4]vec4
var Seconds float
var Aspect float
var Strength float
` + inkNoise + inkWaves + `
func Fragment(dst vec4, pos vec2) vec4 {
	q := pos / rectSize()
	hills := image0Sample(q * image0Size())
	near := hills.g
	water := step(shore, q.y) * (1 - hills.b)
	thick := fog(q, Aspect, near*hills.b+0.5*water, Seconds)
	strength := min(Strength, 1.4)
	// The mist is light itself, and lies low.
	low := smoothstep(0.3, 0.6, q.y) * smoothstep(0.98, 0.72, q.y)
	light := (hills.r*(0.8+0.4*thick) + 0.2*thick*low*mix(0.5, 1, hills.b)) * 0.42 * strength
	glint := 0.0
	if water > 0 {
		wave := ripples(q, Aspect, Seconds)
		off := q.y - shore
		sway := (wave - 0.5) * (0.012 + 0.09*off)
		seen := image0Sample((q + vec2(sway, 0)) * image0Size())
		mirror := mix(seen.g, 0.85, seen.b)
		// The crests hold the light of the sky, but for where the hills are.
		crest := smoothstep(0.5, 0.74, wave)
		wet := (hills.r*(0.72+0.5*wave) + 0.26*crest*smoothstep(0, 0.05, off)) * (1 - 0.82*mirror) * 0.42 * strength
		light = mix(light, wet+thick*0.05*exp(-off/0.05), water)
		// The moon lies on it in pieces, below where it stands.
		path := (q.x - 0.735) * Aspect / (0.035 + 0.3*off)
		glint = exp(-path*path) * smoothstep(0.52, 0.68, wave) * (1 - 0.75*mirror) * 0.5 * water * smoothstep(-0.005, 0.02, off) * min(strength, 1)
	}
	away := length((q - vec2(0.735, 0.2)) * vec2(Aspect, 1))
	halo := (0.2*exp(-away/0.09) + 0.1*exp(-away/0.3)) * strength * mix(1, 0.3, hills.b)
	light = clamp(light, 0, 0.8)
	// What is near is darker than the window itself.
	dark := 0.5 * hills.b * near * (1 - hills.r) * min(strength, 1)
	c := vec4(Tints[0].rgb*light, light+(1-light)*dark)
	c = vec4(mix(Tints[0].rgb, Tints[2].rgb, 0.55), 1)*halo + c*(1-halo)
	c = vec4(mix(Tints[0].rgb, Tints[2].rgb, 0.7), 1)*glint + c*(1-glint)
	soft := 0.6 / (pixelScale() * rectSize().y)
	disc := (1 - smoothstep(0.036-soft, 0.036+soft, away)) * (1 - hills.b) * min(strength, 1)
	seas := smoothstep(0.42, 0.75, noise(turn(q*vec2(Aspect, 1)*46)))
	face := Tints[2].rgb * (1 - 0.13*seas) * (1 - 0.1*smoothstep(0.02, 0.036, away))
	disc *= 0.96 - 0.25*thick
	c = vec4(face, 1)*disc + c*(1-disc)
	grain := (fract(sin(dot(dst.xy, vec2(12.9898, 78.233)))*43758.5453) - 0.5) / 128
	return clamp(c+vec4(grain, grain, grain, 0)*min(c.a*12, 1), 0, 1)
}
`)
})

// inkShow enlarges the canvas of the moment, with a grain finer than one step of
// color that keeps the dark from banding.
var inkShow = sync.OnceValue(func() *shader.Shader {
	return shader.MustCompile(`package main

var Strength float

func Fragment(dst vec4, pos vec2) vec4 {
	c := image0Sample(pos / rectSize() * image0Size())
	grain := (fract(sin(dot(dst.xy, vec2(12.9898, 78.233)))*43758.5453) - 0.5) / 200
	return clamp(c*Strength+grain*min(c.a*12, 1), 0, 1)
}
`)
})

// inkView holds the hills and the water of the moment inkViewed. Mist and ripples
// are costly and soft, so they are worked out once for all panels, and for as many
// pixels however large the window is.
var inkView = sync.OnceValue(func() *ui.Canvas { return ui.NewCanvas(inkViewW, inkViewH) })

var inkViewed struct {
	seconds float64
	aspect  float32
	amount  float64
	night   bool
	tints   [4]s.Color
}

func paintInk(p *ui.Painter, r ui.Rect, now sceneMoment, tints [4]s.Color, strength float32) {
	sheet, fast, night := now.sheet, p.Accelerated(), p.Theme().Dark
	clipPaint(p, r, panelRadius(p, r, sheet), func() {
		if fast {
			aspect := sheet.W / max(sheet.H, 1)
			// Painting them takes a while, too long for each step of a resize.
			if inkNight != night || math.Abs(float64(inkAspect-aspect)) > 0.02*float64(aspect) {
				inkAspect, inkNight = aspect, night
				dark := float32(0)
				if night {
					dark = 1
				}
				inkHills().Draw(p, safeCanvas(func(cp *ui.Painter) {
					inkHillShader().Draw(cp, ui.Rect{W: inkW, H: inkH}, shader.Options{Uniforms: map[string]any{"Aspect": aspect, "Night": dark, "Ranges": inkRanges}})
				}))
			}
			view := inkViewed
			view.seconds, view.aspect, view.amount, view.night, view.tints = math.Mod(now.run(), 36000), aspect, now.choice.amount, night, tints
			if view != inkViewed {
				inkViewed = view
				look := inkShader()
				if night {
					look = inkNightShader()
				}
				inkView().Draw(p, safeCanvas(func(cp *ui.Painter) {
					look.Draw(cp, ui.Rect{W: inkViewW, H: inkViewH}, shader.Options{Images: [4]*ui.Bitmap{inkHills().Bitmap()}, Uniforms: map[string]any{
						"Tints": tintValues(tints), "Seconds": float32(view.seconds), "Aspect": aspect, "Strength": float32(math.Sqrt(view.amount))}})
				}))
			}
			inkShow().Draw(p, sheet, shader.Options{Images: [4]*ui.Bitmap{inkView().Bitmap()}, Uniforms: map[string]any{"Strength": min(strength, 1)}})
		} else {
			paintInkSimply(p, sheet, tints, strength*float32(math.Sqrt(now.choice.amount)), night)
		}
		ink, lamp := tints[3].Alpha(min(0.8*strength, 1)), s.Hex("#ffb45e").Alpha(0)
		if night {
			ink = tints[3].Alpha(min(0.6*strength, 1))
			lamp = s.Hex("#ffb45e").Alpha(min(strength, 1))
		}
		markBatch.rects, markBatch.data = markBatch.rects[:0], markBatch.data[:0]
		for _, f := range now.inkFigures(night) {
			// No more is painted than the boat, its line and its image need.
			left, right, up, down := f.size*1.2+1, f.size*1.2+1, f.size*1.2+1, f.size*1.2+1
			if f.kind == inkFerry || f.kind == inkAngler {
				up, down = f.size*1.05+1, f.size*0.85+1
			}
			if f.kind == inkAngler {
				// The rod reaches out before the bow.
				if f.turn > 0 {
					right = f.size*1.85 + 1
				} else {
					left = f.size*1.85 + 1
				}
			}
			if f.x+right < r.X || f.y+down < r.Y || f.x-left > r.X+r.W || f.y-up > r.Y+r.H {
				continue
			}
			if !fast {
				f.draw(p, ink.Alpha(f.alpha))
				continue
			}
			waterline := f.row
			if f.kind == inkFerry || f.kind == inkAngler {
				waterline += 0.14 * f.size / sheet.H
			}
			x, y := batchQuad(p.Scale(), f.x-left, f.y-up, f.x+right, f.y+down)
			markBatch.data = append(markBatch.data, float32(f.kind), f.x-x, f.y-y, f.size, f.turn, f.alpha, f.beat, f.act, float32(f.load), f.lamp, f.mood,
				inkBehind(waterline), f.x-sheet.X, f.y-sheet.Y)
		}
		if len(markBatch.rects) > 0 {
			inkFigureShader().DrawInstances(p, shader.Instances{Rects: markBatch.rects, Data: markBatch.data, Stride: 14},
				shader.Options{Images: [4]*ui.Bitmap{inkHills().Bitmap()},
					Uniforms: map[string]any{"Ink": ink, "Lamp": lamp, "Sheet": [2]float32{sheet.W, sheet.H}, "Feet": inkFeet()}})
		}
	})
}

// paintInkSimply washes three ridges in, in strips, where there is no GPU.
func paintInkSimply(p *ui.Painter, sheet ui.Rect, tints [4]s.Color, strength float32, night bool) {
	const wide = 6
	size, light := sheet.H*0.052, float32(0.95)
	if night {
		size, light = sheet.H*0.036, 0.8
	}
	p.Fill(ui.Rect{X: sheet.X + sheet.W*0.735 - size, Y: sheet.Y + sheet.H*0.2 - size, W: 2 * size, H: 2 * size}, tints[2].Alpha(min(light*strength, 1)), size)
	for layer := range 3 {
		n := float64(layer)
		for left := float32(0); left < sheet.W; left += wide {
			x := float64(left) / 260 * (1.4 - 0.25*n)
			tall := 0.5 + 0.3*math.Sin(x+n*2.1) + 0.16*math.Sin(x*2.3+n*4) + 0.04*math.Sin(x*7.1+n)
			top := sheet.H * float32(0.5+0.13*n-0.24*tall)
			p.FillGradient(ui.Rect{X: sheet.X + left, Y: sheet.Y + top, W: wide, H: sheet.H * 0.24},
				ui.LinearGradient{From: tints[min(layer, 1)].Alpha(min(float32(0.16+0.08*n)*strength, 1)), To: tints[0].Alpha(0), Angle: 180}, 0)
		}
	}
}
