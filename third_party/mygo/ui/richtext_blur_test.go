package ui

import (
	"image"
	"testing"

	"github.com/egoist/mygo/style"
)

// blurPara makes a paragraph labeled para over white, of black full
// blocks: run, then a gap, then a run that blurs nothing.
func blurPara(run func() Element) func() {
	return func() {
		Column().Style(style.Background(style.RGB(255, 255, 255)), style.Padding(20), style.Align(style.Start)).Children(func() {
			RichText(func() {
				run()
				Text("    ")
				Text("███")
			}).Label("para").Style(style.FontSize(40), style.TextColor(style.RGB(0, 0, 0)))
		})
	}
}

// grays counts the pixels of img in r neither white nor black, as a
// blur leaves around what it blurs and a crisp edge only along it.
func grays(img *image.RGBA, r Rect) int {
	n := 0
	for y := int(r.Y); y < int(r.Y+r.H); y++ {
		for x := int(r.X); x < int(r.X+r.W); x++ {
			if v := img.RGBAAt(x, y).R; v > 8 && v < 247 {
				n++
			}
		}
	}
	return n
}

// darkness sums how much the pixels of img in r darken white, in
// pixels' worth.
func darkness(img *image.RGBA, r Rect) float64 {
	d := 0.0
	for y := int(r.Y); y < int(r.Y+r.H); y++ {
		for x := int(r.X); x < int(r.X+r.W); x++ {
			d += 1 - float64(img.RGBAAt(x, y).R)/255
		}
	}
	return d
}

// inkTop returns the first row of img with dark pixels in r's columns.
func inkTop(t *testing.T, img *image.RGBA, r Rect) int {
	t.Helper()
	for y := 0; y < img.Bounds().Dy(); y++ {
		if darkness(img, Rect{r.X, float32(y), r.W, 1}) > 0 {
			return y
		}
	}
	t.Fatalf("no ink in the columns of %v", r)
	return 0
}

// around returns r grown by m on each side.
func around(r Rect, m float32) Rect {
	return Rect{r.X - m, r.Y - m, r.W + 2*m, r.H + 2*m}
}

// A run's Blur blurs its words alone, where the layout put them, as an
// element's does what it paints: they spread past their glyphs, while
// the run beside them stays crisp, the layout and the pointer's targets
// as they were.
func TestRichTextRunBlur(t *testing.T) {
	clicks := 0
	tt := NewTester(blurPara(func() Element {
		return Text("███").Style(style.TextColor(style.RGB(0, 0, 0))).Blur(4.0).Label("blurred").OnClick(func() { clicks++ })
	}), 400, 120)
	plain := NewTester(blurPara(func() Element {
		return Text("███").Style(style.TextColor(style.RGB(0, 0, 0))).Label("blurred").OnClick(func() { clicks++ })
	}), 400, 120)
	if a, b := runBoxes(t, tt, "para", 0), runBoxes(t, plain, "para", 0); len(a) != 1 || a[0] != b[0] {
		t.Fatalf("blurred, the run's words are at %v, at %v without", a, b)
	}
	if a, b := runBoxes(t, tt, "para", 2), runBoxes(t, plain, "para", 2); a[0] != b[0] {
		t.Fatalf("beside a blurred run, the words are at %v, at %v without", a, b)
	}
	img, crisp := tt.Image(), plain.Image()
	blurred, other := runBoxes(t, tt, "para", 0)[0], runBoxes(t, tt, "para", 2)[0]
	// Blurred, the words' edges are soft, and their darkness spreads
	// outside their glyphs, as much of it as they had.
	if got, was := grays(img, around(blurred, 6)), grays(crisp, around(blurred, 6)); got < 4*was || got < 400 {
		t.Errorf("around the blurred run, %d gray pixels, %d unblurred", got, was)
	}
	if got, was := darkness(img, around(blurred, 14)), darkness(crisp, around(blurred, 14)); got < was*0.95 || got > was*1.05 {
		t.Errorf("the blurred run darkens %.0f pixels' worth, %.0f unblurred", got, was)
	}
	// Above its glyphs, where the font puts them in their line (Windows'
	// leaves a dozen DIPs over them), the blur darkens what was white.
	top := Rect{blurred.X, float32(inkTop(t, crisp, blurred)) - 8, blurred.W, 4}
	if d := darkness(img, top); d < 1 || darkness(crisp, top) != 0 {
		t.Errorf("above the blurred run's glyphs, it darkens %.1f pixels' worth, want some", d)
	}
	// The run beside it paints as it does with nothing blurred.
	for y := int(other.Y - 10); y < int(other.Y+other.H+10); y++ {
		for x := int(other.X - 4); x < int(other.X+other.W+10); x++ {
			if a, b := img.RGBAAt(x, y), crisp.RGBAAt(x, y); a != b {
				t.Fatalf("beside the blurred run, (%d, %d) is %v, %v with nothing blurred", x, y, a, b)
			}
		}
	}
	if err := tt.Click("blurred"); err != nil || clicks != 1 {
		t.Errorf("the blurred run took %d clicks (%v)", clicks, err)
	}
}

// A run with a pose and a blur blurs its words where its pose shows
// them, and leaves nothing where the layout put them.
func TestRichTextRunBlurPosed(t *testing.T) {
	tt := NewTester(blurPara(func() Element {
		return Text("███").Style(style.Translate(30, 80)).Blur(4.0).Label("blurred")
	}), 400, 200)
	plain := NewTester(blurPara(func() Element {
		return Text("███").Style(style.Translate(30, 80)).Label("blurred")
	}), 400, 200)
	laid := runBoxes(t, tt, "para", 0)[0]
	shown := box(t, tt, "blurred")
	if shown.Y < laid.Y+75 {
		t.Fatalf("the posed run shows at %v, laid out at %v", shown, laid)
	}
	img, crisp := tt.Image(), plain.Image()
	if d := darkness(img, laid); d > 0 {
		t.Errorf("where the layout put the posed run, %.1f pixels' worth of dark", d)
	}
	if got, was := grays(img, around(shown, 6)), grays(crisp, around(shown, 6)); got < 4*was || got < 400 {
		t.Errorf("around the posed run, %d gray pixels, %d unblurred", got, was)
	}
	if got, was := darkness(img, around(shown, 14)), darkness(crisp, around(shown, 14)); was == 0 || got < was*0.95 || got > was*1.05 {
		t.Errorf("the posed run darkens %.0f pixels' worth where it shows, %.0f unblurred", got, was)
	}
}

// A run's blur follows the signal it is bound to: none, then some, then
// none again, its words crisp as at first.
func TestRichTextRunBlurFollowsSignal(t *testing.T) {
	sigma := NewSignal(0.0)
	tt := NewTester(blurPara(func() Element {
		return Text("███").Blur(sigma)
	}), 400, 120)
	words := runBoxes(t, tt, "para", 0)[0]
	at := around(words, 6)
	crisp := grays(tt.Image(), at)
	layers := tt.Stats().Layers
	sigma.Set(5)
	tt.Frame()
	if got := grays(tt.Image(), at); got < 4*crisp || got < 400 {
		t.Errorf("blurred by 5, %d gray pixels around the run, %d at 0", got, crisp)
	}
	if tt.Stats().Layers == layers {
		t.Error("blurred by 5, the run rendered no layer")
	}
	sigma.Set(0)
	tt.Frame()
	if got := grays(tt.Image(), at); got != crisp {
		t.Errorf("blurred by 0 again, %d gray pixels around the run, %d at first", got, crisp)
	}
	if runBoxes(t, tt, "para", 0)[0] != words {
		t.Error("the run's blur moved its words")
	}
}
