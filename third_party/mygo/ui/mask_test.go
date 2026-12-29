package ui

import (
	"image/color"
	"testing"

	"github.com/egoist/mygo/internal/scene"
	"github.com/egoist/mygo/style"
)

// clipView is a white window with a red box of 100×60 at (20, 20), with
// a blue shadow spread by 10 and a green child wider than it, the box
// styled by clip.
func clipView(clip func() style.Attr) func() {
	return func() {
		Box().Style(style.Width(style.Fill), style.Height(style.Fill), style.Background(gWhite), style.Padding(20), style.Align(style.Start)).Children(func() {
			Box().Style(style.Dynamic(func() style.Attr {
				return style.Of(style.Width(100), style.Height(60), style.Background(gRed), style.Shadow(style.BoxShadow{Spread: 10, Color: gBlue}), clip())
			})).Children(func() {
				sized(200, 10, style.Background(style.RGB(0, 200, 0)))
			})
		})
	}
}

// ClipInset clips the element, its background and its children, to its
// box inset, in DIPs or percent; a negative inset reaches past the box,
// so that a shadow shows along one axis and is cut along the other.
func TestClipInset(t *testing.T) {
	img := Render(clipView(func() style.Attr { return style.ClipInset(style.Inset{Right: 50, Percent: true}) }), 160, 100, 1)
	if c := img.RGBAAt(40, 50); !redPx(c) {
		t.Errorf("the half shown: %v", c)
	}
	if c := img.RGBAAt(100, 50); !whitePx(c) {
		t.Errorf("the half hidden: %v", c)
	}
	if c := img.RGBAAt(100, 25); !whitePx(c) {
		t.Errorf("the child in the half hidden: %v", c)
	}
	if c := img.RGBAAt(40, 25); c.G < 180 || c.R > 40 {
		t.Errorf("the child in the half shown: %v", c)
	}
	img = Render(clipView(func() style.Attr { return style.ClipInset(style.Inset{Top: -10, Bottom: -10}) }), 160, 100, 2)
	if c := img.RGBAAt(2*60, 2*15); c.B < 200 || c.R > 40 {
		t.Errorf("the shadow above the box, inside the clip: %v", c)
	}
	if c := img.RGBAAt(2*15, 2*50); !whitePx(c) {
		t.Errorf("the shadow left of the box, outside the clip: %v", c)
	}
	img = Render(clipView(func() style.Attr { return style.ClipInset(style.Inset{Radius: 30}) }), 160, 100, 1)
	if c := img.RGBAAt(22, 22); !whitePx(c) {
		t.Errorf("outside the clip's rounded corner: %v", c)
	}
	if c := img.RGBAAt(60, 50); !redPx(c) {
		t.Errorf("inside the rounded clip: %v", c)
	}
}

// An inset that a signal moves wipes the element in: none of it shows,
// then part of it, then all of it, painting the element alone.
func TestClipInsetMoves(t *testing.T) {
	right := NewSignal[float32](100)
	tt := NewTester(clipView(func() style.Attr {
		return style.ClipInset(style.Inset{Right: right.Get(), Percent: true})
	}), 160, 100)
	if c := tt.Image().RGBAAt(30, 50); !whitePx(c) {
		t.Fatalf("hidden: %v", c)
	}
	before := tt.Stats()
	right.Set(50)
	tt.Frame()
	img := tt.Image()
	if c := img.RGBAAt(22, 50); !redPx(c) {
		t.Errorf("halfway, the left: %v", c)
	}
	if c := img.RGBAAt(118, 50); !whitePx(c) {
		t.Errorf("halfway, the right: %v", c)
	}
	if d := diff(tt.Stats(), before); d.Measured != 0 || d.Arranged != 0 {
		t.Errorf("the clip moving laid out %d nodes", d.Measured+d.Arranged)
	}
	right.Set(0)
	tt.Frame()
	if c := tt.Image().RGBAAt(118, 50); !redPx(c) {
		t.Errorf("shown: %v", c)
	}
}

// What ClipInset hides takes no clicks.
func TestClipInsetHidesFromThePointer(t *testing.T) {
	clicks := 0
	tt := NewTester(func() {
		Box().Style(style.Width(160), style.Height(100), style.Align(style.Start)).Children(func() {
			sized(100, 60, style.Of(style.Background(gRed), style.ClipInset(style.Inset{Right: 50, Percent: true}))).OnClick(func() { clicks++ })
		})
	}, 160, 100)
	tt.ClickAt(Point{80, 30})
	if clicks != 0 {
		t.Errorf("a click where the clip hides the element clicked it")
	}
	tt.ClickAt(Point{20, 30})
	if clicks != 1 {
		t.Errorf("a click where the element shows: %d clicks", clicks)
	}
}

