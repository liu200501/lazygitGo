package app

import (
	"math"
	"sync"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/shader"
)

// Behind the stars that move lies the night sky, in dark themes: a great many small
// stars, closer together in some places than in others. It is too far off to move, so it is painted once for a window
// and only shown from then on, which costs next to nothing.

// deepSky is that sky, and the size it was painted for.
var deepSky struct {
	canvas *ui.Canvas
	w, h   int
	scale  float32
}

// deepSkyStep is what the size is rounded up to, in pixels, so that it is not painted
// anew for every step a window is resized by.
const deepSkyStep = 256

var deepSkyShader = sync.OnceValue(func() *shader.Shader {
	return shader.MustCompile(`package main

var Seconds float
var Scale float
` + skyNoise + skyStarry + `
func Fragment(dst vec4, pos vec2) vec4 {
	size := rectSize()
	u := vec2((pos.x-size.x*0.5)/size.y, pos.y/size.y)
	// Space is black, with no air to color it.
	c := vec3(0.012, 0.013, 0.017)
	tall := size.y / Scale
	many := noise(u*2.6+5)*0.65 + noise(turn(u)*6.5+19)*0.35
	many = smoothstep(0.25, 0.80, many)
	c += starsIn(u, 26, 0.06+0.10*many, 0.9, tall) * 0.85
	c += starsIn(turn(u)+9, 64, 0.03+0.20*many, 0.25, tall) * 0.75
	c += starsIn(turn(turn(u))+3, 130, 0.02+0.22*many, 0.12, tall) * 0.75
	c += (hash(pos) + hash(pos.yx+vec2(311, 173)) - 1) / 200
	return vec4(clamp(c, 0, 1), 1)
}
`)
})

// deepSkyShow shows it, pixel for pixel.
var deepSkyShow = sync.OnceValue(func() *shader.Shader {
	return shader.MustCompile(`package main

var Strength float
var Dim float

func Fragment(dst vec4, pos vec2) vec4 {
	return vec4(image0Sample(pos/rectSize()*image0Size()).rgb*Dim, 1) * Strength
}
`)
})

// drawDeepSky paints the part of the night sky that falls inside r.
func drawDeepSky(p *ui.Painter, r ui.Rect, now spaceMoment) {
	strength, dim := float32(1), float32(1)
	if r != now.sheet {
		// Text lies on a panel.
		strength, dim = skySolid, skyDimmed+0.1
	}
	if now.seconds > 0 {
		strength *= float32(easeIn(now.seconds / sceneComesUp))
	}
	clipPaint(p, r, panelRadius(p, r, now.sheet), func() {
		if !shadersRun(p) {
			p.Fill(r, s.Hex("#030304").Alpha(strength), 0)
			return
		}
		held, scale := &deepSky, p.Scale()
		round := func(v float32) int { return int(math.Ceil(float64(v*scale)/deepSkyStep)) * deepSkyStep }
		w, h := round(now.sheet.W), round(now.sheet.H)
		if held.canvas == nil || held.w != w || held.h != h || held.scale != scale {
			held.w, held.h, held.scale = w, h, scale
			held.canvas = ui.NewCanvas(w, h)
			held.canvas.Draw(p, safeCanvas(func(cp *ui.Painter) {
				deepSkyShader().Draw(cp, ui.Rect{W: float32(w), H: float32(h)}, shader.Options{Uniforms: map[string]any{"Seconds": float32(0), "Scale": scale}})
			}))
		}
		deepSkyShow().Draw(p, ui.Rect{X: now.sheet.X, Y: now.sheet.Y, W: float32(w) / scale, H: float32(h) / scale},
			shader.Options{Images: [4]*ui.Bitmap{held.canvas.Bitmap()}, Uniforms: map[string]any{"Strength": strength, "Dim": dim}})
	})
}
