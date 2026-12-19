package ui

import (
	"image/color"
	"math"
	"testing"
	"time"

	"github.com/egoist/mygo/internal/scene"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/transfer"
)

// The pre-1.0 tests of transforms (ui/transform_test.go at 53e31139c),
// with an element's Translate, Rotate, Scale and the rest as its Style's
// Pose.

func closeTo(t *testing.T, what string, got, want float32) {
	t.Helper()
	if math.Abs(float64(got-want)) > 0.01 {
		t.Fatalf("%s: got %v, want %v", what, got, want)
	}
}

// at places a box absolutely at (x, y), w by h.
func at(x, y, w, h float32) style.Attr {
	return style.Of(style.Position(style.Absolute), style.Left(x), style.Top(y), style.Width(w), style.Height(h))
}

func TestTransformRenderingAndHitCoordinates(t *testing.T) {
	clicks := 0
	var box Element
	var events []PointerEvent
	tt := NewTester(func() {
		box = Box().OnClick(func() { clicks++ }).
			OnPointer(func(ev PointerEvent) { events = append(events, ev) }).
			Style(at(60, 50, 80, 30), style.Background(style.RGB(220, 20, 30)), style.Rotate(45))
	}, 220, 180)
	x, y := box.LocalToWindow(15, 10)
	if c := tt.Image().RGBAAt(int(x), int(y)); c.R != 220 || c.G != 20 {
		t.Fatalf("inside the rotated box, the frame shows %v", c)
	}
	tt.ClickAt(Point{x, y})
	if clicks != 1 {
		t.Fatalf("a press inside the rotated box: %d clicks", clicks)
	}
	if len(events) < 2 {
		t.Fatal("no pointer events")
	}
	closeTo(t, "the press's x in the box", events[0].X, 15)
	closeTo(t, "the press's y in the box", events[0].Y, 10)
	// A point inside the rectangle bounding it but outside the rotated box.
	r := box.Bounds()
	tt.ClickAt(Point{r.X + 1, r.Y + 1})
	if clicks != 1 {
		t.Fatal("the bounding rectangle took a click outside the rotated box")
	}
	lx, ly, ok := box.WindowToLocal(x, y)
	if !ok {
		t.Fatal("no inverse")
	}
	closeTo(t, "x back in the box", lx, 15)
	closeTo(t, "y back in the box", ly, 10)
	if b := box.LayoutBounds(); b != (Rect{60, 50, 80, 30}) {
		t.Fatalf("the pose moved the layout: %v", b)
	}
}

func TestNestedTransformsComposeAndReflect(t *testing.T) {
	var child Element
	clicks := 0
	topLeft := style.Transform{OriginX: style.Frac(0), OriginY: style.Frac(0)}
	tt := NewTester(func() {
		outer := topLeft
		outer.Scale, outer.X, outer.Y = 2, 10, 5
		Box().Style(at(40, 30, 80, 80), style.Pose(outer)).Children(func() {
			inner := topLeft
			inner.ScaleX, inner.Rotate = -1, 90
			child = Box().OnClick(func() { clicks++ }).
				Style(at(10, 15, 20, 10), style.Pose(inner), style.Background(style.RGB(10, 120, 220)))
		})
	}, 250, 220)
	// The child's (5, 4) reflects to (-5, 4) and turns to (-4, -5), at
	// (46, 40) in the window; the parent's scale and move take it to (62, 55).
	x, y := child.LocalToWindow(5, 4)
	closeTo(t, "x", x, 62)
	closeTo(t, "y", y, 55)
	tt.ClickAt(Point{x, y})
	if clicks != 1 {
		t.Fatal("the nested, reflected box took no click")
	}
	if c := tt.Image().RGBAAt(int(x), int(y)); c.B != 220 {
		t.Fatalf("the nested poses drew %v", c)
	}
}

func TestTransformedNestedClips(t *testing.T) {
	var child Element
	clicks := 0
	tt := NewTester(func() {
		Box().Style(at(50, 50, 80, 60), style.Rotate(30), style.Radius(12), style.Overflow(style.Clip)).Children(func() {
			Box().Style(style.Width(50), style.Height(50), style.Overflow(style.Clip), style.Pose(style.Transform{ScaleX: 1.2, ScaleY: 0.8})).Children(func() {
				child = Box().OnClick(func() { clicks++ }).
					Style(style.Width(100), style.Height(80), style.NoShrink(true), style.Background(style.RGB(230, 0, 0)))
			})
		})
	}, 220, 200)
	x, y := child.LocalToWindow(20, 20)
	if c := tt.Image().RGBAAt(int(x), int(y)); c.R != 230 || c.G != 0 {
		t.Fatalf("inside both clips, the frame shows %v", c)
	}
	tt.ClickAt(Point{x, y})
	if clicks != 1 {
		t.Fatal("inside both clips, the child took no click")
	}
	x, y = child.LocalToWindow(75, 20)
	tt.ClickAt(Point{x, y})
	if clicks != 1 {
		t.Fatal("a click outside the inner clip reached the child")
	}
	if c := tt.Image().RGBAAt(int(x), int(y)); c.R == 230 && c.G == 0 {
		t.Fatal("the child drew outside the inner clip")
	}
}

