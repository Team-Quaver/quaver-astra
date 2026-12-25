package ui

import "testing"

// zeroApp is an app's model made as a struct literal, as tests make one:
// its store and signal are zero values, used in place.
type zeroApp struct {
	todos Store[[]storeTodo]
	hover Signal[bool]
	tags  Signal[[]string]
}

// A zero Store and Signal, fields of a model made as &zeroApp{}, work as
// NewStore's and NewSignalFunc(v, nil)'s do: a ForStore follows the
// store, rows write it, and each Set of the signal wakes its readers.
func TestZeroStoreAndSignal(t *testing.T) {
	a := &zeroApp{}
	made, titles, hovers, tags := 0, 0, 0, 0
	rows := map[int]*Store[storeTodo]{}
	tt := NewTester(func() {
		Column().Children(func() {
			Text(func() string {
				hovers++
				if a.hover.Get() {
					return "hovering"
				}
				return "away"
			})
			Text("tags").Hidden(func() bool { tags++; return len(a.tags.Get()) > 3 })
			ForStore(&a.todos, todoID, func(t *Store[storeTodo]) {
				made++
				rows[t.Peek().ID] = t
				Text(t.Select(func(t *storeTodo) string { titles++; return t.Title }))
			})
		})
	}, 400, 300)
	if made != 0 || hovers != 1 || !tt.HasText("away") {
		t.Fatalf("made %d rows, %d hover runs; texts %q", made, hovers, tt.Texts())
	}

	a.todos.Update(func(l *[]storeTodo) { *l = append(*l, storeTodo{ID: 1, Title: "one"}, storeTodo{ID: 2, Title: "two"}) })
	tt.Frame()
	if made != 2 || !tt.HasText("one") || !tt.HasText("two") {
		t.Fatalf("after an Update: made %d rows; texts %q", made, tt.Texts())
	}
	titles = 0
	rows[2].Update(func(t *storeTodo) { t.Title = "Two" })
	tt.Frame()
	if titles != 1 || made != 2 || a.todos.Peek()[1].Title != "Two" || !tt.HasText("Two") {
		t.Errorf("a row's Update: %d titles ran, %d rows made, store %v", titles, made, a.todos.Peek())
	}

	// Each Set wakes, an equal one too, as NewSignalFunc(v, nil)'s.
	a.hover.Set(false)
	tt.Frame()
	if hovers != 2 || !tt.HasText("away") {
		t.Errorf("Set(false) of a zero Signal[bool]: %d runs, want 2", hovers)
	}
	a.hover.Set(true)
	tt.Frame()
	if hovers != 3 || !tt.HasText("hovering") {
		t.Errorf("Set(true): %d runs, want 3", hovers)
	}
	before := tags
	a.tags.Set(nil)
	tt.Frame()
	a.tags.Set(nil)
	tt.Frame()
	if tags != before+2 {
		t.Errorf("two Sets of a zero Signal[[]string] ran its reader %d times, want 2", tags-before)
	}
	if len(tt.Untracked()) != 0 || len(tt.OwnedWrites()) != 0 || len(tt.StoreWrites()) != 0 {
		t.Errorf("reported %v %v %v", tt.Untracked(), tt.OwnedWrites(), tt.StoreWrites())
	}
}

// A zero Store of a type == compares wakes nothing on an Update that
// leaves its value as it was, its first one included.
func TestZeroStoreFirstUpdateUnchanged(t *testing.T) {
	var st Store[storeTodo]
	runs := 0
	tt := NewTester(func() {
		Text(func() string { runs++; return st.Get().Title })
	}, 200, 100)
	st.Update(func(t *storeTodo) { t.Title = "" })
	tt.Frame()
	if runs != 1 {
		t.Errorf("an Update changing nothing ran the reader: %d runs, want 1", runs)
	}
	st.Update(func(t *storeTodo) { t.Title = "x" })
	tt.Frame()
	if runs != 2 || !tt.HasText("x") {
		t.Errorf("%d runs, want 2", runs)
	}
}
