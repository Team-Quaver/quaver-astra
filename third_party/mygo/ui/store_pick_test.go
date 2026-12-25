package ui

import (
	"fmt"
	"slices"
	"testing"
)

// pickedTodos shows the newest limit open todos of a store with ForStore
// over a Pick, counting the rows made and the Selects run.
type pickedTodos struct {
	st      *Store[[]storeTodo]
	limit   *Signal[int]
	made    int
	selects int
	rows    map[int]*Store[storeTodo]
}

func newPickedTodos(n, limit int) *pickedTodos {
	var l []storeTodo
	for i := range n {
		l = append(l, storeTodo{ID: i, Title: fmt.Sprintf("Todo %d", i)})
	}
	return &pickedTodos{st: NewStore(l), limit: NewSignal(limit), rows: map[int]*Store[storeTodo]{}}
}

func (v *pickedTodos) view() {
	open := Pick(v.st, func(l []storeTodo) []int {
		var ix []int
		for i, t := range l {
			if !t.Done {
				ix = append(ix, i)
			}
		}
		if n := v.limit.Get(); len(ix) > n {
			ix = ix[len(ix)-n:]
		}
		return ix
	})
	Column().Children(func() {
		ForStore(open, todoID, func(t *Store[storeTodo]) {
			v.made++
			v.rows[t.Peek().ID] = t
			Text(t.Select(func(t *storeTodo) string { v.selects++; return t.Title }))
		})
	})
}

// step runs fn, then a frame, and returns the rows made and Selects run.
func (v *pickedTodos) step(tt *Tester, fn func()) (made, selects int) {
	m, s := v.made, v.selects
	fn()
	tt.Frame()
	return v.made - m, v.selects - s
}

// The rows of a ForStore over a Pick are the items' own stores in the
// store: their Updates write it, wake only their own bindings, and take
// a row out when its item is no longer picked; the signals pick reads
// place the rows again, keeping those that stay.
func TestForStorePickWritesTheStore(t *testing.T) {
	v := newPickedTodos(6, 4)
	tt := NewTester(v.view, 400, 600)
	if got := tt.Texts(); !slices.Equal(got, []string{"Todo 2", "Todo 3", "Todo 4", "Todo 5"}) || v.made != 4 {
		t.Fatalf("texts %q, %d rows made", got, v.made)
	}

	made, selects := v.step(tt, func() { v.rows[4].Update(func(t *storeTodo) { t.Title = "Four" }) })
	if made != 0 || selects != 1 || v.st.Peek()[4].Title != "Four" {
		t.Errorf("a row's Update: %d rows made, %d selects; want 0, 1; store %v", made, selects, v.st.Peek())
	}

	// Done takes the row out, and the next open one in.
	made, selects = v.step(tt, func() { v.rows[3].Update(func(t *storeTodo) { t.Done = true }) })
	if got := tt.Texts(); !slices.Equal(got, []string{"Todo 1", "Todo 2", "Four", "Todo 5"}) || made != 1 || selects != 1 {
		t.Errorf("a row done: texts %q, %d rows made, %d selects; want 1, 1", got, made, selects)
	}
	if !v.st.Peek()[3].Done {
		t.Error("the row's Update did not write the store")
	}

	// A signal pick reads places the rows again, keeping those that stay.
	made, selects = v.step(tt, func() { v.limit.Set(2) })
	if got := tt.Texts(); !slices.Equal(got, []string{"Four", "Todo 5"}) || made != 0 || selects != 0 {
		t.Errorf("limit 2: texts %q, %d rows made, %d selects; want 0, 0", got, made, selects)
	}

	// An item not picked going moves the indices: rows still write theirs.
	made, _ = v.step(tt, func() { v.st.Update(func(l *[]storeTodo) { *l = slices.Delete(*l, 0, 1) }) })
	made2, selects := v.step(tt, func() { v.rows[5].Update(func(t *storeTodo) { t.Title = "Five" }) })
	if made != 0 || made2 != 0 || selects != 1 || v.st.Peek()[4].Title != "Five" || !tt.HasText("Five") {
		t.Errorf("after an unpicked item went: %d, %d rows made, %d selects; store %v", made, made2, selects, v.st.Peek())
	}

	// A store's Update of a picked item runs its row's Select alone.
	made, selects = v.step(tt, func() { v.st.Update(func(l *[]storeTodo) { (*l)[3].Title = "4" }) })
	if made != 0 || selects != 1 || !tt.HasText("4") {
		t.Errorf("a store's Update: %d rows made, %d selects; want 0, 1", made, selects)
	}
	if len(tt.Untracked()) != 0 || len(tt.StoreWrites()) != 0 || len(tt.OwnedWrites()) != 0 {
		t.Errorf("reported %v %v %v", tt.Untracked(), tt.StoreWrites(), tt.OwnedWrites())
	}
}

// A Pick may order the items, leave out indices out of range, and pick a
// key twice: the first wins.
func TestForStorePickOrders(t *testing.T) {
	st := NewStore([]storeTodo{{1, "a", false}, {2, "b", false}, {3, "c", false}})
	tt := NewTester(func() {
		ForStore(Pick(st, func(l []storeTodo) []int { return []int{2, 9, 0, 2, -1} }), todoID, func(t *Store[storeTodo]) {
			Text(t.Select(func(t *storeTodo) string { return t.Title }))
		})
	}, 200, 200)
	if got := tt.Texts(); !slices.Equal(got, []string{"c", "a"}) {
		t.Errorf("texts %q, want [c a]", got)
	}
}

// Of the items of one key the first picked has the row, as the oldest
// unread message of a conversation: once its row's Update takes it out,
// the row shows the next, and its Updates write that one, also a second
// Update in the same handler as the first, which writes the same item.
func TestForStorePickNextOfKey(t *testing.T) {
	type message struct {
		Chat       int
		Text, Note string
		Read       bool
	}
	st := NewStore([]message{{1, "old", "", true}, {1, "one", "", false}, {1, "two", "", false}, {2, "other", "", false}})
	rows := map[int]*Store[message]{}
	read := func(m *message) { m.Read = true }
	tt := NewTester(func() {
		unread := Pick(st, func(l []message) []int {
			var ix []int
			for i, m := range l {
				if !m.Read {
					ix = append(ix, i)
				}
			}
			return ix
		})
		Column().Children(func() {
			ForStore(unread, func(m message) int { return m.Chat }, func(m *Store[message]) {
				rows[m.Peek().Chat] = m
				text := m.Field(func(m *message) *string { return &m.Text })
				Text(func() string { return text.Get() })
			})
			Button("Read").OnClick(func() {
				rows[1].Update(read)
				rows[1].Update(func(m *message) { m.Note = "last" })
			})
		})
	}, 300, 200)
	for _, want := range [][]string{{"one", "other", "Read"}, {"two", "other", "Read"}} {
		if got := tt.Texts(); !slices.Equal(got, want) {
			t.Fatalf("texts %q, want %q", got, want)
		}
		rows[1].Update(read)
		tt.Frame()
	}
	if got := tt.Texts(); !slices.Equal(got, []string{"other", "Read"}) {
		t.Fatalf("all read: texts %q", got)
	}
	st.Update(func(l *[]message) { (*l)[2].Read = false })
	tt.Frame()
	if err := tt.Click("Read"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if l := st.Peek(); !l[2].Read || l[2].Note != "last" || l[0].Note != "" {
		t.Errorf("two Updates in a handler left %v", l)
	}
	if n := len(tt.StoreWrites()); n != 0 {
		t.Errorf("reported %v", tt.StoreWrites())
	}
}
