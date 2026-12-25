package ui

import (
	"fmt"
	"math"
	"slices"
	"testing"
)

type storeTodo struct {
	ID    int
	Title string
	Done  bool
}

type todoModel struct {
	Filter string
	Todos  []storeTodo
}

func todoID(t storeTodo) int { return t.ID }

// storeTodos is a store of todos shown by a For whose rows take their
// item's store: made counts the rows made, and each row binds its title
// and whether it is done.
type storeTodos struct {
	st   *Store[todoModel]
	made int
	rows map[int]*Store[storeTodo]
}

func newStoreTodos(n int) *storeTodos {
	m := todoModel{}
	for i := range n {
		m.Todos = append(m.Todos, storeTodo{ID: i, Title: fmt.Sprintf("Todo %d", i)})
	}
	return &storeTodos{st: NewStore(m), rows: map[int]*Store[storeTodo]{}}
}

func (v *storeTodos) view() {
	todos := v.st.Field(func(m *todoModel) *[]storeTodo { return &m.Todos })
	left := v.st.Select(func(m *todoModel) int {
		n := 0
		for _, t := range m.Todos {
			if !t.Done {
				n++
			}
		}
		return n
	})
	Column().Children(func() {
		Textf("%d left", left)
		ForStore(todos, todoID, func(t *Store[storeTodo]) {
			v.made++
			v.rows[t.Peek().ID] = t
			Row().Children(func() {
				Text(t.Select(func(t *storeTodo) string { return t.Title }))
				Text(t.Select(func(t *storeTodo) string {
					if t.Done {
						return "done"
					}
					return "open"
				}))
			})
		})
	})
}

// stepDiff returns the bindings run and rows made by step.
func (v *storeTodos) step(tt *Tester, step func()) (bindings, made int) {
	before, rows := tt.Stats(), v.made
	step()
	tt.Frame()
	return tt.Stats().Bindings - before.Bindings, v.made - rows
}

// An Update of one row's title runs that title's binding and keeps every
// row; the count of what is left does not run.
func TestStoreForChangesOneRow(t *testing.T) {
	v := newStoreTodos(100)
	tt := NewTester(v.view, 400, 4000)
	if v.made != 100 || !tt.HasText("Todo 50") || !tt.HasText("100 left") {
		t.Fatalf("made %d rows", v.made)
	}
	b, made := v.step(tt, func() {
		v.st.Update(func(m *todoModel) { m.Todos[50].Title = "Changed" })
	})
	if b != 1 || made != 0 {
		t.Errorf("a title changed: %d bindings ran, %d rows made; want 1, 0", b, made)
	}
	if !tt.HasText("Changed") || tt.HasText("Todo 50") {
		t.Error("the title did not change")
	}
	// Done changes two bindings: the row's, and what is left.
	b, made = v.step(tt, func() {
		v.st.Update(func(m *todoModel) { m.Todos[3].Done = true })
	})
	if b != 2 || made != 0 || !tt.HasText("99 left") {
		t.Errorf("done: %d bindings ran, %d rows made; want 2, 0", b, made)
	}
	// The row's own store writes the store.
	b, made = v.step(tt, func() {
		v.rows[7].Update(func(t *storeTodo) { t.Title = "Seven" })
	})
	if b != 1 || made != 0 || v.st.Peek().Todos[7].Title != "Seven" || !tt.HasText("Seven") {
		t.Errorf("a row's Update: %d bindings ran, %d rows made; want 1, 0", b, made)
	}
	if len(tt.Untracked()) != 0 || len(tt.StoreWrites()) != 0 {
		t.Errorf("reported %v %v", tt.Untracked(), tt.StoreWrites())
	}
}

