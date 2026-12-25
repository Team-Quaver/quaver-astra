package ui

import (
	"slices"

	"github.com/egoist/mygo/internal/reactive"
)

// ForStoreValue is what ForStore takes: what For takes, a store of a
// slice, or the items of one that Pick picks.
type ForStoreValue[T any] interface {
	[]T | func() []T | *Signal[[]T] | *Memo[[]T] | *Async[[]T] | *Store[[]T] | *Picked[T]
}

// Picked is the items of a store of a slice that a function picks, which
// Pick returns for ForStore.
type Picked[T any] struct {
	src  *Store[[]T]
	pick func(items []T) []int
}

// Pick returns the items of src, a store of a slice, that pick picks, by
// their indices in items and in the order it gives them: a filter, the
// newest few, a sort. ForStore over it keeps a row per picked item, as
// over src itself, and each row's store is the item's own in src, which
// its Update writes: a handler of a row of a filtered list needs no
// lookup by key in src.
//
//	open := ui.Pick(todos, func(l []Todo) []int {
//		var ix []int
//		for i, t := range l {
//			if !t.Done {
//				ix = append(ix, i)
//			}
//		}
//		return ix
//	})
//	ui.ForStore(open, todoID, func(t *ui.Store[Todo]) {
//		ui.Text(t.Select(func(t *Todo) string { return t.Title }))
//		ui.Button("Done").OnClick(func() { t.Update(func(t *Todo) { t.Done = true }) })
//	})
//
// pick runs again as src changes, and as the signals and memos it reads
// do, as a Watch's compute, which follows them: a row's Update that
// takes its item out of the picked ones (Done above) removes its row.
// Indices out of range are left out, and of items of the same key the
// first picked wins. pick only reads.
func Pick[T any](src *Store[[]T], pick func(items []T) []int) *Picked[T] {
	return &Picked[T]{src: src, pick: pick}
}

// ForStore is For whose rows are kept while their items change: a row is made
// once per key, given its item's store, as Solid 2's For with a key
// function gives the item as an accessor, and follows the item as it
// changes. Only the bindings reading what changed run, which Select reads
// one part of the item for, and what the row holds stays: the focus, a
// caret, a scroll position, signals it made. Rows of keys that go go, and
// rows are made for new keys only, as For's.
//
//	todos := st.Field(func(m *Model) *[]Todo { return &m.Todos })
//	ui.ForStore(todos, func(t Todo) int { return t.ID }, func(t *ui.Store[Todo]) {
//		ui.Text(t.Select(func(t *Todo) string { return t.Title }))
//		ui.Button("Done").OnClick(func() { t.Update(func(t *Todo) { t.Done = true }) })
//	})
//
// Over a store of a slice (a store's Field, or a store of one), the row's
// store is the store's own element: its Update writes the item in the
// store, and the store's Updates diff the items against the rows, waking
// only those that changed. Over a list that is not a store, the row's
// store is read-only, and changes as the list does. Either way, a row
// of an item whose type has an Equal method, func (T) Equal(T) bool,
// wakes only when Equal says the item changed.
//
// ForStore is apart from For so that apps showing lists of values link none
// of it. Rows of keys not equal to themselves, as a NaN, are kept by
// their order among such keys. A key Go can't compare, as a slice in an
// any, keys its row by its value, as it prints.
func ForStore[T any, K comparable, V ForStoreValue[T]](items V, key func(T) K, row func(item *Store[T])) {
	f := &forStoreList[T, K]{key: hashableKey(key), row: row}
	f.c = here()
	f.group = f.c.group()
	f.id = f.group.id
	f.e = f.c.e
	f.rows = map[K]*forStoreRow[T, K]{}
	f.seen = map[K]bool{}
	f.same = sameItem[T]()
	f.kind = reactive.KindOf[T]()
	reactive.OnCleanup(f.dispose)
	var get func() []T
	switch x := any(items).(type) {
	case *Store[[]T]:
		f.follow(x)
		return
	case *Picked[T]:
		f.pick = x.pick
		f.follow(x.src)
		return
	case []T:
		f.update(x)
		return
	case func() []T:
		get = x
	case *Signal[[]T]:
		get = x.Get
	case *Memo[[]T]:
		get = x.Get
	default:
		get, _ = asyncRead(x).(func() []T)
	}
	watchWhile(f.alive, get, func(list, _ []T) { f.update(list) }, nil)
}

// forStoreRow is a row of a ForStore: its group, its owner, its item and key,
// the item's store, and where the item is in a store's slice.
type forStoreRow[T any, K comparable] struct {
	group nodeID
	gen   uint32
	owner *reactive.Owner
	item  T
	key   K
	node  *Store[T]
	index int
	at    func() *T
	// pass is the last pass of update that gave the row its index.
	pass int
}

