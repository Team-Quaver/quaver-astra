package ui

import (
	"testing"
	"time"

	"github.com/egoist/mygo/internal/platform"
	"github.com/egoist/mygo/style"
)

// TestDisabledInside: as before 1.0, a disabled element shows at half
// its opacity with what is inside it, and what is inside it is disabled
// too: its Disabled styles apply, it shows no hover, and it takes no
// click, no Tab and no press of assistive technology. An element made
// inside one later is disabled as it mounts; one enabled again comes
// back. A Disabled style with an opacity of its own, DimDisabled(false)
// and the theme's DisableAutoDimming keep the opacity.
func TestDisabledInside(t *testing.T) {
	off, more := NewSignal(true), NewSignal(false)
	clicks := 0
	tt := NewTester(func() {
		Column().Style(style.Padding(10), style.Gap(4), style.Align(style.Start)).Children(func() {
			Box().Label("Block").Style(style.Width(30), style.Height(20), style.Background(style.RGB(0, 0, 0))).Disabled(true)
			Column().Label("Group").Disabled(off).Children(func() {
				Button("Inner").OnClick(func() { clicks++ }).Style(style.Disabled(style.TextColor(style.Palette.Danger)))
				Show(more, func() { Button("Later") })
			})
			Button("Own").Disabled(true)
			Box().Label("Faint").Style(style.Width(30), style.Height(20), style.Disabled(style.Opacity(0.3))).Disabled(true)
			Box().Label("Undimmed").Style(style.Width(30), style.Height(20)).Disabled(true).DimDisabled(false)
			Button("Enabled")
		})
	}, 300, 300)
	for label, want := range map[string]float32{"Block": 0.5, "Group": 0.5, "Inner": 1, "Own": 0.5, "Faint": 0.3, "Undimmed": 1, "Enabled": 1} {
		if o := opacityOf(tt, tt.find(label)); o != want {
			t.Errorf("%s paints at opacity %v, want %v", label, o, want)
		}
	}
	r := tt.e.windowRect(tt.e.shownBox(tt.find("Block")))
	if px := tt.Image().RGBAAt(int(r.X+5), int(r.Y+5)); px.R < 100 || px.R > 150 {
		t.Errorf("the disabled black block paints %v, want it half faded", px)
	}

	inner := tt.find("Inner")
	if tt.e.n(inner).state&stateDisabled == 0 || tt.e.style(inner).TextColor != style.Palette.Danger {
		t.Errorf("inside a disabled group: disabled %v, text %v", tt.e.n(inner).state&stateDisabled != 0, tt.e.style(inner).TextColor)
	}
	ir := tt.e.windowRect(tt.e.shownBox(inner))
	tt.MoveTo(Point{ir.X + 3, ir.Y + 3})
	if tt.e.n(inner).state&stateHover != 0 || tt.e.style(inner).Background != style.Palette.Surface {
		t.Errorf("inside a disabled group, hovered: background %v", tt.e.style(inner).Background)
	}
	tt.Click("Inner")
	if clicks != 0 || tt.Focused("Inner") {
		t.Errorf("inside a disabled group: clicks %d, focused %v", clicks, tt.Focused("Inner"))
	}
	tt.Key(0, KeyTab)
	if !tt.Focused("Enabled") {
		t.Error("Tab did not pass over the button inside the disabled group")
	}
	n := accessNode(t, tt.accessTree(), platform.RoleButton, "Inner")
	if n.States&platform.AccessDisabled == 0 {
		t.Error("the button inside the disabled group is not disabled to assistive technology")
	}
	tt.send(platform.SurfaceEvent{Kind: platform.AccessAction, ID: n.ID, Action: platform.AccessPress})
	if clicks != 0 {
		t.Error("assistive technology clicked the button inside the disabled group")
	}

	handle(func() { more.Set(true) })
	tt.Frame()
	if later := tt.find("Later"); tt.e.n(later).state&stateDisabled == 0 {
		t.Error("a button made inside the disabled group is not disabled")
	}
	handle(func() { off.Set(false) })
	tt.Frame()
	for _, l := range []string{"Group", "Inner", "Later"} {
		id := tt.find(l)
		if tt.e.n(id).state&stateDisabled != 0 || opacityOf(tt, id) != 1 {
			t.Errorf("enabled again, %s: disabled %v, opacity %v", l, tt.e.n(id).state&stateDisabled != 0, opacityOf(tt, id))
		}
	}
	if tt.e.style(inner).TextColor == style.Palette.Danger {
		t.Error("enabled again, the button keeps its Disabled style")
	}
	tt.Click("Inner")
	if clicks != 1 {
		t.Errorf("enabled again, the button took %d clicks", clicks)
	}
}

