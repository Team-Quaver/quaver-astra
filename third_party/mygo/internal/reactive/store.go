package reactive

import (
	"reflect"
	"sync"
	"unsafe"
)

// noCopy has go vet's copylocks check report a copy of a store: a node
// of the graph, whose readers and parts link to its address, so that a
// copy would share its links. Of no size, it adds nothing to the struct,
// nor methods to the program. (A Signal has none: every app has signals,
// and the field would add to each one's type.)
type noCopy = [0]sync.Mutex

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
// cutting off. A type with an Equal method, func (T) Equal(T) bool, other
// than a pointer, is compared with it, against a shallow copy of the value
// last told.
//
// The zero Store is ready to use, holding the zero value, as a field of a
// struct the app keeps by pointer, as a sync.Mutex is: reads of it write
// nothing, and its first Update or Field, on the UI's goroutine as every
// write is, finds how its type compares. Readers and parts link to its
// address, so it must not be copied once used (go vet reports a copy).
// ElementSource is a row of ui.ForStore over a store of a slice: it
// supplies where the row's item is now and hears when the row's own
// Update changed it, without per-row closure allocations.
type ElementSource[T any] interface {
	ElemPtr() *T
	ElemMoved()
}

type Store[T any] struct {
	_ noCopy
	n sourceNode
	// value is a root's value, or the item of a row of ui.ForStore over a
	// plain list, or a part that went (detach), frozen.
	value T
	// snap is the value last told, for flat types and pointers to them;
	// buf holds a copy of what a pointer pointed to.
	snap T
	// at returns where a part of another store's value is now; nil for
	// what holds its value. elem is the zero-closure row host used by
	// InitElement.
	at   func() *T
	elem ElementSource[T]
	buf  unsafe.Pointer
	// kind is nil only in a zero Store not yet written (ready).
	kind *StoreKind
	// same tells an item from the last, for items of a deep type.
	same func(a, b T) bool

	parent storeParent
	kids   []storeKid
	// slot is the node's index in its parent's kids.
	slot  int32
	flags storeFlags
	// moved, for a row's node made with NewElement, is told after its own
	// Update changed it, for ui.ForStore to check its key.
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
	// stale reports whether the part changed with no Update.
	stale() bool
	// slotOf and setSlot are the kid's index in its parent's kids.
	slotOf() int
	setSlot(i int)
}

// storeParent is what a node tells when its own Update changed it.
type storeParent interface {
	touched(from storeKid)
	// moving reports whether a ui.ForStore the node is under has rows to
	// place again. No Update diffs them until they are, so that what a
	// node under it was told last may be older than the last Update.
	moving() bool
}

// StoreWrittenOutside, when set, is called when Update finds that a part
// of the store that something reads changed since the last Update: it was
// written outside Update, through a pointer or a slice a read handed
// out, and nothing was told. ui sets it in development builds and Tester.
var StoreWrittenOutside func()

// NewStore returns a store holding v. A zero Store holds the zero value.
func NewStore[T any](v T) *Store[T] {
	s := &Store[T]{value: v, kind: kindOf[T]()}
	s.n.kind = kindSignal
	s.remember()
	return s
}

// InitItem initializes a fresh zero embedded Store in place as the read-only
// item store of a ui.ForStore row over a plain slice, as NewItem does.
func InitItem[T any](s *Store[T], v T, kind *StoreKind, same func(a, b T) bool) {
	s.value = v
	s.kind = kind
	s.same = same
	s.flags = storeReadOnly
	s.n.kind = kindSignal
	s.remember()
}

// NewItem returns the store of a row of ui.ForStore over a list that is not a
// store: read-only, changed by SetItem as the list changes. same tells
// an item from the last when its type is deep.
func NewItem[T any](v T, kind *StoreKind, same func(a, b T) bool) *Store[T] {
	s := &Store[T]{}
	InitItem(s, v, kind, same)
	return s
}

// SetItem gives an item's store its new value, waking its readers if it
// changed. The store takes v even when its Equal says it did not, waking
// nothing: reads give the item as it is.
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

// InitElement initializes a fresh zero embedded Store in place as a row of
// ui.ForStore over a store of a slice, reading its address and reporting
// moves through src without per-row closure allocations.
func InitElement[T any](s *Store[T], view *View, src ElementSource[T], kind *StoreKind) {
	s.elem = src
	s.kind = kind
	if view != nil {
		s.parent = view
	}
	s.n.kind = kindSignal
	s.remember()
}

