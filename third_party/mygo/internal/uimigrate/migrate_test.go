package uimigrate

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// TestGolden migrates testdata/*.input, old examples as they were before
// 1.0 (counter, clipboard, tabs) and files of one of each rewrite, and
// compares with *.golden; go test ./internal/uimigrate -update writes
// them. A file migrated already is left as it was.
func TestGolden(t *testing.T) {
	inputs, err := filepath.Glob("testdata/*.input")
	if err != nil || len(inputs) == 0 {
		t.Fatal("no inputs", err)
	}
	for _, in := range inputs {
		name := strings.TrimSuffix(filepath.Base(in), ".input")
		t.Run(name, func(t *testing.T) {
			src, err := os.ReadFile(in)
			if err != nil {
				t.Fatal(err)
			}
			got, err := File(name+".go", src)
			if err != nil {
				t.Fatal(err)
			}
			golden := strings.TrimSuffix(in, ".input") + ".golden"
			if *update {
				if err := os.WriteFile(golden, got.Source, 0o644); err != nil {
					t.Fatal(err)
				}
			}
			want, err := os.ReadFile(golden)
			if err != nil {
				t.Fatal(err)
			}
			if string(got.Source) != string(want) {
				t.Errorf("migrated %s differs from %s:\n%s", in, golden, got.Source)
			}
			if name == "migrated" && got.Changed {
				t.Errorf("1.0 code changed:\n%s", got.Source)
			}
			// Idempotent: once more changes nothing, and lists the same.
			again, err := File(name+".go", got.Source)
			if err != nil {
				t.Fatal(err)
			}
			if again.Changed {
				t.Errorf("a second migration changed %s:\n%s", name, again.Source)
			}
			if strings.Join(again.Notes, "\n") != strings.Join(got.Notes, "\n") {
				t.Errorf("notes differ the second time:\n%q\n%q", got.Notes, again.Notes)
			}
		})
	}
}

// TestFeatures checks what the migration of features.input says it left.
func TestFeatures(t *testing.T) {
	src, err := os.ReadFile("testdata/features.input")
	if err != nil {
		t.Fatal(err)
	}
	got, err := File("features.go", src)
	if err != nil {
		t.Fatal(err)
	}
	out := string(got.Source)
	for _, want := range []string{
		`"github.com/egoist/mygo/style"`, // s is taken in the file
		`func header(title string) ui.Element`,
		`ui.Text(title).Style(style.FontSize(20), style.FontWeight(style.Bold))`,
		`header(s)`,
		`ui.Shortcut(ui.Cmd, ui.KeyN, func() {`,
		`style.Padding(24, 16, 16, 16)`,
		`style.Background(style.Palette.Surface)`,
		`ui.Textf("%d clicks", a.count).Style(style.TextColor(style.Palette.TextMuted))`,
		`ui.Text("keyed").Key("k").Style(style.Width(120), style.MinWidth(0), style.Radius(0), style.Opacity(0.5))`,
		`style.Shadow(style.BoxShadow{X: 0, Y: 2, Blur: 8, Spread: 0, Color: style.RGBA(0, 0, 0, 0.2)})`,
		`.PassThrough(true)`,
		`panel.OnPressOutside(func() {`,
		`panel.OverlayShortcut(0, ui.KeyEscape, func() {`,
		`style.SingleLine(true), style.AlignSelf(style.End), style.Cursor(style.CursorPointer)`,
		`ui.Button("+").Style(style.Width(44)).OnClick(func() {`,
		`ui.ScrollView().Children(func() {`,
		`ui.ProgressBar(0.5).Style(style.Width(style.Fill))`,
		`ui.View(func() {`,
		`c := ui.Current()`,
		`var red = style.Hex("#f00")`,
		`ui.TextInput(&a.draft).Placeholder("Draft").OnSubmit(func() {`,
	} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %s in:\n%s", want, out)
		}
	}
	notes := strings.Join(got.Notes, "\n")
	for _, want := range []string{
		"this handler changes a.count",
		"Clicked() is gone: run the code in .OnClick(func() { … }) (left as it is",
		"ui.TextInput takes a signal in 1.0, not a pointer: keep a.draft",
		"Hovered() is gone",
		".Background is an attribute now",
		"this loop runs once",
		"ui.Local is gone",
		"ui.Handle is gone",
		"PressedPointer is gone",
		".Draggable takes a *ui.Signal[ui.Point] in 1.0",
	} {
		if !strings.Contains(notes, want) {
			t.Errorf("missing note %q in:\n%s", want, notes)
		}
	}
	if strings.Contains(out, "fmt.Sprintf") {
		t.Errorf("ui.Text(fmt.Sprintf(…)) is ui.Textf:\n%s", out)
	}
}

