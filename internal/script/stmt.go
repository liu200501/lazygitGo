package script

import (
	"go/ast"
	"go/constant"
	"go/token"
	"go/types"
	"unsafe"
)

func (c *compiler) block(u *unit, list []ast.Stmt) stmt {
	c.nest()
	defer func() { c.depth-- }()
	var all []stmt
	for _, s := range list {
		if made := c.stmt(u, s); made != nil {
			all = append(all, made)
		}
	}
	switch len(all) {
	case 0:
		return func(*frame) ctl { return ctlNext }
	case 1:
		return all[0]
	case 2:
		a, b := all[0], all[1]
		return func(fr *frame) ctl {
			if end := a(fr); end != ctlNext {
				return end
			}
			return b(fr)
		}
	}
	return func(fr *frame) ctl {
		for _, s := range all {
			if end := s(fr); end != ctlNext {
				return end
			}
		}
		return ctlNext
	}
}

func (c *compiler) nest() {
	if c.depth++; c.depth > maxNesting {
		c.fail("code nested this deep")
	}
}

func (c *compiler) stmt(u *unit, s ast.Stmt) stmt {
	c.at = s.Pos()
	label := u.label
	u.label = ""
	switch s := s.(type) {
	case *ast.EmptyStmt:
		return nil
	case *ast.BlockStmt:
		return c.block(u, s.List)
	case *ast.ExprStmt:
		run := c.expr(u, s.X).run()
		return func(fr *frame) ctl { run(fr); return ctlNext }
	case *ast.DeclStmt:
		return c.declare(u, s.Decl.(*ast.GenDecl))
	case *ast.AssignStmt:
		return c.assign(u, s)
	case *ast.IncDecStmt:
		op := token.ADD
		if s.Tok == token.DEC {
			op = token.SUB
		}
		one := &ast.BasicLit{ValuePos: s.Pos(), Kind: token.INT, Value: "1"}
		return c.update(u, s.X, op, one)
	case *ast.ReturnStmt:
		return c.returns(u, s)
	case *ast.IfStmt:
		return c.ifStmt(u, s)
	case *ast.SwitchStmt:
		return c.switchStmt(u, s, label)
	case *ast.ForStmt:
		return c.forStmt(u, s, label)
	case *ast.RangeStmt:
		return c.rangeStmt(u, s, label)
	case *ast.LabeledStmt:
		u.label = s.Label.Name
		return c.stmt(u, s.Stmt)
	case *ast.BranchStmt:
		id := 0
		if s.Label != nil {
			for _, l := range u.loops {
				if l.name == s.Label.Name {
					id = l.id
				}
			}
		}
		end := ctlBreak
		if s.Tok == token.CONTINUE {
			end = ctlContinue
		}
		return func(fr *frame) ctl { fr.label = id; return end }
	}
	c.fail("this statement")
	return nil
}

// local gives a variable its place in the frame, and returns what makes it anew and
// tells where it is.
func (c *compiler) local(u *unit, v *types.Var) (l *layout, made func(*frame) unsafe.Pointer) {
	l = c.layout(v.Type())
	line := c.line()
	if !c.shared[v] {
		at := u.fn.parts.add(l)
		u.vars[v] = at
		return l, func(fr *frame) unsafe.Pointer { return unsafe.Add(fr.mem, at) }
	}
	at := u.fn.parts.add(pointerLayout)
	u.vars[v] = at
	return l, func(fr *frame) unsafe.Pointer {
		to := fr.m.alloc(l, line)
		*(*unsafe.Pointer)(unsafe.Add(fr.mem, at)) = to
		return to
	}
}

// begin declares a variable with a value, which cannot use the variable yet.
func (c *compiler) begin(u *unit, v *types.Var, from value) stmt {
	l := c.layout(v.Type())
	if !c.shared[v] {
		at := u.fn.parts.add(l)
		u.vars[v] = at
		if l == from.of && l.class == classFloat && l.size == 8 {
			get := from.float
			return func(fr *frame) ctl { *(*float64)(unsafe.Add(fr.mem, at)) = get(fr); return ctlNext }
		}
		into := from.into()
		if l.class == classMemory && from.fresh != nil {
			// In a loop the value may be made of the variable's last one.
			into = value{of: l, place: from.place}.into()
		}
		return func(fr *frame) ctl { into(fr, unsafe.Add(fr.mem, at)); return ctlNext }
	}
	into := from.into()
	_, made := c.local(u, v)
	spare := u.fn.parts.add(l)
	return func(fr *frame) ctl {
		// The value may name an older variable that this one takes the place of.
		by := unsafe.Add(fr.mem, spare)
		into(fr, by)
		l.copyTo(made(fr), by)
		return ctlNext
	}
}