// maskView is a white window with a red box of size w×60 at (20, 20),
// padded by pad and bordered by border, masked by layers.
func maskView(w, radius, pad, border float32, layers ...Mask) func() {
	return func() {
		Box().Style(style.Width(style.Fill), style.Height(style.Fill), style.Background(gWhite), style.Padding(20), style.Align(style.Start)).Children(func() {
			sized(w, 60, style.Of(style.Background(gRed), style.Radius(radius), style.Padding(pad), style.BorderWidth(border), style.BorderColor(gRed))).Mask(layers...)
		})
	}
}

// A mask's gradient shows the element as much as its alpha: all at one
// end, none at the other, part between; its own colors do not matter.
func TestMaskGradients(t *testing.T) {
	opaque, clear := style.RGB(10, 200, 30), style.RGBA(10, 200, 30, 0)
	for _, c := range []struct {
		name string
		mask Gradient
		x    int // where the element shows whole, at y 50, and is gone at 220-x
	}{
		{"linear", LinearGradient{From: opaque, To: clear, Angle: 90}, 22},
		{"linear stops", LinearGradient{Angle: 270, Stops: []GradientStop{{clear, 0}, {opaque, 1}}}, 22},
		{"radial", RadialGradient{Center: Point{0.1, 0.5}, Radius: 150, Stops: []GradientStop{{opaque, 0}, {clear, 1}}}, 30},
	} {
		img := Render(maskView(180, 0, 0, 0, Mask{Image: c.mask}), 220, 100, 1)
		if p := img.RGBAAt(c.x, 50); !redPx(p) {
			t.Errorf("%s: where it is opaque, %v", c.name, p)
		}
		if p := img.RGBAAt(220-c.x, 50); c.name != "radial" && !whitePx(p) {
			t.Errorf("%s: where it is transparent, %v", c.name, p)
		}
		if p := img.RGBAAt(110, 50); p.R < 250 || p.G < 60 || p.G > 200 {
			t.Errorf("%s: halfway, %v", c.name, p)
		}
		if p := img.RGBAAt(110, 10); !whitePx(p) {
			t.Errorf("%s: outside the box, %v", c.name, p)
		}
	}
}

// Mask composites layers of masks, each across its box, as CSS's
// mask-composite: a ring of the padding, cut out of the border box by the
// content box, three ways; the content box alone; and half the box with
// the content box.
func TestMaskLayers(t *testing.T) {
	black := style.RGB(0, 0, 0)
	solid := LinearGradient{From: black, To: black}
	left := LinearGradient{Angle: 90, Stops: []GradientStop{{black, 0}, {black, 0.5}, {style.Transparent, 0.5}, {style.Transparent, 1}}}
	for _, c := range []struct {
		name   string
		layers []Mask
		// What shows: in the padding on the left and the right, and in the
		// content box.
		left, right, content bool
	}{
		{"exclude", []Mask{{Image: solid, Box: MaskContentBox, Composite: MaskExclude}, {Image: solid}}, true, true, false},
		{"subtract", []Mask{{Image: solid, Composite: MaskSubtract}, {Image: solid, Box: MaskContentBox}}, true, true, false},
		{"intersect", []Mask{{Image: solid, Box: MaskContentBox, Composite: MaskIntersect}, {Image: solid}}, false, false, true},
		{"add", []Mask{{Image: left}, {Image: solid, Box: MaskContentBox}}, true, false, true},
		{"padding box", []Mask{{Image: solid, Box: MaskPaddingBox, Composite: MaskExclude}, {Image: solid}}, false, false, false},
	} {
		for _, scale := range []float32{1, 2} {
			img := Render(maskView(100, 0, 10, 2, c.layers...), 140, 100, scale)
			at := func(x, y int) color.RGBA { return img.RGBAAt(int(float32(x)*scale), int(float32(y)*scale)) }
			for _, p := range []struct {
				what  string
				x     int
				shows bool
			}{{"the padding on the left", 27, c.left}, {"the padding on the right", 113, c.right}, {"the content box", 70, c.content}} {
				if px := at(p.x, 50); p.shows && !redPx(px) || !p.shows && !whitePx(px) {
					t.Errorf("%s at %v: %s is %v", c.name, scale, p.what, px)
				}
			}
			if px := at(10, 50); !whitePx(px) {
				t.Errorf("%s at %v: outside the box, %v", c.name, scale, px)
			}
			if px := at(21, 50); c.name == "padding box" && !redPx(px) {
				t.Errorf("%s at %v: the border, outside the padding box, is %v", c.name, scale, px)
			}
		}
	}
}

