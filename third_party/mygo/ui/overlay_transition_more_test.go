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

func TestExitingLayerRootKeepsChildrenUntilFinished(t *testing.T) {
	open := NewSignal(true)
	tt := NewTester(func() {
		Column().Style(style.Width(style.Fill), style.Height(style.Fill), style.Padding(20), style.Align(style.Start)).Children(func() {
			a := Box().Label("anchor").Style(style.Width(40), style.Height(20))
			PopoverBase(a, open, func(p Element) {
				p.Style(style.Width(80), style.Height(40), style.Background(style.RGB(255, 255, 255)),
					Animate(slowLinear), style.Enter(style.Opacity(0)), style.Exit(style.Opacity(0)))
				Text("Keep me").Style(style.TextColor(style.RGB(0, 0, 0)))
			})
		})
	}, 200, 200)
	tt.Advance(2 * time.Second)
	open.Set(false)
	tt.Frame()
	tt.Advance(200 * time.Millisecond)
	if len(tt.e.layers) != 1 || !tt.e.layers[0].ghost {
		t.Fatalf("expected one ghost layer exiting, got %d", len(tt.e.layers))
	}
	if tt.e.n(tt.e.layers[0].root).first == 0 {
		t.Fatal("children were removed immediately while root panel was still exiting")
	}
	tt.Advance(time.Second)
	if len(tt.e.layers) != 0 {
		t.Fatalf("ghost layer leaked after exit: %d", len(tt.e.layers))
	}
}

func TestExitingDialogAndPanelBothAnimateOut(t *testing.T) {
	open := NewSignal(true)
	tt := NewTester(func() {
		DialogBase(open, func(back, panel Element) {
			back.Style(style.Background(style.RGBA(0, 0, 0, 0.3)), Animate(slowLinear), style.Enter(style.Opacity(0)), style.Exit(style.Opacity(0)))
			panel.Style(style.Width(100), style.Height(60), style.Background(style.RGB(255, 255, 255)),
				Animate(&Transition{Animation: Animation{Duration: 400 * time.Millisecond, Ease: Linear}}),
				style.Enter(style.Opacity(0)), style.Exit(style.Opacity(0), style.Scale(0.95)))
			Text("Dialog text")
		})
	}, 200, 200)
	tt.Advance(2 * time.Second)
	open.Set(false)
	tt.Frame()
	tt.Advance(200 * time.Millisecond)
	if len(tt.e.layers) != 1 || !tt.e.layers[0].ghost {
		t.Fatalf("expected ghost dialog layer while exiting, got %d", len(tt.e.layers))
	}
	if panel := tt.e.n(tt.e.layers[0].root).first; panel == 0 || tt.e.n(panel).first == 0 {
		t.Fatal("dialog panel or its text vanished immediately on close")
	}
	tt.Advance(1500 * time.Millisecond)
	if len(tt.e.layers) != 0 {
		t.Fatalf("dialog ghost layer leaked: %d", len(tt.e.layers))
	}
}

// A popover in a dialog lets the press that dismisses it through, to a
// button or to the backdrop, which closes the dialog too; with
// SwallowOutside it takes it, and only the popover closes.
func TestPopoverSwallowOutsideKeepsModalOpen(t *testing.T) {
	for _, swallow := range []bool{false, true} {
		modalOpen, popOpen := NewSignal(true), NewSignal(false)
		otherClicks := 0
		tt := NewTester(func() {
			DialogBase(modalOpen, func(back, panel Element) {
				panel.Style(style.Width(260), style.Height(140), style.Padding(12), style.Gap(8), style.Background(style.RGB(255, 255, 255)))
				Row().Style(style.Gap(40)).Children(func() {
					trigger := Button("Rotate").OnClick(func() { popOpen.Set(true) })
					Button("Other").OnClick(func() { otherClicks++ })
					PopoverBase(trigger, popOpen, func(p Element) {
						p.Style(style.Width(80), style.Height(40), style.Background(style.RGB(240, 240, 240)))
						Text("Confirm?")
					}, Placement{Side: SideBottom, Offset: 4, SwallowOutside: swallow})
				})
			})
		}, 400, 300)
		if err := tt.Click("Rotate"); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
		if !popOpen.Peek() {
			t.Fatal("popover did not open")
		}
		if err := tt.Click("Other"); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
		if want := map[bool]int{false: 1, true: 0}[swallow]; popOpen.Peek() || !modalOpen.Peek() || otherClicks != want {
			t.Fatalf("swallow %v, after clicking Other: pop=%v modal=%v otherClicks=%d, want %d", swallow, popOpen.Peek(), modalOpen.Peek(), otherClicks, want)
		}
		if err := tt.Click("Rotate"); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
		tt.ClickAt(Point{5, 5})
		tt.Frame()
		if popOpen.Peek() || modalOpen.Peek() != swallow {
			t.Fatalf("swallow %v, after clicking the backdrop: pop=%v modal=%v", swallow, popOpen.Peek(), modalOpen.Peek())
		}
	}
}

