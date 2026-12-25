package ui

import (
	"testing"

	"github.com/egoist/mygo/style"
)

func TestContextBlurClearsFocusAndTextInput(t *testing.T) {
	val := NewSignal("hello")
	var focused bool
	var ctx *Context
	tt := NewTester(func() {
		ctx = Current()
		Column().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
			TextInput(val).Label("Note").OnFocus(func(f bool) { focused = f }).Style(style.Width(200), style.Height(36))
		})
	}, 320, 240)
	defer tt.Close()

	// Blurring when nothing is focused is a no-op.
	ctx.Blur()
	if focused || tt.h.input.Active {
		t.Fatalf("unexpected focus after initial blur: focused=%v active=%v", focused, tt.h.input.Active)
	}

	if err := tt.Click("Note"); err != nil {
		t.Fatal(err)
	}
	if !focused || !tt.h.input.Active {
		t.Fatalf("input did not focus: focused=%v active=%v", focused, tt.h.input.Active)
	}

	ctx.Blur()
	if focused || tt.h.input.Active {
		t.Fatalf("Blur did not clear focus/text input: focused=%v active=%v", focused, tt.h.input.Active)
	}

	// Nil receiver and closed contexts are safe no-ops.
	var nilCtx *Context
	nilCtx.Blur()
	tt.Close()
	ctx.Blur()
}

func TestContextBlurFromButtonClick(t *testing.T) {
	val := NewSignal("hello")
	var focused bool
	tt := NewTester(func() {
		Column().Style(style.Width(style.Fill), style.Height(style.Fill), style.Gap(8)).Children(func() {
			TextInput(val).Label("Note").OnFocus(func(f bool) { focused = f }).Style(style.Width(200), style.Height(36))
			Button("Done").KeepFocus().OnClick(func() { Current().Blur() }).Style(style.Width(80), style.Height(32))
		})
	}, 320, 240)
	defer tt.Close()

	if err := tt.Click("Note"); err != nil {
		t.Fatal(err)
	}
	if !focused || !tt.h.input.Active {
		t.Fatalf("input did not focus: focused=%v active=%v", focused, tt.h.input.Active)
	}
	if err := tt.Click("Done"); err != nil {
		t.Fatal(err)
	}
	if focused || tt.h.input.Active {
		t.Fatalf("Blur from button OnClick did not clear focus: focused=%v active=%v", focused, tt.h.input.Active)
	}
}

