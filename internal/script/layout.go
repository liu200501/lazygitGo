// Package script runs small programs written in Go that come from elsewhere, such
// as the background effects a user pastes in. They are checked by go/types and then
// compiled to closures, and run in the memory of the app, but they reach nothing of
// it: all they can call are the functions the host gives them. How much they work
// and how much memory they take is limited.
//
// It is Go without goroutines, channels, interfaces, defer, goto and packages other
// than the host's. Generic functions work, generic types do not.
package script

import (
	"go/types"
	"math"
	"reflect"
	"unsafe"
)

// class is how a value is passed about.
type class uint8

const (
	classFloat class = iota
	classInt
	classBool
	classString
	// classPointer is a pointer, a function or a map.
	classPointer
	classSlice
	// classMemory is a struct or an array, which is worked on where it lies.
	classMemory
)

// Slice is a slice of any type, laid out as Go's own.
type Slice struct {
	Data     unsafe.Pointer
	Len, Cap int
}

// layout is how values of a type lie in memory.
type layout struct {
	class class
	basic types.BasicKind
	rt    reflect.Type
	size  uintptr
	// pointers is set where the collector has to look into it.
	pointers bool
	// elem is that of a slice, an array or a map.
	elem   *layout
	count  int
	fields []field
	// parts are the fields it has, with those of its fields.
	parts int
}

type field struct {
	at uintptr
	of *layout
}

var (
	pointerType = reflect.TypeFor[unsafe.Pointer]()
	sliceType   = reflect.TypeFor[Slice]()
)

var basicTypes = map[types.BasicKind]reflect.Type{
	types.Bool: reflect.TypeFor[bool](), types.String: reflect.TypeFor[string](),
	types.Float64: reflect.TypeFor[float64](), types.Float32: reflect.TypeFor[float32](),
	types.Int: reflect.TypeFor[int64](), types.Int64: reflect.TypeFor[int64](), types.Int32: reflect.TypeFor[int32](),
	types.Int16: reflect.TypeFor[int16](), types.Int8: reflect.TypeFor[int8](),
	types.Uint: reflect.TypeFor[uint64](), types.Uint64: reflect.TypeFor[uint64](), types.Uint32: reflect.TypeFor[uint32](),
	types.Uint16: reflect.TypeFor[uint16](), types.Uint8: reflect.TypeFor[uint8](),
}

const (
	// maxType is the size of the largest struct or array, in bytes: one is copied in a
	// single step. What is larger goes into a slice.
	maxType = 16 << 10
	// maxParts is how many fields and elements a type may have in all.
	maxParts = 4096
	// maxFrame is how much memory the variables of one call may take, in bytes.
	maxFrame = 256 << 10
	// maxText is how long a string may get, in bytes.
	maxText = 64 << 10
)

// layout works out how a type lies in memory, or fails for one that is not
// supported.
func (c *compiler) layout(t types.Type) *layout {
	if l := c.layouts[t]; l != nil {
		return l
	}
	l := c.makeLayout(c.subst(t))
	if l.rt != nil {
		l.size = l.rt.Size()
		if l.size > maxType {
			c.fail("a value of more than %d bytes", maxType)
		}
	}
	if !c.generic(t) {
		c.layouts[t] = l
	}
	return l
}

func (c *compiler) makeLayout(t types.Type) *layout {
	switch u := t.Underlying().(type) {
	case *types.Basic:
		kind := u.Kind()
		switch kind {
		case types.UntypedBool:
			kind = types.Bool
		case types.UntypedInt, types.UntypedRune:
			kind = types.Int
		case types.UntypedFloat:
			kind = types.Float64
		case types.UntypedString:
			kind = types.String
		}
		l := &layout{basic: kind, rt: basicTypes[kind]}
		switch info := types.Typ[kind].Info(); {
		case l.rt == nil:
			c.fail("%s", t.String())
		case info&types.IsFloat != 0:
			l.class = classFloat
		case info&types.IsInteger != 0:
			l.class = classInt
		case info&types.IsBoolean != 0:
			l.class = classBool
		default:
			l.class, l.pointers = classString, true
		}
		return l
	case *types.Pointer, *types.Signature:
		return &layout{class: classPointer, rt: pointerType, pointers: true}
	case *types.Map:
		// What it holds is looked at where it is used: a type may hold itself.
		return &layout{class: classPointer, rt: pointerType, pointers: true}
	case *types.Slice:
		return &layout{class: classSlice, rt: sliceType, pointers: true}
	case *types.Array:
		elem := c.layout(u.Elem())
		if u.Len() > maxParts || int64(elem.size)*u.Len() > maxType {
			c.fail("a value of more than %d bytes", maxType)
		}
		if int(u.Len())*(elem.parts+1) > maxParts {
			c.fail("a type with more than %d fields", maxParts)
		}
		return &layout{class: classMemory, rt: reflect.ArrayOf(int(u.Len()), elem.rt), pointers: elem.pointers, elem: elem, count: int(u.Len()), parts: elem.parts + 1}
	case *types.Struct:
		l := &layout{class: classMemory}
		var parts frameLayout
		for f := range u.Fields() {
			of := c.layout(f.Type())
			l.fields = append(l.fields, field{at: parts.add(of), of: of})
			l.pointers = l.pointers || of.pointers
			if l.parts += of.parts + 1; l.parts > maxParts {
				c.fail("a type with more than %d fields", maxParts)
			}
		}
		l.rt = parts.done()
		return l
	}
	c.fail("%s", types.TypeString(t, func(*types.Package) string { return "" }))
	return nil
}

// frameLayout lays values out one after the other, as a struct does.
type frameLayout struct {
	fields []reflect.StructField
	size   uintptr
}

