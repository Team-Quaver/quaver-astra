package shader_test

import (
	"bytes"
	"fmt"
	"image"
	"image/png"
	"strings"
	"testing"

	"github.com/egoist/mygo/internal/scene"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/shader"
)

// A shader fills its rectangle, rounded, with what it computes from its
// uniforms, a position in DIPs and a bitmap; the window shows it.
func TestDraw(t *testing.T) {
	s := shader.MustCompile(`package main

var Color vec4
var Split float

func Fragment(dst vec4, pos vec2) vec4 {
	if pos.x < Split {
		return Color
	}
	return image0At(vec2(0))
}
`)
	red := ui.NewBitmap(solid(2, 2, 255, 0, 0))
	view := func() {
		ui.Box().Style(style.Width(style.Fill), style.Height(style.Fill)).Draw(func(p *ui.Painter, r ui.Rect) {
			s.Draw(p, ui.Rect{X: 10, Y: 10, W: 100, H: 40}, shader.Options{
				Uniforms: map[string]any{"Color": []float32{0, 0, 1, 1}, "Split": 50, "Unknown": 1},
				Images:   [4]*ui.Bitmap{red},
				Radius:   8,
			})
		})
	}
	tt := ui.NewTester(view, 200, 100)
	tt.SetScale(2)
	img := tt.Image()
	at := func(x, y int) [4]uint8 {
		o := img.PixOffset(x, y)
		return [4]uint8(img.Pix[o : o+4])
	}
	if got := at(2*30, 2*30); got != [4]uint8{0, 0, 255, 255} {
		t.Errorf("left of Split: %v, want blue", got)
	}
	if got := at(2*90, 2*30); got != [4]uint8{255, 0, 0, 255} {
		t.Errorf("right of Split: %v, want the bitmap's red", got)
	}
	if got := at(2*10+1, 2*10+1); got != at(2, 2) {
		t.Errorf("the rounded corner shows %v, want the background", got)
	}
}

// TestDrawReleasedBitmap: a shader reads a bitmap whose pixels were
// released (ReleasePixels) as it read them before.
func TestDrawReleasedBitmap(t *testing.T) {
	s := shader.MustCompile("package main\n\nfunc Fragment(dst vec4, pos vec2) vec4 {\n\treturn image0At(vec2(0))\n}\n")
	var buf bytes.Buffer
	if err := png.Encode(&buf, solid(2, 2, 255, 0, 0)); err != nil {
		t.Fatal(err)
	}
	red, err := ui.DecodeBitmap(buf.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	red.ReleasePixels()
	tt := ui.NewTester(func() {
		ui.Box().Style(style.Width(style.Fill), style.Height(style.Fill)).Draw(func(p *ui.Painter, r ui.Rect) {
			s.Draw(p, ui.Rect{W: 40, H: 40}, shader.Options{Images: [4]*ui.Bitmap{red}})
		})
	}, 50, 50)
	img := tt.Image()
	if o := img.PixOffset(20, 20); [4]uint8(img.Pix[o:o+4]) != [4]uint8{255, 0, 0, 255} {
		t.Errorf("a released bitmap reads %v, want red", img.Pix[o:o+4])
	}
}

// Compile reports where a shader is wrong; Draw panics on a uniform set to
// a value of no number.
func TestErrors(t *testing.T) {
	_, err := shader.Compile("package main\n\nfunc Fragment(dst vec4, pos vec2) vec4 {\n\treturn 1 + true\n}\n")
	if err == nil || !strings.Contains(err.Error(), "4:") {
		t.Errorf("error %v, want one at line 4", err)
	}
	if _, err := shader.Compile("package main\n"); err == nil {
		t.Error("a shader without Fragment compiled")
	}
	s := shader.MustCompile("package main\n\nvar X float\n\nfunc Fragment(dst vec4, pos vec2) vec4 {\n\treturn vec4(X)\n}\n")
	defer func() {
		if recover() == nil {
			t.Error("a uniform set to a string drew")
		}
	}()
	tt := ui.NewTester(func() {
		ui.Box().Style(style.Width(style.Fill), style.Height(style.Fill)).Draw(func(p *ui.Painter, r ui.Rect) {
			s.Draw(p, r, shader.Options{Uniforms: map[string]any{"X": "1"}})
		})
	}, 50, 50)
	tt.Frame()
}

func solid(w, h int, r, g, b uint8) *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for i := 0; i < len(img.Pix); i += 4 {
		img.Pix[i], img.Pix[i+1], img.Pix[i+2], img.Pix[i+3] = r, g, b, 255
	}
	return img
}

