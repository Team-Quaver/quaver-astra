// Package uivet checks Go code using native UI (package ui) for the
// mistakes its model makes easy, with Go's type information: a view runs
// once, what changes is bound to signals, elements are made only while a
// view, Show, For or Dynamic makes them, and signals belong to the main
// thread. It is what mygo vet adds to go vet.
//
// The checks are the static twins of what the engine reports or panics on
// at run time (reactive.UntrackedRead, "made outside a view", Current
// outside a window), and of mistakes the docs warn about that nothing
// reports. They know where a function runs from how it is used: a function
// literal passed to Children, Show or For makes a view's elements once, one
// passed to a property, Effect or Dynamic is a binding that runs again, one
// passed to OnClick is an event handler, and a function of the package
// takes the role of every place calling it when they agree. Where a role is
// not known, nothing is reported, so that a finding is a mistake.
package uivet

import (
	"fmt"
	"go/ast"
	"go/token"
	"go/types"
	"sort"
	"strings"
)

const (
	uiPath       = "github.com/egoist/mygo/ui"
	reactivePath = "github.com/egoist/mygo/internal/reactive"
	mygoPath     = "github.com/egoist/mygo"
	stylePath    = "github.com/egoist/mygo/style"
)

// Diagnostic is a finding at a position.
type Diagnostic struct {
	Position token.Position
	Message  string
}

func (d Diagnostic) String() string { return fmt.Sprintf("%s: %s", d.Position, d.Message) }

// role is where a function's code runs, as far as package ui is concerned.
type role uint8

const (
	// roleUnknown is a function used in ways the checks do not follow:
	// nothing in it is reported.
	roleUnknown role = iota
	// roleBuild makes elements once, as a view, Children, a Show branch
	// or a For row is made: a signal read there is read once.
	roleBuild
	// roleDynamic is ui.Dynamic's function: it makes elements, and runs
	// again as what it read changes.
	roleDynamic
	// roleTracked is a binding: a property's function, a memo, Show's
	// condition, Watch's compute. It runs again as what it read changes,
	// and makes no element.
	roleTracked
	// roleEffect is ui.Effect's function.
	roleEffect
	// roleHandler runs between frames, untracked, outside any view: event
	// handlers, Context.Post and After, shortcuts, cleanups.
	roleHandler
	// roleDraw paints an element (Element.Draw): it is not tracked.
	roleDraw
	// roleGoroutine runs on a goroutine of its own.
	roleGoroutine
	// roleInit runs as the program starts: init and package variables.
	roleInit
	// roleUntracked is ui.Untrack's function: it reads without following,
	// and otherwise runs where it is called.
	roleUntracked
	// roleInline runs where it is written: a function literal called at
	// once, deferred, or given to ui.IsPending.
	roleInline
	// roleUntrackedView is a function called inside ui.Untrack while a
	// view, Show, For or Dynamic is made: it may make elements, and its
	// reads are not followed on purpose.
	roleUntrackedView
	// roleUntrackedDraw is a function called inside ui.Untrack while an
	// element paints: its reads are not followed on purpose, and it makes
	// no elements, as a Draw function.
	roleUntrackedDraw
)

func (r role) String() string {
	switch r {
	case roleBuild:
		return "a view's body"
	case roleDynamic:
		return "ui.Dynamic"
	case roleTracked:
		return "a binding"
	case roleEffect:
		return "an Effect"
	case roleHandler:
		return "an event handler"
	case roleDraw, roleUntrackedDraw:
		return "a Draw function"
	case roleGoroutine:
		return "a goroutine"
	case roleInit:
		return "package initialization"
	}
	return "unknown"
}

// result is a role being worked out: pending while a cycle of calls is,
// which merging leaves out.
type result struct {
	role    role
	pending bool
}

type analysis struct {
	fs      *token.FileSet
	pkg     *types.Package
	info    *types.Info
	parents map[ast.Node]ast.Node
	// funcs are the package's function declarations, by their objects.
	decls map[*types.Func]*ast.FuncDecl
	// uses are the identifiers using each object.
	uses map[types.Object][]*ast.Ident
	// enclosing is the innermost function (a *ast.FuncDecl or
	// *ast.FuncLit) around each function literal.
	roles    map[ast.Node]result
	objRoles map[types.Object]result
	makes    map[*ast.FuncDecl]int8
	// owned are the variables and fields holding a signal opted in to
	// writes where the graph would report them (Signal.OwnedWrite).
	owned map[types.Object]bool
	// assigned are the variables and fields assigned after they are
	// declared (=, op=, ++): state a function reading them may find
	// changed.
	assigned map[types.Object]bool
	out      []Diagnostic
	seen     map[token.Pos]bool
}

