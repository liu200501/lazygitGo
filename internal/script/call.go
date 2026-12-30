package script

import (
	"go/ast"
	"go/constant"
	"go/types"
	"math"
	"unsafe"
)

// several is a call whose results are read from its frame, which the caller leaves.
func (c *compiler) several(u *unit, e ast.Expr) (run func(*frame) *frame, results []slot) {
	call, ok := ast.Unparen(e).(*ast.CallExpr)
	if !ok {
		c.at = e.Pos()
		c.fail("this expression")
	}
	return c.invoke(u, call)
}

// invoke compiles the call of a function that has a frame.
func (c *compiler) invoke(u *unit, e *ast.CallExpr) (run func(*frame) *frame, results []slot) {
	c.at = e.Pos()
	line := c.line()
	sig := c.under(e.Fun).(*types.Signature)
	var shape function
	var fn *function
	var recv func(*frame, unsafe.Pointer)
	var called *types.Func
	fun := ast.Unparen(e.Fun)
	if index, ok := fun.(*ast.IndexExpr); ok && c.info.Types[index.Index].IsType() {
		fun = index.X
	} else if index, ok := fun.(*ast.IndexListExpr); ok {
		fun = index.X
	}
	switch f := fun.(type) {
	case *ast.Ident:
		if of, ok := c.info.ObjectOf(f).(*types.Func); ok {
			called = of
			fn = c.function(of, c.targs(f))
		}
	case *ast.SelectorExpr:
		if s := c.info.Selections[f]; s == nil {
			if of, ok := c.info.ObjectOf(f.Sel).(*types.Func); ok {
				called = of
				fn = c.function(of, c.targs(f.Sel))
			}
		} else if s.Kind() == types.MethodVal {
			of := s.Obj().(*types.Func)
			called = of
			fn = c.function(of, nil)
			path := s.Index()
			from, t := c.through(u, c.expr(u, f.X), c.typeOf(f.X), path[:len(path)-1])
			want, has := isPointer(of.Signature().Recv().Type()), isPointer(t)
			switch {
			case want && !has:
				recv = value{of: pointerLayout, ptr: from.place}.into()
			case !want && has:
				at, l := from.ptr, c.layout(of.Signature().Recv().Type())
				recv = func(fr *frame, to unsafe.Pointer) {
					from := at(fr)
					if from == nil {
						panic(nilError(line))
					}
					l.copyTo(to, from)
				}
			default:
				recv = from.into()
			}
		} else if s.Kind() != types.FieldVal {
			c.fail("a method as a value")
		}
	}
	if called != nil && c.fixed[nativeName(called)] {
		text := c.info.Types[e.Args[0]].Value
		if text == nil || text.Kind() != constant.String {
			c.fail("%s with code that is not a constant", called.Name())
		}
		c.m.Fixed = append(c.m.Fixed, Fixed{Line: line, Text: constant.StringVal(text)})
	}
	var dynamic func(*frame) unsafe.Pointer
	if fn == nil {
		dynamic = c.expr(u, e.Fun).ptr
		c.signature(&shape, sig)
	} else {
		shape.params, shape.results = fn.params, fn.results
	}
	slots := shape.params
	if recv != nil {
		slots = slots[1:]
	}
	type arg struct {
		at   uintptr
		into func(*frame, unsafe.Pointer)
	}
	var args []arg
	if recv != nil {
		args = append(args, arg{shape.params[0].at, recv})
	}
	var spread func(*frame) *frame
	var from []slot
	count := sig.Params().Len()
	if len(e.Args) == 1 && count > 1 || len(e.Args) == 1 && isTuple(c.info.TypeOf(e.Args[0])) {
		// The results of one call are the arguments of another.
		if _, is := c.info.TypeOf(e.Args[0]).(*types.Tuple); is {
			if sig.Variadic() {
				c.fail("these arguments")
			}
			spread, from = c.several(u, e.Args[0])
		}
	}
	for i := 0; spread == nil && i < count; i++ {
		t := sig.Params().At(i).Type()
		if !sig.Variadic() || i < count-1 || e.Ellipsis.IsValid() {
			args = append(args, arg{slots[i].at, c.convert(u, e.Args[i], t).into()})
			continue
		}
		elem := c.subst(t).Underlying().(*types.Slice).Elem()
		l := c.layout(elem)
		var rest []func(*frame, unsafe.Pointer)
		for _, x := range e.Args[i:] {
			rest = append(rest, c.convert(u, x, elem).into())
		}
		args = append(args, arg{slots[i].at, func(fr *frame, to unsafe.Pointer) {
			var made Slice
			if len(rest) > 0 {
				made = Slice{fr.m.allocMany(l, len(rest), line), len(rest), len(rest)}
				for i, into := range rest {
					into(fr, unsafe.Add(made.Data, uintptr(i)*l.size))
				}
			}
			*(*Slice)(to) = made
		}})
	}
	return func(fr *frame) *frame {
		of, caps := fn, []unsafe.Pointer(nil)
		if dynamic != nil {
			f := (*closure)(dynamic(fr))
			if f == nil {
				panic(nilError(line))
			}
			of, caps = f.fn, f.caps
		}
		g := of.enter(fr.m, line)
		for i := range args {
			args[i].into(fr, unsafe.Add(g.mem, args[i].at))
		}
		if spread != nil {
			h := spread(fr)
			for i := range from {
				from[i].of.copyTo(unsafe.Add(g.mem, slots[i].at), unsafe.Add(h.mem, from[i].at))
			}
			h.fn.leave(h)
		}
		g.caps = caps
		of.run(g)
		return g
	}, shape.results
}