// Reconciling a fresh reply keeps the rows of the keys that stay, wakes
// only those that changed, and makes rows only for new keys.
func TestStoreReconcileKeyed(t *testing.T) {
	v := newStoreTodos(5)
	tt := NewTester(v.view, 400, 600)
	fresh := func(ids []int, titles map[int]string) []storeTodo {
		var out []storeTodo
		for _, id := range ids {
			title := fmt.Sprintf("Todo %d", id)
			if s, ok := titles[id]; ok {
				title = s
			}
			out = append(out, storeTodo{ID: id, Title: title})
		}
		return out
	}
	reconcile := func(list []storeTodo) func() {
		return func() {
			v.st.Update(func(m *todoModel) { Reconcile(&m.Todos, list, todoID) })
		}
	}
	// The same data: nothing runs.
	b, made := v.step(tt, reconcile(fresh([]int{0, 1, 2, 3, 4}, nil)))
	if b != 0 || made != 0 {
		t.Errorf("unchanged: %d bindings, %d rows made", b, made)
	}
	// One title changed.
	b, made = v.step(tt, reconcile(fresh([]int{0, 1, 2, 3, 4}, map[int]string{2: "Two"})))
	if b != 1 || made != 0 {
		t.Errorf("one title: %d bindings, %d rows made; want 1, 0", b, made)
	}
	// Moved, one removed, one inserted: one row made, none of the kept
	// rows' bindings run, the count does (one fewer, one more).
	b, made = v.step(tt, reconcile(fresh([]int{4, 0, 9, 2, 1}, map[int]string{2: "Two"})))
	if made != 1 {
		t.Errorf("moved: %d rows made, want 1", made)
	}
	if b != 3 { // the For's, and the new row's two
		t.Errorf("moved: %d bindings, want 3", b)
	}
	if got := tt.Texts(); !slices.Equal(got, []string{"5 left", "Todo 4", "open", "Todo 0", "open", "Todo 9", "open", "Two", "open", "Todo 1", "open"}) {
		t.Errorf("texts %q", got)
	}
}

// A memo of a list of values, comparing it with the one it had, wakes as
// Reconcile changes a value in it, the keys staying.
func TestStoreReconcileWakesSliceMemo(t *testing.T) {
	st := NewStore([]storeTodo{{ID: 1, Title: "one"}, {ID: 2, Title: "two"}})
	tt := NewTester(func() {
		list := st.SelectFunc(func(l *[]storeTodo) []storeTodo { return *l }, slices.Equal[[]storeTodo])
		For(list.Get, todoID, func(t storeTodo) { Text(t.Title) })
	}, 400, 300)
	st.Update(func(l *[]storeTodo) {
		Reconcile(l, []storeTodo{{ID: 1, Title: "One"}, {ID: 2, Title: "two"}}, todoID)
	})
	tt.Frame()
	if got := tt.Texts(); !slices.Equal(got, []string{"One", "two"}) {
		t.Errorf("texts %q, want the changed title", got)
	}
}

type dashRow struct {
	Name  string
	Value int
}

// Positional reconciling keeps each row's pointer, so that a For keyed by
// the pointer keeps its rows as the values change in place.
func TestStoreReconcileByIndex(t *testing.T) {
	st := NewStore([]*dashRow{{"cpu", 1}, {"mem", 2}, {"disk", 3}})
	made := 0
	tt := NewTester(func() {
		ForStore(st, func(r *dashRow) *dashRow { return r }, func(r *Store[*dashRow]) {
			made++
			Textf("%s %d", r.Select(func(r **dashRow) string { return (*r).Name }), r.Select(func(r **dashRow) int { return (*r).Value }))
		})
	}, 400, 300)
	before := tt.Stats()
	st.Update(func(l *[]*dashRow) {
		ReconcileByIndex(l, []*dashRow{{"cpu", 1}, {"mem", 20}, {"disk", 3}})
	})
	tt.Frame()
	if made != 3 || tt.Stats().Bindings-before.Bindings != 1 || !tt.HasText("mem 20") {
		t.Errorf("made %d rows, %d bindings ran; want 3, 1", made, tt.Stats().Bindings-before.Bindings)
	}
}

