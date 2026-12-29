package ui

import (
	"math"
	"testing"
	"time"

	"github.com/egoist/mygo/style"
)

// linear animates over 160 ms at one speed, which makes the values of
// the frames between easy to tell.
var linear = &Transition{Animation: Animation{Duration: 160 * time.Millisecond, Ease: Linear}}

func TestSpringFollowsOnePathWhateverTheFrames(t *testing.T) {
	for _, damping := range []float64{5, 2 * math.Sqrt(170), 60} {
		m, k, c, _ := SpringOptions{Damping: damping}.physics()
		ax, av := solveSpring(-100, 0, m, k, c, 1)
		bx, bv := -100.0, 0.0
		for range 120 {
			bx, bv = solveSpring(bx, bv, m, k, c, 1.0/120)
		}
		if math.Abs(ax-bx) > 1e-6 || math.Abs(av-bv) > 1e-6 {
			t.Errorf("damping %v: one step %v at %v, 120 steps %v at %v", damping, ax, av, bx, bv)
		}
	}
}

func TestTrackRetargetKeepsVelocity(t *testing.T) {
	at := time.Unix(1000, 0)
	var tr track
	tr.jump([]float64{0}, at)
	tr.to([]float64{100}, Smooth, at)
	at = at.Add(120 * time.Millisecond)
	tr.advance(at)
	v0 := tr.velocity[0]
	if tr.value[0] <= 0 || v0 <= 0 {
		t.Fatalf("the spring did not go: %v at %v/s", tr.value[0], v0)
	}
	tr.to([]float64{-50}, Smooth, at)
	if tr.velocity[0] != v0 {
		t.Fatalf("a new target took the velocity: %v, was %v", tr.velocity[0], v0)
	}
	x := tr.value[0]
	tr.advance(at.Add(5 * time.Millisecond))
	if tr.value[0] < x {
		t.Fatal("a new target stopped the value dead")
	}
	tr.advance(at.Add(5 * time.Second))
	if tr.moving || tr.value[0] != -50 {
		t.Fatalf("the spring is not at rest at its target: %v, moving %v", tr.value[0], tr.moving)
	}
}

func TestTrackCurveAndDelay(t *testing.T) {
	at := time.Unix(1000, 0)
	var tr track
	tr.jump([]float64{0}, at)
	tr.to([]float64{100}, Animation{Duration: 100 * time.Millisecond, Ease: Linear, Delay: 50 * time.Millisecond}, at)
	tr.advance(at.Add(40 * time.Millisecond))
	if tr.value[0] != 0 {
		t.Fatalf("moved during its delay: %v", tr.value[0])
	}
	tr.advance(at.Add(100 * time.Millisecond))
	if math.Abs(tr.value[0]-50) > 1e-6 {
		t.Fatalf("halfway along the curve: %v, want 50", tr.value[0])
	}
	tr.advance(at.Add(200 * time.Millisecond))
	if tr.value[0] != 100 || tr.moving || tr.pending {
		t.Fatalf("at the end: %v, moving %v", tr.value[0], tr.moving)
	}
}

func TestEasings(t *testing.T) {
	for name, ease := range map[string]Easing{"linear": Linear, "in": EaseIn, "out": EaseOut, "inout": EaseInOut,
		"bezier": CubicBezier(0.25, 0.1, 0.25, 1)} {
		if ease(0) != 0 || math.Abs(float64(ease(1)-1)) > 1e-5 {
			t.Errorf("%s: %v to %v", name, ease(0), ease(1))
		}
	}
	if v := CubicBezier(0, 0, 1, 1)(0.3); math.Abs(float64(v-0.3)) > 1e-4 {
		t.Errorf("a straight Bézier is linear: %v", v)
	}
	if d := Smooth.Spring.SettleTime(); d < 300*time.Millisecond || d > 2*time.Second {
		t.Errorf("Smooth settles in %v", d)
	}
}