func TestTransformedViewStaysIdle(t *testing.T) {
	tt := NewTester(func() {
		Box().Style(style.Width(80), style.Height(40), style.Background(style.RGB(20, 80, 120)), style.Translate(50, 30), style.Rotate(10))
	}, 200, 120)
	tt.Frame()
	if tt.Animating() || tt.FrameRequested() || tt.Timers() != 0 {
		t.Fatal("a view posed at rest asks for work")
	}
}

// posedInput shows a text input labeled "transformed input" in a box at
// (80, 50) posed by pose, focused, and a popover attached to it.
func posedInput(pose style.Transform) (*Tester, Element) {
	value := NewSignal("hello")
	open := NewSignal(true)
	var input Element
	tt := NewTester(func() {
		Box().Style(at(80, 50, 130, 60), style.Pose(pose)).Children(func() {
			input = TextInput(value).Label("transformed input").Style(style.Width(100)).AutoFocus()
		})
		Popover(input, open, func(Element) { Text("anchored") })
	}, 500, 300)
	return tt, input
}

func TestTransformCaretAccessibilityAndAnchor(t *testing.T) {
	pose := style.Transform{ScaleX: 1.5, ScaleY: 1.2, Rotate: 20}
	plain, _ := posedInput(style.Transform{})
	tt, input := posedInput(pose)
	// The caret input methods place their windows at is where it shows.
	raw := plain.TextInputState().Caret
	caret := tt.TextInputState()
	if !caret.Active {
		t.Fatal("the posed input has no caret")
	}
	parent := tt.e.n(input.node()).parent
	m, _ := tt.e.matrixOf(parent, tt.e.absRect(parent))
	want := m.Bounds(scene.Rect{X: float32(raw.X), Y: float32(raw.Y), W: float32(raw.W), H: float32(raw.H)})
	closeTo(t, "the caret's x", float32(caret.Caret.X), want.X)
	closeTo(t, "the caret's y", float32(caret.Caret.Y), want.Y)
	closeTo(t, "the caret's width", float32(caret.Caret.W), want.W)
	closeTo(t, "the caret's height", float32(caret.Caret.H), want.H)
	// The caret paints posed.
	ink := sceneColor(tt.e.theme.Resolve(style.Palette.Text))
	drawn := false
	for _, op := range tt.h.last.Ops {
		if op.Kind == scene.OpFill && op.Rect.W <= 2 && op.Rect.H > 8 && op.Color == ink {
			drawn = true
			if !op.Transform.Set || op.Transform.B == 0 {
				t.Fatalf("the painted caret did not follow the input's pose: %+v", op.Transform)
			}
		}
	}
	if !drawn {
		t.Fatal("no painted caret")
	}
	// Assistive technology finds the input where it shows.
	a, ok := tt.AccessByRole(RoleTextField, "transformed input")
	if !ok {
		t.Fatal("no text field in the access tree")
	}
	b := input.Bounds()
	closeTo(t, "the field's x to assistive technology", a.Bounds.X, b.X)
	closeTo(t, "the field's y to assistive technology", a.Bounds.Y, b.Y)
	closeTo(t, "the field's width to assistive technology", a.Bounds.W, b.W)
	// The popover goes below what shows of its anchor, and is not posed.
	panel, ok := tt.Find("anchored")
	if !ok {
		t.Fatal("the popover did not open")
	}
	if panel.Y < b.Y+b.H {
		t.Fatalf("the popover at %v overlaps its posed anchor at %v", panel, b)
	}
	if id := tt.find("anchored"); tt.e.shownBox(id) != tt.e.absRect(id) {
		t.Fatal("the popover took its anchor's pose")
	}
}

// gridClient is a TextInputClient of one line whose characters are 10
// DIPs wide and 20 high, from the element's corner.
type gridClient struct {
	text string
	sel  TextInputSelection
}

func (c *gridClient) TextForRange(r TextInputRange) (string, TextInputRange) {
	r.Start, r.End = min(r.Start, len(c.text)), min(r.End, len(c.text))
	return c.text[r.Start:r.End], r
}
func (c *gridClient) Selection() TextInputSelection                         { return c.sel }
func (c *gridClient) MarkedRange() (TextInputRange, bool)                   { return TextInputRange{}, false }
func (c *gridClient) ReplaceText(*TextInputRange, string)                   {}
func (c *gridClient) SetMarkedText(*TextInputRange, string, TextInputRange) {}
func (c *gridClient) UnmarkText()                                           {}
func (c *gridClient) BoundsForRange(r TextInputRange) (Rect, TextInputRange, bool) {
	return Rect{X: 10 * float32(r.Start), W: 10 * float32(r.End-r.Start), H: 20}, r, true
}
func (c *gridClient) IndexForPoint(p Point) (int, bool) {
	return min(len(c.text), max(0, int(p.X/10+0.5))), true
}

