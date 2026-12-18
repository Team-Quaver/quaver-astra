package uimigrate

import (
	"go/ast"
	"go/token"
	"reflect"
	"strconv"
	"strings"
)

// styleMethods are the old ui's fluent methods that are fields of
// ui.Style in 1.0, with what they set: each takes the call's arguments
// and returns the fields, or nil when it cannot say them (a variadic
// spread, an unknown count), leaving the call to a TODO.
var styleMethods = map[string]func(m *migration, args []ast.Expr) []field{}

// field is a field of a ui.Style literal.
type field struct {
	name  string
	value ast.Expr
}

func init() {
	length := func(name string) func(*migration, []ast.Expr) []field {
		return func(m *migration, a []ast.Expr) []field {
			if len(a) != 1 {
				return nil
			}
			return []field{{name, m.length(a[0])}}
		}
	}
	percent := func(name string) func(*migration, []ast.Expr) []field {
		return func(m *migration, a []ast.Expr) []field {
			if len(a) != 1 {
				return nil
			}
			return []field{{name, m.styleCall("Percent", a[0])}}
		}
	}
	plain := func(name string) func(*migration, []ast.Expr) []field {
		return func(m *migration, a []ast.Expr) []field {
			if len(a) != 1 {
				return nil
			}
			return []field{{name, a[0]}}
		}
	}
	set := func(fs ...func(m *migration) field) func(*migration, []ast.Expr) []field {
		return func(m *migration, a []ast.Expr) []field {
			if len(a) != 0 {
				return nil
			}
			var out []field
			for _, f := range fs {
				out = append(out, f(m))
			}
			return out
		}
	}
	value := func(name, v string) func(*migration) field {
		return func(m *migration) field { return field{name, m.styleValue(v)} }
	}
	yes := func(name string) func(*migration) field {
		return func(*migration) field { return field{name, ast.NewIdent("true")} }
	}
	for _, name := range []string{"Width", "Height", "MinWidth", "MinHeight", "MaxWidth", "MaxHeight", "Top", "Right", "Bottom", "Left", "Basis"} {
		styleMethods[name] = length(name)
		styleMethods[name+"Percent"] = percent(name)
	}
	for _, name := range []string{"Gap", "Grow", "Background", "BorderColor", "TextColor", "FontSize", "Font", "LineHeight", "LetterSpacing", "MaxLines", "Cursor", "Justify", "AlignSelf", "TextAlign"} {
		styleMethods[name] = plain(name)
	}
	styleMethods["AlignItems"] = plain("Align")
	styleMethods["Fill"] = set(value("Width", "Fill"), value("Height", "Fill"))
	styleMethods["FillWidth"] = set(value("Width", "Fill"))
	styleMethods["FillHeight"] = set(value("Height", "Fill"))
	styleMethods["Center"] = set(value("Align", "Center"), value("Justify", "Center"))
	styleMethods["Row"] = set(value("Direction", "Horizontal"))
	styleMethods["Column"] = set(value("Direction", "Vertical"))
	styleMethods["Absolute"] = set(value("Position", "Absolute"))
	styleMethods["Clip"] = set(value("Overflow", "Clip"))
	styleMethods["ClipX"] = set(value("Overflow", "ClipX"))
	styleMethods["ClipY"] = set(value("Overflow", "ClipY"))
	styleMethods["Bold"] = set(value("FontWeight", "Bold"))
	styleMethods["Italic"] = set(yes("Italic"))
	styleMethods["NoWrap"] = set(yes("NoWrap"))
	styleMethods["SingleLine"] = set(yes("SingleLine"))
	for _, name := range []string{"FixedLineHeight", "DecorationColor", "DecorationThickness", "UnderlineOffset", "TextBackground", "TabSize", "Ellipsis", "CaretColor", "SelectionColor", "PlaceholderColor", "CaretWidth"} {
		styleMethods[name] = plain(name)
	}
	styleMethods["WavyUnderline"] = set(yes("WavyUnderline"))
	styleMethods["DottedUnderline"] = set(yes("DottedUnderline"))
	styleMethods["Balance"] = set(yes("Balance"))
	styleMethods["Pretty"] = set(yes("Pretty"))
	// The text's stroke and shadow, made as a Span's are.
	newOf := func(name, fn string, n int) func(*migration, []ast.Expr) []field {
		return func(m *migration, a []ast.Expr) []field {
			if len(a) != n {
				return nil
			}
			return []field{{name, &ast.CallExpr{Fun: &ast.SelectorExpr{X: ast.NewIdent(m.ui), Sel: ast.NewIdent(fn)}, Args: a}}}
		}
	}
	styleMethods["TextStroke"] = newOf("TextStroke", "NewTextStroke", 2)
	styleMethods["TextShadow"] = newOf("TextShadow", "NewTextShadow", 4)
	// FontFeatures("tnum", "liga=0") is one string of them, comma
	// separated: literals join, other arguments stay as they were.
	styleMethods["FontFeatures"] = func(m *migration, a []ast.Expr) []field {
		var tags []string
		for _, x := range a {
			lit, ok := x.(*ast.BasicLit)
			if !ok || lit.Kind != token.STRING {
				return nil
			}
			v, err := strconv.Unquote(lit.Value)
			if err != nil {
				return nil
			}
			tags = append(tags, v)
		}
		return []field{{"FontFeatures", &ast.BasicLit{Kind: token.STRING, Value: strconv.Quote(strings.Join(tags, ","))}}}
	}
	styleMethods["Underline"] = set(yes("Underline"))
	styleMethods["Strikethrough"] = set(yes("Strikethrough"))
	styleMethods["Size"] = func(m *migration, a []ast.Expr) []field {
		if len(a) != 2 {
			return nil
		}
		return []field{{"Width", m.length(a[0])}, {"Height", m.length(a[1])}}
	}
	styleMethods["Radius"] = func(m *migration, a []ast.Expr) []field {
		switch len(a) {
		case 1:
			return []field{{"Radius", a[0]}}
		case 4: // top left, top right, bottom right, bottom left
			return []field{{"Corners", m.styleCall("Round", a...)}}
		}
		return nil
	}
	for _, name := range []string{"GapX", "GapY", "AlignContent", "JustifyItems", "JustifySelf"} {
		styleMethods[name] = plain(name)
	}
	// A grid: the columns set make an element one.
	styleMethods["Grid"] = func(m *migration, a []ast.Expr) []field {
		if len(a) != 0 {
			return nil
		}
		return []field{}
	}
	styleMethods["Columns"] = func(m *migration, a []ast.Expr) []field {
		if len(a) != 1 {
			return nil
		}
		return []field{{"Columns", m.styleCall("Repeat", a[0], m.styleCall("Fr", &ast.BasicLit{Kind: token.INT, Value: "1"}))}}
	}
	styleMethods["GridRows"] = func(m *migration, a []ast.Expr) []field {
		if len(a) != 1 {
			return nil
		}
		return []field{{"Rows", m.styleCall("Repeat", a[0], m.styleCall("Fr", &ast.BasicLit{Kind: token.INT, Value: "1"}))}}
	}
	styleMethods["Transition"] = func(m *migration, a []ast.Expr) []field {
		if len(a) != 1 {
			return nil
		}
		t := m.elementTransition(a[0])
		if t == nil {
			return nil
		}
		return []field{{"Transition", &ast.UnaryExpr{Op: token.AND, X: t}}}
	}
	tracks := func(name string) func(*migration, []ast.Expr) []field {
		return func(m *migration, a []ast.Expr) []field {
			return []field{{name, m.styleCall("Tracks", a...)}}
		}
	}
	styleMethods["ColumnTracks"] = tracks("Columns")
	styleMethods["RowTracks"] = tracks("Rows")
	// Cells, an int16 each.
	for _, name := range []string{"ColumnStart", "RowStart", "ColumnSpan", "RowSpan"} {
		styleMethods[name] = func(m *migration, a []ast.Expr) []field {
			if len(a) != 1 {
				return nil
			}
			if literal(a[0]) {
				return []field{{name, a[0]}}
			}
			return []field{{name, &ast.CallExpr{Fun: ast.NewIdent("int16"), Args: a}}}
		}
	}
	// Gradients, values as the old ui's.
	styleMethods["Gradient"] = func(m *migration, a []ast.Expr) []field {
		if len(a) != 3 {
			return nil
		}
		lit := &ast.CompositeLit{Type: &ast.SelectorExpr{X: ast.NewIdent(m.ui), Sel: ast.NewIdent("LinearGradient")}}
		for i, name := range []string{"From", "To", "Angle"} {
			lit.Elts = append(lit.Elts, &ast.KeyValueExpr{Key: ast.NewIdent(name), Value: a[i]})
		}
		return []field{{"Gradient", lit}}
	}
	for _, name := range []string{"LinearGradient", "RadialGradient", "ConicGradient"} {
		styleMethods[name] = func(m *migration, a []ast.Expr) []field {
			if len(a) != 1 {
				return nil
			}
			return []field{{"Gradient", a[0]}}
		}
	}
	styleMethods["BorderWidth"] = func(m *migration, a []ast.Expr) []field {
		switch len(a) {
		case 1:
			return []field{{"BorderWidth", a[0]}}
		case 2, 4:
			return []field{{"Borders", m.styleCall("Pad", a...)}}
		}
		return nil
	}
	styleMethods["Border"] = func(m *migration, a []ast.Expr) []field {
		if len(a) != 2 {
			return nil
		}
		return []field{{"BorderWidth", a[0]}, {"BorderColor", a[1]}}
	}
	styleMethods["Opacity"] = func(m *migration, a []ast.Expr) []field {
		if len(a) != 1 {
			return nil
		}
		return []field{{"Opacity", m.styleCall("Frac", a[0])}}
	}
	styleMethods["FontWeight"] = func(m *migration, a []ast.Expr) []field {
		if len(a) != 1 {
			return nil
		}
		if literal(a[0]) {
			return []field{{"FontWeight", a[0]}}
		}
		return []field{{"FontWeight", m.styleCall("Weight", a[0])}}
	}
	styleMethods["Shrink"] = func(m *migration, a []ast.Expr) []field {
		if len(a) == 1 {
			if lit, ok := a[0].(*ast.BasicLit); ok {
				switch lit.Value {
				case "0", "0.0":
					return []field{{"NoShrink", ast.NewIdent("true")}}
				}
			}
			return []field{{"Shrink", a[0]}}
		}
		return nil
	}
	// Shadows stack as the old calls added them (merge): the first is
	// Shadow, those after it Shadows.
	for _, inset := range []bool{false, true} {
		name := "Shadow"
		if inset {
			name = "InsetShadow"
		}
		styleMethods[name] = func(m *migration, a []ast.Expr) []field {
			if len(a) != 5 {
				return nil
			}
			lit := &ast.CompositeLit{Type: m.styleValue("Shadow")}
			for i, name := range []string{"X", "Y", "Blur", "Spread", "Color"} {
				lit.Elts = append(lit.Elts, &ast.KeyValueExpr{Key: ast.NewIdent(name), Value: a[i]})
			}
			if inset {
				lit.Elts = append(lit.Elts, &ast.KeyValueExpr{Key: ast.NewIdent("Inset"), Value: ast.NewIdent("true")})
			}
			return []field{{"Shadow", lit}}
		}
	}
	// NoShadow takes the shadows before it away: none, as a list.
	styleMethods["NoShadow"] = func(m *migration, a []ast.Expr) []field {
		if len(a) != 0 {
			return nil
		}
		return []field{{"Shadow", &ast.CompositeLit{Type: m.styleValue("Shadow")}},
			{"Shadows", &ast.UnaryExpr{Op: token.AND, X: &ast.CompositeLit{Type: m.styleValue("Shadows")}}}}
	}
	styleMethods["Padding"] = func(m *migration, a []ast.Expr) []field {
		if len(a) == 0 || len(a) == 3 || len(a) > 4 {
			return nil
		}
		return []field{{"Padding", m.styleCall("Pad", a...)}}
	}
	styleMethods["Margin"] = func(m *migration, a []ast.Expr) []field {
		if len(a) == 0 || len(a) == 3 || len(a) > 4 {
			return nil
		}
		return []field{{"Margin", m.styleCall("Pad", a...)}}
	}
	// One side: the four sides of the padding or margin set so far, with
	// this one.
	side := func(name string, sides ...int) func(*migration, []ast.Expr) []field {
		return func(m *migration, a []ast.Expr) []field {
			if len(a) != 1 {
				return nil
			}
			return []field{{name, &sidePad{sides: sides, value: a[0]}}}
		}
	}
	for _, name := range []string{"Padding", "Margin"} {
		styleMethods[name+"Top"] = side(name, 0)
		styleMethods[name+"Right"] = side(name, 1)
		styleMethods[name+"Bottom"] = side(name, 2)
		styleMethods[name+"Left"] = side(name, 3)
		styleMethods[name+"Y"] = side(name, 0, 2)
		styleMethods[name+"X"] = side(name, 1, 3)
		styleMethods[name+"Start"] = plain(name + "Start")
		styleMethods[name+"End"] = plain(name + "End")
	}
	for _, name := range []string{"Start", "End"} {
		styleMethods[name] = length(name)
		styleMethods[name+"Percent"] = percent(name)
	}
	for _, name := range []string{"AspectRatio", "ZIndex", "SnapAlign", "SnapAlignX", "SnapAlignY", "BorderStyle"} {
		styleMethods[name] = plain(name)
	}
	styleMethods["Sticky"] = set(value("Position", "Sticky"))
	styleMethods["Invisible"] = set(yes("Invisible"))
	styleMethods["Reverse"] = set(yes("Reverse"))
	styleMethods["WrapReverse"] = set(yes("WrapReverse"))
	styleMethods["Attach"] = func(m *migration, a []ast.Expr) []field {
		if len(a) != 2 {
			return nil
		}
		return []field{{"Attach", m.styleCall("Attach", a...)}}
	}
	// Wrap: styleChain drops it from texts, which wrap; containers wrap
	// their children.
	styleMethods["Wrap"] = set(yes("Wrap"))
}

