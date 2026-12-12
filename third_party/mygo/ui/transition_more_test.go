package ui

import (
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/egoist/mygo/internal/scene"
	"github.com/egoist/mygo/style"
)

// The tests of transitions from before 1.0 (docs/rfc/pre-1.0-tests/motion.md).

// changed makes the frame a change goes in, and then frames until d has
// passed since that frame's time, as the old tests' clock did: a track
// starts at the time of the frame that changed it.
func changed(tt *Tester, d time.Duration) {
	tt.Frame()
	if d > 0 {
		tt.Advance(d - 16*time.Millisecond)
	}
}

// untilRest makes frames until nothing moves.
func untilRest(t *testing.T, tt *Tester) {
	t.Helper()
	for range 600 {
		if !tt.Animating() {
			return
		}
		tt.Frame()
	}
	t.Fatal("the window never came to rest")
}

// TestTransitionMovesElements checks that rows a Position transition
// moves glide from where they were to their new places in step.
func TestTransitionMovesElements(t *testing.T) {
	order := NewSignalFunc([]string{"A", "B"}, nil)
	tr := &Transition{Position: true, Animation: Animation{Duration: 200 * time.Millisecond, Ease: Linear}}
	var rows = map[string]Element{}
	tt := NewTester(func() {
		Column().Children(func() {
			For(order, func(s string) string { return s }, func(s string) {
				rows[s] = Row().Style(style.Height(20), Animate(tr)).Children(func() { Text(s) })
			})
		})
	}, 200, 100)
	y := func(s string) float32 { return rows[s].Bounds().Y }
	if y("B") != 20 {
		t.Fatalf("B starts at %v", y("B"))
	}
	order.Set([]string{"B", "A"})
	changed(tt, 0)
	if b := y("B"); b != 20 {
		t.Errorf("B jumped to %v as the change came", b)
	}
	tt.Advance(84 * time.Millisecond) // 100 ms in
	if b, a := y("B"), y("A"); !within(b, 10, 0.01) || !within(a, 10, 0.01) {
		t.Errorf("halfway, B is at %v and A at %v, not both at 10", b, a)
	}
	untilRest(t, tt)
	if b, a := y("B"), y("A"); b != 0 || a != 20 {
		t.Errorf("once over, B is at %v and A at %v", b, a)
	}
}

// TestTransitionMovesElementsInPopovers checks that elements gliding in
// a popover's panel move as they do in the window.
func TestTransitionMovesElementsInPopovers(t *testing.T) {
	order := NewSignalFunc([]string{"A", "B", "C"}, nil)
	open := NewSignal(true)
	tr := &Transition{Position: true, Animation: Animation{Duration: time.Second, Ease: Linear}}
	boxes := map[string]Element{}
	tt := NewTester(func() {
		anchor := ButtonBase().Label("anchor").Style(style.Width(40), style.Height(20))
		PopoverBase(anchor, open, func(Element) {
			Row().Children(func() {
				For(order, func(s string) string { return s }, func(s string) {
					boxes[s] = Box().Style(style.Width(20), style.Height(20), Animate(tr)).Children(func() { Text(s) })
				})
			})
		})
	}, 300, 200)
	a := boxes["A"].Bounds().X
	order.Set([]string{"C", "B", "A"})
	changed(tt, 500*time.Millisecond)
	if x := boxes["A"].Bounds().X - a; !within(x, 20, 0.01) {
		t.Errorf("halfway, A moved %v, not 20", x)
	}
	untilRest(t, tt)
	if x := boxes["A"].Bounds().X - a; x != 40 {
		t.Errorf("once over, A moved %v, not 40", x)
	}
}

// TestPopoversFollowMovingAnchors checks that a popover's panel stays
// below its anchor while a transition moves the anchor.
func TestPopoversFollowMovingAnchors(t *testing.T) {
	top := NewSignal(float32(0))
	open := NewSignal(true)
	var anchor, panel Element
	tt := NewTester(func() {
		Column().Children(func() {
			Box().Style(style.Dynamic(func() style.Attr { return style.Of(style.Width(10), style.Height(top.Get())) }))
			anchor = ButtonBase().Label("anchor").Style(style.Width(40), style.Height(20),
				Animate(&Transition{Position: true, Animation: Animation{Duration: time.Second, Ease: Linear}}))
			PopoverBase(anchor, open, func(p Element) {
				panel = p
				Text("P")
			})
		})
	}, 300, 300)
	top.Set(100)
	changed(tt, 0)
	for _, d := range []time.Duration{500 * time.Millisecond, time.Second} {
		tt.Advance(d)
		b := anchor.Bounds()
		if y := panel.Bounds().Y; y != b.Y+b.H {
			t.Errorf("the panel is at %v, below an anchor at %v", y, b)
		}
	}
	untilRest(t, tt)
	if y := anchor.Bounds().Y; y != 100 {
		t.Errorf("the anchor ends at %v", y)
	}
	if y := panel.Bounds().Y; y != 120 {
		t.Errorf("the panel ends at %v", y)
	}
}

