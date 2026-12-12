package uimigrate

import (
	"bytes"
	"fmt"
	"go/ast"
	"go/format"
	"go/parser"
	"go/token"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
)

// Attrs rewrites the ui.Style values of a Go file into style
// attributes: a literal becomes the attributes of its fields
// (ui.Style{Gap: 8, Hover: &ui.Style{…}} is s.Of(s.Gap(8), s.Hover(…)), and
// given to Style, its attributes themselves), With and Styles become
// s.Of, the type becomes s.Attr, a function given to Style becomes
// s.Dynamic, a field set on a style variable a bundle over it, and the
// types package style renamed follow (s.Pose{…} is s.Transform{…}). In
// package ui itself, the type becomes the engine's resolved style,
// cstyle, but in exported APIs and functions returning literals.
//
// It works on syntax alone, and leaves what it cannot say (a field read
// from a style, a variable of a renamed type given as a field) for the
// compiler to point at. A file with nothing to rewrite is returned as it
// is, so that it runs again over code rewritten already.
func Attrs(filename string, src []byte) ([]byte, bool, error) {
	fs := token.NewFileSet()
	f, err := parser.ParseFile(fs, filename, src, parser.ParseComments|parser.SkipObjectResolution)
	if err != nil {
		return nil, false, err
	}
	m := newAttrMig(fs, src, f)
	if m == nil {
		return src, false, nil
	}
	m.filename = filename
	out := m.file()
	if bytes.Equal(out, src) {
		return src, false, nil
	}
	if m.renames = m.shadowing(filename); m.renames != nil {
		// The attributes written where a local variable takes the name
		// of package style call it: it gets another name.
		out = m.file()
	}
	fixed, err := m.fixImports(filename, out)
	if err != nil {
		return nil, false, fmt.Errorf("%s: %w\n%s", filename, err, out)
	}
	out = fixed
	return out, !bytes.Equal(out, src), nil
}

// attrMig is the rewrite of a file.
type attrMig struct {
	fs  *token.FileSet
	src []byte
	f   *ast.File
	// ui is the file's name for package ui, "" in package ui; inUI says
	// the file is in package ui.
	ui   string
	inUI bool
	// called are the expressions called, as the function LivePose is
	// and the type LivePose is not.
	called map[ast.Expr]bool
	// funcs and readers are the variables of functions, and of signals
	// and memos, giving styles.
	funcs, readers map[string]bool
	// makers are the file's functions returning a style, and dynMakers
	// those returning a function giving styles.
	makers, dynMakers map[string]bool
	// test says the file is a test, whose styles are the app's.
	test bool
	// s is its name for package style, and addS says it must import it
	// so.
	s    string
	addS bool
	// vars are the names of variables of the type Style, whose fields
	// set are rewritten.
	vars map[string]bool
	// notStyles are the names declared with a type that is not Style,
	// whose With is not Style.With.
	notStyles map[string]bool
	// api says a type Style written now is in an exported API of package
	// ui, which takes attributes.
	api bool
	// names are the identifiers that declare names.
	names map[*ast.Ident]bool
	// exportedType says the type declared now is exported.
	exportedType bool
	// resultLits are the function types whose results are literals.
	resultLits map[*ast.FuncType]bool
	// nils are the nils returned for a *Style, none: no attribute.
	nils map[*ast.Ident]bool
	// filename is the file's, others the fields of the types of the
	// fields Style its package declares that are not ui's (otherStyles).
	filename string
	others   map[string]bool
	// sites are the offsets of what the rewrite changed, and renames the
	// new names of the identifiers at offsets, of local variables that
	// would hide package style there.
	sites   []int
	renames map[int]string
}

const (
	uiImport    = "github.com/egoist/mygo/ui"
	styleImport = "github.com/egoist/mygo/style"
)

func newAttrMig(fs *token.FileSet, src []byte, f *ast.File) *attrMig {
	m := &attrMig{fs: fs, src: src, f: f, vars: map[string]bool{}, notStyles: map[string]bool{}, resultLits: map[*ast.FuncType]bool{}}
	m.inUI = f.Name.Name == "ui" && importName(f, uiImport) == ""
	m.test = strings.HasSuffix(fs.File(f.Pos()).Name(), "_test.go")
	if !m.inUI {
		m.ui = importName(f, uiImport)
		if m.ui == "" || m.ui == "_" || m.ui == "." {
			if importName(f, styleImport) == "" {
				return nil
			}
			m.ui = "\x00" // no package ui, but style's renamed types
		}
	}
	m.s = importName(f, styleImport)
	if m.s == "" {
		m.s = "s"
		// Package ui names it style, as its own files do, and a test of
		// it declares s.
		if m.inUI || declares(f, "s") {
			m.s = "style"
		}
		m.addS = true
	}
	m.collect()
	return m
}

// declares reports whether f declares a name anywhere.
func declares(f *ast.File, name string) bool {
	found := false
	ast.Inspect(f, func(n ast.Node) bool {
		if id, ok := n.(*ast.Ident); ok && id.Name == name {
			found = true
		}
		return !found
	})
	return found
}

// isStyle reports whether e is the type Style.
func (m *attrMig) isStyle(e ast.Expr) bool {
	switch x := e.(type) {
	case *ast.SelectorExpr:
		id, ok := x.X.(*ast.Ident)
		return ok && !m.inUI && id.Name == m.ui && x.Sel.Name == "Style"
	case *ast.Ident:
		return m.inUI && x.Name == "Style"
	case *ast.ParenExpr:
		return m.isStyle(x.X)
	}
	return false
}

// styleLit returns the literal of a Style e is, or &Style{…}.
func (m *attrMig) styleLit(e ast.Expr) (*ast.CompositeLit, bool) {
	switch x := e.(type) {
	case *ast.CompositeLit:
		if x.Type != nil && m.isStyle(x.Type) {
			return x, true
		}
	case *ast.UnaryExpr:
		if x.Op == token.AND {
			return m.styleLit(x.X)
		}
	case *ast.ParenExpr:
		return m.styleLit(x.X)
	}
	return nil, false
}