// sidePad is a padding of some sides, merged into the padding set
// before it: a placeholder expression that styleChain replaces.
type sidePad struct {
	ast.Expr
	sides []int
	value ast.Expr
}

// lengths are the fields of ui.Style that are a style.Length.
var lengths = set("Width", "Height", "MinWidth", "MinHeight", "MaxWidth", "MaxHeight", "Top", "Right", "Bottom", "Left", "Start", "End")

// zeros rewrites the fields given a zero, which in a Style means "not
// set": a length of 0 is s.Px(0), a zero color s.Transparent, and a
// number of 0 (a radius, a border's width) (0), which Attrs makes an
// attribute of 0. It returns fields unchanged but for those, and an
// empty but non-nil slice when nothing is left.
func (m *migration) zeros(call *ast.CallExpr, fields []field) []field {
	if fields == nil {
		return nil
	}
	out := []field{}
	for _, f := range fields {
		if isZeroColor(f.value) {
			f.value = m.styleValue("Transparent")
		}
		if lit, ok := f.value.(*ast.BasicLit); ok && (lit.Kind == token.INT || lit.Kind == token.FLOAT) && isZeroLiteral(lit.Value) {
			if lengths[f.name] {
				f.value = m.styleCall("Px", f.value)
			} else {
				// (0): a zero set, which the attributes' pass (Attrs)
				// keeps as one, where a Style's 0 is none.
				f.value = &ast.ParenExpr{X: f.value}
			}
		}
		out = append(out, f)
	}
	return out
}