// FillPath, StrokePath and Text paint shapes with a shader in place of a
// color, its positions across the shape's box; the rest of the window
// keeps its own pixels.
func TestFill(t *testing.T) {
	s := shader.MustCompile(`package main

func Fragment(dst vec4, pos vec2) vec4 {
	if pos.x < rectSize().x/2 {
		return vec4(1, 0, 0, 1)
	}
	return vec4(0, 0, 1, 1)
}
`)
	var circle ui.Path
	circle.Circle(50, 50, 40)
	var line ui.Path
	line.MoveTo(110, 20).LineTo(190, 20)
	var textW float32
	view := func() {
		ui.Box().Style(style.Width(style.Fill), style.Height(style.Fill), style.Background(style.RGB(255, 255, 255))).Draw(func(p *ui.Painter, r ui.Rect) {
			s.FillPath(p, &circle, shader.Options{})
			s.StrokePath(p, &line, 8, shader.Options{})
			s.Text(p, 110, 50, "MMMM", 24, shader.Options{})
			textW = p.ShapeText("MMMM", style.FontSize(24), 0).Width
		})
	}
	tt := ui.NewTester(view, 200, 100)
	img := tt.Image()
	at := func(x, y int) [4]uint8 {
		o := img.PixOffset(x, y)
		return [4]uint8(img.Pix[o : o+4])
	}
	red, blue, white := [4]uint8{255, 0, 0, 255}, [4]uint8{0, 0, 255, 255}, [4]uint8{255, 255, 255, 255}
	for _, c := range []struct {
		name string
		x, y int
		want [4]uint8
	}{
		{"the circle's left", 30, 50, red},
		{"the circle's right", 70, 50, blue},
		{"outside the circle", 15, 15, white},
		{"the stroke's left", 120, 20, red},
		{"the stroke's right", 180, 20, blue},
		{"above the stroke", 150, 12, white},
	} {
		if got := at(c.x, c.y); got != c.want {
			t.Errorf("%s: %v, want %v", c.name, got, c.want)
		}
	}
	// The text's ink: reddish on the left of its box, bluish on the right.
	var left, right [3]int
	mid := 110 + int(textW/2)
	for y := 50; y < 85; y++ {
		for x := 110; x < 110+int(textW) && x < 200; x++ {
			p := at(x, y)
			if p == white {
				continue
			}
			if p[1] > p[0] || p[1] > p[2] {
				t.Fatalf("text at (%d, %d) is %v, not the shader's colors", x, y, p)
			}
			if x < mid-2 {
				left[0] += int(p[0]) - int(p[2])
			} else if x > mid+2 {
				right[0] += int(p[2]) - int(p[0])
			}
		}
	}
	if left[0] <= 0 || right[0] <= 0 {
		t.Errorf("text not filled across its box: left %d, right %d", left[0], right[0])
	}
}

var _ ui.ElementEffect = shader.Effect{}