func isTuple(t types.Type) bool { _, is := t.(*types.Tuple); return is }

// call is a call as a value: of its one result, or of none.
func (c *compiler) call(u *unit, e *ast.CallExpr) value {
	if c.info.Types[e.Fun].IsType() {
		return c.conversion(u, e)
	}
	if name, ok := ast.Unparen(e.Fun).(*ast.Ident); ok {
		if _, builtin := c.info.ObjectOf(name).(*types.Builtin); builtin {
			return c.builtin(u, e, name.Name)
		}
	}
	if v, ok := c.fastCall(u, e); ok {
		return v
	}
	run, results := c.invoke(u, e)
	if len(results) != 1 {
		// Only as a statement.
		return value{of: boolLayout, truth: func(fr *frame) bool {
			g := run(fr)
			g.fn.leave(g)
			return false
		}}
	}
	at, l := results[0].at, results[0].of
	v := value{of: l}
	switch l.class {
	case classFloat:
		v.float = func(fr *frame) float64 {
			g := run(fr)
			x := l.loadFloat(unsafe.Add(g.mem, at))
			g.fn.leave(g)
			return x
		}
	case classInt:
		v.whole = func(fr *frame) int64 {
			g := run(fr)
			x := l.loadInt(unsafe.Add(g.mem, at))
			g.fn.leave(g)
			return x
		}
	case classBool:
		v.truth = func(fr *frame) bool {
			g := run(fr)
			x := *(*bool)(unsafe.Add(g.mem, at))
			g.fn.leave(g)
			return x
		}
	case classString:
		v.text = func(fr *frame) string {
			g := run(fr)
			x := *(*string)(unsafe.Add(g.mem, at))
			g.fn.leave(g)
			return x
		}
	case classPointer:
		v.ptr = func(fr *frame) unsafe.Pointer {
			g := run(fr)
			x := *(*unsafe.Pointer)(unsafe.Add(g.mem, at))
			g.fn.leave(g)
			return x
		}
	case classSlice:
		v.slice = func(fr *frame) Slice {
			g := run(fr)
			x := *(*Slice)(unsafe.Add(g.mem, at))
			g.fn.leave(g)
			return x
		}
	default:
		put := u.fn.parts.add(l)
		v.fresh = func(fr *frame, to unsafe.Pointer) {
			g := run(fr)
			l.copyTo(to, unsafe.Add(g.mem, at))
			g.fn.leave(g)
		}
		v.place = func(fr *frame) unsafe.Pointer {
			to := unsafe.Add(fr.mem, put)
			v.fresh(fr, to)
			return to
		}
	}
	return v
}