// NewElement returns the node of a row of ui.ForStore over a store of a slice:
// at returns where its item is, moved is told when its own Update changed
// it, and view, which AddView returned, is its parent.
func NewElement[T any](view *View, at func() *T, kind *StoreKind, moved func()) *Store[T] {
	s := &Store[T]{at: at, kind: kind, moved: moved}
	if view != nil {
		s.parent = view
	}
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
// reads give it, and Update does nothing. For NewElement stores, moved is
// preserved so a later Attach still reports moves.
func Detach[T any](s *Store[T], last T) {
	s.value = last
	s.at = nil
	s.elem = nil
	s.flags |= storeGone
}

// DetachLast freezes s, a row's node made with InitElement whose row went,
// with its last remembered value (snap for flat/Eq/pointer types, or value for
// deep types): reads give it, and Update does nothing.
func DetachLast[T any](s *Store[T]) {
	if s.flags&storeTold != 0 {
		s.value = s.snap
	}
	s.at = nil
	s.elem = nil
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

// AttachSource brings back s, a row's node made with InitElement and
// detached as its row went, which came back.
func AttachSource[T any](s *Store[T], src ElementSource[T]) {
	s.elem = src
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
	offMain(true)
	if inOwned() {
		checkWrite(&s.n)
	}
	if s.flags&storeGone != 0 {
		return
	}
	if s.flags&storeReadOnly != 0 {
		panic("ui: Update of the item of a ForStore over a list that is not a store: change the list")
	}
	if s.elem != nil && s.elem.ElemPtr() == nil {
		return
	}
	s.ready()
	if StoreWrittenOutside != nil && !s.moving() && s.stale() {
		StoreWrittenOutside()
	}
	enterBatch()
	defer exitBatch()
	if s.flags&storeGone != 0 {
		return
	}
	var p *T
	if s.elem != nil {
		p = s.elem.ElemPtr()
		if p == nil {
			return
		}
	} else {
		p = s.ptr()
	}
	fn(p)
	if !s.diff() && !s.moving() {
		return
	}
	if s.elem != nil {
		s.elem.ElemMoved()
	} else if s.moved != nil {
		s.moved()
	}
	if s.parent != nil {
		s.parent.touched(s)
	}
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
	s.ready()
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

// ready readies a zero Store for a write or a part: it finds how its
// type compares, and takes its value, the zero value, as told. Reads
// need nothing of it, and write nothing.
func (s *Store[T]) ready() {
	if s.kind == nil {
		s.kind = kindOf[T]()
		s.remember()
	}
}

// ptr returns where the value is now. A part not there (a nil pointer a Field
// found) reads as the zero value; an ElementSource whose row left the slice
// before DetachLast still reads a copy of its last remembered value so reads
// do not see zero (nor can child Field writes corrupt snap).
func (s *Store[T]) ptr() *T {
	if s.flags&storeGone != 0 {
		return &s.value
	}
	if s.elem != nil {
		if p := s.elem.ElemPtr(); p != nil {
			return p
		}
		var v T
		if s.flags&storeTold != 0 {
			v = s.snap
		} else {
			v = s.value
		}
		return &v
	}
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
	switch s.kind.cmp {
	case cmpDeep:
		if s.elem != nil {
			s.value = *p
		}
		return
	case cmpElem:
		s.copyElem(p)
	}
	s.snap = *p
	s.flags |= storeTold
}

// differs reports whether the value differs from what was told last.
func (s *Store[T]) differs() bool { return s.differsAt(s.ptr()) }

// differsAt reports whether *p, the value now, differs from what was told
// last.
func (s *Store[T]) differsAt(p *T) bool {
	if s.flags&storeTold == 0 {
		// Never told, as a node of a deep value.
		return true
	}
	switch s.kind.cmp {
	case cmpFlat:
		return any(*p) != any(s.snap)
	case cmpEq:
		return !s.kind.eq(unsafe.Pointer(p), unsafe.Pointer(&s.snap))
	case cmpDeep:
		return true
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
func (s *Store[T]) diff() bool {
	if s.flags&storeGone != 0 {
		return false
	}
	if s.elem != nil {
		p := s.elem.ElemPtr()
		if p == nil {
			return false
		}
		return s.diffAt(p)
	}
	return s.diffAt(s.ptr())
}

// diffAt is diff with p, where the value is now.
func (s *Store[T]) diffAt(p *T) bool {
	if s.flags&storeGone != 0 {
		return false
	}
	if !s.differsAt(p) {
		if s.kind.cmp == cmpEq {
			// Its Equal may not read what its parts are.
			s.rememberAt(p)
			s.diffKids()
		}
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
	if s.flags&storeGone != 0 || (s.elem != nil && s.elem.ElemPtr() == nil) {
		return false
	}
	if s.kind.eq != nil && s.differs() {
		return true
	}
	if s.kind.flat || s.kind.elem != nil {
		return s.differs()
	}
	for _, k := range s.kids {
		if k.stale() {
			return true
		}
	}
	return false
}

func (s *Store[T]) slotOf() int   { return int(s.slot) }
func (s *Store[T]) setSlot(i int) { s.slot = int32(i) }
func (s *Store[T]) moving() bool  { return s.parent != nil && s.parent.moving() }

// touched is told that from, a kid, changed with an Update of its own:
// the other kids are diffed, and the node tells its readers and its
// parent in turn. Where a write reached does not tell which kids it
// changed: one may be found through what was written, as the item an
// index picks, or share memory with it through a pointer.
func (s *Store[T]) touched(from storeKid) {
	if s.flags&storeGone == 0 && s.elem != nil && s.elem.ElemPtr() == nil {
		return
	}
	for i := 0; i < len(s.kids); i++ {
		if k := s.kids[i]; k != from {
			k.diff()
		}
	}
	if s.flags&storeGone != 0 || !s.differs() && !s.moving() {
		return
	}
	s.remember()
	s.bump()
	if s.elem != nil {
		s.elem.ElemMoved()
	} else if s.moved != nil {
		s.moved()
	}
	if s.parent != nil {
		s.parent.touched(s)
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
	// Stale reports whether a row changed with no Update.
	Stale() bool
	// Moving reports whether the rows are to be placed again.
	Moving() bool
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
	s.ready()
	w := &View{v: v, parent: s}
	s.addKid(w)
	OnCleanup(func() { s.removeKid(w) })
	return w
}

func (w *View) diff() bool    { return w.v.Diff() }
func (w *View) stale() bool   { return w.v.Stale() }
func (w *View) moving() bool  { return w.v.Moving() || w.parent.moving() }
func (w *View) slotOf() int   { return w.slot }
func (w *View) setSlot(i int) { w.slot = i }

// touched is told that a row changed with its own Update: its siblings are
// parts of the same slice, which it did not write, and the store of the
// slice is told.
func (w *View) touched(from storeKid) { w.parent.touched(w) }

// StoreKind is how a store tells that a value of a type changed.
type StoreKind struct {
	// flat says == compares the whole value, and that nothing in it is
	// shared with other values: it holds no pointer, slice, map,
	// interface, channel or func.
	flat bool
	// elem, for a pointer to a flat type, is that type: the value
	// pointed to is compared, with elemEqual.
	elem      reflect.Type
	elemEqual func(a, b unsafe.Pointer) bool
	// eq is the type's Equal method, func (T) Equal(T) bool, at two
	// addresses: what the store compares with, against a shallow copy.
	eq func(a, b unsafe.Pointer) bool
	// cmp is how a node tells its value changed, of the above, found
	// once: a node of a list's row tells it on every Update.
	cmp storeCmp
}

// storeCmp is how a node tells that its value changed.
type storeCmp uint8

const (
	// cmpDeep: it may have, on every Update that reaches it.
	cmpDeep storeCmp = iota
	// cmpFlat: by ==.
	cmpFlat
	// cmpElem: a pointer to a flat value, by == and what it points to.
	cmpElem
	// cmpEq: by its Equal method, against a shallow copy.
	cmpEq
)

// deep says the value holds what may change without == or its Equal
// seeing it: every Update reaching it may have changed it.
func (k *StoreKind) deep() bool { return k.cmp == cmpDeep }

// Flat reports whether values of the type are flat (no pointers, slices,
// maps, interfaces, channels, or funcs) and compared strictly by == with
// no custom Equal method.
func (k *StoreKind) Flat() bool { return k.cmp == cmpFlat }

// equaler is a type with an Equal method, as time.Time's.
type equaler[T any] interface{ Equal(T) bool }

// equalMethod returns T's Equal method at two addresses, or nil for a
// type without one, and for a pointer: a shallow copy of a pointer is the
// same pointer, so its Equal would compare what it points to with itself
// and never see a write through it. It is called on a pointer to the
// value (the method set of *T has T's methods too), which boxes nothing.
func equalMethod[T any]() func(a, b unsafe.Pointer) bool {
	if reflect.TypeFor[T]().Kind() == reflect.Pointer {
		return nil
	}
	if _, ok := any((*T)(nil)).(equaler[T]); ok {
		return func(a, b unsafe.Pointer) bool { return any((*T)(a)).(equaler[T]).Equal(*(*T)(b)) }
	}
	return nil
}

// kinds are the kinds of the types stores were made for, by type: an
// app may make its stores on any goroutine, before it hands them to the
// UI's.
var (
	kindsMu sync.Mutex
	kinds   map[reflect.Type]*StoreKind
)

// kindOf is KindOf.
func kindOf[T any]() *StoreKind { return KindOf[T]() }

// KindOf returns how stores tell values of T changed.
func KindOf[T any]() *StoreKind {
	t := reflect.TypeFor[T]()
	kindsMu.Lock()
	defer kindsMu.Unlock()
	if k := kinds[t]; k != nil {
		return k
	}
	k := &StoreKind{flat: flatType(t), eq: equalMethod[T]()}
	if !k.flat && t.Kind() == reflect.Pointer && flatType(t.Elem()) {
		k.elem = t.Elem()
		k.elemEqual = equalFunc(t.Elem())
	}
	switch {
	case k.eq != nil:
		k.cmp = cmpEq
	case k.flat:
		k.cmp = cmpFlat
	case k.elem != nil:
		k.cmp = cmpElem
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