// Effects draw an element from its content: a ColorEffect changes its
// colors, a DistortionEffect moves its pixels, transparent beyond what
// renders, and a LayerEffect reads it anywhere; the window around the
// element keeps its own pixels.
func TestEffects(t *testing.T) {
	invert := shader.MustCompile(`package main

func ColorEffect(pos vec2, color vec4) vec4 {
	return vec4(color.a-color.rgb, color.a)
}
`)
	shift := shader.MustCompile(`package main

var By float

func DistortionEffect(pos vec2) vec2 {
	return pos - vec2(By, 0)
}
`)
	mirror := shader.MustCompile(`package main

func LayerEffect(pos vec2) vec4 {
	return layerAt(vec2(rectSize().x-pos.x, pos.y))
}
`)
	// A box red on its left half and green on its right.
	halves := func(fx shader.Effect) {
		ui.Row().Style(style.Width(80), style.Height(40)).Effect(fx).Children(func() {
			ui.Box().Style(style.Width(40), style.Height(40), style.Background(style.RGB(255, 0, 0)))
			ui.Box().Style(style.Width(40), style.Height(40), style.Background(style.RGB(0, 255, 0)))
		})
	}
	view := func() {
		ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill), style.Background(style.RGB(255, 255, 255)), style.Gap(10), style.Padding(10)).Children(func() {
			halves(invert.Effect(shader.Options{}))
			halves(shift.Effect(shader.Options{Uniforms: map[string]any{"By": 20}, MaxSampleOffset: ui.Point{X: 20}}))
			halves(mirror.Effect(shader.Options{}))
		})
	}
	tt := ui.NewTester(view, 200, 200)
	img := tt.Image()
	at := func(x, y int) [4]uint8 {
		o := img.PixOffset(x, y)
		return [4]uint8(img.Pix[o : o+4])
	}
	red, green, white := [4]uint8{255, 0, 0, 255}, [4]uint8{0, 255, 0, 255}, [4]uint8{255, 255, 255, 255}
	cyan, magenta := [4]uint8{0, 255, 255, 255}, [4]uint8{255, 0, 255, 255}
	for _, c := range []struct {
		name string
		x, y int
		want [4]uint8
	}{
		{"inverted left", 20, 30, cyan},
		{"inverted right", 70, 30, magenta},
		{"beside the inverted box", 120, 30, white},
		{"shifted: transparent where nothing moved in", 15, 80, white},
		{"shifted: red moved right", 45, 80, red},
		{"shifted: green", 75, 80, green},
		{"mirrored left", 20, 130, green},
		{"mirrored right", 70, 130, red},
	} {
		if got := at(c.x, c.y); got != c.want {
			t.Errorf("%s: %v, want %v", c.name, got, c.want)
		}
	}
}

// An effect draws a transformed element as transformed: its content in
// the element's own space, the effect over its box.
func TestEffectTransformed(t *testing.T) {
	invert := shader.MustCompile(`package main

func ColorEffect(pos vec2, color vec4) vec4 {
	return vec4(color.a-color.rgb, color.a)
}
`)
	view := func() {
		ui.Box().Style(style.Width(style.Fill), style.Height(style.Fill), style.Background(style.RGB(255, 255, 255)), style.Padding(50)).Children(func() {
			ui.Box().Style(style.Width(100), style.Height(20), style.Background(style.RGB(255, 0, 0)), style.Scale(1), style.Rotate(90)).
				Effect(invert.Effect(shader.Options{}))
		})
	}
	img := ui.NewTester(view, 200, 200).Image()
	at := func(x, y int) [4]uint8 {
		o := img.PixOffset(x, y)
		return [4]uint8(img.Pix[o : o+4])
	}
	// Rotated about its center (100, 60): upright, 20 wide, 100 tall.
	if got := at(100, 25); got != [4]uint8{0, 255, 255, 255} {
		t.Errorf("inside the rotated box: %v, want cyan", got)
	}
	if got := at(140, 60); got != [4]uint8{255, 255, 255, 255} {
		t.Errorf("where the box was before rotating: %v, want white", got)
	}
}

// A shader has one entry point, of a kind that decides how it draws; an
// effect's leaves image3 to its content.
func TestKinds(t *testing.T) {
	for _, c := range []struct{ src, want string }{
		{"package main\nfunc Fragment() vec4 { return vec4(1) }\nfunc LayerEffect(pos vec2) vec4 { return vec4(1) }\n", "one entry point"},
		{"package main\nfunc LayerEffect(pos vec2) vec4 { return image3At(pos) }\n", "image3 is its content"},
	} {
		if _, err := shader.Compile(c.src); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("Compile(%q) = %v, want an error with %q", c.src, err, c.want)
		}
	}
	effect := shader.MustCompile("package main\nfunc LayerEffect(pos vec2) vec4 { return layerAt(pos) }\n")
	fill := shader.MustCompile("package main\nfunc Fragment() vec4 { return vec4(1) }\n")
	mustPanic := func(name string, fn func()) {
		t.Helper()
		defer func() {
			if recover() == nil {
				t.Errorf("%s did not panic", name)
			}
		}()
		fn()
	}
	mustPanic("Effect of a Fragment shader", func() { fill.Effect(shader.Options{}) })
	view := func() {
		ui.Box().Style(style.Width(style.Fill), style.Height(style.Fill)).Draw(func(p *ui.Painter, r ui.Rect) {
			mustPanic("Draw of an effect's shader", func() { effect.Draw(p, r, shader.Options{}) })
		})
	}
	ui.NewTester(view, 10, 10).Image()
}

