package ui

import (
	"math"
	"slices"
	"testing"
	"time"

	"github.com/egoist/mygo/style"
)

// The tests of elements coming and going from before 1.0
// (docs/rfc/pre-1.0-tests/motion.md).

// lin100ms goes at one speed over 100 ms.
var lin100ms = Animation{Duration: 100 * time.Millisecond, Ease: Linear}

// leftOf returns the left of id as it shows.
func leftOf(tt *Tester, id nodeID) float32 { return tt.e.windowRect(tt.e.shownBox(id)).X }

// topOf returns the top of id as it shows.
func topOf(tt *Tester, id nodeID) float32 { return tt.e.windowRect(tt.e.shownBox(id)).Y }

// leavingIn returns the nodes leaving under p, in order.
func leavingIn(tt *Tester, p nodeID) []nodeID {
	var out []nodeID
	var walk func(nodeID)
	walk = func(g nodeID) {
		for c := tt.e.n(g).first; c != 0; c = tt.e.n(c).next {
			n := tt.e.n(c)
			if n.kind == kindGroup {
				walk(c)
				continue
			}
			if n.flags&flagExiting != 0 && n.flags&flagRemoved == 0 {
				out = append(out, c)
			}
		}
	}
	walk(p)
	return out
}

// TestTransitionEntersScaledAndTurned checks an Enter that scales and
// turns, and an Exit that scales.
func TestTransitionEntersScaledAndTurned(t *testing.T) {
	show := NewSignal(false)
	var pop Element
	tt := NewTester(func() {
		Box().Style(style.Width(200), style.Height(200)).Children(func() {
			Show(show, func() {
				pop = Box().Style(style.Width(40), style.Height(40), Animate(&Transition{Animation: lin100ms}),
					style.Enter(style.Scale(0.5), style.Rotate(90)),
					style.Exit(style.Scale(2), style.Opacity(0)))
			})
		})
	}, 200, 200)
	show.Set(true)
	tt.Frame()
	id := pop.node()
	// A frame in (it comes in from the change): about half its size,
	// turned by about 90°.
	if m, ok := tt.e.matrixOf(id, tt.e.absRect(id)); !ok || math.Abs(float64(m.A)) > 0.2 || m.B < 0.45 || m.B > 0.65 {
		t.Fatalf("entering, the box shows as %+v", m)
	}
	tt.Advance(18 * time.Millisecond)
	if b := pop.Bounds(); b.W <= 30 || b.W >= 60 {
		t.Errorf("halfway in, the box is %v wide", b.W)
	}
	untilRest(t, tt)
	if _, ok := tt.e.matrixOf(id, tt.e.absRect(id)); ok {
		t.Error("in, the box is still transformed")
	}
	show.Set(false)
	tt.Advance(34 * time.Millisecond)
	if m, ok := tt.e.matrixOf(id, tt.e.absRect(id)); !ok || m.A < 1.4 || m.A > 1.6 {
		t.Fatalf("halfway out, the box shows as %+v", m)
	}
}

// TestTransitionMatchesElements checks an element of a Match coming from
// where the other showed, laid out at its size on the way rather than
// scaled, and back; and, with less motion, showing where it is.
func TestTransitionMatchesElements(t *testing.T) {
	detail := NewSignal(false)
	tr := &Transition{Animation: lin100ms, Match: photo{7}}
	var thumb, hero Element
	tt := NewTester(func() {
		Box().Style(style.Width(400), style.Height(300)).Children(func() {
			Show(detail, func() {
				Box().Style(style.Position(style.Absolute), style.Left(100), style.Top(100), style.Width(200), style.Height(100)).Children(func() {
					hero = Box().Style(style.Width(200), style.Height(100), style.Background(style.RGB(0, 0, 255)), Animate(tr))
				})
			}, func() {
				Box().Style(style.Position(style.Absolute), style.Left(20), style.Top(30), style.Width(100), style.Height(100)).Children(func() {
					thumb = Box().Style(style.Width(40), style.Height(20), style.Background(style.RGB(255, 0, 0)), Animate(tr))
				})
			})
		})
	}, 400, 300)
	detail.Set(true)
	tt.Frame()
	h := hero.node()
	if b := tt.e.shownRect(h); !nearRect(b, Rect{20, 30, 40, 20}) {
		t.Fatalf("appearing, the hero shows at %v, not where the thumbnail was", b)
	}
	if p := tt.Image().RGBAAt(30, 35); p.R < 200 || p.B > 50 {
		t.Errorf("appearing, the hero is %v, not the thumbnail's red", p)
	}
	tt.Advance(34 * time.Millisecond)
	if b := tt.e.shownRect(h); !nearRect(b, Rect{60, 65, 120, 60}) {
		t.Errorf("halfway, the hero shows at %v", b)
	}
	if c := tt.e.paintStyle(h).Background; c.R < 60 || c.B < 60 {
		t.Errorf("halfway, the hero's background is %v, not between red and blue", c)
	}
	if r := tt.e.absRect(h); r.W < 110 || r.W > 130 {
		t.Errorf("halfway, the hero is laid out %v wide, not at its size on the way", r.W)
	}
	untilRest(t, tt)
	if b := tt.e.shownRect(h); b != (Rect{100, 100, 200, 100}) {
		t.Errorf("once over, the hero shows at %v", b)
	}
	if p := tt.Image().RGBAAt(150, 150); p.B < 250 {
		t.Errorf("once over, the hero is %v", p)
	}
	// And back.
	detail.Set(false)
	tt.Frame()
	if b := tt.e.shownRect(thumb.node()); !nearRect(b, Rect{100, 100, 200, 100}) {
		t.Errorf("back, the thumbnail shows at %v", b)
	}
	untilRest(t, tt)
	// Without motion, it shows where it is.
	tt.SetReduceMotion(true)
	detail.Set(true)
	tt.Frame()
	if b := tt.e.shownRect(hero.node()); b != (Rect{100, 100, 200, 100}) {
		t.Errorf("without motion, the hero shows at %v", b)
	}
}

