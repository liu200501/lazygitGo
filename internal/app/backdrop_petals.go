package app

import (
	"cmp"
	"math"
	"slices"
	"sync"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/shader"
)

// stillPetal is a petal that lies on the ground, or a whole flower there or on a tree. lit is how bright it is.
// A shade is only its shadow.
type stillPetal struct {
	x, y, size, angle, squash, lit, soft, seed float32
	ink                                        s.Color
	flower, shade                              bool
}

// petalInks are the colors of the petals, where the last are for the ground.
var petalInks = []s.Color{s.Hex("#ffd3e0"), s.Hex("#ffe1ea"), s.Hex("#ffc4d6"), s.Hex("#ffecf2"), s.Hex("#fcb2c9"), s.Hex("#fbd9e5"), s.Hex("#f59fba"), s.Hex("#f9c6c4")}

// stillPetals draws petals as they lie: thin cups, whose rim curls up into the light.
var stillPetals = sync.OnceValue(func() *shader.Shader {
	return shader.MustCompile(`package main
` + leafSource + `
// petal is one from its foot at x -1 to its tip at x 1: broad and round, and thin as silk,
// so that what lies under it shows through.
func petal(u vec2, soft float, tint vec3, seed float, sun vec2, thin float) vec4 {
	h := clamp((u.x+1)/2, 0, 1)
	// No two are cut alike, and their rims are wavy.
	broad := 0.76 + 0.24*fract(seed*7.3)
	bend := 0.20 * (fract(seed*13.7) - 0.5) * sin(h*3.1)
	v := u.y - bend
	wave := leafNoise(vec2(h*5+seed*41, sign(v)*3+seed*17)) - 0.5
	wide := broad * pow(h, 0.52) * pow(max(1-pow(h, 3.2), 0), 0.5) * (1.12 + 0.16*wave)
	tip := 0.97 - 0.16*fract(seed*5.1)*(1-smoothstep(0, 0.20, abs(v))) + 0.07*(leafNoise(vec2(v*6, seed*50))-0.5)
	off := max(abs(v)-wide, max(u.x-tip, -1-u.x))
	soft = max(soft, 0.035)
	cover := 1 - smoothstep(-soft, soft, off)
	if cover <= 0 {
		return vec4(0)
	}
	side := v / max(wide, 0.05)
	// It is crumpled a little, in folds that run from its foot to its rim, and light
	// catches on those.
	fan := side * (0.55 + 0.45*h)
	folds := leafNoise(vec2(fan*3.2+seed*30, h*1.1+seed*9))
	next := leafNoise(vec2((fan+0.10)*3.2+seed*30, h*1.1+seed*9))
	crumple := leafNoise(vec2(u.x*3.4+seed*23, v*3.4+seed*61))
	slope := vec2(0.10*(0.5-h)+0.30*(crumple-0.5), 0.42*(folds-next)-0.10*side)
	light := 0.99 + 0.55*dot(slope, sun)
	// Fine threads run through it.
	threads := leafNoise(vec2(fan*21+seed*70, h*1.6))
	light *= 1 - 0.035*smoothstep(0.5, 0.85, threads)*smoothstep(1, 0.4, h)
	// Its color gathers at its foot and bleeds outward, and it is palest at the rim.
	blush := smoothstep(0.44, 0, h+0.18*(crumple-0.5))
	color := mix(tint, tint*vec3(0.99, 0.76, 0.85), blush)
	color = mix(color, vec3(1, 0.955, 0.97), 0.50*smoothstep(-0.34, 0.0, off)*smoothstep(0.3, 0.8, h))
	// The thinner it is, the more shows through: the most by its rim.
	dense := mix(1, 0.72+0.16*blush+0.12*folds-0.10*smoothstep(-0.22, 0, off), thin)
	return vec4(clamp(color*light, vec3(0), vec3(1)), 1) * cover * dense
}

func Fragment(dst vec4, pos vec2) vec4 {
	size := instanceData(2)
	turn := instanceData(3)
	lit := instanceData(5)
	c := cos(turn)
	k := sin(turn)
	p := pos - vec2(instanceData(0), instanceData(1))
	u := vec2(c*p.x+k*p.y, (c*p.y-k*p.x)/instanceData(4)) / size
	soft := (0.6/pixelScale() + instanceData(6)) / size
	tint := vec3(instanceData(8), instanceData(9), instanceData(10))
	seed := instanceData(7)
	sun := vec2(c*0.6-k*0.8, -c*0.8-k*0.6)
	kind := int(instanceData(11) + 0.5)
	got := vec4(0)
	if kind >= 2 {
		// Five of them make a flower, each over the one before.
		for i := 0; i < 5; i++ {
			at := (float(i) + 0.2*leafHash(vec2(float(i), seed*90))) * 1.2566
			w := vec2(cos(at)*u.x+sin(at)*u.y, cos(at)*u.y-sin(at)*u.x)
			own := fract(seed + float(i)*0.37) * 0.8
			one := petal(vec2(w.x*2.0-0.96, w.y*2.0), soft*2, tint, own, vec2(cos(at)*sun.x+sin(at)*sun.y, cos(at)*sun.y-sin(at)*sun.x), 0.35)
			got.rgb *= 1 - 0.35*exp(-6*max(length(vec2(w.x-0.5, w.y))-0.36, 0))*step(0, w.x)
			got = one + got*(1-one.a)
		}
		r := length(u)
		heart := 1 - smoothstep(0.08, 0.26, r)
		got.rgb = mix(got.rgb, vec3(0.80, 0.27, 0.44)*got.a, 0.7*heart)
		turned := atan2(u.y, u.x)
		thread := abs(fract(turned/6.2831853*13+seed)-0.5) * r * 0.48
		ends := 0.24 + 0.10*leafHash(vec2(floor(turned/6.2831853*13+seed), 3))
		got.rgb = mix(got.rgb, vec3(1, 0.88, 0.84)*got.a, 0.6*(1-smoothstep(0.006, 0.022+soft*0.5, thread))*step(r, ends))
		got.rgb = mix(got.rgb, vec3(0.98, 0.76, 0.36)*got.a, 1-smoothstep(0.02, 0.045+soft*0.5, length(vec2(thread, r-ends))))
	} else {
		got = petal(u, soft, tint, seed, sun, 1)
	}
	if kind == 1 || kind == 3 {
		return vec4(0.40, 0.13, 0.20, 1) * got.a * lit
	}
	// In the shade it is deeper and redder, as light comes through the others.
	color := got.rgb * mix(vec3(0.78, 0.58, 0.67), vec3(1.06, 1.01, 1.0), smoothstep(0, 0.85, lit))
	return vec4(clamp(color, vec3(0), vec3(got.a)), got.a)
}
`)
})