// collect finds the variables of the type Style, and the functions whose
// results are literals of it.
func (m *attrMig) collect() {
	m.names = map[*ast.Ident]bool{}
	m.called = map[ast.Expr]bool{}
	m.funcs, m.readers = map[string]bool{}, map[string]bool{}
	m.makers, m.dynMakers = map[string]bool{}, map[string]bool{}
	for _, d := range m.f.Decls {
		if fd, ok := d.(*ast.FuncDecl); ok && fd.Recv == nil && m.returnsStyle(fd.Type) {
			m.makers[fd.Name.Name] = true
		}
		if fd, ok := d.(*ast.FuncDecl); ok && fd.Recv == nil && m.returnsStyleFunc(fd.Type) {
			m.dynMakers[fd.Name.Name] = true
		}
	}
	ast.Inspect(m.f, func(n ast.Node) bool {
		if c, ok := n.(*ast.CallExpr); ok {
			m.called[c.Fun] = true
		}
		switch x := n.(type) {
		case *ast.FuncDecl:
			m.names[x.Name] = true
		case *ast.TypeSpec:
			m.names[x.Name] = true
		case *ast.LabeledStmt:
			m.names[x.Label] = true
		case *ast.BranchStmt:
			if x.Label != nil {
				m.names[x.Label] = true
			}
		}
		switch x := n.(type) {
		case *ast.Field:
			for _, id := range x.Names {
				m.names[id] = true
			}
		case *ast.ValueSpec:
			for _, id := range x.Names {
				m.names[id] = true
			}
		case *ast.AssignStmt:
			if x.Tok == token.DEFINE {
				for _, e := range x.Lhs {
					if id, ok := e.(*ast.Ident); ok {
						m.names[id] = true
					}
				}
			}
		}
		switch x := n.(type) {
		case *ast.ValueSpec:
			if x.Type != nil && m.isStyle(unstar(x.Type)) {
				for _, id := range x.Names {
					m.vars[id.Name] = true
				}
			} else if x.Type != nil {
				for _, id := range x.Names {
					m.notStyles[id.Name] = true
				}
			}
			for i, v := range x.Values {
				if _, ok := m.styleLit(v); ok && i < len(x.Names) {
					m.vars[x.Names[i].Name] = true
				}
			}
		case *ast.AssignStmt:
			if x.Tok == token.DEFINE {
				for i, v := range x.Rhs {
					id, ok := x.Lhs[min(i, len(x.Lhs)-1)].(*ast.Ident)
					if !ok {
						continue
					}
					if _, ok := m.styleLit(v); ok || m.styleCopy(v) {
						m.vars[id.Name] = true
					}
					if m.isStyleFunc(v) {
						m.funcs[id.Name] = true
					}
					if f, ok := v.(*ast.FuncLit); ok && m.returnsStyleFunc(f.Type) {
						m.dynMakers[id.Name] = true
					}
					if m.styleReader(v) {
						m.readers[id.Name] = true
					}
				}
			}
		case *ast.Field:
			if m.isStyle(unstar(x.Type)) {
				for _, id := range x.Names {
					m.vars[id.Name] = true
				}
			} else {
				for _, id := range x.Names {
					m.notStyles[id.Name] = true
				}
			}
			if ft, ok := x.Type.(*ast.FuncType); ok && m.returnsStyle(ft) {
				for _, id := range x.Names {
					m.funcs[id.Name] = true
				}
			}
		case *ast.FuncDecl:
			m.markResults(x.Type, x.Body)
		case *ast.FuncLit:
			m.markResults(x.Type, x.Body)
		}
		return true
	})
	if m.inUI && !m.test {
		// The engine's styles are not the app's.
		m.vars = map[string]bool{}
	}
}

// markResults notes that the function of t returns style literals.
func (m *attrMig) markResults(t *ast.FuncType, body *ast.BlockStmt) {
	if body == nil || t.Results == nil || len(t.Results.List) != 1 || !m.isStyle(unstar(t.Results.List[0].Type)) {
		return
	}
	_, ptr := t.Results.List[0].Type.(*ast.StarExpr)
	ast.Inspect(body, func(n ast.Node) bool {
		switch x := n.(type) {
		case *ast.FuncLit:
			return false
		case *ast.ReturnStmt:
			if len(x.Results) == 1 {
				if id, ok := x.Results[0].(*ast.Ident); ok && ptr && id.Name == "nil" {
					if m.nils == nil {
						m.nils = map[*ast.Ident]bool{}
					}
					m.nils[id] = true
				}
				if _, ok := m.styleLit(x.Results[0]); ok {
					m.resultLits[t] = true
				}
				if c, ok := x.Results[0].(*ast.CallExpr); ok && m.isWith(c) {
					m.resultLits[t] = true
				}
			}
		}
		return true
	})
}

func unstar(e ast.Expr) ast.Expr {
	if s, ok := e.(*ast.StarExpr); ok {
		return s.X
	}
	return e
}

// isWith reports whether c is a call of Style.With: not of a With of a
// variable, parameter or field the file declares of another type.
func (m *attrMig) isWith(c *ast.CallExpr) bool {
	sel, ok := c.Fun.(*ast.SelectorExpr)
	if !ok || sel.Sel.Name != "With" || len(c.Args) != 1 {
		return false
	}
	var name string
	switch x := sel.X.(type) {
	case *ast.Ident:
		name = x.Name
	case *ast.SelectorExpr:
		name = x.Sel.Name
	}
	return !m.notStyles[name] || m.vars[name]
}

func (m *attrMig) off(p token.Pos) int { return m.fs.Position(p).Offset }

// text returns the source between two positions.
func (m *attrMig) text(from, to token.Pos) string { return string(m.src[m.off(from):m.off(to)]) }

// file returns the file rewritten.
func (m *attrMig) file() []byte {
	var b bytes.Buffer
	b.Write(m.src[:m.off(m.f.Package)])
	b.WriteString(m.render(m.f))
	b.Write(m.src[m.off(m.f.End()):])
	return b.Bytes()
}

// render returns the source of n rewritten.
func (m *attrMig) render(n ast.Node) string {
	if t, ok := m.rewrite(n); ok {
		return t
	}
	return m.splice(n)
}

// splice returns the source of n with its parts rewritten.
func (m *attrMig) splice(n ast.Node) string {
	var b strings.Builder
	pos := n.Pos()
	ast.Inspect(n, func(c ast.Node) bool {
		if c == nil || c == n {
			return true
		}
		if t, ok := m.rewrite(c); ok {
			b.WriteString(m.text(pos, c.Pos()))
			b.WriteString(t)
			if t != m.text(c.Pos(), c.End()) {
				m.sites = append(m.sites, m.off(c.Pos()))
			}
			pos = c.End()
			return false
		}
		return true
	})
	b.WriteString(m.text(pos, n.End()))
	return b.String()
}

// styleMethods are the methods taking the attributes of a literal
// themselves.
var attrMethods = map[string]bool{"Style": true, "BaseStyle": true, "baseStyle": true, "ChildExit": true}

// rewrite returns what n becomes, if it is rewritten.
func (m *attrMig) rewrite(n ast.Node) (string, bool) {
	switch x := n.(type) {
	case *ast.FuncDecl:
		if m.inUI {
			m.api = ast.IsExported(x.Name.Name) && (x.Recv == nil || exportedRecv(x.Recv))
			t := m.splice(x)
			m.api = false
			return t, true
		}
	case *ast.FuncType:
		if m.resultLits[x] {
			return m.funcType(x), true
		}
	case *ast.BlockStmt, *ast.FuncLit:
		if m.inUI && m.api {
			// The body of an exported function is the engine's.
			m.api = false
			t := m.splice(n)
			m.api = true
			return t, true
		}
	case *ast.TypeSpec:
		if m.inUI && x.Name.Name == "Style" {
			// The engine's resolved style.
			return "cstyle" + m.splice(&ast.ParenExpr{Lparen: x.Name.End(), X: x.Type, Rparen: x.End() - 1}), true
		}
		if m.inUI {
			m.exportedType = ast.IsExported(x.Name.Name)
			t := m.splice(x)
			m.exportedType = false
			return t, true
		}
	case *ast.StructType:
		if m.inUI && x.Fields != nil {
			// An exported field of an exported type is the app's.
			var b strings.Builder
			pos := x.Pos()
			api := m.api
			for _, fd := range x.Fields.List {
				b.WriteString(m.text(pos, fd.Pos()))
				m.api = m.exportedType && (fd.Names == nil || ast.IsExported(fd.Names[0].Name))
				b.WriteString(m.render(fd))
				pos = fd.End()
			}
			m.api = api
			b.WriteString(m.text(pos, x.End()))
			return b.String(), true
		}
	case *ast.CompositeLit:
		if x.Type != nil && m.isStyle(x.Type) {
			if m.engine() && len(x.Elts) == 0 {
				return "cstyle{}", true // the engine's
			}
			return m.value(m.literal(x)), true
		}
		if x.Type != nil && m.styleContainer(x.Type) {
			return m.container(x), true
		}
		if t, ok := m.renamedLit(x); ok {
			return t, true
		}
	case *ast.UnaryExpr:
		if lit, ok := m.styleLit(x); ok && x.Op == token.AND {
			return m.value(m.literal(lit)), true
		}
	case *ast.StarExpr:
		if m.isStyle(x.X) {
			// A *Style in a test of package ui is one the engine resolved.
			if m.engine() || m.inUI && m.test {
				return "*cstyle", true
			}
			return m.typeName(), true
		}
	case *ast.SelectorExpr:
		if id, ok := x.X.(*ast.Ident); ok {
			if n, ok := m.renames[m.off(id.Pos())]; ok {
				// A field of a local variable renamed, not package style.
				return n + m.text(x.X.End(), x.Sel.Pos()) + x.Sel.Name, true
			}
		}
		if m.isStyle(x) {
			return m.typeName(), true
		}
		if t, ok := m.read(x); ok {
			return t, true
		}
		if t, ok := m.renamedType(x); ok {
			return t, true
		}
		return m.render(x.X) + m.text(x.X.End(), x.Sel.Pos()) + x.Sel.Name, true
	case *ast.Ident:
		if n, ok := m.renames[m.off(x.Pos())]; ok {
			return n, true
		}
		if m.isStyle(x) && !m.names[x] {
			return m.typeName(), true
		}
		if m.nils[x] {
			return m.typeName() + "{}", true
		}
		// The type LivePose, not the function the rewrite calls so.
		if m.inUI && x.Name == "LivePose" && !m.names[x] && !m.called[x] {
			return "AnimatedPose", true
		}
	case *ast.KeyValueExpr:
		// A key is a name, not the type.
		if id, ok := x.Key.(*ast.Ident); ok {
			return id.Name + m.text(x.Key.End(), x.Value.Pos()) + m.render(x.Value), true
		}
	case *ast.CallExpr:
		return m.call(x)
	case *ast.AssignStmt:
		return m.assign(x)
	}
	return "", false
}