// isZeroLiteral reports whether a number literal is zero.
func isZeroLiteral(v string) bool {
	return strings.Trim(strings.TrimPrefix(strings.TrimPrefix(v, "0x"), "0X"), "0._") == ""
}

// isZeroColor reports whether e is the zero color, ui.Color{} or
// style.Color{}, which 1.0 reads as not set.
func isZeroColor(e ast.Expr) bool {
	lit, ok := e.(*ast.CompositeLit)
	if !ok || len(lit.Elts) != 0 {
		return false
	}
	sel, ok := lit.Type.(*ast.SelectorExpr)
	return ok && sel.Sel.Name == "Color"
}

// literal reports whether e is a number literal, as -4 or 0.5.
func literal(e ast.Expr) bool {
	if u, ok := e.(*ast.UnaryExpr); ok && (u.Op == token.SUB || u.Op == token.ADD) {
		e = u.X
	}
	lit, ok := e.(*ast.BasicLit)
	return ok && (lit.Kind == token.INT || lit.Kind == token.FLOAT)
}

// length is a style.Length of the old ui's float32: a number literal
// converts, an expression goes through s.Px.
func (m *migration) length(e ast.Expr) ast.Expr {
	if literal(e) {
		return e
	}
	return m.styleCall("Px", e)
}

