package script

import (
	"fmt"
	"reflect"
	"runtime"
	"sync/atomic"
	"unsafe"
	"weak"
)

// Error is what is wrong with a program, at a line unless 0. Text is a format of
// Args, for the host to translate.
type Error struct {
	Line int
	Text string
	Args []any
	// Checker is set for words of Go's own type checker, which has them in English.
	Checker bool
}

func (e *Error) Error() string {
	text := e.Text
	if len(e.Args) > 0 {
		text = fmt.Sprintf(e.Text, e.Args...)
	}
	if e.Line == 0 {
		return text
	}
	return fmt.Sprintf("line %d: %s", e.Line, text)
}

// The errors of a program that runs.
const (
	ErrSteps  = "It works for too long: use fewer or shorter loops"
	ErrMemory = "It takes too much memory"
	ErrDepth  = "Its functions call each other too often"
	ErrIndex  = "There is no element %d of %d"
	ErrNil    = "Nothing is there: a pointer, function or map is nil"
	ErrDivide = "A number is divided by zero"
	ErrSize   = "The size %d does not work"
	// ErrStopped is for a program the host has stopped.
	ErrStopped = "It was stopped"
)

const (
	maxDepth = 400
	// maxKept is how much memory the frames may take in all.
	maxKept = 16 << 20
	// maxLive is how much memory a program may hold on to, in bytes. Every liveSample
	// bytes one of the things it makes is noted, and every liveEvery it is looked how
	// many of these are still there.
	maxLive, liveSample, liveEvery = 32 << 20, 64 << 10, 8 << 20
	// tickEvery is after how many steps it looks whether the host has stopped it.
	tickEvery = 1 << 12
)

// Machine is a program with its memory. It runs one call at a time.
type Machine struct {
	steps, memory int64
	// used is how much memory was asked for since the program began.
	used  int64
	depth int
	// kept is how much memory the frames take, which stay for the next calls.
	kept    int64
	stopped atomic.Bool
	names   map[string]*function
	// takesOf are the types the functions take.
	takesOf map[string]string
	inits   []func()
	// Host is for the host's own functions.
	Host any
	// Fixed are the arguments that Package.Fixed asks for.
	Fixed []Fixed
	// numbers are the program's constants.
	numbers map[string]float64
	// noted are the samples of what the program has made, and sampled and looked how
	// much it had made at the last one and when they were last gone through.
	noted           []sample
	sampled, looked int64
	// at is the line of the last call, and outside that it is of a host's function.
	at      int
	outside bool
}

// sample stands for so many bytes of what the program made about when it was.
type sample struct {
	of   weak.Pointer[byte]
	size int64
}

// Fixed is an argument that is known before the program runs.
type Fixed struct {
	Line int
	Text string
}

// Number is a constant of the program.
func (m *Machine) Number(name string) (v float64, ok bool) {
	v, ok = m.numbers[name]
	return v, ok
}

// Spend counts work the host does for the program.
func (m *Machine) Spend(steps int64) {
	m.steps -= steps
	m.tick(m.at)
}

// Limits are how much one call may take.
type Limits struct {
	Steps, Memory int64
}

// Stop ends the call that runs, from any goroutine, and all after it.
func (m *Machine) Stop() { m.stopped.Store(true) }

// Used is how much memory the program has asked for in all, of which most is free
// again. One that never ends is begun anew once this is a lot.
func (m *Machine) Used() int64 { return m.used }

func (m *Machine) tick(line int) {
	m.steps--
	if m.steps < 0 {
		panic(&Error{Line: line, Text: ErrSteps})
	}
	if m.steps%tickEvery == 0 && m.stopped.Load() {
		panic(&Error{Text: ErrStopped})
	}
}

// takes counts memory before it is taken.
func (m *Machine) takes(size int64, line int) {
	if size += 16; size > maxLive {
		panic(&Error{Line: line, Text: ErrMemory})
	}
	m.memory -= size
	m.used += size
	if m.memory < 0 {
		panic(&Error{Line: line, Text: ErrMemory})
	}
}

// note samples what was made, by how much memory it takes.
func (m *Machine) note(at unsafe.Pointer, line int) unsafe.Pointer {
	if m.used-m.sampled < liveSample {
		return at
	}
	m.noted = append(m.noted, sample{weak.Make((*byte)(at)), m.used - m.sampled})
	m.sampled = m.used
	if m.used-m.looked >= liveEvery {
		m.looked = m.used
		if m.live() > maxLive {
			// Some of it may only not have been cleared away yet.
			if runtime.GC(); m.live() > maxLive {
				panic(&Error{Line: line, Text: ErrMemory})
			}
		}
	}
	return at
}

// live is about how much memory the program holds on to.
func (m *Machine) live() (size int64) {
	left := m.noted[:0]
	for _, s := range m.noted {
		if s.of.Value() != nil {
			left, size = append(left, s), size+s.size
		}
	}
	m.noted = left
	return size
}

// moves counts the work of copying or going through so many bytes.
func (m *Machine) moves(size int64) { m.steps -= size / 256 }

func (m *Machine) alloc(l *layout, line int) unsafe.Pointer {
	m.takes(int64(l.size), line)
	return m.note(reflect.New(l.rt).UnsafePointer(), line)
}