// fastCall is the call of a function of numbers of the host.
func (c *compiler) fastCall(u *unit, e *ast.CallExpr) (value, bool) {
	f, ok := ast.Unparen(e.Fun).(*ast.SelectorExpr)
	if !ok || c.info.Selections[f] != nil {
		return value{}, false
	}
	of, ok := c.info.ObjectOf(f.Sel).(*types.Func)
	if !ok {
		return value{}, false
	}
	number := func(i int) func(*frame) float64 { return c.convert(u, e.Args[i], types.Typ[types.Float64]).float }
	switch fast := c.fast[nativeName(of)].(type) {
	case func(float64) float64:
		if len(e.Args) == 1 {
			x := number(0)
			return value{of: floatLayout, float: func(fr *frame) float64 { return fast(x(fr)) }}, true
		}
	case func(float64, float64) float64:
		if len(e.Args) == 2 {
			x, y := number(0), number(1)
			return value{of: floatLayout, float: func(fr *frame) float64 { a := x(fr); return fast(a, y(fr)) }}, true
		}
	}
	return value{}, false
}

func (c *compiler) conversion(u *unit, e *ast.CallExpr) value {
	to := c.layout(c.typeOf(e))
	x := c.convertPlain(u, e.Args[0], c.typeOf(e))
	from := x.of
	x.fixed = false
	switch {
	case from.class == classFloat && to.class == classFloat:
		get := x.float
		if to.basic != types.Float32 {
			return value{of: to, float: get}
		}
		return value{of: to, float: func(fr *frame) float64 { return float64(float32(get(fr))) }}
	case from.class == classFloat && to.class == classInt:
		get := x.float
		return value{of: to, whole: func(fr *frame) int64 { return to.intOfFloat(get(fr)) }}
	case from.class == classInt && to.class == classFloat:
		get := x.whole
		if from.size == 8 && from.unsigned() {
			return value{of: to, float: func(fr *frame) float64 { return to.round(float64(uint64(get(fr)))) }}
		}
		if to.basic == types.Float32 {
			return value{of: to, float: func(fr *frame) float64 { return float64(float32(get(fr))) }}
		}
		return value{of: to, float: func(fr *frame) float64 { return float64(get(fr)) }}
	case from.class == classInt && to.class == classInt:
		get := x.whole
		if to.size == 8 {
			return value{of: to, whole: get}
		}
		return value{of: to, whole: func(fr *frame) int64 { return to.wrap(get(fr)) }}
	case from.class == to.class && (to.class != classSlice || c.sameElement(e)):
		x.of = to
		return x
	}
	c.fail("this conversion")
	return value{}
}

// sameElement tells a conversion between slices from one that copies a string.
func (c *compiler) sameElement(e *ast.CallExpr) bool {
	_, from := c.under(e.Args[0]).(*types.Slice)
	return from
}

// convertPlain is a value of its own type, but for nil and plain numbers.
func (c *compiler) convertPlain(u *unit, e ast.Expr, t types.Type) value {
	if known := c.info.Types[e]; known.IsNil() || known.Value != nil {
		if b, ok := known.Type.Underlying().(*types.Basic); !ok || b.Info()&types.IsUntyped != 0 {
			return c.convert(u, e, t)
		}
	}
	return c.expr(u, e)
}

