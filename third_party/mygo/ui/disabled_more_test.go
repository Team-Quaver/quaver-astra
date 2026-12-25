package ui

import (
	"slices"
	"testing"

	"github.com/egoist/mygo/internal/platform"
	"github.com/egoist/mygo/style"
)

// TestDisabledColorsKeepInputAndAccessibilitySemantics: a disabled
// button fades unless DimDisabled(false) keeps its colors, and either
// way takes no click, no focus from Tab and no press of assistive
// technology, which reads it as disabled. (An element of the app's, as a
// base, shows its own Disabled style, as Element.Disabled says.)
func TestDisabledColorsKeepInputAndAccessibilitySemantics(t *testing.T) {
	for _, dim := range []bool{true, false} {
		clicks := 0
		tt := NewTester(func() {
			Column().Style(style.Padding(10), style.Gap(4), style.Align(style.Start)).Children(func() {
				PrimaryButton("Disabled").Disabled(true).DimDisabled(dim).OnClick(func() { clicks++ })
				Button("Enabled")
			})
		}, 140, 140)
		r := box(t, tt, "Disabled")
		if px := tt.Image().RGBAAt(int(r.X+3), int(r.Y+r.H/2)); !sameColor(tt, r.X+3, r.Y+r.H/2, style.Palette.Accent) != dim {
			t.Fatalf("DimDisabled(%v): the disabled button's face is %v", dim, px)
		}
		tt.Click("Disabled")
		if clicks != 0 || tt.Focused("Disabled") {
			t.Fatalf("DimDisabled(%v): the disabled button took the click", dim)
		}
		tt.Key(0, KeyTab)
		if !tt.Focused("Enabled") {
			t.Fatalf("DimDisabled(%v): Tab did not pass over the disabled button", dim)
		}
		n := accessNode(t, tt.accessTree(), platform.RoleButton, "Disabled")
		if n.States&platform.AccessDisabled == 0 {
			t.Fatalf("DimDisabled(%v): the disabled button is not disabled to assistive technology", dim)
		}
		tt.send(platform.SurfaceEvent{Kind: platform.AccessAction, ID: n.ID, Action: platform.AccessPress})
		if clicks != 0 {
			t.Fatalf("DimDisabled(%v): assistive technology clicked the disabled button", dim)
		}
	}
}

// TestDisabledEndsPress: a press held on an element ends as it, or what
// it is inside, is disabled: it hears a PointerCancel, the release clicks
// nothing, and a slider dragged stays where it is, also once enabled
// again with the button still down.
func TestDisabledEndsPress(t *testing.T) {
	for _, group := range []bool{false, true} {
		own, around := NewSignal(false), NewSignal(false)
		off := own
		if group {
			off = around
		}
		clicks, value := 0, NewSignal(50.0)
		var heard []PointerEventKind
		tt := NewTester(func() {
			Column().Disabled(around).Style(style.Padding(10), style.Gap(4)).Children(func() {
				Button("Send").Disabled(own).OnClick(func() { clicks++ }).OnPointer(func(ev PointerEvent) { heard = append(heard, ev.Kind) })
				Slider(value, 0, 100).Label("Volume").Disabled(own)
			})
		}, 200, 100)
		set := func(on bool) {
			handle(func() { off.Set(on) })
			tt.Frame()
		}

		r := box(t, tt, "Send")
		at := Point{r.X + r.W/2, r.Y + r.H/2}
		tt.Press(at, 0)
		set(true)
		tt.Release(at)
		if clicks != 0 {
			t.Errorf("group %v: the button disabled while pressed clicked", group)
		}
		if !slices.Equal(heard, []PointerEventKind{PointerPress, PointerCancel}) {
			t.Errorf("group %v: the button disabled while pressed heard %v, want a press and a cancel", group, heard)
		}
		set(false)
		tt.ClickAt(at)
		if clicks != 1 {
			t.Errorf("group %v: the button enabled again clicked %d times, want 1", group, clicks)
		}

		r = box(t, tt, "Volume")
		y := r.Y + r.H/2
		tt.Press(Point{r.X + r.W/2, y}, 0)
		set(true)
		was := value.Peek()
		tt.MoveTo(Point{r.X + r.W - 10, y})
		set(false)
		tt.MoveTo(Point{r.X + 10, y})
		tt.Release(Point{r.X + 10, y})
		if v := value.Peek(); v != was {
			t.Errorf("group %v: the slider disabled while dragged went from %v to %v", group, was, v)
		}
	}
}

// TestDisabledByRelease: an element whose release disables what it is
// inside does not click, as one whose release disables itself.
func TestDisabledByRelease(t *testing.T) {
	for _, group := range []bool{false, true} {
		own, around := NewSignal(false), NewSignal(false)
		off := own
		if group {
			off = around
		}
		clicks := 0
		tt := NewTester(func() {
			Column().Disabled(around).Style(style.Padding(10)).Children(func() {
				Button("Send").Disabled(own).OnClick(func() { clicks++ }).OnPointer(func(ev PointerEvent) {
					if ev.Kind == PointerRelease {
						off.Set(true)
					}
				})
			})
		}, 200, 100)
		tt.Click("Send")
		if clicks != 0 {
			t.Errorf("group %v: the button its release disabled clicked", group)
		}
	}
}

// TestHiddenWhilePressed: a button hidden while pressed, or inside an
// element hidden, does not click on release, as one removed, while a drag
// goes on: a handle shown while its row hovers hides as it is dragged out
// of it.
func TestHiddenWhilePressed(t *testing.T) {
	for _, group := range []bool{false, true} {
		own, around := NewSignal(false), NewSignal(false)
		off := own
		if group {
			off = around
		}
		clicks := 0
		var heard []PointerEventKind
		tt := NewTester(func() {
			Column().Hidden(around).Style(style.Padding(10)).Children(func() {
				Button("Send").Hidden(own).OnClick(func() { clicks++ }).OnPointer(func(ev PointerEvent) { heard = append(heard, ev.Kind) })
			})
		}, 200, 100)
		r := box(t, tt, "Send")
		at := Point{r.X + r.W/2, r.Y + r.H/2}
		tt.Press(at, 0)
		handle(func() { off.Set(true) })
		tt.Frame()
		tt.MoveTo(Point{at.X + 1, at.Y})
		tt.Release(Point{at.X + 1, at.Y})
		if clicks != 0 {
			t.Errorf("group %v: the button hidden while pressed clicked", group)
		}
		if want := []PointerEventKind{PointerPress, PointerMove, PointerRelease}; !slices.Equal(heard, want) {
			t.Errorf("group %v: the button hidden while pressed heard %v, want %v", group, heard, want)
		}
		handle(func() { off.Set(false) })
		tt.Frame()
		tt.ClickAt(at)
		if clicks != 1 {
			t.Errorf("group %v: the button shown again clicked %d times, want 1", group, clicks)
		}
	}
}
