package ui

import (
	"math"
	"slices"
	"testing"
	"time"

	"github.com/egoist/mygo/internal/platform"
	"github.com/egoist/mygo/internal/scene"
	"github.com/egoist/mygo/style"
)

// matchTile is the identity of the tiles of these tests.
type matchTile struct{ id int }

// flying flies over 100 ms, along a line, to read how far things went.
var flying = &Transition{Animation: lin100, Match: matchTile{1}, Fly: true}

// boxAt is a style placing an element at x, y in its parent, w×h.
func boxAt(x, y, w, h float32) style.Attr {
	return style.Of(style.Position(style.Absolute), style.Left(x), style.Top(y), style.Width(w), style.Height(h))
}

// with returns s with more's attributes after its own.
func with(s, more style.Attr) style.Attr { return style.Of(s, more) }

// leaving reports whether ref, made before, still shows as it leaves.
func leaving(tt *Tester, ref movingRef) bool {
	return tt.e.alive(ref.id, ref.gen) && tt.e.leaves(ref.id)
}

// refOf returns a reference to the node labeled s.
func refOf(tt *Tester, s string) movingRef {
	id := tt.find(s)
	return movingRef{id, tt.e.n(id).gen}
}

// clickNow clicks at p, in the window's DIPs, without a frame after.
func clickNow(tt *Tester, p Point) {
	for _, k := range []platform.SurfaceEventKind{platform.PointerMove, platform.PointerDown, platform.PointerUp} {
		tt.pev(platform.SurfaceEvent{Kind: k, X: float64(p.X), Y: float64(p.Y), Clicks: 1})
	}
}

// flown reports whether id flies over its layer.
func flown(tt *Tester, id nodeID) bool { return tt.e.n(id).lifted }

// flights returns the elements flying over root, in the order they paint.
func flights(tt *Tester, root nodeID) []nodeID {
	t, _ := tt.e.matches.(*matchTable)
	if t == nil {
		return nil
	}
	return slices.Clone(t.lifted(tt.e, root))
}

// opacityOf returns the opacity id shows at.
func opacityOf(tt *Tester, id nodeID) float32 {
	if o, ok := tt.e.paintStyle(id).Opacity.Value(); ok {
		return o
	}
	return 1
}

func TestMatchMovesTheLook(t *testing.T) {
	detail := NewSignal(false)
	tt := NewTester(func() {
		Box().Style(style.Width(400), style.Height(300)).Children(func() {
			Show(detail, func() {
				Box().Label("hero").Style(with(boxAt(100, 100, 200, 100), style.Of(style.Radius(20), style.TextColor(style.RGB(0, 0, 255)), Animate(flying))))
			}, func() {
				Box().Label("thumb").Style(with(boxAt(20, 20, 40, 40), style.Of(style.Radius(4), style.Opacity(0.5), style.TextColor(style.RGB(255, 0, 0)), style.Rotate(90), Animate(flying))))
			})
		})
	}, 400, 300)
	detail.Set(true)
	tt.Frame()
	tt.Advance(34 * time.Millisecond) // 50 ms in
	hero := tt.find("hero")
	st := tt.e.paintStyle(hero)
	if r := tt.e.shownRect(hero); !nearRect(r, Rect{60, 60, 120, 70}) {
		t.Errorf("halfway, the hero is at %v", r)
	}
	if !within(st.Radius, 12, 0.01) {
		t.Errorf("halfway, the hero's corners are %v", st.Radius)
	}
	// Opaque by half the way, crossfading, from the thumbnail's half.
	if o := opacityOf(tt, hero); !within(o, 0.75, 0.01) {
		t.Errorf("halfway, the hero's opacity is %v", o)
	}
	if c := st.TextColor; c.R < 100 || c.B < 100 || c.R > 160 || c.B > 160 {
		t.Errorf("halfway, the hero's text is %v", c)
	}
	if !within(st.Pose.Rotate, 45, 0.5) {
		t.Errorf("halfway, the hero is turned by %v degrees", st.Pose.Rotate)
	}
	settle(tt)
	st = tt.e.paintStyle(hero)
	if st.Radius != 20 || opacityOf(tt, hero) != 1 || st.Pose != (style.Transform{}) || st.TextColor != style.RGB(0, 0, 255) {
		t.Errorf("once over, the hero looks as %v, %v, %+v, %v", st.Radius, st.Opacity, st.Pose, st.TextColor)
	}
}

func TestMatchCrossfades(t *testing.T) {
	detail := NewSignal(false)
	exit := style.Y(50)
	tt := NewTester(func() {
		Box().Style(style.Width(400), style.Height(300)).Children(func() {
			Box().Label("grid").Style(boxAt(0, 0, 200, 200)).Children(func() {
				Show(func() bool { return !detail.Get() }, func() {
					Box().Label("thumb").Style(style.Width(40), style.Height(40), style.Background(style.RGB(255, 0, 0)), Animate(flying), style.Exit(exit)).Children(func() {
						Box().Style(style.Width(20), style.Height(20), style.Background(style.RGB(0, 255, 0)))
					})
				})
			})
			Show(detail, func() {
				Box().Label("hero").Style(with(boxAt(200, 100, 200, 100), style.Of(style.Background(style.RGB(0, 0, 255)), Animate(flying), style.Exit(exit))))
			})
		})
	}, 400, 300)
	thumb := refOf(tt, "thumb")
	detail.Set(true)
	tt.Frame()
	// The thumbnail goes with the hero, not as its Exit says.
	if !leaving(tt, thumb) {
		t.Fatal("the thumbnail does not go with the hero")
	}
	if p := tt.e.paintStyle(thumb.id).Pose; p.Y != 0 {
		t.Errorf("the thumbnail goes as its Exit says: %+v", p)
	}
	// Under the hero, transparent at first, the thumbnail as it was.
	if p := tt.Image().RGBAAt(10, 10); p.G < 250 || p.R > 10 {
		t.Errorf("at first, the thumbnail's content is %v", p)
	}
	tt.Advance(59 * time.Millisecond) // 75 ms in
	hero := tt.find("hero")
	if o := opacityOf(tt, thumb.id); !within(o, 1-0.25/0.45, 0.01) || opacityOf(tt, hero) != 1 {
		t.Fatalf("three quarters of the way, the thumbnail's opacity is %v, the hero's %v", o, opacityOf(tt, hero))
	}
	if a, b := tt.e.shownBox(thumb.id), tt.e.shownBox(hero); !nearRect(a, b) {
		t.Errorf("the thumbnail is at %v, not with the hero at %v", a, b)
	}
	settle(tt)
	if leaving(tt, thumb) {
		t.Error("once over, the thumbnail stays")
	}
	if tt.Animating() {
		t.Error("once over, the window still animates")
	}
}

