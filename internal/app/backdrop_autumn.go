package app

import (
	"cmp"
	_ "embed" // the pictures
	"fmt"
	"math"
	"slices"
	"strings"
	"sync"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/shader"
)

// Autumn leaves fall in one of two views: across a wood in low sun, onto ground covered
// in leaves, or up into the crown, from where they come toward the user.
// They are made to look like photographs. As a lens does, it has only what is as far off
// as the falling leaves in focus. The rest never changes: it is a picture, which
// TestPaintAutumnPictures paints and blurs, and a shader shows that with a little sun.

// mapleOutline is one half of a leaf's outline, from its tip to its foot, across and up.
// Its stalk hangs from the foot.
var mapleOutline = [][2]float64{{0, 1}, {0.06, 0.83}, {0.17, 0.80}, {0.15, 0.66}, {0.24, 0.62}, {0.17, 0.44}, {0.19, 0.31}, {0.31, 0.42}, {0.34, 0.58}, {0.45, 0.52}, {0.55, 0.60}, {0.84, 0.63},
	{0.72, 0.45}, {0.77, 0.30}, {0.61, 0.25}, {0.46, 0.12}, {0.58, 0.09}, {0.72, -0.06}, {0.52, -0.10}, {0.42, -0.24}, {0.22, -0.17}, {0, -0.14}}

