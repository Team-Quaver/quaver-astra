package ui

import (
	"fmt"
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
