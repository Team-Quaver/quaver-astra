package ui

import (
	"testing"

	"github.com/egoist/mygo/internal/platform"
	"github.com/egoist/mygo/style"
)

// Tab passes an element ignoring input by, and those inside one, and
// neither a click nor Focus gives it the focus, which it takes again
// once it takes input.
func TestIgnoreInputTakesNoFocus(t *testing.T) {
	ignore := NewSignal(true)
	var b Element
	tt := NewTester(func() {
		Column().Children(func() {
			Button("A")
			b = Button("B").IgnoreInput(ignore)
			Box().IgnoreInput(ignore).Children(func() {
				Button("inside")
			})
			Button("C")
		})
	}, 200, 300)
	tt.Key(0, KeyTab)
	if !tt.Focused("A") {
		t.Fatal("Tab does not focus A")
	}
	tt.Key(0, KeyTab)
	if !tt.Focused("C") {
		t.Errorf("Tab from A goes to %d, not C past B and the button inside", tt.e.focused)
	}
	tt.Key(Shift, KeyTab)
	if !tt.Focused("A") {
		t.Error("Shift+Tab from C does not pass B by")
	}
	// A click on it is a click on what is under it, which takes no focus.
	r, _ := tt.Find("B")
	tt.ClickAt(Point{r.X + r.W/2, r.Y + r.H/2})
	if tt.Focused("B") {
		t.Error("clicking B focused it")
	}
	b.Focus()
	tt.Frame()
	if tt.Focused("B") {
		t.Error("Focus gave the focus to B ignoring input")
	}
	ignore.Set(false)
	tt.Frame()
	b.Focus()
	tt.Frame()
	if !tt.Focused("B") {
		t.Fatal("Focus does not focus B taking input")
	}
	tt.Key(0, KeyTab)
	if !tt.Focused("inside") {
		t.Error("Tab from B does not reach the button inside, taking input")
	}
}

// The wheel over an element ignoring input scrolls what is under it, even
// a scroll container it is not inside, and of what goes through the keys,
// assistive technology still sets the value of a text input ignoring
// input, without focusing it.
func TestIgnoreInputScrollsAndSetsValue(t *testing.T) {
	s := NewScrollState()
	name := NewSignal("Ada")
	tt := NewTester(func() {
		Box().Style(style.Grow(1)).Children(func() {
			ScrollView().TrackScroll(s).Style(style.Width(200), style.Height(200)).Children(func() {
				Box().Style(style.Height(1000), style.NoShrink(true))
			})
			ScrollView().IgnoreInput(true).Style(style.Position(style.Absolute), style.Left(0), style.Top(0), style.Right(0), style.Height(100)).Children(func() {
				TextInput(name).Label("name")
				Box().Style(style.Height(1000), style.NoShrink(true))
			})
		})
	}, 200, 200)
	tt.MoveTo(Point{100, 50})
	tt.Scroll(Point{100, 50}, 0, 120)
	if y := s.Y(); y != 120 {
		t.Errorf("the wheel over the element ignoring input scrolled what is under it to %v", y)
	}
	tt.UseScreenReader()
	f := accessNode(t, tt.h.access, RoleTextField, "name")
	if f.Actions&platform.ActionSetValue == 0 || f.Actions&platform.ActionFocus != 0 {
		t.Errorf("the text input ignoring input: %+v", f)
	}
	tt.send(platform.SurfaceEvent{Kind: platform.AccessAction, ID: f.ID, Action: platform.AccessSetValue, Text: "Grace"})
	if name.Peek() != "Grace" || tt.e.focused != 0 {
		t.Errorf("setting its value: %q, focus %d", name.Peek(), tt.e.focused)
	}
}
