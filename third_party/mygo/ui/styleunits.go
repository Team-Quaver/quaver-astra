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
// from cstyle (internal/styleattr/units.go), which styleUnits derives
// again in TestStyleUnits: a table out of date fails it, rather than
// have attributes write in the wrong place.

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

// styleUnits returns the units of cstyle, in order, its mask's offset,
// and the words of cstyle that hold pointers.
func styleUnits() (units []namedUnit, maskAt uintptr, ptrs []bool) {
	t := reflect.TypeFor[cstyle]()
	ptrs = make([]bool, t.Size()/8)
	var mark func(t reflect.Type, at uintptr)
	mark = func(t reflect.Type, at uintptr) {
		switch t.Kind() {
		case reflect.Struct:
			for i := range t.NumField() {
				mark(t.Field(i).Type, at+t.Field(i).Offset)
			}
		case reflect.Array:
			for i := range t.Len() {
				mark(t.Elem(), at+uintptr(i)*t.Elem().Size())
			}
		case reflect.Pointer, reflect.UnsafePointer, reflect.Map, reflect.Chan, reflect.Func:
			ptrs[at/8] = true
		case reflect.String, reflect.Slice:
			ptrs[at/8] = true
		case reflect.Interface:
			ptrs[at/8], ptrs[at/8+1] = true, true
		}
	}
	mark(t, 0)
	kind := func(f reflect.StructField) styleattr.UnitKind {
		switch {
		case f.Type == reflect.TypeFor[*cstyle]():
			return styleattr.UnitState
		case f.Type.Kind() == reflect.String:
			return styleattr.UnitString
		case f.Type.Kind() == reflect.Interface:
			return styleattr.UnitInterface
		case f.Type.Kind() == reflect.Pointer,
			f.Type.Kind() == reflect.Struct && f.Type.Size() == 8 && ptrs[f.Offset/8]:
			return styleattr.UnitPointer
		}
		for w := f.Offset / 8; w <= (f.Offset+f.Type.Size()-1)/8; w++ {
			if ptrs[w] {
				panic("ui: a style's field " + f.Name + " holds pointers among other values")
			}
		}
		return styleattr.UnitBytes
	}
	for i := range t.NumField() {
		f := t.Field(i)
		switch {
		case f.Type.Size() == 0:
			// The field that makes cstyle not comparable.
		case f.Name == "set":
			maskAt = f.Offset
		case f.Type == reflect.TypeFor[style.Edges]():
			for _, side := range [...]string{"Top", "Right", "Bottom", "Left"} {
				sf, _ := f.Type.FieldByName(side)
				units = append(units, unit(f.Name+side, f.Offset+sf.Offset, sf.Type.Size(), styleattr.UnitBytes))
			}
			sf, _ := f.Type.FieldByName("set")
			units = append(units, unit(f.Name+"Flags", f.Offset+sf.Offset, f.Type.Size()-sf.Offset, styleattr.UnitBytes))
		case f.Type == reflect.TypeFor[style.Transform]():
			for j := range f.Type.NumField() {
				sf := f.Type.Field(j)
				units = append(units, unit("Pose"+sf.Name, f.Offset+sf.Offset, sf.Type.Size(), styleattr.UnitBytes))
			}
		default:
			units = append(units, unit(f.Name, f.Offset, f.Type.Size(), kind(f)))
		}
	}
	return units, maskAt, ptrs
}

// checkStyleUnits panics if the table of units package styleattr holds is
// not cstyle's.
func checkStyleUnits() {
	units, maskAt, ptrs := styleUnits()
	if len(units) != len(styleattr.Units) || maskAt != styleattr.OffSet ||
		unsafe.Sizeof(cstyle{}) != styleattr.Size || unsafe.Sizeof(styleattr.Mem{}) != styleattr.Size {
		panic("ui: internal/styleattr/units.go is out of date: go test ./ui -run TestStyleUnits -update")
	}
	for i, u := range units {
		if u.Unit != styleattr.Units[i] || u.name != styleattr.UnitNames[i] {
			panic("ui: internal/styleattr/units.go is out of date at " + u.name + ": go test ./ui -run TestStyleUnits -update")
		}
	}
	mem := reflect.TypeFor[styleattr.Mem]()
	for i := range mem.NumField() {
		f := mem.Field(i)
		p := f.Type.Kind() == reflect.UnsafePointer
		for w := f.Offset / 8; w < (f.Offset+f.Type.Size())/8; w++ {
			if ptrs[w] != p {
				panic("ui: internal/styleattr/units.go is out of date (Mem): go test ./ui -run TestStyleUnits -update")
			}
		}
	}
}
