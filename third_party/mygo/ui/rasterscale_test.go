package ui

import (
	"fmt"
	"image"
	"math"
	"testing"
	"time"

	"github.com/egoist/mygo/internal/scene"
	"github.com/egoist/mygo/style"
)

// scaleCard is a card with text and a rule, laid out s times its size,
// as the cards of #1840: a title, a line of body text and a rule. place
// places and poses it.
func scaleCard(s float32, place func() style.Attr) Element {
	black := style.RGB(0, 0, 0)
	base := style.Of(style.Width(320*s), style.Height(120*s), style.Background(style.RGB(255, 255, 255)),
		style.BorderWidth(1*s), style.BorderColor(black), style.Radius(16*s))
	return Box().Style(style.Dynamic(func() style.Attr { return style.Of(base, place()) })).Children(func() {
		Text("Scaled text 0123").Style(style.Position(style.Absolute), style.Left(15*s), style.Top(11*s),
			style.FontSize(20*s), style.FontWeight(style.Bold), style.TextColor(black))
		Text("The quick brown fox jumps").Style(style.Position(style.Absolute), style.Left(15*s), style.Top(43*s),
			style.FontSize(14*s), style.TextColor(black))
		Box().Style(style.Position(style.Absolute), style.Left(15*s), style.Top(83*s),
			style.Width(290*s), style.Height(1*s), style.Background(black))
	})
}

// posedAt places a card absolutely at (x, y), posed by pose.
func posedAt(x, y float32, pose style.Transform) func() style.Attr {
	return func() style.Attr {
		return style.Of(style.Position(style.Absolute), style.Left(x), style.Top(y), style.Pose(pose))
	}
}

// fromCorner is a pose scaling k times from the corner.
func fromCorner(k float32) style.Transform {
	return style.Transform{Scale: k, OriginX: style.Frac(0), OriginY: style.Frac(0)}
}

// newScaleTester makes view on a light gray window w×h DIPs at scale
// pixels a DIP.
func newScaleTester(view func(), w, h, scale float32) *Tester {
	tt := NewTester(func() {
		Box().Style(style.Width(style.Fill), style.Height(style.Fill), style.Background(style.RGB(230, 230, 230))).Children(view)
	}, w, h)
	if scale != 1 {
		tt.SetScale(scale)
	}
	return tt
}

// step makes a frame, and reports whether the window asked for another.
func step(tt *Tester) (more bool) {
	tt.Frame()
	return tt.FrameRequested()
}

// textArea returns the part of m holding the text of a scaleCard 1.6 times
// its size whose corner is at (20, 20) DIPs, at scale pixels a DIP.
func textArea(m *image.RGBA, scale float32) *image.RGBA {
	px := func(v float32) int { return int(v * scale) }
	return m.SubImage(image.Rect(px(20+8), px(20+8), px(20+500), px(20+130))).(*image.RGBA)
}

// sharpness sums the squared differences of horizontally neighboring
// pixels' luminance: blurrier text has softer edges, and less of it.
func sharpness(m *image.RGBA) float64 {
	b := m.Bounds()
	lum := func(x, y int) float64 {
		i := m.PixOffset(x, y)
		return 0.2126*float64(m.Pix[i]) + 0.7152*float64(m.Pix[i+1]) + 0.0722*float64(m.Pix[i+2])
	}
	var s float64
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X + 1; x < b.Max.X; x++ {
			d := lum(x, y) - lum(x-1, y)
			s += d * d
		}
	}
	return s
}

// glyphOps returns the ops of glyphs of s.
func glyphOps(s *scene.Scene) []scene.Op {
	var ops []scene.Op
	for _, op := range s.Ops {
		if op.Kind == scene.OpGlyphs {
			ops = append(ops, op)
		}
	}
	return ops
}

// shownScale returns how many times larger than laid out el shows.
func shownScale(el Element) float32 {
	return el.Bounds().W / el.LayoutBounds().W
}