// A row given its item's store is kept while its item changes, with the
// focus and caret of the input in it.
func TestStoreForKeepsFocusAndCaret(t *testing.T) {
	v := newStoreTodos(3)
	tt := NewTester(func() {
		todos := v.st.Field(func(m *todoModel) *[]storeTodo { return &m.Todos })
		ForStore(todos, todoID, func(t *Store[storeTodo]) {
			v.made++
			note := NewSignal("")
			Row().Children(func() {
				Text(t.Select(func(t *storeTodo) string { return t.Title }))
				TextInput(note).Label(fmt.Sprint("Note ", t.Peek().ID))
			})
		})
	}, 400, 300)
	if err := tt.Focus("Note 1"); err != nil {
		t.Fatal(err)
	}
	tt.Type("abc")
	tt.Key(0, KeyLeft)
	before := tt.TextInputState()
	v.st.Update(func(m *todoModel) { m.Todos[1].Title = "Renamed"; m.Todos[1].Done = true })
	tt.Frame()
	after := tt.TextInputState()
	if v.made != 3 || !tt.Focused("Note 1") || after.Text != "abc" || after.Start != 2 || after.Start != before.Start {
		t.Errorf("made %d rows, focused %v, input %q at %d; want 3, true, abc at 2", v.made, tt.Focused("Note 1"), after.Text, after.Start)
	}
	if !tt.HasText("Renamed") {
		t.Error("the title did not change")
	}
}

// Over a list that is not a store, a row given its item's store is kept
// too as its item changes; one given the item is made anew.
func TestForKeepsRowsOfPlainList(t *testing.T) {
	items := NewSignalFunc([]storeTodo{{1, "a", false}, {2, "b", false}}, nil)
	kept, remade := 0, 0
	tt := NewTester(func() {
		ForStore(items, todoID, func(t *Store[storeTodo]) {
			kept++
			Text(t.Select(func(t *storeTodo) string { return "kept " + t.Title }))
		})
		For(items, todoID, func(t storeTodo) {
			remade++
			Text("remade " + t.Title)
		})
	}, 400, 300)
	before := tt.Stats()
	items.Set([]storeTodo{{1, "a", false}, {2, "B", false}})
	tt.Frame()
	if kept != 2 || remade != 3 {
		t.Errorf("rows made: kept %d, remade %d; want 2, 3", kept, remade)
	}
	if !tt.HasText("kept B") || !tt.HasText("remade B") {
		t.Error("the rows do not show the new item")
	}
	if b := tt.Stats().Bindings - before.Bindings; b != 3 { // each For's, and the kept row's title
		t.Errorf("%d bindings ran, want 3", b)
	}
}

// A row's Update that changes its key places the rows again; an Update
// of a row whose row went does nothing.
func TestStoreRowKeyChanges(t *testing.T) {
	v := newStoreTodos(3)
	tt := NewTester(v.view, 400, 300)
	gone := v.rows[0]
	b, made := v.step(tt, func() {
		v.rows[1].Update(func(t *storeTodo) { t.ID = 10; t.Title = "Ten" })
	})
	_ = b
	if made != 1 || !tt.HasText("Ten") || v.st.Peek().Todos[1].ID != 10 {
		t.Errorf("a key changed: %d rows made, want 1; texts %q", made, tt.Texts())
	}
	v.step(tt, func() {
		v.st.Update(func(m *todoModel) { m.Todos = m.Todos[1:] })
	})
	gone.Update(func(t *storeTodo) { t.Title = "ghost" })
	tt.Frame()
	if tt.HasText("ghost") || gone.Peek().Title != "Todo 0" {
		t.Error("the Update of a row that went wrote")
	}
	if got := tt.Texts(); !slices.Equal(got, []string{"2 left", "Ten", "open", "Todo 2", "open"}) {
		t.Errorf("texts %q", got)
	}
}

// Store reads in a row's body are reported as untracked, and a write
// outside Update to a part a view reads is reported at the next Update.
func TestStoreReportsMistakes(t *testing.T) {
	v := newStoreTodos(2)
	tt := NewTester(func() {
		todos := v.st.Field(func(m *todoModel) *[]storeTodo { return &m.Todos })
		ForStore(todos, todoID, func(t *Store[storeTodo]) {
			Text(t.Get().Title) // read once
		})
		Text(v.st.Select(func(m *todoModel) string { return m.Todos[0].Title }))
	}, 400, 300)
	if n := len(tt.Untracked()); n != 2 {
		t.Errorf("%d untracked reads reported, want 2", n)
	}
	v.st.Peek().Todos[0].Title = "stray"
	v.st.Update(func(m *todoModel) { m.Filter = "x" })
	if n := len(tt.StoreWrites()); n != 1 {
		t.Errorf("%d stray writes reported, want 1", n)
	}
}

