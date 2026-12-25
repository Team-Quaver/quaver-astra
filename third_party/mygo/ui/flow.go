package ui

import (
	"fmt"
	"reflect"
	"slices"

	"github.com/egoist/mygo/internal/reactive"
)

// group makes a group node: what Show, For and Dynamic make goes in it,
// laid out in its place in its parent. What makes it runs again as
// signals change, which may be after the group went, with an element
// Remove took out, and its id went to another node: the Element tells
// whether it is still there (Element.node), and once it is not, what
// runs stops, without touching the node that has its id.
func (c *Context) group() Element { return c.add(kindGroup) }

// clearGroup removes what a group holds: at once, or, for what has an
// Exit, once it went there.
func (e *engine) clearGroup(id nodeID) {
	for k := e.n(id).first; k != 0; {
		next := e.n(k).next
		if e.n(k).flags&flagExiting == 0 {
			e.depart(k)
		}
		k = next
	}
}

// depart takes id out of the view: at once, or, where it has an Exit,
// once it went there, and reports whether it stays as it leaves.
func (e *engine) depart(id nodeID) bool {
	if e.motion != nil && (e.hasExit || e.matches != nil) {
		return e.motion.leave(e, id)
	}
	e.remove(id)
	return false
}

// nextLive returns the sibling after id that is not leaving.
func (e *engine) nextLive(id nodeID) nodeID {
	c := e.n(id).next
	for c != 0 && e.n(c).flags&flagExiting != 0 {
		c = e.n(c).next
	}
	return c
}

// boolReader returns a function reading a BoolValue, and whether it
// changes at all.
func boolReader[V BoolValue](v V) (func() bool, bool) {
	switch x := any(v).(type) {
	case bool:
		return func() bool { return x }, false
	case func() bool:
		m := reactive.NewMemo(x)
		return m.Get, true
	case *Signal[bool]:
		return x.Get, true
	case *Memo[bool]:
		return x.Get, true
	}
	if get, ok := asyncRead(v).(func() bool); ok {
		return get, true
	}
	b := anyBool(v)
	return func() bool { return b }, false
}

// Show makes the elements then makes while cond is true, and those of
// otherwise, if given, while it is false. When cond changes, what the
// other branch made goes, and the branch's elements are made anew.
func Show[V BoolValue](cond V, then func(), otherwise ...func()) {
	c := here()
	g := c.group()
	id := g.id
	e := c.e
	read, changes := boolReader(cond)
	branch := func(on bool) func() {
		if on {
			return then
		}
		if len(otherwise) > 0 {
			return otherwise[0]
		}
		return nil
	}
	if !changes {
		if fn := branch(read()); fn != nil {
			c.in(id, 0, fn)
		}
		return
	}
	e.n(id).grp |= groupBoundary
	var shown *reactive.Owner
	dispose := func() {
		if shown != nil {
			shown.Dispose()
			shown = nil
		}
	}
	reactive.OnCleanup(dispose)
	alive := func() bool {
		if g.Valid() {
			return true
		}
		dispose()
		return false
	}
	// apply runs as cond changes, and again after a branch panicked (an
	// Errored's reset), with the same value: either way what the group
	// holds goes, the other branch or what the one that panicked made.
	// The old elements leave before their owner's cleanups run, so blur
	// and hover handlers run while what they are made of still works.
	watchWhile(alive, read, func(on, _ bool) {
		old := shown
		shown = nil
		func() {
			if old != nil {
				defer old.Dispose()
			}
			e.clearGroup(id)
		}()
		if fn := branch(on); fn != nil {
			o := reactive.NewRoot()
			shown = o
			o.Run(func() { c.in(id, 0, fn) })
		}
	}, func(a, b bool) bool { return a == b })
}