// Analyze checks one type-checked package.
func Analyze(fs *token.FileSet, files []*ast.File, pkg *types.Package, info *types.Info) []Diagnostic {
	if pkg.Path() == uiPath || strings.HasPrefix(pkg.Path(), uiPath+"/") || pkg.Path() == reactivePath {
		return nil
	}
	a := &analysis{
		fs: fs, pkg: pkg, info: info,
		parents:  map[ast.Node]ast.Node{},
		decls:    map[*types.Func]*ast.FuncDecl{},
		uses:     map[types.Object][]*ast.Ident{},
		roles:    map[ast.Node]result{},
		objRoles: map[types.Object]result{},
		makes:    map[*ast.FuncDecl]int8{},
		owned:    map[types.Object]bool{},
		assigned: map[types.Object]bool{},
		seen:     map[token.Pos]bool{},
	}
	for _, f := range files {
		var stack []ast.Node
		ast.Inspect(f, func(n ast.Node) bool {
			if n == nil {
				stack = stack[:len(stack)-1]
				return true
			}
			if len(stack) > 0 {
				a.parents[n] = stack[len(stack)-1]
			}
			stack = append(stack, n)
			switch n := n.(type) {
			case *ast.FuncDecl:
				if obj, ok := info.Defs[n.Name].(*types.Func); ok {
					a.decls[obj] = n
				}
			case *ast.IncDecStmt:
				a.noteAssigned(n.X)
			case *ast.AssignStmt:
				if n.Tok != token.DEFINE {
					for _, lhs := range n.Lhs {
						a.noteAssigned(lhs)
					}
				}
				if len(n.Lhs) == len(n.Rhs) {
					for i, rhs := range n.Rhs {
						if a.ownedWrite(rhs) {
							a.noteOwned(n.Lhs[i])
						}
					}
				}
			case *ast.ValueSpec:
				if len(n.Names) == len(n.Values) {
					for i, v := range n.Values {
						if a.ownedWrite(v) {
							a.noteOwned(n.Names[i])
						}
					}
				}
			case *ast.KeyValueExpr:
				if a.ownedWrite(n.Value) {
					a.noteOwned(n.Key)
				}
			}
			return true
		})
	}
	for id, obj := range info.Uses {
		a.uses[obj] = append(a.uses[obj], id)
	}
	for _, f := range files {
		ast.Inspect(f, func(n ast.Node) bool {
			switch n := n.(type) {
			case *ast.CallExpr:
				a.checkCall(n)
				a.checkAttrs(n)
			}
			return true
		})
	}
	sort.Slice(a.out, func(i, j int) bool {
		x, y := a.out[i].Position, a.out[j].Position
		if x.Filename != y.Filename {
			return x.Filename < y.Filename
		}
		return x.Offset < y.Offset
	})
	return a.out
}

// ownedWrite reports whether e is a call of a signal's OwnedWrite.
func (a *analysis) ownedWrite(e ast.Expr) bool {
	call, ok := ast.Unparen(e).(*ast.CallExpr)
	if !ok {
		return false
	}
	sel, ok := ast.Unparen(call.Fun).(*ast.SelectorExpr)
	if !ok || sel.Sel.Name != "OwnedWrite" {
		return false
	}
	fn, _ := a.info.Uses[sel.Sel].(*types.Func)
	return fn != nil && fn.Pkg() != nil && fn.Pkg().Path() == reactivePath
}

// noteOwned notes the variable or field e names as holding a signal
// opted in to writes (OwnedWrite).
func (a *analysis) noteOwned(e ast.Expr) {
	var id *ast.Ident
	switch x := ast.Unparen(e).(type) {
	case *ast.Ident:
		id = x
	case *ast.SelectorExpr:
		id = x.Sel
	default:
		return
	}
	if obj := a.info.Defs[id]; obj != nil {
		a.owned[obj] = true
	} else if obj := a.info.Uses[id]; obj != nil {
		a.owned[obj] = true
	}
}

// noteAssigned notes the variable or field e names as assigned.
func (a *analysis) noteAssigned(e ast.Expr) {
	var id *ast.Ident
	switch x := ast.Unparen(e).(type) {
	case *ast.Ident:
		id = x
	case *ast.SelectorExpr:
		id = x.Sel
	default:
		return
	}
	if obj := a.info.Uses[id]; obj != nil {
		a.assigned[obj] = true
	}
}

// ownedReceiver reports whether the call's receiver is a signal opted in
// to writes (OwnedWrite).
func (a *analysis) ownedReceiver(call *ast.CallExpr) bool {
	sel, ok := ast.Unparen(call.Fun).(*ast.SelectorExpr)
	if !ok {
		return false
	}
	switch x := ast.Unparen(sel.X).(type) {
	case *ast.Ident:
		return a.owned[a.info.Uses[x]]
	case *ast.SelectorExpr:
		return a.owned[a.info.Uses[x.Sel]]
	case *ast.CallExpr:
		return a.ownedWrite(x)
	}
	return false
}

func (a *analysis) report(pos token.Pos, format string, args ...any) {
	if a.seen[pos] {
		return
	}
	a.seen[pos] = true
	a.out = append(a.out, Diagnostic{a.fs.Position(pos), fmt.Sprintf(format, args...)})
}

// isUI reports whether a package is ui or one of its subpackages.
func isUI(p *types.Package) bool {
	return p != nil && (p.Path() == uiPath || strings.HasPrefix(p.Path(), uiPath+"/"))
}

// callee returns the function or method a call calls, or nil.
func (a *analysis) callee(call *ast.CallExpr) *types.Func {
	fun := ast.Unparen(call.Fun)
	switch f := fun.(type) {
	case *ast.IndexExpr:
		fun = f.X
	case *ast.IndexListExpr:
		fun = f.X
	}
	var id *ast.Ident
	switch f := fun.(type) {
	case *ast.Ident:
		id = f
	case *ast.SelectorExpr:
		id = f.Sel
	default:
		return nil
	}
	fn, _ := a.info.Uses[id].(*types.Func)
	if fn != nil {
		fn = fn.Origin()
	}
	return fn
}

// recvName is the name of a method's receiver's type, "" for a function.
func recvName(fn *types.Func) string {
	sig, _ := fn.Type().(*types.Signature)
	if sig == nil || sig.Recv() == nil {
		return ""
	}
	t := sig.Recv().Type()
	if p, ok := t.(*types.Pointer); ok {
		t = p.Elem()
	}
	switch t := types.Unalias(t).(type) {
	case *types.Named:
		return t.Obj().Name()
	case *types.Interface:
		return ""
	}
	return ""
}

// recvNamed is the named type of a method's receiver, nil for a function
// (an interface's method has its interface's named type).
func recvNamed(fn *types.Func) *types.TypeName {
	sig, _ := fn.Type().(*types.Signature)
	if sig == nil || sig.Recv() == nil {
		return nil
	}
	t := sig.Recv().Type()
	if p, ok := t.(*types.Pointer); ok {
		t = p.Elem()
	}
	if n, ok := types.Unalias(t).(*types.Named); ok {
		return n.Obj()
	}
	return nil
}

