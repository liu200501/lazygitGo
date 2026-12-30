package script

import (
	"errors"
	"fmt"
	"go/ast"
	"go/constant"
	"go/parser"
	"go/scanner"
	"go/token"
	"go/types"
	"reflect"
	"strings"
	"unsafe"
)

// Package is one the host gives a program: Go source whose functions without a body
// are in Natives, by their names and, for methods, "Type.Method".
type Package struct {
	Path, Source string
	Natives      map[string]Native
	// Fast are natives of numbers alone: func(float64) float64 and the like.
	Fast map[string]any
	// Fixed names the functions whose first argument has to be a constant string,
	// which the machine then lists.
	Fixed map[string]bool
}

// Limits of a program's code.
const maxNesting = 200

// compiler makes closures of a program. The memory of the program's own variables
// is taken as it does, so that one compiler is for one machine.
type compiler struct {
	files *token.FileSet
	info  *types.Info
	m     *Machine
	// natives are those of all packages, by path and name.
	natives map[string]Native
	fast    map[string]any
	fixed   map[string]bool
	decls   map[*types.Func]*ast.FuncDecl
	layouts map[types.Type]*layout
	// env is what the type parameters stand for in the function that is compiled.
	env map[*types.TypeParam]types.Type
	// shared are the variables that closures or pointers reach, which live outside of
	// the frames.
	shared  map[*types.Var]bool
	globals map[*types.Var]unsafe.Pointer
	funcs   map[funcKey]*function
	queue   []func()
	at      token.Pos
	depth   int
	labels  int
}

type funcKey struct {
	of   *types.Func
	args string
}

// fail ends the compilation for something that is not supported.
func (c *compiler) fail(format string, args ...any) {
	panic(&Error{Line: c.files.Position(c.at).Line, Text: ErrUnsupported, Args: []any{fmt.Sprintf(format, args...)}})
}

// ErrUnsupported is for what the language of the programs does not have.
const ErrUnsupported = "An effect cannot use %s"

// line is where the compiler is.
func (c *compiler) line() int { return c.files.Position(c.at).Line }

// importer has the packages of the host.
type importer map[string]*types.Package

func (i importer) Import(path string) (*types.Package, error) {
	if pkg := i[path]; pkg != nil {
		return pkg, nil
	}
	return nil, errors.New("there is no package " + path)
}

// Compile checks a program and makes a machine of it, which is to be started.
func Compile(source string, packages []Package) (m *Machine, err error) {
	c := &compiler{files: token.NewFileSet(), m: &Machine{names: map[string]*function{}, numbers: map[string]float64{}, takesOf: map[string]string{}}, natives: map[string]Native{}, fast: map[string]any{}, fixed: map[string]bool{},
		decls: map[*types.Func]*ast.FuncDecl{}, layouts: map[types.Type]*layout{}, shared: map[*types.Var]bool{},
		globals: map[*types.Var]unsafe.Pointer{}, funcs: map[funcKey]*function{},
		info: &types.Info{Types: map[ast.Expr]types.TypeAndValue{}, Defs: map[*ast.Ident]types.Object{}, Uses: map[*ast.Ident]types.Object{},
			Selections: map[*ast.SelectorExpr]*types.Selection{}, Instances: map[*ast.Ident]types.Instance{}, Implicits: map[ast.Node]types.Object{}}}
	defer func() {
		switch fault := recover().(type) {
		case nil:
		case *Error:
			m, err = nil, fault
		default:
			m, err = nil, &Error{Line: c.line(), Text: fmt.Sprint(fault), Checker: true}
		}
	}()
	known := importer{}
	for _, p := range packages {
		if _, err := c.check(p.Path, p.Source, known, true); err != nil {
			return nil, fmt.Errorf("package %s: %w", p.Path, err)
		}
		for name, native := range p.Natives {
			c.natives[p.Path+"."+name] = native
		}
		for name, native := range p.Fast {
			c.fast[p.Path+"."+name] = native
		}
		for name := range p.Fixed {
			c.fixed[p.Path+"."+name] = true
		}
	}
	pkg, err := c.check("main", source, known, false)
	if err != nil {
		return nil, err
	}
	for _, name := range pkg.Scope().Names() {
		if fn, ok := pkg.Scope().Lookup(name).(*types.Func); ok && fn.Signature().TypeParams() == nil {
			c.m.names[name] = c.function(fn, nil)
			c.m.takesOf[name] = parameters(fn.Signature())
		}
		if k, ok := pkg.Scope().Lookup(name).(*types.Const); ok {
			if v := constant.ToFloat(k.Val()); v.Kind() == constant.Float {
				c.m.numbers[name], _ = constant.Float64Val(v)
			}
		}
	}
	c.finish()
	return c.m, nil
}

