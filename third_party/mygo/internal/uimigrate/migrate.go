// Package uimigrate rewrites Go code written for the immediate-mode ui of
// MyGo before 1.0 toward the retained, signal-based ui of 1.0, where the
// rewrite is mechanical and keeps what the code does: components lose
// their *ui.Context, constructors their context argument, fluent style
// methods become style attributes (Attrs, as ui.Style values do), the
// theme's colors become style.Palette tokens, simple
// if x.Clicked() { … } blocks become OnClick handlers, and APIs that
// moved or were renamed follow. What is not mechanical (state the view
// reads that must become signals, bound pointers, plain if and for that
// depend on state, APIs that went) gets a // TODO(mygo 1.0): comment
// saying what to do, and is listed in the result's notes.
//
// It works on syntax alone, as the old code does not build against the
// new ui: it resolves the file's import of ui and the scopes of the
// context parameters it removes, and never replaces text globally. A
// file migrated already is left as it is.
package uimigrate

import (
	"bytes"
	"fmt"
	"go/ast"
	"go/format"
	"go/parser"
	"go/printer"
	"go/token"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
)

const (
	uiPath    = "github.com/egoist/mygo/ui"
	stylePath = "github.com/egoist/mygo/style"
	// todoPrefix starts the comments the migration leaves.
	todoPrefix = "TODO(mygo 1.0): "
	sentinel   = "__mygoMigrateTODO__"
)

// The names of ui before style attributes that Attrs rewrites once the
// migration is done: ui.Style, ui.Styles, and Element's Pose and Opacity.
func init() {
	for _, n := range []string{"Style", "Styles"} {
		uiNames[n] = true
	}
	for _, n := range []string{"Pose", "Opacity"} {
		uiMethods[n] = true
	}
}

// Result is a file's migration.
type Result struct {
	Source  []byte
	Changed bool
	// Notes are what is left to do by hand, as "line: what", the
	// TODO comments the migration wrote (or found written already).
	Notes []string
}

// File migrates one file.
func File(filename string, source []byte) (Result, error) {
	results, err := Files(map[string][]byte{filename: source})
	return results[filename], err
}

// Files migrates files, sharing what the files of a package declare: the
// functions and methods taking a *ui.Context, whose callers drop it.
func Files(sources map[string][]byte) (map[string]Result, error) {
	return ModuleFiles(sources, "", "")
}

// ModuleFiles also knows the exported components of packages in sources
// by their import paths. root is the directory of the module's go.mod.
func ModuleFiles(sources map[string][]byte, root, module string) (map[string]Result, error) {
	if root != "" && module != "" {
		var err error
		root, err = filepath.Abs(root)
		if err != nil {
			return nil, err
		}
	}
	fs := token.NewFileSet()
	files := map[string]*ast.File{}
	components := map[string]*packageFacts{}
	var names []string
	for name := range sources {
		names = append(names, name)
	}
	sort.Strings(names)
	takes := map[string]*packageFacts{}
	for _, name := range names {
		f, err := parser.ParseFile(fs, name, sources[name], parser.ParseComments)
		if err != nil {
			return nil, err
		}
		files[name] = f
		alias := importName(f, uiPath)
		key := filepath.Dir(name) + "\x00" + f.Name.Name
		facts := takes[key]
		if facts == nil {
			facts = &packageFacts{funcs: map[string]contextFunc{}, elements: map[string]bool{}, elementFields: map[string]bool{}, otherFields: map[string]bool{}}
			takes[key] = facts
		}
		// The fields of a file that does not import ui too: they hold
		// something else, under names elements' fields may have.
		facts.addFields(f, alias)
		if alias == "" {
			continue
		}
		export := root != "" && module != "" && f.Name.Name != "main" && !strings.HasSuffix(name, "_test.go")
		if export && facts.components == nil {
			dir, err := filepath.Abs(filepath.Dir(name))
			if err != nil {
				return nil, err
			}
			rel, err := filepath.Rel(root, dir)
			if err != nil {
				return nil, err
			}
			if filepath.IsLocal(rel) {
				facts.name = f.Name.Name
				facts.components = map[string]int{}
				components[path.Join(module, filepath.ToSlash(rel))] = facts
			}
		}
		for _, decl := range f.Decls {
			d, ok := decl.(*ast.FuncDecl)
			if !ok {
				continue
			}
			ctxIdx := -1
			if i := contextParam(d.Type, alias); i >= 0 {
				if cf, ok := newContextFunc(d.Type, i, alias); ok {
					facts.funcs[d.Name.Name] = cf
					ctxIdx = i
				}
			}
			if r := d.Type.Results; r != nil && len(r.List) == 1 && len(r.List[0].Names) <= 1 && isElementType(r.List[0].Type, alias) {
				facts.elements[d.Name.Name] = true
				if export && facts.components != nil && d.Recv == nil && d.Name.IsExported() && isPlainElement(r.List[0].Type, alias) {
					facts.components[d.Name.Name] = ctxIdx
				}
			}
		}
	}
	results := map[string]Result{}
	for _, name := range names {
		f := files[name]
		moved := nativeUpdater(f)
		alias := importName(f, uiPath)
		if alias == "" || alias == "_" {
			if !moved {
				// The TODOs of a file a run before left without ui.
				results[name] = Result{Source: sources[name], Notes: collectNotes(sources[name])}
				continue
			}
			var buf bytes.Buffer
			if err := format.Node(&buf, fs, f); err != nil {
				return nil, fmt.Errorf("%s: %w", name, err)
			}
			results[name] = Result{Source: buf.Bytes(), Changed: true}
			continue
		}
		if alias == "." {
			results[name] = Result{Source: sources[name], Notes: []string{"1: import ui with a name, not with a dot, and run migrate-ui again"}}
			continue
		}
		facts := takes[filepath.Dir(name)+"\x00"+f.Name.Name]
		m := newMigration(fs, f, alias, facts)
		for _, im := range f.Imports {
			p, _ := strconv.Unquote(im.Path.Value)
			if pkg := components[p]; pkg != nil && len(pkg.components) != 0 {
				local := pkg.name
				if im.Name != nil {
					local = im.Name.Name
				}
				if local != "_" && local != "." {
					m.components[local] = pkg.components
				}
			}
		}
		m.run()
		src, notes, err := m.print()
		if err != nil {
			return nil, fmt.Errorf("%s: %w", name, err)
		}
		results[name] = Result{Source: src, Changed: !bytes.Equal(src, sources[name]), Notes: notes}
	}
	// The ui.Style values, the migration's and the file's own, become
	// style attributes.
	for _, name := range names {
		r := results[name]
		out, changed, err := Attrs(name, r.Source)
		if err != nil {
			return nil, err
		}
		if changed {
			r.Source, r.Changed = out, true
			if len(r.Notes) > 0 {
				r.Notes = collectNotes(out)
			}
			results[name] = r
		}
	}
	return results, nil
}

// updaterPath is package updater's path, whose Plugin and New show the
// window of native UI that package updater/native did before 1.0.
const updaterPath = "github.com/egoist/mygo/plugins/updater"

// nativeUpdater moves what f takes of package updater/native, which is
// gone, to package updater, whose Plugin and New are its twins: it reports
// whether it changed f.
func nativeUpdater(f *ast.File) bool {
	native := importName(f, updaterPath+"/native")
	if native == "" || native == "_" || native == "." {
		return false
	}
	updater := importName(f, updaterPath)
	keep := updater == "" // the import of native becomes updater's
	if keep {
		updater = "updater"
	}
	ast.Inspect(f, func(n ast.Node) bool {
		if sel, ok := n.(*ast.SelectorExpr); ok {
			if id, ok := sel.X.(*ast.Ident); ok && id.Name == native && id.Obj == nil {
				id.Name = updater
			}
		}
		return true
	})
	for _, decl := range f.Decls {
		gd, ok := decl.(*ast.GenDecl)
		if !ok || gd.Tok != token.IMPORT {
			continue
		}
		kept := gd.Specs[:0]
		for _, spec := range gd.Specs {
			im := spec.(*ast.ImportSpec)
			if p, _ := strconv.Unquote(im.Path.Value); p == updaterPath+"/native" {
				if !keep {
					continue
				}
				im.Path.Value, im.Name = strconv.Quote(updaterPath), nil
			}
			kept = append(kept, spec)
		}
		gd.Specs = kept
	}
	f.Imports = f.Imports[:0]
	decls := f.Decls[:0]
	for _, decl := range f.Decls {
		if gd, ok := decl.(*ast.GenDecl); ok && gd.Tok == token.IMPORT {
			if len(gd.Specs) == 0 {
				continue
			}
			for _, s := range gd.Specs {
				f.Imports = append(f.Imports, s.(*ast.ImportSpec))
			}
		}
		decls = append(decls, decl)
	}
	f.Decls = decls
	return true
}

// packageFacts are what a package's files share.
type packageFacts struct {
	name string
	// components gives the context parameter index (-1 for none) of
	// exported functions returning ui.Element, excluding methods.
	components map[string]int
	// funcs are the package's functions and methods taking a
	// *ui.Context, by name.
	funcs map[string]contextFunc
	// elements are its functions and methods returning an element of
	// ui, by name.
	elements map[string]bool
	// elementFields are the fields of its structs holding a ui.Element,
	// by name.
	elementFields map[string]bool
	// otherFields are the fields of its structs holding something else,
	// by name: a name in both is not taken for an element's.
	otherFields map[string]bool
}

// addFields adds the fields of f's structs that hold a ui.Element.
func (p *packageFacts) addFields(f *ast.File, alias string) {
	ast.Inspect(f, func(n ast.Node) bool {
		if st, ok := n.(*ast.StructType); ok {
			for _, field := range st.Fields.List {
				fields := p.otherFields
				if isPlainElement(field.Type, alias) {
					fields = p.elementFields
				}
				for _, name := range field.Names {
					fields[name.Name] = true
				}
			}
		}
		return true
	})
}

// isPlainElement reports whether e is ui.Element, or a pointer to one:
// the element whose methods are all 1.0's Element's, where a
// *ui.SplitElement has a Gap of its own.
func isPlainElement(e ast.Expr, alias string) bool {
	if star, ok := e.(*ast.StarExpr); ok {
		e = star.X
	}
	sel, ok := e.(*ast.SelectorExpr)
	if !ok || sel.Sel.Name != "Element" {
		return false
	}
	id, ok := sel.X.(*ast.Ident)
	return ok && id.Name == alias
}

func importName(f *ast.File, path string) string {
	for _, im := range f.Imports {
		if p, _ := strconv.Unquote(im.Path.Value); p == path {
			if im.Name != nil {
				return im.Name.Name
			}
			return filepath.Base(path)
		}
	}
	return ""
}

// contextFunc is a function of the package taking a *ui.Context: the
// index of that parameter, and how many it takes, to tell its calls
// from those of another type's method of its name.
type contextFunc struct {
	index, params int
	variadic      bool
}

// newContextFunc describes a function type whose context is parameter
// index; not one taking c, d *ui.Context, which keeps them.
func newContextFunc(ft *ast.FuncType, index int, alias string) (contextFunc, bool) {
	f := contextFunc{index: index}
	for _, field := range ft.Params.List {
		if isContextType(field.Type, alias) && len(field.Names) > 1 {
			return f, false
		}
		f.params += max(1, len(field.Names))
		_, f.variadic = field.Type.(*ast.Ellipsis)
	}
	return f, true
}

// takes reports whether call, of a function of its name, gives the
// context at i: its arguments are as many as the function's parameters.
func (f contextFunc) takes(call *ast.CallExpr, i int) bool {
	n := len(call.Args)
	return i == f.index && (n == f.params || f.variadic && n >= f.params-1)
}

// contextParam returns the index of a function type's *ui.Context
// parameter, or -1.
func contextParam(ft *ast.FuncType, alias string) int {
	if ft.Params == nil {
		return -1
	}
	i := 0
	for _, field := range ft.Params.List {
		n := max(1, len(field.Names))
		if isContextType(field.Type, alias) {
			return i
		}
		i += n
	}
	return -1
}

// isElementType reports whether e is ui.Element or *ui.…Element.
func isElementType(e ast.Expr, alias string) bool {
	if star, ok := e.(*ast.StarExpr); ok {
		e = star.X
	}
	if ix, ok := e.(*ast.IndexListExpr); ok {
		e = ix.X
	}
	sel, ok := e.(*ast.SelectorExpr)
	if !ok || !strings.HasSuffix(sel.Sel.Name, "Element") {
		return false
	}
	id, ok := sel.X.(*ast.Ident)
	return ok && id.Name == alias
}

func isContextType(e ast.Expr, alias string) bool {
	star, ok := e.(*ast.StarExpr)
	if !ok {
		return false
	}
	sel, ok := star.X.(*ast.SelectorExpr)
	if !ok || sel.Sel.Name != "Context" {
		return false
	}
	id, ok := sel.X.(*ast.Ident)
	return ok && id.Name == alias
}

type migration struct {
	fs    *token.FileSet
	f     *ast.File
	ui    string
	facts *packageFacts
	// components are indexed by local import name, then function.
	components map[string]map[string]int
	// style is the name the file imports package style with, chosen as
	// it is first needed.
	style     string
	styleUsed bool
	// timeUsed is set when the migration wrote package time's names
	// (an old transition's 200 ms).
	timeUsed bool
	// timeAlone is set when time's import went into a declaration with
	// no import of the standard library: print gives it a group of its
	// own.
	timeAlone bool
	// ctx are the objects of the context parameters removed, and
	// current the functions whose bodies still use theirs, which then
	// take it with ui.Current().
	ctx     map[*ast.Object]bool
	current map[*ast.BlockStmt]string
	// given are the local variables given as a context to a function
	// that lost it, whose declaration of ui.Current() goes with their
	// last use.
	given map[*ast.Object]bool
	// migrated are the bodies of functions that took a context: the
	// view code whose plain control flow the TODOs point at.
	migrated []*ast.BlockStmt
	// todos are the comments to write before statements, declTodos
	// those to write before declarations.
	todos     map[ast.Stmt][]string
	declTodos map[ast.Decl][]string
	parents   map[ast.Node]ast.Node
	// elements are local variables holding elements made by ui's
	// constructors.
	elements map[*ast.Object]bool
	// themes are local variables holding c.Theme().
	themes map[*ast.Object]bool
	// imports used before the migration, by name.
	usedBefore map[string]int
	// made are the ui.Style literals the migration made, which the
	// styles later in a chain merge into.
	made map[*ast.CompositeLit]bool
	// noted are the states changed by handlers that a TODO named, per
	// function.
	noted map[string]bool
	// old is whether the file is written for the old ui: it takes a
	// context or names what 1.0 has not. Names 1.0 kept with another
	// meaning get a TODO only there, as 1.0 code may mean them.
	old bool
	// transforms are the selectors ui.Transform renamed ui.Matrix, whose
	// empty literal was the identity.
	transforms map[*ast.SelectorExpr]bool
	// Names the file imports these packages with, or "".
	richtext, glass, terminal string
	// mygo is the name the file imports package mygo with, or "".
	mygo string
}

