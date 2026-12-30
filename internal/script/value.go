package script

import (
	"go/ast"
	"go/constant"
	"go/token"
	"go/types"
	"math"
	"unsafe"
)

// value is a compiled expression. Of the functions the one of its class is set.
type value struct {
	of    *layout
	float func(*frame) float64
	whole func(*frame) int64
	truth func(*frame) bool
	text  func(*frame) string
	ptr   func(*frame) unsafe.Pointer
	slice func(*frame) Slice
	// place is where the value lies: for a variable, and always for classMemory.
	place func(*frame) unsafe.Pointer
	// fresh writes a new value to a place nothing else reads, without a detour.
	fresh func(*frame, unsafe.Pointer)
	// fixed is set for a constant.
	fixed bool
}

// valueAt is the value that lies at a place.
func valueAt(l *layout, place func(*frame) unsafe.Pointer) value {
	v := value{of: l, place: place}
	switch l.class {
	case classFloat:
		if l.basic == types.Float32 {
			v.float = func(fr *frame) float64 { return float64(*(*float32)(place(fr))) }
		} else {
			v.float = func(fr *frame) float64 { return *(*float64)(place(fr)) }
		}
	case classInt:
		if l.size == 8 {
			v.whole = func(fr *frame) int64 { return *(*int64)(place(fr)) }
		} else {
			v.whole = func(fr *frame) int64 { return l.loadInt(place(fr)) }
		}
	case classBool:
		v.truth = func(fr *frame) bool { return *(*bool)(place(fr)) }
	case classString:
		v.text = func(fr *frame) string { return *(*string)(place(fr)) }
	case classPointer:
		v.ptr = func(fr *frame) unsafe.Pointer { return *(*unsafe.Pointer)(place(fr)) }
	case classSlice:
		v.slice = func(fr *frame) Slice { return *(*Slice)(place(fr)) }
	}
	return v
}

// valueIn is the value of a slot of the frame, which most are.
func valueIn(l *layout, at uintptr) value {
	v := valueAt(l, func(fr *frame) unsafe.Pointer { return unsafe.Add(fr.mem, at) })
	switch {
	case l.class == classFloat && l.basic != types.Float32:
		v.float = func(fr *frame) float64 { return *(*float64)(unsafe.Add(fr.mem, at)) }
	case l.class == classInt && l.size == 8:
		v.whole = func(fr *frame) int64 { return *(*int64)(unsafe.Add(fr.mem, at)) }
	case l.class == classPointer:
		v.ptr = func(fr *frame) unsafe.Pointer { return *(*unsafe.Pointer)(unsafe.Add(fr.mem, at)) }
	case l.class == classSlice:
		v.slice = func(fr *frame) Slice { return *(*Slice)(unsafe.Add(fr.mem, at)) }
	}
	return v
}

// into is what writes the value to a place.
func (v value) into() func(*frame, unsafe.Pointer) {
	if v.fresh != nil {
		return v.fresh
	}
	l := v.of
	switch l.class {
	case classFloat:
		get := v.float
		if l.basic == types.Float32 {
			return func(fr *frame, to unsafe.Pointer) { x := get(fr); *(*float32)(to) = float32(x) }
		}
		return func(fr *frame, to unsafe.Pointer) { x := get(fr); *(*float64)(to) = x }
	case classInt:
		get := v.whole
		if l.size == 8 {
			return func(fr *frame, to unsafe.Pointer) { x := get(fr); *(*int64)(to) = x }
		}
		return func(fr *frame, to unsafe.Pointer) { l.storeInt(to, get(fr)) }
	case classBool:
		get := v.truth
		return func(fr *frame, to unsafe.Pointer) { x := get(fr); *(*bool)(to) = x }
	case classString:
		get := v.text
		return func(fr *frame, to unsafe.Pointer) { x := get(fr); *(*string)(to) = x }
	case classPointer:
		get := v.ptr
		return func(fr *frame, to unsafe.Pointer) { x := get(fr); *(*unsafe.Pointer)(to) = x }
	case classSlice:
		get := v.slice
		return func(fr *frame, to unsafe.Pointer) { x := get(fr); *(*Slice)(to) = x }
	}
	place := v.place
	return func(fr *frame, to unsafe.Pointer) { l.copyTo(to, place(fr)) }
}