// enclosing returns the innermost function around n: a *ast.FuncDecl or
// *ast.FuncLit, or nil at the top level.
func (a *analysis) enclosing(n ast.Node) ast.Node {
	for p := a.parents[n]; p != nil; p = a.parents[p] {
		switch p.(type) {
		case *ast.FuncDecl, *ast.FuncLit:
			return p
		}
	}
	return nil
}

// context returns the role of the code at n, for reads (untracked counts)
// or for what it makes (where untracked runs where it is called).
func (a *analysis) context(n ast.Node, reads bool) role {
	fn := a.enclosing(n)
	for {
		if fn == nil {
			// The top level: a package variable's initializer.
			return roleInit
		}
		r := a.roleOf(fn).role
		switch {
		case r == roleInline, r == roleUntracked && !reads:
			fn = a.enclosing(fn)
			continue
		}
		return r
	}
}

// roleOf returns the role of a function.
func (a *analysis) roleOf(fn ast.Node) result {
	if r, ok := a.roles[fn]; ok {
		return r
	}
	a.roles[fn] = result{pending: true}
	var r result
	switch fn := fn.(type) {
	case *ast.FuncDecl:
		r = a.declRole(fn)
	case *ast.FuncLit:
		r = a.exprRole(fn)
	}
	a.roles[fn] = r
	return r
}

// declRole works out the role of a declared function from where it is
// used: the roles of its calls and of where it is passed agree, or it is
// not known. A function nothing in the package uses (an exported
// component, a view given by its name to a registry) makes a view's
// elements if it makes any.
func (a *analysis) declRole(d *ast.FuncDecl) result {
	if d.Recv == nil && (d.Name.Name == "init" || d.Name.Name == "main" && a.pkg.Name() == "main") {
		return result{role: roleInit} // before any window opens
	}
	obj, _ := a.info.Defs[d.Name].(*types.Func)
	if obj == nil {
		return result{}
	}
	r := a.objectRole(obj, d)
	if r.pending && a.makesElements(d) {
		return result{role: roleBuild}
	}
	if r.pending {
		return result{}
	}
	return r
}

// objectRole merges the roles of the uses of a function or a variable
// holding one; uses inside self (recursion) are left out. With no use
// counted, it is pending.
func (a *analysis) objectRole(obj types.Object, self ast.Node) result {
	if r, ok := a.objRoles[obj]; ok {
		return r
	}
	a.objRoles[obj] = result{pending: true}
	merged := result{pending: true}
	for _, id := range a.uses[obj] {
		if self != nil && within(id, self, a.parents) {
			continue
		}
		merged = merge(merged, a.useRole(id))
		if !merged.pending && merged.role == roleUnknown {
			break
		}
	}
	a.objRoles[obj] = merged
	return merged
}

func merge(a, b result) result {
	switch {
	case b.pending:
		return a
	case a.pending:
		return b
	case a.role == b.role:
		return a
	}
	return result{role: roleUnknown}
}

// within reports whether n is inside outer.
func within(n, outer ast.Node, parents map[ast.Node]ast.Node) bool {
	for p := n; p != nil; p = parents[p] {
		if p == outer {
			return true
		}
	}
	return false
}

// useRole is the role a function takes from one use of its name: called,
// the role of the code calling it; passed, the role of the parameter.
func (a *analysis) useRole(id *ast.Ident) result {
	var e ast.Node = id
	if sel, ok := a.parents[id].(*ast.SelectorExpr); ok && sel.Sel == id {
		e = sel
	}
	return a.valueRole(e.(ast.Expr))
}

// valueRole is the role a function value takes from where the expression
// giving it is.
func (a *analysis) valueRole(e ast.Expr) result {
	p := a.parents[e]
	for {
		switch x := p.(type) {
		case *ast.ParenExpr:
			e, p = x, a.parents[x]
			continue
		case *ast.IndexExpr: // a generic function given its type arguments
			if x.X == e {
				e, p = x, a.parents[x]
				continue
			}
		case *ast.IndexListExpr:
			if x.X == e {
				e, p = x, a.parents[x]
				continue
			}
		}
		break
	}
	switch p := p.(type) {
	case *ast.CallExpr:
		if p.Fun == e {
			switch a.parents[p].(type) {
			case *ast.GoStmt:
				return result{role: roleGoroutine}
			}
			r := a.context(p, true)
			if r == roleUntracked {
				switch r = a.context(p, false); r {
				case roleBuild, roleDynamic, roleUntrackedView:
					r = roleUntrackedView
				case roleDraw, roleUntrackedDraw:
					r = roleUntrackedDraw
				}
			}
			if r == roleUnknown {
				return result{}
			}
			return result{role: r}
		}
		for i, arg := range p.Args {
			if arg == e {
				return a.argRole(p, i)
			}
		}
	case *ast.AssignStmt:
		// f := func() {...}: the role of the variable's uses.
		if p.Tok == token.DEFINE && len(p.Lhs) == len(p.Rhs) {
			for i, rhs := range p.Rhs {
				if rhs != e {
					continue
				}
				if id, ok := p.Lhs[i].(*ast.Ident); ok {
					if obj := a.info.Defs[id]; obj != nil {
						return a.objectRole(obj, nil)
					}
				}
			}
		}
		return result{}
	case *ast.ValueSpec:
		for i, v := range p.Values {
			if v == e && len(p.Names) == len(p.Values) {
				if obj := a.info.Defs[p.Names[i]]; obj != nil && a.enclosing(p) != nil {
					return a.objectRole(obj, nil)
				}
			}
		}
		return result{}
	case *ast.KeyValueExpr:
		// A field of a ui type named On…, as MenuItem's OnClick.
		if p.Value == e {
			if key, ok := p.Key.(*ast.Ident); ok && strings.HasPrefix(key.Name, "On") {
				if lit, ok := a.parents[p].(*ast.CompositeLit); ok {
					if t := a.info.TypeOf(lit); t != nil && isUINamed(t) {
						return result{role: roleHandler}
					}
				}
			}
			// Kept in a table of views, as a registry of pages: the
			// function's other uses tell.
			return result{pending: true}
		}
	case *ast.CompositeLit:
		return result{pending: true}
	}
	return result{}
}

