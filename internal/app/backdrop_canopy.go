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

// The cherry blossom as one sees it on looking up from under the tree: the sky fills the
// window, boughs reach in from all round it, and petals come down toward the eye.

// canopyW and canopyH are the room the boughs are laid out in, in DIPs. It grows to
// cover the window.
const canopyW, canopyH = 1280, 800

// blossomCanopy are the boughs overhead, with the tree off to the right.
type blossomCanopy struct {
	// Only the boughs on the tree's side are in focus: far are their flowers in the shade
	// and front the wood and the flowers in the light. crown is the rest of the tree high
	// up, around are the boughs between, and near a few bunches close to the eye.
	crown, around, far, front, near blossomTree
}

var canopies = sync.OnceValue(growCanopy)

// canopyBough is where a bough comes into the room, which way it goes, how long it is and
// how thick.
type canopyBough struct{ x, y, way, long, thick float64 }

// canopyBoughs are those in focus, and aroundBoughs those that are not.
var (
	canopyBoughs = []canopyBough{
		{1330, 455, math.Pi + 0.50, 370, 12},
		{1320, 50, math.Pi - 0.16, 270, 8},
	}
	aroundBoughs = []canopyBough{
		{420, -25, math.Pi * 0.68, 210, 7},
		{-25, 60, 0.42, 330, 10},
		{-25, 430, 0.10, 210, 7},
		{860, -25, math.Pi * 0.62, 150, 6},
	}
)

// gapX and gapY are where in the room the light comes through the crown. The petals come
// from there too.
const gapX, gapY = 0.47, 0.22

// aroundFrom is which chance the boughs that are out of focus begin with.
const aroundFrom = 36680

// blossomGrower grows boughs in bloom, always the same: n is how many chances it took.
type blossomGrower struct {
	n int
	// back is for flowers in the shade and most of the wood, and face for those in front.
	back, face *blossomTree
}

func (g *blossomGrower) chance() float64 { g.n++; return rainNoise(g.n, 91) }

// bunch is a ball of flowers seen from below, with the light coming through it.
func (g *blossomGrower) bunch(tree *blossomTree, x, y, wide, size, light float64) {
	type flower struct {
		part  blossomPart
		front float64
	}
	count := int(1.5*wide*wide/(size*size)) + 2
	ball := make([]flower, 0, count)
	for i := range count {
		out := math.Sqrt((float64(i) + 0.5) / float64(count))
		turn := 2.39996*float64(i) + 0.8*g.chance() + x
		front := math.Sqrt(max(1-out*out, 0))
		dx, dy := out*math.Cos(turn), out*math.Sin(turn)
		// The rim is thin and glows, and the sky lights the upper side.
		lit := light + 0.24*out - 0.26*dy - 0.12*dx + 0.36*(g.chance()-0.5)
		loose := 0.8 + 0.5*g.chance()
		ball = append(ball, flower{blossomPart{blossomFlower, float32(x + dx*wide*loose), float32(y + dy*wide*0.88*loose), float32(size * (0.8 + 0.4*g.chance())),
			float32(math.Atan2(dy, dx) + 0.7*(g.chance()-0.5)), float32(0.5 + 0.5*front), float32(min(max(lit, 0), 1)), float32(g.chance())}, front + 0.4*g.chance()})
	}
	slices.SortStableFunc(ball, func(a, b flower) int { return cmp.Compare(a.front, b.front) })
	for _, f := range ball {
		tree.parts = append(tree.parts, f.part)
	}
}

// boughs grows some, with all that grows from them.
func (g *blossomGrower) boughs(boughs []canopyBough) {
	for _, bough := range boughs {
		g.grow(bough.x, bough.y, bough.way, bough.long, bough.thick, 0)
	}
}

