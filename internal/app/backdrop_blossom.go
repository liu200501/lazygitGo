package app

import (
	"math"
	"sync"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/shader"
)

// blossomTree is a cherry tree in bloom, or a part of one, in a room of so many DIPs.
type blossomTree struct {
	// wood are the boughs and the stems, as x, y and width along each.
	wood [][][3]float32
	// parts are the flowers and buds, from the back to the front.
	parts []blossomPart
	// tips are where petals come off.
	tips [][2]float64
}

const (
	blossomFlower = iota
	blossomBud
)

// blossomPart is a flower or a bud. It faces along angle and is seen the more
// from the side the smaller squash is. lit is how much of the light falls on it, and
// seed makes it unlike the others.
type blossomPart struct {
	kind                                 int
	x, y, size, angle, squash, lit, seed float32
}

// bend is the place at so much of a smooth line through points.
func bend(points [][2]float64, on float64) (x, y float64) {
	last := len(points) - 1
	at := min(max(on, 0), 1) * float64(last)
	i := min(int(at), last-1)
	u := at - float64(i)
	of := func(k, axis int) float64 { return points[min(max(k, 0), last)][axis] }
	along := func(axis int) float64 {
		a, b, c, d := of(i-1, axis), of(i, axis), of(i+1, axis), of(i+2, axis)
		return 0.5 * (2*b + (c-a)*u + (2*a-5*b+4*c-d)*u*u + (3*b-a-3*c+d)*u*u*u)
	}
	return along(0), along(1)
}

// bloomShader draws the parts. It runs once for a picture of the tree and so may take
// its time.
var bloomShader = sync.OnceValue(func() *shader.Shader {
	return shader.MustCompile(`package main

var Deep vec4
var Mid vec4
var Light vec4

func hash(n float) float {
	return fract(sin(n*127.1+11.7) * 43758.5453)
}

// wave is noise along a line.
func wave(x float) float {
	i := floor(x)
	f := x - i
	f = f * f * (3 - 2*f)
	return mix(hash(i), hash(i+1), f)
}

func Fragment(dst vec4, pos vec2) vec4 {
	kind := int(instanceData(0) + 0.5)
	p := pos - vec2(instanceData(1), instanceData(2))
	size := instanceData(3)
	facing := vec2(cos(instanceData(4)), sin(instanceData(4)))
	squash := instanceData(5)
	lit := instanceData(6)
	seed := instanceData(7) * 97
	u := vec2(dot(p, facing), dot(p, vec2(-facing.y, facing.x))) / size
	aa := 0.7 / (size * pixelScale())
	if kind == 1 {
		// A bud is a drop, in green where its stem holds it.
		h := clamp((u.x+1)/2, 0, 1)
		wide := 0.62 * sqrt(h) * sqrt(max(1-h*h, 0)) * 1.35
		v := 1 - smoothstep(-aa, aa, abs(u.y)-wide)
		round := 1 - 0.45*abs(u.y)/max(wide, 0.05)
		color := mix(Deep.rgb*0.72, mix(Deep.rgb, Mid.rgb, 0.45), round*lit)
		color = mix(color, vec3(0.46, 0.30, 0.22), 1-smoothstep(0.12, 0.3, h))
		return vec4(color, 1) * v
	}
	// Seen from the side it is flatter, and its heart lies toward where it faces.
	u.x = (u.x - 0.30*(1-squash)) / squash
	color := Deep.rgb
	v := 0.0
	for ring := 0; ring < 2; ring++ {
		reach := 1.0 - 0.36*float(ring)
		for i := 0; i < 5; i++ {
			own := seed + float(ring)*13 + float(i)*3.7
			at := seed + float(ring)*0.66 + (float(i)+0.24*(hash(own)-0.5))*1.2566
			way := vec2(cos(at), sin(at))
			long := reach * (0.88 + 0.16*hash(own+1))
			h := dot(u, way) / long
			side := dot(u, vec2(-way.y, way.x)) / long
			if h < -0.1 || h > 1.3 {
				continue
			}
			// The rim is wavy, with a notch.
			tip := 1 - 0.13*(1-smoothstep(0, 0.17, abs(side))) + 0.13*(wave(side*8+own*5)-0.5)
			wide := 0.70 * pow(clamp(h, 0, 1), 0.55) * sqrt(max(1-pow(clamp(h/1.06, 0, 1), 5), 0)) * (1 + 0.10*(wave(h*7+own)-0.5))
			off := max(abs(side)-wide, h-tip)
			cover := (1 - smoothstep(-aa/reach, aa/reach, off)) * smoothstep(-0.05, 0.03, h)
			// Each petal throws a soft shadow on those beneath.
			color *= 1 - 0.36*(1-smoothstep(-0.04, 0.17, off))*smoothstep(-0.05, 0.2, h)
			tone := mix(mix(Deep.rgb, Mid.rgb, smoothstep(0.02, 0.42, h)), Light.rgb, smoothstep(0.35, 0.95, h)*(0.45+0.5*lit))
			// It is thin and folded: light gathers along some creases.
			tone *= 0.93 + 0.13*wave(side*9+own*3+h*1.5)
			lean := way.x*facing.x - way.y*facing.y
			tone *= 0.97 + 0.07*lean
			tone = mix(tone, vec3(1), 0.30*smoothstep(0.05, 0.0, abs(off))*lit)
			color = mix(color, tone, cover)
			v = max(v, cover)
		}
	}
	r := length(u)
	turn := atan2(u.y, u.x)
	color = mix(color, Deep.rgb*vec3(0.95, 0.72, 0.72), 0.75*(1-smoothstep(0.04, 0.24, r)))
	thread := abs(fract(turn/6.2831853*11+seed)-0.5) * r * 0.57
	ends := 0.25 + 0.09*hash(floor(turn/6.2831853*11+seed))
	color = mix(color, vec3(1, 0.86, 0.72), 0.55*(1-smoothstep(0.008, 0.03, thread))*step(r, ends))
	color = mix(color, vec3(0.96, 0.72, 0.28), 1-smoothstep(0.025, 0.06, length(vec2(thread, r-ends))))
	// In the shade they are deeper and not gray, as light comes through the petals.
	color *= mix(vec3(0.84, 0.50, 0.64), vec3(1.03, 1.0, 1.0), smoothstep(0.05, 0.75, lit))
	color = mix(color, vec3(1, 0.97, 0.98), 0.28*smoothstep(0.62, 1, lit))
	return vec4(clamp(color, vec3(0), vec3(1)), 1) * v
}
`)
})