// isUINamed reports whether t is a named type of package ui (or a pointer
// to one).
func isUINamed(t types.Type) bool {
	if p, ok := t.(*types.Pointer); ok {
		t = p.Elem()
	}
	n, ok := types.Unalias(t).(*types.Named)
	return ok && isUI(n.Obj().Pkg())
}

// exprRole is the role of a function literal.
func (a *analysis) exprRole(lit *ast.FuncLit) result {
	p := a.parents[lit]
	if call, ok := p.(*ast.CallExpr); ok && call.Fun == lit {
		switch a.parents[call].(type) {
		case *ast.GoStmt:
			return result{role: roleGoroutine}
		}
		// Called at once, or deferred: it runs where it is.
		return result{role: roleInline}
	}
	return a.valueRole(lit)
}

// argRole is the role of a function passed as argument i of a call.
func (a *analysis) argRole(call *ast.CallExpr, i int) result {
	fn := a.callee(call)
	if fn == nil {
		return result{}
	}
	sig, _ := fn.Type().(*types.Signature)
	if sig == nil || sig.Params().Len() == 0 {
		return result{}
	}
	pi := min(i, sig.Params().Len()-1)
	param := sig.Params().At(pi)
	if isUI(fn.Pkg()) {
		return result{role: uiArgRole(fn, param)}
	}
	if fn.Pkg() != nil && fn.Pkg().Path() == stylePath {
		// An attribute's value, When's condition, Dynamic's attributes:
		// a binding.
		if _, ok := param.Type().(*types.TypeParam); ok {
			return result{role: roleTracked}
		}
		return result{}
	}
	if fn.Pkg() == a.pkg {
		// A function of the package: the role its parameter takes
		// where the function uses it.
		if d := a.decls[fn]; d != nil {
			r := a.objectRole(param, nil)
			if r.pending {
				return result{}
			}
			return r
		}
		return result{}
	}
	if fn.Pkg() != nil && fn.Pkg().Path() == mygoPath && fn.Name() == "Update" && recvName(fn) == "Window" {
		return result{role: roleHandler}
	}
	return result{}
}

// buildParams are the names of package ui's parameters taking functions
// that make elements.
var buildParams = map[string]bool{
	"fn": true, "view": true, "then": true, "otherwise": true, "first": true, "second": true,
	"panels": true, "row": true, "cell": true, "viewport": true, "toast": true, "fallback": true,
	"content": true, "rows": true, "build": true,
}

// uiArgRole is the role of a function passed to a parameter of a function
// or method of package ui.
func uiArgRole(fn *types.Func, param *types.Var) role {
	name, recv := fn.Name(), recvName(fn)
	// A property taking a value, a function, a signal or a memo.
	if _, ok := param.Type().(*types.TypeParam); ok {
		return roleTracked
	}
	typ := param.Type()
	if sig := fn.Type().(*types.Signature); sig.Variadic() && param == sig.Params().At(sig.Params().Len()-1) {
		typ = typ.(*types.Slice).Elem() // Show's otherwise, TabPanels' panels
	}
	cb, ok := typ.Underlying().(*types.Signature)
	if !ok {
		return roleUnknown
	}
	switch {
	case recv == "" && name == "Effect":
		return roleEffect
	case recv == "" && (name == "Watch" || name == "WatchFunc"):
		if param.Name() == "compute" {
			return roleTracked
		}
		return roleUnknown // apply: untracked, and may make elements
	case recv == "" && (name == "NewMemo" || name == "NewMemoFunc"):
		if param.Name() == "fn" {
			return roleTracked
		}
		return roleUnknown
	case recv == "" && (name == "NewAsync" || name == "NewAsyncFunc"):
		switch param.Name() {
		case "source":
			return roleTracked
		case "fetch":
			return roleGoroutine
		}
		return roleUnknown
	case recv == "" && name == "Dynamic":
		return roleDynamic
	case recv == "" && (name == "DynamicOn" || name == "DynamicOnFunc") && param.Name() == "key":
		return roleTracked
	case recv == "" && name == "IsPending":
		return roleInline // runs tracked as the code around it
	case recv == "" && (name == "Loading" || name == "Errored"):
		return roleBuild // fallback and content
	case recv == "" && name == "Untrack":
		return roleUntracked
	case recv == "" && (name == "Spring" || name == "AnimateTo" || name == "AnimateColorTo" || name == "AnimateLinear"):
		return roleTracked
	case name == "MaterialFunc":
		return roleTracked
	case recv == "" && (name == "OnCleanup" || name == "Shortcut" || name == "OnFrame" || name == "AfterFrame"):
		return roleHandler
	case recv == "Context":
		return roleHandler // Post, After, ToastAction
	case recv == "" && name == "RichText":
		return roleBuild // its runs and elements, made once
	case name == "Draw" || name == "DrawOver":
		return roleDraw
	case recv == "Painter":
		return roleInline // Clip, Transform, ShaderFill: inside a Draw
	case name == "PullToRefresh", name == "DragFrom", name == "DragDataFrom", name == "CopyData",
		name == "Breadcrumbs" && param.Name() == "choose":
		return roleHandler
	case strings.HasPrefix(name, "On"), name == "OverlayShortcut", name == "ObserveInput", name == "EndReached", name == "Reorder":
		return roleHandler
	case name == "Content" && recv == "MenuItem", name == "Measure", name == "AccessText", name == "AccessChildren",
		name == "Do" || name == "Frame" || name == "FindBar":
		return roleUnknown
	case recv != "" && fn.Pkg().Path() != uiPath:
		// A method of a document or a buffer (richtext's Edit and Format,
		// the editor's Transact) runs fn at once, as a shader's Fill does.
		if param.Name() == "fn" {
			return roleInline
		}
		return roleUnknown
	}
	if cb.Results().Len() == 0 && buildParams[param.Name()] && !takesMenu(cb) {
		return roleBuild
	}
	return roleUnknown
}