// TestTransitionWithoutMotionFades checks that with less motion an
// element coming and going with a pose fades in place, one collapsing
// shows at once, and colors still fade.
func TestTransitionWithoutMotionFades(t *testing.T) {
	show := NewSignal(false)
	tr := &Transition{Animation: lin100ms}
	var fade, fold Element
	tt := NewTester(func() {
		Box().Style(style.Width(200), style.Height(200)).Children(func() {
			Box().Style(style.Dynamic(func() style.Attr {
				bg := style.RGB(0, 0, 255)
				if show.Get() {
					bg = style.RGB(255, 0, 0)
				}
				return style.Of(style.Width(50), style.Height(50), style.Background(bg), Animate(tr))
			}))
			Show(show, func() {
				fade = Box().Style(style.Width(20), style.Height(20), Animate(tr),
					style.Enter(style.Y(30), style.Opacity(0)), style.Exit(style.Y(30), style.Opacity(0)))
				fold = Box().Style(style.Width(20), style.Height(20), Animate(tr), style.Enter(style.Collapse(true)))
			})
		})
	}, 200, 200)
	tt.SetReduceMotion(true)
	show.Set(true)
	tt.Advance(34 * time.Millisecond)
	st := tt.e.paintStyle(fade.node())
	if o := fracV(st.Opacity); st.Pose.Y != 0 || o < 0.4 || o > 0.6 {
		t.Errorf("without motion, the box entering is at %v, %v opaque", st.Pose.Y, o)
	}
	if r := fold.Bounds(); r.H != 20 || topOf(tt, fade.node()) != 50 {
		t.Errorf("without motion, the box collapsing is %v high", r.H)
	}
	if p := tt.Image().RGBAAt(25, 25); p.R < 100 || p.B < 100 {
		t.Errorf("without motion, the colors jumped to %v", p)
	}
	untilRest(t, tt)
	id := fade.node()
	show.Set(false)
	tt.Advance(34 * time.Millisecond)
	if gs := leavingIn(tt, tt.e.n(tt.e.root).first); len(gs) != 1 || gs[0] != id {
		t.Fatalf("%d leaving", len(gs))
	}
	st = tt.e.paintStyle(id)
	if o := fracV(st.Opacity); st.Pose.Y != 0 || o < 0.4 || o > 0.6 {
		t.Errorf("without motion, the box leaving is at %v, %v opaque", st.Pose.Y, o)
	}
}

// TestTransitionEnterFollowsTheLayout checks that an element coming in
// moves with the layout at once where its Transition does not animate
// its position: only its Enter plays, though its Transition names
// another property.
func TestTransitionEnterFollowsTheLayout(t *testing.T) {
	shown, above := NewSignal(false), NewSignal(float32(20))
	var panel Element
	tt := NewTester(func() {
		Column().Style(style.Width(300), style.Height(200)).Children(func() {
			Box().Style(style.Dynamic(func() style.Attr { return style.Of(style.Width(20), style.Height(above.Get())) }))
			Show(shown, func() {
				panel = Box().Style(style.Width(40), style.Height(20), Animate(&Transition{Animation: Animation{Duration: 100 * time.Millisecond}, Colors: true}),
					style.Enter(style.X(8), style.Opacity(0)))
			})
		})
	}, 300, 200)
	shown.Set(true)
	tt.Advance(14 * time.Millisecond)
	// The box above grows on the way in: the panel goes down at once.
	above.Set(50)
	tt.Frame()
	id := panel.node()
	if y := topOf(tt, id); y != 50 {
		t.Errorf("on its way in, the panel is at y=%v, not at once under the box at 50", y)
	}
	if x := leftOf(tt, id); x <= 0 || x >= 8 {
		t.Errorf("on its way in, the panel is at x=%v, not sliding in", x)
	}
	untilRest(t, tt)
	if x, y := leftOf(tt, id), topOf(tt, id); x != 0 || y != 50 {
		t.Errorf("in, the panel is at (%v, %v)", x, y)
	}
}

