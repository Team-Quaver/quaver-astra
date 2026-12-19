//go:build !mygo_noinspector

package reactive

import "testing"

// disposedReports counts what DisposedRead and DisposedDepended report
// during a test.
type disposedReports struct {
	gets, peeks int
	depended    []Node
}

func watchDisposed(t *testing.T) *disposedReports {
	r := &disposedReports{}
	DisposedRead = func(_ Node, peek bool) {
		if peek {
			r.peeks++
		} else {
			r.gets++
		}
	}
	DisposedDepended = func(_, dep Node) { r.depended = append(r.depended, dep) }
	t.Cleanup(func() {
		DisposedRead, DisposedDepended = nil, nil
		gone.memos = nil
	})
	return r
}

// A memo goes with its owner while an effect elsewhere depends on it,
// having read it last before it went: the dependent is reported, once,
// though no read of the disposed memo happens.
func TestDisposedMemoDependent(t *testing.T) {
	r := watchDisposed(t)
	src := NewSignal(1)
	a := NewRoot()
	var m *Memo[int]
	a.Run(func() { m = NewMemo(func() int { return src.Get() * 10 }) })
	b := NewRoot()
	got := 0
	b.Run(func() { NewEffect(func() { got = m.Get() }) })
	a.Dispose()
	if len(r.depended) != 1 || IsMemo(r.depended[0]) {
		t.Fatalf("the effect left depending on the memo is reported %d times", len(r.depended))
	}
	src.Set(2)
	if got != 10 || r.gets != 0 {
		t.Fatalf("the effect saw %d, and %d reads were reported: not the silent case", got, r.gets)
	}
	b.Dispose()
	if len(r.depended) != 1 {
		t.Errorf("reported again: %d", len(r.depended))
	}
}

// A tracked Get of a disposed memo and a Peek of it are each reported, as
// what they are.
func TestDisposedMemoReads(t *testing.T) {
	r := watchDisposed(t)
	a, b := NewRoot(), NewRoot()
	other := NewSignal(0)
	var m *Memo[int]
	a.Run(func() { m = NewMemo(func() int { return 1 }) })
	a.Dispose()
	b.Run(func() { NewEffect(func() { other.Get(); m.Get() }) })
	if r.gets != 1 || r.peeks != 0 {
		t.Fatalf("a tracked Get: %d gets, %d peeks reported", r.gets, r.peeks)
	}
	other.Set(1)
	if r.gets != 2 {
		t.Fatalf("the Get again: %d gets reported", r.gets)
	}
	m.Peek()
	if r.peeks != 1 || r.gets != 2 {
		t.Fatalf("a Peek: %d gets, %d peeks reported", r.gets, r.peeks)
	}
	b.Dispose()
}

// A teardown that takes a memo and its readers reports nothing: in one
// Dispose, though the memo, made last, goes before its reader; in one
// batch of two disposals; and in one flush. Taking them apart does.
func TestDisposedMemoJointTeardownQuiet(t *testing.T) {
	r := watchDisposed(t)
	src := NewSignal(1)
	// The reader is made first, and reads the memo made after it.
	o := NewRoot()
	var m *Memo[int]
	bump := NewSignal(0)
	o.Run(func() {
		NewEffect(func() {
			if bump.Get() > 0 {
				m.Get()
			}
		})
		m = NewMemo(func() int { return src.Get() })
	})
	bump.Set(1)
	o.Dispose()
	pair := func() (*Owner, *Owner) {
		a, b := NewRoot(), NewRoot()
		var m *Memo[int]
		a.Run(func() { m = NewMemo(func() int { return src.Get() }) })
		b.Run(func() { NewEffect(func() { m.Get() }) })
		return a, b
	}
	a, b := pair()
	Batch(func() { a.Dispose(); b.Dispose() })
	// In a flush: effects of one signal dispose both.
	a, b = pair()
	gone2 := NewSignal(false)
	NewEffect(func() {
		if gone2.Get() {
			a.Dispose()
		}
	})
	NewEffect(func() {
		if gone2.Get() {
			b.Dispose()
		}
	})
	gone2.Set(true)
	if len(r.depended) != 0 || r.gets+r.peeks != 0 {
		t.Fatalf("a joint teardown is reported: %d dependents, %d reads", len(r.depended), r.gets+r.peeks)
	}
	a, b = pair()
	a.Dispose()
	b.Dispose()
	if len(r.depended) != 1 {
		t.Errorf("a teardown leaving the reader is reported %d times, want 1", len(r.depended))
	}
}