// hoverTester shows a 100×40 box labeled "box" that goes from red to blue
// when hovered, with tr.
func hoverTester(tr *Transition) (*Tester, nodeID) {
	tt := NewTester(func() {
		Box().Label("box").OnClick(func() {}).Style(
			style.Width(100), style.Height(40), style.Background(style.RGB(255, 0, 0)),
			style.Hover(style.Background(style.RGB(0, 0, 255))),
			Animate(tr),
		)
	}, 200, 100)
	return tt, tt.find("box")
}

func TestHoverColorTransitionPaintsOnly(t *testing.T) {
	tt, id := hoverTester(linear)
	e := tt.e
	before := tt.Stats()
	tt.MoveTo(Point{50, 20})
	if !tt.Animating() || !tt.FrameRequested() {
		t.Fatal("the hover did not start a transition")
	}
	tt.Advance(64 * time.Millisecond) // 80 ms in
	c := e.paintStyle(id).Background
	if c.B < 100 || c.B > 155 || c.R < 100 || c.R > 155 {
		t.Fatalf("halfway, the background is %+v", c)
	}
	if px := tt.Image().RGBAAt(50, 20); px.B < 100 || px.B > 155 {
		t.Fatalf("halfway, the frame shows %+v", px)
	}
	for range 10 {
		tt.Frame()
	}
	if tt.Animating() || tt.FrameRequested() {
		t.Fatal("at rest, the window still asks for frames")
	}
	if c := e.paintStyle(id).Background; c != style.RGB(0, 0, 255) {
		t.Fatalf("at rest, the background is %+v", c)
	}
	d := diff(tt.Stats(), before)
	if d.Bindings != 0 || d.Measured != 0 || d.Arranged != 0 {
		t.Fatalf("the transition ran %d bindings, measured %d and arranged %d nodes", d.Bindings, d.Measured, d.Arranged)
	}
	// Back, from where it is.
	tt.MoveTo(Point{150, 80})
	tt.Advance(64 * time.Millisecond)
	if c := e.paintStyle(id).Background; c.R < 100 || c.R > 155 {
		t.Fatalf("halfway back, the background is %+v", c)
	}
}

func TestOpacityBindingAnimatesWithoutBindings(t *testing.T) {
	on := NewSignal(true)
	var id nodeID
	tt := NewTester(func() {
		Column().Children(func() {
			for range 20 {
				Text("row")
			}
			Box().Label("fading").Style(style.Dynamic(func() style.Attr {
				s := style.Of(style.Width(50), style.Height(50), style.Background(style.RGB(0, 0, 0)), Animate(&Transition{Opacity: true}))
				if !on.Get() {
					s = style.Of(s, style.Opacity(0))
				}
				return s
			})).Children(func() { Text("inside") })
		})
	}, 200, 600)
	id = tt.find("fading")
	on.Set(false)
	tt.Frame()
	before := tt.Stats()
	frames := 0
	for tt.Animating() {
		tt.Frame()
		frames++
		if frames > 200 {
			t.Fatal("the fade never came to rest")
		}
	}
	d := diff(tt.Stats(), before)
	if frames < 5 {
		t.Fatalf("the fade took %d frames", frames)
	}
	if d.Bindings != 0 || d.Measured != 0 || d.Shaped != 0 || d.Arranged != 0 {
		t.Fatalf("over %d frames the fade ran %d bindings, measured %d, shaped %d and arranged %d", frames, d.Bindings, d.Measured, d.Shaped, d.Arranged)
	}
	// Each frame paints the fading box and its text, and copies the rest.
	if d.Painted > frames*6 {
		t.Fatalf("over %d frames the fade painted %d nodes", frames, d.Painted)
	}
	if o := tt.e.paintStyle(id).Opacity; !fracSet(o) || fracV(o) != 0 {
		t.Fatalf("at rest the opacity is %+v", o)
	}
	if tt.FrameRequested() {
		t.Fatal("at rest the window asks for frames")
	}
	s := tt.Stats()
	tt.Frame()
	if tt.Stats().Painted != s.Painted {
		t.Fatal("an idle frame painted")
	}
}