func (c *compiler) builtin(u *unit, e *ast.CallExpr, name string) value {
	line := c.line()
	nothing := func(run func(*frame)) value {
		return value{of: boolLayout, truth: func(fr *frame) bool { run(fr); return false }}
	}
	switch name {
	case "len", "cap":
		x := c.expr(u, e.Args[0])
		switch t := c.under(e.Args[0]).(type) {
		case *types.Slice:
			get := x.slice
			if name == "cap" {
				return value{of: intLayout, whole: func(fr *frame) int64 { return int64(get(fr).Cap) }}
			}
			return value{of: intLayout, whole: func(fr *frame) int64 { return int64(get(fr).Len) }}
		case *types.Array:
			return value{of: intLayout, whole: func(*frame) int64 { return t.Len() }}
		case *types.Basic:
			get := x.text
			return value{of: intLayout, whole: func(fr *frame) int64 { return int64(len(get(fr))) }}
		case *types.Map:
			get := x.ptr
			return value{of: intLayout, whole: func(fr *frame) int64 {
				if t := (*table)(get(fr)); t != nil {
					return int64(len(t.at))
				}
				return 0
			}}
		}
	case "append":
		return c.append(u, e, line)
	case "copy":
		to, from := c.expr(u, e.Args[0]).slice, c.expr(u, e.Args[1]).slice
		if from == nil {
			break
		}
		l := c.layout(c.under(e.Args[0]).(*types.Slice).Elem())
		return value{of: intLayout, whole: func(fr *frame) int64 {
			a, b := to(fr), from(fr)
			count := min(a.Len, b.Len)
			fr.m.moves(int64(l.size) * int64(count))
			l.copyMany(a.Data, b.Data, count)
			return int64(count)
		}}
	case "make":
		switch t := c.under(e).(type) {
		case *types.Slice:
			l, size := c.layout(t.Elem()), c.expr(u, e.Args[1]).whole
			room := size
			if len(e.Args) > 2 {
				room = c.expr(u, e.Args[2]).whole
			}
			return value{of: c.layout(c.typeOf(e)), slice: func(fr *frame) Slice {
				count := int(size(fr))
				full := max(int(room(fr)), count)
				if count < 0 {
					panic(&Error{Line: line, Text: ErrSize, Args: []any{count}})
				}
				return Slice{fr.m.allocMany(l, full, line), count, full}
			}}
		case *types.Map:
			return value{of: pointerLayout, ptr: func(fr *frame) unsafe.Pointer {
				fr.m.takes(64, line)
				return unsafe.Pointer(&table{at: map[any]unsafe.Pointer{}})
			}}
		}
	case "new":
		l := c.layout(c.typeOf(e).Underlying().(*types.Pointer).Elem())
		if !c.info.Types[e.Args[0]].IsType() {
			return c.pointerTo(c.convert(u, e.Args[0], c.typeOf(e).Underlying().(*types.Pointer).Elem()), line)
		}
		return value{of: pointerLayout, ptr: func(fr *frame) unsafe.Pointer { return fr.m.alloc(l, line) }}
	case "min", "max":
		return c.extreme(u, e, name == "min")
	case "delete":
		get, key := c.expr(u, e.Args[0]).ptr, c.key(c.convert(u, e.Args[1], c.under(e.Args[0]).(*types.Map).Key()))
		return nothing(func(fr *frame) {
			if t := (*table)(get(fr)); t != nil {
				t.delete(fr, key(fr))
			}
		})
	case "clear":
		x := c.expr(u, e.Args[0])
		if x.slice != nil {
			l := c.layout(c.under(e.Args[0]).(*types.Slice).Elem())
			return nothing(func(fr *frame) {
				s := x.slice(fr)
				for i := range s.Len {
					fr.m.tick(line)
					l.zero(unsafe.Add(s.Data, uintptr(i)*l.size))
				}
			})
		}
		return nothing(func(fr *frame) {
			if t := (*table)(x.ptr(fr)); t != nil {
				t.at, t.keys = map[any]unsafe.Pointer{}, nil
			}
		})
	}
	c.fail("%s", name)
	return value{}
}