// Values set uniforms by variables looked up once, which the map's names
// then override; setters check the variable's type and shader.
func TestValues(t *testing.T) {
	s := shader.MustCompile(`package main

var Left vec4
var Right vec4
var Split float
var Flip bool
var Steps [2]int

func Fragment(dst vec4, pos vec2) vec4 {
	x := pos.x
	if Flip {
		x = rectSize().x - x
	}
	if x < Split + float(Steps[0]+Steps[1]) {
		return Left
	}
	return Right
}
`)
	left, right, split, flip, steps := s.Uniform("Left"), s.Uniform("Right"), s.Uniform("Split"), s.Uniform("Flip"), s.Uniform("Steps")
	v := s.NewValues().Color(left, style.RGB(255, 0, 0)).Vec4(right, 0, 0, 1, 1).Float(split, 20).Ints(steps, 5, 5).Bool(flip, false)
	var allocs float64
	view := func() {
		ui.Box().Style(style.Width(style.Fill), style.Height(style.Fill), style.Background(style.RGB(255, 255, 255))).Draw(func(p *ui.Painter, r ui.Rect) {
			s.Draw(p, ui.Rect{X: 0, Y: 0, W: 100, H: 20}, shader.Options{Values: v})
			s.Draw(p, ui.Rect{X: 0, Y: 30, W: 100, H: 20}, shader.Options{Values: v, Uniforms: map[string]any{"Flip": true}})
			// AllocsPerRun counts every goroutine's allocations: those
			// compiling this test's shaders and earlier tests' for the
			// GPU, and writing their code to the disk cache, would count
			// as the draws' whenever they ran in between, as they do when
			// a busy machine takes the CPU from this goroutine.
			shader.WaitPrecompiles()
			allocs = testing.AllocsPerRun(50, func() { s.Draw(p, ui.Rect{X: 0, Y: 60, W: 100, H: 20}, shader.Options{Values: v}) })
		})
	}
	img := ui.NewTester(view, 100, 80).Image()
	at := func(x, y int) [4]uint8 {
		o := img.PixOffset(x, y)
		return [4]uint8(img.Pix[o : o+4])
	}
	red, blue := [4]uint8{255, 0, 0, 255}, [4]uint8{0, 0, 255, 255}
	for _, c := range []struct {
		name string
		x, y int
		want [4]uint8
	}{
		{"left of the split", 25, 10, red},
		{"right of the split", 35, 10, blue},
		{"flipped by the map", 25, 40, blue},
		{"flipped, far right", 75, 40, red},
	} {
		if got := at(c.x, c.y); got != c.want {
			t.Errorf("%s: %v, want %v", c.name, got, c.want)
		}
	}
	if allocs != 0 {
		t.Errorf("Draw with Values allocates %v times", allocs)
	}

	mustPanic := func(name, want string, fn func()) {
		t.Helper()
		defer func() {
			r := recover()
			if r == nil || !strings.Contains(fmt.Sprint(r), want) {
				t.Errorf("%s: panicked with %v, want %q", name, r, want)
			}
		}()
		fn()
	}
	other := shader.MustCompile("package main\nvar Split float\nfunc Fragment() vec4 { return vec4(Split) }\n")
	mustPanic("unknown variable", "no uniform variable Nope", func() { s.Uniform("Nope") })
	mustPanic("bridge variable", "no uniform variable", func() { s.Uniform("__scale") })
	mustPanic("wrong type", "not a float", func() { v.Float(right, 1) })
	mustPanic("too many", "5 numbers", func() { v.Floats(right, 1, 2, 3, 4, 5) })
	mustPanic("other shader", "not a uniform variable of the values' shader", func() { v.Float(other.Uniform("Split"), 1) })
}