// TestCounterBuilds builds old examples/counter-native once migrated, with
// the 1.0 ui of this checkout: it needs no hand-work to build. So do
// testdata/layout and testdata/rewrites.
func TestCounterBuilds(t *testing.T) {
	if testing.Short() {
		t.Skip("compiles package ui")
	}
	src, err := os.ReadFile("testdata/counter.golden")
	if err != nil {
		t.Fatal(err)
	}
	repo, err := filepath.Abs("../..")
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	mod, err := os.ReadFile(filepath.Join(repo, "go.mod"))
	if err != nil {
		t.Fatal(err)
	}
	gomod := "module example.com/counter\n\nrequire github.com/egoist/mygo v0.0.0\n\nreplace github.com/egoist/mygo => " + repo + "\n"
	for line := range strings.SplitSeq(string(mod), "\n") {
		if strings.HasPrefix(line, "go ") {
			gomod += line + "\n"
		}
		if f := strings.Fields(strings.TrimPrefix(strings.TrimSpace(line), "require ")); len(f) >= 2 && strings.Contains(f[0], ".") && strings.HasPrefix(f[1], "v") {
			gomod += "require " + f[0] + " " + f[1] + "\n"
		}
	}
	sum, err := os.ReadFile(filepath.Join(repo, "go.sum"))
	if err != nil {
		t.Fatal(err)
	}
	for name, data := range map[string][]byte{"go.mod": []byte(gomod), "go.sum": sum, "main.go": src} {
		if err := os.WriteFile(filepath.Join(dir, name), data, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	// And the layout methods' fields and the rewrites of 1.0's changes,
	// in packages of their own.
	for _, pkg := range []string{"layout", "rewrites"} {
		src, err := os.ReadFile("testdata/" + pkg + ".golden")
		if err != nil {
			t.Fatal(err)
		}
		if err := os.Mkdir(filepath.Join(dir, pkg), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, pkg, pkg+".go"), src, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	cmd := exec.Command("go", "vet", "./...")
	cmd.Dir = dir
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("the migrated counter does not build: %v\n%s", err, out)
	}
}

// TestDotImport leaves a file importing ui with a dot as it is, saying why.
func TestDotImport(t *testing.T) {
	src := []byte("package p\n\nimport . \"github.com/egoist/mygo/ui\"\n\nfunc v(c *Context) { Box(c) }\n")
	got, err := File("p.go", src)
	if err != nil {
		t.Fatal(err)
	}
	if got.Changed || len(got.Notes) != 1 {
		t.Fatalf("got %+v", got)
	}
}

// TestImports fixes the imports of files with more than one import
// declaration, and of files that used ui only for what moved to style.
func TestImports(t *testing.T) {
	for _, tc := range []struct{ name, src, want string }{
		{
			"blocks",
			"package p\n\nimport \"fmt\"\n\nimport \"github.com/egoist/mygo/ui\"\n\nvar red = ui.Hex(\"#f00\")\n\nfunc v(c *ui.Context) { ui.Text(c, fmt.Sprintf(\"%d\", 1)) }\n",
			"package p\n\nimport (\n\ts \"github.com/egoist/mygo/style\"\n\t\"github.com/egoist/mygo/ui\"\n)\n\nvar red = s.Hex(\"#f00\")\n\nfunc v() { ui.Textf(\"%d\", 1) }\n",
		},
		{
			"style only",
			"package p\n\nimport \"github.com/egoist/mygo/ui\"\n\nvar red = ui.Hex(\"#f00\")\n",
			"package p\n\nimport s \"github.com/egoist/mygo/style\"\n\nvar red = s.Hex(\"#f00\")\n",
		},
		{
			"style only in a group",
			"package p\n\nimport (\n\t\"os\"\n\n\t\"github.com/egoist/mygo/ui\"\n)\n\nvar red = ui.Hex(\"#f00\")\nvar _ = os.Args\n",
			"package p\n\nimport (\n\t\"os\"\n\n\ts \"github.com/egoist/mygo/style\"\n)\n\nvar red = s.Hex(\"#f00\")\nvar _ = os.Args\n",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := File("p.go", []byte(tc.src))
			if err != nil {
				t.Fatal(err)
			}
			if string(got.Source) != tc.want {
				t.Errorf("got:\n%s\nwant:\n%s", got.Source, tc.want)
			}
		})
	}
}

// TestStylesElsewhere styles what an element takes as a style although
// another element has a method of that name: a TextInput's selection
// color and a SplitButton's gap, while a Split's Gap stays its own.
func TestStylesElsewhere(t *testing.T) {
	src := "package p\n\nimport \"github.com/egoist/mygo/ui\"\n\nvar red = ui.Hex(\"#f00\")\n\nfunc v(c *ui.Context, t *ui.Signal[string], n *ui.Signal[float32]) {\n" +
		"\tui.TextInput(c, t).SelectionColor(red)\n" +
		"\tui.SplitButton(c, \"Save\").Gap(4)\n" +
		"\tui.Split(c, n, func() {}, func() {}).Gap(4)\n}\n"
	got, err := File("p.go", []byte(src))
	if err != nil {
		t.Fatal(err)
	}
	out := string(got.Source)
	for _, want := range []string{"s.SelectionColor(red)", "ui.SplitButton(\"Save\").Style(s.Gap(4))", "func() {}).Gap(4)"} {
		if !strings.Contains(out, want) {
			t.Errorf("no %q in:\n%s", want, out)
		}
	}
}

// TestOwnMethodsFirst puts what an element does itself before what gives
// a plain ui.Element, also where Element has a method of that name:
// after Style, ReadOnly would tell assistive technology alone, and the
// input would take typing.
func TestOwnMethodsFirst(t *testing.T) {
	src := "package p\n\nimport \"github.com/egoist/mygo/ui\"\n\nfunc v(c *ui.Context, t *ui.Signal[string], l *ui.Signal[[]string]) {\n" +
		"\tui.TextInput(c, t).Bold().ReadOnly(true)\n" +
		"\tui.TextInput(c, t).Bold().Placeholder(\"Name\")\n" +
		"\tui.TokenField(c, l, nil).Width(3).Label(\"To\")\n}\n"
	got, err := File("p.go", []byte(src))
	if err != nil {
		t.Fatal(err)
	}
	out := string(got.Source)
	for _, want := range []string{
		"ui.TextInput(t).ReadOnly(true).Style(",
		"ui.TextInput(t).Placeholder(\"Name\").Style(",
		"ui.TokenField(l, nil).Label(\"To\").Style(",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("no %q in:\n%s", want, out)
		}
	}
}

