package ui

import (
	"testing"

	"github.com/egoist/mygo/internal/reactive"
	"github.com/egoist/mygo/style"
)

// An attribute of zero sets its property to zero, over a bundle and a
// widget's base style that set it.
func TestStyleExplicitZero(t *testing.T) {
	base := style.Of(style.Padding(8), style.Radius(6), style.Opacity(0.5), style.Width(40), style.Gap(4))
	var box, plain Element
	tt := NewTester(func() {
		box = Box().Style(base, style.Padding(0), style.Radius(0), style.Opacity(0), style.Width(0), style.Gap(0))
		plain = Box().Style(base)
	}, 100, 100)
	st := tt.e.style(box.node())
	if st.Padding.Top != 0 || st.Padding.Left != 0 || st.Radius != 0 || st.Gap != 0 || st.Width != style.Px(0) {
		t.Fatalf("zeros over a bundle: padding %+v, radius %v, gap %v, width %v", st.Padding, st.Radius, st.Gap, st.Width)
	}
	if o, ok := st.Opacity.Value(); !ok || o != 0 {
		t.Fatalf("Opacity(0) over 0.5: %v (set %v), want a set 0", o, ok)
	}
	if b := box.LayoutBounds(); b.W != 0 {
		t.Fatalf("Width(0): the box is %v wide", b.W)
	}
	if p := tt.e.style(plain.node()); p.Padding.Top != 8 || p.Radius != 6 {
		t.Fatalf("the bundle alone: padding %+v, radius %v", p.Padding, p.Radius)
	}
	// Over a widget's own style: a Button's padding.
	var b Element
	tt = NewTester(func() { b = Button("Go").Style(style.Padding(0)) }, 200, 100)
	if p := tt.e.style(b.node()).Padding; p.Top != 0 || p.Left != 0 {
		t.Fatalf("Padding(0) over a button's: %+v", p)
	}
}

// When switches a layer decoded once on and off with one binding of its
// condition, restyling the element once each time.
func TestStyleWhenToggles(t *testing.T) {
	blue, red := style.RGB(0, 0, 240), style.RGB(240, 0, 0)
	picked := style.Of(style.Background(red), style.Width(30))
	var on *Signal[bool]
	var box Element
	tt := NewTester(func() {
		on = NewSignal(false)
		box = Box().Style(style.Background(blue), style.Width(10), style.Height(10), style.When(on, picked), style.Height(20))
	}, 100, 100)
	check := func(bg style.Color, w float32) {
		t.Helper()
		st := tt.e.style(box.node())
		if st.Background != bg || box.LayoutBounds().W != w {
			t.Fatalf("background %v and width %v, want %v and %v", st.Background, box.LayoutBounds().W, bg, w)
		}
		if h := box.LayoutBounds().H; h != 20 {
			t.Fatalf("the height given after When is %v, want 20", h)
		}
	}
	check(blue, 10)
	for _, v := range []bool{true, false, true} {
		before := tt.Stats()
		on.Set(v)
		tt.Frame()
		d := diff(tt.Stats(), before)
		if d.Bindings != 1 || d.Restyled != 1 {
			t.Fatalf("switching When to %v ran %d bindings and restyled %d times, want 1 and 1", v, d.Bindings, d.Restyled)
		}
		if v {
			check(red, 30)
		} else {
			check(blue, 10)
		}
	}
	// A constant condition makes no binding: When(true, a) is a, and
	// When(false, a) nothing.
	tt = NewTester(func() { box = Box().Style(style.When(true, picked), style.When(false, style.Width(99))) }, 100, 100)
	if st := tt.e.style(box.node()); st.Background != red || box.LayoutBounds().W != 30 {
		t.Fatalf("When(true, …): background %v, width %v", st.Background, box.LayoutBounds().W)
	}
	if l := tt.e.n(box.node()).styled; l != appStatic {
		t.Fatalf("constant conditions left the box styled %v, want one static layer", l)
	}
}