// A shader reads what the window drew behind it, blurred as asked, from
// Draw and from an element's effect.
func TestBackdrop(t *testing.T) {
	invert := shader.MustCompile(`package main

func Fragment(dst vec4, pos vec2) vec4 {
	b := backdropAt(pos)
	return vec4(b.a-b.rgb, b.a)
}
`)
	tint := shader.MustCompile(`package main

func ColorEffect(pos vec2, color vec4) vec4 {
	b := backdropSample(pos)
	return mix(b, color, color.a*0.5)
}
`)
	view := func() {
		ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
			ui.Row().Style(style.Height(50)).Children(func() {
				ui.Box().Style(style.Width(50), style.Height(style.Fill), style.Background(style.RGB(255, 0, 0)))
				ui.Box().Style(style.Width(50), style.Height(style.Fill), style.Background(style.RGB(0, 0, 255))).Draw(func(p *ui.Painter, r ui.Rect) {
					// Over the red to the left too.
					invert.Draw(p, ui.Rect{X: r.X - 25, Y: r.Y + 10, W: 50, H: 30}, shader.Options{})
				})
			})
			ui.Box().Style(style.Height(50), style.Background(style.RGB(0, 255, 0))).Children(func() {
				ui.Box().Style(style.Width(40), style.Height(40), style.Background(style.RGB(255, 255, 255))).Effect(tint.Effect(shader.Options{BackdropBlur: 2}))
			})
		})
	}
	img := ui.NewTester(view, 100, 100).Image()
	at := func(x, y int) [4]uint8 {
		o := img.PixOffset(x, y)
		return [4]uint8(img.Pix[o : o+4])
	}
	if got := at(35, 25); got != [4]uint8{0, 255, 255, 255} {
		t.Errorf("the inverted red: %v, want cyan", got)
	}
	if got := at(65, 25); got != [4]uint8{255, 255, 0, 255} {
		t.Errorf("the inverted blue: %v, want yellow", got)
	}
	if got := at(10, 25); got != [4]uint8{255, 0, 0, 255} {
		t.Errorf("beside the shader: %v, want red", got)
	}
	// White over green, half and half: light green.
	if got := at(20, 70); got[0] < 100 || got[0] > 160 || got[1] != 255 || got[2] < 100 || got[2] > 160 {
		t.Errorf("the effect over the green: %v, want white mixed half into green", got)
	}
	defer func() {
		if r := recover(); r == nil || !strings.Contains(fmt.Sprint(r), "not shapes") {
			t.Errorf("Fill of a shader reading its backdrop: %v, want a panic", r)
		}
	}()
	ui.NewTester(func() {
		ui.Box().Style(style.Width(style.Fill), style.Height(style.Fill)).Draw(func(p *ui.Painter, r ui.Rect) {
			var path ui.Path
			invert.FillPath(p, path.Circle(5, 5, 4), shader.Options{})
		})
	}, 10, 10).Image()
}

// A uniform of an element's effect changing, set through Values and
// Repaint, paints the effect again from the content it rendered: no
// binding runs, nothing lays out, and the content does not render again.
// Also when its text is the first to take the color atlas, which its
// glyphs size as they paint: an emoji, or any glyph where text takes
// subpixels (ClearType).
func TestEffectUniformBudget(t *testing.T) {
	for _, s := range []string{"content", "content \U0001F600"} {
		t.Run(s, func(t *testing.T) { testEffectUniformBudget(t, s) })
	}
}

func testEffectUniformBudget(t *testing.T, content string) {
	tint := shader.MustCompile(`package main

var Amount float

func ColorEffect(pos vec2, color vec4) vec4 {
	return vec4(color.rgb*Amount, color.a)
}
`)
	amount := tint.Uniform("Amount")
	v := tint.NewValues().Float(amount, 1)
	var fx ui.Element
	tt := ui.NewTester(func() {
		fx = ui.Column().Style(style.Width(80), style.Height(40), style.Background(style.RGB(255, 255, 255))).
			Effect(tint.Effect(shader.Options{Values: v})).Children(func() {
			ui.Box().Style(style.Width(20), style.Height(10), style.Background(style.RGB(255, 0, 0)))
			ui.Text(content)
		})
	}, 100, 60)
	if got := tt.Image().RGBAAt(10, 5); got.R < 250 || got.G > 5 {
		t.Fatalf("the red box shows %v", got)
	}
	before := tt.Stats()
	v.Float(amount, 0.5)
	fx.Repaint()
	tt.Frame()
	s := tt.Stats()
	if d := s.Bindings - before.Bindings; d != 0 {
		t.Errorf("a uniform ran %d bindings", d)
	}
	if d := s.Measured - before.Measured + s.Arranged - before.Arranged; d != 0 {
		t.Errorf("a uniform laid out %d nodes", d)
	}
	// The element and the root; its children are not painted again.
	if d := s.Painted - before.Painted; d > 2 {
		t.Errorf("a uniform painted %d nodes, want the element's effect and the root", d)
	}
	if got := tt.Image().RGBAAt(10, 5); got.R < 120 || got.R > 135 {
		t.Errorf("at half: the red box shows %v", got)
	}
}