// The boxes of layers are rounded as CSS rounds them inside a border and
// padding: a rounded box's ring is as wide at its corners.
func TestMaskLayersAreRounded(t *testing.T) {
	black := style.RGB(0, 0, 0)
	solid := LinearGradient{From: black, To: black}
	img := Render(maskView(100, 20, 10, 2, Mask{Image: solid, Box: MaskContentBox, Composite: MaskExclude}, Mask{Image: solid}), 140, 100, 1)
	// The content box, 32 to 108 across, has corners 8 round.
	if px := img.RGBAAt(33, 33); !redPx(px) {
		t.Errorf("in the ring at the content box's rounded corner: %v", px)
	}
	if px := img.RGBAAt(42, 42); !whitePx(px) {
		t.Errorf("in the content box, past its corner: %v", px)
	}
	if px := img.RGBAAt(21, 21); !whitePx(px) {
		t.Errorf("outside the box's rounded corner: %v", px)
	}
}

// One gradient across the box masks by the clip's paint, with no mask of
// its own; layers make their mask once for each size, which frames after
// find, and a change of masks replaces the layers.
func TestMaskLayersAreKept(t *testing.T) {
	black := style.RGB(0, 0, 0)
	solid := LinearGradient{From: black, To: black}
	ring := []Mask{{Image: solid, Box: MaskContentBox, Composite: MaskExclude}, {Image: solid}}
	one := NewSignal(false)
	repaint := NewSignal(0)
	var el Element
	tt := NewTester(func() {
		el = Box().Style(style.Dynamic(func() style.Attr {
			_ = repaint.Get()
			return style.Of(style.Width(100), style.Height(60), style.Padding(10), style.Background(gRed))
		}))
		Watch(one.Get, func(one, _ bool) {
			if one {
				el.Mask(Mask{Image: ConicGradient{Stops: []GradientStop{{black, 0}, {black, 1}}}})
			} else {
				el.Mask(ring...)
			}
		})
	}, 140, 100)
	clips := func() map[uint64]*pathClip { return tt.e.pathState().clips }
	if len(clips()) != 1 {
		t.Fatalf("%d masks for one element", len(clips()))
	}
	var img *scene.Image
	for _, c := range clips() {
		img = c.img
	}
	repaint.Set(1)
	tt.Frame()
	for _, c := range clips() {
		if c.img != img {
			t.Error("the mask was made again")
		}
	}
	tt.SetScale(2)
	wide := false
	for _, c := range clips() {
		wide = wide || c.img.W == 200 && c.used == tt.e.paints
	}
	if !wide {
		t.Error("at twice the scale, no mask twice as wide")
	}
	one.Set(true)
	tt.Frame()
	if l := tt.e.ext[el.node()].more.mask.(*maskState).layers; len(l) != 1 {
		t.Errorf("one mask after layers left %d", len(l))
	}
	var paint, image bool
	for i := range tt.h.last.Ops {
		op := &tt.h.last.Ops[i]
		if op.Kind == scene.OpPushClip {
			paint = paint || op.Paint == scene.PaintConic
			image = image || tt.h.last.ImageOf(op) != nil
		}
	}
	if !paint || image {
		t.Errorf("one conic gradient across the box: clipped by its paint %v, by a mask %v", paint, image)
	}
}

// Painter.ClipPath cuts what is drawn to a path's inside, smoothed at its
// edges, under a transform too, and clips nest.
func TestClipPath(t *testing.T) {
	var triangle Path
	triangle.MoveTo(10, 10).LineTo(110, 10).LineTo(10, 110).Close()
	for _, scale := range []float32{1, 2} {
		img := Render(func() {
			Box().Style(style.Width(style.Fill), style.Height(style.Fill), style.Background(gWhite)).Draw(func(p *Painter, r Rect) {
				p.ClipPath(&triangle, func() {
					p.Fill(Rect{0, 0, 120, 120}, gRed, 0)
				})
				p.Transform(Matrix{A: 1, D: 1, X: 120}, func() {
					p.ClipPath(&triangle, func() {
						p.Clip(Rect{0, 0, 40, 120}, 0, func() {
							p.Fill(Rect{0, 0, 120, 120}, gRed, 0)
						})
					})
				})
			})
		}, 240, 120, scale)
		s := int(scale)
		at := func(x, y int) color.RGBA { return img.RGBAAt(x*s, y*s) }
		if c := at(30, 30); !redPx(c) {
			t.Errorf("%vx: inside the path: %v", scale, c)
		}
		if c := at(90, 90); !whitePx(c) {
			t.Errorf("%vx: outside the path: %v", scale, c)
		}
		if c := at(5, 50); !whitePx(c) {
			t.Errorf("%vx: left of the path: %v", scale, c)
		}
		if c := at(150, 30); !redPx(c) {
			t.Errorf("%vx: moved, inside both clips: %v", scale, c)
		}
		if c := at(170, 20); !whitePx(c) {
			t.Errorf("%vx: moved, inside the path, outside the clip in it: %v", scale, c)
		}
		// On the slanted edge, smoothed.
		edge := img.RGBAAt(60*s, 60*s-1)
		if redPx(edge) || whitePx(edge) {
			t.Errorf("%vx: on the edge: %v, want part of it", scale, edge)
		}
	}
}