// forStoreList is what a ForStore keeps: its rows by key, and how it makes them.
type forStoreList[T any, K comparable] struct {
	c     *Context
	e     *engine
	id    nodeID
	group Element
	key   func(T) K
	row   func(*Store[T])
	kind  *reactive.StoreKind
	same  func(a, b T) bool

	rows map[K]*forStoreRow[T, K]
	// leaving are the rows whose keys went, on their way out: one comes
	// back, from where it is, if its key does.
	leaving map[K]*forStoreRow[T, K]
	// odd are the rows of keys not equal to themselves, as a NaN, which
	// no map finds: they are kept by their order among themselves, and
	// oddLeaving are those of them on their way out.
	odd, oddLeaving []*forStoreRow[T, K]
	seen            map[K]bool
	// order are the rows in the order of their items, as last placed.
	order []*forStoreRow[T, K]

	// src is the store of a slice the rows' stores are elements of, and
	// view what ForStore is under it. shape changes as the keys or their order
	// do, which places the rows again; stale says it did, and that the
	// rows were not placed since.
	src   *Store[[]T]
	view  *reactive.View
	shape *Signal[struct{}]
	stale bool
	// placing says update runs, pass which run it is: what the rows it
	// makes do may change the slice under it.
	placing bool
	pass    int
	// pick, over a Pick, picks the items of src shown, and idx are the
	// indices in src of the rows, in order, as last placed or diffed;
	// keys tells the keys picked.
	pick func([]T) []int
	idx  []int
	keys map[K]bool
}

// alive reports whether the ForStore's group is still there; once it is
// not, the rows' bindings go.
func (f *forStoreList[T, K]) alive() bool {
	if f.group.node() != 0 {
		return true
	}
	f.dispose()
	f.rows, f.leaving, f.odd, f.oddLeaving, f.order = nil, nil, nil, nil, nil
	return false
}

func (f *forStoreList[T, K]) dispose() {
	for _, r := range f.rows {
		r.owner.Dispose()
	}
	for _, r := range f.leaving {
		r.owner.Dispose()
	}
	for _, r := range f.odd {
		r.owner.Dispose()
	}
	for _, r := range f.oddLeaving {
		r.owner.Dispose()
	}
}

// follow keeps the rows of src, a store of a slice: they are placed again
// as its keys or their order change, and otherwise its Updates diff the
// rows' stores, which wake only the readers of what changed.
func (f *forStoreList[T, K]) follow(src *Store[[]T]) {
	f.src = src
	f.shape = reactive.NewSignalFunc(struct{}{}, nil).OwnedWrite()
	f.view = reactive.AddView(src, f)
	watchWhile(f.alive, func() []T {
		f.shape.Get()
		list := src.Peek()
		if f.pick != nil {
			// Tracked: pick follows the signals it reads.
			f.idx = f.picked(list)
		}
		return list
	}, func(list, _ []T) {
		// Placed now: each row's index is set as it is kept or made.
		f.stale = false
		f.update(list)
	}, nil)
}

// reshape has the rows placed again.
func (f *forStoreList[T, K]) reshape() {
	if !f.stale {
		f.stale = true
		f.shape.Notify()
	}
}

// Diff diffs the rows against the store's slice, after an Update: when
// the keys stayed in their order, each row's store tells what changed of
// its item; otherwise the rows are placed again.
func (f *forStoreList[T, K]) Diff() bool {
	if f.stale {
		return true
	}
	list := f.src.Peek()
	if f.pick != nil {
		return f.diffPicked(list)
	}
	if f.placing || len(list) != len(f.order) {
		// While the rows are placed, order is of those before.
		f.reshape()
		return true
	}
	for i := range list {
		if k := f.key(list[i]); k != f.order[i].key || k != k {
			f.reshape()
			return true
		}
	}
	changed := false
	for i, r := range f.order {
		// It moves when another of its key before it goes.
		r.index = i
		if reactive.DiffAt(r.node, &list[i]) {
			r.item = list[i]
			changed = true
		}
	}
	return changed
}

// picked returns the indices of the items of list pick picks: in range,
// and the first of each key.
func (f *forStoreList[T, K]) picked(list []T) []int {
	idx := f.pick(list)
	if f.keys == nil {
		f.keys = map[K]bool{}
	}
	clear(f.keys)
	out := idx[:0:0]
	for _, j := range idx {
		if j < 0 || j >= len(list) {
			continue
		}
		k := f.key(list[j])
		if k == k {
			if f.keys[k] {
				continue
			}
			f.keys[k] = true
		}
		out = append(out, j)
	}
	return out
}