// run evaluates the value for what it does on the way.
func (v value) run() func(*frame) {
	switch v.of.class {
	case classFloat:
		return func(fr *frame) { v.float(fr) }
	case classInt:
		return func(fr *frame) { v.whole(fr) }
	case classBool:
		return func(fr *frame) { v.truth(fr) }
	case classString:
		return func(fr *frame) { v.text(fr) }
	case classPointer:
		return func(fr *frame) { v.ptr(fr) }
	case classSlice:
		return func(fr *frame) { v.slice(fr) }
	}
	return func(fr *frame) { v.place(fr) }
}

// held is the value put by in the frame, for its place to be known.
func (c *compiler) held(u *unit, v value) func(*frame) unsafe.Pointer {
	if v.place != nil {
		return v.place
	}
	at, into := u.fn.parts.add(v.of), v.into()
	return func(fr *frame) unsafe.Pointer {
		to := unsafe.Add(fr.mem, at)
		into(fr, to)
		return to
	}
}

// constantOf is a value known before the program runs.
func (c *compiler) constantOf(l *layout, k constant.Value) value {
	v := value{of: l, fixed: true}
	switch l.class {
	case classFloat:
		x, _ := constant.Float64Val(constant.ToFloat(k))
		x = l.round(x)
		v.float = func(*frame) float64 { return x }
	case classInt:
		k = constant.ToInt(k)
		x, exact := constant.Int64Val(k)
		if !exact {
			big, _ := constant.Uint64Val(k)
			x = int64(big)
		}
		v.whole = func(*frame) int64 { return x }
	case classBool:
		x := constant.BoolVal(k)
		v.truth = func(*frame) bool { return x }
	case classString:
		x := constant.StringVal(k)
		v.text = func(*frame) string { return x }
	default:
		c.fail("this constant")
	}
	return v
}

// zeroOf is nil, for a pointer or a slice.
func (c *compiler) zeroOf(l *layout) value {
	v := value{of: l, fixed: true}
	switch l.class {
	case classPointer:
		v.ptr = func(*frame) unsafe.Pointer { return nil }
	case classSlice:
		v.slice = func(*frame) Slice { return Slice{} }
	default:
		c.fail("nil here")
	}
	return v
}

// convert is an expression where a value of type t is wanted, which tells what nil
// and plain numbers are.
func (c *compiler) convert(u *unit, e ast.Expr, t types.Type) value {
	known := c.info.Types[e]
	if known.IsNil() {
		c.at = e.Pos()
		return c.zeroOf(c.layout(t))
	}
	if known.Value != nil {
		c.at = e.Pos()
		return c.constantOf(c.layout(t), known.Value)
	}
	return c.expr(u, e)
}

// place is where an expression lies that has an address.
func (c *compiler) variable(u *unit, v *types.Var) value {
	l := c.layout(v.Type())
	if to := c.globals[v]; to != nil {
		return valueAt(l, func(*frame) unsafe.Pointer { return to })
	}
	if at, own := u.vars[v]; own {
		if !c.shared[v] {
			return valueIn(l, at)
		}
		return valueAt(l, func(fr *frame) unsafe.Pointer { return *(*unsafe.Pointer)(unsafe.Add(fr.mem, at)) })
	}
	i := u.capture(v)
	return valueAt(l, func(fr *frame) unsafe.Pointer { return fr.caps[i] })
}

// capture is the number of a variable from around a closure.
func (u *unit) capture(v *types.Var) int {
	for i, known := range u.caps {
		if known == v {
			return i
		}
	}
	u.caps = append(u.caps, v)
	return len(u.caps) - 1
}

// box is where a closure made in u finds a shared variable.
func (u *unit) box(v *types.Var) func(*frame) unsafe.Pointer {
	if at, own := u.vars[v]; own {
		return func(fr *frame) unsafe.Pointer { return *(*unsafe.Pointer)(unsafe.Add(fr.mem, at)) }
	}
	i := u.capture(v)
	return func(fr *frame) unsafe.Pointer { return fr.caps[i] }
}