func TestTransformedTextInputClientGeometry(t *testing.T) {
	client := &gridClient{text: "hello", sel: TextInputSelection{Range: TextInputRange{Start: 3, End: 3}}}
	far := NewSignal(false)
	var e Element
	tt := NewTester(func() {
		e = Box().TextInputClient(client).AutoFocus().Style(style.Dynamic(func() style.Attr {
			p := style.Transform{ScaleX: 1.5, ScaleY: 1.2, Rotate: 30, OriginX: style.Frac(0), OriginY: style.Frac(0)}
			if far.Get() {
				p.Z, p.Perspective = 800, 800
			}
			return style.Of(at(80, 60, 100, 40), style.Pose(p))
		}))
	}, 400, 250)
	native := tt.TextInputState().Client
	if native == nil {
		t.Fatal("the client is not the input methods'")
	}
	id := e.node()
	m, _ := tt.e.matrixOf(id, tt.e.absRect(id))
	for _, r := range []TextInputRange{{Start: 3, End: 3}, {Start: 1, End: 4}} {
		local, _, _ := client.BoundsForRange(r)
		want := m.Bounds(scene.Rect{X: 80 + local.X, Y: 60 + local.Y, W: local.W, H: local.H})
		got, actual, ok := native.BoundsForRange(r)
		if !ok || actual != r {
			t.Fatal("no bounds of the range", actual, ok)
		}
		closeTo(t, "the range's x", float32(got.X), want.X)
		closeTo(t, "the range's y", float32(got.Y), want.Y)
		closeTo(t, "the range's width", float32(got.W), want.W)
		closeTo(t, "the range's height", float32(got.H), want.H)
	}
	caret := tt.TextInputState().Caret
	want := m.Bounds(scene.Rect{X: 80 + 30, Y: 60, W: 1, H: 20})
	closeTo(t, "the caret's x", float32(caret.X), want.X)
	closeTo(t, "the caret's y", float32(caret.Y), want.Y)
	x, y := e.LocalToWindow(18, 15)
	if index, ok := native.IndexForPoint(float64(x), float64(y)); !ok || index != 2 {
		t.Fatal("the index under a point of the posed client", index, ok)
	}
	// Moved as far as the viewer, it shows nothing and has no point.
	far.Set(true)
	tt.Frame()
	if i, ok := native.IndexForPoint(float64(x), float64(y)); ok {
		t.Fatal("a client past the viewer has a character under the point", i)
	}
}

func TestTransformedContainerTextSelection(t *testing.T) {
	var col Element
	tt := NewTester(func() {
		col = Column().Style(style.Position(style.Absolute), style.Left(100), style.Top(70), style.Width(160),
			style.Rotate(30)).Selectable().Children(func() {
			Text("Alpha beta")
			Text("Gamma delta")
		})
	}, 400, 250)
	id := col.node()
	m, _ := tt.e.matrixOf(id, tt.e.absRect(id))
	shown := func(p Point) Point {
		x, y := m.Point(p.X, p.Y)
		return Point{x, y}
	}
	tt.Drag(shown(textAt(t, tt, "Alpha beta", 2)), shown(textAt(t, tt, "Gamma delta", 4)))
	if got := copied(tt); got != "pha beta\nGamm" {
		t.Fatalf("the turned texts' selection copied %q", got)
	}
}

func TestTransformedNativeDragPreviewHotspot(t *testing.T) {
	var e Element
	tt := NewTester(func() {
		e = Box().Style(at(80, 60, 80, 40), style.Background(style.RGB(230, 20, 30)),
			style.Pose(style.Transform{ScaleX: 1.5, ScaleY: 1.2, Rotate: 30})).DragData(transfer.TextData("drag"))
	}, 400, 250)
	x, y := e.LocalToWindow(15, 15)
	tt.Press(Point{x, y}, 0)
	tt.MoveTo(Point{x + 10, y + 10})
	dd := tt.DataDrag()
	if dd == nil || dd.Options.Preview == nil {
		t.Fatal("the posed source has no picture to drag")
	}
	o := dd.Options
	b := e.Bounds()
	if o.Hotspot.X != int(x-b.X) || o.Hotspot.Y != int(y-b.Y) {
		t.Fatal("the picture's hotspot is not where the press was", o.Hotspot, b)
	}
	got := color.RGBAModel.Convert(o.Preview.At(o.Hotspot.X, o.Hotspot.Y)).(color.RGBA)
	if got.R != 230 || got.G != 20 || got.B != 30 {
		t.Fatal("the picture does not show the posed source at the press", got)
	}
	tt.Release(Point{x + 10, y + 10})
}

// customCaret is a TextClient whose caret is a rectangle of its element,
// which it tells input methods in the window, as its doc says.
type customCaret struct{ el *Element }

func (customCaret) InsertText(string, bool, int, int)   {}
func (customCaret) Compose(string, int, bool, int, int) {}
func (customCaret) EndComposition()                     {}
func (c customCaret) TextInputState() TextInputState {
	x0, y0 := c.el.LocalToWindow(10, 5)
	x1, y1 := c.el.LocalToWindow(11, 21)
	return TextInputState{Caret: Rect{min(x0, x1), min(y0, y1), max(x0, x1) - min(x0, x1), max(y0, y1) - min(y0, y1)}}
}

