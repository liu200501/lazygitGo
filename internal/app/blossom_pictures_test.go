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
