package app

import (
	"go/ast"
	"go/token"
	"math"
	"sync"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/shader"
)

// The part of an effect that does not move. An effect may have a function Still
// beside its Effect, which is drawn once and kept, and what Effect draws goes over
// it. So a landscape full of things can be sharp: only what moves is worked out
// for every picture.

const (
	// effectStillFunc is the name of the function.
	effectStillFunc = "Still"
	// stillSittings is how many pictures the drawing of it may be spread over, each
	// with as much work as a picture of a moving effect.
	stillSittings = 80
	// stillLeastTile is the smallest side of a piece of it, in pixels.
	stillLeastTile = 8
)

// stillEntry makes the shader of the function, which draws the piece of the window
// that StillPiece says: its corner and its size, in logical pixels.
const stillEntry = `
var StillPiece vec4

func Fragment(dst vec4, pos vec2) vec4 {
	c := Still(StillPiece.xy + pos*StillPiece.zw/rectSize())
	a := clamp(c.a, 0, 1)
	return vec4(clamp(c.r, 0, 1)*a, clamp(c.g, 0, 1)*a, clamp(c.b, 0, 1)*a, a)
}
`

// usesTime returns where a function, or one it calls, reads Time.
func (m *effectMeter) usesTime(name string, seen map[string]bool) token.Pos {
	decl := m.funcs[name]
	if decl == nil || decl.Body == nil || seen[name] {
		return token.NoPos
	}
	seen[name] = true
	found := token.NoPos
	ast.Inspect(decl.Body, func(n ast.Node) bool {
		if found.IsValid() || m.late() {
			return false
		}
		switch n := n.(type) {
		case *ast.Ident:
			if n.Name == "Time" {
				found = n.Pos()
			}
		case *ast.CallExpr:
			if called, ok := ast.Unparen(n.Fun).(*ast.Ident); ok {
				found = m.usesTime(called.Name, seen)
			}
		}
		return !found.IsValid()
	})
	return found
}

// effectStill is that part of an effect, and what is drawn of it.
type effectStill struct {
	shader *shader.Shader
	cost   int
	// shown is what the pictures are of, at the painter's scale and on a GPU or not.
	shown       effectMoment
	scale       float32
	accelerated bool
	// quick is a soft picture that is there at once, and sharp the one that takes
	// its place as soon as all of its pieces are drawn.
	quick, sharp *ui.Canvas
	pieces       []*ui.Canvas
	side         int
	// sat is the picture in which the last piece was drawn.
	sat time.Time
}

// canvasSize is the size of the finished picture in pixels, 0 for none.
func (g *effectStill) canvasSize(w, h, scale float32, gpu bool) (int, int) {
	return effectCanvasSize(float64(g.cost)/stillSittings, w, h, scale, gpu)
}

// draw draws a piece of it on a canvas of its own.
func (g *effectStill) draw(p *ui.Painter, w, h int, piece [4]float32, fault *string) *ui.Canvas {
	canvas := ui.NewCanvas(w, h)
	now := g.shown
	canvas.Draw(p, safeCanvas(func(cp *ui.Painter) {
		defer keepEffectFault(fault)
		g.shader.Draw(cp, ui.Rect{W: float32(w), H: float32(h)}, shader.Options{Uniforms: now.uniforms(map[string]any{"StillPiece": piece[:]})})
	}))
	return canvas
}