// check reads a file of a package, works out its types and sees to its variables.
func (c *compiler) check(path, source string, known importer, host bool) (*types.Package, error) {
	file, err := parser.ParseFile(c.files, "", source, parser.SkipObjectResolution)
	if err != nil {
		return nil, parseError(err)
	}
	if err := c.refuse(file); err != nil {
		return nil, err
	}
	if at := longText(file); at.IsValid() {
		return nil, &Error{Line: c.files.Position(at).Line, Text: ErrMemory}
	}
	var first error
	config := types.Config{Importer: known, Sizes: types.SizesFor("gc", "amd64"), Error: func(err error) {
		// Functions of the host have no body here.
		if first != nil || host && strings.Contains(err.Error(), "missing function body") {
			return
		}
		var bad types.Error
		if errors.As(err, &bad) {
			first = &Error{Line: c.files.Position(bad.Pos).Line, Text: bad.Msg, Checker: true}
			return
		}
		first = &Error{Text: err.Error(), Checker: true}
	}}
	c.info.InitOrder = nil
	pkg, _ := config.Check(path, c.files, []*ast.File{file}, c.info)
	if first != nil {
		return nil, first
	}
	known[path] = pkg
	for _, decl := range file.Decls {
		if decl, ok := decl.(*ast.FuncDecl); ok {
			if fn, ok := c.info.Defs[decl.Name].(*types.Func); ok {
				c.decls[fn] = decl
			}
		}
	}
	c.share(file)
	for _, name := range pkg.Scope().Names() {
		if v, ok := pkg.Scope().Lookup(name).(*types.Var); ok {
			c.at = v.Pos()
			l := c.layout(v.Type())
			c.globals[v] = reflect.New(l.rt).UnsafePointer()
		}
	}
	for _, set := range c.info.InitOrder {
		c.initVariables(set)
	}
	return pkg, nil
}

// parseError is the first error of the parser.
func parseError(err error) error {
	var list scanner.ErrorList
	if errors.As(err, &list) && len(list) > 0 {
		return &Error{Line: list[0].Pos.Line, Text: list[0].Msg, Checker: true}
	}
	return &Error{Text: err.Error(), Checker: true}
}

// refuse finds what programs may not have, before the types are worked out.
func (c *compiler) refuse(file *ast.File) (err error) {
	depth := 0
	no := func(n ast.Node, what string) {
		if err == nil {
			err = &Error{Line: c.files.Position(n.Pos()).Line, Text: ErrUnsupported, Args: []any{what}}
		}
	}
	ast.Inspect(file, func(n ast.Node) bool {
		if n == nil {
			depth--
			return true
		}
		if depth++; depth > maxNesting {
			no(n, "code nested this deep")
		}
		switch n := n.(type) {
		case *ast.GoStmt:
			no(n, "go")
		case *ast.DeferStmt:
			no(n, "defer")
		case *ast.SelectStmt:
			no(n, "select")
		case *ast.SendStmt, *ast.ChanType:
			no(n, "chan")
		case *ast.TypeSwitchStmt, *ast.TypeAssertExpr:
			no(n, "interface")
		case *ast.BranchStmt:
			if n.Tok == token.GOTO || n.Tok == token.FALLTHROUGH {
				no(n, n.Tok.String())
			}
		}
		if err != nil {
			depth--
			return false
		}
		return true
	})
	return err
}

// parameters writes the types a function takes, without results.
func parameters(sig *types.Signature) string {
	text := ""
	for v := range sig.Params().Variables() {
		if text != "" {
			text += ", "
		}
		text += types.TypeString(v.Type(), func(p *types.Package) string { return p.Name() })
	}
	if sig.Results().Len() > 0 {
		text += " and returns"
	}
	return text
}

