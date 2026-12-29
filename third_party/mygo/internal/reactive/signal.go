package reactive

import (
	"fmt"
	"unsafe"
)

func eqInt(a, b int) bool         { return a == b }
func eqString(a, b string) bool   { return a == b }
func eqBool(a, b bool) bool       { return a == b }
func eqFloat64(a, b float64) bool { return a == b }
func eqFloat32(a, b float32) bool { return a == b }
func eqInt64(a, b int64) bool     { return a == b }
func eqUint32(a, b uint32) bool   { return a == b }

// comparableEqPtr returns a static non-allocating equality function pointer
// for common scalar types, or nil for other comparable types.
//
//go:noinline
func comparableEqPtr(t any) unsafe.Pointer {
	switch t.(type) {
	case *int:
		f := eqInt
		return *(*unsafe.Pointer)(unsafe.Pointer(&f))
	case *string:
		f := eqString
		return *(*unsafe.Pointer)(unsafe.Pointer(&f))
	case *bool:
		f := eqBool
		return *(*unsafe.Pointer)(unsafe.Pointer(&f))
	case *float64:
		f := eqFloat64
		return *(*unsafe.Pointer)(unsafe.Pointer(&f))
	case *float32:
		f := eqFloat32
		return *(*unsafe.Pointer)(unsafe.Pointer(&f))
	case *int64:
		f := eqInt64
		return *(*unsafe.Pointer)(unsafe.Pointer(&f))
	case *uint32:
		f := eqUint32
		return *(*unsafe.Pointer)(unsafe.Pointer(&f))
	}
	return nil
}

func comparableEq[T comparable]() (func(a, b T) bool, flags) {
	if fn := comparableEqPtr(any((*T)(nil))); fn != nil {
		return *(*func(a, b T) bool)(unsafe.Pointer(&fn)), 0
	}
	return nil, cmpEqual
}

// Signal holds a value that memos and effects read and are run again for
// when it changes.
//
// The zero Signal is ready to use, holding the zero value, as a field of
// a struct the app keeps by pointer: every write wakes what reads it, as
// NewSignalFunc's with a nil equal (NewSignal's compares with ==).
// Readers link to its address, so it must not be copied once used.
// Pointer fields sit first (equal, n.subs, n.subsTail = 24 bytes ptrdata
// for scalar T) so GC skips trailing scalars.
type Signal[T any] struct {
	equal func(a, b T) bool
	n     sourceNode
	value T
}

// NewSignal returns a signal holding v. A write of an equal value (==)
// wakes nothing.
func NewSignal[T comparable](v T) *Signal[T] {
	eq, f := comparableEq[T]()
	return &Signal[T]{equal: eq, n: sourceNode{kind: kindSignal, flags: f}, value: v}
}

// NewSignalFunc returns a signal holding v, whose writes wake nothing when
// equal says the values are equal. With a nil equal every write wakes what
// reads it, as for slices and maps changed in place.
func NewSignalFunc[T any](v T, equal func(a, b T) bool) *Signal[T] {
	return &Signal[T]{n: sourceNode{kind: kindSignal}, value: v, equal: equal}
}

// Get returns the value, and subscribes the memo or effect running to it.
func (s *Signal[T]) Get() T {
	track(&s.n)
	return s.value
}

// Peek returns the value without subscribing anything to it.
func (s *Signal[T]) Peek() T { return s.value }

// Set changes the value, and runs what reads it unless in a Batch.
func (s *Signal[T]) Set(v T) {
	if inOwned() {
		checkWrite(&s.n)
	}
	if s.equal != nil {
		if s.equal(s.value, v) {
			return
		}
	} else if s.n.flags&cmpEqual != 0 && any(s.value) == any(v) {
		return
	}
	s.value = v
	changed(&s.n)
}

// Update sets the value to what fn returns of it.
func (s *Signal[T]) Update(fn func(T) T) { s.Set(fn(s.value)) }

// Any returns the value as an any, tracked as Get is: for code that takes
// values of any type, as ui.Textf's arguments.
func (s *Signal[T]) Any() any { return s.Get() }

// Format formats the value, read as Get reads it, so that a signal
// prints as its value: fmt.Sprintf("%d", count).
func (s *Signal[T]) Format(f fmt.State, verb rune) {
	fmt.Fprintf(f, fmt.FormatString(f, verb), s.Get())
}