func TestTransformedCustomCaretAndCapture(t *testing.T) {
	var e Element
	var got PointerEvent
	tt := NewTester(func() {
		e = Box().Style(at(60, 70, 50, 40), style.Pose(style.Transform{ScaleX: 2, Rotate: -25})).
			TextClient(customCaret{&e}).AutoFocus().
			OnPointer(func(ev PointerEvent) { got = ev })
	}, 300, 220)
	caret := tt.TextInputState()
	if !caret.Active {
		t.Fatal("no custom caret")
	}
	x0, _ := e.LocalToWindow(10, 5)
	x1, _ := e.LocalToWindow(11, 21)
	closeTo(t, "the caret's x", float32(caret.Caret.X), min(x0, x1))
	// The pointer pressed on it stays its, in its box, wherever it goes.
	x, y := e.LocalToWindow(10, 10)
	tt.PressButton(Point{x, y}, 0, 1)
	x, y = e.LocalToWindow(70, 50)
	tt.MoveTo(Point{x, y})
	if got.Kind != PointerMove {
		t.Fatalf("the captured element heard %v", got.Kind)
	}
	closeTo(t, "the captured move's x in the box", got.X, 70)
	closeTo(t, "the captured move's y in the box", got.Y, 50)
	tt.ReleaseButton(Point{x, y}, 0)
	if got.Kind != PointerRelease {
		t.Fatal("the posed element pressing lost the release")
	}
}

// A pose that collapses its element, which in 1.0 is one as far as the
// viewer (a Pose's Scale of 0 is unset), draws nothing and takes no click,
// nor does what is inside it.
func TestSingularTransformIsInvisibleAndDoesNotHit(t *testing.T) {
	var e Element
	clicks := 0
	tt := NewTester(func() {
		e = Box().OnClick(func() { clicks++ }).Style(style.Width(100), style.Height(50), style.Background(style.RGB(255, 0, 0)),
			style.Pose(style.Transform{Z: 800, Perspective: 800})).Children(func() {
			Box().OnClick(func() { clicks++ }).Style(style.Width(100), style.Height(50))
		})
	}, 200, 100)
	tt.ClickAt(Point{50, 25})
	if clicks != 0 {
		t.Error("the collapsed box took a click")
	}
	if _, _, ok := e.WindowToLocal(50, 25); ok {
		t.Error("the collapsed box has an inverse")
	}
	if px := tt.Image().RGBAAt(50, 25); px == (color.RGBA{255, 0, 0, 255}) {
		t.Error("the collapsed box drew")
	}
}

// An element turned edge-on, a quarter turn around either axis in 3D,
// with or without perspective, is a line: it takes no clicks, nor does
// what is inside it, and has no inverse, as pre-1.0's collapsed
// transforms (Scaling(0, 1), whose Scale of 0 a Pose leaves unset).
func TestEdgeOnPoseDoesNotHit(t *testing.T) {
	for _, pose := range []style.Transform{{RotateY: 90}, {RotateX: -90}, {RotateY: 450, Perspective: 800}, {RotateX: 90, Perspective: 400}} {
		var e Element
		clicks := 0
		tt := NewTester(func() {
			e = Box().OnClick(func() { clicks++ }).Style(style.Width(100), style.Height(50), style.Background(style.RGB(255, 0, 0)), style.Pose(pose)).Children(func() {
				Box().OnClick(func() { clicks++ }).Style(style.Width(100), style.Height(50))
			})
		}, 200, 100)
		for _, p := range []Point{{50, 25}, {50.2, 25.2}, {49.8, 24.8}} {
			tt.ClickAt(p)
		}
		if clicks != 0 {
			t.Errorf("%+v: the box turned edge-on took %d clicks", pose, clicks)
		}
		if _, _, ok := e.WindowToLocal(50, 25); ok {
			t.Errorf("%+v: the box turned edge-on has an inverse", pose)
		}
		if px := tt.Image().RGBAAt(50, 25); px == (color.RGBA{255, 0, 0, 255}) {
			t.Errorf("%+v: the box turned edge-on drew", pose)
		}
	}
}

// An element standing in a text's lines, posed, shows its words and takes
// the pointer where its pose moves it. (Before 1.0 a text inside a text
// was such an element; in a RichText it is a run of the paragraph's words,
// "Rich text composed of its elements" in docs/rfc/porting.md, and the
// element standing in the lines is any other, as a Box around a Text.)
func TestInlineTransformMovesGlyphsAndInteraction(t *testing.T) {
	clicks := 0
	tt := NewTester(func() {
		RichText(func() {
			Text("Before ")
			Box().Label("link").OnClick(func() { clicks++ }).Style(style.Translate(50, 30), style.Rotate(8)).Children(func() {
				Text("LINK").Style(style.TextColor(style.RGB(230, 0, 0)), style.TextBackground(style.RGB(255, 240, 0)), style.Underline(true))
			})
		}).Style(style.Position(style.Absolute), style.Left(30), style.Top(30), style.FontSize(22))
	}, 300, 180)
	r, ok := tt.Find("link")
	if !ok {
		t.Fatal("no link")
	}
	if laid := tt.e.absRect(tt.find("link")); r.X < laid.X+40 || r.Y < laid.Y+20 {
		t.Errorf("the posed words show at %v, laid out at %v", r, laid)
	}
	tt.ClickAt(r.Center())
	if clicks != 1 {
		t.Error("the posed words took no click where they show")
	}
	img := tt.Image()
	colored := false
	for y := int(r.Y); y < int(r.Y+r.H); y++ {
		for x := int(r.X); x < int(r.X+r.W); x++ {
			if p := img.RGBAAt(x, y); p.R > 180 && p.G < 80 {
				colored = true
			}
		}
	}
	if !colored {
		t.Error("the words did not follow their pose")
	}
}

