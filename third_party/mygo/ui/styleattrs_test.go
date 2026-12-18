package ui

import (
	"context"
	"math/rand/v2"
	"testing"

	"github.com/egoist/mygo/internal/reactive"
	"github.com/egoist/mygo/internal/wait"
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

// Multi-layer reactive property updates ping-pong their merged app style slots
// without growing the style table across frames, including past generation
// wraparound (1024+ frames), sweeps, unchanged values, Auto/zero transitions,
// states, and logical edges.
func TestLayeredStylePingPongAndReuse(t *testing.T) {
	frame := NewSignal(0)
	same := NewSignal(0)
	on := NewSignal(false)
	var propBox, dynBox, whenBox, zeroBox, overridden Element
	base := style.Of(style.Position(style.Absolute), style.Width(24), style.Height(24), style.Radius(6))
	red, blue := style.RGB(200, 40, 40), style.RGB(40, 80, 200)
	picked := style.Of(style.Background(red), style.Hover(style.Opacity(0.8)))

	tt := NewTester(func() {
		Box().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
			propBox = Box().Style(base,
				style.Left(func() float32 { return float32(frame.Get() % 200) }),
				style.Top(func() float32 { return float32((frame.Get() * 3) % 150) }),
				style.Background(func() style.Color {
					f := frame.Get()
					return style.RGB(uint8(40+f%180), uint8(80+f%120), uint8(120+f%100))
				}),
				style.Pose(func() style.Transform {
					return style.Transform{X: float32(frame.Get() % 10)}
				}),
			)
			dynBox = Box().Style(base).Style(style.Dynamic(func() style.Attr {
				if frame.Get()%2 == 0 {
					return style.Background(red)
				}
				return style.Background(blue)
			}))
			whenBox = Box().Style(base, style.When(on, picked))
			zeroBox = Box().Style(style.Height(10),
				style.Width(func() style.Length {
					if frame.Get()%2 == 0 {
						return style.Auto
					}
					return style.Px(40)
				}),
			)
			overridden = Box().Style(style.Width(10), style.Height(10),
				style.Opacity(func() float32 {
					_ = same.Get()
					return 0.25
				}),
				style.Opacity(0.5),
			)
		})
	}, 400, 300)

	// Warm up both ping-pong slots and cached pairs.
	for i := 1; i <= 4; i++ {
		frame.Set(i)
		tt.Frame()
	}
	slotsBefore := len(tt.e.styles.list)
	grownBefore := tt.e.styles.grown

	// Steady-state updates over 50 frames must allocate 0 new style slots.
	for i := 5; i < 55; i++ {
		frame.Set(i)
		tt.Frame()
		if st := tt.e.style(propBox.node()); st.Left != style.Px(float32(i%200)) || st.Top != style.Px(float32((i*3)%150)) || st.Pose.X != float32(i%10) {
			t.Fatalf("frame %d: propBox style left=%v top=%v poseX=%v", i, st.Left, st.Top, st.Pose.X)
		}
		wantDyn := blue
		if i%2 == 0 {
			wantDyn = red
		}
		if bg := tt.e.style(dynBox.node()).Background; bg != wantDyn {
			t.Fatalf("frame %d: dynBox bg=%v, want %v", i, bg, wantDyn)
		}
		wantW := style.Px(40)
		if i%2 == 0 {
			wantW = style.Auto
		}
		if w := tt.e.style(zeroBox.node()).Width; w != wantW {
			t.Fatalf("frame %d: zeroBox width=%v, want %v", i, w, wantW)
		}
	}
	if len(tt.e.styles.list) != slotsBefore || tt.e.styles.grown != grownBefore {
		t.Fatalf("steady-state layered updates grew styleTable: slots %d->%d, grown %d->%d",
			slotsBefore, len(tt.e.styles.list), grownBefore, tt.e.styles.grown)
	}

	// Generation wraparound (> 1024 frames) and interleaved sweeps keep working cleanly.
	for i := 55; i < 1100; i++ {
		frame.Set(i)
		tt.Frame()
		if i == 500 || i == 1050 {
			tt.e.sweepStyles()
		}
	}
	if st := tt.e.style(propBox.node()); st.Left != style.Px(float32(1099%200)) || st.Pose.X != float32(1099%10) {
		t.Fatalf("after wraparound: propBox left=%v poseX=%v", st.Left, st.Pose.X)
	}
	if n := len(tt.e.styles.list); n > slotsBefore+16 {
		t.Fatalf("after 1100 frames styleTable grew to %d slots (started %d)", n, slotsBefore)
	}

	// Shared When layer toggling off reuses the single static layer without copying,
	// and toggling on shares the merged pair.
	on.Set(true)
	tt.Frame()
	if bg := tt.e.style(whenBox.node()).Background; bg != red {
		t.Fatalf("whenBox on: bg=%v, want red", bg)
	}
	on.Set(false)
	tt.Frame()
	if st := tt.e.style(whenBox.node()); st.Background != (style.Color{}) || st.Width != 24 {
		t.Fatalf("whenBox off: bg=%v width=%v", st.Background, st.Width)
	}

	// Re-evaluating a bound property with an unchanged value triggers 0 restyles.
	before := tt.Stats()
	same.Set(1)
	tt.Frame()
	if d := diff(tt.Stats(), before); d.Restyled != 0 {
		t.Fatalf("unchanged reactive property restyled %d times, want 0", d.Restyled)
	}
	if o, _ := tt.e.style(overridden.node()).Opacity.Value(); o != 0.5 {
		t.Fatalf("overridden opacity=%v, want 0.5", o)
	}

	// Hover + logical edges on a ping-ponged layered box resolve accurately and keep
	// styleTable.resolved bounded across sweeps.
	t.Run("states_and_logical", func(t *testing.T) {
		tick := NewSignal(0)
		var hoverBox Element
		tt2 := NewTester(func() {
			hoverBox = Box().Style(base,
				style.Hover(style.Background(blue)),
				style.InsetStart(func() float32 { return float32(tick.Get() % 30) }),
			)
		}, 200, 100)
		tt2.e.setHover(hoverBox.node())
		for i := 1; i <= 50; i++ {
			tick.Set(i)
			tt2.Frame()
			st := tt2.e.style(hoverBox.node())
			if st.Background != blue || st.Left != style.Px(float32(i%30)) {
				t.Fatalf("hovered frame %d: bg=%v left=%v", i, st.Background, st.Left)
			}
		}
		tt2.e.sweepStyles()
		if len(tt2.e.styles.resolved) > 2 {
			t.Fatalf("resolved map retained %d stale entries after sweep", len(tt2.e.styles.resolved))
		}
	})
}

