package ui

import (
	"testing"
	"time"

	"github.com/egoist/mygo/internal/scene"
	"github.com/egoist/mygo/style"
)

// testEffect is an effect no renderer draws, which the tests find in
// scenes.
var testEffect = &scene.Effect{Name: "test"}

// tinted is a material painting testEffect with its tint, reading the
// element's states.
type tinted struct{ tint style.Color }

func (m tinted) PaintMaterial(p *Painter, box Rect, radii [4]float32) {
	c, _ := p.EffectColor(m.tint)
	if p.Pressed() {
		c[3] = 0.5
	}
	if p.Hovered() {
		c[2] = 1
	}
	p.Effect(testEffect, box, radii, 4, [5][4]float32{c})
}

type pressedAtMaterial struct {
	at      Point
	pressed bool
	by      PointerType
}

func (m *pressedAtMaterial) PaintMaterial(p *Painter, box Rect, radii [4]float32) {
	m.at, m.pressed = p.PressedAt()
	m.by = p.PressedBy()
}

// effects returns the effects of the Tester's last scene.
func effects(tt *Tester) []scene.EffectOp {
	s := tt.scene()
	var out []scene.EffectOp
	for _, op := range s.Ops {
		if op.Kind == scene.OpEffect {
			out = append(out, s.Effects[op.Start])
		}
	}
	return out
}

// TestMaterialChangesPaintAlone: a material's tint following a signal
// runs one binding, lays out nothing and paints the element alone.
func TestMaterialChangesPaintAlone(t *testing.T) {
	tint := NewSignal(style.RGB(255, 0, 0))
	tt := NewTester(func() {
		Column().Style(style.Gap(8), style.Padding(8)).Children(func() {
			for range 50 {
				Text("row")
			}
			Box().Label("pane").Style(style.Width(100), style.Height(40), style.Radius(8)).
				MaterialFunc(func() Material { return tinted{tint.Get()} })
		})
	}, 300, 2000)
	fx := effects(tt)
	if len(fx) != 1 || fx[0].Params[0] != [4]float32{1, 0, 0, 1} {
		t.Fatalf("the material painted %+v", fx)
	}
	before := tt.Stats()
	tint.Set(style.RGB(0, 255, 0))
	tt.Frame()
	s := tt.Stats()
	if d := s.Bindings - before.Bindings; d != 1 {
		t.Errorf("a new tint ran %d bindings", d)
	}
	if d := s.Measured - before.Measured; d != 0 {
		t.Errorf("a new tint measured %d nodes", d)
	}
	if d := s.Painted - before.Painted; d > 3 {
		t.Errorf("a new tint painted %d nodes", d)
	}
	if fx := effects(tt); len(fx) != 1 || fx[0].Params[0] != [4]float32{0, 1, 0, 1} {
		t.Fatalf("the material painted %+v after its tint changed", fx)
	}
	// Painting something else copies the effect as it was.
	tt.e.mark(tt.e.root, dirtyPaint)
	tt.Frame()
	if fx := effects(tt); len(fx) != 1 || fx[0].Params[0] != [4]float32{0, 1, 0, 1} || fx[0].Effect != testEffect {
		t.Fatalf("copied, the effect is %+v", fx)
	}
}

// TestMaterialReadsStates: a material reading the pointer's states paints
// again as they change.
func TestMaterialReadsStates(t *testing.T) {
	tt := NewTester(func() {
		Box().Label("pane").Style(style.Width(100), style.Height(40)).Material(tinted{style.RGB(0, 0, 0)}).OnClick(func() {})
	}, 200, 100)
	if fx := effects(tt); len(fx) != 1 || fx[0].Params[0] != [4]float32{0, 0, 0, 1} {
		t.Fatalf("the material painted %+v", fx)
	}
	r, _ := tt.Find("pane")
	tt.MoveTo(r.Center())
	tt.Frame()
	if fx := effects(tt); fx[0].Params[0] != [4]float32{0, 0, 1, 1} {
		t.Errorf("hovered, the material painted %+v", fx[0].Params[0])
	}
	tt.PressButton(r.Center(), 0, 1)
	tt.Frame()
	if fx := effects(tt); fx[0].Params[0] != [4]float32{0, 0, 1, 0.5} {
		t.Errorf("pressed, the material painted %+v", fx[0].Params[0])
	}
	tt.ReleaseButton(r.Center(), 0)
	tt.MoveTo(Point{190, 90})
	tt.Frame()
	if fx := effects(tt); fx[0].Params[0] != [4]float32{0, 0, 0, 1} {
		t.Errorf("left, the material painted %+v", fx[0].Params[0])
	}
}