// exportedRecv reports whether a method's receiver is of an exported
// type.
func exportedRecv(r *ast.FieldList) bool {
	if len(r.List) == 0 {
		return false
	}
	t := unstar(r.List[0].Type)
	switch x := t.(type) {
	case *ast.IndexExpr:
		t = x.X
	case *ast.IndexListExpr:
		t = x.X
	}
	id, ok := t.(*ast.Ident)
	return ok && ast.IsExported(id.Name) && id.Name != "Style"
}

// engine reports whether a Style here is the engine's resolved style:
// in package ui, out of its API and its tests, which write as apps do.
func (m *attrMig) engine() bool { return m.inUI && !m.api && !m.test }

// typeName returns what the type Style becomes here.
func (m *attrMig) typeName() string {
	if m.engine() {
		return "cstyle"
	}
	return m.s + ".Attr"
}

// funcType returns a function type whose result becomes attributes.
func (m *attrMig) funcType(t *ast.FuncType) string {
	r := t.Results.List[0]
	return m.text(t.Pos(), r.Type.Pos()) + m.s + ".Attr" + m.text(r.Type.End(), t.End())
}

// styleContainer reports whether t is a slice, an array or a map of
// Style, whose elided literals are styles.
func (m *attrMig) styleContainer(t ast.Expr) bool {
	switch x := t.(type) {
	case *ast.ArrayType:
		return m.isStyle(unstar(x.Elt))
	case *ast.MapType:
		return m.isStyle(unstar(x.Value))
	}
	return false
}

// container returns a literal of a container of styles, its elements
// rewritten.
func (m *attrMig) container(x *ast.CompositeLit) string {
	var b strings.Builder
	b.WriteString(m.render(x.Type))
	pos := x.Lbrace
	for _, e := range x.Elts {
		v := e
		if kv, ok := e.(*ast.KeyValueExpr); ok {
			v = kv.Value
		}
		b.WriteString(m.text(pos, v.Pos()))
		if lit, ok := v.(*ast.CompositeLit); ok && lit.Type == nil {
			b.WriteString(m.value(m.literal(lit)))
		} else if u, ok := v.(*ast.UnaryExpr); ok && u.Op == token.AND {
			if lit, ok := u.X.(*ast.CompositeLit); ok && lit.Type == nil {
				b.WriteString(m.value(m.literal(lit)))
			} else {
				b.WriteString(m.render(v))
			}
		} else {
			b.WriteString(m.render(v))
		}
		pos = v.End()
	}
	b.WriteString(m.text(pos, x.End()))
	return b.String()
}

// value returns attributes as one value.
func (m *attrMig) value(attrs []string) string {
	switch len(attrs) {
	case 0:
		return m.s + ".Attr{}"
	case 1:
		return strings.TrimPrefix(attrs[0], "\n")
	}
	return m.s + ".Of(" + join(attrs) + ")"
}

// attrs returns the attributes a style expression is.
func (m *attrMig) attrs(e ast.Expr) []string {
	if lit, ok := m.styleLit(e); ok {
		return m.literal(lit)
	}
	switch x := e.(type) {
	case *ast.CallExpr:
		if m.isWith(x) {
			return append(m.attrs(x.Fun.(*ast.SelectorExpr).X), m.attrs(x.Args[0])...)
		}
		if m.isStyles(x) {
			var out []string
			for _, a := range x.Args {
				out = append(out, m.attrs(a)...)
			}
			return out
		}
	case *ast.ParenExpr:
		return m.attrs(x.X)
	case *ast.Ident:
		if x.Name == "nil" {
			return nil
		}
	}
	return []string{m.render(e)}
}

// isStyles reports whether c is a call of ui.Styles.
func (m *attrMig) isStyles(c *ast.CallExpr) bool {
	switch f := c.Fun.(type) {
	case *ast.SelectorExpr:
		id, ok := f.X.(*ast.Ident)
		return ok && !m.inUI && id.Name == m.ui && f.Sel.Name == "Styles"
	case *ast.Ident:
		return m.inUI && f.Name == "Styles"
	}
	return false
}

// call rewrites calls of With, Styles and Style, and of the methods that
// became attributes.
func (m *attrMig) call(c *ast.CallExpr) (string, bool) {
	if m.isWith(c) || m.isStyles(c) {
		return m.value(m.attrs(c)), true
	}
	sel, ok := c.Fun.(*ast.SelectorExpr)
	if !ok {
		return "", false
	}
	if id, ok := sel.X.(*ast.Ident); ok && id.Name == m.s {
		// An attribute, though named as a type was.
		return m.text(c.Pos(), c.Lparen) + m.args(c), true
	}
	switch {
	case attrMethods[sel.Sel.Name] && len(c.Args) == 1 && !c.Ellipsis.IsValid():
		arg := c.Args[0]
		var list []string
		switch a := arg.(type) {
		case *ast.FuncLit:
			if m.returnsStyle(a.Type) {
				list = []string{m.s + ".Dynamic(" + m.render(a) + ")"}
			}
		case *ast.Ident:
			// A function or a signal giving styles.
			if m.funcs[a.Name] || m.readers[a.Name] {
				list = []string{m.s + ".Dynamic(" + a.Name + ")"}
			}
		case *ast.SelectorExpr:
			if id, ok := a.X.(*ast.Ident); ok && m.readers[id.Name] && a.Sel.Name == "Get" {
				list = []string{m.s + ".Dynamic(" + id.Name + ")"}
			}
		case *ast.CallExpr:
			// A call making a function giving styles.
			if id, ok := a.Fun.(*ast.Ident); ok && m.dynMakers[id.Name] {
				list = []string{m.s + ".Dynamic(" + m.render(a) + ")"}
			} else if _, ok := m.styleLit(arg); ok || isStyleCall(m, arg) {
				list = m.attrs(arg)
			}
		default:
			if _, ok := m.styleLit(arg); ok || isStyleCall(m, arg) {
				list = m.attrs(arg)
			}
		}
		if list == nil {
			return "", false
		}
		return m.render(sel.X) + m.text(sel.X.End(), sel.Sel.Pos()) + sel.Sel.Name + "(" + join(list) + ")", true
	case (sel.Sel.Name == "Pose" || sel.Sel.Name == "Opacity") && len(c.Args) == 1 && m.ui != "\x00":
		live := "LivePose"
		if sel.Sel.Name == "Opacity" {
			live = "LiveOpacity"
		}
		if !m.inUI {
			live = m.ui + "." + live
		}
		return m.render(sel.X) + m.text(sel.X.End(), sel.Sel.Pos()) + "Style(" + live + "(" + m.render(c.Args[0]) + "))", true
	}
	return "", false
}

