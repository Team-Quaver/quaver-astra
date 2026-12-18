package ui

import (
	"image"
	"math"
	"testing"

	"github.com/egoist/mygo/style"
)

// turnedPara makes blurPara's paragraph with its first run, of black
// letters labeled run, styled by attrs.
func turnedPara(words string, attrs ...style.Attr) func() {
	return blurPara(func() Element {
		return Text(words).Style(append([]style.Attr{style.TextColor(style.RGB(0, 0, 0))}, attrs...)...).Label("run")
	})
}

// inkBox returns the box of the dark pixels of img in r, empty for none.
func inkBox(img *image.RGBA, r Rect) Rect {
	r = r.Intersect(Rect{0, 0, float32(img.Bounds().Dx()), float32(img.Bounds().Dy())})
	x0, y0, x1, y1 := math.MaxInt, math.MaxInt, -1, -1
	for y := int(r.Y); y < int(r.Y+r.H); y++ {
		for x := int(r.X); x < int(r.X+r.W); x++ {
			if img.RGBAAt(x, y).R < 128 {
				x0, y0, x1, y1 = min(x0, x), min(y0, y), max(x1, x), max(y1, y)
			}
		}
	}
	if x1 < 0 {
		return Rect{}
	}
	return Rect{float32(x0), float32(y0), float32(x1 - x0 + 1), float32(y1 - y0 + 1)}
}

// rowInk returns how many dark pixels img has on row y within r.
func rowInk(img *image.RGBA, r Rect, y int) int {
	n := 0
	for x := int(r.X); x < int(r.X+r.W); x++ {
		if img.RGBAAt(x, y).R < 128 {
			n++
		}
	}
	return n
}

// sameBeside fails t unless img and want have the same pixels around
// the paragraph's last run, which no pose or blur of the first touches.
func sameBeside(t *testing.T, tt *Tester, img, want *image.RGBA) {
	t.Helper()
	other := runBoxes(t, tt, "para", 2)[0]
	for y := int(other.Y - 10); y < int(other.Y+other.H+10); y++ {
		for x := int(other.X - 4); x < int(other.X+other.W+10); x++ {
			if a, b := img.RGBAAt(x, y), want.RGBAAt(x, y); a != b {
				t.Fatalf("beside the turned run, (%d, %d) is %v, %v unposed", x, y, a, b)
			}
		}
	}
}

// centroid returns the middle of the darkness of img in r.
func centroid(img *image.RGBA, r Rect) (x, y float64) {
	var sum float64
	for py := int(r.Y); py < int(r.Y+r.H); py++ {
		for px := int(r.X); px < int(r.X+r.W); px++ {
			d := 1 - float64(img.RGBAAt(px, py).R)/255
			x += d * (float64(px) + 0.5)
			y += d * (float64(py) + 0.5)
			sum += d
		}
	}
	return x / sum, y / sum
}

