package app

import (
	"image"
	"image/jpeg"
	"math"
	"os"
	"path/filepath"
	"sync"
	"testing"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/shader"
)

// The pictures behind the autumn leaves are painted here and kept in assets/autumn, so
// that the app only shows them: to paint one takes a computer a while, and much memory.
//
//	AUTUMN_PICTURES=assets/autumn go test -run TestPaintAutumnPictures .
func TestPaintAutumnPictures(t *testing.T) {
	to := os.Getenv("AUTUMN_PICTURES")
	if to == "" {
		t.Skip("paints the pictures only when told where to")
	}
	before := shadersRun
	shadersRun = func(*ui.Painter) bool { return true }
	t.Cleanup(func() { shadersRun = before })
	for _, view := range []struct {
		name string
		draw func(*ui.Painter) *ui.Canvas
		fine float64
	}{{"wood", drawWood, 1.2}, {"crown", drawCrown, 0.8}} {
		t.Run(view.name, func(t *testing.T) {
			// Nothing in the crown is in focus, so it needs fewer pixels.
			autumnFine = view.fine
			var picture image.Image = ui.RenderDraw(int(wide()), int(tall()), 1, func(p *ui.Painter, _ ui.Rect) {
				showLayer(p, view.draw(p))
			})
			file, err := os.Create(filepath.Join(to, view.name+".jpg"))
			if err != nil {
				t.Fatal(err)
			}
			defer file.Close()
			if err := jpeg.Encode(file, picture, &jpeg.Options{Quality: 86}); err != nil {
				t.Fatal(err)
			}
		})
	}
}

// autumnW and autumnH are the size the pictures behind the leaves are thought in.
const autumnW, autumnH = 1600, 1000

// autumnFine is how many pixels they have for each of that.
var autumnFine float64

// wide and tall are the size of the pictures in pixels.
func wide() float32 { return float32(autumnW * autumnFine) }
func tall() float32 { return float32(autumnH * autumnFine) }

// lensShader blurs a picture as a lens does what is out of focus: each point becomes a
// disc, and bright ones outshine the rest.
var lensShader = sync.OnceValue(func() *shader.Shader {
	return shader.MustCompile(`package main

var Radius float
var Bright float
// Top is where in it there is nothing above.
var Top float

func Fragment(dst vec4, pos vec2) vec4 {
	at := pos / rectSize()
	if at.y < Top {
		return vec4(0)
	}
	sum := vec4(0)
	all := 0.0
	for i := 0; i < 80; i++ {
		on := (float(i) + 0.5) / 80
		turn := float(i) * 2.39996
		c := image0Sample(clamp(at+vec2(cos(turn), sin(turn))*sqrt(on)*Radius/rectSize(), vec2(0.001), vec2(0.999)) * image0Size())
		high := max(c.r, max(c.g, c.b))
		weight := 1 + Bright*high*high*high*high*high
		sum += c * weight
		all += weight
	}
	return sum / all
}
`)
})

// outOfFocus is what draw paints, in the pictures' own measure, blurred by so much of it.
// It has fine pixels for each, and nothing above top of its height. draw may be asked to paint the same once more.
func outOfFocus(p *ui.Painter, fine, radius, bright, top float32, draw func(p *ui.Painter, scale float32)) *ui.Canvas {
	w, h := int(autumnW*fine), int(autumnH*fine)
	layer := autumnLayer(p, w, h, func(p *ui.Painter) { draw(p, fine) })
	// The second time smooths what the first left between its samples.
	for _, pass := range []struct{ radius, bright float32 }{{radius, bright}, {radius * 0.24, 0}} {
		from := layer.Bitmap()
		layer = autumnLayer(p, w, h, func(p *ui.Painter) {
			lensShader().Draw(p, ui.Rect{W: float32(w), H: float32(h)}, shader.Options{Images: [4]*ui.Bitmap{from}, Uniforms: map[string]any{"Radius": pass.radius * fine, "Bright": pass.bright, "Top": top}})
		})
	}
	return layer
}