// TestTransitionAnimatesOneAxis checks that Width and Height animate one
// side of the box, the other following the layout at once.
func TestTransitionAnimatesOneAxis(t *testing.T) {
	tr := NewSignal(&Transition{})
	paneW, panelH := NewSignal(float32(100)), NewSignal(float32(40))
	var panel Element
	tt := NewTester(func() {
		Column().Children(func() {
			Column().Style(style.Dynamic(func() style.Attr { return style.Width(paneW.Get()) })).Children(func() {
				panel = Column().Style(style.Dynamic(func() style.Attr {
					return style.Of(style.Width(paneW.Get()), style.Height(panelH.Get()), Animate(tr.Get()))
				}))
			})
		})
	}, 400, 400)
	size := func() (float32, float32) { r := panel.LayoutBounds(); return r.W, r.H }
	// start shows the panel at rest at 100×40, with tr.
	start := func(with *Transition) {
		tr.Set(with)
		paneW.Set(100)
		panelH.Set(40)
		tt.Frame()
		untilRest(t, tt)
		if w, h := size(); w != 100 || h != 40 {
			t.Fatalf("%+v: the panel rests at %v×%v", with, w, h)
		}
	}
	lin := Animation{Duration: 200 * time.Millisecond, Ease: Linear}
	for _, tc := range []struct {
		name         string
		tr           *Transition
		halfW, halfH float32
	}{
		{"Height", &Transition{Height: true, Animation: lin}, 300, 80},
		{"Width", &Transition{Width: true, Animation: lin}, 200, 120},
		{"Size", &Transition{Size: true, Animation: lin}, 200, 80},
		{"Width and Height", &Transition{Width: true, Height: true, Animation: lin}, 200, 80},
		{"Size with Height", &Transition{Size: true, Height: true, Animation: lin}, 200, 80},
		{"none chosen", &Transition{Animation: lin}, 300, 120},
		{"Colors alone", &Transition{Colors: true, Animation: lin}, 300, 120},
	} {
		start(tc.tr)
		tt.e.handle(func() {
			paneW.Set(300)
			panelH.Set(120)
		})
		changed(tt, 100*time.Millisecond)
		if w, h := size(); !within(w, tc.halfW, 0.01) || !within(h, tc.halfH, 0.01) {
			t.Errorf("%s: halfway, the panel is %v×%v, want %v×%v", tc.name, w, h, tc.halfW, tc.halfH)
		}
		untilRest(t, tt)
		if w, h := size(); w != 300 || h != 120 {
			t.Errorf("%s: once over, the panel is %v×%v", tc.name, w, h)
		}
	}
	// The width follows a drag 1:1 while the height opens: every frame of
	// the drag shows the pane's width, and the height goes on as it went.
	start(&Transition{Height: true, Animation: lin})
	panelH.Set(120)
	changed(tt, 0)
	for i := 1; i <= 4; i++ {
		paneW.Set(100 + float32(i)*30)
		tt.Advance(9 * time.Millisecond) // 25 ms a frame
		want := 40 + float32(i)*10
		if w, h := size(); w != paneW.Peek() || !within(h, want, 0.01) {
			t.Errorf("dragged for %d frames, the panel is %v×%v, want %v×%v", i, w, h, paneW.Peek(), want)
		}
	}
	// A drag alone, the height at rest, animates nothing.
	untilRest(t, tt)
	paneW.Set(150)
	tt.Frame()
	if w, h := size(); w != 150 || h != 120 || tt.Animating() {
		t.Errorf("dragged at rest, the panel is %v×%v, animating %v", w, h, tt.Animating())
	}
}

// TestTransitionHeightFollowsContentWhileWidthFollowsPane checks a
// column whose height follows its content, opening with a Height
// transition, in a pane the user drags wider: its width follows at once.
func TestTransitionHeightFollowsContentWhileWidthFollowsPane(t *testing.T) {
	paneW, open := NewSignal(float32(200)), NewSignal(false)
	var panel Element
	tt := NewTester(func() {
		Row().Style(style.Dynamic(func() style.Attr { return style.Width(paneW.Get()) })).Children(func() {
			panel = Column().Style(style.Grow(1), Animate(&Transition{Height: true, Animation: Animation{Duration: 200 * time.Millisecond, Ease: Linear}})).Children(func() {
				Text("Details").Style(style.Height(20))
				Show(open, func() { Text("Body").Style(style.Height(60)) })
			})
		})
	}, 600, 400)
	if r := panel.LayoutBounds(); r.W != 200 || r.H != 20 {
		t.Fatalf("the closed panel is %v×%v", r.W, r.H)
	}
	tt.e.handle(func() {
		open.Set(true)
		paneW.Set(300)
	})
	changed(tt, 100*time.Millisecond)
	if r := panel.LayoutBounds(); r.W != 300 || !within(r.H, 50, 0.01) {
		t.Errorf("halfway open while dragged, the panel is %v×%v, want 300×50", r.W, r.H)
	}
	untilRest(t, tt)
	if r := panel.LayoutBounds(); r.W != 300 || r.H != 80 {
		t.Errorf("open, the panel is %v×%v", r.W, r.H)
	}
}

