package reactive

import (
	"reflect"
	"sync"
	"unsafe"
)

// Store holds a plain Go value, a struct, a slice of records or a
// server's reply, that readers follow part by part, as Solid 2's stores:
// a store is a tree of nodes, the root and the parts of its value that
// readers asked for (Field, and the rows of ui.ForStore), and each node has a
// version of its own. Update changes the value in place, as a draft, and
// then diffs what changed against the nodes: a node whose part is
// unchanged wakes nothing, however many read it. Views are never diffed:
// the data is.
//
// Go has no proxies to see which field a read touches, so the nodes are
// the parts readers name, and Select derives a value from one with a memo
// whose equality cuts off the rest. How a node tells that its part
// changed depends on its type (see StoreKind): by == for values that hold
// nothing shared (flat), by == of the value pointed to for a pointer to
// one, and otherwise on every Update that reaches it, its Selects
// cutting off.
type Store[T any] struct {
	n node
	// value is a root's value, or the item of a row of ui.ForStore over a
	// plain list, or a part that went (detach), frozen.
	value T
	// at returns where a part of another store's value is now; nil for
	// what holds its value.
	at func() *T
	// snap is the value last told, for flat types and pointers to them;
	// buf holds a copy of what a pointer pointed to.
	snap T
	buf  unsafe.Pointer
	kind *StoreKind
	// same tells an item from the last, for items of a deep type.
	same func(a, b T) bool

	parent storeParent
	kids   []storeKid
	// slot is the node's index in its parent's kids.
	slot  int
	flags storeFlags
	// moved, for a row's node, is told after its own Update changed
	// it, for ui.ForStore to check its key.
	moved func()
}

type storeFlags uint8

const (
	// storeGone says the part went: its row was removed. Reads give
	// its last value, and Update does nothing.
	storeGone storeFlags = 1 << iota
	// storeReadOnly says the node is an item of ui.ForStore over a list that
	// is not a store: what changes it is the list.
	storeReadOnly
	// storeTold says snap holds a value.
	storeTold
)

// storeKid is a node under another, diffed as an Update reaches it: a
// Field, or ui.ForStore's rows over a store of a slice.
type storeKid interface {
	// diff compares the part with what it last told, tells its readers
	// if it changed, and reports whether it did.
	diff() bool
	// span returns where the part is now, as addresses.
	span() (lo, hi uintptr)
	// stale reports whether the part changed with no Update.
	stale() bool
	// reaches reports whether the part holds pointers, slices or maps,
	// through which it reaches memory outside its span.
	reaches() bool
	// slotOf and setSlot are the kid's index in its parent's kids.
	slotOf() int
	setSlot(i int)
}

// storeParent is what a node tells when its own Update changed it: lo
// and hi are where it is, and deep says the write may have reached
// further, through pointers.
type storeParent interface {
	touched(from storeKid, lo, hi uintptr, deep bool)
}

// StoreWrittenOutside, when set, is called when Update finds that a part
// of the store that something reads changed since the last Update: it was
// written outside Update, through a pointer or a slice a read handed
// out, and nothing was told. ui sets it in development builds and Tester.
var StoreWrittenOutside func()

// NewStore returns a store holding v.
func NewStore[T any](v T) *Store[T] {
	s := &Store[T]{value: v, kind: kindOf[T]()}
	s.n.kind = kindSignal
	s.remember()
	return s
}

// NewItem returns the store of a row of ui.ForStore over a list that is not a
// store: read-only, changed by SetItem as the list changes. same tells
// an item from the last when its type is deep.
func NewItem[T any](v T, kind *StoreKind, same func(a, b T) bool) *Store[T] {
	s := &Store[T]{value: v, kind: kind, same: same, flags: storeReadOnly}
	s.n.kind = kindSignal
	s.remember()
	return s
}

// SetItem gives an item's store its new value, waking its readers if it
// changed.
func SetItem[T any](s *Store[T], v T) {
	defer settle()
	if s.kind.deep() {
		if s.same(s.value, v) {
			return
		}
		s.value = v
		s.bump()
		s.diffKids()
		return
	}
	s.value = v
	s.diff()
}

