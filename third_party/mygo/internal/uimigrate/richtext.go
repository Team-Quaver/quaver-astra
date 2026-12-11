package uimigrate

import (
	"go/ast"
	"go/token"
)

// The old ui's rich text was ui.RichText(c, spans...), each ui.Span with
// its look in fields of its own (Weight, Color, PaddingX…), and text
// elements in its Children continuing the paragraph. In 1.0 a RichText
// is made of the elements made inside it, ui.RichText(func() { … }), a
// Text inside it a run of its words in a Style of its own, and a
// ui.Span's look is its Style; ui.Spans gives runs as data.

// spanStyleFields are the old ui.Span's fields that are fields of its
// Style in 1.0, by the name they take there.
var spanStyleFields = map[string]string{
	"Font":                "Font",
	"Size":                "FontSize",
	"Weight":              "FontWeight",
	"Italic":              "Italic",
	"Color":               "TextColor",
	"Underline":           "Underline",
	"WavyUnderline":       "WavyUnderline",
	"DottedUnderline":     "DottedUnderline",
	"Strikethrough":       "Strikethrough",
	"DecorationColor":     "DecorationColor",
	"DecorationThickness": "DecorationThickness",
	"UnderlineOffset":     "UnderlineOffset",
	"Background":          "Background",
	"Radius":              "Radius",
	"LetterSpacing":       "LetterSpacing",
	"Features":            "FontFeatures",
	"BaselineShift":       "BaselineShift",
	"Shadow":              "TextShadow",
	"Stroke":              "TextStroke",
}

// spanGone are the old ui.Span's fields 1.0 has nothing for, with what to
// do instead.
var spanGone = map[string]string{
	"Lang":            "a ui.Span has no Lang in 1.0: set Lang on the RichText, which its runs take",
	"NoLetterSpacing": "a ui.Span has no NoLetterSpacing in 1.0: give the run its own LetterSpacing, or keep it out of the tracked text",
}

// isSpanType reports whether e is ui.Span.
func (m *migration) isSpanType(e ast.Expr) bool {
	return e != nil && m.isUI(e, "Span")
}

// isNewTextEffect reports whether e is a ui.NewTextShadow / ui.NewTextStroke call.
func (m *migration) isNewTextEffect(e ast.Expr, name string) bool {
	c, ok := e.(*ast.CallExpr)
	return ok && m.isUI(c.Fun, name)
}

// rewriteSpans moves the look of the old ui.Span literals into their
// Style: ui.Span{Text: "x", Weight: 600} is ui.Span{Text: "x", Style:
// ui.Style{FontWeight: 600}}, in a []ui.Span literal too.
func (m *migration) rewriteSpans(lit *ast.CompositeLit) ast.Expr {
	switch t := lit.Type.(type) {
	case *ast.ArrayType:
		if !m.isSpanType(t.Elt) {
			return lit
		}
		for _, elt := range lit.Elts {
			if sp, ok := elt.(*ast.CompositeLit); ok && sp.Type == nil {
				m.spanLit(sp)
			}
		}
	default:
		if m.isSpanType(lit.Type) {
			m.spanLit(lit)
		}
	}
	return lit
}

// spanLit moves the fields of a ui.Span literal that are its look in 1.0
// into its Style.
func (m *migration) spanLit(lit *ast.CompositeLit) {
	var keep, look []ast.Expr
	var padX, padY, padStart ast.Expr
	for _, elt := range lit.Elts {
		kv, ok := elt.(*ast.KeyValueExpr)
		if !ok {
			return // positional, or 1.0's already
		}
		key, ok := kv.Key.(*ast.Ident)
		if !ok {
			return
		}
		switch name := key.Name; {
		case name == "Style":
			return // 1.0's
		case name == "PaddingX":
			padX = kv.Value
		case name == "PaddingY":
			padY = kv.Value
		case name == "PaddingStart":
			padStart = kv.Value
		case spanStyleFields[name] != "":
			v := kv.Value
			if (name == "Shadow" || name == "Stroke") && !m.isNewTextEffect(v, "NewText"+name) {
				m.todo(lit, "ui.Span."+name+" is the attribute ui.Text"+name+"(…) in 1.0, given to Style")
				keep = append(keep, elt)
				continue
			}
			if name == "Weight" && !literal(v) {
				v = m.styleCall("Weight", v) // an int, a style.Weight in 1.0
			}
			look = append(look, &ast.KeyValueExpr{Key: &ast.Ident{Name: spanStyleFields[name], NamePos: key.Pos()}, Colon: kv.Colon, Value: v})
		case spanGone[name] != "":
			m.todo(lit, spanGone[name])
			keep = append(keep, elt)
		default:
			keep = append(keep, elt)
		}
	}
	if padX != nil || padY != nil || padStart != nil {
		// Its padding: left and right take room in the line, the larger
		// side more at the start, top and bottom only paint.
		x, y := padX, padY
		if x == nil {
			x = zero()
		}
		if y == nil {
			y = zero()
		}
		pad := m.styleCall("Pad", y, x)
		if padStart != nil {
			start := padStart
			start = padStart
			if padX != nil {
				start = &ast.BinaryExpr{X: padX, Op: token.ADD, Y: padStart}
			}
			pad = m.styleCall("Pad", y, x, y, start)
		}
		look = append(look, &ast.KeyValueExpr{Key: ast.NewIdent("Padding"), Value: pad})
	}
	if len(look) == 0 {
		return
	}
	st := &ast.CompositeLit{Type: &ast.SelectorExpr{X: ast.NewIdent(m.ui), Sel: ast.NewIdent("Style")}, Elts: look}
	place(st, look[0].Pos())
	lit.Elts = append(keep, &ast.KeyValueExpr{Key: &ast.Ident{Name: "Style", NamePos: look[0].Pos()}, Value: st})
}

