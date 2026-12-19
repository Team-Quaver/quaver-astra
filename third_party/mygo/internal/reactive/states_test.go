package reactive

import (
	"errors"
	"slices"
	"testing"
)

// depsOf counts the sources n read.
func depsOf(n *node) int {
	c := 0
	for l := n.deps; l != nil; l = l.nextDep {
		c++
	}
	return c
}

// An Async that failed holds its error only while it lasts: as its owner
// goes, the graph keeps nothing of it.
func TestAsyncGoneLeavesNoError(t *testing.T) {
	o := NewOwner()
	var a *Async[int]
	o.Run(func() { a = NewAsync[int]() })
	a.Reject(errors.New("boom"))
	if rt.errs[&a.n] == nil {
		t.Fatal("the failed Async holds no error")
	}
	o.Dispose()
	if _, ok := rt.errs[&a.n]; ok {
		t.Error("the graph keeps the error of an Async that went")
	}
	a.Reject(errors.New("late"))
	if _, ok := rt.errs[&a.n]; ok {
		t.Error("a result landing after the Async went keeps its error")
	}
}

// A memo that panics as it is first read still has what read it follow
// it: as the memo runs through again, the reader runs again, and its
// boundary hears that it recovered.
func TestMemoPanicOnFirstReadSubscribes(t *testing.T) {
	a := NewSignal(1)
	var b boundary
	var seen []int
	o := NewOwner()
	t.Cleanup(o.Dispose)
	b.set(o)
	o.Run(func() {
		m := NewMemo(func() int {
			if a.Get() == 1 {
				panic("one")
			}
			return a.Get() * 10
		})
		NewEffect(func() { seen = append(seen, m.Get()) })
	})
	if len(b.fails) != 1 {
		t.Fatalf("%d failures, want 1", len(b.fails))
	}
	a.Set(2)
	if want := []int{20}; !slices.Equal(seen, want) || b.recovers != 1 {
		t.Errorf("seen %v, recovers %d; want %v and 1", seen, b.recovers, want)
	}
}

// A computation that failed and then reads a value not ready waits: its
// failure is over (Recover), and its loading boundary waits for it.
func TestFailedThenNotReady(t *testing.T) {
	a1, a2 := NewAsync[int](), NewAsync[int]()
	a1.Reject(errors.New("boom"))
	sel := NewSignal(1)
	var eb, lb boundary
	o := NewOwner()
	t.Cleanup(o.Dispose)
	eb.set(o)
	o.Run(func() {
		load := NewOwner()
		load.SetBoundary(Boundary{Wait: func(Node) { lb.waits++ }, Ready: func(Node) { lb.readies++ }})
		load.Run(func() {
			NewEffect(func() {
				if sel.Get() == 1 {
					a1.Get()
				} else {
					a2.Get()
				}
			})
		})
	})
	if len(eb.fails) != 1 || eb.recovers != 0 {
		t.Fatalf("fails %d, recovers %d; want 1 and 0", len(eb.fails), eb.recovers)
	}
	// Failed into the error boundary outside it, the loading boundary
	// waits for it already.
	if lb.waits != 1 || lb.readies != 0 {
		t.Fatalf("waits %d, readies %d after the failure; want 1 and 0", lb.waits, lb.readies)
	}
	sel.Set(2)
	if eb.recovers != 1 || lb.waits != 1 || lb.readies != 0 {
		t.Errorf("recovers %d, waits %d, readies %d; want 1, 1, 0", eb.recovers, lb.waits, lb.readies)
	}
	a2.Resolve(1)
	if lb.readies != 1 || eb.recovers != 1 {
		t.Errorf("once it landed: readies %d, recovers %d; want 1 and 1", lb.readies, eb.recovers)
	}
}