// What is going reads quietly: a cleanup, and a reader whose owners are
// disposed, kept as an element's bindings are while it plays its Exit.
func TestDisposedMemoGoingQuiet(t *testing.T) {
	r := watchDisposed(t)
	tick := NewSignal(0)
	a := NewRoot()
	var m *Memo[int]
	var kept *Owner
	a.Run(func() {
		kept = NewRoot()
		SetOwnerExiting(kept, true)
		kept.Run(func() {
			NewEffect(func() {
				if tick.Get() > 0 {
					m.Get()
				}
			})
			OnCleanup(func() { m.Get(); m.Peek() })
		})
		OnCleanup(func() { m.Peek() })
	})
	// Made after the row, read by it from its next run.
	a.Run(func() { m = NewMemo(func() int { return 1 }) })
	tick.Set(1)
	a.Dispose()
	tick.Set(2)
	kept.Dispose()
	if len(r.depended) != 0 || r.gets+r.peeks != 0 {
		t.Fatalf("what is going is reported: %d dependents, %d reads", len(r.depended), r.gets+r.peeks)
	}
	m.Peek()
	if r.peeks != 1 {
		t.Errorf("a read once all went is reported %d times, want 1", r.peeks)
	}
}

func TestDisposedMemoIndependentNestedRoot(t *testing.T) {
	r := watchDisposed(t)
	a := NewRoot()
	tick := NewSignal(0)
	var m *Memo[int]
	var nested *Owner
	a.Run(func() {
		m = NewMemo(func() int { return 1 })
		nested = NewRoot()
		nested.Run(func() { NewEffect(func() { tick.Get(); m.Get() }) })
	})
	defer nested.Dispose()
	a.Dispose()
	if len(r.depended) != 1 {
		t.Fatalf("got %d reports for a surviving dependent, want 1", len(r.depended))
	}
	tick.Set(1)
	if r.gets != 1 {
		t.Fatalf("got %d reports for a stale read, want 1", r.gets)
	}
}

// Without the hooks, a disposal keeps nothing for them.
func TestDisposedMemoOffKeepsNothing(t *testing.T) {
	a, b := NewRoot(), NewRoot()
	var m *Memo[int]
	a.Run(func() { m = NewMemo(func() int { return 1 }) })
	b.Run(func() { NewEffect(func() { m.Get() }) })
	a.Dispose()
	m.Peek()
	if gone.memos != nil {
		t.Errorf("%d memos kept with no hook set", len(gone.memos))
	}
	b.Dispose()
}

func TestDisposedMemoInitialWatch(t *testing.T) {
	for _, disposeInApply := range []bool{false, true} {
		r := watchDisposed(t)
		a, b := NewRoot(), NewRoot()
		var m *Memo[int]
		a.Run(func() { m = NewMemo(func() int { return 1 }) })
		b.Run(func() { NewEffect(func() { m.Get() }) })
		w := NewWatch(func() int {
			if !disposeInApply {
				a.Dispose()
			}
			return 1
		}, func(int, int) {
			if disposeInApply {
				a.Dispose()
			} else {
				b.Dispose()
			}
		}, nil)
		want := 0
		if disposeInApply {
			want = 1
		}
		if got := len(r.depended); got != want {
			t.Errorf("dispose in apply=%t: got %d live dependents, want %d", disposeInApply, got, want)
		}
		w.Dispose()
		b.Dispose()
	}
}

func TestDisposedMemoBoundaryCompletesTeardown(t *testing.T) {
	r := watchDisposed(t)
	a, b, boundary := NewRoot(), NewRoot(), NewRoot()
	var m *Memo[int]
	a.Run(func() { m = NewMemo(func() int { return 1 }) })
	b.Run(func() { NewEffect(func() { m.Get() }) })
	caught := false
	boundary.OnError(func(any) {
		caught = true
		b.Dispose()
	})
	boundary.Run(func() {
		NewEffect(func() {
			a.Dispose()
			panic("failed to mount")
		})
	})
	defer boundary.Dispose()
	if !caught || len(r.depended) != 0 {
		t.Fatalf("caught=%t, reported %d dependents; the boundary tears down the reader", caught, len(r.depended))
	}
}
