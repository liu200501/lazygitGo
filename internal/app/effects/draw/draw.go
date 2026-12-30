// Package draw is what the app's own drawn effects draw with. It has the names that an
// effect in the dialog for background effects gets by import "draw", so that the code of
// one works in both places.
package draw

import (
	"strings"

	"github.com/egoist/mygo/style"
)

// Point is x and y, from the top left corner.
type Point = [2]float64

type Rect struct{ X, Y, W, H float64 }

// Color is a color of an opacity, from 0 to 255 each.
type Color struct{ R, G, B, A uint8 }

// Hex reads a color as "#ffc35a" or, with its opacity, "#ffc35a80".
func Hex(code string) Color {
	c := style.Hex(code)
	return Color{c.R, c.G, c.B, c.A}
}

// RGBA is a color of an opacity from 0 to 1.
func RGBA(r, g, b uint8, alpha float64) Color { return Color{r, g, b, 255}.Alpha(alpha) }

// Alpha is the color with its opacity multiplied by a.
func (c Color) Alpha(a float64) Color {
	color := style.RGB(c.R, c.G, c.B)
	color.A = c.A
	c.A = color.Alpha(float32(a)).A
	return c
}

// Mix is the color t of the way to another.
func (c Color) Mix(o Color, t float64) Color {
	t = max(0, min(t, 1))
	part := func(a, b uint8) uint8 { return uint8(float64(a) + (float64(b)-float64(a))*t + 0.5) }
	return Color{part(c.R, o.R), part(c.G, o.G), part(c.B, o.B), part(c.A, o.A)}
}

// Stop is a color of a gradient, at a place from 0 to 1.
type Stop struct {
	Color Color
	At    float64
}

// Sink takes what an effect draws.
type Sink interface {
	Fill(points []Point, color Color)
	FillDown(points []Point, stops []Stop)
	Box(at Rect, radius float64, color Color)
	Glow(at Rect, radius float64, stops []Stop)
	Segment(a, b Point, width float64, color Color)
	Draw(p *Picture, from, to Rect, alpha float64, flip bool)
	Shade(code string, at Rect, values map[string][]float64, pictures []*Picture)
	ShadeMany(code string, at []Rect, data []float64, stride int, values map[string][]float64, pictures []*Picture)
}

// Canvas is the window, or a Picture that is painted. What its fields are is told in the
// prompt for a drawn effect.
type Canvas struct {
	W, H               float64
	Time, Amount       float64
	Seed               int
	Dark, GPU, Resting bool
	Accent             Color
	To                 Sink
}

func (c *Canvas) Fill(points []Point, color Color) { c.To.Fill(points, color) }

func (c *Canvas) FillDown(points []Point, stops ...Stop) { c.To.FillDown(points, stops) }

func (c *Canvas) Box(at Rect, radius float64, color Color) { c.To.Box(at, radius, color) }

func (c *Canvas) Circle(x, y, radius float64, color Color) {
	c.Box(Rect{x - radius, y - radius, 2 * radius, 2 * radius}, radius, color)
}

func (c *Canvas) Glow(at Rect, radius float64, stops ...Stop) { c.To.Glow(at, radius, stops) }

func (c *Canvas) Line(width float64, color Color, points ...Point) {
	for i := 1; i < len(points); i++ {
		a, b := points[i-1], points[i]
		if a != b {
			c.To.Segment(a, b, width, color)
		}
		if i > 1 && width > 1.5 {
			c.Circle(a[0], a[1], width/2, color)
		}
	}
}

// Picture is painted once, and again when the theme changes.
type Picture struct {
	W, H  int
	Paint func(c *Canvas)
}

func NewPicture(w, h int, paint func(c *Canvas)) *Picture { return &Picture{w, h, paint} }

func (c *Canvas) Draw(p *Picture, from, to Rect, alpha float64, flip bool) {
	c.To.Draw(p, from, to, alpha, flip)
}

func (c *Canvas) Shade(code string, at Rect, values map[string][]float64, pictures ...*Picture) {
	c.To.Shade(code, at, values, pictures)
}

func (c *Canvas) ShadeMany(code string, at []Rect, data []float64, stride int, values map[string][]float64, pictures ...*Picture) {
	c.To.ShadeMany(code, at, data, stride, values, pictures)
}

// Alone is the code of an effect of the app as it stands in the dialog: there it is a
// program of its own.
func Alone(source, name string) string {
	return strings.NewReplacer("\r\n", "\n", "\npackage "+name, "\npackage main",
		`"github.com/FleetingEcho/lazygitGo/internal/app/effects/draw"`, `"draw"`).Replace(source)
}