// What a shader drew in an element that did not change is copied into the
// next frame with its effect, as a sibling changes.
func TestDrawCopied(t *testing.T) {
	green := shader.MustCompile("package main\n\nfunc Fragment(dst vec4, pos vec2) vec4 {\n\treturn vec4(0, 1, 0, 1)\n}\n")
	label := ui.NewSignal("a")
	tt := ui.NewTester(func() {
		ui.Column().Children(func() {
			ui.Box().Style(style.Width(40), style.Height(20)).Draw(func(p *ui.Painter, r ui.Rect) {
				green.Draw(p, r, shader.Options{})
			})
			ui.Text(label)
		})
	}, 60, 60)
	for _, s := range []string{"b", "c"} {
		before := tt.Stats().Reused
		label.Set(s)
		tt.Frame()
		if tt.Stats().Reused == before {
			t.Fatal("nothing copied")
		}
		if got := tt.Image().RGBAAt(20, 10); got.G < 250 || got.R > 5 {
			t.Fatalf("after %q: the shader's box shows %v", s, got)
		}
	}
}

// A shader drawing into a canvas makes the input of another, as the passes
// of an effect do: the first computes a gradient into a small canvas, the
// second reads it, sampled, across the window.
func TestPassesThroughCanvas(t *testing.T) {
	first := shader.MustCompile(`package main

func Fragment(dst vec4, pos vec2) vec4 {
	return vec4(pos.x/rectSize().x, 0, 0, 1)
}
`)
	second := shader.MustCompile(`package main

func Fragment(dst vec4, pos vec2) vec4 {
	c := image0Sample(pos/rectSize()*image0Size())
	return vec4(c.r, 0, 1-c.r, 1)
}
`)
	field := ui.NewCanvas(8, 1)
	view := func() {
		ui.Box().Style(style.Width(style.Fill), style.Height(style.Fill)).Draw(func(p *ui.Painter, r ui.Rect) {
			field.Draw(p, func(cp *ui.Painter) {
				first.Draw(cp, ui.Rect{W: 8, H: 1}, shader.Options{})
			})
			second.Draw(p, r, shader.Options{Images: [4]*ui.Bitmap{field.Bitmap()}})
		})
	}
	img := ui.NewTester(view, 160, 20).Image()
	left, right := img.RGBAAt(4, 10), img.RGBAAt(155, 10)
	if left.R > 40 || left.B < 215 || right.R < 215 || right.B > 40 {
		t.Errorf("the second pass shows %v at the left and %v at the right, want blue to red", left, right)
	}
	mid := img.RGBAAt(80, 10)
	if mid.R < 90 || mid.R > 165 {
		t.Errorf("halfway, the second pass shows %v", mid)
	}
}

