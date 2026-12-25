package ui

import (
	"errors"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// A panic in making the boundary's elements shows the fallback in their
// place, and what is around it stays.
func TestErroredBody(t *testing.T) {
	var got error
	tt := NewTester(func() {
		Text("before")
		Errored(func(err error, reset func()) {
			got = err
			Text("failed: " + err.Error())
		}, func() {
			Text("half")
			panic("boom")
		})
		Text("after")
	}, 200, 200)
	if want := []string{"before", "failed: boom", "after"}; !slices.Equal(tt.Texts(), want) {
		t.Errorf("texts %q, want %q", tt.Texts(), want)
	}
	var pe *PanicError
	if !errors.As(got, &pe) || pe.Value != "boom" || !strings.Contains(string(pe.Stack), "boundary_test.go") {
		t.Errorf("fallback got %#v, want a *PanicError of boom with its stack", got)
	}
}

// failsToClose is a cleanup that panics, by a name to find in a stack.
//
//go:noinline
func failsToClose() { panic("boom") }

// A cleanup that panics as what it is of goes, among others, fails with
// the stack where it did, as any code (#4487).
func TestErroredCleanupStack(t *testing.T) {
	tab := NewSignal(0)
	var got error
	NewTester(func() {
		Errored(func(err error, reset func()) { got = err }, func() {
			TabPanels(tab, func() {
				Row().Children(func() {
					OnCleanup(func() {})
					Text("one")
					OnCleanup(failsToClose)
				})
			}, func() { Text("two") })
		})
	}, 200, 200)
	tab.Set(1)
	var pe *PanicError
	if !errors.As(got, &pe) || pe.Value != "boom" {
		t.Fatalf("fallback got %#v, want a *PanicError of boom", got)
	}
	if !strings.Contains(string(pe.Stack), "failsToClose") {
		t.Errorf("the stack does not say which cleanup panicked:\n%s", pe.Stack)
	}
}

// A binding deep inside that panics later shows the fallback, while the
// content stays alive behind it: it shows again by itself as what
// panicked runs again without panicking, and reset runs it again by hand.
func TestErroredLaterHealsAndReset(t *testing.T) {
	n := NewSignal(1)
	bad := false
	effects := 0
	var reset func()
	tt := NewTester(func() {
		Errored(func(err error, r func()) {
			reset = r
			Text("failed: " + err.Error())
		}, func() {
			Column().Children(func() {
				Show(true, func() {
					m := NewMemo(func() int {
						if n.Get() < 0 || bad {
							panic("negative")
						}
						return n.Get() * 2
					})
					Text(func() string { return strconv.Itoa(m.Get()) })
				})
			})
			Effect(func() { n.Get(); effects++ })
		})
		Text("after")
	}, 200, 200)
	if want := []string{"2", "after"}; !slices.Equal(tt.Texts(), want) {
		t.Fatalf("texts %q, want %q", tt.Texts(), want)
	}
	n.Set(-1)
	tt.Frame()
	if want := []string{"failed: negative", "after"}; !slices.Equal(tt.Texts(), want) {
		t.Fatalf("texts %q after the panic, want %q", tt.Texts(), want)
	}
	before := effects
	n.Set(-2)
	if effects != before+1 {
		t.Error("an effect of the content behind the fallback stopped")
	}
	// What panicked runs again without panicking: the content shows.
	n.Set(3)
	tt.Frame()
	if want := []string{"6", "after"}; !slices.Equal(tt.Texts(), want) {
		t.Errorf("texts %q after healing, want %q", tt.Texts(), want)
	}
	// A failure nothing reactive ends, which reset retries.
	bad = true
	n.Set(4)
	tt.Frame()
	if want := []string{"failed: negative", "after"}; !slices.Equal(tt.Texts(), want) {
		t.Fatalf("texts %q after failing again, want %q", tt.Texts(), want)
	}
	reset()
	tt.Frame()
	if want := []string{"failed: negative", "after"}; !slices.Equal(tt.Texts(), want) {
		t.Errorf("texts %q after a reset that fails again, want %q", tt.Texts(), want)
	}
	bad = false
	reset()
	tt.Frame()
	if want := []string{"8", "after"}; !slices.Equal(tt.Texts(), want) {
		t.Errorf("texts %q after reset, want %q", tt.Texts(), want)
	}
}

// Content shows again once nothing in it reads the memo that panicked, as
// when a click closes the part that showed it, and not only as the memo
// computes again.
func TestErroredMemoNoLongerRead(t *testing.T) {
	total, open := NewSignal(4), NewSignal(true)
	tt := NewTester(func() {
		Errored(func(err error, _ func()) { Text("failed") }, func() {
			share := NewMemo(func() int { return 100 / total.Get() })
			Show(open, func() { Text(func() string { return strconv.Itoa(share.Get()) }) })
			Text("list")
		})
	}, 200, 200)
	total.Set(0)
	tt.Frame()
	if want := []string{"failed"}; !slices.Equal(tt.Texts(), want) {
		t.Fatalf("texts %q after the panic, want %q", tt.Texts(), want)
	}
	open.Set(false)
	tt.Frame()
	if want := []string{"list"}; !slices.Equal(tt.Texts(), want) {
		t.Errorf("texts %q with the memo's reader closed, want %q", tt.Texts(), want)
	}
}

// reset after a panic making the content makes it anew.
func TestErroredBodyReset(t *testing.T) {
	fail := true
	var reset func()
	tt := NewTester(func() {
		Errored(func(err error, r func()) {
			reset = r
			Text("failed: " + err.Error())
		}, func() {
			Text("content")
			if fail {
				panic("boom")
			}
		})
	}, 200, 200)
	if want := []string{"failed: boom"}; !slices.Equal(tt.Texts(), want) {
		t.Fatalf("texts %q, want %q", tt.Texts(), want)
	}
	fail = false
	reset()
	tt.Frame()
	if want := []string{"content"}; !slices.Equal(tt.Texts(), want) {
		t.Errorf("texts %q after reset, want %q", tt.Texts(), want)
	}
}

// The innermost boundary takes a panic; one of a fallback goes to the
// boundary around.
func TestErroredNested(t *testing.T) {
	inner := NewSignal(false)
	fallbackFails := false
	tt := NewTester(func() {
		Errored(func(err error, _ func()) { Text("outer: " + err.Error()) }, func() {
			Text("outer content")
			Errored(func(err error, _ func()) {
				if fallbackFails {
					panic("fallback " + err.Error())
				}
				Text("inner: " + err.Error())
			}, func() {
				Text(func() string {
					if inner.Get() {
						panic("bad")
					}
					return "inner content"
				})
			})
		})
	}, 200, 200)
	inner.Set(true)
	tt.Frame()
	if want := []string{"outer content", "inner: bad"}; !slices.Equal(tt.Texts(), want) {
		t.Errorf("texts %q, want %q", tt.Texts(), want)
	}
	fallbackFails = true
	inner.Set(false)
	tt2 := NewTester(func() {
		Errored(func(err error, _ func()) { Text("outer: " + err.Error()) }, func() {
			Errored(func(err error, _ func()) { panic("fallback " + err.Error()) }, func() { panic("bad") })
		})
	}, 200, 200)
	if want := []string{"outer: fallback bad"}; !slices.Equal(tt2.Texts(), want) {
		t.Errorf("texts %q, want %q", tt2.Texts(), want)
	}
}

// A panic outside any boundary goes on, and one in an event handler is
// not a boundary's.
func TestErroredLeavesOtherPanics(t *testing.T) {
	n := NewSignal(0)
	NewTester(func() {
		Text(func() string {
			if n.Get() == 1 {
				panic("unbounded")
			}
			return "x"
		})
	}, 100, 100)
	if got := panicText(func() { n.Set(1) }); got != "unbounded" {
		t.Errorf("a panic outside any boundary: %q, want it to go on", got)
	}
	tt := NewTester(func() {
		Errored(func(err error, _ func()) { Text("caught") }, func() {
			Button("go").OnClick(func() { panic("in a handler") })
		})
	}, 100, 100)
	if got := panicText(func() { tt.Click("go") }); got != "in a handler" {
		t.Errorf("a panic in a handler: %q, want it to go on", got)
	}
	if tt.HasText("caught") {
		t.Error("the boundary took a handler's panic")
	}
}

// A panic in one of 100 rows' boundaries shows that row's fallback and
// runs nothing of the others; the row shows again by itself as its value
// is fine again, making nothing anew.
func TestErroredRowsBudget(t *testing.T) {
	vals := make([]*Signal[int], 100)
	for i := range vals {
		vals[i] = NewSignal(i)
	}
	ids := make([]int, 100)
	for i := range ids {
		ids[i] = i
	}
	tt := NewTester(func() {
		Column().Children(func() {
			For(ids, func(i int) int { return i }, func(i int) {
				Errored(func(err error, reset func()) {
					Text("row failed")
				}, func() {
					Row().Children(func() {
						Text(func() string {
							if vals[i].Get() < 0 {
								panic("negative")
							}
							return "row " + strconv.Itoa(vals[i].Get())
						})
						Text("label")
					})
				})
			})
		})
	}, 400, 4000)
	before := tt.Stats()
	vals[42].Set(-1)
	tt.Frame()
	d := tt.Stats()
	if made := d.Made - before.Made; made != 1 {
		t.Errorf("the panic made %d nodes, want 1 (the fallback's text)", made)
	}
	if runs := d.Bindings - before.Bindings; runs != 2 {
		t.Errorf("the panic ran %d bindings, want 2 (the one that panicked, the boundary's)", runs)
	}
	if !tt.HasText("row failed") || tt.HasText("row -1") || !tt.HasText("row 41") || !tt.HasText("row 43") {
		t.Errorf("texts after the panic: %q", tt.Texts()[80:90])
	}
	before = tt.Stats()
	vals[42].Set(42)
	tt.Frame()
	d = tt.Stats()
	if made := d.Made - before.Made; made != 0 {
		t.Errorf("healing made %d nodes, want 0 (the row stayed behind)", made)
	}
	if !tt.HasText("row 42") || tt.HasText("row failed") {
		t.Error("the row did not show again")
	}
}