// TestTransitionBackFollowsNoLayoutTwice checks that an element shown
// again as it leaves, by its key, comes back from where it showed, not
// past its place when the layout moved it meanwhile.
func TestTransitionBackFollowsNoLayoutTwice(t *testing.T) {
	shown, above := NewSignalFunc([]string{"panel"}, nil), NewSignal(float32(20))
	var panel Element
	tt := NewTester(func() {
		Column().Style(style.Width(300), style.Height(200)).Children(func() {
			Box().Style(style.Dynamic(func() style.Attr { return style.Of(style.Width(20), style.Height(above.Get())) }))
			For(shown, func(s string) string { return s }, func(string) {
				panel = Box().Style(style.Width(40), style.Height(20), Animate(&Transition{Animation: lin100ms, Colors: true}),
					style.Exit(style.X(8), style.Opacity(0)))
			})
		})
	}, 300, 200)
	id := panel.node()
	shown.Set(nil)
	tt.Advance(34 * time.Millisecond)
	// Back, under a box that grew meanwhile: the same element.
	tt.e.handle(func() {
		shown.Set([]string{"panel"})
		above.Set(50)
	})
	tt.Frame()
	if panel.node() != id {
		t.Fatal("the panel coming back is another")
	}
	if x := leftOf(tt, id); x <= 0 || x >= 8 {
		t.Errorf("back, the panel starts at x=%v, not where it was going", x)
	}
	if y := topOf(tt, id); y != 50 {
		t.Errorf("back, the panel is at y=%v, not at once under the box at 50", y)
	}
	untilRest(t, tt)
	if x, y := leftOf(tt, id), topOf(tt, id); x != 0 || y != 50 {
		t.Errorf("back, the panel is at (%v, %v)", x, y)
	}
	if o, ok := tt.e.paintStyle(id).Opacity.Value(); ok && o != 1 {
		t.Errorf("back, the panel shows at %v", o)
	}
}

// TestTransitionEnterCollapsedFollowsTheLayout checks that an element
// collapsed coming in keeps opening when the layout makes it smaller on
// the way.
func TestTransitionEnterCollapsedFollowsTheLayout(t *testing.T) {
	shown, h := NewSignal(false), NewSignal(float32(40))
	tt := NewTester(func() {
		Column().Style(style.Width(300), style.Height(200)).Children(func() {
			Show(shown, func() {
				Box().Style(style.Dynamic(func() style.Attr {
					return style.Of(style.Width(40), style.Height(h.Get()), Animate(&Transition{Animation: lin100ms, Colors: true}), style.Enter(style.Collapse(true)))
				}))
			})
			Box().Label("below").Style(style.Height(10))
		})
	}, 300, 200)
	below := func() float32 { r, _ := tt.Find("below"); return r.Y }
	shown.Set(true)
	tt.Advance(34 * time.Millisecond)
	if y := below(); !within(y, 20, 0.01) {
		t.Fatalf("halfway in, the row is %v high", y)
	}
	h.Set(10)
	tt.Frame()
	if y := below(); !within(y, 6.6, 0.01) {
		t.Errorf("66 ms in, the row is %v high, not 6.6", y)
	}
	untilRest(t, tt)
	if y := below(); y != 10 {
		t.Errorf("in, the row is %v high", y)
	}
}

// TestTransitionExitsKeepSiblingOrder checks that siblings leaving in
// one frame paint in the order they had, the same from run to run.
func TestTransitionExitsKeepSiblingOrder(t *testing.T) {
	colors := []style.Color{style.RGB(255, 0, 0), style.RGB(0, 255, 0), style.RGB(0, 0, 255), style.RGB(255, 255, 0), style.RGB(0, 255, 255), style.RGB(255, 0, 255)}
	run := func() ([]style.Color, []byte) {
		shown := NewSignal(true)
		tt := NewTester(func() {
			Row().Style(style.Width(200), style.Height(40)).Children(func() {
				Show(shown, func() {
					for _, bg := range colors {
						Box().Style(style.Width(20), style.Height(20), style.Background(bg), Animate(&Transition{Animation: lin100ms}), style.Exit(style.X(15)))
					}
				})
			})
		}, 200, 40)
		shown.Set(false)
		tt.Advance(34 * time.Millisecond)
		var order []style.Color
		for _, g := range leavingIn(tt, tt.e.n(tt.e.root).first) {
			order = append(order, tt.e.style(g).Background)
		}
		return order, slices.Clone(tt.Image().Pix)
	}
	order, pix := run()
	if !slices.Equal(order, colors) {
		t.Fatalf("the elements leaving go in the order %v, not %v", order, colors)
	}
	for range 20 {
		if o, p := run(); !slices.Equal(o, order) || !slices.Equal(p, pix) {
			t.Fatalf("another run paints the elements leaving in the order %v, not %v", o, order)
		}
	}
}

