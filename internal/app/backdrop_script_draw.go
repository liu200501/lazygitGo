package app

import (
	"math"
	"slices"
	"unsafe"

	"github.com/FleetingEcho/lazygitGo/internal/app/effects/draw"
	"github.com/FleetingEcho/lazygitGo/internal/script"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/shader"
)

// What the code of a drawn effect may call. It never reaches the window: each of
// these only notes what is to be drawn, and the app draws it afterwards.

// scriptDraw is the package the code imports. Its functions without a body are
// scriptNatives.
const scriptDraw = `package draw

// Point is x and y, from the top left corner.
type Point = [2]float64

type Rect struct{ X, Y, W, H float64 }

// Color is a color of an opacity, from 0 to 255 each.
type Color struct{ R, G, B, A uint8 }

// Hex reads a color as "#ffc35a" or, with its opacity, "#ffc35a80".
func Hex(code string) Color

// RGBA is a color of an opacity from 0 to 1.
func RGBA(r, g, b uint8, alpha float64) Color { return Color{r, g, b, 255}.Alpha(alpha) }

// Alpha is the color with its opacity multiplied by a.
func (c Color) Alpha(a float64) Color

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

// Canvas is the window, or a Picture that is painted.
type Canvas struct {
	// W and H are its size.
	W, H float64
	// Time is in seconds, at the speed the user chose, and Amount how much the user
	// wants of everything, 1 as a rule.
	Time, Amount float64
	// Seed is another number each time the app runs.
	Seed int
	// Dark is set in a dark theme, GPU where shaders run, and Resting for the one
	// picture that shows where the user wants nothing to move.
	Dark, GPU, Resting bool
	// Accent is the theme's color.
	Accent Color
	id     int
}

// Fill fills the shape that points go around.
func (c *Canvas) Fill(points []Point, color Color)

// FillDown fills a shape with colors from its top to its foot.
func (c *Canvas) FillDown(points []Point, stops ...Stop)

// Box fills a rectangle, its corners rounded by radius.
func (c *Canvas) Box(at Rect, radius float64, color Color)

// Circle fills a circle about x and y.
func (c *Canvas) Circle(x, y, radius float64, color Color) {
	c.Box(Rect{x - radius, y - radius, 2 * radius, 2 * radius}, radius, color)
}

// Glow fills a rectangle with colors from its middle outwards, up to its farthest corner.
func (c *Canvas) Glow(at Rect, radius float64, stops ...Stop)

// Line draws a line from point to point, width wide.
func (c *Canvas) Line(width float64, color Color, points ...Point) {
	for i := 1; i < len(points); i++ {
		a, b := points[i-1], points[i]
		x, y := b[0]-a[0], b[1]-a[1]
		if long := (x*x + y*y); long > 0 {
			c.segment(a, b, width, color)
		}
		if i > 1 && width > 1.5 {
			c.Circle(a[0], a[1], width/2, color)
		}
	}
}

func (c *Canvas) segment(a, b Point, width float64, color Color)

// Picture is painted once, and again when the theme changes. It is for what does
// not move, and for figures that are drawn in many places.
type Picture struct {
	W, H int
	id   int
}

// NewPicture makes one, for a variable outside of all functions.
func NewPicture(w, h int, paint func(c *Canvas)) *Picture

// Draw shows the part from of a picture in the rectangle to, at an opacity from 0 to
// 1, turned around from left to right with flip.
func (c *Canvas) Draw(p *Picture, from, to Rect, alpha float64, flip bool)

// Shade fills a rectangle with a shader: code is a constant, whose Fragment gets the
// position within it. values are its variables, and pictures its image0 to image3.
func (c *Canvas) Shade(code string, at Rect, values map[string][]float64, pictures ...*Picture)

// ShadeMany fills many at once, each with stride numbers of data, which the shader
// reads with instanceData.
func (c *Canvas) ShadeMany(code string, at []Rect, data []float64, stride int, values map[string][]float64, pictures ...*Picture)
`

