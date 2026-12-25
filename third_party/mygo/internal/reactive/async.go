package reactive

import "fmt"

// notReadyPanic is what a read of a value not ready panics with, in a
// memo or an effect, which the graph recovers: a memo takes the status,
// an effect holds.
type notReadyPanic struct{}

// AsyncError is what a read of a source that failed panics with, in a
// memo or an effect, and what an error boundary takes (Boundary.Fail):
// Err is the source's error. A memo that read it fails with it.
type AsyncError struct{ Err error }

func (e *AsyncError) Error() string { return e.Err.Error() }

// Unwrap returns Err.
func (e *AsyncError) Unwrap() error { return e.Err }

// throwStatus stops the memo or effect reading n, not ready or failed,
// with n's status. Read outside any computation, n gives its value as it
// stands, as Peek does.
func throwStatus(n *node) {
	if rt.observer == nil {
		return
	}
	if n.status&notReady != 0 {
		panic(notReadyPanic{})
	}
	panic(rt.errs[n])
}

// asyncNode is what the graph asks of an Async's node.
type asyncNode interface {
	// pending reports whether a newer value is on its way, and pendNode
	// is the node that changes as that does.
	pending() bool
	pendNode() *node
	// retry asks again, for an error boundary's reset.
	retry()
}

// Async is a value that comes later, from work off the graph: before its
// first value lands (Resolve) it is not ready, and after its work failed
// (Reject) it holds the error. A memo or an effect reading it then stops
// there: a memo takes its status, which its own readers read, and an
// effect, a binding or a watch holds, applying nothing, until it lands,
// or fails with the error. A read outside any computation gives the value
// as it stands. SetPending says a newer value is on its way, which
// IsPending reports.
type Async[T any] struct {
	n    node
	pend node
	// errN is the node that changes as Error does.
	errN  node
	value T
	// has is whether a value landed once (Resolve).
	has bool
	// waiting is whether a newer value is on its way (SetPending).
	waiting bool
	// stale is the error that Stale landed, while the value stays.
	stale error
	again func()
}

// NewAsync returns an Async with no value yet, belonging to the current
// owner: as it goes, the Async holds no error.
func NewAsync[T any]() *Async[T] {
	a := &Async[T]{}
	a.n = node{kind: kindAsync, status: notReady}
	a.n.self = asyncSelf[T]{a}
	a.pend = node{kind: kindSignal}
	a.errN = node{kind: kindSignal}
	adopt(&a.n)
	return a
}

// asyncSelf is an Async as its node's self, without allocating.
type asyncSelf[T any] struct{ a *Async[T] }

func (s asyncSelf[T]) compute() bool   { return false }
func (s asyncSelf[T]) pending() bool   { return s.a.waiting }
func (s asyncSelf[T]) pendNode() *node { return &s.a.pend }
func (s asyncSelf[T]) retry() {
	if s.a.again != nil {
		s.a.again()
	}
}

// Get returns the value, and subscribes the memo or effect running to it.
// Read there before the first value, or after a failure, it stops that
// memo or effect (see Async).
func (a *Async[T]) Get() T {
	track(&a.n)
	if a.n.status&(notReady|errored) != 0 {
		throwStatus(&a.n)
	}
	return a.value
}

// Peek returns the value as it stands, the zero value before the first,
// without subscribing anything to it.
func (a *Async[T]) Peek() T { return a.value }

// Ready reports, untracked, whether a value or an error landed.
func (a *Async[T]) Ready() bool { return a.n.status&notReady == 0 }

// Disposed reports whether the Async went with its owner.
func (a *Async[T]) Disposed() bool { return a.n.flags&disposed != 0 }

// Err returns, untracked, the error it holds, nil when none.
func (a *Async[T]) Err() error {
	if e := rt.errs[&a.n]; e != nil {
		return e.Err
	}
	return nil
}

// Error returns the error its work failed with last, held (Reject) or
// beside the value (Stale), nil when none, and subscribes the memo or
// effect running to it. Reading it never stops that memo or effect.
func (a *Async[T]) Error() error {
	track(&a.errN)
	if err := a.Err(); err != nil {
		return err
	}
	return a.stale
}

// Resolve lands v: the Async is ready, holds no error, and no newer value
// is on its way. What reads it runs again, even when v equals the value
// before.
func (a *Async[T]) Resolve(v T) {
	if a.Disposed() {
		return
	}
	a.value = v
	a.has = true
	a.settle(0, nil)
}

// Reject lands err in place of a value: what reads it fails with it until
// a value lands. The value before stays, for Peek.
func (a *Async[T]) Reject(err error) {
	if a.Disposed() {
		return
	}
	a.settle(errored, &AsyncError{Err: err})
}