// TestTransitionExitsOneFrameApartKeepOrder checks that two elements
// leaving one frame apart stay in the order they were made in.
func TestTransitionExitsOneFrameApartKeepOrder(t *testing.T) {
	first, second := NewSignal(true), NewSignal(true)
	tr := &Transition{Animation: lin100ms}
	red, green := style.RGB(255, 0, 0), style.RGB(0, 255, 0)
	tt := NewTester(func() {
		Row().Style(style.Width(200), style.Height(40)).Children(func() {
			Show(first, func() {
				Box().Style(style.Width(20), style.Height(20), style.Background(red), Animate(tr), style.Exit(style.X(15)))
			})
			Show(second, func() {
				Box().Style(style.Width(20), style.Height(20), style.Background(green), Animate(tr), style.Exit(style.X(15)))
			})
		})
	}, 200, 40)
	first.Set(false)
	tt.Advance(34 * time.Millisecond)
	second.Set(false)
	tt.Frame()
	var order []style.Color
	for _, g := range leavingIn(tt, tt.e.n(tt.e.root).first) {
		order = append(order, tt.e.style(g).Background)
	}
	if !slices.Equal(order, []style.Color{red, green}) {
		t.Fatalf("the elements leaving go in the order %v, not the order they were made in", order)
	}
	// The green one, leaving after, paints over the red one where they
	// overlap: at 15 the red one moved over it by now.
	if p := tt.Image().RGBAAt(30, 10); p.G != 255 {
		t.Errorf("where they overlap, %v paints", p)
	}
}

// TestTransitionEntersAndExitsBlurred checks an element coming in and
// leaving through a blur, its own blur kept as it leaves.
func TestTransitionEntersAndExitsBlurred(t *testing.T) {
	show, own := NewSignal(false), NewSignal(0.0)
	tr := &Transition{Animation: lin100ms}
	var box Element
	tt := NewTester(func() {
		Box().Style(style.Width(200), style.Height(200), style.Background(style.RGB(255, 255, 255))).Children(func() {
			Show(show, func() {
				box = Box().Style(style.Position(style.Absolute), style.Left(80), style.Top(80), style.Width(40), style.Height(40), style.Background(style.RGB(255, 0, 0)),
					Animate(tr), style.Enter(style.Blur(8)), style.Exit(style.Blur(4))).Blur(own)
			})
		})
	}, 200, 200)
	// Just outside the box, what a blur spreads.
	outside := func() uint8 { return 255 - tt.Image().RGBAAt(124, 100).G }
	show.Set(true)
	tt.Frame()
	if b := tt.e.paintStyle(box.node()).Blur; b < 6.5 {
		t.Fatalf("entering, the box is blurred by %v", b)
	}
	if outside() == 0 {
		t.Error("entering, the blur spreads nothing beyond the box")
	}
	tt.Advance(18 * time.Millisecond)
	if b := tt.e.paintStyle(box.node()).Blur; !within(b, 4, 0.01) {
		t.Errorf("halfway in, the box is blurred by %v", b)
	}
	untilRest(t, tt)
	if b := tt.e.paintStyle(box.node()).Blur; b != 0 {
		t.Errorf("in, the box is blurred by %v", b)
	}
	if v := outside(); v != 0 {
		t.Errorf("in, the box spreads %v beyond it", v)
	}
	// Leaving, it blurs too, over its own blur.
	own.Set(1)
	tt.Frame()
	alone := outside()
	id := box.node()
	show.Set(false)
	tt.Advance(34 * time.Millisecond)
	if gs := leavingIn(tt, tt.e.n(tt.e.root).first); len(gs) != 1 {
		t.Fatalf("%d leaving", len(gs))
	}
	if b := tt.e.paintStyle(id).Blur; !within(b, 2, 0.01) {
		t.Errorf("halfway out, the box is blurred by %v", b)
	}
	if v := outside(); v <= alone {
		t.Errorf("halfway out, its blur spreads %v beyond it, no more than its own %v", v, alone)
	}
}

// TestTransitionBlurWithoutMotion checks that with less motion an
// element coming in through a blur and a pose blurs in place.
func TestTransitionBlurWithoutMotion(t *testing.T) {
	show := NewSignal(false)
	var box Element
	tt := NewTester(func() {
		Box().Style(style.Width(200), style.Height(200)).Children(func() {
			Show(show, func() {
				box = Box().Style(style.Width(40), style.Height(40), Animate(&Transition{Animation: lin100ms}),
					style.Enter(style.Blur(6), style.Y(20)))
			})
		})
	}, 200, 200)
	tt.SetReduceMotion(true)
	show.Set(true)
	tt.Advance(34 * time.Millisecond)
	st := tt.e.paintStyle(box.node())
	if !within(st.Blur, 3, 0.01) || st.Pose.Y != 0 {
		t.Errorf("without motion, halfway in, the box is at %v blurred by %v", st.Pose.Y, st.Blur)
	}
}