// TestDisableAutoDimming: a theme with DisableAutoDimming keeps disabled
// elements at their opacity, in the window or in a Themed, as before 1.0.
func TestDisableAutoDimming(t *testing.T) {
	for _, window := range []bool{false, true} {
		var c *Context
		tt := NewTester(func() {
			c = Current()
			local := *LightTheme()
			local.DisableAutoDimming = !window
			Column().Children(func() {
				Themed(&local).Children(func() {
					Box().Label("Inside").Style(style.Width(20), style.Height(20)).Disabled(true)
				})
				Box().Label("Outside").Style(style.Width(20), style.Height(20)).Disabled(true)
			})
		}, 140, 140)
		th := *LightTheme()
		th.DisableAutoDimming = window
		handle(func() { c.SetTheme(&th) })
		tt.Frame()
		in, out := opacityOf(tt, tt.find("Inside")), opacityOf(tt, tt.find("Outside"))
		if want := map[bool]float32{true: 0.5, false: 1}; in != want[window] || out != want[!window] {
			t.Errorf("window opts out %v: inside the Themed %v, outside %v", window, in, out)
		}
	}
}

// TestDisabledOpacity: a theme's DisabledOpacity is the share of their
// opacity disabled elements show at, in the window or in a Themed; half
// when zero or out of (0, 1].
func TestDisabledOpacity(t *testing.T) {
	for _, c := range []struct{ set, want float32 }{{0, 0.5}, {0.3, 0.3}, {0.64, 0.64}, {1, 1}, {-1, 0.5}, {1.5, 0.5}} {
		var ctx *Context
		tt := NewTester(func() {
			ctx = Current()
			local := *LightTheme()
			local.DisabledOpacity = 0.2
			Column().Children(func() {
				Themed(&local).Children(func() {
					Box().Label("Inside").Style(style.Width(20), style.Height(20)).Disabled(true)
				})
				Box().Label("Outside").Style(style.Width(20), style.Height(20)).Disabled(true)
				Box().Label("Faded").Style(style.Width(20), style.Height(20), style.Opacity(0.5)).Disabled(true)
			})
		}, 140, 140)
		th := *LightTheme()
		th.DisabledOpacity = c.set
		handle(func() { ctx.SetTheme(&th) })
		tt.Frame()
		if o := opacityOf(tt, tt.find("Outside")); o != c.want {
			t.Errorf("DisabledOpacity %v: a disabled box at %v, want %v", c.set, o, c.want)
		}
		if o := opacityOf(tt, tt.find("Faded")); o != 0.5*c.want {
			t.Errorf("DisabledOpacity %v: a disabled box of opacity 0.5 at %v, want %v", c.set, o, 0.5*c.want)
		}
		if o := opacityOf(tt, tt.find("Inside")); o != 0.2 {
			t.Errorf("DisabledOpacity %v: inside a Themed of 0.2, a disabled box at %v", c.set, o)
		}
	}
}

// A drag source, a drop target and a finger pan inside a disabled
// ancestor take nothing, and nothing passes through one to handlers
// around it, as a press does not.

func TestDisabledDragSource(t *testing.T) {
	var dropped []string
	tt := NewTester(func() {
		Column().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
			Box().Style(style.Width(300), style.Height(200)).Drag("outer").Children(func() {
				Box().Style(style.Width(200), style.Height(150)).Disabled(true).Children(func() {
					Box().Style(style.Width(100), style.Height(100)).Drag("inner")
				})
			})
			Box().Style(style.Width(200), style.Height(60)).OnDrop(func(v string, _ Point) { dropped = append(dropped, v) })
		})
	}, 300, 300)
	tcDrag(tt, Point{50, 50}, Point{50, 230})
	if len(dropped) != 0 {
		t.Errorf("a drag from inside a disabled ancestor dropped %v", dropped)
	}
}

