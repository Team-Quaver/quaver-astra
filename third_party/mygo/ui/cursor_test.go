package ui

import (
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