// TestChanges checks the TODOs left at what 1.0 changed under the same
// names (testdata/changes.input) and the rewrites of what it changed
// mechanically (testdata/rewrites.input, which TestCounterBuilds builds).
func TestChanges(t *testing.T) {
	src, err := os.ReadFile("testdata/changes.input")
	if err != nil {
		t.Fatal(err)
	}
	got, err := File("changes.go", src)
	if err != nil {
		t.Fatal(err)
	}
	out, notes := string(got.Source), strings.Join(got.Notes, "\n")
	for _, want := range []string{
		`ui.TextInput(nil).Placeholder("Name").Focus()`,      // the input's methods first
		`ui.Box().AnimatePose(s.Transform{X: 4}, ui.Smooth)`, // no Fade
		`t.Tab().Children(`,
		`ui.TabsBase(nil)`,
		`ui.Box().ScrollIntoView(ui.ScrollIntoViewOptions{Align: s.Center})`,
		`p.Border(r, s.Hex("#000"), 1, 6)`,
		`page    ui.PageTransition`,
		`a.m = ui.Identity`,
	} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %s in:\n%s", want, out)
		}
	}
	for _, want := range []string{
		".Opacity(a.opacity) became an attribute of a style made once",
		"style.Transform has no Fade",
		"ui.List takes the items and a key in 1.0",
		"ui.Breadcrumbs takes a function in 1.0",
		"ui.Switch takes a label in 1.0",
		".Tab() takes no index in 1.0",
		"ui.AlertDialog returns nothing in 1.0",
		".Focus() gives the focus once",
		".Truncated() returns a ui.Reader[bool]",
		".InView takes ui.InViewOptions",
		"c.Size() returns a ui.Reader[ui.Size]",
		"c.WindowActive() returns a ui.Reader[bool]",
		"c.After(d, fn) runs fn then",
		"c.AnimationFrame is gone",
		"stripes are a gradient in 1.0",
		"ClipInset is an attribute now",
		"ui.Transform is ui.Matrix in 1.0, whose zero value collapses the plane",
		"ui.Placement places popovers and menus in 1.0",
		"ui.Selector is a reactive selector in 1.0",
		"glass.NewGroup takes the group's settings",
	} {
		if !strings.Contains(notes, want) {
			t.Errorf("missing note %q in:\n%s", want, notes)
		}
	}
	for _, wrong := range []string{"s.ScrollBoth()", "Fade: 0.5", "is not in 1.0: see docs/ui/migration.md", "&s.Palette", "s.Center)"} {
		if strings.Contains(out, wrong) {
			t.Errorf("%s in:\n%s", wrong, out)
		}
	}
}