// longText finds text put together of constants to more than maxText bytes. Go's type
// checker would work it out, and a few lines that each double it fill any memory.
func longText(file *ast.File) (at token.Pos) {
	consts, sizes := map[string][]ast.Expr{}, map[string]int{}
	ast.Inspect(file, func(n ast.Node) bool {
		if spec, ok := n.(*ast.ValueSpec); ok {
			for i, name := range spec.Names {
				if i < len(spec.Values) {
					consts[name.Name] = append(consts[name.Name], spec.Values[i])
				}
			}
		}
		return true
	})
	var size func(e ast.Expr) int
	size = func(e ast.Expr) int {
		switch e := e.(type) {
		case *ast.BasicLit:
			if e.Kind == token.STRING {
				return len(e.Value)
			}
		case *ast.ParenExpr:
			return size(e.X)
		case *ast.CallExpr:
			if len(e.Args) == 1 {
				return size(e.Args[0])
			}
		case *ast.BinaryExpr:
			if e.Op == token.ADD {
				return min(size(e.X)+size(e.Y), 2*maxText)
			}
		case *ast.Ident:
			if known, ok := sizes[e.Name]; ok {
				return known
			}
			sizes[e.Name] = 0
			most := 0
			for _, value := range consts[e.Name] {
				most = max(most, size(value))
			}
			sizes[e.Name] = most
			return most
		}
		return 0
	}
	ast.Inspect(file, func(n ast.Node) bool {
		if e, ok := n.(*ast.BinaryExpr); ok && !at.IsValid() && size(e) > maxText {
			at = e.Pos()
		}
		return !at.IsValid()
	})
	return at
}

// share finds the variables that outlive their frame or are reached from elsewhere:
// those a closure uses, and those whose address is taken.
func (c *compiler) share(file *ast.File) {
	owner := map[*types.Var]ast.Node{}
	var walk func(n, in ast.Node)
	// root is the variable a part of which an expression names.
	var root func(e ast.Expr) *types.Var
	root = func(e ast.Expr) *types.Var {
		switch e := e.(type) {
		case *ast.ParenExpr:
			return root(e.X)
		case *ast.Ident:
			v, _ := c.info.ObjectOf(e).(*types.Var)
			return v
		case *ast.SelectorExpr:
			if s := c.info.Selections[e]; s != nil && !isPointer(c.info.TypeOf(e.X)) {
				return root(e.X)
			}
		case *ast.IndexExpr:
			if t := c.info.TypeOf(e.X); t != nil {
				if _, array := t.Underlying().(*types.Array); array {
					return root(e.X)
				}
			}
		}
		return nil
	}
	walk = func(n, in ast.Node) {
		ast.Inspect(n, func(n ast.Node) bool {
			switch n := n.(type) {
			case *ast.FuncDecl:
				if n != in {
					walk(n, n)
					return false
				}
			case *ast.FuncLit:
				if n != in {
					walk(n, n)
					return false
				}
			case *ast.Ident:
				if v, ok := c.info.Defs[n].(*types.Var); ok {
					owner[v] = in
				} else if v, ok := c.info.Uses[n].(*types.Var); ok {
					if of, known := owner[v]; known && of != in {
						c.shared[v] = true
					}
				}
			case *ast.UnaryExpr:
				if n.Op == token.AND {
					if v := root(n.X); v != nil {
						c.shared[v] = true
					}
				}
			case *ast.SliceExpr:
				if _, array := c.info.TypeOf(n.X).Underlying().(*types.Array); array {
					if v := root(n.X); v != nil {
						c.shared[v] = true
					}
				}
			case *ast.SelectorExpr:
				// A method of the pointer takes the address by itself.
				if s := c.info.Selections[n]; s != nil && s.Kind() == types.MethodVal {
					if isPointer(s.Obj().(*types.Func).Signature().Recv().Type()) && !isPointer(s.Recv()) {
						if v := root(n.X); v != nil {
							c.shared[v] = true
						}
					}
				}
			}
			return true
		})
	}
	walk(file, file)
}

func isPointer(t types.Type) bool {
	if t == nil {
		return false
	}
	_, is := t.Underlying().(*types.Pointer)
	return is
}

// generic reports whether a type has a type parameter in it.
func (c *compiler) generic(t types.Type) bool {
	switch t := types.Unalias(t).(type) {
	case *types.TypeParam:
		return true
	case *types.Pointer:
		return c.generic(t.Elem())
	case *types.Slice:
		return c.generic(t.Elem())
	case *types.Array:
		return c.generic(t.Elem())
	case *types.Map:
		return c.generic(t.Key()) || c.generic(t.Elem())
	case *types.Signature:
		return c.genericTuple(t.Params()) || c.genericTuple(t.Results())
	case *types.Struct:
		for f := range t.Fields() {
			if c.generic(f.Type()) {
				return true
			}
		}
	case *types.Named:
		// One declared in a generic function may name its parameters.
		return c.env != nil && t.Obj().Parent() != nil && t.Obj().Pkg() != nil && t.Obj().Parent() != t.Obj().Pkg().Scope()
	}
	return false
}