func (m *migration) styleValue(name string) ast.Expr {
	return &ast.SelectorExpr{X: ast.NewIdent(m.styleName()), Sel: ast.NewIdent(name)}
}

func (m *migration) styleCall(name string, args ...ast.Expr) ast.Expr {
	return &ast.CallExpr{Fun: m.styleValue(name), Args: args}
}

// styleChain turns a fluent style method at the end of a chain of calls
// rooted at ui into a field of the chain's ui.Style literal, made by the
// first style method and merged into by the others.
func (m *migration) styleChain(call *ast.CallExpr) ast.Expr {
	sel, ok := call.Fun.(*ast.SelectorExpr)
	if !ok || m.isUI(sel, "") || m.rootName(sel.X) == "" {
		// Not a chain from a constructor: an element kept in a
		// variable is styled once, where it is made.
		return call
	}
	name := sel.Sel.Name
	if name == "ScrollbarInsets" && (len(call.Args) == 1 && literal(call.Args[0]) || len(call.Args) == 2 || len(call.Args) == 4) && !call.Ellipsis.IsValid() {
		// Edges, as Padding's.
		call.Args = []ast.Expr{m.styleCall("Pad", call.Args...)}
		return call
	}
	if (name == "PassThrough" || name == "Password" || name == "Grayscale") && len(call.Args) == 0 {
		// In 1.0 these take a BoolValue (true, function, signal or memo).
		call.Args = []ast.Expr{ast.NewIdent("true")}
		if name == "PassThrough" {
			return call
		}
	}
	if name == "Dividers" && len(call.Args) == 2 && !call.Ellipsis.IsValid() {
		// A width and a color, as a rule.
		call.Args = []ast.Expr{&ast.CompositeLit{Type: m.styleValue("Rule"), Lbrace: call.Args[0].Pos(), Elts: []ast.Expr{
			&ast.KeyValueExpr{Key: ast.NewIdent("Width"), Value: call.Args[0]},
			&ast.KeyValueExpr{Key: ast.NewIdent("Color"), Value: call.Args[1]},
		}}}
		return call
	}
	if (name == "Step" && len(call.Args) == 1 || name == "Vertical" && len(call.Args) == 0) && m.rootName(sel.X) == "SliderBase" {
		// ui.SliderBase(…).Step(st).Vertical() → ui.SliderBase(…,
		// ui.SliderOptions{Step: st, Orientation: ui.Vertical}).
		if base := m.rootCall(sel.X); base != nil {
			f := &ast.KeyValueExpr{Key: ast.NewIdent("Orientation"), Value: &ast.SelectorExpr{X: ast.NewIdent(m.ui), Sel: ast.NewIdent("Vertical")}}
			if name == "Step" {
				f = &ast.KeyValueExpr{Key: ast.NewIdent("Step"), Value: call.Args[0]}
			}
			m.sliderOptions(base).Elts = append(m.sliderOptions(base).Elts, f)
			return sel.X
		}
	}
	if name == "Draggable" && len(call.Args) == 2 {
		if u, ok := call.Args[0].(*ast.UnaryExpr); ok && u.Op == token.AND {
			m.todo(call, ".Draggable takes a *ui.Signal[ui.Point] in 1.0, not a pointer: keep "+exprString(u.X)+" in a signal and pass it")
		}
	}
	// A method Element has too stays where 1.0 code has it: it builds there.
	if typedMethods[name][m.rootName(sel.X)] && (m.old || !typedOverElement[name]) {
		return m.typedFirst(call, sel)
	}
	if m.isMethod(name, sel.X, len(call.Args)) {
		return call
	}
	if name == "Wrap" && len(call.Args) == 0 && m.textRoot(sel.X) {
		return sel.X // texts wrap in 1.0
	}
	conv, ok := styleMethods[name]
	if !ok || call.Ellipsis.IsValid() {
		return call
	}
	fields := m.zeros(call, conv(m, call.Args))
	if fields == nil {
		return call
	}
	for _, a := range call.Args {
		if m.changing(a, 0) {
			attr := strings.ReplaceAll(strings.Join(m.styleAttrs(name, len(call.Args)), ", "), "(…)", "(func() … {…})")
			if attr == "" {
				attr = "s." + name + "(func() … {…})"
			}
			m.todo(call, "."+name+"("+exprString(a)+") became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, "+attr+", or the style s.Dynamic(func() s.Attr {…})")
			break
		}
	}
	if len(fields) == 0 {
		return sel.X
	}
	// The style made earlier in the chain, if any.
	for x := sel.X; ; {
		c, ok := x.(*ast.CallExpr)
		if !ok {
			break
		}
		s, ok := c.Fun.(*ast.SelectorExpr)
		if !ok || m.isUI(s, "") {
			break
		}
		if s.Sel.Name == "Style" && len(c.Args) == 1 {
			if lit, ok := c.Args[0].(*ast.CompositeLit); ok && m.made[lit] {
				m.merge(lit, fields)
				place(lit, lit.Lbrace)
				lit.Rbrace, c.Rparen = call.Rparen, call.Rparen
				return sel.X
			}
		}
		x = s.X
	}
	lit := &ast.CompositeLit{Type: &ast.SelectorExpr{X: ast.NewIdent(m.ui), Sel: ast.NewIdent("Style")}}
	m.made[lit] = true
	m.merge(lit, fields)
	at := sel.Sel.Pos()
	out := &ast.CallExpr{
		Fun:    &ast.SelectorExpr{X: sel.X, Sel: &ast.Ident{Name: "Style", NamePos: at}},
		Lparen: at, Args: []ast.Expr{lit}, Rparen: call.Rparen,
	}
	place(lit, at)
	lit.Rbrace = call.Rparen
	return out
}