func nilError(line int) *Error { return &Error{Line: line, Text: ErrNil} }

// expr compiles an expression.
func (c *compiler) expr(u *unit, e ast.Expr) value {
	c.at = e.Pos()
	if known := c.info.Types[e]; known.Value != nil {
		return c.constantOf(c.layout(known.Type), known.Value)
	}
	switch e := e.(type) {
	case *ast.ParenExpr:
		return c.expr(u, e.X)
	case *ast.Ident:
		switch of := c.info.ObjectOf(e).(type) {
		case *types.Var:
			return c.variable(u, of)
		case *types.Func:
			return c.funcValue(of, c.targs(e))
		}
	case *ast.FuncLit:
		return c.closure(u, e)
	case *ast.CompositeLit:
		return c.literal(u, e)
	case *ast.SelectorExpr:
		return c.selector(u, e)
	case *ast.IndexExpr:
		if c.info.Types[e.Index].IsType() {
			return c.expr(u, e.X) // the name has the types too
		}
		return c.index(u, e)
	case *ast.IndexListExpr:
		return c.expr(u, e.X)
	case *ast.SliceExpr:
		return c.sliceOf(u, e)
	case *ast.StarExpr:
		from, line := c.expr(u, e.X).ptr, c.line()
		return valueAt(c.layout(c.typeOf(e)), func(fr *frame) unsafe.Pointer {
			at := from(fr)
			if at == nil {
				panic(nilError(line))
			}
			return at
		})
	case *ast.UnaryExpr:
		return c.unary(u, e)
	case *ast.BinaryExpr:
		return c.binary(u, e)
	case *ast.CallExpr:
		return c.call(u, e)
	}
	c.fail("this expression")
	return value{}
}

// targs are the types a generic function is used with at a name.
func (c *compiler) targs(name *ast.Ident) (targs []types.Type) {
	if inst, ok := c.info.Instances[name]; ok {
		for t := range inst.TypeArgs.Types() {
			targs = append(targs, c.subst(t))
		}
	}
	return targs
}

func (c *compiler) funcValue(of *types.Func, targs []types.Type) value {
	f := &closure{fn: c.function(of, targs)}
	return value{of: pointerLayout, ptr: func(*frame) unsafe.Pointer { return unsafe.Pointer(f) }}
}

func (c *compiler) closure(u *unit, e *ast.FuncLit) value {
	fn, line := &function{name: "func"}, c.line()
	c.signature(fn, c.typeOf(e).(*types.Signature))
	in := &unit{fn: fn, parent: u, vars: map[*types.Var]uintptr{}}
	c.body(in, nil, e.Type, e.Body)
	boxes := make([]func(*frame) unsafe.Pointer, len(in.caps))
	for i, v := range in.caps {
		boxes[i] = u.box(v)
	}
	return value{of: pointerLayout, ptr: func(fr *frame) unsafe.Pointer {
		fr.m.takes(int64(8*len(boxes)+32), line)
		made := &closure{fn: fn, caps: make([]unsafe.Pointer, len(boxes))}
		for i, box := range boxes {
			made.caps[i] = box(fr)
		}
		return unsafe.Pointer(made)
	}}
}

// literal is a composite literal, or a pointer to one where its type is left out.
func (c *compiler) literal(u *unit, e *ast.CompositeLit) value {
	t, line := c.typeOf(e), c.line()
	if p, ok := t.Underlying().(*types.Pointer); ok {
		return c.pointerTo(c.literalOf(u, e, p.Elem()), line)
	}
	return c.literalOf(u, e, t)
}

// pointerTo is a pointer to a new variable with the value.
func (c *compiler) pointerTo(v value, line int) value {
	l, into := v.of, v.into()
	return value{of: pointerLayout, ptr: func(fr *frame) unsafe.Pointer {
		to := fr.m.alloc(l, line)
		into(fr, to)
		return to
	}}
}