// TestTransitionFadesColors checks the pixels of a background fading.
func TestTransitionFadesColors(t *testing.T) {
	red := NewSignal(false)
	tt := NewTester(func() {
		Box().Style(style.Dynamic(func() style.Attr {
			bg := style.RGB(0, 0, 255)
			if red.Get() {
				bg = style.RGB(255, 0, 0)
			}
			return style.Of(style.Width(50), style.Height(50), style.Background(bg), Animate(&Transition{Colors: true, Animation: Animation{Duration: 200 * time.Millisecond, Ease: Linear}}))
		}))
	}, 100, 100)
	if p := tt.Image().RGBAAt(25, 25); p.B != 255 {
		t.Fatalf("the box is %v", p)
	}
	red.Set(true) // at the last frame's time, which the track starts at
	tt.Advance(84 * time.Millisecond)
	if p := tt.Image().RGBAAt(25, 25); p.R < 110 || p.R > 145 || p.B < 110 || p.B > 145 {
		t.Errorf("halfway, the box is %v", p)
	}
	untilRest(t, tt)
	if p := tt.Image().RGBAAt(25, 25); p.R != 255 || p.B != 0 {
		t.Errorf("once over, the box is %v", p)
	}
}

// TestTransitionWithoutMotion checks that a Position transition moves at
// once while the desktop asks for less motion, glides once it no longer
// does, and that resizing the window moves nothing smoothly.
func TestTransitionWithoutMotion(t *testing.T) {
	x := NewSignal(float32(0))
	var moving Element
	tt := NewTester(func() {
		Box().Style(style.Width(style.Fill), style.Height(100)).Children(func() {
			Box().Style(style.Dynamic(func() style.Attr { return style.Of(style.Width(style.Percent(50)), style.Height(100)) })).Children(func() {
				moving = Text("Moving").Style(style.Dynamic(func() style.Attr {
					return style.Of(style.Position(style.Absolute), style.Left(x.Get()), Animate(&Transition{Position: true}))
				}))
			})
		})
	}, 300, 200)
	tt.SetReduceMotion(true)
	x.Set(50)
	tt.Frame()
	if r := moving.Bounds(); r.X != 50 {
		t.Errorf("without motion, it shows at %v", r.X)
	}
	tt.SetReduceMotion(false)
	x.Set(0)
	tt.Frame()
	if r := moving.Bounds(); r.X == 0 {
		t.Error("with motion, it jumped")
	}
	untilRest(t, tt)
	// Resizing the window moves nothing smoothly.
	tt.Resize(400, 200)
	if tt.Animating() {
		t.Error("as the window resized, it moves")
	}
}

// TestTransitionResizesAList checks that a list in a column closing and
// opening with a Size transition keeps showing its rows on the way.
func TestTransitionResizesAList(t *testing.T) {
	open := NewSignal(true)
	rows := make([]int, 1000)
	for i := range rows {
		rows[i] = i
	}
	tt := NewTester(func() {
		Row().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
			Column().Style(style.Dynamic(func() style.Attr {
				w := style.Px(0)
				if open.Get() {
					w = 200
				}
				return style.Of(style.Width(w), style.Height(style.Fill), style.NoShrink(true), style.Overflow(style.Clip),
					Animate(&Transition{Size: true, Animation: Animation{Duration: 200 * time.Millisecond, Ease: Linear}}))
			})).Children(func() {
				List(rows, func(i int) int { return i }, func(i int, _ ListRow) {
					Text(fmt.Sprintf("Row %d", i)).Style(style.Padding(4))
				}).Style(style.Grow(1))
			})
			Text("Main").Style(style.Grow(1))
		})
	}, 600, 300)
	if !tt.HasText("Row 0") {
		t.Fatal("the list shows no rows")
	}
	open.Set(false)
	changed(tt, 0)
	for i := 1; i <= 3; i++ {
		tt.Advance(34 * time.Millisecond) // 50 ms a frame
		if r, ok := tt.Find("Row 0"); !ok || r.W <= 0 {
			t.Errorf("after %d ms, the list shows no rows", i*50)
		}
	}
	untilRest(t, tt)
	if r, ok := tt.Find("Row 0"); ok && r.W > 0 && r.X < 0 {
		t.Errorf("the closed list still shows rows: %v", r)
	}
	open.Set(true)
	changed(tt, 100*time.Millisecond)
	if r, ok := tt.Find("Row 0"); !ok || r.W <= 0 {
		t.Error("the list opening shows no rows")
	}
}

