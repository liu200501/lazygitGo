package app

import (
	"image"
	"image/jpeg"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"sync"
	"testing"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/shader"
)

// The picture behind the cherry petals seen level is painted here, as those behind the
// leaves are. BLOSSOM_FINE is how fine it is, less for a quick look.
//
//	BLOSSOM_PICTURE=assets/blossom go test -run TestPaintBlossomPicture .
func TestPaintBlossomPicture(t *testing.T) {
	to := os.Getenv("BLOSSOM_PICTURE")
	if to == "" {
		t.Skip("paints the picture only when told where to")
	}
	before := shadersRun
	shadersRun = func(*ui.Painter) bool { return true }
	t.Cleanup(func() { shadersRun = before })
	autumnFine = 1.2
	if fine, err := strconv.ParseFloat(os.Getenv("BLOSSOM_FINE"), 64); err == nil {
		autumnFine = fine
	}
	var picture image.Image = ui.RenderDraw(int(wide()), int(tall()), 1, func(p *ui.Painter, _ ui.Rect) {
		showLayer(p, drawPetalGround(p))
	})
	file, err := os.Create(filepath.Join(to, "ground.jpg"))
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	if err := jpeg.Encode(file, picture, &jpeg.Options{Quality: 86}); err != nil {
		t.Fatal(err)
	}
}

// stillPetal is a petal that lies on the ground, or a whole flower. lit is how bright it is.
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

// blossomAir is the light behind all, before it is blurred: the low sun comes through the
// blossoms on the right, and it is dusk on the left.
var blossomAir = sync.OnceValue(func() *shader.Shader {
	return shader.MustCompile(`package main
` + leafSource + `
func clouds(p vec2) float {
	return 0.5*leafNoise(p) + 0.27*leafNoise(p*2.1+7) + 0.15*leafNoise(p*4.3+19) + 0.08*leafNoise(p*8.7+31)
}

func Fragment(dst vec4, pos vec2) vec4 {
	q := pos / rectSize() * vec2(1.6, 1)
	sun := length((q - vec2(1.42, 0.10)) * vec2(0.85, 1))
	bloom := clouds(q*vec2(3.4, 2.6) + 3)
	color := mix(vec3(0.72, 0.43, 0.54), vec3(0.20, 0.17, 0.27), smoothstep(0.25, 1.3, sun+0.6*(bloom-0.5)))
	color = mix(color, vec3(0.84, 0.47, 0.61), 0.60*smoothstep(0.42, 0.66, bloom)*smoothstep(0.85, 0.3, q.y))
	color = mix(color, vec3(0.22, 0.25, 0.30), 0.50*smoothstep(0.44, 0.74, q.y)*smoothstep(0.66, 0.36, clouds(q*vec2(3, 7)+90)))
	color = mix(color, vec3(1, 0.80, 0.80), 0.85*exp(-2.4*sun*sun))
	color = mix(color, vec3(1, 0.96, 0.92), exp(-13*sun*sun))
	return vec4(clamp(color, vec3(0), vec3(1)), 1)
}
`)
})

// lyingPetals are the petals on the ground, from the far ones to the near, in rows that
// reach so far down it.
func lyingPetals(rowsTo []float64) [][]stillPetal {
	chance := chances(102)
	rows := make([][]stillPetal, len(rowsTo))
	const lie = 21000
	for i := range lie {
		down := math.Pow((float64(i)+chance())/lie, 1.75)
		x, y := -60+(autumnW+120)*chance(), groundAt+2+(autumnH-groundAt+40)*down
		size := (3.0 + 24*math.Pow(down, 0.85)) * (0.65 + 0.55*chance())
		sun := x / autumnW
		// One looks down on them, and they lie every way. Some lean on others.
		squash := 0.48 + 0.24*chance() + 0.12*down
		if chance() < 0.25 {
			squash = 0.70 + 0.30*chance()
		}
		// The sun comes through the boughs above in patches, seen flat along the ground.
		deep := math.Pow(max(down, 0), 0.6)
		patch := 0.5 + 0.28*math.Sin(x*0.0085+2.2*math.Sin(deep*7+1)) + 0.22*math.Sin(x*0.019-deep*13)
		bright := min(max((patch-0.34)/0.36, 0), 1)
		// Here and there the ground shows between them.
		bare := math.Sin(x*0.031+4*math.Sin(deep*9)) * math.Sin(deep*31+x*0.012)
		if bare > 0.62 && chance() < 0.72 {
			continue
		}
		petal := stillPetal{x: float32(x), y: float32(y), size: float32(size), squash: float32(squash), lit: float32(min(max(0.10+0.22*sun+0.54*bright+0.20*(chance()-0.35), 0.04), 1)),
			seed: float32(chance()), ink: petalInks[int(float64(len(petalInks))*0.999*math.Pow(chance(), 1.6))]}
		if chance() < 0.035 {
			petal.flower, petal.size, petal.squash = true, 1.7*petal.size, max(petal.squash, 0.55)
		}
		if chance() < 0.006 {
			// Something green comes up through them.
			petal.flower, petal.size, petal.ink = false, 0.9*petal.size, s.Hex("#8aa562")
		}
		petal.angle = float32((chance() - 0.5) * 2.6)
		if chance() < 0.5 {
			petal.angle += math.Pi
		}
		shade := petal
		shade.shade, shade.lit, shade.soft = true, 0.24, 0.30*petal.size
		shade.x -= 0.10 * petal.size
		shade.y += 0.14 * petal.size
		for row := range rowsTo {
			if down <= rowsTo[row] {
				rows[row] = append(rows[row], shade, petal)
				break
			}
		}
	}
	return rows
}

