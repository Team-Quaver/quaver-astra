package ui

import (
	"image"
	"image/color"
	"slices"
	"testing"
	"time"

	"github.com/egoist/mygo/internal/scene"
	"github.com/egoist/mygo/style"
)

// lin100 goes over 100 ms at one speed.
var lin100 = Animation{Duration: 100 * time.Millisecond, Ease: Linear}

// paintedGlyphs returns how many glyphs the last frame painted, and how
// many of them were partly transparent.
func paintedGlyphs(tt *Tester) (all, faded int) {
	s := tt.scene()
	for _, op := range s.Ops {
		if op.Kind != scene.OpGlyphs {
			continue
		}
		for _, g := range s.Glyphs[op.Start:op.End] {
			all++
			if a := g.Color.A; a > 20 && a < 235 || op.Opacity > 0.05 && op.Opacity < 0.95 {
				faded++
			}
		}
	}
	return all, faded
}

// clips returns how many clips the last frame pushed.
func clips(tt *Tester) int {
	n := 0
	for _, op := range tt.scene().Ops {
		if op.Kind == scene.OpPushClip {
			n++
		}
	}
	return n
}

// rest draws frames until nothing moves.
func rest(tt *Tester) {
	for range 1000 {
		if !tt.Animating() {
			return
		}
		tt.Frame()
	}
}

func TestNumericContentTransition(t *testing.T) {
	value := NewSignal("120")
	tt := NewTester(func() {
		Text(value).Style(style.FontSize(30)).ContentTransition(ContentTransition{Numeric: true, Animation: lin100})
	}, 200, 60)
	base := clips(tt)
	if all, faded := paintedGlyphs(tt); all != 3 || faded != 0 {
		t.Fatalf("at rest, %d glyphs, %d faded", all, faded)
	}
	value.Set("130")
	tt.Frame()
	// The 1 and the 0 stay; the 2 goes as the 3 comes, in the text's box.
	if n := clips(tt) - base; n != 1 {
		t.Errorf("rolling, %d clips", n)
	}
	if all, faded := paintedGlyphs(tt); faded != 2 || all != 4 {
		t.Errorf("rolling, %d of %d glyphs faded", faded, all)
	}
	if !tt.Animating() || !tt.FrameRequested() {
		t.Error("rolling, it asks for no frames")
	}
	settle(tt)
	if all, faded := paintedGlyphs(tt); clips(tt) != base || faded != 0 || all != 3 {
		t.Errorf("over, %d glyphs, %d faded, %d clips", all, faded, clips(tt)-base)
	}
	// With less motion, the number fades.
	tt.SetReduceMotion(true)
	value.Set("131")
	tt.Frame()
	if all, faded := paintedGlyphs(tt); clips(tt) != base || faded != all || all != 6 {
		t.Errorf("with less motion, %d glyphs, %d faded, %d clips", all, faded, clips(tt)-base)
	}
}

func TestContentTransitionFades(t *testing.T) {
	value := NewSignal("hello")
	tt := NewTester(func() {
		Text(value).ContentTransition(ContentTransition{Animation: lin100})
	}, 200, 60)
	value.Set("world")
	tt.Advance(34 * time.Millisecond)
	if all, faded := paintedGlyphs(tt); faded != all || all != 10 {
		t.Errorf("fading, %d glyphs, %d faded", all, faded)
	}
	settle(tt)
	// Animations disabled, it changes at once.
	tt.e.instant = true
	value.Set("again")
	tt.Frame()
	if all, faded := paintedGlyphs(tt); faded != 0 || all != 5 || tt.Animating() {
		t.Errorf("without animations, %d glyphs, %d faded", all, faded)
	}
}

var (
	squareSVG = MustParseSVG([]byte(`<svg viewBox="0 0 10 10"><rect width="10" height="10"/></svg>`))
	circleSVG = MustParseSVG([]byte(`<svg viewBox="0 0 10 10"><circle cx="5" cy="5" r="5"/></svg>`))
	wideSVG   = MustParseSVG([]byte(`<svg viewBox="0 0 20 10"><rect width="20" height="10"/></svg>`))
)

// glyphRuns returns how many runs of glyphs the last frame painted, and
// how many of them were transformed.
func glyphRuns(tt *Tester) (n, transformed int) {
	for _, op := range tt.scene().Ops {
		if op.Kind == scene.OpGlyphs {
			n++
			if op.Transform.Set {
				transformed++
			}
		}
	}
	return n, transformed
}