// TestScaledTextIsAsSharpAsLaidOut: text in a card posed 1.6 times larger
// rasterizes at the size it shows at, so that it is as sharp as the card
// laid out 1.6 times its size, at the window's scale 1 and 1.25, scaled
// from its corner or its center, and its glyphs lie on the frame's
// pixels, drawn without a transform.
func TestScaledTextIsAsSharpAsLaidOut(t *testing.T) {
	const k = 1.6
	for _, scale := range []float32{1, 1.25} {
		laid := newScaleTester(func() { scaleCard(k, posedAt(20, 20, style.Transform{})) }, 600, 260, scale)
		ref := sharpness(textArea(laid.Image(), scale))
		for _, centered := range []bool{false, true} {
			name := fmt.Sprintf("scale %v, centered %v", scale, centered)
			scaled := newScaleTester(func() {
				if centered {
					// Around its center, 160×60 DIPs in: where the
					// corner of the card scaled goes is a fraction of a
					// pixel away from a whole one at scale 1.25.
					scaleCard(1, posedAt(20+96, 20+36, style.Transform{Scale: k}))
				} else {
					scaleCard(1, posedAt(20, 20, fromCorner(k)))
				}
			}, 600, 260, scale)
			got := sharpness(textArea(scaled.Image(), scale))
			t.Logf("%s: sharpness %.3f of the card laid out at 1.6", name, got/ref)
			// At least as sharp. Transformed glyphs take grayscale
			// coverage, and where the system smooths text laid out on an
			// opaque background in subpixels (ClearType), the card laid
			// out measures about 10% less sharp than the scaled one.
			if got < ref*0.95 || got > ref*1.25 {
				t.Errorf("%s: sharpness %.0f, the card laid out at 1.6 %.0f: want at least 95%% of it, and not over 125%%", name, got, ref)
			}
			for _, op := range glyphOps(scaled.scene()) {
				if op.Transform.Set {
					t.Errorf("%s: glyphs drawn under %+v, want them on the frame's pixels", name, op.Transform)
				}
			}
		}
	}
}

