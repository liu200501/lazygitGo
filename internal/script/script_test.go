package script

import (
	"errors"
	"math"
	"runtime"
	"strings"
	"testing"
	"time"
	"unsafe"
)

const testHost = `package host

func Say(x float64)
func Told(s string)

type Pen struct {
	Width float64
	id    int
}

func (p *Pen) Draw(points [][2]float64)
func Keep(f func(x float64) float64)
`

const testMath = `package math
const Pi = 3.14159265358979323846264338327950288419716939937510582097494459
func Sin(x float64) float64
func Hypot(x, y float64) float64
func Sincos(x float64) (sin, cos float64)
`

const testSlices = `package slices
func Clone[S ~[]E, E any](s S) S { return append(s[:0:0], s...) }
func Reverse[S ~[]E, E any](s S) {
	for i, j := 0, len(s)-1; i < j; i, j = i+1, j-1 {
		s[i], s[j] = s[j], s[i]
	}
}
func IndexFunc[S ~[]E, E any](s S, f func(E) bool) int {
	for i := range s {
		if f(s[i]) {
			return i
		}
	}
	return -1
}
`

type heard struct {
	numbers []float64
	texts   []string
	kept    Func
}

func testPackages(h *heard) []Package {
	return []Package{
		{Path: "math", Source: testMath, Fast: map[string]any{"Sin": math.Sin, "Hypot": math.Hypot}, Natives: map[string]Native{
			"Sin": func(*Machine, []unsafe.Pointer, []unsafe.Pointer) {}, "Hypot": func(*Machine, []unsafe.Pointer, []unsafe.Pointer) {},
			"Sincos": func(_ *Machine, args, results []unsafe.Pointer) {
				*(*float64)(results[0]), *(*float64)(results[1]) = math.Sincos(*(*float64)(args[0]))
			}}},
		{Path: "slices", Source: testSlices},
		{Path: "host", Source: testHost, Natives: map[string]Native{
			"Say":  func(_ *Machine, args, _ []unsafe.Pointer) { h.numbers = append(h.numbers, *(*float64)(args[0])) },
			"Told": func(_ *Machine, args, _ []unsafe.Pointer) { h.texts = append(h.texts, *(*string)(args[0])) },
			"Pen.Draw": func(_ *Machine, args, _ []unsafe.Pointer) {
				for _, p := range Items[[2]float64](args[1]) {
					h.numbers = append(h.numbers, p[0], p[1])
				}
			},
			"Keep": func(_ *Machine, args, _ []unsafe.Pointer) { h.kept = FuncAt(args[0]) },
		}},
	}
}

var testLimits = Limits{Steps: 2_000_000, Memory: 32 << 20}

func runTest(t *testing.T, source string) (*heard, error) {
	t.Helper()
	h := &heard{}
	m, err := Compile(source, testPackages(h))
	if err != nil {
		return h, err
	}
	if err := m.Start(testLimits); err != nil {
		return h, err
	}
	return h, m.Call(testLimits, "Run")
}