// barkShader draws a piece of a bough: round, in the light from above on the left, with the
// bark of a cherry, which has pores in bands across it.
var barkShader = sync.OnceValue(func() *shader.Shader {
	return shader.MustCompile(`package main

var Wood vec4
// Scale is the pixels for each DIP.
var Scale float

func hash(p vec2) float {
	q := fract(p * vec2(0.1031, 0.1130))
	q += dot(q, q.yx+33.33)
	return fract((q.x + q.y) * q.x)
}

func noise(p vec2) float {
	i := floor(p)
	f := p - i
	f = f * f * (3 - 2*f)
	return mix(mix(hash(i), hash(i+vec2(1, 0)), f.x), mix(hash(i+vec2(0, 1)), hash(i+vec2(1, 1)), f.x), f.y)
}

func Fragment(dst vec4, pos vec2) vec4 {
	a := vec2(instanceData(0), instanceData(1))
	b := vec2(instanceData(2), instanceData(3))
	seed := instanceData(7) * 13
	way := b - a
	long := max(length(way), 0.01)
	way = way / long
	on := clamp(dot(pos-a, way), 0, long)
	off := pos - a - way*on
	// up is the side of it that faces the sky.
	up := vec2(way.y, -way.x)
	if up.y > 0 {
		up = -up
	}
	along := instanceData(6) + on/Scale
	far := length(off)
	side := far
	if dot(off, up) < 0 {
		side = -far
	}
	// It is swollen here and thin there, and its edge is rough.
	half := mix(instanceData(4), instanceData(5), on/long)
	fine := smoothstep(1.2, 4, half)
	half *= 1 + 0.26*(noise(vec2(along*0.085, seed))-0.5) + 0.20*fine*(noise(vec2(along*0.42, seed+5+sign(side)*3))-0.5)
	v := 1 - smoothstep(half-0.6, half+0.6, far)
	s := clamp(side/max(half, 0.1), -1, 1)
	z := sqrt(max(1-s*s, 0))
	lit := clamp(0.20+0.80*(s*dot(up, vec2(-0.40, -0.72))+z*0.52), 0.10, 1.1)

	round := asin(s) * half / Scale
	cracks := noise(vec2(along*0.13+seed, round*0.95+seed))*0.6 + noise(vec2(along*0.31, round*2.1+seed))*0.4
	color := Wood.rgb * mix(1, 0.62+0.80*cracks, fine)
	bands := noise(vec2(along*0.62+seed*3, round*0.16+seed))
	color *= 1 - 0.46*fine*smoothstep(0.60, 0.76, bands)
	pores := noise(vec2(along*1.05+seed, round*0.42+40))
	color = mix(color, vec3(0.70, 0.55, 0.50), 0.42*fine*smoothstep(0.68, 0.80, pores))
	// Gray where it is old, and red where the bark is new.
	color = mix(color, vec3(0.44, 0.39, 0.40), 0.34*fine*smoothstep(0.45, 0.75, noise(vec2(along*0.05, round*0.1+seed+9))))
	// The flowers round it throw their shadows on it, and their color on its underside.
	color *= mix(0.50, 1.08, smoothstep(0.28, 0.66, noise(vec2(along*0.058+seed, round*0.09+3))))
	color = color*lit*1.55 + vec3(0.13, 0.045, 0.075)*smoothstep(0.1, 1, -s)
	return vec4(clamp(color, vec3(0), vec3(1)), 1) * v
}
`)
})

