package reactive

import (
	"slices"
	"testing"
)

// An owner that takes errors takes the panics of what it owns, deep
// inside, and the graph goes on.
func TestOnErrorCatches(t *testing.T) {
	s := NewSignal(0)
	var caught []any
	other := 0
	root(t, func() {
		boundary := NewOwner()
		boundary.OnError(func(err any) { caught = append(caught, err) })
		boundary.Run(func() {
			inner := NewOwner()
			inner.Run(func() {
				m := NewMemo(func() int {
					if s.Get() == 1 {
						panic("boom")
					}
					return s.Get()
				})
				NewEffect(func() { m.Get() })
			})
		})
		NewEffect(func() { other = s.Get() })
	})
	s.Set(1)
	s.Set(2)
	if !slices.Equal(caught, []any{"boom"}) {
		t.Errorf("caught %v, want [boom]", caught)
	}
	if other != 2 {
		t.Errorf("the effect outside the boundary saw %d, want 2", other)
	}
}

// A panic no owner takes goes on.
func TestPanicWithoutHandlerGoesOn(t *testing.T) {
	s := NewSignal(0)
	root(t, func() {
		NewEffect(func() {
			if s.Get() == 1 {
				panic("boom")
			}
		})
	})
	defer func() {
		if recover() == nil {
			t.Error("the panic did not go on")
		}
	}()
	s.Set(1)
}

// A watch applies what its computation gives, with the value before, only
// when it changes.
func TestWatch(t *testing.T) {
	s := NewSignal(1)
	var applied [][2]int
	root(t, func() {
		NewWatch(func() int { return s.Get() / 2 }, func(v, prev int) { applied = append(applied, [2]int{v, prev}) },
			func(a, b int) bool { return a == b })
	})
	s.Set(2)
	s.Set(3) // still 1
	s.Set(4)
	if want := [][2]int{{0, 0}, {1, 0}, {2, 1}}; !slices.Equal(applied, want) {
		t.Errorf("applied %v, want %v", applied, want)
	}
}

// A memo set by hand keeps the value until what it read changes.
func TestWritableMemo(t *testing.T) {
	items := NewSignal(3)
	var seen []int
	var m *Memo[int]
	root(t, func() {
		m = NewMemo(func() int { return items.Get() * 10 })
		NewEffect(func() { seen = append(seen, m.Get()) })
	})
	m.Set(7)
	if m.Get() != 7 {
		t.Errorf("memo = %d after Set(7)", m.Get())
	}
	items.Set(4)
	if m.Get() != 40 {
		t.Errorf("memo = %d after its source changed, want 40", m.Get())
	}
	if want := []int{30, 7, 40}; !slices.Equal(seen, want) {
		t.Errorf("effect saw %v, want %v", seen, want)
	}
}

// What a watch's apply makes is the watch's: it goes before apply runs
// again, stays while compute's value does not change, and goes with
// the watch.
func TestWatchOwnsWhatApplyMakes(t *testing.T) {
	s := NewSignal(0)
	other := NewSignal(0)
	var cleaned []int
	var inner []int
	var owner *Owner
	root(t, func() {
		owner = NewOwner()
		owner.Run(func() {
			NewWatch(func() int { return s.Get() / 2 }, func(v, _ int) {
				OnCleanup(func() { cleaned = append(cleaned, v) })
				NewEffect(func() { inner = append(inner, v*100+other.Get()) })
			}, func(a, b int) bool { return a == b })
		})
	})
	s.Set(1) // still 0: what apply made stays
	if len(cleaned) != 0 {
		t.Errorf("cleaned %v after an equal value", cleaned)
	}
	other.Set(1)
	s.Set(2)
	other.Set(2)
	if want := []int{0}; !slices.Equal(cleaned, want) {
		t.Errorf("cleaned %v, want %v", cleaned, want)
	}
	if want := []int{0, 1, 101, 102}; !slices.Equal(inner, want) {
		t.Errorf("inner effect ran %v, want %v", inner, want)
	}
	owner.Dispose()
	other.Set(3)
	if want := []int{0, 1}; !slices.Equal(cleaned, want) {
		t.Errorf("cleaned %v after dispose, want %v", cleaned, want)
	}
	if len(inner) != 4 {
		t.Errorf("the inner effect ran after the watch was disposed: %v", inner)
	}
}

// A write in apply runs what it wakes once apply is done, not in the
// middle of it.
func TestWatchApplyWritesAfter(t *testing.T) {
	s := NewSignal(0)
	out := NewSignal(0)
	var log []string
	root(t, func() {
		NewEffect(func() { log = append(log, "effect "+string(rune('0'+out.Get()))) })
		NewWatch(s.Get, func(v, _ int) {
			out.Set(v)
			log = append(log, "applied "+string(rune('0'+v)))
		}, nil)
	})
	log = nil
	Batch(func() { s.Set(1) })
	if want := []string{"applied 1", "effect 1"}; !slices.Equal(log, want) {
		t.Errorf("log %v, want %v", log, want)
	}
}

// Throw gives an error to the owners that take errors, and panics with it
// when none does.
func TestThrow(t *testing.T) {
	var caught []any
	var inner *Owner
	root(t, func() {
		b := NewOwner()
		b.OnError(func(err any) { caught = append(caught, err) })
		b.Run(func() { inner = NewOwner() })
	})
	inner.Throw("boom")
	if !slices.Equal(caught, []any{"boom"}) {
		t.Errorf("caught %v", caught)
	}
	defer func() {
		if r := recover(); r != "lost" {
			t.Errorf("recovered %v, want lost", r)
		}
	}()
	NewRoot().Throw("lost")
}

// Static tells a watch or effect whose run read nothing tracked, which
// nothing will run again, from one that follows a signal.
func TestStatic(t *testing.T) {
	s := NewSignal(1)
	plain := false
	w := NewWatch(func() int {
		if !plain {
			return 0
		}
		return s.Get()
	}, func(int, int) {}, nil)
	if !w.Static() {
		t.Error("a watch that read nothing is not Static")
	}
	w2 := NewWatch(s.Get, func(int, int) {}, nil)
	if w2.Static() {
		t.Error("a watch reading a signal is Static")
	}
	e := NewEffect(func() { Untrack(s.Get) })
	if !e.Static() {
		t.Error("an effect that read only untracked is not Static")
	}
	e2 := NewEffect(func() { s.Get() })
	if e2.Static() {
		t.Error("an effect reading a signal is Static")
	}
	a := NewAsync[int]()
	e3 := NewEffect(func() { a.Get() })
	if e3.Static() {
		t.Error("an effect waiting for an Async is Static")
	}
	w.Dispose()
	w2.Dispose()
	e.Dispose()
	e2.Dispose()
	e3.Dispose()
}