// styleCopy reports whether e is a variable of a style, or a call of a
// function of the file returning one.
func (m *attrMig) styleCopy(e ast.Expr) bool {
	switch x := e.(type) {
	case *ast.Ident:
		return m.vars[x.Name]
	case *ast.CallExpr:
		id, ok := x.Fun.(*ast.Ident)
		return ok && m.makers[id.Name]
	}
	return false
}

// returnsStyle reports whether a function of the type t returns a Style
// alone.
func (m *attrMig) returnsStyle(t *ast.FuncType) bool {
	return t.Results != nil && len(t.Results.List) == 1 && len(t.Results.List[0].Names) <= 1 && m.isStyle(unstar(t.Results.List[0].Type))
}

// returnsStyleFunc reports whether a function of the type t returns a
// function returning a Style.
func (m *attrMig) returnsStyleFunc(t *ast.FuncType) bool {
	if t.Results == nil || len(t.Results.List) != 1 || len(t.Results.List[0].Names) > 1 {
		return false
	}
	ft, ok := t.Results.List[0].Type.(*ast.FuncType)
	return ok && m.returnsStyle(ft)
}

// isStyleFunc reports whether e is a function literal returning a Style.
func (m *attrMig) isStyleFunc(e ast.Expr) bool {
	f, ok := e.(*ast.FuncLit)
	return ok && m.returnsStyle(f.Type)
}

// styleReader reports whether e makes a signal or memo of Style:
// NewSignal(Style{…}), NewSignal[Style](…), NewMemo(func() Style {…}).
func (m *attrMig) styleReader(e ast.Expr) bool {
	c, ok := e.(*ast.CallExpr)
	if !ok || len(c.Args) == 0 {
		return false
	}
	fun := c.Fun
	var targ ast.Expr
	if ix, ok := fun.(*ast.IndexExpr); ok {
		fun, targ = ix.X, ix.Index
	}
	name := ""
	switch f := fun.(type) {
	case *ast.Ident:
		name = f.Name
	case *ast.SelectorExpr:
		name = f.Sel.Name
	}
	if name != "NewSignal" && name != "NewMemo" {
		return false
	}
	if targ != nil {
		return m.isStyle(targ)
	}
	_, lit := m.styleLit(c.Args[0])
	return lit || m.isStyleFunc(c.Args[0])
}

// isStyleCall reports whether e is a call of With or Styles.
func isStyleCall(m *attrMig, e ast.Expr) bool {
	c, ok := e.(*ast.CallExpr)
	return ok && (m.isWith(c) || m.isStyles(c))
}

// assign rewrites a field set on a variable of the type Style into a
// bundle over it.
func (m *attrMig) assign(a *ast.AssignStmt) (string, bool) {
	if len(a.Lhs) != len(a.Rhs) || a.Tok != token.ASSIGN {
		return "", false
	}
	// st.A, st.B, o.C = a, b, c: fields of variables of styles, each
	// variable a bundle over itself; and sp.Style.A = a, the field of a
	// style in a field Style, as a Span's.
	var names []string
	attrs := map[string][]string{}
	for i, l := range a.Lhs {
		sel, ok := l.(*ast.SelectorExpr)
		if !ok {
			return "", false
		}
		var name string
		switch x := sel.X.(type) {
		case *ast.Ident:
			if !m.vars[x.Name] {
				return "", false
			}
			name = x.Name
		case *ast.SelectorExpr:
			// Not a state, nor a field of the package's own type of a
			// field Style, as a rich text's paragraph's: theirs.
			if x.Sel.Name != "Style" || styleFields[sel.Sel.Name] == "state" || m.otherStyles()[sel.Sel.Name] {
				return "", false
			}
			name = m.render(x)
		default:
			return "", false
		}
		if _, ok := styleFields[sel.Sel.Name]; !ok {
			return "", false
		}
		f := m.field(sel.Sel.Name, a.Rhs[i], nil)
		if f == nil {
			return "", false
		}
		if _, ok := attrs[name]; !ok {
			names = append(names, name)
		}
		attrs[name] = append(attrs[name], f...)
	}
	var vals []string
	for _, n := range names {
		vals = append(vals, m.s+".Of("+join(append([]string{n}, attrs[n]...))+")")
	}
	return strings.Join(names, ", ") + " = " + strings.Join(vals, ", "), true
}

// literal returns the attributes of the fields of a Style literal.
func (m *attrMig) literal(lit *ast.CompositeLit) []string {
	byName := map[string]ast.Expr{}
	for _, e := range lit.Elts {
		if kv, ok := e.(*ast.KeyValueExpr); ok {
			if id, ok := kv.Key.(*ast.Ident); ok {
				byName[id.Name] = kv.Value
			}
		}
	}
	var out []string
	// A field on a line of its own starts one in the attributes.
	alone := map[string]bool{}
	prev := lit.Lbrace
	add := func(name string, attrs []string) {
		n := len(out)
		out = append(out, attrs...)
		if alone[name] {
			markLine(&out, n)
		}
	}
	for _, e := range lit.Elts {
		nl := m.fs.Position(e.Pos()).Line > m.fs.Position(prev).Line
		prev = e.End()
		kv, ok := e.(*ast.KeyValueExpr)
		if !ok {
			out = append(out, "/* "+m.render(e)+" */")
			continue
		}
		name := kv.Key.(*ast.Ident).Name
		alone[name] = nl
		switch name {
		case "Borders", "Corners", "Shadows":
			continue // after BorderWidth, Radius and Shadow
		case "Shadow":
			add(name, m.shadow(kv.Value, byName["Shadows"]))
			continue
		}
		add(name, m.field(name, kv.Value, byName))
		switch name {
		case "BorderWidth":
			if v, ok := byName["Borders"]; ok {
				out = append(out, m.field("Borders", v, byName)...)
			}
		case "Radius":
			if v, ok := byName["Corners"]; ok {
				out = append(out, m.field("Corners", v, byName)...)
			}
		}
	}
	for _, name := range []string{"Borders", "Corners"} {
		if v, ok := byName[name]; ok {
			other := map[string]string{"Borders": "BorderWidth", "Corners": "Radius"}[name]
			if _, done := byName[other]; !done {
				add(name, m.field(name, v, byName))
			}
		}
	}
	if v, ok := byName["Shadows"]; ok {
		if _, done := byName["Shadow"]; !done {
			add("Shadows", m.shadow(nil, v))
		}
	}
	return out
}