func TestMatchPaintsOverTheWindow(t *testing.T) {
	detail := NewSignal(false)
	clicked := ""
	tt := NewTester(func() {
		Box().Style(style.Width(300), style.Height(100)).Children(func() {
			Box().Style(with(boxAt(0, 0, 100, 100), style.Overflow(style.Clip))).Children(func() {
				Show(func() bool { return !detail.Get() }, func() {
					Box().Style(with(boxAt(10, 10, 20, 20), style.Of(style.Background(style.RGB(0, 0, 255)), Animate(flying))))
				})
			})
			Box().Style(with(boxAt(150, 0, 150, 100), style.Overflow(style.Clip))).Children(func() {
				Show(detail, func() {
					Box().Label("hero").OnClick(func() { clicked = "hero" }).
						Style(with(boxAt(25, 10, 100, 80), style.Of(style.Background(style.RGB(0, 0, 255)), Animate(flying))))
				})
			})
			// Over both, as later.
			Box().Label("cover").OnClick(func() { clicked = "cover" }).
				Style(with(boxAt(100, 0, 50, 100), style.Background(style.RGB(0, 255, 0))))
		})
	}, 300, 100)
	detail.Set(true)
	tt.Frame()
	tt.Advance(34 * time.Millisecond) // 50 ms in
	// Halfway, at (92.5, 10) 60×50: over the cover, out of b's clip.
	if p := tt.Image().RGBAAt(120, 30); p.B < 250 || p.G > 5 {
		t.Errorf("halfway, the hero shows under the cover or clipped: %v", p)
	}
	// It takes the pointer where it shows.
	for _, c := range []struct {
		at   Point
		want string
	}{{Point{120, 30}, "hero"}, {Point{97, 30}, "hero"}, {Point{120, 80}, "cover"}} {
		clicked = ""
		clickNow(tt, c.at)
		if clicked != c.want {
			t.Errorf("halfway, a click at %v clicks %q, not %q", c.at, clicked, c.want)
		}
	}
	settle(tt)
	if p := tt.Image().RGBAAt(120, 30); p.G < 250 {
		t.Errorf("once over, the cover shows %v", p)
	}
	clicked = ""
	tt.ClickAt(Point{120, 30})
	if clicked != "cover" {
		t.Errorf("once over, a click on the cover clicks %q", clicked)
	}
}

// shownGlyphs returns the glyphs of the last frame where they show, in
// device pixels.
func shownGlyphs(tt *Tester) []scene.Glyph {
	s := tt.scene()
	var out []scene.Glyph
	for _, op := range s.Ops {
		if op.Kind != scene.OpGlyphs {
			continue
		}
		for _, g := range s.Glyphs[op.Start:op.End] {
			if m := s.GlyphTransform(&g); m.Set {
				g.X, g.Y = m.Point(g.X, g.Y)
			}
			if m := op.Transform; m.Set {
				g.X, g.Y = m.Point(g.X, g.Y)
			}
			g.TransformIdx = 0
			out = append(out, g)
		}
	}
	return out
}

func TestMatchMovesItsTextAsOne(t *testing.T) {
	detail := NewSignal(false)
	tr := &Transition{Animation: Snappy, Match: matchTile{1}, Fly: true}
	card := func(x, y float32) {
		Box().Style(with(boxAt(x, y, 120, 40), style.Of(style.Padding(8), Animate(tr)))).Children(func() {
			Text("Hello").Style(style.FontSize(14))
		})
	}
	tt := NewTester(func() {
		Box().Style(style.Width(400), style.Height(300)).Children(func() {
			Show(detail, func() { card(100.2, 100.7) }, func() { card(10.3, 10.6) })
		})
	}, 400, 300)
	tt.SetScale(2)
	detail.Set(true)
	var frames [][]scene.Glyph
	for range 120 {
		tt.Frame()
		if !tt.Animating() {
			break
		}
		frames = append(frames, slices.Clone(tt.scene().Glyphs))
	}
	rest := tt.scene().Glyphs
	if len(frames) < 10 || len(rest) != 5 {
		t.Fatalf("on its way for %d frames, %d glyphs at rest", len(frames), len(rest))
	}
	// On its way, the text of the card and of the copy it came from show
	// each glyph as at rest, whole pixels from where it rests, and move
	// it with the card.
	whole := func(v float32) bool { return within(v, float32(math.Round(float64(v))), 1e-3) }
	for f, gs := range frames {
		for i, g := range gs {
			r := rest[i%5]
			if g.U != r.U || g.V != r.V || g.W != r.W || g.H != r.H || !whole(g.X-r.X) || !whole(g.Y-r.Y) {
				t.Fatalf("frame %d, glyph %d draws %v, %v at %v, %v, not as at rest, %v, %v at %v, %v", f, i, g.U, g.V, g.X, g.Y, r.U, r.V, r.X, r.Y)
			}
		}
	}
}