// leafSource has the two leaves, maple and beech, at u, whose tip is at x 1 and whose
// stalk ends near x -0.9. They give the leaf's color, which is not multiplied. soft is how
// blurred its edge is, in lengths of the leaf, seed makes it unlike the others, sun is the
// way to the light, and stalk is 0 for a leaf without one.
var leafSource = func() string {
	var b strings.Builder
	b.WriteString(`
func leafHash(p vec2) float {
	q := fract(p * vec2(0.1031, 0.1130))
	q += dot(q, q.yx+33.33)
	return fract((q.x + q.y) * q.x)
}

func leafNoise(p vec2) float {
	i := floor(p)
	f := fract(p)
	f = f * f * (3 - 2*f)
	return mix(mix(leafHash(i), leafHash(i+vec2(1, 0)), f.x), mix(leafHash(i+vec2(0, 1)), leafHash(i+vec2(1, 1)), f.x), f.y)
}

// leafEdge is how far p is from the line from a to b, squared, and whether a line from p
// to the right crosses it.
func leafEdge(p vec2, a vec2, b vec2) vec2 {
	e := b - a
	w := p - a
	off := w - e*clamp(dot(w, e)/dot(e, e), 0, 1)
	crosses := 0.0
	if abs(step(p.y, a.y)-step(p.y, b.y)) > 0.5 {
		crosses = step(p.x, a.x+e.x*w.y/e.y)
	}
	return vec2(dot(off, off), crosses)
}

// leafSkin is the color of a leaf's blade: worn is how near its edge it is, from 0 to 1.
func leafSkin(u vec2, tint vec3, seed float, worn float, fine float) vec3 {
	at := u*vec2(1, 1) + seed*vec2(37, 91)
	large := leafNoise(at*1.7+5)
	patches := leafNoise(at*4.3) * 0.6 + leafNoise(at*9.1+3)*0.4
	color := mix(tint*vec3(1.08, 1.13, 1.04), tint*vec3(0.92, 0.72, 0.66), smoothstep(0.28, 0.72, 0.55*large+0.3*patches+0.25*worn))
	color = mix(color, tint*vec3(0.60, 0.42, 0.42), 0.55*worn*smoothstep(0.35, 0.7, patches))
	// Brown spots, and a grain.
	color = mix(color, tint*vec3(0.42, 0.30, 0.32), 0.65*fine*smoothstep(0.76, 0.86, leafNoise(at*13+17)))
	color *= 1 + 0.12*fine*(leafNoise(at*34)-0.5)
	return color
}

func leafStalk(u vec2, bent float, soft float, seed float, stalk float) float {
	at := clamp((-0.12-u.x)/0.78, 0, 1)
	thin := 0.013 + 0.010*at + 0.4*soft
	return stalk * (1 - smoothstep(thin-0.6*soft, thin+0.6*soft, abs(bent-0.4*at*at*(fract(seed*7)-0.5)))) * step(u.x, -0.1) * step(-0.9, u.x) * min(1, 0.024/thin)
}

func beech(u vec2, soft float, tint vec3, seed float, sun vec2, stalk float) vec4 {
	bent := u.y + 0.10*(fract(seed*5)-0.5)*u.x*u.x
	h := clamp((u.x+0.62)/1.5, 0, 1)
	side := abs(bent)
	wide := 0.92 * pow(h, 0.62) * pow(1-h, 0.80) * (0.92 + 0.2*fract(seed*11))
	// A vein runs to each tooth of its rim.
	row := (u.x - side*0.95) * 8.5
	tooth := fract(row)
	d := side - wide - 0.022*tooth*smoothstep(0, 0.2, wide)
	v := (1 - smoothstep(-soft, soft, d)) * step(-0.62, u.x) * step(u.x, 0.88)
	long := leafStalk(u+vec2(-0.42, 0), bent, soft, seed, stalk)
	if v+long <= 0 {
		return vec4(0)
	}
	fine := 1 - smoothstep(0.02, 0.07, soft)
	color := leafSkin(u*vec2(1, 1.3), tint, seed, smoothstep(-0.14, 0.02, d), fine)
	way := 1.0
	if bent < 0 {
		way = -1
	}
	color *= 1 + 0.17*way*sun.y*smoothstep(0, 0.05, side) + 0.13*fine*sin(row*6.283)*sun.x
	vein := max(1-smoothstep(0, 0.016+soft, side), 0.6*(1-smoothstep(0.03, 0.11+4*soft, min(tooth, 1-tooth))))
	color = mix(color, tint*vec3(0.52, 0.36, 0.34), 0.6*fine*vein)
	color = mix(color, tint*vec3(0.42, 0.26, 0.26), long*(1-v))
	return vec4(clamp(color, vec3(0), vec3(1)), max(v, long))
}

func maple(u vec2, soft float, tint vec3, seed float, sun vec2, stalk float) vec4 {
	// No leaf is quite straight, nor are its two halves alike.
	bent := u.y + 0.07*sin(u.x*2.6+seed*6.28) + 0.03*(leafNoise(u*5+seed*50)-0.5)
	p := vec2(abs(bent), u.x+0.04*(leafNoise(u.yx*4+seed*80)-0.5))
	near := vec2(9, 0)
	got := vec2(0)
`)
	for i, to := range mapleOutline[1:] {
		from := mapleOutline[i]
		fmt.Fprintf(&b, "\tgot = leafEdge(p, vec2(%.3f, %.3f), vec2(%.3f, %.3f))\n\tnear = vec2(min(near.x, got.x), near.y+got.y)\n", from[0], from[1], to[0], to[1])
	}
	b.WriteString(`	d := sqrt(near.x) * (1 - 2*step(0.5, fract(near.y*0.5)*2))
	v := 1 - smoothstep(-soft, soft, d)
	long := leafStalk(u, bent, soft, seed, stalk)
	if v+long <= 0 {
		return vec4(0)
	}
	fine := 1 - smoothstep(0.02, 0.07, soft)
	// The vein of the lobe it is on, and where that is along it and beside it.
	w := p - vec2(0, -0.14)
	turn := atan2(w.x, w.y)
	lobe := 0.0
	if turn > 1.17 {
		lobe = 1.47
	} else if turn > 0.42 {
		lobe = 0.84
	}
	dir := vec2(sin(lobe), cos(lobe))
	across := vec2(dir.y, -dir.x)
	along := dot(w, dir)
	beside := dot(w, across)
	side := abs(beside)
	color := leafSkin(u, tint, seed, smoothstep(-0.12, 0.02, d), fine)
	// The blade rises on both sides of each vein, and again between the small ones, so
	// that the light falls on one side of them.
	light := vec2(sun.y, sun.x)
	if bent < 0 {
		light.x = -light.x
	}
	row := (along - side*0.8) * 7.5
	color *= 1 + 0.24*beside/(side+0.035)*dot(across, light) + 0.09*fine*sin(row*6.283)*dot(dir, light)
	small := fract(row)
	vein := 1 - smoothstep(0, 0.017*(1.2-along)+soft, side)
	vein = max(vein, 0.5*(1-smoothstep(0.02, 0.09+4*soft, min(small, 1-small)))*step(side, along*0.7))
	color = mix(color, tint*vec3(0.50, 0.32, 0.32), 0.62*fine*vein)
	color = mix(color, tint*vec3(0.50, 0.26, 0.26), long*(1-v))
	return vec4(clamp(color, vec3(0), vec3(1)), max(v, long))
}
`)
	return b.String()
}()