// watchWhile is reactive.NewWatch for what works on an element, a group
// of a Show or For, or a list: once alive reports the element gone, when
// what compute reads changes, the watch stops, and what apply made goes
// with it, rather than working on an id that may be another element's
// by then (#3045).
func watchWhile[T any](alive func() bool, compute func() T, apply func(v, prev T), equal func(a, b T) bool) {
	var w *reactive.Watch[T]
	w = reactive.NewWatch(func() T {
		if w != nil && !alive() {
			w.Dispose()
			var zero T
			return zero
		}
		return compute()
	}, apply, equal)
}

// Dynamic makes elements with fn, and makes them anew whenever what fn
// read as it made them changes: for a part of a view easier written with
// plain if and for over signals than with Show and For. A run that reads
// an Async not ready, or panics, makes nothing: what the last run made
// stays until a run goes through.
//
// Every signal fn reads makes it run again, those read only to make the
// elements inside too (a window's size for an Enter pose): each change
// makes them all anew, and what showed plays its Exit. Read such values
// in bindings (Style with a func, Text with a signal), or follow only
// what decides what to show with DynamicOn.
func Dynamic(fn func()) {
	d := newDynamic(true)
	d.effect = reactive.NewEffect(func() {
		if !d.stopped() {
			d.run(fn)
		}
	})
}

// DynamicOn makes elements with fn given what key returns, and makes them
// anew only when that changes: key is tracked, fn is not, as a view's
// body. It is Dynamic for when what fn reads to make the elements, a
// window's size for an Enter pose or a value shown once, must not remake
// them; such reads made in fn are reported as untracked in development,
// as in any body: Peek them, or bind them.
//
//	ui.DynamicOn(page.Get, func(p Page) {
//		switch p {
//		case Home:
//			homeView()
//		case Settings:
//			settingsView()
//		}
//	})
//
// A key Go can't compare, as a slice in an any, or one not equal to
// itself, as a NaN, is the same key as another printing the same.
func DynamicOn[K comparable](key func() K, fn func(K)) {
	dynamicOnKey(key, fn, sameDynamicKey[K])
}

// DynamicOnFunc is DynamicOn for keys == does not compare, as a slice of
// ids: fn makes the elements anew when equal says the key changed, and
// with a nil equal whenever what key read changes.
//
//	ui.DynamicOnFunc(selected.Get, func(ids []string) {
//		detailsView(ids)
//	}, slices.Equal)
func DynamicOnFunc[K any](key func() K, fn func(K), equal func(a, b K) bool) {
	same := equal
	if equal != nil {
		// What equal reads is not what key does.
		same = func(a, b K) bool { return reactive.Untrack(func() bool { return equal(a, b) }) }
	}
	dynamicOnKey(key, fn, same)
}

// dynamicOnKey is DynamicOn with same telling a key unchanged, or with a
// nil same none. The memo follows whether the key changed, not the key:
// one Memo[bool] for every key type, which every app of native UI has,
// where a Memo[K] was stenciled for each (a few KB of code and tables a
// type, and apps key remade parts by small structs of what they depend
// on, dozens of types).
func dynamicOnKey[K any](key func() K, fn func(K), same func(a, b K) bool) {
	var last K
	read, flip := false, false
	var keyed func(d *dynamic)
	if inspectorBuilt {
		var prev K
		keyed = func(d *dynamic) {
			if d.shown != nil {
				d.rk.log.keyed(d, prev, last)
			}
			prev = last
		}
	}
	dynamicOn(func() bool {
		if k := key(); !read || same == nil || !same(last, k) {
			last, read, flip = k, true, !flip
		}
		return flip
	}, func() { fn(last) }, keyed)
}

// dynamicOn is DynamicOn over a value that key flips for each key it
// tells from the last: a memo tells its readers when its value differs
// from the one it holds, so a flip is a change and the same value none.
// run makes the elements given the last key, and keyed logs it where the
// engine counts remakes.
func dynamicOn(key func() bool, run func(), keyed func(d *dynamic)) {
	d := newDynamic(false)
	m := reactive.NewMemo(key)
	d.effect = reactive.NewEffect(func() {
		if d.stopped() {
			return
		}
		m.Get()
		if inspectorBuilt && d.rk != nil {
			keyed(d)
		}
		d.run(run)
	})
}