func TestMatchHidesItsCopyGoingAway(t *testing.T) {
	detail := NewSignal(false)
	page := style.Of(style.Position(style.Absolute), style.Width(style.Fill), style.Height(style.Fill),
		Animate(&Transition{Animation: lin100}), style.Enter(style.Opacity(0)), style.Exit(style.Opacity(0)))
	tt := NewTester(func() {
		Box().Label("stage").Style(style.Width(400), style.Height(300)).Children(func() {
			Show(detail, func() {
				Column().Style(page).Children(func() {
					Box().Label("hero").Style(style.Width(200), style.Height(100), style.Background(style.RGB(0, 0, 255)), Animate(flying))
				})
			}, func() {
				Column().Label("grid").Style(page).Children(func() {
					Box().Label("thumb").Style(style.Width(40), style.Height(40), style.Background(style.RGB(255, 0, 0)), Animate(flying))
				})
			})
		})
	}, 400, 300)
	grid, thumb := refOf(tt, "grid"), refOf(tt, "thumb")
	detail.Set(true)
	tt.Frame()
	tt.Advance(9 * time.Millisecond) // 25 ms in
	if !leaving(tt, grid) {
		t.Fatal("the grid does not go as its Exit says")
	}
	// The grid going away shows the thumbnail only as the copy flying,
	// which goes with the hero.
	if n := tt.e.n(thumb.id); n.gen == thumb.gen && n.flags&flagRemoved == 0 && !flown(tt, thumb.id) {
		t.Error("the grid going away shows the thumbnail, which goes with the hero")
	}
	// The hero shows as its own opacity says, not as its page, coming in,
	// says: about opaque, in the thumbnail's red going to blue, a quarter
	// of the way, rather than faded to the window's background.
	if p := tt.Image().RGBAAt(10, 10); p.R < 150 || p.B < 30 || p.G > 30 {
		t.Errorf("a quarter of the way, the hero shows %v", p)
	}
}

func TestMatchScalesContent(t *testing.T) {
	detail := NewSignal(false)
	tr := &Transition{Animation: lin100, Match: matchTile{1}, Fly: true, ScaleContent: true}
	tt := NewTester(func() {
		Box().Style(style.Width(400), style.Height(300)).Children(func() {
			Show(detail, func() {
				Box().Label("hero").Style(with(boxAt(100, 100, 200, 100), style.Of(style.Radius(20), Animate(tr)))).Children(func() {
					Box().Label("inside").Style(style.Width(200), style.Height(50))
				})
			}, func() {
				Box().Style(with(boxAt(0, 0, 40, 20), Animate(tr)))
			})
		})
	}, 400, 300)
	detail.Set(true)
	tt.Frame()
	tt.Advance(34 * time.Millisecond) // 50 ms in
	hero := tt.find("hero")
	if b := tt.e.shownBox(hero); !nearRect(b, Rect{50, 50, 120, 60}) {
		t.Errorf("halfway, the hero shows at %v", b)
	}
	if w, iw := tt.e.n(hero).w, tt.e.n(tt.find("inside")).w; w != 200 || iw != 200 {
		t.Errorf("halfway, the hero is laid out %v wide, its content %v", w, iw)
	}
	// Its corners halfway from none to 20 as they show, scaled by 0.6.
	if r := tt.e.paintStyle(hero).Radius; !within(r*0.6, 10, 0.01) {
		t.Errorf("halfway, the hero's corners are %v", r)
	}
	settle(tt)
	if b := tt.e.shownBox(hero); b != (Rect{100, 100, 200, 100}) {
		t.Errorf("once over, the hero shows at %v", b)
	}

	// Resizing, as Size animates.
	w := NewSignal[float32](100)
	tt = NewTester(func() {
		Box().Label("box").Style(style.Dynamic(func() style.Attr {
			return style.Of(style.Width(w.Get()), style.Height(50), Animate(&Transition{Animation: lin100, Size: true, ScaleContent: true}))
		}))
	}, 400, 300)
	w.Set(200)
	tt.Frame()
	tt.Advance(34 * time.Millisecond)
	box := tt.find("box")
	if bw, b := tt.e.n(box).w, tt.e.shownBox(box); bw != 200 || !nearRect(b, Rect{0, 0, 150, 50}) {
		t.Errorf("halfway, the box is laid out %v wide, shows at %v", bw, b)
	}
}

func TestRouterTransitionMatch(t *testing.T) {
	r := NewRouter("/")
	r.Transition = PageMatch
	tt := NewTester(func() {
		r.View(func(rt *Route) {
			switch {
			case rt.Match("/"):
				Box().Label("thumb").Style(style.Width(40), style.Height(40), style.Background(style.RGB(255, 0, 0)), Animate(flying))
				Box().Label("other").Style(style.Width(40), style.Height(40), style.Background(style.RGB(0, 255, 0)))
			case rt.Match("/photo"):
				Box().Label("hero").Style(style.Width(200), style.Height(100), style.Background(style.RGB(0, 0, 255)), Animate(flying))
			}
		})
	}, 400, 300)
	r.Push("/photo")
	tt.Frame()
	// From the thumbnail's color.
	if c := tt.e.paintStyle(tt.find("hero")).Background; c.R < 200 || c.B > 55 {
		t.Errorf("appearing, the hero is %v, not the thumbnail's red", c)
	}
	// The match over before the pages faded into each other, the
	// thumbnail of the page going away shows no more over the hero.
	tt.Advance(134 * time.Millisecond)
	if flown(tt, tt.find("hero")) {
		t.Fatal("once over, the hero still flies")
	}
	if p := tt.Image().RGBAAt(20, 20); p.B < 200 || p.R > 55 {
		t.Errorf("once over, the hero shows %v, the thumbnail of the page going away over it", p)
	}
	// And back.
	settle(tt)
	r.Back()
	tt.Frame()
	if c := tt.e.paintStyle(tt.find("thumb")).Background; c.B < 200 || c.R > 55 {
		t.Errorf("back, the thumbnail is %v, not the hero's blue", c)
	}
	if !flown(tt, tt.find("thumb")) {
		t.Error("back, the thumbnail of the page kept does not fly from the hero")
	}
}