// grow is one bough, or at a higher level a branch or a twig.
func (g *blossomGrower) grow(x, y, way, long, thick float64, level int) {
	const steps = 6
	points := [][2]float64{{x, y}}
	for range steps {
		way += (g.chance() - 0.5) * 0.42
		x, y = x+long/steps*math.Cos(way), y+long/steps*math.Sin(way)
		points = append(points, [2]float64{x, y})
	}
	thin := max(thick*0.22, 0.7)
	pieces := max(int(long/9), 8)
	line := make([][3]float32, 0, pieces+1)
	for i := range pieces + 1 {
		on := float64(i) / float64(pieces)
		px, py := bend(points, on)
		wide := (thick + (thin-thick)*math.Pow(on, 0.8)) * (1 + 0.12*math.Sin(19*on+thick))
		line = append(line, [3]float32{float32(px), float32(py), float32(wide)})
	}
	// One sees a little of what the flowers grow on.
	if level == 0 || g.chance() < 0.2 {
		g.face.wood = append(g.face.wood, line)
	} else {
		g.back.wood = append(g.back.wood, line)
	}

	// The flowers: a shaded mass behind, and lit bunches in front.
	from, apart := 0.14, 25.0
	if level == 0 {
		from, apart = 0.2, 46
	}
	for on := from; on <= 1; on += apart * (0.7 + 0.6*g.chance()) / long {
		px, py := bend(points, on)
		aside := thick*(1-on)*0.6 + 14
		dx, dy := (g.chance()-0.5)*2*aside, (g.chance()-0.5)*2*aside
		g.bunch(g.back, px-dx, py-dy+5, (18 + 11*g.chance()), 8.4, 0.02+0.16*g.chance())
		if g.chance() < 0.8 {
			g.bunch(g.face, px+dx, py+dy, (11 + 10*g.chance()), 7.8, 0.16+0.34*g.chance()+0.16*on)
		}
	}
	g.bunch(g.face, x, y, (10 + 6*g.chance()), 7.4, 0.55)
	g.face.tips = append(g.face.tips, [2]float64{x, y + 8})
	if level > 0 && g.chance() < 0.35 {
		// A bare tip past the last bunch.
		ex, ey := x+22*math.Cos(way), y+22*math.Sin(way)
		g.face.wood = append(g.face.wood, [][3]float32{{float32(x), float32(y), 1}, {float32(ex), float32(ey), 0.7}})
		for _, lean := range [...]float64{-0.5, 0.4} {
			g.face.parts = append(g.face.parts, blossomPart{blossomBud, float32(ex + 3*math.Cos(way+lean)), float32(ey + 3*math.Sin(way+lean)), 3.4, float32(way + lean), 1, 0.7, float32(g.chance())})
		}
	}
	if level == 2 {
		return
	}
	side := 1.0
	between := 58.0
	if level == 1 {
		between = 44.0
	}
	for on := 0.2 + 0.1*g.chance(); on < 0.96; on += between * (0.75 + 0.5*g.chance()) / long {
		px, py := bend(points, on)
		ax, ay := bend(points, on-0.05)
		turn := math.Atan2(py-ay, px-ax) + side*(0.5+0.5*g.chance())
		side = -side
		g.grow(px, py, turn, max(long*(0.46-0.2*on)*(0.7+0.6*g.chance()), 26), max(thick*(0.48-0.25*on), 1.2), level+1)
	}
}

// growCanopy grows the crown one looks up into.
func growCanopy() (canopy blossomCanopy) {
	g := blossomGrower{back: &canopy.far, face: &canopy.front}
	g.boughs(canopyBoughs)
	// It starts from here whatever grew before, so that those boughs may change alone.
	g = blossomGrower{n: aroundFrom, back: &canopy.around, face: &canopy.around}
	g.boughs(aroundBoughs)
	// The crown closes in all round the gap, with the sky between its bunches.
	for range 420 {
		x, y := canopyW*(1.1*g.chance()-0.05), canopyH*(1.1*g.chance()-0.05)
		far := math.Hypot((x/canopyW-gapX)*1.35, y/canopyH-gapY)
		if far < 0.17+0.42*g.chance() {
			continue
		}
		g.bunch(&canopy.crown, x, y, 20+30*g.chance()*g.chance()+12*far, 13, 0.10+0.55*g.chance())
	}
	for _, at := range [...][3]float64{{-10, 770, 74}, {95, 815, 60}, {-20, 655, 42}, {1290, 800, 80}, {1185, 825, 52}, {705, -30, 46}} {
		g.bunch(&canopy.near, at[0], at[1], at[2], 25, 0.42)
	}
	return canopy
}

// canopyNight and canopyDay are blossomNight and blossomDay with the wood dark, as it is
// against the sky.
var (
	canopyNight = [4]s.Color{s.Hex("#d9507a"), s.Hex("#f8a0b4"), s.Hex("#fff0ea"), s.Hex("#5e4240")}
	canopyDay   = [4]s.Color{s.Hex("#d2578a"), s.Hex("#f593b6"), s.Hex("#ffe0ea"), s.Hex("#6f4e49")}
)

// lens is how far out of focus something is, in DIPs, and how much bright spots outshine
// the rest.
type lens struct{ wide, bright float32 }

