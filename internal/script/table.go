package script

import (
	"go/ast"
	"go/types"
	"reflect"
	"slices"
	"unsafe"
)

func arrayOfPointers(count int) reflect.Type { return reflect.ArrayOf(count, pointerType) }

// key is a value as the key of a map.
func (c *compiler) key(v value) func(*frame) any {
	switch v.of.class {
	case classFloat:
		return func(fr *frame) any { return v.float(fr) }
	case classInt:
		return func(fr *frame) any { return v.whole(fr) }
	case classBool:
		return func(fr *frame) any { return v.truth(fr) }
	case classString:
		return func(fr *frame) any { return v.text(fr) }
	}
	c.fail("a map with these keys")
	return nil
}

// keyInto writes a key back to a variable.
func keyInto(l *layout, key any, to unsafe.Pointer) {
	switch key := key.(type) {
	case float64:
		if l.basic == types.Float32 {
			*(*float32)(to) = float32(key)
			return
		}
		*(*float64)(to) = key
	case int64:
		l.storeInt(to, key)
	case bool:
		*(*bool)(to) = key
	case string:
		*(*string)(to) = key
	}
}

// place is where the element of a key lies, which is new if there was none.
func (t *table) place(fr *frame, key any, l *layout, line int) unsafe.Pointer {
	if t == nil {
		panic(nilError(line))
	}
	if at := t.at[key]; at != nil {
		return at
	}
	fr.m.takes(64, line)
	at := fr.m.alloc(l, line)
	t.at[key] = at
	t.keys = append(t.keys, key)
	return at
}

func (t *table) delete(fr *frame, key any) {
	if t.at[key] == nil {
		return
	}
	delete(t.at, key)
	fr.m.moves(16 * int64(len(t.keys)))
	t.keys = slices.DeleteFunc(t.keys, func(other any) bool { return other == key })
}

// mapIndex is the element of a map, and what tells whether there is one.
func (c *compiler) mapIndex(u *unit, e *ast.IndexExpr, t *types.Map, line int) (value, func(*frame) bool) {
	l, get := c.layout(t.Elem()), c.expr(u, e.X).ptr
	key := c.key(c.convert(u, e.Index, t.Key()))
	none, found := u.fn.parts.add(l), u.fn.parts.add(boolLayout)
	v := valueAt(l, func(fr *frame) unsafe.Pointer {
		if t := (*table)(get(fr)); t != nil {
			if at := t.at[key(fr)]; at != nil {
				*(*bool)(unsafe.Add(fr.mem, found)) = true
				return at
			}
		}
		*(*bool)(unsafe.Add(fr.mem, found)) = false
		at := unsafe.Add(fr.mem, none)
		l.zero(at)
		return at
	})
	return v, func(fr *frame) bool { return *(*bool)(unsafe.Add(fr.mem, found)) }
}

func (c *compiler) mapLiteral(u *unit, e *ast.CompositeLit, t *types.Map, line int) value {
	l := c.layout(t.Elem())
	type entry struct {
		key  func(*frame) any
		into func(*frame, unsafe.Pointer)
	}
	var entries []entry
	for _, x := range e.Elts {
		kv := x.(*ast.KeyValueExpr)
		entries = append(entries, entry{c.key(c.convert(u, kv.Key, t.Key())), c.convert(u, kv.Value, t.Elem()).into()})
	}
	return value{of: pointerLayout, ptr: func(fr *frame) unsafe.Pointer {
		fr.m.takes(64, line)
		made := &table{at: make(map[any]unsafe.Pointer, len(entries))}
		for _, x := range entries {
			x.into(fr, made.place(fr, x.key(fr), l, line))
		}
		return unsafe.Pointer(made)
	}}
}

// MapOf goes through a map from strings to slices of numbers, which is what the
// host's functions take.
func MapOf(at unsafe.Pointer, each func(key string, value []float64)) {
	t := *(**table)(at)
	if t == nil {
		return
	}
	for _, key := range t.keys {
		name, _ := key.(string)
		each(name, Floats(t.at[key]))
	}
}

// Floats are the numbers of a slice that lies at a place.
func Floats(at unsafe.Pointer) []float64 { return Items[float64](at) }

// Items are the elements of a slice whose type is laid out as T is.
func Items[T any](at unsafe.Pointer) []T {
	s := *(*Slice)(at)
	return unsafe.Slice((*T)(s.Data), s.Len)
}