// leafDepths are the layers leaves fall in over the ground, from far to near.
var leafDepths = flutterDepths{
	{size: [2]float64{4, 7}, speed: [2]float64{22, 30}, alpha: [2]float64{0.6, 0.8}, swing: [2]float64{6, 12}, gust: [2]float64{17, 24}},
	{size: [2]float64{10, 17}, speed: [2]float64{44, 62}, alpha: [2]float64{0.95, 1}, swing: [2]float64{20, 34}, gust: [2]float64{35, 50}},
	{size: [2]float64{22, 32}, speed: [2]float64{82, 104}, alpha: [2]float64{1, 1}, swing: [2]float64{36, 54}, gust: [2]float64{66, 83}},
}

func layOutLeaves(now sceneMoment, sprites []backdropSprite) []backdropSprite {
	if now.choice.below {
		return now.leavesTowards(sprites)
	}
	return now.flutter(sprites, spriteLeaf, 9500, &leafDepths)
}

// leafShape is what soft tells of a leaf: 1 for a beech leaf, 0 for a maple's.
func leafShape(i int) float32 {
	if i%5 < 2 {
		return 1
	}
	return 0
}

// crownX and crownY are what is straight above the user as they look up: the leaves come
// from round there.
const crownX, crownY = 0.60, 0.30

// leafTurn is how long it takes until a leaf seen from below sets out once more, in
// seconds, and leafFlurries how many flurries there are in that time.
const leafTurn, leafFlurries = 17.0, 4

// flurry is how much of a turn leaf i is ahead of others. Leaves come down in flurries,
// one larger than another, with a few on their own in between.
func flurry(i int) float64 {
	if rainNoise(i, 31) < 0.16 {
		return rainNoise(i, 32)
	}
	which := 0
	for at := rainNoise(i, 33); which < leafFlurries-1; which++ {
		if at -= [leafFlurries]float64{0.36, 0.17, 0.29, 0.18}[which]; at < 0 {
			break
		}
	}
	return (float64(which) + 0.12 + 0.38*rainNoise(i, 34)) / leafFlurries
}

// petalLayer is how petals seen from below fall at one distance.
type petalLayer struct {
	// share is how many of all are in it. They set out from round the gap, so far apart
	// in parts of the window, and drift apart as near to the power of apart.
	share, wide, apart float64
	// size is that at first, and grows how far on toward the eye they come, where 1 is
	// right to it.
	size, grows float64
	// lasts is how long one falls, least and at most, in seconds.
	lasts [2]float64
	// comes is when the first and the last of them set out once the effect begins.
	comes [2]float64
	alpha float64
}

// petalLayers are those from far to near. The far ones come first and one by one, and the
// others when there is a depth for them to fall through.
var petalLayers = [...]petalLayer{
	{share: 0.56, wide: 0.95, apart: 0.45, size: 2.5, grows: 0.56, lasts: [2]float64{13, 18}, comes: [2]float64{0, 6}, alpha: 0.78},
	{share: 0.33, wide: 0.62, apart: 0.62, size: 2.7, grows: 0.79, lasts: [2]float64{10, 14}, comes: [2]float64{2.5, 10}, alpha: 0.95},
	{share: 0.11, wide: 0.40, apart: 0.74, size: 3.0, grows: 0.89, lasts: [2]float64{8.5, 12}, comes: [2]float64{6, 15}, alpha: 1},
}

// petalTurn is leafTurn for the petals.
const petalTurn = 20.0

// petalLayerOf is the layer petal i is in.
func petalLayerOf(i int) *petalLayer {
	at := rainNoise(i, 35)
	for n := range petalLayers[:len(petalLayers)-1] {
		if at -= petalLayers[n].share; at < 0 {
			return &petalLayers[n]
		}
	}
	return &petalLayers[len(petalLayers)-1]
}