// The fields of Style, and the kind of value each takes.
var styleFields = map[string]string{
	"Direction": "plain", "Reverse": "bool", "Width": "len", "Height": "len", "MinWidth": "len",
	"MinHeight": "len", "MaxWidth": "len", "MaxHeight": "len", "Padding": "edges", "Margin": "edges",
	"PaddingStart": "num", "PaddingEnd": "num", "MarginStart": "num", "MarginEnd": "num",
	"Gap": "num", "GapX": "num", "GapY": "num", "Wrap": "bool", "WrapReverse": "bool", "Grow": "num",
	"NoShrink": "bool", "Basis": "len", "Shrink": "num", "AspectRatio": "num", "Align": "plain", "Justify": "plain", "AlignSelf": "plain",
	"AlignContent": "plain", "Columns": "plain", "Rows": "plain", "JustifyItems": "plain",
	"JustifySelf": "plain", "ColumnStart": "num", "RowStart": "num", "ColumnSpan": "num", "RowSpan": "num",
	"Position": "plain", "Top": "len", "Right": "len", "Bottom": "len", "Left": "len", "Start": "len",
	"End": "len", "Attach": "attach", "ZIndex": "num", "Overflow": "plain", "SnapAlign": "plain",
	"SnapAlignX": "plain", "SnapAlignY": "plain", "Invisible": "bool", "Background": "color",
	"BorderWidth": "num", "Borders": "edges", "BorderStyle": "plain", "BorderColor": "color",
	"Radius": "num", "Corners": "corners", "Gradient": "ui", "BorderGradient": "ui", "Shadow": "shadow",
	"Shadows": "shadow", "ClipInset": "plain", "Opacity": "frac", "Pose": "pose", "BackfaceHidden": "bool",
	"Collapse": "bool", "Cursor": "plain", "Blur": "num", "Font": "string", "FontSize": "num",
	"FontWeight": "plain", "Italic": "bool", "TextAlign": "plain", "TextColor": "color",
	"LineHeight": "num", "LetterSpacing": "num", "MaxLines": "num", "NoWrap": "bool", "SingleLine": "bool", "Underline": "bool",
	"Strikethrough": "bool", "FixedLineHeight": "num", "WavyUnderline": "bool",
	"DottedUnderline": "bool", "DecorationColor": "color", "DecorationThickness": "num",
	"UnderlineOffset": "num", "BaselineShift": "num", "TextBackground": "color", "TextStroke": "ui",
	"TextShadow": "ui", "FontFeatures": "string", "TabSize": "num", "Balance": "bool", "Pretty": "bool",
	"Ellipsis": "string", "SelectionColor": "color", "CaretColor": "color", "PlaceholderColor": "color",
	"CaretWidth": "num", "Hover": "state", "Pressed": "state", "Focused": "state",
	"FocusVisible": "state", "Disabled": "state", "Checked": "state", "Invalid": "state",
	"FocusWithin": "state", "GroupHover": "state", "GroupPressed": "state", "GroupFocusWithin": "state",
	"Enter": "state", "Exit": "state", "Transition": "ui",
	"yieldGrow": "internal", "natural": "internal",
}

// readable are the fields whose reads become s.Resolve(st)'s methods, of
// their attributes' names: the fields of one value.
var readable = func() map[string]bool {
	r := map[string]bool{}
	for f, k := range styleFields {
		switch k {
		case "len", "num", "bool", "color", "string", "plain":
			r[f] = true
		}
	}
	r["Padding"], r["Margin"] = true, true
	delete(r, "WavyUnderline")
	delete(r, "DottedUnderline")
	delete(r, "PaddingStart")
	delete(r, "PaddingEnd")
	delete(r, "MarginStart")
	delete(r, "MarginEnd")
	return r
}()

// attrNames are the attributes of fields named otherwise.
var attrNames = map[string]string{"Start": "InsetStart", "End": "InsetEnd", "Borders": "BorderWidth", "Corners": "Radius"}

// field returns the attributes of a field set to v.
func (m *attrMig) field(name string, v ast.Expr, byName map[string]ast.Expr) []string {
	kind, ok := styleFields[name]
	if !ok {
		return []string{"/* " + name + ": " + m.render(v) + " */"}
	}
	attr := name
	if a, ok := attrNames[name]; ok {
		attr = a
	}
	call := func(args ...string) []string {
		return []string{m.s + "." + attr + "(" + join(args) + ")"}
	}
	if isNil(v) {
		return nil
	}
	if p, ok := v.(*ast.ParenExpr); ok && isZero(p.X) {
		// A zero set, as the migration from methods writes .Radius(0).
		return call(m.render(p.X))
	}
	switch kind {
	case "len":
		if c, ok := m.styleFunc(v, "Px"); ok && len(c.Args) == 1 {
			return call(m.render(c.Args[0]))
		}
		if isZero(v) {
			return nil
		}
		return call(m.render(v))
	case "num", "string", "color", "plain":
		if isZero(v) || m.isEmptyColor(v) {
			return nil
		}
		return call(m.render(v))
	case "bool":
		if id, ok := v.(*ast.Ident); ok && id.Name == "false" {
			return nil
		}
		return call(m.render(v))
	case "frac":
		if c, ok := m.styleFunc(v, "Frac"); ok && len(c.Args) == 1 {
			return call(m.render(c.Args[0]))
		}
		return call(m.render(v))
	case "edges":
		if c, ok := m.styleFunc(v, "Pad"); ok && !c.Ellipsis.IsValid() {
			if len(c.Args) == 0 {
				return call("0")
			}
			return call(m.renderAll(c.Args)...)
		}
		return call(m.render(v))
	case "corners":
		if c, ok := m.styleFunc(v, "Round"); ok && !c.Ellipsis.IsValid() {
			if len(c.Args) == 0 {
				return call("0")
			}
			return call(m.renderAll(c.Args)...)
		}
		return call(m.render(v))
	case "attach":
		return []string{m.render(v)}
	case "pose":
		return m.pose(v)
	case "shadow":
		return m.shadow(v, nil)
	case "state":
		if lit, ok := m.styleLit(v); ok {
			return call(m.literal(lit)...)
		}
		return call(m.attrs(v)...)
	case "ui":
		return m.uiField(name, v)
	case "internal":
		return []string{name + "Attr(" + m.render(v) + ")"}
	}
	return nil
}

// uiField returns the attribute of a field whose value is package ui's.
func (m *attrMig) uiField(name string, v ast.Expr) []string {
	ui := ""
	if !m.inUI {
		ui = m.ui + "."
	}
	switch name {
	case "Gradient":
		return []string{ui + "GradientFill(" + m.render(v) + ")"}
	case "BorderGradient":
		return []string{ui + "BorderGradient(" + m.render(v) + ")"}
	case "Transition":
		return []string{ui + "Animate(" + m.render(v) + ")"}
	case "TextStroke", "TextShadow":
		if c, ok := v.(*ast.CallExpr); ok {
			fn := ""
			switch f := c.Fun.(type) {
			case *ast.SelectorExpr:
				fn = f.Sel.Name
			case *ast.Ident:
				fn = f.Name
			}
			if fn == "New"+name {
				return []string{ui + name + "(" + strings.Join(m.renderAll(c.Args), ", ") + ")"}
			}
		}
		return []string{"/* " + name + ": " + m.render(v) + " */"}
	}
	return nil
}

func (m *attrMig) renderAll(es []ast.Expr) []string {
	out := make([]string, len(es))
	for i, e := range es {
		out[i] = m.render(e)
	}
	return out
}

// styleFunc returns e if it is a call of package style's function name.
func (m *attrMig) styleFunc(e ast.Expr, name string) (*ast.CallExpr, bool) {
	c, ok := e.(*ast.CallExpr)
	if !ok {
		return nil, false
	}
	sel, ok := c.Fun.(*ast.SelectorExpr)
	if !ok {
		return nil, false
	}
	id, ok := sel.X.(*ast.Ident)
	return c, ok && id.Name == m.s && sel.Sel.Name == name
}

// isEmptyColor reports whether e is the zero Color.
func (m *attrMig) isEmptyColor(e ast.Expr) bool {
	lit, ok := e.(*ast.CompositeLit)
	if !ok || len(lit.Elts) != 0 {
		return false
	}
	sel, ok := lit.Type.(*ast.SelectorExpr)
	return ok && sel.Sel.Name == "Color"
}

