package ui

import "github.com/egoist/mygo/internal/reactive"

// Signal holds a value that the elements and memos reading it follow.
// Get reads it, and subscribes what is being bound or computed; Set
// changes it, waking what reads it, once per batch of changes. The zero
// Signal holds the zero value, ready to use as a field of a model kept by
// pointer: each of its Sets wakes what reads it, as NewSignalFunc(v,
// nil)'s; NewSignal's compares with ==. It must not be copied once used.
//
// Its methods (go doc github.com/egoist/mygo/internal/reactive.Signal tells more):
//
//	Get() T                 the value, subscribing the binding, memo or effect running
//	Peek() T                the value, subscribing nothing
//	Set(v T)                changes the value, waking what reads it
//	Update(fn func(T) T)    sets the value to what fn returns of it
//	Notify()                wakes what reads it, for a value changed in place
//	Any() any               the value as an any, read as Get reads it
//	Format(f, verb)         prints it as its value: fmt.Sprintf("%d", count)
//	OwnedWrite() *Signal[T] lets a component's body, a memo or an effect write it
type Signal[T any] = reactive.Signal[T]

// Memo is a value derived from signals and other memos, computed when
// read after what it read changed, and only then. What reads it follows
// it only when its value changes.
//
// A memo is also writable: Set gives it a value of its own until what it
// read changes, when it computes again. That is a value derived from
// others that the user may edit: the text of a field seeded from the
// document, or a selection that a new list resets.
//
// Its methods (go doc github.com/egoist/mygo/internal/reactive.Memo tells more):
//
//	Get() T          the value, computed if what it read changed, subscribing what runs
//	Peek() T         the value, computed if needed, subscribing nothing
//	Set(v T)         gives it a value of its own until what it read changes
//	Any() any        the value as an any, read as Get reads it
//	Format(f, verb)  prints it as its value
type Memo[T any] = reactive.Memo[T]

// Reader is a signal or a memo, with their methods
//
//	Get() T   the value, subscribing what runs
//	Peek() T  the value, subscribing nothing
type Reader[T any] = reactive.Reader[T]

// Selector tells many readers whether a source equals their key, waking
// only those whose answer changed: when the selection of a list moves,
// two rows change, not all of them. Its method:
//
//	Is(k K) bool  whether the source equals k, subscribing to that answer alone
type Selector[K comparable] = reactive.Selector[K]

// Store holds a plain Go value, a struct, a slice of records or a
// server's reply, whose parts readers follow one by one, as Solid 2's
// stores. Update edits the value in place, as a draft, and then diffs the
// data, never the views: the parts that readers asked for (Field, and the
// rows ForStore keeps) are compared with what they last told, and only those
// that changed wake their readers. Select derives a value from a part,
// waking its readers only when the value changes.
//
//	st := ui.NewStore(Model{})
//	st.Update(func(m *Model) { m.Todos = append(m.Todos, t) })
//	ui.Textf("%d left", st.Select(func(m *Model) int { return left(m.Todos) }))
//
// A part tells that it changed by == when its type holds no pointer,
// slice, map, interface, channel or func, and by == of what it points to
// when it is a pointer to such a type; a part of any other type, as the
// model itself, may have changed on every Update that reaches it, and its
// Selects cut off by their values. A type with an Equal method, func (T)
// Equal(T) bool, other than a pointer, is compared with it instead,
// against a shallow copy of the value last told. Reads are tracked as a signal's: Get
// and Selects in a component's body read once, and are reported in
// development. A part that a view reads, changed outside Update through
// a pointer or a slice a read handed out, is reported as the next Update
// starts. The zero Store holds the zero value, ready to use as a field
// of a model kept by pointer (&App{}), and must not be copied once used
// (go vet reports a copy). See docs/ui/data.md.
//
// Its methods (go doc github.com/egoist/mygo/internal/reactive.Store tells more):
//
//	Get() T                       the value, subscribing what runs to it
//	Peek() T                      the value, subscribing nothing
//	Set(v T)                      replaces the value, as an Update assigning it
//	Update(fn func(v *T))         edits the value in place, waking the readers of what changed
//	Field[E](fn) *Store[E]        the store of a part of the value, which fn finds
//	Select[V](fn) *Memo[V]        a memo of what fn derives, waking when it changes (==)
//	SelectFunc[V](fn, equal)      Select for values == does not compare
type Store[T any] = reactive.Store[T]

// NewStore returns a store holding v.
func NewStore[T any](v T) *Store[T] { return reactive.NewStore(v) }