// TestOtherCode migrates ui under another name, leaves code that is not
// MyGo's ui as it is, and knows the functions of the package's other
// files: what before 1.0 the migration to value elements checked.
func TestOtherCode(t *testing.T) {
	for _, tc := range []struct {
		name, src string
		want      []string
		notes     []string
		not       []string // what the result must not have
	}{
		{
			// A function taking one of ui's events is a handler's, by
			// name: the focus it gives, it gives once.
			name: "focus from a handler by name",
			src: "package app\n\nimport \"github.com/egoist/mygo/ui\"\n\n" +
				"func key(ctx *ui.Context, root ui.Element, ev ui.KeyEvent) bool {\n\tif ctx.FocusTakesText() {\n\t\treturn false\n\t}\n\troot.Focus()\n\treturn true\n}\n\n" +
				"func view(ctx *ui.Context) {\n\troot := ui.Column()\n\troot.OnKey(func(ev ui.KeyEvent) bool { return key(ctx, root, ev) })\n}\n",
			want: []string{"func key(root ui.Element, ev ui.KeyEvent) bool {", "root.Focus()", "return key(root, ev) })"},
			not:  []string{"TODO"},
		},
		{
			// What 1.0 runs outside the frame, and the old ui had not:
			// an effect, a watch's, a dynamic's part.
			name: "focus from an effect",
			src: "package app\n\nimport \"github.com/egoist/mygo/ui\"\n\ntype app struct{ ask, mode *ui.Signal[int] }\n\n" +
				"func (a *app) title(c *ui.Context) { ui.Text(c, \"x\") }\n\n" +
				"func (a *app) view() {\n\tin := ui.TextInput(nil)\n\tui.Effect(func() {\n\t\tif a.ask.Get() > 0 {\n\t\t\tin.Focus()\n\t\t}\n\t})\n" +
				"\tui.Watch(a.ask.Get, func(int, int) { in.Focus() })\n\tui.DynamicOn(a.mode.Get, func(int) { in.Focus() })\n}\n",
			want: []string{"func (a *app) title() {", "in.Focus()"},
			not:  []string{"TODO"},
		},
		{
			// The old ui's view gave it every frame.
			name: "focus in an old view",
			src: "package app\n\nimport \"github.com/egoist/mygo/ui\"\n\n" +
				"func view(c *ui.Context, open bool) {\n\tin := ui.TextInput(c, nil)\n\tui.Column(c).Children(func() { in.Focus() })\n}\n",
			want:  []string{"func view(open bool) {"},
			notes: []string{".Focus() gives the focus once"},
		},
		{
			name: "renamed import",
			src: "package app\n\nimport native \"github.com/egoist/mygo/ui\"\n\nfunc view(c *native.Context, v *bool) {\n" +
				"\tnative.Column(c).Padding(16).Children(func() {\n\t\te := native.Text(c, \"Hello\")\n\t\tif e.Valid() {\n\t\t\te.Focus()\n\t\t}\n" +
				"\t\tnative.Button(c, \"Menu\").ContextMenu(func(m *native.Menu) { m.Item(\"Open\") })\n\t})\n}\n",
			want: []string{
				"func view(v *bool) {",
				"native.Column().Style(s.Padding(16)).Children(func() {",
				`e := native.Text("Hello")`,
				"if e.Valid() {",
				`native.Button("Menu").ContextMenu(func(m *native.Menu) { m.Item("Open") })`,
			},
		},
		{
			name: "imported function with a local element constructor's name",
			src: "package app\n\nimport (\n\t\"github.com/egoist/mygo/ui\"\n\tother \"example.org/reports\"\n)\n\n" +
				"func Label(c *ui.Context) ui.Element { return ui.Text(c, \"title\") }\n" +
				"func pane(c *ui.Context) {\n\tLabel(c).Fill()\n\tother.Label().Fill()\n}\n",
			want: []string{"Label().Style(s.Width(s.Fill), s.Height(s.Fill))", "other.Label().Fill()"},
		},
		{
			name: "terminal view and unrelated views",
			src: "package app\n\nimport (\n\t\"github.com/egoist/mygo/ui\"\n\t\"github.com/egoist/mygo/plugins/terminal\"\n\t\"example.org/other\"\n)\n\n" +
				"func pane(c *ui.Context, t *terminal.Terminal) {\n\te := terminal.View(c, t)\n\te.Fill()\n\tother.View().Fill()\n}\n\n" +
				"func render(terminal other.Widget) { terminal.View().Fill() }\n",
			want:  []string{"e := terminal.View(t)", "other.View().Fill()", "terminal.View().Fill()"},
			notes: []string{".Fill is an attribute now"},
		},
		{
			name: "another ui",
			src:  "package app\n\nimport ui \"example.org/other/ui\"\n\nfunc render(c *ui.Context) *ui.Element { return ui.Column(c).Padding(4) }\n",
		},
		{
			name: "other builders",
			src: "package app\n\nimport \"github.com/egoist/mygo/ui\"\n\ntype Other interface{ Children(func()) }\n\n" +
				"func render(c *ui.Context, foreign Other) {\n\tforeign.Children(func() { println(\"foreign\") })\n\tui.Column(c).Children(func() { ui.Text(c, \"UI\") })\n}\n",
			want: []string{`foreign.Children(func() { println("foreign") })`, `ui.Column().Children(func() { ui.Text("UI") })`},
		},
		{
			name: "keys",
			src:  "package app\n\nimport \"github.com/egoist/mygo/ui\"\n\nfunc view(c *ui.Context, v *ui.Signal[bool]) {\n\tui.Checkbox(c.Key(\"done\"), v, \"Done\").Disabled(false)\n\tif c != nil {\n\t\tprintln(\"context\")\n\t}\n}\n",
			want: []string{`ui.Checkbox(v, "Done").Key("done").Disabled(false)`, "c := ui.Current()", "if c != nil {"},
		},
		{
			// Polling is left as it was, with what to do instead.
			name: "polling",
			src: "package app\n\nimport \"github.com/egoist/mygo/ui\"\n\ntype app struct{ checked *ui.Signal[bool] }\n\n" +
				"func (a *app) view(c *ui.Context) {\n\tif ui.Checkbox(c, a.checked, \"Field\").Changed() {\n\t\ta.save()\n\t}\n}\n\nfunc (a *app) save() {}\n",
			want:  []string{`if ui.Checkbox(a.checked, "Field").Changed() {`, "a.save()"},
			notes: []string{"Changed() is gone"},
		},
		{
			// 1.0 code: a scroll state, shaping in attributes, and a With
			// of another type are left as they are, with no TODO.
			name: "1.0 scroll state",
			src: "package app\n\nimport \"github.com/egoist/mygo/ui\"\n\ntype view struct{ scroll *ui.ScrollState }\n\n" +
				"func newView() *view {\n\tv := &view{scroll: ui.NewScrollState()}\n\tui.ScrollView().TrackScroll(v.scroll)\n\treturn v\n}\n",
		},
		{
			// A file half migrated: a function still takes the context,
			// but its scroll state is made with 1.0's ui.NewScrollState,
			// which the old ui did not have.
			name: "1.0 scroll state beside a context",
			src: "package app\n\nimport \"github.com/egoist/mygo/ui\"\n\ntype view struct{ scroll *ui.ScrollState }\n\n" +
				"func newView() *view { return &view{scroll: ui.NewScrollState()} }\n\n" +
				"func (v *view) body(c *ui.Context) {\n\tui.ScrollView().TrackScroll(v.scroll)\n}\n",
			want: []string{"func (v *view) body() {", "ui.ScrollView().TrackScroll(v.scroll)"},
			not:  []string{"TODO"},
		},
		{
			name: "0.11 scroll state",
			src: "package app\n\nimport \"github.com/egoist/mygo/ui\"\n\ntype view struct{ scroll ui.ScrollState }\n\n" +
				"func (v *view) body(c *ui.Context) {\n\tui.ScrollView(c).TrackScroll(&v.scroll)\n}\n",
			want:  []string{"func (v *view) body() {"},
			notes: []string{"ui.NewScrollState()"},
		},
		{
			name: "1.0 shaping",
			src: "package app\n\nimport (\n\ts \"github.com/egoist/mygo/style\"\n\t\"github.com/egoist/mygo/ui\"\n)\n\n" +
				"func font() s.Attr { return s.Of(s.FontSize(14)) }\n\n" +
				"func shape(spans []ui.Span) int {\n\treturn len(ui.ShapeRichTextWith(spans, font(), ui.TextShape{}).Runes)\n}\n",
		},
		{
			// 1.0 code keeps a layout in a field, with no TODO.
			name: "1.0 text layout",
			src: "package app\n\nimport (\n\ts \"github.com/egoist/mygo/style\"\n\t\"github.com/egoist/mygo/ui\"\n)\n\n" +
				"type label struct{ layout *ui.TextLayout }\n\n" +
				"func (l *label) shape() { l.layout = ui.ShapeText(\"hi\", s.FontSize(14), 0) }\n",
			not: []string{"TODO"},
		},
		{
			name: "0.11 text layout",
			src: "package app\n\nimport \"github.com/egoist/mygo/ui\"\n\ntype label struct{ layout *ui.TextLayout }\n\n" +
				"func (l *label) body(c *ui.Context) { ui.Text(c, \"hi\") }\n",
			want:  []string{"func (l *label) body() {"},
			notes: []string{"Caret and CaretAt return (x, y, h)"},
		},
		{
			name: "a With of another type",
			src: "package app\n\nimport \"github.com/egoist/mygo/ui\"\n\ntype Modifiers uint8\n\n" +
				"type chord struct{ mods Modifiers }\n\n" +
				"func normalize(m Modifiers, c chord) Modifiers {\n\tvar out Modifiers\n\tif ui.Cmd == ui.Super {\n\t\tout = out.With(1)\n\t\tout = m.With(2)\n\t\tout = c.mods.With(3)\n\t}\n\treturn out\n}\n",
		},
		{
			// 1.0 code: what an element's reader returns is not the
			// element (Rect's Contains), and a field named as an element's
			// field of another struct holds something else.
			name: "1.0 element readers and fields",
			src: "package app\n\nimport \"github.com/egoist/mygo/ui\"\n\ntype values struct{ edge *ui.Signal[float32] }\n\n" +
				"type app struct {\n\tinput, edge ui.Element\n\tsh          values\n}\n\n" +
				"func (a *app) on(p ui.Point) bool {\n\tvar st ui.Element\n\treturn a.input.Bounds().Contains(p) || st.Bounds().Contains(p) || a.sh.edge.Get() > 0\n}\n",
		},
		{
			// 1.0 code: the parts of a base whose name goes on after
			// Base, as ui.SelectBaseOpen, have the methods of its parts.
			name: "1.0 bases named past Base",
			src: "package app\n\nimport \"github.com/egoist/mygo/ui\"\n\n" +
				"func open(value *ui.Signal[string], shown *ui.Signal[bool]) ui.Element {\n\tsel := ui.SelectBaseOpen(value, shown)\n\tsel.Popup(func(panel ui.Element) {\n\t\tsel.Item(\"a\").Label(\"A\")\n\t})\n\treturn sel.Trigger\n}\n\n" +
				"func multi(values *ui.Signal[[]string]) ui.Element {\n\tsel := ui.SelectBaseMultiple(values)\n\tsel.Popup(func(panel ui.Element) {\n\t\tsel.Item(\"a\").Label(\"A\")\n\t})\n\treturn sel.Trigger\n}\n",
		},
		{
			// 1.0 code: a pointer given a function that takes one, as
			// ui.Animate its transition, and an element's reader kept in a
			// variable read with Get, are as they should be, with no TODO.
			name: "1.0 pointers and readers",
			src: "package app\n\nimport (\n\t\"github.com/egoist/mygo/style\"\n\t\"github.com/egoist/mygo/ui\"\n)\n\n" +
				"var fade ui.Transition\n\ntype app struct {\n\tbuf    ui.TextBuffer\n\tlevels ui.MeterLevels\n}\n\n" +
				"func (a *app) view() {\n\tui.Box().Style(ui.Animate(&fade), style.Enter(style.Opacity(0)))\n\tui.TextInputBuffer(&a.buf)\n\tui.Meter(0.5, 0, 1, &a.levels)\n" +
				"\tname := ui.Text(\"x\")\n\tcut, moving := name.Truncated(), name.Transitioning()\n\tvar shown = name.Truncated()\n" +
				"\tui.Text(func() string {\n\t\tif cut.Get() || moving.Get() || shown.Peek() {\n\t\t\treturn \"…\"\n\t\t}\n\t\treturn \"\"\n\t})\n}\n",
		},
		{
			// Calls of ui's generic functions with their type arguments
			// written out, one or several, are left as they are.
			name: "explicit type arguments",
			src: "package app\n\nimport (\n\t\"context\"\n\n\t\"github.com/egoist/mygo/ui\"\n)\n\n" +
				"func load(ctx context.Context, q string) ([]string, error) { return nil, nil }\n\n" +
				"func view(c *ui.Context, q *ui.Signal[string]) {\n\tn := ui.NewMemo[int](func() int { return len(q.Get()) })\n" +
				"\tres := ui.NewAsync[string, []string](q.Get, load)\n\tui.Text(c, \"x\")\n\t_, _ = n, res\n}\n",
			want: []string{"func view(q *ui.Signal[string]) {", "ui.NewMemo[int](func() int", "res := ui.NewAsync[string, []string](q.Get, load)", `ui.Text("x")`},
			not:  []string{"TODO"},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := File("app.go", []byte(tc.src))
			if err != nil {
				t.Fatal(err)
			}
			if len(tc.want) == 0 && (got.Changed || string(got.Source) != tc.src || len(got.Notes) != 0) {
				t.Fatalf("changed:\n%s\n%q", got.Source, got.Notes)
			}
			for _, want := range tc.want {
				if !strings.Contains(string(got.Source), want) {
					t.Errorf("missing %s in:\n%s", want, got.Source)
				}
			}
			for _, not := range tc.not {
				if strings.Contains(string(got.Source), not) {
					t.Errorf("%s in:\n%s", not, got.Source)
				}
			}
			notes := strings.Join(got.Notes, "\n")
			for _, want := range tc.notes {
				if !strings.Contains(notes, want) {
					t.Errorf("missing note %q in:\n%s", want, notes)
				}
			}
			again, err := File("app.go", got.Source)
			if err != nil || again.Changed || strings.Join(again.Notes, "\n") != notes {
				t.Errorf("a second migration changed it (%v):\n%s\n%q", err, again.Source, again.Notes)
			}
		})
	}
	// A function of another file that took the context loses it at its
	// calls in this one.
	got, err := Files(map[string][]byte{
		"a.go": []byte("package app\n\nimport \"github.com/egoist/mygo/ui\"\n\nfunc header(c *ui.Context, title string) ui.Element { return ui.Text(c, title).Bold() }\n"),
		"b.go": []byte("package app\n\nimport \"github.com/egoist/mygo/ui\"\n\nfunc view(c *ui.Context) { header(c, \"x\").Padding(4) }\n"),
	})
	if err != nil {
		t.Fatal(err)
	}
	if b := string(got["b.go"].Source); !strings.Contains(b, `func view() { header("x").Style(s.Padding(4)) }`) {
		t.Errorf("b.go:\n%s", b)
	}
	if a := string(got["a.go"].Source); !strings.Contains(a, "func header(title string) ui.Element {") {
		t.Errorf("a.go:\n%s", a)
	}

	// Its calls lose the context whatever gives it, as in 1.0's code,
	// where it is ui.Current()'s: a call left with it would not build.
	// A method of another type, taking other arguments, keeps its own.
	files := map[string][]byte{
		"a.go": []byte("package app\n\nimport \"github.com/egoist/mygo/ui\"\n\ntype app struct{}\n\n" +
			"func (a *app) shellIn(c *ui.Context) string { return c.Theme().Name }\n\nfunc header(c *ui.Context, title string) {}\n"),
		"b.go": []byte("package app\n\nimport \"github.com/egoist/mygo/ui\"\n\ntype other struct{}\n\nfunc (other) header(v any) {}\n\n" +
			"func (a *app) view() {\n\tc := ui.Current()\n\tui.Text(func() string { return a.shellIn(c) })\n\theader(ui.Current(), \"x\")\n\theader(c, \"y\")\n\tother{}.header(c)\n}\n\n" +
			"func (a *app) bar() {\n\tc := ui.Current()\n\theader(c, \"z\")\n}\n\n" +
			"func (a *app) kept(run func(func())) {\n\tvar c *ui.Context\n\trun(func() { c = ui.Current() })\n\theader(c, \"w\")\n}\n\n" +
			// Declared with var, and in the cases of a switch and a select.
			"func (a *app) declared() {\n\tvar c = ui.Current()\n\theader(c, \"v\")\n}\n\n" +
			"func (a *app) cases(x int, ch chan int) {\n\tswitch x {\n\tcase 1:\n\t\tc := ui.Current()\n\t\theader(c, \"s\")\n\t}\n" +
			"\tselect {\n\tcase <-ch:\n\t\tc := ui.Current()\n\t\theader(c, \"t\")\n\t}\n}\n"),
	}
	got, err = Files(files)
	if err != nil {
		t.Fatal(err)
	}
	b := string(got["b.go"].Source)
	for _, want := range []string{"return a.shellIn() })", `header("x")`, `header("y")`, "other{}.header(c)", "func (a *app) bar() {\n\theader(\"z\")\n}",
		"\trun(func() {})\n\t// TODO(mygo 1.0): header reads ui.Current() itself in 1.0"} {
		if !strings.Contains(b, want) {
			t.Errorf("b.go has no %q:\n%s", want, b)
		}
	}
	if strings.Count(b, "TODO") != 1 || strings.Contains(b, "var c") || strings.Count(b, "c := ui.Current()") != 1 {
		t.Errorf("b.go wants one TODO, at the call given a context taken elsewhere, and no c left:\n%s", b)
	}
	if a := string(got["a.go"].Source); !strings.Contains(a, "func (a *app) shellIn() string {") {
		t.Errorf("a.go:\n%s", a)
	}
	files["a.go"], files["b.go"] = got["a.go"].Source, got["b.go"].Source
	if again, err := Files(files); err != nil || again["a.go"].Changed || again["b.go"].Changed {
		t.Errorf("a second migration changed them (%v):\n%s\n%s", err, again["a.go"].Source, again["b.go"].Source)
	}

	// A field named as an element's of another struct, in a file of the
	// package that does not import ui, holds something else: what is
	// called on it is its own.
	files = map[string][]byte{
		"a.go": []byte("package app\n\nimport \"github.com/egoist/mygo/ui\"\n\ntype row struct{ el ui.Element }\n\n" +
			"func version(d doc) uint64 { return d.el.Changes().Get() }\n"),
		"doc.go": []byte("package app\n\nimport \"example.com/page\"\n\ntype doc struct{ el *page.Element }\n"),
	}
	got, err = Files(files)
	if err != nil {
		t.Fatal(err)
	}
	for name, src := range files {
		if r := got[name]; r.Changed || string(r.Source) != string(src) || len(r.Notes) != 0 {
			t.Errorf("%s changed:\n%s\n%q", name, r.Source, r.Notes)
		}
	}
}