func isNil(e ast.Expr) bool {
	id, ok := e.(*ast.Ident)
	return ok && id.Name == "nil"
}

// isZero reports whether e is a literal zero, which a Style field took as
// not set.
func isZero(e ast.Expr) bool {
	switch x := e.(type) {
	case *ast.BasicLit:
		switch x.Value {
		case "0", "0.0", "0.", `""`, "``":
			return true
		}
	case *ast.Ident:
		return x.Name == "false"
	}
	return false
}

// pose returns the attributes of a Pose: the parts of a literal's, or
// the whole.
func (m *attrMig) pose(v ast.Expr) []string {
	lit, ok := v.(*ast.CompositeLit)
	if !ok || !m.isStyleType(lit.Type, "Pose") {
		return []string{m.s + ".Pose(" + m.render(v) + ")"}
	}
	parts := map[string]string{}
	simple := len(lit.Elts) > 0
	for _, e := range lit.Elts {
		kv, ok := e.(*ast.KeyValueExpr)
		if !ok {
			simple = false
			break
		}
		name := kv.Key.(*ast.Ident).Name
		switch name {
		case "X", "Y", "XPercent", "YPercent", "Scale", "Rotate":
			parts[name] = m.render(kv.Value)
		default:
			simple = false
		}
	}
	if s, ok := parts["Scale"]; ok && s == "1" && len(parts) == 1 {
		simple = false // the pose that takes another away
	}
	if !simple {
		return []string{m.s + ".Pose(" + m.s + ".Transform" + m.text(lit.Lbrace, lit.End()) + ")"}
	}
	var out []string
	x, hx := parts["X"]
	y, hy := parts["Y"]
	switch {
	case hx && hy:
		out = append(out, m.s+".Translate("+x+", "+y+")")
	case hx:
		out = append(out, m.s+".X("+x+")")
	case hy:
		out = append(out, m.s+".Y("+y+")")
	}
	xp, hxp := parts["XPercent"]
	yp, hyp := parts["YPercent"]
	if hxp || hyp {
		out = append(out, m.s+".TranslatePercent("+or0(xp)+", "+or0(yp)+")")
	}
	if s, ok := parts["Scale"]; ok {
		out = append(out, m.s+".Scale("+s+")")
	}
	if r, ok := parts["Rotate"]; ok {
		out = append(out, m.s+".Rotate("+r+")")
	}
	return out
}

func or0(s string) string {
	if s == "" {
		return "0"
	}
	return s
}

// isStyleType reports whether t is package style's type name.
func (m *attrMig) isStyleType(t ast.Expr, name string) bool {
	sel, ok := t.(*ast.SelectorExpr)
	if !ok {
		return false
	}
	id, ok := sel.X.(*ast.Ident)
	return ok && id.Name == m.s && sel.Sel.Name == name
}

// shadow returns the attribute of a Shadow and Shadows.
func (m *attrMig) shadow(first, rest ast.Expr) []string {
	var list []string
	if first != nil {
		if lit, ok := first.(*ast.CompositeLit); ok && len(lit.Elts) == 0 && m.isStyleType(lit.Type, "Shadow") && rest == nil {
			return nil // the zero Shadow is not set
		}
		list = append(list, m.boxShadow(first))
	}
	if rest != nil {
		u, ok := rest.(*ast.UnaryExpr)
		lit, ok2 := (*ast.CompositeLit)(nil), false
		if ok && u.Op == token.AND {
			lit, ok2 = u.X.(*ast.CompositeLit)
		}
		if !ok2 || !m.isStyleType(lit.Type, "Shadows") {
			if len(list) == 0 {
				list = []string{m.s + ".BoxShadow{}"}
			}
			more := "*" + m.render(rest)
			if ok && u.Op == token.AND {
				more = m.render(u.X)
			}
			return []string{m.s + ".Shadow(" + join(list) + ", " + more + "...)"}
		}
		prev := lit.Lbrace
		for _, e := range lit.Elts {
			sh := m.boxShadow(e)
			if m.fs.Position(e.Pos()).Line > m.fs.Position(prev).Line {
				sh = "\n" + sh
			}
			list = append(list, sh)
			prev = e.End()
		}
		if len(list) == 0 {
			list = []string{m.s + ".BoxShadow{}"}
		}
	}
	if len(list) == 0 {
		return nil
	}
	return []string{m.s + ".Shadow(" + join(list) + ")"}
}

// boxShadow returns a shadow, a literal with or without its type.
func (m *attrMig) boxShadow(e ast.Expr) string {
	if lit, ok := e.(*ast.CompositeLit); ok && (lit.Type == nil || m.isStyleType(lit.Type, "Shadow")) {
		return m.s + ".BoxShadow" + m.splice(&ast.CompositeLit{Lbrace: lit.Lbrace, Elts: lit.Elts, Rbrace: lit.Rbrace})
	}
	return m.render(e)
}

// The types package style renamed.
var renamedTypes = map[string]string{
	"Pose": "Transform", "Shadow": "BoxShadow", "Align": "Alignment", "Direction": "Axis",
	"Position": "PositionMode", "Overflow": "OverflowMode", "Cursor": "CursorShape",
	"BorderStyle": "LineStyle",
}

// renamedType returns the new name of a type of package style, or of
// package ui's LivePose.
func (m *attrMig) renamedType(sel *ast.SelectorExpr) (string, bool) {
	id, ok := sel.X.(*ast.Ident)
	if !ok {
		return "", false
	}
	if id.Name == m.s {
		if n, ok := renamedTypes[sel.Sel.Name]; ok {
			return m.s + "." + n, true
		}
		if sel.Sel.Name == "Shadows" {
			return "[]" + m.s + ".BoxShadow", true
		}
	}
	if id.Name == m.ui && sel.Sel.Name == "LivePose" && !m.called[sel] {
		return m.ui + ".AnimatedPose", true
	}
	return "", false
}

// renamedLit rewrites a literal of a renamed type.
func (m *attrMig) renamedLit(x *ast.CompositeLit) (string, bool) {
	if m.inUI {
		if id, ok := x.Type.(*ast.Ident); ok && id.Name == "LivePose" {
			return "AnimatedPose" + m.splice(&ast.CompositeLit{Lbrace: x.Lbrace, Elts: x.Elts, Rbrace: x.Rbrace}), true
		}
	}
	return "", false
}