// bitmap is the picture for this moment, nil when there is none. It draws a piece
// more of the sharp one in each frame, and asks for the next frame until it is done.
func (g *effectStill) bitmap(p *ui.Painter, now effectMoment, fault *string) *ui.Bitmap {
	now.seconds = 0
	w, h := now.size.W, now.size.H
	if g.quick == nil || g.shown != now || g.scale != p.Scale() || g.accelerated != p.Accelerated() {
		*g = effectStill{shader: g.shader, cost: g.cost, shown: now, scale: p.Scale(), accelerated: p.Accelerated()}
		wide, tall := effectCanvasSize(float64(g.cost), w, h, g.scale, g.accelerated)
		if wide == 0 {
			return nil
		}
		g.quick, g.sat = g.draw(p, wide, tall, [4]float32{0, 0, w, h}, fault), p.Now()
		work := effectWork
		if !g.accelerated {
			work = effectWorkCPU
		}
		g.side = max(int(math.Sqrt(work/float64(g.cost))), stillLeastTile)
	}
	if g.sharp != nil {
		return g.sharp.Bitmap()
	}
	wide, tall := g.canvasSize(w, h, g.scale, g.accelerated)
	if had, high := g.quick.Size(); had >= wide && high >= tall {
		return g.quick.Bitmap()
	}
	p.AnimationFrameRate(backdropRate)
	if p.Now().Equal(g.sat) {
		return g.quick.Bitmap() // the window's panels paint it too, in the same frame
	}
	g.sat = p.Now()
	columns, rows := (wide+g.side-1)/g.side, (tall+g.side-1)/g.side
	corner := func(n int) (x, y int) { return n % columns * g.side, n / columns * g.side }
	if n := len(g.pieces); n < columns*rows {
		x, y := corner(n)
		pw, ph := min(g.side, wide-x), min(g.side, tall-y)
		across, down := w/float32(wide), h/float32(tall)
		g.pieces = append(g.pieces, g.draw(p, pw, ph, [4]float32{float32(x) * across, float32(y) * down, float32(pw) * across, float32(ph) * down}, fault))
		return g.quick.Bitmap()
	}
	g.sharp = ui.NewCanvas(wide, tall)
	pieces := g.pieces
	g.sharp.Draw(p, safeCanvas(func(cp *ui.Painter) {
		for n, piece := range pieces {
			x, y := corner(n)
			pw, ph := piece.Size()
			at := ui.Rect{W: float32(pw), H: float32(ph)}
			cp.ImageRegion(piece.Bitmap(), at, ui.Rect{X: float32(x), Y: float32(y), W: at.W, H: at.H}, ui.ImageOptions{})
		}
	}))
	g.quick, g.pieces = g.sharp, nil
	return g.sharp.Bitmap()
}

// stillShow lays what moves over what does not, with the grain of auroraShow.
var stillShow = sync.OnceValue(func() *shader.Shader {
	return shader.MustCompile(`package main

var Strength float

func Fragment(dst vec4, pos vec2) vec4 {
	at := pos / rectSize()
	c := image1Sample(at * image1Size())
	c += image0Sample(at*image0Size()) * (1 - c.a)
	grain := (fract(sin(dot(dst.xy, vec2(12.9898, 78.233)))*43758.5453) - 0.5) / 200
	return clamp(c*Strength+grain*min(c.a*12, 1), 0, 1)
}
`)
})

// showOverStill shows an effect that has both parts.
func (e *effectProgram) showOverStill(p *ui.Painter, sheet ui.Rect, still, moving *ui.Bitmap, strength float32) {
	if p.Accelerated() {
		stillShow().Draw(p, sheet, shader.Options{Images: [4]*ui.Bitmap{still, moving}, Uniforms: map[string]any{"Strength": strength}})
		return
	}
	w, h := max(int(math.Ceil(float64(sheet.W*p.Scale()))), 1), max(int(math.Ceil(float64(sheet.H*p.Scale()))), 1)
	if e.both != nil {
		if had, tall := e.both.Size(); had != w || tall != h {
			e.both = nil
		}
	}
	whole := ui.Rect{W: float32(w), H: float32(h)}
	if parts := [2]*ui.Bitmap{still, moving}; e.both == nil || e.bothOf != parts || e.bothAt != e.shown {
		if e.both == nil {
			e.both = ui.NewCanvas(w, h)
		}
		e.bothOf, e.bothAt = parts, e.shown
		e.both.Draw(p, safeCanvas(func(cp *ui.Painter) {
			for _, part := range parts {
				pw, ph := part.Size()
				cp.ImageRegion(part, ui.Rect{W: float32(pw), H: float32(ph)}, whole, ui.ImageOptions{})
			}
		}))
	}
	p.ImageRegion(e.both.Bitmap(), whole, sheet, ui.ImageOptions{Tint: s.RGBA(255, 255, 255, strength)})
}