// drawWood paints the boughs with their bark. A twig is drawn before the bough it grows
// from, which covers where it begins.
func (tree blossomTree) drawWood(p *ui.Painter, scale float32, ink s.Color) {
	markBatch.rects, markBatch.data = markBatch.rects[:0], markBatch.data[:0]
	for n := len(tree.wood) - 1; n >= 0; n-- {
		along := float32(0)
		for i, to := range tree.wood[n][1:] {
			from := tree.wood[n][i]
			ax, ay, bx, by := from[0]*scale, from[1]*scale, to[0]*scale, to[1]*scale
			first, last := max(from[2]*scale, 0.8)/2, max(to[2]*scale, 0.8)/2
			reach := 1.3*max(first, last) + 1
			x, y := batchQuad(p.Scale(), min(ax, bx)-reach, min(ay, by)-reach, max(ax, bx)+reach, max(ay, by)+reach)
			markBatch.data = append(markBatch.data, ax-x, ay-y, bx-x, by-y, first, last, along, float32(rainNoise(n, 63)))
			along += float32(math.Hypot(float64(to[0]-from[0]), float64(to[1]-from[1])))
		}
	}
	if len(markBatch.rects) > 0 {
		barkShader().DrawInstances(p, shader.Instances{Rects: markBatch.rects, Data: markBatch.data, Stride: 8},
			shader.Options{Uniforms: map[string]any{"Wood": ink, "Scale": scale}})
	}
}

// draw paints the tree at so many pixels for each DIP of its room.
func (tree blossomTree) draw(p *ui.Painter, scale float32, inks [4]s.Color) {
	fast := shadersRun(p)
	if fast {
		tree.drawWood(p, scale, inks[3])
	} else {
		for _, line := range tree.wood {
			for i, to := range line[1:] {
				from := line[i]
				p.StrokePolyline([][2]float32{{from[0] * scale, from[1] * scale}, {to[0] * scale, to[1] * scale}}, max(to[2], 0.5)*scale, inks[3])
			}
		}
	}
	markBatch.rects, markBatch.data = markBatch.rects[:0], markBatch.data[:0]
	for _, m := range tree.parts {
		cx, cy, size := m.x*scale, m.y*scale, m.size*scale
		if !fast {
			ink := inks[0].Mix(inks[2], m.lit)
			if m.kind == blossomFlower {
				backdropSprite{kind: spriteBlossom, x: cx, y: cy, size: size, angle: m.seed * 6, squash: m.squash}.draw(p, ink)
			}
			continue
		}
		reach := 1.25*size + 1
		x, y := batchQuad(p.Scale(), cx-reach, cy-reach, cx+reach, cy+reach)
		markBatch.data = append(markBatch.data, float32(m.kind), cx-x, cy-y, size, m.angle, m.squash, m.lit, m.seed)
	}
	if len(markBatch.rects) > 0 {
		bloomShader().DrawInstances(p, shader.Instances{Rects: markBatch.rects, Data: markBatch.data, Stride: 8},
			shader.Options{Uniforms: map[string]any{"Deep": inks[0], "Mid": inks[1], "Light": inks[2]}})
	}
}