// fixImports adds the import of package style if the rewrite took it,
// takes away package ui's if nothing uses it any more, and formats the
// file.
func (m *attrMig) fixImports(filename string, src []byte) ([]byte, error) {
	fs := token.NewFileSet()
	f, err := parser.ParseFile(fs, filename, src, parser.ImportsOnly)
	if err != nil {
		return nil, err
	}
	full, err := parser.ParseFile(token.NewFileSet(), filename, src, parser.SkipObjectResolution)
	if err != nil {
		return nil, err
	}
	type edit struct {
		at, end int
		text    string
	}
	var edits []edit
	var uiSpec *ast.ImportSpec
	for _, im := range f.Imports {
		if p, _ := strconv.Unquote(im.Path.Value); p == uiImport {
			uiSpec = im
		}
	}
	add := m.addS && uses(full, m.s) && importName(f, styleImport) == ""
	line := strconv.Quote(styleImport)
	if m.s != "style" {
		line = m.s + " " + line
	}
	drop := !m.inUI && m.ui != "\x00" && uiSpec != nil && !uses(full, m.ui)
	switch {
	case uiSpec != nil && drop && add:
		edits = append(edits, edit{fs.Position(uiSpec.Pos()).Offset, fs.Position(uiSpec.End()).Offset, line})
	case uiSpec != nil && drop:
		at, end := fs.Position(uiSpec.Pos()).Offset, fs.Position(uiSpec.End()).Offset
		// The line, and a lone import declaration.
		for at > 0 && src[at-1] != '\n' {
			at--
		}
		for end < len(src) && src[end] != '\n' {
			end++
		}
		if end < len(src) {
			end++
		}
		if d := importDecl(f, uiSpec); d != nil && len(d.Specs) == 1 {
			at, end = fs.Position(d.Pos()).Offset, fs.Position(d.End()).Offset
		}
		edits = append(edits, edit{at, end, ""})
	case add && uiSpec != nil:
		end := fs.Position(uiSpec.End()).Offset
		if d := importDecl(f, uiSpec); d != nil && !d.Lparen.IsValid() {
			edits = append(edits, edit{fs.Position(d.Pos()).Offset, fs.Position(d.End()).Offset,
				"import (\n\t" + m.text2(src, fs, uiSpec) + "\n\t" + line + "\n)"})
		} else {
			edits = append(edits, edit{end, end, "\n\t" + line})
		}
	case add && len(f.Imports) > 0:
		last := f.Imports[len(f.Imports)-1]
		d := importDecl(f, last)
		if d != nil && !d.Lparen.IsValid() {
			edits = append(edits, edit{fs.Position(d.Pos()).Offset, fs.Position(d.End()).Offset,
				"import (\n\t" + m.text2(src, fs, last) + "\n\n\t" + line + "\n)"})
		} else {
			end := fs.Position(last.End()).Offset
			edits = append(edits, edit{end, end, "\n\n\t" + line})
		}
	case add:
		end := fs.Position(f.Name.End()).Offset
		edits = append(edits, edit{end, end, "\n\nimport " + line})
	}
	out := src
	for i := len(edits) - 1; i >= 0; i-- {
		e := edits[i]
		out = slices.Concat(out[:e.at:e.at], []byte(e.text), out[e.end:])
	}
	return format.Source(out)
}

func (m *attrMig) text2(src []byte, fs *token.FileSet, n ast.Node) string {
	return string(src[fs.Position(n.Pos()).Offset:fs.Position(n.End()).Offset])
}

// importDecl returns the declaration of an import.
func importDecl(f *ast.File, spec *ast.ImportSpec) *ast.GenDecl {
	for _, d := range f.Decls {
		if gd, ok := d.(*ast.GenDecl); ok && gd.Tok == token.IMPORT && slices.Contains(gd.Specs, ast.Spec(spec)) {
			return gd
		}
	}
	return nil
}

// uses reports whether f uses a package by its name.
func uses(f *ast.File, name string) bool {
	found := false
	ast.Inspect(f, func(n ast.Node) bool {
		if sel, ok := n.(*ast.SelectorExpr); ok {
			if id, ok := sel.X.(*ast.Ident); ok && id.Name == name {
				found = true
			}
		}
		return !found
	})
	return found
}

// AttrsMarkdown rewrites the Go code blocks of a Markdown file as Attrs
// does Go files: a block that is not a file is rewritten as the body of
// a function, or as declarations.
func AttrsMarkdown(src []byte) ([]byte, bool, error) {
	lines := strings.SplitAfter(string(src), "\n")
	var out strings.Builder
	changed := false
	for i := 0; i < len(lines); i++ {
		out.WriteString(lines[i])
		fence := strings.TrimSpace(lines[i])
		if !strings.HasPrefix(fence, "```go") {
			continue
		}
		indent := lines[i][:len(lines[i])-len(strings.TrimLeft(lines[i], " \t"))]
		j := i + 1
		for j < len(lines) && strings.TrimSpace(lines[j]) != "```" {
			j++
		}
		if j >= len(lines) {
			break
		}
		block := strings.Join(lines[i+1:j], "")
		if indent != "" {
			var b strings.Builder
			for _, l := range lines[i+1 : j] {
				b.WriteString(strings.TrimPrefix(l, indent))
			}
			block = b.String()
		}
		if conv, ok := attrsBlock(block); ok && conv != block {
			changed = true
			if indent != "" {
				var b strings.Builder
				for _, l := range strings.SplitAfter(conv, "\n") {
					if strings.TrimSpace(l) != "" {
						b.WriteString(indent)
					}
					b.WriteString(l)
				}
				conv = b.String()
			}
			block = conv
		} else {
			block = strings.Join(lines[i+1:j], "")
		}
		out.WriteString(block)
		i = j - 1
	}
	return []byte(out.String()), changed, nil
}

// attrsBlock rewrites a code block of Go.
func attrsBlock(block string) (string, bool) {
	try := func(prefix, suffix string) (string, bool) {
		src := prefix + block + suffix
		fs := token.NewFileSet()
		f, err := parser.ParseFile(fs, "block.go", src, parser.ParseComments|parser.SkipObjectResolution)
		if err != nil {
			return "", false
		}
		m := newAttrMigBlock(fs, []byte(src), f)
		out := string(m.file())
		if out == src {
			return block, true
		}
		if !strings.HasPrefix(out, prefix) || !strings.HasSuffix(out, suffix) {
			return "", false
		}
		return gofmtBlock(out[len(prefix):len(out)-len(suffix)], prefix, suffix), true
	}
	if strings.HasPrefix(strings.TrimSpace(block), "package ") {
		return try("", "")
	}
	if out, ok := try("package p\n", ""); ok {
		return out, true
	}
	return try("package p\nfunc _() {\n", "\n}\n")
}

// gofmtBlock formats a block rewritten within prefix and suffix, keeping
// it as it is if it does not format.
func gofmtBlock(block, prefix, suffix string) string {
	src, err := format.Source([]byte(prefix + block + suffix))
	if err != nil {
		return block
	}
	s := string(src)
	if prefix != "" {
		// After the prefix's last line, which gofmt may have spaced.
		lines := strings.SplitAfter(strings.TrimSuffix(prefix, "\n"), "\n")
		head := lines[len(lines)-1] + "\n"
		i := strings.Index(s, head)
		if i < 0 {
			return block
		}
		s = s[i+len(head):]
	}
	if !strings.HasPrefix(block, "\n") {
		s = strings.TrimLeft(s, "\n")
	}
	if suffix != "" {
		i := strings.LastIndex(s, "}")
		if i < 0 {
			return block
		}
		s = s[:i]
		// The body was indented one tab more.
		var b strings.Builder
		for _, l := range strings.SplitAfter(s, "\n") {
			b.WriteString(strings.TrimPrefix(l, "\t"))
		}
		s = strings.TrimRight(b.String(), "\n") + "\n"
		if !strings.HasSuffix(block, "\n") {
			s = strings.TrimSuffix(s, "\n")
		}
	}
	return s
}

// newAttrMigBlock is newAttrMig for a code block, which names packages ui
// and style as apps import them, ui and s, without importing them.
func newAttrMigBlock(fs *token.FileSet, src []byte, f *ast.File) *attrMig {
	m := &attrMig{fs: fs, src: src, f: f, vars: map[string]bool{}, notStyles: map[string]bool{}, resultLits: map[*ast.FuncType]bool{}, ui: "ui", s: "s"}
	if n := importName(f, uiImport); n != "" {
		m.ui = n
	}
	if n := importName(f, styleImport); n != "" {
		m.s = n
	}
	m.collect()
	return m
}

// markLine marks the attribute at n, if any, to start a line.
func markLine(list *[]string, n int) {
	if n < len(*list) && !strings.HasPrefix((*list)[n], "\n") {
		(*list)[n] = "\n" + (*list)[n]
	}
}