// drawPetals draws petals at a scale, one over the other.
func drawPetals(p *ui.Painter, scale float32, petals []stillPetal) {
	markBatch.rects, markBatch.data = markBatch.rects[:0], markBatch.data[:0]
	flush := func() {
		if len(markBatch.rects) > 0 {
			stillPetals().DrawInstances(p, shader.Instances{Rects: markBatch.rects, Data: markBatch.data, Stride: 12}, shader.Options{})
		}
		markBatch.rects, markBatch.data = markBatch.rects[:0], markBatch.data[:0]
	}
	for _, m := range petals {
		cx, cy, size := m.x*scale, m.y*scale, m.size*scale
		reach := 1.1*size + 2*m.soft*scale + 1
		x, y := batchQuad(p.Scale(), cx-reach, cy-reach, cx+reach, cy+reach)
		kind := float32(0)
		if m.shade {
			kind = 1
		}
		if m.flower {
			kind += 2
		}
		markBatch.data = append(markBatch.data, cx-x, cy-y, size, m.angle, m.squash, m.lit, m.soft*scale, m.seed,
			float32(m.ink.R)/255, float32(m.ink.G)/255, float32(m.ink.B)/255, kind)
		if len(markBatch.rects) >= 1000 {
			flush()
		}
	}
	flush()
}

// blossomTwig is a twig along points, with how many bunches of flowers hang from it. bare
// is how much of it, from where it comes in, has none, so that one sees what they hang on.
type blossomTwig struct {
	points  [][2]float64
	thick   float64
	bunches int
	bare    float64
}

// blossomSprig are twigs in bloom: flowers one can tell apart, in bunches with air between
// them, which hide the most of the wood.
type blossomSprig struct {
	// tree has the wood and the buds, which are behind the flowers, and tips is where
	// bunches hang.
	tree    blossomTree
	flowers []stillPetal
}

