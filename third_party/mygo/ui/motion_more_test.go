package ui

import (
	"testing"
	"time"

	"github.com/egoist/mygo/style"
)

func TestPoseTurnsIn3D(t *testing.T) {
	turn := NewSignal(float32(0))
	clicks := 0
	tt := NewTester(func() {
		Box().Label("card").OnClick(func() { clicks++ }).Style(style.Dynamic(func() style.Attr {
			return style.Of(style.Width(100), style.Height(60), style.Background(style.RGB(255, 0, 0)), style.BackfaceHidden(true),
				style.Pose(style.Transform{RotateY: turn.Get(), Perspective: 400}))
		}))
	}, 200, 100)
	id := tt.find("card")
	turn.Set(60)
	tt.Frame()
	m, ok := tt.e.matrixOf(id, tt.e.absRect(id))
	if !ok || !m.Perspective() {
		t.Fatalf("a turn in perspective maps %+v", m)
	}
	// Turned by 60 degrees, the card looks about half as wide.
	x0, _ := m.Point(0, 30)
	x1, _ := m.Point(100, 30)
	if w := x1 - x0; w < 35 || w > 65 {
		t.Fatalf("turned 60 degrees, the card is %v wide", w)
	}
	if px := tt.Image().RGBAAt(50, 30); px.R != 255 || px.G != 0 {
		t.Fatalf("the middle of the turned card shows %+v", px)
	}
	if px := tt.Image().RGBAAt(5, 30); px.G != 255 {
		t.Fatalf("the left edge, which the turn took the card from, shows %+v", px)
	}
	tt.ClickAt(Point{50, 30})
	if clicks != 1 {
		t.Fatal("the turned card took no click")
	}
	// Its back to the viewer, it shows nothing and takes no click.
	turn.Set(150)
	tt.Frame()
	if px := tt.Image().RGBAAt(50, 30); px.G != 255 {
		t.Fatalf("with its back turned, the card shows %+v", px)
	}
	tt.ClickAt(Point{50, 30})
	if clicks != 1 {
		t.Fatal("the card with its back turned took a click")
	}
}

func TestPoseSkewsAndScalesAxes(t *testing.T) {
	r := Rect{0, 0, 100, 50}
	m, _ := poseMatrix(&style.Transform{ScaleX: 2, OriginX: style.Frac(0), OriginY: style.Frac(0)}, r, 0, 0)
	if x, y := m.Point(100, 50); x != 200 || y != 50 {
		t.Fatalf("ScaleX 2 maps the corner to %v, %v", x, y)
	}
	m, _ = poseMatrix(&style.Transform{SkewX: 45, OriginX: style.Frac(0), OriginY: style.Frac(0)}, r, 0, 0)
	if x, y := m.Point(0, 50); x < 49.9 || x > 50.1 || y != 50 {
		t.Fatalf("SkewX 45 maps the bottom left corner to %v, %v", x, y)
	}
}

func TestPoseTurnAnimates(t *testing.T) {
	flipped := NewSignal(false)
	tt := NewTester(func() {
		Box().Label("card").Style(style.Dynamic(func() style.Attr {
			st := style.Of(style.Width(100), style.Height(60), style.Background(style.RGB(255, 0, 0)), Animate(linear))
			if flipped.Get() {
				st = style.Of(st, style.Pose(style.Transform{RotateY: 180, Perspective: 800}))
			}
			return st
		}))
	}, 200, 100)
	id := tt.find("card")
	flipped.Set(true)
	tt.Frame()
	tt.Advance(48 * time.Millisecond)
	p := tt.e.paintStyle(id).Pose
	if p.RotateY < 60 || p.RotateY > 120 || p.Perspective != 800 {
		t.Fatalf("halfway, the pose is %+v", p)
	}
	before := tt.Stats()
	tt.Advance(20 * time.Millisecond)
	if d := tt.Stats(); d.Bindings != before.Bindings || d.Measured != before.Measured {
		t.Fatalf("a frame of a turn ran %d bindings, measured %d", d.Bindings-before.Bindings, d.Measured-before.Measured)
	}
}

