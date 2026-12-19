package ui

import (
	"testing"
	"time"

	"github.com/egoist/mygo/style"
)

// ToastViewport places the theme's toasts where the app says, as in the
// middle of the window, and they keep the theme's look and their time.
func TestToastViewportPlaces(t *testing.T) {
	tt := NewTester(func() {
		c := cur()
		ToastViewport(func(v Element) { v.Style(style.Margin(style.AutoMargin)) })
		Button("Save").OnClick(func() { c.AddToast(Toast{Title: "Saved", Action: "Undo"}) })
	}, 400, 300)
	tt.Click("Save")
	r := box(t, tt, "Saved")
	if mid := r.Y + r.H/2; mid < 130 || mid > 170 {
		t.Errorf("the toast at %v is not in the middle of the window", r)
	}
	// The theme's look: its action is a button of it.
	if !tt.HasText("Undo") {
		t.Error("the theme's toast lost its action")
	}
	tt.Advance(5 * time.Second)
	if tt.HasText("Saved") {
		t.Error("the toast stays after its time")
	}
}

// ToastViewportBase needs a toast to make: without one ToastViewport is
// the one to call.
func TestToastViewportBaseWithoutToastPanics(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Error("no panic")
		}
	}()
	NewTester(func() { ToastViewportBase(func(Element) {}, nil) }, 100, 100)
}
