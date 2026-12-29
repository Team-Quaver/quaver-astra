package ui

import (
	"testing"

	"github.com/egoist/mygo/style"
)

// A tree shows the item chosen in the accent while it has the focus, its
// arrow in the accent's text color, and a chevron turning as it opens.
func TestTreeLooks(t *testing.T) {
	roots := []*tnode{dir("lib", dir("util.go")), dir("README.md")}
	sel := NewSignal("")
	open := NewSet[string]()
	var tree *TreeElement[*tnode, string]
	tt := NewTester(func() {
		tree = Tree(roots, func(n *tnode) string { return n.name }, func(n *tnode) []*tnode { return n.kids },
			func(n *tnode, r TreeRow) { Text(n.name) }).Expanded(open).Select(sel).Label("Files")
	}, 400, 300)
	tt.Click("lib")
	row := nodeOfRow(tree.ListElement, 0)
	if bg := tt.e.style(row).Background; bg != style.Palette.Accent {
		t.Errorf("the item chosen, with the focus, is on %v", bg)
	}
	arrow := tt.e.n(tt.e.n(row).first).first
	if tt.e.x(arrow).more.draw == nil {
		t.Fatal("lib, which has children, draws no arrow")
	}
	lib := textBox(tt, "lib")
	tt.ClickAt(Point{lib.X - 4 - 8, lib.Center().Y})
	if !open.PeekHas("lib") {
		t.Error("a click on the arrow did not open lib")
	}
	if !tt.HasText("util.go") {
		t.Error("lib opened shows no util.go")
	}
}