// A failure that leaves a loading boundary for an error boundary outside
// it keeps the loading boundary waiting: nothing of its content shows.
// One taken by an error boundary inside it is an answer.
func TestFailOutsideLoadingKeepsItWaiting(t *testing.T) {
	for _, loadingOutside := range []bool{false, true} {
		a := NewAsync[int]()
		fails, waits, readies := 0, 0, 0
		errs := Boundary{Fail: func(Node, any) { fails++ }}
		load := Boundary{Wait: func(Node) { waits++ }, Ready: func(Node) { readies++ }}
		outer, inner := errs, load
		if loadingOutside {
			outer, inner = load, errs
		}
		o := NewOwner()
		o.SetBoundary(outer)
		o.Run(func() {
			in := NewOwner()
			in.SetBoundary(inner)
			in.Run(func() { NewEffect(func() { a.Get() }) })
		})
		a.Reject(errors.New("boom"))
		want := 0
		if loadingOutside {
			want = 1
		}
		if fails != 1 || waits != 1 || readies != want {
			t.Errorf("loading outside %v: fails %d, waits %d, readies %d; want 1, 1, %d", loadingOutside, fails, waits, readies, want)
		}
		a.Resolve(1)
		if readies != 1 {
			t.Errorf("loading outside %v: readies %d once a value landed, want 1", loadingOutside, readies)
		}
		o.Dispose()
	}
}

// Retry asks each failed source again once, however many of the nodes
// retried read it and through however many memos, and runs each node
// once: a source asking again is not ready, so they wait.
func TestRetryDiamondAsksOnce(t *testing.T) {
	a := NewAsync[int]()
	asked := 0
	a.OnRetry(func() { asked++; a.Retrying() })
	var b boundary
	runs := 0
	o := NewOwner()
	t.Cleanup(o.Dispose)
	b.set(o)
	o.Run(func() {
		l := NewMemo(func() int { return a.Get() + 1 })
		r := NewMemo(func() int { return a.Get() + 2 })
		m := NewMemo(func() int { return l.Get() + r.Get() })
		NewEffect(func() { runs++; m.Get() })
		NewEffect(func() { runs++; m.Get() })
	})
	a.Reject(errors.New("boom"))
	if len(b.failed) != 2 {
		t.Fatalf("%d failures, want 2", len(b.failed))
	}
	runs = 0
	Retry(b.failed...)
	if asked != 1 {
		t.Errorf("the Async asked again %d times, want 1", asked)
	}
	if runs != 2 || len(b.fails) != 2 || b.recovers != 2 {
		t.Errorf("runs %d, fails %d, recovers %d; want 2, 2 (no new failure), 2", runs, len(b.fails), b.recovers)
	}
	a.Resolve(1)
	if runs != 4 {
		t.Errorf("runs %d once it landed, want 4", runs)
	}
}

// A run that stops short depends only on what it read up to there: links
// do not pile up as the order of reads changes, and a write to what it
// no longer reads computes nothing.
func TestStoppedRunDropsStaleDeps(t *testing.T) {
	a := NewAsync[int]()
	flip := NewSignal(false)
	x, y, z := NewSignal(0), NewSignal(0), NewSignal(0)
	var m *Memo[int]
	root(t, func() {
		m = NewMemo(func() int {
			if flip.Get() {
				y.Get()
				x.Get()
			} else {
				x.Get()
				y.Get()
				z.Get()
			}
			return a.Get()
		})
		NewEffect(func() { m.Get() })
	})
	for range 11 {
		flip.Set(!flip.Peek())
	}
	// flip, y, x and a.
	if n := depsOf(&m.n); n != 4 {
		t.Errorf("the memo has %d links after its reads changed order, want 4", n)
	}
	if n := subscribers(&z.n); n != 0 {
		t.Errorf("z, no longer read, has %d subscribers", n)
	}
	before := rt.stats.Memos
	z.Set(1)
	m.Peek()
	if rt.stats.Memos != before {
		t.Error("a write to a signal the memo no longer reads computed it")
	}
}

// Retry asks again only what the last run read: not an Async of a branch
// no longer taken.
func TestRetryOnlyWhatWasRead(t *testing.T) {
	a1, a2 := NewAsync[int](), NewAsync[int]()
	asked := map[string]int{}
	a1.OnRetry(func() { asked["a1"]++ })
	a2.OnRetry(func() { asked["a2"]++ })
	sel := NewSignal(1)
	var b boundary
	o := NewOwner()
	t.Cleanup(o.Dispose)
	b.set(o)
	o.Run(func() {
		NewEffect(func() {
			if sel.Get() == 1 {
				a1.Get()
			}
			a2.Get()
		})
	})
	a1.Reject(errors.New("1"))
	a2.Reject(errors.New("2"))
	sel.Set(2)
	a1.Reject(errors.New("1 again"))
	Retry(b.failed[len(b.failed)-1])
	if asked["a1"] != 0 || asked["a2"] != 1 {
		t.Errorf("asked %v, want a2 alone, once", asked)
	}
}