// A path's clip mask is made once for its shape: the frames after find it.
func TestClipPathMaskIsKept(t *testing.T) {
	var tri Path
	tri.MoveTo(10, 10).LineTo(110, 10).LineTo(10, 110).Close()
	var el Element
	tt := NewTester(func() {
		el = Box().Style(style.Width(style.Fill), style.Height(style.Fill)).Draw(func(p *Painter, r Rect) {
			p.ClipPath(&tri, func() { p.Fill(r, gRed, 0) })
		})
	}, 120, 120)
	img := func() any {
		for _, c := range tt.e.pathState().clips {
			return c.img
		}
		return nil
	}
	first := img()
	if first == nil || len(tt.e.pathState().clips) != 1 {
		t.Fatalf("%d masks kept", len(tt.e.pathState().clips))
	}
	for range 2 {
		el.Repaint()
		tt.Frame()
	}
	if img() != first || len(tt.e.pathState().clips) != 1 {
		t.Error("the mask was made again")
	}
}

// A posed element that clips itself (ClipInset, a Mask) and what is in
// it (Overflow) shows what is in it where its pose moves it: the clips
// are of the same space.
func TestPosedClipShowsChildren(t *testing.T) {
	for name, st := range map[string]style.Attr{
		"inset":    style.ClipInset(style.Inset{Top: 2, Right: 2, Bottom: 2, Left: 2}),
		"overflow": style.Of(style.Overflow(style.Clip), style.ClipInset(style.Inset{Top: 2, Right: 2, Bottom: 2, Left: 2})),
		"scroll":   style.Of(style.Overflow(style.Scroll), style.ClipInset(style.Inset{Radius: 4})),
	} {
		t.Run(name, func(t *testing.T) {
			st := style.Of(st, style.Width(100), style.Height(100), style.X(150))
			img := Render(func() {
				Column().Style(style.Background(gWhite), style.Align(style.Start)).Children(func() {
					Box().Style(st).Children(func() { sized(100, 100, style.Background(gRed)) })
				})
			}, 300, 120, 1)
			if c := img.RGBAAt(200, 50); !redPx(c) {
				t.Errorf("inside the posed element: %v, want its child's red", c)
			}
			if c := img.RGBAAt(50, 50); redPx(c) {
				t.Errorf("where the element was before its pose: %v", c)
			}
		})
	}
}

// A path a posed element clips to inside its Overflow shows: the clip
// and the path are in the same space.
func TestPosedClipPath(t *testing.T) {
	img := Render(func() {
		Column().Style(style.Background(gWhite), style.Align(style.Start)).Children(func() {
			Box().Style(style.Width(100), style.Height(100), style.Overflow(style.Clip), style.X(150)).Children(func() {
				sized(100, 100, style.Attr{}).Draw(func(p *Painter, r Rect) {
					var path Path
					path.MoveTo(r.X, r.Y).LineTo(r.X+r.W, r.Y).LineTo(r.X+r.W, r.Y+r.H).LineTo(r.X, r.Y+r.H).Close()
					p.ClipPath(&path, func() { p.Fill(r, gRed, 0) })
				})
			})
		})
	}, 300, 120, 1)
	if c := img.RGBAAt(200, 50); !redPx(c) {
		t.Errorf("inside the posed element: %v, want the red it clips", c)
	}
}

// Stale clip masks are swept at most once a paint: entries from the
// previous paint survive one sweep, a second miss in the same paint
// does not sweep again, and the next paint's sweep takes them.
func TestKeptMaskSweepsOncePerPaint(t *testing.T) {
	e := &engine{paints: 2}
	ps := e.pathState()
	ps.clips = map[uint64]*pathClip{1: {used: 0}, 2: {used: 1}}
	if e.keptMask(99) != nil {
		t.Fatal("keptMask of a missing key returned an image")
	}
	if _, ok := ps.clips[1]; ok {
		t.Error("stale entry survived the first sweep")
	}
	if _, ok := ps.clips[2]; !ok {
		t.Error("previous paint's entry swept early")
	}
	ps.clips[3] = &pathClip{used: 0}
	e.keptMask(98)
	if _, ok := ps.clips[3]; !ok {
		t.Error("a second sweep in one paint deleted entry 3")
	}
	e.paints = 3
	e.keptMask(97)
	if _, ok := ps.clips[3]; ok {
		t.Error("stale entry survived the next paint's sweep")
	}
	if _, ok := ps.clips[2]; ok {
		t.Error("previous paint's entry survived the next paint's sweep")
	}
}