// A run turned 60 degrees about its horizontal axis, without
// perspective, shows its words half as tall, as wide and about the
// middle of their box, as an element turned so does: the lines and the
// words beside it as they were, the pointer finding it where it shows.
func TestRichTextRunTurnedInDepth(t *testing.T) {
	clicks := 0
	turned := func() Element {
		return Text("███").Style(style.TextColor(style.RGB(0, 0, 0)), style.Pose(style.Transform{RotateX: 60})).
			Label("run").OnClick(func() { clicks++ })
	}
	tt := NewTester(blurPara(turned), 400, 120)
	plain := NewTester(turnedPara("███"), 400, 120)
	words := runBoxes(t, tt, "para", 0)[0]
	if was := runBoxes(t, plain, "para", 0)[0]; words != was {
		t.Fatalf("turned, the run's words are laid out at %v, at %v unposed", words, was)
	}
	img, flat := tt.Image(), plain.Image()
	area := around(words, 18)
	got, was := inkBox(img, area), inkBox(flat, area)
	if math.Abs(float64(got.H-was.H/2)) > 2 || math.Abs(float64(got.W-was.W)) > 1 {
		t.Errorf("turned 60 degrees, the words show within %v, within %v unposed", got, was)
	}
	// About the middle of their box: what is below it, half as far.
	mid, wasMid, boxMid := got.Y+got.H/2, was.Y+was.H/2, words.Y+words.H/2
	if want := boxMid + (wasMid-boxMid)/2; math.Abs(float64(mid-want)) > 1 {
		t.Errorf("turned about the middle of their box, at %v, the words' middle is at %v, at %v unposed", boxMid, mid, wasMid)
	}
	sameBeside(t, tt, img, flat)
	// Above and below what shows, where the layout put the words, the
	// pointer finds none: the run takes the pointer in the box of its
	// words, turned as they are (half as tall about its middle), as an
	// element does in its box, whatever room the font's glyphs fill in it.
	top, bottom := words.Y+words.H/4, words.Y+words.H*3/4
	for _, y := range []float32{top - 2, bottom + 2} {
		tt.ClickAt(Point{words.X + words.W/2, y})
		if clicks != 0 {
			t.Fatalf("the turned run took a click at %v, outside where its box %v shows, from %v to %v", y, words, top, bottom)
		}
	}
	tt.ClickAt(Point{words.X + words.W/2, got.Y + got.H/2})
	if clicks != 1 {
		t.Errorf("the turned run took %d clicks at %v, the middle of its words %v showing", clicks, got.Y+got.H/2, got)
	}
}

// Seen in perspective, a run turned about its horizontal axis is wider
// where it comes nearer, at its bottom, than where it goes away, at its
// top; without perspective, as wide at both.
func TestRichTextRunPerspective(t *testing.T) {
	plain := NewTester(turnedPara("███"), 400, 120)
	words := runBoxes(t, plain, "para", 0)[0]
	area := around(words, 18)
	widths := func(tt *Tester) (top, bottom int) {
		img := tt.Image()
		b := inkBox(img, area)
		return rowInk(img, area, int(b.Y)+1), rowInk(img, area, int(b.Y+b.H)-2)
	}
	flat := NewTester(turnedPara("███", style.Pose(style.Transform{RotateX: 60})), 400, 120)
	deep := NewTester(turnedPara("███", style.Pose(style.Transform{RotateX: 60, Perspective: 100})), 400, 120)
	if top, bottom := widths(flat); top != bottom {
		t.Errorf("without perspective, the turned run is %d pixels wide at its top, %d at its bottom", top, bottom)
	}
	if top, bottom := widths(deep); bottom < top+20 {
		t.Errorf("in perspective, the turned run is %d pixels wide at its top, %d at its bottom", top, bottom)
	}
	if inkBox(deep.Image(), area) == inkBox(flat.Image(), area) {
		t.Error("the perspective changed nothing of the turned run")
	}
	sameBeside(t, deep, deep.Image(), plain.Image())
}