func (c *compiler) genericTuple(t *types.Tuple) bool {
	for v := range t.Variables() {
		if c.generic(v.Type()) {
			return true
		}
	}
	return false
}

// subst puts the types in for the type parameters.
func (c *compiler) subst(t types.Type) types.Type {
	if len(c.env) == 0 {
		return t
	}
	switch u := types.Unalias(t).(type) {
	case *types.TypeParam:
		if of := c.env[u]; of != nil {
			return of
		}
	case *types.Pointer:
		return types.NewPointer(c.subst(u.Elem()))
	case *types.Slice:
		return types.NewSlice(c.subst(u.Elem()))
	case *types.Array:
		return types.NewArray(c.subst(u.Elem()), u.Len())
	case *types.Map:
		return types.NewMap(c.subst(u.Key()), c.subst(u.Elem()))
	case *types.Signature:
		return types.NewSignatureType(nil, nil, nil, c.substTuple(u.Params()), c.substTuple(u.Results()), u.Variadic())
	}
	return t
}

func (c *compiler) substTuple(t *types.Tuple) *types.Tuple {
	vars := make([]*types.Var, 0, t.Len())
	for v := range t.Variables() {
		vars = append(vars, types.NewParam(v.Pos(), v.Pkg(), v.Name(), c.subst(v.Type())))
	}
	return types.NewTuple(vars...)
}

// under is the form of the type of an expression.
func (c *compiler) under(e ast.Expr) types.Type { return c.typeOf(e).Underlying() }

func (c *compiler) typeOf(e ast.Expr) types.Type {
	t := c.info.TypeOf(e)
	if t == nil {
		c.at = e.Pos()
		c.fail("this expression")
	}
	return c.subst(t)
}

// unit is the function that is compiled.
type unit struct {
	fn     *function
	parent *unit
	vars   map[*types.Var]uintptr
	// caps are the variables it has from around it.
	caps  []*types.Var
	named bool
	// types and vars of the results, as declared.
	types    []types.Type
	declared []*types.Var
	loops    []loop
	label    string
}

type loop struct {
	name string
	id   int
}

// signature lays out the parameters and then the results of a function, the same way
// for all that have its type.
func (c *compiler) signature(fn *function, sig *types.Signature) {
	lay := func(t types.Type) slot {
		l := c.layout(t)
		return slot{at: fn.parts.add(l), of: l}
	}
	if recv := sig.Recv(); recv != nil {
		fn.params = append(fn.params, lay(recv.Type()))
	}
	for v := range sig.Params().Variables() {
		fn.params = append(fn.params, lay(v.Type()))
	}
	for v := range sig.Results().Variables() {
		fn.results = append(fn.results, lay(v.Type()))
	}
}

// nativeName is how the host names a function.
func nativeName(of *types.Func) string {
	name := of.Pkg().Path() + "."
	if recv := of.Signature().Recv(); recv != nil {
		t := recv.Type()
		if p, ok := t.(*types.Pointer); ok {
			t = p.Elem()
		}
		if named, ok := t.(*types.Named); ok {
			name += named.Obj().Name() + "."
		}
	}
	return name + of.Name()
}

// function is a declared function for some types, which is compiled later on.
func (c *compiler) function(of *types.Func, targs []types.Type) *function {
	key := funcKey{of: of}
	for _, t := range targs {
		key.args += types.TypeString(t, nil) + ";"
	}
	if fn := c.funcs[key]; fn != nil {
		return fn
	}
	if len(c.funcs) > 5000 {
		c.fail("this many functions")
	}
	fn := &function{name: of.Name()}
	c.funcs[key] = fn
	was, sig := c.env, of.Signature()
	c.env = nil
	if params := sig.TypeParams(); params != nil {
		c.env = map[*types.TypeParam]types.Type{}
		for i := range params.Len() {
			c.env[params.At(i)] = targs[i]
		}
	}
	env := c.env
	c.signature(fn, sig)
	c.env = was
	decl := c.decls[of]
	if decl == nil || decl.Body == nil {
		if fn.native = c.natives[nativeName(of)]; fn.native == nil {
			c.fail("%s", of.Name())
		}
		c.settle(fn)
		return fn
	}
	c.queue = append(c.queue, func() {
		was, at := c.env, c.at
		c.env = env
		c.body(&unit{fn: fn, vars: map[*types.Var]uintptr{}}, decl.Recv, decl.Type, decl.Body)
		c.env, c.at = was, at
	})
	return fn
}