func TestKeyboardDismissEdgeCases(t *testing.T) {
	t.Run("disabled_container_and_disabled_child", func(t *testing.T) {
		val := NewSignal("draft")
		var focused bool
		tt := NewTester(func() {
			Column().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
				ScrollView().KeyboardDismiss().Disabled(true).Style(style.Width(style.Fill), style.Height(90)).Children(func() {
					Column().Style(style.Width(style.Fill), style.Height(300)).Children(func() {
						Text("Disabled area").Style(style.Height(40))
					})
				})
				ScrollView().KeyboardDismiss().Style(style.Width(style.Fill), style.Height(90)).Children(func() {
					Column().Style(style.Width(style.Fill), style.Height(300)).Children(func() {
						Button("Inactive").Disabled(true).Style(style.Width(style.Fill), style.Height(90))
					})
				})
				TextInput(val).Label("Composer").OnFocus(func(f bool) { focused = f }).Style(style.Width(style.Fill), style.Height(40))
			})
		}, 320, 240)
		defer tt.Close()

		tt.FingerDown(Point{160, 200})
		tt.FingerUp(Point{160, 200})
		if !focused || !tt.h.input.Active {
			t.Fatalf("composer did not focus on tap: focused=%v active=%v", focused, tt.h.input.Active)
		}

		// Panning inside a disabled KeyboardDismiss container does not blur.
		tt.FingerDown(Point{160, 45})
		tt.FingerMove(Point{160, 10})
		tt.FingerUp(Point{160, 10})
		if !focused || !tt.h.input.Active {
			t.Fatalf("pan in disabled KeyboardDismiss container blurred focus: focused=%v active=%v", focused, tt.h.input.Active)
		}

		// Panning over a disabled child inside an enabled KeyboardDismiss container blurs.
		tt.FingerDown(Point{160, 135})
		tt.FingerMove(Point{160, 100})
		tt.FingerUp(Point{160, 100})
		if focused || tt.h.input.Active {
			t.Fatalf("pan over disabled child inside enabled KeyboardDismiss kept focus: focused=%v active=%v", focused, tt.h.input.Active)
		}
	})

	t.Run("short_scroll_and_tap_keep_focus", func(t *testing.T) {
		val := NewSignal("draft")
		var focused bool
		var clicks int
		tt := NewTester(func() {
			Column().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
				ScrollView().KeyboardDismiss().Style(style.Width(style.Fill), style.Height(180)).Children(func() {
					Button("Pin").KeepFocus().OnClick(func() { clicks++ }).Style(style.Width(style.Fill), style.Height(60))
				})
				TextInput(val).Label("Composer").OnFocus(func(f bool) { focused = f }).Style(style.Width(style.Fill), style.Height(40))
			})
		}, 320, 240)
		defer tt.Close()

		tt.FingerDown(Point{160, 200})
		tt.FingerUp(Point{160, 200})
		if !focused || !tt.h.input.Active {
			t.Fatalf("composer did not focus on tap: focused=%v active=%v", focused, tt.h.input.Active)
		}

		// Tapping a KeepFocus button inside KeyboardDismiss without panning keeps focus.
		tt.FingerDown(Point{160, 30})
		tt.FingerUp(Point{160, 30})
		if clicks != 1 || !focused || !tt.h.input.Active {
			t.Fatalf("tap without pan should click and keep focus: clicks=%d focused=%v active=%v", clicks, focused, tt.h.input.Active)
		}

		// Panning the short (non-overflowing) scroll view still dismisses focus.
		tt.FingerDown(Point{160, 120})
		tt.FingerMove(Point{160, 80})
		tt.FingerUp(Point{160, 80})
		if focused || tt.h.input.Active {
			t.Fatalf("pan in short KeyboardDismiss scroll view kept focus: focused=%v active=%v", focused, tt.h.input.Active)
		}
	})
}

func TestKeyboardDismissOnTouchPan(t *testing.T) {
	for _, dismiss := range []bool{false, true} {
		name := "disabled"
		if dismiss {
			name = "enabled"
		}
		t.Run(name, func(t *testing.T) {
			val := NewSignal("draft")
			var focused bool
			tt := NewTester(func() {
				Column().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
					scroll := ScrollView().Style(style.Width(style.Fill), style.Height(180))
					if dismiss {
						scroll.KeyboardDismiss()
					}
					scroll.Children(func() {
						Column().Style(style.Width(style.Fill), style.Height(500)).Children(func() {
							Text("Message list").Style(style.Height(40))
						})
					})
					TextInput(val).Label("Composer").OnFocus(func(f bool) { focused = f }).Style(style.Width(style.Fill), style.Height(40))
				})
			}, 320, 240)
			defer tt.Close()

			tt.FingerDown(Point{160, 200})
			tt.FingerUp(Point{160, 200})
			if !focused || !tt.h.input.Active {
				t.Fatalf("composer did not focus on tap: focused=%v active=%v", focused, tt.h.input.Active)
			}

			// Drag the scroll view past touch slop.
			tt.FingerDown(Point{160, 120})
			tt.FingerMove(Point{160, 80})
			tt.FingerUp(Point{160, 80})

			if dismiss {
				if focused || tt.h.input.Active {
					t.Fatalf("pan with KeyboardDismiss kept focus: focused=%v active=%v", focused, tt.h.input.Active)
				}
			} else {
				if !focused || !tt.h.input.Active {
					t.Fatalf("pan without KeyboardDismiss cleared focus: focused=%v active=%v", focused, tt.h.input.Active)
				}
			}
		})
	}
}