func TestPoseMovesPaintAndPointerNotLayout(t *testing.T) {
	clicks := 0
	tt := NewTester(func() {
		Column().Children(func() {
			Box().Label("moved").OnClick(func() { clicks++ }).Style(
				style.Width(40), style.Height(40), style.Background(style.RGB(255, 0, 0)), style.Translate(100, 10),
			)
			Box().Label("after").Style(style.Width(40), style.Height(40))
		})
	}, 300, 200)
	if r, _ := tt.Find("after"); r.Y != 40 {
		t.Fatalf("the pose moved the layout: the next box is at %v", r.Y)
	}
	img := tt.Image()
	if px := img.RGBAAt(120, 30); px.R != 255 || px.G != 0 {
		t.Fatalf("where the pose moved it, the frame shows %+v", px)
	}
	if px := img.RGBAAt(20, 20); px.R == 255 && px.G == 0 {
		t.Fatal("the box still paints where the layout put it")
	}
	tt.ClickAt(Point{20, 20})
	if clicks != 0 {
		t.Fatal("the box took a click where it does not show")
	}
	tt.ClickAt(Point{120, 30})
	if clicks != 1 {
		t.Fatal("the box took no click where it shows")
	}
}

func TestPoseScalesAroundItsCenter(t *testing.T) {
	clicks := 0
	tt := NewTester(func() {
		Box().Style(style.Padding(50)).Children(func() {
			Box().OnClick(func() { clicks++ }).Style(
				style.Width(40), style.Height(40), style.Background(style.RGB(0, 128, 0)), style.Scale(2),
			)
		})
	}, 200, 200)
	// The box is at 50..90; scaled by 2 around its center, 30..110.
	img := tt.Image()
	if px := img.RGBAAt(35, 35); px.G != 128 {
		t.Fatalf("scaled, the box does not reach (35, 35): %+v", px)
	}
	tt.ClickAt(Point{105, 105})
	if clicks != 1 {
		t.Fatal("scaled, the box took no click at its new corner")
	}
}

func TestPoseTransitionAndReduceMotion(t *testing.T) {
	for _, reduce := range []bool{false, true} {
		lifted := NewSignal(false)
		tt := NewTester(func() {
			Box().Label("card").Style(style.Dynamic(func() style.Attr {
				s := style.Of(style.Width(40), style.Height(40), style.Background(style.RGB(0, 0, 0)), Animate(linear))
				if lifted.Get() {
					s = style.Of(s, style.Y(100))
					s = style.Of(s, style.Background(style.RGB(255, 255, 255)))
				}
				return s
			}))
		}, 200, 200)
		tt.SetReduceMotion(reduce)
		id := tt.find("card")
		lifted.Set(true)
		tt.Advance(64 * time.Millisecond)
		st := tt.e.paintStyle(id)
		y := st.Pose.Y
		if reduce && y != 100 {
			t.Errorf("with less motion, the pose went to %v, not at once to 100", y)
		}
		if !reduce && (y < 30 || y > 70) {
			t.Errorf("halfway, the pose is at %v", y)
		}
		// The color fades either way.
		if g := st.Background.G; g < 80 || g > 175 {
			t.Errorf("reduce %v: halfway, the background is %+v", reduce, st.Background)
		}
	}
}