// place gives the nodes made for the migration, which have no position,
// the position at, where what they replace was: the printer keeps them
// on its line, with the comments around it where they were.
func place(n ast.Node, at token.Pos) {
	placeValue(reflect.ValueOf(n), at)
}

var posType = reflect.TypeOf(token.NoPos)

func placeValue(v reflect.Value, at token.Pos) {
	switch v.Kind() {
	case reflect.Pointer, reflect.Interface:
		if v.IsNil() {
			return
		}
		if _, ok := v.Interface().(*ast.Object); ok {
			return
		}
		placeValue(v.Elem(), at)
	case reflect.Struct:
		for i := range v.NumField() {
			f := v.Field(i)
			if !f.CanSet() {
				continue
			}
			if f.Type() == posType {
				// An Ellipsis's position is what makes a call variadic.
				if f.Int() == 0 && v.Type().Field(i).Name != "Ellipsis" {
					f.SetInt(int64(at))
				}
				continue
			}
			placeValue(f, at)
		}
	case reflect.Slice:
		for i := range v.Len() {
			placeValue(v.Index(i), at)
		}
	}
}

// textRoot reports whether a chain starts with ui.Text or ui.Textf.
func (m *migration) textRoot(e ast.Expr) bool {
	name := m.rootName(e)
	return name == "Text" || name == "Textf"
}

// rootName is the name of what a chain of calls starts with: a function
// of ui, terminal.View, a function of the package returning an element,
// or a context's Root. An imported component gives "ui.Element" so a
// name like Text does not pick up ui.Text's rules. Other calls give "".
func (m *migration) rootName(e ast.Expr) string {
	for {
		call, ok := e.(*ast.CallExpr)
		if !ok {
			return ""
		}
		fun := call.Fun
		switch ix := fun.(type) {
		case *ast.IndexExpr:
			fun = ix.X
		case *ast.IndexListExpr:
			fun = ix.X
		}
		if m.isUI(fun, "") {
			return fun.(*ast.SelectorExpr).Sel.Name
		}
		if m.isTerminalView(fun) {
			return "terminal.View"
		}
		if _, ok := m.component(fun); ok {
			return "ui.Element"
		}
		switch f := fun.(type) {
		case *ast.Ident:
			if m.facts.elements[f.Name] {
				return f.Name
			}
			return ""
		case *ast.SelectorExpr:
			if f.Sel.Name == "Root" && len(call.Args) == 0 && (m.isContext(f.X) || m.isCurrent(f.X)) {
				return "Root"
			}
			if m.facts.elements[f.Sel.Name] {
				if id, ok := f.X.(*ast.Ident); ok && id.Obj == nil && m.imported(id.Name) {
					return ""
				}
				if _, ok := f.X.(*ast.CallExpr); !ok {
					return f.Sel.Name // a method of the package
				}
			}
			e = f.X
		default:
			return ""
		}
	}
}

// merge sets fields of lit, each over the one set before it.
func (m *migration) merge(lit *ast.CompositeLit, fields []field) {
	for _, f := range fields {
		at := -1
		for i, elt := range lit.Elts {
			if kv := elt.(*ast.KeyValueExpr); kv.Key.(*ast.Ident).Name == f.name {
				at = i
			}
		}
		if f.name == "Shadow" && m.moreShadow(lit, at, f.value) {
			continue
		}
		v := f.value
		if sp, ok := v.(*sidePad); ok {
			sides := [4]ast.Expr{zero(), zero(), zero(), zero()}
			if at >= 0 {
				if prev, ok := lit.Elts[at].(*ast.KeyValueExpr).Value.(*ast.CallExpr); ok {
					switch a := prev.Args; len(a) {
					case 1:
						sides = [4]ast.Expr{a[0], a[0], a[0], a[0]}
					case 2:
						sides = [4]ast.Expr{a[0], a[1], a[0], a[1]}
					case 3:
						sides = [4]ast.Expr{a[0], a[1], a[2], a[1]}
					case 4:
						sides = [4]ast.Expr{a[0], a[1], a[2], a[3]}
					}
				}
			}
			for _, i := range sp.sides {
				sides[i] = sp.value
			}
			v = m.styleCall("Pad", sides[:]...)
		}
		kv := &ast.KeyValueExpr{Key: ast.NewIdent(f.name), Value: v}
		if at >= 0 {
			lit.Elts[at] = kv
		} else {
			lit.Elts = append(lit.Elts, kv)
		}
	}
}

