package ui

import (
	"testing"

	"github.com/egoist/mygo/style"
)

// A press on an element that keeps the focus, or on what is inside it,
// leaves the focus where it is, as a field's toolbar beside it whose
// buttons act on its text: before 1.0, Element.KeepFocus.
func TestKeepFocusInside(t *testing.T) {
	text := NewSignal("")
	bolds := 0
	tt := NewTester(func() {
		Box().Style(style.Gap(8)).Children(func() {
			TextInput(text).Label("Body").Style(style.Width(200))
			Row().KeepFocus().Label("Toolbar").Style(style.Width(280)).Children(func() {
				Button("Bold").OnClick(func() { bolds++ })
				Text("Size")
			})
			Box().Focusable().Children(func() {
				Text("Zoom").KeepFocus()
			})
			Box().Children(func() {
				Button("Elsewhere")
				Box().KeepFocus().Style(style.Position(style.Absolute), style.Width(style.Fill), style.Height(style.Fill))
			})
		})
	}, 300, 200)
	if err := tt.Focus("Body"); err != nil {
		t.Fatal(err)
	}
	if err := tt.Click("Bold"); err != nil {
		t.Fatal(err)
	}
	if bolds != 1 {
		t.Fatalf("Bold clicked %d times, want 1", bolds)
	}
	if !tt.Focused("Body") || tt.Focused("Bold") {
		t.Fatalf("after clicking Bold in a KeepFocus toolbar, the focus left the field")
	}
	// The toolbar's center is empty, beyond both the button and the text.
	for _, label := range []string{"Size", "Toolbar", "Zoom"} {
		if err := tt.Click(label); err != nil {
			t.Fatal(err)
		}
		if !tt.Focused("Body") {
			t.Fatalf("clicking %s moved the focus", label)
		}
	}
	if err := tt.Click("Elsewhere"); err != nil {
		t.Fatal(err)
	}
	if !tt.Focused("Elsewhere") {
		t.Fatalf("a press outside the toolbar did not move the focus")
	}
}

// KeepFocus on the element pressed keeps the focus too.
func TestKeepFocusOwn(t *testing.T) {
	text := NewSignal("")
	tt := NewTester(func() {
		Box().Children(func() {
			TextInput(text).Label("Body")
			Button("Clear").KeepFocus().OnClick(func() { text.Set("") })
		})
	}, 300, 200)
	if err := tt.Focus("Body"); err != nil {
		t.Fatal(err)
	}
	if err := tt.Click("Clear"); err != nil {
		t.Fatal(err)
	}
	if !tt.Focused("Body") {
		t.Fatalf("clicking a KeepFocus button moved the focus")
	}
}

// Only the primary button moves the focus: a press of the secondary
// button opening no context menu, or of the middle one, leaves it, as
// before 1.0.
func TestOtherButtonsKeepFocus(t *testing.T) {
	text := NewSignal("")
	tt := NewTester(func() {
		Box().Children(func() {
			TextInput(text).Label("Body")
			Button("Other")
		})
	}, 300, 200)
	if err := tt.Focus("Body"); err != nil {
		t.Fatal(err)
	}
	r, _ := tt.Find("Other")
	tt.RightClickAt(r.Center())
	if !tt.Focused("Body") {
		t.Fatal("a right click on a button moved the focus to it")
	}
	tt.PressButton(r.Center(), 2, 1)
	tt.ReleaseButton(r.Center(), 2)
	if !tt.Focused("Body") {
		t.Fatal("a middle click on a button moved the focus to it")
	}
	tt.ClickAt(r.Center())
	if !tt.Focused("Other") {
		t.Fatal("a click on a button did not move the focus to it")
	}
}