// extreme is min or max.
func (c *compiler) extreme(u *unit, e *ast.CallExpr, least bool) value {
	t := c.typeOf(e)
	l := c.layout(t)
	var args []value
	for _, x := range e.Args {
		args = append(args, c.convert(u, x, t))
	}
	v := value{of: l}
	switch l.class {
	case classFloat:
		if len(args) == 2 {
			a, b := args[0].float, args[1].float
			if least {
				v.float = func(fr *frame) float64 { x := a(fr); return min(x, b(fr)) }
			} else {
				v.float = func(fr *frame) float64 { x := a(fr); return max(x, b(fr)) }
			}
			return v
		}
		v.float = func(fr *frame) float64 {
			best := args[0].float(fr)
			for _, other := range args[1:] {
				if least {
					best = min(best, other.float(fr))
				} else {
					best = max(best, other.float(fr))
				}
			}
			return best
		}
		return v
	case classInt:
		order := int64(0)
		if l.size == 8 && l.unsigned() {
			order = math.MinInt64
		}
		v.whole = func(fr *frame) int64 {
			best := args[0].whole(fr) ^ order
			for _, other := range args[1:] {
				if x := other.whole(fr) ^ order; least == (x < best) && x != best {
					best = x
				}
			}
			return best ^ order
		}
		return v
	}
	c.fail("min and max of this")
	return v
}

// append makes room by doubling, so that it takes no more work than there are things.
func (c *compiler) append(u *unit, e *ast.CallExpr, line int) value {
	t := c.under(e).(*types.Slice)
	l, out := c.layout(t.Elem()), c.layout(c.typeOf(e))
	get := c.convert(u, e.Args[0], c.typeOf(e)).slice
	grow := func(m *Machine, s Slice, more int) Slice {
		if s.Len+more <= s.Cap {
			return Slice{s.Data, s.Len + more, s.Cap}
		}
		room := max(2*s.Cap, s.Len+more, 4)
		to := m.allocMany(l, room, line)
		m.moves(int64(l.size) * int64(s.Len))
		l.copyMany(to, s.Data, s.Len)
		return Slice{to, s.Len + more, room}
	}
	if e.Ellipsis.IsValid() {
		from := c.convert(u, e.Args[1], c.typeOf(e)).slice
		if from == nil {
			c.fail("append of a string")
		}
		return value{of: out, slice: func(fr *frame) Slice {
			s := get(fr)
			more := from(fr)
			fr.m.moves(int64(l.size) * int64(more.Len))
			if more.Len == 0 {
				return s
			}
			grown := grow(fr.m, s, more.Len)
			l.copyMany(unsafe.Add(grown.Data, uintptr(s.Len)*l.size), more.Data, more.Len)
			return grown
		}}
	}
	// All of them are worked out before any is written: they may be of the slice.
	var places []func(*frame) unsafe.Pointer
	for _, x := range e.Args[1:] {
		v := c.convert(u, x, t.Elem())
		if len(e.Args) > 2 {
			v.place = nil
			if v.of.class == classMemory {
				v = c.expr(u, x)
				if v.fresh == nil {
					from := v.place
					v.fresh = func(fr *frame, to unsafe.Pointer) { v.of.copyTo(to, from(fr)) }
				}
				v.place = nil
			}
		}
		places = append(places, c.held(u, v))
	}
	at := u.fn.parts.add(&layout{class: classMemory, rt: arrayOfPointers(len(places)), pointers: true})
	return value{of: out, slice: func(fr *frame) Slice {
		s := get(fr)
		if len(places) == 1 {
			from := places[0](fr)
			grown := grow(fr.m, s, 1)
			l.copyTo(unsafe.Add(grown.Data, uintptr(s.Len)*l.size), from)
			return grown
		}
		from := unsafe.Slice((*unsafe.Pointer)(unsafe.Add(fr.mem, at)), len(places))
		for i, place := range places {
			from[i] = place(fr)
		}
		grown := grow(fr.m, s, len(places))
		for i := range places {
			l.copyTo(unsafe.Add(grown.Data, uintptr(s.Len+i)*l.size), from[i])
		}
		return grown
	}}
}