// dynamic is what Dynamic, DynamicOn and DynamicOnFunc make into: their group, and the
// owner of what shows.
type dynamic struct {
	c      *Context
	id     nodeID
	group  Element
	shown  *reactive.Owner
	effect *reactive.Effect
	// rk is its record where the engine counts remakes (remakes.go), in
	// Testers and windows with developer tools: nil elsewhere, and
	// always in builds without the inspector (mygo_noinspector).
	rk      *remakeDyn
	tracked bool
}

// newDynamic makes a Dynamic's group where the view is, tracking what its
// function reads or, for DynamicOn, not.
func newDynamic(tracked bool) *dynamic {
	c := here()
	g := c.group()
	c.e.n(g.id).grp |= groupBoundary
	d := &dynamic{c: c, id: g.id, group: g, tracked: tracked}
	if inspectorBuilt {
		if l := c.e.remakeLog(); l != nil {
			d.rk = l.track(d)
		}
	}
	reactive.OnCleanup(func() {
		if d.shown != nil {
			d.shown.Dispose()
		}
	})
	return d
}

// stopped reports whether the group went, and if so stops the effect,
// disposing what showed.
func (d *dynamic) stopped() bool {
	if d.effect == nil || d.group.node() != 0 {
		return false
	}
	d.effect.Dispose()
	if d.shown != nil {
		untracked(d.shown.Dispose)
		d.shown = nil
	}
	return true
}

// enter runs fn in o: tracked by the effect running, for Dynamic, or as a
// view's body, for DynamicOn.
func (d *dynamic) enter(o *reactive.Owner, fn func()) {
	if d.tracked {
		o.Within(fn)
	} else {
		o.Run(fn)
	}
}

// run makes the elements with fn, in place of those shown.
func (d *dynamic) run(fn func()) {
	c, id := d.c, d.id
	e := c.e
	mount := d.shown == nil
	if inspectorBuilt && d.rk != nil {
		d.rk.log.starting(d)
	}
	// The focus in what showed stays in the element in the same place of
	// what fn makes, as a view made anew keeps it (mount): a control whose
	// change remakes what holds it, as a disclosure expanding a pane, keeps
	// the keyboard.
	var focus focusPath
	var from any // the focused element's widget, as a text input's editor
	refocus, visible := false, e.focusVisible
	if d.shown != nil && e.focused != 0 && e.focused != id && e.within(e.focused, id) {
		focus, refocus = e.pathOf(e.focused)
		if x := e.ext[e.focused]; x != nil {
			from = x.widget
		}
	}
	// Made in an owner of its own, kept only once fn ran through: the
	// first run in place, the next aside, in a group of their own,
	// while what showed stays until then.
	o := reactive.NewRoot()
	g := id
	if d.shown != nil {
		g = e.alloc(kindGroup)
		// Keep this run separate from the previous one until it succeeds.
		e.n(g).grp |= groupBoundary
		e.stats.Made-- // scaffolding, not an element
		e.insert(id, g, 0)
	}
	done := false
	defer func() {
		if !done {
			untracked(func() {
				o.Dispose()
				if g != id {
					e.remove(g)
				} else {
					for k := e.n(id).first; k != 0; {
						next := e.n(k).next
						e.remove(k)
						k = next
					}
				}
			})
		}
	}()
	if g == id {
		d.enter(o, func() { c.in(id, 0, fn) })
	} else {
		r, b := e.replacing, e.building
		e.replacing, e.building = id, g
		func() {
			defer func() { e.replacing, e.building = r, b }()
			d.enter(o, func() { c.in(g, 0, fn) })
		}()
	}
	done = true
	untracked(func() {
		old := d.shown
		d.shown = o
		if g == id {
			if old != nil {
				old.Dispose()
			}
			return
		}
		// What showed goes, after its Exit if it has one, and what
		// fn made takes its place. It leaves before its owner's cleanups
		// run: the focus, the press and the hover move out of it while
		// what it is made of still works, as an editor's blur needs.
		func() {
			if old != nil {
				defer old.Dispose()
			}
			for k := e.n(id).first; k != 0; {
				next := e.n(k).next
				if k != g && e.n(k).flags&flagExiting == 0 {
					if inspectorBuilt && d.rk != nil {
						d.rk.log.leaving(d, k)
					}
					e.depart(k)
				}
				k = next
			}
		}()
		for k := e.n(g).first; k != 0; {
			next := e.n(k).next
			// A frame during the build may have painted k under g.
			// Its paint offsets are relative to g, not to id.
			e.n(k).painted = false
			e.unlink(k)
			e.insert(id, k, 0)
			k = next
		}
		e.remove(g)
	})
	if inspectorBuilt && d.rk != nil {
		d.rk.log.ran(d, mount)
	}
	if refocus && (e.focused == 0 || e.n(e.focused).flags&flagExiting != 0) {
		// Once the frame laid out what fn made, as a list mounts its rows
		// then, the element in the focus's place takes the keyboard.
		e.beforeLayout = append(e.beforeLayout, func() {
			if e.focused != 0 && e.n(e.focused).flags&flagExiting == 0 {
				return
			}
			if n := e.at(focus); n != 0 && e.n(n).flags&(flagFocusable|flagTextInput) != 0 {
				e.setFocus(n, visible)
				// A text input editing the same text goes on where the
				// one before left it: its caret, its selection and its
				// history of edits.
				if x := e.ext[n]; x != nil && from != nil {
					if c, ok := x.widget.(editCarrier); ok {
						c.carry(from)
					}
				}
			}
		})
	}
}