func TestIconContentTransition(t *testing.T) {
	icon := NewSignal(squareSVG)
	tt := NewTester(func() {
		Icon(icon).Label("icon").Style(style.FontSize(40)).ContentTransition(ContentTransition{Animation: lin100})
	}, 100, 100)
	n0, _ := glyphRuns(tt)
	if n0 != 1 {
		t.Fatalf("the icon paints %d pictures", n0)
	}
	before := tt.Stats()
	icon.Set(circleSVG)
	tt.Advance(34 * time.Millisecond)
	// The old shrinks away as the new grows in.
	if n, scaled := glyphRuns(tt); n != 2 || scaled != 2 {
		t.Errorf("replacing, %d pictures, %d scaled", n, scaled)
	}
	settle(tt)
	if n, scaled := glyphRuns(tt); n != 1 || scaled != 0 {
		t.Errorf("replaced, %d pictures, %d scaled", n, scaled)
	}
	// The change ran the binding that gave the icon, and laid nothing out.
	if d := diff(tt.Stats(), before); d.Bindings != 1 || d.Measured != 0 {
		t.Errorf("replacing ran %d bindings and measured %d", d.Bindings, d.Measured)
	}
	// Another aspect ratio lays it out again.
	icon.Set(wideSVG)
	tt.Frame()
	if r, _ := tt.Find("icon"); r.W != 80 || r.H != 40 {
		t.Errorf("a wide icon is %v×%v", r.W, r.H)
	}
	// With less motion, they fade, unscaled.
	settle(tt)
	tt.SetReduceMotion(true)
	icon.Set(squareSVG)
	tt.Advance(34 * time.Millisecond)
	if n, scaled := glyphRuns(tt); n != 2 || scaled != 0 {
		t.Errorf("with less motion, %d pictures, %d scaled", n, scaled)
	}
}

func TestIconWithoutContentTransitionChangesAtOnce(t *testing.T) {
	icon := NewSignal(squareSVG)
	tt := NewTester(func() { Icon(func() *SVG { return icon.Get() }) }, 100, 100)
	icon.Set(circleSVG)
	tt.Frame()
	if n, _ := glyphRuns(tt); n != 1 || tt.Animating() {
		t.Errorf("an icon without a transition paints %d pictures, animating %v", n, tt.Animating())
	}
	icon.Set(nil)
	tt.Frame()
	if n, _ := glyphRuns(tt); n != 0 {
		t.Errorf("no icon paints %d pictures", n)
	}
}

// solidBitmap returns a bitmap w×h of c.
func solidBitmap(w, h int, c color.RGBA) *Bitmap {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for i := 0; i < len(img.Pix); i += 4 {
		img.Pix[i], img.Pix[i+1], img.Pix[i+2], img.Pix[i+3] = c.R, c.G, c.B, c.A
	}
	return NewBitmap(img)
}

// images returns the opacities of the pictures the last frame painted.
func images(tt *Tester) []float32 {
	var out []float32
	for _, op := range tt.scene().Ops {
		if op.Kind == scene.OpImage {
			o := op.Opacity
			if o == 0 {
				o = 1
			}
			out = append(out, o)
		}
	}
	return out
}

func TestImageContentTransition(t *testing.T) {
	red, blue := solidBitmap(20, 10, color.RGBA{255, 0, 0, 255}), solidBitmap(40, 10, color.RGBA{0, 0, 255, 255})
	src := NewSignal[ImageSource](red)
	tt := NewTester(func() {
		Image(src).Label("photo").ContentTransition(ContentTransition{Animation: lin100})
	}, 200, 100)
	if r, _ := tt.Find("photo"); r.W != 20 || r.H != 10 {
		t.Fatalf("the image is %v×%v, not its picture's size", r.W, r.H)
	}
	src.Set(blue)
	tt.Advance(34 * time.Millisecond)
	// The old fades out as the new fades in, the element at the new size.
	if o := images(tt); len(o) != 2 || o[0] < 0.2 || o[0] > 0.6 || o[1] < 0.4 || o[1] > 0.8 {
		t.Errorf("fading, the pictures paint at %v", o)
	}
	if r, _ := tt.Find("photo"); r.W != 40 {
		t.Errorf("the image is %v wide, not its new picture's width", r.W)
	}
	settle(tt)
	if o := images(tt); len(o) != 1 || o[0] != 1 {
		t.Errorf("at rest, the pictures paint at %v", o)
	}
	// Sized by its style, it shows a picture going to none fade out.
	src.Set(red)
	sized := NewTester(func() {
		Image(src).Label("photo").Style(style.Width(40), style.Height(40)).ContentTransition(ContentTransition{Animation: lin100})
	}, 200, 100)
	src.Set(nil)
	sized.Advance(34 * time.Millisecond)
	if o := images(sized); len(o) != 1 || o[0] > 0.8 {
		t.Errorf("going, the picture paints at %v", o)
	}
	if r, _ := sized.Find("photo"); r.W != 40 {
		t.Errorf("going, the image is %v wide", r.W)
	}
	rest(sized)
	if o := images(sized); len(o) != 0 {
		t.Errorf("gone, %d pictures paint", len(o))
	}
}