// growSprig has flowers so large grow on twigs. lit is how much light they are in.
func growSprig(seed int, twigs []blossomTwig, size, lit float64) (sprig blossomSprig) {
	chance := chances(seed)
	line := func(points ...[3]float64) {
		wood := make([][3]float32, 0, len(points))
		for _, p := range points {
			wood = append(wood, [3]float32{float32(p[0]), float32(p[1]), float32(p[2])})
		}
		sprig.tree.wood = append(sprig.tree.wood, wood)
	}
	for _, twig := range twigs {
		var points [][3]float64
		for i := range 25 {
			on := float64(i) / 24
			x, y := bend(twig.points, on)
			points = append(points, [3]float64{x + 1.5*math.Sin(on*17+twig.thick), y + 1.5*math.Sin(on*23), twig.thick * (1 - 0.72*on)})
		}
		line(points...)
		for n := range twig.bunches {
			on := twig.bare + (1-twig.bare)*(float64(n)+0.35+0.3*chance())/float64(twig.bunches)
			hx, hy := bend(twig.points, on)
			wide := size * (1.05 + 0.75*chance()) * (1.1 - 0.35*on)
			x, y := hx+(chance()-0.5)*size, hy+size*(0.25+0.75*chance())
			sprig.tree.tips = append(sprig.tree.tips, [2]float64{x, y + wide})
			type flower struct {
				stillPetal
				front float64
			}
			count := 4 + int(4*chance())
			bunch := make([]flower, 0, count)
			first := 2 * math.Pi * chance()
			for i := range count {
				out := math.Sqrt((float64(i) + 0.4) / float64(count))
				turn := first + 2.39996*float64(i) + 0.5*(chance()-0.5)
				dx, dy := out*math.Cos(turn), out*math.Sin(turn)
				front := math.Sqrt(max(1-out*out, 0))
				bright := lit + 0.22*front - 0.20*dy + 0.30*(chance()-0.5)
				bunch = append(bunch, flower{stillPetal{x: float32(x + dx*wide), y: float32(y + dy*wide), size: float32(size * (0.82 + 0.36*chance())),
					// It faces away from the middle of its bunch.
					angle: float32(turn + math.Pi/2), squash: float32(0.52 + 0.46*math.Sqrt(front)), lit: float32(min(max(bright, 0.05), 1)), seed: float32(chance()),
					ink: petalInks[int(4.9*math.Pow(chance(), 1.3))], flower: true}, front + 0.3*chance()})
			}
			slices.SortStableFunc(bunch, func(a, b flower) int { return cmp.Compare(a.front, b.front) })
			for _, f := range bunch {
				line([3]float64{hx, hy, 1.4}, [3]float64{(hx+float64(f.x))/2 + 2, (hy + float64(f.y)) / 2, 1.2}, [3]float64{float64(f.x), float64(f.y), 1.2})
				if f.front > 0.62 {
					// Its shadow is on those round it, and not on the air.
					shade := f.stillPetal
					shade.shade, shade.lit, shade.soft = true, 0.34, 0.16*f.size
					shade.x -= 0.08 * f.size
					shade.y += 0.13 * f.size
					sprig.flowers = append(sprig.flowers, shade)
				}
				sprig.flowers = append(sprig.flowers, f.stillPetal)
			}
			// Buds that have yet to open hang below some.
			if chance() < 0.55 {
				for k := range 1 + int(2.2*chance()) {
					down := math.Pi/2 + 0.45*(float64(k)-0.7) + 0.3*(chance()-0.5)
					long := wide + size*(0.9+0.7*chance())
					ex, ey := x+long*math.Cos(down), y+long*math.Sin(down)
					line([3]float64{hx, hy, 1.3}, [3]float64{(hx+ex)/2 + 2, (hy + ey) / 2, 1}, [3]float64{ex, ey, 1.1})
					sprig.tree.parts = append(sprig.tree.parts, blossomPart{blossomBud, float32(ex + 4*math.Cos(down)), float32(ey + 4*math.Sin(down)), float32(size * (0.36 + 0.12*chance())), float32(down), 1, 0.8, float32(chance())})
				}
			}
		}
	}
	return sprig
}

// draw paints them at so many pixels for each DIP of their room.
func (sprig blossomSprig) draw(p *ui.Painter, scale float32, inks [4]s.Color) {
	sprig.tree.draw(p, scale, inks)
	if shadersRun(p) {
		drawPetals(p, scale, sprig.flowers)
		return
	}
	for _, f := range sprig.flowers {
		if !f.shade {
			p.Fill(ui.Rect{X: (f.x - f.size*0.8) * scale, Y: (f.y - f.size*0.8) * scale, W: 1.6 * f.size * scale, H: 1.6 * f.size * scale}, f.ink, 0.8*f.size*scale)
		}
	}
}