// An attribute given a signal makes one binding, which writes its one
// property: changing it runs that binding alone, and a constant given
// after it still wins.
func TestStyleOneBindingPerProperty(t *testing.T) {
	var w, h, gone *Signal[float32]
	var box Element
	tt := NewTester(func() {
		w, h, gone = NewSignal[float32](10), NewSignal[float32](10), NewSignal[float32](10)
		box = Box().Style(style.Width(w), style.Height(h), style.Opacity(gone), style.Opacity(0.5))
	}, 100, 100)
	for _, c := range []struct {
		name string
		set  func()
		want Rect
	}{
		{"width", func() { w.Set(30) }, Rect{W: 30, H: 10}},
		{"height", func() { h.Set(40) }, Rect{W: 30, H: 40}},
	} {
		before := tt.Stats()
		c.set()
		tt.Frame()
		d := diff(tt.Stats(), before)
		if d.Bindings != 1 || d.Restyled != 1 {
			t.Fatalf("setting the %s ran %d bindings and restyled %d times, want 1 and 1", c.name, d.Bindings, d.Restyled)
		}
		if b := box.LayoutBounds(); b.W != c.want.W || b.H != c.want.H {
			t.Fatalf("after setting the %s the box is %v", c.name, b)
		}
	}
	gone.Set(0.25)
	tt.Frame()
	if o, _ := tt.e.style(box.node()).Opacity.Value(); o != 0.5 {
		t.Fatalf("a signal's opacity before Opacity(0.5): %v, want the constant's 0.5", o)
	}
}

// Styling an element with constant attributes allocates nothing once the
// table holds their style: the list given stays on the caller's stack.
func TestStyleConstantsDoNotAllocate(t *testing.T) {
	card := style.Of(style.Padding(8), style.Radius(6), style.Background(style.RGB(1, 2, 3)), style.Hover(style.Opacity(0.8)))
	var box Element
	NewTester(func() { box = Box() }, 100, 100)
	box.Style(card, style.Width(20), style.Gap(4))
	if n := testing.AllocsPerRun(50, func() { box.Style(card) }); n != 0 {
		t.Fatalf("styling with a bundle allocated %v times", n)
	}
	if n := testing.AllocsPerRun(50, func() { box.Style(card, style.Width(20), style.Gap(4)) }); n != 0 {
		t.Fatalf("styling with a bundle and constants allocated %v times", n)
	}
}

// A text property an element sets, zero too, wins over its ancestors':
// s.Italic(false) inside italics is upright.
func TestStyleTextZeroOverInherited(t *testing.T) {
	var plain, own Element
	tt := NewTester(func() {
		Column().Style(style.Italic(true), style.Underline(true), style.Strikethrough(true), style.LetterSpacing(2), style.NoWrap(true)).Children(func() {
			plain = Text("inherits")
			own = Text("its own").Style(style.Italic(false), style.Underline(false), style.Strikethrough(false), style.LetterSpacing(0), style.NoWrap(false))
		})
	}, 200, 100)
	in, mine := tt.e.textStyleOf(plain.node()), tt.e.textStyleOf(own.node())
	if !in.ts.Italic || !in.underline || !in.strike || in.ts.LetterSpacing != 2 || !in.noWrap {
		t.Errorf("the text inherits italic %v, underline %v, strike %v, spacing %v, nowrap %v", in.ts.Italic, in.underline, in.strike, in.ts.LetterSpacing, in.noWrap)
	}
	if mine.ts.Italic || mine.underline || mine.strike || mine.ts.LetterSpacing != 0 || mine.noWrap {
		t.Errorf("zeros over the column's: italic %v, underline %v, strike %v, spacing %v, nowrap %v", mine.ts.Italic, mine.underline, mine.strike, mine.ts.LetterSpacing, mine.noWrap)
	}
}

