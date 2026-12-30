package app

import (
	"image"
	"image/color"
	"math"
	"runtime"
	"sync"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// The ground under the maples is a heap of leaves in three dimensions. They come
// down one after the other and lie on those that are there already. Then it is seen from
// low above, with the sun shining through it from behind on the right.
//
// It is measured in heights of the eye above the ground: x goes to the right, z away from
// the eye and up is up.

// spot is a point or a way there.
type spot struct{ x, up, z float64 }

func (a spot) add(b spot) spot             { return spot{a.x + b.x, a.up + b.up, a.z + b.z} }
func (a spot) times(by float64) spot       { return spot{a.x * by, a.up * by, a.z * by} }
func (a spot) dot(b spot) float64          { return a.x*b.x + a.up*b.up + a.z*b.z }
func (a spot) unit() spot                  { return a.times(1 / math.Sqrt(a.dot(a)+1e-12)) }
func (a spot) mix(b spot, on float64) spot { return a.times(1 - on).add(b.times(on)) }

func (a spot) cross(b spot) spot {
	return spot{a.up*b.z - a.z*b.up, a.z*b.x - a.x*b.z, a.x*b.up - a.up*b.x}
}

// lightInk is a color as light adds up.
func lightInk(ink s.Color) spot {
	of := func(v uint8) float64 { return math.Pow(float64(v)/255, 2.2) }
	return spot{of(ink.R), of(ink.G), of(ink.B)}
}

const (
	// groundLens is how large something as far off as the eye is high is seen, and
	// horizonAt where the horizon is, in the pictures' own measure.
	groundLens, horizonAt = 900.0, 645.0
	// heapNear and heapFar are where the heap begins and ends.
	heapNear, heapFar = 1.9, 10.2
	// groundSharp is what is in focus.
	groundSharp = 4.0
	// groundFrom is the first row of the picture there may be any of it in.
	groundFrom = 700
)

// scrap is one of what lies there, all of a kind being cut like one of its cuts.
type scrap struct {
	cut      int
	at       spot
	size     float64
	sin, cos float64
	// tiltX and tiltZ are how it slopes, and curls how it is bent, which shape tells.
	tiltX, tiltZ float64
	curls        [6]float64
	ink          spot
}

// scrapCut is what one looks like lying flat: a square from -1 to 1, its tip at x 1.
type scrapCut struct {
	wide int
	ink  []spot
	is   []float64
}

func (cut *scrapCut) at(u, v float64) (ink spot, is float64) {
	x, y := int((u*0.45+0.5)*float64(cut.wide)), int((v*0.45+0.5)*float64(cut.wide))
	if x < 0 || y < 0 || x >= cut.wide || y >= cut.wide {
		return spot{}, 0
	}
	return cut.ink[y*cut.wide+x], cut.is[y*cut.wide+x]
}

// scrapCuts are the cuts draw paints in a row, each in the middle of a square so wide.
func scrapCuts(count, wide int, draw func(p *ui.Painter, half float32)) []scrapCut {
	var on [2]image.Image
	for i, ground := range [...]s.Color{s.Hex("#000000"), s.Hex("#ffffff")} {
		on[i] = ui.RenderDraw(count*wide, wide, 1, func(p *ui.Painter, r ui.Rect) {
			p.Fill(r, ground, 0)
			draw(p, float32(wide)/2)
		})
	}
	cuts := make([]scrapCut, count)
	for i := range cuts {
		cut := scrapCut{wide: wide, ink: make([]spot, wide*wide), is: make([]float64, wide*wide)}
		for y := range wide {
			for x := range wide {
				r, g, b, _ := on[0].At(i*wide+x, y).RGBA()
				_, over, _, _ := on[1].At(i*wide+x, y).RGBA()
				is := 1 - float64(over-min(g, over))/65535
				of := func(v uint32) float64 { return math.Pow(min(float64(v)/65535/max(is, 0.01), 1), 2.2) }
				cut.ink[y*wide+x], cut.is[y*wide+x] = spot{of(r), of(g), of(b)}, is
			}
		}
		cuts[i] = cut
	}
	return cuts
}

// groundLook is what a heap is of and how it is lit.
type groundLook struct {
	cuts []scrapCut
	// lie is how many there are, and cell how fine the heap is measured.
	lie  int
	cell float64
	// fall is the scrap that comes down as so much of all of them have.
	fall func(chance func() float64, on, x, z float64) scrap
	// bend is how far one is bent up at u, v, all in its own size.
	bend func(m *scrap, u, v float64) float64
	// steps is how finely one is bent.
	steps int
	// rough is how much of the heap's own unevenness there is.
	rough float64
	// stiff is how much one rests on the highest of what is under it, at 1, and not on
	// the most of it.
	stiff                 float64
	earth, sun, sky, haze spot
	// through is how much light comes through one, and shine how much it throws back.
	through, shine float64
	// passed is how much light comes into the gaps from one to the next.
	passed float64
	// bright is how long the picture is exposed.
	bright float64
}

// groundSun is where the light comes from.
var groundSun = spot{0.62, 0.55, 0.56}.unit()

// evenNoise is a smooth noise from 0 to 1.
func evenNoise(x, z float64, seed int) float64 {
	fx, fz := math.Floor(x), math.Floor(z)
	at := func(dx, dz float64) float64 { return rainNoise(int(fx+dx)*7919+int(fz+dz)+500000, seed) }
	u, v := smoothRise(0, 1, x-fx), smoothRise(0, 1, z-fz)
	return (at(0, 0)*(1-u)+at(1, 0)*u)*(1-v) + (at(0, 1)*(1-u)+at(1, 1)*u)*v
}

// pile is how high it lies everywhere.
type pile struct {
	cell, x0, z0 float64
	w, d         int
	up           []float32
}

func (h *pile) high(x, z float64) float64 {
	i, k := int((x-h.x0)/h.cell), int((z-h.z0)/h.cell)
	return float64(h.up[min(max(k, 0), h.d-1)*h.w+min(max(i, 0), h.w-1)])
}

// lift is how high a scrap is at u, v above where its middle lies.
func (look *groundLook) lift(m *scrap, u, v float64) float64 {
	x, z := m.size*(u*m.cos-v*m.sin), m.size*(u*m.sin+v*m.cos)
	return x*m.tiltX + z*m.tiltZ + m.size*look.bend(m, u, v)
}

// drop has a scrap come down on the heap.
func (look *groundLook) drop(h *pile, m *scrap) {
	const reach = 0.55
	r := m.size * reach
	left, right, near, far := h.high(m.at.x-r, m.at.z), h.high(m.at.x+r, m.at.z), h.high(m.at.x, m.at.z-r), h.high(m.at.x, m.at.z+r)
	steep := func(v float64) float64 { return min(max(v, -0.7), 0.7) }
	m.tiltX, m.tiltZ = steep(m.tiltX+0.7*(right-left)/(2*r)), steep(m.tiltZ+0.7*(far-near)/(2*r))
	// It rests on the most of what is under it, and gives way to the rest.
	var gaps [25]float64
	for i := range gaps {
		u, v := (float64(i%5)-2)*0.33, (float64(i/5)-2)*0.33
		gaps[i] = h.high(m.at.x+m.size*(u*m.cos-v*m.sin), m.at.z+m.size*(u*m.sin+v*m.cos)) - look.lift(m, u, v)
	}
	mean, most := 0.0, -9.0
	for _, gap := range gaps {
		mean += gap / float64(len(gaps))
		most = max(most, gap)
	}
	m.at.up = mean + look.stiff*(most-mean) + 0.01*m.size
	cut := &look.cuts[m.cut]
	i0, i1 := int((m.at.x-1.1*m.size-h.x0)/h.cell), int((m.at.x+1.1*m.size-h.x0)/h.cell)
	k0, k1 := int((m.at.z-1.1*m.size-h.z0)/h.cell), int((m.at.z+1.1*m.size-h.z0)/h.cell)
	for k := max(k0, 0); k <= min(k1, h.d-1); k++ {
		for i := max(i0, 0); i <= min(i1, h.w-1); i++ {
			x, z := (h.x0+(float64(i)+0.5)*h.cell-m.at.x)/m.size, (h.z0+(float64(k)+0.5)*h.cell-m.at.z)/m.size
			u, v := x*m.cos+z*m.sin, z*m.cos-x*m.sin
			if _, is := cut.at(u, v); is > 0.5 {
				if up := float32(m.at.up + look.lift(m, u, v)); up > h.up[k*h.w+i] {
					h.up[k*h.w+i] = up
				}
			}
		}
	}
}

// seenAt is what shows at a point of the picture.
type seenAt struct {
	far    float32
	ink    [3]float32
	facing [3]float32
	place  [3]float32
	there  bool
}

// inRows does all rows, some at a time.
func inRows(rows int, do func(y int)) {
	var wait sync.WaitGroup
	workers := runtime.NumCPU() - 2
	for w := range max(workers, 1) {
		wait.Add(1)
		go func() {
			defer wait.Done()
			for y := w; y < rows; y += max(workers, 1) {
				do(y)
			}
		}()
	}
	wait.Wait()
}

// paintGround paints the ground so wide and tall in pixels, clear where there is none.
func paintGround(look *groundLook, wide, tall int, seed int) *image.RGBA {
	h := &pile{cell: look.cell, x0: -10.5, z0: heapNear - 0.3}
	h.w, h.d = int(21/h.cell), int((heapFar+0.6-heapNear)/h.cell)
	h.up = make([]float32, h.w*h.d)
	for k := range h.d {
		for i := range h.w {
			x, z := h.x0+float64(i)*h.cell, h.z0+float64(k)*h.cell
			h.up[k*h.w+i] = float32(look.rough * (evenNoise(x*0.7, z*0.7, 201) + 0.5*evenNoise(x*1.9, z*1.9, 202) - 0.75))
		}
	}
	base := append([]float32(nil), h.up...)
	chance := chances(seed)
	half := func(z float64) float64 { return z*autumnW/2/groundLens + 0.5 }
	scraps := make([]scrap, 0, look.lie)
	for n := range look.lie {
		// As many on each piece of ground, though it is wider farther off.
		z := math.Sqrt(heapNear*heapNear + (heapFar*heapFar-heapNear*heapNear)*chance())
		x := (2*chance() - 1) * half(z)
		m := look.fall(chance, float64(n)/float64(look.lie), x, z)
		m.at = spot{x: x, z: z}
		look.drop(h, &m)
		scraps = append(scraps, m)
	}

	const fine = 3
	scale := float64(wide) / autumnW * fine
	w, top := wide*fine, int(groundFrom*scale/fine)*fine
	rows := tall*fine - top
	seen := make([]seenAt, w*rows)
	see := func(at spot) (x, y float64) {
		return (autumnW/2 + groundLens*at.x/at.z) * scale, (horizonAt+groundLens*(1-at.up)/at.z)*scale - float64(top)
	}
	// Each worker paints all that shows in a band of its own.
	bands := 40
	inRows(bands, func(band int) {
		y0, y1 := band*rows/bands, (band+1)*rows/bands
		type corner struct {
			at, facing spot
			u, v, x, y float64
		}
		var net []corner
		for n := range scraps {
			m := &scraps[n]
			_, low := see(spot{m.at.x, m.at.up - 1.2*m.size, max(m.at.z-1.1*m.size, 0.5)})
			_, high := see(spot{m.at.x, m.at.up + 1.2*m.size, m.at.z + 1.1*m.size})
			if low < float64(y0) || high > float64(y1) {
				continue
			}
			steps := look.steps
			if m.at.z > 6 {
				steps = max(steps/2, 3)
			}
			place := func(u, v float64) spot {
				return m.at.add(spot{m.size * (u*m.cos - v*m.sin), look.lift(m, u, v), m.size * (u*m.sin + v*m.cos)})
			}
			net = net[:0]
			for j := range steps + 1 {
				for i := range steps + 1 {
					u, v := -1.05+2.1*float64(i)/float64(steps), -1.05+2.1*float64(j)/float64(steps)
					at := place(u, v)
					along, across := place(u+0.02, v).add(at.times(-1)), place(u, v+0.02).add(at.times(-1))
					facing := across.cross(along).unit()
					x, y := see(at)
					net = append(net, corner{at, facing, u, v, x, y})
				}
			}
			cut := &look.cuts[m.cut]
			for j := range steps {
				for i := range steps {
					a, b, c, d := &net[j*(steps+1)+i], &net[j*(steps+1)+i+1], &net[(j+1)*(steps+1)+i], &net[(j+1)*(steps+1)+i+1]
					for _, t := range [2][3]*corner{{a, b, c}, {b, d, c}} {
						area := (t[1].x-t[0].x)*(t[2].y-t[0].y) - (t[2].x-t[0].x)*(t[1].y-t[0].y)
						if math.Abs(area) < 1e-9 {
							continue
						}
						fromY, toY := max(int(math.Ceil(min(t[0].y, t[1].y, t[2].y)-0.5)), y0), min(int(max(t[0].y, t[1].y, t[2].y)-0.5), y1-1)
						fromX, toX := max(int(math.Ceil(min(t[0].x, t[1].x, t[2].x)-0.5)), 0), min(int(max(t[0].x, t[1].x, t[2].x)-0.5), w-1)
						for y := fromY; y <= toY; y++ {
							for x := fromX; x <= toX; x++ {
								px, py := float64(x)+0.5, float64(y)+0.5
								e1 := ((px-t[0].x)*(t[2].y-t[0].y) - (t[2].x-t[0].x)*(py-t[0].y)) / area
								e2 := ((t[1].x-t[0].x)*(py-t[0].y) - (px-t[0].x)*(t[1].y-t[0].y)) / area
								e0 := 1 - e1 - e2
								if e0 < 0 || e1 < 0 || e2 < 0 {
									continue
								}
								far := e0*t[0].at.z + e1*t[1].at.z + e2*t[2].at.z
								dot := &seen[y*w+x]
								if dot.there && float64(dot.far) <= far {
									continue
								}
								ink, is := cut.at(e0*t[0].u+e1*t[1].u+e2*t[2].u, e0*t[0].v+e1*t[1].v+e2*t[2].v)
								if is < 0.5 {
									continue
								}
								facing := t[0].facing.times(e0).add(t[1].facing.times(e1)).add(t[2].facing.times(e2)).unit()
								at := t[0].at.times(e0).add(t[1].at.times(e1)).add(t[2].at.times(e2))
								*dot = seenAt{float32(far), [3]float32{float32(ink.x * m.ink.x), float32(ink.up * m.ink.up), float32(ink.z * m.ink.z)},
									[3]float32{float32(facing.x), float32(facing.up), float32(facing.z)}, [3]float32{float32(at.x), float32(at.up), float32(at.z)}, true}
							}
						}
					}
				}
			}
		}
	})

	// What there is of light, in the picture's own pixels.
	lit, solid, depth := make([]spot, wide*tall), make([]float64, wide*tall), make([]float64, wide*tall)
	under := func(x, z float64) float64 {
		i, k := int((x-h.x0)/h.cell), int((z-h.z0)/h.cell)
		return float64(base[min(max(k, 0), h.d-1)*h.w+min(max(i, 0), h.w-1)])
	}
	firstRow := top / fine
	inRows(tall-firstRow, func(row int) {
		for px := range wide {
			sum, count, fars := spot{}, 0.0, 0.0
			for sub := range fine * fine {
				x, y := px*fine+sub%fine, row*fine+sub/fine
				if y >= rows {
					continue
				}
				dot := seen[y*w+x]
				ink, facing := spot{float64(dot.ink[0]), float64(dot.ink[1]), float64(dot.ink[2])}, spot{float64(dot.facing[0]), float64(dot.facing[1]), float64(dot.facing[2])}
				at := spot{float64(dot.place[0]), float64(dot.place[1]), float64(dot.place[2])}
				through := look.through
				if !dot.there {
					// Between them one sees the earth.
					down := (float64(y+top)+0.5)/scale - horizonAt
					z := groundLens / down
					if down <= 0 || z > heapFar {
						continue
					}
					at = spot{x: ((float64(x)+0.5)/scale - autumnW/2) / groundLens * z, z: z}
					at.up, facing, ink, through = under(at.x, z), spot{up: 1}, look.earth, 0
				}
				sum = sum.add(look.light(h, at, facing, ink, through))
				fars += at.z
				count++
			}
			i := (row+firstRow)*wide + px
			if count > 0 {
				lit[i], solid[i], depth[i] = sum.times(1/float64(fine*fine)), count/(fine*fine), fars/count
			}
		}
	})
	return outOfFocusGround(look, lit, solid, depth, wide, tall, firstRow)
}

// light is what comes to the eye from a point.
func (look *groundLook) light(h *pile, at, facing, ink spot, through float64) spot {
	toEye := spot{-at.x, 1 - at.up, -at.z}.unit()
	if facing.dot(toEye) < 0 {
		facing = facing.times(-1)
	}
	// The sun, where nothing is in its way. It is not a point, so shadows are soft.
	sun, from := 1.0, at.up+2.5*h.cell
	for step, on := 3*h.cell, 3*h.cell; on < 1.1; on += step {
		free := from + groundSun.up*on - h.high(at.x+groundSun.x*on, at.z+groundSun.z*on)
		sun = min(sun, 0.5+free/(0.16*on+h.cell))
		if sun <= 0 {
			sun = 0
			break
		}
		step *= 1.07
	}
	sun = smoothRise(0, 1, sun)
	// It comes through the trees in patches.
	patch := 0.62*evenNoise(at.x*0.62+3, at.z*0.42, 203) + 0.38*evenNoise(at.x*1.5, at.z*1.1+9, 204)
	sun *= 0.16 + 0.84*smoothRise(0.34, 0.60, patch)
	// Less of the sky is seen from between others.
	closed, all := 0.0, 0.0
	for ring, wide := range [...]float64{2.5, 6, 14, 30} {
		for i := range 8 {
			sin, cos := math.Sincos(2 * math.Pi * (float64(i) + 0.37*float64(ring)) / 8)
			r := wide * h.cell
			closed += min(max((h.high(at.x+r*cos, at.z+r*sin)-at.up-0.6*h.cell)/r, 0), 1)
			all++
		}
	}
	open := math.Pow(max(1-1.15*closed/all, 0.03), 1.7)
	falls := facing.dot(groundSun)
	straight, behind := max(falls, 0), max(-falls, 0)*through
	half := groundSun.add(toEye).unit()
	shine := look.shine * math.Pow(max(facing.dot(half), 0), 22) * sun
	sky := look.sky.times(open * (0.62 + 0.38*facing.up))
	got := spot{}
	tone := func(ink, sun1, sky1 float64) float64 {
		// What comes through is deeper in color.
		return ink*(sun1*sun*(straight+0.12*open)+sky1) + math.Pow(ink, 1.25)*sun1*sun*behind*1.5 + shine*sun1*0.12 + look.passed*ink*ink*(0.25+0.75*sun)*(1-open)
	}
	got.x, got.up, got.z = tone(ink.x, look.sun.x, sky.x), tone(ink.up, look.sun.up, sky.up), tone(ink.z, look.sun.z, sky.z)
	return got.mix(look.haze, 1-math.Exp(-max(at.z-4.5, 0)/14))
}

// outOfFocusGround blurs what is nearer or farther than what is in focus, as a lens does,
// and exposes the picture.
func outOfFocusGround(look *groundLook, lit []spot, solid, depth []float64, wide, tall, firstRow int) *image.RGBA {
	blur := func(z float64) float64 {
		return max(math.Abs(1/z-1/groundSharp)-0.050, 0) * 85 * float64(wide) / autumnW
	}
	most := int(blur(heapNear)) + 1
	discs := make([]float64, len(lit))
	for i := range discs {
		far := depth[i]
		if solid[i] == 0 {
			far = heapFar
		}
		discs[i] = min(blur(far), float64(most))
	}
	picture := image.NewRGBA(image.Rect(0, 0, wide, tall))
	from := max(firstRow-most, 0)
	inRows(tall-from, func(row int) {
		y := row + from
		for x := range wide {
			sum, cover, all := spot{}, 0.0, 0.0
			for dy := -most; dy <= most; dy++ {
				// Below the picture it goes on as at its foot.
				sy := min(y+dy, tall-1)
				if sy < 0 {
					continue
				}
				for dx := -most; dx <= most; dx++ {
					sx := min(max(x+dx, 0), wide-1)
					i := sy*wide + sx
					disc := discs[i]
					if float64(dx*dx+dy*dy) > (disc+1)*(disc+1) {
						continue
					}
					share := min(disc+1-math.Sqrt(float64(dx*dx+dy*dy)), 1) / (disc*disc + 0.6)
					sum = sum.add(lit[i].times(share))
					cover += solid[i] * share
					all += share
				}
			}
			if cover <= 0 {
				continue
			}
			alpha := cover / all
			of := func(v float64) uint8 {
				v = v / cover * look.bright
				// Bright light is held in, not cut off.
				v = v * (1 + v/6) / (1 + v)
				return uint8(math.Round(255 * alpha * math.Pow(min(max(v, 0), 1), 1/2.2)))
			}
			picture.SetRGBA(x, y, color.RGBA{of(sum.x), of(sum.up), of(sum.z), uint8(math.Round(255 * alpha))})
		}
	})
	return picture
}

// showGround paints the ground of a whole picture.
func showGround(p *ui.Painter, look *groundLook, seed int) {
	all := ui.Rect{W: wide(), H: tall()}
	p.ImageRegion(ui.NewBitmap(paintGround(look, int(wide()), int(tall()), seed)), all, all, ui.ImageOptions{})
}

// rampOf is the color so far along some.
func rampOf(inks []s.Color, on float64) spot {
	on = min(max(on, 0), 1) * float64(len(inks)-1)
	i := min(int(on), len(inks)-2)
	return lightInk(inks[i]).mix(lightInk(inks[i+1]), on-float64(i))
}

var (
	// heapLeaves go from red to gold, and oldLeaves are those beneath.
	heapLeaves = []s.Color{s.Hex("#8c2513"), s.Hex("#b53c15"), s.Hex("#cc5c1a"), s.Hex("#d98022"), s.Hex("#dda134"), s.Hex("#d9b04a")}
	oldLeaves  = []s.Color{s.Hex("#3d2114"), s.Hex("#5e331b"), s.Hex("#7a4522")}
)

// leafHeap is the ground under the maples.
func leafHeap() *groundLook {
	const maples, beeches, wide = 11, 5, 256
	look := &groundLook{cell: 0.014, lie: 9500, steps: 14, rough: 0.16, stiff: 0.45, earth: lightInk(s.Hex("#24130c")),
		sun: spot{4.1, 3.0, 1.75}, sky: spot{0.52, 0.50, 0.56}, haze: spot{0.40, 0.20, 0.09}, through: 0.75, shine: 0.3, passed: 0.16, bright: 1.75}
	look.cuts = scrapCuts(maples+beeches, wide, func(p *ui.Painter, half float32) {
		chance := chances(211)
		var leaves []stillLeaf
		for i := range maples + beeches {
			leaves = append(leaves, stillLeaf{x: half * float32(2*i+1), y: half, size: 0.9 * half, squash: 1, lit: 0.6667, seed: float32(chance()), ink: s.Hex("#dcdcdc"), beech: i >= maples})
		}
		drawLeaves(p, 1, leaves)
	})
	look.fall = func(chance func() float64, on, x, z float64) scrap {
		m := scrap{cut: int(maples * chance()), size: 0.20 * (0.65 + 0.6*chance())}
		if chance() < 0.24 {
			m.cut, m.size = maples+int(beeches*chance()), 0.85*m.size
		}
		m.sin, m.cos = math.Sincos(2 * math.Pi * chance())
		// Those on top have just come down and are still full of color. Where many of a
		// color lie, a tree of that color stands.
		of := 0.65*evenNoise(x*0.33+40, z*0.33, 205) + 0.35*evenNoise(x*1.1, z*1.1+70, 206)
		m.ink = rampOf(heapLeaves, 0.5+1.5*(of-0.5)+0.55*(chance()-0.5))
		old := 0.85 - 1.1*on
		if chance() < 0.28 {
			old = 0.45 + 0.5*chance()
		}
		m.ink = m.ink.mix(rampOf(oldLeaves, chance()), min(max(old, 0.03), 1)).times(0.8 + 0.4*chance())
		m.tiltX, m.tiltZ = 0.55*(chance()-0.5), 0.55*(chance()-0.5)
		if on > 0.9 && chance() < 0.3 {
			m.tiltX, m.tiltZ = 1.5*(chance()-0.5), 1.5*(chance()-0.5)
		}
		dry := 0.4 + 0.9*chance()
		m.curls = [6]float64{dry * (chance() - 0.35) * 0.75, dry * (chance() - 0.4) * 0.6, dry * (chance() - 0.5) * 0.7, dry * 0.12 * chance(), 2 * math.Pi * chance(), dry * (chance() - 0.45) * 0.45}
		return m
	}
	look.bend = func(m *scrap, u, v float64) float64 {
		c := &m.curls
		out := math.Sqrt(u*u + v*v)
		return c[0]*v*v + c[1]*u*u + c[2]*u*v + c[3]*out*math.Sin(5*math.Atan2(v, u)+c[4]) + c[5]*out*out*out + 0.05*math.Abs(v)
	}
	return look
}