// Reconcile makes *dst hold src's entries in src's order, matched with
// those of *dst by key, as Solid 2's reconcile(value, key): an entry whose
// key was there keeps its identity, a pointer staying the one it was and
// taking the new value only where it differs, so that what reads an
// unchanged entry wakes for nothing. It is for data fetched again and
// replaced wholesale, in a store's Update:
//
//	st.Update(func(m *Model) { ui.Reconcile(&m.Todos, fresh, todoID) })
func Reconcile[E any, K comparable](dst *[]E, src []E, key func(E) K) {
	reactive.Reconcile(dst, src, key)
}

// ReconcileByIndex is Reconcile matching entries by their position, as
// Solid 2's reconcile(value, null): for data of a fixed shape that
// changes in place, as a dashboard's.
func ReconcileByIndex[E any](dst *[]E, src []E) { reactive.ReconcileByIndex(dst, src) }

// NewSignal returns a signal holding v. Setting an equal value (==) wakes
// nothing.
func NewSignal[T comparable](v T) *Signal[T] { return reactive.NewSignal(v) }

// NewSignalFunc returns a signal holding v, of a type == does not compare,
// as a slice: Set wakes nothing when equal reports the values equal, and
// with a nil equal every Set wakes what reads it.
func NewSignalFunc[T any](v T, equal func(a, b T) bool) *Signal[T] {
	return reactive.NewSignalFunc(v, equal)
}

// NewMemo returns a memo of fn, which lasts as long as the element or
// component making it.
func NewMemo[T comparable](fn func() T) *Memo[T] { return reactive.NewMemo(fn) }

// NewMemoFunc is NewMemo for values == does not compare.
func NewMemoFunc[T any](fn func() T, equal func(a, b T) bool) *Memo[T] {
	return reactive.NewMemoFunc(fn, equal)
}

// NewSelector returns a selector of src.
func NewSelector[K comparable](src Reader[K]) *Selector[K] { return reactive.NewSelector(src) }

// Effect runs fn now and again whenever what it read changes, for as long
// as the component making it lasts: an effect in one step, which reads
// and acts at once. Watch, which reads in one step and acts in another,
// is the effect to reach for first: what its apply reads is not followed,
// and its apply may write signals. Effect is for work that reads as it
// goes, as drawing a value to something outside the window; it may not
// write signals (in development a write there is reported), and when it
// reads an Async not ready it stops there, part done, and runs again as
// the value lands. What an element shows is bound with its properties
// instead. Made in a window, fn runs with the window's context current
// (Current).
func Effect(fn func()) {
	var e *reactive.Effect
	if c := top; c != &outside {
		e = reactive.NewEffect(func() {
			defer c.enter()()
			fn()
		})
	} else {
		e = reactive.NewEffect(fn)
	}
	if reportStatic != nil && e.Static() {
		reportStatic("an Effect")
	}
}

// reportStatic, set in development builds (the inspector) and Tester, is
// told of a Watch or Effect whose first run read no signal: it depends on
// nothing, and nothing will run it again. what names it. Bindings of
// element properties are not reported: a style that depends on a plain
// value fixed as the element is made (if header { … }) is a function of
// constants, and fine.
var reportStatic func(what string)

// Watch runs compute now and whenever what it reads changes, and apply
// with compute's value and the one before it, now and whenever the value
// changes (==): an effect in two steps, compute tracked and apply
// untracked. It is the effect to reach for first: for following a value
// with work that must not subscribe to what it reads, as writing a
// document's title to the window, scrolling to the item chosen, or
// setting a signal from another, which apply may do as a handler does
// (compute only reads). While compute reads an Async not ready, apply
// does not run: it runs once the value lands. What apply makes, as with
// Show's branches, goes before it runs again and with the component;
// compute only reads. Made in a window, both run with the window's
// context current (Current). The first apply's prev is the zero value.
func Watch[T comparable](compute func() T, apply func(v, prev T)) {
	var w *reactive.Watch[T]
	if c := top; c != &outside {
		w = reactive.NewWatchComparable(func() T {
			defer c.enter()()
			return compute()
		}, func(v, prev T) {
			defer c.enter()()
			apply(v, prev)
		})
	} else {
		w = reactive.NewWatchComparable(compute, apply)
	}
	if reportStatic != nil && w.Static() {
		reportStatic("a Watch")
	}
}

// WatchFunc is Watch for values == does not compare: apply runs when
// equal says the value changed, and with a nil equal every time compute
// runs, as for a slice changed in place.
func WatchFunc[T any](compute func() T, apply func(v, prev T), equal func(a, b T) bool) {
	watch(compute, apply, equal)
}

func watch[T any](compute func() T, apply func(v, prev T), equal func(a, b T) bool) {
	var w *reactive.Watch[T]
	if c := top; c != &outside {
		w = reactive.NewWatch(func() T {
			defer c.enter()()
			return compute()
		}, func(v, prev T) {
			defer c.enter()()
			apply(v, prev)
		}, equal)
	} else {
		w = reactive.NewWatch(compute, apply, equal)
	}
	if reportStatic != nil && w.Static() {
		reportStatic("a Watch")
	}
}