// TestTransitionChildExitDecidesAsItGoes checks that a page leaving goes
// where its parent's ChildExit says as it leaves, not as it was made to,
// and as it was made to without one.
func TestTransitionChildExitDecidesAsItGoes(t *testing.T) {
	page, dir := NewSignal(0), NewSignal(float32(1))
	parentExit := NewSignal(true)
	var slot Element
	tt := NewTester(func() {
		slot = Box().Style(style.Width(200), style.Height(100)).ChildExit(style.Dynamic(func() style.Attr {
			if !parentExit.Get() {
				return style.Attr{}
			}
			return style.Of(style.X(-40*dir.Get()), style.Opacity(0))
		})).Children(func() {
			Dynamic(func() {
				d := dir.Peek()
				Box().Label("page"+string(rune('0'+page.Get()))).Style(style.Position(style.Absolute), style.Width(100), style.Height(100),
					Animate(&Transition{Animation: lin100ms}),
					style.Enter(style.X(40*d), style.Opacity(0)),
					style.Exit(style.X(-40*d), style.Opacity(0)))
			})
		})
	}, 200, 100)
	halfway := func() float32 {
		t.Helper()
		tt.Advance(34 * time.Millisecond)
		gs := leavingIn(tt, slot.node())
		if len(gs) != 1 {
			t.Fatalf("%d leaving", len(gs))
		}
		return tt.e.paintStyle(gs[0]).Pose.X
	}
	// Forward, then back: the page that goes as the step turns around,
	// made going forward, goes as its parent says now, back.
	page.Set(1)
	tt.Frame()
	untilRest(t, tt)
	tt.e.handle(func() {
		dir.Set(-1)
		page.Set(0)
	})
	if x := halfway(); !within(x, 20, 0.01) {
		t.Errorf("going back, halfway, the page gone is at %v, not 20", x)
	}
	untilRest(t, tt)
	// Without its parent's, it goes as it was made to.
	tt.e.handle(func() {
		parentExit.Set(false)
		dir.Set(1)
	})
	page.Set(1)
	if x := halfway(); !within(x, 20, 0.01) {
		t.Errorf("without ChildExit, halfway, the page gone is at %v, not 20", x)
	}
}

// TestTransitionAfterExits checks an element held while its sibling
// leaves, and that one gone before it showed leaves nothing.
func TestTransitionAfterExits(t *testing.T) {
	page := NewSignal(0)
	panel := style.Of(style.Position(style.Absolute), style.Width(100), style.Height(100), style.Background(style.RGB(0, 0, 255)),
		Animate(&Transition{Animation: lin100ms, AfterExits: true}),
		style.Enter(style.Opacity(0)), style.Exit(style.Opacity(0)))
	var slot Element
	tt := NewTester(func() {
		slot = Box().Style(style.Width(200), style.Height(100)).Children(func() {
			Dynamic(func() {
				Box().Label("page" + string(rune('0'+page.Get()))).Style(panel)
			})
		})
	}, 200, 100)
	page.Set(1)
	tt.Frame()
	next := tt.find("page1")
	if len(leavingIn(tt, slot.node())) != 1 {
		t.Fatal("the page gone does not leave")
	}
	if o := fracV(tt.e.paintStyle(next).Opacity); o != 0 {
		t.Error("the page coming shows while the other leaves")
	}
	tt.Advance(34 * time.Millisecond)
	if o := fracV(tt.e.paintStyle(next).Opacity); o != 0 || len(leavingIn(tt, slot.node())) != 1 {
		t.Error("halfway, the page coming shows, or the other no longer leaves")
	}
	untilRest(t, tt)
	if len(leavingIn(tt, slot.node())) != 0 {
		t.Fatal("the page gone is still leaving")
	}
	if o, ok := tt.e.paintStyle(next).Opacity.Value(); ok && o != 1 {
		t.Errorf("in, the page coming shows at %v", o)
	}
	// Gone before it showed, it leaves nothing.
	page.Set(2)
	tt.Frame()
	page.Set(3)
	tt.Frame()
	if gs := leavingIn(tt, slot.node()); len(gs) != 1 || gs[0] != next {
		t.Errorf("%d leave for the page shown and one that never showed", len(gs))
	}
	if o := fracV(tt.e.paintStyle(tt.find("page3")).Opacity); o != 0 {
		t.Error("the page coming shows while the other leaves")
	}
}