func TestDisabledLongPressLiftsNoDrag(t *testing.T) {
	tt := NewTester(func() {
		ScrollView().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
			Box().Style(style.Width(style.Fill), style.Height(200)).Disabled(true).Children(func() {
				Box().Style(style.Height(50), style.NoShrink(true), style.Width(style.Fill)).Drag(7)
			})
		})
	}, 200, 400)
	tt.e.enableTouch()
	tt.Frame()
	tt.FingerDown(Point{100, 25})
	tt.Advance(600 * time.Millisecond)
	for i := 1; i <= 5; i++ {
		tt.Advance(16 * time.Millisecond)
		tt.FingerMove(Point{100, 25 + float32(i)*24})
	}
	if dragging(tt) {
		t.Error("a long press lifted a drag inside a disabled ancestor")
	}
	tt.FingerUp(Point{100, 145})
}

func TestDisabledFileDrop(t *testing.T) {
	var inner, outer int
	tt := NewTester(func() {
		Box().Style(style.Width(300), style.Height(300)).OnFileDrop(func([]string) { outer++ }).Children(func() {
			Box().Style(style.Width(200), style.Height(200)).Disabled(true).Children(func() {
				Box().Style(style.Width(100), style.Height(100)).OnFileDrop(func([]string) { inner++ })
			})
		})
	}, 300, 300)
	tt.DropFiles(Point{50, 50}, "/tmp/x")
	if inner != 0 || outer != 0 {
		t.Errorf("files dropped at a disabled subtree: inner %d, outer %d", inner, outer)
	}
}

func TestDisabledValueDrop(t *testing.T) {
	var inner, outerT []string
	tt := NewTester(func() {
		Column().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
			Box().Style(style.Width(100), style.Height(40)).Drag("v")
			Box().Style(style.Width(300), style.Height(200)).OnDrop(func(v string, _ Point) { outerT = append(outerT, v) }).Children(func() {
				Box().Style(style.Width(200), style.Height(150)).Disabled(true).Children(func() {
					Box().Style(style.Width(100), style.Height(100)).OnDrop(func(v string, _ Point) { inner = append(inner, v) })
				})
			})
		})
	}, 300, 300)
	tcDrag(tt, Point{50, 20}, Point{50, 90})
	if len(inner) != 0 || len(outerT) != 0 {
		t.Errorf("a value dropped inside a disabled ancestor: inner %v, outer %v", inner, outerT)
	}
	inner, outerT = nil, nil
	tt = NewTester(func() {
		Column().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
			Box().Style(style.Width(100), style.Height(40)).Drag("v")
			Box().Style(style.Width(300), style.Height(200)).OnDrop(func(v string, _ Point) { outerT = append(outerT, v) }).Children(func() {
				Box().Style(style.Width(100), style.Height(100)).Disabled(true).OnDrop(func(v string, _ Point) { inner = append(inner, v) })
			})
		})
	}, 300, 300)
	tcDrag(tt, Point{50, 20}, Point{50, 90})
	if len(inner) != 0 || len(outerT) != 0 {
		t.Errorf("a value dropped on a disabled target passed through: inner %v, outer %v", inner, outerT)
	}
}

func TestDisabledFingerPanScrollsNothing(t *testing.T) {
	var sv Element
	tt := NewTester(func() {
		Box().Style(style.Width(style.Fill), style.Height(style.Fill)).Disabled(true).Children(func() {
			sv = ScrollView().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
				Box().Style(tall)
			})
		})
	}, 200, 200)
	tt.FingerDown(Point{100, 150})
	tt.FingerMove(Point{100, 140})
	tt.Advance(16 * time.Millisecond)
	tt.FingerMove(Point{100, 100})
	if y, _ := scrollOf(tt, sv); y != 0 {
		t.Errorf("a finger pan scrolled %v inside a disabled ancestor", y)
	}
	tt.FingerUp(Point{100, 100})

	calls := 0
	tt = NewTester(func() {
		ScrollView().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
			Box().Style(style.Width(style.Fill), style.Height(200)).Disabled(true).Children(func() {
				Box().Style(style.Width(200), style.Height(200)).OnScroll(func(ScrollEvent) bool { calls++; return true })
			})
			Box().Style(tall)
		})
	}, 200, 300)
	tt.FingerDown(Point{100, 100})
	tt.FingerMove(Point{100, 90})
	tt.Advance(16 * time.Millisecond)
	tt.FingerMove(Point{100, 60})
	if calls != 0 {
		t.Errorf("a finger pan called onScroll %d times inside a disabled ancestor", calls)
	}
	tt.FingerUp(Point{100, 60})
}

