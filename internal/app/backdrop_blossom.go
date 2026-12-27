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

// The petals come from a cherry tree in bloom, whose boughs reach into the window from
// an upper corner. The tree never changes, so it is painted once on a
// canvas, and a shader shows that swaying a little.

// blossomW and blossomH are the room the boughs take in a window of 1280 by 800 DIPs, and
// grow with it.
const blossomW, blossomH = 620, 440

// blossomTree is where all of the tree is, in that room, with its trunk off to the right.
type blossomTree struct {
	// wood are the boughs and the stems, as x, y and width along each.
	wood [][][3]float32
	// parts are the flowers, buds and leaves, from the back to the front.
	parts []blossomPart
	// tips are where petals come off.
	tips [][2]float64
}

const (
	blossomFlower = iota
	blossomBud
	blossomLeaf
)

// blossomPart is a flower, a bud or a leaf. It faces along angle and is seen the more
// from the side the smaller squash is. lit is how much of the light falls on it, and
// seed makes it unlike the others.
type blossomPart struct {
	kind                                 int
	x, y, size, angle, squash, lit, seed float32
}

var blossoms = sync.OnceValue(growBlossoms)

// blossomBough is a bough along points, and where on it sprays of flowers hang: how far
// along, and how long each is.
type blossomBough struct {
	points [][2]float64
	thick  float64
	sprays [][2]float64
}