// moreShadow adds shadow after the shadows of lit, the first at at, as
// the old Shadow and InsetShadow calls stacked them, and reports whether
// it did: not for the first, nor after NoShadow, which it replaces.
func (m *migration) moreShadow(lit *ast.CompositeLit, at int, shadow ast.Expr) bool {
	empty := func(e ast.Expr) bool {
		c, ok := e.(*ast.CompositeLit)
		return ok && len(c.Elts) == 0
	}
	if at < 0 || empty(shadow) {
		return false
	}
	rest := -1
	for i, elt := range lit.Elts {
		if elt.(*ast.KeyValueExpr).Key.(*ast.Ident).Name == "Shadows" {
			rest = i
		}
	}
	var list *ast.CompositeLit
	if rest >= 0 {
		u, ok := lit.Elts[rest].(*ast.KeyValueExpr).Value.(*ast.UnaryExpr)
		if !ok || u.Op != token.AND {
			return false
		}
		if list, ok = u.X.(*ast.CompositeLit); !ok {
			return false
		}
	}
	if empty(lit.Elts[at].(*ast.KeyValueExpr).Value) && (list == nil || len(list.Elts) == 0) {
		// After NoShadow: the first again.
		if rest >= 0 {
			lit.Elts = append(lit.Elts[:rest], lit.Elts[rest+1:]...)
		}
		return false
	}
	if list == nil {
		list = &ast.CompositeLit{Type: m.styleValue("Shadows")}
		lit.Elts = append(lit.Elts, &ast.KeyValueExpr{Key: ast.NewIdent("Shadows"), Value: &ast.UnaryExpr{Op: token.AND, X: list}})
	}
	list.Elts = append(list.Elts, shadow)
	return true
}

func zero() ast.Expr { return &ast.BasicLit{Kind: token.INT, Value: "0"} }

// replace walks n and replaces each expression with what fn returns of
// it, its own expressions replaced first.
func replace(n ast.Node, fn func(ast.Expr) ast.Expr) {
	replaceValue(reflect.ValueOf(n), fn)
}

var exprType = reflect.TypeFor[ast.Expr]()

func replaceValue(v reflect.Value, fn func(ast.Expr) ast.Expr) {
	switch v.Kind() {
	case reflect.Pointer:
		if v.IsNil() {
			return
		}
		if _, ok := v.Interface().(*ast.Object); ok {
			return
		}
		if _, ok := v.Interface().(*ast.Scope); ok {
			return
		}
		replaceValue(v.Elem(), fn)
	case reflect.Interface:
		if v.IsNil() {
			return
		}
		replaceValue(v.Elem(), fn)
	case reflect.Struct:
		for i := range v.NumField() {
			f := v.Field(i)
			if !f.CanSet() {
				continue
			}
			if f.Type() == exprType {
				if f.IsNil() {
					continue
				}
				replaceValue(f, fn)
				f.Set(reflect.ValueOf(fn(f.Interface().(ast.Expr))))
				continue
			}
			replaceValue(f, fn)
		}
		if v.CanAddr() {
			switch s := v.Addr().Interface().(type) {
			case *ast.DeferStmt:
				if s.Call != nil {
					if out, ok := fn(s.Call).(*ast.CallExpr); ok {
						s.Call = out
					}
				}
			case *ast.GoStmt:
				if s.Call != nil {
					if out, ok := fn(s.Call).(*ast.CallExpr); ok {
						s.Call = out
					}
				}
			}
		}
	case reflect.Slice:
		for i := range v.Len() {
			e := v.Index(i)
			if e.Type() == exprType {
				if e.IsNil() {
					continue
				}
				replaceValue(e, fn)
				e.Set(reflect.ValueOf(fn(e.Interface().(ast.Expr))))
				continue
			}
			replaceValue(e, fn)
		}
	}
}

// paintStyles are 0.x's style methods that 1.0's Element has as well, for
// values that move at paint (ui/live.go): 0.x's calls, a value read as
// the view is made, go into the element's Style all the same.
var paintStyles = map[string]bool{"Opacity": true}

// readerStyles are methods of 1.0's elements that take no arguments
// (readers), named as 0.x's style methods that took some: el.Size()
// reads the element's size, el.Size(w, h) set it.
var readerStyles = map[string]bool{"Size": true}

// isMethod reports whether .name, called with n arguments on the chain x,
// is a method of 1.0: of the element the chain's function makes, for a
// name some elements have a method of and others take as a style
// (stylesElsewhere).
func (m *migration) isMethod(name string, x ast.Expr, n int) bool {
	if paintStyles[name] || readerStyles[name] && n > 0 {
		return false
	}
	if makers, ok := stylesElsewhere[name]; ok {
		return makers[m.rootName(x)]
	}
	return uiMethods[name]
}

// typedFirst moves call, a method of the element the chain's function
// makes (as a text input's Placeholder), down the chain, before the
// methods of ui.Element there (as the Style the migration made), which
// return a plain ui.Element. Element may have a method of that name too,
// which does less (its ReadOnly only tells assistive technology).
func (m *migration) typedFirst(call *ast.CallExpr, sel *ast.SelectorExpr) ast.Expr {
	root := m.rootName(sel.X)
	// The calls of the chain, from the outermost.
	var chain []*ast.CallExpr
	for x := sel.X; ; {
		c, ok := x.(*ast.CallExpr)
		if !ok {
			return call
		}
		chain = append(chain, c)
		s, ok := c.Fun.(*ast.SelectorExpr)
		if !ok || m.rootName(s.X) == "" {
			break // the function making the element
		}
		x = s.X
	}
	// The innermost call after which only the element's own methods come.
	at := len(chain) - 1
	for at > 0 {
		s := chain[at-1].Fun.(*ast.SelectorExpr)
		if !typedMethods[s.Sel.Name][root] {
			break
		}
		at--
	}
	if at == 0 {
		return call // in its place already
	}
	// chain[at-1] is the call after the typed ones: call goes before it.
	above := chain[at-1].Fun.(*ast.SelectorExpr)
	sel.X = above.X
	above.X = call
	return chain[0]
}