func TestMatchInsideMatch(t *testing.T) {
	detail := NewSignal(false)
	name := &Transition{Animation: lin100, Match: title{}, Fly: true}
	tt := NewTester(func() {
		Box().Style(style.Width(400), style.Height(300)).Children(func() {
			Show(detail, func() {
				Column().Style(style.Position(style.Absolute), style.Left(100), style.Top(50)).Children(func() {
					Box().Label("hero").Style(style.Width(200), style.Height(100), style.Background(style.RGB(0, 0, 255)), Animate(flying))
					Text("Ocean").Label("big").Style(style.FontSize(24), Animate(name))
				})
			}, func() {
				Column().Label("thumb").Style(style.Width(80), style.Height(80), style.Background(style.RGB(255, 0, 0)), Animate(flying)).Children(func() {
					Text("Ocean").Label("small").Style(Animate(name))
				})
			})
		})
	}, 400, 300)
	thumb, small := refOf(tt, "thumb"), refOf(tt, "small")
	detail.Set(true)
	tt.Frame()
	// The tile's copy, the hero over it, the title's copy, which the
	// tile's copy shows no more, and the title over it.
	order := flights(tt, tt.e.root)
	want := []nodeID{thumb.id, tt.find("hero"), small.id, tt.find("big")}
	if !slices.Equal(order, want) {
		t.Errorf("on the way, %v paint over the window, not %v", order, want)
	}
}

// A Match without Fly moves the element appearing as it did before Fly:
// its box and colors, in its parent, the other going as its Exit says.
func TestMatchWithoutFly(t *testing.T) {
	detail := NewSignal(false)
	tr := &Transition{Animation: lin100, Match: matchTile{1}}
	exit := style.Y(50)
	tt := NewTester(func() {
		Box().Style(style.Width(400), style.Height(300)).Children(func() {
			Box().Style(boxAt(0, 0, 200, 200)).Children(func() {
				Show(func() bool { return !detail.Get() }, func() {
					Box().Label("thumb").Style(style.Width(40), style.Height(40), style.Radius(4), style.Opacity(0.5), style.Background(style.RGB(255, 0, 0)), Animate(tr), style.Exit(exit))
				})
			})
			Box().Style(with(boxAt(200, 100, 200, 100), style.Overflow(style.Clip))).Children(func() {
				Show(detail, func() {
					Box().Label("hero").Style(style.Width(200), style.Height(100), style.Radius(20), style.Background(style.RGB(0, 0, 255)), Animate(tr))
				})
			})
		})
	}, 400, 300)
	thumb := refOf(tt, "thumb")
	detail.Set(true)
	tt.Frame()
	if !leaving(tt, thumb) {
		t.Error("the thumbnail does not go as its Exit says")
	}
	hero := tt.find("hero")
	if c := tt.e.paintStyle(hero).Background; c != style.RGB(255, 0, 0) {
		t.Errorf("appearing, the hero's background is %v, not the thumbnail's red", c)
	}
	tt.Advance(34 * time.Millisecond) // 50 ms in
	if b := tt.e.shownBox(hero); !nearRect(b, Rect{100, 50, 120, 70}) {
		t.Errorf("halfway, the hero shows at %v", b)
	}
	if st := tt.e.paintStyle(hero); flown(tt, hero) || st.Radius != 20 || opacityOf(tt, hero) != 1 {
		t.Errorf("halfway, the hero flies: flying %v, corners %v, opacity %v", flown(tt, hero), st.Radius, st.Opacity)
	}
	// In its parent's clip.
	if p := tt.Image().RGBAAt(150, 80); p.B > 200 && p.R < 100 {
		t.Errorf("halfway, the hero shows out of its parent's clip: %v", p)
	}
	if p := tt.Image().RGBAAt(210, 110); p.R < 50 || p.B < 50 {
		t.Errorf("halfway, the hero shows %v, not between red and blue", p)
	}
}