var blossomBoughs = []blossomBough{
	{[][2]float64{{650, -22}, {575, 2}, {500, 26}, {425, 30}, {350, 52}}, 5, [][2]float64{{0.42, 34}, {0.66, 62}, {0.84, 20}, {1, 46}}},
	{[][2]float64{{655, 48}, {604, 74}, {570, 112}, {526, 138}, {478, 170}}, 7, [][2]float64{{0.22, 40}, {0.50, 96}, {0.74, 60}, {1, 84}}},
	{[][2]float64{{655, 172}, {626, 204}, {606, 240}}, 4, [][2]float64{{0.45, 44}, {1, 70}}},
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

// growBlossoms grows the tree, always the same one: a few boughs that arch into the
// window, from which full bunches of double flowers hang one under the other.
func growBlossoms() (tree blossomTree) {
	n := 0
	chance := func() float64 { n++; return rainNoise(n, 77) }
	stem := func(points [][2]float64, from, to float64) {
		line := make([][3]float32, 0, 25)
		for i := range 25 {
			on := float64(i) / 24
			x, y := bend(points, on)
			// Old wood is knotted.
			wide := (from + (to-from)*on) * (1 + 0.16*math.Sin(23*on+from))
			line = append(line, [3]float32{float32(x), float32(y), float32(wide)})
		}
		tree.wood = append(tree.wood, line)
	}
	// bunch is a ball of flowers, each facing away from its middle.
	bunch := func(x, y, wide float64) {
		tree.tips = append(tree.tips, [2]float64{x, y + wide*0.6})
		for range 1 + int(2*chance()) {
			turn := -math.Pi/2 + (chance()-0.5)*2.6
			tree.parts = append(tree.parts, blossomPart{blossomLeaf, float32(x + wide*0.95*math.Cos(turn)), float32(y + wide*0.85*math.Sin(turn)),
				float32(6 + 4*chance()), float32(turn + chance() - 0.5), 1, float32(0.4 + 0.6*chance()), float32(chance())})
		}
		for range int(3.4 * chance()) {
			// Buds hang out below on stems of their own.
			turn := math.Pi/2 + (chance()-0.5)*1.9
			reach := wide + 5 + 7*chance()
			bx, by := x+reach*math.Cos(turn), y+reach*math.Sin(turn)
			stem([][2]float64{{x, y}, {(x+bx)/2 + 2, (y + by) / 2}, {bx, by}}, 0.9, 0.7)
			tree.parts = append(tree.parts, blossomPart{blossomBud, float32(bx), float32(by), float32(3.6 + 1.8*chance()), float32(turn), 1, float32(0.4 + 0.5*chance()), float32(chance())})
		}
		var ball []blossomPart
		var near []float64
		count := int(wide*0.40) + int(2*chance())
		for i := range count {
			// They lie spread over the side of the ball that shows.
			out := math.Sqrt((float64(i) + 0.5) / float64(count))
			turn := 2.39996*float64(i) + 0.7*chance() + x
			front := math.Sqrt(max(1-out*out, 0))
			dx, dy := out*math.Cos(turn), out*math.Sin(turn)
			// The light comes from above on the left, and what hangs below is in the shade.
			lit := 0.46 + 0.55*(-0.45*dx-0.75*dy+0.35*front) + 0.42*(chance()-0.5)
			ball = append(ball, blossomPart{blossomFlower, float32(x + dx*wide*(0.85+0.4*chance())), float32(y + dy*wide*(0.75+0.35*chance())), float32(9.6 + 4*chance()),
				float32(math.Atan2(dy, dx) + 0.5*(chance()-0.5)), float32(0.5 + 0.5*front), float32(min(max(lit, 0), 1)), float32(chance())})
			near = append(near, front+0.25*chance())
		}
		order := make([]int, len(ball))
		for i := range order {
			order[i] = i
		}
		slices.SortStableFunc(order, func(a, b int) int { return cmp.Compare(near[a], near[b]) })
		for _, i := range order {
			tree.parts = append(tree.parts, ball[i])
		}
	}
	for _, bough := range blossomBoughs {
		stem(bough.points, bough.thick, 1.6)
		for _, spray := range bough.sprays {
			x, y := bend(bough.points, spray[0])
			long := spray[1]
			// It hangs, and swings out a little toward the light.
			points := [][2]float64{{x, y}, {x - 5 - 5*chance(), y + long*0.45}, {x - 4 - 14*chance(), y + long}}
			stem(points, 1.8, 0.9)
			for at := 0.0; at <= long; at += 19 + 9*chance() {
				on := at / max(long, 1)
				bx, by := bend(points, on)
				bunch(bx+20*(chance()-0.5), by+6, (13+11*chance())*(1.15-0.45*on))
			}
		}
		// Bare twigs, with a bud or a young leaf at the end.
		for range 3 {
			x, y := bend(bough.points, 0.1+0.8*chance())
			turn := math.Pi*(0.95+0.5*chance()) - 0.2
			long := 16 + 22*chance()
			ex, ey := x+long*math.Cos(turn), y+long*math.Sin(turn)
			stem([][2]float64{{x, y}, {(x+ex)/2 + 3, (y+ey)/2 + 3}, {ex, ey}}, 1.4, 0.7)
			tree.parts = append(tree.parts, blossomPart{blossomLeaf, float32(ex), float32(ey), float32(5 + 4*chance()), float32(turn), 1, 0.8, float32(chance())})
		}
	}
	return tree
}

// blossomInks are the colors of the petals in the shade, between and in the light, and
// then of the wood.
var (
	blossomNight = [4]s.Color{s.Hex("#d9608f"), s.Hex("#f7a3c0"), s.Hex("#ffe3ec"), s.Hex("#6b5048")}
	blossomDay   = [4]s.Color{s.Hex("#d95f8d"), s.Hex("#f49ab9"), s.Hex("#ffdbe7"), s.Hex("#6e5148")}
)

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
	if kind == 2 {
		h := clamp((u.x+1)/2, 0, 1)
		wide := 0.95 * h * (1 - h) * (1.5 - 0.7*h)
		v := 1 - smoothstep(-aa, aa, abs(u.y+0.12*u.x*u.x)-wide)
		color := mix(vec3(0.52, 0.29, 0.17), vec3(0.58, 0.62, 0.27), hash(seed)*0.8)
		color *= (0.72 + 0.4*lit) * (1 - 0.18*step(0, u.y+0.12*u.x*u.x))
		return vec4(clamp(color, vec3(0), vec3(1)), 1) * v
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

// draw paints the tree at so many pixels for each DIP of its room.
func (tree blossomTree) draw(p *ui.Painter, scale float32, inks [4]s.Color) {
	for _, line := range tree.wood {
		for _, pass := range []struct {
			ink         s.Color
			wide, aside float32
		}{{inks[3], 1, 0}, {inks[3].Mix(s.Hex("#d8b9a4"), 0.45), 0.4, -0.2}} {
			for i, to := range line[1:] {
				from := line[i]
				wide := max(to[2]*pass.wide, 0.5) * scale
				aside := to[2] * pass.aside * scale
				x, y := to[0]*scale+aside, to[1]*scale+aside
				p.StrokePolyline([][2]float32{{from[0]*scale + aside, from[1]*scale + aside}, {x, y}}, wide, pass.ink)
				// The bend is round.
				p.Fill(ui.Rect{X: x - wide/2, Y: y - wide/2, W: wide, H: wide}, pass.ink, wide/2)
			}
		}
	}
	fast := shadersRun(p)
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

// blossomPicture is the painted tree, and what it was painted for.
var blossomPicture struct {
	canvas *ui.Canvas
	scale  float32
	night  bool
	fast   bool
}

// blossomBitmap is the tree at so many pixels for each DIP of its room.
func blossomBitmap(p *ui.Painter, scale float32, night bool) *ui.Bitmap {
	// In steps, not to paint it anew for each size of a window being resized.
	scale = float32(math.Ceil(float64(scale)*4)) / 4
	fast := shadersRun(p)
	shown := &blossomPicture
	if shown.canvas == nil || shown.scale != scale || shown.night != night || shown.fast != fast {
		shown.canvas, shown.scale, shown.night, shown.fast = ui.NewCanvas(int(blossomW*scale), int(blossomH*scale)), scale, night, fast
		inks := blossomDay
		if night {
			inks = blossomNight
		}
		shown.canvas.Draw(p, safeCanvas(func(cp *ui.Painter) { blossoms().draw(cp, scale, inks) }))
	}
	return shown.canvas.Bitmap()
}

var blossomShader = sync.OnceValue(func() *shader.Shader {
	return shader.MustCompile(`package main

var Strength float
var Time float
// Mirror is 1 for a tree on the left.
var Mirror float

func Fragment(dst vec4, pos vec2) vec4 {
	at := pos / rectSize()
	at.x = mix(at.x, 1-at.x, Mirror)
	// The boughs are held at the corner and swing more the farther out they are.
	out := length(vec2(1-at.x, at.y*0.7))
	out *= out
	at += vec2(sin(Time*0.55+at.y*2.4), 1.5*sin(Time*0.8+at.x*3.1)+0.5*sin(Time*1.9+at.x*9)) * 0.0045 * out
	c := image0Sample(clamp(at, vec2(0), vec2(1)) * image0Size())
	return c * Strength
}
`)
})

// airOfSpring is the sky behind the tree. It changes so little across a window that it
// would show in bands, so it has a grain finer than one step of color.
var airOfSpring = sync.OnceValue(func() *shader.Shader {
	return shader.MustCompile(`package main

var Near vec4
var High vec4
var Thick float
var Mirror float

func hash(p vec2) float {
	q := fract(p * vec2(0.1031, 0.1130))
	q += dot(q, q.yx+33.33)
	return fract((q.x + q.y) * q.x)
}

func Fragment(dst vec4, pos vec2) vec4 {
	at := pos / rectSize()
	at.x = mix(at.x, 1-at.x, Mirror)
	// The light comes from the lower corner across from the tree.
	light := exp(-1.6 * dot(at-vec2(0, 0.9), at-vec2(0, 0.9)))
	c := mix(High.rgb, Near.rgb, light)
	pixel := floor(dst.xy)
	grain := (hash(pixel) + hash(pixel+vec2(57, 113)) - 1) * 1.5 / 255
	return vec4(clamp(c*Thick+grain, vec3(0), vec3(1)), Thick)
}
`)
})

// blossomRoom is where the tree stands in the window, on the side the user chose, and how
// large it is.
func (now sceneMoment) blossomRoom() (room ui.Rect, size float32, left bool) {
	size = min(max(min(now.sheet.H/800, now.sheet.W/1280), 0.5), 1.7)
	room = ui.Rect{X: now.sheet.X + now.sheet.W - blossomW*size, Y: now.sheet.Y, W: blossomW * size, H: blossomH * size}
	if left = now.choice.left; left {
		room.X = now.sheet.X
	}
	return room, size, left
}

// paintBlossoms paints the air and the tree behind the petals.
func paintBlossoms(p *ui.Painter, r ui.Rect, now sceneMoment, tints [4]s.Color, strength float32) {
	night := tints == now.choice.scene.night
	room, size, left := now.blossomRoom()
	time := now.seconds*math.Sqrt(now.choice.speed) + now.sway
	clipPaint(p, r, panelRadius(p, r, now.sheet), func() {
		// A spring sky, lighter on the side away from the tree.
		near, high := s.Hex("#5b8fc0"), s.Hex("#1d3f68")
		thick := 0.42 * strength
		if !night {
			near, high = s.Hex("#d9ecfb"), s.Hex("#9cc6ea")
			thick = 0.5 * strength
		}
		mirror := float32(0)
		if left {
			mirror = 1
		}
		if shadersRun(p) {
			airOfSpring().Draw(p, now.sheet, shader.Options{Uniforms: map[string]any{"Near": near, "High": high, "Thick": thick, "Mirror": mirror}})
		} else {
			p.Fill(now.sheet, high.Alpha(thick), 0)
		}
		// What is written in a panel stays easy to read, and there is more of that in
		// the narrow ones and on the left.
		if left {
			strength *= 0.7
		}
		switch {
		case r.W < 0.4*now.sheet.W:
			strength *= 0.45
		case r != now.sheet:
			strength *= 0.85
		}
		show := func(at ui.Rect, strength float32, time float64) {
			if at.X > r.X+r.W || at.X+at.W < r.X || at.Y > r.Y+r.H || at.Y+at.H < r.Y {
				return
			}
			bitmap := blossomBitmap(p, size*p.Scale(), night)
			if bitmap == nil {
				return
			}
			if !shadersRun(p) {
				w, h := blossomPicture.canvas.Size()
				p.ImageRegion(bitmap, ui.Rect{W: float32(w), H: float32(h)}, at, ui.ImageOptions{FlipX: left, Tint: s.RGB(255, 255, 255).Alpha(strength)})
				return
			}
			blossomShader().Draw(p, at, shader.Options{Images: [4]*ui.Bitmap{bitmap}, Uniforms: map[string]any{
				"Strength": strength, "Time": float32(math.Mod(time, 36000)), "Mirror": mirror}})
		}
		show(room, strength, time)
	})
}

// shedPetals is how many petals are under way from the tree at the usual amount, beside
// those that the wind brings from beyond the window.
const shedPetals = 16

// shed adds the petals that come off the ends of the boughs.
func (now sceneMoment) shed(sprites []backdropSprite) []backdropSprite {
	room, size, left := now.blossomRoom()
	foot := float64(now.sheet.Y+now.sheet.H) - 40
	// They have a pace of their own, as each is known by its number.
	var pace *effectPace
	if now.pace != nil {
		if now.pace.shed == nil {
			now.pace.shed = &effectPace{}
		}
		pace = now.pace.shed
	}
	want := int(math.Ceil(shedPetals * now.choice.amount))
	for i := range pace.count(want) {
		lasts := 9 + 5*rainNoise(i, 40)
		at, turn, swing, early := pace.phase(i, now.seconds, now.choice.speed, lasts/now.choice.speed, 0.5)
		if pace.left(i, want, turn) || early || at*now.choice.speed >= lasts {
			continue
		}
		age := at * now.choice.speed
		of := func(k int) float64 { return rainNoise(i+509*(turn%4096), 42+k) }
		tips := blossoms().tips
		tip := tips[int(of(0)*float64(len(tips)))%len(tips)]
		x, y := float64(room.X)+tip[0]*float64(size), float64(room.Y)+tip[1]*float64(size)
		if left {
			x = float64(room.X+room.W) - tip[0]*float64(size)
		}
		depth := sceneDepth{1, of(1)}
		look := petalDepths[depth.layer]
		// It hangs a moment, and then the wind has it.
		fell := depth.of(look.speed) * (age - 0.8*(1-math.Exp(-age/0.8)))
		phase := 2 * math.Pi * of(2)
		x += pace.carried(i, turn, now.choice.slant, func(slant float64) float64 { return fell * slant })
		x += 16 * (math.Sin(1.1*swing+phase) - math.Sin(phase))
		if y += fell; y > foot {
			continue
		}
		alpha := depth.of(look.alpha) * min(age/0.7, 1) * min((lasts-age)/2, 1) * min((foot-y)/60, 1)
		sprites = append(sprites, backdropSprite{kind: spritePetal, x: float32(x), y: float32(y), size: float32(depth.of(look.size)),
			angle: float32(phase + 0.9*swing), squash: float32(0.3 + 0.7*math.Abs(math.Cos(1.3*swing+phase))), alpha: float32(alpha), tint: i % 4})
	}
	return sprites
}
