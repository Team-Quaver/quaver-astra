package reactive

import (
	"slices"
	"testing"
)

type storeTodo struct {
	ID    int
	Title string
	Done  bool
}

type storeSettings struct {
	Theme string
	Size  int
}

type storeModel struct {
	Name     string
	Settings storeSettings
	Todos    []storeTodo
	Owner    *storeSettings
}

// counter counts the runs of effects reading what it is given.
func follow[T any](runs *int, read func() T) {
	NewEffect(func() {
		read()
		*runs++
	})
}

// An Update wakes only the readers of the parts that changed, once,
// however many parts it changed.
func TestStoreUpdateWakesChangedParts(t *testing.T) {
	st := NewStore(storeModel{Name: "a", Settings: storeSettings{Theme: "light", Size: 12}})
	var themeRuns, sizeRuns, nameRuns, bothRuns int
	var memos int
	root(t, func() {
		set := st.Field(func(m *storeModel) *storeSettings { return &m.Settings })
		theme := set.Select(func(s *storeSettings) string { memos++; return s.Theme })
		size := set.Select(func(s *storeSettings) int { return s.Size })
		name := st.Select(func(m *storeModel) string { return m.Name })
		follow(&themeRuns, theme.Get)
		follow(&sizeRuns, size.Get)
		follow(&nameRuns, name.Get)
		follow(&bothRuns, func() int { return len(theme.Get()) + size.Get() })
	})
	memos = 0
	st.Update(func(m *storeModel) { m.Settings.Size = 14 })
	if themeRuns != 1 || sizeRuns != 2 || nameRuns != 1 || bothRuns != 2 {
		t.Errorf("size changed: theme ran %d, size %d, name %d, both %d; want 1, 2, 1, 2", themeRuns, sizeRuns, nameRuns, bothRuns)
	}
	if memos != 1 {
		t.Errorf("the theme's Select computed %d times, want 1 (its node changed, its value did not)", memos)
	}
	// Two parts in one Update: what reads both runs once.
	st.Update(func(m *storeModel) { m.Settings.Size = 15; m.Settings.Theme = "dark" })
	if themeRuns != 2 || bothRuns != 3 {
		t.Errorf("both changed: theme ran %d, both %d; want 2, 3", themeRuns, bothRuns)
	}
	// Nothing the settings hold: their Selects do not even compute.
	memos = 0
	st.Update(func(m *storeModel) { m.Name = "b" })
	if memos != 0 || nameRuns != 2 || sizeRuns != 3 {
		t.Errorf("name changed: theme computed %d, name ran %d, size %d; want 0, 2, 3", memos, nameRuns, sizeRuns)
	}
	// An Update changing nothing wakes nothing.
	st.Update(func(m *storeModel) {})
	if themeRuns != 2 || sizeRuns != 3 || nameRuns != 2 || bothRuns != 3 {
		t.Errorf("an Update changing nothing ran effects")
	}
}

// A part's own Update writes the store: the parts it overlaps, and the
// readers of the whole, follow.
func TestStoreFieldUpdate(t *testing.T) {
	st := NewStore(storeModel{Settings: storeSettings{Theme: "light"}})
	var set, theme *Store[string]
	var setRuns, themeRuns, rootRuns, sizeRuns int
	root(t, func() {
		s := st.Field(func(m *storeModel) *storeSettings { return &m.Settings })
		theme = st.Field(func(m *storeModel) *string { return &m.Settings.Theme })
		set = s.Field(func(s *storeSettings) *string { return &s.Theme })
		follow(&setRuns, set.Get)
		follow(&themeRuns, theme.Get)
		follow(&sizeRuns, s.Select(func(s *storeSettings) int { return s.Size }).Get)
		follow(&rootRuns, st.Select(func(m *storeModel) string { return m.Settings.Theme }).Get)
	})
	set.Update(func(v *string) { *v = "dark" })
	if setRuns != 2 || themeRuns != 2 || rootRuns != 2 || sizeRuns != 1 {
		t.Errorf("runs %d %d %d %d, want 2 2 2 1", setRuns, themeRuns, rootRuns, sizeRuns)
	}
	if got := st.Peek().Settings.Theme; got != "dark" {
		t.Errorf("the store holds %q, want dark", got)
	}
	theme.Set("dim")
	if setRuns != 3 || themeRuns != 3 || rootRuns != 3 {
		t.Errorf("runs %d %d %d, want 3 3 3", setRuns, themeRuns, rootRuns)
	}
}