// changing reports whether a style method's argument can change as the
// app runs: it reads a variable, a field or a call of a method, where a
// literal, a constant, a package's value or function of those, or the
// theme's colors do not. A variable of the function counts by its value.
func (m *migration) changing(e ast.Expr, depth int) bool {
	if depth > 4 {
		return true
	}
	switch x := e.(type) {
	case *ast.BasicLit:
		return false
	case *ast.ParenExpr:
		return m.changing(x.X, depth+1)
	case *ast.UnaryExpr:
		return m.changing(x.X, depth+1)
	case *ast.BinaryExpr:
		return m.changing(x.X, depth+1) || m.changing(x.Y, depth+1)
	case *ast.CompositeLit:
		for _, elt := range x.Elts {
			if kv, ok := elt.(*ast.KeyValueExpr); ok {
				elt = kv.Value
			}
			if m.changing(elt, depth+1) {
				return true
			}
		}
		return false
	case *ast.Ident:
		if x.Obj == nil {
			return false // true, nil, iota, or of another file
		}
		switch d := x.Obj.Decl.(type) {
		case *ast.Field:
			return false // a parameter: as the component is made
		case *ast.ValueSpec:
			// A package's variable or constant, or a local one.
			if x.Obj.Kind == ast.Con || m.topLevel(d) {
				return false
			}
			for i, n := range d.Names {
				if n.Obj == x.Obj && i < len(d.Values) {
					return m.changing(d.Values[i], depth+1)
				}
			}
			return true
		case *ast.AssignStmt:
			if m.themes[x.Obj] {
				return false
			}
			if len(d.Lhs) == len(d.Rhs) {
				for i, l := range d.Lhs {
					if id, ok := l.(*ast.Ident); ok && id.Obj == x.Obj {
						return m.changing(d.Rhs[i], depth+1)
					}
				}
			}
			return true
		}
		return true
	case *ast.SelectorExpr:
		// A package's name, or a field of the theme.
		if id, ok := x.X.(*ast.Ident); ok && (id.Obj == nil || m.themes[id.Obj]) {
			return false
		}
		if s, ok := x.X.(*ast.SelectorExpr); ok && s.Sel.Name == "Palette" {
			return m.changing(s, depth+1)
		}
		return true
	case *ast.CallExpr:
		// A package's function, or a conversion, of what does not change.
		switch f := x.Fun.(type) {
		case *ast.SelectorExpr:
			if id, ok := f.X.(*ast.Ident); !ok || id.Obj != nil {
				return true
			}
		case *ast.Ident:
			if f.Obj != nil {
				return true
			}
		default:
			return true
		}
		for _, a := range x.Args {
			if m.changing(a, depth+1) {
				return true
			}
		}
		return false
	}
	return true
}

// topLevel reports whether a declaration is the file's, not a function's.
func (m *migration) topLevel(spec *ast.ValueSpec) bool {
	for _, d := range m.f.Decls {
		if gd, ok := d.(*ast.GenDecl); ok {
			for _, s := range gd.Specs {
				if s == spec {
					return true
				}
			}
		}
	}
	return false
}

// rootCall returns the call of ui that the chain e starts with, nil for
// none.
func (m *migration) rootCall(e ast.Expr) *ast.CallExpr {
	for {
		call, ok := e.(*ast.CallExpr)
		if !ok {
			return nil
		}
		if m.isUI(call.Fun, "") {
			return call
		}
		sel, ok := call.Fun.(*ast.SelectorExpr)
		if !ok {
			return nil
		}
		e = sel.X
	}
}

// sliderOptions returns the ui.SliderOptions literal ending the arguments
// of a call of ui.SliderBase, added if it has none.
func (m *migration) sliderOptions(call *ast.CallExpr) *ast.CompositeLit {
	if n := len(call.Args); n > 0 {
		if lit, ok := call.Args[n-1].(*ast.CompositeLit); ok && m.isUI(lit.Type, "SliderOptions") {
			return lit
		}
	}
	lit := &ast.CompositeLit{Type: &ast.SelectorExpr{X: ast.NewIdent(m.ui), Sel: ast.NewIdent("SliderOptions")}, Lbrace: call.Rparen, Rbrace: call.Rparen}
	call.Args = append(call.Args, lit)
	return lit
}