// PressedAt reports an element's own press and a child's press in the
// element's local coordinates, then clears when the press ends.
func TestMaterialPressedAt(t *testing.T) {
	m := new(pressedAtMaterial)
	tt := NewTester(func() {
		Column().Style(style.Padding(10)).Children(func() {
			Box().Label("pane").Style(style.Width(100), style.Height(40), style.Margin(5, 0, 0, 0)).
				Material(m).OnClick(func() {}).Children(func() {
				ButtonBase().Label("inside").
					Style(style.Position(style.Absolute), style.Left(20), style.Top(10), style.Width(30), style.Height(20)).
					OnClick(func() {})
			})
		})
	}, 200, 100)
	pane, ok := tt.Find("pane")
	if !ok {
		t.Fatal("missing pane")
	}
	tt.Press(Point{X: pane.X + 12, Y: pane.Y + 8}, 0)
	if !m.pressed || abs32(m.at.X-12) > .01 || abs32(m.at.Y-8) > .01 {
		t.Fatalf("own press at %.3f, %.3f, pressed %v; want 12, 8", m.at.X, m.at.Y, m.pressed)
	}
	tt.Release(Point{X: pane.X + 12, Y: pane.Y + 8})
	if m.pressed {
		t.Fatal("press remains after release")
	}
	child, ok := tt.Find("inside")
	if !ok {
		t.Fatal("missing child")
	}
	tt.Press(Point{X: child.X + 5, Y: child.Y + 7}, 0)
	wantX, wantY := child.X-pane.X+5, child.Y-pane.Y+7
	if !m.pressed || abs32(m.at.X-wantX) > .01 || abs32(m.at.Y-wantY) > .01 {
		t.Fatalf("child press at %.3f, %.3f, pressed %v; want %.3f, %.3f", m.at.X, m.at.Y, m.pressed, wantX, wantY)
	}
	tt.Release(Point{X: child.X + 5, Y: child.Y + 7})
}

// PressedBy reports the device of a press on an element or inside it, and
// reports PointerMouse without a press.
func TestMaterialPressedBy(t *testing.T) {
	m := new(pressedAtMaterial)
	tt := NewTester(func() {
		Box().Label("pane").Style(style.Width(100), style.Height(40)).
			Material(m).OnClick(func() {}).Children(func() {
			ButtonBase().Label("inside").
				Style(style.Position(style.Absolute), style.Left(20), style.Top(10), style.Width(30), style.Height(20)).
				OnClick(func() {})
		})
	}, 200, 100)
	pane, ok := tt.Find("pane")
	if !ok {
		t.Fatal("missing pane")
	}
	if m.pressed || m.by != PointerMouse {
		t.Fatalf("without a press: pressed %v, by %v; want no press and PointerMouse", m.pressed, m.by)
	}
	tt.PressButton(pane.Center(), 0, 1)
	if !m.pressed || m.by != PointerMouse {
		t.Fatalf("a mouse press: pressed %v, by %v; want PointerMouse", m.pressed, m.by)
	}
	tt.ReleaseButton(pane.Center(), 0)
	tt.UsePointer(PointerPen, 0.8)
	tt.PressButton(pane.Center(), 0, 1)
	if !m.pressed || m.by != PointerPen {
		t.Fatalf("a pen press: pressed %v, by %v; want PointerPen", m.pressed, m.by)
	}
	tt.ReleaseButton(pane.Center(), 0)
	child, ok := tt.Find("inside")
	if !ok {
		t.Fatal("missing child")
	}
	tt.FingerDown(child.Center())
	if !m.pressed || m.by != PointerTouch {
		t.Fatalf("a finger press on a child: pressed %v, by %v; want PointerTouch", m.pressed, m.by)
	}
	tt.FingerUp(child.Center())
	if m.pressed || m.by != PointerMouse {
		t.Fatalf("after the finger lifted: pressed %v, by %v; want no press and PointerMouse", m.pressed, m.by)
	}
}

// pulse is a drawing animating by the frame's time.
type pulse struct{ start *time.Time }

func (m pulse) PaintMaterial(p *Painter, box Rect, radii [4]float32) {
	if m.start.IsZero() {
		*m.start = p.Now()
	}
	t := min(float32(p.Now().Sub(*m.start))/float32(100*time.Millisecond), 1)
	if t < 1 {
		p.RepaintNext()
	}
	p.Effect(testEffect, box, radii, 0, [5][4]float32{{t}})
}

func TestMaterialRepaintsNext(t *testing.T) {
	var start time.Time
	tt := NewTester(func() {
		Box().Style(style.Width(100), style.Height(40)).Material(pulse{&start})
	}, 200, 100)
	if !tt.FrameRequested() {
		t.Fatal("a drawing that animates asked for no frame")
	}
	for range 10 {
		tt.Advance(16 * time.Millisecond)
	}
	if fx := effects(tt); fx[0].Params[0][0] != 1 {
		t.Errorf("after 176 ms the pulse is at %v", fx[0].Params[0][0])
	}
	if tt.FrameRequested() {
		t.Error("at rest, the drawing asks for frames")
	}
}

func TestPreferencesRepaint(t *testing.T) {
	var seen Preferences
	tt := NewTester(func() {
		Box().Style(style.Width(10), style.Height(10)).Draw(func(p *Painter, r Rect) { seen = p.Preferences() })
	}, 100, 100)
	tt.SetPreferences(Preferences{ReduceTransparency: true, ReduceMotion: true})
	tt.Frame()
	if !seen.ReduceTransparency || !seen.ReduceMotion {
		t.Errorf("painted with %+v", seen)
	}
}
