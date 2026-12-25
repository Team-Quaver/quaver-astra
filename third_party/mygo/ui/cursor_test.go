package ui

import (
	"slices"
	"testing"

	"github.com/egoist/mygo/style"
)

// The cursor follows the style of the element under the pointer: as it
// moves onto the element, as a binding changes it there, and as the
// element is pressed, as a drag grabs.
func TestCursorFollowsStyle(t *testing.T) {
	grabbing := NewSignal(false)
	tt := NewTester(func() {
		Box().Style(style.Dynamic(func() style.Attr {
			st := style.Of(style.Width(s(100)), style.Height(s(100)), style.Background(style.RGB(0, 0, 0)), style.Cursor(style.CursorGrab), style.Pressed(style.Cursor(style.CursorCrosshair)))
			if grabbing.Get() {
				st = style.Of(st, style.Cursor(style.CursorGrabbing))
			}
			return st
		})).OnPointer(func(PointerEvent) {})
	}, 200, 200)
	tt.MoveTo(Point{X: 50, Y: 50})
	if tt.Cursor() != style.CursorGrab {
		t.Fatalf("over the element: %v", tt.Cursor())
	}
	grabbing.Set(true)
	tt.Frame()
	if tt.Cursor() != style.CursorGrabbing {
		t.Fatalf("after its style changed: %v", tt.Cursor())
	}
	grabbing.Set(false)
	tt.Press(Point{X: 50, Y: 50}, 0)
	tt.Frame()
	if tt.Cursor() != style.CursorCrosshair {
		t.Fatalf("pressed: %v", tt.Cursor())
	}
	tt.Release(Point{X: 50, Y: 50})
	tt.Frame()
	if tt.Cursor() != style.CursorGrab {
		t.Fatalf("released: %v", tt.Cursor())
	}
	tt.MoveTo(Point{X: 150, Y: 150})
	if tt.Cursor() != style.CursorDefault {
		t.Fatalf("off the element: %v", tt.Cursor())
	}
}

// CursorDefault sets the arrow over an ancestor's cursor, as over an
// editor's scroll bar inside its text's I-beam: it is not the unset
// cursor, which shows the ancestor's.
func TestCursorDefaultOverridesAncestor(t *testing.T) {
	tt := NewTester(func() {
		Box().Style(style.Width(s(200)), style.Height(s(100)), style.Direction(style.Horizontal), style.Cursor(style.CursorText)).OnPointer(func(PointerEvent) {}).Children(func() {
			Box().Style(style.Width(s(100)), style.Height(s(100)), style.Background(style.RGB(0, 0, 0)), style.Cursor(style.CursorDefault))
			Box().Style(style.Width(s(100)), style.Height(s(100)), style.Background(style.RGB(0, 0, 0)))
		})
	}, 200, 100)
	tt.MoveTo(Point{X: 50, Y: 50})
	if tt.Cursor() != style.CursorDefault {
		t.Fatalf("over the child setting the arrow: %v", tt.Cursor())
	}
	tt.MoveTo(Point{X: 150, Y: 50})
	if tt.Cursor() != style.CursorText {
		t.Fatalf("over the child setting none: %v", tt.Cursor())
	}
}

// Over an element inside a text input client that sets a cursor, as an
// editor's find bar sets the arrow, that cursor shows, not the one the
// client's PointerCursor tells, and so over what is inside that element.
func TestCursorOwnInsideTextInputClient(t *testing.T) {
	c := &primaryPasteClient{cursor: style.CursorText}
	tt := NewTester(func() {
		Box().Style(style.Width(s(200)), style.Height(s(100)), style.Direction(style.Horizontal)).TextInputClient(c).Children(func() {
			Box().Style(style.Width(s(100)), style.Height(s(100)), style.Background(style.RGB(0, 0, 0)), style.Cursor(style.CursorDefault)).Children(func() {
				Box().Style(style.Width(s(50)), style.Height(s(50)), style.Background(style.RGB(0, 0, 0)))
			})
			Box().Style(style.Width(s(100)), style.Height(s(100)), style.Background(style.RGB(0, 0, 0)))
		})
	}, 200, 100)
	for _, want := range []struct {
		name   string
		at     Point
		cursor style.CursorShape
	}{
		{"the child setting the arrow", Point{X: 75, Y: 75}, style.CursorDefault},
		{"what is inside it", Point{X: 25, Y: 25}, style.CursorDefault},
		{"the child setting none", Point{X: 150, Y: 50}, style.CursorText},
	} {
		if tt.MoveTo(want.at); tt.Cursor() != want.cursor {
			t.Errorf("over %s: %v, want %v", want.name, tt.Cursor(), want.cursor)
		}
	}
}

// Disabled text inputs show the default arrow cursor rather than an
// I-beam, both when disabled directly and through a disabled ancestor,
// and update immediately if Disabled toggles while the pointer rests
// over them.
func TestDisabledTextInputCursor(t *testing.T) {
	for _, tc := range []struct {
		name  string
		build func() Element
	}{
		{"TextInput", func() Element { return TextInput(NewSignal("hi")).Style(style.Width(120), style.Height(30)) }},
		{"TextArea", func() Element { return TextArea(NewSignal("hi")).Style(style.Width(120), style.Height(40)) }},
		{"TextInputBase", func() Element { return TextInputBase(NewSignal("hi")).Style(style.Width(120), style.Height(30)) }},
		{"TextAreaBase", func() Element { return TextAreaBase(NewSignal("hi")).Style(style.Width(120), style.Height(40)) }},
		{"OneTimeCodeInput", func() Element { return OneTimeCodeInput(NewSignal("")).Element }},
		{"TokenField", func() Element {
			return TokenField(NewSignalFunc([]string{"a"}, slices.Equal[[]string]), []string(nil)).Style(style.Width(160))
		}},
	} {
		for _, onParent := range []bool{false, true} {
			mode := "direct"
			if onParent {
				mode = "ancestor"
			}
			t.Run(tc.name+"/"+mode, func(t *testing.T) {
				dis := NewSignal(false)
				var target Element
				tt := NewTester(func() {
					row := Column().Style(style.Padding(10), style.Align(style.Start))
					if onParent {
						row.Disabled(dis)
					}
					row.Children(func() {
						target = tc.build()
						if !onParent {
							target.Disabled(dis)
						}
					})
				}, 300, 120)
				r := target.Bounds()
				center := Point{X: r.X + r.W/2, Y: r.Y + r.H/2}
				tt.MoveTo(center)
				if got := tt.Cursor(); got != style.CursorText {
					t.Fatalf("enabled cursor = %v, want CursorText", got)
				}
				dis.Set(true)
				tt.Frame()
				if got := tt.Cursor(); got != style.CursorDefault {
					t.Fatalf("disabled cursor while resting = %v, want CursorDefault", got)
				}
				dis.Set(false)
				tt.Frame()
				if got := tt.Cursor(); got != style.CursorText {
					t.Fatalf("re-enabled cursor = %v, want CursorText", got)
				}
			})
		}
	}
}