// scriptMath is the package math of an effect.
const scriptMath = `package math

const (
	Pi      = 3.14159265358979323846264338327950288419716939937510582097494459
	E       = 2.71828182845904523536028747135266249775724709369995957496696763
	Sqrt2   = 1.41421356237309504880168872420969807856967187537694807317667974
	MaxInt  = 1<<63 - 1
	MinInt  = -1 << 63
	MaxFloat64 = 0x1p1023 * (1 + (1 - 0x1p-52))
)

func Sin(x float64) float64
func Cos(x float64) float64
func Tan(x float64) float64
func Asin(x float64) float64
func Acos(x float64) float64
func Atan(x float64) float64
func Atan2(y, x float64) float64
func Sinh(x float64) float64
func Cosh(x float64) float64
func Tanh(x float64) float64
func Sqrt(x float64) float64
func Cbrt(x float64) float64
func Hypot(x, y float64) float64
func Pow(x, y float64) float64
func Exp(x float64) float64
func Log(x float64) float64
func Log2(x float64) float64
func Log10(x float64) float64
func Abs(x float64) float64
func Floor(x float64) float64
func Ceil(x float64) float64
func Round(x float64) float64
func Trunc(x float64) float64
func Mod(x, y float64) float64
func Min(x, y float64) float64
func Max(x, y float64) float64
func Copysign(x, sign float64) float64
func Sincos(x float64) (sin, cos float64)
func Modf(x float64) (whole, part float64) { whole = Trunc(x); return whole, x - whole }
func Inf(sign int) float64 { x := MaxFloat64 * 1.0; x *= 10; if sign < 0 { return -x }; return x }
func IsNaN(x float64) bool { return x != x }
func IsInf(x float64, sign int) bool { return sign >= 0 && x > MaxFloat64 || sign <= 0 && x < -MaxFloat64 }
`

const scriptCmp = `package cmp

type Ordered interface {
	~int | ~int8 | ~int16 | ~int32 | ~int64 | ~uint | ~uint8 | ~uint16 | ~uint32 | ~uint64 | ~uintptr | ~float32 | ~float64 | ~string
}

func Compare[T Ordered](x, y T) int {
	nx, ny := x != x, y != y
	if nx {
		if ny { return 0 }
		return -1
	}
	if ny { return 1 }
	if x < y { return -1 }
	if x > y { return 1 }
	return 0
}

func Less[T Ordered](x, y T) bool { return (x != x && y == y) || x < y }

func Or[T comparable](values ...T) T {
	var zero T
	for _, v := range values {
		if v != zero { return v }
	}
	return zero
}
`

const scriptSync = `package sync

func OnceValue[T any](f func() T) func() T {
	var done bool
	var value T
	return func() T {
		if !done { value, done = f(), true }
		return value
	}
}
`