// TestScaledTextResidual: text scaled and turned rasterizes at the
// scale, and the transform left to its glyphs only turns them; text only
// turned or moved rasterizes at the window's scale, under its transform as
// ever, and keeps nothing to watch.
func TestScaledTextResidual(t *testing.T) {
	const k = 1.6
	var txt, box Element
	turn, grow := NewSignal[float32](10), NewSignal[float32](k)
	tt := newScaleTester(func() {
		box = Box().Style(style.Dynamic(func() style.Attr {
			return style.Of(style.Position(style.Absolute), style.Left(100), style.Top(60), style.Scale(grow.Get()), style.Rotate(turn.Get()))
		})).Children(func() {
			txt = Text("Turned and scaled").Style(style.FontSize(14))
		})
	}, 400, 200, 1)
	plain := newScaleTester(func() {
		Box().Style(style.Position(style.Absolute), style.Left(100), style.Top(60)).Children(func() {
			Text("Turned and scaled").Style(style.FontSize(14))
		})
	}, 400, 200, 1)
	// Laid out at the size the transform shows it at. Glyph bitmaps are
	// padded by a few pixels that do not scale (CoreText's), so compare
	// with those rather than with k times the unscaled ones.
	big := newScaleTester(func() {
		Box().Style(style.Position(style.Absolute), style.Left(100), style.Top(60)).Children(func() {
			Text("Turned and scaled").Style(style.FontSize(14 * k))
		})
	}, 400, 200, 1)
	tallest := func(s *scene.Scene) float32 {
		var h float32
		for _, g := range s.Glyphs {
			h = max(h, g.H)
		}
		return h
	}
	hs, h1, hk := tallest(tt.scene()), tallest(plain.scene()), tallest(big.scene())
	if hs < hk-2 || hs > hk+2 {
		t.Errorf("glyphs %v pixels tall, %v laid out at %v times the size (%v unscaled): want them as tall", hs, hk, k, h1)
	}
	ops := glyphOps(tt.scene())
	if len(ops) != 1 {
		t.Fatalf("%d ops of glyphs, want 1", len(ops))
	}
	m := ops[0].Transform
	if r := transformScale(m, 0, 0); r < 0.999 || r > 1.001 {
		t.Errorf("the glyphs' transform %+v scales them by %v, want only a turn", m, r)
	}
	sc := tt.scene()
	for _, g := range sc.Glyphs {
		if m := sc.GlyphTransform(&g); m.Set {
			t.Errorf("a glyph has a transform of its own: %+v", m)
		}
	}
	for _, still := range []struct {
		what       string
		turn, grow float32
	}{
		{"turned", 10, 1},
		{"moved", 0, 1},
	} {
		turn.Set(still.turn)
		grow.Set(still.grow)
		tt.e.x(txt.node()).moreOf().scales = nil // as a text that was never scaled
		was := glyphOps(tt.scene())[0].Transform
		tt.Frame()
		id := box.node()
		xf, _ := tt.e.matrixOf(id, tt.e.absRect(id))
		xf = xf.Pixels(1)
		ops := glyphOps(tt.scene())
		if len(ops) != 1 {
			t.Fatalf("%s: %d ops of glyphs, want 1", still.what, len(ops))
		}
		if ops[0].Transform == was {
			t.Fatalf("%s: the transform did not change", still.what)
		}
		if tt.e.x(txt.node()).more.scales != nil {
			t.Errorf("%s: text not scaled keeps scales to watch", still.what)
		}
		if h := tallest(tt.scene()); h != h1 {
			t.Errorf("%s: glyphs %v pixels tall, want %v as unscaled", still.what, h, h1)
		}
		if ops[0].Transform != xf {
			t.Errorf("%s: glyphs drawn under %+v, want the text's transform %+v", still.what, ops[0].Transform, xf)
		}
	}
}

// rasterScaleOf returns at how much the window's scale the glyphs of the
// scene's first op of glyphs rasterized, from the scale k their text
// shows at, and whether they lie on the frame's pixels.
func rasterScaleOf(t *testing.T, s *scene.Scene, k float32) (q float32, screen bool) {
	t.Helper()
	ops := glyphOps(s)
	if len(ops) == 0 {
		t.Fatal("no glyphs")
	}
	if !ops[0].Transform.Set {
		return k, true
	}
	return k / transformScale(ops[0].Transform, 0, 0), false
}

// growAnimation animates a pose over 320 ms, about 20 of the Tester's
// frames of 16 ms, linearly.
var growAnimation = &Transition{Animation: Animation{Duration: 320 * time.Millisecond, Ease: Linear}}