// showLayer paints a layer over a whole picture.
func showLayer(p *ui.Painter, layer *ui.Canvas) {
	w, h := layer.Size()
	p.ImageRegion(layer.Bitmap(), ui.Rect{W: float32(w), H: float32(h)}, ui.Rect{W: wide(), H: tall()}, ui.ImageOptions{})
}

// autumnAir is the light behind all, before it is blurred. Below is 1 up into the crown.
var autumnAir = sync.OnceValue(func() *shader.Shader {
	return shader.MustCompile(`package main

var Below float
` + leafSource + `
func clouds(p vec2) float {
	return 0.5*leafNoise(p) + 0.27*leafNoise(p*2.1+7) + 0.15*leafNoise(p*4.3+19) + 0.08*leafNoise(p*8.7+31)
}

func Fragment(dst vec4, pos vec2) vec4 {
	q := pos / rectSize() * vec2(1.6, 1)
	color := vec3(0)
	leafy := clouds(q*4 + 3)
	fine := clouds(q*17 + 40)
	if Below > 0.5 {
		sun := length(q - vec2(1.08, 0.24))
		color = mix(vec3(0.86, 0.50, 0.17), vec3(0.42, 0.15, 0.08), smoothstep(0.05, 1.1, sun+0.5*(leafy-0.5)))
		color = mix(color, vec3(0.70, 0.74, 0.78), 0.75*smoothstep(0.57, 0.66, fine)*smoothstep(0.15, 0.5, sun))
		color = mix(color, vec3(0.24, 0.09, 0.06), 0.6*smoothstep(0.47, 0.36, fine))
		color = mix(color, vec3(1, 0.93, 0.70), exp(-9*sun*sun))
	} else {
		// A cool wood in the distance, and the low sun on the right.
		sun := length((q - vec2(1.42, 0.10)) * vec2(0.85, 1))
		color = mix(vec3(0.60, 0.36, 0.17), vec3(0.20, 0.21, 0.22), smoothstep(0.35, 1.35, sun+0.5*(leafy-0.5)))
		color = mix(color, vec3(0.50, 0.21, 0.08), 0.75*smoothstep(0.44, 0.62, leafy))
		color = mix(color, vec3(0.80, 0.46, 0.13), 0.65*smoothstep(0.52, 0.66, clouds(q*6+60))*smoothstep(0.78, 0.4, q.y))
		color = mix(color, vec3(0.13, 0.14, 0.11), 0.6*smoothstep(0.42, 0.72, q.y)*smoothstep(0.62, 0.40, clouds(q*vec2(5, 9)+90)))
		color = mix(color, vec3(1, 0.68, 0.26), 0.85*exp(-2.6*sun*sun))
		color = mix(color, vec3(1, 0.95, 0.76), exp(-13*sun*sun))
	}
	return vec4(clamp(color, vec3(0), vec3(1)), 1)
}
`)
})

// lightDiscs paints gaps in the leaves as a lens shows them, in the measure of a picture.
func lightDiscs(p *ui.Painter, seed, count int, place func(chance func() float64) (x, y, bright float64)) {
	chance := chances(seed)
	for range count {
		x, y, bright := place(chance)
		size := 13 + 24*chance()*chance()
		if bright <= 0 {
			continue
		}
		ink := s.Hex("#ffd9a0").Mix(s.Hex("#f7f3ea"), float32(chance()))
		if chance() < 0.45 {
			ink = s.Hex("#ff9a3c")
		}
		// Its rim is a little brighter.
		for _, ring := range []struct{ size, alpha float64 }{{1, 0.6}, {0.9, 0.5}} {
			wide := size * ring.size
			p.Fill(ui.Rect{X: float32((x - wide) * autumnFine), Y: float32((y - wide) * autumnFine), W: float32(2 * wide * autumnFine), H: float32(2 * wide * autumnFine)},
				ink.Alpha(float32(bright*ring.alpha)), float32(wide*autumnFine))
		}
	}
}