const scriptSlices = `package slices

import "cmp"

func Clone[S ~[]E, E any](s S) S {
	if s == nil { return nil }
	return append(make(S, 0, len(s)), s...)
}

func Reverse[S ~[]E, E any](s S) {
	for i, j := 0, len(s)-1; i < j; i, j = i+1, j-1 { s[i], s[j] = s[j], s[i] }
}

func IndexFunc[S ~[]E, E any](s S, f func(E) bool) int {
	for i := range s { if f(s[i]) { return i } }
	return -1
}

func ContainsFunc[S ~[]E, E any](s S, f func(E) bool) bool { return IndexFunc(s, f) >= 0 }

func Index[S ~[]E, E comparable](s S, v E) int {
	for i := range s { if s[i] == v { return i } }
	return -1
}

func Contains[S ~[]E, E comparable](s S, v E) bool { return Index(s, v) >= 0 }

func DeleteFunc[S ~[]E, E any](s S, del func(E) bool) S {
	n := 0
	for i := range s { if !del(s[i]) { s[n] = s[i]; n++ } }
	clear(s[n:])
	return s[:n]
}

func Insert[S ~[]E, E any](s S, i int, v ...E) S {
	tail := Clone(s[i:])
	return append(append(s[:i], v...), tail...)
}

func Min[S ~[]E, E cmp.Ordered](s S) E {
	m := s[0]
	for _, v := range s[1:] { m = min(m, v) }
	return m
}

func Max[S ~[]E, E cmp.Ordered](s S) E {
	m := s[0]
	for _, v := range s[1:] { m = max(m, v) }
	return m
}

func Sort[S ~[]E, E cmp.Ordered](s S) { SortStableFunc(s, func(a, b E) int { return cmp.Compare(a, b) }) }

func SortFunc[S ~[]E, E any](s S, compare func(a, b E) int) { SortStableFunc(s, compare) }

// SortStableFunc merges runs, first of few and then of ever more.
func SortStableFunc[S ~[]E, E any](s S, compare func(a, b E) int) {
	n := len(s)
	const run = 8
	for low := 0; low < n; low += run {
		for i := low + 1; i < min(low+run, n); i++ {
			for j := i; j > low && compare(s[j], s[j-1]) < 0; j-- { s[j], s[j-1] = s[j-1], s[j] }
		}
	}
	if n <= run { return }
	from, to := s, make(S, n)
	for size := run; size < n; size *= 2 {
		for low := 0; low < n; low += 2 * size {
			mid, high := min(low+size, n), min(low+2*size, n)
			i, j := low, mid
			for k := low; k < high; k++ {
				if i < mid && (j >= high || compare(from[j], from[i]) >= 0) { to[k] = from[i]; i++ } else { to[k] = from[j]; j++ }
			}
		}
		from, to = to, from
	}
	if &from[0] != &s[0] { copy(s, from) }
}

func BinarySearch[S ~[]E, E cmp.Ordered](s S, target E) (int, bool) {
	i, j := 0, len(s)
	for i < j {
		h := (i + j) / 2
		if cmp.Less(s[h], target) { i = h + 1 } else { j = h }
	}
	return i, i < len(s) && (s[i] == target || s[i] != s[i] && target != target)
}
`

const (
	// scriptMaxPictures is how many pictures an effect may have, of
	// scriptMaxSide pixels each way and scriptMaxPixels in all.
	scriptMaxPictures, scriptMaxSide, scriptMaxPixels = 8, 4096, 12 << 20
	// scriptMaxValues is how many numbers the variables of a shader take.
	scriptMaxValues = 256
	// scriptFar is how far off a point may be before its shape is left out.
	scriptFar = 1 << 17
)

// scriptRoom is how much one picture may take to draw, however it came about.
type scriptRoom struct {
	ops, points int
	// area is how often the shapes may cover the picture, and shaded how many steps
	// shaders take for one of its pixels.
	area, shaded float64
}

var (
	scriptFrameRoom   = scriptRoom{ops: 20_000, points: 200_000, area: 60, shaded: 400}
	scriptPictureRoom = scriptRoom{ops: 200_000, points: 3_000_000, area: 400, shaded: 1500}
)

// These are what a script may be told as it runs.
const (
	scriptTooMuch    = "It draws too much for one picture"
	scriptTooLarge   = "The large shapes that Effect draws take too much memory: put them on a picture, or draw them one after the other with nothing between them"
	scriptTooShaded  = "Its shaders are too much work: at most %d steps for each pixel"
	scriptLateNew    = "NewPicture is for a variable outside of all functions"
	scriptPictures   = "There are too many or too large pictures: at most %d, of %d pixels each way and %d million in all"
	scriptNoPicture  = "This picture is not there yet"
	scriptWrongColor = "%s is no color"
	scriptOldCanvas  = "This canvas is done with"
	scriptWrongData  = "The numbers do not fit: each rectangle takes %d of them"
	scriptStrength   = "A shader that Effect draws needs a var Strength float, by which its color is multiplied"
)

func scriptFail(text string, args ...any) { panic(&script.Error{Text: text, Args: args}) }

// scriptCanvas is a Canvas as it lies in the memory of the program, and scriptRect,
// scriptStop and scriptPictureRef are the others.
type scriptCanvas struct {
	w, h, time, amount float64
	seed               int64
	dark, gpu, resting bool
	accent             [4]uint8
	id                 int64
}

type (
	scriptRect       = draw.Rect
	scriptStop       = draw.Stop
	scriptPictureRef struct{ w, h, id int64 }
)