func newMigration(fs *token.FileSet, f *ast.File, alias string, facts *packageFacts) *migration {
	if facts == nil {
		facts = &packageFacts{funcs: map[string]contextFunc{}, elements: map[string]bool{}, elementFields: map[string]bool{}, otherFields: map[string]bool{}}
		facts.addFields(f, alias)
	}
	m := &migration{
		fs: fs, f: f, ui: alias, facts: facts, components: map[string]map[string]int{},
		ctx: map[*ast.Object]bool{}, current: map[*ast.BlockStmt]string{}, given: map[*ast.Object]bool{},
		todos: map[ast.Stmt][]string{}, declTodos: map[ast.Decl][]string{}, parents: map[ast.Node]ast.Node{},
		elements: map[*ast.Object]bool{}, themes: map[*ast.Object]bool{},
		made: map[*ast.CompositeLit]bool{}, noted: map[string]bool{},
		transforms: map[*ast.SelectorExpr]bool{},
	}
	m.richtext = importName(f, uiPath+"/richtext")
	m.glass = importName(f, "github.com/egoist/mygo/plugins/glass")
	m.terminal = importName(f, "github.com/egoist/mygo/plugins/terminal")
	m.mygo = importName(f, "github.com/egoist/mygo")
	m.style = importName(f, stylePath)
	m.usedBefore = importUses(f)
	return m
}

// importUses counts the uses of each import's name in f.
func importUses(f *ast.File) map[string]int {
	uses := map[string]int{}
	ast.Inspect(f, func(n ast.Node) bool {
		if sel, ok := n.(*ast.SelectorExpr); ok {
			if id, ok := sel.X.(*ast.Ident); ok && id.Obj == nil {
				uses[id.Name]++
			}
		}
		return true
	})
	return uses
}

func (m *migration) setParents() {
	m.parents = map[ast.Node]ast.Node{}
	var stack []ast.Node
	ast.Inspect(m.f, func(n ast.Node) bool {
		if n == nil {
			stack = stack[:len(stack)-1]
			return true
		}
		if len(stack) > 0 {
			m.parents[n] = stack[len(stack)-1]
		}
		stack = append(stack, n)
		return true
	})
}

// styleName returns the name package style goes by in the file, adding
// its import when first needed: s, unless the file uses that name.
// fromStyle reports whether e is made by package style, as attributes
// are (s.Of(…), s.FontSize(13), s.Attr{}): code migrated already.
func (m *migration) fromStyle(e ast.Expr) bool {
	name := importName(m.f, stylePath)
	if name == "" {
		return false
	}
	switch x := e.(type) {
	case *ast.CallExpr:
		e = x.Fun
	case *ast.CompositeLit:
		e = x.Type
	}
	sel, ok := e.(*ast.SelectorExpr)
	if !ok {
		return false
	}
	id, ok := sel.X.(*ast.Ident)
	return ok && id.Name == name
}

func (m *migration) styleName() string {
	m.styleUsed = true
	if m.style != "" {
		return m.style
	}
	used := map[string]bool{}
	ast.Inspect(m.f, func(n ast.Node) bool {
		if id, ok := n.(*ast.Ident); ok {
			used[id.Name] = true
		}
		return true
	})
	for _, name := range []string{"s", "style", "mygostyle"} {
		if !used[name] {
			m.style = name
			return name
		}
	}
	m.style = "mygostyle"
	return m.style
}

// todo leaves a TODO before the statement holding n, or before the
// declaration holding it when no statement does (a parameter's type).
func (m *migration) todo(n ast.Node, text string) {
	text = oneLine(text)
	stmt := m.statement(n)
	if stmt == nil {
		m.declTODO(n, text)
		return
	}
	for _, t := range m.todos[stmt] {
		if strings.HasPrefix(t, text) {
			return // said already, maybe with why it is left
		}
	}
	m.todos[stmt] = append(m.todos[stmt], text)
}

// oneLine folds the lines of the code a TODO quotes, as a func literal
// printed on several, into one, since a TODO is a line comment:
// func() float32 {\n\treturn 4\n}() becomes func() float32 { return 4 }(),
// and the statements of a body are joined with "; ".
func oneLine(text string) string {
	if !strings.Contains(text, "\n") {
		return text
	}
	var b strings.Builder
	for i, line := range strings.Split(text, "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		if i > 0 && b.Len() > 0 {
			prev := b.String()
			if strings.HasSuffix(prev, "{") || strings.HasSuffix(prev, "(") || strings.HasSuffix(prev, ",") ||
				strings.HasPrefix(line, "}") || strings.HasPrefix(line, ")") {
				b.WriteByte(' ')
			} else {
				b.WriteString("; ")
			}
		}
		b.WriteString(line)
	}
	return b.String()
}

// todoOnce is todo, once per text in a declaration of the top level.
func (m *migration) todoOnce(n ast.Node, text string) {
	k := strconv.Itoa(int(m.topDecl(n))) + "\x00" + text
	if m.noted[k] {
		return
	}
	m.noted[k] = true
	m.todo(n, text)
}

// textEffectRewritten reports whether x, a ui.NewTextShadow or
// ui.NewTextStroke, is one the migration turns into the attribute
// ui.TextShadow or ui.TextStroke: the value of a style method it moved,
// or the Shadow or Stroke of a Span literal.
func (m *migration) textEffectRewritten(x *ast.SelectorExpr) bool {
	if x.Sel.Name != "NewTextShadow" && x.Sel.Name != "NewTextStroke" {
		return false
	}
	call, ok := m.parents[x].(*ast.CallExpr)
	if !ok {
		return false
	}
	kv, ok := m.parents[call].(*ast.KeyValueExpr)
	if !ok {
		return false
	}
	key, ok := kv.Key.(*ast.Ident)
	switch {
	case !ok:
		return false
	case key.Name == "Shadow", key.Name == "Stroke":
		return true // a Span's
	}
	return key.Name == "TextShadow" || key.Name == "TextStroke" // a style method's
}

// declTODO leaves a TODO in the doc comment of the declaration of the
// top level holding n.
func (m *migration) declTODO(n ast.Node, text string) {
	var decl ast.Decl
	for p := n; p != nil; p = m.parents[p] {
		if d, ok := p.(ast.Decl); ok {
			if _, top := m.parents[p].(*ast.File); top {
				decl = d
			}
		}
	}
	if decl == nil {
		return
	}
	if slices.Contains(m.declTodos[decl], text) {
		return
	}
	m.declTodos[decl] = append(m.declTodos[decl], text)
}

// statement returns the statement in a list of statements holding n: the
// switch, not the case, for what a case clause's expressions hold.
func (m *migration) statement(n ast.Node) ast.Stmt {
	for p := n; p != nil; p = m.parents[p] {
		s, ok := p.(ast.Stmt)
		if !ok {
			continue
		}
		switch s.(type) {
		case *ast.CaseClause, *ast.CommClause:
			continue
		}
		switch m.parents[p].(type) {
		case *ast.BlockStmt, *ast.CaseClause, *ast.CommClause:
			return s
		}
	}
	return nil
}

func (m *migration) isUI(e ast.Expr, name string) bool {
	sel, ok := e.(*ast.SelectorExpr)
	if !ok {
		return false
	}
	id, ok := sel.X.(*ast.Ident)
	return ok && id.Name == m.ui && id.Obj == nil && (name == "" || sel.Sel.Name == name)
}

// component looks up an imported component unless a local shadows the import.
func (m *migration) component(e ast.Expr) (int, bool) {
	if sel, ok := e.(*ast.SelectorExpr); ok {
		if id, ok := sel.X.(*ast.Ident); ok && id.Obj == nil {
			i, found := m.components[id.Name][sel.Sel.Name]
			return i, found
		}
	}
	return 0, false
}

func (m *migration) isTerminalView(e ast.Expr) bool {
	sel, ok := e.(*ast.SelectorExpr)
	if !ok || sel.Sel.Name != "View" {
		return false
	}
	id, ok := sel.X.(*ast.Ident)
	return ok && id.Obj == nil && id.Name == m.terminal
}

// isContext reports whether e is a removed context parameter.
func (m *migration) isContext(e ast.Expr) bool {
	id, ok := e.(*ast.Ident)
	return ok && id.Obj != nil && m.ctx[id.Obj]
}

func (m *migration) run() {
	m.setParents()
	// The context parameters of functions, function literals, and callback types.
	ast.Inspect(m.f, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.FuncDecl:
			m.removeContextParam(n.Type, n.Body)
		case *ast.FuncLit:
			m.removeContextParam(n.Type, n.Body)
		case *ast.FuncType:
			switch m.parents[n].(type) {
			case *ast.FuncDecl, *ast.FuncLit:
			default:
				m.removeContextParam(n, nil)
			}
		}
		return true
	})
	m.setParents()
	m.old = len(m.ctx) > 0
	ast.Inspect(m.f, func(n ast.Node) bool {
		if sel, ok := n.(*ast.SelectorExpr); ok && m.isUI(sel, "") && !uiNames[sel.Sel.Name] {
			m.old = true
		}
		return !m.old
	})
	m.findLocals()
	m.rewriteStatements()
	m.setParents()
	m.rewriteExprs()
	m.setParents()
	m.leftovers()
	m.flowTODOs()
	m.dropUnusedCurrent()
	m.takeCurrent()
	m.fixImports()
}

// removeContextParam drops a function's *ui.Context parameter.
func (m *migration) removeContextParam(ft *ast.FuncType, body *ast.BlockStmt) {
	if ft.Params == nil {
		return
	}
	for i, field := range ft.Params.List {
		if !isContextType(field.Type, m.ui) {
			continue
		}
		name := "c"
		for _, id := range field.Names {
			if id.Obj != nil {
				m.ctx[id.Obj] = true
			}
			name = id.Name
		}
		if len(field.Names) > 1 {
			return // c, d *ui.Context: left as it is
		}
		ft.Params.List = append(ft.Params.List[:i:i], ft.Params.List[i+1:]...)
		if body != nil {
			m.migrated = append(m.migrated, body)
			if name != "_" {
				m.current[body] = name
			}
		}
		return
	}
}

// rewriteStatements rewrites the statements polling for events into
// handlers: if x.Clicked() { … } and if c.Shortcut(m, k) { … }.
func (m *migration) rewriteStatements() {
	ast.Inspect(m.f, func(n ast.Node) bool {
		var list *[]ast.Stmt
		switch n := n.(type) {
		case *ast.BlockStmt:
			list = &n.List
		case *ast.CaseClause:
			list = &n.Body
		case *ast.CommClause:
			list = &n.Body
		default:
			return true
		}
		for i, stmt := range *list {
			if s := m.pollToHandler(stmt); s != nil {
				(*list)[i] = s
			}
		}
		return true
	})
}

// polls are the old ui's methods reporting an event during a build, with
// the handler each becomes when its if holds no else.
var polls = map[string]string{
	"Clicked":         "OnClick",
	"Chosen":          "OnClick",
	"Submitted":       "OnSubmit",
	"PressedOutside":  "OnPressOutside",
	"PressedInside":   "OnPressInside",
	"FocusLeft":       "OnFocusLeave",
	"OverlayShortcut": "OverlayShortcut",
}

// pollHints say what replaces the polls that do not become a handler by
// themselves.
var pollHints = map[string]string{
	"Clicked":             "Clicked() is gone: run the code in .OnClick(func() { … })",
	"Chosen":              "Chosen() is gone: run the code in .OnClick(func() { … })",
	"Submitted":           "Submitted() is gone: run the code in .OnSubmit(func() { … })",
	"Changed":             "Changed() is gone: .OnChange(fn) runs after the user changes the widget's value; ui.Watch or ui.Effect on its signal follow the app's writes too",
	"Hovered":             "Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })",
	"Pressed":             "Pressed() is gone: style the press with s.Pressed(…), or use .OnPointer",
	"Focused":             "Focused() is read in a binding or with .OnFocus(func(bool) { … }); style the focus with s.Focused(…)",
	"DoubleClicked":       "DoubleClicked() is gone: use .OnPointer and the event's click count",
	"RightClicked":        "RightClicked() is gone: use .ContextMenu or .OnPointer",
	"LongPressed":         "LongPressed() is gone: use .OnLongPress(func() { … })",
	"RowClicked":          "RowClicked() is gone: use the collection's OnActivate or a row's OnClick",
	"Dismissed":           "Dismissed() is gone: overlays close by their open signal",
	"DroppedFiles":        "DroppedFiles() is gone: use .OnFileDrop(func(files []string) { … })",
	"FileDragOver":        "FileDragOver() is gone: use .OnFileDragOver(func(over bool) { … })",
	"Dragging":            "Dragging() is gone: use .OnDragging(func(bool) { … })",
	"DragEnded":           "DragEnded() is gone: use .OnDragging(func(bool) { … })",
	"DragMissed":          "DragMissed() is gone: use .OnDragMissed(func(at ui.Point) { … })",
	"PressedOutside":      "PressedOutside() is gone: run the code in .OnPressOutside(func() { … })",
	"PressedInside":       "PressedInside() is gone: run the code in .OnPressInside(func() { … })",
	"FocusLeft":           "FocusLeft() is gone: run the code in .OnFocusLeave(func() { … })",
	"OverlayShortcut":     "OverlayShortcut(mods, key) is gone: use .OverlayShortcut(mods, key, func() { … })",
	"WindowDoubleClicked": "WindowDoubleClicked() is gone: use .OnWindowDoubleClick(func() { … })",
}

func (m *migration) pollToHandler(stmt ast.Stmt) ast.Stmt {
	is, ok := stmt.(*ast.IfStmt)
	if !ok {
		return nil
	}
	call, ok := ast.Unparen(is.Cond).(*ast.CallExpr)
	if !ok {
		return nil
	}
	sel, ok := call.Fun.(*ast.SelectorExpr)
	if !ok {
		return nil
	}
	// The polls take no arguments but OverlayShortcut's mods and key,
	// which its handler takes before the function.
	if len(call.Args) != 0 && !m.isShortcutPoll(call) && (sel.Sel.Name != "OverlayShortcut" || len(call.Args) != 2) {
		return nil
	}
	handler := ""
	var newCall *ast.CallExpr
	body := &ast.FuncLit{Type: &ast.FuncType{Params: &ast.FieldList{}}, Body: is.Body}
	switch {
	case m.isShortcutPoll(call):
		// if c.Shortcut(mods, key) { … } → ui.Shortcut(mods, key, func() { … })
		handler = "Shortcut"
		newCall = &ast.CallExpr{
			Fun:  &ast.SelectorExpr{X: &ast.Ident{Name: m.ui, NamePos: sel.Pos()}, Sel: ast.NewIdent("Shortcut")},
			Args: append(append([]ast.Expr{}, call.Args...), body),
		}
	case polls[sel.Sel.Name] != "" && (m.rootedAtUI(sel.X) || (sel.Sel.Name == "Chosen" && m.rootedAtMenu(sel.X))):
		handler = polls[sel.Sel.Name]
		newCall = &ast.CallExpr{
			Fun:  &ast.SelectorExpr{X: sel.X, Sel: &ast.Ident{Name: handler, NamePos: sel.Sel.Pos()}},
			Args: append(append([]ast.Expr{}, call.Args...), body),
		}
	default:
		return nil
	}
	if is.Init != nil || is.Else != nil || leaves(is.Body) {
		m.todo(is, pollHints[sel.Sel.Name]+" (left as it is: the if has an init, an else, or leaves the function)")
		if handler == "Shortcut" {
			m.todo(is, "c.Shortcut(mods, key) is gone: use ui.Shortcut(mods, key, func() { … })")
		}
		return nil
	}
	out := &ast.ExprStmt{X: newCall}
	m.parents[out] = m.parents[is]
	m.parents[newCall] = out
	// State the handler changes and the view reads must be signals now.
	// Once per function and state.
	var changed []string
	top := m.topDecl(is)
	for _, c := range m.assigned(is.Body) {
		key := strconv.Itoa(int(top)) + "\x00" + c
		if !m.noted[key] {
			m.noted[key] = true
			changed = append(changed, c)
		}
	}
	if len(changed) > 0 {
		m.todos[out] = append(m.todos[out], "this handler changes "+strings.Join(changed, ", ")+", which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function")
	}
	return out
}