// Two-layer Dynamic returning the same plain attribute across many elements shares
// both the decoded attribute and the merged style ID.
func TestLayeredDynamicSharesMergedStyle(t *testing.T) {
	v := NewSignal(0)
	card := style.Of(style.Padding(8), style.Radius(6), style.Background(style.RGB(10, 20, 30)))
	colors := [2]style.Color{style.RGB(200, 40, 40), style.RGB(40, 200, 40)}
	var boxes [20]Element
	tt := NewTester(func() {
		Column().Children(func() {
			for i := range boxes {
				boxes[i] = Box().Style(card).Style(style.Dynamic(func() style.Attr {
					return style.Background(colors[v.Get()%2])
				}))
			}
		})
	}, 400, 300)

	for step := 1; step <= 4; step++ {
		v.Set(step)
		tt.Frame()
		first := tt.e.n(boxes[0].node()).style
		for i := 1; i < len(boxes); i++ {
			if got := tt.e.n(boxes[i].node()).style; got != first {
				t.Fatalf("step %d: box[%d] style ID %d != box[0] %d", step, i, got, first)
			}
		}
	}
}

// A BindEval reading a pending Async recovers cleanly without leaking evalScratch.
func TestBindEvalAsyncCleanup(t *testing.T) {
	gate := make(chan float32, 1)
	var box Element
	tt := NewTester(func() {
		Loading(func() { Text("loading") }, func() {
			w := NewAsync(func() int { return 1 }, func(ctx context.Context, _ int) (float32, error) {
				select {
				case v := <-gate:
					return v, nil
				case <-ctx.Done():
					return 0, ctx.Err()
				}
			})
			box = Box().Style(style.Height(10), style.Width(w.Get))
		})
	}, 200, 100)
	if tt.e.styles.evalTaken != 0 {
		t.Fatalf("evalTaken=%d while Async pending, want 0", tt.e.styles.evalTaken)
	}
	gate <- 75
	wait.Until(t, "async width resolved", func() bool {
		tt.Frame()
		return box.node() != 0 && box.LayoutBounds().W == 75
	})
	if tt.e.styles.evalTaken != 0 {
		t.Fatalf("evalTaken=%d after Async settled, want 0", tt.e.styles.evalTaken)
	}
}