func scriptBox(r draw.Rect) ui.Rect {
	return ui.Rect{X: float32(r.X), Y: float32(r.Y), W: float32(r.W), H: float32(r.H)}
}

func scriptColor(c draw.Color) s.Color {
	color := s.RGB(c.R, c.G, c.B)
	color.A = c.A
	return color
}

type scriptOpKind uint8

const (
	opFill scriptOpKind = iota
	opFillDown
	opBox
	opGlow
	opDraw
	opShade
	opShadeMany
	// opBitmap shows shapes that were drawn before.
	opBitmap
)

// scriptOp is one thing to draw. Its points are those of the list from first on.
type scriptOp struct {
	kind         scriptOpKind
	flip         bool
	color        draw.Color
	alpha        float32
	first, count int32
	at           ui.Rect
	more         *scriptMore
}

// scriptMore is what few of them need.
type scriptMore struct {
	from     ui.Rect
	stops    []ui.GradientStop
	picture  int
	pictures []int
	shade    *scriptShade
	values   map[string]any
	rects    []ui.Rect
	data     []float32
	stride   int
	seen     []ui.Rect
	seenData []float32
	bitmap   *ui.Bitmap
}

// scriptList is a picture as the code asked for it.
type scriptList struct {
	w, h   float32
	ops    []scriptOp
	points []float32
	area   float64
	shaded float64
	// steps are what the program took for it.
	steps int64
}

// scriptHost records for the program that runs.
type scriptHost struct {
	// machine runs the program, nil for an effect of the app's own, whose pictures are
	// native instead.
	machine  *script.Machine
	native   []*draw.Picture
	pictures []*scriptPicture
	pixels   int
	// starting is set while the program's variables are set, which is when pictures
	// are made.
	starting bool
	shades   map[string]*scriptShade
	// list is what is recorded, for the canvas of the number id, in the room there is.
	// window is set when that is the window, and not the picture of the number at.
	list   *scriptList
	id     int64
	window bool
	at     int
	room   scriptRoom
}

// spend counts steps of the program for work that is done here.
func (h *scriptHost) spend(steps int64) {
	if h.machine != nil {
		h.machine.Spend(steps)
	}
}

func (h *scriptHost) canvas(at unsafe.Pointer) *scriptList {
	c := *(**scriptCanvas)(at)
	if c == nil || h.list == nil || c.id != h.id {
		scriptFail(scriptOldCanvas)
	}
	return h.list
}

// add notes an operation, unless nothing of it can show. covers is the part of its
// box that it fills.
func (h *scriptHost) add(op scriptOp, covers float64) {
	l := h.list
	for _, v := range [4]float32{op.at.X, op.at.Y, op.at.W, op.at.H} {
		if !(v > -scriptFar && v < scriptFar) {
			return
		}
	}
	w := min(op.at.X+op.at.W, l.w) - max(op.at.X, 0)
	tall := min(op.at.Y+op.at.H, l.h) - max(op.at.Y, 0)
	if (w <= 0 || tall <= 0) && h.window {
		return
	}
	share := covers * float64(max(w, 0)) * float64(max(tall, 0)) / (float64(l.w) * float64(l.h))
	l.area += share
	if op.more != nil && op.more.shade != nil {
		l.shaded += share * float64(op.more.shade.cost)
	}
	h.push(op)
	h.spend(2)
}

func (h *scriptHost) push(op scriptOp) {
	l := h.list
	l.ops = append(l.ops, op)
	if len(l.ops) > h.room.ops || len(l.points)/2 > h.room.points || l.area > h.room.area {
		scriptFail(scriptTooMuch)
	}
	if l.shaded > h.room.shaded {
		scriptFail(scriptTooShaded, int(h.room.shaded))
	}
}