// TestScaleAnimationRasterizesBuckets: text whose pose scales it from 1 to
// 1.6 rasterizes, while it grows, at the steps of scaleBucket, a few
// times rather than once a frame; the frame in which it stops asks for
// one more, which rasterizes it at 1.6 itself, as the text scaled so from
// the start, and then the window asks for none.
func TestScaleAnimationRasterizesBuckets(t *testing.T) {
	grown := NewSignal(false)
	var box Element
	view := func() {
		box = Box().Style(style.Dynamic(func() style.Attr {
			p := fromCorner(1)
			if grown.Get() {
				p = fromCorner(1.6)
			}
			return style.Of(style.Position(style.Absolute), style.Left(40), style.Top(40), style.Pose(p), Animate(growAnimation))
		})).Children(func() {
			Text("Word by word").Style(style.FontSize(18))
		})
	}
	tt := newScaleTester(view, 300, 140, 1)
	grown.Set(true)
	scales := map[float32]bool{}
	frames := 0
	for more := true; more; frames++ {
		if frames > 60 {
			t.Fatal("the animation does not end")
		}
		more = step(tt)
		k := shownScale(box)
		q, screen := rasterScaleOf(t, tt.scene(), k)
		// Short of 1.6 by more than a ratio of widths rounds by: shown
		// over laid out with Linux's fonts comes to 1.5999999 at rest.
		if k < 1.6-1e-4 && !unscaled(q) {
			if b := scaleBucket(q); math.Abs(float64(b-q)) > 1e-4 || screen {
				t.Errorf("at %v, rasterized at %v, on the frame's pixels %v: want a bucket's scale", k, q, screen)
			}
			if q < k*float32(math.Exp2(-scaleSlack/scaleSteps))*0.999 || q > k*float32(math.Exp2(1.0/scaleSteps))*1.001 {
				t.Errorf("at %v, rasterized at %v: want the bucket at or above it", k, q)
			}
			scales[float32(math.Round(float64(q)*1000)/1000)] = true
		}
	}
	if k := shownScale(box); math.Abs(float64(k-1.6)) > 1e-4 {
		t.Fatalf("the pose ends at %v", k)
	}
	if q, screen := rasterScaleOf(t, tt.scene(), 1.6); q != 1.6 || !screen {
		t.Errorf("at rest, rasterized at %v, on the frame's pixels %v: want 1.6 itself, on them", q, screen)
	}
	if len(scales) > 6 {
		t.Errorf("rasterized at %d scales over %d frames: %v", len(scales), frames, scales)
	}
	t.Logf("%d frames, rasterized at %d scales: %v", frames, len(scales), scales)
	if step(tt) {
		t.Error("at rest, the window asks for frames")
	}
	still := newScaleTester(func() {
		Box().Style(style.Position(style.Absolute), style.Left(40), style.Top(40), style.Pose(fromCorner(1.6))).Children(func() {
			Text("Word by word").Style(style.FontSize(18))
		})
	}, 300, 140, 1) // grown from its first frame
	if d := sameImage(tt.Image(), still.Image()); d != "" {
		t.Errorf("at rest, the text grown differs from the text built grown: %s", d)
	}
}

// TestCacheScaledLayer: a card kept by Cache and scaled 1.6 times renders
// its layer at 1.6 times the window's scale, the pixels it shows on, and
// is as sharp as the card laid out at 1.6; scaled by an animation, its
// layer is drawn again at the steps of scaleBucket, not every frame, and
// at 1.6 once it rests.
func TestCacheScaledLayer(t *testing.T) {
	const k = 1.6
	for _, scale := range []float32{1, 1.25} {
		laid := newScaleTester(func() { scaleCard(k, posedAt(20, 20, style.Transform{})) }, 600, 260, scale)
		ref := sharpness(textArea(laid.Image(), scale))
		for _, centered := range []bool{false, true} {
			name := fmt.Sprintf("scale %v, centered %v", scale, centered)
			var card Element
			cached := newScaleTester(func() {
				if centered {
					card = scaleCard(1, posedAt(20+96, 20+36, style.Transform{Scale: k})).Cache()
				} else {
					card = scaleCard(1, posedAt(20, 20, fromCorner(k))).Cache()
				}
			}, 600, 260, scale)
			cv := layerOf(cached, card)
			if cv == nil || cv.img == nil {
				t.Fatalf("%s: no layer", name)
			}
			if s := cv.img.Scene.Scale; s != scale*k {
				t.Errorf("%s: layer rendered at %v pixels a DIP, want %v", name, s, scale*k)
			}
			got := sharpness(textArea(cached.Image(), scale))
			t.Logf("%s: sharpness %.3f of the card laid out at 1.6", name, got/ref)
			if got < ref*0.9 || got > ref*1.1 {
				t.Errorf("%s: sharpness %.0f, the card laid out at 1.6 %.0f: want them within 10%%", name, got, ref)
			}
			cs := cached.scene()
			for i := range cs.Ops {
				op := &cs.Ops[i]
				if op.Kind == scene.OpImage && cs.ImageOf(op) == cv.img && (op.Transform.Set || op.Rect.X != round(op.Rect.X)) {
					t.Errorf("%s: layer drawn at %+v under %+v, want it on whole pixels", name, op.Rect, op.Transform)
				}
			}
		}
	}

	grown := NewSignal(false)
	var card Element
	tt := newScaleTester(func() {
		card = scaleCard(1, func() style.Attr {
			p := fromCorner(1)
			if grown.Get() {
				p = fromCorner(k)
			}
			return style.Of(style.Position(style.Absolute), style.Left(20), style.Top(20), style.Pose(p), Animate(growAnimation))
		}).Cache()
	}, 600, 260, 1)
	layer := layerOf(tt, card).img
	if layer.Scene.Scale != 1 {
		t.Fatalf("unscaled, the layer renders at %v", layer.Scene.Scale)
	}
	grown.Set(true)
	v, draws, frames := layer.Version(), 0, 0
	for more := true; more; frames++ {
		if frames > 60 {
			t.Fatal("the animation does not end")
		}
		more = step(tt)
		if layer.Version() != v {
			draws++
			v = layer.Version()
		}
	}
	if layer.Scene.Scale != k {
		t.Errorf("at rest, the layer renders at %v, want %v", layer.Scene.Scale, k)
	}
	t.Logf("layer drawn %d times in %d frames", draws, frames)
	if draws > 8 || draws*2 > frames {
		t.Errorf("layer drawn %d times in %d frames, want it at a few steps", draws, frames)
	}
	if step(tt) {
		t.Error("at rest, the window asks for frames")
	}
}