func TestDisabledDragAlong(t *testing.T) {
	moves, presses := 0, 0
	tt := NewTester(func() {
		ScrollView().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
			Box().Style(style.Width(style.Fill), style.Height(200)).Disabled(true).Children(func() {
				Box().Style(style.Width(200), style.Height(200)).OnPointer(func(ev PointerEvent) {
					switch ev.Kind {
					case PointerPress:
						presses++
					case PointerMove:
						moves++
					}
				}).DragAxis(style.Vertical)
			})
			Box().Style(tall)
		})
	}, 200, 300)
	tt.FingerDown(Point{100, 100})
	tt.FingerMove(Point{100, 40})
	tt.Frame()
	if presses != 0 || moves != 0 {
		t.Errorf("a finger drag inside a disabled ancestor: %d presses, %d moves", presses, moves)
	}
	tt.FingerUp(Point{100, 40})

	tt2 := NewTester(func() {
		Box().Style(style.Width(style.Fill), style.Height(style.Fill)).Disabled(true).Children(func() {
			Box().Style(style.Width(100), style.Height(200)).OnPointer(func(PointerEvent) {})
		})
	}, 200, 300)
	if tt2.SurfaceScrollsAt(Point{50, 100}, -10) {
		t.Error("a tall element inside a disabled ancestor claims a vertical drag")
	}
}

func TestDisabledWheelScrollsNothing(t *testing.T) {
	var sv Element
	tt := NewTester(func() {
		Box().Style(style.Width(style.Fill), style.Height(style.Fill)).Disabled(true).Children(func() {
			sv = ScrollView().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
				Box().Style(tall)
			})
		})
	}, 200, 200)
	tt.Scroll(Point{100, 100}, 0, 40)
	if y, _ := scrollOf(tt, sv); y != 0 {
		t.Errorf("the wheel scrolled %v inside a disabled ancestor", y)
	}

	calls := 0
	tt = NewTester(func() {
		Box().Style(style.Width(300), style.Height(300)).Disabled(true).Children(func() {
			Box().Style(style.Width(200), style.Height(200)).OnScroll(func(ScrollEvent) bool { calls++; return true })
		})
	}, 300, 300)
	tt.Scroll(Point{100, 100}, 0, 40)
	if calls != 0 {
		t.Errorf("the wheel called onScroll %d times inside a disabled ancestor", calls)
	}
}

func TestDisabledToggleMidGesture(t *testing.T) {
	off := NewSignal(false)
	var inner []Touch
	tt := NewTester(func() {
		Box().Style(style.Width(300), style.Height(300)).Disabled(off).Children(func() {
			Box().Style(style.Width(100), style.Height(100)).OnTouch(func(f Touch) { inner = append(inner, f) })
		})
	}, 300, 300)
	tt.Touch(1, TouchBegan, Point{50, 50})
	tt.Frame()
	handle(func() { off.Set(true) })
	tt.Frame()
	tt.Touch(1, TouchMoved, Point{60, 50})
	tt.Frame()
	for _, f := range inner {
		if f.Phase == TouchMoved {
			t.Errorf("a touch moved after its ancestor was disabled mid-touch: %+v", inner)
		}
	}

	off2 := NewSignal(false)
	long := 0
	tt = NewTester(func() {
		Box().Style(style.Width(300), style.Height(300)).Disabled(off2).Children(func() {
			Box().Style(style.Width(100), style.Height(100)).OnLongPress(func() { long++ })
		})
	}, 300, 300)
	tt.FingerDown(Point{50, 50})
	handle(func() { off2.Set(true) })
	tt.Frame()
	tt.Advance(time.Second)
	if long != 0 {
		t.Errorf("a long press fired after its ancestor was disabled during the hold: %d", long)
	}
	tt.FingerUp(Point{50, 50})
}