// passes are the uniforms canopyBlur is to be drawn with, one after the other. The second
// time smooths what the first left between its samples.
func (l lens) passes(scale float32) [2]map[string]any {
	return [2]map[string]any{{"Wide": l.wide * scale, "Bright": l.bright}, {"Wide": l.wide * 0.24 * scale, "Bright": float32(0)}}
}

// canopyBlur puts a picture out of focus, as a lens does: each point becomes a disc, and
// bright ones outshine the rest.
var canopyBlur = sync.OnceValue(func() *shader.Shader {
	return shader.MustCompile(`package main

// Wide is the radius of the disc in pixels of the picture.
var Wide float
var Bright float
func Fragment(dst vec4, pos vec2) vec4 {
	at := pos / rectSize() * image0Size()
	sum := vec4(0)
	all := 0.0
	for i := 0; i < 80; i++ {
		turn := float(i) * 2.39996
		c := image0Sample(clamp(at+sqrt((float(i)+0.5)/80)*Wide*vec2(cos(turn), sin(turn)), vec2(0.5), image0Size()-0.5))
		weight := 1 + Bright*c.g*c.g*c.g*c.g
		sum += c * weight
		all += weight
	}
	return sum / all
}
`)
})

// canopyPicture are the painted boughs, and what they were painted for.
var canopyPicture struct {
	back, far, front, near *ui.Canvas
	scale                  float32
	night, fast            bool
}

// forgetCanopy lets go of them, once another view or effect shows.
func forgetCanopy() {
	shown := &canopyPicture
	shown.back, shown.far, shown.front, shown.near = nil, nil, nil, nil
}

// canopySharpest bounds the pixels for each DIP of the room, as the picture is as large
// as the window.
const canopySharpest = 2

// canopyBitmaps are the boughs at so many pixels for each DIP of their room, from the
// farthest to those near the eye.
func canopyBitmaps(p *ui.Painter, scale float32, night bool) [4]*ui.Bitmap {
	scale = min(float32(math.Ceil(float64(scale)*4))/4, canopySharpest)
	fast := shadersRun(p)
	shown := &canopyPicture
	if shown.front == nil || shown.scale != scale || shown.night != night || shown.fast != fast {
		shown.scale, shown.night, shown.fast = scale, night, fast
		inks := canopyDay
		if night {
			inks = canopyNight
		}
		canvas := func(scale float32, draw func(cp *ui.Painter, all ui.Rect)) *ui.Canvas {
			w, h := int(canopyW*scale), int(canopyH*scale)
			made := ui.NewCanvas(w, h)
			made.Draw(p, safeCanvas(func(cp *ui.Painter) { draw(cp, ui.Rect{W: float32(w), H: float32(h)}) }))
			return made
		}
		paint := func(tree blossomTree, scale float32) *ui.Canvas {
			return canvas(scale, func(cp *ui.Painter, _ ui.Rect) { tree.draw(cp, scale, inks) })
		}
		blurred := func(layer *ui.Canvas, of lens, scale float32) *ui.Canvas {
			if !fast {
				return layer
			}
			for _, pass := range of.passes(scale) {
				from := layer.Bitmap()
				layer = canvas(scale, func(cp *ui.Painter, all ui.Rect) {
					canopyBlur().Draw(cp, all, shader.Options{Images: [4]*ui.Bitmap{from}, Uniforms: pass})
				})
			}
			return layer
		}
		// What is out of focus needs fewer pixels.
		coarse, half := scale/4, scale/2
		crown := blurred(paint(canopies().crown, coarse), lens{wide: 21, bright: 5}, coarse)
		around := blurred(paint(canopies().around, half), lens{wide: 4.5, bright: 1}, half)
		shown.back = canvas(half, func(cp *ui.Painter, all ui.Rect) {
			for _, layer := range [...]*ui.Canvas{crown, around} {
				w, h := layer.Size()
				cp.ImageRegion(layer.Bitmap(), ui.Rect{W: float32(w), H: float32(h)}, all, ui.ImageOptions{})
			}
		})
		shown.far = paint(canopies().far, half)
		shown.front = paint(canopies().front, scale)
		shown.near = blurred(paint(canopies().near, coarse), lens{wide: 15, bright: 2}, coarse)
	}
	return [4]*ui.Bitmap{shown.back.Bitmap(), shown.far.Bitmap(), shown.front.Bitmap(), shown.near.Bitmap()}
}