// takesMenu reports whether a function is given a menu to fill, which it
// does each time the menu opens.
func takesMenu(sig *types.Signature) bool {
	if sig.Params().Len() == 0 {
		return false
	}
	p, ok := sig.Params().At(0).Type().(*types.Pointer)
	return ok && isUINamed(p) && types.Unalias(p.Elem()).(*types.Named).Obj().Name() == "Menu"
}

// makesElements reports whether a declared function makes elements: calls
// a constructor of package ui, or a function of the package that does,
// where it runs (not in the function literals it hands on).
func (a *analysis) makesElements(d *ast.FuncDecl) bool {
	switch a.makes[d] {
	case 1:
		return true
	case -1, 2:
		return false
	}
	a.makes[d] = 2 // in progress
	found := false
	if d.Body != nil {
		ast.Inspect(d.Body, func(n ast.Node) bool {
			if found {
				return false
			}
			if lit, ok := n.(*ast.FuncLit); ok {
				if a.ownView(lit) {
					return false
				}
				r := a.roleOf(lit).role
				return r == roleInline || r == roleBuild || r == roleUntracked
			}
			call, ok := n.(*ast.CallExpr)
			if !ok {
				return true
			}
			fn := a.callee(call)
			if fn == nil {
				return true
			}
			if a.isConstructor(fn) {
				found = true
			} else if other := a.decls[fn]; other != nil && other != d && a.makesElements(other) {
				found = true
			}
			return true
		})
	}
	if found {
		a.makes[d] = 1
	} else {
		a.makes[d] = -1
	}
	return found
}

// ownView reports whether lit is given to a function of package ui as
// the view of a window or tester of its own (View, Render, NewTester,
// NewRecorder): it makes that window's elements, not those of the
// function giving it, which may be a command's run as a handler's is.
func (a *analysis) ownView(lit *ast.FuncLit) bool {
	call, ok := a.parents[lit].(*ast.CallExpr)
	if !ok {
		return false
	}
	fn := a.callee(call)
	if fn == nil || !isUI(fn.Pkg()) || recvName(fn) != "" {
		return false
	}
	sig, _ := fn.Type().(*types.Signature)
	for i, arg := range call.Args {
		if arg == lit && i < sig.Params().Len() {
			return sig.Params().At(i).Name() == "view"
		}
	}
	return false
}

// makers are the functions of package ui and its subpackages that make
// elements without returning one.
var makers = map[string]bool{
	"Show": true, "For": true, "ForStore": true, "Dynamic": true, "DynamicOn": true, "DynamicOnFunc": true,
	"Shortcut": true, "Overlay": true, "Dialog": true, "DialogBase": true, "DialogFor": true, "Popover": true,
	"PopoverBase": true, "PreviewCard": true, "PreviewCardBase": true, "AttachTo": true, "TooltipBase": true,
	"ToastViewport": true, "ToastViewportBase": true, "FindBar": true, "Errored": true, "Loading": true,
	"AlertDialog": true, "Drawer": true, "Sheet": true,
}

// isConstructor reports whether fn makes elements into the current
// parent: a function of package ui (or a subpackage) returning an element
// or the parts of one, one of makers, or a router's View.
func (a *analysis) isConstructor(fn *types.Func) bool {
	if !isUI(fn.Pkg()) {
		return false
	}
	recv := recvName(fn)
	if recv != "" {
		return (recv == "Router" || recv == "Route") && fn.Name() == "View"
	}
	if makers[fn.Name()] {
		return true
	}
	sig := fn.Type().(*types.Signature)
	for i := range sig.Results().Len() {
		if elementType(sig.Results().At(i).Type()) {
			return true
		}
	}
	return false
}

// elementType reports whether t is an element of package ui or one of its
// subpackages: Element, a *…Element, or …Parts.
func elementType(t types.Type) bool {
	if p, ok := t.(*types.Pointer); ok {
		t = p.Elem()
	}
	n, ok := types.Unalias(t).(*types.Named)
	if !ok || !isUI(n.Obj().Pkg()) {
		return false
	}
	name := n.Obj().Name()
	return strings.HasSuffix(name, "Element") || strings.HasSuffix(name, "Parts")
}

// reactiveMethod classifies a method of a signal, a memo, a reader, a
// store, a selector or a set (and of the ui types made of them) as a read
// or a write.
func reactiveMethod(fn *types.Func) (read, write bool) {
	tn := recvNamed(fn)
	if tn == nil || tn.Pkg() == nil {
		return false, false
	}
	name := fn.Name()
	switch tn.Pkg().Path() {
	case reactivePath:
		switch tn.Name() {
		case "Signal", "Memo", "Reader":
			return name == "Get" || name == "Any", name == "Set" || name == "Update" || name == "Notify"
		case "Store":
			return name == "Get", name == "Set" || name == "Update"
		case "Selector":
			return name == "Is", false
		case "Set":
			return name == "Has" || name == "Len" || name == "Keys",
				name == "Set" || name == "Add" || name == "Delete" || name == "Toggle" || name == "Clear" || name == "Replace"
		}
	case uiPath:
		switch tn.Name() {
		case "Animated", "AnimatedColor":
			return name == "Get" || name == "Any" || name == "Settled",
				name == "Set" || name == "Animate" || name == "Jump" || name == "Play"
		case "VideoPlayer":
			switch name {
			case "IsPlaying", "Ended", "Ready", "Buffering", "Size", "Err", "Duration", "Position":
				return true, false
			}
		case "Async":
			return name == "Get" || name == "Any", false
		case "Router":
			return name == "CanGoBack" || name == "CanGoForward" || name == "Path" || name == "Location" || name == "Query" || name == "Title", false
		}
	}
	return false, false
}