// Untrack runs fn without following what it reads.
func Untrack[T any](fn func() T) T { return reactive.Untrack(fn) }

// OnCleanup runs fn when the component, branch or row being made goes.
func OnCleanup(fn func()) { reactive.OnCleanup(fn) }

// asyncValue is an *Async as the switches over the *Value constraints
// find it, in their default case (bindAsync, asyncRead): an interface of
// methods no other type has, rather than a case of its type. A case of
// *Async[T] would keep its methods and dictionary in every app, a case of
// an interface keeps the compiler from dropping the cases a plain value
// cannot match, and an interface of Get would keep every Get method of
// the program (http.Header's, a Memo's…). A default case is linked in
// every app: it calls what is not generic, and what binds the Async is
// its method, linked only in apps that make one.
type asyncValue interface {
	// bindTo calls set, a func(T), with the value now and as it changes,
	// and reports whether set is one.
	bindTo(set any) bool
	// reader returns Get, a func() T.
	reader() any
}

// bindAsync binds v with set, a func(T), when v is an *Async of T, and
// reports whether it did.
func bindAsync(v any, set any) bool {
	a, ok := v.(asyncValue)
	return ok && a.bindTo(set)
}

// asyncRead returns how to read v, a func() T, when v is an *Async, else
// nil.
func asyncRead(v any) any {
	if a, ok := v.(asyncValue); ok {
		return a.reader()
	}
	return nil
}

// anyReader is a signal or memo of any type, as Textf's arguments.
type anyReader interface{ Any() any }

// StringValue is what a string property takes: a string, a function
// returning one, or a signal, memo or Async of one. A string makes no
// binding.
type StringValue interface {
	~string | func() string | *Signal[string] | *Memo[string] | *Async[string]
}

// BoolValue is what a bool property takes, as StringValue is.
type BoolValue interface {
	~bool | func() bool | *Signal[bool] | *Memo[bool] | *Async[bool]
}

// FloatValue is what a number property takes, as StringValue is.
type FloatValue interface {
	~float32 | ~float64 | ~int | func() float64 | *Signal[float64] | *Memo[float64] | *Async[float64]
}

// bindValue calls set with v's value now and whenever it changes. A plain
// value makes no binding.
func bindValue[T comparable](v any, set func(T)) {
	switch x := v.(type) {
	case func() T:
		reactive.Bind(x, set)
	case *reactive.Signal[T]:
		reactive.Bind(x.Get, set)
	case *reactive.Memo[T]:
		reactive.Bind(x.Get, set)
	case T:
		set(x)
	default:
		bindAsync(v, set)
	}
}

// follow runs fn now and whenever what it reads changes, for as long as
// the component making it lasts: a binding of a value given as a
// function, a signal or a memo, as bindValue makes, without an instance
// of reactive's generic types for the value's type, which every app
// calling a generic constructor with a constant would link (Image, Icon).
// fn reads the value tracked, and sets it untracked.
func follow(fn func()) { reactive.NewEffect(fn) }

// untracked runs fn without tracking what it reads.
func untracked(fn func()) {
	reactive.Untrack(func() struct{} { fn(); return struct{}{} })
}

// bindString binds a StringValue.
func bindString[V StringValue](v V, set func(string)) {
	switch x := any(v).(type) {
	case string:
		// A message a body said: in a binding saying it again as the
		// app's language changes.
		if sayAgain != nil {
			if say := sayAgain(x); say != nil {
				reactive.Bind(say, set)
				return
			}
		}
		set(x)
	case func() string, *Signal[string], *Memo[string]:
		bindValue(x, set)
	default:
		if bindAsync(x, set) {
			return
		}
		// A named string type.
		set(anyString(x))
	}
}

// bindBool binds a BoolValue.
func bindBool[V BoolValue](v V, set func(bool)) {
	switch x := any(v).(type) {
	case bool:
		set(x)
	case func() bool, *Signal[bool], *Memo[bool]:
		bindValue(x, set)
	default:
		if bindAsync(x, set) {
			return
		}
		set(anyBool(x))
	}
}

// bindFloat binds a FloatValue.
func bindFloat[V FloatValue](v V, set func(float64)) {
	switch x := any(v).(type) {
	case float32:
		set(float64(x))
	case float64:
		set(x)
	case int:
		set(float64(x))
	case func() float64, *Signal[float64], *Memo[float64]:
		bindValue(x, set)
	default:
		if bindAsync(x, set) {
			return
		}
		set(anyFloat(x))
	}
}