// TestTransitionAfterExitsFocus checks that an element held back by
// AfterExits, given the focus as it replaces another, takes it once it
// shows, unless the focus went elsewhere meanwhile.
func TestTransitionAfterExitsFocus(t *testing.T) {
	for _, how := range []string{"focus", "autofocus", "elsewhere"} {
		t.Run(how, func(t *testing.T) {
			confirm := NewSignal(false)
			var held Element
			tr := &Transition{Animation: lin100ms}
			heldTr := &Transition{Animation: lin100ms, AfterExits: true}
			tt := NewTester(func() {
				Column().Children(func() {
					ButtonBase().Label("other").Style(style.Width(80), style.Height(20))
					Box().Style(style.Width(200), style.Height(40)).Children(func() {
						Show(confirm, func() {
							held = ButtonBase().Label("confirm").Style(style.Width(80), style.Height(20), Animate(heldTr),
								style.Enter(style.Opacity(0)), style.Exit(style.Opacity(0)))
							if how == "autofocus" {
								held.AutoFocus()
							}
						}, func() {
							ButtonBase().Label("delete").Style(style.Width(80), style.Height(20), Animate(tr),
								style.Enter(style.Opacity(0)), style.Exit(style.Opacity(0)))
						})
					})
				})
			}, 200, 100)
			if err := tt.Click("delete"); err != nil {
				t.Fatal(err)
			}
			tt.e.handle(func() { confirm.Set(true) })
			if how != "autofocus" {
				// As it replaces the other, before it shows.
				tt.e.handle(func() { held.Focus() })
			}
			tt.Frame()
			if tt.Focused("confirm") {
				t.Error("the element held back has the focus while unseen")
			}
			if how == "elsewhere" {
				if err := tt.Click("other"); err != nil {
					t.Fatal(err)
				}
			}
			tt.Advance(34 * time.Millisecond)
			if tt.Focused("confirm") {
				t.Error("halfway through the exit, the element held back has the focus")
			}
			tt.Advance(time.Second)
			if want := how != "elsewhere"; tt.Focused("confirm") != want {
				t.Errorf("once it shows, the element held back has the focus: %v, want %v", !want, want)
			}
			if how == "elsewhere" && !tt.Focused("other") {
				t.Error("the focus moved elsewhere meanwhile was taken back")
			}
		})
	}
}

// TestTransitionMotionPercent checks an Enter and an Exit by percents of
// the element's size.
func TestTransitionMotionPercent(t *testing.T) {
	show := NewSignal(false)
	var p Element
	tt := NewTester(func() {
		Box().Style(style.Width(200), style.Height(200)).Children(func() {
			Show(show, func() {
				p = Box().Style(style.Position(style.Absolute), style.Left(100), style.Top(100), style.Width(40), style.Height(20), Animate(&Transition{Animation: lin100ms}),
					style.Enter(style.TranslatePercent(-100, 0)),
					style.Exit(style.X(10), style.TranslatePercent(0, 50)))
			})
		})
	}, 200, 200)
	show.Set(true)
	tt.Frame()
	id := p.node()
	if x := leftOf(tt, id); !within(x, 60, 7) {
		t.Errorf("entering, it is at %v, its width to the left", x)
	}
	tt.Advance(18 * time.Millisecond)
	if x := leftOf(tt, id); !within(x, 80, 0.01) {
		t.Errorf("halfway in, it is at %v", x)
	}
	untilRest(t, tt)
	show.Set(false)
	tt.Advance(34 * time.Millisecond)
	if x, y := leftOf(tt, id), topOf(tt, id); !within(x, 105, 0.01) || !within(y, 105, 0.01) {
		t.Fatalf("halfway out, it is at (%v, %v)", x, y)
	}
}

// TestTransitionExitDelay checks that the Exit waits Animation's Delay
// unless ExitDelay says otherwise: a positive one is how long it waits,
// a negative one means it does not.
func TestTransitionExitDelay(t *testing.T) {
	ms := time.Millisecond
	for _, tc := range []struct {
		name  string
		delay time.Duration // Animation's Delay
		t     Transition
		// whether it has moved 50 ms after it goes, and, if it waits, 50
		// ms after the wait
		movedAt50, movedAfterWait bool
	}{
		{"none", 200 * ms, Transition{}, false, true},
		{"negative", 200 * ms, Transition{ExitDelay: -1}, true, false},
		{"negative with ExitDuration", 200 * ms, Transition{ExitDelay: -1, ExitDuration: 100 * ms}, true, false},
		{"positive", 0, Transition{ExitDelay: 200 * ms, ExitDuration: 100 * ms}, false, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			shown := NewSignal(true)
			tr := tc.t
			tr.Animation = Animation{Duration: 100 * ms, Ease: Linear, Delay: tc.delay}
			tt := NewTester(func() {
				Row().Style(style.Width(200), style.Height(40), style.Background(style.RGB(255, 255, 255))).Children(func() {
					Show(shown, func() {
						Box().Style(style.Width(20), style.Height(20), style.Background(style.RGB(255, 0, 0)), Animate(&tr), style.Exit(style.X(15)))
					})
				})
			}, 200, 40)
			shown.Set(false)
			// It has moved over x = 23 once that is no longer white.
			moved := func() bool { return tt.Image().RGBAAt(23, 10).G < 250 }
			tt.Advance(34 * ms)
			if got := moved(); got != tc.movedAt50 {
				t.Errorf("50 ms after it goes, moved is %v, not %v", got, tc.movedAt50)
			}
			if !tc.movedAfterWait {
				return
			}
			tt.Advance(200 * ms)
			if !moved() {
				t.Error("50 ms after the wait, it has not moved")
			}
		})
	}
}

