package ui

import (
	"testing"
	"time"

	"github.com/egoist/mygo/style"
)

// slowLinear is a second's linear transition.
var slowLinear = &Transition{Animation: Animation{Duration: time.Second, Ease: Linear}}

// posed returns the Pose the element labeled s paints with.
func posed(t *testing.T, tt *Tester, s string) style.Transform {
	t.Helper()
	return tt.e.paintStyle(tt.find(s)).Pose
}

// TestAttachedPanelEntersEachAxis: an attached panel entering from a
// Pose moved on one axis is halfway there halfway in, on that axis alone.
func TestAttachedPanelEntersEachAxis(t *testing.T) {
	for _, tc := range []struct {
		name   string
		pose   style.Transform
		dx, dy float32
	}{
		{"X", style.Transform{X: 20}, 10, 0},
		{"Y", style.Transform{Y: 20}, 0, 10},
	} {
		t.Run(tc.name, func(t *testing.T) {
			open := NewSignal(false)
			tt := NewTester(func() {
				a := Box().Label("anchor").Style(style.Width(40), style.Height(20))
				PopoverBase(a, open, func(p Element) {
					p.Label("panel").Style(style.Width(60), style.Height(60), Animate(slowLinear), style.Enter(style.Pose(tc.pose)))
				})
			}, 200, 200)
			open.Set(true)
			tt.Frame()
			tt.Advance(500 * time.Millisecond)
			if p := posed(t, tt, "panel"); absf(p.X-tc.dx) > 1 || absf(p.Y-tc.dy) > 1 {
				t.Errorf("halfway in, the panel is moved by %v, %v, want %v, %v", p.X, p.Y, tc.dx, tc.dy)
			}
			tt.Advance(time.Second)
			if p := posed(t, tt, "panel"); p.X != 0 || p.Y != 0 {
				t.Errorf("once in, the panel is moved by %v, %v", p.X, p.Y)
			}
		})
	}
}

// TestAttachedPanelEntersWithTravel: a popover's panel and an overlay's
// element entering from a Pose moved on both axes are halfway there
// halfway in.
func TestAttachedPanelEntersWithTravel(t *testing.T) {
	enter := style.Of(style.Width(60), style.Height(60), Animate(slowLinear), style.Enter(style.Translate(20, 20)))
	panels := map[string]func(anchor Element, open *Signal[bool]){
		"PopoverBase": func(anchor Element, open *Signal[bool]) {
			PopoverBase(anchor, open, func(p Element) { p.Label("panel").Style(enter) })
		},
		"Overlay": func(anchor Element, open *Signal[bool]) {
			Show(open, func() {
				Overlay(func() {
					Box().Label("panel").Style(enter, style.Position(style.Absolute), style.Left(0), style.Top(20))
				})
			})
		},
	}
	for name, panel := range panels {
		t.Run(name, func(t *testing.T) {
			open := NewSignal(false)
			tt := NewTester(func() {
				panel(Box().Label("anchor").Style(style.Width(40), style.Height(20)), open)
			}, 200, 200)
			open.Set(true)
			tt.Frame()
			tt.Advance(500 * time.Millisecond)
			if p := posed(t, tt, "panel"); absf(p.X-10) > 1 || absf(p.Y-10) > 1 {
				t.Errorf("halfway in, the panel is moved by %v, %v, want 10, 10", p.X, p.Y)
			}
		})
	}
}

// TestAttachedPanelStaysOnMovingAnchor: a panel that came in follows its
// anchor as it moves, at once.
func TestAttachedPanelStaysOnMovingAnchor(t *testing.T) {
	open := NewSignal(false)
	shift := NewSignal[float32](50)
	tt := NewTester(func() {
		a := Box().Label("anchor").Style(style.Dynamic(func() style.Attr {
			return style.Of(style.Width(40), style.Height(20), style.Margin(style.Edges{Left: shift.Get()}))
		}))
		PopoverBase(a, open, func(p Element) {
			p.Label("panel").Style(style.Width(60), style.Height(60), Animate(slowLinear), style.Enter(style.Translate(20, 20)))
		})
	}, 300, 200)
	open.Set(true)
	tt.Frame()
	tt.Advance(2 * time.Second)
	gap := box(t, tt, "panel").X - box(t, tt, "anchor").X
	shift.Set(150)
	tt.Frame()
	tt.Advance(100 * time.Millisecond)
	if d := box(t, tt, "panel").X - box(t, tt, "anchor").X; d != gap {
		t.Errorf("anchor moved: panel is %v from it, want %v", d, gap)
	}
}

