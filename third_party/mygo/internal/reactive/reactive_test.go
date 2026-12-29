package reactive

import (
	"slices"
	"strings"
	"testing"
)

// root runs fn under a new root owner, and disposes it when the test ends.
func root(t testing.TB, fn func()) *Owner {
	o := NewOwner()
	t.Cleanup(o.Dispose)
	o.Run(fn)
	return o
}

func TestEffectRunsOnChange(t *testing.T) {
	s := NewSignal(1)
	var seen []int
	root(t, func() { NewEffect(func() { seen = append(seen, s.Get()) }) })
	s.Set(2)
	s.Set(2) // equal: wakes nothing
	s.Set(3)
	if want := []int{1, 2, 3}; !slices.Equal(seen, want) {
		t.Errorf("effect saw %v, want %v", seen, want)
	}
}

// A diamond runs its effect once per write, and the effect never sees one
// side updated and the other not.
func TestDiamondIsGlitchFree(t *testing.T) {
	a := NewSignal(1)
	var bRuns, cRuns int
	var seen []string
	root(t, func() {
		b := NewMemo(func() int { bRuns++; return a.Get() * 2 })
		c := NewMemo(func() int { cRuns++; return a.Get() * 3 })
		NewEffect(func() { seen = append(seen, strings.Repeat("x", b.Get()+c.Get())) })
	})
	a.Set(2)
	if len(seen) != 2 || len(seen[1]) != 10 {
		t.Errorf("effect saw %d runs, last %d, want 2 runs, last 10", len(seen), len(seen[len(seen)-1]))
	}
	if bRuns != 2 || cRuns != 2 {
		t.Errorf("memos computed %d and %d times, want 2 each", bRuns, cRuns)
	}
}

// A memo whose value does not change stops what reads it from running.
func TestMemoCutsOff(t *testing.T) {
	n := NewSignal(1)
	runs := 0
	root(t, func() {
		odd := NewMemo(func() bool { return n.Get()%2 == 1 })
		NewEffect(func() { odd.Get(); runs++ })
	})
	n.Set(3)
	n.Set(5)
	if runs != 1 {
		t.Errorf("effect ran %d times, want 1", runs)
	}
	n.Set(4)
	if runs != 2 {
		t.Errorf("effect ran %d times after the memo changed, want 2", runs)
	}
}

func TestMemoIsLazy(t *testing.T) {
	n := NewSignal(1)
	computed := 0
	m := NewMemo(func() int { computed++; return n.Get() + 1 })
	if computed != 0 {
		t.Fatalf("memo computed before it was read")
	}
	n.Set(2)
	n.Set(3)
	if got := m.Get(); got != 4 || computed != 1 {
		t.Errorf("memo = %d after %d computations, want 4 after 1", got, computed)
	}
	m.Get()
	if computed != 1 {
		t.Errorf("memo computed again with nothing changed")
	}
}

// An effect follows what it reads in its last run only.
func TestDynamicDependencies(t *testing.T) {
	useA := NewSignal(true)
	a, b := NewSignal(0), NewSignal(0)
	runs := 0
	root(t, func() {
		NewEffect(func() {
			runs++
			if useA.Get() {
				a.Get()
			} else {
				b.Get()
			}
		})
	})
	useA.Set(false)
	runs = 0
	a.Set(1)
	if runs != 0 {
		t.Errorf("effect ran for a signal it no longer reads")
	}
	b.Set(1)
	if runs != 1 {
		t.Errorf("effect ran %d times for the signal it reads, want 1", runs)
	}
}

func TestBatch(t *testing.T) {
	a, b := NewSignal(0), NewSignal(0)
	runs := 0
	root(t, func() { NewEffect(func() { a.Get(); b.Get(); runs++ }) })
	Batch(func() {
		a.Set(1)
		b.Set(1)
		a.Set(2)
	})
	if runs != 2 {
		t.Errorf("effect ran %d times, want 2 (once made, once for the batch)", runs)
	}
}

func TestDisposeStopsAndCleansUp(t *testing.T) {
	s := NewSignal(0)
	var log []string
	o := NewOwner()
	o.Run(func() {
		OnCleanup(func() { log = append(log, "first") })
		NewEffect(func() {
			s.Get()
			OnCleanup(func() { log = append(log, "effect") })
		})
		OnCleanup(func() { log = append(log, "second") })
	})
	s.Set(1) // the effect's cleanup runs before it runs again
	o.Dispose()
	s.Set(2)
	if want := []string{"effect", "effect", "second", "first"}; !slices.Equal(log, want) {
		t.Errorf("cleanups ran as %v, want %v", log, want)
	}
	if s.n.subs != nil {
		t.Errorf("a disposed effect is still subscribed")
	}
}