// TestTransitionSpringKeepsGoing checks that a spring sent back keeps
// its velocity for a moment, and that Transitioning follows it.
func TestTransitionSpringKeepsGoing(t *testing.T) {
	x := NewSignal(float32(0))
	var box Element
	var moving Reader[bool]
	tt := NewTester(func() {
		Box().Style(style.Width(300), style.Height(100)).Children(func() {
			box = Box().Style(style.Dynamic(func() style.Attr {
				return style.Of(style.Width(20), style.Height(20), style.Position(style.Absolute), style.Left(x.Get()), Animate(&Transition{Position: true, Animation: Snappy}))
			}))
			moving = box.Transitioning()
		})
	}, 300, 100)
	x.Set(200)
	changed(tt, 100*time.Millisecond)
	before := box.Bounds().X
	if before <= 0 || before >= 200 {
		t.Fatalf("on its way, the box is at %v", before)
	}
	// Sent back, it keeps going forward for a moment, then turns.
	x.Set(0)
	tt.Frame()
	if b := box.Bounds().X; b <= before {
		t.Errorf("sent back, the box turned at once: %v, from %v", b, before)
	}
	tt.Frame()
	if !moving.Get() {
		t.Error("the box moving is not transitioning")
	}
	untilRest(t, tt)
	tt.Frame()
	if b := box.Bounds().X; b != 0 {
		t.Errorf("once over, the box is at %v", b)
	}
	if moving.Get() {
		t.Error("the box at rest is transitioning")
	}
}

// TestTransitionDelaysChanges checks that each element's Delay holds its
// change, as a stagger.
func TestTransitionDelaysChanges(t *testing.T) {
	y := NewSignal(float32(0))
	boxes := make([]Element, 3)
	tt := NewTester(func() {
		Box().Style(style.Width(300), style.Height(100)).Children(func() {
			for i := range 3 {
				tr := &Transition{Position: true, Animation: Animation{Duration: 100 * time.Millisecond, Ease: Linear, Delay: time.Duration(i) * 50 * time.Millisecond}}
				boxes[i] = Box().Style(style.Dynamic(func() style.Attr {
					return style.Of(style.Width(20), style.Height(20), style.Position(style.Absolute), style.Left(float32(i)*30), style.Top(y.Get()), Animate(tr))
				}))
			}
		})
	}, 300, 100)
	y.Set(60)
	changed(tt, 75*time.Millisecond)
	for i, want := range []float32{45, 15, 0} {
		if b := boxes[i].Bounds().Y; !within(b, want, 0.01) {
			t.Errorf("staggered, box %d is at %v, not %v", i, b, want)
		}
	}
}

// gone reports whether the node id of generation gen left the window.
func gone(tt *Tester, id nodeID, gen uint32) bool {
	n := tt.e.n(id)
	return n.gen != gen || n.flags&flagRemoved != 0 || n.parent == 0
}

// TestTransitionEntersAndExits checks rows of a For that collapse in and
// out: the first frame's come in at once, a new one opens, one gone
// closes taking no input and is then gone, and one back while it closes
// opens from where it was.
func TestTransitionEntersAndExits(t *testing.T) {
	items := NewSignalFunc([]string{"One", "Two"}, nil)
	tr := &Transition{Animation: Animation{Duration: 200 * time.Millisecond, Ease: Linear}}
	row := style.Of(style.Height(30), Animate(tr), style.Enter(style.Collapse(true)), style.Exit(style.Collapse(true)))
	clicks := map[string]int{}
	tt := NewTester(func() {
		Column().Children(func() {
			For(items, func(s string) string { return s }, func(s string) {
				Row().Label(s).Style(row).OnClick(func() { clicks[s]++ }).Children(func() { Text(s) })
			})
			Box().Label("below").Style(style.Height(10))
		})
	}, 200, 200)
	below := func() float32 { r, _ := tt.Find("below"); return r.Y }
	if tt.Animating() || below() != 60 {
		t.Fatalf("the first frame's rows come in: below at %v", below())
	}
	// A row comes in from the change, at the last frame's time.
	items.Set([]string{"New", "One", "Two"})
	tt.Frame()
	if y := below(); y < 60 || y > 62.5 {
		t.Fatalf("the new row starts at %v high", y-60)
	}
	tt.Advance(68 * time.Millisecond)
	if y := below() - 60; y < 14 || y > 16 {
		t.Errorf("halfway, the new row is %v high", y)
	}
	untilRest(t, tt)
	if y := below() - 60; y != 30 {
		t.Errorf("once in, the new row is %v high", y)
	}

	// Gone, a row closes, taking no input, and is then gone.
	one := tt.find("One")
	gen := tt.e.n(one).gen
	items.Set([]string{"New", "Two"})
	tt.Frame()
	if tt.HasText("One") {
		t.Error("the row gone is still found")
	}
	if gone(tt, one, gen) || tt.e.n(one).flags&flagExiting == 0 {
		t.Fatal("the row gone went at once")
	}
	tt.Advance(68 * time.Millisecond)
	if y := below() - 60; y < 14 || y > 16 {
		t.Errorf("halfway, the row leaving is %v high", y)
	}
	tt.ClickAt(Point{50, 35})
	if clicks["One"] != 0 {
		t.Error("the row leaving took a click")
	}
	untilRest(t, tt)
	if !gone(tt, one, gen) {
		t.Error("the row is still there once its exit ended")
	}

	// Back while it was leaving, a row comes back from where it was.
	items.Set([]string{"New", "Two", "Three"})
	untilRest(t, tt)
	items.Set([]string{"New", "Two"})
	tt.Advance(84 * time.Millisecond)
	items.Set([]string{"New", "Two", "Three"})
	tt.Frame()
	if y := below() - 60; y < 12 || y > 18 {
		t.Errorf("the row back does not start from where it was: %v high", y)
	}
	untilRest(t, tt)
	if y := below() - 60; y != 30 {
		t.Errorf("back, the row is %v high", y)
	}
}