// An element flying in an overlay goes over it, and takes the pointer
// there; one in the window's content goes under the overlays.
func TestFlyInItsLayer(t *testing.T) {
	open := NewSignal(false)
	clicked := ""
	tt := NewTester(func() {
		Box().Style(style.Width(300), style.Height(200)).Children(func() {
			Show(func() bool { return !open.Get() }, func() {
				Box().Style(with(boxAt(10, 10, 20, 20), style.Of(style.Background(style.RGB(0, 0, 255)), Animate(flying))))
			})
		})
		Show(open, func() {
			Overlay(func() {
				// A backdrop over the window, and the hero on it.
				Box().Style(with(boxAt(0, 0, 300, 200), style.Background(style.RGB(0, 255, 0)))).Children(func() {
					Box().OnClick(func() { clicked = "hero" }).
						Style(with(boxAt(150, 100, 100, 80), style.Of(style.Background(style.RGB(0, 0, 255)), Animate(flying))))
				})
			})
		})
	}, 300, 200)
	open.Set(true)
	tt.Frame()
	tt.Advance(34 * time.Millisecond)
	// Halfway, at (80, 55) 60×50, over the backdrop.
	if p := tt.Image().RGBAAt(110, 80); p.B < 250 || p.G > 5 {
		t.Errorf("halfway, the hero shows under its overlay: %v", p)
	}
	clickNow(tt, Point{110, 80})
	if clicked != "hero" {
		t.Errorf("halfway, a click on the hero clicks %q", clicked)
	}

	clicked = ""
	open = NewSignal(false)
	tt = NewTester(func() {
		Box().Style(style.Width(300), style.Height(200)).Children(func() {
			Show(open, func() {
				Box().OnClick(func() { clicked = "hero" }).
					Style(with(boxAt(150, 100, 100, 80), style.Of(style.Background(style.RGB(0, 0, 255)), Animate(flying))))
			}, func() {
				Box().Style(with(boxAt(10, 10, 20, 20), style.Of(style.Background(style.RGB(0, 0, 255)), Animate(flying))))
			})
		})
		Overlay(func() {
			Box().OnClick(func() { clicked = "cover" }).Style(with(boxAt(100, 0, 20, 200), style.Background(style.RGB(0, 255, 0))))
		})
	}, 300, 200)
	open.Set(true)
	tt.Frame()
	tt.Advance(34 * time.Millisecond)
	if p := tt.Image().RGBAAt(110, 80); p.G < 250 || p.B > 5 {
		t.Errorf("halfway, the hero shows over an overlay: %v", p)
	}
	clickNow(tt, Point{110, 80})
	if clicked != "cover" {
		t.Errorf("halfway, a click on the overlay over the hero clicks %q", clicked)
	}
}

// An element removed on its way with the element around it, which goes
// as its Exit says, flies on in that one's copy: from where it showed to
// where that copy has it, fading as it fades.
func TestFlyRemovedOnItsWay(t *testing.T) {
	stage := NewSignal(0)
	page := with(boxAt(100, 100, 200, 100), style.Of(Animate(&Transition{Animation: Animation{Duration: 200 * time.Millisecond, Ease: Linear}}), style.Exit(style.Opacity(0))))
	tt := NewTester(func() {
		Box().Style(style.Width(400), style.Height(300)).Children(func() {
			Show(func() bool { return stage.Get() == 0 }, func() {
				Box().Style(with(boxAt(10, 10, 20, 20), style.Of(style.Background(style.RGB(255, 0, 0)), Animate(flying))))
			})
			Show(func() bool { return stage.Get() == 1 }, func() {
				Box().Style(page).Children(func() {
					Box().Label("hero").Style(style.Width(200), style.Height(100), style.Background(style.RGB(0, 0, 255)), Animate(flying))
				})
			})
		})
	}, 400, 300)
	stage.Set(1)
	tt.Frame()
	tt.Advance(34 * time.Millisecond) // 50 ms in
	hero := refOf(tt, "hero")
	halfway := tt.e.shownBox(hero.id)
	if !nearRect(halfway, Rect{55, 55, 110, 60}) {
		t.Fatalf("halfway, the hero shows at %v", halfway)
	}
	stage.Set(2)
	if b := tt.e.shownBox(hero.id); !leaving(tt, hero) || !flown(tt, hero.id) || !nearRect(b, halfway) {
		t.Fatalf("gone, the hero does not fly on from where it was, %v: at %v, leaving %v", halfway, b, leaving(tt, hero))
	}
	tt.Advance(9 * time.Millisecond) // 75 ms in, 25 ms of the page's exit
	// Three quarters of the way, as the page has faded by an eighth.
	if b := tt.e.shownBox(hero.id); !nearRect(b, Rect{77.5, 77.5, 155, 80}) {
		t.Errorf("three quarters of the way, the hero shows at %v", b)
	}
	if p := tt.Image().RGBAAt(155, 117); p.B < 150 || p.G > 60 {
		t.Errorf("three quarters of the way, the hero shows %v", p)
	}
	tt.Advance(34 * time.Millisecond)
	// There, it goes on as the page goes.
	if flown(tt, hero.id) {
		t.Error("there, the hero still flies")
	}
	if b := tt.e.shownBox(hero.id); !nearRect(b, Rect{100, 100, 200, 100}) || opacityOf(tt, hero.id) != 1 {
		t.Errorf("there, the hero shows at %v, at opacity %v", b, opacityOf(tt, hero.id))
	}
	if p := tt.Image().RGBAAt(200, 150); p.B < 150 || p.R > 120 || p.G > 120 {
		t.Errorf("there, the page shows %v, not the hero fading with it", p)
	}
}

// Elements flying go from where the elements around the one they came
// from show it to their own place.
func TestFlyFromTransformedElements(t *testing.T) {
	detail := NewSignal(false)
	tt := NewTester(func() {
		Box().Style(style.Width(400), style.Height(300)).Children(func() {
			Show(detail, func() {
				Box().Label("hero").Style(with(boxAt(200, 100, 100, 100), style.Of(style.Background(style.RGB(0, 0, 255)), Animate(flying))))
			}, func() {
				// Shown at half its size, from the top left corner.
				Box().Style(with(boxAt(0, 0, 300, 300), style.Pose(style.Transform{Scale: 0.5, OriginX: style.Frac(0), OriginY: style.Frac(0)}))).Children(func() {
					Box().Label("thumb").Style(with(boxAt(100, 100, 40, 40), style.Of(style.Background(style.RGB(255, 0, 0)), Animate(flying))))
				})
			})
		})
	}, 400, 300)
	thumb := refOf(tt, "thumb")
	if b := tt.e.shownBox(thumb.id); !nearRect(b, Rect{50, 50, 20, 20}) {
		t.Fatalf("the thumbnail shows at %v", b)
	}
	detail.Set(true)
	tt.Frame()
	hero := tt.find("hero")
	for _, id := range []nodeID{thumb.id, hero} {
		if b := tt.e.shownBox(id); !nearRect(b, Rect{50, 50, 20, 20}) {
			t.Errorf("appearing, %d shows at %v, not where the thumbnail was", id, b)
		}
	}
	settle(tt)
	if b := tt.e.shownBox(hero); b != (Rect{200, 100, 100, 100}) {
		t.Errorf("once over, the hero shows at %v", b)
	}
}