func (c *compiler) literalOf(u *unit, e *ast.CompositeLit, t types.Type) value {
	l, line := c.layout(t), c.line()
	type part struct {
		at   uintptr
		into func(*frame, unsafe.Pointer)
	}
	var parts []part
	elements := func(elem types.Type) (count int) {
		of, next := c.layout(elem), 0
		for _, x := range e.Elts {
			if kv, ok := x.(*ast.KeyValueExpr); ok {
				at, _ := constant.Int64Val(constant.ToInt(c.info.Types[kv.Key].Value))
				next, x = int(at), kv.Value
			}
			parts = append(parts, part{uintptr(next) * of.size, c.convert(u, x, elem).into()})
			next++
			count = max(count, next)
		}
		return count
	}
	switch t := t.Underlying().(type) {
	case *types.Struct:
		for i, x := range e.Elts {
			if kv, ok := x.(*ast.KeyValueExpr); ok {
				name := kv.Key.(*ast.Ident).Name
				for i = range t.NumFields() {
					if t.Field(i).Name() == name {
						break
					}
				}
				x = kv.Value
			}
			parts = append(parts, part{l.fields[i].at, c.convert(u, x, t.Field(i).Type()).into()})
		}
	case *types.Array:
		elements(t.Elem())
	case *types.Slice:
		count, of := elements(t.Elem()), c.layout(t.Elem())
		return value{of: l, slice: func(fr *frame) Slice {
			made := Slice{fr.m.allocMany(of, count, line), count, count}
			for i := range parts {
				parts[i].into(fr, unsafe.Add(made.Data, parts[i].at))
			}
			return made
		}}
	case *types.Map:
		return c.mapLiteral(u, e, t, line)
	default:
		c.fail("this literal")
	}
	whole := len(parts) == l.count+len(l.fields)
	fresh := func(fr *frame, to unsafe.Pointer) {
		if !whole {
			l.zero(to)
		}
		for i := range parts {
			parts[i].into(fr, unsafe.Add(to, parts[i].at))
		}
	}
	at := u.fn.parts.add(l)
	return value{of: l, fresh: fresh, place: func(fr *frame) unsafe.Pointer {
		to := unsafe.Add(fr.mem, at)
		fresh(fr, to)
		return to
	}}
}

// through follows the fields of a path from a value, and pointers on it.
func (c *compiler) through(u *unit, from value, t types.Type, path []int) (value, types.Type) {
	line := c.line()
	for _, i := range path {
		if p, ok := t.Underlying().(*types.Pointer); ok {
			at := from.ptr
			t = p.Elem()
			from = valueAt(c.layout(t), func(fr *frame) unsafe.Pointer {
				to := at(fr)
				if to == nil {
					panic(nilError(line))
				}
				return to
			})
		}
		l, place := from.of, from.place
		f := l.fields[i]
		t = c.subst(t.Underlying().(*types.Struct).Field(i).Type())
		from = valueAt(f.of, func(fr *frame) unsafe.Pointer { return unsafe.Add(place(fr), f.at) })
	}
	return from, t
}

func (c *compiler) selector(u *unit, e *ast.SelectorExpr) value {
	s := c.info.Selections[e]
	if s == nil {
		// It is of another package.
		switch of := c.info.ObjectOf(e.Sel).(type) {
		case *types.Var:
			return c.variable(u, of)
		case *types.Func:
			return c.funcValue(of, c.targs(e.Sel))
		}
	}
	if s == nil || s.Kind() != types.FieldVal {
		c.fail("a method as a value")
	}
	v, _ := c.through(u, c.expr(u, e.X), c.typeOf(e.X), s.Index())
	return v
}

func indexError(line int, i int64, count int) *Error {
	return &Error{Line: line, Text: ErrIndex, Args: []any{i, count}}
}