// Each program says numbers, which are to be those that Go itself comes to.
func TestPrograms(t *testing.T) {
	for _, c := range []struct {
		name, code string
		want       []float64
	}{
		{"numbers", `func Run() {
			a, b := 7, 2
			host.Say(float64(a/b)); host.Say(float64(a)/float64(b)); host.Say(float64(a%b)); host.Say(float64(-a>>1))
			var u uint8 = 250; u += 10; host.Say(float64(u))
			var h uint64 = 0x9e3779b97f4a7c15; h ^= h >> 31; h *= 0x94d049bb133111eb; host.Say(float64(h>>11) / (1<<53))
			var f float32 = 0.1; host.Say(float64(f)); host.Say(float64(f*3)); host.Say(float64(uint8(min(300.7, 255))))
			x := 5; x++; x *= 2; x -= 1; x &^= 1; host.Say(float64(x)); host.Say(math.Hypot(3, 4)); host.Say(max(1, 2.5, 2))
		}`, []float64{3, 3.5, 1, -4, 4, float64(func() uint64 {
			h := uint64(0x9e3779b97f4a7c15)
			h ^= h >> 31
			h *= 0x94d049bb133111eb
			return h >> 11
		}()) / (1 << 53), float64(float32(0.1)), float64(float32(0.1) * 3), 255, 10, 5, 2.5}},
		{"values are copied", `type point = [2]float64
		type pair struct { a, b point; n int }
		func Run() {
			p := pair{a: point{1, 2}, n: 3}; q := p; q.a[0] = 9; host.Say(p.a[0]); host.Say(q.a[0])
			list := []pair{p, q}; for _, x := range list { x.n = 100 }; host.Say(float64(list[0].n))
			for i := range list { list[i].n += i + 1 }; host.Say(float64(list[1].n))
			p.a, p.b = p.b, p.a; host.Say(p.b[1]); p = pair{b: p.a, a: p.b}; host.Say(p.a[1])
			a := [3]int{1, 2, 3}; for i, v := range a { a[2] = 10; if i == 2 { host.Say(float64(v)) } }
			if (point{1, 2}) == (point{1, 2}) { host.Say(1) }
		}`, []float64{1, 9, 3, 5, 2, 2, 3, 1}},
		{"closures", `func counter() (func() int, func()) { n := 0; return func() int { n++; return n }, func() { n = 10 } }
		func Run() {
			next, reset := counter(); next(); next(); host.Say(float64(next())); reset(); host.Say(float64(next()))
			var all []func() int
			for i := 0; i < 3; i++ { all = append(all, func() int { i += 10; return i }) }
			for i := range 2 { all = append(all, func() int { return i }) }
			for _, f := range all { host.Say(float64(f())) }
			var fib func(n int) int
			fib = func(n int) int { if n < 2 { return n }; return fib(n-1) + fib(n-2) }
			host.Say(float64(fib(15)))
		}`, []float64{3, 11, 10, 11, 12, 0, 1, 610}},
		{"methods", `type inks struct { line, wall float64 }
		type pen struct { inks; at *pen; n int }
		func (p *pen) add(by int) *pen { p.n += by; return p }
		func (p pen) twice() int { p.n *= 2; return p.n }
		func Run() {
			p := pen{inks: inks{line: 4}}; p.add(3).add(4); host.Say(float64(p.n)); host.Say(float64(p.twice())); host.Say(float64(p.n))
			host.Say(p.line); q := &pen{at: &p}; q.at.line = 8; host.Say(p.inks.line); host.Say(float64(q.at.twice())); (&pen{}).add(1)
			w := host.Pen{Width: 2}; w.Draw([][2]float64{{1, 2}, {3, w.Width}})
		}`, []float64{7, 14, 7, 4, 8, 14, 1, 2, 3, 2}},
		{"results", `func split(x float64) (whole, part float64) { whole = float64(int(x)); part = x - whole; return }
		func swap(a, b float64) (x, y float64) { x, y = a, b; return y, x }
		func late() (n float64) { f := func() { n = 5 }; f(); return }
		func add(a, b float64) float64 { return a + b }
		func Run() {
			w, p := split(3.25); host.Say(w); host.Say(p); a, b := swap(1, 2); host.Say(a); host.Say(b); host.Say(late()); host.Say(add(swap(4, 6)))
			sin, cos := math.Sincos(0); host.Say(sin + cos)
		}`, []float64{3, 0.25, 2, 1, 5, 10, 1}},
		{"flow", `func Run() {
		outer:
			for i := 0; i < 5; i++ {
				for j := range 5 { if j == 3 { continue outer }; if i == 2 { break outer }; if j == 1 { continue }; host.Say(float64(10*i + j)) }
			}
			for n := 0; ; n++ { switch { case n < 3: continue; case n == 4: host.Say(4) }; if n > 5 { break } }
			switch x := 7; x { case 1, 7: host.Say(7); break; default: host.Say(0) }
			n := 3; for n > 0 { n-- }; host.Say(float64(n))
		}`, []float64{0, 2, 10, 12, 4, 7, 0}},
		{"slices", `func Run() {
			s := []float64{1, 2, 3}; r := slices.Clone(s); slices.Reverse(r); host.Say(r[0]); host.Say(s[0])
			t := append(s[:1:1], 9, s[1], s[0]); host.Say(t[1]); host.Say(t[2]); host.Say(t[3]); host.Say(s[1])
			u := append(s[:0], s[1:]...); host.Say(u[0]); host.Say(s[2]); host.Say(float64(len(u)))
			host.Say(float64(slices.IndexFunc(r, func(x float64) bool { return x == 2 })))
			m := make([]float64, 2, 8); copy(m, s); host.Say(m[1]); var none []float64; if none == nil && len(none) == 0 { host.Say(1) }
			grid := [...]float64{2: 5, 0: 1}; host.Say(grid[2]); host.Say(float64(len(grid))); i := 1; i, grid[i] = 2, 7; host.Say(grid[1])
		}`, []float64{3, 1, 9, 2, 1, 2, 2, 3, 2, 1, 3, 1, 5, 3, 7}},
		{"maps", `func Run() {
			m := map[int][2]float64{0: {1, 2}, 7: {3, 4}}; v, ok := m[7]; if ok { host.Say(v[1]) }; _, ok = m[8]; if !ok { host.Say(8) }
			n := map[string]float64{"a": 1}; n["b"] += 5; n["a"]++; for k, v := range n { host.Told(k); host.Say(v) }; delete(n, "a"); host.Say(float64(len(n)))
		}`, []float64{4, 8, 2, 5, 1}},
		{"variables", `var total = sum(parts...)
		var parts = []float64{1, 2, 3}
		var first, second = two()
		const wide, half = 8.0, wide / 2
		type kind uint8
		const (none kind = iota; some; many)
		func two() (int, float64) { return 1, half }
		func sum(all ...float64) (s float64) { for _, x := range all { s += x }; return s }
		func Run() { host.Say(total); host.Say(second + float64(first)); host.Say(sum()); host.Say(float64(many)); total++; host.Say(total) }`,
			[]float64{6, 5, 0, 2, 7}},
		{"recursion", `type tree struct { kids []tree; n float64 }
		func (t tree) sum() float64 { s := t.n; for _, k := range t.kids { s += k.sum() }; return s }
		func Run() { host.Say(tree{n: 1, kids: []tree{{n: 2}, {n: 3, kids: []tree{{n: 4}}}}}.sum()) }`, []float64{10}},
	} {
		h, err := runTest(t, "package main\nimport (\"host\"; \"math\"; \"slices\")\nvar _ = math.Pi\nvar _ = slices.Clone[[]int]\nvar _ host.Pen\n"+c.code)
		if err != nil {
			t.Errorf("%s: %v", c.name, err)
			continue
		}
		if len(h.numbers) != len(c.want) {
			t.Errorf("%s: %v, want %v", c.name, h.numbers, c.want)
			continue
		}
		for i, want := range c.want {
			if h.numbers[i] != want {
				t.Errorf("%s: number %d is %v, want %v", c.name, i, h.numbers[i], want)
			}
		}
	}
}

