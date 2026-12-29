package reactive

// Watch is an effect in two phases: compute reads, tracked, and apply
// acts on what it read, untracked, and may write signals, as a binding
// writes a node, a branch of a Show is made, or code outside the graph
// follows a value. apply runs at once and whenever compute's value
// changes (as equal says; with a nil equal, whenever compute runs), with
// the value it last ran through with.
//
// What apply makes (memos, effects, owners, cleanups) belongs to the
// watch, and goes before apply runs again and when the watch is
// disposed; a run of compute whose value equal says is the last keeps
// it. compute only reads: what it made would go before apply runs.
//
// A run of compute that waits or fails leaves what apply made as it is:
// when compute runs through again with the value apply last ran through
// with, apply does not run. An apply that panics runs again on the next
// run, with the same prev, as it did not run through.
type Watch[T any] struct {
	n       node
	compute func() T
	apply   func(v, prev T)
	equal   func(a, b T) bool
	// last is the value apply last ran through with, and applied says
	// apply ran through with it (and has not started since).
	last    T
	applied bool
}

// NewWatch runs compute and apply now, and again whenever what compute
// read changes. It belongs to the current owner.
func NewWatch[T any](compute func() T, apply func(v, prev T), equal func(a, b T) bool) *Watch[T] {
	w := &Watch[T]{compute: compute, apply: apply, equal: equal}
	w.n.sourceNode = sourceNode{kind: kindEffect}
	w.n.self = watchComputer[T]{w}
	if adopt(&w.n) {
		w.computeNode()
	}
	return w
}

// NewWatchComparable is NewWatch comparing values with == without an equal closure.
func NewWatchComparable[T comparable](compute func() T, apply func(v, prev T)) *Watch[T] {
	eq, f := comparableEq[T]()
	w := &Watch[T]{compute: compute, apply: apply, equal: eq}
	w.n.sourceNode = sourceNode{kind: kindEffect, flags: f}
	w.n.self = watchComputer[T]{w}
	if adopt(&w.n) {
		w.computeNode()
	}
	return w
}

func (w *Watch[T]) same(a, b T) bool {
	if w.equal != nil {
		return w.equal(a, b)
	}
	return w.n.flags&cmpEqual != 0 && any(a) == any(b)
}

// computeNode is compute, which computer calls.
func (w *Watch[T]) computeNode() bool {
	if DisposedMemoDiagnostics && DisposedDepended != nil {
		defer DeferDisposedReports()()
	}
	defer catch(&w.n)
	rt.stats.Effects++
	v := w.read()
	if w.n.flags&disposed != 0 {
		return true
	}
	if w.applied && w.same(w.last, v) {
		// Nothing to apply; one that waited or failed has its answer.
		if w.n.status&unsettled != 0 {
			settled(&w.n)
		}
		return true
	}
	prev := w.last
	w.applied = false
	if w.n.inner != nil {
		w.n.inner.disposeOwned()
	}
	// apply runs as part of the watch, untracked: what it makes is the
	// watch's, and what it writes runs once it is done.
	// It may write, as a handler does: it is not an owned scope.
	prevObs, prevOwner, prevNode, prevUntracked, prevOwned := rt.observer, rt.owner, rt.ownerNode, rt.untracked, rt.owned
	rt.observer, rt.owner, rt.ownerNode, rt.untracked, rt.owned = nil, w.n.inner, &w.n, true, false
	rt.computing++
	defer func() {
		rt.computing--
		rt.observer, rt.owner, rt.ownerNode, rt.untracked, rt.owned = prevObs, prevOwner, prevNode, prevUntracked, prevOwned
		if rt.computing == 0 && rt.batch == 0 && !rt.flushing && rt.count > 0 {
			flush()
		}
	}()
	w.apply(v, prev)
	w.last, w.applied = v, true
	if w.n.status&unsettled != 0 {
		settled(&w.n)
	}
	return true
}

func (w *Watch[T]) read() T {
	s := begin(&w.n)
	ok := false
	defer func() { end(&w.n, s, ok) }()
	v := w.compute()
	ok = true
	return v
}

// Static reports whether the watch's last run of compute ran through
// having read nothing tracked: nothing will run it again. Checked right
// after NewWatch, it tells a compute that returned early on a plain value
// before reading the signal it meant to follow.
func (w *Watch[T]) Static() bool { return w.applied && static(&w.n) }

// Dispose stops the watch, and disposes what apply made.
func (w *Watch[T]) Dispose() { disposeNode(&w.n) }

// watchComputer adapts a Watch to computer, whose method is compute.
type watchComputer[T any] struct{ w *Watch[T] }

func (c watchComputer[T]) compute() bool { return c.w.computeNode() }