// topDecl returns the position of the declaration at the top level
// holding n.
func (m *migration) topDecl(n ast.Node) token.Pos {
	for p := n; p != nil; p = m.parents[p] {
		if _, ok := m.parents[p].(*ast.File); ok {
			return p.Pos()
		}
	}
	return token.NoPos
}

// isShortcutPoll reports whether call is c.Shortcut(mods, key) on a
// removed context.
func (m *migration) isShortcutPoll(call *ast.CallExpr) bool {
	sel, ok := call.Fun.(*ast.SelectorExpr)
	return ok && sel.Sel.Name == "Shortcut" && m.isContext(sel.X) && len(call.Args) == 2
}

// leaves reports whether a block returns or branches out of where it is,
// which it cannot do once in a function of its own.
func leaves(b *ast.BlockStmt) bool {
	found := false
	ast.Inspect(b, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.FuncLit:
			return false
		case *ast.ReturnStmt:
			found = true
		case *ast.BranchStmt:
			if n.Tok != token.FALLTHROUGH {
				found = true
			}
		}
		return !found
	})
	return found
}

// assigned lists what a block changes that was declared outside it.
func (m *migration) assigned(b *ast.BlockStmt) []string {
	var out []string
	seen := map[string]bool{}
	add := func(e ast.Expr) {
		root := e
		for {
			switch x := root.(type) {
			case *ast.SelectorExpr:
				root = x.X
				continue
			case *ast.IndexExpr:
				root = x.X
				continue
			case *ast.StarExpr:
				root = x.X
				continue
			case *ast.ParenExpr:
				root = x.X
				continue
			}
			break
		}
		id, ok := root.(*ast.Ident)
		if !ok || id.Name == "_" {
			return
		}
		if id.Obj != nil && id.Obj.Decl != nil {
			if d, ok := id.Obj.Decl.(ast.Node); ok && d.Pos() >= b.Pos() && d.End() <= b.End() {
				return // declared in the block
			}
		}
		s := exprString(e)
		if !seen[s] {
			seen[s] = true
			out = append(out, s)
		}
	}
	ast.Inspect(b, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.FuncLit:
			return false
		case *ast.AssignStmt:
			if n.Tok == token.DEFINE {
				return true
			}
			for _, l := range n.Lhs {
				add(l)
			}
		case *ast.IncDecStmt:
			add(n.X)
		}
		return true
	})
	return out
}

func exprString(e ast.Expr) string {
	var b bytes.Buffer
	_ = printer.Fprint(&b, token.NewFileSet(), e)
	return b.String()
}

// rootedAtUI reports whether e is a chain of calls starting with an
// element, as ui.Button(…).Label(…), or a variable holding one: one made
// in the function, or a parameter, variable or field of type ui.Element,
// or an element of a base's parts.
func (m *migration) rootedAtUI(e ast.Expr) bool {
	for {
		switch x := e.(type) {
		case *ast.Ident:
			if x.Obj == nil {
				return false
			}
			if m.elements[x.Obj] {
				return true
			}
			switch d := x.Obj.Decl.(type) {
			case *ast.Field:
				return isPlainElement(d.Type, m.ui)
			case *ast.ValueSpec:
				return d.Type != nil && isPlainElement(d.Type, m.ui)
			}
			return false
		case *ast.SelectorExpr:
			if id, ok := x.X.(*ast.Ident); ok && id.Obj == nil && m.imported(id.Name) {
				return false // a package's
			}
			return m.facts.elementFields[x.Sel.Name] && !m.facts.otherFields[x.Sel.Name] || partsElements[x.Sel.Name] && m.partsType(x.X) != ""
		case *ast.CallExpr:
			if m.rootName(x) != "" {
				return true
			}
			sel, ok := x.Fun.(*ast.SelectorExpr)
			if !ok || len(x.Args) == 0 && elementReaders[sel.Sel.Name] {
				return false // el.Bounds() is a ui.Rect
			}
			e = sel.X
		default:
			return false
		}
	}
}

// renames are the functions of ui that took another name.
var renames = map[string]string{
	"Scroll":   "ScrollView",
	"Grid":     "Box", // a grid by s.Columns
	"Progress": "ProgressBar",
	// The error boundary of 1.0's first drafts.
	"ErrorBoundary": "Errored",
	// Types renamed for the names 1.0 gave others.
	"Role":           "AccessRole",
	"KeyboardType":   "KeyboardKind",
	"ReturnKeyType":  "ReturnKeyKind",
	"Capitalization": "CapitalizeKind",
	"Transform":      "Matrix",
	// A router's page transitions; ui.Transition is an element's.
	"TransitionAuto":  "PageAuto",
	"TransitionFade":  "PageFade",
	"TransitionMatch": "PageMatch",
	"TransitionNone":  "PageNone",
}

// typeRenames are the types of the old ui whose names 1.0 gave functions:
// named as a type (not called), they take their new names.
var typeRenames = map[string]string{
	"Effect":  "ElementEffect",
	"Current": "AccessCurrent",
}

// styleRenames are the names of ui that moved to package style under
// another name.
var styleRenames = map[string]string{
	"Auto":         "AutoMargin",
	"BorderSolid":  "Solid",
	"BorderDashed": "Dashed",
	// How ScrollIntoView aligns: style.Alignment, whose zero is the nearest.
	"ScrollAlign":  "Alignment",
	"ScrollStart":  "Start",
	"ScrollCenter": "Center",
	"ScrollEnd":    "End",
}

// goneHints say what replaces names of the old ui that 1.0 does not have.
var goneHints = map[string]string{
	"Local":               "ui.Local is gone: make the state in the component with ui.NewSignal, and clean up with ui.OnCleanup",
	"Handle":              "ui.Handle is gone: an ui.Element lasts as long as the element; keep it with .Ref(&el)",
	"Services":            "ui.Services is gone: take c := ui.Current() before a goroutine starts and change signals in c.Post",
	"DataDragOver":        "ui.DataDragOver is gone: use .OnDataDragOver(func(offer transfer.Offer, over bool) { … })",
	"DropData":            "ui.DropData is gone: use .OnDataDrop(options, func(d transfer.Drop) { … })",
	"FileDragOver":        "ui.FileDragOver is gone: use .OnFileDragOver(func(over bool) { … })",
	"DroppedFiles":        "ui.DroppedFiles is gone: use .OnFileDrop(func(files []string) { … })",
	"ListState":           "ui.ListState is gone: List takes items, a key and a row function; selection is a *ui.Signal[K] or a *ui.Set[K]",
	"RefreshState":        "ui.RefreshState is gone: .PullToRefresh(refreshing *ui.Signal[bool], fn)",
	"Ref":                 "ui.Ref is gone: a ui.Element lasts as long as the element; keep it with .Ref(&el)",
	"ToastBase":           "ui.ToastBase is gone: ToastViewportBase's toast function gets each toast's ToastParts, and c.AddToast adds one",
	"Modal":               "ui.Modal is gone: use ui.Dialog(open, func(panel ui.Element) { … })",
	"InputEvent":          "this ui.InputKind is gone: use OnPointer (ui.PointerEvent), OnPointerMove, OnKey (ui.KeyEvent), OnScroll, OnPinch and OnTouch",
	"ElementTransition":   "an element's transition is the attribute ui.Animate(&ui.Transition{…}), with s.Enter(…) and s.Exit(…) in 1.0: as the old one, name Position, Size, Colors and Shadow where it named nothing, and give it Animation: ui.Animation{Duration: 200 * time.Millisecond, Ease: ui.EaseOut} where it had no Duration (see docs/ui/migration.md#animation)",
	"Motion":              "ui.Motion is gone: an element enters and exits with the attributes s.Enter(…) and s.Exit(…), animated by ui.Animate(…) (see docs/ui/migration.md#animation)",
	"GridState":           "ui.GridState is gone: GridView takes items, a key and a cell function; a grid of elements is a Box with s.Columns(…)",
	"Batch":               "ui.Batch is gone: an event handler's writes apply together as it returns; call ui.Flush() where what follows needs them applied",
	"NewResource":         "ui.NewResource is gone: use ui.NewAsync(source, fetch), read with Get inside ui.Loading and ui.Errored; ui.IsPending and ui.Refresh replace Loading() and Refetch() (docs/ui/data.md)",
	"NewResourceFunc":     "ui.NewResourceFunc is gone: use ui.NewAsyncFunc(source, fetch, equal), read with Get inside ui.Loading and ui.Errored (docs/ui/data.md)",
	"Resource":            "ui.Resource is gone: a *ui.Async[T] (ui.NewAsync) is read with Get; Loading and Errored show its first load and its errors (docs/ui/data.md)",
	"ScrollHorizontal":    "ui.ScrollHorizontal is gone: ui.ScrollView().Style(s.Direction(s.Horizontal), s.Overflow(s.ScrollX))",
	"ScrollNearest":       "ui.ScrollNearest is gone: leave ScrollIntoViewOptions' Align unset, which scrolls as little as shows the element",
	"ScrollAlign":         "ui.ScrollAlign is style.Alignment in 1.0 (s.Start, s.Center, s.End; zero is the nearest)",
	"SnapNone":            "ui.SnapNone is gone: leave ScrollSnap unset",
	"Selection":           "ui.Selection is gone: a multiple selection is a *ui.Set[K] (ui.NewSet[K]()) given to the collection's .SelectMany, one row a *ui.Signal[K] given to .Select",
	"Outline":             "ui.Outline is ui.Tree in 1.0: ui.Tree(roots, key, children, func(it T, r ui.TreeRow) { … }); what is open is .Expanded(set), a *ui.Set of keys",
	"OutlineState":        "ui.OutlineState is gone: ui.Tree and ui.OutlineTable take the items, a key and their children; what is open is .Expanded(set), a *ui.Set of keys",
	"OutlineRow":          "ui.OutlineRow is ui.TreeRow in 1.0, the row function's second argument",
	"TreeItem":            "ui.TreeItem is gone: ui.Tree(roots, key, children, row) makes the tree from data, and what is open is .Expanded(set), a *ui.Set of keys",
	"TreeItemParts":       "ui.TreeItemParts is gone: ui.TreeBase(roots, key, children, row) is a Tree without its look",
	"TreeParts":           "ui.TreeParts is gone: ui.TreeBase(roots, key, children, row) is a Tree without its look",
	"AlertDialogWith":     "ui.AlertDialogWith is gone: ui.AlertDialog(open, title, message, ui.AlertButton{Label: …, Destructive: true, OnClick: …})",
	"AlertDismissed":      "ui.AlertDismissed is gone: Escape closes an alert, running none of its buttons' OnClick",
	"FocusedValue":        "ui.FocusedValue is gone: el.FocusBind(sig, value) sets the signal as the element takes the focus; read the signal",
	"Drop":                "ui.Drop is gone: use el.OnDrop(func(v T, at ui.Point) { … })",
	"DragOver":            "ui.DragOver is gone: use el.OnDragOver(func(v T, over bool) { … })",
	"TextLine":            "ui.TextLine is gone: lay text out with ui.ShapeText and read its Lines",
	"MaskImage":           "ui.MaskImage is gone: a Mask's Image is a Gradient (ui.LinearGradient{…})",
	"NewTextShadow":       "ui.NewTextShadow(x, y, blur, color) is the attribute ui.TextShadow(x, y, blur, color) in 1.0, given to Style",
	"NewTextStroke":       "ui.NewTextStroke(width, color) is the attribute ui.TextStroke(width, color) in 1.0, given to Style",
	"MaterialBuilder":     "ui.MaterialBuilder is gone: el.MaterialFunc(fn)",
	"NativeGlassMaterial": "ui.NativeGlassMaterial is gone: el.NativeGlass(spec)",
	"RotationX":           "3D transforms are attributes in 1.0 (s.RotateX, s.RotateY, s.TranslateZ, s.Perspective); painting takes a 2D ui.Matrix",
	"RotationY":           "3D transforms are attributes in 1.0 (s.RotateX, s.RotateY, s.TranslateZ, s.Perspective); painting takes a 2D ui.Matrix",
	"Translation3D":       "3D transforms are attributes in 1.0 (s.RotateX, s.RotateY, s.TranslateZ, s.Perspective); painting takes a 2D ui.Matrix",
	"TranslationZ":        "3D transforms are attributes in 1.0 (s.RotateX, s.RotateY, s.TranslateZ, s.Perspective); painting takes a 2D ui.Matrix",
	"Perspective":         "3D transforms are attributes in 1.0 (s.RotateX, s.RotateY, s.TranslateZ, s.Perspective); painting takes a 2D ui.Matrix",
	"RoleAuto":            "ui.RoleAuto is gone: set no role, and the element's own is used",
	"PopoverMenuOptions":  "ui.PopoverMenuOptions is gone: el.PopoverMenu(build) takes none; style the menu in build: Panel is m.Style(...), Item is m.ItemStyle(...)",
	"TextObject":          "ui.TextObject is gone: the glyphs of a layout marked Object are the boxes of its inline objects; in a RichText, an element stands among the words in place of an object",
}

// contextHints say what replaces the methods of the old *ui.Context that
// 1.0's has not.
var contextHints = map[string]string{
	"AnimationFrame":   "c.AnimationFrame is gone: an animated value (ui.NewAnimated, ui.Spring) or ui.OnFrame asks for frames while it moves; in a Draw, p.RepaintNext()",
	"Invalidate":       "c.Invalidate is gone: change a signal, and what reads it updates (from a goroutine, in c.Post)",
	"Valid":            "c.Valid is gone: a context lasts as long as its window",
	"ReadClipboard":    "c.ReadClipboard is gone: c.Clipboard().Text() (Data for other formats)",
	"MenuPresentation": "c.MenuPresentation is gone (SetMenuPresentation stays)",
	"Router":           "c.Router is gone: keep the *ui.Router you made, or use the *ui.Route a page's function gets",
	"OnShortcut":       "c.OnShortcut is gone: ui.Shortcut(mods, key, fn), for as long as the component is shown; for the keys while the focus is inside an element, el.OnShortcut(mods, key, fn)",
	"OnWindowShortcut": "c.OnWindowShortcut is gone: ui.Shortcut(mods, key, fn), for as long as the component is shown",
	"Focused":          "c.Focused(h) is gone: el.Focused() in a binding, or .OnFocus(fn), on the ui.Element itself",
	"FocusWithin":      "c.FocusWithin(h) is gone: el.FocusWithin() in a binding, on the ui.Element itself",
	"Resolve":          "c.Resolve(h) is gone: keep the ui.Element itself (.Ref(&el))",
	"MeasureText":      "c.MeasureText is gone: lay the text out with ui.ShapeText, or its spans with ui.ShapeRichText, and read its Width and Height",
	"Services":         "c.Services is gone: take c := ui.Current() before a goroutine starts and change signals in c.Post",
}

