package ui

import (
	"fmt"
	"image"
	"testing"

	"github.com/egoist/mygo/internal/scene"
	"github.com/egoist/mygo/style"
)

// cacheCard is a card with a shadow, text, a gradient and a child beyond
// its box, with a box moving next to it, kept by Cache when cached; tilt
// turns it, wide widens it, and accent colors its text.
type cacheCard struct {
	cached     bool
	tilt, wide *Signal[float32]
	accent     *Signal[style.Color]
	tick       *Signal[float32]
	card       Element
}

func newCacheCard(cached bool) *cacheCard {
	return &cacheCard{cached: cached, tilt: NewSignal[float32](0), wide: NewSignal[float32](0),
		accent: NewSignal(gWhite), tick: NewSignal[float32](0)}
}

var cacheShadow = style.BoxShadow{Y: 4, Blur: 10, Spread: 2, Color: style.RGBA(0, 0, 0, 0.35)}

func (v *cacheCard) view() {
	Column().Style(style.Width(style.Fill), style.Height(style.Fill), style.Background(gWhite), style.Padding(20), style.Gap(10), style.Align(style.Start)).Children(func() {
		v.card = Box().Style(style.Dynamic(func() style.Attr {
			return style.Of(style.Width(120+v.wide.Get()), style.Height(50), style.Radius(12), style.Background(style.RGB(30, 60, 200)),
				style.Shadow(cacheShadow), style.Padding(8), style.Rotate(v.tilt.Get()))
		})).Children(func() {
			Text("Daily mix").Style(style.Dynamic(func() style.Attr { return style.TextColor(v.accent.Get()) }))
			Box().Style(style.Position(style.Absolute), style.Width(30), style.Height(50), style.Radius(12),
				GradientFill(LinearGradient{From: style.RGB(30, 60, 200), To: style.RGB(200, 40, 120), Angle: 30}))
			// Beyond the card, which does not clip it.
			Box().Style(style.Dynamic(func() style.Attr {
				return style.Of(style.Position(style.Absolute), style.Left(150+v.wide.Get()), style.Top(30), style.Width(30), style.Height(14),
					style.Background(style.RGB(20, 160, 60)))
			}))
		})
		if v.cached {
			v.card.Cache()
		}
		Box().Style(style.Dynamic(func() style.Attr {
			return style.Of(style.Width(60), style.Height(12), style.Background(style.RGB(0, 0, 0)), style.X(v.tick.Get()))
		}))
	})
}

// sameImage reports where a and b differ by more than a level or two of a
// channel, as compositing a layer rounds twice: "" for nowhere.
func sameImage(a, b *image.RGBA) string {
	n, at := 0, ""
	for i := range a.Pix {
		d := int(a.Pix[i]) - int(b.Pix[i])
		if d < -2 || d > 2 {
			if n++; at == "" {
				px := i / 4
				at = fmt.Sprintf("(%d,%d) %d≠%d", px%a.Rect.Dx(), px/a.Rect.Dx(), a.Pix[i], b.Pix[i])
			}
		}
	}
	if n == 0 {
		return ""
	}
	return fmt.Sprintf("%d bytes differ, first at %s", n, at)
}

// layerOf returns the layer of the element el, nil for none.
func layerOf(tt *Tester, el Element) *effectState {
	st, _ := tt.e.x(el.node()).more.fx.(*effectState)
	return st
}