// A run of a RichText posed, as pre-1.0's inline text was, paints its
// words, their background and their underline where its pose shows them,
// and takes the clicks there, not where the layout put them.
func TestRichTextRunPose(t *testing.T) {
	clicks := 0
	tt := NewTester(func() {
		RichText(func() {
			Text("Before ")
			Text("LINK").Label("link").OnClick(func() { clicks++ }).
				Style(style.TextColor(style.RGB(230, 0, 0)), style.Background(style.RGB(255, 240, 0)), style.Underline(true), style.Translate(50, 30), style.Rotate(8))
		}).Style(style.Position(style.Absolute), style.Left(30), style.Top(30), style.FontSize(22))
	}, 300, 180)
	id := tt.find("link")
	laid := tt.e.absRect(id)
	r, _ := tt.Find("link")
	if r.X < laid.X+40 || r.Y < laid.Y+20 {
		t.Errorf("the posed run shows at %v, laid out at %v", r, laid)
	}
	img := tt.Image()
	count := func(in Rect, of func(c color.RGBA) bool) int {
		n := 0
		for y := int(in.Y); y < int(in.Y+in.H); y++ {
			for x := int(in.X); x < int(in.X+in.W); x++ {
				if of(img.RGBAAt(x, y)) {
					n++
				}
			}
		}
		return n
	}
	red := func(c color.RGBA) bool { return c.R > 180 && c.G < 80 }
	yellow := func(c color.RGBA) bool { return c.R > 230 && c.G > 220 && c.B < 40 }
	if count(r, red) == 0 || count(r, yellow) == 0 {
		t.Error("the run's words and background do not show where its pose puts them")
	}
	if n := count(laid, func(c color.RGBA) bool { return red(c) || yellow(c) }); n > 0 {
		t.Errorf("%d pixels of the run show where the layout put it", n)
	}
	tt.ClickAt(Point{laid.X + laid.W/2, laid.Y + laid.H/2})
	if clicks != 0 {
		t.Error("the run took a click where the layout put it, away from its pose")
	}
	tt.ClickAt(r.Center())
	if clicks != 1 {
		t.Error("the posed run took no click where it shows")
	}
}

// A box gliding to where the layout moved it, turning as it goes, shows
// and paints on its way, and leaves nothing where it was.
func TestTransformUpdatesDamageAndTransitionGeometry(t *testing.T) {
	x, angle := NewSignal(float32(0)), NewSignal(float32(0))
	var e Element
	glide := &Transition{Animation: Animation{Duration: time.Second, Ease: Linear}, Position: true, Pose: true}
	tt := NewTester(func() {
		e = Box().Style(style.Dynamic(func() style.Attr {
			return style.Of(at(x.Get(), 40, 50, 30), style.Background(style.RGB(240, 0, 0)), style.Rotate(angle.Get()),
				Animate(glide))
		}))
	}, 250, 160)
	x.Set(100)
	angle.Set(45)
	tt.Frame()
	tt.Advance(496 * time.Millisecond)
	if b := e.LayoutBounds(); b.X != 100 {
		t.Fatalf("the layout put the box at %v", b)
	}
	if b := e.Bounds(); b.X+b.W/2 < 65 || b.X+b.W/2 > 85 {
		t.Fatalf("halfway, the box shows at %v, centered at %v", b, b.X+b.W/2)
	}
	px, py := e.LocalToWindow(25, 15)
	if c := tt.Image().RGBAAt(int(px), int(py)); c.R != 240 {
		t.Fatalf("halfway, the middle of the box shows %v", c)
	}
	if c := tt.Image().RGBAAt(10, 50); c.R == 240 && c.G == 0 {
		t.Fatal("the box still shows where it was")
	}
}