// A run turned 180 degrees about its vertical axis shows its words
// mirrored in their box, unless it hides its back (s.BackfaceHidden):
// then nothing of it shows, takes the pointer or is read where it is,
// as an element's back.
func TestRichTextRunTurnedOver(t *testing.T) {
	plain := NewTester(turnedPara("L"), 400, 120)
	over := NewTester(turnedPara("L", style.Pose(style.Transform{RotateY: 180})), 400, 120)
	words := runBoxes(t, plain, "para", 0)[0]
	px, py := centroid(plain.Image(), words)
	ox, oy := centroid(over.Image(), words)
	mirror := float64(2*words.X+words.W) - px
	if math.Abs(px-mirror) < 3 {
		t.Fatalf("the L's darkness is in the middle of its box, at %.2f", px)
	}
	if math.Abs(ox-mirror) > 0.25 || math.Abs(oy-py) > 0.25 {
		t.Errorf("turned over, the L's darkness is at (%.2f, %.2f), mirrored (%.2f, %.2f)", ox, oy, mirror, py)
	}
	sameBeside(t, over, over.Image(), plain.Image())

	clicks := 0
	hidden := NewTester(blurPara(func() Element {
		return Text("L").Style(style.TextColor(style.RGB(0, 0, 0)), style.Pose(style.Transform{RotateY: 180}), style.BackfaceHidden(true)).
			Label("run").OnClick(func() { clicks++ })
	}), 400, 120)
	if d := darkness(hidden.Image(), around(words, 6)); d != 0 {
		t.Errorf("its back hidden and turned, the run darkens %.1f pixels' worth", d)
	}
	hidden.ClickAt(Point{words.X + words.W/2, words.Y + words.H/2})
	if clicks != 0 {
		t.Error("its back hidden and turned, the run took a click")
	}
	if a, ok := hidden.AccessNamed("run"); !ok || a.Bounds.W != 0 || a.Bounds.H != 0 || !a.Offscreen {
		t.Errorf("its back hidden and turned, assistive technology finds the run within %v (%v)", a.Bounds, ok)
	}
	sameBeside(t, hidden, hidden.Image(), plain.Image())
}

// A run's 3D pose follows the signal it is bound to: none, then turned,
// then none again, its words as at first.
func TestRichTextRunTurnFollowsSignal(t *testing.T) {
	pose := NewSignal(style.Transform{})
	tt := NewTester(turnedPara("███", style.Pose(pose)), 400, 120)
	words := runBoxes(t, tt, "para", 0)[0]
	area := around(words, 18)
	first := image.NewRGBA(tt.Image().Rect)
	copy(first.Pix, tt.Image().Pix)
	was := inkBox(first, area)
	pose.Set(style.Transform{RotateX: 60, Perspective: 200})
	tt.Frame()
	if got := inkBox(tt.Image(), area); got.H > was.H*3/5 || got.H < was.H/3 {
		t.Errorf("turned 60 degrees, the run shows within %v, within %v unposed", got, was)
	}
	pose.Set(style.Transform{})
	tt.Frame()
	img := tt.Image()
	for y := int(area.Y); y < int(area.Y+area.H); y++ {
		for x := int(area.X); x < int(area.X+area.W); x++ {
			if a, b := img.RGBAAt(x, y), first.RGBAAt(x, y); a != b {
				t.Fatalf("turned back, (%d, %d) is %v, %v at first", x, y, a, b)
			}
		}
	}
	if runBoxes(t, tt, "para", 0)[0] != words {
		t.Error("the run's pose moved its words in the lines")
	}
}

// A run turned in 3D and blurred blurs its words where its pose shows
// them: as dark in all as turned and crisp, spread past what shows.
func TestRichTextRunBlurTurned(t *testing.T) {
	pose := style.Pose(style.Transform{RotateX: 60, Perspective: 200})
	tt := NewTester(blurPara(func() Element {
		return Text("███").Style(style.TextColor(style.RGB(0, 0, 0)), pose).Blur(4.0)
	}), 400, 200)
	crisp := NewTester(turnedPara("███", pose), 400, 200)
	words := runBoxes(t, tt, "para", 0)[0]
	img, sharp := tt.Image(), crisp.Image()
	shown := inkBox(sharp, around(words, 18))
	if got, was := grays(img, around(shown, 6)), grays(sharp, around(shown, 6)); got < 4*was || got < 300 {
		t.Errorf("around the turned run, %d gray pixels, %d unblurred", got, was)
	}
	if got, was := darkness(img, around(shown, 14)), darkness(sharp, around(shown, 14)); was == 0 || got < was*0.95 || got > was*1.05 {
		t.Errorf("the turned run darkens %.0f pixels' worth, %.0f unblurred", got, was)
	}
	sameBeside(t, tt, img, NewTester(turnedPara("███"), 400, 200).Image())
}