// Notify wakes what reads the signal, for a value changed in place.
func (s *Signal[T]) Notify() {
	if inOwned() {
		checkWrite(&s.n)
	}
	changed(&s.n)
}

// OwnedWrite lets the signal be written while a component's body, a memo
// or an effect runs, which is otherwise reported (WriteInOwnedScope), and
// returns it: for state the graph's own machinery keeps, as a boundary's
// count of what it waits for, never to quiet a write that belongs in a
// handler or a watch's apply.
func (s *Signal[T]) OwnedWrite() *Signal[T] {
	s.n.status |= writable
	return s
}

// Memo is a value derived from signals and other memos, computed when read
// after what it read changed, and only then. What reads a memo runs again
// only when its value changes.
type Memo[T any] struct {
	n     node
	value T
	fn    func() T
	equal func(a, b T) bool
}

// NewMemo returns a memo of fn, belonging to the current owner.
func NewMemo[T comparable](fn func() T) *Memo[T] {
	eq, f := comparableEq[T]()
	m := &Memo[T]{fn: fn, equal: eq}
	m.n.sourceNode = sourceNode{kind: kindMemo, flags: dirty | f}
	m.n.self = m
	adopt(&m.n)
	return m
}

// NewMemoFunc returns a memo of fn whose value counts as unchanged when
// equal says so; with a nil equal, every computation changes it.
func NewMemoFunc[T any](fn func() T, equal func(a, b T) bool) *Memo[T] {
	return newMemo(fn, equal)
}

func newMemo[T any](fn func() T, equal func(a, b T) bool) *Memo[T] {
	m := &Memo[T]{fn: fn, equal: equal}
	m.n.sourceNode = sourceNode{kind: kindMemo, flags: dirty}
	m.n.self = m
	adopt(&m.n)
	return m
}

func (m *Memo[T]) same(a, b T) bool {
	if m.equal != nil {
		return m.equal(a, b)
	}
	return m.n.flags&cmpEqual != 0 && any(a) == any(b)
}

func (m *Memo[T]) compute() bool {
	rt.stats.Memos++
	if m.n.inner != nil {
		m.n.inner.disposeOwned()
	}
	first := m.n.version == 0
	v, st := m.get()
	if st != 0 || m.n.status != 0 {
		return m.computed(v, st, first)
	}
	if !first && m.same(m.value, v) {
		return false
	}
	m.value = v
	return true
}

// computed ends a run of compute that read a value not ready or failed,
// or that ran through after one did: off the path of a memo that never
// waits.
func (m *Memo[T]) computed(v T, st status, first bool) bool {
	again := m.n.status&threw != 0
	m.n.status &^= threw
	if st != 0 {
		// It read a value not ready, or failed: that is its value now,
		// which its readers take, and a failure of its own is over.
		err := rt.caught
		rt.caught = nil
		if m.n.status&failed != 0 {
			settled(&m.n)
		}
		return setStatus(&m.n, st, err) || again
	}
	had := again || m.n.status&(notReady|errored) != 0
	if had {
		setStatus(&m.n, 0, nil)
	}
	if m.n.status&failed != 0 {
		// A run the flush made failed (catch): it ran through now.
		settled(&m.n)
	}
	if !first && !had && m.same(m.value, v) {
		return false
	}
	m.value = v
	return true
}

// get computes, tracked. A computation that panics leaves the memo
// dirty, with what it read before, to compute again when read again. One
// that read a value not ready, or failed, stops there and reports its
// status: the memo keeps what it read, clean, to compute again when that
// changes.
func (m *Memo[T]) get() (v T, st status) {
	s := begin(&m.n)
	ok := false
	defer func() {
		if ok {
			end(&m.n, s, true)
			return
		}
		st = stopped(&m.n, s, recover())
	}()
	v = m.fn()
	ok = true
	return v, 0
}