func (m *Machine) allocMany(l *layout, count, line int) unsafe.Pointer {
	if count < 0 || count > 1<<30 {
		panic(&Error{Line: line, Text: ErrSize, Args: []any{count}})
	}
	m.takes(int64(l.size)*int64(count), line)
	m.moves(int64(l.size) * int64(count))
	if l == floatLayout {
		return m.note(unsafe.Pointer(unsafe.SliceData(make([]float64, max(count, 1)))), line)
	}
	return m.note(reflect.MakeSlice(reflect.SliceOf(l.rt), max(count, 1), max(count, 1)).UnsafePointer(), line)
}

// Func is a function of the program that the host may keep and call.
type Func struct {
	of *closure
}

// closure is a function with the variables it has from where it was made.
type closure struct {
	fn   *function
	caps []unsafe.Pointer
}

// frame is the memory of one call.
type frame struct {
	mem  unsafe.Pointer
	caps []unsafe.Pointer
	m    *Machine
	fn   *function
	// label is the loop a break or continue is for, 0 for the innermost.
	label int
}

// ctl is how a statement ends.
type ctl uint8

const (
	ctlNext ctl = iota
	ctlBreak
	ctlContinue
	ctlReturn
)

type stmt func(*frame) ctl

// slot is a place in a frame.
type slot struct {
	at uintptr
	of *layout
}

// Native is a function of the host. args and results are where the values lie.
type Native func(m *Machine, args, results []unsafe.Pointer)

type function struct {
	name            string
	params, results []slot
	memory          reflect.Type
	parts           frameLayout
	// before moves what closures share out of the frame, and after has the results
	// back in it.
	before, after []func(*frame)
	body          stmt
	native        Native
	free          []*frame
}

func (fn *function) enter(m *Machine, line int) *frame {
	m.tick(line)
	m.at = line
	if m.depth++; m.depth > maxDepth {
		panic(&Error{Line: line, Text: ErrDepth})
	}
	if n := len(fn.free); n > 0 {
		fr := fn.free[n-1]
		fn.free = fn.free[:n-1]
		return fr
	}
	size := int64(fn.memory.Size())
	if m.kept += size; m.kept > maxKept {
		panic(&Error{Line: line, Text: ErrMemory})
	}
	m.takes(size, line)
	return &frame{mem: reflect.New(fn.memory).UnsafePointer(), m: m, fn: fn}
}

// run runs the function in a frame that has its arguments.
func (fn *function) run(fr *frame) {
	if fn.native != nil {
		args, results := make([]unsafe.Pointer, len(fn.params)), make([]unsafe.Pointer, len(fn.results))
		for i, p := range fn.params {
			args[i] = unsafe.Add(fr.mem, p.at)
		}
		for i, r := range fn.results {
			results[i] = unsafe.Add(fr.mem, r.at)
		}
		fr.m.outside = true
		fn.native(fr.m, args, results)
		fr.m.outside = false
		return
	}
	for _, move := range fn.before {
		move(fr)
	}
	fn.body(fr)
	for _, move := range fn.after {
		move(fr)
	}
}

func (fn *function) leave(fr *frame) {
	fr.m.depth--
	fr.caps, fr.label = nil, 0
	fn.free = append(fn.free, fr)
}

// Has reports whether the program has a function of the name.
func (m *Machine) Has(name string) bool { return m.names[name] != nil }

// Takes reports whether the program has a function of these parameters, written as in
// "*draw.Canvas", and of no results.
func (m *Machine) Takes(name, parameters string) bool {
	return m.names[name] != nil && m.takesOf[name] == parameters
}

// Call calls a function of the program with the values args point at. Its results
// are left out.
func (m *Machine) Call(limits Limits, name string, args ...unsafe.Pointer) error {
	fn := m.names[name]
	if fn == nil {
		return &Error{Text: ErrNil}
	}
	return m.guard(limits, func() { m.call(&closure{fn: fn}, args) })
}

// CallFunc calls one the host has kept.
func (m *Machine) CallFunc(limits Limits, f Func, args ...unsafe.Pointer) error {
	return m.guard(limits, func() { m.call(f.of, args) })
}

func (m *Machine) call(f *closure, args []unsafe.Pointer) {
	if f == nil {
		panic(&Error{Text: ErrNil})
	}
	fr := f.fn.enter(m, 0)
	fr.caps = f.caps
	for i, p := range f.fn.params {
		p.of.copyTo(unsafe.Add(fr.mem, p.at), args[i])
	}
	f.fn.run(fr)
	f.fn.leave(fr)
}

// Start sets the program's variables, which is to be done once before any call.
func (m *Machine) Start(limits Limits) error {
	return m.guard(limits, func() {
		for _, set := range m.inits {
			set()
		}
	})
}

// Left is what a call that ended has left of its steps.
func (m *Machine) Left() int64 { return m.steps }

func (m *Machine) guard(limits Limits, run func()) (err error) {
	m.steps, m.memory, m.depth, m.outside = limits.Steps, limits.Memory, 0, false
	defer func() {
		switch fault := recover().(type) {
		case nil:
		case *Error:
			if m.outside && fault.Line == 0 {
				at := *fault
				at.Line, fault = m.at, &at
			}
			err = fault
		default:
			err = &Error{Text: fmt.Sprint(fault), Checker: true}
		}
	}()
	if m.stopped.Load() {
		return &Error{Text: ErrStopped}
	}
	run()
	return nil
}

// FuncAt is the function an argument of the host's holds.
func FuncAt(at unsafe.Pointer) Func { return Func{*(**closure)(at)} }

// table is a map. It is gone through in the order its keys came in.
type table struct {
	at   map[any]unsafe.Pointer
	keys []any
}