// samePicked reports whether the items of idx in list are the rows' keys
// in their order, which then need not be placed again.
func (f *forStoreList[T, K]) samePicked(list []T, idx []int) bool {
	if len(idx) != len(f.order) {
		return false
	}
	for i, j := range idx {
		if k := f.key(list[j]); k != f.order[i].key || k != k {
			return false
		}
	}
	return true
}

// repick picks the items of list again, untracked, as an Update changed
// them: when the keys picked stayed in their order, the rows take their
// items' indices, and it reports kept, and whether any was another's;
// otherwise the rows are placed again.
func (f *forStoreList[T, K]) repick(list []T) (kept, shifted bool) {
	var idx []int
	untracked(func() { idx = f.picked(list) })
	if f.placing || !f.samePicked(list, idx) {
		f.reshape()
		return false, false
	}
	f.idx = idx
	for i, r := range f.order {
		shifted = shifted || r.index != idx[i]
		r.index = idx[i]
	}
	return true, shifted
}

// diffPicked is Diff over a Pick: the rows' stores diff their items
// where they are in src now.
func (f *forStoreList[T, K]) diffPicked(list []T) bool {
	if kept, _ := f.repick(list); !kept {
		return true
	}
	return f.diffRows(list)
}

// diffRows diffs the rows' stores against their items in list, where
// their indices say they are.
func (f *forStoreList[T, K]) diffRows(list []T) bool {
	changed := false
	for _, r := range f.order {
		if reactive.DiffAt(r.node, &list[r.index]) {
			r.item = list[r.index]
			changed = true
		}
	}
	return changed
}

// Stale reports whether a row's item changed with no Update. Rows not
// placed again since the keys moved are diffed as they are.
func (f *forStoreList[T, K]) Stale() bool {
	if f.stale || f.placing {
		return false
	}
	for _, r := range f.order {
		if reactive.Stale(r.node) {
			return true
		}
	}
	return false
}

// Moving reports whether the rows are being placed or are to be placed again.
func (f *forStoreList[T, K]) Moving() bool { return f.stale || f.placing }

// at returns where r's item is in the store's slice: at its index, or,
// while the keys moved and the row was not placed again, where its key
// is, if not there still; the last item it had once it is not there.
func (f *forStoreList[T, K]) at(r *forStoreRow[T, K]) *T {
	list := f.src.Peek()
	if f.stale || f.placing && r.pass != f.pass {
		if r.index < len(list) && f.key(list[r.index]) == r.key {
			return &list[r.index]
		}
		for i := range list {
			if f.key(list[i]) == r.key {
				return &list[i]
			}
		}
		return &r.item
	}
	if r.index < len(list) {
		return &list[r.index]
	}
	return &r.item
}

// moved is told that r's item changed with an Update of its row's store:
// the rows are placed again if its key changed.
func (f *forStoreList[T, K]) moved(r *forStoreRow[T, K]) {
	p := f.at(r)
	r.item = *p
	if k := f.key(*p); k != r.key || k != k {
		f.reshape()
		return
	}
	if f.pick != nil && !f.stale {
		// The item may have left the picked ones, or moved among them,
		// or another of its key may be picked now.
		list := f.src.Peek()
		if kept, shifted := f.repick(list); kept && shifted {
			f.diffRows(list)
		}
	}
}

// newRow makes the row of item, of key k, at index i. When the row's
// function panics (an Errored around takes it, and runs the ForStore again),
// what it made goes, the row with it, and the panic goes on.
func (f *forStoreList[T, K]) newRow(k K, item T, i int) *forStoreRow[T, K] {
	e, c := f.e, f.c
	r := &forStoreRow[T, K]{owner: reactive.NewRoot(), item: item, key: k, index: i, pass: f.pass}
	r.group = e.alloc(kindGroup)
	e.n(r.group).grp |= groupBoundary
	r.gen = e.n(r.group).gen
	e.insert(f.id, r.group, 0)
	e.setNodeKey(r.group, k)
	if f.src != nil {
		r.at = func() *T { return f.at(r) }
		r.node = reactive.NewElement(f.view, r.at, f.kind, func() { f.moved(r) })
	} else {
		r.node = reactive.NewItem(item, f.kind, f.same)
	}
	ok := false
	defer func() {
		if !ok {
			untracked(func() {
				r.owner.Dispose()
				e.remove(r.group)
			})
		}
	}()
	r.owner.Run(func() { c.in(r.group, 0, func() { f.row(r.node) }) })
	ok = true
	return r
}