// Elements flying paint in the theme of the Themed around them, and the
// copy of the one they came from in that one's.
func TestFlyKeepsItsTheme(t *testing.T) {
	theme := *LightTheme()
	theme.Accent, theme.Text = style.RGB(255, 0, 255), style.RGB(0, 128, 0)
	accent := func(p *Painter, r Rect) { p.Fill(r, p.Theme().Accent, 0) }
	detail := NewSignal(false)
	tt := NewTester(func() {
		Current().SetTheme(DarkTheme())
		Themed(&theme).Style(style.Width(400), style.Height(300), style.Background(style.Transparent)).Children(func() {
			Show(detail, func() {
				Box().Label("hero").Style(with(boxAt(200, 100, 100, 100), Animate(flying))).Children(func() {
					Box().Style(style.Width(100), style.Height(100)).Draw(accent)
				})
			}, func() {
				Box().Label("thumb").Style(with(boxAt(10, 10, 40, 40), Animate(flying))).Children(func() {
					Box().Style(style.Width(40), style.Height(40)).Draw(accent)
				})
			})
		})
	}, 400, 300)
	thumb := refOf(tt, "thumb")
	detail.Set(true)
	tt.Frame()
	// The thumbnail's copy, under the hero, transparent at first.
	if !leaving(tt, thumb) || !flown(tt, thumb.id) {
		t.Fatal("the thumbnail's copy does not fly")
	}
	if p := tt.Image().RGBAAt(20, 20); p.R < 250 || p.G > 5 || p.B < 250 {
		t.Errorf("appearing, the thumbnail's copy paints %v, not in its Themed's theme", p)
	}
	tt.Advance(34 * time.Millisecond)
	if p := tt.Image().RGBAAt(120, 70); p.R < 250 || p.G > 5 || p.B < 250 {
		t.Errorf("halfway, the hero paints %v, not in its Themed's theme", p)
	}
}

func TestMorphMovesAsOne(t *testing.T) {
	detail := NewSignal(false)
	tr := &Transition{Animation: Snappy, Match: title{}, Fly: true}
	morph := ContentTransition{Morph: true}
	tt := NewTester(func() {
		Box().Style(style.Width(400), style.Height(300)).Children(func() {
			Show(detail, func() {
				Text("Daily").Label("big").Style(style.Position(style.Absolute), style.Left(100.2), style.Top(100.7), style.FontSize(24), Animate(tr)).ContentTransition(morph)
			}, func() {
				Text("Daily deals").Style(style.Position(style.Absolute), style.Left(10.3), style.Top(10.6), style.FontSize(12), Animate(tr)).ContentTransition(morph)
			})
		})
	}, 400, 300)
	tt.SetScale(2)
	detail.Set(true)
	tt.Frame()
	big := tt.find("big")
	cm := tt.e.ext[big].more.content.(*contentMotion)
	var frames [][]scene.Glyph
	fading := 0
	for range 120 {
		tt.Frame()
		if !flown(tt, big) {
			break
		}
		if !cm.morphing {
			t.Fatal("on its way, the title no longer morphs")
		}
		gs := tt.scene().Glyphs
		frames = append(frames, slices.Clone(gs))
		if len(gs) == 10 {
			fading++
		}
	}
	if fading == 0 || len(frames) < 10 {
		t.Fatalf("on its way for %d frames, %d fading", len(frames), fading)
	}
	settle(tt)
	if cm.morphing {
		t.Fatal("once there, the title still morphs")
	}
	// Each glyph drawn on the way as at rest is placed where it rests,
	// frame after frame, and moved from there: as the text at rest draws
	// it, where the system draws glyphs one by one, as the way's last frame
	// where it joins those whose edges touch (Pango's cairo).
	rest, same := tt.scene().Glyphs, 0
	if tt.e.text.JoinsGlyphs() {
		rest = frames[len(frames)-1]
		rest = rest[len(rest)-5:]
	}
	for _, gs := range frames {
		for i, g := range gs[len(gs)-5:] {
			if g.U != rest[i].U || g.V != rest[i].V || g.W != rest[i].W || g.H != rest[i].H {
				continue
			}
			same++
			if g.X != rest[i].X || g.Y != rest[i].Y {
				t.Errorf("drawn as at rest, glyph %d is placed at %v, %v, not at %v, %v", i, g.X, g.Y, rest[i].X, rest[i].Y)
			}
		}
	}
	if same < 5 {
		t.Errorf("%d glyphs drew as at rest on the way", same)
	}
	sc := tt.scene()
	for i, g := range sc.Glyphs {
		if sc.GlyphTransform(&g).Set {
			t.Errorf("at rest, glyph %d is transformed", i)
		}
	}
}