// editCarrier is the editor of a text input, which takes the caret, the
// selection and the history of edits of the one a Dynamic remade it in
// place of.
type editCarrier interface{ carry(from any) }

// kept returns the element that keeps what is made in id: the Dynamic's
// own group for the group it builds a later run in aside, which goes once
// the run went through, as a shortcut or a layer made in the run belongs
// to it as it does in the first run.
func (e *engine) kept(id nodeID) nodeID {
	if id != 0 && id == e.building {
		return e.replacing
	}
	return id
}

// replaced reports whether id is in what a Dynamic making its elements
// anew replaces: it leaves once the run went through.
func (e *engine) replaced(id nodeID) bool {
	return id != 0 && e.replacing != 0 && e.within(id, e.replacing) && !e.within(id, e.building)
}

// ListValue is what For takes: a slice, or a function, signal, memo or
// Async giving one.
type ListValue[T any] interface {
	[]T | func() []T | *Signal[[]T] | *Memo[[]T] | *Async[[]T]
}

// forRow is a row of a For: its group, its owner and the item it shows.
type forRow[T any] struct {
	seen  uint64 // last update that kept this row
	group nodeID
	gen   uint32
	owner *reactive.Owner
	item  T
}

// hasInterfaceType reports whether t is or contains an interface type,
// which could hold an uncomparable dynamic value and panic on ==.
func hasInterfaceType(t reflect.Type) bool {
	switch t.Kind() {
	case reflect.Interface:
		return true
	case reflect.Struct:
		for i := range t.NumField() {
			if hasInterfaceType(t.Field(i).Type) {
				return true
			}
		}
	case reflect.Array:
		return hasInterfaceType(t.Elem())
	}
	return false
}

// itemEqualer is a type with an Equal method, as time.Time's.
type itemEqualer[T any] interface{ Equal(T) bool }