// A finger drag whose hit leaf sits inside a disabled middle does not
// pass through it to a DragAxis candidate around it.
func TestDisabledDragAlongPassThrough(t *testing.T) {
	moves, presses := 0, 0
	tt := NewTester(func() {
		Box().Style(style.Width(200), style.Height(200)).OnPointer(func(ev PointerEvent) {
			switch ev.Kind {
			case PointerPress:
				presses++
			case PointerMove:
				moves++
			}
		}).DragAxis(style.Vertical).Children(func() {
			Box().Style(style.Width(200), style.Height(200)).Disabled(true).Children(func() {
				Box().Style(style.Width(200), style.Height(200))
			})
		})
	}, 200, 300)
	tt.FingerDown(Point{100, 100})
	tt.FingerMove(Point{100, 40})
	tt.Frame()
	if presses != 0 || moves != 0 {
		t.Errorf("a finger drag through a disabled middle: %d presses, %d moves", presses, moves)
	}
	tt.FingerUp(Point{100, 40})
}

// A pan locked onto a scroll container stops when an ancestor is
// disabled mid-gesture, instead of scrolling on.
func TestDisabledPanStopsMidGesture(t *testing.T) {
	off := NewSignal(false)
	var sv Element
	tt := NewTester(func() {
		Box().Style(style.Width(style.Fill), style.Height(style.Fill)).Disabled(off).Children(func() {
			sv = ScrollView().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
				Box().Style(tall)
			})
		})
	}, 200, 200)
	tt.FingerDown(Point{100, 150})
	tt.FingerMove(Point{100, 140})
	tt.Advance(16 * time.Millisecond)
	tt.FingerMove(Point{100, 110})
	y1, _ := scrollOf(tt, sv)
	handle(func() { off.Set(true) })
	tt.Frame()
	tt.FingerMove(Point{100, 60})
	y2, _ := scrollOf(tt, sv)
	if y2 != y1 {
		t.Errorf("a pan kept scrolling after its ancestor was disabled mid-gesture: %v -> %v", y1, y2)
	}
	tt.FingerUp(Point{100, 60})
}

// The leaf inside the disabled middle hears nothing itself, so the
// hit lands on handlers around it: they must not hear a touch through
// it, as a press does not. (A pinch passes to them, as scrolls do:
// TestZoomDisabledAncestor.)
func TestDisabledGesturesPlainLeaf(t *testing.T) {
	touches := 0
	tt := NewTester(func() {
		Box().Style(style.Width(300), style.Height(300)).OnTouch(func(Touch) { touches++ }).Children(func() {
			Box().Style(style.Width(200), style.Height(200)).Disabled(true).Children(func() {
				Box().Style(style.Width(100), style.Height(100))
			})
		})
	}, 300, 300)
	tt.Touch(1, TouchBegan, Point{50, 50})
	tt.Frame()
	if touches != 0 {
		t.Errorf("touches through a disabled subtree at a plain leaf: %d", touches)
	}
}

// Scrolling is not a press: over what is disabled it passes to the
// scroll containers around it, as a page scrolls under a disabled
// button in browsers and UIKit, by the wheel, a finger, or a drag
// a sheet would take.
func TestDisabledPassesScrollsAround(t *testing.T) {
	var sv Element
	build := func() {
		sv = ScrollView().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
			Box().Style(style.Width(200), style.Height(100), style.NoShrink(true)).Disabled(true).OnClick(func() {})
			Box().Style(tall)
		})
	}
	tt := NewTester(build, 200, 200)
	tt.Scroll(Point{100, 50}, 0, 40)
	if y, _ := scrollOf(tt, sv); y == 0 {
		t.Error("the wheel over a disabled button scrolled nothing around it")
	}

	tt = NewTester(build, 200, 200)
	tt.FingerDown(Point{100, 90})
	tt.FingerMove(Point{100, 80})
	tt.Advance(16 * time.Millisecond)
	tt.FingerMove(Point{100, 40})
	if y, _ := scrollOf(tt, sv); y == 0 {
		t.Error("a finger pan from a disabled button scrolled nothing around it")
	}
	tt.FingerUp(Point{100, 40})

	tt = NewTester(build, 200, 200)
	if !tt.SurfaceScrollsAt(Point{100, 50}, -10) {
		t.Error("a drag up from a disabled button is not the scroll container's to take")
	}
}