func TestMorphInsideMatch(t *testing.T) {
	detail := NewSignal(false)
	name := &Transition{Animation: lin100, Match: title{}, Fly: true}
	morph := ContentTransition{Morph: true}
	tt := NewTester(func() {
		Box().Style(style.Width(400), style.Height(300)).Children(func() {
			Show(detail, func() {
				Column().Style(style.Position(style.Absolute), style.Left(100), style.Top(50)).Children(func() {
					Box().Label("hero").Style(style.Width(200), style.Height(100), style.Background(style.RGB(0, 0, 255)), Animate(flying))
					Text("Ocean at dusk").Label("big").Style(style.FontSize(24), Animate(name)).ContentTransition(morph)
				})
			}, func() {
				Column().Label("thumb").Style(style.Width(80), style.Height(80), style.Background(style.RGB(255, 0, 0)), Animate(flying)).Children(func() {
					Text("Ocean").Label("small").Style(Animate(name)).ContentTransition(morph)
				})
			})
		})
	}, 400, 300)
	thumb := refOf(tt, "thumb")
	detail.Set(true)
	tt.Frame()
	// The tile's copy, the hero over it, and the title, whose characters
	// move out of the copy, which shows them no more.
	order := flights(tt, tt.e.root)
	want := []nodeID{thumb.id, tt.find("hero"), tt.find("big")}
	if !slices.Equal(order, want) {
		t.Errorf("on the way, %v paint over the window, not %v", order, want)
	}
	if n, _ := paintedGlyphs(tt); n > len("Ocean at dusk") {
		t.Errorf("%d glyphs paint, the small title's among them", n)
	}
}

// A text morphing on its way, removed with the view around it, which goes
// as its Exit says, morphs on in that view's copy.
func TestMorphRemovedOnItsWay(t *testing.T) {
	stage := NewSignal(0)
	tr := &Transition{Animation: lin100, Match: title{}, Fly: true}
	page := style.Of(style.Position(style.Absolute), style.Left(100), style.Top(100),
		Animate(&Transition{Animation: Animation{Duration: 200 * time.Millisecond, Ease: Linear}}), style.Exit(style.Opacity(0)))
	morph := ContentTransition{Morph: true, Animation: lin100}
	tt := NewTester(func() {
		Box().Style(style.Width(400), style.Height(300)).Children(func() {
			Show(func() bool { return stage.Get() == 0 }, func() {
				Text("Ocean").Style(style.Position(style.Absolute), style.Left(10), style.Top(10), style.FontSize(12), Animate(tr)).ContentTransition(morph)
			})
			Show(func() bool { return stage.Get() == 1 }, func() {
				Column().Style(page).Children(func() {
					Text("Ocean at dusk").Label("big").Style(style.FontSize(24), Animate(tr)).ContentTransition(morph)
				})
			})
		})
	}, 400, 300)
	stage.Set(1)
	tt.Frame()
	tt.Advance(34 * time.Millisecond)
	big := refOf(tt, "big")
	was := shown(tt)
	stage.Set(2)
	tt.Frame()
	if !leaving(tt, big) || !flown(tt, big.id) {
		t.Fatal("gone, the title does not fly on")
	}
	// Its characters go on to where they rest.
	tt.Advance(9 * time.Millisecond)
	is := shown(tt)
	if len(is) == 0 || len(was) == 0 || is[0].x <= was[0].x+1 || is[0].y <= was[0].y+1 {
		t.Errorf("the title's characters do not go on: the first was at %v, is at %v", was, is)
	}
	tt.Advance(100 * time.Millisecond)
	if flown(tt, big.id) {
		t.Error("there, the title still flies")
	}
}

// magicMoveScene is a grid of n tiles with titles, in a scroll view, that
// opens one into a detail view, the tile and its title moving into the
// view's hero and heading while the rest fades, as the gallery's Magic
// Move card does: matched, flying, the titles morphing, or, unmatched,
// only fading. open is the tile open, -1 for none.
func magicMoveScene(n int, open *Signal[int], match, fly, morph bool) func() {
	type tile struct{ i int }
	type heading struct{ i int }
	fade := style.Of(style.Position(style.Absolute), style.Width(style.Fill), style.Height(style.Fill),
		Animate(&Transition{Animation: Animation{Duration: 300 * time.Millisecond}}),
		style.Enter(style.Opacity(0)), style.Exit(style.Opacity(0)))
	transitions := func(i int) (*Transition, *Transition) {
		a := Animation{Duration: 300 * time.Millisecond}
		tileTr, titleTr := &Transition{Animation: a}, &Transition{Animation: a}
		if match {
			tileTr.Match, titleTr.Match = tile{i}, heading{i}
			tileTr.Fly, titleTr.Fly, titleTr.ScaleContent = fly, fly, fly && !morph
		}
		return tileTr, titleTr
	}
	var content ContentTransition
	if morph {
		content = ContentTransition{Morph: true}
	}
	color := func(i int) style.Color {
		return style.RGB(uint8(40+i*37%180), uint8(80+i*13%150), uint8(120+i*29%120))
	}
	return func() {
		Box().Style(style.Width(style.Fill), style.Height(style.Fill), style.Background(style.RGB(246, 247, 249))).Children(func() {
			Show(func() bool { return open.Get() < 0 }, func() {
				Column().Style(fade).Children(func() {
					ScrollView().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
						Box().Style(style.Columns(style.Repeat(6, style.Fr(1))), style.Gap(12), style.Padding(12)).Children(func() {
							for i := range n {
								tileTr, titleTr := transitions(i)
								Column().Style(style.Height(90), style.Padding(8), style.Justify(style.End), style.Radius(12), style.Background(color(i)), Animate(tileTr)).Children(func() {
									Textf("Tile %d", i).Style(style.FontSize(12), style.FontWeight(style.Bold), style.TextColor(style.RGB(255, 255, 255)), Animate(titleTr)).ContentTransition(content)
								})
							}
						})
					})
				})
			}, func() {
				Dynamic(func() {
					i := open.Get()
					tileTr, titleTr := transitions(i)
					Column().Style(with(fade, style.Of(style.Padding(24), style.Gap(16)))).Children(func() {
						Box().Style(style.Height(320), style.Radius(16), style.Background(color(i)), Animate(tileTr))
						Textf("Tile %d at dusk", i).Style(style.FontSize(28), style.FontWeight(style.Bold), Animate(titleTr)).ContentTransition(content)
						Text("The light goes from the sea to the sky as the sun sets behind the hills, and the boats come in.")
					})
				})
			})
		})
	}
}