func TestShowEntersAndExits(t *testing.T) {
	open := NewSignal(false)
	clicks := 0
	fade := style.Of(
		style.Width(60), style.Height(60), style.Background(style.RGB(255, 0, 0)),
		Animate(linear),
		style.Enter(style.Opacity(0), style.Y(20)),
		style.Exit(style.Opacity(0)),
	)
	tt := NewTester(func() {
		Column().Children(func() {
			Show(open, func() {
				Box().Label("panel").Style(fade).Children(func() { Text("hello") })
			})
			Box().Label("below").OnClick(func() { clicks++ }).Style(style.Width(60), style.Height(60))
		})
	}, 200, 200)
	open.Set(true)
	tt.Frame()
	id := tt.find("panel")
	tt.Advance(64 * time.Millisecond)
	st := tt.e.paintStyle(id)
	if o := fracV(st.Opacity); !fracSet(st.Opacity) || o < 0.3 || o > 0.7 {
		t.Fatalf("coming in, the opacity is %+v", st.Opacity)
	}
	if y := st.Pose.Y; y < 6 || y > 14 {
		t.Fatalf("coming in, the pose is at %v", y)
	}
	for tt.Animating() {
		tt.Frame()
	}
	if r, _ := tt.Find("below"); r.Y != 60 {
		t.Fatalf("below the panel is at %v", r.Y)
	}
	open.Set(false)
	tt.Frame()
	if tt.HasText("hello") {
		t.Fatal("what leaves still reads as shown")
	}
	if r, _ := tt.Find("below"); r.Y != 0 {
		t.Fatalf("what leaves takes room: below is at %v", r.Y)
	}
	if !tt.Animating() || tt.e.n(id).flags&flagRemoved != 0 {
		t.Fatal("the panel went at once")
	}
	tt.Advance(48 * time.Millisecond)
	if o := fracV(tt.e.paintStyle(id).Opacity); o < 0.3 || o > 0.7 {
		t.Fatalf("going out, the opacity is %v", o)
	}
	if px := tt.Image().RGBAAt(30, 30); px.R < 200 || px.G < 60 || px.G > 200 {
		t.Fatalf("going out, the panel shows %+v over white", px)
	}
	// The panel lets the pointer through to what moved under it.
	tt.ClickAt(Point{30, 30})
	if clicks != 1 {
		t.Fatal("the panel leaving took the click")
	}
	for range 20 {
		tt.Frame()
	}
	if tt.Animating() || tt.e.n(id).flags&flagRemoved == 0 && tt.e.n(id).gen == tt.e.nodes[id].gen && tt.e.n(id).parent != 0 {
		t.Fatal("the panel stays once it left")
	}
	if px := tt.Image().RGBAAt(30, 90); px.G != 255 {
		t.Fatalf("once out, the frame shows %+v", px)
	}
	// It comes in again, made anew.
	open.Set(true)
	tt.Frame()
	if !tt.HasText("hello") {
		t.Fatal("the panel did not come back")
	}
}

func TestFirstFrameDoesNotEnter(t *testing.T) {
	tt := NewTester(func() {
		Box().Label("box").Style(style.Width(10), style.Height(10), Animate(linear), style.Enter(style.Opacity(0)))
	}, 100, 100)
	if tt.Animating() {
		t.Fatal("the window's first frame came in")
	}
}

type item struct {
	ID    int
	Title string
}

func TestForRowsGlideAndLeave(t *testing.T) {
	items := NewSignalFunc([]item{{1, "one"}, {2, "two"}, {3, "three"}}, nil)
	row := style.Of(
		style.Height(20), Animate(&Transition{Position: true, Opacity: true, Animation: linear.Animation}),
		style.Exit(style.Opacity(0)),
	)
	tt := NewTester(func() {
		Column().Children(func() {
			For(items, func(it item) int { return it.ID }, func(it item) {
				Box().Label(it.Title).Style(row).Children(func() { Text(it.Title) })
			})
		})
	}, 200, 200)
	three := tt.find("three")
	one := tt.find("one")
	// The first goes: three glides up from 40 to 20 as one fades.
	items.Set([]item{{2, "two"}, {3, "three"}})
	tt.Frame()
	if tt.HasText("one") {
		t.Fatal("the row leaving still reads as shown")
	}
	tt.Advance(64 * time.Millisecond)
	m, _ := tt.e.matrixOf(three, tt.e.absRect(three))
	_, y := m.Point(0, 0)
	if at := tt.e.absRect(three).Y + y; at < 25 || at > 35 {
		t.Fatalf("halfway, three shows at %v, want about 30", at)
	}
	if o := fracV(tt.e.paintStyle(one).Opacity); o < 0.3 || o > 0.7 {
		t.Fatalf("halfway, one's opacity is %v", o)
	}
	for tt.Animating() {
		tt.Frame()
	}
	if tt.e.n(one).flags&flagRemoved == 0 && tt.e.n(one).parent != 0 {
		t.Fatal("one stays once it left")
	}
	if texts := tt.Texts(); len(texts) != 2 || texts[0] != "two" || texts[1] != "three" {
		t.Fatalf("the rows are %q", texts)
	}
	// Swapped, they cross.
	items.Set([]item{{3, "three"}, {2, "two"}})
	tt.Frame()
	tt.Advance(64 * time.Millisecond)
	if !tt.Animating() {
		t.Fatal("the rows moving do not glide")
	}
	for tt.Animating() {
		tt.Frame()
	}
	if r, _ := tt.Find("three"); r.Y != 0 {
		t.Fatalf("three is at %v", r.Y)
	}
}