// ownedWrites reports whether fn is a method of ui.Animated, whose
// signals take writes where the graph reports others (OwnedWrite): set in
// a view's body or an effect, it moves. AnimatedColor's count of its
// colors does not.
func ownedWrites(fn *types.Func) bool {
	tn := recvNamed(fn)
	return tn != nil && tn.Pkg() != nil && tn.Pkg().Path() == uiPath && tn.Name() == "Animated"
}

// asyncSourceWrite reports whether fn is a method of *ui.AsyncSource that
// changes what its Async gives. A view's body may call it, to show a
// cache hit at once.
func asyncSourceWrite(fn *types.Func) bool {
	tn := recvNamed(fn)
	if tn == nil || tn.Pkg() == nil || tn.Pkg().Path() != uiPath || tn.Name() != "AsyncSource" {
		return false
	}
	switch fn.Name() {
	case "Resolve", "Reject", "SetPending":
		return true
	}
	return false
}

// windowValue reports whether fn is a method of *ui.Context returning a
// value of the window that is read as a signal is: followed in a
// binding, a memo or an effect, read once in a view's body. The language
// is not one: a body that reads it is made anew as it changes.
func windowValue(fn *types.Func) bool {
	tn := recvNamed(fn)
	if tn == nil || tn.Pkg() == nil || tn.Pkg().Path() != uiPath || tn.Name() != "Context" {
		return false
	}
	switch fn.Name() {
	case "Theme", "Preferences", "Zoom", "Modifiers", "Direction", "PopoverMenuOpen":
		return true
	}
	return false
}

// reactiveValue reports whether t is a signal, a memo, an async value or
// an animated number, which fmt reads with Get as it formats them.
func reactiveValue(t types.Type) bool {
	if t == nil {
		return false
	}
	if p, ok := t.(*types.Pointer); ok {
		t = p.Elem()
	}
	n, ok := types.Unalias(t).(*types.Named)
	if !ok || n.Obj().Pkg() == nil {
		return false
	}
	switch n.Obj().Pkg().Path() {
	case reactivePath:
		return n.Obj().Name() == "Signal" || n.Obj().Name() == "Memo"
	case uiPath:
		// Their Format reads them.
		return n.Obj().Name() == "Animated" || n.Obj().Name() == "Async"
	}
	return false
}

// fmtReads are fmt's functions that format their arguments.
var fmtReads = map[string]bool{
	"Sprintf": true, "Sprint": true, "Sprintln": true, "Printf": true, "Print": true, "Println": true,
	"Fprintf": true, "Fprint": true, "Fprintln": true, "Errorf": true, "Appendf": true, "Append": true, "Appendln": true,
}

func (a *analysis) src(e ast.Expr) string {
	s := types.ExprString(e)
	if len(s) > 60 {
		s = s[:57] + "..."
	}
	return s
}