// settle runs what writes outside a batch, a flush or a computation woke,
// as a signal's Set does.
func settle() {
	if rt.batch == 0 && rt.computing == 0 && !rt.flushing {
		flush()
	}
}

// NewElement returns the node of a row of ui.ForStore over a store of a slice:
// at returns where its item is, moved is told when its own Update changed
// it, and view, which AddView returned, is its parent.
func NewElement[T any](view *View, at func() *T, kind *StoreKind, moved func()) *Store[T] {
	s := &Store[T]{at: at, kind: kind, parent: view, moved: moved}
	s.n.kind = kindSignal
	s.remember()
	return s
}

// Diff diffs s, a row's node, against its item now, and reports whether
// it changed. What it wakes runs as the Update or flush it is called in
// ends.
func Diff[T any](s *Store[T]) bool { return s.diff() }

// DiffAt is Diff with p, where the item is now: for ui.ForStore, which has
// it at hand.
func DiffAt[T any](s *Store[T], p *T) bool { return s.diffAt(p) }

// Stale reports whether s, a row's node, changed with no Update.
func Stale[T any](s *Store[T]) bool { return s.stale() }

// Detach freezes s, a row's node whose row went, with last as its value:
// reads give it, and Update does nothing.
func Detach[T any](s *Store[T], last T) {
	s.value = last
	s.at = nil
	s.flags |= storeGone
}

// Attach brings back s, a row's node detached as its row went, which
// came back: at returns where its item is again.
func Attach[T any](s *Store[T], at func() *T) {
	s.at = at
	s.flags &^= storeGone
	s.diff()
	settle()
}

// Get returns the value, and subscribes the memo or effect running to the
// node: it runs again as the part changes.
func (s *Store[T]) Get() T {
	track(&s.n)
	return *s.ptr()
}

// Peek returns the value without subscribing anything.
func (s *Store[T]) Peek() T { return *s.ptr() }

// Update changes the value with fn, which edits it in place as a draft,
// and then wakes the readers of the parts that changed, once, as a
// handler's writes do. Writes belong in handlers and in a watch's apply,
// as a signal's; one in a view's body, a memo or an effect is reported.
// An Update of a row whose row went does nothing.
func (s *Store[T]) Update(fn func(v *T)) {
	if inOwned() {
		checkWrite(&s.n)
	}
	if s.flags&storeGone != 0 {
		return
	}
	if s.flags&storeReadOnly != 0 {
		panic("ui: Update of the item of a ForStore over a list that is not a store: change the list")
	}
	if StoreWrittenOutside != nil && s.stale() {
		StoreWrittenOutside()
	}
	Batch(func() {
		fn(s.ptr())
		if !s.diff() {
			return
		}
		if s.moved != nil {
			s.moved()
		}
		if s.parent != nil {
			lo, hi := s.span()
			s.parent.touched(s, lo, hi, s.kind.deep())
		}
	})
}

// Set replaces the value, as an Update assigning it.
func (s *Store[T]) Set(v T) { s.Update(func(p *T) { *p = v }) }

// Field returns the node of a part of the value, where fn finds it: a
// field, an element, or what a pointer in it points to. Readers of the
// part follow it alone, and its Update changes it in the store. fn runs
// again as the store changes, so that it finds the part where it is then;
// it must only find it. The node lasts as long as the component, branch
// or row making it.
func (s *Store[T]) Field[E any](fn func(v *T) *E) *Store[E] {
	f := &Store[E]{kind: kindOf[E](), parent: s}
	f.n.kind = kindSignal
	f.at = func() *E { return fn(s.ptr()) }
	f.remember()
	s.addKid(f)
	OnCleanup(func() { s.removeKid(f) })
	return f
}

