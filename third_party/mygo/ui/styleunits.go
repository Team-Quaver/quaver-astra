package ui

import (
	"reflect"
	"unsafe"

	"github.com/egoist/mygo/internal/styleattr"
	"github.com/egoist/mygo/style"
)

// The units of a resolved style (cstyle) are what package style's
// attributes write and what merges copy one by one: a field each, but
// for edges, set by side (PaddingTop), and a pose, set by part
// (Translate, Scale). Package styleattr holds them as a table generated
// from cstyle (internal/styleattr/units*.go: what all targets share,
// and the offsets of 64-bit and of 32-bit ones), which styleUnits
// derives again in TestStyleUnits: a table out of date fails it, rather
// than have attributes write in the wrong place.

// A namedUnit is a unit with its name (styleattr.UnitNames).
type namedUnit struct {
	name string
	styleattr.Unit
}

// unit returns the unit named name at off, size bytes large, of kind k.
func unit(name string, off, size uintptr, k styleattr.UnitKind) namedUnit {
	if off+size > 0xffff {
		panic("ui: cstyle's unit " + name + " lies past what styleattr.Unit holds")
	}
	return namedUnit{name, styleattr.Unit{Off: uint16(off), Size: uint16(size), Kind: k}}
}

// A typeLayout is where a target lays types out: the size of its words
// (pointers), types' sizes and their fields' offsets. hostLayout is this
// program's; TestStyleUnits makes the other targets' to write their
// units.
type typeLayout struct {
	word   uintptr
	size   func(t reflect.Type) uintptr
	offset func(t reflect.Type, i int) uintptr
}

// hostLayout is how this program lays types out, as reflect tells.
var hostLayout = typeLayout{
	word:   unsafe.Sizeof(uintptr(0)),
	size:   reflect.Type.Size,
	offset: func(t reflect.Type, i int) uintptr { return t.Field(i).Offset },
}

// styleUnits returns the units of cstyle laid out by l, in order, its
// mask's offset, and the words of cstyle that hold pointers.
func styleUnits(l typeLayout) (units []namedUnit, maskAt uintptr, ptrs []bool) {
	t := reflect.TypeFor[cstyle]()
	w := l.word
	ptrs = make([]bool, l.size(t)/w)
	var mark func(t reflect.Type, at uintptr)
	mark = func(t reflect.Type, at uintptr) {
		switch t.Kind() {
		case reflect.Struct:
			for i := range t.NumField() {
				mark(t.Field(i).Type, at+l.offset(t, i))
			}
		case reflect.Array:
			for i := range t.Len() {
				mark(t.Elem(), at+uintptr(i)*l.size(t.Elem()))
			}
		case reflect.Pointer, reflect.UnsafePointer, reflect.Map, reflect.Chan, reflect.Func:
			ptrs[at/w] = true
		case reflect.String, reflect.Slice:
			ptrs[at/w] = true
		case reflect.Interface:
			ptrs[at/w], ptrs[at/w+1] = true, true
		}
	}
	mark(t, 0)
	kind := func(f reflect.StructField, off uintptr) styleattr.UnitKind {
		size := l.size(f.Type)
		switch {
		case f.Type == reflect.TypeFor[*cstyle]():
			return styleattr.UnitState
		case f.Type.Kind() == reflect.String:
			return styleattr.UnitString
		case f.Type.Kind() == reflect.Interface:
			return styleattr.UnitInterface
		case f.Type.Kind() == reflect.Pointer,
			f.Type.Kind() == reflect.Struct && size == w && ptrs[off/w]:
			return styleattr.UnitPointer
		}
		for i := off / w; i <= (off+size-1)/w; i++ {
			if ptrs[i] {
				panic("ui: a style's field " + f.Name + " holds pointers among other values")
			}
		}
		return styleattr.UnitBytes
	}
	for i := range t.NumField() {
		f := t.Field(i)
		off, size := l.offset(t, i), l.size(f.Type)
		switch {
		case size == 0:
			// The field that makes cstyle not comparable.
		case f.Name == "set":
			maskAt = off
		case f.Type == reflect.TypeFor[style.Edges]():
			for _, side := range [...]string{"Top", "Right", "Bottom", "Left"} {
				sf, _ := f.Type.FieldByName(side)
				units = append(units, unit(f.Name+side, off+l.offset(f.Type, sf.Index[0]), l.size(sf.Type), styleattr.UnitBytes))
			}
			sf, _ := f.Type.FieldByName("set")
			at := l.offset(f.Type, sf.Index[0])
			units = append(units, unit(f.Name+"Flags", off+at, size-at, styleattr.UnitBytes))
		case f.Type == reflect.TypeFor[style.Transform]():
			for j := range f.Type.NumField() {
				sf := f.Type.Field(j)
				units = append(units, unit("Pose"+sf.Name, off+l.offset(f.Type, j), l.size(sf.Type), styleattr.UnitBytes))
			}
		default:
			units = append(units, unit(f.Name, off, size, kind(f, off)))
		}
	}
	return units, maskAt, ptrs
}

// checkStyleUnits panics if the table of units package styleattr holds is
// not cstyle's.
func checkStyleUnits() {
	units, maskAt, ptrs := styleUnits(hostLayout)
	if len(units) != len(styleattr.Units) || maskAt != styleattr.OffSet ||
		unsafe.Sizeof(cstyle{}) != styleattr.Size || unsafe.Sizeof(styleattr.Mem{}) != styleattr.Size {
		panic("ui: internal/styleattr's units are out of date: go test ./ui -run TestStyleUnits -update")
	}
	for i, u := range units {
		if u.Unit != styleattr.Units[i] || u.name != styleattr.UnitNames[i] {
			panic("ui: internal/styleattr's units are out of date at " + u.name + ": go test ./ui -run TestStyleUnits -update")
		}
	}
	mem := reflect.TypeFor[styleattr.Mem]()
	for i := range mem.NumField() {
		f := mem.Field(i)
		p := f.Type.Kind() == reflect.UnsafePointer
		for w := f.Offset / hostLayout.word; w < (f.Offset+f.Type.Size())/hostLayout.word; w++ {
			if ptrs[w] != p {
				panic("ui: internal/styleattr's units are out of date (Mem): go test ./ui -run TestStyleUnits -update")
			}
		}
	}
}