// Stale lands err beside the value, which stays: what reads the value
// keeps it, no newer value is on its way, and Error reports err until a
// value lands. Before a first value, or while it holds an error, there is
// no value to keep: Stale is Reject.
func (a *Async[T]) Stale(err error) {
	if a.Disposed() {
		return
	}
	if !a.has || a.n.status&(notReady|errored) != 0 {
		a.Reject(err)
		return
	}
	defer batched()()
	a.SetPending(false)
	a.stale = err
	changed(&a.errN)
}

// batched holds what writes wake until the function it returns runs,
// as Batch does.
func batched() func() {
	rt.batch++
	return func() {
		rt.batch--
		if rt.batch == 0 && rt.computing == 0 {
			flush()
		}
	}
}

func (a *Async[T]) settle(st status, err *AsyncError) {
	defer batched()()
	a.SetPending(false)
	if a.n.status&errored != 0 || a.stale != nil || err != nil {
		a.stale = nil
		changed(&a.errN)
	}
	if a.n.status&errored != 0 {
		delete(rt.errs, &a.n)
	}
	a.n.status = a.n.status&^(notReady|errored) | st
	if err != nil {
		if rt.errs == nil {
			rt.errs = map[*node]*AsyncError{}
		}
		rt.errs[&a.n] = err
	}
	changed(&a.n)
}

// Retrying says that the Async, which failed, asks again: what reads it
// waits for the answer, as before a first value, rather than failing on
// the error before, as Solid 2's async memo is pending again as it runs
// again after an error. The value before stays, for Peek. It does nothing
// to an Async that holds no error.
func (a *Async[T]) Retrying() {
	if a.n.status&errored == 0 || a.n.flags&disposed != 0 {
		return
	}
	defer batched()()
	delete(rt.errs, &a.n)
	a.n.status = a.n.status&^errored | notReady
	changed(&a.errN)
	changed(&a.n)
}

// SetPending says whether a newer value is on its way: IsPending reports
// it, and wakes what asked as it changes.
func (a *Async[T]) SetPending(on bool) {
	if !a.Disposed() && a.waiting != on {
		a.waiting = on
		changed(&a.pend)
	}
}

// OnRetry sets what asks again for the value, for an error boundary's
// reset (Node.Retry).
func (a *Async[T]) OnRetry(fn func()) { a.again = fn }

// Any returns the value as an any, read as Get reads it.
func (a *Async[T]) Any() any { return a.Get() }

// Format formats the value, read as Get reads it.
func (a *Async[T]) Format(f fmt.State, verb rune) {
	fmt.Fprintf(f, fmt.FormatString(f, verb), a.Get())
}

// IsPending runs fn, tracked as the code around it is, and reports
// whether a value it read, or a memo it read derives from, has a newer
// value on its way (Async.SetPending). The memo or effect running follows
// what fn read, what the memos it read read in turn, and whether such
// values are on their way, so that it runs again as one lands or as a
// memo reads other sources, even when its value stays. A read of a value
// not ready in fn stops the memo or effect, as any read does.
func IsPending(fn func()) (pending bool) {
	probe := &node{kind: kindEffect}
	obs := rt.observer
	rt.runs++
	probe.run = rt.runs
	rt.observer = probe
	defer func() {
		rt.observer = obs
		if obs == nil {
			// Outside any computation a read gives what stands: one not
			// ready ends fn early, and nothing panics.
			switch r := recover(); r.(type) {
			case nil, notReadyPanic, *AsyncError:
			default:
				panic(r)
			}
		}
		var seen map[*node]bool
		for l := probe.deps; l != nil; l = l.nextDep {
			if obs != nil {
				track(l.src)
			}
			if probePending(l.src, obs, &seen) {
				pending = true
			}
		}
		unlinkDeps(probe)
	}()
	fn()
	return false
}

// probePending reports whether n, or what a memo n read, has a newer value
// on its way, and subscribes obs to that, and to what the memos read,
// whose changes may have them read other sources.
func probePending(n *node, obs *node, seen *map[*node]bool) bool {
	switch n.kind {
	case kindAsync:
		a := n.self.(asyncNode)
		if obs != nil {
			track(a.pendNode())
		}
		return a.pending()
	case kindMemo:
		if *seen == nil {
			*seen = map[*node]bool{}
		}
		if (*seen)[n] {
			return false
		}
		(*seen)[n] = true
		any := false
		for l := n.deps; l != nil; l = l.nextDep {
			if obs != nil {
				track(l.src)
			}
			if probePending(l.src, obs, seen) {
				any = true
			}
		}
		return any
	}
	return false
}
