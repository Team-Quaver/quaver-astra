package spirv

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/egoist/mygo/internal/shader"
	"github.com/egoist/mygo/internal/shaderir"
)

// corpusSource is a shader of the repository's tests.
type corpusSource struct {
	name, src string
}

// corpus returns the shaders that the tests of package shader, ui/shader
// and shaderir compile: the sources of internal/shader/testdata, and every
// string of their tests that is a Go file of package main.
func corpus(t *testing.T) []corpusSource {
	t.Helper()
	var out []corpusSource
	files, err := filepath.Glob(filepath.Join("..", "..", "shader", "testdata", "*.go"))
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range files {
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		out = append(out, corpusSource{"testdata/" + filepath.Base(f), string(b)})
	}
	var tests []string
	for _, dir := range []string{
		filepath.Join("..", "..", "shader"),
		filepath.Join("..", "..", "..", "ui", "shader"),
		filepath.Join(".."),
		filepath.Join("..", "interp"),
	} {
		fs, err := filepath.Glob(filepath.Join(dir, "*_test.go"))
		if err != nil {
			t.Fatal(err)
		}
		tests = append(tests, fs...)
	}
	fset := token.NewFileSet()
	for _, f := range tests {
		file, err := parser.ParseFile(fset, f, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		ast.Inspect(file, func(n ast.Node) bool {
			lit, ok := n.(*ast.BasicLit)
			if !ok || lit.Kind != token.STRING {
				return true
			}
			s, err := strconv.Unquote(lit.Value)
			if err != nil || !strings.Contains(s, "package main") {
				return true
			}
			pos := fset.Position(lit.Pos())
			out = append(out, corpusSource{fmt.Sprintf("%s:%d", filepath.Base(pos.Filename), pos.Line), s})
			return true
		})
	}
	return out
}

// effectEntries are ui/shader's entry points of effects, and how its
// Fragment calls them.
var effectEntries = map[string]string{
	"ColorEffect":      "return ColorEffect(q, layerAt(q))",
	"DistortionEffect": "return layerSample(DistortionEffect(q))",
	"LayerEffect":      "return LayerEffect(q)",
}

var entryDecl = regexp.MustCompile(`(?m)^func (Fragment|ColorEffect|DistortionEffect|LayerEffect)\(`)

// compileCorpus compiles a source as ui/shader does (shader.CompileFragment,
// with an effect's entry point wrapped), or as Ebitengine's Kage
// (shader.Compile), and reports whether it is MyGo's.
func compileCorpus(src string) (*shaderir.Program, bool, error) {
	full := src
	if m := entryDecl.FindAllStringSubmatch(src, -1); len(m) == 1 {
		if wrap, ok := effectEntries[m[0][1]]; ok {
			full += "\nfunc Fragment(dst vec4, pos vec2) vec4 {\n\tq := pos - " + shader.LayerInsetUniform + "/pixelScale()\n\t" + wrap + "\n}\n"
		}
	}
	if p, err := shader.CompileFragment([]byte(full)); err == nil {
		return p, true, nil
	}
	p, err := shader.Compile([]byte(src+vertexFor(src)), "Vertex", "Fragment", 0)
	return p, false, err
}

// vertexFor returns a vertex entry point that gives Ebitengine's Fragment
// of src its varyings, its parameters after the first, unless src has
// one: the vertex entry point decides them.
func vertexFor(src string) string {
	f, err := parser.ParseFile(token.NewFileSet(), "", src, 0)
	if err != nil {
		return ""
	}
	var frag *ast.FuncDecl
	for _, d := range f.Decls {
		if fd, ok := d.(*ast.FuncDecl); ok {
			switch fd.Name.Name {
			case "Vertex":
				return ""
			case "Fragment":
				frag = fd
			}
		}
	}
	if frag == nil {
		return ""
	}
	var types []string
	for _, fl := range frag.Type.Params.List {
		n := max(len(fl.Names), 1)
		for range n {
			types = append(types, src[fl.Type.Pos()-1:fl.Type.End()-1])
		}
	}
	if len(types) == 0 {
		return ""
	}
	var params, names []string
	for i, t := range types {
		params = append(params, fmt.Sprintf("v%d %s", i, t))
		names = append(names, fmt.Sprintf("v%d", i))
	}
	return fmt.Sprintf("\nfunc Vertex(%s) (%s) {\n\treturn %s\n}\n", strings.Join(params, ", "), strings.Join(types, ", "), strings.Join(names, ", "))
}

// TestCorpus compiles every shader of the repository's tests that
// compiles, both as an effect (Effect) where it is MyGo's and with all its
// functions, and validates the modules.
func TestCorpus(t *testing.T) {
	stub := stubModule(t)
	var n, effects int
	for _, s := range corpus(t) {
		p, mygo, err := compileCorpus(s.src)
		if err != nil {
			continue
		}
		n++
		if mygo {
			effects++
		}
		t.Run(s.name, func(t *testing.T) {
			t.Parallel()
			if mygo {
				w, err := Effect(p, stub, Options{Instance: shader.InstanceUniform})
				if err != nil {
					t.Fatal(err)
				}
				validate(t, w)
			}
			w, err := compile(p, stub, Options{Instance: shader.InstanceUniform}, true)
			if err != nil {
				t.Fatal(err)
			}
			validate(t, w)
		})
	}
	t.Logf("%d shaders, %d of them effects", n, effects)
	if n < 100 {
		t.Errorf("only %d shaders compiled", n)
	}
}