// collapseTester shows a column of a row that Show makes, which comes and
// goes collapsing, above another labeled "below".
func collapseTester(open *Signal[bool]) *Tester {
	row := style.Of(
		style.Height(40), style.Background(style.RGB(255, 0, 0)), Animate(linear),
		style.Enter(style.Collapse(true)), style.Exit(style.Collapse(true)),
	)
	return NewTester(func() {
		Column().Children(func() {
			Show(open, func() {
				Box().Label("row").Style(row).Children(func() { Text("hello") })
			})
			Box().Label("below").Style(style.Height(40))
		})
	}, 200, 200)
}

func TestCollapseEntersAndExitsMovingSiblings(t *testing.T) {
	open := NewSignal(false)
	tt := collapseTester(open)
	open.Set(true)
	tt.Frame()
	tt.Advance(48 * time.Millisecond)
	if r, _ := tt.Find("below"); r.Y < 15 || r.Y > 25 {
		t.Fatalf("halfway in, below is at %v, want about 20", r.Y)
	}
	if r, _ := tt.Find("row"); r.H != 40 {
		t.Fatalf("the row coming in is laid out at %v high, not its 40", r.H)
	}
	if px := tt.Image().RGBAAt(50, 30); px.G != 255 {
		t.Fatalf("the row's part not shown yet paints %+v", px)
	}
	for tt.Animating() {
		tt.Frame()
	}
	if r, _ := tt.Find("below"); r.Y != 40 {
		t.Fatalf("once in, below is at %v", r.Y)
	}
	id := tt.find("row")
	open.Set(false)
	tt.Frame()
	tt.Advance(48 * time.Millisecond)
	if r, _ := tt.Find("below"); r.Y < 15 || r.Y > 25 {
		t.Fatalf("halfway out, below is at %v, want about 20", r.Y)
	}
	for tt.Animating() {
		tt.Frame()
	}
	if r, _ := tt.Find("below"); r.Y != 0 {
		t.Fatalf("once out, below is at %v", r.Y)
	}
	if n := tt.e.n(id); n.flags&flagRemoved == 0 && n.parent != 0 {
		t.Fatal("the row stays once collapsed")
	}
}

func TestCollapseAsAStyle(t *testing.T) {
	shut := NewSignal(true)
	tt := NewTester(func() {
		Column().Children(func() {
			Box().Label("panel").Style(style.Dynamic(func() style.Attr {
				return style.Of(style.Height(50), style.Collapse(shut.Get()), Animate(linear))
			})).Children(func() { Text("inside") })
			Box().Label("below").Style(style.Height(10))
		})
	}, 200, 200)
	if r, _ := tt.Find("below"); r.Y != 0 {
		t.Fatalf("collapsed, the panel takes %v", r.Y)
	}
	shut.Set(false)
	tt.Frame()
	tt.Advance(48 * time.Millisecond)
	if r, _ := tt.Find("below"); r.Y < 20 || r.Y > 30 {
		t.Fatalf("opening, below is at %v", r.Y)
	}
	for tt.Animating() {
		tt.Frame()
	}
	if r, _ := tt.Find("below"); r.Y != 50 {
		t.Fatalf("open, below is at %v", r.Y)
	}
}

func TestBlurInAnExit(t *testing.T) {
	open := NewSignal(true)
	tt := NewTester(func() {
		Show(open, func() {
			Box().Label("box").Style(style.Width(60), style.Height(60), style.Background(style.RGB(255, 0, 0)),
				Animate(linear), style.Exit(style.Blur(8), style.Opacity(0)))
		})
	}, 200, 200)
	id := tt.find("box")
	open.Set(false)
	tt.Frame()
	tt.Advance(48 * time.Millisecond)
	if b := tt.e.paintStyle(id).Blur; b < 3 || b > 5 {
		t.Fatalf("halfway out, the blur is %v", b)
	}
	if len(tt.scene().Canvases) == 0 {
		t.Fatal("the blurred box painted no layer")
	}
	// Blurred, its edge spreads out past its box.
	if px := tt.Image().RGBAAt(62, 30); px.G == 255 && px.B == 255 {
		t.Fatal("the blur does not reach past the box's edge")
	}
	for tt.Animating() {
		tt.Frame()
	}
	if px := tt.Image().RGBAAt(30, 30); px.G != 255 {
		t.Fatalf("once out, %+v", px)
	}
}