// TestTransitionExitKeepsItsSpans checks that a rich text leaving with
// an Exit, where another takes its place in the same frame, paints with
// its own spans.
func TestTransitionExitKeepsItsSpans(t *testing.T) {
	red := style.RGB(200, 0, 0)
	first := NewSignal(true)
	tt := NewTester(func() {
		Column().Children(func() {
			Show(first, func() {
				RichText(func() {
					Text("one ")
					Text("two").Style(style.TextColor(red), style.Background(red))
				}).Style(Animate(&Transition{}), style.Exit(style.Opacity(0)))
			}, func() {
				RichText(func() {
					Spans([]Span{{Text: "a "}, {Text: "b "}, {Text: "c", Style: style.Of(style.TextColor(red), style.Background(red))}})
				})
			})
		})
	}, 200, 100)
	first.Set(false)
	tt.Frame()
	tt.Advance(48 * time.Millisecond)
	if !tt.Animating() {
		t.Fatal("the rich text gone has no exit")
	}
	if !tt.HasText("a b") {
		t.Errorf("the other rich text does not show: %q", tt.Texts())
	}
	// The one leaving paints its red run, behind its own words.
	img := tt.Image()
	red2 := 0
	for x := 0; x < 200; x++ {
		for y := 0; y < 40; y++ {
			if p := img.RGBAAt(x, y); p.R > 200 && p.G < 120 {
				red2++
			}
		}
	}
	if red2 == 0 {
		t.Error("the rich text leaving paints no red")
	}
	untilRest(t, tt)
}