// TestNotesOnceUIGone lists the TODOs of a file the migration left
// without ui's import again on a second run.
func TestNotesOnceUIGone(t *testing.T) {
	src := map[string][]byte{
		"a.go": []byte("package app\n\nimport \"github.com/egoist/mygo/ui\"\n\nfunc btn(c *ui.Context, label string) ui.Element { return ui.Button(c, label) }\n"),
		"b.go": []byte("package app\n\nimport \"github.com/egoist/mygo/ui\"\n\nfunc row(c *ui.Context, k string) {\n\tbtn(c.Key(k), \"x\")\n}\n"),
	}
	first, err := Files(src)
	if err != nil {
		t.Fatal(err)
	}
	b := first["b.go"]
	if strings.Contains(string(b.Source), "mygo/ui") || len(b.Notes) == 0 {
		t.Fatalf("b.go should lose ui's import and keep a TODO (%q):\n%s", b.Notes, b.Source)
	}
	again, err := Files(map[string][]byte{"a.go": first["a.go"].Source, "b.go": b.Source})
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(again["b.go"].Notes, "\n"); got != strings.Join(b.Notes, "\n") {
		t.Errorf("notes the second time: %q, want %q", again["b.go"].Notes, b.Notes)
	}
}

// TestFlowOverState points only at the if, for and switch whose way may
// change while the view lives: over state (a pointer, a receiver's
// field, a package's variable, a local made of those, ui's queries), not
// over a plain parameter, a constant or a literal.
func TestFlowOverState(t *testing.T) {
	src := []byte(`package p

import (
	"strings"

	"github.com/egoist/mygo/ui"
)

const wide = true

var shown = true

type app struct{ open bool }

func row(c *ui.Context, name string, done bool, n int, tags []string, open *bool) {
	if done {
		ui.Text(c, "done")
	}
	if n > 2 && wide {
		ui.Text(c, "many")
	}
	if strings.HasPrefix(name, "a") {
		ui.Text(c, "a")
	}
	for _, t := range tags {
		ui.Text(c, t)
	}
	for i := 0; i < n; i++ {
		ui.Text(c, "x")
	}
	upper := strings.ToUpper(name)
	switch upper {
	case "A":
		ui.Text(c, "A")
	}
	if *open {
		ui.Text(c, "open")
	}
	if shown {
		ui.Text(c, "shown")
	}
}

func (a *app) view(c *ui.Context) {
	open := a.open
	if open {
		ui.Text(c, "panel")
	}
	if a.open {
		ui.Text(c, "panel")
	}
}
`)
	got, err := File("p.go", src)
	if err != nil {
		t.Fatal(err)
	}
	var flagged []string
	for _, n := range got.Notes {
		if strings.Contains(n, "runs once, as the view is made") {
			flagged = append(flagged, strings.SplitN(n, ":", 2)[0])
		}
	}
	// *open, shown, and a.open twice, at their lines once migrated.
	if want := []string{"36", "40", "48", "52"}; strings.Join(flagged, " ") != strings.Join(want, " ") {
		t.Errorf("flagged lines %v, want %v:\n%s", flagged, want, got.Source)
	}
}