// TestBlurInAnEnter checks that an element entering through a blur shows
// blurred where its pose puts it, as TestContentWindowTransitionBlur
// looks on screen: its layer takes its pose, centered here by XPercent and
// YPercent, as Element.Blur's does.
func TestBlurInAnEnter(t *testing.T) {
	show := NewSignal(false)
	tt := NewTester(func() {
		Box().Style(style.Width(style.Fill), style.Height(style.Fill), style.Background(style.RGB(250, 250, 250))).Children(func() {
			Show(show, func() {
				Box().Label("box").Style(style.Position(style.Absolute), style.Left(170), style.Top(120), style.Width(80), style.Height(40),
					style.TranslatePercent(-50, -50),
					style.Background(style.RGB(220, 30, 40)),
					Animate(&Transition{Animation: Animation{Duration: time.Hour, Ease: Linear}}),
					style.Enter(style.Opacity(1), style.Blur(6)))
			})
		})
	}, 340, 240)
	show.Set(true)
	tt.Frame()
	tt.Advance(16 * time.Millisecond)
	if b := tt.e.paintStyle(tt.find("box")).Blur; b < 5.9 {
		t.Fatalf("entering, the blur is %v", b)
	}
	img := tt.Image()
	// Its middle, and red spread 4 DIPs beyond its right edge, at 210.
	if px := img.RGBAAt(170, 120); px.R < 200 || px.G > 50 {
		t.Fatalf("the middle of the blurred box is %+v", px)
	}
	if px := img.RGBAAt(214, 120); px.R < px.G+20 || px.G > 240 {
		t.Fatalf("past its edge, %+v", px)
	}
	if px := img.RGBAAt(246, 120); px.G < 245 {
		t.Fatalf("where its box would be unposed, %+v", px)
	}
}

// TestBlurFadesInAnExit checks that an element leaving through a blur and
// a fade shows both at once: its layer is drawn at its opacity.
func TestBlurFadesInAnExit(t *testing.T) {
	open := NewSignal(true)
	tt := NewTester(func() {
		Box().Style(style.Width(style.Fill), style.Height(style.Fill), style.Background(style.RGB(255, 255, 255))).Children(func() {
			Show(open, func() {
				Box().Style(style.Width(60), style.Height(60), style.Background(style.RGB(255, 0, 0)),
					Animate(linear), style.Exit(style.Blur(8), style.Opacity(0)))
			})
		})
	}, 200, 200)
	open.Set(false)
	tt.Frame()
	tt.Advance(80 * time.Millisecond)
	var id nodeID
	for c := tt.e.n(tt.e.root).first; c != 0; c = tt.e.n(c).first {
		if tt.e.paintStyle(c).Blur > 0 {
			id = c
		}
	}
	o, _ := tt.e.paintStyle(id).Opacity.Value()
	if id == 0 || o < 0.1 || o > 0.9 {
		t.Fatalf("on its way out, the box (%d) is at opacity %v", id, o)
	}
	// Its middle, which the blur leaves red, shows at its opacity.
	want := 255 * (1 - o)
	if px := tt.Image().RGBAAt(30, 30); px.R < 250 || float32(px.G) < want-8 || float32(px.G) > want+8 {
		t.Fatalf("at opacity %v, its middle is %+v", o, px)
	}
}