// TestTransitionExitTiming checks that the Exit goes over ExitDuration,
// along ExitEase, after ExitDelay, and at once when they say so.
func TestTransitionExitTiming(t *testing.T) {
	shown := NewSignal(true)
	tr := NewSignal(&Transition{})
	var box Element
	tt := NewTester(func() {
		Column().Children(func() {
			Box().Style(style.Width(10), style.Height(10))
			Show(shown, func() {
				box = Box().Style(style.Dynamic(func() style.Attr {
					return style.Of(style.Width(50), style.Height(50), Animate(tr.Get()), style.Enter(style.Opacity(0)), style.Exit(style.Opacity(0)))
				}))
			})
		})
	}, 100, 100)
	opacity := func(id nodeID) float32 {
		if o, ok := tt.e.paintStyle(id).Opacity.Value(); ok {
			return o
		}
		return 1
	}
	// enter shows the box again, and returns its opacity after d.
	enter := func(d time.Duration) float32 {
		t.Helper()
		shown.Set(false)
		tt.Advance(10 * time.Second)
		shown.Set(true)
		tt.Frame()
		tt.Advance(d - 16*time.Millisecond)
		return opacity(box.node())
	}
	// exit removes the box, and returns its opacity after d, -1 once it
	// is gone.
	exit := func(d time.Duration) float32 {
		t.Helper()
		tt.Advance(10 * time.Second)
		id := box.node()
		gen := tt.e.n(id).gen
		shown.Set(false)
		tt.Advance(d - 16*time.Millisecond)
		o := float32(-1)
		if !gone(tt, id, gen) {
			o = opacity(id)
		}
		shown.Set(true)
		tt.Advance(10 * time.Second)
		return o
	}
	nearly := func(what string, got, want float32) {
		t.Helper()
		if !within(got, want, 0.02) {
			t.Errorf("%s: %v, want %v", what, got, want)
		}
	}
	lin := Animation{Duration: time.Second, Ease: Linear}
	// The Exit goes over its ExitDuration, along its ExitEase, the Enter
	// over Duration.
	tr.Set(&Transition{Animation: lin, ExitDuration: 100 * time.Millisecond})
	tt.Frame()
	nearly("entering over a second, after half of it", enter(500*time.Millisecond), 0.5)
	nearly("going over 100 ms, after 50", exit(50*time.Millisecond), 0.5)
	if o := exit(120 * time.Millisecond); o != -1 {
		t.Errorf("going over 100 ms, after 120 it shows at %v", o)
	}
	tr.Set(&Transition{Animation: lin, ExitDuration: 100 * time.Millisecond, ExitEase: EaseIn})
	tt.Frame()
	nearly("going along EaseIn, after half of it", exit(50*time.Millisecond), 1-EaseIn(0.5))
	// Without either, it goes as it comes.
	tr.Set(&Transition{Animation: lin})
	tt.Frame()
	nearly("going over Duration, after half of it", exit(500*time.Millisecond), 0.5)
	// With a spring, ExitDuration makes the exit a curve, and the
	// Animation's Delay holds it.
	tr.Set(&Transition{Animation: Animation{Spring: SpringOptions{Duration: time.Second}, Delay: 50 * time.Millisecond},
		ExitDuration: 100 * time.Millisecond, ExitEase: Linear})
	tt.Frame()
	nearly("going after its delay", exit(100*time.Millisecond), 0.5)
	// A negative ExitDuration goes at once, while the Enter still comes in.
	tr.Set(&Transition{Animation: Snappy, ExitDuration: -1})
	tt.Frame()
	if o := exit(16 * time.Millisecond); o != -1 {
		t.Errorf("going at once, it shows at %v", o)
	}
	if o := enter(16 * time.Millisecond); o > 0.2 {
		t.Errorf("coming in with a spring, it starts at %v", o)
	}
	// A negative Duration shows every change at once: the Enter, the Exit.
	tr.Set(&Transition{Animation: Animation{Duration: -1}})
	tt.Frame()
	if o := enter(16 * time.Millisecond); o != 1 {
		t.Errorf("coming in at once, it shows at %v", o)
	}
	if o := exit(16 * time.Millisecond); o != -1 {
		t.Errorf("going at once, it shows at %v", o)
	}
	if tt.Animating() {
		t.Error("going at once, it keeps animating")
	}
}

// TestTransitionFadesShadows checks a Shadow coming, going and painting
// as it shows, an inner one where an outer was changing at once, and
// that Colors alone leaves shadows changing at once.
func TestTransitionFadesShadows(t *testing.T) {
	sh := NewSignal(style.BoxShadow{})
	tr := NewSignal(&Transition{Animation: Animation{Duration: 200 * time.Millisecond, Ease: Linear}})
	var box Element
	tt := NewTester(func() {
		Box().Style(style.Padding(20)).Children(func() {
			box = Box().Style(style.Dynamic(func() style.Attr {
				return style.Of(style.Width(50), style.Height(50), style.Shadow(sh.Get()), Animate(tr.Get()))
			}))
		})
	}, 100, 100)
	black := style.RGB(0, 0, 0)
	half := func() style.BoxShadow {
		tt.Advance(84 * time.Millisecond)
		return tt.e.paintStyle(box.node()).Shadow
	}
	// One appearing comes from a transparent one at no offset.
	sh.Set(style.BoxShadow{Y: 4, Blur: 8, Color: black})
	if s := half(); !within(s.Y, 2, 0.01) || !within(s.Blur, 4, 0.01) || s.Color.A < 120 || s.Color.A > 135 || s.Color.R != 0 {
		t.Errorf("halfway in, the shadow is %+v", s)
	}
	untilRest(t, tt)
	// One going goes to a transparent one.
	sh.Set(style.BoxShadow{})
	if s := half(); !within(s.Y, 2, 0.01) || s.Color.A < 120 || s.Color.A > 135 {
		t.Errorf("halfway out, the shadow is %+v", s)
	}
	untilRest(t, tt)
	if s := tt.e.paintStyle(box.node()).Shadow; s != (style.BoxShadow{}) {
		t.Errorf("once gone, the shadow is %+v", s)
	}
	// It paints as it shows: halfway, 5 DIPs out, at half its alpha.
	sh.Set(style.BoxShadow{Spread: 10, Color: style.RGB(255, 0, 0)})
	half()
	if p := tt.Image().RGBAAt(72, 45); p.G < 110 || p.G > 145 {
		t.Errorf("halfway in, the shadow paints %v", p)
	}
	untilRest(t, tt)
	if p := tt.Image().RGBAAt(72, 45); p.G != 0 || tt.Image().RGBAAt(77, 45).G != 0 {
		t.Errorf("once in, the shadow paints %v", p)
	}
	// An inner shadow where an outer one was changes at once.
	in := style.BoxShadow{Spread: 10, Color: style.RGB(255, 0, 0), Inset: true}
	sh.Set(in)
	if s := half(); s != in {
		t.Errorf("turned inward, the shadow is %+v", s)
	}
	untilRest(t, tt)
	// Colors alone leave the shadow changing at once; Shadow alone
	// animates it.
	tr.Set(&Transition{Colors: true, Animation: Animation{Duration: 200 * time.Millisecond, Ease: Linear}})
	tt.Frame()
	two := style.BoxShadow{Spread: 2, Color: black, Inset: true}
	sh.Set(two)
	if s := half(); s != two {
		t.Errorf("with Colors, the shadow is %+v", s)
	}
	tr.Set(&Transition{Shadow: true, Animation: Animation{Duration: 200 * time.Millisecond, Ease: Linear}})
	tt.Frame()
	sh.Set(style.BoxShadow{Spread: 6, Color: black, Inset: true})
	if s := half(); !within(s.Spread, 4, 0.01) {
		t.Errorf("with Shadow, halfway, the shadow is %+v", s)
	}
}