// A card kept by Cache shows as it does painted as it is, beyond its box
// too, and its bitmap is drawn once while a box next to it moves; then
// once again as its text changes color, its size changes, or the window's
// scale does, but not as it turns.
func TestCacheKeepsLayer(t *testing.T) {
	cached, plain := newCacheCard(true), newCacheCard(false)
	ct, pt := NewTester(cached.view, 300, 140), NewTester(plain.view, 300, 140)
	layer := layerOf(ct, cached.card)
	if layer == nil || !layer.cache || layer.img == nil || layer.img.Transient {
		t.Fatalf("layer %+v, want one kept", layer)
	}
	if d := sameImage(ct.Image(), pt.Image()); d != "" {
		t.Fatalf("cached differs from painted as it is: %s", d)
	}
	// check moves the box next to the card for a few frames: the layer is
	// drawn again in the first as redrawn says, and the cached card shows
	// as the plain one unless resampled.
	check := func(what string, before Stats, redrawn, resampled bool) {
		t.Helper()
		if got := ct.Stats().Layers - before.Layers; got != map[bool]int{true: 1}[redrawn] {
			t.Errorf("%s: layer drawn %d times, want redrawn %v", what, got, redrawn)
		}
		for i := range 3 {
			s := ct.Stats()
			cached.tick.Set(float32(10 * (i + 1)))
			plain.tick.Set(float32(10 * (i + 1)))
			ct.Frame()
			pt.Frame()
			d := diff(ct.Stats(), s)
			if d.Layers != 0 {
				t.Errorf("%s, frame %d: layer drawn again while nothing in it changed", what, i)
			}
			// The moving box and its ancestors, and the card's op copied.
			if d.Painted > 4 {
				t.Errorf("%s, frame %d: %d nodes painted, want the moving box and its ancestors", what, i, d.Painted)
			}
			if dd := sameImage(ct.Image(), pt.Image()); dd != "" && !resampled {
				t.Fatalf("%s, frame %d: cached differs from painted as it is: %s", what, i, dd)
			}
		}
	}
	check("moving next to it", ct.Stats(), false, false)
	for _, step := range []struct {
		what    string
		change  func(v *cacheCard)
		redrawn bool
	}{
		{"text colored", func(v *cacheCard) { v.accent.Set(style.RGB(255, 220, 0)) }, true},
		{"widened", func(v *cacheCard) { v.wide.Set(40) }, true},
		{"turned", func(v *cacheCard) { v.tilt.Set(10) }, false},
	} {
		before := ct.Stats()
		step.change(cached)
		step.change(plain)
		ct.Frame()
		pt.Frame()
		// Turned, the bitmap is resampled, where painting turns the shapes
		// themselves.
		check(step.what, before, step.redrawn, step.what == "turned")
	}
	cached.tilt.Set(0)
	plain.tilt.Set(0)
	ct.Frame()
	pt.Frame()
	before := ct.Stats()
	ct.SetScale(2)
	pt.SetScale(2)
	if ct.Stats().Layers == before.Layers {
		t.Errorf("at another scale: layer not drawn again")
	}
	if d := sameImage(ct.Image(), pt.Image()); d != "" {
		t.Errorf("at scale 2: cached differs from painted as it is: %s", d)
	}
}

// The bitmap of an element that clips is its box and its shadows' reach,
// not what lies inside beyond it.
func TestCacheAreaClipped(t *testing.T) {
	var el Element
	tt := NewTester(func() {
		el = Box().Style(style.Width(100), style.Height(40), style.Overflow(style.Clip)).Cache().Children(func() {
			sized(400, 300, style.Background(gRed))
		})
	}, 600, 400)
	layer := layerOf(tt, el)
	if w, h := layer.bmp.Size(); w != 108 || h != 48 {
		t.Errorf("layer of %d×%d, want 108×48 for 100×40 and the focus ring's reach", w, h)
	}
}

// A blurred element kept by Cache renders into its bitmap once, while the
// frames after it paint the window again.
func TestCacheKeepsBlur(t *testing.T) {
	var el Element
	tick := NewSignal[float32](0)
	tt := NewTester(func() {
		Row().Children(func() {
			el = sized(60, 30, style.Background(style.RGB(200, 0, 0))).Blur(4.0).Cache()
			Box().Style(style.Dynamic(func() style.Attr {
				return style.Of(style.Width(20), style.Height(20), style.Background(style.RGB(0, 0, 0)), style.X(tick.Get()))
			}))
		})
	}, 200, 100)
	layer := layerOf(tt, el)
	before := tt.Stats()
	for i := range 5 {
		tick.Set(float32(i + 1))
		tt.Frame()
	}
	if layer.img.Transient || tt.Stats().Layers != before.Layers {
		t.Errorf("transient %v, drawn %d times again, want kept", layer.img.Transient, tt.Stats().Layers-before.Layers)
	}
}

// A cached element moved by whole pixels keeps its layer; moved within a
// pixel, it renders it again, as its edges land elsewhere in its pixels.
func TestCacheMoved(t *testing.T) {
	x := NewSignal[float32](0)
	tt := NewTester(func() {
		Box().Style(style.Dynamic(func() style.Attr { return style.Padding(0, 0, 0, x.Get()) })).Children(func() {
			sized(40, 40, style.Of(style.Background(gRed), style.Radius(8))).Cache()
		})
	}, 200, 100)
	before := tt.Stats()
	x.Set(10)
	tt.Frame()
	if n := tt.Stats().Layers - before.Layers; n != 0 {
		t.Errorf("moved by 10 DIPs: layer drawn %d times", n)
	}
	x.Set(10.5)
	tt.Frame()
	if n := tt.Stats().Layers - before.Layers; n != 1 {
		t.Errorf("moved by half a DIP: layer drawn %d times, want 1", n)
	}
}