var canopyShader = sync.OnceValue(func() *shader.Shader {
	return shader.MustCompile(`package main

var Strength float
var Time float
// Mirror is 1 for a tree on the left.
var Mirror float
// Room is how large the boughs' room is, which covers the window.
var Room vec2
// Air is the color of the sky, which what is far off takes on.
var Air vec4
// Gap is where the light comes through.
var Gap vec2
var Sun vec4
// Beam is how bright the light is that comes through the gap in the crown.
var Beam float
// Blow is how hard the wind blows, 1 as usual, and Lean how far aslant it has things.
var Blow float
var Lean float

func over(top, under vec4) vec4 {
	return top + under*(1-top.a)
}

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

func inside(at vec2) vec2 {
	return clamp(at, vec2(0), vec2(1))
}

func Fragment(dst vec4, pos vec2) vec4 {
	// The room keeps to the tree's side and to the top, and what is near to the foot.
	aside := mix(rectSize().x-pos.x, pos.x, Mirror)
	at := vec2(1-aside/Room.x, pos.y/Room.y)
	low := vec2(at.x, 1-(rectSize().y-pos.y)/Room.y)
	// Gusts pass over the boughs one after the other: they lean with the wind, and
	// their flowers tremble as it goes by.
	along := at.x*sign(Lean+0.001)*3.2 + at.y*1.1
	gust := 0.5 + 0.5*sin(Time*0.62-along+0.8*sin(Time*0.23))
	gust *= gust * Blow
	// They are held outside the window and swing more toward its middle, those closer
	// to the eye the farthest.
	free := 4 * at.x * (1 - at.x) * smoothstep(0, 0.5, at.y+0.08)
	calm := mix(0.3, 1, min(Blow, 1))
	swing := vec2(sin(Time*0.5+at.y*2.6), 0.9*sin(Time*0.71+at.x*3.4)) * calm
	swing += vec2(-1.7*clamp(Lean, -1, 1), -0.5) * gust
	swing += vec2(sin(Time*4.1+at.y*46+at.x*17), sin(Time*4.7+at.x*52)) * 0.16 * gust
	swing *= free
	back := image0Sample(inside(at+swing*0.0016) * image0Size())
	mid := inside(at + swing*0.0036)
	top := inside(at + swing*0.0062)
	far := image1Sample(mid * image1Size())
	front := image2Sample(top * image2Size())
	near := image3Sample(inside(low+0.009*(calm*vec2(sin(Time*0.43+1), sin(Time*0.6))+vec2(-clamp(Lean, -1, 1), 0)*gust)) * image3Size())

	// The light: what faces it is brighter, and those in front throw a shadow on those
	// behind.
	shape := vec2(Room.x/Room.y, 1)
	off := (at - Gap) * shape
	away := length(off)
	unit := -off / max(away, 0.01) / shape
	shadow := image2Sample(inside(top+unit*0.012) * image2Size()).a
	far.rgb *= mix(vec3(1), vec3(0.88, 0.70, 0.79), shadow)
	front.rgb *= 0.92 + 0.20*exp(-1.6*away*away)
	// Air lies between the eye and the crown.
	back.rgb = mix(back.rgb, Air.rgb*back.a, 0.20)
	c := over(back, vec4(0))
	// It glows round the gap, and falls from there in beams so wide and soft that one
	// hardly tells where they begin, which come and go. It lies behind the near boughs.
	turn := atan2(off.y, off.x)
	beams := smoothstep(0, 0.85, beam(turn*4+Time*0.04)*(0.55+0.45*beam(turn*8-Time*0.06+40))) * smoothstep(0, 0.6, off.y/max(away, 0.001))
	glow := 0.95*exp(-7*away*away) + 0.45*exp(-1.7*away*away) + 0.55*beams*exp(-1.25*away)*smoothstep(0.03, 0.40, away)
	glow = clamp(glow*Beam*(0.94+0.06*sin(Time*0.6)), 0, 1)
	c = vec4(c.rgb*(1-glow)+Sun.rgb*glow, c.a+glow*(1-c.a))
	c = over(over(front, far), c)
	// A little of it spills over them too.
	c.rgb += (Sun.rgb*c.a - c.rgb) * 0.22 * glow
	c = over(near*0.85, c)
	return c * Strength
}
`)
})