// shape notes a shape by its points.
func (h *scriptHost) shape(op scriptOp, points [][2]float64) {
	if len(points) < 3 {
		return
	}
	l := h.list
	if len(l.points)/2+len(points) > h.room.points {
		scriptFail(scriptTooMuch)
	}
	h.spend(int64(len(points) / 8))
	op.first, op.count = int32(len(l.points)), int32(len(points))
	left, top, right, foot := math.Inf(1), math.Inf(1), math.Inf(-1), math.Inf(-1)
	for _, q := range points {
		if !(math.Abs(q[0]) < scriptFar && math.Abs(q[1]) < scriptFar) {
			l.points = l.points[:op.first]
			return
		}
		left, top, right, foot = min(left, q[0]), min(top, q[1]), max(right, q[0]), max(foot, q[1])
		l.points = append(l.points, float32(q[0]), float32(q[1]))
	}
	// A shape as thin as a line still shows.
	op.at = ui.Rect{X: float32(left) - 1, Y: float32(top) - 1, W: float32(right-left) + 2, H: float32(foot-top) + 2}
	before := len(l.ops)
	if h.add(op, 1); len(l.ops) == before {
		l.points = l.points[:op.first]
	}
}

func scriptStops(from []scriptStop) []ui.GradientStop {
	if len(from) == 0 || len(from) > 16 {
		return nil
	}
	stops := make([]ui.GradientStop, len(from))
	last := float32(0)
	for i, stop := range from {
		last = max(last, min(float32(stop.At), 1))
		stops[i] = ui.GradientStop{Color: scriptColor(stop.Color), At: last}
	}
	return stops
}

// pictureOf is the number of a picture that can be drawn now.
func (h *scriptHost) pictureOf(p *scriptPictureRef) int {
	if p == nil || p.id < 1 || int(p.id) > len(h.pictures) || !h.window && int(p.id)-1 >= h.at {
		scriptFail(scriptNoPicture)
	}
	return int(p.id) - 1
}

// shade is a shader with what it is given.
func (h *scriptHost) shade(code string, values func(use func(name string, v []float64)), pictures []int) *scriptMore {
	sh := h.shades[code]
	if sh == nil && h.machine == nil {
		var err error
		if sh, err = readScriptShade(code); err == nil {
			sh.shader, err = compileEffect(code)
		}
		if err != nil {
			panic(err)
		}
		h.shades[code] = sh
	}
	if sh == nil {
		scriptFail(scriptTooMuch) // it is not a constant, which the compiler sees to
	}
	if h.window && !sh.strength {
		scriptFail(scriptStrength)
	}
	more := &scriptMore{shade: sh, values: map[string]any{}, pictures: pictures}
	total := 0
	values(func(name string, v []float64) {
		if total += len(v) + 1; total > scriptMaxValues {
			scriptFail(scriptTooMuch)
		}
		if len(v) == 1 {
			more.values[name] = float32(v[0])
			return
		}
		few := make([]float32, len(v))
		for i, x := range v {
			few[i] = float32(x)
		}
		more.values[name] = few
	})
	if len(pictures) > 4 {
		scriptFail(scriptTooMuch)
	}
	h.spend(int64(20 + total))
	return more
}

// picturesOf are the numbers of pictures that can be drawn now.
func (h *scriptHost) picturesOf(at unsafe.Pointer) (of []int) {
	for _, p := range script.Items[*scriptPictureRef](at) {
		of = append(of, h.pictureOf(p))
	}
	return of
}

// scriptValues goes through a map of the program.
func scriptValues(at unsafe.Pointer) func(use func(name string, v []float64)) {
	return func(use func(name string, v []float64)) { script.MapOf(at, use) }
}

func (h *scriptHost) fillDown(points []draw.Point, from []scriptStop) {
	if stops := scriptStops(from); stops != nil {
		h.spend(20)
		h.shape(scriptOp{kind: opFillDown, more: &scriptMore{stops: stops}}, points)
	}
}

func (h *scriptHost) glow(at scriptRect, radius float64, from []scriptStop) {
	if stops := scriptStops(from); stops != nil {
		h.spend(20)
		h.add(scriptOp{kind: opGlow, at: scriptBox(at), alpha: float32(radius), more: &scriptMore{stops: stops}}, 1)
	}
}

func (h *scriptHost) segment(a, b draw.Point, width float64, color draw.Color) {
	half, long := width/2, math.Hypot(b[0]-a[0], b[1]-a[1])
	x, y := -(b[1]-a[1])/long*half, (b[0]-a[0])/long*half
	h.shape(scriptOp{kind: opFill, color: color}, []draw.Point{{a[0] + x, a[1] + y}, {b[0] + x, b[1] + y}, {b[0] - x, b[1] - y}, {a[0] - x, a[1] - y}})
}