func (c *compiler) declare(u *unit, decl *ast.GenDecl) stmt {
	if decl.Tok != token.VAR {
		return nil
	}
	var all []stmt
	for _, spec := range decl.Specs {
		spec := spec.(*ast.ValueSpec)
		if len(spec.Values) == 1 && len(spec.Names) > 1 {
			all = append(all, c.spread(u, names(spec.Names), spec.Values[0], true))
			continue
		}
		var from []value
		for i, x := range spec.Values {
			t := c.typeOf(x)
			if v, ok := c.info.Defs[spec.Names[i]].(*types.Var); ok {
				t = v.Type()
			}
			from = append(from, c.convert(u, x, t))
		}
		for i, name := range spec.Names {
			v, ok := c.info.Defs[name].(*types.Var)
			switch {
			case i < len(from) && ok && name.Name != "_":
				all = append(all, c.begin(u, v, from[i]))
			case i < len(from):
				run := from[i].run()
				all = append(all, func(fr *frame) ctl { run(fr); return ctlNext })
			case ok:
				l, made := c.local(u, v)
				all = append(all, func(fr *frame) ctl { l.zero(made(fr)); return ctlNext })
			}
		}
	}
	return sequence(all)
}

func names(list []*ast.Ident) (all []ast.Expr) {
	for _, name := range list {
		all = append(all, name)
	}
	return all
}

func sequence(all []stmt) stmt {
	if len(all) == 1 {
		return all[0]
	}
	return func(fr *frame) ctl {
		for _, s := range all {
			s(fr)
		}
		return ctlNext
	}
}

// target is what is assigned to.
type target struct {
	of *layout
	// place is where it lies, nil for the blank one.
	place func(*frame) unsafe.Pointer
	// at is its slot where it is a variable of the frame.
	at    uintptr
	local bool
}

func blank(e ast.Expr) bool {
	name, ok := e.(*ast.Ident)
	return ok && name.Name == "_"
}

func (c *compiler) target(u *unit, e ast.Expr) target {
	e = ast.Unparen(e)
	if blank(e) {
		return target{}
	}
	c.at = e.Pos()
	line := c.line()
	if index, ok := e.(*ast.IndexExpr); ok {
		if t, ok := c.under(index.X).(*types.Map); ok {
			l, get, key := c.layout(t.Elem()), c.expr(u, index.X).ptr, c.key(c.convert(u, index.Index, t.Key()))
			return target{of: l, place: func(fr *frame) unsafe.Pointer { return (*table)(get(fr)).place(fr, key(fr), l, line) }}
		}
	}
	v := c.expr(u, e)
	to := target{of: v.of, place: v.place}
	if name, ok := e.(*ast.Ident); ok {
		if of, ok := c.info.ObjectOf(name).(*types.Var); ok && !c.shared[of] {
			to.at, to.local = u.vars[of]
		}
	}
	return to
}