// richText rewrites the old ui.RichText(spans...), its context dropped:
// literal spans are the Text runs of a 1.0 RichText, others runs of
// ui.Spans.
func (m *migration) richText(call *ast.CallExpr) ast.Expr {
	at := call.Pos()
	if len(call.Args) == 1 {
		if _, ok := call.Args[0].(*ast.FuncLit); ok {
			return call // 1.0's
		}
	}
	if call.Ellipsis.IsValid() {
		// ui.RichText(c, spans...): its runs as data.
		if len(call.Args) == 1 {
			return m.spansCall(call, call.Args[0])
		}
		m.todo(call, "ui.RichText(func() { … }) is made of the elements inside it in 1.0: give runs as data with ui.Spans(spans)")
		return call
	}
	var body []ast.Stmt
	for _, a := range call.Args {
		lit, ok := a.(*ast.CompositeLit)
		if !ok || !m.isSpanType(lit.Type) {
			body = nil
			break
		}
		run, ok := m.spanRun(lit)
		if !ok {
			body = nil
			break
		}
		body = append(body, &ast.ExprStmt{X: run})
	}
	if body == nil && len(call.Args) > 0 {
		// Spans other than literals, or with objects.
		elts := append([]ast.Expr(nil), call.Args...)
		for _, e := range elts {
			if lit, ok := e.(*ast.CompositeLit); ok && m.isSpanType(lit.Type) {
				lit.Type = nil // the list's
			}
		}
		list := &ast.CompositeLit{Type: &ast.ArrayType{Elt: &ast.SelectorExpr{X: ast.NewIdent(m.ui), Sel: ast.NewIdent("Span")}}, Elts: elts}
		place(list, at)
		return m.spansCall(call, list)
	}
	fn := &ast.FuncLit{Type: &ast.FuncType{Params: &ast.FieldList{}}, Body: &ast.BlockStmt{List: body}}
	place(fn, at)
	call.Args = []ast.Expr{fn}
	return call
}

// spansCall returns ui.Spans(spans) in place of call.
func (m *migration) spansCall(call *ast.CallExpr, spans ast.Expr) ast.Expr {
	sel := call.Fun.(*ast.SelectorExpr)
	return &ast.CallExpr{
		Fun:    &ast.SelectorExpr{X: sel.X, Sel: &ast.Ident{Name: "Spans", NamePos: sel.Sel.Pos()}},
		Lparen: call.Lparen, Args: []ast.Expr{spans}, Rparen: call.Rparen,
	}
}

// spanRun returns the Text run of a span literal, its look 1.0's
// already: ui.Text(text).Style(style). It reports false for a span with
// objects, which stays a span.
func (m *migration) spanRun(lit *ast.CompositeLit) (ast.Expr, bool) {
	var text, st ast.Expr
	for _, elt := range lit.Elts {
		kv, ok := elt.(*ast.KeyValueExpr)
		if !ok {
			return nil, false
		}
		switch kv.Key.(*ast.Ident).Name {
		case "Text":
			text = kv.Value
		case "Style":
			st = kv.Value
		default:
			return nil, false
		}
	}
	if text == nil {
		text = &ast.BasicLit{Kind: token.STRING, Value: `""`}
	}
	at := lit.Pos()
	call := &ast.CallExpr{Fun: &ast.SelectorExpr{X: &ast.Ident{Name: m.ui, NamePos: at}, Sel: ast.NewIdent("Text")}, Args: []ast.Expr{text}}
	textf(call)
	run := ast.Expr(call)
	if st != nil {
		run = &ast.CallExpr{Fun: &ast.SelectorExpr{X: run, Sel: ast.NewIdent("Style")}, Args: []ast.Expr{st}}
	}
	place(run, at)
	return run, true
}

// richChildren rewrites the old ui.RichText(c).Children(fn), whose text
// elements continued the paragraph: in 1.0 they are made inside the
// RichText.
func (m *migration) richChildren(call *ast.CallExpr) (ast.Expr, bool) {
	sel, ok := call.Fun.(*ast.SelectorExpr)
	if !ok || sel.Sel.Name != "Children" || len(call.Args) != 1 {
		return nil, false
	}
	// The RichText the chain starts with, styled or not.
	var rt *ast.CallExpr
	for x := sel.X; rt == nil; {
		c, ok := x.(*ast.CallExpr)
		if !ok {
			return nil, false
		}
		if m.isUI(c.Fun, "RichText") {
			rt = c
			break
		}
		s, ok := c.Fun.(*ast.SelectorExpr)
		if !ok {
			return nil, false
		}
		x = s.X
	}
	if len(rt.Args) != 1 {
		return nil, false
	}
	fn, ok := rt.Args[0].(*ast.FuncLit)
	if !ok {
		return nil, false
	}
	if kids, ok := call.Args[0].(*ast.FuncLit); ok {
		fn.Body.List = append(fn.Body.List, kids.Body.List...)
		fn.Body.Rbrace = kids.Body.Rbrace
	} else {
		fn.Body.List = append(fn.Body.List, &ast.ExprStmt{X: &ast.CallExpr{Fun: call.Args[0], Lparen: call.Args[0].End(), Rparen: call.Args[0].End()}})
	}
	// The chain ends where the Children call ended.
	sel.X.(*ast.CallExpr).Rparen = call.Rparen
	return sel.X, true
}
