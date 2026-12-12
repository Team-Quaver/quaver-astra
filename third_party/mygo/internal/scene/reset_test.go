package scene

import (
	"reflect"
	"testing"
)

// TestOpPointers checks that an op's one pointer is its Image, which
// Reset lets go of: a field holding another needs letting go of there.
func TestOpPointers(t *testing.T) {
	var walk func(ty reflect.Type, path string)
	walk = func(ty reflect.Type, path string) {
		switch ty.Kind() {
		case reflect.Struct:
			for i := range ty.NumField() {
				walk(ty.Field(i).Type, path+"."+ty.Field(i).Name)
			}
		case reflect.Array:
			walk(ty.Elem(), path+"[]")
		case reflect.Pointer, reflect.Slice, reflect.Map, reflect.Chan, reflect.Func, reflect.Interface, reflect.String, reflect.UnsafePointer:
			if path != "Op.Image" {
				t.Errorf("%s holds a pointer (%s), which Reset keeps", path, ty)
			}
		}
	}
	walk(reflect.TypeFor[Op](), "Op")
	s := &Scene{Ops: []Op{{Image: &Image{}}, {}}}
	s.Reset(1, 1, Color{})
	if s.Ops[:2][0].Image != nil {
		t.Error("Reset kept an op's image")
	}
}
