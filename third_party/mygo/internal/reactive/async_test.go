package reactive

import (
	"errors"
	"slices"
	"testing"
)

// boundary records what an owner's boundary is told.
type boundary struct {
	fails             []any
	recovers, waits   int
	readies           int
	failed, recovered []Node
}

func (b *boundary) set(o *Owner) {
	o.SetBoundary(Boundary{
		Fail:    func(n Node, err any) { b.fails = append(b.fails, err); b.failed = append(b.failed, n) },
		Recover: func(n Node) { b.recovers++; b.recovered = append(b.recovered, n) },
		Wait:    func(Node) { b.waits++ },
		Ready:   func(Node) { b.readies++ },
	})
}

// A memo reading an Async not ready is not ready either, and an effect
// reading the memo holds, telling its boundary, until the value lands.
func TestNotReadyPropagates(t *testing.T) {
	a := NewAsync[int]()
	var b boundary
	var seen []int
	memoRuns := 0
	o := NewOwner()
	t.Cleanup(o.Dispose)
	b.set(o)
	o.Run(func() {
		m := NewMemo(func() int { memoRuns++; return a.Get() * 2 })
		NewEffect(func() { seen = append(seen, m.Get()) })
	})
	if len(seen) != 0 || b.waits != 1 || b.readies != 0 {
		t.Fatalf("before the value: seen %v, waits %d, readies %d; want nothing, 1, 0", seen, b.waits, b.readies)
	}
	a.Resolve(21)
	if want := []int{42}; !slices.Equal(seen, want) || b.readies != 1 {
		t.Fatalf("once it landed: seen %v, readies %d; want %v, 1", seen, b.readies, want)
	}
	// A new value runs it again, as a signal's would.
	a.Resolve(5)
	if want := []int{42, 10}; !slices.Equal(seen, want) {
		t.Errorf("seen %v, want %v", seen, want)
	}
	if memoRuns != 3 {
		t.Errorf("the memo ran %d times, want 3", memoRuns)
	}
}

// A Watch holds its apply while compute reads a value not ready, and a
// Binding its write.
func TestWatchAndBindingHold(t *testing.T) {
	a := NewAsync[string]()
	var applied, written []string
	root(t, func() {
		NewWatch(a.Get, func(v, _ string) { applied = append(applied, v) }, func(x, y string) bool { return x == y })
		Bind(a.Get, func(v string) { written = append(written, v) })
	})
	if len(applied) != 0 || len(written) != 0 {
		t.Fatalf("applied %v and wrote %v before the value", applied, written)
	}
	a.Resolve("x")
	if !slices.Equal(applied, []string{"x"}) || !slices.Equal(written, []string{"x"}) {
		t.Errorf("applied %v and wrote %v, want x each", applied, written)
	}
}

// An Async's error fails what reads it, through memos, which its boundary
// takes, and recovers when a value lands.
func TestAsyncErrorFailsAndRecovers(t *testing.T) {
	a := NewAsync[int]()
	a.Resolve(1)
	var b boundary
	var seen []int
	o := NewOwner()
	t.Cleanup(o.Dispose)
	b.set(o)
	o.Run(func() {
		m := NewMemo(func() int { return a.Get() + 1 })
		NewEffect(func() { seen = append(seen, m.Get()) })
	})
	boom := errors.New("boom")
	a.Reject(boom)
	if len(b.fails) != 1 {
		t.Fatalf("the boundary was told of %d failures, want 1", len(b.fails))
	}
	if ae, ok := b.fails[0].(*AsyncError); !ok || ae.Err != boom {
		t.Fatalf("failed with %#v, want the AsyncError of boom", b.fails[0])
	}
	if a.Err() != boom || a.Peek() != 1 {
		t.Errorf("Err %v, Peek %d; want boom and the value before", a.Err(), a.Peek())
	}
	a.Resolve(2)
	if want := []int{2, 3}; !slices.Equal(seen, want) || b.recovers != 1 || b.recovered[0] != b.failed[0] {
		t.Errorf("seen %v, recovers %d; want %v and 1 of what failed", seen, b.recovers, want)
	}
}

// Node.Retry runs what failed again, and asks an Async it read again.
func TestRetry(t *testing.T) {
	a := NewAsync[int]()
	asked := 0
	a.OnRetry(func() { asked++ })
	var b boundary
	o := NewOwner()
	t.Cleanup(o.Dispose)
	b.set(o)
	o.Run(func() {
		m := NewMemo(func() int { return a.Get() })
		NewEffect(func() { m.Get() })
	})
	a.Reject(errors.New("x"))
	if len(b.failed) != 1 {
		t.Fatalf("%d failures, want 1", len(b.failed))
	}
	b.failed[0].Retry()
	if asked != 1 {
		t.Errorf("retry asked the Async %d times, want 1", asked)
	}
}

// IsPending reports a newer value on its way, through memos, and wakes
// what asked as that changes; outside a computation it reads what stands.
func TestIsPending(t *testing.T) {
	a := NewAsync[int]()
	a.Resolve(1)
	m := NewMemo(func() int { return a.Get() * 10 })
	var seen []bool
	root(t, func() {
		NewEffect(func() { seen = append(seen, IsPending(func() { m.Get() })) })
	})
	a.SetPending(true)
	a.Resolve(2)
	if want := []bool{false, true, false}; !slices.Equal(seen, want) {
		t.Errorf("seen %v, want %v", seen, want)
	}
	b := NewAsync[int]()
	if IsPending(func() { b.Get() }) {
		t.Error("a value not ready is pending outside a computation")
	}
}

// Writes are reported in a component's body and in effects, Untrack
// notwithstanding, but not in a Watch's apply, a handler, or to a signal
// opted in.
func TestWriteInOwnedScope(t *testing.T) {
	reports := 0
	WriteInOwnedScope = func() { reports++ }
	defer func() { WriteInOwnedScope = nil }()
	s, ok := NewSignal(0), NewSignal(0).OwnedWrite()
	src := NewSignal(0)
	root(t, func() {
		s.Set(1)  // the body: reported
		ok.Set(1) // opted in
		NewEffect(func() {
			src.Get()
			Untrack(func() int { s.Set(src.Peek()); return 0 }) // reported
		})
		NewWatch(src.Get, func(v, _ int) { s.Set(v) }, func(a, b int) bool { return a == b })
	})
	if reports != 2 {
		t.Fatalf("%d writes reported, want 2", reports)
	}
	Handle(func() { s.Set(7) })
	s.Set(8) // no owner
	if reports != 2 {
		t.Errorf("%d writes reported after a handler's, want 2", reports)
	}
}

// Handle runs its writes' effects once, as it returns; Flush applies them
// within it.
func TestHandleAndFlush(t *testing.T) {
	a, b := NewSignal(0), NewSignal(0)
	var seen [][2]int
	root(t, func() {
		NewEffect(func() { seen = append(seen, [2]int{a.Get(), b.Get()}) })
	})
	var mid int
	Handle(func() {
		a.Set(1)
		b.Set(1)
		mid = len(seen)
		a.Set(2)
		Flush()
		b.Set(2)
	})
	if mid != 1 {
		t.Errorf("effects ran before Flush: %d runs", mid)
	}
	if want := [][2]int{{0, 0}, {2, 1}, {2, 2}}; !slices.Equal(seen, want) {
		t.Errorf("seen %v, want %v", seen, want)
	}
}