// TestTransitionChildFollowsParentSize checks that a child pinned to its
// parent's far corner follows the parent's Size transition, whatever its
// own Transition does not animate.
func TestTransitionChildFollowsParentSize(t *testing.T) {
	const d = 100 * time.Millisecond
	// grow runs a parent growing in width or height over d, and returns
	// the child's place at 0, 25, 50 and 100 ms, and a second later.
	grow := func(child *Transition, width bool) (xs, ys [5]float32) {
		pw, ph := NewSignal(float32(120)), NewSignal(float32(44))
		var c Element
		tt := NewTester(func() {
			Box().Style(style.Width(300), style.Height(300)).Children(func() {
				Box().Style(style.Dynamic(func() style.Attr {
					return style.Of(style.Width(pw.Get()), style.Height(ph.Get()), Animate(&Transition{Size: true, Animation: Animation{Duration: d, Ease: Linear}}))
				})).Children(func() {
					st := style.Of(style.Width(20), style.Height(20), style.Position(style.Absolute), style.Bottom(0), style.Right(0))
					if child != nil {
						st = style.Of(st, Animate(child))
					}
					c = Box().Style(st)
				})
			})
		}, 300, 300)
		if width {
			pw.Set(200)
		} else {
			ph.Set(200)
		}
		tt.Frame() // the size starts in the frame that lays it out
		last := time.Duration(0)
		for i, at := range []time.Duration{0, 25 * time.Millisecond, 50 * time.Millisecond, d, d + time.Second} {
			if at > last {
				tt.Advance(at - last - 16*time.Millisecond)
			}
			last = at
			r := c.Bounds()
			xs[i], ys[i] = r.X, r.Y
		}
		return xs, ys
	}
	follows := [5]float32{24, 63, 102, 180, 180}
	same := func(name string, got, want [5]float32) {
		t.Helper()
		for i := range got {
			if !within(got[i], want[i], 0.01) {
				t.Errorf("%s: %v, not %v", name, got, want)
				return
			}
		}
	}
	_, ys := grow(nil, false)
	same("child without a Transition, top", ys, follows)
	_, ys = grow(&Transition{Colors: true, Animation: Animation{Duration: d}}, false)
	same("child animating colors only, top", ys, follows)
	// A child animating its position heads for the place the layout gives
	// it at each frame, which moves with the parent.
	_, ys = grow(&Transition{Position: true, Animation: Animation{Duration: d, Ease: Linear}}, false)
	same("child animating position, top", ys, follows)
	// Animating its height alone, a child pinned to the right edge still
	// follows the parent's width.
	xs, _ := grow(&Transition{Height: true, Animation: Animation{Duration: d}}, true)
	same("child animating height only, left", xs, [5]float32{100, 120, 140, 180, 180})
}

// TestTransitionFlipsWithItsAttachment checks Flip: a panel asked below
// its anchor, coming down from Y: -8, comes up from 8 where the layout
// puts it above, and goes as it came.
func TestTransitionFlipsWithItsAttachment(t *testing.T) {
	top, open, flip := NewSignal(float32(20)), NewSignal(false), NewSignal(true)
	var panel Element
	tt := NewTester(func() {
		anchor := ButtonBase().Label("anchor").Style(style.Dynamic(func() style.Attr {
			return style.Of(style.Position(style.Absolute), style.Left(20), style.Top(top.Get()), style.Width(40), style.Height(20))
		}))
		Show(open, func() {
			AttachTo(anchor, Placement{Side: SideBottom}, func(p Element) {
				panel = p
				tr := &Transition{Animation: Animation{Duration: time.Second, Ease: Linear}, Flip: flip.Peek()}
				p.Style(style.Width(60), style.Height(60), Animate(tr),
					style.Enter(style.Y(-8)), style.Exit(style.Y(-8)))
			})
		})
	}, 200, 200)
	for _, c := range []struct {
		name string
		top  float32
		from float32
	}{{"below", 20, -8}, {"above", 150, 8}} {
		top.Set(c.top)
		tt.Frame()
		open.Set(true)
		tt.Frame()
		// The Enter started a frame before: 16 ms of a second in.
		if y := tt.e.paintStyle(panel.node()).Pose.Y; !within(y, c.from, 0.2) {
			t.Errorf("%s, it comes from %v, not %v", c.name, y, c.from)
		}
		untilRest(t, tt)
		id := panel.node()
		open.Set(false)
		tt.Advance(484 * time.Millisecond)
		if tt.e.n(id).flags&flagExiting == 0 {
			t.Fatalf("%s, it does not leave", c.name)
		}
		if y := tt.e.paintStyle(id).Pose.Y; !within(y, c.from/2, 0.2) {
			t.Errorf("%s, halfway out, it is at %v, not %v", c.name, y, c.from/2)
		}
		untilRest(t, tt)
	}
	// Without Flip, it comes from where its Enter says.
	flip.Set(false)
	open.Set(true)
	tt.Frame()
	if y := tt.e.paintStyle(panel.node()).Pose.Y; !within(y, -8, 0.2) {
		t.Errorf("above without Flip, it comes from %v", y)
	}
}