// Randomized multi-layer updates (static, BindEval, When, Dynamic plain and
// bundle, states, Auto/zero, and sweeps) always produce the exact same resolved
// cstyle as evaluating the active attributes fresh.
func TestLayeredStyleMatchesFreshMerge(t *testing.T) {
	rng := rand.New(rand.NewPCG(42, 99))
	palette := []style.Color{
		style.RGB(200, 40, 40),
		style.RGB(40, 180, 60),
		style.RGB(50, 90, 220),
		style.RGBA(120, 40, 180, 0.5),
	}
	wSig := NewSignal[style.Length](style.Px(20))
	bgSig := NewSignal(palette[0])
	onSig := NewSignal(false)
	dynMode := NewSignal(0)
	dynVal := NewSignal(float32(4))

	base := style.Of(style.Padding(6), style.Radius(4), style.Background(palette[3]))
	whenAttr := style.Of(style.Gap(10), style.Hover(style.Opacity(0.6)))
	tail := style.Of(style.Height(30))

	dynAttr := func(mode int, v float32) style.Attr {
		switch mode {
		case 0:
			return style.Attr{}
		case 1:
			return style.Radius(v)
		case 2:
			return style.Of(style.Radius(v), style.BorderWidth(1), style.BorderColor(palette[int(v)%len(palette)]))
		default:
			return style.Of(style.Background(palette[int(v)%len(palette)]), style.Hover(style.Radius(v+2)))
		}
	}

	var box Element
	tt := NewTester(func() {
		box = Box().Style(
			base,
			style.Width(wSig),
			style.Background(bgSig),
			style.When(onSig, whenAttr),
			style.Dynamic(func() style.Attr { return dynAttr(dynMode.Get(), dynVal.Get()) }),
			tail,
		)
	}, 300, 200)

	for step := range 400 {
		reactive.Batch(func() {
			if rng.IntN(2) == 0 {
				if rng.IntN(4) == 0 {
					wSig.Set(style.Auto)
				} else {
					wSig.Set(style.Px(float32(10 + rng.IntN(100))))
				}
			}
			if rng.IntN(2) == 0 {
				bgSig.Set(palette[rng.IntN(len(palette))])
			}
			if rng.IntN(3) == 0 {
				onSig.Set(rng.IntN(2) == 0)
			}
			if rng.IntN(2) == 0 {
				dynMode.Set(rng.IntN(4))
			}
			if rng.IntN(2) == 0 {
				dynVal.Set(float32(rng.IntN(16)))
			}
		})
		if step%37 == 0 {
			tt.e.sweepStyles()
		}
		tt.Frame()

		attrs := []style.Attr{base}
		if w := wSig.Peek(); w != 0 {
			attrs = append(attrs, style.Width(w))
		}
		attrs = append(attrs, style.Background(bgSig.Peek()))
		if onSig.Peek() {
			attrs = append(attrs, whenAttr)
		}
		attrs = append(attrs, dynAttr(dynMode.Peek(), dynVal.Peek()), tail)

		want := resolved(attrs...)
		want.canon()
		tt.e.styles.canonStates(&want)
		got := *tt.e.styles.get(tt.e.n(box.node()).style)
		got.canon()
		if !got.equal(&want) {
			t.Fatalf("step %d: merged style differs from fresh resolved style (w=%v bg=%v on=%v mode=%d val=%v)",
				step, wSig.Peek(), bgSig.Peek(), onSig.Peek(), dynMode.Peek(), dynVal.Peek())
		}
	}
}
