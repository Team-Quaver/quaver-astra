package ui

import (
	"testing"
	"time"
)

// backTold is what the surface was last told of the back: whether it was
// told, and whether the window takes it.
func backTold(tt *Tester) (told, on bool) {
	f := tt.e.touch.(*fingers)
	return f.backTold, f.backOn
}

// After a dialog closes, the window's shortcuts behind it take keys again,
// so the surface hears that the window takes back, without another input.
func TestBackAfterADialogCloses(t *testing.T) {
	open := NewSignal(true)
	tt := NewTester(func() {
		Shortcut(0, KeyBack, func() {}) // a page that goes back
		Text("page")
		DialogBase(open, func(backdrop, panel Element) { Text("dialog") })
	}, 400, 400)
	tt.e.enableTouch()
	tt.Frame()
	if told, on := backTold(tt); !told || !on {
		t.Fatal("with the dialog, the surface was told that the window does not take back")
	}
	if tt.e.takesKey(KeyBack) {
		t.Error("the page's back takes the key behind the dialog")
	}
	open.Set(false)
	tt.Frame()
	if !tt.e.takesKey(KeyBack) {
		t.Error("after the dialog closed, the page's back waits")
	}
	if _, on := backTold(tt); !on {
		t.Error("after the dialog closed, the surface was told that the window does not take back")
	}
	if tt.FrameRequested() {
		t.Error("the view still asks for frames after the dialog closed")
	}
}

// A dialog that fades out tells the surface, once it is gone, that a
// window with no back of its own does not take it.
func TestBackAfterAnAnimatedDialogCloses(t *testing.T) {
	open := NewSignal(true)
	tt := NewTester(func() {
		Text("page")
		Dialog(open, func(panel Element) { Text("dialog") })
	}, 400, 400)
	tt.e.enableTouch()
	tt.Frame()
	if _, on := backTold(tt); !on {
		t.Fatal("with the dialog, Escape closing it, the surface was told that the window does not take back")
	}
	open.Set(false)
	for i := 0; tt.Animating() || tt.FrameRequested(); i++ {
		if i == 200 {
			t.Fatal("the dialog never came to rest")
		}
		tt.Advance(16 * time.Millisecond)
	}
	if told, on := backTold(tt); !told || on {
		t.Error("after the dialog closed, the surface was told that the window takes back")
	}
}
