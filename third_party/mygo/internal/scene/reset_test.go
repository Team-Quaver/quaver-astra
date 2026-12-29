package scene

import (
	"reflect"
	"testing"
	"unsafe"
)

// TestOpPointers checks that Op and Glyph hold no pointers at all, so copying
// them uses fast pointer-free memmove and Reset only clears Scene.Images.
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
			t.Errorf("%s holds a pointer (%s), breaking pointer-free Op/Glyph", path, ty)
		}
	}
	walk(reflect.TypeFor[Op](), "Op")
	walk(reflect.TypeFor[Glyph](), "Glyph")
	if sz := unsafe.Sizeof(Op{}); sz > 200 {
		t.Errorf("sizeof(Op) = %d, want <= 200", sz)
	}
	if sz := unsafe.Sizeof(Glyph{}); sz > 40 {
		t.Errorf("sizeof(Glyph) = %d, want <= 40", sz)
	}
	t.Logf("sizeof(Op)=%d sizeof(Glyph)=%d", unsafe.Sizeof(Op{}), unsafe.Sizeof(Glyph{}))
	s := &Scene{}
	idx := s.AddImage(&Image{})
	s.Ops = []Op{{ImageIdx: idx}, {}}
	s.Reset(1, 1, Color{})
	if s.Images[:1][0] != nil {
		t.Error("Reset kept a scene image")
	}
}