// petalsTowards has petals fall from the gap in the crown toward the user, in layers.
func (now sceneMoment) petalsTowards(sprites []backdropSprite) []backdropSprite {
	w, h := float64(now.sheet.W), float64(now.sheet.H)
	x0, y0 := gapX*w, gapY*h
	if now.choice.left {
		x0 = w - x0
	}
	// In a larger window they are larger, and not more.
	scale := min(max(min(h/800, w/1280), 0.7), 1.8)
	count := min(now.perArea(4200*scale*scale), maxFlutter)
	for i := range now.pace.count(count) {
		layer := petalLayerOf(i)
		lasts := (layer.lasts[0] + (layer.lasts[1]-layer.lasts[0])*rainNoise(i, 2)) / now.choice.speed
		at, turn, swing, early := now.pace.phaseFrom(i, rainNoise(i, 4), now.seconds, now.choice.speed, lasts, petalTurn/now.choice.speed-lasts)
		if now.pace.left(i, count, turn) || early || at >= lasts {
			continue
		}
		if now.seconds > 0 && now.seconds-at < layer.comes[0]+(layer.comes[1]-layer.comes[0])*rainNoise(i, 36) {
			continue
		}
		of := func(k int) float64 { return rainNoise(i+509*(turn%4096), 20+k) }
		flies := flightOf(func(k int) float64 { return of(10 + k) }, false)
		on := at / lasts
		pose, along, dx, dy := flies.flightBelow(swing, on, lasts, now.choice.speed, now.pace.gaitAt(now.choice.speed))
		on += along
		// near is how much larger than at first it is seen: distance goes down evenly.
		near := 1 / (1 - layer.grows*(0.92+0.08*of(8))*on)
		spread := math.Pow(near, layer.apart)
		x := x0 + (of(0)-0.5)*layer.wide*w*spread
		y := y0 + (of(1)-0.5)*0.8*layer.wide*h*spread + 0.07*h*(near-1) + 0.10*h*on
		x = now.pace.carried(i, turn, now.choice.slant, func(slant float64) float64 { return x + 0.055*h*(near-1+now.gustBelow(x, slant)*spread)*slant })
		x += 8 * scale * spread * dx
		y += 8 * scale * spread * dy
		size := layer.size * (0.8 + 0.5*of(4)) * near * scale
		if reach := 1.5 * size; y > h+reach || x < -reach || x > w+reach {
			continue
		}
		shape, face := spritePetal, pose.flat
		if i%7 == 3 {
			// Many are whole flowers.
			shape, size, face = spriteBlossom, 1.25*size, atLeast(face, 0.55)
		}
		// They come out of the light little by little.
		alpha := min(on/0.16, 1) * min((1-on)/0.12, 1) * layer.alpha
		sprites = append(sprites, backdropSprite{kind: shape, x: now.sheet.X + float32(x), y: now.sheet.Y + float32(y), size: float32(size),
			angle: float32(math.Mod(pose.turn, 2*math.Pi)), squash: float32(face), alpha: float32(alpha), tint: i % 4,
			// Those about to pass the eye are too near for it to see them sharp.
			soft: float32(min(max(size/scale-12, 0)*0.30, 6) * scale), own: i})
	}
	slices.SortStableFunc(sprites, func(a, b backdropSprite) int { return cmp.Compare(a.size, b.size) })
	return sprites
}

// leavesTowards has leaves fall from the crown toward the user, who looks up. They
// set out small, spread out as they come nearer, and drop out of sight below. Some pass at
// a distance, and few come close by.
func (now sceneMoment) leavesTowards(sprites []backdropSprite) []backdropSprite {
	w, h := float64(now.sheet.W), float64(now.sheet.H)
	x0, y0 := crownX*w, crownY*h
	if now.choice.left {
		x0 = w - x0
	}
	// In a larger window they are larger, and not more.
	scale := min(max(min(h/800, w/1280), 0.7), 1.8)
	count := min(now.perArea(7500*scale*scale), maxFlutter)
	for i := range now.pace.count(count) {
		lasts := (8.5 + 5.5*rainNoise(i, 2)) / now.choice.speed
		at, turn, swing, early := now.pace.phaseFrom(i, flurry(i), now.seconds, now.choice.speed, lasts, leafTurn/now.choice.speed-lasts)
		if now.pace.left(i, count, turn) || early || at >= lasts {
			continue
		}
		of := func(k int) float64 { return rainNoise(i+509*(turn%4096), 20+k) }
		flies := flightOf(func(k int) float64 { return of(10 + k) }, true)
		on := at / lasts
		pose, along, dx, dy := flies.flightBelow(swing, on, lasts, now.choice.speed, now.pace.gaitAt(now.choice.speed))
		on += along
		// near is how much larger than at first it is seen: distance goes down evenly.
		close := of(8)
		near := 1 / (1 - (0.50+0.38*math.Sqrt(close))*on)
		spread := math.Pow(near, 0.5)
		x := x0 + (of(0)-0.5)*0.95*w*spread
		y := y0 + (of(1)-0.5)*0.75*h*spread + 0.06*h*(near-1)
		x = now.pace.carried(i, turn, now.choice.slant, func(slant float64) float64 { return x + 0.055*h*(near-1+now.gustBelow(x, slant)*spread)*slant })
		x += 14 * scale * spread * dx
		y += 14 * scale * spread * dy
		size := (4.4 + 6*close*(0.6+0.4*of(4))) * near * scale
		if reach := 1.5 * size; y > h+reach || x < -reach || x > w+reach {
			continue
		}
		alpha := min(on/0.14, 1) * min((1-on)/0.08, 1) * min(0.42+0.05*size/scale, 1)
		sprites = append(sprites, backdropSprite{kind: spriteLeaf, x: now.sheet.X + float32(x), y: now.sheet.Y + float32(y), size: float32(size),
			angle: float32(math.Mod(pose.turn, 2*math.Pi)), squash: float32(pose.flat),
			alpha: float32(alpha), tint: i % 4, soft: leafShape(i), own: i})
	}
	slices.SortStableFunc(sprites, func(a, b backdropSprite) int { return cmp.Compare(a.size, b.size) })
	return sprites
}