// readerMethods are the methods of *ui.Context that return a ui.Reader in
// 1.0, with what they return.
var readerMethods = map[string]string{
	"Size":         "ui.Reader[ui.Size] (.Get().Width, .Get().Height)",
	"SafeArea":     "ui.Reader[ui.Insets]",
	"TitleBar":     "ui.Reader[ui.TitleBar]",
	"WindowActive": "ui.Reader[bool]",
	"WindowHidden": "ui.Reader[bool]",
	"Vibrancy":     "ui.Reader[bool]",
	"Region":       "ui.Reader[i18n.Region]",
}

// changedHints say how names of the old ui that 1.0 has work now.
var changedHints = map[string]string{
	"TextLayout":  "a *ui.TextLayout is made by ui.ShapeText(s, style, width) (p.ShapeText in a Draw) and painted with p.Text(l, x, y, color); its Width, Height and Lines are fields, Caret and CaretAt return (x, y, h), IndexAt and PositionAt take (x, y), and its offsets count runes, not UTF-16 units",
	"ScrollState": "a ui.ScrollState is made with ui.NewScrollState() and bound with .TrackScroll(state); read its X(), Y(), MaxX() and MaxY(), and scroll with state.ScrollTo(x, y) (math.MaxFloat32 is the end)",
}

// methodHints say what replaces methods of the old ui's elements that
// 1.0 does not have.
var methodHints = map[string]string{
	"Wrap":                 "",
	"PressedPointer":       "PressedPointer is gone: read Pointer and Pressure of .OnPointer's ui.PointerEvent",
	"OnUnmount":            "OnUnmount is gone: call ui.OnCleanup(fn) in the component",
	"Bind":                 "Bind is gone: keep the element with .Ref(&el)",
	"Animate":              "animations keyed on an element are gone: make an animated value once (ui.AnimateTo, ui.Spring) or animate the element's style with ui.Animate(…)",
	"AnimateTo":            "animations keyed on an element are gone: make an animated value once (ui.AnimateTo, ui.Spring) or animate the element's style with ui.Animate(…)",
	"Spring":               "animations keyed on an element are gone: make an animated value once (ui.Spring) or animate the element's style with ui.Animate(…)",
	"Value":                "",
	"Translate":            "transforms are attributes in 1.0 (s.X, s.Y, s.Scale, s.Rotate…, or s.Pose(s.Transform{…})), animated with ui.Animate(…); ui.Transforms([]s.Transform{…}) composes them in the order given, as the calls did",
	"Rotate":               "transforms are attributes in 1.0 (s.X, s.Y, s.Scale, s.Rotate…, or s.Pose(s.Transform{…})), animated with ui.Animate(…); ui.Transforms([]s.Transform{…}) composes them in the order given, as the calls did",
	"Scale":                "transforms are attributes in 1.0 (s.X, s.Y, s.Scale, s.Rotate…, or s.Pose(s.Transform{…})), animated with ui.Animate(…); ui.Transforms([]s.Transform{…}) composes them in the order given, as the calls did",
	"AnimatePose":          "transforms are attributes in 1.0 (s.X, s.Y, s.Scale, s.Rotate…, or s.Pose(s.Transform{…})), animated with ui.Animate(…); ui.Transforms([]s.Transform{…}) composes them in the order given, as the calls did",
	"Transition":           "transitions are the attribute ui.Animate(&ui.Transition{…}), with s.Enter(…) and s.Exit(…), in 1.0",
	"HandleInput":          "HandleInput is gone: use OnPointer, OnPointerMove, OnKey, OnScroll and OnTouch",
	"MeasureText":          "MeasureText is gone: lay the text out with ui.ShapeText (p.ShapeText in a Draw), or its spans with ui.ShapeRichText, and read its Width and Height",
	"TextLine":             "TextLine is gone: paint the layout with p.TextColored(l, x, y, color, colorAt)",
	"AnimateWith":          "animations keyed on an element are gone: make an animated value once (ui.AnimateTo, ui.NewAnimated) or animate the element's style with ui.Animate(…) (see docs/ui/migration.md#animation)",
	"AnimateColor":         "animations keyed on an element are gone: ui.AnimateColorTo(func() style.Color { … }, a) or ui.NewAnimatedColor, made once (see docs/ui/migration.md#animation)",
	"Keyframes":            "animations keyed on an element are gone: ui.Keyframes(frames, options…), made once; play again with its Play (see docs/ui/migration.md#animation)",
	"Loop":                 "animations keyed on an element are gone: ui.Loop(period, ease), made once (see docs/ui/migration.md#animation)",
	"Timeline":             "timelines are made once in 1.0: tl := ui.NewTimeline(options), driven from handlers with Restart, Play, Pause, Reverse, Seek and SeekProgress; its Tween returns a *ui.Memo[float32] (see docs/ui/migration.md#animation)",
	"Jump":                 "animations keyed on an element are gone: Jump, Velocity and Settled are methods of the *ui.Animated made once (see docs/ui/migration.md#animation)",
	"Velocity":             "animations keyed on an element are gone: Jump, Velocity and Settled are methods of the *ui.Animated made once (see docs/ui/migration.md#animation)",
	"Settled":              "animations keyed on an element are gone: Jump, Velocity and Settled are methods of the *ui.Animated made once (see docs/ui/migration.md#animation)",
	"Arrived":              "Arrived is gone: read the animated value's Settled, or a timeline's Playing",
	"TranslatePercent":     "transforms are attributes in 1.0 (s.TranslatePercent(x, y)), animated with ui.Animate(…)",
	"TranslateZ":           "3D transforms are attributes in 1.0 (s.TranslateZ), with s.Perspective",
	"RotateX":              "3D transforms are attributes in 1.0 (s.RotateX), with s.Perspective",
	"RotateY":              "3D transforms are attributes in 1.0 (s.RotateY), with s.Perspective",
	"Skew":                 "transforms are attributes in 1.0 (s.Skew(x, y)), animated with ui.Animate(…)",
	"Perspective":          "3D transforms are attributes in 1.0 (s.Perspective)",
	"TransformOrigin":      "a transform's origin is an attribute in 1.0 (s.Origin(x, y), fractions of the box, its center when not set)",
	"Transform":            "an element's transform is attributes in 1.0 (s.X, s.Y, s.Scale, s.Rotate, s.Skew…, or s.Pose(s.Transform{…}), or ui.Transforms([]s.Transform{…}) in the order given); painting takes a ui.Matrix (p.Transform)",
	"BackfaceHidden":       "BackfaceHidden is an attribute now: s.BackfaceHidden(true)",
	"ClipInset":            "ClipInset is an attribute now: s.ClipInset(s.Inset{Top, Right, Bottom, Left})",
	"ClipInsetPercent":     "ClipInset is an attribute now: s.ClipInset(s.Inset{…, Percent: true})",
	"BorderStartWidth":     "a border's sides are an attribute in 1.0: s.BorderWidth(s.Pad(top, end, bottom, start).Logical()) for sides that swap right to left",
	"BorderEndWidth":       "a border's sides are an attribute in 1.0: s.BorderWidth(s.Pad(top, end, bottom, start).Logical()) for sides that swap right to left",
	"BorderLinearGradient": "a border's gradient is an attribute in 1.0 (ui.BorderGradient(ui.LinearGradient{…}))",
	"BorderConicGradient":  "a border's gradient is an attribute in 1.0 (ui.BorderGradient(ui.ConicGradient{…}))",
	"Stripes":              "stripes are a gradient in 1.0: ui.GradientFill(ui.Stripes{Color, Width, Gap, Angle})",
	"Masks":                "Masks is Mask in 1.0: el.Mask(layers…), a Mask's Image a ui.Gradient (ui.LinearGradient{…})",
	"MaskLinearGradient":   "masks are el.Mask(ui.Mask{Image: ui.LinearGradient{…}}) in 1.0",
	"MaskRadialGradient":   "masks are el.Mask(ui.Mask{Image: ui.RadialGradient{…}}) in 1.0",
	"MaskConicGradient":    "masks are el.Mask(ui.Mask{Image: ui.ConicGradient{…}}) in 1.0",
	"Mixed":                "Mixed is .AccessMixed(v); a check box of three states is ui.CheckboxState(sig, label) with ui.CheckMixed",
	"IsDisabled":           "IsDisabled is gone: a drawing reads p.Disabled(), true while the element or one it is inside is disabled",
	"Shortcut":             "an element's shortcuts are .OnShortcut(mods, key, fn) in 1.0, or .OnKey(func(ev ui.KeyEvent) bool { … }) returning whether it took the key; window-wide, ui.Shortcut(mods, key, fn)",
	"Clicks":               "Clicks is gone: read Clicks of .OnPointer's ui.PointerEvent",
	"ClickModifiers":       "ClickModifiers is gone: in the element's .OnClick, ui.Current().Modifiers() returns the keys its click was made with",
	"PressedButton":        "PressedButton is gone: read Button of .OnPointer's ui.PointerEvent",
	"PointerPosition":      "PointerPosition is gone: .OnPointerMove(func(x, y float32) { … }), or X and Y of .OnPointer's ui.PointerEvent",
	"PressCanceled":        "PressCanceled is gone: .OnPointer's ui.PointerEvent with Kind ui.PointerCancel",
	"Touches":              "Touches is gone: .OnTouch(func(t ui.Touch) { … })",
	"Dragged":              "Dragged is gone: .OnPointer gets the moves of a press on the element (Kind ui.PointerMove, X and Y in its box) wherever the pointer goes; .Draggable(offset, ui.DraggableOptions{…}) moves it with a *ui.Signal[ui.Point]",
	"DragOffset":           "DragOffset is gone: .Draggable(offset, options) writes the offset, a *ui.Signal[ui.Point]",
	"DragVelocity":         "DragVelocity is gone: DraggableOptions' OnDragEnd gets the velocity",
	"Highlighted":          "Highlighted is gone: a menu item's .OnHighlight(fn), a combobox's Highlighted()",
	"HandleTextInput":      "HandleTextInput is gone: el.TextInputClient(client), or el.TextClient(tc)",
	"TextCaret":            "TextCaret is gone: the text client reports its caret (el.TextInputClient, el.TextClient)",
	"InputMethod":          "InputMethod is a method of *ui.TextInputElement and *ui.TextAreaElement: call it on what ui.TextInput / ui.TextArea returns (before Style); an editor of its own: el.TextInputClient(client), whose NoInputMethod keeps input methods out",
	"ReplaceText":          "ReplaceText is a method of *ui.TextInputElement and *ui.TextAreaElement: call it on what ui.TextInput / ui.TextArea returns (before Style)",
	"Composing":            "Composing is a method of *ui.TextInputElement and *ui.TextAreaElement: call it on what ui.TextInput / ui.TextArea returns (before Style)",
	"ItemKey":              "ItemKey is gone: a collection's key is its second argument (ui.List(items, key, row))",
	"Selection":            "Selection is gone: a collection's .Select(sig) takes a *ui.Signal[K], .SelectMany(set) a *ui.Set[K]",
	"RowDoubleClicked":     "RowDoubleClicked is gone: the collection's .OnActivate(func(item T) { … }) runs on a double click and on Enter",
	"SplitGap":             "SplitGap is a split's .Gap in 1.0, called before Style",
	"SplitLimits":          "SplitLimits is a split's .Limits in 1.0, called before Style",
	"SplitReset":           "SplitReset is a split's .Reset in 1.0, called before Style",
	"SplitSecond":          "SplitSecond is a split's .Second in 1.0, called before Style",
	"InViewAmount":         "InViewAmount is gone: el.InView(ui.InViewOptions{Amount: …}), a ui.Reader[bool]",
	"InViewMargin":         "InViewMargin is gone: el.InView(ui.InViewOptions{Margin: …}), a ui.Reader[bool]",
	"DrawObjects":          "DrawObjects is gone: make the object an element inside the RichText, where it stands among the words, as ui.Box().Style(s.Width(w), s.Height(h)).Draw(fn)",
	"TextObjects":          "TextObjects is gone: make each object an element inside the RichText, where it stands among the words",
	"Inline":               "Inline is gone: make the elements inside ui.RichText(func() { … }), where they stand among its words",
	"LinkMenu":             "LinkMenu is gone: give the link, a Text or Link inside the RichText, its own .ContextMenu",
	"LinkTooltip":          "LinkTooltip is gone: give the link, a Text or Link inside the RichText, its own .Tooltip, or wrap it in ui.TooltipBase",
}

// rewriteExprs rewrites calls and selectors: context arguments, moved
// and renamed names, the theme's colors, and fluent styles.
func (m *migration) rewriteExprs() {
	m.rewrite(m.f)
	m.dropThemes()
}

// findLocals finds the local variables holding c.Theme() and elements.
func (m *migration) findLocals() {
	ast.Inspect(m.f, func(n ast.Node) bool {
		as, ok := n.(*ast.AssignStmt)
		if !ok || as.Tok != token.DEFINE || len(as.Lhs) != len(as.Rhs) {
			return true
		}
		for i, rhs := range as.Rhs {
			id, ok := as.Lhs[i].(*ast.Ident)
			if !ok || id.Obj == nil {
				continue
			}
			if call, ok := rhs.(*ast.CallExpr); ok {
				if sel, ok := call.Fun.(*ast.SelectorExpr); ok && sel.Sel.Name == "Theme" && len(call.Args) == 0 && (m.isContext(sel.X) || m.isCurrent(sel.X)) {
					m.themes[id.Obj] = true
				}
			}
			if name := m.rootName(rhs); name != "" && m.isElementMaker(name) {
				m.elements[id.Obj] = true
			}
		}
		return true
	})
}

// isElementMaker reports whether name (from rootName) is a function or method
// that returns a ui element, excluding functions that moved to package style
// (like ui.Hex or ui.RGB) and value helpers.
func (m *migration) isElementMaker(name string) bool {
	if elementFuncs[name] || m.facts.elements[name] || name == "Root" {
		return true
	}
	if to, ok := renames[name]; ok && elementFuncs[to] {
		return true
	}
	switch name {
	case "ScrollBoth", "ScrollHorizontal", "Outline", "Modal", "ToastBase", "terminal.View", "ui.Element":
		return true
	}
	return false
}

// dropThemes drops t := c.Theme() where nothing uses t any more.
func (m *migration) dropThemes() {
	m.setParents()
	used := map[*ast.Object]bool{}
	ast.Inspect(m.f, func(n ast.Node) bool {
		if id, ok := n.(*ast.Ident); ok && id.Obj != nil && m.themes[id.Obj] {
			if as, ok := m.parents[id].(*ast.AssignStmt); ok && as.Tok == token.DEFINE {
				for _, l := range as.Lhs {
					if l == id {
						return true
					}
				}
			}
			used[id.Obj] = true
		}
		return true
	})
	ast.Inspect(m.f, func(n ast.Node) bool {
		b, ok := n.(*ast.BlockStmt)
		if !ok {
			return true
		}
		kept := b.List[:0]
		for _, s := range b.List {
			if as, ok := s.(*ast.AssignStmt); ok && as.Tok == token.DEFINE && len(as.Lhs) == 1 {
				if id, ok := as.Lhs[0].(*ast.Ident); ok && id.Obj != nil && m.themes[id.Obj] && !used[id.Obj] {
					continue
				}
			}
			kept = append(kept, s)
		}
		b.List = kept
		return true
	})
}