// elementTransition returns the ui.Transition literal of an old
// ui.ElementTransition literal, nil for another value or one whose Enter
// or Exit (motions in 1.0's s.Enter and s.Exit) is left to do. It keeps
// what the old one did: 200 ms easing out unless it says otherwise, and,
// naming nothing, the element's position, size, colors and shadows.
func (m *migration) elementTransition(e ast.Expr) *ast.CompositeLit {
	lit, ok := e.(*ast.CompositeLit)
	if !ok || !m.isUI(lit.Type, "ElementTransition") {
		return nil
	}
	ui := func(name string) ast.Expr {
		return &ast.SelectorExpr{X: ast.NewIdent(m.ui), Sel: ast.NewIdent(name)}
	}
	var duration, ease, animation ast.Expr
	var rest []ast.Expr
	named := false
	for _, el := range lit.Elts {
		kv, ok := el.(*ast.KeyValueExpr)
		if !ok {
			return nil
		}
		key, ok := kv.Key.(*ast.Ident)
		if !ok {
			return nil
		}
		switch key.Name {
		case "Duration":
			duration = kv.Value
		case "Ease":
			ease = kv.Value
		case "Animation":
			// A pointer: its value, or the literal it takes the address of.
			if u, ok := kv.Value.(*ast.UnaryExpr); ok && u.Op == token.AND {
				animation = u.X
			} else {
				animation = &ast.StarExpr{X: kv.Value}
			}
		case "ExitDuration", "ExitEase", "ExitDelay", "AfterExits", "Match", "Fly", "ScaleContent":
			rest = append(rest, &ast.KeyValueExpr{Key: ast.NewIdent(key.Name), Value: kv.Value})
		case "Position", "Size", "Colors", "Width", "Height":
			named = true
			rest = append(rest, &ast.KeyValueExpr{Key: ast.NewIdent(key.Name), Value: kv.Value})
		case "Shadows":
			named = true
			rest = append(rest, &ast.KeyValueExpr{Key: ast.NewIdent("Shadow"), Value: kv.Value})
		default:
			return nil // Enter, Exit
		}
	}
	if animation == nil {
		if duration == nil {
			m.timeUsed = true
			duration = &ast.BinaryExpr{X: &ast.BasicLit{Kind: token.INT, Value: "200"}, Op: token.MUL,
				Y: &ast.SelectorExpr{X: ast.NewIdent("time"), Sel: ast.NewIdent("Millisecond")}}
		}
		if ease == nil {
			ease = ui("EaseOut")
		}
		animation = &ast.CompositeLit{Type: ui("Animation"), Elts: []ast.Expr{
			&ast.KeyValueExpr{Key: ast.NewIdent("Duration"), Value: duration},
			&ast.KeyValueExpr{Key: ast.NewIdent("Ease"), Value: ease},
		}}
	}
	out := &ast.CompositeLit{Type: ui("Transition"), Elts: []ast.Expr{&ast.KeyValueExpr{Key: ast.NewIdent("Animation"), Value: animation}}}
	if !named {
		for _, name := range []string{"Position", "Size", "Colors", "Shadow"} {
			out.Elts = append(out.Elts, &ast.KeyValueExpr{Key: ast.NewIdent(name), Value: ast.NewIdent("true")})
		}
	}
	out.Elts = append(out.Elts, rest...)
	return out
}

// attrHint is the TODO at a style method left on an element the
// migration cannot style in place (kept in a variable, a parameter or a
// field): the attributes of 1.0 setting what it set, named as the
// migration of a chain writes them.
func (m *migration) attrHint(name string, args []ast.Expr) string {
	const tail = " in the element's Style, given a signal or a function of the state"
	head := "." + name + " is an attribute now: put "
	switch name {
	case "Shadow", "InsetShadow":
		inset := ""
		if name == "InsetShadow" {
			inset = ", Inset: true"
		}
		return head + "s.Shadow(s.BoxShadow{X, Y, Blur, Spread, Color" + inset + "})" + tail +
			"; an element's shadows, outer and inset, are one s.Shadow(first, more…), in their order"
	case "NoShadow":
		return head + "s.Shadow(s.BoxShadow{}), no shadow," + tail
	}
	attrs := m.styleAttrs(name, len(args))
	if len(attrs) == 0 {
		return "." + name + "() is gone: s.Columns(…) or s.Rows(…) in the element's Style make it a grid"
	}
	return head + strings.Join(attrs, ", ") + tail
}

// styleAttrs are the attributes that the style method name, called with
// n arguments, sets: s.Width(…), or s.FontWeight(s.Bold) for a method
// taking none.
func (m *migration) styleAttrs(name string, n int) []string {
	conv := styleMethods[name]
	if conv == nil {
		return nil
	}
	// The conversion names package style as the file does, and notes
	// what the file must import: neither, for a TODO's text.
	style, styleUsed, timeUsed := m.style, m.styleUsed, m.timeUsed
	m.style = "s"
	defer func() { m.style, m.styleUsed, m.timeUsed = style, styleUsed, timeUsed }()
	var fields []field
	if n == 0 {
		fields = conv(m, nil)
	}
	valued := fields != nil
	for _, k := range []int{n, 1, 2, 3, 4, 5} {
		if fields != nil {
			break
		}
		args := make([]ast.Expr, k)
		for i := range args {
			args[i] = ast.NewIdent("x")
		}
		fields = conv(m, args)
	}
	var out []string
	seen := map[string]bool{}
	for _, f := range fields {
		attr := "s." + f.name
		if a, ok := attrNames[f.name]; ok {
			attr = "s." + a
		}
		switch f.name {
		case "Shadows":
			attr = "s.Shadow"
		case "Gradient":
			attr = "ui.GradientFill"
		case "Transition":
			attr = "ui.Animate"
		case "TextStroke", "TextShadow", "BorderGradient":
			attr = "ui." + f.name
		}
		if seen[attr] {
			continue
		}
		seen[attr] = true
		if valued {
			attr += "(" + exprString(f.value) + ")"
		} else {
			attr += "(…)"
		}
		out = append(out, attr)
	}
	return out
}