func TestPopoverExitsBeforeItsLayerGoes(t *testing.T) {
	open := NewSignal(false)
	tt := NewTester(func() {
		a := Button("anchor")
		Popover(a, open, func(panel Element) {
			panel.Style(Animate(linear), style.Enter(style.Opacity(0)), style.Exit(style.Opacity(0)))
			Text("inside")
		})
	}, 300, 300)
	open.Set(true)
	tt.Frame()
	if !tt.Animating() {
		t.Fatal("the popover did not come in")
	}
	for tt.Animating() {
		tt.Frame()
	}
	open.Set(false)
	tt.Frame()
	if len(tt.e.layers) != 1 || !tt.e.layers[0].ghost {
		t.Fatalf("closing, the popover's layer went at once (%d layers)", len(tt.e.layers))
	}
	if tt.HasText("inside") {
		t.Fatal("the popover leaving still reads as shown")
	}
	// Open again on the way out: a new panel, the old one going on.
	open.Set(true)
	tt.Frame()
	if len(tt.e.layers) != 2 || !tt.HasText("inside") {
		t.Fatalf("opened again, %d layers, texts %q", len(tt.e.layers), tt.Texts())
	}
	for tt.Animating() {
		tt.Frame()
	}
	if len(tt.e.layers) != 1 || tt.e.layers[0].ghost {
		t.Fatal("the layer left stays once its panel went")
	}
	open.Set(false)
	tt.Frame()
	for tt.Animating() {
		tt.Frame()
	}
	if len(tt.e.layers) != 0 {
		t.Fatalf("%d layers stay", len(tt.e.layers))
	}
}

// colors is a transition of colors.
var colors = &Transition{Animation: linear.Animation, Colors: true}

func TestThemeChangeAnimatesColors(t *testing.T) {
	tt := NewTester(func() {
		Box().Label("box").Style(style.Width(20), style.Height(20), style.Background(style.Palette.Background), Animate(colors))
		// A transition of opacity alone takes the new colors at once.
		Box().Label("faded").Style(style.Width(20), style.Height(20), style.Background(style.Palette.Background),
			Animate(&Transition{Animation: linear.Animation, Opacity: true}))
	}, 100, 100)
	id := tt.find("box")
	light := tt.e.theme.Resolve(tt.e.paintStyle(id).Background)
	tt.e.setTheme(DarkTheme())
	tt.Advance(64 * time.Millisecond)
	if !tt.Animating() {
		t.Fatal("the theme changed at once")
	}
	if f := tt.find("faded"); tt.e.theme.Resolve(tt.e.paintStyle(f).Background) != tt.e.theme.Resolve(style.Palette.Background) {
		t.Error("a transition without colors animated the theme's")
	}
	mid := tt.e.paintStyle(id).Background
	dark := tt.e.theme.Resolve(style.Palette.Background)
	if mid.R == light.R || mid.R == dark.R {
		t.Fatalf("halfway, the background is %+v, from %+v to %+v", mid, light, dark)
	}
	for tt.Animating() {
		tt.Frame()
	}
	if c := tt.e.paintStyle(id).Background; c != style.Palette.Background {
		t.Fatalf("at rest the background is %+v", c)
	}
}