// textf turns ui.Text(fmt.Sprintf(f, args...)) into ui.Textf(f, args...).
func textf(call *ast.CallExpr) {
	if len(call.Args) != 1 {
		return
	}
	inner, ok := call.Args[0].(*ast.CallExpr)
	if !ok || len(inner.Args) == 0 || inner.Ellipsis.IsValid() {
		return
	}
	if s, ok := inner.Fun.(*ast.SelectorExpr); ok && s.Sel.Name == "Sprintf" {
		if id, ok := s.X.(*ast.Ident); ok && id.Name == "fmt" && id.Obj == nil {
			sel := call.Fun.(*ast.SelectorExpr)
			sel.Sel = &ast.Ident{Name: "Textf", NamePos: sel.Sel.Pos()}
			call.Args = inner.Args
		}
	}
}

// fromCurrent reports whether e is a variable declared as ui.Current(),
// as the migration declares one in place of a context parameter.
func (m *migration) fromCurrent(e ast.Expr) bool {
	id, ok := e.(*ast.Ident)
	if !ok || id.Obj == nil {
		return false
	}
	as, ok := id.Obj.Decl.(*ast.AssignStmt)
	if !ok || len(as.Lhs) != len(as.Rhs) {
		return false
	}
	for i, l := range as.Lhs {
		if l, ok := l.(*ast.Ident); ok && l.Obj == id.Obj {
			return m.isCurrent(as.Rhs[i])
		}
	}
	return false
}

// isCurrent reports whether e is ui.Current().
func (m *migration) isCurrent(e ast.Expr) bool {
	call, ok := e.(*ast.CallExpr)
	return ok && len(call.Args) == 0 && m.isUI(call.Fun, "Current")
}

// rewrite rewrites the expressions under n, innermost first.
func (m *migration) rewrite(n ast.Node) {
	replace(n, func(e ast.Expr) ast.Expr {
		switch x := e.(type) {
		case *ast.SelectorExpr:
			return m.rewriteSelector(x)
		case *ast.CallExpr:
			return m.rewriteCall(x)
		case *ast.CompositeLit:
			// Spans first: what is left of a ui.Span literal is a Style.
			r := m.rewriteSpans(x)
			if lit, ok := r.(*ast.CompositeLit); ok {
				return m.rewriteLiteral(lit)
			}
			return r
		case *ast.UnaryExpr:
			// &t.Surface → s.Palette.Surface: the colors that were
			// pointers (nil, the default) are values, zero the default.
			if x.Op == token.AND && m.isPalette(x.X) {
				return x.X
			}
		}
		return e
	})
}

// fontFields are the ui.Style fields of a ui.Font's.
var fontFields = map[string]string{
	"Family": "Font", "Size": "FontSize", "Weight": "FontWeight", "Italic": "Italic",
	"Features": "FontFeatures", "LineHeight": "LineHeight",
}

// fontStyle returns the ui.Style literal a ui.Font literal e becomes, and
// whether it could: e is one already, or a ui.Font of fields a Style has.
func (m *migration) fontStyle(e ast.Expr) (ast.Expr, bool) {
	lit, ok := e.(*ast.CompositeLit)
	if !ok {
		return e, false
	}
	if m.isUI(lit.Type, "Style") {
		return e, true
	}
	if !m.isUI(lit.Type, "Font") {
		return e, false
	}
	for _, el := range lit.Elts {
		kv, ok := el.(*ast.KeyValueExpr)
		if !ok {
			return e, false
		}
		k, ok := kv.Key.(*ast.Ident)
		if !ok || fontFields[k.Name] == "" {
			return e, false
		}
	}
	for _, el := range lit.Elts {
		k := el.(*ast.KeyValueExpr).Key.(*ast.Ident)
		k.Name = fontFields[k.Name]
	}
	lit.Type.(*ast.SelectorExpr).Sel.Name = "Style"
	return lit, true
}

// isPalette reports whether e is a color of s.Palette.
func (m *migration) isPalette(e ast.Expr) bool {
	sel, ok := e.(*ast.SelectorExpr)
	if !ok || !paletteColors[sel.Sel.Name] {
		return false
	}
	p, ok := sel.X.(*ast.SelectorExpr)
	if !ok || p.Sel.Name != "Palette" {
		return false
	}
	id, ok := p.X.(*ast.Ident)
	return ok && id.Obj == nil && m.style != "" && id.Name == m.style
}

// rewriteLiteral rewrites composite literals whose fields changed.
func (m *migration) rewriteLiteral(lit *ast.CompositeLit) ast.Expr {
	sel, ok := lit.Type.(*ast.SelectorExpr)
	if !ok {
		return lit
	}
	pkg, ok := sel.X.(*ast.Ident)
	if !ok || pkg.Obj != nil {
		return lit
	}
	key := func(kv ast.Expr) string {
		if kv, ok := kv.(*ast.KeyValueExpr); ok {
			if id, ok := kv.Key.(*ast.Ident); ok {
				return id.Name
			}
		}
		return ""
	}
	switch {
	case m.transforms[sel] && len(lit.Elts) == 0:
		// ui.Transform{} was no transform; ui.Matrix{} collapses the plane.
		return &ast.SelectorExpr{X: sel.X, Sel: &ast.Ident{Name: "Identity", NamePos: sel.Sel.Pos()}}
	case pkg.Name == m.style && sel.Sel.Name == "Color" && len(lit.Elts) > 0:
		// style.Color{R, G, B, A} literals leave unexported set=false and are
		// silently ignored by style attributes.
		m.todo(lit, "style.Color{…} literals are ignored by style attributes in 1.0 (unexported set flag): use s.RGB, s.RGBA or s.Hex")
	case pkg.Name == m.style && sel.Sel.Name == "Pose":
		// ui.Pose{Fade: f}: style.Transform has no Fade.
		kept := lit.Elts[:0]
		for _, e := range lit.Elts {
			if key(e) == "Fade" {
				m.todo(lit, "style.Transform has no Fade: fade with s.Opacity(1 - fade) (Fade "+exprString(e.(*ast.KeyValueExpr).Value)+" was left out)")
				continue
			}
			kept = append(kept, e)
		}
		lit.Elts = kept
	case pkg.Name == m.ui && sel.Sel.Name == "ScrollIntoViewOptions":
		// Block and Inline are one Align for both axes.
		var axes []int
		for i, e := range lit.Elts {
			if k := key(e); k == "Block" || k == "Inline" {
				axes = append(axes, i)
			}
		}
		if len(axes) > 0 {
			kv := lit.Elts[axes[0]].(*ast.KeyValueExpr)
			kv.Key = &ast.Ident{Name: "Align", NamePos: kv.Key.Pos()}
			if len(axes) > 1 {
				m.todo(lit, "ScrollIntoViewOptions has one Align for both axes in 1.0 (zero: as little as shows it): Inline was left out")
				lit.Elts = append(lit.Elts[:axes[1]:axes[1]], lit.Elts[axes[1]+1:]...)
			}
		}
	case m.richtext != "" && pkg.Name == m.richtext && sel.Sel.Name == "ParagraphStyle":
		for _, e := range lit.Elts {
			if key(e) == "Align" {
				kv := e.(*ast.KeyValueExpr)
				kv.Value = m.richtextAlign(kv.Value)
			}
		}
	}
	return lit
}

// richtextAlign turns an alignment of ui (style's now) into
// richtext.Alignment's, which ui/richtext takes in 1.0.
func (m *migration) richtextAlign(e ast.Expr) ast.Expr {
	sel, ok := e.(*ast.SelectorExpr)
	if !ok {
		return e
	}
	id, ok := sel.X.(*ast.Ident)
	if !ok || id.Obj != nil || id.Name != m.style && id.Name != m.ui {
		return e
	}
	to := map[string]string{"Start": "AlignStart", "Center": "AlignCenter", "End": "AlignEnd"}[sel.Sel.Name]
	if to == "" {
		return e
	}
	return &ast.SelectorExpr{X: &ast.Ident{Name: m.richtext, NamePos: sel.Pos()}, Sel: &ast.Ident{Name: to, NamePos: sel.Sel.Pos()}}
}

func (m *migration) rewriteSelector(sel *ast.SelectorExpr) ast.Expr {
	// ui.Hex, ui.Center, ui.CursorPointer… → style's.
	if m.isUI(sel, "") {
		name := sel.Sel.Name
		call, called := m.parents[sel].(*ast.CallExpr)
		called = called && call.Fun == sel
		if called && (name == "ScrollBoth" || name == "ScrollHorizontal") {
			return sel // rewriteCall makes a ScrollView
		}
		if name == "Transition" && m.old && !called {
			// The old ui's Transition was a router's; 1.0's is an
			// element's, made as a literal and held by pointer.
			switch m.parents[sel].(type) {
			case *ast.CompositeLit, *ast.StarExpr:
			default:
				sel.Sel = &ast.Ident{Name: "PageTransition", NamePos: sel.Sel.Pos()}
				return sel
			}
		}
		if to, ok := typeRenames[name]; ok && !called {
			sel.Sel = &ast.Ident{Name: to, NamePos: sel.Sel.Pos()}
			return sel
		}
		if to, ok := renames[name]; ok {
			if name == "Transform" {
				m.transforms[sel] = true
				m.todoOnce(sel, "ui.Transform is ui.Matrix in 1.0, whose zero value collapses the plane (ui.Transform{} was no transform): start from ui.Identity; p.Transform takes the origin as m.Around(x, y); 3D is an element's s.Pose(s.Transform{…}) or s.RotateX/s.RotateY/s.TranslateZ/s.Perspective")
			}
			sel.Sel = &ast.Ident{Name: to, NamePos: sel.Sel.Pos()}
			return sel
		}
		if to, ok := styleRenames[name]; ok {
			return &ast.SelectorExpr{X: &ast.Ident{Name: m.styleName(), NamePos: sel.Pos()}, Sel: &ast.Ident{Name: to, NamePos: sel.Sel.Pos()}}
		}
		if styleNames[name] && !uiNames[name] && goneHints[name] == "" {
			return &ast.SelectorExpr{X: &ast.Ident{Name: m.styleName(), NamePos: sel.Pos()}, Sel: sel.Sel}
		}
		return sel
	}
	// parts.Track of ui.SegmentedBase → parts.Group.
	if sel.Sel.Name == "Track" && m.partsType(sel.X) == "SegmentedParts" {
		sel.Sel = &ast.Ident{Name: "Group", NamePos: sel.Sel.Pos()}
		return sel
	}
	// t.TextMuted with t := c.Theme(), c.Theme().TextMuted → s.Palette.TextMuted,
	// except inside Mix/MixOklab/Over where Palette tokens would mix as black.
	if paletteColors[sel.Sel.Name] && !m.inColorBlend(sel) {
		theme := false
		switch x := sel.X.(type) {
		case *ast.Ident:
			theme = x.Obj != nil && m.themes[x.Obj]
		case *ast.CallExpr:
			if s, ok := x.Fun.(*ast.SelectorExpr); ok && s.Sel.Name == "Theme" && len(x.Args) == 0 && (m.isContext(s.X) || m.isCurrent(s.X)) {
				theme = true
			}
		}
		if theme {
			return &ast.SelectorExpr{
				X:   &ast.SelectorExpr{X: &ast.Ident{Name: m.styleName(), NamePos: sel.Pos()}, Sel: ast.NewIdent("Palette")},
				Sel: sel.Sel,
			}
		}
	}
	return sel
}

// callee is the function a call calls, without the type arguments written
// out: one (ui.NewMemo[int]) or several (ui.NewAsync[string, []string]).
func callee(fun ast.Expr) ast.Expr {
	switch ix := fun.(type) {
	case *ast.IndexExpr:
		return ix.X
	case *ast.IndexListExpr:
		return ix.X
	}
	return fun
}

func (m *migration) rewriteCall(call *ast.CallExpr) (out ast.Expr) {
	fun := callee(call.Fun)
	// Drop the context, keeping its key on the element.
	ui := m.isUI(fun, "")
	index, component := m.component(fun)
	if len(call.Args) > 0 && (ui || m.isTerminalView(fun) || component && index == 0) {
		first := call.Args[0]
		switch {
		case m.isContext(first):
			call.Args = call.Args[1:]
		case m.isContextKey(first):
			call.Args = call.Args[1:]
			defer func() {
				key := first.(*ast.CallExpr)
				at := key.Fun.(*ast.SelectorExpr).Sel.Pos()
				out = &ast.CallExpr{
					Fun:    &ast.SelectorExpr{X: out, Sel: &ast.Ident{Name: "Key", NamePos: at}},
					Lparen: key.Lparen, Args: key.Args, Rparen: key.Rparen,
				}
			}()
		}
		if !ui {
			return call
		}
		name := fun.(*ast.SelectorExpr).Sel.Name
		if name == "RichText" {
			return m.richText(call)
		}
		if name == "Text" {
			textf(call)
		}
		m.pointerArgs(call, name)
		if (name == "ShapeText" || name == "ShapeRichText" || name == "ShapeRichTextWith") && len(call.Args) >= 2 {
			// The font a text is laid out in is a ui.Style in 1.0.
			if st, ok := m.fontStyle(call.Args[1]); ok {
				call.Args[1] = st
			} else if m.old && !m.fromStyle(call.Args[1]) {
				m.todoOnce(call, "ui."+name+" takes style attributes in place of a ui.Font in 1.0: s.Of(s.Font(family), s.FontSize(size), s.FontWeight(weight), s.Italic(…), s.FontFeatures(…), s.LineHeight(…))")
			}
		}
		switch {
		case (name == "ScrollBoth" || name == "ScrollHorizontal") && len(call.Args) == 0:
			// ui.ScrollBoth(c) → ui.ScrollView().Style(ui.Style{Overflow: s.ScrollBoth}).
			sel := fun.(*ast.SelectorExpr)
			at := sel.Sel.Pos()
			fields := []field{{"Overflow", m.styleValue("ScrollBoth")}}
			if name == "ScrollHorizontal" {
				fields = []field{{"Direction", m.styleValue("Horizontal")}, {"Overflow", m.styleValue("ScrollX")}}
			}
			lit := &ast.CompositeLit{Type: &ast.SelectorExpr{X: ast.NewIdent(m.ui), Sel: ast.NewIdent("Style")}}
			m.made[lit] = true
			m.merge(lit, fields)
			view := &ast.CallExpr{Fun: &ast.SelectorExpr{X: sel.X, Sel: &ast.Ident{Name: "ScrollView", NamePos: at}}, Lparen: call.Lparen, Rparen: call.Rparen}
			out := &ast.CallExpr{Fun: &ast.SelectorExpr{X: view, Sel: &ast.Ident{Name: "Style", NamePos: call.Rparen}}, Lparen: call.Rparen, Args: []ast.Expr{lit}, Rparen: call.Rparen}
			place(lit, call.Rparen)
			return out
		case name == "Switch" && len(call.Args) == 1:
			m.todo(call, "ui.Switch takes a label in 1.0, as Checkbox does: ui.Switch(on, \"Label\")")
		case (name == "TabsBase" || name == "SegmentedBase") && len(call.Args) == 2:
			// The count of tabs is the count of Tab calls.
			call.Args = call.Args[:1]
		case name == "TooltipBase" && len(call.Args) == 2:
			m.todo(call, "ui.TooltipBase takes the tip's text in 1.0, which also names the anchor for assistive technology: ui.TooltipBase(anchor, text, fn)")
		}
		return m.styleChain(call)
	}
	if out, ok := m.richChildren(call); ok {
		return out
	}
	// A function or method of the package taking a context: drop it.
	name := ""
	switch f := fun.(type) {
	case *ast.Ident:
		name = f.Name
	case *ast.SelectorExpr:
		name = f.Sel.Name
	}
	// Any other call: the context goes, as it went from ui's types'
	// methods (Router.View) and from the package's functions.
	f, own := m.facts.funcs[name]
	args := call.Args[:0]
	for i, arg := range call.Args {
		switch {
		case m.isContext(arg):
			continue
		case own && f.takes(call, i) && m.isContextKey(arg):
			m.todo(call, name+" no longer takes a context: give the key to the element it makes with .Key")
			continue
		case own && f.takes(call, i):
			// The function lost its context whatever gives it here
			// (ui.Current(), a variable of it): its call must too.
			if id, ok := arg.(*ast.Ident); ok && id.Obj != nil {
				m.given[id.Obj] = true
			}
			if !m.isCurrent(arg) && !m.isCurrentVar(arg) {
				m.todo(call, name+" reads ui.Current() itself in 1.0, where this call gave it a context taken elsewhere: call it while that window's view, handlers or effects run, or keep the context in a parameter of another type")
			}
			continue
		}
		args = append(args, arg)
	}
	call.Args = args
	if out := m.rewriteMethod(call, fun); out != nil {
		return out
	}
	if sel, ok := fun.(*ast.SelectorExpr); ok && m.rootedAtUI(sel.X) {
		return m.styleChain(call)
	}
	return call
}