// Select returns a memo of what fn derives from the value, which wakes
// its readers only when it changes (==): a label of a row, a count of a
// list. It computes again as the node changes, and lasts as long as the
// component, branch or row making it.
func (s *Store[T]) Select[V comparable](fn func(v *T) V) *Memo[V] {
	return NewMemo(func() V {
		track(&s.n)
		return fn(s.ptr())
	})
}

// SelectFunc is Select for values == does not compare: equal tells them
// unchanged, and with a nil equal every change wakes the readers.
func (s *Store[T]) SelectFunc[V any](fn func(v *T) V, equal func(a, b V) bool) *Memo[V] {
	return NewMemoFunc(func() V {
		track(&s.n)
		return fn(s.ptr())
	}, equal)
}

// ptr returns where the value is now. A part not there, a nil pointer
// a Field found, reads as the zero value.
func (s *Store[T]) ptr() *T {
	if s.at == nil {
		return &s.value
	}
	if p := s.at(); p != nil {
		return p
	}
	var zero T
	return &zero
}

// bump wakes the node's readers.
func (s *Store[T]) bump() {
	s.n.version++
	rt.epoch++
	for l := s.n.subs; l != nil; l = l.nextSub {
		mark(l.obs)
	}
}

// remember records the value as told.
func (s *Store[T]) remember() { s.rememberAt(s.ptr()) }

// rememberAt records *p, the value now, as told.
func (s *Store[T]) rememberAt(p *T) {
	if s.kind.deep() {
		return
	}
	s.snap = *p
	if s.kind.elem != nil {
		s.copyElem(p)
	}
	s.flags |= storeTold
}

// differs reports whether the value differs from what was told last.
func (s *Store[T]) differs() bool { return s.differsAt(s.ptr()) }

// differsAt reports whether *p, the value now, differs from what was told
// last.
func (s *Store[T]) differsAt(p *T) bool {
	if s.kind.deep() || s.flags&storeTold == 0 {
		return true
	}
	if s.kind.elem == nil {
		return any(*p) != any(s.snap)
	}
	// A pointer to a flat value: the pointer, or what it points to.
	if any(*p) != any(s.snap) {
		return true
	}
	q := *(*unsafe.Pointer)(unsafe.Pointer(p))
	if q == nil {
		return false
	}
	return !s.kind.elemEqual(q, s.buf)
}

// copyElem copies what *p, a pointer, points to into buf.
func (s *Store[T]) copyElem(p *T) {
	q := *(*unsafe.Pointer)(unsafe.Pointer(p))
	if q == nil {
		return
	}
	if s.buf == nil {
		s.buf = reflect.New(s.kind.elem).UnsafePointer()
	}
	reflect.NewAt(s.kind.elem, s.buf).Elem().Set(reflect.NewAt(s.kind.elem, q).Elem())
}

// diff tells the node's readers if its value changed, and diffs its kids:
// those of a flat value only when it changed, as they are parts of it.
func (s *Store[T]) diff() bool { return s.diffAt(s.ptr()) }

// diffAt is diff with p, where the value is now.
func (s *Store[T]) diffAt(p *T) bool {
	if s.flags&storeGone != 0 {
		return false
	}
	if !s.differsAt(p) {
		return false
	}
	s.rememberAt(p)
	s.bump()
	s.diffKids()
	return true
}

func (s *Store[T]) diffKids() {
	for i := 0; i < len(s.kids); i++ {
		s.kids[i].diff()
	}
}

// stale reports whether a part under the node changed with no Update:
// what development builds check as an Update starts.
func (s *Store[T]) stale() bool {
	if s.flags&storeGone != 0 {
		return false
	}
	if !s.kind.deep() {
		return s.differs()
	}
	for _, k := range s.kids {
		if k.stale() {
			return true
		}
	}
	return false
}

// span returns where the value is now.
func (s *Store[T]) span() (lo, hi uintptr) {
	lo = uintptr(unsafe.Pointer(s.ptr()))
	return lo, lo + s.kind.size
}

func (s *Store[T]) slotOf() int   { return s.slot }
func (s *Store[T]) setSlot(i int) { s.slot = i }
func (s *Store[T]) reaches() bool { return !s.kind.flat }