func TestTransformsIn3D(t *testing.T) {
	turn := NewSignal(float32(40))
	var card, back Element
	clicks := 0
	tt := NewTester(func() {
		Box().Style(style.Width(400), style.Height(300)).Children(func() {
			card = Box().OnClick(func() { clicks++ }).Style(style.Dynamic(func() style.Attr {
				return style.Of(at(100, 100, 200, 100), style.Background(style.RGB(255, 0, 0)), style.BackfaceHidden(true),
					style.Pose(style.Transform{RotateY: turn.Get(), Perspective: 400}))
			}))
			back = Box().Style(style.Dynamic(func() style.Attr {
				return style.Of(at(100, 100, 200, 100), style.Background(style.RGB(0, 0, 255)), style.BackfaceHidden(true),
					style.Pose(style.Transform{RotateY: turn.Get() + 180, Perspective: 400}))
			}))
		})
	}, 400, 300)
	b := card.Bounds()
	// Turned away on its right, the card is narrower, and its right edge
	// shorter than its left.
	if b.W >= 200 || b.W < 100 || b.H <= 100 {
		t.Fatalf("turned, the card shows within %v", b)
	}
	lx, ly, ok := card.WindowToLocal(card.LocalToWindow(150, 60))
	if !ok || math.Abs(float64(lx-150)) > 1e-2 || math.Abs(float64(ly-60)) > 1e-2 {
		t.Fatalf("there and back, %v, %v", lx, ly)
	}
	_, y0 := card.LocalToWindow(0, 0)
	_, y1 := card.LocalToWindow(200, 0)
	if y1 <= y0 {
		t.Errorf("the far edge is not shorter: tops at %v and %v", y0, y1)
	}
	// The front shows and takes the pointer; the back, turned away, neither.
	x, y := card.LocalToWindow(190, 50)
	if p := tt.Image().RGBAAt(int(x), int(y)); p.R < 200 || p.B > 50 {
		t.Errorf("the front shows as %v", p)
	}
	tt.ClickAt(Point{x, y})
	if clicks != 1 {
		t.Errorf("a click on the far side of the front: %d clicks", clicks)
	}
	// Past 90 degrees, the back shows instead.
	turn.Set(140)
	tt.Frame()
	x, y = back.LocalToWindow(100, 50)
	if p := tt.Image().RGBAAt(int(x), int(y)); p.B < 200 || p.R > 50 {
		t.Errorf("turned over, the back shows as %v", p)
	}
	tt.ClickAt(Point{x, y})
	if clicks != 1 {
		t.Errorf("turned away, the front took a click")
	}
}

// Skews, turns without perspective and turns in it map the plane as CSS's
// transforms do, and a face turned past 90 degrees faces away.
func TestSkewAndPerspectiveTransforms(t *testing.T) {
	r := Rect{0, 0, 100, 50}
	corner := func(p style.Transform) style.Transform {
		p.OriginX, p.OriginY = style.Frac(0), style.Frac(0)
		return p
	}
	m, _ := poseMatrix(&style.Transform{SkewX: 45, OriginX: style.Frac(0), OriginY: style.Frac(0)}, r, 0, 0)
	if x, y := m.Point(0, 10); math.Abs(float64(x-10)) > 1e-4 || y != 10 {
		t.Errorf("skewed 45 degrees, (0, 10) goes to %v, %v", x, y)
	}
	// Turned about the vertical axis without perspective, it only looks
	// narrower.
	if f, _ := poseMatrix(&style.Transform{RotateY: 60, OriginX: style.Frac(0), OriginY: style.Frac(0)}, r, 0, 0); f.Perspective() || math.Abs(float64(f.A-0.5)) > 1e-6 {
		t.Errorf("turned flat: %+v", f)
	}
	if f, _ := poseMatrix(&style.Transform{RotateX: 30, Perspective: 500, X: 5, Y: 5}, r, 0, 0); !f.Perspective() {
		t.Error("in perspective, the map is affine")
	}
	// The faces turned away are those past 90 degrees, a reflection not
	// among them, nor one turned less brought nearer the viewer.
	for _, c := range []struct {
		p    style.Transform
		away bool
	}{
		{corner(style.Transform{RotateY: 120}), true},
		{corner(style.Transform{RotateY: 60}), false},
		{corner(style.Transform{ScaleX: -1}), false},
		{corner(style.Transform{RotateX: -100, Perspective: 300}), true},
		{corner(style.Transform{RotateY: 80, Z: 300, Perspective: 800}), false},
	} {
		shown := facingTester(c.p)
		if shown == c.away {
			t.Errorf("%+v: shown %v", c.p, shown)
		}
	}
}

// facingTester reports whether a box posed by p, with its back hidden,
// shows.
func facingTester(p style.Transform) bool {
	tt := NewTester(func() {
		Box().Label("face").Style(style.Width(100), style.Height(50), style.BackfaceHidden(true), style.Pose(p))
	}, 200, 100)
	id := tt.find("face")
	r := tt.e.absRect(id)
	part, cut := tt.e.visiblePart(id, r)
	return !cut || !part.Empty()
}

// A pose by percent of the element's size moves it by its own size as the
// frame lays it out, after its scale: in place in its first frame, and
// following its size in the frame it changes.
func TestTranslatePercent(t *testing.T) {
	w := NewSignal(float32(40))
	var tip Element
	tt := NewTester(func() {
		Box().Style(style.Width(200), style.Height(200)).Children(func() {
			tip = Box().Style(style.Dynamic(func() style.Attr {
				return style.Of(at(100, 100, w.Get(), 20), style.X(1), style.TranslatePercent(-50, -100), style.Scale(2))
			}))
		})
	}, 200, 200)
	// Scaled around its center, then moved by its own size: 20 left and
	// 20 up, whatever the scale, and 1 right.
	if b := tip.Bounds(); b.X != 100-20-20+1 || b.Y != 100-10-20 || b.W != 80 || b.H != 40 {
		t.Fatalf("in its first frame, it shows at %+v", b)
	}
	w.Set(80)
	tt.Frame()
	if b := tip.Bounds(); b.X != 100-40-40+1 || b.W != 160 {
		t.Errorf("resized, it shows at %+v", b)
	}
}