// TestScaledGroupLayer: an element faded as a group (Opacity), whose
// layer holds a background under text, renders it at the scale its pose
// shows it at, as a layer Cache keeps.
func TestScaledGroupLayer(t *testing.T) {
	var card Element
	tt := newScaleTester(func() {
		card = scaleCard(1, func() style.Attr {
			return style.Of(style.Position(style.Absolute), style.Left(20), style.Top(20), style.Pose(fromCorner(2)), style.Opacity(0.8))
		})
	}, 700, 300, 1.25)
	g := tt.e.x(card.node()).more.fading
	if g == nil || g.img == nil {
		t.Fatal("no group layer")
	}
	if s := g.img.Scene.Scale; s != 2.5 {
		t.Errorf("group layer rendered at %v pixels a DIP, want 2.5", s)
	}
}

func TestTransformScale(t *testing.T) {
	for _, c := range []struct {
		m    scene.Affine
		want float32
	}{
		{scene.Affine{}, 1},
		{scene.Scaling(1.6, 1.6), 1.6},
		{scene.Rotation(30).Mul(scene.Scaling(2, 2)), 2},
		{scene.Scaling(2, 0.5), 2},
		{scene.Rotation(45), 1},
		{scene.Translation(10.5, 3), 1},
	} {
		if got := transformScale(c.m, 0, 0); math.Abs(float64(got-c.want)) > 1e-5 {
			t.Errorf("transformScale(%+v) = %v, want %v", c.m, got, c.want)
		}
	}
	// In perspective, it is larger nearer the viewer.
	p := scene.Projective(1, 0, 0, 1, 0, 0, 0.002, 0)
	if near, far := transformScale(p, -200, 0), transformScale(p, 200, 0); near <= 1 || far >= 1 {
		t.Errorf("in perspective, %v nearer, %v farther: want more and less than 1", near, far)
	}
	for k, want := range map[float32]float32{1: 1, 1.001: 1, 1.05: float32(math.Exp2(1.0 / 8)), 1.6: float32(math.Exp2(6.0 / 8)), 0.95: 1, 0.5: 0.5} {
		if got := scaleBucket(k); math.Abs(float64(got-want)) > 1e-5 {
			t.Errorf("scaleBucket(%v) = %v, want %v", k, got, want)
		}
	}
}