// drawCrown paints the view up into the crown, without the boughs that hang near.
func drawCrown(p *ui.Painter) *ui.Canvas {
	const sunX, sunY = 1080, 240
	hang := func(chance func() float64, x, y, size float64) stillLeaf {
		far := math.Hypot(x-sunX, y-sunY) / 1000
		ink := leafInks[int(5.9*chance())].Mix(leafInks[4], float32(max(0.7-1.3*far, 0)))
		return stillLeaf{x: float32(x), y: float32(y), size: float32(size * (0.7 + 0.6*chance())), angle: float32(2 * math.Pi * chance()), squash: float32(0.35 + 0.65*chance()),
			lit: float32(min(max(1.05-0.75*far+0.5*(chance()-0.5), 0.15), 1)), seed: float32(chance()), ink: ink}
	}
	far := outOfFocus(p, 0.5, 34, 10, 0, func(p *ui.Painter, scale float32) {
		autumnAir().Draw(p, ui.Rect{W: autumnW * scale, H: autumnH * scale}, shader.Options{Uniforms: map[string]any{"Below": float32(1)}})
		chance := chances(91)
		var leaves []stillLeaf
		for range 1500 {
			x, y := autumnW*chance(), autumnH*chance()
			if math.Hypot(x-sunX, y-sunY) > 90+260*chance() {
				leaves = append(leaves, hang(chance, x, y, 24))
			}
		}
		drawLeaves(p, scale, leaves)
	})
	// The tree itself is nearer, and less out of focus.
	return autumnLayer(p, int(wide()), int(tall()), func(p *ui.Painter) {
		showLayer(p, far)
		lightDiscs(p, 95, 60, func(chance func() float64) (float64, float64, float64) {
			return autumnW * chance(), autumnH * chance(), 0.05 + 0.20*chance()*chance()
		})
	})
}

// groundAt is how far down the picture across the wood its ground begins.
const groundAt = 735