func TestSizeTransitionLaysOutOnTheWay(t *testing.T) {
	open := NewSignal(false)
	tt := NewTester(func() {
		Box().Label("panel").Style(style.Dynamic(func() style.Attr {
			s := style.Of(style.Width(100), style.Height(20), style.Overflow(style.Clip), Animate(&Transition{Size: true, Animation: linear.Animation}))
			if open.Get() {
				s = style.Of(s, style.Height(120))
			}
			return s
		})).Children(func() {
			Box().Label("fill").Style(style.Grow(1))
		})
	}, 200, 200)
	open.Set(true)
	tt.Frame()
	tt.Advance(64 * time.Millisecond)
	r, _ := tt.Find("panel")
	if r.H < 50 || r.H > 90 {
		t.Fatalf("halfway, the panel is %v high", r.H)
	}
	if f, _ := tt.Find("fill"); f.H != r.H {
		t.Fatalf("its content laid out at %v, not at its height on the way, %v", f.H, r.H)
	}
	for tt.Animating() {
		tt.Frame()
	}
	if r, _ := tt.Find("panel"); r.H != 120 {
		t.Fatalf("at rest, the panel is %v high", r.H)
	}
	if tt.FrameRequested() {
		t.Fatal("at rest, the window asks for frames")
	}
}

// A panel resizing takes the room it shows on the way: what is beside it
// moves and grows with it, from the first frame on.
func TestSizeTransitionMovesSiblings(t *testing.T) {
	open := NewSignal(true)
	var panel, content Element
	tt := NewTester(func() {
		Row().Style(style.Height(120)).Children(func() {
			panel = Column().Style(style.Dynamic(func() style.Attr {
				w := style.Px(0)
				if open.Get() {
					w = 170
				}
				return style.Of(style.Width(w), style.NoShrink(true), style.Overflow(style.Clip), Animate(&Transition{Size: true, Animation: linear.Animation}))
			})).Children(func() {
				Text("Overview").Style(style.NoWrap(true), style.MaxLines(1))
			})
			content = Column().Style(style.Grow(1)).Children(func() { Text("Beside") })
		})
	}, 400, 200)
	for _, o := range []bool{false, true} {
		open.Set(o)
		tt.Frame()
		for i := range 4 {
			p, c := panel.Bounds(), content.Bounds()
			if c.X != p.W || c.W != 400-p.W {
				t.Fatalf("open %v: the panel %v wide, what is beside it at %v, %v wide", o, p.W, c.X, c.W)
			}
			if w := p.W; i == 2 && (w == 0 || w == 170) {
				t.Fatalf("open %v: the panel is %v wide on the way", o, w)
			}
			tt.Advance(32 * time.Millisecond)
		}
		for tt.Animating() {
			tt.Frame()
		}
	}
	if c := content.Bounds(); c.X != 170 || c.W != 230 {
		t.Fatalf("at rest, what is beside the panel is at %v, %v wide", c.X, c.W)
	}
}

func TestResizeDoesNotAnimate(t *testing.T) {
	tt := NewTester(func() {
		Box().Label("half").Style(style.Width(style.Percent(50)), style.Height(10), Animate(&Transition{Size: true, Position: true}))
	}, 200, 100)
	tt.Resize(400, 100)
	if tt.Animating() {
		t.Fatal("resizing the window animated")
	}
	if r, _ := tt.Find("half"); r.W != 200 {
		t.Fatalf("the box is %v wide", r.W)
	}
}

func TestContentTransitionRollsWithoutReshaping(t *testing.T) {
	for _, numeric := range []bool{false, true} {
		n := NewSignal(9)
		tt := NewTester(func() {
			Textf("%d", n).Style(style.FontSize(32)).
				ContentTransition(ContentTransition{Numeric: numeric, Animation: linear.Animation})
		}, 200, 100)
		n.Set(10)
		tt.Frame()
		if !tt.Animating() {
			t.Fatal("the text changed at once")
		}
		id := tt.find("10")
		cm := tt.e.ext[id].more.content.(*contentMotion)
		if numeric && (cm.down || len(cm.changedNew) != 2 || !cm.changedNew[0] || !cm.changedNew[1] || !cm.changedOld[0]) {
			t.Fatalf("9 to 10 rolls %v and %v, down %v", cm.changedOld, cm.changedNew, cm.down)
		}
		before := tt.Stats()
		tt.Advance(48 * time.Millisecond)
		mid := tt.scene()
		glyphs := 0
		for _, op := range mid.Ops {
			if op.Kind == 2 { // scene.OpGlyphs
				glyphs++
			}
		}
		if glyphs < 2 {
			t.Fatalf("numeric %v: halfway, %d runs of glyphs paint, not the old text and the new", numeric, glyphs)
		}
		for tt.Animating() {
			tt.Frame()
		}
		d := diff(tt.Stats(), before)
		if d.Bindings != 0 || d.Shaped != 0 || d.Measured != 0 {
			t.Fatalf("numeric %v: the transition ran %d bindings, shaped %d and measured %d", numeric, d.Bindings, d.Shaped, d.Measured)
		}
		if cm.old != nil || tt.FrameRequested() {
			t.Fatal("at rest, the old text is kept, or frames asked for")
		}
		n.Set(3)
		tt.Frame()
		if numeric && !cm.down {
			t.Fatal("10 to 3 does not roll down")
		}
	}
}