func (c *compiler) index(u *unit, e *ast.IndexExpr) value {
	line := c.line()
	from := c.expr(u, e.X)
	switch t := c.under(e.X).(type) {
	case *types.Slice:
		l, get, i := c.layout(t.Elem()), from.slice, c.expr(u, e.Index).whole
		return valueAt(l, func(fr *frame) unsafe.Pointer {
			s := get(fr)
			at := i(fr)
			if uint64(at) >= uint64(s.Len) {
				panic(indexError(line, at, s.Len))
			}
			return unsafe.Add(s.Data, uintptr(at)*l.size)
		})
	case *types.Array:
		return c.element(u, from.place, t, e.Index, line)
	case *types.Pointer:
		to := from.ptr
		return c.element(u, func(fr *frame) unsafe.Pointer {
			at := to(fr)
			if at == nil {
				panic(nilError(line))
			}
			return at
		}, t.Elem().Underlying().(*types.Array), e.Index, line)
	case *types.Map:
		v, _ := c.mapIndex(u, e, t, line)
		return v
	case *types.Basic:
		get, i := from.text, c.expr(u, e.Index).whole
		return value{of: c.layout(types.Typ[types.Uint8]), whole: func(fr *frame) int64 {
			s := get(fr)
			at := i(fr)
			if uint64(at) >= uint64(len(s)) {
				panic(indexError(line, at, len(s)))
			}
			return int64(s[at])
		}}
	}
	c.fail("an index here")
	return value{}
}

func (c *compiler) element(u *unit, place func(*frame) unsafe.Pointer, t *types.Array, index ast.Expr, line int) value {
	l, count, i := c.layout(t.Elem()), int(t.Len()), c.expr(u, index)
	if i.fixed {
		off := uintptr(i.whole(nil)) * l.size
		return valueAt(l, func(fr *frame) unsafe.Pointer { return unsafe.Add(place(fr), off) })
	}
	at := i.whole
	return valueAt(l, func(fr *frame) unsafe.Pointer {
		n := at(fr)
		if uint64(n) >= uint64(count) {
			panic(indexError(line, n, count))
		}
		return unsafe.Add(place(fr), uintptr(n)*l.size)
	})
}

func (c *compiler) sliceOf(u *unit, e *ast.SliceExpr) value {
	line, from := c.line(), c.expr(u, e.X)
	bound := func(x ast.Expr) func(*frame) int64 {
		if x == nil {
			return nil
		}
		return c.expr(u, x).whole
	}
	low, high, most := bound(e.Low), bound(e.High), bound(e.Max)
	cut := func(fr *frame, size, limit int) (from, to, full int) {
		to, full = size, limit
		if high != nil {
			to = int(high(fr))
		}
		if low != nil {
			from = int(low(fr))
		}
		if most != nil {
			full = int(most(fr))
		}
		if from < 0 || from > to || to > full || full > limit {
			panic(indexError(line, int64(to), limit))
		}
		return from, to, full
	}
	switch t := c.under(e.X).(type) {
	case *types.Slice:
		size, get := c.layout(t.Elem()).size, from.slice
		return value{of: from.of, slice: func(fr *frame) Slice {
			s := get(fr)
			a, b, full := cut(fr, s.Len, s.Cap)
			if a == full {
				// Nothing is left, and no address past the end may stand for it.
				return Slice{s.Data, 0, 0}
			}
			return Slice{unsafe.Add(s.Data, uintptr(a)*size), b - a, full - a}
		}}
	case *types.Array:
		size, count, place := c.layout(t.Elem()).size, int(t.Len()), from.place
		return value{of: c.layout(c.typeOf(e)), slice: func(fr *frame) Slice {
			a, b, full := cut(fr, count, count)
			if a == full {
				return Slice{place(fr), 0, 0}
			}
			return Slice{unsafe.Add(place(fr), uintptr(a)*size), b - a, full - a}
		}}
	case *types.Basic:
		get := from.text
		return value{of: from.of, text: func(fr *frame) string {
			s := get(fr)
			a, b, _ := cut(fr, len(s), len(s))
			return s[a:b]
		}}
	}
	c.fail("a slice of this")
	return value{}
}

func (c *compiler) unary(u *unit, e *ast.UnaryExpr) value {
	line := c.line()
	if e.Op == token.AND {
		if lit, ok := ast.Unparen(e.X).(*ast.CompositeLit); ok {
			return c.pointerTo(c.expr(u, lit), line)
		}
		place := c.expr(u, e.X).place
		return value{of: pointerLayout, ptr: place}
	}
	x := c.expr(u, e.X)
	l := c.layout(c.typeOf(e))
	switch e.Op {
	case token.ADD:
		return x
	case token.NOT:
		get := x.truth
		return value{of: l, truth: func(fr *frame) bool { return !get(fr) }}
	case token.SUB:
		if l.class == classFloat {
			get := x.float
			return value{of: l, float: func(fr *frame) float64 { return -get(fr) }}
		}
		get := x.whole
		return value{of: l, whole: func(fr *frame) int64 { return l.wrap(-get(fr)) }}
	case token.XOR:
		get := x.whole
		return value{of: l, whole: func(fr *frame) int64 { return l.wrap(^get(fr)) }}
	}
	c.fail("%s", e.Op.String())
	return value{}
}