var blossomShader = sync.OnceValue(func() *shader.Shader {
	return shader.MustCompile(`package main

var Strength float
var Time float
// Mirror is 1 for a tree on the left.
var Mirror float
// Blow is how hard the wind blows, 1 as usual.
var Blow float

func Fragment(dst vec4, pos vec2) vec4 {
	at := pos / rectSize()
	at.x = mix(at.x, 1-at.x, Mirror)
	// The boughs are held at the corner and swing more the farther out they are.
	out := length(vec2(1-at.x, at.y*0.7))
	out *= out
	at += vec2(sin(Time*0.55+at.y*2.4), 1.5*sin(Time*0.8+at.x*3.1)+0.5*sin(Time*1.9+at.x*9)) * 0.007 * out * mix(0.25, 1, Blow)
	c := image0Sample(clamp(at, vec2(0), vec2(1)) * image0Size())
	return c * Strength
}
`)
})

// shedPetals is how many petals are in the air from the tree at the usual amount, beside
// those that the wind brings from beyond the window.
const shedPetals = 34

// shed adds the petals that come off the ends of the boughs, and lie where they land as
// all the others do.
func (now sceneMoment) shed(sprites []backdropSprite) []backdropSprite {
	room, size := now.gardenRoom()
	// They have a pace of their own, as each is known by its number.
	var pace *effectPace
	if now.pace != nil {
		if now.pace.shed == nil {
			now.pace.shed = &effectPace{}
		}
		pace = now.pace.shed
	}
	lie := now.choice.lie + flutterFade
	const usual = 10.0
	want := min(int(math.Ceil(shedPetals*now.choice.amount*(1+lie*now.choice.speed/usual))), maxFlutter)
	// hung is how far one has come after so long, as it hangs a moment before the wind
	// has it.
	hung := func(age float64) float64 { return age - 0.8*(1-math.Exp(-age/0.8)) }
	for i := range pace.count(want) {
		lasts := usual - 2 + 4*rainNoise(i, 40)
		at, turn, swing, early := pace.phase(i, now.seconds, now.choice.speed, lasts/now.choice.speed, lie)
		if pace.left(i, want, turn) || early {
			continue
		}
		rest := at - lasts/now.choice.speed
		age := min(at*now.choice.speed, lasts)
		of := func(k int) float64 { return rainNoise(i+509*(turn%4096), 42+k) }
		tips := gardenBlossoms().front.tips
		tip := tips[int(of(0)*float64(len(tips)))%len(tips)]
		x, y := float64(room.X)+tip[0]*float64(size), float64(room.Y)+tip[1]*float64(size)
		if now.choice.left {
			x = float64(room.X+room.W) - tip[0]*float64(size)
		}
		floor, step := now.floor.under(i, now.sheet)
		height := max(float64(floor)-y, 0)
		fell := height * hung(age) / hung(lasts)
		above := height - fell
		depth := sceneDepth{1, of(1)}
		look := petalDepths[depth.layer]
		// The gusts have it too, until it comes to the ground.
		gust := depth.of(look.gust) * blows(now.seconds*math.Sqrt(now.choice.speed)+now.sway-0.002*fell) * min(age/2, 1) * min(above/200, 1)
		flies := flightOf(func(k int) float64 { return of(10 + k) }, false)
		pose, wide := flies.at(swing), 1.3*depth.of(look.swing)
		x += pace.carried(i, turn, now.choice.slant, func(slant float64) float64 { return (fell + gust) * slant })
		x += wide * (pose.aside - flies.at(0).aside)
		y = min(y+fell+pose.sink*depth.of(look.speed)*pace.gaitAt(now.choice.speed)*min(age, above/80, 1), float64(floor))
		angle, face := layFlat(pose.lean+1.2*(of(3)-0.5)+math.Pi*math.Round(of(4)), pose.edge, above)
		alpha := depth.of(look.alpha) * min(age/0.7, 1)
		if rest > 0 {
			if !now.lies(sceneFall{x: x, step: step}) {
				continue
			}
			alpha *= min(1, (lie-rest)/flutterFade)
			turned, up := lain(i, turn, rest)
			angle += turned
			x += slides(flies.landing(swing, wide)+20*now.choice.slant, rest)
			y -= up
		}
		sprites = append(sprites, backdropSprite{kind: spritePetal, x: float32(x), y: float32(y) - 1, size: float32(depth.of(look.size)),
			angle: float32(math.Mod(angle, 2*math.Pi)), squash: float32(face), alpha: float32(max(alpha, 0)), tint: i % 4})
	}
	return sprites
}