// shadeMany notes the rectangles that show. more gives the shader.
func (h *scriptHost) shadeMany(rects []scriptRect, data []float64, stride int64, shade func() *scriptMore) {
	l := h.list
	if stride < 0 || stride > shader.MaxInstanceStride || int64(len(data)) != int64(len(rects))*stride {
		scriptFail(scriptWrongData, stride)
	}
	if len(rects) > h.room.ops {
		scriptFail(scriptTooMuch)
	}
	h.spend(int64(len(rects)) * (stride + 4) / 4)
	more := shade()
	more.stride, more.rects, more.data = int(stride), make([]ui.Rect, 0, len(rects)), make([]float32, 0, len(data))
	for i, at := range rects {
		r := scriptBox(at)
		w, tall := min(r.X+r.W, l.w)-max(r.X, 0), min(r.Y+r.H, l.h)-max(r.Y, 0)
		if !(w > 0 && tall > 0 && r.W < scriptFar && r.H < scriptFar && r.X > -scriptFar && r.Y > -scriptFar) {
			continue
		}
		share := float64(w) * float64(tall) / (float64(l.w) * float64(l.h))
		l.area, l.shaded = l.area+share, l.shaded+share*float64(more.shade.cost)
		more.rects = append(more.rects, r)
		for _, v := range data[i*int(stride) : (i+1)*int(stride)] {
			more.data = append(more.data, float32(v))
		}
	}
	if len(more.rects) > 0 {
		h.push(scriptOp{kind: opShadeMany, more: more})
	}
}

func scriptNative(run func(h *scriptHost, m *script.Machine, args, results []unsafe.Pointer)) script.Native {
	return func(m *script.Machine, args, results []unsafe.Pointer) { run(m.Host.(*scriptHost), m, args, results) }
}