func (c *compiler) binary(u *unit, e *ast.BinaryExpr) value {
	line := c.line()
	switch e.Op {
	case token.LAND, token.LOR:
		x, y := c.expr(u, e.X).truth, c.expr(u, e.Y).truth
		if e.Op == token.LAND {
			return value{of: boolLayout, truth: func(fr *frame) bool { return x(fr) && y(fr) }}
		}
		return value{of: boolLayout, truth: func(fr *frame) bool { return x(fr) || y(fr) }}
	case token.SHL, token.SHR:
		l := c.layout(c.typeOf(e))
		return c.arithmetic(l, e.Op, c.convert(u, e.X, c.typeOf(e)), c.expr(u, e.Y), line)
	case token.EQL, token.NEQ, token.LSS, token.LEQ, token.GTR, token.GEQ:
		tx, ty := c.typeOf(e.X), c.typeOf(e.Y)
		// A plain number or nil is of the other's type.
		if c.info.Types[e.X].IsNil() || c.info.Types[e.X].Value != nil {
			tx = ty
		}
		return c.compare(u, e.Op, c.convert(u, e.X, tx), c.convert(u, e.Y, tx))
	}
	t := c.typeOf(e)
	return c.arithmetic(c.layout(t), e.Op, c.convert(u, e.X, t), c.convert(u, e.Y, t), line)
}

func (c *compiler) arithmetic(l *layout, op token.Token, x, y value, line int) value {
	v := value{of: l}
	switch l.class {
	case classString:
		a, b := x.text, y.text
		if op == token.ADD {
			v.text = func(fr *frame) string {
				one, other := a(fr), b(fr)
				if len(one)+len(other) > maxText {
					panic(&Error{Line: line, Text: ErrMemory})
				}
				fr.m.takes(int64(len(one)+len(other)), line)
				return one + other
			}
			return v
		}
	case classFloat:
		a, b := x.float, y.float
		if y.fixed {
			k := b(nil)
			switch op {
			case token.ADD:
				v.float = func(fr *frame) float64 { return a(fr) + k }
			case token.SUB:
				v.float = func(fr *frame) float64 { return a(fr) - k }
			case token.MUL:
				v.float = func(fr *frame) float64 { return a(fr) * k }
			case token.QUO:
				v.float = func(fr *frame) float64 { return a(fr) / k }
			}
		} else {
			switch op {
			case token.ADD:
				v.float = func(fr *frame) float64 { return a(fr) + b(fr) }
			case token.SUB:
				v.float = func(fr *frame) float64 { return a(fr) - b(fr) }
			case token.MUL:
				v.float = func(fr *frame) float64 { return a(fr) * b(fr) }
			case token.QUO:
				v.float = func(fr *frame) float64 { return a(fr) / b(fr) }
			}
		}
		if l.basic == types.Float32 && v.float != nil {
			full := v.float
			v.float = func(fr *frame) float64 { return float64(float32(full(fr))) }
		}
		if v.float != nil {
			return v
		}
	case classInt:
		a, b := x.whole, y.whole
		var full func(*frame) int64
		wide := l.unsigned()
		switch op {
		case token.ADD:
			full = func(fr *frame) int64 { return a(fr) + b(fr) }
		case token.SUB:
			full = func(fr *frame) int64 { return a(fr) - b(fr) }
		case token.MUL:
			full = func(fr *frame) int64 { return a(fr) * b(fr) }
		case token.AND:
			full = func(fr *frame) int64 { return a(fr) & b(fr) }
		case token.OR:
			full = func(fr *frame) int64 { return a(fr) | b(fr) }
		case token.XOR:
			full = func(fr *frame) int64 { return a(fr) ^ b(fr) }
		case token.AND_NOT:
			full = func(fr *frame) int64 { return a(fr) &^ b(fr) }
		case token.QUO, token.REM:
			full = func(fr *frame) int64 {
				one, other := a(fr), b(fr)
				switch {
				case other == 0:
					panic(&Error{Line: line, Text: ErrDivide})
				case wide && op == token.QUO:
					return int64(uint64(one) / uint64(other))
				case wide:
					return int64(uint64(one) % uint64(other))
				case op == token.QUO:
					return one / other
				}
				return one % other
			}
		case token.SHL, token.SHR:
			signed := !y.of.unsigned()
			full = func(fr *frame) int64 {
				one, by := a(fr), b(fr)
				switch {
				case signed && by < 0:
					panic(&Error{Line: line, Text: ErrSize, Args: []any{by}})
				case op == token.SHL:
					return one << uint64(by)
				case wide:
					return int64(uint64(one) >> uint64(by))
				}
				return one >> uint64(by)
			}
		}
		if full != nil {
			v.whole = full
			if l.size < 8 {
				v.whole = func(fr *frame) int64 { return l.wrap(full(fr)) }
			}
			return v
		}
	}
	c.fail("%s here", op.String())
	return v
}