func TestMigrateFixes(t *testing.T) {
	src := []byte(`package p

import "github.com/egoist/mygo/ui"

func view(c *ui.Context, q *ui.Signal[string], img *ui.Bitmap, sh ui.TextShadow, ranges []ui.TextRange) {
	t := c.Theme()
	var a ui.ScrollAlign
	_ = a
	ui.Box(c).Margin(0, 0, 0, ui.Auto).PaddingStart(8).PaddingEnd(12).MarginStart(4).MarginEnd(6)
	ui.Box(c).Background(t.Surface.Mix(t.Accent, 0.2))
	ui.Box(c).Background(ui.Color{R: 255, G: 0, B: 0, A: 255})
	ui.TextInput(c, q).Password().TextRanges(ranges)
	ui.Image(c, img).Grayscale()
	_ = ui.Perspective(800)
	_ = ui.Span{Text: "hi", Shadow: sh}
	ui.Box(c).Transition(ui.ElementTransition{AfterExits: true, Match: "card", Fly: true, ScaleContent: true})
}
`)
	got, err := File("p.go", src)
	if err != nil {
		t.Fatal(err)
	}
	out := string(got.Source)
	for _, want := range []string{
		`var a s.Alignment`,
		`s.Margin(0, 0, 0, s.AutoMargin)`,
		`s.PaddingStart(8)`,
		`s.PaddingEnd(12)`,
		`s.MarginStart(4)`,
		`s.MarginEnd(6)`,
		`t.Surface.Mix(t.Accent, 0.2)`,
		`ui.TextInput(q).Password(true).TextRanges(ranges)`,
		`ui.Image(img).Grayscale(true)`,
		`ui.Animate(&ui.Transition{`,
		`AfterExits: true`,
		`Match: "card"`,
		`Fly: true`,
		`ScaleContent: true`,
	} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q in:\n%s", want, out)
		}
	}
	for _, wrong := range []string{
		`s.Auto)`,
		`s.Palette.Surface.Mix`,
		`s.Perspective(800)`,
		`TextShadowOf`,
		`.TextRanges takes one list`,
	} {
		if strings.Contains(out, wrong) {
			t.Errorf("unexpected %q in:\n%s", wrong, out)
		}
	}
	notes := strings.Join(got.Notes, "\n")
	for _, want := range []string{
		`style.Color{…} literals are ignored`,
		`3D transforms are attributes`,
		`ui.Span.Shadow is the attribute ui.TextShadow`,
	} {
		if !strings.Contains(notes, want) {
			t.Errorf("missing note %q in:\n%s", want, notes)
		}
	}
	// Verify every note's line number matches the actual TODO line in got.Source.
	lines := strings.Split(out, "\n")
	for _, note := range got.Notes {
		parts := strings.SplitN(note, ": ", 2)
		var ln int
		for _, ch := range parts[0] {
			ln = ln*10 + int(ch-'0')
		}
		if ln < 1 || ln > len(lines) || !strings.Contains(lines[ln-1], "// TODO(mygo 1.0): "+parts[1]) {
			t.Errorf("note %q does not match line %d (%q)", note, ln, lines[ln-1])
		}
	}
}