func TestChildExitAndExitTiming(t *testing.T) {
	step := NewSignal(0)
	dir := NewSignal(float32(1))
	page := style.Of(style.Width(100), style.Height(40), Animate(&Transition{Animation: linear.Animation, ExitDuration: 80 * time.Millisecond}),
		style.Exit(style.X(-40)))
	tt := NewTester(func() {
		Box().ChildExit(style.Dynamic(func() style.Attr { return style.X(40 * dir.Get()) })).Children(func() {
			Dynamic(func() {
				Box().Label("page" + string(rune('0'+step.Get()))).Style(page)
			})
		})
	}, 200, 100)
	id := tt.find("page0")
	dir.Set(-1)
	step.Set(1)
	tt.Frame()
	tt.Advance(8 * time.Millisecond)
	if x := tt.e.paintStyle(id).Pose.X; x > -15 || x < -25 {
		t.Fatalf("halfway through its 80 ms exit, the page is at %v, want -20", x)
	}
	tt.Advance(34 * time.Millisecond)
	if tt.e.n(id).flags&flagRemoved == 0 && tt.e.n(id).parent != 0 {
		t.Fatal("the page leaving took longer than its ExitDuration")
	}
}

func TestAfterExitsHoldsTheNext(t *testing.T) {
	tab := NewSignal(0)
	panel := style.Of(style.Width(100), style.Height(40), style.Background(style.RGB(255, 0, 0)),
		Animate(&Transition{Animation: linear.Animation, AfterExits: true}),
		style.Enter(style.Opacity(0)), style.Exit(style.Opacity(0)))
	tt := NewTester(func() {
		Box().Children(func() {
			Dynamic(func() {
				Box().Label("tab" + string(rune('0'+tab.Get()))).Style(panel)
			})
		})
	}, 200, 100)
	tab.Set(1)
	tt.Frame()
	next := tt.find("tab1")
	tt.Advance(48 * time.Millisecond)
	if o := fracV(tt.e.paintStyle(next).Opacity); o != 0 {
		t.Fatalf("while the other leaves, the next shows at %v", o)
	}
	tt.Advance(64 * time.Millisecond) // the other left at 160 ms
	tt.Advance(48 * time.Millisecond)
	if o := fracV(tt.e.paintStyle(next).Opacity); o < 0.2 || o > 0.8 {
		t.Fatalf("once the other left, the next comes in: %v", o)
	}
	for tt.Animating() {
		tt.Frame()
	}
	if o, ok := tt.e.paintStyle(next).Opacity.Value(); ok && o != 1 {
		t.Fatalf("in, the next shows at %v", o)
	}
}

func TestOklabMixesColors(t *testing.T) {
	on := NewSignal(false)
	tr := &Transition{Colors: true, Animation: Animation{Duration: 160 * time.Millisecond, Ease: Linear, Oklab: true}}
	tt := NewTester(func() {
		Box().Label("box").Style(style.Dynamic(func() style.Attr {
			c := style.RGB(255, 0, 0)
			if on.Get() {
				c = style.RGB(0, 255, 0)
			}
			return style.Of(style.Width(10), style.Height(10), style.Background(c), Animate(tr))
		}))
	}, 100, 100)
	id := tt.find("box")
	on.Set(true)
	tt.Frame()
	tt.Advance(48 * time.Millisecond)
	c := tt.e.paintStyle(id).Background
	// sRGB's midpoint is (128, 128, 0); Oklab's is lighter, a yellow.
	if c.R < 150 || c.G < 150 {
		t.Fatalf("Oklab's midpoint of red and green is %+v", c)
	}
	for tt.Animating() {
		tt.Frame()
	}
	if c := tt.e.paintStyle(id).Background; c != style.RGB(0, 255, 0) {
		t.Fatalf("at the end, %+v", c)
	}
}