// IsPending follows the sources of the memos it read: when a memo reads
// another Async without its value changing, what asked learns of the new
// one's pending value.
func TestIsPendingFollowsDependencySwitch(t *testing.T) {
	a, b := NewAsync[int](), NewAsync[int]()
	a.Resolve(1)
	b.Resolve(1)
	sel := NewSignal(false)
	m := NewMemo(func() int {
		if sel.Get() {
			return b.Get() * 0
		}
		return a.Get() * 0
	})
	var seen []bool
	root(t, func() {
		NewEffect(func() { seen = append(seen, IsPending(func() { m.Get() })) })
	})
	sel.Set(true)
	b.SetPending(true)
	if len(seen) == 0 || !seen[len(seen)-1] {
		t.Errorf("seen %v, want it to end pending", seen)
	}
}

// A watch whose compute fails and then runs through with the value apply
// last ran with keeps what apply made: apply does not run again.
func TestWatchRecoveryKeepsApply(t *testing.T) {
	n := NewSignal(1)
	var b boundary
	applies := 0
	o := NewOwner()
	t.Cleanup(o.Dispose)
	b.set(o)
	o.Run(func() {
		NewWatch(func() bool {
			if n.Get() < 0 {
				panic("negative")
			}
			return n.Get() > 0
		}, func(bool, bool) { applies++ }, func(a, b bool) bool { return a == b })
	})
	n.Set(-1)
	n.Set(2)
	if applies != 1 || b.recovers != 1 {
		t.Errorf("applies %d, recovers %d; want 1 and 1", applies, b.recovers)
	}
}

// An apply that panics runs again with the value it last ran through
// with as prev, as it never ran through with the one that failed.
func TestWatchApplyPanicRetriesWithPrev(t *testing.T) {
	n := NewSignal(1)
	bad := true
	var b boundary
	var prevs [][2]int
	o := NewOwner()
	t.Cleanup(o.Dispose)
	b.set(o)
	o.Run(func() {
		NewWatch(n.Get, func(v, prev int) {
			prevs = append(prevs, [2]int{v, prev})
			if v == 2 && bad {
				panic("two")
			}
		}, func(a, b int) bool { return a == b })
	})
	n.Set(2)
	bad = false
	b.failed[0].Retry()
	if want := [][2]int{{1, 0}, {2, 1}, {2, 1}}; !slices.Equal(prevs, want) {
		t.Errorf("apply ran with %v, want %v", prevs, want)
	}
}

// Memo.Set gives a memo whose computation panics its value, the panic
// stopping there.
func TestMemoSetAfterPanic(t *testing.T) {
	m := NewMemo(func() int { panic("boom") })
	m.Set(5)
	if v := m.Peek(); v != 5 {
		t.Errorf("Peek %d, want 5", v)
	}
}

// failures counts what fails under a new owner with an error boundary,
// which fn makes its content in.
func failures(fn func()) map[Node]bool {
	failed := map[Node]bool{}
	b := NewOwner()
	b.SetBoundary(Boundary{
		Fail:    func(n Node, _ any) { failed[n] = true },
		Recover: func(n Node) { delete(failed, n) },
	})
	b.Run(fn)
	return failed
}

// A memo that failed in its turn and that no effect reads any more, itself
// or through other memos, fails no more: nothing would compute it again.
func TestFailedMemoNoLongerRead(t *testing.T) {
	for _, through := range []bool{false, true} {
		div, on := NewSignal(1), NewSignal(true)
		var failed map[Node]bool
		root(t, func() {
			failed = failures(func() {
				m := NewMemo(func() int { return 100 / div.Get() })
				read := m
				if through {
					read = NewMemo(func() int { return m.Get() + 1 })
				}
				NewEffect(func() {
					if on.Get() {
						read.Get()
					}
				})
			})
		})
		div.Set(0)
		if len(failed) == 0 {
			t.Fatalf("through a memo %v: the boundary heard of no failure", through)
		}
		on.Set(false)
		if len(failed) != 0 {
			t.Errorf("through a memo %v: the boundary still has a failure of a memo nothing reads", through)
		}
		on.Set(true)
		if len(failed) == 0 {
			t.Errorf("through a memo %v: the effect reads the memo that panics again, untold", through)
		}
		div.Set(1)
		if len(failed) != 0 {
			t.Errorf("through a memo %v: the boundary still has a failure after all ran through", through)
		}
	}
}

