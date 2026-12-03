package ui

import "testing"

// Rows keyed after they are built, the usual way to key rows, move no
// node: each row's identity takes the node the row was built in, so a
// late key costs the same whatever the number of rows, and no content is
// copied between nodes or found by walking the siblings (#1974).
func TestLateKeyedRowsMoveNoNode(t *testing.T) {
	const rows = 200
	built := make([]*node, rows)
	moved := 0
	tt := NewTester(func(c *Context) {
		Column(c).Children(func() {
			for i := range rows {
				b := Box(c)
				built[i] = b.lookup()
				if b.Key(i).Children(func() { Text(c, "row") }).lookup() != built[i] {
					moved++
				}
			}
		})
	}, 200, 400)
	for range 3 {
		tt.Frame()
	}
	if moved != 0 {
		t.Fatalf("%d late keys moved the row out of the node it was built in", moved)
	}
	// The rows are the column's children, in the order they were built.
	col := tt.rt.c.root.first
	i := 0
	for e := col.first; e != nil; e = e.next {
		if i >= rows || e != built[i] {
			t.Fatalf("the column's child %d is not the row built there", i)
		}
		i++
	}
	if i != rows {
		t.Fatalf("the column holds %d rows, not %d", i, rows)
	}
}