// A zero set where none was is a change: the texts inside shape again.
func TestStyleZeroSetRestyles(t *testing.T) {
	var on *Signal[bool]
	var txt Element
	tt := NewTester(func() {
		on = NewSignal(false)
		Column().Style(style.Italic(true)).Children(func() {
			Column().Style(style.When(on, style.Italic(false))).Children(func() {
				txt = Text("words")
			})
		})
	}, 200, 100)
	if !tt.e.textStyleOf(txt.node()).ts.Italic {
		t.Fatal("the text is not italic")
	}
	on.Set(true)
	tt.Frame()
	before := tt.Stats()
	if tt.e.textStyleOf(txt.node()).ts.Italic {
		t.Fatal("under s.Italic(false), the text is still italic")
	}
	on.Set(false)
	tt.Frame()
	if d := diff(tt.Stats(), before); d.Shaped == 0 {
		t.Fatal("taking s.Italic(false) away shaped nothing")
	}
}

// The bindings of an element's properties that change in one flush, as
// an animation's each frame, restyle it once, as the flush ends, and
// their values change their own styles in place, which no other element
// is given.
func TestStylePropertiesRestyleOnce(t *testing.T) {
	red, blue := style.RGB(240, 0, 0), style.RGB(0, 0, 240)
	var x *Signal[float32]
	var c *Signal[style.Color]
	var box, other, dyn Element
	tt := NewTester(func() {
		x, c = NewSignal[float32](0), NewSignal(red)
		Box().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
			box = Box().Style(style.Position(style.Absolute), style.Width(10), style.Height(10),
				style.Left(func() float32 { return x.Get() }), style.Top(func() float32 { return x.Get() * 2 }),
				style.Background(c))
			other = Box().Style(style.Width(10), style.Height(10), style.Background(red))
			// A Dynamic among other layers.
			dyn = Box().Style(style.Width(10), style.Dynamic(func() style.Attr {
				return style.Of(style.Height(x.Get()+1), style.Background(c.Get()))
			}))
		})
	}, 200, 200)
	for i, v := range []float32{5, 10, 20} {
		before := tt.Stats()
		reactive.Batch(func() {
			x.Set(v)
			if i == 1 {
				c.Set(blue)
			}
		})
		// As the flush ended, before any frame: its style is the new one.
		if st := tt.e.style(box.node()); st.Left != style.Px(v) || st.Top != style.Px(2*v) {
			t.Fatalf("after setting %v: left %v, top %v", v, st.Left, st.Top)
		}
		tt.Frame()
		d := diff(tt.Stats(), before)
		// The box's left and top, and the Dynamic; the box's color too.
		want := 3
		if i == 1 {
			want = 4
		}
		if d.Bindings != want || d.Restyled != 2 {
			t.Fatalf("setting %v ran %d bindings and restyled %d times, want %d and 2", v, d.Bindings, d.Restyled, want)
		}
		if b := box.LayoutBounds(); b.X != v || b.Y != 2*v {
			t.Fatalf("after setting %v the box is at %v", v, b)
		}
		if b := dyn.LayoutBounds(); b.W != 10 || b.H != v+1 {
			t.Fatalf("after setting %v the Dynamic's box is %v", v, b)
		}
		// The table swept between frames: what the box holds lasts.
		tt.e.sweepStyles()
	}
	if bg := tt.e.style(box.node()).Background; bg != blue {
		t.Fatalf("the box's background %v, want blue", bg)
	}
	if bg := tt.e.style(other.node()).Background; bg != red {
		t.Fatalf("the other box's background %v, want red as it was given", bg)
	}
	if bg := tt.e.style(dyn.node()).Background; bg != blue {
		t.Fatalf("the Dynamic's background %v, want blue", bg)
	}
	// Given red again, the box is not the other's style changed: each its
	// own.
	c.Set(red)
	tt.Frame()
	tt.e.sweepStyles()
	c.Set(blue)
	tt.Frame()
	if bg := tt.e.style(other.node()).Background; bg != red {
		t.Fatalf("the other box's background %v after the box's changed, want red", bg)
	}
}