func TestDialogBackdropFadesWithItsPanel(t *testing.T) {
	open := NewSignal(false)
	tt := NewTester(func() {
		Button("behind")
		Dialog(open, func(panel Element) {
			panel.Style(Animate(linear), style.Enter(style.Scale(0.9), style.Opacity(0)), style.Exit(style.Opacity(0)))
			Text("Sure?")
		})
	}, 300, 300)
	open.Set(true)
	tt.Frame()
	root := tt.e.layers[0].root
	tt.Advance(48 * time.Millisecond)
	if o := tt.e.paintStyle(root).Opacity; !fracSet(o) || fracV(o) <= 0.1 || fracV(o) >= 0.9 {
		t.Fatalf("coming in, the backdrop's opacity is %+v", o)
	}
	for tt.Animating() {
		tt.Frame()
	}
	open.Set(false)
	tt.Frame()
	tt.Advance(48 * time.Millisecond)
	if o := tt.e.paintStyle(root).Opacity; !fracSet(o) || fracV(o) <= 0.1 || fracV(o) >= 0.9 {
		t.Fatalf("going, the backdrop's opacity is %+v", o)
	}
	// What is behind takes the pointer again at once.
	if err := tt.Click("behind"); err != nil {
		t.Fatal(err)
	}
	for tt.Animating() {
		tt.Frame()
	}
	if len(tt.e.layers) != 0 {
		t.Fatal("the dialog's layer stays")
	}
}

func TestFocusLeavesWhatExits(t *testing.T) {
	open := NewSignal(true)
	tt := NewTester(func() {
		Show(open, func() {
			Box().Style(Animate(linear), style.Exit(style.Opacity(0))).Children(func() {
				Button("inside")
			})
		})
		Button("outside")
	}, 200, 200)
	if err := tt.Focus("inside"); err != nil {
		t.Fatal(err)
	}
	open.Set(false)
	tt.Frame()
	if !tt.Animating() || tt.e.focused != 0 {
		t.Fatalf("leaving, animating %v, the focus at %d", tt.Animating(), tt.e.focused)
	}
	tt.Key(0, KeyTab)
	if !tt.Focused("outside") {
		t.Fatal("Tab went into what leaves")
	}
	for _, n := range tt.accessTree().Nodes {
		if n.Label == "inside" {
			t.Fatal("assistive technology reads what leaves")
		}
	}
}

func TestReduceMotionEnterFadesInPlace(t *testing.T) {
	open := NewSignal(false)
	tt := NewTester(func() {
		Show(open, func() {
			Box().Label("panel").Style(style.Width(10), style.Height(10), Animate(linear),
				style.Enter(style.Opacity(0), style.Y(40)))
		})
	}, 100, 100)
	tt.SetReduceMotion(true)
	open.Set(true)
	tt.Frame()
	tt.Advance(48 * time.Millisecond)
	st := tt.e.paintStyle(tt.find("panel"))
	if st.Pose.Y != 0 || fracV(st.Opacity) <= 0 || fracV(st.Opacity) >= 1 {
		t.Fatalf("with less motion it comes in at %v, opacity %v", st.Pose.Y, fracV(st.Opacity))
	}
}

func fracV(f style.Fraction) float32 { v, _ := f.Value(); return v }

func fracSet(f style.Fraction) bool { _, ok := f.Value(); return ok }

