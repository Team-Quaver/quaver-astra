package ui

import "testing"

// TestFocusBindInDynamic checks that an element bound with FocusBind in a
// Dynamic made anew binds the element replacing it with the same value,
// without panicking, and that the new one keeps the focus and follows the
// signal (#3146).
func TestFocusBindInDynamic(t *testing.T) {
	type field int
	const (
		none field = iota
		name
		email
	)
	focus := NewSignal(name)
	a, b := NewSignal(""), NewSignal("")
	rev := NewSignal(0)
	tt := NewTester(func() {
		Dynamic(func() {
			_ = rev.Get()
			TextInput(a).Label("Name").FocusBind(focus, name)
			TextInput(b).Label("Email").FocusBind(focus, email)
		})
	}, 300, 200)
	tt.Frame()
	if !tt.Focused("Name") {
		t.Fatal("Name does not have the focus at first")
	}
	rev.Set(1)
	tt.Frame()
	if !tt.Focused("Name") {
		t.Fatal("the rebuilt input does not have the focus")
	}
	if got := focus.Peek(); got != name {
		t.Fatalf("focus = %v after the rebuild, want name", got)
	}
	focus.Set(email)
	tt.Frame()
	if !tt.Focused("Email") {
		t.Fatal("setting the signal does not move the focus to the rebuilt Email")
	}
	rev.Set(2)
	tt.Frame()
	if !tt.Focused("Email") || focus.Peek() != email {
		t.Fatalf("after a second rebuild: Email focused %v, focus = %v", tt.Focused("Email"), focus.Peek())
	}
	tt.Key(Shift, KeyTab)
	tt.Frame()
	if !tt.Focused("Name") || focus.Peek() != name {
		t.Fatalf("Shift-Tab: Name focused %v, focus = %v", tt.Focused("Name"), focus.Peek())
	}
}