// TestTransitionPinsSubtreeToRestingPixels checks that what a Position
// transition moves paints its glyphs as at rest, moved by whole pixels
// with its boxes, the fraction left to the op's transform: no glyph is
// drawn anew on the way, and none drifts from its box.
func TestTransitionPinsSubtreeToRestingPixels(t *testing.T) {
	tr := &Transition{Position: true, Animation: Animation{Duration: 150 * time.Millisecond, Ease: Linear}}
	marker := func(s *scene.Scene) (scene.Op, bool) {
		for _, op := range s.Ops {
			if op.Kind == scene.OpFill && op.Color.R > 200 && op.Color.G < 40 {
				return op, true
			}
		}
		return scene.Op{}, false
	}
	glyphs := func(s *scene.Scene) (scene.Op, []scene.Glyph) {
		for _, op := range s.Ops {
			if op.Kind == scene.OpGlyphs {
				return op, s.Glyphs[op.Start:op.End]
			}
		}
		return scene.Op{}, nil
	}
	for _, scale := range []float32{2, 1.5} {
		t.Run(fmt.Sprintf("scale-%v", scale), func(t *testing.T) {
			x, y := NewSignal(float32(20)), NewSignal(float32(20))
			tt := NewTester(func() {
				Box().Style(style.Width(320), style.Height(160)).Children(func() {
					Row().Style(style.Dynamic(func() style.Attr {
						return style.Of(style.Position(style.Absolute), style.Left(x.Get()), style.Top(y.Get()), style.Gap(4), Animate(tr))
					})).Children(func() {
						Box().Style(style.Width(6), style.Height(12), style.Background(style.RGB(220, 30, 30)))
						Text("W iii").Style(style.FontSize(14), style.TextColor(style.RGB(0, 0, 0)))
					})
				})
			}, 320, 160)
			tt.SetScale(scale)
			// At rest at (33.3, 14.3).
			x.Set(33.3)
			y.Set(14.3)
			tt.Frame()
			untilRest(t, tt)
			op, gs := glyphs(tt.scene())
			rest := slices.Clone(gs)
			restMark, ok := marker(tt.scene())
			if !ok || len(rest) != 4 || op.Transform.Set {
				t.Fatalf("at rest: marker %v, %d glyphs, transform %+v", ok, len(rest), op.Transform)
			}
			restGap := restMark.Rect.X - rest[0].X
			// Back to (20, 20), then into (33.3, 14.3) again.
			x.Set(20)
			y.Set(20)
			tt.Frame()
			untilRest(t, tt)
			x.Set(33.3)
			y.Set(14.3)
			tt.Frame()
			frames := 0
			for tt.Animating() {
				tt.Frame()
				frames++
				op, gs := glyphs(tt.scene())
				mark, ok := marker(tt.scene())
				if !ok || len(gs) != len(rest) {
					t.Fatalf("frame %d: marker %v, %d glyphs", frames, ok, len(gs))
				}
				for i, g := range gs {
					r := rest[i]
					if g.U != r.U || g.V != r.V || g.W != r.W || g.H != r.H {
						t.Errorf("frame %d glyph %d: drawn anew on the way: %+v, at rest %+v", frames, i, g, r)
					}
					if !within((g.X-gs[0].X)-(r.X-rest[0].X), 0, 1e-4) {
						t.Errorf("frame %d glyph %d: spacing %v, at rest %v", frames, i, g.X-gs[0].X, r.X-rest[0].X)
					}
				}
				// The marker and the text move as one.
				gap := mark.Rect.X + mark.Transform.X - (gs[0].X + op.Transform.X)
				if !within(gap, restGap, 1e-3) {
					t.Errorf("frame %d: marker to glyph %v px, at rest %v", frames, gap, restGap)
				}
			}
			if frames < 3 {
				t.Fatalf("the move took %d frames", frames)
			}
			op, _ = glyphs(tt.scene())
			if op.Transform.Set || tt.FrameRequested() {
				t.Errorf("at rest, the glyphs keep a transform %+v, or frames are asked for", op.Transform)
			}
		})
	}
}