func (f *frameLayout) add(l *layout) uintptr {
	align := uintptr(l.rt.Align())
	at := (f.size + align - 1) &^ (align - 1)
	f.fields = append(f.fields, reflect.StructField{Name: fieldName(len(f.fields)), Type: l.rt})
	f.size = at + l.rt.Size()
	return at
}

func (f *frameLayout) done() reflect.Type { return reflect.StructOf(f.fields) }

func fieldName(i int) string {
	name := []byte{'F'}
	for ; i > 0; i /= 26 {
		name = append(name, byte('a'+i%26))
	}
	return string(name)
}

// copyTo copies a value. The two may be the same place.
func (l *layout) copyTo(to, from unsafe.Pointer) {
	switch {
	case l.size == 0 || to == from:
	case !l.pointers && l.size == 16:
		*(*[2]uint64)(to) = *(*[2]uint64)(from)
	case !l.pointers:
		copy(unsafe.Slice((*byte)(to), l.size), unsafe.Slice((*byte)(from), l.size))
	case l.class == classPointer:
		*(*unsafe.Pointer)(to) = *(*unsafe.Pointer)(from)
	case l.class == classSlice:
		*(*Slice)(to) = *(*Slice)(from)
	default:
		reflect.NewAt(l.rt, to).Elem().Set(reflect.NewAt(l.rt, from).Elem())
	}
}

// copyMany copies count values, which may overlap.
func (l *layout) copyMany(to, from unsafe.Pointer, count int) {
	if count <= 0 || l.size == 0 {
		return
	}
	if !l.pointers {
		copy(unsafe.Slice((*byte)(to), l.size*uintptr(count)), unsafe.Slice((*byte)(from), l.size*uintptr(count)))
		return
	}
	reflect.Copy(reflect.SliceAt(l.rt, to, count), reflect.SliceAt(l.rt, from, count))
}

func (l *layout) zero(at unsafe.Pointer) {
	switch {
	case l.size == 0:
	case l.size == 8 && !l.pointers:
		*(*uint64)(at) = 0
	case !l.pointers:
		clear(unsafe.Slice((*byte)(at), l.size))
	default:
		reflect.NewAt(l.rt, at).Elem().SetZero()
	}
}

// equal compares two values, which the checker has found comparable.
func (l *layout) equal(a, b unsafe.Pointer) bool {
	switch l.class {
	case classFloat:
		return l.loadFloat(a) == l.loadFloat(b)
	case classInt:
		return l.loadInt(a) == l.loadInt(b)
	case classBool:
		return *(*bool)(a) == *(*bool)(b)
	case classString:
		return *(*string)(a) == *(*string)(b)
	case classPointer:
		return *(*unsafe.Pointer)(a) == *(*unsafe.Pointer)(b)
	}
	for i := range l.count {
		at := uintptr(i) * l.elem.size
		if !l.elem.equal(unsafe.Add(a, at), unsafe.Add(b, at)) {
			return false
		}
	}
	for _, f := range l.fields {
		if !f.of.equal(unsafe.Add(a, f.at), unsafe.Add(b, f.at)) {
			return false
		}
	}
	return true
}

func (l *layout) loadFloat(at unsafe.Pointer) float64 {
	if l.basic == types.Float32 {
		return float64(*(*float32)(at))
	}
	return *(*float64)(at)
}

func (l *layout) loadInt(at unsafe.Pointer) int64 {
	switch l.basic {
	case types.Uint8:
		return int64(*(*uint8)(at))
	case types.Int32:
		return int64(*(*int32)(at))
	case types.Uint32:
		return int64(*(*uint32)(at))
	case types.Int16:
		return int64(*(*int16)(at))
	case types.Uint16:
		return int64(*(*uint16)(at))
	case types.Int8:
		return int64(*(*int8)(at))
	}
	return *(*int64)(at)
}

func (l *layout) storeInt(at unsafe.Pointer, v int64) {
	switch l.basic {
	case types.Uint8, types.Int8:
		*(*uint8)(at) = uint8(v)
	case types.Int32, types.Uint32:
		*(*uint32)(at) = uint32(v)
	case types.Int16, types.Uint16:
		*(*uint16)(at) = uint16(v)
	default:
		*(*int64)(at) = v
	}
}

// unsigned reports whether it is an integer without a sign.
func (l *layout) unsigned() bool { return types.Typ[l.basic].Info()&types.IsUnsigned != 0 }

// bits is how wide an integer is.
func (l *layout) bits() int { return int(l.size) * 8 }

// wrap brings the result of an operation back into the range of the type.
func (l *layout) wrap(v int64) int64 {
	switch l.basic {
	case types.Uint8:
		return int64(uint8(v))
	case types.Int32:
		return int64(int32(v))
	case types.Uint32:
		return int64(uint32(v))
	case types.Int16:
		return int64(int16(v))
	case types.Uint16:
		return int64(uint16(v))
	case types.Int8:
		return int64(int8(v))
	}
	return v
}

// round brings a number to the precision of the type.
func (l *layout) round(v float64) float64 {
	if l.basic == types.Float32 {
		return float64(float32(v))
	}
	return v
}

// intOfFloat is the conversion of a number to an integer, 0 for one that is none.
func (l *layout) intOfFloat(v float64) int64 {
	switch {
	case math.IsNaN(v):
		return 0
	case l.basic == types.Uint64 || l.basic == types.Uint:
		if v >= 1<<63 {
			return int64(uint64(min(v, math.MaxUint64/2*1.99)))
		}
	}
	return l.wrap(int64(min(max(v, math.MinInt64), math.MaxInt64-1024)))
}
