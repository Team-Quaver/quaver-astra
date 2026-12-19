package ui

import (
	"context"
	"strings"
	"testing"

	"github.com/egoist/mygo/style"
)

// A Watch whose compute returns early on a plain value before it reads a
// signal depends on nothing and never runs again: the Tester reports
// where it was made. One that reads its signal first, an Effect that
// reads one, and bindings of element properties reading only constants
// are not reported.
func TestStaticEffectsReported(t *testing.T) {
	pos := NewSignal(0)
	dragging := false
	applied := 0
	tt := NewTester(func() {
		Watch(func() int {
			if !dragging {
				return 0
			}
			return pos.Get()
		}, func(int, int) { applied++ })
		Effect(func() {})
		// Fine: reads its signal before anything else.
		Watch(func() int {
			p := pos.Get()
			if !dragging {
				return 0
			}
			return p
		}, func(int, int) {})
		Effect(func() { _ = pos.Get() })
		// Fine: a style of a plain value fixed as the element is made.
		header := true
		Box().Style(style.Dynamic(func() style.Attr {
			if header {
				return style.Grow(1)
			}
			return style.Grow(float32(pos.Get()))
		}))
	}, 100, 100)
	got := tt.StaticEffects()
	if len(got) != 2 {
		t.Fatalf("StaticEffects = %q, want the Watch and the Effect", got)
	}
	for _, at := range got {
		if !strings.Contains(at, "static_effect_test.go:") {
			t.Errorf("reported at %q, want the line making it", at)
		}
	}
	// It is what it says: the first Watch never runs again.
	dragging = true
	pos.Set(5)
	tt.Frame()
	if applied != 1 {
		t.Errorf("apply ran %d times, want once", applied)
	}
}

// A Watch reading an Async not ready waits: it depends on the Async, and
// is not reported.
func TestStaticEffectsNotWaiting(t *testing.T) {
	tt := NewTester(func() {
		a := NewAsync(nil, func(_ context.Context, _ struct{}) (int, error) { return 1, nil })
		Watch(a.Get, func(int, int) {})
	}, 100, 100)
	if got := tt.StaticEffects(); len(got) != 0 {
		t.Errorf("StaticEffects = %q, want none", got)
	}
}