// At scales whose pixels are not exact in DIPs, what a layer holds lands on
// the pixels it lands on in the window wherever the element is, its edges
// in the middle of a pixel too, which round up in both.
func TestLayerOnThePixelsOfTheWindow(t *testing.T) {
	plain := func(Element) {}
	for _, layer := range []struct {
		name string
		make func(Element)
	}{
		{"cached", func(el Element) { el.Cache() }},
		{"blurred", func(el Element) { el.Blur(0.001) }},
	} {
		for _, scale := range []float32{1.25, 1.5, 1.75, 3} {
			for pad := range 24 {
				show := func(in func(Element)) *image.RGBA {
					tt := NewTester(func() {
						Column().Style(style.Background(gWhite), style.Padding(float32(pad)+0.5), style.Align(style.Start)).Children(func() {
							in(Row().Style(style.Padding(3.5), style.Gap(5)).Children(func() {
								sized(10, 10, style.Background(gRed))
								sized(11, 13, style.Background(gBlue))
								Checkbox(NewSignal(true), "")
							}))
						})
					}, 110, 80)
					defer tt.Close()
					tt.SetScale(scale)
					tt.Frame()
					return tt.Image()
				}
				if d := sameImage(show(layer.make), show(plain)); d != "" {
					t.Errorf("%s at scale %v, %v DIPs in: differs from painted as it is: %s", layer.name, scale, float32(pad)+0.5, d)
				}
			}
		}
	}
}

// An element with an effect, a layer or a blur that leaves it paints what
// it holds into the window's scene again, as it is.
func TestLayerLeft(t *testing.T) {
	cached := NewSignal(true)
	tt := NewTester(func() {
		Column().Style(style.Background(gWhite), style.Padding(10)).Children(func() {
			sized(50, 30, style.Background(gRed)).Children(func() {
				sized(20, 10, style.Background(gBlue))
			}).Blur(func() float64 {
				if cached.Get() {
					return 2
				}
				return 0
			})
		})
	}, 100, 100)
	cached.Set(false)
	tt.Frame()
	img := tt.Image()
	if c := img.RGBAAt(15, 15); c.B < 250 || c.R > 5 {
		t.Errorf("the child after the blur left: %v", c)
	}
	if c := img.RGBAAt(45, 35); !redPx(c) {
		t.Errorf("the element after the blur left: %v", c)
	}
	for _, op := range tt.h.last.Ops {
		if op.Kind == scene.OpImage {
			t.Error("an image drawn without a layer")
		}
	}
}

// A layer whose content grows and shrinks by a few pixels at a time, as an
// animation of its size does, keeps one canvas, a step larger than the
// content, drawing into its top left part: the canvas is made anew in
// place only as the content outgrows it, or shrinks two steps below it,
// and the element shows as it does painted as it is.
func TestLayerKeepsItsCanvasAsItResizes(t *testing.T) {
	var card Element
	view := func(cache bool, w *Signal[float32]) func() {
		return func() {
			Column().Style(style.Padding(10)).Children(func() {
				el := Box().Style(style.Dynamic(func() style.Attr {
					return style.Of(style.Width(w.Get()), style.Height(40), style.Radius(8), style.Background(gRed),
						style.Shadow(style.BoxShadow{Y: 2, Blur: 6, Color: style.RGBA(0, 0, 0, 0.3)}))
				})).Children(func() { Text("Card") })
				if cache {
					card = el.Cache()
				}
			})
		}
	}
	cw, pw := NewSignal[float32](90), NewSignal[float32](90)
	ct, pt := NewTester(view(true, cw), 400, 120), NewTester(view(false, pw), 400, 120)
	layer := layerOf(ct, card)
	if layer == nil || layer.img == nil {
		t.Fatal("no layer")
	}
	img := layer.img
	cw0, ch0 := img.W, img.H
	if cw0%effectLayerStep != 0 || ch0%effectLayerStep != 0 {
		t.Errorf("canvas of %d×%d, not in steps of %d", cw0, ch0, effectLayerStep)
	}
	for i := range 12 {
		w := float32(90) + float32(i)/2 // fractions of pixels too
		cw.Set(w)
		pw.Set(w)
		ct.Frame()
		pt.Frame()
		if d := sameImage(ct.Image(), pt.Image()); d != "" {
			t.Fatalf("at %v wide: cached differs from painted as it is: %s", w, d)
		}
		if bw, _ := layer.bmp.Size(); layer.img.W < bw {
			t.Fatalf("at %v wide: canvas %d wide for content %d", w, layer.img.W, bw)
		}
	}
	if layer.img != img {
		t.Error("the canvas was made anew rather than resized in place")
	}
	if img.W != cw0 {
		t.Errorf("content grown by 5.5 pixels: canvas %d wide, was %d: not kept", img.W, cw0)
	}
	// Grown past it, it is resized in place; shrunk two steps below, made
	// smaller again.
	cw.Set(300)
	ct.Frame()
	if layer.img != img || img.W <= cw0 {
		t.Errorf("grown to 300: canvas %d wide (was %d), same %v", img.W, cw0, layer.img == img)
	}
	big := img.W
	cw.Set(100)
	ct.Frame()
	if img.W >= big {
		t.Errorf("shrunk to 100: canvas still %d wide", img.W)
	}
}