// sameItem returns how For and lists tell an item unchanged: with its
// Equal method, func (T) Equal(T) bool (or on *T), for a non-pointer T,
// as stores do; otherwise with == where T compares, and as
// reflect.DeepEqual where it doesn't (a struct holding a slice) or where
// an interface in it holds a value that doesn't (a slice in an any).
// Otherwise each such item would count as changed, and each update make
// every row anew.
func sameItem[T any]() func(a, b T) bool {
	t := reflect.TypeFor[T]()
	if t.Kind() != reflect.Pointer {
		if _, ok := any((*T)(nil)).(itemEqualer[T]); ok {
			return func(a, b T) bool { return any(&a).(itemEqualer[T]).Equal(b) }
		}
	}
	if !t.Comparable() {
		return func(a, b T) bool { return reflect.DeepEqual(a, b) }
	}
	if !hasInterfaceType(t) {
		return func(a, b T) bool { return any(a) == any(b) }
	}
	return func(a, b T) (eq bool) {
		defer func() {
			if recover() != nil {
				eq = reflect.DeepEqual(a, b)
			}
		}()
		return any(a) == any(b)
	}
}

// printedKey is a key Go can't hash, as a slice in an any, by its type
// and value printed.
type printedKey string

// hashableKey returns key, giving a key Go can't hash, as a slice in an
// any, as a printedKey of its value, which keys the rows of For and the
// collections as maps take their keys; a map would panic on it. Only a
// key of an interface type can hold one, so other keys pass as they are.
func hashableKey[T any, K comparable](key func(T) K) func(T) K {
	if reflect.TypeFor[K]().Kind() != reflect.Interface {
		return key
	}
	return func(item T) K {
		k := key(item)
		if hashable(k) {
			return k
		}
		p, ok := any(printedKey(fmt.Sprintf("%T:%v", k, k))).(K)
		if !ok {
			panic(fmt.Sprintf("ui: a key of %T, which Go can't compare, in a %v", k, reflect.TypeFor[K]()))
		}
		return p
	}
}

// sameDynamicKey reports whether DynamicOn takes a and b for the same key:
// with ==, but by their values printed for keys == can't compare, as a
// slice in an any, or that are not equal to themselves, as a NaN, as
// pre-1.0 keyed elements.
func sameDynamicKey[K comparable](a, b K) bool {
	if reflect.TypeFor[K]().Kind() == reflect.Interface && (!hashable(a) || !hashable(b)) {
		return printsAlike(a, b)
	}
	return a == b || a != a && b != b && printsAlike(a, b)
}

// printsAlike reports whether a and b print the same, with their types.
func printsAlike(a, b any) bool { return fmt.Sprintf("%T:%v", a, a) == fmt.Sprintf("%T:%v", b, b) }

// hashable reports whether k can key a map, which a slice, a map or a
// func can't, nor a struct or an array holding one in an interface.
func hashable(k any) (ok bool) {
	t := reflect.TypeOf(k)
	if t == nil {
		return true
	}
	if !t.Comparable() {
		return false
	}
	if kind := t.Kind(); kind != reflect.Struct && kind != reflect.Array {
		return true
	}
	defer func() {
		if recover() != nil {
			ok = false
		}
	}()
	_ = k == k
	return true
}

// makeRow makes r's elements with fn, in its owner. When fn panics (an
// Errored around takes it, and runs the For again), what it made goes,
// the row with it, and the panic goes on.
func makeRow[T any](e *engine, r *forRow[T], fn func()) {
	ok := false
	defer func() {
		if !ok {
			untracked(func() {
				r.owner.Dispose()
				e.remove(r.group)
			})
		}
	}()
	r.owner.Run(fn)
	ok = true
}

// rowsPlaced hears a For settle its rows, which came, went or moved, with
// its group: what numbers elements by their places follows them, as a row
// of tabs does (choiceBase), the first of which sets it, so that apps
// without one link none of it.
var rowsPlaced func(e *engine, id nodeID)