// TestMultilineTODO checks a TODO quoting code the printer puts on
// several lines, a func literal called in place (#3169): the TODO stays
// one line comment, so the migrated file parses.
func TestMultilineTODO(t *testing.T) {
	src := []byte(`package p

import "github.com/egoist/mygo/ui"

func view(c *ui.Context) {
	ui.Box(c).MarginStart(func() float32 { return 4 }())
	ui.Box(c).MarginEnd(func() float32 { x := 2; return x * 2 }())
}
`)
	got, err := File("p.go", src)
	if err != nil {
		t.Fatal(err)
	}
	out := string(got.Source)
	if _, err := parser.ParseFile(token.NewFileSet(), "p.go", got.Source, 0); err != nil {
		t.Fatalf("migrated file does not parse: %v\n%s", err, out)
	}
	for _, want := range []string{
		"// TODO(mygo 1.0): .MarginStart(func() float32 { return 4 }()) became",
		"// TODO(mygo 1.0): .MarginEnd(func() float32 { x := 2; return x * 2 }()) became",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q in:\n%s", want, out)
		}
	}
	if len(got.Notes) != 2 {
		t.Errorf("notes = %q, want 2", got.Notes)
	}
	again, err := File("p.go", got.Source)
	if err != nil {
		t.Fatal(err)
	}
	if again.Changed {
		t.Errorf("a second migration changed it:\n%s", again.Source)
	}
}

// TestAttrHints checks that the TODO at each style method the migration
// leaves names attributes and values that packages style and ui have
// (#3002: s.InsetShadow, which style has not).
func TestAttrHints(t *testing.T) {
	// The exported names of a package, true for those that can be
	// called: functions and types.
	exported := func(dir string) map[string]bool {
		names := map[string]bool{}
		pkgs, err := parser.ParseDir(token.NewFileSet(), dir, func(fi fs.FileInfo) bool {
			return !strings.HasSuffix(fi.Name(), "_test.go")
		}, 0)
		if err != nil {
			t.Fatal(err)
		}
		for _, p := range pkgs {
			for _, f := range p.Files {
				for name, obj := range f.Scope.Objects {
					if ast.IsExported(name) {
						names[name] = names[name] || obj.Kind == ast.Fun || obj.Kind == ast.Typ
					}
				}
			}
		}
		return names
	}
	pkgs := map[string]map[string]bool{"s": exported("../../style"), "ui": exported("../../ui")}
	f, err := parser.ParseFile(token.NewFileSet(), "a.go", "package a\n\nimport \"github.com/egoist/mygo/ui\"\n", 0)
	if err != nil {
		t.Fatal(err)
	}
	m := newMigration(token.NewFileSet(), f, "ui", nil)
	name := regexp.MustCompile(`\b(s|ui)\.([A-Za-z]+)(\(?)`)
	for method := range styleMethods {
		if methodHints[method] != "" {
			continue
		}
		for n := range 6 {
			hint := m.attrHint(method, make([]ast.Expr, n))
			for _, sub := range name.FindAllStringSubmatch(hint, -1) {
				callable, ok := pkgs[sub[1]][sub[2]]
				if !ok || sub[3] != "" && !callable {
					t.Errorf("the TODO at .%s with %d arguments names %s.%s%s, which is not there: %s", method, n, sub[1], sub[2], sub[3], hint)
				}
			}
		}
	}
	if m.styleUsed || m.timeUsed {
		t.Error("a TODO's text made the file import package style or time")
	}
}

