package app

// effectDrawing is the example in the prompt for a drawn effect.
const effectDrawing = `package main

import (
	"draw"
	"math"
)

// noise is a fixed number from 0 to 1 for each pair.
func noise(a, b int) float64 {
	v := uint64(a)*0x9e3779b97f4a7c15 ^ uint64(b)*0xbf58476d1ce4e5b9
	v ^= v >> 31
	v *= 0x94d049bb133111eb
	v ^= v >> 29
	return float64(v>>11) / (1 << 53)
}

// The scene is 1600 by 900 units large, and covers the window.
const wide, high, fine = 1600.0, 900.0, 1.5

type inks struct{ far, near, grass, wall, dark, light draw.Color }

func inksOf(c *draw.Canvas) inks {
	if c.Dark {
		return inks{draw.Hex("#2b3a52"), draw.Hex("#1c2738"), draw.Hex("#141c28"), draw.Hex("#8d8674"), draw.Hex("#0b1018"), draw.Hex("#ffc861")}
	}
	return inks{draw.Hex("#a9bccb"), draw.Hex("#7f9a93"), draw.Hex("#5d7a5c"), draw.Hex("#e6dcc3"), draw.Hex("#3b3a33"), draw.Hex("#c9762c")}
}

// hill is how high the ground of a range is at x.
func hill(x float64, range1 int) float64 {
	k := float64(range1)
	return 430 + 130*k - (70-12*k)*math.Sin(x/(260+60*k)+2.1*k) - 26*math.Sin(x/97+5*k)
}

// The ground never moves, so it is painted once.
var ground = draw.NewPicture(wide*fine, high*fine, func(c *draw.Canvas) {
	ink := inksOf(c)
	at := func(x, y float64) draw.Point { return draw.Point{x * fine, y * fine} }
	for i, color := range []draw.Color{ink.far, ink.near, ink.grass} {
		shape := []draw.Point{at(wide, high), at(0, high)}
		for x := 0.0; x <= wide; x += 8 {
			shape = append(shape, at(x, hill(x, i)))
		}
		c.FillDown(shape, draw.Stop{color, 0}, draw.Stop{color.Alpha(0.75), 1})
		for n := range 30 * i {
			x, size := wide*noise(n, i), 10+14*noise(n, i+10)
			y := hill(x, i) + 60*noise(n, i+20)
			c.Fill([]draw.Point{at(x-size*0.5, y), at(x, y-size*2.2), at(x+size*0.5, y)}, color.Mix(ink.dark, 0.35))
		}
	}
	// The mill, without its sails.
	x, y := 1130.0, hill(1130, 2)+14
	c.Fill([]draw.Point{at(x-34, y), at(x-22, y-120), at(x+22, y-120), at(x+34, y)}, ink.wall)
	c.Fill([]draw.Point{at(x+8, y), at(x+8, y-120), at(x+22, y-120), at(x+34, y)}, ink.dark.Alpha(0.18))
	c.Fill([]draw.Point{at(x-28, y-118), at(x, y-156), at(x+28, y-118)}, ink.dark)
})

func Effect(c *draw.Canvas) {
	ink := inksOf(c)
	k := max(c.W/wide, c.H/high)
	left, top := (c.W-wide*k)/2, (c.H-high*k)/2
	at := func(x, y float64) draw.Point { return draw.Point{left + x*k, top + y*k} }

	moon := at(420, 170)
	c.Glow(draw.Rect{moon[0] - 200*k, moon[1] - 200*k, 400 * k, 400 * k}, 200*k, draw.Stop{ink.light.Alpha(0.35), 0}, draw.Stop{ink.light.Alpha(0), 0.7})
	c.Circle(moon[0], moon[1], 34*k, ink.light.Alpha(0.9))
	c.Draw(ground, draw.Rect{0, 0, wide * fine, high * fine}, draw.Rect{left, top, wide * k, high * k}, 1, false)

	// The sails turn once in twenty seconds.
	x, y := 1130.0, hill(1130, 2)-112
	for i := range 4 {
		sin, cos := math.Sincos(2*math.Pi*c.Time/20 + math.Pi/2*float64(i))
		arm := func(along, off float64) draw.Point { return at(x+cos*along-sin*off, y+sin*along+cos*off) }
		c.Line(3*k, ink.dark, arm(0, 0), arm(108, 0))
		c.Fill([]draw.Point{arm(24, 2), arm(106, 2), arm(106, 20), arm(24, 16)}, ink.wall.Alpha(0.85))
	}
	// A lamp in the window, which breathes.
	lamp := at(x, y+52)
	c.Glow(draw.Rect{lamp[0] - 40*k, lamp[1] - 40*k, 80 * k, 80 * k}, 40*k, draw.Stop{ink.light.Alpha(0.5 + 0.1*math.Sin(c.Time)), 0}, draw.Stop{ink.light.Alpha(0), 0.7})
	c.Box(draw.Rect{lamp[0] - 4*k, lamp[1] - 6*k, 8 * k, 12 * k}, 1.5*k, ink.light)

	// Birds cross the sky, each at a pace of its own.
	for i := range int(7*c.Amount + 0.5) {
		gone := math.Mod(c.Time*(14+6*noise(i, 1))+2400*noise(i, 2), 1900) - 150
		bx, by := gone, 150+190*noise(i, 3)+14*math.Sin(c.Time*0.3+float64(i))
		beat := 5 * math.Sin(c.Time*5+float64(i)*2)
		c.Line(2*k, ink.dark.Alpha(0.7), at(bx-13, by-beat), at(bx, by), at(bx+13, by-beat))
	}
}
`