// A Bitmap.Update paints the images showing the bitmap, whichever way
// they were given it, once each.
func TestImageFollowsItsBitmap(t *testing.T) {
	bm := solidBitmap(10, 10, color.RGBA{255, 0, 0, 255})
	src := NewSignal[ImageSource](bm)
	NewTester(func() { Image(src) }, 100, 100)
	src.Set(solidBitmap(10, 10, color.RGBA{0, 255, 0, 255}))
	src.Set(bm)
	if len(bm.views) != 1 {
		t.Errorf("the bitmap has %d views", len(bm.views))
	}
}

// TestContentTransitionAcrossFontFlush cross-fades a text while another's
// font size changes a little each frame, until the text system lets go of
// its fonts mid-fade: the text fading out, laid out before, still paints
// with its fonts (#982).
func TestContentTransitionAcrossFontFlush(t *testing.T) {
	frame := NewSignal(0)
	tt := NewTester(func() {
		words := [...]string{"Saved", "Saving"}
		Column().Children(func() {
			Text(func() string { return words[(frame.Get()/6)%2] }).ContentTransition(ContentTransition{})
			Text("Title").Style(style.Dynamic(func() style.Attr { return style.FontSize(12 + float32(frame.Get())*0.01) }))
		})
	}, 400, 200)
	gen := tt.e.text.Generation()
	flushed, fadedAfter := 0, 0
	for f := 1; flushed == 0 || f < flushed+12; f++ {
		if f > 1000 {
			t.Fatal("the text system never let go of its fonts")
		}
		frame.Set(f)
		tt.Frame()
		if flushed == 0 && tt.e.text.Generation() != gen {
			flushed = f
		}
		if _, faded := paintedGlyphs(tt); flushed > 0 && faded > 0 {
			fadedAfter++
		}
	}
	if fadedAfter == 0 {
		t.Error("no text faded after the text system let go of its fonts")
	}
}

func TestContentTransitionOnOtherElementsDoesNothing(t *testing.T) {
	tt := NewTester(func() {
		Box().Label("box").ContentTransition(ContentTransition{Morph: true})
	}, 100, 100)
	if x := tt.e.ext[tt.find("box")]; x != nil && x.more.content != nil {
		t.Error("a box took a content transition")
	}
	if tt.e.motion != nil {
		t.Error("a box's content transition linked the motion engine")
	}
}

// A text changing value under a content transition, faded, rolled or
// morphed, paints its selection over its TextBackground and under its
// glyphs, as at rest.
func TestContentTransitionSelectionPaintOrder(t *testing.T) {
	for _, kind := range []string{"fade", "numeric", "morph"} {
		tr := ContentTransition{Numeric: kind == "numeric", Morph: kind == "morph", Animation: lin100}
		value := NewSignal("120")
		highlight, background := style.RGB(255, 200, 0), style.RGB(80, 80, 80)
		tt := NewTester(func() {
			Column().Selectable().Style(style.SelectionColor(highlight)).Children(func() {
				Text(value).Style(style.TextBackground(background)).ContentTransition(tr)
			})
		}, 200, 100)
		value.Set("130")
		tt.Frame()
		// Some 70 ms of the 100 in, with the drag's frame.
		tt.Advance(20 * time.Millisecond)
		selectBetween(t, tt, "130", 0, "130", 3)
		if _, faded := paintedGlyphs(tt); faded < 2 {
			t.Errorf("%s: the transition stopped drawing faded glyphs", kind)
		}
		ops := tt.scene().Ops
		backgroundAt, selections := -1, 0
		for i, op := range ops {
			if op.Kind == scene.OpFill && op.Color == sceneColor(background) {
				backgroundAt = i
			}
			if op.Kind != scene.OpFill || op.Color != sceneColor(highlight) {
				continue
			}
			selections++
			if backgroundAt < 0 || backgroundAt >= i {
				t.Errorf("%s: the selection precedes the text background", kind)
			}
			if !slices.ContainsFunc(ops[i+1:], func(o scene.Op) bool { return o.Kind == scene.OpGlyphs }) {
				t.Errorf("%s: the selection is not below its glyphs", kind)
			}
		}
		if selections == 0 {
			t.Errorf("%s: the transition lost the selection", kind)
		}
	}
}