// A pointer to a flat value is compared by what it points to: editing it
// in place in a draft wakes its readers.
func TestStorePointerPart(t *testing.T) {
	st := NewStore(storeModel{Owner: &storeSettings{Theme: "a"}})
	var runs int
	var owner *Store[*storeSettings]
	root(t, func() {
		owner = st.Field(func(m *storeModel) **storeSettings { return &m.Owner })
		follow(&runs, owner.Get)
	})
	st.Update(func(m *storeModel) { m.Owner.Theme = "b" })
	if runs != 2 {
		t.Errorf("edited in place: ran %d, want 2", runs)
	}
	st.Update(func(m *storeModel) { m.Name = "x" })
	if runs != 2 {
		t.Errorf("unchanged: ran %d, want 2", runs)
	}
	st.Update(func(m *storeModel) { m.Owner = nil })
	if runs != 3 {
		t.Errorf("nil: ran %d, want 3", runs)
	}
}

// Reads in a component's body are reported, as a signal's; a write in
// one, or in an effect, too; and a part a view reads changed outside
// Update is reported as the next Update starts.
func TestStoreReadsAndWritesReported(t *testing.T) {
	st := NewStore(storeModel{Todos: []storeTodo{{ID: 1, Title: "a"}}})
	var reads, writes, stray int
	UntrackedRead = func() { reads++ }
	WriteInOwnedScope = func() { writes++ }
	StoreWrittenOutside = func() { stray++ }
	defer func() { UntrackedRead, WriteInOwnedScope, StoreWrittenOutside = nil, nil, nil }()
	var first *Store[storeTodo]
	root(t, func() {
		st.Get()  // read once: reported
		st.Peek() // meant
		first = st.Field(func(m *storeModel) *storeTodo { return &m.Todos[0] })
		NewEffect(func() { first.Get() })
		st.Update(func(m *storeModel) { m.Name = "body" }) // reported
	})
	if reads != 1 || writes != 1 {
		t.Errorf("%d reads and %d writes reported, want 1 and 1", reads, writes)
	}
	// A slice that Peek handed out, written: nothing is told...
	st.Peek().Todos[0].Title = "stray"
	if stray != 0 {
		t.Fatal("reported before an Update")
	}
	// ...until the next Update finds it.
	st.Update(func(m *storeModel) { m.Name = "handler" })
	if stray != 1 {
		t.Errorf("%d stray writes reported, want 1", stray)
	}
	st.Update(func(m *storeModel) { m.Name = "again" })
	if stray != 1 {
		t.Errorf("%d stray writes reported after the Update told them, want 1", stray)
	}
}

// Reconcile keeps the identity of the entries whose keys stay, and of
// the slice when nothing changed; ReconcileByIndex matches by position.
func TestReconcile(t *testing.T) {
	a, b, c := &storeTodo{ID: 1, Title: "a"}, &storeTodo{ID: 2, Title: "b"}, &storeTodo{ID: 3, Title: "c"}
	list := []*storeTodo{a, b, c}
	id := func(t *storeTodo) int { return t.ID }
	before := &list[0]
	Reconcile(&list, []*storeTodo{{ID: 1, Title: "a"}, {ID: 2, Title: "b"}, {ID: 3, Title: "c"}}, id)
	if &list[0] != before || list[0] != a || list[1] != b || list[2] != c {
		t.Fatal("reconciling equal entries changed the slice")
	}
	Reconcile(&list, []*storeTodo{{ID: 3, Title: "c"}, {ID: 4, Title: "d"}, {ID: 1, Title: "A"}}, id)
	if len(list) != 3 || list[0] != c || list[2] != a || list[1].ID != 4 {
		t.Fatalf("reconciled to %v", list)
	}
	if a.Title != "A" || c.Title != "c" {
		t.Errorf("a kept entry took %q, want A", a.Title)
	}

	vals := []storeTodo{{1, "a", false}, {2, "b", false}}
	ReconcileByIndex(&vals, []storeTodo{{9, "x", true}, {2, "b", false}, {3, "c", false}})
	if want := []storeTodo{{9, "x", true}, {2, "b", false}, {3, "c", false}}; !slices.Equal(vals, want) {
		t.Errorf("by index: %v, want %v", vals, want)
	}
	ptrs := []*storeTodo{a, b}
	ReconcileByIndex(&ptrs, []*storeTodo{{ID: 7}, {ID: 2, Title: "b"}})
	if ptrs[0] != a || a.ID != 7 || ptrs[1] != b {
		t.Errorf("by index, pointers: %v", ptrs)
	}
}