// stillLeaf is a leaf that hangs, or lies, in one of the pictures. lit is how bright it is,
// and soft how blurred. A shade is only the shadow of one.
type stillLeaf struct {
	x, y, size, angle, squash, lit, soft, seed float32
	ink                                        s.Color
	beech, shade                               bool
}

// leafInks are the colors leaves have on a tree and on the ground, where some are pale
// and dry.
var leafInks = []s.Color{s.Hex("#d9641c"), s.Hex("#c8431a"), s.Hex("#e08a24"), s.Hex("#a82a18"), s.Hex("#e2a433"), s.Hex("#8a3a1c"), s.Hex("#d9b184"), s.Hex("#b98a62")}

// chances gives one number after the other from 0 to 1, always the same ones.
func chances(seed int) func() float64 {
	n := 0
	return func() float64 { n++; return rainNoise(n, seed) }
}

// stillLeaves draws the leaves of the pictures.
var stillLeaves = sync.OnceValue(func() *shader.Shader {
	return shader.MustCompile(`package main
` + leafSource + `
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
	kind := instanceData(11)
	got := vec4(0)
	if kind > 1.5 {
		got = maple(u, soft, tint, seed, sun, 0)
		return vec4(0.05, 0.015, 0.01, 1) * got.a * lit
	}
	if kind > 0.5 {
		got = beech(u, soft, tint, seed, sun, 1)
	} else {
		got = maple(u, soft, tint, seed, sun, 1)
	}
	// It curls up at the rim, which one side of it shows to the light.
	color := got.rgb * (1 + 0.30*dot(u, sun))
	// In the shade it is redder, and where the sun shines through, it glows.
	color *= mix(vec3(0.34, 0.24, 0.27), vec3(1), min(lit*1.5, 1))
	glow := smoothstep(0.66, 1, lit)
	color = mix(color, color*vec3(1.22, 1.22, 1.0)+vec3(0.07, 0.04, 0), glow)
	return vec4(clamp(color, vec3(0), vec3(1)), 1) * got.a
}
`)
})

// drawLeaves draws leaves at a scale, one over the other.
func drawLeaves(p *ui.Painter, scale float32, leaves []stillLeaf) {
	markBatch.rects, markBatch.data = markBatch.rects[:0], markBatch.data[:0]
	flush := func() {
		if len(markBatch.rects) > 0 {
			stillLeaves().DrawInstances(p, shader.Instances{Rects: markBatch.rects, Data: markBatch.data, Stride: 12}, shader.Options{})
		}
		markBatch.rects, markBatch.data = markBatch.rects[:0], markBatch.data[:0]
	}
	for _, m := range leaves {
		cx, cy, size := m.x*scale, m.y*scale, m.size*scale
		reach := 1.08*size + 2*m.soft*scale + 1
		x, y := batchQuad(p.Scale(), cx-reach, cy-reach, cx+reach, cy+reach)
		kind := float32(0)
		if m.beech {
			kind = 1
		}
		if m.shade {
			kind = 2
		}
		markBatch.data = append(markBatch.data, cx-x, cy-y, size, m.angle, m.squash, m.lit, m.soft*scale, m.seed,
			float32(m.ink.R)/255, float32(m.ink.G)/255, float32(m.ink.B)/255, kind)
		if len(markBatch.rects) >= 1000 {
			flush()
		}
	}
	flush()
}

// maples are the near boughs of a view, which reach in from an upper corner.
type maples struct {
	// w and h are the room they take in a window of 1280 by 800 DIPs.
	w, h  float32
	twigs []mapleTwig
	// spread is how far to each side of straight down the leaves point.
	spread float64
	// least and most are how large the leaves are.
	least, most float64
	// lit is how much light falls on those least in it.
	lit float64
}