// keep gives r, kept, its item at index i.
func (f *forStoreList[T, K]) keep(r *forStoreRow[T, K], item T, i int) {
	r.item, r.index, r.pass = item, i, f.pass
	if f.src != nil {
		reactive.Diff(r.node)
	} else {
		reactive.SetItem(r.node, item)
	}
}

// depart makes r go, after its Exit if it has one, reporting whether
// it is on its way out.
func (f *forStoreList[T, K]) depart(r *forStoreRow[T, K]) bool {
	if f.src != nil {
		reactive.Detach(r.node, r.item)
	}
	if f.e.motion != nil && (f.e.hasExit || f.e.matches != nil) {
		f.e.x(r.group).owner = r.owner
		return f.e.motion.leave(f.e, r.group)
	}
	f.e.remove(r.group)
	r.owner.Dispose()
	return false
}

// update keeps, moves, makes and removes the rows for list.
func (f *forStoreList[T, K]) update(list []T) {
	e, key := f.e, f.key
	f.placing = true
	f.pass++
	defer func() { f.placing = false }()
	clear(f.seen)
	// Made or kept, in order.
	n := len(list)
	if f.pick != nil {
		n = len(f.idx)
	}
	order := make([]*forStoreRow[T, K], 0, n)
	var kept []*forStoreRow[T, K]
	for at := range n {
		// i is where the item is in list: its index in src.
		i := at
		if f.pick != nil {
			i = f.idx[at]
		}
		if f.stale {
			// A row made here changed the slice.
			if list = f.src.Peek(); i >= len(list) {
				continue
			}
		}
		item := list[i]
		k := key(item)
		if k != k {
			var r *forStoreRow[T, K]
			if len(kept) < len(f.odd) {
				r = f.odd[len(kept)]
				f.keep(r, item, i)
			} else {
				r = f.newRow(k, item, i)
			}
			kept = append(kept, r)
			order = append(order, r)
			continue
		}
		if f.seen[k] {
			continue // the first of a key wins
		}
		f.seen[k] = true
		r := f.rows[k]
		if r == nil && f.leaving[k] != nil {
			r = f.leaving[k]
			delete(f.leaving, k)
			g := e.n(r.group)
			if g.gen == r.gen && g.flags&(flagRemoved|flagExiting) == flagExiting {
				// Back, from where it is.
				e.ext[r.group].owner = nil
				e.motion.revive(e, r.group)
				if reactive.DisposedMemoDiagnostics && (reactive.DisposedDepended != nil || reactive.DisposedRead != nil) {
					reactive.SetOwnerExiting(r.owner, false)
				}
				if r.at != nil {
					reactive.Attach(r.node, r.at)
				}
				f.rows[k] = r
			} else {
				r = nil
			}
		}
		if r != nil {
			f.keep(r, item, i)
		} else {
			r = f.newRow(k, item, i)
			f.rows[k] = r
		}
		order = append(order, r)
	}
	if f.stale {
		// The rows are placed again, and only then does one go: its item
		// may be one that moved past.
		f.odd = append(kept, f.odd[min(len(kept), len(f.odd)):]...)
		return
	}
	for k, r := range f.leaving {
		if g := e.n(r.group); g.gen != r.gen || g.flags&flagRemoved != 0 {
			delete(f.leaving, k)
		}
	}
	f.oddLeaving = slices.DeleteFunc(f.oddLeaving, func(r *forStoreRow[T, K]) bool {
		g := e.n(r.group)
		return g.gen != r.gen || g.flags&flagRemoved != 0
	})
	for i := len(kept); i < len(f.odd); i++ {
		if f.depart(f.odd[i]) {
			f.oddLeaving = append(f.oddLeaving, f.odd[i])
		}
	}
	f.odd = kept
	for k, r := range f.rows {
		if !f.seen[k] {
			// It goes, after its Exit if it has one: what it made
			// goes with it, unless its key comes back first.
			if f.depart(r) {
				if f.leaving == nil {
					f.leaving = map[K]*forStoreRow[T, K]{}
				}
				f.leaving[k] = r
			}
			delete(f.rows, k)
		}
	}
	// Into place from the end, so that rows already in place stay;
	// rows leaving stay where they are among them.
	var before nodeID
	for i := len(order) - 1; i >= 0; i-- {
		g := order[i].group
		if e.nextLive(g) != before || e.n(g).parent != f.id {
			e.unlink(g)
			e.insert(f.id, g, before)
		}
		before = g
	}
	f.order = order
}