// TestMagicMoveScene checks the benchmark's scene flies its elements, in
// and back.
func TestMagicMoveScene(t *testing.T) {
	open := NewSignal(-1)
	tt := NewTester(magicMoveScene(60, open, true, true, false), 800, 600)
	for _, to := range []int{7, -1} {
		open.Set(to)
		flew := 0
		for range 18 {
			tt.Frame()
			if len(flights(tt, tt.e.root)) > 0 {
				flew++
			}
		}
		if flew < 15 {
			t.Errorf("to %d, elements flew in %d frames of 18", to, flew)
		}
		settle(tt)
	}
}

// BenchmarkMagicMove lays out and paints the frames of a grid of 60 tiles
// opening one into a detail view and closing it every 18 frames, the 300
// ms the transitions take, with the views' shared elements moving
// (match), flying (fly), flying with the titles morphing (morph), or the
// views only fading.
func BenchmarkMagicMove(b *testing.B) {
	for _, sc := range []struct {
		name              string
		match, fly, morph bool
	}{{"toggle", false, false, false}, {"toggle_match", true, false, false}, {"toggle_fly", true, true, false}, {"toggle_morph", true, true, true}} {
		b.Run(sc.name, func(b *testing.B) {
			open := NewSignal(-1)
			tt := NewTester(magicMoveScene(60, open, sc.match, sc.fly, sc.morph), 800, 600)
			frame := 0
			b.ReportAllocs()
			for b.Loop() {
				frame++
				if frame%18 == 0 {
					if open.Peek() < 0 {
						open.Set(frame / 18 * 7 % 60)
					} else {
						open.Set(-1)
					}
				}
				tt.Frame()
			}
		})
	}
}

// An element flying from another turns the short way round, in 2D and in
// 3D: from 170 degrees to -170 through 180, not through 0.
func TestMatchTurnsTheShortWay(t *testing.T) {
	detail := NewSignal(false)
	tt := NewTester(func() {
		Box().Style(style.Width(400), style.Height(300)).Children(func() {
			Show(detail, func() {
				Box().Label("hero").Style(with(boxAt(100, 100, 100, 100), style.Of(style.Pose(style.Transform{Rotate: -170, RotateY: -170}), Animate(flying))))
			}, func() {
				Box().Label("thumb").Style(with(boxAt(100, 100, 100, 100), style.Of(style.Pose(style.Transform{Rotate: 170, RotateY: 170}), Animate(flying))))
			})
		})
	}, 400, 300)
	detail.Set(true)
	tt.Frame()
	tt.Advance(34 * time.Millisecond) // 50 ms in
	hero := tt.find("hero")
	turned := func(deg float32) float32 { return float32(math.Mod(math.Mod(float64(deg), 360)+360, 360)) }
	p := tt.e.paintStyle(hero).Pose
	if !within(turned(p.Rotate), 180, 0.5) || !within(turned(p.RotateY), 180, 0.5) {
		t.Errorf("halfway, the hero is turned by %v and %v degrees in 3D, not 180: the long way round", p.Rotate, p.RotateY)
	}
	settle(tt)
	if p := tt.e.paintStyle(hero).Pose; p != (style.Transform{Rotate: -170, RotateY: -170}) {
		t.Errorf("once over, the hero is posed %+v", p)
	}
}

// TestFlyInsideOneThatGlides: an element flying inside one the layout
// moves, which glides to its new place, stays where it shows and goes on
// from there, rather than showing a frame across the window by what the
// layout moved the one around it.
func TestFlyInsideOneThatGlides(t *testing.T) {
	detail := NewSignal(false)
	left := NewSignal[float32](0)
	glides := &Transition{Animation: lin100, Position: true}
	tt := NewTester(func() {
		Box().Style(style.Width(600), style.Height(300)).Children(func() {
			Box().Label("cell").Style(style.Position(style.Absolute), style.Left(left.Get), style.Top(0), style.Width(300), style.Height(300), Animate(glides)).Children(func() {
				Show(detail, func() {
					Box().Label("hero").Style(with(boxAt(100, 100, 40, 40), Animate(flying)))
				}, func() {
					Box().Label("thumb").Style(with(boxAt(20, 20, 40, 40), Animate(flying)))
				})
			})
		})
	}, 600, 300)
	detail.Set(true)
	tt.Frame()
	tt.Advance(34 * time.Millisecond) // 50 ms in
	hero := tt.find("hero")
	was := tt.e.shownRect(hero)
	if !nearRect(was, Rect{60, 60, 40, 40}) {
		t.Fatalf("halfway, the hero is at %v", was)
	}
	left.Set(200)
	tt.Frame()
	// A frame further on its way, 16 of its 100 ms: 12.8 of the 80 each way.
	if now := tt.e.shownRect(hero); !flown(tt, hero) || !nearRect(now, Rect{72.8, 72.8, 40, 40}) {
		t.Errorf("as the cell is moved by 200, the hero goes from %v to %v (flying %v)", was, now, flown(tt, hero))
	}
	settle(tt)
	if r := tt.e.shownRect(hero); !nearRect(r, Rect{300, 100, 40, 40}) || flown(tt, hero) {
		t.Errorf("once over, the hero is at %v (flying %v)", r, flown(tt, hero))
	}
}
