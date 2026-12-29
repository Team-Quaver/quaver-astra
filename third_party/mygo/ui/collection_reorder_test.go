package ui

import (
	"fmt"
	"slices"
	"testing"
)

// reorderProbe makes the content of an item of a collection: a field
// labeled after it, whose text is a signal of its own, and counts what
// it made. A row or cell made anew gets a field without the text typed.
type reorderProbe struct {
	made   int
	fields map[int]*Signal[string]
}

func (p *reorderProbe) row(i int) {
	if p.fields == nil {
		p.fields = map[int]*Signal[string]{}
	}
	p.made++
	s := NewSignal("")
	p.fields[i] = s
	TextInput(s).Label(fmt.Sprint("Edit ", i))
}

// checkReorder types into the field of item 5, has reorder change the
// items, and checks that nothing was made anew, that the field kept its
// text and the focus, and that the items show in their new order.
func checkReorder(t *testing.T, tt *Tester, p *reorderProbe, reorder func(), want []int) {
	t.Helper()
	if err := tt.Focus("Edit 5"); err != nil {
		t.Fatal(err)
	}
	tt.Type("typed")
	text := p.fields[5].Peek()
	focused := tt.e.focused
	made := p.made
	before := tt.Stats()
	reorder()
	tt.Frame()
	if n := p.made - made; n != 0 {
		t.Errorf("reordering the items made %d of them anew, %d nodes", n, diff(tt.Stats(), before).Made)
	}
	if got := p.fields[5].Peek(); got != text {
		t.Errorf("item 5's field holds %q after the reorder, want %q, typed", got, text)
	}
	if tt.e.focused != focused || tt.find("Edit 5") != focused {
		t.Errorf("item 5's field lost the focus in the reorder")
	}
	var order []int
	var at []float32
	for _, i := range want {
		r, ok := tt.Find(fmt.Sprint("Edit ", i))
		if !ok {
			t.Fatalf("item %d shows no field after the reorder", i)
		}
		order = append(order, i)
		at = append(at, r.Y*10000+r.X)
	}
	if !slices.IsSorted(at) {
		t.Errorf("items %v show at %v, out of order", order, at)
	}
}

// A GridView keeps the cells of the items that stay as they are only
// reordered, as before 1.0, where a cell was keyed by its item.
func TestGridViewKeepsCellsAcrossAReorder(t *testing.T) {
	items := NewSignalFunc(ints(12), nil)
	p := &reorderProbe{}
	tt := NewTester(func() {
		GridView(items, self, func(i int, r ListRow) { p.row(i) }).CellSize(100, 60)
	}, 448, 400) // 4 columns, 3 rows
	if p.made != 12 {
		t.Fatalf("made %d cells of 12", p.made)
	}
	// Within the row of 4 to 7, and from row to row.
	want := []int{0, 1, 2, 3, 4, 7, 6, 5, 8, 9, 10, 11}
	checkReorder(t, tt, p, func() { items.Set(slices.Clone(want)) }, want)
	want = []int{11, 10, 9, 8, 7, 6, 5, 4, 3, 2, 1, 0}
	checkReorder(t, tt, p, func() { items.Set(slices.Clone(want)) }, want)
}

// A Tree keeps the rows of the items that stay as they are only
// reordered, as a List does.
func TestTreeKeepsRowsAcrossAReorder(t *testing.T) {
	type node struct {
		id   int
		kids []*node
	}
	nodes := map[int]*node{}
	for i := range 8 {
		nodes[i] = &node{id: i}
	}
	// 0 holds 4, 5 and 6, open.
	nodes[0].kids = []*node{nodes[4], nodes[5], nodes[6]}
	roots := NewSignalFunc([]*node{nodes[0], nodes[1], nodes[2], nodes[3], nodes[7]}, nil)
	p := &reorderProbe{}
	open := NewSet[int]()
	open.Add(0)
	tt := NewTester(func() {
		Tree(roots, func(n *node) int { return n.id }, func(n *node) []*node { return n.kids },
			func(n *node, r TreeRow) { p.row(n.id) }).Expanded(open)
	}, 300, 600)
	if p.made != 8 {
		t.Fatalf("made %d rows of 8", p.made)
	}
	// The roots reordered: 0 and what it holds go last.
	checkReorder(t, tt, p, func() {
		roots.Set([]*node{nodes[3], nodes[1], nodes[2], nodes[7], nodes[0]})
	}, []int{3, 1, 2, 7, 0, 4, 5, 6})
	// Kept, the rows tell assistive technology where their items are now
	// among their siblings.
	posOf := func(i int) int {
		id := tt.find(fmt.Sprint("Edit ", i))
		for id != 0 && tt.e.x(id).role != RoleTreeItem {
			id = tt.e.n(id).parent
		}
		if id == 0 {
			t.Fatalf("item %d has no row", i)
		}
		return tt.e.x(id).acc.posInSet
	}
	if a, b := posOf(3), posOf(0); a != 1 || b != 5 {
		t.Errorf("after the reorder, items 3 and 0 are %d and %d among the roots, want 1 and 5", a, b)
	}
	// The children reordered, the same nodes in another order: 5 goes
	// first among them.
	checkReorder(t, tt, p, func() {
		nodes[0].kids = []*node{nodes[5], nodes[4], nodes[6]}
		roots.Set(slices.Clone(roots.Peek()))
	}, []int{3, 1, 2, 7, 0, 5, 4, 6})
	if a, b := posOf(5), posOf(4); a != 1 || b != 2 {
		t.Errorf("after the reorder, items 5 and 4 are %d and %d among their siblings, want 1 and 2", a, b)
	}
}
