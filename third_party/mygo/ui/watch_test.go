package ui

import (
	"slices"
	"testing"
)

// Watch runs compute tracked and apply untracked with (v, prev), skips
// equal values, keeps the window's Current context in both, and disposes
// what apply made when it reruns or when the component goes.
func TestWatchInUI(t *testing.T) {
	n := NewSignal(1)
	extra := NewSignal(10)
	show := NewSignal(true)
	var seen [][2]int
	var cleaned []int
	var c0, cCompute, cApply *Context
	tt := NewTester(func() {
		c0 = Current()
		Show(show, func() {
			Watch(func() int {
				cCompute = Current()
				return n.Get() / 2
			}, func(v, prev int) {
				cApply = Current()
				// Reading extra in apply must not subscribe the watch.
				_ = extra.Get()
				seen = append(seen, [2]int{v, prev})
				OnCleanup(func() { cleaned = append(cleaned, v) })
			})
		})
	}, 100, 100)
	if cCompute != c0 || cApply != c0 {
		t.Errorf("Current in Watch: compute=%v apply=%v, want %v", cCompute, cApply, c0)
	}
	extra.Set(20) // untracked in apply: does not rerun
	n.Set(1)      // equal value: does not rerun
	n.Set(2)      // bucket 0 -> 1
	n.Set(3)      // still bucket 1: does not rerun
	n.Set(4)      // bucket 1 -> 2
	tt.Frame()
	if want := [][2]int{{0, 0}, {1, 0}, {2, 1}}; !slices.Equal(seen, want) {
		t.Errorf("seen %v, want %v", seen, want)
	}
	if want := []int{0, 1}; !slices.Equal(cleaned, want) {
		t.Errorf("cleaned %v, want %v", cleaned, want)
	}
	show.Set(false)
	tt.Frame()
	if want := []int{0, 1, 2}; !slices.Equal(cleaned, want) {
		t.Errorf("cleaned after dispose %v, want %v", cleaned, want)
	}
	n.Set(6)
	if len(seen) != 3 {
		t.Errorf("Watch ran after dispose: %v", seen)
	}
}

// WatchFunc handles non-comparable values with custom equality or nil.
func TestWatchFunc(t *testing.T) {
	s := NewSignalFunc([]int{1}, nil)
	var eqCalls, nilCalls int
	NewTester(func() {
		WatchFunc(s.Get, func(v, _ []int) { eqCalls++ }, slices.Equal)
		WatchFunc(s.Get, func(v, _ []int) { nilCalls++ }, nil)
	}, 100, 100)
	s.Set([]int{1})
	s.Set([]int{1, 2})
	if eqCalls != 2 {
		t.Errorf("WatchFunc(slices.Equal) ran %d times, want 2", eqCalls)
	}
	if nilCalls != 3 {
		t.Errorf("WatchFunc(nil) ran %d times, want 3", nilCalls)
	}
}

// Memo.Set overrides a memo locally until what it read changes.
func TestWritableMemoInUI(t *testing.T) {
	doc := NewSignal("hello")
	var draft *Memo[string]
	tt := NewTester(func() {
		draft = NewMemo(func() string { return doc.Get() })
		Text(draft)
	}, 200, 100)
	if want := []string{"hello"}; !slices.Equal(tt.Texts(), want) {
		t.Fatalf("initial texts %q", tt.Texts())
	}
	draft.Set("edited")
	tt.Frame()
	if want := []string{"edited"}; !slices.Equal(tt.Texts(), want) {
		t.Fatalf("after Set: %q, want [edited]", tt.Texts())
	}
	doc.Set("next")
	tt.Frame()
	if want := []string{"next"}; !slices.Equal(tt.Texts(), want) {
		t.Fatalf("after source changed: %q, want [next]", tt.Texts())
	}
}