var scriptPackages = []script.Package{
	{Path: "math", Source: scriptMath, Natives: map[string]script.Native{
		"Sincos": func(_ *script.Machine, args, results []unsafe.Pointer) {
			*(*float64)(results[0]), *(*float64)(results[1]) = math.Sincos(*(*float64)(args[0]))
		}},
		Fast: map[string]any{"Sin": math.Sin, "Cos": math.Cos, "Tan": math.Tan, "Asin": math.Asin, "Acos": math.Acos, "Atan": math.Atan, "Atan2": math.Atan2,
			"Sinh": math.Sinh, "Cosh": math.Cosh, "Tanh": math.Tanh, "Sqrt": math.Sqrt, "Cbrt": math.Cbrt, "Hypot": math.Hypot, "Pow": math.Pow, "Exp": math.Exp,
			"Log": math.Log, "Log2": math.Log2, "Log10": math.Log10, "Abs": math.Abs, "Floor": math.Floor, "Ceil": math.Ceil, "Round": math.Round,
			"Trunc": math.Trunc, "Mod": math.Mod, "Min": math.Min, "Max": math.Max, "Copysign": math.Copysign}},
	{Path: "cmp", Source: scriptCmp},
	{Path: "slices", Source: scriptSlices},
	{Path: "sync", Source: scriptSync},
	{Path: "draw", Source: scriptDraw, Fixed: map[string]bool{"Canvas.Shade": true, "Canvas.ShadeMany": true}, Natives: map[string]script.Native{
		"Hex": func(_ *script.Machine, args, results []unsafe.Pointer) {
			code := *(*string)(args[0])
			c, err := s.ParseHex(code)
			if err != nil {
				scriptFail(scriptWrongColor, visibleText(shorten(code, 40)))
			}
			*(*draw.Color)(results[0]) = draw.Color{R: c.R, G: c.G, B: c.B, A: c.A}
		},
		"Color.Alpha": func(_ *script.Machine, args, results []unsafe.Pointer) {
			*(*draw.Color)(results[0]) = (*(*draw.Color)(args[0])).Alpha(*(*float64)(args[1]))
		},
		"Canvas.Fill": scriptNative(func(h *scriptHost, _ *script.Machine, args, _ []unsafe.Pointer) {
			h.canvas(args[0])
			h.shape(scriptOp{kind: opFill, color: *(*draw.Color)(args[2])}, script.Items[draw.Point](args[1]))
		}),
		"Canvas.FillDown": scriptNative(func(h *scriptHost, _ *script.Machine, args, _ []unsafe.Pointer) {
			h.canvas(args[0])
			h.fillDown(script.Items[draw.Point](args[1]), script.Items[scriptStop](args[2]))
		}),
		"Canvas.Box": scriptNative(func(h *scriptHost, _ *script.Machine, args, _ []unsafe.Pointer) {
			h.canvas(args[0])
			h.add(scriptOp{kind: opBox, at: scriptBox(*(*scriptRect)(args[1])), alpha: float32(*(*float64)(args[2])), color: *(*draw.Color)(args[3])}, 1)
		}),
		"Canvas.Glow": scriptNative(func(h *scriptHost, _ *script.Machine, args, _ []unsafe.Pointer) {
			h.canvas(args[0])
			h.glow(*(*scriptRect)(args[1]), *(*float64)(args[2]), script.Items[scriptStop](args[3]))
		}),
		"Canvas.segment": scriptNative(func(h *scriptHost, _ *script.Machine, args, _ []unsafe.Pointer) {
			h.canvas(args[0])
			h.segment(*(*draw.Point)(args[1]), *(*draw.Point)(args[2]), *(*float64)(args[3]), *(*draw.Color)(args[4]))
		}),
		"NewPicture": scriptNative(func(h *scriptHost, m *script.Machine, args, results []unsafe.Pointer) {
			if !h.starting {
				scriptFail(scriptLateNew)
			}
			w, tall := *(*int64)(args[0]), *(*int64)(args[1])
			if w < 1 || tall < 1 || w > scriptMaxSide || tall > scriptMaxSide || len(h.pictures) >= scriptMaxPictures || h.pixels+int(w*tall) > scriptMaxPixels {
				scriptFail(scriptPictures, scriptMaxPictures, scriptMaxSide, scriptMaxPixels>>20)
			}
			h.pixels += int(w * tall)
			h.pictures = append(h.pictures, &scriptPicture{w: int(w), h: int(tall), paint: script.FuncAt(args[2])})
			*(**scriptPictureRef)(results[0]) = &scriptPictureRef{w: w, h: tall, id: int64(len(h.pictures))}
		}),
		"Canvas.Draw": scriptNative(func(h *scriptHost, _ *script.Machine, args, _ []unsafe.Pointer) {
			h.canvas(args[0])
			h.add(scriptOp{kind: opDraw, at: scriptBox(*(*scriptRect)(args[3])), alpha: float32(*(*float64)(args[4])), flip: *(*bool)(args[5]),
				more: &scriptMore{picture: h.pictureOf(*(**scriptPictureRef)(args[1])), from: scriptBox(*(*scriptRect)(args[2]))}}, 1)
		}),
		"Canvas.Shade": scriptNative(func(h *scriptHost, _ *script.Machine, args, _ []unsafe.Pointer) {
			h.canvas(args[0])
			h.add(scriptOp{kind: opShade, at: scriptBox(*(*scriptRect)(args[2])), more: h.shade(*(*string)(args[1]), scriptValues(args[3]), h.picturesOf(args[4]))}, 1)
		}),
		"Canvas.ShadeMany": scriptNative(func(h *scriptHost, _ *script.Machine, args, _ []unsafe.Pointer) {
			h.canvas(args[0])
			h.shadeMany(script.Items[scriptRect](args[2]), script.Items[float64](args[3]), *(*int64)(args[4]), func() *scriptMore {
				return h.shade(*(*string)(args[1]), scriptValues(args[5]), h.picturesOf(args[6]))
			})
		}),
	}},
}

// scriptLook is how a list is drawn: where its corner is, how much larger, how
// strongly, and the part of the painter that shows.
type scriptLook struct {
	x, y, scale, strength float32
	see                   ui.Rect
	// whole is set to draw also what does not show.
	whole bool
	// shaders is set where they are to run.
	shaders bool
	bitmaps []*ui.Bitmap
	// fine is how large the bitmaps are of what the pictures are, 0 for as large.
	fine float32
}

