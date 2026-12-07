package uimigrate

import (
	"os"
	"os/exec"
	"path/filepath"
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
	for _, line := range strings.Split(string(mod), "\n") {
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
	}{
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