// drawPetalGround paints the ground under the cherry trees and the light beyond.
func drawPetalGround(p *ui.Painter) *ui.Canvas {
	// A quick look has less of everything.
	rough := float32(min(autumnFine/1.2, 1))
	far := outOfFocus(p, 0.5*rough, 36, 12, 0, func(p *ui.Painter, scale float32) {
		blossomAir().Draw(p, ui.Rect{W: autumnW * scale, H: autumnH * scale}, shader.Options{})
		// Blossoms, in clouds.
		chance := chances(101)
		var petals []stillPetal
		for range 70 {
			cx, cy, wide := autumnW*chance(), 600*math.Pow(chance(), 1.4), 40+80*chance()
			sun := math.Hypot(cx-1420, cy-100) / 1500
			lit := 1.0 - 1.0*sun + 0.5*(chance()-0.5)
			for range 11 {
				turn, out := 2*math.Pi*chance(), wide*math.Sqrt(chance())
				petals = append(petals, stillPetal{x: float32(cx + out*math.Cos(turn)), y: float32(cy + 0.8*out*math.Sin(turn)), size: float32(14 + 16*chance()), angle: float32(2 * math.Pi * chance()), squash: float32(0.6 + 0.4*chance()),
					lit: float32(min(max(lit+0.3*(chance()-0.5), 0.05), 1)), seed: float32(chance()), ink: petalInks[int(4.9*chance())], flower: true})
			}
		}
		drawPetals(p, scale, petals)
	})
	// The petals lie one over the other, each with its shadow. They come into focus little
	// by little, and go out of it again close by.
	focus := []struct {
		to           float64
		fine, radius float32
	}{{0.03, 0.5, 15}, {0.08, 0.5, 8}, {0.16, 0.75, 4}, {0.26, 0.75, 1.8}, {0.62, 0, 0}, {0.76, 0.75, 3.5}, {0.89, 0.5, 9}, {2, 0.5, 18}}
	var down []float64
	for _, band := range focus {
		down = append(down, band.to)
	}
	rows := lyingPetals(down)
	layers := make([]*ui.Canvas, len(focus))
	for row, band := range focus {
		if band.radius == 0 {
			continue
		}
		layers[row] = outOfFocus(p, band.fine*rough, band.radius, 5, 0.62, func(p *ui.Painter, scale float32) {
			if row == 0 {
				p.Fill(ui.Rect{Y: (groundAt + 6) * scale, W: autumnW * scale, H: autumnH * scale}, s.Hex("#c48a9c"), 0)
			}
			if row == 1 {
				// Between them there is earth.
				p.Fill(ui.Rect{Y: (groundAt + 26) * scale, W: autumnW * scale, H: autumnH * scale}, s.Hex("#8a5560"), 0)
			}
			drawPetals(p, scale, rows[row])
		})
	}
	// Mist lies over where the ground ends.
	mist := outOfFocus(p, 0.25*rough, 46, 0, 0.55, func(p *ui.Painter, scale float32) {
		for i := range 16 {
			p.Fill(ui.Rect{X: float32(i) * autumnW / 16 * scale, Y: (groundAt - 24) * scale, W: autumnW/16*scale + 1, H: 44 * scale}, s.Hex("#6b5068").Mix(s.Hex("#f6b9c4"), float32(i)/15).Alpha(0.5), 0)
		}
	})
	return autumnLayer(p, int(wide()), int(tall()), func(p *ui.Painter) {
		showLayer(p, far)
		light := chances(103)
		for range 60 {
			x, y, size := autumnW*light(), 540*light(), 13+24*light()*light()
			bright := (0.05 + 0.22*light()*light()) * (0.45 + 0.55*x/autumnW)
			// Its rim is a little brighter.
			for _, ring := range [...][2]float64{{1, 0.6}, {0.9, 0.5}} {
				r := size * ring[0] * autumnFine
				p.Fill(ui.Rect{X: float32(x*autumnFine - r), Y: float32(y*autumnFine - r), W: float32(2 * r), H: float32(2 * r)}, s.Hex("#ffe6ec").Alpha(float32(bright*ring[1])), float32(r))
			}
		}
		for row, layer := range layers {
			if layer == nil {
				drawPetals(p, float32(autumnFine), rows[row])
			} else {
				showLayer(p, layer)
			}
			if row == 1 {
				showLayer(p, mist)
			}
		}
	})
}