// For makes a row of elements for each item, with row, keyed by key: when
// the items change, the rows of the keys that stay are kept, moved where
// their items went, those of keys that went go, and rows are made for the
// new ones. A row whose item changed under the same key is made anew, as
// its Equal method tells (func (T) Equal(T) bool, or on *T, for a
// non-pointer T, as stores use), otherwise ==, or reflect.DeepEqual for
// items == can't compare. ForStore keeps
// the row instead, giving it the item's store, which follows the item:
// only the bindings reading what changed run. Rows of keys not equal to themselves, as a NaN, are kept by their
// order among such keys. A key Go can't compare, as a slice in an any,
// keys its row by its value, as it prints.
func For[T any, K comparable, V ListValue[T]](items V, key func(T) K, row func(item T)) {
	key = hashableKey(key)
	c := here()
	group := c.group()
	id := group.id
	e := c.e
	var rows map[K]*forRow[T]
	// leaving are the rows whose keys went, on their way out: one comes
	// back, from where it is, if its key does.
	var leaving map[K]*forRow[T]
	// odd are the rows of keys not equal to themselves, as a NaN, which
	// no map finds: they are kept by their order among themselves, and
	// oddLeaving are those of them on their way out.
	var odd, oddLeaving []*forRow[T]
	same := sameItem[T]()
	dispose := func() {
		for _, r := range rows {
			r.owner.Dispose()
		}
		for _, r := range leaving {
			r.owner.Dispose()
		}
		for _, r := range odd {
			r.owner.Dispose()
		}
		for _, r := range oddLeaving {
			r.owner.Dispose()
		}
	}
	reactive.OnCleanup(dispose)
	newRow := func(k K, item T) *forRow[T] {
		r := &forRow[T]{owner: reactive.NewRoot(), item: item}
		r.group = e.alloc(kindGroup)
		e.n(r.group).grp |= groupBoundary
		r.gen = e.n(r.group).gen
		e.insert(id, r.group, 0)
		e.setNodeKey(r.group, k)
		makeRow(e, r, func() { c.in(r.group, 0, func() { row(item) }) })
		return r
	}
	// depart makes r go, after its Exit if it has one, reporting whether
	// it is on its way out.
	depart := func(r *forRow[T]) bool {
		if e.motion != nil && (e.hasExit || e.matches != nil) {
			e.x(r.group).owner = r.owner
			return e.motion.leave(e, r.group)
		}
		e.remove(r.group)
		r.owner.Dispose()
		return false
	}
	// Reuse the retained rows for duplicate detection. The scratch order
	// holds only node IDs, so it cannot keep a removed item or owner alive.
	var revision uint64
	var order []nodeID
	update := func(list []T) {
		if len(list) == 0 && len(rows) > 0 && !e.hasExit && e.matches == nil && len(leaving) == 0 && len(odd) == 0 && len(oddLeaving) == 0 {
			// Fast bulk clear: detach all row groups from id once and
			// retire them without per-row mark/inside walks.
			e.invalidateFlow(id)
			if e.under != 0 && e.inside(e.under, id) {
				e.under = id
			}
			gn := e.n(id)
			first := gn.first
			gn.first, gn.last = 0, 0
			for k := first; k != 0; {
				kn := e.n(k)
				next := kn.next
				kn.parent, kn.prev, kn.next = 0, 0, 0
				k = next
			}
			for _, r := range rows {
				e.retire(r.group)
				r.owner.Dispose()
			}
			if e.inline != nil {
				e.inline.moved(id)
			}
			clear(rows)
			e.mark(id, dirtyLayout|dirtyPaint|dirtyAccess)
			return
		}
		if len(list) > 0 && rows == nil {
			rows = make(map[K]*forRow[T], len(list))
		}
		var indexed *flowIndex
		if x := e.ext[id]; x != nil && x.flow != nil && x.flow.valid && !x.flow.row && !layoutDirty(e.n(id)) && len(x.flow.spans) == len(list) && len(rows) == len(list) && len(leaving)+len(odd)+len(oddLeaving) == 0 {
			indexed = x.flow
		}
		changed := -1
		revision++
		order = slices.Grow(order[:0], len(list))
		var kept []*forRow[T]
		for _, item := range list {
			k := key(item)
			if k != k {
				indexed = nil
				var r *forRow[T]
				if len(kept) < len(odd) {
					r = odd[len(kept)]
					if !same(r.item, item) {
						r.owner.Dispose()
						e.remove(r.group)
						r = nil
					}
				}
				if r == nil {
					r = newRow(k, item)
				}
				kept = append(kept, r)
				order = append(order, r.group)
				continue
			}
			r := rows[k]
			if r != nil && r.seen == revision {
				indexed = nil
				continue // the first of a key wins
			}
			if r == nil && leaving[k] != nil {
				r = leaving[k]
				delete(leaving, k)
				g := e.n(r.group)
				if g.gen == r.gen && g.flags&(flagRemoved|flagExiting) == flagExiting && same(r.item, item) {
					// Back, from where it is.
					e.ext[r.group].owner = nil
					e.motion.revive(e, r.group)
					if reactive.DisposedMemoDiagnostics && (reactive.DisposedDepended != nil || reactive.DisposedRead != nil) {
						reactive.SetOwnerExiting(r.owner, false)
					}
					rows[k] = r
				} else {
					r = nil
				}
			}
			if indexed != nil && (r == nil || indexed.spans[len(order)].id != r.group) {
				indexed = nil
			}
			if r != nil && !same(r.item, item) {
				if indexed != nil {
					if changed >= 0 {
						indexed = nil
					} else {
						changed = len(order)
					}
				}
				r.owner.Dispose()
				e.remove(r.group)
				r = nil
			}
			if r == nil {
				r = newRow(k, item)
				rows[k] = r
			}
			r.seen = revision
			order = append(order, r.group)
		}
		for k, r := range leaving {
			if g := e.n(r.group); g.gen != r.gen || g.flags&flagRemoved != 0 {
				delete(leaving, k)
			}
		}
		oddLeaving = slices.DeleteFunc(oddLeaving, func(r *forRow[T]) bool {
			g := e.n(r.group)
			return g.gen != r.gen || g.flags&flagRemoved != 0
		})
		for i := len(kept); i < len(odd); i++ {
			if depart(odd[i]) {
				oddLeaving = append(oddLeaving, odd[i])
			}
		}
		odd = kept
		// If every keyed row was visited, none can have left.
		if len(order)-len(kept) < len(rows) {
			for k, r := range rows {
				if r.seen != revision {
					// It goes, after its Exit if it has one: what it made
					// goes with it, unless its key comes back first.
					if depart(r) {
						if leaving == nil {
							leaving = map[K]*forRow[T]{}
						}
						leaving[k] = r
					}
					delete(rows, k)
				}
			}
		}
		if indexed != nil {
			// The indexed groups were already in order. Only a replacement,
			// appended by newRow, can need moving.
			if changed >= 0 {
				if changed+1 < len(order) {
					e.unlink(order[changed])
					e.insert(id, order[changed], order[changed+1])
				}
				e.reuseForSlot(id, indexed, order, changed)
			}
		} else {
			// Work backwards to keep leaving rows in place.
			var before nodeID
			for i := len(order) - 1; i >= 0; i-- {
				g := order[i]
				if e.nextLive(g) != before || e.n(g).parent != id {
					e.unlink(g)
					e.insert(id, g, before)
				}
				before = g
			}
		}
		if rowsPlaced != nil {
			rowsPlaced(e, id)
		}
	}
	// Once the group went, the rows' bindings go with what updates them.
	alive := func() bool {
		if group.node() != 0 {
			return true
		}
		dispose()
		rows, leaving, odd, oddLeaving = nil, nil, nil, nil
		return false
	}
	bindItems[T](alive, items, update)
}