// mapleTwig is a bough or a twig along points in that room, with the trunk off to the
// right, how thick it is at its foot, and how many pairs of leaves are on it.
type mapleTwig struct {
	points [][2]float64
	wide   float64
	pairs  int
}

// Across the ground, only the lowest leaves of a tree are seen, hanging by their stalks.
var maplesLevel = maples{w: 860, h: 300, spread: 0.85, least: 19, most: 34, lit: 0.42, twigs: []mapleTwig{
	{[][2]float64{{880, 60}, {800, 26}, {720, 22}, {640, -6}, {560, -4}}, 3.4, 11},
	{[][2]float64{{880, 96}, {836, 118}, {806, 150}}, 1.7, 5},
	{[][2]float64{{800, 26}, {762, 62}, {740, 104}}, 1.7, 5},
	{[][2]float64{{640, -6}, {600, 22}, {576, 48}}, 1.7, 5},
	{[][2]float64{{470, -20}, {440, 4}, {424, 26}}, 1.7, 5},
}}

// From below, boughs reach over the user, their leaves spread out against the light.
var maplesBelow = maples{w: 720, h: 460, spread: math.Pi, least: 17, most: 31, lit: 0.55, twigs: []mapleTwig{
	{[][2]float64{{740, -24}, {664, 22}, {574, 48}, {486, 50}, {398, 82}, {322, 88}}, 9, 12},
	{[][2]float64{{740, 104}, {672, 128}, {612, 176}, {560, 204}, {512, 250}}, 7, 9},
	{[][2]float64{{574, 48}, {528, 96}, {482, 124}}, 3, 4},
	{[][2]float64{{672, 128}, {662, 194}, {630, 246}}, 3, 5},
	{[][2]float64{{486, 50}, {430, 26}, {362, 18}, {290, -8}}, 3.4, 6},
	{[][2]float64{{740, 226}, {704, 270}, {690, 326}, {664, 372}}, 4, 6},
	{[][2]float64{{398, 82}, {366, 116}, {346, 152}}, 2, 3},
}}

// Others reach in from the other side, where no tree is seen.
var maplesAcross = maples{w: 470, h: 640, spread: math.Pi, least: 17, most: 32, lit: 0.55, twigs: []mapleTwig{
	{[][2]float64{{490, 34}, {404, 70}, {318, 80}, {236, 116}, {160, 122}}, 7, 10},
	{[][2]float64{{404, 70}, {350, 30}, {286, 14}}, 3, 4},
	{[][2]float64{{318, 80}, {282, 138}, {236, 172}}, 2.6, 4},
	{[][2]float64{{490, 236}, {424, 258}, {370, 304}, {322, 322}}, 5, 6},
	{[][2]float64{{490, 452}, {430, 470}, {382, 516}, {330, 530}}, 5.5, 7},
	{[][2]float64{{430, 470}, {404, 540}, {372, 590}}, 3, 4},
}}

// draw paints them at so many pixels for each DIP of their room.
func (m *maples) draw(p *ui.Painter, scale float32) {
	chance := chances(94)
	var back, front []stillLeaf
	for _, twig := range m.twigs {
		const steps = 48
		var line [steps + 1][3]float32
		for i := range line {
			x, y := bend(twig.points, float64(i)/steps)
			// It is knotted, and never quite straight.
			wide := twig.wide * (1 - 0.72*float64(i)/steps) * (1 + 0.22*(chance()-0.5))
			line[i] = [3]float32{float32(x+1.5*(chance()-0.5)) * scale, float32(y+1.5*(chance()-0.5)) * scale, float32(max(wide, 0.7)) * scale}
		}
		for _, pass := range []struct {
			ink         s.Color
			wide, aside float32
		}{{s.Hex("#2c1710"), 1, 0}, {s.Hex("#7a4d31"), 0.42, -0.2}} {
			for i, to := range line[1:] {
				from, wide, aside := line[i], to[2]*pass.wide, to[2]*pass.aside
				p.StrokePolyline([][2]float32{{from[0] + aside, from[1] + aside}, {to[0] + aside, to[1] + aside}}, wide, pass.ink)
				p.Fill(ui.Rect{X: to[0] + aside - wide/2, Y: to[1] + aside - wide/2, W: wide, H: wide}, pass.ink, wide/2)
			}
		}
		for n := range twig.pairs {
			x, y := bend(twig.points, 0.1+0.9*float64(n)/float64(twig.pairs-1))
			for k := range 2 {
				turn := math.Pi/2 + (chance()-0.5)*2*m.spread
				size := m.least + (m.most-m.least)*chance()
				leaf := stillLeaf{x: float32(x + 0.85*size*math.Cos(turn)), y: float32(y + 0.85*size*math.Sin(turn)), size: float32(size), angle: float32(turn),
					squash: float32(0.45 + 0.55*chance()), lit: float32(m.lit + (1-m.lit)*chance()), soft: 0.2, seed: float32(chance()), ink: leafInks[int(4.6*chance())]}
				if k == 0 {
					leaf.lit *= 0.62
					leaf.soft = 1.3
					back = append(back, leaf)
				} else {
					front = append(front, leaf)
				}
			}
		}
	}
	drawLeaves(p, scale, back)
	drawLeaves(p, scale, front)
}

