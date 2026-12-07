package ui

import (
	"strings"
	"testing"
	"time"
)

// panicText runs fn and returns what it panicked with, "" for nothing.
func panicText(fn func()) (s string) {
	defer func() {
		if r := recover(); r != nil {
			s, _ = r.(string)
			if s == "" {
				s = "panic"
			}
		}
	}()
	fn()
	return ""
}

func TestMadeOutsideView(t *testing.T) {
	want := "ui.Button made outside a view: make elements in a view, Show, For or Dynamic"
	if got := panicText(func() { Button("x") }); got != want {
		t.Errorf("outside a window: %q, want %q", got, want)
	}
	if got := panicText(func() { Current() }); !strings.Contains(got, "ui.Current called outside a window") {
		t.Errorf("Current outside a window: %q", got)
	}
	// In a handler the window's context is current, but elements have
	// no parent.
	var inHandler, ctxOK string
	var c0 *Context
	tt := NewTester(func() {
		c0 = Current()
		Button("go").OnClick(func() {
			ctxOK = "no"
			if Current() == c0 {
				ctxOK = "yes"
			}
			inHandler = panicText(func() { Text("late") })
		})
	}, 200, 100)
	if err := tt.Click("go"); err != nil {
		t.Fatal(err)
	}
	if ctxOK != "yes" {
		t.Error("the handler's Current is not the window's")
	}
	if want := "ui.Text made outside a view: make elements in a view, Show, For or Dynamic"; inHandler != want {
		t.Errorf("in a handler: %q, want %q", inHandler, want)
	}
	if len(current) != 0 {
		t.Errorf("%d contexts left current", len(current))
	}
}

func TestCurrentRestoredAfterPanic(t *testing.T) {
	got := panicText(func() {
		NewTester(func() {
			Column().Children(func() { panic("boom") })
		}, 100, 100)
	})
	if got != "boom" {
		t.Fatalf("panic %q", got)
	}
	if len(current) != 0 {
		t.Fatalf("%d contexts left current after a panic", len(current))
	}
}

func TestCurrentNestedTesters(t *testing.T) {
	var outer, inner, after, timer *Context
	var tt *Tester
	tt = NewTester(func() {
		outer = Current()
		Column().Children(func() {
			NewTester(func() {
				inner = Current()
				Text("inner")
			}, 50, 50)
			after = Current()
			Text("outer")
		})
		outer.After(time.Second, func() { timer = Current() })
	}, 100, 100)
	if outer == nil || inner == nil || outer == inner {
		t.Fatal("the Testers share a context")
	}
	if after != outer {
		t.Error("the outer view's context is not current again after the inner Tester")
	}
	if !tt.HasText("outer") {
		t.Error("the outer element went elsewhere")
	}
	tt.Advance(2 * time.Second)
	if timer != outer {
		t.Error("a timer does not run with its window's context")
	}
	if len(current) != 0 {
		t.Errorf("%d contexts left current", len(current))
	}
}

func TestEffectAndPostRunWithTheirContext(t *testing.T) {
	n := NewSignal(0)
	var c0, inEffect, inPost *Context
	tt := NewTester(func() {
		c0 = Current()
		Effect(func() {
			n.Get()
			inEffect = Current()
		})
	}, 100, 100)
	// A change from outside any window still runs the effect with its
	// context.
	inEffect = nil
	n.Set(1)
	if inEffect != c0 {
		t.Error("the effect did not run with its window's context")
	}
	c0.Post(func() { inPost = Current() })
	tt.Frame()
	if inPost != c0 {
		t.Error("what Post runs does not have its window's context")
	}
}
