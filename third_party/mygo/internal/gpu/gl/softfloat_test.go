//go:build linux && !android && (amd64 || arm64 || loong64)

package gl

import (
	"go/ast"
	"go/parser"
	"go/token"
	"math"
	"slices"
	"testing"
)

// TestSoftFloatArgs checks the functions softFloatArgs registers on
// 32-bit ARM hand the library each float's bits as an integer.
func TestSoftFloatArgs(t *testing.T) {
	clearColor, uniform2f, uniform1f := glClearColor, glUniform2f, glUniform1f
	defer func() { glClearColor, glUniform2f, glUniform1f = clearColor, uniform2f, uniform1f }()
	got := map[string][]uint32{}
	softFloatArgs(func(f any, name string) {
		switch f := f.(type) {
		case *func(r, g, b, a uint32):
			*f = func(r, g, b, a uint32) { got[name] = []uint32{r, g, b, a} }
		case *func(int32, uint32, uint32):
			*f = func(l int32, x, y uint32) { got[name] = []uint32{uint32(l), x, y} }
		case *func(int32, uint32):
			*f = func(l int32, v uint32) { got[name] = []uint32{uint32(l), v} }
		default:
			t.Fatalf("%s is registered as %T", name, f)
		}
	})
	glClearColor(0.25, 0.5, 0.75, 1)
	glUniform2f(3, 800, 600)
	glUniform1f(4, 2.5)
	bits := math.Float32bits
	want := map[string][]uint32{
		"glClearColor": {bits(0.25), bits(0.5), bits(0.75), bits(1)},
		"glUniform2f":  {3, bits(800), bits(600)},
		"glUniform1f":  {4, bits(2.5)},
	}
	for name, w := range want {
		if !slices.Equal(got[name], w) {
			t.Errorf("%s passed %v, want %v", name, got[name], w)
		}
	}
}

// TestSoftFloatArgsCoversAndroid checks every function of OpenGL ES that
// load_android.go declares with a float parameter is one softFloatArgs
// registers again: one it misses reads zeros on 32-bit ARM.
func TestSoftFloatArgsCoversAndroid(t *testing.T) {
	fset := token.NewFileSet()
	load, err := parser.ParseFile(fset, "load_android.go", nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	soft, err := parser.ParseFile(fset, "softfloat.go", nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	var wrapped []string
	ast.Inspect(soft, func(n ast.Node) bool {
		if a, ok := n.(*ast.AssignStmt); ok {
			for _, l := range a.Lhs {
				if id, ok := l.(*ast.Ident); ok {
					wrapped = append(wrapped, id.Name)
				}
			}
		}
		return true
	})
	n := 0
	ast.Inspect(load, func(n0 ast.Node) bool {
		v, ok := n0.(*ast.ValueSpec)
		if !ok {
			return true
		}
		f, ok := v.Type.(*ast.FuncType)
		if !ok {
			return true
		}
		for _, p := range f.Params.List {
			if id, ok := p.Type.(*ast.Ident); ok && (id.Name == "float32" || id.Name == "float64") {
				n++
				if name := v.Names[0].Name; !slices.Contains(wrapped, name) {
					t.Errorf("%s takes a float, which softFloatArgs does not pass as an integer", name)
				}
				break
			}
		}
		return true
	})
	if n == 0 {
		t.Fatal("found no function taking a float in load_android.go")
	}
}