// pointerHints say what the collections given a pointer take in 1.0.
var pointerHints = map[string]string{
	"List":         "ui.List takes the items and a key in 1.0, not a *ListState: ui.List(items, func(it T) K { … }, func(it T, r ui.ListRow) { … }); what ListState held are the list's methods (.Select, .SelectMany, .FollowEnd, .RowHeight…)",
	"Table":        "ui.Table takes the items and a key in 1.0, not a *ListState: ui.Table(items, key, columns, func(it T, col int) { … }); selection is .Select or .SelectMany",
	"OutlineTable": "ui.OutlineTable takes the items, a key and their children in 1.0, not an *OutlineState: ui.OutlineTable(items, key, children, columns, func(it T, col int) { … }); what is open is .Expanded(set)",
	"Outline":      "ui.Outline is ui.Tree in 1.0: ui.Tree(roots, key, children, func(it T, r ui.TreeRow) { … }); what is open is .Expanded(set), a *ui.Set of keys",
	"GridView":     "ui.GridView takes the items and a key in 1.0, not a *GridState: ui.GridView(items, key, func(it T, r ui.ListRow) { … }).CellSize(minWidth, height)",
	"Breadcrumbs":  "ui.Breadcrumbs takes a function in 1.0, not a pointer: ui.Breadcrumbs(items, func(i int) { … }) runs it with the crumb chosen",
}

// pointerArgs leaves a TODO at a call of ui's function name given a
// pointer: 1.0's widgets bind signals.
func (m *migration) pointerArgs(call *ast.CallExpr, name string) {
	if pointerFuncs[name] {
		return
	}
	for _, arg := range call.Args {
		if u, ok := arg.(*ast.UnaryExpr); ok && u.Op == token.AND {
			if _, lit := u.X.(*ast.CompositeLit); lit {
				continue
			}
			if hint := pointerHints[name]; hint != "" {
				m.todo(call, hint)
				return
			}
			m.todo(call, "ui."+name+" takes a signal in 1.0, not a pointer: keep "+exprString(u.X)+" in a *ui.Signal and pass it")
		}
	}
}

// isPainter reports whether e names a parameter of type *ui.Painter.
func (m *migration) isPainter(e ast.Expr) bool {
	id, ok := e.(*ast.Ident)
	if !ok || id.Obj == nil {
		return false
	}
	f, ok := id.Obj.Decl.(*ast.Field)
	if !ok {
		return false
	}
	star, ok := f.Type.(*ast.StarExpr)
	return ok && m.isUI(star.X, "Painter")
}

// rootedAtMenu reports whether e is a call chain rooted at a *ui.Menu
// parameter, such as m.Item("Copy").
func (m *migration) rootedAtMenu(e ast.Expr) bool {
	for {
		switch x := e.(type) {
		case *ast.Ident:
			if x.Obj == nil {
				return false
			}
			f, ok := x.Obj.Decl.(*ast.Field)
			if !ok {
				return false
			}
			star, ok := f.Type.(*ast.StarExpr)
			return ok && m.isUI(star.X, "Menu")
		case *ast.CallExpr:
			sel, ok := x.Fun.(*ast.SelectorExpr)
			if !ok {
				return false
			}
			e = sel.X
		default:
			return false
		}
	}
}

// rewriteMethod rewrites the calls of methods, and of other packages'
// functions, whose arguments changed in a way the syntax tells: it
// returns nil for the others.
func (m *migration) rewriteMethod(call *ast.CallExpr, fun ast.Expr) ast.Expr {
	sel, ok := fun.(*ast.SelectorExpr)
	if !ok {
		return nil
	}
	name, a := sel.Sel.Name, call.Args
	switch {
	case m.isPainter(sel.X) && name == "Stroke" && len(a) == 4:
		// p.Stroke(r, c, radius, width) → p.Border(r, c, width, radius).
		sel.Sel = &ast.Ident{Name: "Border", NamePos: sel.Sel.Pos()}
		call.Args = []ast.Expr{a[0], a[1], a[3], a[2]}
		return call
	case m.isPainter(sel.X) && name == "Transform" && len(a) == 4:
		// p.Transform(t, ox, oy, fn) → p.Transform(t.Around(ox, oy), fn).
		around := &ast.CallExpr{Fun: &ast.SelectorExpr{X: a[0], Sel: &ast.Ident{Name: "Around", NamePos: a[1].Pos()}}, Lparen: a[1].Pos(), Args: []ast.Expr{a[1], a[2]}, Rparen: a[2].End()}
		call.Args = []ast.Expr{around, a[3]}
		return call
	case m.isPainter(sel.X) && name == "After" && len(a) == 1:
		// p.After(d) → p.RepaintAfter(d).
		sel.Sel = &ast.Ident{Name: "RepaintAfter", NamePos: sel.Sel.Pos()}
		return call
	case m.isPainter(sel.X) && name == "FocusRing" && len(a) == 2:
		if lit, ok := a[1].(*ast.CompositeLit); ok {
			m.todo(call, "p.FocusRing takes one radius in 1.0, not four: p.FocusRing(r, radius) (was "+exprString(lit)+")")
		}
	case m.isPainter(sel.X) && name == "MeasureText":
		m.todoOnce(call, methodHints["MeasureText"])
	case (name == "Tab" || name == "Segment") && len(a) == 1 && m.fromBase(sel.X):
		// The n-th call is tab n.
		m.todo(call, "."+name+"() takes no index in 1.0: the first call makes "+strings.ToLower(name)+" 0, the next "+strings.ToLower(name)+" 1, so call it in their order (it was "+exprString(a[0])+")")
		call.Args = nil
		return call
	}
	id, ok := sel.X.(*ast.Ident)
	if !ok || id.Obj != nil {
		// A method: doc.SetAlign(ui.Center) of ui/richtext.
		if name == "SetAlign" && len(a) == 1 && m.richtext != "" {
			a[0] = m.richtextAlign(a[0])
		}
		return nil
	}
	switch {
	case m.richtext != "" && id.Name == m.richtext && name == "DefaultTheme" && len(a) == 1:
		// richtext.DefaultTheme(c.Theme()) → richtext.DefaultTheme().
		call.Args = nil
		return call
	case m.glass != "" && id.Name == m.glass && name == "NewGroup" && len(a) == 0:
		// glass.NewGroup(c) → glass.NewGroup(glass.Group{}).
		call.Args = []ast.Expr{&ast.CompositeLit{Type: &ast.SelectorExpr{X: ast.NewIdent(m.glass), Sel: ast.NewIdent("Group")}, Lbrace: call.Rparen, Rbrace: call.Rparen}}
		m.todo(call, "glass.NewGroup takes the group's settings in 1.0: set its Radius, Merge, Tint… in the glass.Group literal, not on the group after; Merge 0 is now 24, a negative Merge keeps panes apart; Pane is a method of the *glass.GroupElement it returns")
		return call
	}
	return nil
}

// fromBase reports whether e is the parts of ui.TabsBase or
// ui.SegmentedBase, or a variable or parameter holding them.
func (m *migration) fromBase(e ast.Expr) bool {
	name := m.partsType(e)
	return name == "TabsParts" || name == "SegmentedParts"
}

// partsElements are the fields of the parts of bases holding an element,
// 0.x's and 1.0's: SegmentedParts' Track is Group in 1.0.
var partsElements = set("Root", "Trigger", "Input", "Group", "Button", "Arrow", "List", "Row", "Track")

// partsType is the type of the parts of a base that e is, as
// "SegmentedParts": the call of the base, a variable it made, or a
// parameter or variable of that type; "" for another value.
func (m *migration) partsType(e ast.Expr) string {
	if id, ok := e.(*ast.Ident); ok && id.Obj != nil {
		var t ast.Expr
		switch d := id.Obj.Decl.(type) {
		case *ast.Field:
			t = d.Type
		case *ast.ValueSpec:
			t = d.Type
		}
		if star, ok := t.(*ast.StarExpr); ok {
			t = star.X
		}
		if t != nil && m.isUI(t, "") && strings.HasSuffix(t.(*ast.SelectorExpr).Sel.Name, "Parts") {
			return t.(*ast.SelectorExpr).Sel.Name
		}
	}
	name := m.baseRoot(e)
	if t := partsFuncs[name]; t != "" {
		return t
	}
	if before, ok := strings.CutSuffix(name, "Base"); ok {
		return before + "Parts"
	}
	return ""
}

// imported reports whether name is the name of a package f imports.
func (m *migration) imported(name string) bool {
	for _, im := range m.f.Imports {
		p, _ := strconv.Unquote(im.Path.Value)
		if im.Name != nil && im.Name.Name == name || im.Name == nil && filepath.Base(p) == name {
			return true
		}
	}
	return false
}

// baseRoot is rootName of e, or of what the variable e was made with.
func (m *migration) baseRoot(e ast.Expr) string {
	if id, ok := e.(*ast.Ident); ok && id.Obj != nil {
		if as, ok := id.Obj.Decl.(*ast.AssignStmt); ok {
			for i, l := range as.Lhs {
				if l, ok := l.(*ast.Ident); ok && l.Obj == id.Obj && i < len(as.Rhs) {
					e = as.Rhs[i]
				}
			}
		}
	}
	return m.rootName(e)
}

// isContextKey reports whether e is c.Key(k) on a removed context.
func (m *migration) isContextKey(e ast.Expr) bool {
	call, ok := e.(*ast.CallExpr)
	if !ok || len(call.Args) != 1 {
		return false
	}
	sel, ok := call.Fun.(*ast.SelectorExpr)
	return ok && sel.Sel.Name == "Key" && m.isContext(sel.X)
}

// leftovers leaves TODOs at what the rewrite could not migrate: the
// removed context still used for what 1.0's context has not, names and
// methods that went.
func (m *migration) leftovers() {
	// The old ui had no ui.NewScrollState: a file that calls it already
	// makes its scroll states as 1.0 does.
	newScroll := false
	ast.Inspect(m.f, func(n ast.Node) bool {
		if call, ok := n.(*ast.CallExpr); ok && m.isUI(call.Fun, "NewScrollState") {
			newScroll = true
		}
		return !newScroll
	})
	ast.Inspect(m.f, func(n ast.Node) bool {
		switch x := n.(type) {
		case *ast.SelectorExpr:
			if m.isContext(x.X) && !contextMethods[x.Sel.Name] {
				hint := "c." + x.Sel.Name + " is not in 1.0's *ui.Context"
				switch x.Sel.Name {
				case "Key":
					hint = "c.Key is gone: give an element its key with .Key(k), and keyed rows with ui.For"
				case "Shortcut":
					hint = "c.Shortcut is gone: use ui.Shortcut(mods, key, func() { … })"
				}
				if h := contextHints[x.Sel.Name]; h != "" {
					hint = h
				}
				m.todoOnce(x, hint)
			}
			if hint := changedHints[x.Sel.Name]; hint != "" && m.isUI(x, "") && m.old && !(x.Sel.Name == "ScrollState" && newScroll) {
				m.todoOnce(x, hint)
			}
			if m.isUI(x, "Selector") {
				if _, ok := m.parents[x].(*ast.IndexExpr); !ok {
					m.todoOnce(x, "ui.Selector is a reactive selector in 1.0 (ui.NewSelector); a collection's multiple selection is a *ui.Set[K] given to .SelectMany, one row a *ui.Signal[K] given to .Select")
				}
			}
			if m.isUI(x, "Placement") && m.old {
				if _, ok := m.parents[x].(*ast.CompositeLit); !ok {
					m.todoOnce(x, "ui.Placement places popovers and menus in 1.0 (Side, Align, Offset); where a timeline's tween starts (ui.AtTime, ui.AfterPrevious…) is a ui.TweenPlacement")
				}
			}
			if m.isUI(x, "") && !uiNames[x.Sel.Name] && !m.textEffectRewritten(x) {
				hint := goneHints[x.Sel.Name]
				if hint == "" && strings.HasPrefix(x.Sel.Name, "Input") {
					hint = goneHints["InputEvent"]
				}
				if hint == "" {
					hint = "ui." + x.Sel.Name + " is not in 1.0: see docs/ui/migration.md"
				}
				m.todoOnce(x, hint)
			}
		case *ast.CallExpr:
			m.changedCall(x)
			sel, ok := x.Fun.(*ast.SelectorExpr)
			if !ok {
				return true
			}
			if sel.Sel.Name == "Chosen" && m.rootedAtMenu(sel.X) {
				m.todo(x, pollHints["Chosen"])
				return true
			}
			if !m.rootedAtUI(sel.X) {
				return true
			}
			if root := m.rootName(sel.X); uiNames[root] && !elementFuncs[root] {
				return true // a value of ui, as ui.Rotation(45).Around(x, y)
			}
			if partsMethods[sel.Sel.Name] && m.partsType(sel.X) != "" {
				return true // of a base's parts, as TabsParts.Tab
			}
			name := sel.Sel.Name
			if m.isMethod(name, sel.X, len(x.Args)) {
				return true
			}
			if hint, ok := pollHints[name]; ok {
				m.todo(x, hint)
				return true
			}
			if _, ok := styleMethods[name]; ok && methodHints[name] == "" {
				m.todo(x, m.attrHint(name, x.Args))
				return true
			}
			hint, ok := methodHints[name]
			if ok && hint == "" {
				return true
			}
			if !ok {
				hint = "." + name + " is not in 1.0: see docs/ui/migration.md"
			}
			m.todoOnce(x, hint)
		}
		return true
	})
}