// TestScaledInlineTransform: a word of a paragraph moved by a pose of its
// own (an inline element's), in a paragraph scaled 2 times, is as sharp
// as in the paragraph laid out 2 times larger, its glyphs only moved by
// the pose of their own.
func TestScaledInlineTransform(t *testing.T) {
	para := func(s float32) {
		RichText(func() {
			Text("Lyrics ")
			Box().Style(style.Y(-3 * s)).Children(func() { Text("word by word") })
		}).Style(style.FontSize(16 * s))
	}
	laid := newScaleTester(func() {
		Box().Style(style.Position(style.Absolute), style.Left(10), style.Top(20)).Children(func() { para(2) })
	}, 360, 100, 1)
	scaled := newScaleTester(func() {
		Box().Style(style.Position(style.Absolute), style.Left(10), style.Top(20), style.Pose(fromCorner(2))).Children(func() { para(1) })
	}, 360, 100, 1)
	ref, got := sharpness(laid.Image()), sharpness(scaled.Image())
	t.Logf("sharpness %.3f of the paragraph laid out at 2", got/ref)
	if got < ref*0.9 || got > ref*1.1 {
		t.Errorf("sharpness %.0f, the paragraph laid out at 2 %.0f: want them within 10%%", got, ref)
	}
	ops := glyphOps(scaled.scene())
	if len(ops) < 2 {
		t.Fatalf("%d ops of glyphs, want the paragraph's and the word's", len(ops))
	}
	for _, op := range ops {
		if r := transformScale(op.Transform, 0, 0); r < 0.999 || r > 1.001 {
			t.Errorf("glyphs drawn under %+v, which scales them by %v: want them only moved", op.Transform, r)
		}
	}
}

// TestScaledTextGrowsWithScale: an "l" a transform scales from 1.02 to
// 1.10, by 0.004 a frame, grows with the scale, while it changes and once
// it rests at each, by a fraction of a pixel a step: not by whole pixels
// at a few of them, as glyphs fitted to the pixel grid at each size grow
// where the system's text stack hints them, as on Linux (#2708).
func TestScaledTextGrowsWithScale(t *testing.T) {
	testScaledTextGrowsWithScale(t, func(tt *Tester) *image.RGBA { return tt.Image() })
}

func testScaledTextGrowsWithScale(t *testing.T, frame func(*Tester) *image.RGBA) {
	scale := float32(1.02)
	var canvas Element
	tt := newScaleTester(func() {
		canvas = Box().Style(style.Position(style.Absolute), style.Width(200), style.Height(200), style.Background(style.RGB(255, 255, 255))).
			Draw(func(p *Painter, r Rect) {
				l := p.ShapeText("l", style.FontSize(48), 0)
				p.Transform(Scaling(scale, scale).Around(100, 100), func() {
					p.Text(l, 90, 70, style.RGB(0, 0, 0))
				})
			})
	}, 200, 200, 1)
	// The most ink in a column: the stem's height, in pixels.
	stem := func() float64 {
		img := frame(tt)
		best := 0.0
		for x := range img.Bounds().Dx() {
			sum := 0.0
			for y := range img.Bounds().Dy() {
				sum += float64(255-img.RGBAAt(x, y).R) / 255
			}
			best = max(best, sum)
		}
		return best
	}
	// The scale left to the glyphs: none at rest, where they rasterize
	// at the scale itself, on the frame's pixels; while scaling, from
	// their bucket to the scale, at most a step down (or the slack up).
	left := func() float32 {
		ops := glyphOps(tt.scene())
		if len(ops) != 1 {
			t.Fatalf("%d ops of glyphs, want 1", len(ops))
		}
		return transformScale(ops[0].Transform, 0, 0)
	}
	first := stem()
	moving, resting := first, first
	for i := 1; i <= 20; i++ {
		scale = 1.02 + float32(i)*0.004
		canvas.Repaint()
		tt.Frame() // changed: at its bucket
		h := stem()
		if d := math.Abs(h - moving); d > 0.4 {
			t.Errorf("at %.3f, while scaling, the stem grew %.2f px in a step, from %.2f to %.2f", scale, d, moving, h)
		}
		if r := left(); r > float32(math.Exp2(scaleSlack/scaleSteps))*1.0001 || r < float32(math.Exp2(-1.0/scaleSteps))*0.999 {
			t.Errorf("at %.3f, while scaling, the glyphs are drawn %v times their size, want their bucket's rest", scale, r)
		}
		moving = h
		tt.Frame() // at rest: at the scale itself, its baselines settling
		for tt.FrameRequested() {
			tt.Frame()
		}
		if ops := glyphOps(tt.scene()); len(ops) != 1 || ops[0].Transform.Set {
			t.Errorf("at %.3f, at rest, glyphs drawn as %+v, want them on the frame's pixels", scale, ops)
		}
		h = stem()
		if d := math.Abs(h - resting); d > 0.4 {
			t.Errorf("at %.3f, at rest, the stem grew %.2f px in a step, from %.2f to %.2f", scale, d, resting, h)
		}
		resting = h
	}
	want := first * float64(scale) / 1.02
	if math.Abs(resting-want) > 0.4 || math.Abs(moving-want) > 0.4 {
		t.Errorf("at %.3f, the stem is %.2f px while scaling and %.2f at rest: want %.2f, as %.2f at 1.02", scale, moving, resting, want, first)
	}
}

