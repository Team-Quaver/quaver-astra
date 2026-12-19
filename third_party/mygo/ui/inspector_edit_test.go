//go:build !mygo_noinspector

package ui

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	sa "github.com/egoist/mygo/internal/styleattr"
	"github.com/egoist/mygo/style"
)

// styledView is a box keyed "box" with a text inside, in a column that
// sets the text's color, the box's Ref set to box.
func styledView(box *Element) func() {
	return func() {
		Column().Key("outer").Style(style.Padding(20), style.TextColor(style.RGB(0, 128, 0))).Children(func() {
			Column().Ref(box).Key("box").Style(style.Width(100), style.Padding(4), style.Background(style.RGB(255, 0, 0))).Children(func() {
				Text("Inside")
			})
		})
	}
}

// chosen returns a tester of styledView with the inspector open and the box
// chosen.
func chosen(t *testing.T) (*Tester, *inspector, *Element) {
	t.Helper()
	box := new(Element)
	tt, in := inspected(styledView(box))
	openInspector(tt, in)
	handle(func() { in.choose(box.id) })
	tt.Frame()
	return tt, in, box
}

// declOf returns the field name of the own style of the element chosen.
func declOf(t *testing.T, in *inspector, name string) (inspDecl, int) {
	t.Helper()
	for i, d := range in.details.own {
		if d.name == name {
			return d, i
		}
	}
	t.Fatalf("the Styles tab lists no %s: %+v", name, in.details.own)
	return inspDecl{}, -1
}