// effectDrawPrompt is what an assistant is asked for a drawn effect.
func effectDrawPrompt() string {
	return `Write an animated background effect for a desktop app. The effect I want is described at the very end.

It is one Go file that draws with shapes and pictures. The app runs it itself, in a sandbox. Answer with one code block that holds the whole file and nothing else.

Entry point:
- package main, and import "draw". That import is what tells the app that this is a drawing.
- func Effect(c *draw.Canvas) draws one picture. It is called for each, and works out where everything is from c.Time alone, so that any moment can be drawn.
- const Rate = 20 is optional: how many pictures show in a second, from 5 to 30.
- What never moves is painted once, on a picture that a variable outside of all functions holds: var ground = draw.NewPicture(w, h, func(c *draw.Canvas) { ... }). So are figures that show in many places: paint the steps of their walk side by side, and show one with c.Draw. A picture is painted again when the theme changes, and must not depend on c.Time.

This is all there is of the package draw:

` + "```go\n" + scriptDraw + "```" + `

The language:
- It is Go, with structs, methods, closures, slices, maps, constants and generics. There is no goroutine, channel, defer, interface, type switch, goto, fallthrough or fmt.
- Other packages: math, slices (Clone, Reverse, Index, Contains, IndexFunc, ContainsFunc, Insert, DeleteFunc, Min, Max, Sort, SortFunc, SortStableFunc, BinarySearch), cmp (Compare, Less, Or) and sync (OnceValue). Nothing else can be imported.
- Every variable and import is used, and ints and floats are not mixed without a conversion.
- There is no random number: use a function like noise below, and c.Seed for what should differ each time the app runs.

Shaders are only for light, water, mist and grain that shapes cannot do. c.Shade takes Kage code as a constant string, with package main and func Fragment(dst vec4, pos vec2) vec4, which returns a color multiplied by its alpha. Drawn by Effect it needs var Strength float, by which it multiplies its result. rectSize() is the size of the rectangle. They run in Effect only where c.GPU is set.

It should look like the work of an illustrator:
- One scene with a clear subject, a place, a light and a time of day. Text is read on top of it, so leave most of it calm.
- Depth: far things are small, pale and slow, near ones larger, darker and faster.
- Few colors that belong together, one set for c.Dark and one for a light window.
- Things have the real shape of what they are, and people and animals walk step by step.
- Everything moves slowly, at speeds of its own. Nothing jumps, appears or is gone at once: it comes from outside of the window, or fades.
- No flashing, ever: nothing goes bright and dark again within a second.

Limits, for each picture of the window:
- About a million steps of the program and 16 MB, 20,000 shapes with 200,000 points, and shaders of 400 steps for each pixel.
- Shapes larger than a quarter of the window belong on a picture. If a few have to move, draw them one after the other, with no Box, Circle, Glow or Draw between them.
- At most 8 pictures of at most 4096 pixels each way, and 12 million pixels in all.
- Windows are from 600 to 4000 pixels wide. Lay the scene out in units of its own, and scale it to cover the window as the example does.
- c.Amount, from 0.25 to 3, changes how many things there are.

An example of how it is done. Do not copy the scene unless it is the one I want.

` + "```go\n" + effectDrawing + "```\n\nThe effect I want: "
}