// touched is told that from, a kid, changed with an Update of its own,
// at lo to hi: the kids it may have changed too are diffed, and the node
// tells its readers and its parent in turn.
func (s *Store[T]) touched(from storeKid, lo, hi uintptr, deep bool) {
	for i := 0; i < len(s.kids); i++ {
		k := s.kids[i]
		if k == from {
			continue
		}
		if deep || k.reaches() {
			// The write may have gone through a pointer, or k may
			// reach what it wrote through one.
			k.diff()
			continue
		}
		if klo, khi := k.span(); klo < hi && lo < khi {
			k.diff()
		}
	}
	if s.flags&storeGone != 0 || !s.differs() {
		return
	}
	s.remember()
	s.bump()
	if s.moved != nil {
		s.moved()
	}
	if s.parent != nil {
		s.parent.touched(s, lo, hi, deep)
	}
}

func (s *Store[T]) addKid(k storeKid) {
	k.setSlot(len(s.kids))
	s.kids = append(s.kids, k)
}

// removeKid takes k out of the kids, putting the last in its place.
func (s *Store[T]) removeKid(k storeKid) {
	i, last := k.slotOf(), len(s.kids)-1
	if i > last || s.kids[i] != k {
		return
	}
	s.kids[i] = s.kids[last]
	s.kids[i].setSlot(i)
	s.kids[last] = nil
	s.kids = s.kids[:last]
}

// StoreView is what ui.ForStore registers on a store of a slice to keep its
// rows: an Update reaching the slice diffs it.
type StoreView interface {
	// Diff diffs the rows against the slice now, and reports whether
	// anything changed.
	Diff() bool
	// Span returns where the slice's elements are now.
	Span() (lo, hi uintptr)
	// Stale reports whether a row changed with no Update.
	Stale() bool
}

// View is a StoreView under the store of a slice, and the parent of the
// rows' nodes.
type View struct {
	v      StoreView
	parent storeParent
	slot   int
}

// AddView registers v under s, a store of a slice, until the current owner
// goes, and returns what its rows' nodes are under.
func AddView[T any](s *Store[T], v StoreView) *View {
	w := &View{v: v, parent: s}
	s.addKid(w)
	OnCleanup(func() { s.removeKid(w) })
	return w
}

func (w *View) diff() bool             { return w.v.Diff() }
func (w *View) span() (lo, hi uintptr) { return w.v.Span() }
func (w *View) stale() bool            { return w.v.Stale() }
func (w *View) slotOf() int            { return w.slot }
func (w *View) setSlot(i int)          { w.slot = i }
func (w *View) reaches() bool          { return true }

// touched is told that a row changed with its own Update: its siblings are
// parts of the same slice, which it did not write, and the store of the
// slice is told.
func (w *View) touched(from storeKid, lo, hi uintptr, deep bool) {
	w.parent.touched(w, lo, hi, deep)
}

// StoreKind is how a store tells that a value of a type changed.
type StoreKind struct {
	size uintptr
	// flat says == compares the whole value, and that nothing in it is
	// shared with other values: it holds no pointer, slice, map,
	// interface, channel or func.
	flat bool
	// elem, for a pointer to a flat type, is that type: the value
	// pointed to is compared, with elemEqual.
	elem      reflect.Type
	elemEqual func(a, b unsafe.Pointer) bool
}

// deep says the value holds what may change without == seeing it: every
// Update reaching it may have changed it.
func (k *StoreKind) deep() bool { return !k.flat && k.elem == nil }

// kindOf returns how stores tell values of T changed.
func kindOf[T any]() *StoreKind {
	return KindOf(reflect.TypeFor[T]())
}

// kinds are the kinds of the types stores were made for, by type: an
// app may make its stores on any goroutine, before it hands them to the
// UI's.
var (
	kindsMu sync.Mutex
	kinds   map[reflect.Type]*StoreKind
)