// TestTransitionFlipReusedLayer checks that reopening a reused overlay layer
// (PopoverBase) resets Transition.Flip mirroring so Enter starts from the
// right side on repeated flipped opens and when switching back to unflipped.
func TestTransitionFlipReusedLayer(t *testing.T) {
	top, open := NewSignal(float32(150)), NewSignal(false)
	var anchor, panel Element
	tt := NewTester(func() {
		anchor = ButtonBase().Label("anchor").Style(style.Dynamic(func() style.Attr {
			return style.Of(style.Position(style.Absolute), style.Left(20), style.Top(top.Get()), style.Width(40), style.Height(20))
		}))
		PopoverBase(anchor, open, func(p Element) {
			panel = p
			tr := &Transition{Animation: Animation{Duration: time.Second, Ease: Linear}, Flip: true}
			p.Style(style.Width(60), style.Height(60), Animate(tr),
				style.Enter(style.Y(-8)), style.Exit(style.Y(-8)))
		})
	}, 200, 200)
	for _, c := range []struct {
		name string
		top  float32
		from float32
	}{
		{"above first", 150, 8},
		{"above reopen", 150, 8},
		{"below after flip", 20, -8},
	} {
		top.Set(c.top)
		tt.Frame()
		open.Set(true)
		tt.Frame()
		if y := tt.e.paintStyle(panel.node()).Pose.Y; !within(y, c.from, 0.2) {
			t.Errorf("%s, it comes from %v, not %v", c.name, y, c.from)
		}
		untilRest(t, tt)
		id := panel.node()
		open.Set(false)
		tt.Advance(484 * time.Millisecond)
		if tt.e.n(id).flags&flagExiting == 0 {
			t.Fatalf("%s, it does not leave", c.name)
		}
		if y := tt.e.paintStyle(id).Pose.Y; !within(y, c.from/2, 0.2) {
			t.Errorf("%s, halfway out, it is at %v, not %v", c.name, y, c.from/2)
		}
		untilRest(t, tt)
	}
}

// TestTransitionMatchesListRows checks an element of a Match in a row a
// List makes as its items change, which it makes as it lays out, coming
// from where the element of its Match showed in a row going: a download's
// picture flying from its card to its tile.
func TestTransitionMatchesListRows(t *testing.T) {
	type entry struct {
		key  string
		tile bool
	}
	items := NewSignalFunc([]entry{{"card", false}}, nil)
	tr := &Transition{Animation: lin100ms, Match: photo{7}}
	var pic Element
	tt := NewTester(func() {
		List(items, func(e entry) string { return e.key }, func(e entry, _ ListRow) {
			if e.tile {
				Box().Style(style.Height(200), style.Padding(0, 0, 0, 200)).Children(func() {
					pic = Box().Style(style.Width(100), style.Height(50), Animate(tr))
				})
				return
			}
			Box().Style(style.Height(100), style.Padding(20, 0, 0, 20)).Children(func() {
				Box().Style(style.Width(40), style.Height(20), Animate(tr))
			})
		}).Style(style.Padding(0))
	}, 400, 300)
	tt.Advance(time.Second)
	items.Set([]entry{{"tile", true}})
	tt.Frame()
	if b := tt.e.shownRect(pic.node()); !nearRect(b, Rect{20, 20, 40, 20}) {
		t.Fatalf("appearing in its row, the picture shows at %v, not where the card's was", b)
	}
	untilRest(t, tt)
	if b := tt.e.shownRect(pic.node()); b != (Rect{200, 0, 100, 50}) {
		t.Errorf("once over, the picture shows at %v", b)
	}
}

// TestListRowNoHigherThanZeroPaints checks a row of a List laid out no
// higher than 0 still paints what it holds out of its box, as a box in
// any other parent does: a download's card fading where it was as the
// rows below take its place.
func TestListRowNoHigherThanZeroPaints(t *testing.T) {
	tt := NewTester(func() {
		List([]int{1}, func(i int) int { return i }, func(int, ListRow) {
			Column().Style(style.NoShrink(true), style.Height(0)).Children(func() {
				Box().Style(style.NoShrink(true), style.Width(80), style.Height(60), style.Background(style.RGB(255, 0, 0)))
			})
		}).Style(style.Padding(0), style.Height(200))
	}, 400, 300)
	if c := tt.Image().RGBAAt(40, 30); c.R < 200 || c.G > 50 {
		t.Errorf("what the row holds out of its box shows as %v, not red", c)
	}
}