func TestMigrateRealWorldFixes(t *testing.T) {
	src := []byte(`package p

import "github.com/egoist/mygo/ui"

type section struct {
	body func(c *ui.Context)
}

func wrap(c *ui.Context, fn func(*ui.Context)) {
	defer helper(c)
	fn(c)
}

func helper(c *ui.Context) {}

func view(c *ui.Context, tab *ui.Signal[int], active *bool) {
	// 1. Two-arg .Size(w, h) becomes s.Width(w), s.Height(h), while 0-arg .Size() stays.
	box := ui.Box(c).Size(24, 32)
	_ = box.Size()

	// 2. Color locals from ui.Hex / ui.RGB are not elements, so .Alpha / .Mix get no TODO.
	fg := ui.Hex("#ffffff")
	bg := ui.RGB(10, 20, 30)
	ui.Box(c).Background(fg.Alpha(0.5).Mix(bg, 0.2))

	// 3. Control flow inside Draw / DrawOver runs on every paint, not once at build time.
	ui.Box(c).Draw(func(p *ui.Painter, r ui.Rect) {
		if *active {
			_ = p.MeasureText(0, ui.Span{Text: "hi"})
			p.Transform(ui.Rotation(45), 0, 0, func() {})
		}
	})

	// 4. SegmentedParts.Track becomes Group.
	seg := ui.SegmentedBase(c, tab, 2)
	seg.Track().Children(func() {
		seg.Segment(0).Children(func() { ui.Text(c, "A") })
	})

	// 5. MenuItem.Chosen() becomes .OnClick(func() { ... }).
	ui.Button(c, "Menu").ContextMenu(func(m *ui.Menu) {
		if m.Item("Copy").Chosen() {
			helper(c)
		}
	})

	// 6. Leftover style method hints name the actual 1.0 attributes.
	box.Center()
	box.AlignItems(ui.Center)
	box.Size(10, 20)
}
`)
	got, err := File("p.go", src)
	if err != nil {
		t.Fatal(err)
	}
	out := string(got.Source)
	for _, want := range []string{
		`body func()`,
		`func wrap(fn func())`,
		`defer helper()`,
		`fn()`,
		`box := ui.Box().Style(s.Width(24), s.Height(32))`,
		`_ = box.Size()`,
		`seg.Group().Children(func() {`,
		`m.Item("Copy").OnClick(func() {`,
		`put s.Align(s.Center), s.Justify(s.Center)`,
		`put s.Align(…)`,
		`put s.Width(…), s.Height(…)`,
		`MeasureText is gone: lay the text out with ui.ShapeText`,
	} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q in:\n%s", want, out)
		}
	}
	for _, wrong := range []string{
		`.Alpha is not in 1.0`,
		`.Mix is not in 1.0`,
		`this if runs once`,
		`put s.Center(…)`,
		`put s.AlignItems(…)`,
		`put s.Size(…)`,
		`seg.Track()`,
		`m.Item("Copy").Chosen()`,
		`defer helper(c)`,
		`func(*ui.Context)`,
	} {
		if strings.Contains(out, wrong) {
			t.Errorf("unexpected %q in:\n%s", wrong, out)
		}
	}
	// Idempotent: a second pass makes no further changes.
	again, err := File("p.go", got.Source)
	if err != nil {
		t.Fatal(err)
	}
	if again.Changed {
		t.Errorf("second pass changed output:\n%s", again.Source)
	}
}

// TestModuleFiles checks cross-package component lookup with a relative
// module root, a package main file in the same directory, multi-param
// generics, and a component that keeps two context parameters.
func TestModuleFiles(t *testing.T) {
	sources := map[string][]byte{
		"mod/widgets/a.go": []byte(`package widgets

import "github.com/egoist/mygo/ui"

func Muted(c *ui.Context, text string) ui.Element { return ui.Text(c, text) }
func Pair[A, B any](c *ui.Context, a A, b B) ui.Element { return ui.Box(c) }
func Two(c, d *ui.Context) ui.Element { return ui.Box(c) }
`),
		"mod/widgets/z_gen.go": []byte(`//go:build ignore

package main

import "github.com/egoist/mygo/ui"

func main() { _ = ui.Box(nil) }
`),
		"mod/app/view.go": []byte(`package app

import (
	w "example.com/app/widgets"
	"github.com/egoist/mygo/ui"
)

func view(c *ui.Context) {
	w.Muted(c, "Offline").FontSize(12)
	w.Pair[int, string](c.Key("p"), 1, "a").Fill()
	w.Two(c.Key("two"), c).Fill()
}
`),
	}
	results, err := ModuleFiles(sources, "mod", "example.com/app")
	if err != nil {
		t.Fatal(err)
	}
	got := string(results["mod/app/view.go"].Source)
	for _, want := range []string{
		`w.Muted("Offline").Style(s.FontSize(12))`,
		`w.Pair[int, string](1, "a").Key("p").Style(s.Width(s.Fill), s.Height(s.Fill))`,
		`w.Two(c.Key("two")).Style(s.Width(s.Fill), s.Height(s.Fill))`,
	} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in:\n%s", want, got)
		}
	}
	// Empty root with non-empty module falls back cleanly without error.
	if _, err := ModuleFiles(sources, "", "example.com/app"); err != nil {
		t.Fatalf("empty root: %v", err)
	}
}
