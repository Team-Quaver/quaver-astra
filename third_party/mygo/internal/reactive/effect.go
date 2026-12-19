package reactive

// Effect runs a function now and again whenever what it read changes, for
// as long as its owner lasts. What it makes while it runs, and the
// cleanups it registers, go before it runs again.
type Effect struct {
	n  node
	fn func()
}

// NewEffect runs fn and returns the effect that runs it again when what
// it read changes. It belongs to the current owner; made with a disposed
// owner, it does not run.
func NewEffect(fn func()) *Effect {
	e := &Effect{fn: fn}
	e.n = node{kind: kindEffect}
	e.n.self = e
	if adopt(&e.n) {
		e.compute()
	}
	return e
}

// newPreEffect is NewEffect for an effect that runs before every other in
// a flush, as a selector's, whose readers must see what it sets.
func newPreEffect(fn func()) *Effect {
	e := &Effect{fn: fn}
	e.n = node{kind: kindEffect}
	e.n.self = e
	if adopt(&e.n) {
		e.n.depth = -1
		e.compute()
	}
	return e
}

func (e *Effect) compute() bool {
	if DisposedMemoDiagnostics && DisposedDepended != nil {
		defer DeferDisposedReports()()
	}
	defer catch(&e.n)
	rt.stats.Effects++
	if e.n.inner != nil {
		e.n.inner.disposeOwned()
	}
	s := begin(&e.n)
	ok := false
	defer func() {
		end(&e.n, s, ok)
		if ok && e.n.status&unsettled != 0 {
			settled(&e.n)
		}
	}()
	e.fn()
	ok = true
	return true
}

// catch takes a panic of n's run. A read not ready holds n: it waits,
// clean, for what it read to change, and its loading boundary knows. A
// failure, of its own or of a source it read, goes to its error boundary,
// and goes on when there is none. Deferred first, it runs once the run
// has ended.
func catch(n *node) {
	if r := recover(); r != nil {
		if n.kind == kindMemo && !watched(n) {
			// Only memos that nothing reads read it: it panics again in
			// what reads them.
			return
		}
		switch p := r.(type) {
		case notReadyPanic:
			if n.flags&queued == 0 {
				n.flags &^= dirty
			}
			hold(n)
			return
		case *AsyncError:
			if n.flags&queued == 0 {
				n.flags &^= dirty
			}
			if !fail(n, p) {
				panic(p.Err)
			}
			return
		}
		if !fail(n, r) {
			panic(r)
		}
	}
}

// Static reports whether the effect's last run ran through having read
// nothing tracked: nothing will run it again, as Watch.Static.
func (e *Effect) Static() bool { return static(&e.n) }

// static reports whether n, a memo or effect that ran, depends on
// nothing: not disposed, not waiting or failed, and no sources.
func static(n *node) bool {
	return n.deps == nil && n.flags&(disposed|dirty) == 0 && n.status&unsettled == 0 && n.run != 0
}

// Dispose stops the effect and disposes what it made.
func (e *Effect) Dispose() { disposeNode(&e.n) }

// Binding is an effect that writes one value where it changes: one
// property of one node. It reads tracked, and writes untracked.
type Binding[T comparable] struct {
	n     node
	read  func() T
	write func(T)
	last  T
	wrote bool
}

// Bind runs read now and whenever what it reads changes, and calls write
// with its value when that value differs from the last one written. A
// binding of a constant is better not made at all.
func Bind[T comparable](read func() T, write func(T)) *Binding[T] {
	b := &Binding[T]{read: read, write: write}
	b.n = node{kind: kindEffect, self: b}
	if adopt(&b.n) {
		b.compute()
	}
	return b
}

func (b *Binding[T]) compute() bool {
	if DisposedMemoDiagnostics && DisposedDepended != nil {
		defer DeferDisposedReports()()
	}
	defer catch(&b.n)
	rt.stats.Effects++
	if b.n.inner != nil {
		b.n.inner.disposeOwned()
	}
	v := b.get()
	if b.n.status != 0 {
		return b.ranThrough(v)
	}
	if b.n.flags&disposed != 0 || b.wrote && v == b.last {
		return true
	}
	b.wrote, b.last = true, v
	untracked(b.write, v)
	return true
}

// ranThrough ends a run of a binding that waited or failed before: off
// the path of one that never does. One that failed writes again, as what
// it wrote may be what failed.
func (b *Binding[T]) ranThrough(v T) bool {
	if b.n.flags&disposed != 0 {
		return true
	}
	if !b.wrote || v != b.last || b.n.status&failed != 0 {
		b.wrote, b.last = true, v
		untracked(b.write, v)
	}
	settled(&b.n)
	return true
}

// get reads, tracked.
func (b *Binding[T]) get() T {
	s := begin(&b.n)
	ok := false
	defer func() { end(&b.n, s, ok) }()
	v := b.read()
	ok = true
	return v
}

// Dispose stops the binding.
func (b *Binding[T]) Dispose() { disposeNode(&b.n) }

// untracked calls write(v) without tracking what it reads, as the apply
// half of an effect, which may write.
func untracked[T any](write func(T), v T) {
	prevObs, prevUntracked, prevOwned := rt.observer, rt.untracked, rt.owned
	rt.observer, rt.untracked, rt.owned = nil, true, false
	defer func() { rt.observer, rt.untracked, rt.owned = prevObs, prevUntracked, prevOwned }()
	write(v)
}