// A DialogBase's backdrop centers its panel unless its style places it,
// and fades with a panel that comes and goes, as Dialog's does; without
// a Transition of the panel's, it shows at once.
func TestDialogBaseCentersAndFades(t *testing.T) {
	open, sheet := NewSignal(false), NewSignal(false)
	tt := NewTester(func() {
		DialogBase(open, func(backdrop, panel Element) {
			panel.Style(style.Width(100), style.Height(50), Animate(linear), style.Enter(style.Y(20)), style.Exit(style.Opacity(0)))
			Text("Sure?")
		})
		DialogBase(sheet, func(backdrop, panel Element) {
			backdrop.Style(style.Justify(style.End))
			panel.Style(style.Width(100), style.Height(50)).Label("sheet")
		})
	}, 400, 300)
	open.Set(true)
	tt.Frame()
	root := tt.e.layers[0].root
	tt.Advance(48 * time.Millisecond)
	if o := tt.e.paintStyle(root).Opacity; !fracSet(o) || fracV(o) <= 0.1 || fracV(o) >= 0.9 {
		t.Fatalf("coming in, the backdrop's opacity is %+v", o)
	}
	for tt.Animating() {
		tt.Frame()
	}
	if r := tt.e.absRect(tt.e.layers[0].panel); r != (Rect{150, 125, 100, 50}) {
		t.Errorf("the panel is at %v, not centered", r)
	}
	open.Set(false)
	for tt.Animating() {
		tt.Frame()
	}
	sheet.Set(true)
	tt.Frame()
	if o := tt.e.paintStyle(tt.e.layers[0].root).Opacity; fracSet(o) && fracV(o) != 1 {
		t.Errorf("a backdrop whose panel has no motion shows at %+v", o)
	}
	if r, ok := tt.Find("sheet"); !ok || r != (Rect{150, 250, 100, 50}) {
		t.Errorf("the sheet is at %v, not at the bottom's middle", r)
	}

	// An empty Enter of the backdrop's keeps it from fading.
	still := NewSignal(false)
	tt = NewTester(func() {
		DialogBase(still, func(backdrop, panel Element) {
			backdrop.Style(style.Enter(), style.Exit())
			panel.Style(Animate(linear), style.Enter(style.Opacity(0)))
			Text("Still")
		})
	}, 400, 300)
	still.Set(true)
	tt.Frame()
	tt.Advance(48 * time.Millisecond)
	if o := tt.e.paintStyle(tt.e.layers[0].root).Opacity; fracSet(o) && fracV(o) != 1 {
		t.Errorf("a backdrop with an empty Enter fades: %+v", o)
	}
}

// TestPositionCurveTurnsFromWhereItShows checks that an element gliding
// to its new place on a curve, whose place moves again on its way, goes on
// from where it shows: back the way it came, or further on, with no frame
// moving it further than a glide's frame moves it.
func TestPositionCurveTurnsFromWhereItShows(t *testing.T) {
	for _, then := range []float32{0, 300, 400} {
		to := NewSignal[float32](0)
		tt := NewTester(func() {
			Row().Style(style.Width(style.Fill)).Children(func() {
				Box().Style(style.Width(to.Get))
				Box().Label("cell").Style(style.Width(20), style.Height(20),
					Animate(&Transition{Position: true, Animation: Animation{Duration: 320 * time.Millisecond}}))
			})
		}, 500, 100)
		x := func() float32 { r, _ := tt.Find("cell"); return r.X }
		step := float32(0) // the largest step of a glide of 300
		to.Set(300)
		for i := range 30 {
			if i == 4 {
				to.Set(then)
			}
			was := x()
			tt.Advance(16 * time.Millisecond)
			d := float32(math.Abs(float64(x() - was)))
			if i < 4 {
				step = max(step, d)
			} else if d > step+1 {
				t.Errorf("its place moved to %v on its way: a frame moved it %v from %v, a glide's frames at most %v", then, d, was, step)
				break
			}
		}
		if got := x(); got != then {
			t.Errorf("its place moved to %v on its way: it rests at %v", then, got)
		}
	}
}