func (c *compiler) assign(u *unit, s *ast.AssignStmt) stmt {
	if s.Tok != token.ASSIGN && s.Tok != token.DEFINE {
		op := map[token.Token]token.Token{token.ADD_ASSIGN: token.ADD, token.SUB_ASSIGN: token.SUB, token.MUL_ASSIGN: token.MUL, token.QUO_ASSIGN: token.QUO,
			token.REM_ASSIGN: token.REM, token.AND_ASSIGN: token.AND, token.OR_ASSIGN: token.OR, token.XOR_ASSIGN: token.XOR,
			token.SHL_ASSIGN: token.SHL, token.SHR_ASSIGN: token.SHR, token.AND_NOT_ASSIGN: token.AND_NOT}[s.Tok]
		return c.update(u, s.Lhs[0], op, s.Rhs[0])
	}
	if len(s.Lhs) > 1 && len(s.Rhs) == 1 {
		return c.spread(u, s.Lhs, s.Rhs[0], s.Tok == token.DEFINE)
	}
	from := make([]value, len(s.Rhs))
	for i, x := range s.Rhs {
		t := c.typeOf(x)
		if !blank(s.Lhs[i]) {
			t = c.info.TypeOf(s.Lhs[i])
		}
		from[i] = c.convert(u, x, t)
	}
	if len(s.Lhs) == 1 {
		if v := c.defined(s, 0); v != nil {
			return c.begin(u, v, from[0])
		}
		return c.set(c.target(u, s.Lhs[0]), from[0])
	}
	// All are worked out before the first is set.
	var by, sets []stmt
	for i := range from {
		l := from[i].of
		spare, into := u.fn.parts.add(l), from[i].into()
		by = append(by, func(fr *frame) ctl { into(fr, unsafe.Add(fr.mem, spare)); return ctlNext })
		if v := c.defined(s, i); v != nil {
			sets = append(sets, c.begin(u, v, valueIn(l, spare)))
			continue
		}
		to := c.target(u, s.Lhs[i])
		if to.place != nil && !to.local {
			// Where it lies is told by what the variables are before.
			at, place := u.fn.parts.add(pointerLayout), to.place
			by = append(by, func(fr *frame) ctl { *(*unsafe.Pointer)(unsafe.Add(fr.mem, at)) = place(fr); return ctlNext })
			to.place = func(fr *frame) unsafe.Pointer { return *(*unsafe.Pointer)(unsafe.Add(fr.mem, at)) }
		}
		sets = append(sets, c.set(to, valueIn(l, spare)))
	}
	return sequence(append(by, sets...))
}

// defined is the variable that a definition makes, nil where it sets an old one.
func (c *compiler) defined(s *ast.AssignStmt, i int) *types.Var {
	if s.Tok != token.DEFINE {
		return nil
	}
	name := s.Lhs[i].(*ast.Ident)
	if name.Name == "_" {
		return nil
	}
	v, _ := c.info.Defs[name].(*types.Var)
	return v
}

// set stores a value.
func (c *compiler) set(to target, from value) stmt {
	if to.place == nil {
		run := from.run()
		return func(fr *frame) ctl { run(fr); return ctlNext }
	}
	l, place, at := to.of, to.place, to.at
	if to.local {
		place = func(fr *frame) unsafe.Pointer { return unsafe.Add(fr.mem, at) }
	}
	switch {
	case l.class == classFloat && l.size == 8:
		get := from.float
		if to.local {
			return func(fr *frame) ctl { *(*float64)(unsafe.Add(fr.mem, at)) = get(fr); return ctlNext }
		}
		return func(fr *frame) ctl { x := get(fr); *(*float64)(place(fr)) = x; return ctlNext }
	case l.class == classInt && l.size == 8:
		get := from.whole
		return func(fr *frame) ctl { x := get(fr); *(*int64)(place(fr)) = x; return ctlNext }
	case l.class == classSlice:
		get := from.slice
		return func(fr *frame) ctl { x := get(fr); *(*Slice)(place(fr)) = x; return ctlNext }
	case l.class == classMemory:
		get := from.place
		return func(fr *frame) ctl { x := get(fr); l.copyTo(place(fr), x); return ctlNext }
	}
	into := from.into()
	return func(fr *frame) ctl { into(fr, place(fr)); return ctlNext }
}

// update is an assignment with an operation.
func (c *compiler) update(u *unit, left ast.Expr, op token.Token, right ast.Expr) stmt {
	line, t := c.line(), c.typeOf(left)
	to := c.target(u, left)
	l := to.of
	var by value
	switch {
	case c.info.Types[right].Value == nil && c.info.TypeOf(right) == nil:
		by = c.constantOf(l, oneValue)
	case op == token.SHL || op == token.SHR:
		by = c.expr(u, right)
	default:
		by = c.convert(u, right, t)
	}
	if to.local {
		return c.set(to, c.arithmetic(l, op, valueIn(l, to.at), by, line))
	}
	// Where it lies is worked out once.
	at := u.fn.parts.add(pointerLayout)
	place := func(fr *frame) unsafe.Pointer { return *(*unsafe.Pointer)(unsafe.Add(fr.mem, at)) }
	find, set := to.place, c.set(target{of: l, place: place}, c.arithmetic(l, op, valueAt(l, place), by, line))
	return func(fr *frame) ctl {
		*(*unsafe.Pointer)(unsafe.Add(fr.mem, at)) = find(fr)
		return set(fr)
	}
}