// changedCall leaves TODOs at calls 1.0 has with the same name and
// another shape or meaning.
func (m *migration) changedCall(call *ast.CallExpr) {
	sel, ok := call.Fun.(*ast.SelectorExpr)
	if !ok {
		return
	}
	name := sel.Sel.Name
	parent := m.parents[call]
	_, chained := parent.(*ast.SelectorExpr)
	// What a removed context returns that is a reader now.
	if m.isContext(sel.X) {
		if what := readerMethods[name]; what != "" && !chained {
			m.todo(call, "c."+name+"() returns a "+what+" in 1.0: read it with Get in a binding to follow it")
		}
		if name == "After" && len(call.Args) == 1 {
			m.todo(call, "c.After(d) asked for a frame later; c.After(d, fn) runs fn then (returning a cancel func): change state in fn")
		}
		return
	}
	if name == "Invalidate" && len(call.Args) == 0 && m.old && m.mygo != "" && !m.rootedAtUI(sel.X) && !m.fromCurrent(sel.X) {
		// Most likely a *mygo.Window's, which ran the view again before
		// 1.0 and only repaints now.
		m.todoOnce(call, "w.Invalidate() only repaints in 1.0, and runs no view again: keep what the view shows in signals, and set them (from a goroutine, in c.Post or w.Update)")
		return
	}
	if m.isUI(sel, "AlertDialog") {
		if _, stmt := parent.(*ast.ExprStmt); !stmt {
			m.todo(call, "ui.AlertDialog returns nothing in 1.0: each button is a ui.AlertButton{Label, Destructive, OnClick} that runs what it does; Escape closes the alert, running none")
		}
		return
	}
	if !m.rootedAtUI(sel.X) {
		return
	}
	switch name {
	case "Focus":
		if chained || m.old && !m.inHandler(call) {
			m.todo(call, ".Focus() gives the focus once and returns nothing in 1.0 (called every frame, it kept it): in a view, .AutoFocus(); from a handler, el.Focus()")
		}
	case "InView":
		if len(call.Args) == 0 {
			m.todo(call, ".InView takes ui.InViewOptions{Amount, Margin} and returns a ui.Reader[bool] in 1.0: read it with Get in a binding")
		}
	case "Truncated", "Transitioning":
		if !chained && len(call.Args) == 0 && !m.readWithGet(call) {
			m.todo(call, "."+name+"() returns a ui.Reader[bool] in 1.0: read it with Get in a binding")
		}
	case "TextRanges":
		if len(call.Args) != 1 || m.isTextRangeLit(call.Args[0]) {
			m.todo(call, ".TextRanges takes one list in 1.0 ([]ui.TextRange{…}), or a function, signal or memo giving it, which it follows: given a function of the text, the ranges follow what is typed")
		}
	case "TrackLines":
		if len(call.Args) == 1 {
			m.todo(call, ".TrackLines() returns a ui.Reader[ui.TextLines] in 1.0: read it with Get in a Draw, and repaint as it changes (ui.Effect(func() { lines.Get(); gutter.Repaint() }))")
		}
	case "ScrollIntoView":
		if len(call.Args) == 0 {
			m.todo(call, ".ScrollIntoView takes ui.ScrollIntoViewOptions{Align: …} in 1.0 (zero: as little as shows it) and returns nothing")
		}
	}
}

// inHandler reports whether n is in a function given to an On… method,
// ui.Shortcut, or the context's Post or After: a handler. So is a
// function taking one of ui's events, which handlers call by name, and
// one given to what 1.0 runs outside the frame (afterFrame).
func (m *migration) inHandler(n ast.Node) bool {
	for p := m.parents[n]; p != nil; p = m.parents[p] {
		if d, ok := p.(*ast.FuncDecl); ok && m.takesEvent(d.Type) {
			return true
		}
		lit, ok := p.(*ast.FuncLit)
		if !ok {
			continue
		}
		if m.takesEvent(lit.Type) {
			return true
		}
		call, ok := m.parents[lit].(*ast.CallExpr)
		if !ok {
			continue
		}
		fun := callee(call.Fun) // ui.Watch[int]
		if sel, ok := fun.(*ast.SelectorExpr); ok {
			if strings.HasPrefix(sel.Sel.Name, "On") || sel.Sel.Name == "Post" || sel.Sel.Name == "After" || m.isUI(sel, "Shortcut") {
				return true
			}
			if afterFrame[sel.Sel.Name] && m.isUI(sel, "") {
				return true
			}
		}
	}
	return false
}

// afterFrame are the functions of ui that run those given them as state
// changes, which the old ui had not: what is in them was written for 1.0.
var afterFrame = map[string]bool{"Effect": true, "Watch": true, "WatchFunc": true, "Dynamic": true, "DynamicOn": true, "DynamicOnFunc": true}

// takesEvent reports whether a function has a parameter that is one of
// ui's events, as ui.KeyEvent: it runs as one comes, not every frame.
func (m *migration) takesEvent(ft *ast.FuncType) bool {
	for _, field := range ft.Params.List {
		t := field.Type
		if star, ok := t.(*ast.StarExpr); ok {
			t = star.X
		}
		if sel, ok := t.(*ast.SelectorExpr); ok && strings.HasSuffix(sel.Sel.Name, "Event") && m.isUI(sel, "") {
			return true
		}
	}
	return false
}

// flowTODOs points at plain if, for and switch in the migrated views
// that make elements: they run once now.
func (m *migration) flowTODOs() {
	for _, body := range m.migrated {
		m.flowIn(body)
	}
}

func (m *migration) flowIn(n ast.Node) {
	ast.Inspect(n, func(n ast.Node) bool {
		switch x := n.(type) {
		case *ast.FuncLit:
			// Into the children of elements, not into handlers or paint callbacks.
			if m.isCallback(x) {
				return false
			}
			if _, ok := m.parents[x].(*ast.CallExpr); !ok {
				return false
			}
			return true
		case *ast.IfStmt, *ast.ForStmt, *ast.RangeStmt, *ast.SwitchStmt, *ast.TypeSwitchStmt:
			if m.makesElements(x) && m.controlReadsState(x) {
				kind := map[bool]string{true: "if", false: "loop"}[isIf(x)]
				if _, ok := x.(*ast.SwitchStmt); ok {
					kind = "switch"
				} else if _, ok := x.(*ast.TypeSwitchStmt); ok {
					kind = "switch"
				}
				m.todo(x, "this "+kind+" runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic")
				return false
			}
		}
		return true
	})
}

func isIf(n ast.Node) bool { _, ok := n.(*ast.IfStmt); return ok }

func isFuncLit(n ast.Node) bool { _, ok := n.(*ast.FuncLit); return ok }

// controlReadsState reports whether what decides the way an if, a loop
// or a switch goes may read state, which may change while the view
// lives: an if over a plain parameter of the component, a constant or a
// literal reads none, and runs once as it did every frame.
func (m *migration) controlReadsState(n ast.Node) bool {
	var exprs []ast.Node
	add := func(stmt ast.Stmt, es ...ast.Expr) {
		if stmt != nil {
			exprs = append(exprs, stmt)
		}
		for _, e := range es {
			if e != nil {
				exprs = append(exprs, e)
			}
		}
	}
	switch x := n.(type) {
	case *ast.IfStmt:
		add(x.Init, x.Cond)
	case *ast.ForStmt:
		add(x.Init, x.Cond)
		add(x.Post)
	case *ast.RangeStmt:
		add(nil, x.X)
	case *ast.SwitchStmt:
		add(x.Init, x.Tag)
		for _, c := range x.Body.List {
			add(nil, c.(*ast.CaseClause).List...)
		}
	case *ast.TypeSwitchStmt:
		add(x.Init)
		add(x.Assign)
	}
	seen := map[*ast.Object]bool{}
	for _, e := range exprs {
		if m.readsState(e, seen) {
			return true
		}
	}
	return false
}

// universe are the names Go predeclares that hold no state.
var universe = map[string]bool{
	"true": true, "false": true, "nil": true, "iota": true,
	"len": true, "cap": true, "min": true, "max": true, "string": true, "int": true,
	"float32": true, "float64": true, "bool": true, "byte": true, "rune": true,
	"int64": true, "int32": true, "uint": true, "uint64": true, "uint32": true,
}

// readsState reports whether n may read state, as syntax tells: what a
// pointer reaches (a pointer parameter or receiver, a field through
// one, *p), a variable of the package, a call of ui or of a method on
// state, or a local variable made of those. A parameter of another
// type, a constant, a literal, and a function of another package called
// on those read none. seen guards against locals made of each other.
func (m *migration) readsState(n ast.Node, seen map[*ast.Object]bool) bool {
	switch x := n.(type) {
	case *ast.BasicLit, *ast.FuncLit:
		return false
	case *ast.Ident:
		return m.identReadsState(x, seen)
	case *ast.ParenExpr:
		return m.readsState(x.X, seen)
	case *ast.UnaryExpr:
		return m.readsState(x.X, seen)
	case *ast.BinaryExpr:
		return m.readsState(x.X, seen) || m.readsState(x.Y, seen)
	case *ast.StarExpr:
		return true
	case *ast.IndexExpr:
		return m.readsState(x.X, seen) || m.readsState(x.Index, seen)
	case *ast.SliceExpr:
		for _, e := range []ast.Expr{x.X, x.Low, x.High, x.Max} {
			if e != nil && m.readsState(e, seen) {
				return true
			}
		}
		return false
	case *ast.TypeAssertExpr:
		return m.readsState(x.X, seen)
	case *ast.CompositeLit:
		for _, e := range x.Elts {
			if m.readsState(e, seen) {
				return true
			}
		}
		return false
	case *ast.KeyValueExpr:
		return m.readsState(x.Value, seen)
	case *ast.SelectorExpr:
		if id, ok := x.X.(*ast.Ident); ok && id.Obj == nil && !universe[id.Name] {
			// Of another package: ui's state, or a constant or a
			// function of another.
			return id.Name == m.ui
		}
		return m.readsState(x.X, seen)
	case *ast.CallExpr:
		for _, a := range x.Args {
			if m.readsState(a, seen) {
				return true
			}
		}
		switch f := x.Fun.(type) {
		case *ast.Ident:
			// A builtin or a conversion of what it is given; a function
			// of the package may read anything.
			return !universe[f.Name] && (f.Obj == nil || f.Obj.Kind != ast.Typ)
		case *ast.SelectorExpr:
			if id, ok := f.X.(*ast.Ident); ok && id.Obj == nil && !universe[id.Name] {
				return id.Name == m.ui
			}
			// A method: of what holds no state, it reads none.
			return m.readsState(f.X, seen)
		}
		return true
	case *ast.AssignStmt:
		for _, e := range x.Rhs {
			if m.readsState(e, seen) {
				return true
			}
		}
		return false
	case *ast.ExprStmt:
		return m.readsState(x.X, seen)
	case *ast.IncDecStmt:
		return m.readsState(x.X, seen)
	}
	return true
}

// identReadsState reports whether reading id may read state (readsState).
func (m *migration) identReadsState(id *ast.Ident, seen map[*ast.Object]bool) bool {
	o := id.Obj
	if o == nil {
		// Predeclared, or a variable of another file of the package.
		return !universe[id.Name]
	}
	if m.ctx[o] {
		return true
	}
	switch o.Kind {
	case ast.Con, ast.Typ, ast.Fun:
		return false
	case ast.Var:
	default:
		return true
	}
	if seen[o] {
		return false
	}
	seen[o] = true
	switch d := o.Decl.(type) {
	case *ast.Field:
		// A parameter or a receiver: a pointer, a map, a channel or a
		// function reaches what may change; a value is what it was given.
		switch d.Type.(type) {
		case *ast.StarExpr, *ast.MapType, *ast.ChanType, *ast.FuncType:
			return true
		}
		return false
	case *ast.AssignStmt:
		// A local variable: what it was made of.
		for i, l := range d.Lhs {
			if l, ok := l.(*ast.Ident); ok && l.Obj == o {
				if len(d.Rhs) == len(d.Lhs) {
					return m.readsState(d.Rhs[i], seen)
				}
				return m.readsState(d.Rhs[0], seen)
			}
		}
		return true
	case *ast.ValueSpec:
		if _, top := m.parents[m.parents[d]].(*ast.File); top || m.parents[d] == nil {
			return true // a variable of the package
		}
		for i, l := range d.Names {
			if l.Obj == o && i < len(d.Values) {
				return m.readsState(d.Values[i], seen)
			}
		}
		return len(d.Values) > 0 && m.readsState(d.Values[0], seen)
	case *ast.RangeStmt:
		return m.readsState(d.X, seen)
	}
	return true
}

// isCallback reports whether lit is an event handler or a paint callback
// (On…, ui.Shortcut, Draw, DrawOver), whose body runs on events or paints
// rather than once as the view is built.
func (m *migration) isCallback(lit *ast.FuncLit) bool {
	call, ok := m.parents[lit].(*ast.CallExpr)
	if !ok {
		return false
	}
	if m.isUI(call.Fun, "Shortcut") {
		return true
	}
	sel, ok := call.Fun.(*ast.SelectorExpr)
	return ok && (strings.HasPrefix(sel.Sel.Name, "On") || sel.Sel.Name == "Draw" || sel.Sel.Name == "DrawOver")
}

// makesElements reports whether n calls ui's functions outside the
// handlers it holds.
func (m *migration) makesElements(n ast.Node) bool {
	found := false
	ast.Inspect(n, func(x ast.Node) bool {
		if found {
			return false
		}
		if lit, ok := x.(*ast.FuncLit); ok {
			if m.isCallback(lit) {
				return false
			}
			return true
		}
		if call, ok := x.(*ast.CallExpr); ok {
			fun := callee(call.Fun)
			if sel, ok := fun.(*ast.SelectorExpr); ok && m.isUI(sel, "") && sel.Sel.Name != "Current" && token.IsExported(sel.Sel.Name) {
				if r := sel.Sel.Name[0]; r >= 'A' && r <= 'Z' && !styleNames[sel.Sel.Name] {
					found = true
				}
			}
		}
		return true
	})
	return found
}

// isCurrentVar reports whether e is a variable declared c := ui.Current()
// or var c = ui.Current().
func (m *migration) isCurrentVar(e ast.Expr) bool {
	id, ok := e.(*ast.Ident)
	if !ok || id.Obj == nil {
		return false
	}
	switch d := id.Obj.Decl.(type) {
	case *ast.AssignStmt:
		return d.Tok == token.DEFINE && len(d.Lhs) == 1 && len(d.Rhs) == 1 && m.isCurrent(d.Rhs[0])
	case *ast.ValueSpec:
		return len(d.Names) == 1 && len(d.Values) == 1 && m.isCurrent(d.Values[0])
	}
	return false
}

// currentSetter returns the variable a statement declares or sets to
// ui.Current() (c := ui.Current(), c = ui.Current(), var c *ui.Context,
// var c = ui.Current()), or nil.
func (m *migration) currentSetter(stmt ast.Stmt) *ast.Ident {
	switch s := stmt.(type) {
	case *ast.AssignStmt:
		if (s.Tok == token.DEFINE || s.Tok == token.ASSIGN) && len(s.Lhs) == 1 && len(s.Rhs) == 1 && m.isCurrent(s.Rhs[0]) {
			id, _ := s.Lhs[0].(*ast.Ident)
			return id
		}
	case *ast.DeclStmt:
		gd, ok := s.Decl.(*ast.GenDecl)
		if !ok || gd.Tok != token.VAR || len(gd.Specs) != 1 {
			return nil
		}
		vs := gd.Specs[0].(*ast.ValueSpec)
		if len(vs.Names) == 1 && (len(vs.Values) == 0 && isContextType(vs.Type, m.ui) || len(vs.Values) == 1 && m.isCurrent(vs.Values[0])) {
			return vs.Names[0]
		}
	}
	return nil
}