// TestALayerGoesToItsExitWithWhatItHolds: a tip or a popover's panel
// whose own Exit fades it out takes what it holds along, as an element
// leaving in the view does, where what it held left at once and the
// root faded empty.
func TestALayerGoesToItsExitWithWhatItHolds(t *testing.T) {
	fade := style.Of(style.Width(60), style.Height(60), Animate(slowLinear), style.Enter(style.Opacity(0)), style.Exit(style.Opacity(0)))
	red := func() { Box().Style(style.Width(60), style.Height(60), style.Background(style.RGB(255, 0, 0))) }
	for name, layer := range map[string]func(anchor Element, open *Signal[bool]){
		"TooltipBase": func(anchor Element, _ *Signal[bool]) {
			TooltipBase(anchor, "tip", func(tip Element) { tip.Style(fade).Children(red) })
		},
		"PopoverBase": func(anchor Element, open *Signal[bool]) {
			PopoverBase(anchor, open, func(p Element) { p.Style(fade).Children(red) })
		},
	} {
		t.Run(name, func(t *testing.T) {
			open := NewSignal(false)
			tt := NewTester(func() {
				Column().Style(style.Width(style.Fill), style.Height(style.Fill), style.Background(style.RGB(255, 255, 255)), style.Padding(40), style.Align(style.Start)).Children(func() {
					layer(Box().Label("anchor").Style(style.Width(40), style.Height(20)), open)
				})
			}, 200, 200)
			tt.MoveTo(Point{60, 50})
			open.Set(true)
			for i := 0; i < 50 && len(tt.e.layers) == 0; i++ {
				tt.Advance(50 * time.Millisecond)
			}
			if len(tt.e.layers) == 0 {
				t.Fatal("nothing shows")
			}
			r := tt.e.n(tt.e.layers[0].root)
			g := func() uint8 { return tt.Image().RGBAAt(int(r.x+r.w/2), int(r.y+r.h/2)).G }
			tt.Advance(2 * time.Second)
			if v := g(); v != 0 {
				t.Fatalf("once in, G=%d", v)
			}
			open.Set(false)
			tt.MoveTo(Point{190, 190})
			tt.Advance(16 * time.Millisecond)
			tt.Advance(500 * time.Millisecond)
			if v := g(); v < 110 || v > 145 {
				t.Errorf("halfway out, G=%d, want about 128: what the layer holds goes with it", v)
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

// TestALayerWhoseRootCannotGoToItsExitLetsItsChildrenGoToTheirs: under
// Reduce Motion a root whose Exit only moves it has nothing to play, and
// a child with an Exit of its own still fades in the layer left behind.
func TestALayerWhoseRootCannotGoToItsExitLetsItsChildrenGoToTheirs(t *testing.T) {
	open := NewSignal(false)
	tt := NewTester(func() {
		Column().Style(style.Width(style.Fill), style.Height(style.Fill), style.Background(style.RGB(255, 255, 255)), style.Padding(40), style.Align(style.Start)).Children(func() {
			PopoverBase(Box().Label("anchor").Style(style.Width(40), style.Height(20)), open, func(p Element) {
				p.Style(Animate(&Transition{Animation: Animation{Duration: time.Second, Ease: Linear}, Pose: true}), style.Exit(style.Y(-8))).Children(func() {
					Box().Style(style.Width(60), style.Height(60), style.Background(style.RGB(255, 0, 0)), Animate(slowLinear), style.Exit(style.Opacity(0)))
				})
			})
		})
	}, 200, 200)
	tt.SetReduceMotion(true)
	open.Set(true)
	tt.Advance(2 * time.Second)
	open.Set(false)
	tt.Frame()
	tt.Advance(16 * time.Millisecond)
	if n := len(tt.e.layers); n != 1 || !tt.e.layers[0].ghost {
		t.Errorf("%d layers just after it closed; want the one its child fades out in", n)
	}
}

// TestALayerGoesToItsExitWithWhatItsChildrenHold: what the root holds
// inside a child of no Exit of its own goes with the root too, beside an
// element there with an Exit of its own.
func TestALayerGoesToItsExitWithWhatItsChildrenHold(t *testing.T) {
	fade := style.Of(style.Width(60), style.Height(60), Animate(slowLinear), style.Enter(style.Opacity(0)), style.Exit(style.Opacity(0)))
	tt := NewTester(func() {
		Column().Style(style.Width(style.Fill), style.Height(style.Fill), style.Background(style.RGB(255, 255, 255)), style.Padding(40), style.Align(style.Start)).Children(func() {
			TooltipBase(Box().Label("anchor").Style(style.Width(40), style.Height(20)), "tip", func(tip Element) {
				tip.Style(fade).Children(func() {
					Column().Children(func() {
						Box().Style(style.Width(60), style.Height(60), style.Background(style.RGB(255, 0, 0)))
						Box().Style(style.Width(60), style.Height(1), Animate(slowLinear), style.Exit(style.Opacity(0)))
					})
				})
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
	r := tt.e.n(tt.e.layers[0].root)
	g := func() uint8 { return tt.Image().RGBAAt(int(r.x+r.w/2), int(r.y+20)).G }
	tt.Advance(2 * time.Second)
	tt.MoveTo(Point{190, 190})
	tt.Advance(16 * time.Millisecond)
	tt.Advance(500 * time.Millisecond)
	if v := g(); v < 110 || v > 145 {
		t.Errorf("halfway out, G=%d, want about 128", v)
	}
}