// TestOverlayEntersAndExits: a popover's panel, an overlay's element and
// an element in the view fade in and out with their Enter and Exit, and
// a layer goes once what it held left.
func TestOverlayEntersAndExits(t *testing.T) {
	fade := style.Of(style.Width(60), style.Height(60), style.Background(style.RGB(255, 0, 0)), Animate(slowLinear),
		style.Enter(style.Opacity(0)), style.Exit(style.Opacity(0)))
	panels := map[string]func(anchor Element, open *Signal[bool]){
		"PopoverBase": func(anchor Element, open *Signal[bool]) {
			PopoverBase(anchor, open, func(p Element) { p.Label("panel").Style(fade) })
		},
		"Overlay": func(anchor Element, open *Signal[bool]) {
			Show(open, func() {
				Overlay(func() {
					Box().Label("panel").Style(fade, style.Position(style.Absolute), style.Left(0), style.Top(20))
				})
			})
		},
		"inline": func(anchor Element, open *Signal[bool]) {
			Show(open, func() { Box().Label("panel").Style(fade) })
		},
	}
	for name, panel := range panels {
		t.Run(name, func(t *testing.T) {
			open := NewSignal(false)
			tt := NewTester(func() {
				Column().Style(style.Width(style.Fill), style.Height(style.Fill), style.Background(style.RGB(255, 255, 255)), style.Align(style.Start)).Children(func() {
					panel(Box().Label("anchor").Style(style.Width(40), style.Height(20)), open)
				})
			}, 200, 200)
			// The middle of the panel, below the anchor.
			g := func() uint8 { return tt.Image().RGBAAt(30, 50).G }
			open.Set(true)
			tt.Frame()
			tt.Advance(500 * time.Millisecond)
			if v := g(); v < 110 || v > 145 {
				t.Errorf("halfway in, G=%d, want about 128", v)
			}
			tt.Advance(time.Second)
			if v := g(); v != 0 {
				t.Errorf("once in, G=%d", v)
			}
			open.Set(false)
			tt.Frame()
			tt.Advance(500 * time.Millisecond)
			if v := g(); v < 110 || v > 145 {
				t.Errorf("halfway out, G=%d, want about 128", v)
			}
			tt.Advance(time.Second)
			if v := g(); v != 255 {
				t.Errorf("once out, G=%d", v)
			}
			tt.Advance(time.Second)
			if n := len(tt.e.layers); n != 0 {
				t.Errorf("%d layers stay once what they held went", n)
			}
		})
	}
}

// TestOverlayExitLetsInputThrough: a popover's panel on its way out
// takes neither clicks nor the focus from what is under it.
func TestOverlayExitLetsInputThrough(t *testing.T) {
	open := NewSignal(true)
	clicks := 0
	tt := NewTester(func() {
		Column().Style(style.Align(style.Start)).Children(func() {
			a := Box().Label("anchor").Style(style.Width(40), style.Height(20))
			Button("Under").OnClick(func() { clicks++ })
			PopoverBase(a, open, func(p Element) {
				p.Style(style.Width(120), style.Height(60), style.Background(style.RGB(255, 0, 0)), Animate(slowLinear),
					style.Enter(style.Opacity(0)), style.Exit(style.Opacity(0)))
			})
		})
	}, 200, 200)
	tt.Advance(2 * time.Second)
	open.Set(false)
	tt.Frame()
	tt.Advance(100 * time.Millisecond)
	if len(tt.e.layers) == 0 || !tt.e.layers[0].ghost {
		t.Fatal("no panel leaving")
	}
	tt.ClickAt(box(t, tt, "Under").Center())
	tt.Advance(16 * time.Millisecond)
	if clicks != 1 {
		t.Errorf("a click through the panel leaving clicked the button under it %d times", clicks)
	}
	tt.Key(0, KeyTab)
	tt.Advance(16 * time.Millisecond)
	if !tt.Focused("Under") {
		t.Error("Tab does not focus the window's button while the panel leaves")
	}
}

// TestTooltipEntersAndExits: TooltipBase's tip fades in and out with its
// Enter and Exit.
func TestTooltipEntersAndExits(t *testing.T) {
	tt := NewTester(func() {
		Column().Style(style.Width(style.Fill), style.Height(style.Fill), style.Background(style.RGB(255, 255, 255)), style.Padding(40), style.Align(style.Start)).Children(func() {
			a := Box().Label("anchor").Style(style.Width(40), style.Height(20))
			TooltipBase(a, "tip", func(tip Element) {
				tip.Style(style.Width(60), style.Height(60), style.Background(style.RGB(255, 0, 0)), Animate(slowLinear),
					style.Enter(style.Opacity(0)), style.Exit(style.Opacity(0)))
			})
		})
	}, 200, 200)
	tt.MoveTo(Point{60, 50})
	for i := 0; i < 50 && len(tt.e.layers) == 0; i++ {
		tt.Advance(50 * time.Millisecond)
	}
	if len(tt.e.layers) == 0 {
		t.Fatal("no tip")
	}
	tip := tt.e.layers[0].root
	r := tt.e.n(tip)
	p := Point{r.x + r.w/2, r.y + r.h/2}
	g := func() uint8 { return tt.Image().RGBAAt(int(p.X), int(p.Y)).G }
	tt.Advance(500 * time.Millisecond)
	if v := g(); v < 110 || v > 145 {
		t.Errorf("halfway in, G=%d, want about 128", v)
	}
	tt.Advance(time.Second)
	tt.MoveTo(Point{190, 190})
	tt.Advance(16 * time.Millisecond)
	tt.Advance(500 * time.Millisecond)
	if v := g(); v < 110 || v > 145 {
		t.Errorf("halfway out, G=%d, want about 128", v)
	}
	tt.Advance(time.Second)
	if v := g(); v != 255 {
		t.Errorf("once out, G=%d", v)
	}
}