func (a *analysis) checkCall(call *ast.CallExpr) {
	fn := a.callee(call)
	if fn == nil {
		return
	}
	if read, write := reactiveMethod(fn); read || write {
		if read {
			switch a.context(call, true) {
			case roleBuild:
				a.report(call.Pos(), "%s reads a signal in a view's body, which runs once: it is read once and never followed; give the property the signal or a function (or use Show, For, Dynamic or Effect), or read it once on purpose with Peek", a.src(call))
			case roleDraw:
				a.report(call.Pos(), "%s reads a signal in a Draw function, which does not follow it: read it with Peek and repaint with Element.Repaint from an Effect that reads it", a.src(call))
			case roleGoroutine:
				a.report(call.Pos(), "%s reads a signal in a goroutine: signals belong to the main thread, and a read there breaks what follows them; read it before the goroutine starts, or in c.Post", a.src(call))
			}
		}
		if write {
			switch r := a.context(call, false); r {
			case roleTracked, roleDynamic:
				a.report(call.Pos(), "%s writes a signal while %s runs: a binding only reads; change signals in handlers or a Watch's apply, or derive the value with NewMemo", a.src(call), r)
			case roleBuild, roleEffect:
				if !a.ownedReceiver(call) && !ownedWrites(fn) {
					a.report(call.Pos(), "%s writes a signal in %s, where writes are reported: give the signal its value as it is made, derive it with NewMemo, or write it in a handler or a Watch's apply", a.src(call), r)
				}
			case roleGoroutine:
				a.report(call.Pos(), "%s writes a signal in a goroutine: signals belong to the main thread; take c := ui.Current() before the goroutine starts and change it in c.Post", a.src(call))
			}
		}
		return
	}
	if asyncSourceWrite(fn) {
		switch r := a.context(call, false); r {
		case roleTracked:
			a.report(call.Pos(), "%s supplies an async value while %s runs: a binding only reads; supply it as the view is made, in a handler or in a Watch's apply", a.src(call), r)
		case roleGoroutine:
			a.report(call.Pos(), "%s supplies an async value in a goroutine: async values belong to the main thread; take c := ui.Current() before the goroutine starts and supply it in c.Post", a.src(call))
		}
		return
	}
	if windowValue(fn) {
		if a.context(call, true) == roleBuild {
			a.report(call.Pos(), "%s reads a value of the window in a view's body, which runs once: it is what it was as the view was made and is never followed; read it in a function given to the element, a memo or an effect (for colors, style with s.Palette), or once on purpose in ui.Untrack", a.src(call))
		}
		return
	}
	if fn.Pkg() != nil && fn.Pkg().Path() == "fmt" && fmtReads[fn.Name()] {
		for _, arg := range call.Args {
			if !reactiveValue(a.info.TypeOf(arg)) {
				continue
			}
			switch a.context(call, true) {
			case roleBuild:
				a.report(arg.Pos(), "fmt.%s formats signal %s in a view's body, which runs once: it is read once and never followed; use ui.Textf or a function giving the text", fn.Name(), a.src(arg))
			case roleGoroutine:
				a.report(arg.Pos(), "fmt.%s formats signal %s in a goroutine, which reads it there: signals belong to the main thread; read it before the goroutine starts, or in c.Post", fn.Name(), a.src(arg))
			}
		}
		return
	}
	if !isUI(fn.Pkg()) {
		return
	}
	recv := recvName(fn)
	if fn.Pkg().Path() == uiPath && recv == "" {
		switch fn.Name() {
		case "Current":
			switch a.context(call, false) {
			case roleGoroutine:
				a.report(call.Pos(), "ui.Current called in a goroutine panics: take c := ui.Current() before the goroutine starts, and post what it does with c.Post")
			case roleInit:
				a.report(call.Pos(), "ui.Current called outside a window panics: call it while a view is made or while the window's handlers and effects run")
			}
		case "Refresh", "RefreshCoalesced":
			switch r := a.context(call, false); r {
			case roleBuild, roleTracked, roleDynamic, roleEffect:
				a.report(call.Pos(), "ui.%s in %s fetches again where writes are reported: call it in a handler, as a Reload button's", fn.Name(), r)
			case roleGoroutine:
				a.report(call.Pos(), "ui.%s in a goroutine: an async value belongs to the main thread; take c := ui.Current() before the goroutine starts and refresh it in c.Post", fn.Name())
			}
		case "Watch", "WatchFunc", "Effect":
			if len(call.Args) > 0 {
				a.checkEarlyReturn(fn.Name(), call.Args[0])
			}
		case "NewSignal", "NewSignalFunc", "NewMemo", "NewMemoFunc":
			if a.context(call, false) == roleTracked {
				a.report(call.Pos(), "ui.%s in a binding makes a new one each time the binding runs, losing its value: make it in the component's body", fn.Name())
			}
		case "NewAsyncSource":
			switch r := a.context(call, false); r {
			case roleTracked, roleEffect:
				a.report(call.Pos(), "ui.%s in %s makes a new one each time it runs, losing its value: make it in the component's body", fn.Name(), r)
			case roleHandler, roleGoroutine, roleInit, roleDraw, roleUntrackedDraw:
				a.report(call.Pos(), "ui.%s made in %s panics: make it in a view, Show, For or Dynamic", fn.Name(), r)
			}
		case "NewAsync", "NewAsyncFunc":
			switch r := a.context(call, false); r {
			case roleTracked, roleEffect:
				a.report(call.Pos(), "ui.%s in %s makes a new one, and fetches again, each time it runs: make it in the component's body, its source reading what the fetch asks", fn.Name(), r)
			case roleHandler, roleGoroutine, roleInit, roleDraw, roleUntrackedDraw:
				a.report(call.Pos(), "ui.%s made in %s panics: make it in a view, Show, For or Dynamic, and change a signal its source reads", fn.Name(), r)
			}
		}
	}
	if a.isConstructor(fn) {
		name := "ui." + fn.Name()
		if recv != "" {
			name = recv + "." + fn.Name()
		} else if fn.Pkg().Path() != uiPath {
			name = fn.Pkg().Name() + "." + fn.Name()
		}
		switch r := a.context(call, false); r {
		case roleHandler, roleGoroutine, roleInit, roleDraw, roleUntrackedDraw:
			a.report(call.Pos(), "%s made in %s panics: make elements in a view, Show, For or Dynamic, and change a signal they follow", name, r)
		case roleTracked, roleEffect:
			a.report(call.Pos(), "%s made in %s: when it runs again it is outside any view and panics; make elements with Show, For or Dynamic (or Watch's apply)", name, r)
		}
	}
	a.checkKey(call, fn)
}

// checkEarlyReturn checks the function a Watch computes or an Effect
// runs for a return, first thing, on a plain variable that changes: when
// the first run takes it, the function has read no signal, depends on
// nothing, and never runs again, so that it never sees the variable
// change either. Only the plainest shape is reported, to be sure of it:
// an if statement first in the function, whose condition calls nothing
// and reads a variable or field captured from outside that is assigned
// somewhere, whose body calls nothing and returns, followed by a read of
// a signal.
func (a *analysis) checkEarlyReturn(name string, arg ast.Expr) {
	lit, ok := ast.Unparen(arg).(*ast.FuncLit)
	if !ok || len(lit.Body.List) < 2 {
		return
	}
	stmt, ok := lit.Body.List[0].(*ast.IfStmt)
	if !ok || stmt.Init != nil || stmt.Else != nil || len(stmt.Body.List) == 0 || calls(stmt.Cond) || calls(stmt.Body) {
		return
	}
	if _, ok := stmt.Body.List[len(stmt.Body.List)-1].(*ast.ReturnStmt); !ok {
		return
	}
	var plain ast.Expr
	ast.Inspect(stmt.Cond, func(n ast.Node) bool {
		if plain != nil {
			return false
		}
		var id *ast.Ident
		switch x := n.(type) {
		case *ast.SelectorExpr:
			id = x.Sel
		case *ast.Ident:
			id = x
		default:
			return true
		}
		if v, ok := a.info.Uses[id].(*types.Var); ok && a.assigned[v] && (v.Pos() < lit.Pos() || v.Pos() >= lit.End()) {
			plain = n.(ast.Expr)
			return false
		}
		return true
	})
	if plain == nil {
		return
	}
	reads := false
	for _, st := range lit.Body.List[1:] {
		ast.Inspect(st, func(n ast.Node) bool {
			if call, ok := n.(*ast.CallExpr); ok {
				if fn := a.callee(call); fn != nil {
					if read, _ := reactiveMethod(fn); read {
						reads = true
					}
				}
			}
			return !reads
		})
	}
	if !reads {
		return
	}
	a.report(stmt.Pos(), "ui.%s returns on %s before reading any signal: if its first run returns here, it has read no signal, depends on nothing and never runs again, not even when %s changes; read the signals it follows first, or keep %s in a signal", name, a.src(plain), a.src(plain), a.src(plain))
}