// Android's elastic overscroll stretch is transient: stretching the glyphs
// already in the atlas on the GPU avoids re-rasterizing every visible glyph
// at a scaled bucket when a fling hits the end of a scroll view.
func TestOverscrollStretchKeepsGlyphScale(t *testing.T) {
	withOverscroll(t, overscrollStretch)
	var sv Element
	tt := NewTester(func() {
		// Transparent root avoids ClearType/LCD subpixel glyphs on Windows
		// switching from ColorAtlas to MaskAtlas when the stretch transform
		// starts (overscrollStretch only runs on Android, where text uses
		// grayscale masks).
		cur().Root().Style(style.Background(style.Transparent))
		sv = ScrollView().Style(style.Width(240), style.Height(300)).Children(func() {
			Column().Children(func() {
				for i := range 20 {
					Textf("Row item %d with sample text", i).Style(style.Height(32), style.FontSize(16))
				}
			})
		})
	}, 240, 300)
	defer tt.Close()
	tt.Frame()
	maskBefore := tt.e.text.MaskAtlas.Version()
	colorBefore := tt.e.text.ColorAtlas.Version()

	// Pull past the top edge to trigger overscrollStretch.
	tt.FingerDown(Point{120, 50})
	tt.Advance(time.Millisecond)
	tt.FingerMove(Point{120, 60})
	tt.Advance(16 * time.Millisecond)
	tt.FingerMove(Point{120, 180})
	tt.Frame()

	o := tt.e.touch.(*fingers).overOf(sv.id)
	if o == nil || o.over[1] >= 0 {
		t.Fatalf("expected overscroll stretch, got %+v", o)
	}
	var layerOp *scene.Op
	var layerImg *scene.Image
	sc := tt.scene()
	for i := range sc.Ops {
		if op := &sc.Ops[i]; op.Kind == scene.OpImage {
			if img := sc.ImageOf(op); img != nil && img.Scene != nil {
				layerOp = op
				layerImg = img
				break
			}
		}
	}
	if layerOp == nil || !layerOp.Transform.Set || layerOp.Transform.D <= 1 {
		t.Fatalf("expected stretched layer op, got %+v", layerOp)
	}
	if ops := glyphOps(layerImg.Scene); len(ops) == 0 {
		t.Fatalf("expected glyphs inside stretch layer")
	}
	if got := tt.e.text.MaskAtlas.Version(); got != maskBefore {
		t.Errorf("MaskAtlas version advanced from %d to %d during overscroll stretch (glyphs re-rasterized)", maskBefore, got)
	}
	if got := tt.e.text.ColorAtlas.Version(); got != colorBefore {
		t.Errorf("ColorAtlas version advanced from %d to %d during overscroll stretch", colorBefore, got)
	}
}

