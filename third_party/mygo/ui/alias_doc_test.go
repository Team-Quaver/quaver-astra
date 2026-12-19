package ui

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The methods of a type ui names by an alias of a type of an internal
// package (Signal, Memo, Set…) are listed in the alias's doc, a line
// each: go doc shows an alias without the methods of what it names,
// which its users could not look up in an internal package.
func TestAliasesListTheirMethods(t *testing.T) {
	ui := parseDir(t, ".")
	imports := map[string]string{} // the name of an internal package in ui → its directory
	for _, f := range ui {
		for _, im := range f.Imports {
			p := strings.Trim(im.Path.Value, `"`)
			if rest, ok := strings.CutPrefix(p, "github.com/egoist/mygo/internal/"); ok {
				name := filepath.Base(p)
				if im.Name != nil {
					name = im.Name.Name
				}
				imports[name] = filepath.Join("..", "internal", rest)
			}
		}
	}
	methods := map[string]map[string][]string{} // directory → type → its exported methods
	methodsOf := func(dir, typ string) []string {
		if methods[dir] == nil {
			methods[dir] = map[string][]string{}
			for _, f := range parseDir(t, dir) {
				for _, d := range f.Decls {
					fn, ok := d.(*ast.FuncDecl)
					if !ok || fn.Recv == nil || !fn.Name.IsExported() {
						continue
					}
					methods[dir][recvName(fn.Recv.List[0].Type)] = append(methods[dir][recvName(fn.Recv.List[0].Type)], fn.Name.Name)
				}
				// The methods of an interface.
				ast.Inspect(f, func(n ast.Node) bool {
					ts, ok := n.(*ast.TypeSpec)
					if !ok {
						return true
					}
					if it, ok := ts.Type.(*ast.InterfaceType); ok {
						for _, m := range it.Methods.List {
							for _, name := range m.Names {
								if name.IsExported() {
									methods[dir][ts.Name.Name] = append(methods[dir][ts.Name.Name], name.Name)
								}
							}
						}
					}
					return false
				})
			}
		}
		return methods[dir][typ]
	}
	for _, f := range ui {
		for _, d := range f.Decls {
			gd, ok := d.(*ast.GenDecl)
			if !ok || gd.Tok != token.TYPE {
				continue
			}
			for _, s := range gd.Specs {
				ts := s.(*ast.TypeSpec)
				if !ts.Assign.IsValid() || !ts.Name.IsExported() {
					continue
				}
				target := ts.Type
				if ix, ok := target.(*ast.IndexExpr); ok {
					target = ix.X
				}
				if ix, ok := target.(*ast.IndexListExpr); ok {
					target = ix.X
				}
				sel, ok := target.(*ast.SelectorExpr)
				if !ok {
					continue
				}
				dir, ok := imports[sel.X.(*ast.Ident).Name]
				if !ok {
					continue
				}
				doc := ts.Doc.Text()
				if doc == "" {
					doc = gd.Doc.Text()
				}
				// NativeWebView's method is MyGo's own, taking a window's
				// connection, for no app to call.
				if ts.Name.Name == "NativeWebView" {
					continue
				}
				for _, m := range methodsOf(dir, sel.Sel.Name) {
					if !strings.Contains(doc, "\t"+m+"(") && !strings.Contains(doc, "\t"+m+"[") {
						t.Errorf("the doc of %s does not list its method %s", ts.Name.Name, m)
					}
				}
			}
		}
	}
}

// parseDir parses the Go files of dir but its tests, with their comments.
func parseDir(t *testing.T, dir string) []*ast.File {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	var out []*ast.File
	fset := token.NewFileSet()
	for _, e := range entries {
		n := e.Name()
		if !strings.HasSuffix(n, ".go") || strings.HasSuffix(n, "_test.go") {
			continue
		}
		f, err := parser.ParseFile(fset, filepath.Join(dir, n), nil, parser.ParseComments)
		if err != nil {
			t.Fatal(err)
		}
		out = append(out, f)
	}
	return out
}

// recvName returns the name of the type of a method's receiver.
func recvName(x ast.Expr) string {
	for {
		switch v := x.(type) {
		case *ast.StarExpr:
			x = v.X
		case *ast.IndexExpr:
			x = v.X
		case *ast.IndexListExpr:
			x = v.X
		case *ast.Ident:
			return v.Name
		default:
			return ""
		}
	}
}