// TestTransitionExitPinsMovingGhost checks that an element leaving as it
// moves goes on from where it showed, without a jump.
func TestTransitionExitPinsMovingGhost(t *testing.T) {
	show := NewSignal(true)
	x := NewSignal(float32(20))
	tr := &Transition{Position: true, Pose: true, Animation: Animation{Duration: 100 * time.Millisecond, Ease: Linear},
		ExitDuration: 100 * time.Millisecond, ExitEase: Linear}
	var item Element
	tt := NewTester(func() {
		Box().Style(style.Width(300), style.Height(100)).Children(func() {
			Show(show, func() {
				item = Box().Style(style.Dynamic(func() style.Attr {
					return style.Of(style.Position(style.Absolute), style.Left(x.Get()), style.Top(20), Animate(tr), style.Exit(style.X(-33.3)))
				})).Children(func() {
					Text("W iii").Style(style.FontSize(14), style.TextColor(style.RGB(0, 0, 0)))
				})
			})
		})
	}, 300, 100)
	tt.SetScale(1.5)
	visX := func() float32 {
		for _, op := range tt.scene().Ops {
			if op.Kind == scene.OpGlyphs {
				return tt.scene().Glyphs[op.Start].X + op.Transform.X
			}
		}
		t.Fatal("no glyphs")
		return 0
	}
	// Moving to 60.4, then leaving on the way.
	x.Set(60.4)
	tt.Frame()
	tt.Advance(24 * time.Millisecond)
	before := item.Bounds().X
	pre := visX()
	show.Set(false)
	tt.Frame()
	// One frame on: it went on toward its place and its Exit, not back.
	if b := item.Bounds().X; b < before-33.3*0.16-1 || b > before+0.41*16+1 {
		t.Errorf("leaving, it jumped from %v to %v", before, b)
	}
	if v := visX(); v < pre-33.3*0.16*1.5-1.5 || v > pre+0.41*16*1.5+1.5 {
		t.Errorf("leaving, its text jumped from %v to %v px", pre, v)
	}
	untilRest(t, tt)
	if tt.FrameRequested() {
		t.Error("gone, the window asks for frames")
	}
}

// TestListDividers checks that a List draws dividers between its rows,
// not after the last.
func TestListDividers(t *testing.T) {
	red := style.RGB(255, 0, 0)
	tt := NewTester(func() {
		List([]int{0, 1, 2}, func(i int) int { return i }, func(i int, _ ListRow) {
			Box().Style(style.Height(20))
		}).RowStyle(style.Padding(0)).Style(style.Height(100), style.Padding(0)).Dividers(style.Rule{Width: 1, Color: red})
	}, 200, 100)
	img := tt.Image()
	for _, y := range []int{20, 40} {
		if p := img.RGBAAt(50, y); p.R != 255 || p.G != 0 {
			if q := img.RGBAAt(50, y-1); q.R != 255 || q.G != 0 {
				t.Errorf("no divider at y %d: %v", y, p)
			}
		}
	}
	if p := img.RGBAAt(50, 60); p.R == 255 && p.G == 0 {
		t.Error("a divider after the last row")
	}
}

// TestThemeSwitchDisableAnimations: DisableAnimations before the theme
// changes, or in a watch of it, has the elements whose transitions
// animate their colors take the new theme's at once, as for any other
// change; without it they cross-fade (#3051).
func TestThemeSwitchDisableAnimations(t *testing.T) {
	for _, how := range []string{"fade", "before", "watch"} {
		t.Run(how, func(t *testing.T) {
			var c *Context
			tt := NewTester(func() {
				c = Current()
				if how == "watch" {
					Watch(func() bool { return c.Theme().Dark }, func(bool, bool) { c.DisableAnimations() })
				}
				Box().Style(style.Width(40), style.Height(40), style.Background(style.LightDark(style.Hex("#ffffff"), style.Hex("#000000"))),
					Animate(&Transition{Animation: Animation{Duration: 200 * time.Millisecond}, Colors: true}))
			}, 50, 50)
			if how == "before" {
				c.DisableAnimations()
			}
			tt.SetDark(true)
			px := tt.Image().RGBAAt(20, 20)
			if how == "fade" {
				if px.R == 0 || !tt.Animating() {
					t.Errorf("the theme switch shows %v at once, animating %v: no cross-fade", px, tt.Animating())
				}
				return
			}
			if px.R != 0 {
				t.Errorf("the frame of the theme switch shows %v, not black", px)
			}
			if tt.Animating() {
				t.Error("the theme switch animates")
			}
		})
	}
}