// Two Updates in one handler, the first moving the rows and the second
// writing one through its row's store before they were placed again,
// write the right item and report nothing.
func TestStoreUpdatesBeforeRowsPlaced(t *testing.T) {
	v := newStoreTodos(3)
	tt := NewTester(func() {
		v.view()
		Button("Shuffle").OnClick(func() {
			v.st.Update(func(m *todoModel) { m.Todos[0], m.Todos[2] = m.Todos[2], m.Todos[0] })
			v.rows[0].Update(func(t *storeTodo) { t.Title = "Zero" })
		})
	}, 400, 300)
	if err := tt.Click("Shuffle"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if got := tt.Texts(); !slices.Equal(got, []string{"3 left", "Todo 2", "open", "Todo 1", "open", "Zero", "open", "Shuffle"}) {
		t.Errorf("texts %q", got)
	}
	if v.made != 3 || len(tt.StoreWrites()) != 0 {
		t.Errorf("made %d rows, reported %v", v.made, tt.StoreWrites())
	}
}

// everyIndex picks every item, in the order of the store.
func everyIndex[T any](l []T) []int {
	ix := make([]int, len(l))
	for i := range ix {
		ix[i] = i
	}
	return ix
}

// A row may take its own item out of the store as it is made, as one of
// an upload that is done already: it goes, no row is made of what its
// going leaves past the end of the slice, and the others stay.
func TestStoreRowGoesAsItIsMade(t *testing.T) {
	for _, pick := range []bool{false, true} {
		st := NewStore([]*storeTodo{{1, "a", false}, {2, "b", false}})
		id := func(t *storeTodo) int { return t.ID }
		made := map[int]int{}
		row := func(it *Store[*storeTodo]) {
			made[it.Peek().ID]++
			Text(it.Select(func(t **storeTodo) string { return (*t).Title }))
			Watch(it.Select(func(t **storeTodo) bool { return (*t).Done }).Get, func(done, _ bool) {
				if done {
					gone := it.Peek().ID
					st.Update(func(l *[]*storeTodo) {
						*l = slices.DeleteFunc(*l, func(t *storeTodo) bool { return t.ID == gone })
					})
				}
			})
		}
		tt := NewTester(func() {
			Column().Children(func() {
				if !pick {
					ForStore(st, id, row)
					return
				}
				ForStore(Pick(st, everyIndex[*storeTodo]), id, row)
			})
		}, 300, 200)
		for i, at := range []int{0, 1, 2} {
			st.Update(func(l *[]*storeTodo) { *l = slices.Insert(*l, at, &storeTodo{3 + i, "done", true}) })
			tt.Frame()
			if got := tt.Texts(); !slices.Equal(got, []string{"a", "b"}) || len(st.Peek()) != 2 {
				t.Errorf("pick %v, inserted at %d: texts %q, %d items", pick, at, got, len(st.Peek()))
			}
		}
		if made[1] != 1 || made[2] != 1 {
			t.Errorf("pick %v: the rows that stay were made %v times", pick, made)
		}
	}
}

// What a row does to another as it is made reaches the other's item, not
// the one now where that was.
func TestStoreRowWritesAnotherAsItIsMade(t *testing.T) {
	st := NewStore([]storeTodo{{1, "a", false}, {2, "b", false}})
	var newest *Store[storeTodo]
	tt := NewTester(func() {
		Column().Children(func() {
			ForStore(st, todoID, func(it *Store[storeTodo]) {
				Text(it.Select(func(t *storeTodo) string { return t.Title }))
				if it.Peek().ID < 3 {
					newest = it
					return
				}
				Watch(func() int { return st.Get()[0].ID }, func(int, int) {
					newest.Update(func(t *storeTodo) { t.Title = "older" })
				})
			})
		})
	}, 300, 200)
	st.Update(func(l *[]storeTodo) { *l = slices.Insert(*l, 0, storeTodo{3, "c", false}) })
	tt.Frame()
	if got := tt.Texts(); !slices.Equal(got, []string{"c", "a", "older"}) {
		t.Errorf("texts %q", got)
	}
}

// Of items of one key the first has the row. Once another of them goes,
// the rows after it still read and write their own items.
func TestStoreRowsAfterDuplicateGoes(t *testing.T) {
	st := NewStore([]storeTodo{{1, "a", false}, {1, "again", false}, {2, "b", false}, {3, "c", false}})
	rows := map[int]*Store[storeTodo]{}
	tt := NewTester(func() {
		Column().Children(func() {
			ForStore(st, todoID, func(it *Store[storeTodo]) {
				rows[it.Peek().ID] = it
				Text(it.Select(func(t *storeTodo) string { return t.Title }))
			})
		})
	}, 300, 200)
	st.Update(func(l *[]storeTodo) { *l = slices.Delete(*l, 1, 2) })
	rows[2].Update(func(t *storeTodo) { t.Title = "B" })
	tt.Frame()
	if got := tt.Texts(); !slices.Equal(got, []string{"a", "B", "c"}) || st.Peek()[1].Title != "B" {
		t.Errorf("texts %q, the store holds %v", got, st.Peek())
	}
}

// An Update that moves the rows leaves them to be placed again, and one of
// a row's store, or of a part of it, after it in the same handler that puts
// back what the first changed still tells the item's other readers, which
// had been told of it: the next Update making that change again wakes them.
// Nothing is reported.
func TestStoreRowPutsBackBeforePlaced(t *testing.T) {
	type group struct {
		ID    int
		Todos []storeTodo
	}
	for _, how := range []string{"row", "field", "nested"} {
		st := NewStore([]group{{1, []storeTodo{{1, "a", false}}}, {2, []storeTodo{{2, "b", false}}}})
		todo := func(l *[]group) *storeTodo {
			return &(*l)[slices.IndexFunc(*l, func(g group) bool { return g.ID == 1 })].Todos[0]
		}
		var undo func()
		tt := NewTester(func() {
			done := st.Field(todo).Field(func(t *storeTodo) *bool { return &t.Done })
			Column().Children(func() {
				Text(func() string { return fmt.Sprint(done.Get()) })
				ForStore(st, func(g group) int { return g.ID }, func(g *Store[group]) {
					todos := g.Field(func(g *group) *[]storeTodo { return &g.Todos })
					ForStore(todos, todoID, func(it *Store[storeTodo]) {
						Text(it.Select(func(t *storeTodo) string { return t.Title }))
						if it.Peek().ID != 1 {
							return
						}
						done := it.Field(func(t *storeTodo) *bool { return &t.Done })
						undo = map[string]func(){
							"row":    func() { g.Update(func(g *group) { g.Todos[0].Done = false }) },
							"field":  func() { done.Set(false) },
							"nested": func() { it.Update(func(t *storeTodo) { t.Done = false }) },
						}[how]
					})
				})
				Button("Move").OnClick(func() {
					st.Update(func(l *[]group) { todo(l).Done = true; slices.Reverse(*l) })
					undo()
				})
			})
		}, 300, 200)
		if err := tt.Click("Move"); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
		if got := tt.Texts(); !slices.Equal(got, []string{"false", "b", "a", "Move"}) {
			t.Errorf("%s: put back: texts %q", how, got)
		}
		st.Update(func(l *[]group) { todo(l).Done = true })
		tt.Frame()
		if got := tt.Texts(); !slices.Equal(got, []string{"true", "b", "a", "Move"}) {
			t.Errorf("%s: done again: texts %q", how, got)
		}
		if n := len(tt.StoreWrites()); n != 0 {
			t.Errorf("%s: reported %v", how, tt.StoreWrites())
		}
	}
}

// Rows of keys not equal to themselves, one of which adds an item as it is
// made, are made once each.
func TestStoreRowOfNaNAddsAsItIsMade(t *testing.T) {
	st := NewStore([]int{1})
	var made []int
	tt := NewTester(func() {
		Column().Children(func() {
			ForStore(st, func(int) float64 { return math.NaN() }, func(it *Store[int]) {
				made = append(made, it.Peek())
				Text(it.Select(func(n *int) string { return fmt.Sprint(*n) }))
				Watch(it.Get, func(n, _ int) {
					if n < 3 {
						st.Update(func(l *[]int) { *l = append(*l, n+1) })
					}
				})
			})
		})
	}, 300, 200)
	if got := tt.Texts(); !slices.Equal(got, []string{"1", "2", "3"}) || !slices.Equal(made, []int{1, 2, 3}) {
		t.Errorf("texts %q, made %v, the store holds %v", got, made, st.Peek())
	}
}

// While rows are being placed, rows not yet kept in that pass still hold
// what they were told before the outer Update: a new row putting one back
// still wakes its other readers, and neither that nor an Update of the list
// itself reports an outside write.
func TestStoreRowUpdatesWhilePlacing(t *testing.T) {
	t.Run("row puts another back", func(t *testing.T) {
		st := NewStore([]storeTodo{{1, "a", false}, {2, "b", false}})
		var row2 *Store[storeTodo]
		find2 := func(l *[]storeTodo) *storeTodo {
			return &(*l)[slices.IndexFunc(*l, func(t storeTodo) bool { return t.ID == 2 })]
		}
		tt := NewTester(func() {
			done2 := st.Field(find2).Field(func(t *storeTodo) *bool { return &t.Done })
			Column().Children(func() {
				Text(func() string { return fmt.Sprint(done2.Get()) })
				ForStore(st, todoID, func(it *Store[storeTodo]) {
					Text(it.Select(func(t *storeTodo) string { return t.Title }))
					switch it.Peek().ID {
					case 2:
						row2 = it
					case 3:
						Watch(func() int { return st.Get()[0].ID }, func(int, int) {
							row2.Update(func(t *storeTodo) { t.Done = false })
						})
					}
				})
			})
		}, 300, 200)
		st.Update(func(l *[]storeTodo) {
			(*l)[1].Done = true
			*l = slices.Insert(*l, 0, storeTodo{3, "c", false})
		})
		tt.Frame()
		if got := tt.Texts(); !slices.Equal(got, []string{"false", "c", "a", "b"}) {
			t.Errorf("put back: texts %q", got)
		}
		st.Update(func(l *[]storeTodo) { find2(l).Done = true })
		tt.Frame()
		if got := tt.Texts(); !slices.Equal(got, []string{"true", "c", "a", "b"}) {
			t.Errorf("done again: texts %q", got)
		}
		if n := len(tt.StoreWrites()); n != 0 {
			t.Errorf("reported %v", tt.StoreWrites())
		}
	})

	t.Run("row updates list", func(t *testing.T) {
		st := NewStore([]storeTodo{{1, "a", false}, {2, "b", false}})
		tt := NewTester(func() {
			Column().Children(func() {
				ForStore(st, todoID, func(it *Store[storeTodo]) {
					Text(it.Select(func(t *storeTodo) string { return t.Title }))
					if it.Peek().ID != 3 {
						return
					}
					Watch(it.Select(func(t *storeTodo) bool { return t.Done }).Get, func(done, _ bool) {
						if done {
							st.Update(func(l *[]storeTodo) {
								*l = slices.DeleteFunc(*l, func(t storeTodo) bool { return t.ID == 3 })
							})
						}
					})
				})
			})
		}, 300, 200)
		st.Update(func(l *[]storeTodo) {
			(*l)[1].Title = "B"
			*l = slices.Insert(*l, 0, storeTodo{3, "done", true})
		})
		tt.Frame()
		if got := tt.Texts(); !slices.Equal(got, []string{"a", "B"}) {
			t.Errorf("texts %q", got)
		}
		if n := len(tt.StoreWrites()); n != 0 {
			t.Errorf("reported %v", tt.StoreWrites())
		}
	})
}