// Z moves an element along the line of sight, which its Perspective shows
// nearer or farther, scaled about its origin by distance/(distance-z), as
// CSS's translateZ(); without a perspective it shows nothing.
func TestTranslationAlongZ(t *testing.T) {
	r := Rect{0, 0, 100, 50}
	at0 := func(p style.Transform) scene.Affine {
		p.OriginX, p.OriginY = style.Frac(0), style.Frac(0)
		m, _ := poseMatrix(&p, r, 0, 0)
		return m
	}
	if m := at0(style.Transform{Z: 50}); m.Set {
		t.Errorf("Z 50 without a perspective maps %+v", m)
	}
	if m := at0(style.Transform{X: 5, Y: 6, Z: 50}); m.A != 1 || m.X != 5 || m.Y != 6 {
		t.Errorf("X 5, Y 6, Z 50 without a perspective maps %+v", m)
	}
	near := func(got, want float32) bool {
		return math.Abs(float64(got-want)) <= 1e-5*max(1, math.Abs(float64(want)))
	}
	for _, c := range []struct{ z, d float32 }{{-120, 800}, {200, 800}, {-400, 600}, {100, 400}} {
		f := at0(style.Transform{Z: c.z, Perspective: c.d})
		s := c.d / (c.d - c.z)
		if f.Perspective() || !near(f.A, s) || !near(f.D, s) || f.B != 0 || f.C != 0 || f.X != 0 || f.Y != 0 {
			t.Errorf("Z %v seen from %v: %+v, not scaled by %v", c.z, c.d, f, s)
		}
		if x, y := f.Point(10, 20); !near(x, 10*s) || !near(y, 20*s) {
			t.Errorf("Z %v seen from %v takes (10, 20) to %v, %v", c.z, c.d, x, y)
		}
	}
	// At or past the viewer, nothing shows.
	for _, z := range []float32{800, 900} {
		if f := at0(style.Transform{Z: z, Perspective: 800}); f != (scene.Affine{Set: true}) {
			t.Errorf("Z %v seen from 800 maps %+v, not nothing", z, f)
		}
	}
	// Turned as well, there and back.
	f := at0(style.Transform{Z: -150, RotateY: 30, RotateX: -20, Perspective: 700})
	inv, ok := f.Inverse()
	if !ok {
		t.Fatal("no inverse")
	}
	if x, y := inv.Point(f.Point(37, -21)); !near(x, 37) || !near(y, -21) {
		t.Errorf("there and back, (37, -21) is %v, %v", x, y)
	}
	// An infinite Z shows nothing, where before 1.0 a transform panicked.
	if f := at0(style.Transform{Z: float32(math.Inf(1)), Perspective: 800}); f != (scene.Affine{Set: true}) {
		t.Errorf("an infinite Z maps %+v", f)
	}
}

// An element moved back along Z in perspective shows and takes the
// pointer smaller about its origin, and one moved as far as the viewer
// neither shows nor takes it.
func TestTranslateZShowsAndHitsInPerspective(t *testing.T) {
	z := NewSignal(float32(-200))
	var card Element
	clicks := 0
	tt := NewTester(func() {
		Box().Style(style.Width(400), style.Height(300)).Children(func() {
			card = Box().OnClick(func() { clicks++ }).Style(style.Dynamic(func() style.Attr {
				return style.Of(at(100, 100, 200, 100), style.Background(style.RGB(255, 0, 0)), style.Pose(style.Transform{Z: z.Get(), Perspective: 800}))
			}))
		})
	}, 400, 300)
	// 800/1000 its size, about its center, (200, 150).
	if b := card.Bounds(); math.Abs(float64(b.X-120)) > 1e-3 || math.Abs(float64(b.Y-110)) > 1e-3 ||
		math.Abs(float64(b.W-160)) > 1e-3 || math.Abs(float64(b.H-80)) > 1e-3 {
		t.Fatalf("200 back, seen from 800, the card shows within %+v", b)
	}
	if card.LayoutBounds() != (Rect{100, 100, 200, 100}) {
		t.Errorf("Z changed layout: %v", card.LayoutBounds())
	}
	x, y := card.LocalToWindow(0, 0)
	closeTo(t, "x", x, 120)
	closeTo(t, "y", y, 110)
	lx, ly, ok := card.WindowToLocal(card.LocalToWindow(150, 60))
	if !ok || math.Abs(float64(lx-150)) > 1e-2 || math.Abs(float64(ly-60)) > 1e-2 {
		t.Fatalf("there and back, %v, %v", lx, ly)
	}
	img := tt.Image()
	if p := img.RGBAAt(200, 150); p.R < 200 || p.G > 50 {
		t.Errorf("its center shows as %v", p)
	}
	// Inside its layout box, outside what it shows.
	if p := img.RGBAAt(105, 105); p.G < 200 {
		t.Errorf("the card shows at its layout's corner: %v", p)
	}
	tt.ClickAt(Point{105, 105})
	if clicks != 0 {
		t.Error("the card took a click outside what it shows")
	}
	tt.ClickAt(Point{125, 115})
	if clicks != 1 {
		t.Errorf("a click inside what it shows: %d clicks", clicks)
	}
	// Moved as far as the viewer, it shows nothing and takes nothing.
	z.Set(800)
	tt.Frame()
	if _, _, ok := card.WindowToLocal(200, 150); ok {
		t.Error("at the viewer, the card has an inverse")
	}
	if p := tt.Image().RGBAAt(200, 150); p.G < 200 {
		t.Errorf("at the viewer, the card shows as %v", p)
	}
	tt.ClickAt(Point{200, 150})
	if clicks != 1 {
		t.Error("at the viewer, the card took a click")
	}
}