func (c *compiler) compare(u *unit, op token.Token, x, y value) value {
	v := value{of: boolLayout}
	switch x.of.class {
	case classFloat:
		a, b := x.float, y.float
		switch op {
		case token.EQL:
			v.truth = func(fr *frame) bool { return a(fr) == b(fr) }
		case token.NEQ:
			v.truth = func(fr *frame) bool { return a(fr) != b(fr) }
		case token.LSS:
			v.truth = func(fr *frame) bool { return a(fr) < b(fr) }
		case token.LEQ:
			v.truth = func(fr *frame) bool { return a(fr) <= b(fr) }
		case token.GTR:
			v.truth = func(fr *frame) bool { return a(fr) > b(fr) }
		case token.GEQ:
			v.truth = func(fr *frame) bool { return a(fr) >= b(fr) }
		}
		return v
	case classInt:
		a, b := x.whole, y.whole
		if x.of.size == 8 && x.of.unsigned() {
			// Shifted so, they are in the order of numbers with a sign.
			one, other := a, b
			a, b = func(fr *frame) int64 { return one(fr) ^ math.MinInt64 }, func(fr *frame) int64 { return other(fr) ^ math.MinInt64 }
		}
		switch op {
		case token.EQL:
			v.truth = func(fr *frame) bool { return a(fr) == b(fr) }
		case token.NEQ:
			v.truth = func(fr *frame) bool { return a(fr) != b(fr) }
		case token.LSS:
			v.truth = func(fr *frame) bool { return a(fr) < b(fr) }
		case token.LEQ:
			v.truth = func(fr *frame) bool { return a(fr) <= b(fr) }
		case token.GTR:
			v.truth = func(fr *frame) bool { return a(fr) > b(fr) }
		case token.GEQ:
			v.truth = func(fr *frame) bool { return a(fr) >= b(fr) }
		}
		return v
	case classString:
		a, b := x.text, y.text
		v.truth = func(fr *frame) bool {
			one, other := a(fr), b(fr)
			switch op {
			case token.EQL:
				return one == other
			case token.NEQ:
				return one != other
			case token.LSS:
				return one < other
			case token.LEQ:
				return one <= other
			case token.GTR:
				return one > other
			}
			return one >= other
		}
		return v
	}
	same := op == token.EQL
	switch x.of.class {
	case classBool:
		a, b := x.truth, y.truth
		v.truth = func(fr *frame) bool { return (a(fr) == b(fr)) == same }
	case classPointer:
		a, b := x.ptr, y.ptr
		v.truth = func(fr *frame) bool { return (a(fr) == b(fr)) == same }
	case classSlice:
		// Only with nil.
		get := x.slice
		if x.fixed {
			get = y.slice
		}
		v.truth = func(fr *frame) bool { return (get(fr).Data == nil) == same }
	default:
		a, b, l := x.place, y.place, x.of
		v.truth = func(fr *frame) bool { one := a(fr); return l.equal(one, b(fr)) == same }
	}
	return v
}