// finish compiles all that is asked for.
func (c *compiler) finish() {
	for len(c.queue) > 0 {
		next := c.queue[0]
		c.queue = c.queue[1:]
		next()
	}
}

// body compiles a function whose signature is laid out.
func (c *compiler) body(u *unit, recv *ast.FieldList, kind *ast.FuncType, body *ast.BlockStmt) {
	fn := u.fn
	next := 0
	name := func(list *ast.FieldList, slots []slot, result bool) {
		if list == nil {
			return
		}
		for _, f := range list.List {
			for _, name := range f.Names {
				at := slots[next]
				next++
				v, ok := c.info.Defs[name].(*types.Var)
				if result {
					u.named = true
				}
				if !ok {
					if result {
						fn.before = append(fn.before, func(fr *frame) { at.of.zero(unsafe.Add(fr.mem, at.at)) })
					}
					continue
				}
				if !c.shared[v] {
					u.vars[v] = at.at
					if result {
						fn.before = append(fn.before, func(fr *frame) { at.of.zero(unsafe.Add(fr.mem, at.at)) })
					}
					continue
				}
				box, line := fn.parts.add(pointerLayout), c.files.Position(name.Pos()).Line
				u.vars[v] = box
				fn.before = append(fn.before, func(fr *frame) {
					to := fr.m.alloc(at.of, line)
					if !result {
						at.of.copyTo(to, unsafe.Add(fr.mem, at.at))
					}
					*(*unsafe.Pointer)(unsafe.Add(fr.mem, box)) = to
				})
				if result {
					fn.after = append(fn.after, func(fr *frame) {
						at.of.copyTo(unsafe.Add(fr.mem, at.at), *(*unsafe.Pointer)(unsafe.Add(fr.mem, box)))
					})
				}
			}
			if len(f.Names) == 0 {
				next++
			}
		}
	}
	if kind.Results != nil {
		for _, f := range kind.Results.List {
			for i := range max(len(f.Names), 1) {
				u.types = append(u.types, c.subst(c.info.TypeOf(f.Type)))
				var v *types.Var
				if i < len(f.Names) {
					v, _ = c.info.Defs[f.Names[i]].(*types.Var)
				}
				u.declared = append(u.declared, v)
			}
		}
	}
	name(recv, fn.params, false)
	name(kind.Params, fn.params, false)
	next = 0
	name(kind.Results, fn.results, true)
	fn.body = c.block(u, body.List)
	c.settle(fn)
}

// settle fixes the memory of a function's calls once all of it is compiled.
func (c *compiler) settle(fn *function) {
	if fn.parts.size > maxFrame {
		c.fail("more than %d bytes of variables in a function", maxFrame)
	}
	fn.memory = fn.parts.done()
}

var (
	pointerLayout = &layout{class: classPointer, rt: pointerType, pointers: true, size: pointerType.Size()}
	floatLayout   = &layout{class: classFloat, basic: types.Float64, rt: basicTypes[types.Float64], size: 8}
	intLayout     = &layout{class: classInt, basic: types.Int, rt: basicTypes[types.Int], size: 8}
	boolLayout    = &layout{class: classBool, basic: types.Bool, rt: basicTypes[types.Bool], size: 1}
)

// initVariables sets variables of the program as it starts.
func (c *compiler) initVariables(set *types.Initializer) {
	c.at = set.Rhs.Pos()
	fn := &function{name: "init"}
	u := &unit{fn: fn, vars: map[*types.Var]uintptr{}}
	line := c.line()
	if len(set.Lhs) == 1 {
		v := set.Lhs[0]
		into, to := c.convert(u, set.Rhs, v.Type()).into(), c.globals[v]
		if to == nil {
			to = reflect.New(c.layout(v.Type()).rt).UnsafePointer()
		}
		fn.body = func(fr *frame) ctl { into(fr, to); return ctlNext }
	} else {
		parts, results := c.several(u, set.Rhs)
		fn.body = func(fr *frame) ctl {
			g := parts(fr)
			for i, v := range set.Lhs {
				if to := c.globals[v]; to != nil {
					results[i].of.copyTo(to, unsafe.Add(g.mem, results[i].at))
				}
			}
			g.fn.leave(g)
			return ctlNext
		}
	}
	c.settle(fn)
	c.m.inits = append(c.m.inits, func() {
		fr := fn.enter(c.m, line)
		fn.run(fr)
		fn.leave(fr)
	})
}