// calls reports whether n calls anything but len.
func calls(n ast.Node) bool {
	found := false
	ast.Inspect(n, func(n ast.Node) bool {
		if found {
			return false
		}
		if call, ok := n.(*ast.CallExpr); ok {
			if id, ok := ast.Unparen(call.Fun).(*ast.Ident); !ok || id.Name != "len" {
				found = true
			}
		}
		return !found
	})
	return found
}

// checkKey checks the key function of For and the collections: a key is
// what keeps a row as the items change.
func (a *analysis) checkKey(call *ast.CallExpr, fn *types.Func) {
	sig := fn.Type().(*types.Signature)
	for i, arg := range call.Args {
		if i >= sig.Params().Len() || sig.Params().At(i).Name() != "key" {
			continue
		}
		lit, ok := ast.Unparen(arg).(*ast.FuncLit)
		if !ok || len(lit.Body.List) != 1 || lit.Type.Params == nil || len(lit.Type.Params.List) != 1 || len(lit.Type.Params.List[0].Names) != 1 {
			continue
		}
		ret, ok := lit.Body.List[0].(*ast.ReturnStmt)
		if !ok || len(ret.Results) != 1 {
			continue
		}
		item := a.info.Defs[lit.Type.Params.List[0].Names[0]]
		res := ast.Unparen(ret.Results[0])
		if tv, ok := a.info.Types[res]; ok && tv.Value != nil {
			a.report(res.Pos(), "the key is the same for every item, so the rows cannot be told apart: key them by what identifies an item, as its ID")
			continue
		}
		if u, ok := res.(*ast.UnaryExpr); ok && u.Op == token.AND && item != nil {
			if _, isPtr := item.Type().Underlying().(*types.Pointer); isPtr {
				continue
			}
			x := ast.Unparen(u.X)
			for {
				sel, ok := x.(*ast.SelectorExpr)
				if !ok {
					break
				}
				x = ast.Unparen(sel.X)
			}
			if id, ok := x.(*ast.Ident); ok && a.info.Uses[id] == item {
				a.report(res.Pos(), "the key is the address of the key function's copy of the item, new on every call: every row is made anew; key by a field that identifies the item, as its ID")
			}
		}
	}
}

// stateAttrs are package style's states, Enter and Exit: attributes
// holding constant properties.
var stateAttrs = map[string]bool{
	"Hover": true, "Pressed": true, "Focused": true, "FocusVisible": true, "Disabled": true, "Checked": true,
	"Invalid": true, "FocusWithin": true, "GroupHover": true, "GroupPressed": true, "GroupFocusWithin": true,
	"Enter": true, "Exit": true,
}

// checkAttrs reports the attributes written where they panic as the
// program runs: a state, Enter or Exit inside another; inside one of
// them or inside s.When, an attribute that changes (given a function, a
// signal or a memo, When, Dynamic, ui.LiveOpacity, ui.LivePose); and a
// function, signal or memo given with more values. It follows the
// bundles written in place (s.Of), not those in variables.
func (a *analysis) checkAttrs(call *ast.CallExpr) {
	fn := a.callee(call)
	if fn == nil || fn.Pkg() == nil || fn.Pkg().Path() != stylePath {
		return
	}
	switch name := fn.Name(); {
	case stateAttrs[name]:
		a.nestedAttrs(call.Args, "s."+name, true)
	case name == "When" && len(call.Args) > 1:
		a.nestedAttrs(call.Args[1:], "s.When", false)
	case name == "Padding" || name == "Margin" || name == "BorderWidth" || name == "Radius":
		if len(call.Args) > 1 && a.changes(call.Args[0]) {
			a.report(call.Pos(), "s.%s given a function, signal or memo and more values: it panics; give it one value, or a function of all of them to s.Dynamic", name)
		}
	}
}

// nestedAttrs reports the attributes of args that the attributes of in,
// a state's (state) or When's, may not hold.
func (a *analysis) nestedAttrs(args []ast.Expr, in string, state bool) {
	for _, arg := range args {
		call, ok := ast.Unparen(arg).(*ast.CallExpr)
		if !ok {
			continue
		}
		fn := a.callee(call)
		if fn == nil || fn.Pkg() == nil {
			continue
		}
		path, name := fn.Pkg().Path(), fn.Name()
		switch {
		case path == stylePath && name == "Of":
			a.nestedAttrs(call.Args, in, state)
		case path == stylePath && state && stateAttrs[name]:
			a.report(call.Pos(), "s.%s inside %s: it panics, as the attributes of a state, Enter or Exit are properties, not states", name, in)
		case path == stylePath && (name == "When" || name == "Dynamic"),
			path == uiPath && (name == "LiveOpacity" || name == "LivePose"):
			pkg := "s"
			if path == uiPath {
				pkg = "ui"
			}
			a.report(call.Pos(), "%s.%s inside %s: it panics, as its attributes are constants", pkg, name, in)
		case path == stylePath && len(call.Args) > 0 && a.changes(call.Args[0]):
			a.report(call.Pos(), "s.%s given a function, signal or memo inside %s: it panics, as its attributes are constants", name, in)
		}
	}
}

// changes reports whether e is a function, a signal or a memo: what an
// attribute follows.
func (a *analysis) changes(e ast.Expr) bool {
	t := a.info.TypeOf(e)
	if t == nil {
		return false
	}
	if _, ok := t.Underlying().(*types.Signature); ok {
		return true
	}
	if p, ok := t.(*types.Pointer); ok {
		if n, ok := types.Unalias(p.Elem()).(*types.Named); ok && n.Obj().Pkg() != nil && n.Obj().Pkg().Path() == reactivePath {
			return n.Obj().Name() == "Signal" || n.Obj().Name() == "Memo"
		}
	}
	return false
}
