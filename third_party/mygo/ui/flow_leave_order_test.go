package ui_test

import (
	"slices"
	"testing"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func exitFade() s.Attr {
	return ui.Animate(&ui.Transition{Animation: ui.Animation{Duration: 200 * time.Millisecond, Ease: ui.Linear}})
}

// A focused element leaving with an Exit transition runs its blur
// handler before its owner's cleanups in Dynamic, Show, and Dialog.
func TestBlurRunsBeforeCleanupOnExit(t *testing.T) {
	t.Run("Dynamic", func(t *testing.T) {
		on := ui.NewSignal(true)
		var events []string
		tt := ui.NewTester(func() {
			ui.Dynamic(func() {
				if on.Get() {
					ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill), s.Exit(s.Opacity(0)), exitFade()).Children(func() {
						ui.OnCleanup(func() { events = append(events, "cleanup") })
						ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill)).Focusable().OnFocus(func(focused bool) {
							if !focused {
								events = append(events, "blur")
							}
						})
					})
				} else {
					ui.Text("gone")
				}
			})
		}, 200, 100)
		tt.Frame()
		tt.Press(ui.Point{X: 50, Y: 50}, 0)
		tt.Release(ui.Point{X: 50, Y: 50})
		tt.Frame()
		on.Set(false)
		tt.Frame()
		tt.Advance(250 * time.Millisecond)
		tt.Frame()
		if want := []string{"blur", "cleanup"}; !slices.Equal(events, want) {
			t.Fatalf("events = %v, want %v", events, want)
		}
	})

	t.Run("Show", func(t *testing.T) {
		on := ui.NewSignal(true)
		var events []string
		tt := ui.NewTester(func() {
			ui.Show(on, func() {
				ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill), s.Exit(s.Opacity(0)), exitFade()).Children(func() {
					ui.OnCleanup(func() { events = append(events, "cleanup") })
					ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill)).Focusable().OnFocus(func(focused bool) {
						if !focused {
							events = append(events, "blur")
						}
					})
				})
			}, func() {
				ui.Text("gone")
			})
		}, 200, 100)
		tt.Frame()
		tt.Press(ui.Point{X: 50, Y: 50}, 0)
		tt.Release(ui.Point{X: 50, Y: 50})
		tt.Frame()
		on.Set(false)
		tt.Frame()
		tt.Advance(250 * time.Millisecond)
		tt.Frame()
		if want := []string{"blur", "cleanup"}; !slices.Equal(events, want) {
			t.Fatalf("events = %v, want %v", events, want)
		}
	})

	t.Run("Dialog", func(t *testing.T) {
		on := ui.NewSignal(true)
		var events []string
		tt := ui.NewTester(func() {
			ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
				ui.Text("bg")
				ui.Dialog(on, func(panel ui.Element) {
					panel.Style(s.Width(s.Px(150)), s.Height(s.Px(80)), s.Exit(s.Opacity(0)), exitFade())
					ui.OnCleanup(func() { events = append(events, "cleanup") })
					ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill)).Focusable().OnFocus(func(focused bool) {
						if !focused {
							events = append(events, "blur")
						}
					})
				})
			})
		}, 200, 100)
		tt.Frame()
		tt.Press(ui.Point{X: 100, Y: 50}, 0)
		tt.Release(ui.Point{X: 100, Y: 50})
		tt.Frame()
		on.Set(false)
		tt.Frame()
		tt.Advance(250 * time.Millisecond)
		tt.Frame()
		if want := []string{"blur", "cleanup"}; !slices.Equal(events, want) {
			t.Fatalf("events = %v, want %v", events, want)
		}
	})
}

// When a leaving child's blur callback panics during Dynamic replacement,
// the old owner is still disposed so its cleanups and effects do not leak.
func TestDynamicDisposesOldOwnerWhenBlurPanics(t *testing.T) {
	on := ui.NewSignal(true)
	tick := ui.NewSignal(0)
	cleaned := false
	effectRuns := 0
	caught := false
	tt := ui.NewTester(func() {
		ui.Errored(func(err error, _ func()) {
			caught = true
			ui.Text("fallback")
		}, func() {
			ui.Dynamic(func() {
				if on.Get() {
					ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill), s.Exit(s.Opacity(0)), exitFade()).Children(func() {
						ui.OnCleanup(func() { cleaned = true })
						ui.Effect(func() {
							_ = tick.Get()
							effectRuns++
						})
						ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill)).Focusable().OnFocus(func(focused bool) {
							if !focused {
								panic("blur boom")
							}
						})
					})
				} else {
					ui.Text("gone")
				}
			})
		})
	}, 200, 100)
	tt.Frame()
	tt.Press(ui.Point{X: 50, Y: 50}, 0)
	tt.Release(ui.Point{X: 50, Y: 50})
	tt.Frame()
	before := effectRuns
	on.Set(false)
	tt.Frame()
	if !caught {
		t.Fatal("expected Errored boundary to catch blur panic")
	}
	if !cleaned {
		t.Fatal("old owner cleanup did not run after blur panic")
	}
	tick.Set(1)
	tt.Frame()
	if effectRuns != before {
		t.Fatalf("old owner effect still ran after blur panic (%d -> %d)", before, effectRuns)
	}
}
