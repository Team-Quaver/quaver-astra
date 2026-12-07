package main

import (
	"errors"
	"testing"

	"github.com/egoist/mygo/examples/rust-native/adder"
	"github.com/egoist/mygo/ui"
)

// Without its library, the window says why; with it, the buttons step
// through the Fibonacci numbers the crate computes.
func TestView(t *testing.T) {
	missing := &state{n: ui.NewSignal[uint32](10), err: errors.New("no library")}
	if tt := ui.NewTester(missing.view, 420, 260); !tt.HasText("no library") {
		t.Errorf("without the library: %q", tt.Texts())
	}
	if err := adder.Load(); err != nil {
		t.Skip(err)
	}
	s := &state{n: ui.NewSignal[uint32](10)}
	tt := ui.NewTester(s.view, 420, 260)
	if err := tt.Click("Next"); err != nil {
		t.Fatal(err)
	}
	if !tt.HasText("fibonacci(11) = 89") {
		t.Errorf("texts %q", tt.Texts())
	}
	if u := tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}