func TestDisableAnimations(t *testing.T) {
	open := NewSignal(true)
	x := NewSignal(float32(0))
	var c *Context
	tt := NewTester(func() {
		c = Current()
		Column().Children(func() {
			Show(open, func() {
				Box().Label("panel").Style(style.Height(20), Animate(linear), style.Exit(style.Opacity(0)))
			})
			Box().Label("box").Style(style.Dynamic(func() style.Attr {
				return style.Of(style.Height(20), style.X(x.Get()), Animate(linear))
			}))
		})
	}, 200, 100)
	panel := tt.find("panel")
	tt.e.handle(func() {
		c.DisableAnimations()
		open.Set(false)
		x.Set(50)
	})
	tt.Frame()
	if tt.Animating() {
		t.Fatal("changes made without animations move")
	}
	if n := tt.e.n(panel); n.flags&flagRemoved == 0 && n.parent != 0 {
		t.Fatal("the panel did not go at once")
	}
	if c.Instant() {
		t.Fatal("animations stay off after the frame")
	}
	x.Set(0)
	tt.Frame()
	if !tt.Animating() {
		t.Fatal("the next change does not animate")
	}
}

func TestForRowComesBackWhileLeaving(t *testing.T) {
	items := NewSignalFunc([]item{{1, "one"}, {2, "two"}}, nil)
	made := 0
	row := style.Of(style.Height(20), Animate(linear), style.Exit(style.Opacity(0)))
	tt := NewTester(func() {
		Column().Children(func() {
			For(items, func(it item) int { return it.ID }, func(it item) {
				made++
				Box().Label(it.Title).Style(row)
			})
		})
	}, 200, 200)
	one := tt.find("one")
	items.Set([]item{{2, "two"}})
	tt.Frame()
	tt.Advance(48 * time.Millisecond)
	items.Set([]item{{1, "one"}, {2, "two"}})
	tt.Frame()
	if made != 2 {
		t.Fatalf("the row coming back was made anew (%d rows made)", made)
	}
	if tt.find("one") != one {
		t.Fatal("the row coming back is another")
	}
	o := fracV(tt.e.paintStyle(one).Opacity)
	if o < 0.3 || o > 0.7 {
		t.Fatalf("coming back, the row is at %v, not where it was", o)
	}
	for tt.Animating() {
		tt.Frame()
	}
	if r, _ := tt.Find("two"); r.Y != 20 {
		t.Fatalf("two is at %v", r.Y)
	}
	if o, ok := tt.e.paintStyle(one).Opacity.Value(); ok && o != 1 {
		t.Fatalf("back, one shows at %v", o)
	}
}

type photo struct{ id int }

func TestMatchComesFromTheOther(t *testing.T) {
	open := NewSignal(false)
	tr := &Transition{Animation: linear.Animation, Match: photo{1}}
	tt := NewTester(func() {
		Show(open, func() {
			Box().Label("hero").Style(style.Position(style.Absolute), style.Left(100), style.Top(100),
				style.Width(200), style.Height(100), style.Background(style.RGB(0, 0, 255)), Animate(tr))
		}, func() {
			Box().Label("thumb").Style(style.Position(style.Absolute), style.Left(10), style.Top(10),
				style.Width(40), style.Height(40), style.Background(style.RGB(255, 0, 0)), Animate(tr))
		})
	}, 400, 300)
	open.Set(true)
	tt.Frame()
	hero := tt.find("hero")
	r := tt.e.shownRect(hero)
	if r.X > 20 || r.Y > 20 || r.W > 60 {
		t.Fatalf("the hero starts at %+v, not at the thumbnail", r)
	}
	tt.Advance(64 * time.Millisecond) // the tracks start as it lays out
	r = tt.e.shownRect(hero)
	if r.X < 45 || r.X > 65 || r.W < 110 || r.W > 130 {
		t.Fatalf("halfway, the hero is at %+v", r)
	}
	if c := tt.e.paintStyle(hero).Background; c.R < 90 || c.B < 90 {
		t.Fatalf("halfway, the hero's color is %+v", c)
	}
	for tt.Animating() {
		tt.Frame()
	}
	if r := tt.e.shownRect(hero); r != (Rect{100, 100, 200, 100}) {
		t.Fatalf("at rest, the hero is at %+v", r)
	}
}