// stopped ends a run of memo n that stopped short with r, as get's
// deferred function recovered it: a status it read is the memo's
// (rt.caught holds the error), anything else goes on.
func stopped(n *node, s saved, r any) status {
	end(n, s, false)
	var st status
	switch p := r.(type) {
	case nil:
		return 0 // runtime.Goexit
	case notReadyPanic:
		st = notReady
	case *AsyncError:
		st, rt.caught = errored, p
	default:
		n.status |= threw
		panic(r)
	}
	if n.flags&queued == 0 {
		n.flags &^= dirty
	}
	return st
}

// setStatus gives n, a memo, status st (notReady, errored with err, or
// none), and reports whether that changed it.
func setStatus(n *node, st status, err *AsyncError) bool {
	was := n.status & (notReady | errored)
	n.status = n.status&^(notReady|errored) | st
	switch {
	case st == errored:
		if was == errored && rt.errs[n] == err {
			return false
		}
		if rt.errs == nil {
			rt.errs = map[*node]*AsyncError{}
		}
		rt.errs[n] = err
		return true
	case was == errored:
		delete(rt.errs, n)
	}
	return was != st
}

// Get returns the value, computing it if what it read changed, and
// subscribes the memo or effect running to it. Read there while the memo
// is not ready or failed, as one that read an Async before its value, it
// stops what reads it, which waits or fails with it.
func (m *Memo[T]) Get() T {
	// Up to date first, so that the link records the version read. A
	// disposed memo takes the slow path too, to be reported.
	if m.n.flags&memoReadFlags != 0 || m.n.checked != rt.epoch {
		refreshRead(&m.n)
	}
	track(&m.n.sourceNode)
	if m.n.status&(notReady|errored) != 0 {
		throwStatus(&m.n)
	}
	return m.value
}

// refreshRead refreshes memo n for a read, which follows n even when its
// computation panics: what read it then runs again as n changes, once it
// computes without panicking.
func refreshRead(n *node) {
	if DisposedMemoDiagnostics && n.flags&disposed != 0 {
		// Gone: it keeps its last value (DisposedRead).
		if DisposedRead != nil {
			readDisposed(n, false)
		}
		return
	}
	ok := false
	defer func() {
		if !ok {
			track(&n.sourceNode)
		}
	}()
	refresh(n)
	ok = true
}

// refreshQuiet refreshes memo n, and reports whether its computation ran
// through: a panic of it stops there.
func refreshQuiet(n *node) (ok bool) {
	defer func() {
		if !ok {
			recover()
		}
	}()
	refresh(n)
	return true
}

// Peek returns the value, computing it if needed, without subscribing.
func (m *Memo[T]) Peek() T {
	offMain(false)
	if DisposedMemoDiagnostics && m.n.flags&disposed != 0 && DisposedRead != nil {
		readDisposed(&m.n, true)
	}
	refresh(&m.n)
	return m.value
}

// Set gives the memo the value v until what it read changes, when it
// computes again: a value derived from others that the user may edit, as
// the text of a field seeded from a document, or a selection that a new
// list resets. Its readers follow v, unless equal says it is the value.
func (m *Memo[T]) Set(v T) {
	offMain(true)
	if inOwned() {
		checkWrite(&m.n.sourceNode)
	}
	// Made at least once, so that it follows its sources; a computation
	// that panics follows what it read up to there, and v stands.
	refreshQuiet(&m.n)
	had := m.n.status&(notReady|errored|threw) != 0
	if !had && m.same(m.value, v) {
		return
	}
	m.value = v
	if m.n.flags&disposed != 0 {
		return
	}
	if had {
		m.n.status &^= threw
		setStatus(&m.n, 0, nil)
	}
	m.n.flags &^= dirty
	m.n.version++
	rt.epoch++
	m.n.checked = rt.epoch
	for l := m.n.subs; l != nil; l = l.nextSub {
		mark(l.obs)
	}
	if m.n.status&failed != 0 {
		settled(&m.n)
	}
	if rt.batch == 0 && rt.computing == 0 && !rt.flushing {
		flush()
	}
}

// Any returns the value as an any, tracked as Get is.
func (m *Memo[T]) Any() any { return m.Get() }

// Format formats the value, read as Get reads it.
func (m *Memo[T]) Format(f fmt.State, verb rune) {
	fmt.Fprintf(f, fmt.FormatString(f, verb), m.Get())
}

// Reader is a value that can be read and tracked: a signal or a memo.
type Reader[T any] interface {
	Get() T
	Peek() T
}
