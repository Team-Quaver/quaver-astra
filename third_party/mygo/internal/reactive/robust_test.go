package reactive

import (
	"slices"
	"testing"
)

// subscribers counts the readers of n.
func subscribers(n *sourceNode) int {
	c := 0
	for l := n.subs; l != nil; l = l.nextSub {
		c++
	}
	return c
}

// An effect that panics loses no update of the others its flush runs.
func TestPanickingEffectLosesNoUpdate(t *testing.T) {
	s := NewSignal(0)
	got := 0
	root(t, func() {
		NewEffect(func() {
			if s.Get() == 1 {
				panic("boom")
			}
		})
		NewEffect(func() { got = s.Get() })
	})
	func() {
		defer func() { recover() }()
		s.Set(1)
	}()
	s.Set(2)
	if got != 2 {
		t.Errorf("the second effect saw %d, want 2", got)
	}
}

// A memo whose computation panics computes again when read again, with
// what it read before still followed.
func TestPanickingMemoRetries(t *testing.T) {
	a := NewSignal(0)
	m := NewMemo(func() int {
		if a.Get() == 1 {
			panic("boom")
		}
		return a.Get() * 10
	})
	m.Get()
	func() {
		defer func() { recover() }()
		a.Set(1)
		m.Get()
	}()
	a.Set(2)
	if got := m.Get(); got != 20 {
		t.Errorf("memo = %d after its computation panicked and a changed, want 20", got)
	}
}

// A disposed memo neither computes again nor follows its sources, even
// read by an effect outside its owner.
func TestDisposedMemoStaysDisposed(t *testing.T) {
	a := NewSignal(0)
	branch := NewRoot()
	var m *Memo[int]
	computes := 0
	branch.Run(func() { m = NewMemo(func() int { computes++; return a.Get() }) })
	root(t, func() {
		NewEffect(func() {
			if a.Get() == 1 {
				branch.Dispose()
			}
		})
		inner := NewOwner()
		inner.Run(func() { NewEffect(func() { m.Get() }) })
	})
	computes = 0
	a.Set(1)
	if computes != 0 {
		t.Errorf("a disposed memo computed %d times", computes)
	}
	for l := a.n.subs; l != nil; l = l.nextSub {
		if l.obs == &m.n {
			t.Error("a disposed memo still follows its source")
		}
	}
}

// An effect disposed while it runs keeps none of what it read after.
func TestEffectDisposingItselfLeaksNothing(t *testing.T) {
	a, b := NewSignal(0), NewSignal(0)
	o := NewOwner()
	o.Run(func() {
		NewEffect(func() {
			if a.Get() == 1 {
				o.Dispose()
				b.Get()
			}
		})
	})
	a.Set(1)
	if n := subscribers(&b.n); n != 0 {
		t.Errorf("b has %d readers after its only one went", n)
	}
	if n := subscribers(&a.n); n != 0 {
		t.Errorf("a has %d readers after its only one went", n)
	}
}

// A memo that writes a signal an effect reading the memo reads is no
// cycle: the write waits for the computations to end.
func TestMemoWritingIsNoCycle(t *testing.T) {
	a, side := NewSignal(0), NewSignal(0)
	var seen []int
	root(t, func() {
		m := NewMemo(func() int { v := a.Get(); side.Set(v); return v * 2 })
		NewEffect(func() { seen = append(seen, side.Get()+m.Get()) })
	})
	a.Set(1)
	if last := seen[len(seen)-1]; last != 3 {
		t.Errorf("effect saw %v, want it to end at 3", seen)
	}
}

// What reads a source and a selector's answer of it sees them agree, and
// runs once.
func TestSelectorDoesNotTear(t *testing.T) {
	src := NewSignal(0)
	var seen [][2]any
	root(t, func() {
		var s *Selector[int]
		inner := NewOwner()
		inner.Run(func() { s = NewSelector[int](src) })
		Bind(func() [2]any { return [2]any{src.Get(), s.Is(1)} }, func(v [2]any) { seen = append(seen, v) })
	})
	seen = nil
	src.Set(1)
	if !slices.Equal(seen, [][2]any{{1, true}}) {
		t.Errorf("wrote %v, want [[1 true]] once", seen)
	}
}

// A selector's reader running again for another reason allocates
// nothing: its entry stays.
func TestSelectorRerunAllocatesNothing(t *testing.T) {
	src, other := NewSignal(0), NewSignal(0)
	root(t, func() {
		s := NewSelector[int](src)
		Bind(func() bool { other.Get(); return s.Is(5) }, func(bool) {})
	})
	i := 0
	if n := testing.AllocsPerRun(100, func() { i++; other.Set(i) }); n != 0 {
		t.Errorf("a rerun allocated %v times", n)
	}
}

// An owner of things that go on their own keeps no more of them than it
// has live.
func TestOwnerDropsWhatWent(t *testing.T) {
	s := NewSignal(0)
	o := root(t, func() {})
	o.Run(func() {
		for range 1000 {
			c := NewOwner()
			c.Run(func() { Bind(s.Get, func(int) {}) })
			c.Dispose()
			e := NewEffect(func() { s.Get() })
			e.Dispose()
		}
	})
	if n := len(o.owned); n > 64 {
		t.Errorf("the owner holds %d things after 2,000 went", n)
	}
	if n := subscribers(&s.n); n != 0 {
		t.Errorf("s has %d readers after they all went", n)
	}
}

// What is made with a disposed owner is disposed: it does not run.
func TestDisposedOwnerMakesNothingLive(t *testing.T) {
	a := NewSignal(0)
	o := NewOwner()
	o.Dispose()
	runs := 0
	o.Run(func() { NewEffect(func() { a.Get(); runs++ }) })
	a.Set(1)
	if runs != 0 {
		t.Errorf("an effect made with a disposed owner ran %d times", runs)
	}
}

// A memo whose value does not change runs none of its readers, and
// checks them in no time: the change stops at it.
func TestUnchangedMemoStopsTheChange(t *testing.T) {
	theme := NewSignal(0)
	runs := 0
	root(t, func() {
		dark := NewMemo(func() bool { return theme.Get() > 5 })
		for range 1000 {
			Bind(func() bool { runs++; return dark.Get() }, func(bool) {})
		}
	})
	runs = 0
	before := ReadStats()
	theme.Set(1)
	if runs != 0 {
		t.Errorf("%d readers ran for a memo that did not change", runs)
	}
	if d := ReadStats().Effects - before.Effects; d != 0 {
		t.Errorf("%d effects ran", d)
	}
	theme.Set(10)
	if runs != 1000 {
		t.Errorf("%d readers ran for a memo that changed, want 1000", runs)
	}
}

// A memo read by an effect at a shallower depth than the memo's readers,
// computed by that read, still tells them it changed.
func TestMemoPulledEarlyStillNotifies(t *testing.T) {
	a := NewSignal(0)
	var deep int
	root(t, func() {
		var m *Memo[int]
		inner := NewOwner()
		inner.Run(func() {
			m = NewMemo(func() int { return a.Get() * 2 })
			deeper := NewOwner()
			deeper.Run(func() { NewEffect(func() { deep = m.Get() }) })
		})
		NewEffect(func() { a.Get(); m.Get() })
	})
	a.Set(3)
	if deep != 6 {
		t.Errorf("the deeper reader saw %d, want 6", deep)
	}
}