// KindOf returns how stores tell values of t changed.
func KindOf(t reflect.Type) *StoreKind {
	kindsMu.Lock()
	defer kindsMu.Unlock()
	if k := kinds[t]; k != nil {
		return k
	}
	k := &StoreKind{size: t.Size(), flat: flatType(t)}
	if !k.flat && t.Kind() == reflect.Pointer && flatType(t.Elem()) {
		k.elem = t.Elem()
		k.elemEqual = equalFunc(t.Elem())
	}
	if kinds == nil {
		kinds = map[reflect.Type]*StoreKind{}
	}
	kinds[t] = k
	return k
}

// flatType reports whether == compares values of t whole: they hold no
// pointer, slice, map, interface, channel or func.
func flatType(t reflect.Type) bool {
	switch t.Kind() {
	case reflect.Bool, reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64,
		reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64, reflect.Uintptr,
		reflect.Float32, reflect.Float64, reflect.Complex64, reflect.Complex128, reflect.String:
		return true
	case reflect.Array:
		return t.Len() == 0 || flatType(t.Elem())
	case reflect.Struct:
		for i := range t.NumField() {
			if !flatType(t.Field(i).Type) {
				return false
			}
		}
		return true
	}
	return false
}

// equalFunc returns == for values of t, a flat type, at two addresses:
// for what a pointer points to, which generic code cannot name.
func equalFunc(t reflect.Type) func(a, b unsafe.Pointer) bool {
	switch t.Kind() {
	case reflect.Bool, reflect.Int8, reflect.Uint8:
		return func(a, b unsafe.Pointer) bool { return *(*uint8)(a) == *(*uint8)(b) }
	case reflect.Int16, reflect.Uint16:
		return func(a, b unsafe.Pointer) bool { return *(*uint16)(a) == *(*uint16)(b) }
	case reflect.Int32, reflect.Uint32:
		return func(a, b unsafe.Pointer) bool { return *(*uint32)(a) == *(*uint32)(b) }
	case reflect.Int, reflect.Uint, reflect.Int64, reflect.Uint64, reflect.Uintptr:
		if t.Size() == 4 {
			return func(a, b unsafe.Pointer) bool { return *(*uint32)(a) == *(*uint32)(b) }
		}
		return func(a, b unsafe.Pointer) bool { return *(*uint64)(a) == *(*uint64)(b) }
	case reflect.Float32:
		return func(a, b unsafe.Pointer) bool { return *(*float32)(a) == *(*float32)(b) }
	case reflect.Float64:
		return func(a, b unsafe.Pointer) bool { return *(*float64)(a) == *(*float64)(b) }
	case reflect.Complex64:
		return func(a, b unsafe.Pointer) bool { return *(*complex64)(a) == *(*complex64)(b) }
	case reflect.Complex128:
		return func(a, b unsafe.Pointer) bool { return *(*complex128)(a) == *(*complex128)(b) }
	case reflect.String:
		return func(a, b unsafe.Pointer) bool { return *(*string)(a) == *(*string)(b) }
	case reflect.Array:
		n, size := t.Len(), t.Elem().Size()
		if n == 0 {
			return func(a, b unsafe.Pointer) bool { return true }
		}
		eq := equalFunc(t.Elem())
		return func(a, b unsafe.Pointer) bool {
			for i := range n {
				if !eq(unsafe.Add(a, uintptr(i)*size), unsafe.Add(b, uintptr(i)*size)) {
					return false
				}
			}
			return true
		}
	case reflect.Struct:
		type field struct {
			off uintptr
			eq  func(a, b unsafe.Pointer) bool
		}
		var fields []field
		for i := range t.NumField() {
			f := t.Field(i)
			if f.Name == "_" {
				continue // == skips blank fields
			}
			fields = append(fields, field{f.Offset, equalFunc(f.Type)})
		}
		return func(a, b unsafe.Pointer) bool {
			for _, f := range fields {
				if !f.eq(unsafe.Add(a, f.off), unsafe.Add(b, f.off)) {
					return false
				}
			}
			return true
		}
	}
	panic("reactive: equalFunc of a type that is not flat")
}