// skyAbove is the sky overhead: deepest where one looks the highest, with thin clouds
// that drift, and a grain as airOfSpring has.
var skyAbove = sync.OnceValue(func() *shader.Shader {
	return shader.MustCompile(`package main

var Near vec4
var High vec4
var Cloud vec4
var Thick float
var Time float
var Mirror float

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
	at := pos / rectSize()
	at.x = mix(at.x, 1-at.x, Mirror)
	c := mix(High.rgb, Near.rgb, smoothstep(0.1, 1.15, at.y+0.25*(1-at.x)))
	// The sun is behind the blossoms.
	sun := at - vec2(0.47, 0.22)
	c = mix(c, Near.rgb, 0.55*exp(-5*dot(sun, sun)))
	q := pos/rectSize().y*vec2(2.1, 3.4) + vec2(Time*0.006+40, 20)
	// Turned, as the grid of the noise would else show as level lines.
	q = vec2(0.8*q.x+0.6*q.y, 0.8*q.y-0.6*q.x)
	puff := 0.55*noise(q) + 0.28*noise(vec2(q.y, -q.x)*2.1+37) + 0.17*noise(q*4.3+19)
	c = mix(c, Cloud.rgb, 0.62*smoothstep(0.48, 0.80, puff+0.26*(at.y-0.62)))
	pixel := floor(dst.xy)
	grain := (hash(pixel) + hash(pixel+vec2(57, 113)) - 1) * 2.5 / 255
	return vec4(clamp(c*Thick+grain, vec3(0), vec3(1)), Thick)
}
`)
})

// canopyRoom is where the boughs' room is over the window, which it covers from the
// tree's side, and how large it is.
func (now sceneMoment) canopyRoom() (room ui.Rect, size float32) {
	size = max(now.sheet.W/canopyW, now.sheet.H/canopyH)
	room = ui.Rect{X: now.sheet.X + now.sheet.W - canopyW*size, Y: now.sheet.Y, W: canopyW * size, H: canopyH * size}
	if now.choice.left {
		room.X = now.sheet.X
	}
	return room, size
}

// paintCanopy paints the sky and the boughs overhead, behind the petals.
func paintCanopy(p *ui.Painter, r ui.Rect, now sceneMoment, night bool, strength float32) {
	room, size := now.canopyRoom()
	time := float32(math.Mod(now.seconds*math.Sqrt(now.choice.speed)+now.sway, 36000))
	near, high, cloud, thick := s.Hex("#7fb8c2"), s.Hex("#143f60"), s.Hex("#c4dcdc"), 0.58*strength
	if !night {
		near, high, cloud, thick = s.Hex("#c9e4fa"), s.Hex("#74b0e6"), s.Hex("#ffffff"), 0.6*strength
	}
	// The sun is warm by day, and at night it is the moon.
	sun, beam := s.Hex("#f3f7ea"), float32(0.64)
	if !night {
		sun, beam = s.Hex("#fffbf2"), 0.72
	}
	mirror := float32(0)
	if now.choice.left {
		mirror = 1
	}
	// The boughs are seen with the tree on the right, so the wind is turned with them.
	lean := float32(min(max(now.choice.slant, -1.5), 1.5))
	if now.choice.left {
		lean = -lean
	}
	// What is written in a panel stays easy to read, and most of it is in the narrow ones.
	switch {
	case r.W < 0.4*now.sheet.W:
		strength *= 0.4
	case r != now.sheet:
		strength *= 0.8
	}
	if night && r != now.sheet {
		// Light text needs the dark behind it.
		strength, beam = strength*0.82, beam*0.45
	}
	clipPaint(p, r, panelRadius(p, r, now.sheet), func() {
		if !shadersRun(p) {
			p.Fill(now.sheet, high.Mix(near, 0.5).Alpha(thick), 0)
		} else {
			skyAbove().Draw(p, now.sheet, shader.Options{Uniforms: map[string]any{"Near": near, "High": high, "Cloud": cloud, "Thick": thick, "Time": time, "Mirror": mirror}})
		}
		boughs := canopyBitmaps(p, size*p.Scale(), night)
		if slices.Contains(boughs[:], nil) {
			return
		}
		if !shadersRun(p) {
			for _, canvas := range [...]*ui.Canvas{canopyPicture.back, canopyPicture.far, canopyPicture.front} {
				w, h := canvas.Size()
				p.ImageRegion(canvas.Bitmap(), ui.Rect{W: float32(w), H: float32(h)}, room, ui.ImageOptions{FlipX: now.choice.left, Tint: s.RGB(255, 255, 255).Alpha(strength)})
			}
			return
		}
		canopyShader().Draw(p, now.sheet, shader.Options{Images: boughs, Uniforms: map[string]any{
			"Strength": strength, "Time": time, "Mirror": mirror, "Room": [2]float32{room.W, room.H},
			"Air": near.Mix(high, 0.5), "Gap": [2]float32{gapX, gapY}, "Sun": sun, "Beam": beam, "Blow": float32(now.choice.blow), "Lean": lean}})
	})
}