// dropUnusedCurrent removes the declarations and settings of a context
// variable given only to functions that lost their context: left, it
// would not build.
func (m *migration) dropUnusedCurrent() {
	if len(m.given) == 0 {
		return
	}
	setters := map[*ast.Ident]bool{}
	ast.Inspect(m.f, func(n ast.Node) bool {
		if stmt, ok := n.(ast.Stmt); ok {
			if id := m.currentSetter(stmt); id != nil {
				setters[id] = true
			}
		}
		return true
	})
	used := map[*ast.Object]bool{}
	ast.Inspect(m.f, func(n ast.Node) bool {
		if id, ok := n.(*ast.Ident); ok && id.Obj != nil && m.given[id.Obj] && !setters[id] {
			used[id.Obj] = true
		}
		return true
	})
	drop := func(list []ast.Stmt) []ast.Stmt {
		kept := list[:0]
		for _, stmt := range list {
			if id := m.currentSetter(stmt); id != nil && id.Obj != nil && m.given[id.Obj] && !used[id.Obj] {
				continue
			}
			kept = append(kept, stmt)
		}
		return kept
	}
	// Statements are in blocks and in the cases of switches and selects.
	ast.Inspect(m.f, func(n ast.Node) bool {
		switch s := n.(type) {
		case *ast.BlockStmt:
			s.List = drop(s.List)
		case *ast.CaseClause:
			s.Body = drop(s.Body)
		case *ast.CommClause:
			s.Body = drop(s.Body)
		}
		return true
	})
}

// takeCurrent declares c := ui.Current() in the functions that lost
// their context parameter and still use it.
func (m *migration) takeCurrent() {
	for body, name := range m.current {
		uses := false
		ast.Inspect(body, func(n ast.Node) bool {
			if id, ok := n.(*ast.Ident); ok && id.Name == name && id.Obj != nil && m.ctx[id.Obj] {
				uses = true
			}
			return !uses
		})
		if !uses {
			continue
		}
		decl := &ast.AssignStmt{
			Lhs: []ast.Expr{ast.NewIdent(name)},
			Tok: token.DEFINE,
			Rhs: []ast.Expr{&ast.CallExpr{Fun: &ast.SelectorExpr{X: ast.NewIdent(m.ui), Sel: ast.NewIdent("Current")}}},
		}
		if len(body.List) > 0 {
			decl.Lhs[0].(*ast.Ident).NamePos = body.List[0].Pos()
		}
		body.List = append([]ast.Stmt{decl}, body.List...)
	}
}

// fixImports adds package style's import as it is used, and removes the
// imports nothing uses any more, in every import declaration of the file.
func (m *migration) fixImports() {
	after := importUses(m.f)
	var first, beside *ast.GenDecl // the first import declaration, ui's
	at := token.NoPos              // where ui's import was
	var decls []ast.Decl
	for _, decl := range m.f.Decls {
		gd, ok := decl.(*ast.GenDecl)
		if !ok || gd.Tok != token.IMPORT {
			decls = append(decls, decl)
			continue
		}
		kept := gd.Specs[:0]
		for _, spec := range gd.Specs {
			im := spec.(*ast.ImportSpec)
			path, _ := strconv.Unquote(im.Path.Value)
			if path == uiPath {
				beside, at = gd, im.Pos()
			}
			name := filepath.Base(path)
			if im.Name != nil {
				name = im.Name.Name
			}
			if name != "_" && name != "." && m.usedBefore[name] > 0 && after[name] == 0 {
				continue
			}
			kept = append(kept, spec)
		}
		gd.Specs = kept
		if first == nil {
			first = gd
		}
		// A declaration left empty goes, unless style's import goes in.
		if len(kept) > 0 || gd == beside {
			decls = append(decls, gd)
		}
	}
	m.f.Decls = decls
	if m.styleUsed && after[m.style] > 0 && importName(m.f, stylePath) == "" {
		gd := beside
		if gd == nil {
			gd = first
		}
		if gd == nil {
			gd = &ast.GenDecl{Tok: token.IMPORT, TokPos: m.f.Name.End()}
			m.f.Decls = append([]ast.Decl{gd}, m.f.Decls...)
		}
		spec := &ast.ImportSpec{Path: &ast.BasicLit{Kind: token.STRING, Value: strconv.Quote(stylePath)}}
		if m.style != "style" {
			spec.Name = ast.NewIdent(m.style)
		}
		// Where ui's import is or was, so that it sorts into its group.
		i := len(gd.Specs)
		if at.IsValid() && gd == beside {
			i = 0
			for i < len(gd.Specs) && gd.Specs[i].Pos() < at {
				i++
			}
			spec.Path.ValuePos = at
		} else if i > 0 {
			spec.Path.ValuePos = gd.Specs[i-1].End()
		} else {
			spec.Path.ValuePos = gd.TokPos
		}
		if spec.Name != nil {
			spec.Name.NamePos = spec.Path.ValuePos
		}
		gd.Specs = append(gd.Specs[:i:i], append([]ast.Spec{spec}, gd.Specs[i:]...)...)
		if gd.Lparen == token.NoPos && len(gd.Specs) > 1 {
			gd.Lparen, gd.Rparen = gd.Pos(), gd.End()
		}
	}
	if m.timeUsed && importName(m.f, "time") == "" && first != nil {
		// Among the first declaration's imports, the standard library's
		// as a rule: the formatting sorts it in.
		spec := &ast.ImportSpec{Path: &ast.BasicLit{Kind: token.STRING, Value: strconv.Quote("time")}}
		if len(first.Specs) > 0 {
			spec.Path.ValuePos = first.Specs[0].Pos()
		} else {
			spec.Path.ValuePos = first.TokPos
		}
		m.timeAlone = true
		for _, s := range first.Specs {
			if p, _ := strconv.Unquote(s.(*ast.ImportSpec).Path.Value); !strings.Contains(p, ".") {
				m.timeAlone = false
			}
		}
		first.Specs = append([]ast.Spec{spec}, first.Specs...)
		if first.Lparen == token.NoPos && len(first.Specs) > 1 {
			first.Lparen, first.Rparen = first.Pos(), first.End()
		}
	}
	// Remove the empty declarations (ui's, when style's did not go in).
	decls = m.f.Decls[:0]
	m.f.Imports = nil
	for _, decl := range m.f.Decls {
		if gd, ok := decl.(*ast.GenDecl); ok && gd.Tok == token.IMPORT {
			if len(gd.Specs) == 0 {
				continue
			}
			for _, s := range gd.Specs {
				m.f.Imports = append(m.f.Imports, s.(*ast.ImportSpec))
			}
		}
		decls = append(decls, decl)
	}
	m.f.Decls = decls
}

var sentinelLine = regexp.MustCompile(`^(\s*)` + sentinel + `\((".*")\)\s*$`)

// print formats the file, writes the TODOs as comments before their
// statements (once: one written already stays alone), and lists them.
func (m *migration) print() ([]byte, []string, error) {
	for stmt, texts := range m.todos {
		list := m.listOf(stmt)
		if list == nil {
			continue
		}
		for i, s := range *list {
			if s != stmt {
				continue
			}
			var add []ast.Stmt
			for _, t := range texts {
				add = append(add, &ast.ExprStmt{X: &ast.CallExpr{
					Fun:  &ast.Ident{Name: sentinel, NamePos: stmt.Pos()},
					Args: []ast.Expr{&ast.BasicLit{Kind: token.STRING, Value: strconv.Quote(t), ValuePos: stmt.Pos()}},
				}})
			}
			*list = append((*list)[:i:i], append(add, (*list)[i:]...)...)
			break
		}
	}
	var out bytes.Buffer
	if err := (&printer.Config{Mode: printer.UseSpaces | printer.TabIndent, Tabwidth: 8}).Fprint(&out, m.fs, m.f); err != nil {
		return nil, nil, err
	}
	src, err := format.Source(out.Bytes())
	if err != nil {
		return nil, nil, err
	}
	lines := strings.Split(string(src), "\n")
	if m.timeAlone {
		lines = groupTime(lines)
	}
	var kept []string
	for i, line := range lines {
		g := sentinelLine.FindStringSubmatch(line)
		if g == nil {
			kept = append(kept, line)
			continue
		}
		text, _ := strconv.Unquote(g[2])
		comment := g[1] + "// " + todoPrefix + text
		if written(lines, kept, i, todoPrefix+text) {
			continue
		}
		kept = append(kept, comment)
	}
	// A statement dropped first in a block leaves no blank line.
	tidy := kept[:0]
	for i, line := range kept {
		if line == "" && i > 0 && strings.HasSuffix(kept[i-1], "{") && i+1 < len(kept) && kept[i+1] != "" {
			continue
		}
		tidy = append(tidy, line)
	}
	src = []byte(strings.Join(tidy, "\n"))
	if len(m.declTodos) > 0 {
		var err error
		if src, err = m.declComments(src); err != nil {
			return nil, nil, err
		}
	}
	return src, collectNotes(src), nil
}

// collectNotes returns every "// TODO(mygo 1.0): ..." line in src with its
// 1-based line number.
func collectNotes(src []byte) []string {
	var notes []string
	for i, line := range strings.Split(string(src), "\n") {
		if _, text, ok := strings.Cut(line, "// "+todoPrefix); ok {
			notes = append(notes, strconv.Itoa(i+1)+": "+text)
		}
	}
	return notes
}

// readWithGet reports whether call's value is kept in a variable read
// with Get or Peek: a ui.Reader of 1.0 code.
func (m *migration) readWithGet(call *ast.CallExpr) bool {
	var id *ast.Ident
	switch p := m.parents[call].(type) {
	case *ast.AssignStmt:
		if i := slices.Index(p.Rhs, ast.Expr(call)); i >= 0 && len(p.Lhs) == len(p.Rhs) {
			id, _ = p.Lhs[i].(*ast.Ident)
		}
	case *ast.ValueSpec:
		if i := slices.Index(p.Values, ast.Expr(call)); i >= 0 && len(p.Names) == len(p.Values) {
			id = p.Names[i]
		}
	}
	if id == nil || id.Obj == nil {
		return false
	}
	read := false
	ast.Inspect(m.f, func(n ast.Node) bool {
		if sel, ok := n.(*ast.SelectorExpr); ok && (sel.Sel.Name == "Get" || sel.Sel.Name == "Peek") {
			if x, ok := sel.X.(*ast.Ident); ok && x.Obj == id.Obj {
				read = true
			}
		}
		return !read
	})
	return read
}

// isTextRangeLit reports whether e is a single ui.TextRange{…} composite literal
// (not a slice []ui.TextRange{…}), which was a 1-arg variadic call before 1.0.
func (m *migration) isTextRangeLit(e ast.Expr) bool {
	lit, ok := e.(*ast.CompositeLit)
	return ok && lit.Type != nil && m.isUI(lit.Type, "TextRange")
}

// inColorBlend reports whether e is the receiver or an argument of a .Mix,
// .MixOklab, or .Over call, where a s.Palette token would blend as black.
func (m *migration) inColorBlend(e ast.Expr) bool {
	isBlend := func(name string) bool {
		return name == "Mix" || name == "MixOklab" || name == "Over"
	}
	switch p := m.parents[e].(type) {
	case *ast.SelectorExpr:
		if p.X == e && isBlend(p.Sel.Name) {
			return true
		}
	case *ast.CallExpr:
		if s, ok := p.Fun.(*ast.SelectorExpr); ok && isBlend(s.Sel.Name) {
			return true
		}
	}
	return false
}

// written reports whether the comment lines next to the sentinel at
// lines[i] (those kept above, those below) hold text already.
func written(lines, kept []string, i int, text string) bool {
	for j := len(kept) - 1; j >= 0; j-- {
		l := strings.TrimSpace(kept[j])
		if !strings.HasPrefix(l, "//") {
			break
		}
		if strings.TrimSpace(strings.TrimPrefix(l, "//")) == text {
			return true
		}
	}
	for j := i + 1; j < len(lines); j++ {
		l := strings.TrimSpace(lines[j])
		if sentinelLine.MatchString(lines[j]) {
			continue
		}
		if !strings.HasPrefix(l, "//") {
			break
		}
		if strings.TrimSpace(strings.TrimPrefix(l, "//")) == text {
			return true
		}
	}
	return false
}

// listOf returns the list of statements holding stmt.
func (m *migration) listOf(stmt ast.Stmt) *[]ast.Stmt {
	switch p := m.parents[stmt].(type) {
	case *ast.BlockStmt:
		return &p.List
	case *ast.CaseClause:
		return &p.Body
	case *ast.CommClause:
		return &p.Body
	}
	return nil
}

// declDoc returns a declaration's doc comment.
func declDoc(d ast.Decl) *ast.CommentGroup {
	switch d := d.(type) {
	case *ast.FuncDecl:
		return d.Doc
	case *ast.GenDecl:
		return d.Doc
	}
	return nil
}

// declComments writes the TODOs of declarations of the top level before
// them (and their doc comments) in src, the file printed: its
// declarations are the file's, in the same order.
func (m *migration) declComments(src []byte) ([]byte, error) {
	fs := token.NewFileSet()
	printed, err := parser.ParseFile(fs, "", src, parser.ParseComments)
	if err != nil {
		return nil, err
	}
	lines := strings.Split(string(src), "\n")
	type insert struct {
		line  int
		texts []string
	}
	var inserts []insert
	for i, decl := range m.f.Decls {
		texts := m.declTodos[decl]
		if len(texts) == 0 || i >= len(printed.Decls) {
			continue
		}
		d := printed.Decls[i]
		at := d.Pos()
		var doc string
		if g := declDoc(d); g != nil {
			at, doc = g.Pos(), g.Text()
		}
		var add []string
		for _, t := range texts {
			if !strings.Contains(doc, todoPrefix+t) {
				add = append(add, "// "+todoPrefix+t)
			}
		}
		if len(add) > 0 {
			line := fs.Position(at).Line - 1
			if line > 0 && strings.TrimSpace(lines[line-1]) != "" && !strings.HasPrefix(strings.TrimSpace(lines[line-1]), "//") {
				add = append([]string{""}, add...)
			}
			inserts = append(inserts, insert{line, add})
		}
	}
	for k := len(inserts) - 1; k >= 0; k-- {
		in := inserts[k]
		lines = append(lines[:in.line:in.line], append(in.texts, lines[in.line:]...)...)
	}
	return []byte(strings.Join(lines, "\n")), nil
}

// groupTime moves the import of time, sorted among other modules', to a
// group of its own before them, as gofmt's users keep the standard
// library's.
func groupTime(lines []string) []string {
	start := slices.Index(lines, "import (")
	if start < 0 {
		return lines
	}
	for i := start + 1; i < len(lines) && lines[i] != ")"; i++ {
		if lines[i] == "\t\"time\"" {
			out := slices.Concat(lines[:start+1], []string{lines[i], ""}, lines[start+1:i], lines[i+1:])
			return out
		}
	}
	return lines
}