// place is where a rectangle of the list is.
func (l scriptLook) place(r ui.Rect) ui.Rect {
	if l.scale == 1 {
		return ui.Rect{X: l.x + r.X, Y: l.y + r.Y, W: r.W, H: r.H}
	}
	return ui.Rect{X: l.x + r.X*l.scale, Y: l.y + r.Y*l.scale, W: r.W * l.scale, H: r.H * l.scale}
}

func (l scriptLook) shows(r ui.Rect) bool {
	return r.X+r.W >= l.see.X && r.Y+r.H >= l.see.Y && r.X <= l.see.X+l.see.W && r.Y <= l.see.Y+l.see.H
}

// draw draws the list.
func (list *scriptList) draw(p *ui.Painter, look scriptLook) {
	faded := func(c draw.Color) s.Color {
		if color := scriptColor(c); look.strength < 1 {
			return color.Alpha(look.strength)
		} else {
			return color
		}
	}
	path := func(op *scriptOp) *ui.Path {
		var path ui.Path
		points := list.points[op.first : op.first+2*op.count]
		for i := 0; i < len(points); i += 2 {
			if x, y := look.x+points[i]*look.scale, look.y+points[i+1]*look.scale; i == 0 {
				path.MoveTo(x, y)
			} else {
				path.LineTo(x, y)
			}
		}
		return path.Close()
	}
	stops := func(op *scriptOp) []ui.GradientStop {
		if look.strength >= 1 {
			return op.more.stops
		}
		stops := slices.Clone(op.more.stops)
		for i := range stops {
			stops[i].Color = stops[i].Color.Alpha(look.strength)
		}
		return stops
	}
	options := func(op *scriptOp) shader.Options {
		values := op.more.values
		if op.more.shade.strength {
			// It is the app's, and the list may be drawn again at another strength.
			values["Strength"] = look.strength
		}
		o := shader.Options{Uniforms: values}
		for i, n := range op.more.pictures {
			o.Images[i] = look.bitmaps[n]
		}
		return o
	}
	for i := range list.ops {
		op := &list.ops[i]
		at := look.place(op.at)
		if op.kind != opShadeMany && !look.whole && !look.shows(at) {
			continue
		}
		switch op.kind {
		case opFill:
			p.FillPath(path(op), faded(op.color))
		case opFillDown:
			p.FillPathGradient(path(op), ui.LinearGradient{Angle: 180, Stops: stops(op)})
		case opBox:
			p.Fill(at, faded(op.color), op.alpha*look.scale)
		case opGlow:
			p.FillRadialGradient(at, ui.RadialGradient{Stops: stops(op)}, op.alpha*look.scale)
		case opDraw:
			from := op.more.from
			if f := look.fine; f != 0 {
				from = ui.Rect{X: from.X * f, Y: from.Y * f, W: from.W * f, H: from.H * f}
			}
			p.ImageRegion(look.bitmaps[op.more.picture], from, at, ui.ImageOptions{FlipX: op.flip, Tint: s.RGBA(255, 255, 255, min(op.alpha*look.strength, 1))})
		case opBitmap:
			p.ImageRegion(op.more.bitmap, op.at, at, ui.ImageOptions{})
		case opShade:
			if look.shaders {
				op.more.shade.shader.Draw(p, at, options(op))
			}
		case opShadeMany:
			if !look.shaders {
				continue
			}
			more := op.more
			// Those that are not cut off, in slices that are used again.
			rects, data := more.seen[:0], more.seenData[:0]
			for i, r := range more.rects {
				if r = look.place(r); look.shows(r) {
					rects, data = append(rects, r), append(data, more.data[i*more.stride:(i+1)*more.stride]...)
				}
			}
			more.seen, more.seenData = rects, data
			if len(rects) > 0 {
				more.shade.shader.DrawInstances(p, shader.Instances{Rects: rects, Data: data, Stride: more.stride}, options(op))
			}
		}
	}
}
