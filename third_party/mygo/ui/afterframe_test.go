package ui

import (
	"testing"

	"github.com/egoist/mygo/style"
)

func TestAfterFrame(t *testing.T) {
	on := NewSignal(true)
	runs := 0
	tt := NewTester(func() {
		Show(on, func() {
			box := Box().Label("box")
			width := NewSignal(float32(0))
			Textf("%v", width)
			AfterFrame(func() {
				runs++
				width.Set(box.Bounds().W)
			})
		})
	}, 200, 100)
	tt.Frame()
	if runs == 0 || !tt.HasText("200") {
		t.Fatalf("runs %d, texts %v", runs, tt.Texts())
	}
	tt.Frame()
	if tt.FrameRequested() {
		t.Error("a value that stays makes no frame")
	}
	on.Set(false)
	tt.Frame()
	n := runs
	tt.Resize(300, 100)
	if runs != n {
		t.Errorf("a hook that left ran %d times more", runs-n)
	}
}

// A panel follows a point of an element that moves.
func TestAfterFramePlaces(t *testing.T) {
	top := NewSignal(float32(10))
	var panel Element
	tt := NewTester(func() {
		Box().Style(style.Dynamic(func() style.Attr { return style.Height(top.Get()) }))
		canvas := Box().Style(style.Width(100), style.Height(50))
		at := NewSignal(Point{})
		AfterFrame(func() {
			r := canvas.Bounds()
			at.Set(Point{r.X + 30, r.Y + 20})
		})
		Overlay(func() {
			panel = Box().Style(style.Position(style.Absolute), style.Width(5), style.Height(5),
				style.Dynamic(func() style.Attr { return style.Of(style.Left(at.Get().X), style.Top(at.Get().Y)) }))
		})
	}, 200, 200)
	for _, y := range []float32{10, 60} {
		top.Set(y)
		tt.Frame()
		tt.Frame()
		if r := panel.Bounds(); r.X != 30 || r.Y != y+20 {
			t.Errorf("the panel is at %v, %v, want 30, %v", r.X, r.Y, y+20)
		}
	}
	tt.Frame()
	if tt.FrameRequested() {
		t.Error("a panel in its place asks for frames")
	}
}

// Hooks that come and go leave nothing behind, and the others run on.
func TestAfterFrameComesAndGoes(t *testing.T) {
	on := NewSignal(false)
	kept, shown := 0, 0
	tt := NewTester(func() {
		Show(on, func() {
			Text("shown")
			AfterFrame(func() { shown++ })
		})
		AfterFrame(func() { kept++ })
	}, 200, 100)
	tt.Frame()
	framed := len(tt.e.framed)
	for range 10 {
		on.Set(true)
		tt.Frame()
		on.Set(false)
		tt.Frame()
	}
	if shown < 10 || kept < 20 {
		t.Errorf("the hooks ran %d and %d times, want at least 10 and 20", shown, kept)
	}
	if n := len(tt.e.framed); n != framed {
		t.Errorf("%d functions run after each frame, want %d", n, framed)
	}
	if n := len(tt.e.hooks.(*frameHooks).fns); n != 1 {
		t.Errorf("%d hooks left, want 1", n)
	}
}

// A hook may take another away, or make one, as it runs.
func TestAfterFrameChangesHooks(t *testing.T) {
	on := NewSignal(true)
	made, gone, late := 0, false, 0
	tt := NewTester(func() {
		first := true
		AfterFrame(func() {
			on.Set(false)
			if first {
				first = false
				AfterFrame(func() { made++ })
			}
		})
		Show(on, func() {
			OnCleanup(func() { gone = true })
			AfterFrame(func() {
				if gone {
					late++
				}
			})
		})
	}, 200, 100)
	tt.Frame()
	tt.Resize(300, 100)
	if !gone || late != 0 || made == 0 {
		t.Errorf("gone %v, ran %d times since, the one made ran %d times", gone, late, made)
	}
}