// spread sets several variables from one expression: a call, or a map with whether
// it has the key.
func (c *compiler) spread(u *unit, left []ast.Expr, right ast.Expr, define bool) stmt {
	var get func(fr *frame, to []unsafe.Pointer)
	var parts []*layout
	if index, ok := ast.Unparen(right).(*ast.IndexExpr); ok {
		v, found := c.mapIndex(u, index, c.under(index.X).(*types.Map), c.line())
		parts = []*layout{v.of, boolLayout}
		get = func(fr *frame, to []unsafe.Pointer) {
			v.of.copyTo(to[0], v.place(fr))
			*(*bool)(to[1]) = found(fr)
		}
	} else {
		run, results := c.several(u, right)
		for _, r := range results {
			parts = append(parts, r.of)
		}
		get = func(fr *frame, to []unsafe.Pointer) {
			g := run(fr)
			for i, r := range results {
				r.of.copyTo(to[i], unsafe.Add(g.mem, r.at))
			}
			g.fn.leave(g)
		}
	}
	spare := make([]uintptr, len(parts))
	for i, l := range parts {
		spare[i] = u.fn.parts.add(l)
	}
	sets := []stmt{func(fr *frame) ctl {
		var few [6]unsafe.Pointer
		to := few[:0]
		for _, at := range spare {
			to = append(to, unsafe.Add(fr.mem, at))
		}
		get(fr, to)
		return ctlNext
	}}
	for i, x := range left {
		if blank(x) {
			continue
		}
		from := valueIn(parts[i], spare[i])
		if define {
			if v, ok := c.info.Defs[x.(*ast.Ident)].(*types.Var); ok {
				sets = append(sets, c.begin(u, v, from))
				continue
			}
		}
		sets = append(sets, c.set(c.target(u, x), from))
	}
	return sequence(sets)
}

// oneValue is what ++ and -- count by.
var oneValue = constant.MakeInt64(1)

func (c *compiler) returns(u *unit, s *ast.ReturnStmt) stmt {
	end := func(*frame) ctl { return ctlReturn }
	if len(s.Results) == 0 {
		return end
	}
	results := u.fn.results
	// Named results that are shared live elsewhere until the function ends.
	place := make([]func(*frame) unsafe.Pointer, len(results))
	for i, r := range results {
		place[i] = func(fr *frame) unsafe.Pointer { return unsafe.Add(fr.mem, r.at) }
	}
	for i, v := range u.declared {
		if v != nil && c.shared[v] {
			place[i] = c.variable(u, v).place
		}
	}
	if len(s.Results) == 1 && len(results) > 1 {
		run, from := c.several(u, s.Results[0])
		return func(fr *frame) ctl {
			g := run(fr)
			for i, r := range from {
				r.of.copyTo(place[i](fr), unsafe.Add(g.mem, r.at))
			}
			g.fn.leave(g)
			return ctlReturn
		}
	}
	var by, sets []stmt
	for i, x := range s.Results {
		t := u.types[i]
		v := c.convert(u, x, t)
		into, to := v.into(), place[i]
		if !u.named {
			sets = append(sets, func(fr *frame) ctl { into(fr, to(fr)); return ctlNext })
			continue
		}
		l := v.of
		spare := u.fn.parts.add(l)
		by = append(by, func(fr *frame) ctl { into(fr, unsafe.Add(fr.mem, spare)); return ctlNext })
		sets = append(sets, func(fr *frame) ctl { l.copyTo(to(fr), unsafe.Add(fr.mem, spare)); return ctlNext })
	}
	all := append(by, sets...)
	if len(all) == 1 {
		one := all[0]
		return func(fr *frame) ctl { one(fr); return ctlReturn }
	}
	return func(fr *frame) ctl {
		for _, s := range all {
			s(fr)
		}
		return ctlReturn
	}
}