// TestEffectBackdropInPaddedLayer checks that Painter.EffectBackdrop clamps
// its backdrop bounds to Scene.Drawn inside padded effect layers (whose
// backing canvases round up to 64-pixel steps) for both sharp and blurred
// backdrops along right and bottom edges, while leaving unpadded layers
// unchanged.
func TestEffectBackdropInPaddedLayer(t *testing.T) {
	id := shader.MustCompile(`package main

func ColorEffect(pos vec2, color vec4) vec4 {
	return color
}
`)
	sampleAt := func(dx, dy int) *shader.Shader {
		return shader.MustCompile(fmt.Sprintf(`package main

func Fragment(dst vec4, pos vec2) vec4 {
	b := backdropSample(pos + vec2(%d, %d))
	return vec4(b.rgb, 1)
}
`, dx, dy))
	}
	rightSh := sampleAt(4, 0)
	bottomSh := sampleAt(0, 4)
	cornerSh := sampleAt(4, 4)

	cases := []struct {
		name             string
		layerW, layerH   int
		canvasW, canvasH int
		drawn            image.Point
		box              ui.Rect
		blur             float32
		sh               *shader.Shader
		sampleX, sampleY int
		wantW, wantH     int
	}{
		{
			name:   "padded-right-sharp",
			layerW: 100, layerH: 50,
			canvasW: 128, canvasH: 64,
			drawn:   image.Pt(100, 50),
			box:     ui.Rect{X: 70, Y: 10, W: 30, H: 30},
			blur:    0,
			sh:      rightSh,
			sampleX: 98, sampleY: 25,
			wantW: 31, wantH: 32,
		},
		{
			name:   "padded-right-blur",
			layerW: 100, layerH: 50,
			canvasW: 128, canvasH: 64,
			drawn:   image.Pt(100, 50),
			box:     ui.Rect{X: 70, Y: 10, W: 30, H: 30},
			blur:    6,
			sh:      rightSh,
			sampleX: 98, sampleY: 25,
			wantW: 25, wantH: 25,
		},
		{
			name:   "padded-bottom-sharp",
			layerW: 100, layerH: 50,
			canvasW: 128, canvasH: 64,
			drawn:   image.Pt(100, 50),
			box:     ui.Rect{X: 10, Y: 20, W: 30, H: 30},
			blur:    0,
			sh:      bottomSh,
			sampleX: 25, sampleY: 48,
			wantW: 32, wantH: 31,
		},
		{
			name:   "padded-bottom-blur",
			layerW: 100, layerH: 50,
			canvasW: 128, canvasH: 64,
			drawn:   image.Pt(100, 50),
			box:     ui.Rect{X: 10, Y: 20, W: 30, H: 30},
			blur:    6,
			sh:      bottomSh,
			sampleX: 25, sampleY: 48,
			wantW: 30, wantH: 25,
		},
		{
			name:   "unpadded-control-sharp",
			layerW: 128, layerH: 64,
			canvasW: 128, canvasH: 64,
			drawn:   image.Point{},
			box:     ui.Rect{X: 98, Y: 34, W: 30, H: 30},
			blur:    0,
			sh:      cornerSh,
			sampleX: 126, sampleY: 62,
			wantW: 31, wantH: 31,
		},
		{
			name:   "unpadded-control-blur",
			layerW: 128, layerH: 64,
			canvasW: 128, canvasH: 64,
			drawn:   image.Point{},
			box:     ui.Rect{X: 98, Y: 34, W: 30, H: 30},
			blur:    6,
			sh:      cornerSh,
			sampleX: 126, sampleY: 62,
			wantW: 25, wantH: 25,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var gotBk ui.EffectBackdrop
			view := func() {
				ui.Column().Style(style.Align(style.Start)).Children(func() {
					ui.Box().Effect(id.Effect(shader.Options{})).Style(
						style.Width(float32(tc.layerW)),
						style.Height(float32(tc.layerH)),
						style.Background(style.RGB(20, 180, 60)),
					).Children(func() {
						ui.Box().Style(
							style.Position(style.Absolute),
							style.Left(tc.box.X),
							style.Top(tc.box.Y),
							style.Width(tc.box.W),
							style.Height(tc.box.H),
						).Draw(func(p *ui.Painter, r ui.Rect) {
							gotBk = p.EffectBackdrop(r, tc.blur*p.Scale(), ui.Point{})
							tc.sh.Draw(p, r, shader.Options{BackdropBlur: tc.blur})
						})
					})
				})
			}
			tt := ui.NewTester(view, float32(tc.layerW+20), float32(tc.layerH+20))
			t.Cleanup(tt.Close)
			img := tt.Image()

			wantScene := &scene.Scene{Width: tc.canvasW, Height: tc.canvasH, Drawn: tc.drawn}
			wantBk := wantScene.BackdropOf(scene.Rect{X: tc.box.X, Y: tc.box.Y, W: tc.box.W, H: tc.box.H}, tc.blur, tc.canvasW, tc.canvasH)
			wantW, wantH := wantBk.Size()
			if wantW != tc.wantW || wantH != tc.wantH {
				t.Fatalf("expected BackdropOf size = %dx%d, table says %dx%d", wantW, wantH, tc.wantW, tc.wantH)
			}
			wantOrigin := [2]float32{float32(wantBk.Area.Min.X), float32(wantBk.Area.Min.Y)}
			if gotBk.W != wantW || gotBk.H != wantH || gotBk.Origin != wantOrigin || gotBk.Down != float32(wantBk.Down) {
				t.Errorf("EffectBackdrop = %dx%d origin=%v down=%v, want %dx%d origin=%v down=%v (clamped to Scene.Drawn=%v)",
					gotBk.W, gotBk.H, gotBk.Origin, gotBk.Down,
					wantW, wantH, wantOrigin, float32(wantBk.Down), tc.drawn)
			}
			got := img.RGBAAt(tc.sampleX, tc.sampleY)
			if got.R > 30 || got.G < 170 || got.B < 50 || got.B > 70 || got.A < 250 {
				t.Errorf("edge backdropSample at (%d,%d) = %v, want clamped opaque green backdrop", tc.sampleX, tc.sampleY, got)
			}
		})
	}
}