// join returns attributes as arguments: one marked with a newline first
// starts a line.
func join(list []string) string {
	var b strings.Builder
	for i, a := range list {
		nl := strings.HasPrefix(a, "\n")
		a = strings.TrimPrefix(a, "\n")
		if i == 0 && nl {
			b.WriteString("\n")
		}
		if i > 0 {
			if nl {
				b.WriteString(",\n")
			} else {
				b.WriteString(", ")
			}
		}
		b.WriteString(a)
	}
	if len(list) > 0 && strings.HasPrefix(list[0], "\n") {
		// One a line, as the literal was.
		b.WriteString(",\n")
	}
	return b.String()
}

// args returns the arguments of a call, from its parenthesis, rewritten.
func (m *attrMig) args(c *ast.CallExpr) string {
	var b strings.Builder
	pos := c.Lparen
	for _, a := range c.Args {
		b.WriteString(m.text(pos, a.Pos()))
		b.WriteString(m.render(a))
		pos = a.End()
	}
	b.WriteString(m.text(pos, c.End()))
	return b.String()
}

// shadowing returns the new names of the local variables named as the
// file names package style whose scopes hold what the rewrite changed,
// by the offsets of their identifiers: nil for none.
func (m *attrMig) shadowing(filename string) map[int]string {
	f, err := parser.ParseFile(token.NewFileSet(), filename, m.src, 0)
	if err != nil {
		return nil
	}
	off := func(p token.Pos) int { return int(p) - int(f.FileStart) }
	// The scope each variable named so is declared in: from its
	// declaration to the end of the block, the statement or the function
	// it is in.
	type extent struct{ from, to int }
	scopes := map[*ast.Object]extent{}
	fields := map[*ast.Ident]bool{}
	var stack []ast.Node
	ast.Inspect(f, func(n ast.Node) bool {
		if n == nil {
			stack = stack[:len(stack)-1]
			return true
		}
		switch x := n.(type) {
		case *ast.StructType:
			for _, fd := range x.Fields.List {
				for _, id := range fd.Names {
					fields[id] = true
				}
			}
		case *ast.Ident:
			if x.Name == m.s && x.Obj != nil && x.Obj.Kind != ast.Pkg && !fields[x] {
				if _, ok := scopes[x.Obj]; !ok {
					end := f.End()
					for i := len(stack) - 1; i >= 0; i-- {
						switch s := stack[i].(type) {
						case *ast.FuncType:
							// A parameter: the function's body, or the
							// type alone of a function's type.
							end = s.End()
							if i > 0 {
								switch fn := stack[i-1].(type) {
								case *ast.FuncDecl:
									if fn.Body != nil {
										end = fn.Body.End()
									}
								case *ast.FuncLit:
									end = fn.Body.End()
								}
							}
						case *ast.BlockStmt, *ast.IfStmt, *ast.ForStmt, *ast.RangeStmt, *ast.SwitchStmt,
							*ast.TypeSwitchStmt, *ast.CaseClause, *ast.CommClause, *ast.SelectStmt:
							end = s.End()
						default:
							continue
						}
						break
					}
					scopes[x.Obj] = extent{off(x.Pos()), off(end)}
				}
			}
		}
		stack = append(stack, n)
		return true
	})
	var renames map[int]string
	taken := map[string]bool{}
	for obj, e := range scopes {
		hit := false
		for _, site := range m.sites {
			if site >= e.from && site < e.to {
				hit = true
				break
			}
		}
		if !hit {
			continue
		}
		name := m.s + "v"
		for i := 1; declares(m.f, name) || taken[name]; i++ {
			name = fmt.Sprintf("%sv%d", m.s, i)
		}
		taken[name] = true
		ast.Inspect(f, func(n ast.Node) bool {
			if id, ok := n.(*ast.Ident); ok && id.Obj == obj {
				if renames == nil {
					renames = map[int]string{}
				}
				renames[off(id.Pos())] = name
			}
			return true
		})
	}
	return renames
}

// read returns the read of a field of a style, st.Width or sp.Style.Width,
// as what Resolve returns: s.Resolve(st).Width(). Package ui reads its
// resolved style's fields.
func (m *attrMig) read(x *ast.SelectorExpr) (string, bool) {
	if m.inUI || !readable[x.Sel.Name] || m.called[x] {
		// A field of a style is read, not called: x.Style.FontSize() is a
		// method of another type's.
		return "", false
	}
	switch v := x.X.(type) {
	case *ast.Ident:
		if !m.vars[v.Name] {
			return "", false
		}
	case *ast.SelectorExpr:
		if v.Sel.Name != "Style" || m.otherStyles()[x.Sel.Name] {
			return "", false
		}
	default:
		return "", false
	}
	name := x.Sel.Name
	if n, ok := attrNames[name]; ok {
		name = n
	}
	return m.s + ".Resolve(" + m.render(x.X) + ")." + name + "()", true
}

// otherStyles returns the fields of the types of the fields named Style
// that the file's package declares of a type of its own, as a rich
// text's paragraph's Style ParagraphStyle: x.Style.Align may be one of
// those, not a style's. It reads the package's files beside the file.
func (m *attrMig) otherStyles() map[string]bool {
	if m.others != nil {
		return m.others
	}
	m.others = map[string]bool{}
	dir := filepath.Dir(m.filename)
	names, _ := filepath.Glob(filepath.Join(dir, "*.go"))
	types := map[string]*ast.StructType{}
	var styleTypes []string
	fs := token.NewFileSet()
	for _, name := range names {
		f, err := parser.ParseFile(fs, name, nil, parser.SkipObjectResolution)
		if err != nil || f.Name.Name != m.f.Name.Name {
			continue
		}
		ast.Inspect(f, func(n ast.Node) bool {
			switch x := n.(type) {
			case *ast.TypeSpec:
				if st, ok := x.Type.(*ast.StructType); ok {
					types[x.Name.Name] = st
				}
			case *ast.Field:
				if id, ok := x.Type.(*ast.Ident); ok && id.Name != "Style" {
					for _, n := range x.Names {
						if n.Name == "Style" {
							styleTypes = append(styleTypes, id.Name)
						}
					}
				}
			}
			return true
		})
	}
	for _, t := range styleTypes {
		if st := types[t]; st != nil {
			for _, fd := range st.Fields.List {
				for _, n := range fd.Names {
					m.others[n.Name] = true
				}
			}
		}
	}
	return m.others
}

// AttrsComments rewrites the Go of the code blocks of a Go file's
// comments (lines of "//" and a tab) as AttrsMarkdown does Markdown's: a
// block that does not parse stays as it is.
func AttrsComments(src []byte) ([]byte, bool) {
	lines := strings.SplitAfter(string(src), "\n")
	var out strings.Builder
	changed := false
	prefixOf := func(l string) string {
		t := strings.TrimLeft(l, " \t")
		if !strings.HasPrefix(t, "//\t") {
			return ""
		}
		return l[:len(l)-len(t)] + "//\t"
	}
	for i := 0; i < len(lines); i++ {
		prefix := prefixOf(lines[i])
		if prefix == "" {
			out.WriteString(lines[i])
			continue
		}
		j := i
		var b strings.Builder
		for j < len(lines) && prefixOf(lines[j]) == prefix {
			b.WriteString(strings.TrimPrefix(lines[j], prefix))
			j++
		}
		block := b.String()
		if conv, ok := attrsBlock(block); ok && conv != block && strings.Contains(block, "Style") {
			changed = true
			for _, l := range strings.SplitAfter(conv, "\n") {
				if l == "" {
					continue
				}
				if strings.TrimSpace(l) == "" {
					out.WriteString(strings.TrimSuffix(prefix, "\t") + "\n")
					continue
				}
				out.WriteString(prefix + l)
			}
			if !strings.HasSuffix(conv, "\n") {
				out.WriteString("\n")
			}
		} else {
			out.WriteString(strings.Join(lines[i:j], ""))
		}
		i = j - 1
	}
	return []byte(out.String()), changed
}