func (c *compiler) ifStmt(u *unit, s *ast.IfStmt) stmt {
	var first stmt
	if s.Init != nil {
		first = c.stmt(u, s.Init)
	}
	is, then := c.expr(u, s.Cond).truth, c.block(u, s.Body.List)
	var other stmt
	if s.Else != nil {
		c.nest()
		other = c.stmt(u, s.Else)
		c.depth--
	}
	run := func(fr *frame) ctl {
		if is(fr) {
			return then(fr)
		}
		if other != nil {
			return other(fr)
		}
		return ctlNext
	}
	if first == nil {
		return run
	}
	return func(fr *frame) ctl { first(fr); return run(fr) }
}

// enters and exits note the loop that break and continue are for.
func (c *compiler) enters(u *unit, name string) int {
	c.labels++
	u.loops = append(u.loops, loop{name: name, id: c.labels})
	return c.labels
}

func (u *unit) exits() { u.loops = u.loops[:len(u.loops)-1] }

func (c *compiler) switchStmt(u *unit, s *ast.SwitchStmt, name string) stmt {
	id := c.enters(u, name)
	defer u.exits()
	var first stmt
	if s.Init != nil {
		first = c.stmt(u, s.Init)
	}
	var tag value
	var by stmt
	if s.Tag != nil {
		v := c.convert(u, s.Tag, c.typeOf(s.Tag))
		at, into := u.fn.parts.add(v.of), v.into()
		by = func(fr *frame) ctl { into(fr, unsafe.Add(fr.mem, at)); return ctlNext }
		tag = valueIn(v.of, at)
	}
	type branch struct {
		is  []func(*frame) bool
		run stmt
	}
	var branches []branch
	var other stmt
	for _, x := range s.Body.List {
		x := x.(*ast.CaseClause)
		var b branch
		for _, e := range x.List {
			if s.Tag == nil {
				b.is = append(b.is, c.expr(u, e).truth)
				continue
			}
			b.is = append(b.is, c.compare(u, token.EQL, tag, c.convert(u, e, c.typeOf(s.Tag))).truth)
		}
		b.run = c.block(u, x.Body)
		if x.List == nil {
			other = b.run
			continue
		}
		branches = append(branches, b)
	}
	run := func(fr *frame) ctl {
		for i := range branches {
			for _, is := range branches[i].is {
				if is(fr) {
					return branches[i].run(fr)
				}
			}
		}
		if other != nil {
			return other(fr)
		}
		return ctlNext
	}
	return func(fr *frame) ctl {
		if first != nil {
			first(fr)
		}
		if by != nil {
			by(fr)
		}
		end := run(fr)
		if end == ctlBreak && (fr.label == 0 || fr.label == id) {
			fr.label = 0
			return ctlNext
		}
		return end
	}
}

// ends reports whether a loop ends after a round of it ended so, and how.
func (fr *frame) ends(end ctl, id int) (out ctl, over bool) {
	switch end {
	case ctlNext:
		return ctlNext, false
	case ctlReturn:
		return end, true
	}
	if fr.label != 0 && fr.label != id {
		return end, true
	}
	fr.label = 0
	return ctlNext, end == ctlBreak
}

func (c *compiler) forStmt(u *unit, s *ast.ForStmt, name string) stmt {
	id, line := c.enters(u, name), c.line()
	defer u.exits()
	var first, post stmt
	if s.Init != nil {
		first = c.stmt(u, s.Init)
	}
	is := func(*frame) bool { return true }
	if s.Cond != nil {
		is = c.expr(u, s.Cond).truth
	}
	if s.Post != nil {
		post = c.stmt(u, s.Post)
	}
	// Each round has variables of its own.
	var renew []stmt
	if set, ok := s.Init.(*ast.AssignStmt); ok && set.Tok == token.DEFINE {
		for i := range set.Lhs {
			if v := c.defined(set, i); v != nil && c.shared[v] {
				l, at := c.layout(v.Type()), u.vars[v]
				renew = append(renew, func(fr *frame) ctl {
					box := (*unsafe.Pointer)(unsafe.Add(fr.mem, at))
					to := fr.m.alloc(l, line)
					l.copyTo(to, *box)
					*box = to
					return ctlNext
				})
			}
		}
	}
	body := c.block(u, s.Body.List)
	return func(fr *frame) ctl {
		if first != nil {
			first(fr)
		}
		for is(fr) {
			fr.m.tick(line)
			if out, over := fr.ends(body(fr), id); over {
				return out
			}
			for _, again := range renew {
				again(fr)
			}
			if post != nil {
				post(fr)
			}
		}
		return ctlNext
	}
}