// A memo read only by a memo that no effect reads fails nothing as what it
// read changes: it panics in what reads them.
func TestMemoReadByUnreadMemo(t *testing.T) {
	div := NewSignal(1)
	var m *Memo[int]
	root(t, func() {
		inner := NewMemo(func() int { return 100 / div.Get() })
		m = NewMemo(func() int { return inner.Get() + 1 })
	})
	m.Peek()
	div.Set(0) // with no boundary, a failure would go on as a panic
	func() {
		defer func() {
			if recover() == nil {
				t.Error("reading the memo did not panic")
			}
		}()
		m.Peek()
	}()
	div.Set(2)
	if got := m.Peek(); got != 51 {
		t.Errorf("Peek %d, want 51", got)
	}
}

// An effect that failed reading a memo runs again as the memo computes
// without panicking, though its value is the one before it panicked, and
// though the panic came through memos that did not run.
func TestFailedReaderOfUnchangedMemo(t *testing.T) {
	for through := range 3 {
		a, b := NewSignal(1), NewSignal(0)
		var failed map[Node]bool
		got := -1
		root(t, func() {
			failed = failures(func() {
				m := NewMemo(func() int { return 4 / a.Get() / 4 })
				for range through {
					from := m
					m = NewMemo(func() int { return from.Get() })
				}
				NewEffect(func() { got = b.Get() + m.Get() })
			})
		})
		// Both at once: the effect runs first, and reads the memo.
		Batch(func() { b.Set(10); a.Set(0) })
		if len(failed) == 0 {
			t.Fatalf("through %d memos: the boundary heard of no failure", through)
		}
		a.Set(1)
		if len(failed) != 0 || got != 11 {
			t.Errorf("through %d memos: %d failures left, the effect saw %d, want none and 11", through, len(failed), got)
		}
	}
}

// Memo.Set ends the failure of a memo that panicked, and runs what failed
// reading it, though the value is the one before.
func TestMemoSetEndsFailure(t *testing.T) {
	a, b := NewSignal(1), NewSignal(0)
	var failed map[Node]bool
	var m *Memo[int]
	got := -1
	root(t, func() {
		failed = failures(func() {
			m = NewMemo(func() int { return 1 / a.Get() })
			NewEffect(func() { got = b.Get() + m.Get() })
		})
	})
	a.Set(0)  // the memo fails in its turn
	b.Set(10) // and the effect reading it
	if len(failed) != 2 {
		t.Fatalf("%d failures, want the memo's and the effect's", len(failed))
	}
	m.Set(1)
	if len(failed) != 0 || got != 11 {
		t.Errorf("%d failures left, the effect saw %d, want none and 11", len(failed), got)
	}
}

// Writes of a Set in an owned scope are reported, those that change
// nothing too.
func TestSetWritesReported(t *testing.T) {
	reports := 0
	WriteInOwnedScope = func() { reports++ }
	defer func() { WriteInOwnedScope = nil }()
	s := NewSet(1)
	root(t, func() {
		s.Add(1)
		s.Add(2)
		s.Clear()
		s.Replace()
	})
	if reports != 4 {
		t.Errorf("%d writes reported, want 4", reports)
	}
}

// A failure under an error boundary that is going goes with it.
func TestFailureUnderGoingBoundaryDropped(t *testing.T) {
	a := NewSignal(0)
	var b boundary
	o := NewOwner()
	b.set(o)
	o.Run(func() {
		inner := NewRoot()
		inner.Run(func() {
			NewEffect(func() {
				if a.Get() == 1 {
					panic("late")
				}
			})
		})
		// Cleanups run last made first: the write, then the row going.
		OnCleanup(inner.Dispose)
		OnCleanup(func() { a.Set(1) })
	})
	func() {
		defer func() {
			if r := recover(); r != nil {
				t.Errorf("the failure went on: %v", r)
			}
		}()
		o.Dispose()
	}()
	if len(b.fails) != 0 {
		t.Errorf("a boundary that went was told of %v", b.fails)
	}
}