// A field turned off stays listed, in its place, to turn on again, which
// leaves no change.
func TestInspectorTurnsDeclarationsOff(t *testing.T) {
	tt, in, box := chosen(t)
	if err := tt.Click("Turn off Width"); err != nil {
		t.Fatalf("%v: %q", err, tt.Texts())
	}
	tt.Frame()
	if w := tt.e.style(box.id).Width; w != 0 {
		t.Errorf("turned off, Width is still %v", w)
	}
	if d, i := declOf(t, in, "Width"); !d.off || i != 0 {
		t.Errorf("Width turned off is listed at %d: %+v", i, d)
	}
	if err := tt.Click("Turn on Width"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if w := box.Bounds().W; w != 100 {
		t.Errorf("turned on, the box is %v wide", w)
	}
	if len(in.edits) != 0 || tt.HasText("Reset") {
		t.Errorf("turned on again, it left changes: %+v", in.edits)
	}
	if got := in.changesAsGo(); got != "" {
		t.Errorf("turned on again, Copy as Go writes\n%s", got)
	}
}

// An inherited field turns off on the element setting it, and stays
// listed though that element sets nothing any more.
func TestInspectorInheritedDeclarations(t *testing.T) {
	tt, in, _ := chosen(t)
	if !tt.HasText("from Column") {
		t.Fatalf("no inherited field: %q", tt.Texts())
	}
	outer := keyedNode(tt, "outer")
	if err := tt.Click("Turn off TextColor"); err != nil {
		t.Fatalf("%v: %q", err, tt.Texts())
	}
	tt.Frame()
	if tt.e.style(outer).TextColor.IsSet() {
		t.Error("turning off the inherited TextColor did not change the element setting it")
	}
	if !tt.HasText("from Column") || len(in.details.inherited) == 0 || !in.details.inherited[0].off {
		t.Errorf("the inherited field went with it: %+v", in.details.inherited)
	}
	if err := tt.Click("Turn on TextColor"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if c := tt.e.style(outer).TextColor; c != style.RGB(0, 128, 0) {
		t.Errorf("the inherited TextColor came back as %v", c)
	}
}

// Fields added several at once, as a literal's are written, and one
// Style has no, shown marked.
func TestInspectorAddsDeclarations(t *testing.T) {
	tt, in, box := chosen(t)
	if err := tt.Click("Add a field to Style"); err != nil {
		t.Fatal(err)
	}
	tt.Type("Opacity: 0.5, Padding: s.Pad(8, 12), Nonsense: 1")
	tt.Key(0, KeyEnter)
	tt.Frame()
	st := tt.e.style(box.id)
	if st.Opacity != style.Frac(0.5) || st.Padding != style.Pad(8, 12) {
		t.Errorf("added: Opacity %v, Padding %v", st.Opacity, st.Padding)
	}
	var marked bool
	for _, d := range in.details.own {
		marked = marked || d.name == "Nonsense" && d.bad
	}
	if !marked || !tt.HasText("⚠ not a style property") {
		t.Errorf("the unknown field is not marked: %+v %q", in.details.own, tt.Texts())
	}
}

// Copy as Go says where the element was made, and what was typed that
// does not read.
func TestInspectorCopiesChangesAsGo(t *testing.T) {
	tt, in, box := chosen(t)
	handle(func() {
		in.edit(box.id, inspOwn, fieldIndex("Background"), "#fde68a", false)
		in.edit(box.id, inspOwn, fieldIndex("Width"), "100", true)
		in.edit(box.id, inspOwn, fieldIndex("Padding"), "8 12", false)
		in.edit(box.id, inspOwn, fieldIndex("Opacity"), "lots", false)
	})
	// The panel follows in the frame after the view's.
	tt.Frame()
	tt.Frame()
	// Package ui's own frames have no source, unlike an app's.
	in.sourceOf = func(id nodeID) string {
		if id == box.id {
			return "/app/main.go:42"
		}
		return ""
	}
	if err := tt.Click("Copy as Go"); err != nil {
		t.Fatalf("%v: %q", err, tt.Texts())
	}
	got := tt.Clipboard()
	for _, want := range []string{
		`// Column key="box", in Root > Column (main.go:42)` + "\n",
		`.Style(s.Padding(8, 12), s.Background(s.Hex("#fde68a")))` + "\n",
		"// Remove Width (100)\n",
		"// Not understood: Opacity: lots\n",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("the code lacks %q:\n%s", want, got)
		}
	}
}

// What Copy as Go writes is Go of the API: attributes, and names package
// style declares.
func TestGoCallsAreElementMethods(t *testing.T) {
	names := styleNames(t)
	palette := reflect.TypeOf(style.Palette)
	for _, tc := range [][2]string{
		{"Direction", "s.Horizontal"}, {"Reverse", "true"}, {"Width", "50%"}, {"Height", "s.Fill"}, {"MinWidth", "s.Px(0)"},
		{"MaxHeight", "s.Auto"}, {"Padding", "1 2 3 4"}, {"Margin", "8"}, {"Gap", "8"}, {"GapX", "4"}, {"Wrap", "true"},
		{"Grow", "2"}, {"NoShrink", "true"}, {"AspectRatio", "2"}, {"Align", "s.Center"}, {"Justify", "s.SpaceBetween"},
		{"AlignSelf", "s.End"}, {"AlignContent", "s.Stretch"}, {"Columns", "s.Repeat(3, s.Fr(1))"},
		{"Rows", "s.Tracks(s.Fixed(20), s.Fr(1).Min(10), s.FitContent())"}, {"JustifyItems", "s.Center"},
		{"ColumnSpan", "2"}, {"Position", "s.Absolute"}, {"Top", "1"}, {"Start", "50%"}, {"ZIndex", "3"},
		{"Overflow", "s.Scroll"}, {"Invisible", "true"}, {"Background", "s.Palette.Accent.Alpha(0.5)"},
		{"BorderWidth", "1"}, {"BorderStyle", "s.Dashed"}, {"BorderColor", `s.LightDark(s.Hex("#000"), s.Hex("#fff"))`},
		{"Radius", "6"}, {"Shadow", "s.BoxShadow{Y: 2, Blur: 8, Color: s.RGBA(0, 0, 0, 0.2), Inset: true}"},
		{"Opacity", "0.5"}, {"Pose", "s.Transform{Y: -2, Scale: 1.05}"}, {"Cursor", "s.CursorPointer"}, {"Blur", "3"},
		{"Font", "Menlo"}, {"FontSize", "13"}, {"FontWeight", "s.Bold"}, {"Italic", "true"}, {"TextAlign", "s.Center"},
		{"TextColor", "s.Oklch(0.7, 0.25, 145)"}, {"LineHeight", "1.5"}, {"FixedLineHeight", "18"}, {"MaxLines", "2"},
		{"NoWrap", "true"}, {"Underline", "true"}, {"WavyUnderline", "true"}, {"DecorationColor", "#000"},
		{"FontFeatures", `"tnum"`}, {"SelectionColor", "#000"}, {"CaretColor", "#000"}, {"Ellipsis", `"…"`},
		{"Transition", "&ui.Transition{Animation: ui.Snappy, Size: true}"},
	} {
		i := fieldIndex(tc[0])
		if i < 0 {
			t.Errorf("the Styles tab has no %s", tc[0])
			continue
		}
		s, bad := applyEdits(cstyle{}, []inspEdit{{field: i, value: tc[1]}})
		if bad[0] {
			t.Errorf("%s: %s does not read", tc[0], tc[1])
			continue
		}
		code := styleAttrs(&s)
		x, err := parser.ParseExpr(code)
		if err != nil {
			t.Errorf("%s: %s writes %s, which is not Go: %v", tc[0], tc[1], code, err)
			continue
		}
		ast.Inspect(x, func(n ast.Node) bool {
			switch n := n.(type) {
			case *ast.SelectorExpr:
				pkg, ok := n.X.(*ast.Ident)
				if ok && pkg.Name == "s" && !names[n.Sel.Name] {
					t.Errorf("%s: %s names s.%s, which package style lacks", tc[0], code, n.Sel.Name)
				}
				if inner, ok := n.X.(*ast.SelectorExpr); ok {
					if p, ok := inner.X.(*ast.Ident); ok && p.Name == "s" && inner.Sel.Name == "Palette" {
						if _, ok := palette.FieldByName(n.Sel.Name); !ok {
							t.Errorf("%s: %s names s.Palette.%s, which Palette lacks", tc[0], code, n.Sel.Name)
						}
					}
				}
			}
			return true
		})
	}
	// A wide color stays wide, with its alpha.
	c := style.Oklch(0.7, 0.3, 150).Alpha(0.5)
	if got := fmtColor(c); !strings.HasPrefix(got, "s.Oklch(0.") || !strings.HasSuffix(got, ").Alpha(0.5)") {
		t.Errorf("a wide color is %q", got)
	}
}

// styleNames returns the exported names package style declares.
func styleNames(t *testing.T) map[string]bool {
	t.Helper()
	files, err := filepath.Glob(filepath.Join("..", "style", "*.go"))
	if err != nil || len(files) == 0 {
		t.Fatalf("no sources of package style: %v", err)
	}
	names := map[string]bool{}
	fset := token.NewFileSet()
	for _, f := range files {
		if strings.HasSuffix(f, "_test.go") {
			continue
		}
		src, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		file, err := parser.ParseFile(fset, f, src, 0)
		if err != nil {
			t.Fatal(err)
		}
		for _, d := range file.Decls {
			switch d := d.(type) {
			case *ast.FuncDecl:
				if d.Recv == nil {
					names[d.Name.Name] = true
				}
			case *ast.GenDecl:
				for _, sp := range d.Specs {
					switch sp := sp.(type) {
					case *ast.ValueSpec:
						for _, n := range sp.Names {
							names[n.Name] = true
						}
					case *ast.TypeSpec:
						names[sp.Name.Name] = true
					}
				}
			}
		}
	}
	return names
}

// The Styles tab shows every property an element's style sets, and turns
// off each it shows.
func TestStyleKnownCoversOwnStyles(t *testing.T) {
	subs := map[string]bool{}
	for _, n := range subStyleNames[1:] {
		subs[n] = true
	}
	st := reflect.TypeFor[cstyle]()
	for i := range st.NumField() {
		f := st.Field(i)
		if !f.IsExported() || subs[f.Name] {
			continue
		}
		j := fieldIndex(f.Name)
		if j < 0 {
			t.Errorf("the Styles tab does not show %s", f.Name)
			continue
		}
		if len(fieldUnits(j)) == 0 {
			t.Errorf("%s is made of no unit of the resolved style", f.Name)
		}
		if styleFields[j].unset == nil {
			continue
		}
		// Set to something, it shows; unset, it does not.
		var s cstyle
		v := reflect.ValueOf(&s).Elem().Field(i)
		switch v.Kind() {
		case reflect.Bool:
			v.SetBool(true)
		case reflect.Float32:
			v.SetFloat(2)
		case reflect.Int, reflect.Int16:
			v.SetInt(2)
		case reflect.Uint8:
			v.SetUint(1)
		case reflect.String:
			v.SetString("x")
		default:
			continue
		}
		if f.Type == reflect.TypeFor[style.Color]() {
			continue
		}
		if _, ok := styleFields[j].get(&s); !ok {
			t.Errorf("%s set does not show", f.Name)
		}
		styleFields[j].unset(&s)
		if _, ok := styleFields[j].get(&s); ok {
			t.Errorf("%s does not turn off", f.Name)
		}
	}
	for _, tc := range [][2]string{
		{"Blur", "3"}, {"FixedLineHeight", "18"}, {"WavyUnderline", "true"}, {"DottedUnderline", "true"},
		{"DecorationColor", `s.Hex("#112233")`}, {"DecorationThickness", "2"}, {"UnderlineOffset", "-1"},
		{"BaselineShift", "4"}, {"TextBackground", `s.Hex("#fde68a")`}, {"FontFeatures", `"tnum, liga=0"`},
		{"TabSize", "4"}, {"Balance", "true"}, {"Pretty", "true"}, {"BreakAll", "true"}, {"Ellipsis", `"…"`},
		{"SelectionColor", `s.Hex("#000000")`}, {"CaretColor", "s.Palette.Accent"}, {"PlaceholderColor", "s.Palette.TextMuted"},
		{"CaretWidth", "2"}, {"Collapse", "true"},
		{"TextShadow", `ui.TextShadow(0, 2, 3, s.Hex("#000000"))`}, {"TextStroke", `ui.TextStroke(2, s.Hex("#ffffff"))`},
	} {
		i := fieldIndex(tc[0])
		if i < 0 {
			continue // told above
		}
		s, bad := applyEdits(cstyle{}, []inspEdit{{field: i, value: tc[1]}})
		got, ok := styleFields[i].get(&s)
		if bad[0] || !ok || got != tc[1] {
			t.Errorf("%s: %s reads as %s (%v, %v)", tc[0], tc[1], got, bad[0], ok)
		}
	}
}

// Values typed as Go's shorthands read, and Up and Down step a number,
// not a color's digits.
func TestParseCSS(t *testing.T) {
	for _, tc := range [][3]string{
		{"Background", "#fff", `s.Hex("#ffffff")`},
		{"Background", "s.RGBA(1, 2, 3, 0.5)", `s.Hex("#01020380")`},
		{"Background", "transparent", "s.Transparent"},
		{"Background", "s.Oklch(0.7, 0.25, 145).Alpha(0.5)", "s.Oklch(0.7, 0.25, 145).Alpha(0.5)"},
	} {
		i := fieldIndex(tc[0])
		s, bad := applyEdits(cstyle{}, []inspEdit{{field: i, value: tc[1]}})
		if got, _ := styleFields[i].get(&s); bad[0] || got != tc[2] {
			t.Errorf("%s: %s reads as %s, want %s", tc[0], tc[1], got, tc[2])
		}
	}
	if _, bad := applyEdits(cstyle{}, []inspEdit{{field: fieldIndex("Background"), value: "nope"}}); !bad[0] {
		t.Error("nope reads as a color")
	}
	for _, tc := range []struct {
		text string
		by   float64
		want string
	}{
		{"8", 1, "9"},
		{"s.Pad(8, 12)", -1, "s.Pad(7, 12)"},
		{`s.Hex("#112233")`, 1, `s.Hex("#112233")`},
		{`s.BoxShadow{Y: 2, Color: s.Hex("#112233")}`, 1, `s.BoxShadow{Y: 3, Color: s.Hex("#112233")}`},
		{"0.5", 0.1, "0.6"},
		{"-2", 1, "-1"},
		{"s.Auto", 1, "s.Auto"},
	} {
		if got, _ := stepNumber(tc.text, tc.by); got != tc.want {
			t.Errorf("stepNumber(%q, %v) = %q, not %q", tc.text, tc.by, got, tc.want)
		}
	}
}

// Forcing :focus-visible rings the element as the keyboard's focus does,
// without moving the focus.
func TestInspectorForcedFocusRings(t *testing.T) {
	var box Element
	tt, in := inspected(func() {
		Column().Style(style.Padding(20)).Children(func() {
			box = Box().Key("box").Style(style.Width(40), style.Height(40)).Focusable()
		})
	})
	openInspector(tt, in)
	handle(func() { in.choose(box.id) })
	tt.Frame()
	at := Point{20 - 2, 40} // just outside its left edge, where the ring goes
	before := tt.Image().RGBAAt(int(at.X), int(at.Y))
	handle(func() { in.toggleForced(box.id, stateFocused|stateFocusVisible) })
	tt.Frame()
	if tt.e.focused == box.id {
		t.Error("forcing the focus moved the real focus")
	}
	if after := tt.Image().RGBAAt(int(at.X), int(at.Y)); after == before {
		t.Errorf(":focus-visible does not ring the box: %v", after)
	}
	handle(func() { in.toggleForced(box.id, stateFocused|stateFocusVisible) })
	tt.Frame()
	if after := tt.Image().RGBAAt(int(at.X), int(at.Y)); after != before {
		t.Errorf("the ring stays once no longer forced: %v, was %v", after, before)
	}
	// Nor once the inspector closes.
	handle(func() { in.toggleForced(box.id, stateFocused|stateFocusVisible) })
	tt.Frame()
	tt.Click("Close")
	if after := tt.Image().RGBAAt(int(at.X), int(at.Y)); after != before {
		t.Errorf("the ring stays once the inspector closed: %v, was %v", after, before)
	}
}

// Turning ZIndex off in the inspector paints and hits the elements in the
// same order again.
func TestInspectorUnsetZIndex(t *testing.T) {
	var a, b Element
	tt, in := inspected(func() {
		Box().Style(style.Width(100), style.Height(100)).Children(func() {
			a = Box().Style(style.Position(style.Absolute), style.Width(50), style.Height(50), style.ZIndex(3), style.Background(style.RGB(255, 0, 0)))
			b = Box().Style(style.Position(style.Absolute), style.Width(50), style.Height(50), style.Background(style.RGB(0, 0, 255)))
		})
	})
	openInspector(tt, in)
	at := Point{25, 25}
	if c := tt.Image().RGBAAt(25, 25); c.R != 255 || tt.e.hitAny(tt.e.root, at, 0, 0, true) != a.id {
		t.Fatalf("with ZIndex 3, the first box is not on top: %v", c)
	}
	handle(func() { in.edit(a.id, inspOwn, fieldIndex("ZIndex"), "3", true) })
	tt.Frame()
	if z := tt.e.style(a.id).ZIndex; z != 0 {
		t.Errorf("ZIndex turned off is %d", z)
	}
	if c := tt.Image().RGBAAt(25, 25); c.B != 255 {
		t.Errorf("ZIndex turned off, the first box paints over the second: %v", c)
	}
	if h := tt.e.hitAny(tt.e.root, at, 0, 0, true); h != b.id {
		t.Errorf("ZIndex turned off, the pointer finds %d, not the second box %d", h, b.id)
	}
}

// A field turned off is not set, as if no attribute gave it: a width
// turned off is the layout's, not zero. A field typed is set, even to
// zero.
func TestInspectorEditsSetAndUnset(t *testing.T) {
	var row Element
	tt, in := inspected(func() {
		row = Row().Key("row").Style(style.Width(300), style.Height(40), style.Gap(10), style.Padding(6)).Children(func() {
			Box().Style(style.Width(20))
			Box().Style(style.Width(20))
		})
	})
	openInspector(tt, in)
	handle(func() {
		in.choose(row.id)
		in.edit(row.id, inspOwn, fieldIndex("Width"), "300", true)
		in.edit(row.id, inspOwn, fieldIndex("GapX"), "4", false)
		in.edit(row.id, inspOwn, fieldIndex("Padding"), "0", false)
	})
	tt.Frame()
	st := tt.e.style(row.id)
	if st.has(sa.UWidth) {
		t.Error("Width turned off is still set")
	}
	if w := row.LayoutBounds().W; w != contentWidth(tt) {
		t.Errorf("with its width turned off, the row is %v wide, want the column's %v it stretches across", w, contentWidth(tt))
	}
	if x := tt.e.n(row.id).first; x != 0 {
		if b := tt.e.n(tt.e.n(x).next); b.x != 24 {
			t.Errorf("GapX typed as 4 with no padding: the second box is at %v, want 24", b.x)
		}
	}
	if !st.has(sa.UPaddingTop) || st.Padding.Top != 0 {
		t.Errorf("Padding typed as 0: %+v, set %v", st.Padding, st.has(sa.UPaddingTop))
	}
	var shown bool
	for _, d := range declarations(st) {
		shown = shown || d.name == "Padding" && d.value == "s.Pad(0)"
	}
	if !shown {
		t.Errorf("Padding of 0 is not shown: %+v", declarations(st))
	}
}
