package ui

import (
	"fmt"
	"slices"
	"testing"
)

// eqToast is an item a store can't compare with ==: its buttons hold
// funcs. Its Equal compares what it shows, not what its buttons run.
type eqToast struct {
	ID      int
	Text    string
	Buttons []eqButton
}

type eqButton struct {
	Title string
	Run   func()
}

func (t eqToast) Equal(o eqToast) bool {
	return t.ID == o.ID && t.Text == o.Text &&
		slices.EqualFunc(t.Buttons, o.Buttons, func(a, b eqButton) bool { return a.Title == b.Title })
}

func eqToastID(t eqToast) int { return t.ID }

func eqToasts(n int) []eqToast {
	var l []eqToast
	for i := range n {
		l = append(l, eqToast{ID: i, Text: fmt.Sprintf("toast %d", i), Buttons: []eqButton{{"Open", func() {}}}})
	}
	return l
}

// Over a store of a slice of a type with an Equal method, an Update that
// changes one item runs that row's Select alone, and one that changes
// only what Equal ignores (a button's func) runs none: without Equal,
// each Update would run every row's.
func TestStoreEqualMethodCutsOffRows(t *testing.T) {
	st := NewStore(eqToasts(10))
	selects := 0
	rows := map[int]*Store[eqToast]{}
	tt := NewTester(func() {
		ForStore(st, eqToastID, func(t *Store[eqToast]) {
			rows[t.Peek().ID] = t
			Text(t.Select(func(t *eqToast) string { selects++; return t.Text }))
		})
	}, 400, 600)
	if selects != 10 {
		t.Fatalf("%d selects ran as the rows were made, want 10", selects)
	}
	selects = 0
	st.Update(func(l *[]eqToast) { (*l)[3].Text = "three" })
	tt.Frame()
	if selects != 1 || !tt.HasText("three") {
		t.Errorf("one item's text changed: %d selects ran, want 1", selects)
	}
	selects = 0
	ran := false
	st.Update(func(l *[]eqToast) { (*l)[5].Buttons = []eqButton{{"Open", func() { ran = true }}} })
	tt.Frame()
	if selects != 0 {
		t.Errorf("a button's func changed: %d selects ran, want 0", selects)
	}
	rows[5].Peek().Buttons[0].Run()
	if !ran {
		t.Error("the row's store does not give the new func")
	}
	// A row's own Update, as a store's: its Select alone.
	selects = 0
	rows[7].Update(func(t *eqToast) { t.Text = "seven" })
	tt.Frame()
	if selects != 1 || st.Peek()[7].Text != "seven" {
		t.Errorf("a row's Update: %d selects ran, want 1", selects)
	}
	if len(tt.StoreWrites()) != 0 {
		t.Errorf("reported %v", tt.StoreWrites())
	}
}

// Over a list that is not a store (a filtered view of one), the same:
// rows whose items Equal says are unchanged run nothing, and still take
// the new item, so that a handler reading it finds its new func.
func TestForStoreOfListEqualMethod(t *testing.T) {
	st := NewStore(eqToasts(10))
	selects := 0
	rows := map[int]*Store[eqToast]{}
	tt := NewTester(func() {
		newest := func() []eqToast { l := st.Get(); return l[len(l)-5:] }
		ForStore(newest, eqToastID, func(t *Store[eqToast]) {
			rows[t.Peek().ID] = t
			Text(t.Select(func(t *eqToast) string { selects++; return t.Text }))
		})
	}, 400, 600)
	selects = 0
	ran := false
	st.Update(func(l *[]eqToast) {
		(*l)[6].Text = "six"
		(*l)[8].Buttons = []eqButton{{"Open", func() { ran = true }}}
	})
	tt.Frame()
	if selects != 1 || !tt.HasText("six") {
		t.Errorf("one item's text changed: %d selects ran, want 1", selects)
	}
	rows[8].Peek().Buttons[0].Run()
	if !ran {
		t.Error("the row's store does not give the new func")
	}
}

// A store of a type with an Equal method, read whole, wakes its readers
// only when Equal says the value changed.
func TestStoreRootEqualMethod(t *testing.T) {
	st := NewStore(eqToast{ID: 1, Text: "a"})
	runs := 0
	tt := NewTester(func() {
		Text(func() string { runs++; return st.Get().Text })
	}, 200, 100)
	st.Update(func(t *eqToast) { t.Buttons = []eqButton{{"", nil}} })
	tt.Frame()
	if runs != 2 {
		t.Errorf("a button added: %d runs, want 2", runs)
	}
	st.Update(func(t *eqToast) { t.Buttons = []eqButton{{"", func() {}}} })
	tt.Frame()
	if runs != 2 {
		t.Errorf("a func changed: %d runs, want 2", runs)
	}
}

type eqDoc struct {
	Title string
	Tags  []string
}

func (d *eqDoc) Equal(o *eqDoc) bool { return d.Title == o.Title }

type eqPoint struct{ X, Y int }

func (p *eqPoint) Equal(o *eqPoint) bool { return *p == *o }

// A store of a pointer is not compared with its Equal: the shallow copy
// last told is the same pointer, so Equal would compare what it points to
// with itself. A write through it wakes readers as it did without Equal,
// by == of what it points to for a pointer to a flat value.
func TestStorePointerEqualMethodUnused(t *testing.T) {
	doc := NewStore(&eqDoc{Title: "a"})
	pt := NewStore(&eqPoint{1, 2})
	docs, pts := 0, 0
	tt := NewTester(func() {
		Text(func() string { docs++; return doc.Get().Title })
		Text(func() string { pts++; return fmt.Sprint(pt.Get().X) })
	}, 200, 100)
	doc.Update(func(d **eqDoc) { (*d).Title = "b" })
	pt.Update(func(p **eqPoint) { (*p).X = 5 })
	tt.Frame()
	if docs != 2 || pts != 2 {
		t.Errorf("written through the pointer: %d and %d runs, want 2 and 2", docs, pts)
	}
	pt.Update(func(p **eqPoint) {})
	tt.Frame()
	if pts != 2 {
		t.Errorf("a point not changed: %d runs, want 2", pts)
	}
}
