package editor

import (
	"testing"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// An editor with the keyboard, made by a Dynamic that shows something
// else instead, loses the focus as it goes: its blur runs while it is
// still mounted, not after its cleanup let go of its context.
func TestFocusedEditorLeavesWithDynamic(t *testing.T) {
	on := ui.NewSignal(true)
	st := &State{Buffer: NewBuffer("one\ntwo\n")}
	tt := ui.NewTester(func() {
		ui.Dynamic(func() {
			if on.Get() {
				// It fades as it leaves.
				ui.Box().Style(style.Width(style.Fill), style.Height(style.Fill), style.Exit(style.Opacity(0)),
					ui.Animate(&ui.Transition{Animation: ui.Animation{Duration: 200 * time.Millisecond, Ease: ui.Linear}})).Children(func() {
					View(st).Style(style.Width(style.Fill), style.Height(style.Fill))
				})
			} else {
				ui.Text("gone")
			}
		})
	}, 400, 300)
	tt.Frame()
	tt.Press(ui.Point{X: 100, Y: 10}, 0)
	tt.Release(ui.Point{X: 100, Y: 10})
	tt.Frame()
	if !tt.TextInputState().Active {
		t.Fatal("the editor did not take the keyboard")
	}
	on.Set(false)
	tt.Frame()
	if !tt.HasText("gone") || tt.TextInputState().Active {
		t.Fatalf("texts %q, input active %v", tt.Texts(), tt.TextInputState().Active)
	}
	// Step through the Exit fade-out while the editor is detached.
	tt.Advance(100 * time.Millisecond)
	tt.Frame()
	tt.Advance(200 * time.Millisecond)
	tt.Frame()
}

func TestFocusedEditorLeavesWithShow(t *testing.T) {
	on := ui.NewSignal(true)
	st := &State{Buffer: NewBuffer("one\ntwo\n")}
	tt := ui.NewTester(func() {
		ui.Show(on, func() {
			ui.Box().Style(style.Width(style.Fill), style.Height(style.Fill), style.Exit(style.Opacity(0)),
				ui.Animate(&ui.Transition{Animation: ui.Animation{Duration: 200 * time.Millisecond, Ease: ui.Linear}})).Children(func() {
				View(st).Style(style.Width(style.Fill), style.Height(style.Fill))
			})
		}, func() {
			ui.Text("gone")
		})
	}, 400, 300)
	tt.Frame()
	tt.Press(ui.Point{X: 100, Y: 10}, 0)
	tt.Release(ui.Point{X: 100, Y: 10})
	tt.Frame()
	if !tt.TextInputState().Active {
		t.Fatal("the editor did not take the keyboard")
	}
	on.Set(false)
	tt.Frame()
	if !tt.HasText("gone") || tt.TextInputState().Active {
		t.Fatalf("texts %q, input active %v", tt.Texts(), tt.TextInputState().Active)
	}
	tt.Advance(100 * time.Millisecond)
	tt.Frame()
	tt.Advance(200 * time.Millisecond)
	tt.Frame()
}

func TestFocusedEditorLeavesWithDialog(t *testing.T) {
	on := ui.NewSignal(true)
	st := &State{Buffer: NewBuffer("one\ntwo\n")}
	tt := ui.NewTester(func() {
		ui.Box().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
			ui.Text("bg")
			ui.Dialog(on, func(panel ui.Element) {
				panel.Style(style.Width(style.Px(300)), style.Height(style.Px(200)), style.Exit(style.Opacity(0)),
					ui.Animate(&ui.Transition{Animation: ui.Animation{Duration: 200 * time.Millisecond, Ease: ui.Linear}}))
				View(st).Style(style.Width(style.Fill), style.Height(style.Fill))
			})
		})
	}, 400, 300)
	tt.Frame()
	tt.Press(ui.Point{X: 200, Y: 150}, 0)
	tt.Release(ui.Point{X: 200, Y: 150})
	tt.Frame()
	if !tt.TextInputState().Active {
		t.Fatal("the editor did not take the keyboard")
	}
	on.Set(false)
	tt.Frame()
	if tt.TextInputState().Active {
		t.Fatal("input still active after dialog closed")
	}
	tt.Advance(100 * time.Millisecond)
	tt.Frame()
	tt.Advance(200 * time.Millisecond)
	tt.Frame()
}