// A zoom inside content stretched past its end keeps its own raster
// scale: only the stretch is left to the GPU.
func TestOverscrollStretchKeepsZoomScale(t *testing.T) {
	withOverscroll(t, overscrollStretch)
	var sv Element
	tt := NewTester(func() {
		// Transparent root avoids ClearType/LCD subpixel glyphs on Windows
		// switching from ColorAtlas to MaskAtlas when the stretch transform
		// starts.
		cur().Root().Style(style.Background(style.Transparent))
		sv = ScrollView().Style(style.Width(240), style.Height(300)).Children(func() {
			Column().Children(func() {
				Box().Style(style.Width(100), style.Height(40), style.Scale(2), style.Origin(0, 0)).Children(func() {
					Text("Zoomed").Style(style.FontSize(16))
				})
				for i := range 20 {
					Textf("Row item %d", i).Style(style.Height(32), style.FontSize(16))
				}
			})
		})
	}, 240, 300)
	defer tt.Close()
	tt.Frame()
	mask := tt.e.text.MaskAtlas.Version()

	tt.FingerDown(Point{120, 150})
	tt.Advance(time.Millisecond)
	tt.FingerMove(Point{120, 160})
	tt.Advance(16 * time.Millisecond)
	tt.FingerMove(Point{120, 280})
	tt.Frame()
	if o := tt.e.touch.(*fingers).overOf(sv.id); o == nil || o.over[1] >= 0 {
		t.Fatalf("expected overscroll stretch, got %+v", o)
	}
	if got := tt.e.text.MaskAtlas.Version(); got != mask {
		t.Errorf("MaskAtlas version advanced from %d to %d: the zoomed text rasterized again under the stretch", mask, got)
	}
	sc := tt.scene()
	ops := glyphOps(sc)
	if len(ops) == 0 {
		for i := range sc.Ops {
			if op := &sc.Ops[i]; op.Kind == scene.OpImage {
				if img := sc.ImageOf(op); img != nil && img.Scene != nil {
					ops = glyphOps(img.Scene)
					break
				}
			}
		}
	}
	if len(ops) == 0 {
		t.Fatal("no glyphs")
	}
	// The zoomed text's glyphs, rasterized at twice the scale, are drawn
	// at 1:1 across (identity inside the unstretched layer, or A ≈ 1 under
	// a direct stretch transform).
	a := float32(1)
	if ops[0].Transform.Set {
		a = ops[0].Transform.A
	}
	if abs32(a-1) > 0.05 {
		t.Errorf("the zoomed text's glyphs are scaled by %.3f across under the stretch, want about 1 (rasterized at 2x)", a)
	}
}

func BenchmarkOverscrollStretchText(b *testing.B) {
	prev := overscrollKind
	overscrollKind = overscrollStretch
	b.Cleanup(func() { overscrollKind = prev })
	tt := NewTester(func() {
		ScrollView().Style(style.Width(360), style.Height(640)).Children(func() {
			Column().Children(func() {
				for i := range 30 {
					Textf("Row item #%02d — sample list entry text", i).Style(style.Height(28), style.FontSize(15))
				}
			})
		})
	}, 360, 640)
	defer tt.Close()
	tt.Frame()
	b.ReportAllocs()
	b.ResetTimer()
	for i := range b.N {
		tt.FingerDown(Point{180, 100})
		tt.Advance(time.Millisecond)
		tt.FingerMove(Point{180, 110})
		tt.Advance(16 * time.Millisecond)
		tt.FingerMove(Point{180, 160 + float32(i%40)})
		tt.Frame()
		tt.FingerUp(Point{180, 160 + float32(i%40)})
		tt.Advance(500 * time.Millisecond)
		tt.Frame()
	}
}