// Reconciling a store's slice in an Update wakes only the readers of the
// entries that changed.
func TestReconcileInStore(t *testing.T) {
	st := NewStore([]*storeTodo{{ID: 1, Title: "a"}, {ID: 2, Title: "b"}})
	runs := make([]int, 2)
	root(t, func() {
		for i := range 2 {
			e := st.Field(func(l *[]*storeTodo) **storeTodo { return &(*l)[i] })
			follow(&runs[i], e.Select(func(t **storeTodo) string { return (*t).Title }).Get)
		}
	})
	st.Update(func(l *[]*storeTodo) {
		Reconcile(l, []*storeTodo{{ID: 1, Title: "a"}, {ID: 2, Title: "B"}}, func(t *storeTodo) int { return t.ID })
	})
	if runs[0] != 1 || runs[1] != 2 {
		t.Errorf("runs %v, want [1 2]", runs)
	}
}

// An item's store changes with SetItem, and is not written by Update.
func TestStoreItem(t *testing.T) {
	it := NewItem(storeTodo{ID: 1}, KindOf[storeTodo](), func(a, b storeTodo) bool { return a == b })
	var runs int
	root(t, func() {
		follow(&runs, it.Select(func(t *storeTodo) bool { return t.Done }).Get)
	})
	SetItem(it, storeTodo{ID: 1, Title: "x"})
	SetItem(it, storeTodo{ID: 1, Title: "x", Done: true})
	if runs != 2 {
		t.Errorf("ran %d, want 2", runs)
	}
	defer func() {
		if recover() == nil {
			t.Error("Update of an item did not panic")
		}
	}()
	it.Update(func(*storeTodo) {})
}

// A Select of a flat part allocates nothing as its part changes.
func TestStoreUpdateAllocatesNothing(t *testing.T) {
	st := NewStore(storeSettings{Theme: "a"})
	root(t, func() {
		follow(new(int), st.Select(func(s *storeSettings) int { return s.Size }).Get)
	})
	n := 0
	allocs := testing.AllocsPerRun(100, func() {
		n++
		st.Update(func(s *storeSettings) { s.Size = n })
	})
	if allocs > 0 {
		t.Errorf("an Update allocated %v times", allocs)
	}
}

// Fields go with the owner that made them, in any order.
func TestStoreFieldsGoWithOwners(t *testing.T) {
	st := NewStore(storeModel{})
	var owners []*Owner
	for range 50 {
		owners = append(owners, root(t, func() {
			st.Field(func(m *storeModel) *string { return &m.Name })
		}))
	}
	keep := root(t, func() {
		f := st.Field(func(m *storeModel) *string { return &m.Name })
		var runs int
		follow(&runs, f.Get)
		t.Cleanup(func() {
			if runs != 2 {
				t.Errorf("the field kept ran %d times, want 2", runs)
			}
		})
	})
	_ = keep
	for i := len(owners) - 1; i >= 0; i -= 2 {
		owners[i].Dispose()
	}
	for i := 0; i < len(owners); i += 2 {
		owners[i].Dispose()
	}
	if len(st.kids) != 1 {
		t.Fatalf("%d kids, want 1", len(st.kids))
	}
	st.Update(func(m *storeModel) { m.Name = "x" })
}

// A part found through another, as the item an index picks, follows that
// other's own Update.
func TestStoreFieldPlacedByAnother(t *testing.T) {
	type model struct {
		Selected int
		Items    [2]storeSettings
	}
	st := NewStore(model{Items: [2]storeSettings{{Theme: "a"}, {Theme: "b"}}})
	var selected *Store[int]
	var item *Store[storeSettings]
	var got string
	var runs int
	root(t, func() {
		selected = st.Field(func(m *model) *int { return &m.Selected })
		item = st.Field(func(m *model) *storeSettings { return &m.Items[m.Selected] })
		follow(&runs, func() string { got = item.Get().Theme; return got })
	})
	selected.Set(1)
	if got != "b" || runs != 2 {
		t.Errorf("the item picked reads %q after %d runs, want b after 2", got, runs)
	}
	item.Update(func(s *storeSettings) { s.Theme = "c" })
	if got != "c" || runs != 3 || st.Peek().Items[1].Theme != "c" {
		t.Errorf("its Update: reads %q after %d runs, the store holds %v", got, runs, st.Peek())
	}
}