// A turn in perspective around an origin far from the window's shows in
// front of the viewer, though the window's origin is then behind it, past
// the turned plane's horizon (#1406): from -89 to -70 degrees, a card 650
// DIPs down seen from 600 had every corner behind the viewer.
func TestTurnFarFromTheOriginStaysInFront(t *testing.T) {
	card := Rect{24, 612, 76, 76}
	ox, oy := float32(62), float32(650)
	for _, deg := range []float32{-89, -80, -70, -60, -30, 0, 30, 60, 89} {
		p := style.Transform{RotateX: deg, Perspective: 600}
		m, _ := poseMatrix(&p, card, 0, 0)
		own, _ := poseMatrix(&p, Rect{-38, -38, 76, 76}, 0, 0)
		for _, c := range [][2]float32{{24, 612}, {100, 612}, {24, 688}, {100, 688}} {
			if m.Set {
				if w := m.W(c[0], c[1]); w <= 1e-6 {
					t.Errorf("%v°: the corner (%v, %v) is behind the viewer, w %v", deg, c[0], c[1], w)
				}
			}
			x, y := m.Point(c[0], c[1])
			wx, wy := own.Point(c[0]-ox, c[1]-oy)
			if math.Abs(float64(x-wx-ox)) > 0.05 || math.Abs(float64(y-wy-oy)) > 0.05 {
				t.Errorf("%v°: the corner (%v, %v) shows at %v, %v, not %v, %v", deg, c[0], c[1], x, y, wx+ox, wy+oy)
			}
		}
		if b := m.Bounds(rectScene(card)); m.Set && (b.W > 2*card.W || b.H > card.H+1) {
			t.Errorf("%v°: the card shows within %+v", deg, b)
		}
	}
}

// A card near the foot of a clipped sidebar, turning over in perspective
// around its center, shows, takes the pointer, and clips its content to
// its own size, not the sidebar's (#1406, #1407).
func TestTurningCardFarFromTheOriginShowsAndHits(t *testing.T) {
	turn := NewSignal(float32(-75))
	var card Element
	clicks := 0
	tt := NewTester(func() {
		Box().Style(style.Width(300), style.Height(800), style.Radius(12), style.Overflow(style.Clip)).Children(func() {
			card = Box().OnClick(func() { clicks++ }).Style(style.Dynamic(func() style.Attr {
				return style.Of(at(24, 612, 76, 76), style.Radius(8), style.Overflow(style.Clip), style.Pose(style.Transform{RotateX: turn.Get(), Perspective: 600}))
			})).Children(func() {
				Box().Style(style.Width(76), style.Height(76), style.Background(style.RGB(255, 0, 0)))
			})
		})
	}, 300, 800)
	for _, deg := range []float32{-85, -75, -65, 40} {
		turn.Set(deg)
		tt.Frame()
		if b := card.Bounds(); b.W > 2*76 || b.H > 77 || b.X < 0 || b.Y < 600 {
			t.Errorf("%v°: the card shows within %+v", deg, b)
		}
		clips := 0
		for _, op := range tt.h.last.Ops {
			if op.Kind != scene.OpPushClip || !op.Transform.Perspective() {
				continue
			}
			clips++
			if b := op.Transform.Bounds(op.Rect); b.W > 2*76 || b.H > 77 {
				t.Errorf("%v°: the card's clip covers %+v", deg, b)
			}
		}
		if clips == 0 {
			t.Errorf("%v°: the card's clip does not turn with it", deg)
		}
		// Its center stays where it is.
		if p := tt.Image().RGBAAt(62, 650); p.R < 200 || p.G > 50 {
			t.Errorf("%v°: the card's center shows as %v", deg, p)
		}
		lx, ly, ok := card.WindowToLocal(62, 650)
		if !ok || math.Abs(float64(lx-38)) > 0.05 || math.Abs(float64(ly-38)) > 0.05 {
			t.Errorf("%v°: the card's center is at %v, %v (%v) in it", deg, lx, ly, ok)
		}
		before := clicks
		tt.ClickAt(Point{62, 650})
		if clicks != before+1 {
			t.Errorf("%v°: a click on the card's center missed it", deg)
		}
		// Above what it shows, inside its layout box, it takes nothing.
		tt.ClickAt(Point{62, 614})
		if clicks != before+1 {
			t.Errorf("%v°: a click above what the card shows hit it", deg)
		}
	}
}