// A program that works or grows without end, or reaches for what is not its own, is
// stopped, and soon.
func TestHostilePrograms(t *testing.T) {
	for _, c := range []struct{ name, code, want string }{
		{"endless loop", `func Run() { for {} }`, ErrSteps},
		{"endless loop at the start", `var x = f()
			func f() int { for {}; return 1 }
			func Run() {}`, ErrSteps},
		{"endless recursion", `func f(n int) int { return f(n+1) + 1 }
			func Run() { f(0) }`, ErrDepth},
		{"large frames", `func f(n int) int { var a [1000]float64; a[n%1000] = 1; return f(n+1) + int(a[0]) }
			func Run() { f(0) }`, ErrDepth},
		{"a huge slice", `func Run() { x := make([]float64, 1<<29); x[0] = 1 }`, ErrMemory},
		{"a size out of range", `func Run() { n := -5; x := make([]float64, n); x[0] = 1 }`, "size"},
		{"growth", `func Run() { var x []float64; for { x = append(x, 1) } }`, ErrMemory},
		{"growth of itself", `func Run() { x := []float64{1}; for { x = append(x, x...) } }`, ErrMemory},
		{"growth of a map", `func Run() { x := map[int]float64{}; for i := 0; ; i++ { x[i] = 1 } }`, ErrMemory},
		{"growth of a string", `func Run() { x := "a"; for { x += x } }`, ErrMemory},
		{"growth of closures", `func Run() { var f func(); for { g := f; f = func() { g() } } }`, ErrMemory},
		{"copies", `func Run() { a, b := make([]float64, 1<<20), make([]float64, 1<<20); for { copy(a, b) } }`, ErrSteps},
		{"past the end", `func Run() { x := []float64{1}; i := 3; x[i] = 2 }`, "no element 3 of 1"},
		{"before the start", `func Run() { x := [4]float64{}; i := -1; x[i] = 2 }`, "no element -1"},
		{"a cut past the end", `func Run() { x := []float64{1}; i := 9; x = x[:i]; x[8] = 1 }`, "no element"},
		{"nil pointer", `type a struct { x float64 }
			func Run() { var p *a; p.x = 1 }`, ErrNil},
		{"nil function", `func Run() { var f func(); f() }`, ErrNil},
		{"nil map", `func Run() { var m map[int]int; m[1] = 1 }`, ErrNil},
		{"division", `func Run() { x := 0; host.Say(float64(1 / x)) }`, ErrDivide},
		{"text of constants", "const a = `0123456789012345678901234567890123456789`\nconst b, c, d, e = a+a+a+a+a+a+a+a, b+b+b+b+b+b+b+b, c+c+c+c+c+c+c+c, d+d+d+d+d+d+d+d\nfunc Run() { _ = len(e+e) }", ErrMemory},
		{"files", `import "os"
			func Run() { os.Remove("x") }`, "no package os"},
		{"unsafe", `import "unsafe"
			func Run() { var x int; _ = unsafe.Pointer(&x) }`, "unsafe"},
		{"goroutines", `func Run() { go Run() }`, "go"},
		{"defer", `func Run() { defer Run() }`, "defer"},
		{"interfaces", `func Run() { var x any = 1; _ = x }`, "any"},
		{"a large type", `type a [1<<20]float64
			var x a
			func Run() { x[0] = 1 }`, "more than"},
		{"types that double", `type a struct { x, y struct{} }
			type b struct { x, y, z, w a }
			type c struct { x, y, z, w b }
			type d struct { x, y, z, w c }
			type e struct { x, y, z, w d }
			type f struct { x, y, z, w e }
			type g struct { x, y, z, w f }
			var x g
			func Run() { _ = x }`, "fields"},
		{"no body", `func f() float64
			func Run() { f() }`, "cannot use f"},
		{"its own mistake", `func Run() { x := 1 }`, "declared and not used"},
	} {
		began := time.Now()
		header := "package main\n"
		if strings.Contains(c.code, "host.") {
			header += "import \"host\"\n"
		}
		_, err := runTest(t, header+c.code)
		var known *Error
		if err == nil || !errors.As(err, &known) || !strings.Contains(err.Error(), strings.ReplaceAll(c.want, "%s", "")) {
			t.Errorf("%s: %v, want %q", c.name, err, c.want)
		}
		if took := time.Since(began); took > 3*time.Second {
			t.Errorf("%s: stopped after %v", c.name, took)
		}
	}
}

