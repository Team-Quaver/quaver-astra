package ui

import (
	"testing"

	"github.com/egoist/mygo/internal/l10n"
)

// Mounted and unmounted again and again, OnFocusLeave and ObserveInput
// run their handlers once per leave and per event.
func TestFocusLeaveObserveRemount(t *testing.T) {
	on := NewSignal(true)
	leaves, seen := 0, 0
	tt := NewTester(func() {
		Show(on, func() {
			Column().ObserveInput(func(ev InputEvent) {
				if ev.Kind == InputKeyDown {
					seen++
				}
			}).Children(func() {
				Button("a").OnFocusLeave(func() { leaves++ })
			})
		})
		Button("b")
	}, 300, 200)
	for range 3 {
		on.Set(false)
		tt.Frame()
		on.Set(true)
		tt.Frame()
	}
	tt.Focus("a")
	tt.Key(0, KeyA)
	tt.Focus("b")
	if leaves != 1 || seen != 1 {
		t.Errorf("after 3 remounts: %d leaves, %d keys seen, want 1 and 1", leaves, seen)
	}
}

// An observer whose handler takes away an inner observer: the inner one
// sees nothing more, and nothing panics.
func TestObserverRemovesInnerObserver(t *testing.T) {
	inner := NewSignal(true)
	seen := 0
	tt := NewTester(func() {
		Column().ObserveInput(func(ev InputEvent) {
			if ev.Kind == InputKeyDown {
				inner.Set(false)
			}
		}).Children(func() {
			Show(inner, func() {
				Column().ObserveInput(func(InputEvent) { seen++ }).Children(func() { Button("a") })
			})
		})
	}, 300, 200)
	tt.Focus("a")
	tt.Key(0, KeyA)
	if seen != 0 {
		t.Errorf("the observer taken away saw %d events", seen)
	}
}

// A FocusBind outlives the first element bound to its signal: the
// others still take the focus as the signal asks.
func TestFocusBindOutlivesFirstElement(t *testing.T) {
	first := NewSignal(true)
	focus := NewSignal(0)
	tt := NewTester(func() {
		Show(first, func() { Button("one").FocusBind(focus, 1) })
		Button("two").FocusBind(focus, 2)
	}, 300, 200)
	first.Set(false)
	tt.Frame()
	focus.Set(2)
	tt.Frame()
	if !tt.Focused("two") {
		t.Error("two is not focused after the first bound element went")
	}
	tt.Focus("two")
	if focus.Peek() != 2 {
		t.Errorf("focus = %d, want 2", focus.Peek())
	}
}

// Hidden takes the focus from what it hides, and Focus gives none to an
// element in a hidden or disabled container.
func TestFocusHiddenAndDisabledContainers(t *testing.T) {
	hide := NewSignal(false)
	var a, inHidden, inDisabled Element
	tt := NewTester(func() {
		Column().Hidden(hide).Children(func() { a = Button("a") })
		Column().Hidden(true).Children(func() { inHidden = Button("b") })
		Column().Disabled(true).Children(func() { inDisabled = Button("c") })
		Button("d")
	}, 300, 300)
	tt.Focus("a")
	hide.Set(true)
	tt.Frame()
	if tt.e.focused == a.id {
		t.Error("a keeps the focus hidden")
	}
	inHidden.Focus()
	inDisabled.Focus()
	if tt.e.focused != 0 {
		t.Errorf("an element in a hidden or disabled container took the focus")
	}
}

// A toolbar control that no longer fits gives the focus it has to the
// overflow button, which holds it now.
func TestToolbarOverflowTakesFocus(t *testing.T) {
	var three Element
	tt := NewTester(func() {
		Toolbar(func() {
			Button("One")
			Button("Two")
			three = Button("Three")
		})
	}, 600, 100)
	tt.Focus("Three")
	tt.Resize(120, 100)
	tt.Frame()
	if tt.e.focused == three.id {
		t.Fatal("the control the toolbar hid keeps the focus")
	}
	if !tt.Focused(l10n.More()) {
		t.Errorf("the overflow button does not have the focus")
	}
}

// A handler that switches views and sets the focus wanted for the new one
// in one batch, in either order: the old view's FocusBind, its last
// element going, leaves the new value, whose element takes the focus.
func TestFocusBindSwitchedViewKeepsTarget(t *testing.T) {
	for _, focusFirst := range []bool{false, true} {
		step := NewSignal(1)
		focus := NewSignal(1)
		tt := NewTester(func() {
			Show(func() bool { return step.Get() == 1 }, func() {
				Button("one").FocusBind(focus, 1).OnClick(func() {
					if focusFirst {
						focus.Set(2)
						step.Set(2)
					} else {
						step.Set(2)
						focus.Set(2)
					}
				})
			})
			Show(func() bool { return step.Get() == 2 }, func() {
				Button("two").FocusBind(focus, 2)
			})
		}, 300, 200)
		if err := tt.Click("one"); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
		if focus.Peek() != 2 || !tt.Focused("two") {
			t.Errorf("focus set first %v: focus = %d, two focused %v", focusFirst, focus.Peek(), tt.Focused("two"))
		}
	}
}