// drawWood paints the view across the wood, without the leaves that hang near.
func drawWood(p *ui.Painter) *ui.Canvas {
	far := outOfFocus(p, 0.5, 30, 14, 0, func(p *ui.Painter, scale float32) {
		chance := chances(92)
		autumnAir().Draw(p, ui.Rect{W: autumnW * scale, H: autumnH * scale}, shader.Options{Uniforms: map[string]any{"Below": float32(0)}})
		// Trunks, the farther the paler, which the sun washes out on its side.
		for i := range 26 {
			near := float64(i) / 25
			x := autumnW * chance()
			wide := 7 + 46*near*near*near*(0.6+0.8*chance())
			sun := x / autumnW
			ink := s.Hex("#6b6a6c").Mix(s.Hex("#17191d"), float32(0.35+0.65*near)).Mix(s.Hex("#b96a2a"), float32(0.65*sun*sun))
			lean := 30 * (chance() - 0.5)
			p.StrokePolyline([][2]float32{{float32(x) * scale, float32(groundAt+10+30*near) * scale}, {float32(x+lean*0.4) * scale, 380 * scale}, {float32(x+lean) * scale, -20 * scale}}, float32(wide)*scale, ink.Alpha(float32(0.55+0.4*near)))
		}
		var leaves []stillLeaf
		for range 1100 {
			x, y := autumnW*chance(), 640*math.Pow(chance(), 1.5)
			sun := math.Hypot(x-1420, y-100) / 1500
			leaves = append(leaves, stillLeaf{x: float32(x), y: float32(y), size: float32(12 + 20*chance()), angle: float32(2 * math.Pi * chance()), squash: float32(0.4 + 0.6*chance()),
				lit: float32(min(max(1.1-1.1*sun+0.4*(chance()-0.5), 0.12), 1)), seed: float32(chance()), ink: leafInks[int(5.9*chance())]})
		}
		drawLeaves(p, scale, leaves)
	})
	// The ground, on which leaves lie one over the other, each with its shadow. It comes
	// into focus little by little, and goes out of it again close by.
	focus := []struct {
		to           float64
		fine, radius float32
	}{{0.03, 0.5, 15}, {0.08, 0.5, 9}, {0.16, 0.75, 5}, {0.26, 0.75, 2.2}, {0.60, 0, 0}, {0.74, 0.75, 3.5}, {0.88, 0.5, 9}, {2, 0.5, 18}}
	chance := chances(97)
	rows := make([][]stillLeaf, len(focus))
	const lie = 2300
	for i := range lie {
		down := math.Pow((float64(i)+chance())/lie, 1.75)
		x, y := -60+(autumnW+120)*chance(), groundAt+2+(autumnH-groundAt+45)*down
		size := (7 + 92*math.Pow(down, 0.85)) * (0.55 + 0.75*chance())
		sun := x / autumnW
		// Most lie flat, and some stand on their edge or lean on others.
		squash := 0.26 + 0.26*chance() + 0.15*down
		if chance() < 0.25 {
			squash = 0.6 + 0.35*chance()
		}
		ink := leafInks[int(float64(len(leafInks)-1)*math.Pow(chance(), 1.05)+0.4)]
		leaf := stillLeaf{x: float32(x), y: float32(y), size: float32(size), squash: float32(squash), lit: float32(min(max(0.20+0.40*sun+0.62*chance()*chance(), 0.12), 0.95)),
			seed: float32(chance()), ink: ink, beech: chance() < 0.28}
		// It is seen from low above the ground, so it is flat across and not along itself.
		leaf.angle = float32((chance() - 0.5) * 1.2)
		if chance() < 0.5 {
			leaf.angle += math.Pi
		}
		shade := leaf
		shade.shade, shade.lit, shade.soft = true, 0.75, float32(size*0.12)
		shade.x -= float32(size * 0.10)
		shade.y += float32(size * 0.12)
		for row := range focus {
			if down <= focus[row].to {
				rows[row] = append(rows[row], shade, leaf)
				break
			}
		}
	}
	layers := make([]*ui.Canvas, len(focus))
	for row, band := range focus {
		if band.radius == 0 {
			continue
		}
		layers[row] = outOfFocus(p, band.fine, band.radius, 5, 0.62, func(p *ui.Painter, scale float32) {
			if row == 0 {
				p.Fill(ui.Rect{Y: (groundAt + 6) * scale, W: autumnW * scale, H: autumnH * scale}, s.Hex("#6e3216"), 0)
			}
			if row == 1 {
				// Farther down the leaves lie deep, and it is dark between them.
				p.Fill(ui.Rect{Y: (groundAt + 26) * scale, W: autumnW * scale, H: autumnH * scale}, s.Hex("#2c120b"), 0)
			}
			drawLeaves(p, scale, rows[row])
		})
	}
	// Mist lies over where the ground meets the wood.
	mist := outOfFocus(p, 0.25, 46, 0, 0.55, func(p *ui.Painter, scale float32) {
		for i := range 16 {
			sun := float32(i) / 15
			p.Fill(ui.Rect{X: float32(i) * autumnW / 16 * scale, Y: (groundAt - 24) * scale, W: autumnW/16*scale + 1, H: 44 * scale}, s.Hex("#6d5a4c").Mix(s.Hex("#f0a860"), sun).Alpha(0.5), 0)
		}
	})
	return autumnLayer(p, int(wide()), int(tall()), func(p *ui.Painter) {
		showLayer(p, far)
		lightDiscs(p, 96, 60, func(chance func() float64) (float64, float64, float64) {
			x, y := autumnW*chance(), 520*chance()
			return x, y, (0.05 + 0.22*chance()*chance()) * (0.45 + 0.55*x/autumnW)
		})
		for row, layer := range layers {
			if layer == nil {
				drawLeaves(p, float32(autumnFine), rows[row])
			} else {
				showLayer(p, layer)
			}
			if row == 1 {
				showLayer(p, mist)
			}
		}
	})
}