func TestStopEndsAProgram(t *testing.T) {
	m, err := Compile("package main\nfunc Run() { for {} }\n", testPackages(&heard{}))
	if err != nil {
		t.Fatal(err)
	}
	time.AfterFunc(20*time.Millisecond, m.Stop)
	if err := m.Call(Limits{Steps: 1 << 60, Memory: 1 << 20}, "Run"); err == nil || err.Error() != ErrStopped {
		t.Fatalf("stopped with %v", err)
	}
}

// A program may hold on to a little memory from call to call, and not to ever more,
// also not to a large thing by a small part of it.
func TestProgramsHoldLittle(t *testing.T) {
	for _, keep := range []string{"kept = append(kept, make([]float64, 100_000))", "parts = append(parts, make([]float64, 100_000)[:1:1])", "at = append(at, &make([]float64, 100_000)[5])"} {
		m, err := Compile("package main\nvar kept, parts [][]float64\nvar at []*float64\nfunc Run() { "+keep+" }\n", testPackages(&heard{}))
		if err != nil {
			t.Fatal(err)
		}
		calls := 0
		for ; err == nil && calls < 1000; calls++ {
			err = m.Call(testLimits, "Run")
		}
		if err == nil || !strings.Contains(err.Error(), ErrMemory) || calls < 30 || calls > 80 {
			t.Errorf("%s: after %d calls %v", keep, calls, err)
		}
	}
}

// What a program is done with is free again, and the host's calls take none of it.
func TestProgramsDoNotKeepMemory(t *testing.T) {
	h := &heard{}
	m, err := Compile(`package main
import "host"
type thing struct { at [2]float64; name string; next *thing }
func Run() { var all []*thing; for i := range 2000 { all = append(all, &thing{at: [2]float64{float64(i), 1}}) }; host.Keep(func(x float64) float64 { return x + all[0].at[1] }) }
`, testPackages(h))
	if err != nil {
		t.Fatal(err)
	}
	live := func() uint64 {
		runtime.GC()
		var now runtime.MemStats
		runtime.ReadMemStats(&now)
		return now.HeapAlloc
	}
	run := func(times int) {
		for range times {
			if err := m.Call(testLimits, "Run"); err != nil {
				t.Fatal(err)
			}
		}
	}
	run(20)
	before := live()
	run(1000)
	if after := live(); after > before+1<<20 {
		t.Errorf("%d KB more after a thousand calls", (after-before)>>10)
	}
	x := 1.0
	if err := m.CallFunc(testLimits, h.kept, unsafe.Pointer(&x)); err != nil {
		t.Error(err)
	}
	runtime.KeepAlive(m)
}