// autumnLayer is a canvas so large, as draw paints it.
func autumnLayer(p *ui.Painter, w, h int, draw func(p *ui.Painter)) *ui.Canvas {
	canvas := ui.NewCanvas(w, h)
	canvas.Draw(p, safeCanvas(draw))
	return canvas
}

//go:embed assets/autumn/wood.jpg
var autumnWood []byte

//go:embed assets/autumn/crown.jpg
var autumnCrown []byte

// heldMaples are maples at so many pixels for each DIP of their room.
type heldMaples struct {
	canvas *ui.Canvas
	of     *maples
	scale  float32
}

// bitmap paints them only when they are others, or at another scale.
func (held *heldMaples) bitmap(p *ui.Painter, near *maples, scale float32) *ui.Bitmap {
	scale = float32(math.Ceil(float64(scale)*4)) / 4
	if held.canvas == nil || held.of != near || held.scale != scale {
		held.of, held.scale = near, scale
		held.canvas = autumnLayer(p, int(near.w*scale), int(near.h*scale), func(cp *ui.Painter) { near.draw(cp, scale) })
	}
	return held.canvas.Bitmap()
}

// autumnPictures are what is kept of the view that shows.
var autumnPictures struct {
	view *ui.Bitmap
	from *[]byte
	// shown is set once the view has been drawn, and released once its pixels are only
	// where the GPU has them.
	shown, released bool
	// bough are the near boughs, and across those from the other side.
	bough, across heldMaples
}

// heldView is a picture that is shown behind the leaves or the petals, nil where there is
// none. Only one is kept, and no second copy of it in memory once the GPU has it.
func heldView(p *ui.Painter, picture *[]byte) *ui.Bitmap {
	held := &autumnPictures
	if held.view == nil || held.from != picture {
		view, err := ui.DecodeBitmap(*picture)
		if err != nil {
			return nil
		}
		held.view, held.from, held.shown, held.released = view, picture, false, false
	} else if held.shown && !held.released && p.Accelerated() {
		held.view.ReleasePixels()
		held.released = true
	}
	held.shown = true
	return held.view
}