func (c *compiler) rangeStmt(u *unit, s *ast.RangeStmt, name string) stmt {
	id, line := c.enters(u, name), c.line()
	defer u.exits()
	t := c.under(s.X)
	x := c.expr(u, s.X)
	// setter gives a variable of the loop the value that lies at a place.
	setter := func(e ast.Expr, l *layout) func(*frame, unsafe.Pointer) {
		if e == nil || blank(e) {
			return nil
		}
		if s.Tok == token.DEFINE {
			_, made := c.local(u, c.info.Defs[e.(*ast.Ident)].(*types.Var))
			return func(fr *frame, from unsafe.Pointer) { l.copyTo(made(fr), from) }
		}
		place := c.target(u, e).place
		return func(fr *frame, from unsafe.Pointer) { l.copyTo(place(fr), from) }
	}
	count := func(fr *frame, n int64, l *layout, key func(*frame, unsafe.Pointer), round func(i int) ctl) ctl {
		for i := range n {
			fr.m.tick(line)
			if key != nil {
				var at [1]int64
				l.storeInt(unsafe.Pointer(&at), i)
				key(fr, unsafe.Pointer(&at))
			}
			if out, over := fr.ends(round(int(i)), id); over {
				return out
			}
		}
		return ctlNext
	}
	switch t := t.(type) {
	case *types.Basic:
		if t.Info()&types.IsInteger == 0 {
			break
		}
		l, n := x.of, x.whole
		key := setter(s.Key, l)
		body := c.block(u, s.Body.List)
		return func(fr *frame) ctl { return count(fr, n(fr), l, key, func(int) ctl { return body(fr) }) }
	case *types.Slice, *types.Array:
		var elem *layout
		var items func(fr *frame) Slice
		if list, ok := t.(*types.Array); ok {
			elem = c.layout(list.Elem())
			// The loop goes over what the array was as it began.
			at, size := u.fn.parts.add(x.of), int(list.Len())
			items = func(fr *frame) Slice {
				to := unsafe.Add(fr.mem, at)
				if s.Value != nil {
					x.of.copyTo(to, x.place(fr))
				}
				return Slice{to, size, size}
			}
		} else {
			elem, items = c.layout(t.(*types.Slice).Elem()), x.slice
		}
		key, item := setter(s.Key, intLayout), setter(s.Value, elem)
		body := c.block(u, s.Body.List)
		return func(fr *frame) ctl {
			list := items(fr)
			return count(fr, int64(list.Len), intLayout, key, func(i int) ctl {
				if item != nil {
					item(fr, unsafe.Add(list.Data, uintptr(i)*elem.size))
				}
				return body(fr)
			})
		}
	case *types.Map:
		k, elem := c.layout(t.Key()), c.layout(t.Elem())
		c.key(value{of: k})
		key, item, by := setter(s.Key, k), setter(s.Value, elem), u.fn.parts.add(k)
		body := c.block(u, s.Body.List)
		return func(fr *frame) ctl {
			of := (*table)(x.ptr(fr))
			if of == nil {
				return ctlNext
			}
			for _, name := range append([]any(nil), of.keys...) {
				fr.m.tick(line)
				at := of.at[name]
				if at == nil {
					continue
				}
				if key != nil {
					spare := unsafe.Add(fr.mem, by)
					keyInto(k, name, spare)
					key(fr, spare)
				}
				if item != nil {
					item(fr, at)
				}
				if out, over := fr.ends(body(fr), id); over {
					return out
				}
			}
			return ctlNext
		}
	}
	c.fail("range over this")
	return nil
}