// What an effect made goes before it runs again, as a Show's branch goes
// when its condition changes, and does not run for the change that made
// its parent dispose of it.
func TestOwnerRunsBeforeWhatItOwns(t *testing.T) {
	show := NewSignal(true)
	var inner []bool
	root(t, func() {
		NewEffect(func() {
			if show.Get() {
				NewEffect(func() { inner = append(inner, show.Get()) })
			}
		})
	})
	show.Set(false)
	if want := []bool{true}; !slices.Equal(inner, want) {
		t.Errorf("inner effect saw %v, want %v: it ran after its parent disposed of it", inner, want)
	}
}

// An effect's write wakes other effects in the same flush.
func TestEffectWritesCascade(t *testing.T) {
	a, b := NewSignal(0), NewSignal(0)
	var seen []int
	root(t, func() {
		NewEffect(func() { b.Set(a.Get() * 10) })
		NewEffect(func() { seen = append(seen, b.Get()) })
	})
	a.Set(1)
	if want := []int{0, 10}; !slices.Equal(seen, want) {
		t.Errorf("effect saw %v, want %v", seen, want)
	}
}

func TestEffectsThatWakeEachOtherPanic(t *testing.T) {
	s := NewSignal(0)
	defer func() {
		if recover() == nil {
			t.Errorf("no panic")
		}
	}()
	root(t, func() { NewEffect(func() { s.Set(s.Get() + 1) }) })
	s.Set(100)
}

func TestUntrackedReadIsReported(t *testing.T) {
	s := NewSignal(0)
	reports := 0
	UntrackedRead = func() { reports++ }
	defer func() { UntrackedRead = nil }()
	root(t, func() {
		s.Get()  // a component's body: reported
		s.Peek() // meant
		Untrack(func() int { return s.Get() })
		NewEffect(func() { s.Get() }) // tracked
	})
	s.Get() // no owner: an event handler
	if reports != 1 {
		t.Errorf("%d untracked reads reported, want 1", reports)
	}
}

func TestBindWritesOnlyChanges(t *testing.T) {
	n := NewSignal(1)
	var writes []bool
	root(t, func() {
		Bind(func() bool { return n.Get() > 2 }, func(v bool) { writes = append(writes, v) })
	})
	n.Set(2)
	n.Set(3)
	n.Set(4)
	if want := []bool{false, true}; !slices.Equal(writes, want) {
		t.Errorf("binding wrote %v, want %v", writes, want)
	}
}

// A steady graph reuses its links: a write allocates nothing.
func TestSteadyWritesAllocateNothing(t *testing.T) {
	a := NewSignal(0)
	root(t, func() {
		b := NewMemo(func() int { return a.Get() + 1 })
		NewEffect(func() { a.Get(); b.Get() })
	})
	links := ReadStats().Links
	i := 0
	allocs := testing.AllocsPerRun(100, func() { i++; a.Set(i) })
	if allocs != 0 {
		t.Errorf("a write allocated %v times, want 0", allocs)
	}
	if n := ReadStats().Links - links; n != 0 {
		t.Errorf("writes made %d links, want 0", n)
	}
}

// Reading a source again after a memo computed in between makes no second
// link.
func TestRereadMakesNoLink(t *testing.T) {
	a, b := NewSignal(0), NewSignal(0)
	root(t, func() {
		m := NewMemo(func() int { return b.Get() })
		NewEffect(func() { a.Get(); m.Get(); a.Get() })
	})
	if n := linksOf(&a.n); n != 1 {
		t.Errorf("a has %d subscribers, want 1", n)
	}
}

func linksOf(n *sourceNode) int {
	c := 0
	for l := n.subs; l != nil; l = l.nextSub {
		c++
	}
	return c
}

func TestSelectorWakesTwo(t *testing.T) {
	selected := NewSignal(0)
	runs := make([]int, 10)
	marks := make([]bool, 10)
	var sel *Selector[int]
	o := root(t, func() {
		sel = NewSelector[int](selected)
		for i := range marks {
			NewEffect(func() { runs[i]++; marks[i] = sel.Is(i) })
		}
	})
	selected.Set(3)
	selected.Set(7)
	for i, r := range runs {
		want := 1
		if i == 0 || i == 3 || i == 7 {
			want = 2
		}
		if i == 3 {
			want = 3
		}
		if r != want {
			t.Errorf("row %d ran %d times, want %d", i, r, want)
		}
	}
	if !marks[7] || marks[3] || marks[0] {
		t.Errorf("marks %v, want only 7", marks)
	}
	o.Dispose()
	if len(sel.entries) != 0 {
		t.Errorf("%d entries left after the rows went", len(sel.entries))
	}
}