// autumnShader shows a view over the whole window. It fills it whatever its shape, and
// keeps its foot where the ground is.
var autumnShader = sync.OnceValue(func() *shader.Shader {
	return shader.MustCompile(`package main

var Strength float
var Time float
var Below float
var Day float
// Mirror is 1 for a tree on the left.
var Mirror float
// Light is the color of the sun, and Mist what the view is seen through by day.
var Light vec3
var Mist vec3
// Bright is how bright it is at night, 1 for the leaves.
var Bright float

func hash(p vec2) float {
	q := fract(p * vec2(0.1031, 0.1130))
	q += dot(q, q.yx+33.33)
	return fract((q.x + q.y) * q.x)
}

func beam(at float) float {
	i := floor(at)
	f := fract(at)
	return mix(hash(vec2(i, 3)), hash(vec2(i+1, 3)), f*f*(3-2*f))
}

func Fragment(dst vec4, pos vec2) vec4 {
	size := rectSize()
	at := pos / size
	at.x = mix(at.x, 1-at.x, Mirror)
	cover := min(vec2(size.x/size.y/1.6, size.y*1.6/size.x), vec2(1))
	uv := vec2(0.5+(at.x-0.5)*cover.x, mix(1, 0.5, Below)*(1-cover.y)+at.y*cover.y)
	// The crown stirs in the wind, more at its rim than overhead.
	loose := length(uv-vec2(0.6, 0.45)) * Below
	uv += vec2(sin(Time*0.5+uv.y*5), sin(Time*0.67+uv.x*6)) * 0.005 * loose
	c := image0Sample(clamp(uv, vec2(0.001), vec2(0.999)) * image0Size()).rgb
	// The sun, and its beams through the leaves, which come and go. They lighten what
	// is there without ever burning it out.
	off := (uv - mix(vec2(0.90, 0.04), vec2(0.675, 0.24), Below)) * vec2(1.6, 1)
	far := length(off)
	turn := atan2(off.y, off.x)
	// They only shine down: level with the sun the angle leaps, which would show as a line.
	beams := beam(turn*9+Time*0.05) * beam(turn*23-Time*0.08+40)
	// Looking up one is in the midst of them: they are broad and faint, and run into
	// each other.
	soft := 0.5*beam(turn*3.2+Time*0.04) + 0.5*beam(turn*6.1-Time*0.05+40)
	beams = mix(beams, 0.34*smoothstep(0.28, 0.85, soft), Below) * smoothstep(0, mix(0.4, 0.8, Below), off.y/max(far, 0.001))
	light := Light * (mix(0.34, 0.24, Below)*exp(-3.2*far*far) + 0.75*beams*exp(-1.9*far)*smoothstep(0.02, 0.3, far)) * (0.88 + 0.12*sin(Time*0.7))
	c = 1 - (1-c)*(1-clamp(light, vec3(0), vec3(1)))
	// What is written over it stays easy to read: at night it is dimmer, and by day it
	// is seen through a bright mist.
	gray := dot(c, vec3(0.3, 0.5, 0.2))
	night := c * Bright * mix(0.42, 0.66, smoothstep(0.05, 0.6, gray))
	// The view up is of the evening as it is, only a little dimmer, most where the sun is.
	c = mix(mix(night, c*mix(0.74, 0.54, smoothstep(0.45, 0.95, gray)), Below), mix(c, Mist, 0.52), Day)
	grain := (hash(floor(dst.xy)) + hash(floor(dst.xy)+vec2(57, 113)) - 1) * 1.5 / 255
	return vec4(clamp(c*Strength+grain, vec3(0), vec3(1)), Strength)
}
`)
})

// paintAutumn paints the view behind the falling leaves.
func paintAutumn(p *ui.Painter, r ui.Rect, now sceneMoment, tints [4]s.Color, strength float32) {
	night := tints == now.choice.scene.night
	flag := func(on bool) float32 {
		if on {
			return 1
		}
		return 0
	}
	time := float32(math.Mod(now.seconds*math.Sqrt(now.choice.speed)+now.sway, 36000))
	clipPaint(p, r, panelRadius(p, r, now.sheet), func() {
		if !shadersRun(p) {
			ink := s.Hex("#6b3216")
			if !night {
				ink = s.Hex("#f3d6a8")
			}
			p.Fill(now.sheet, ink.Alpha(0.5*strength), 0)
			return
		}
		picture := &autumnWood
		if now.choice.below {
			picture = &autumnCrown
		}
		if view := heldView(p, picture); view != nil {
			autumnShader().Draw(p, now.sheet, shader.Options{Images: [4]*ui.Bitmap{view}, Uniforms: map[string]any{
				"Strength": 0.92 * strength, "Time": time, "Below": flag(now.choice.below), "Day": flag(!night), "Mirror": flag(now.choice.left),
				"Bright": float32(1), "Light": [3]float32{1, 0.74, 0.40}, "Mist": [3]float32{1, 0.96, 0.90}}})
		}
		// What is written in the narrow panels stays easy to read.
		switch {
		case r.W < 0.4*now.sheet.W:
			strength *= 0.5
		case r != now.sheet:
			strength *= 0.9
		}
		size := min(max(min(now.sheet.H/800, now.sheet.W/1280), 0.5), 1.7)
		hang := func(held *heldMaples, near *maples, left bool) {
			room := ui.Rect{X: now.sheet.X + now.sheet.W - near.w*size, Y: now.sheet.Y, W: near.w * size, H: near.h * size}
			if left {
				room.X = now.sheet.X
			}
			if room.X > r.X+r.W || room.X+room.W < r.X || room.Y > r.Y+r.H || room.Y+room.H < r.Y {
				return
			}
			blossomShader().Draw(p, room, shader.Options{Images: [4]*ui.Bitmap{held.bitmap(p, near, size*p.Scale())}, Uniforms: map[string]any{
				"Strength": strength, "Time": time, "Mirror": flag(left), "Blow": float32(now.choice.blow)}})
		}
		if !now.choice.below {
			autumnPictures.across = heldMaples{}
			hang(&autumnPictures.bough, &maplesLevel, now.choice.left)
			return
		}
		hang(&autumnPictures.across, &maplesAcross, !now.choice.left)
		hang(&autumnPictures.bough, &maplesBelow, now.choice.left)
	})
}
