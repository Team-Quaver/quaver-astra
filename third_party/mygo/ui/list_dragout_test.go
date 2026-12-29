package ui

import (
	"slices"
	"testing"

	"github.com/egoist/mygo/style"
)

// TestListDragRows drags rows out of a list onto a row inside it, onto
// what is around it, and onto a target beside it: the rows chosen when the
// row pressed is one of them, the value the list made of them.
func TestListDragRows(t *testing.T) {
	items := []string{"a", "b", "c", "d", "e", "f"}
	set := NewSet[string]()
	var asked [][]int
	var intoD, around, trash [][]string
	overAround := false
	tt := NewTester(func() {
		Column().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
			wrap := Column().Style(style.Height(300)).Children(func() {
				List(items, func(s string) string { return s }, func(s string, r ListRow) {
					Text(s)
					if s == "d" {
						r.Element().OnDrop(func(v []string, _ Point) { intoD = append(intoD, v) })
					}
				}).RowHeight(30).SelectMany(set).DragRows(func(rows []int) any {
					asked = append(asked, slices.Clone(rows))
					var names []string
					for _, r := range rows {
						if items[r] == "f" {
							return nil // f stays
						}
						names = append(names, items[r])
					}
					return names
				})
			})
			wrap.OnDrop(func(v []string, _ Point) { around = append(around, v) }).
				OnDragOver(func(_ []string, in bool) { overAround = in })
			Box().Style(style.Width(200), style.Height(60)).Label("Trash").
				OnDrop(func(v []string, _ Point) { trash = append(trash, v) })
		})
	}, 300, 400)
	// One row, not chosen, onto d's row.
	a, d := textBox(tt, "a"), textBox(tt, "d")
	tt.Drag(a.Center(), d.Center())
	if len(intoD) != 1 || !slices.Equal(intoD[0], []string{"a"}) || len(around) != 0 {
		t.Fatalf("a onto d: d got %v, around %v", intoD, around)
	}
	// The rows chosen, as one is pressed, onto the trash: a press on one of
	// several chosen keeps them.
	tt.Click("b")
	clickWith(tt, "c", Cmd)
	trashBox, _ := tt.Find("Trash")
	c := textBox(tt, "c")
	tt.Press(c.Center(), 0)
	tt.MoveTo(Point{c.X, textBox(tt, "f").Y + 60})
	if !overAround {
		t.Error("the rows over the list are over what is around it too")
	}
	tt.MoveTo(trashBox.Center())
	tt.Release(trashBox.Center())
	if len(trash) != 1 || !slices.Equal(trash[0], []string{"b", "c"}) {
		t.Fatalf("b and c chosen onto the trash: it got %v (asked %v)", trash, asked)
	}
	if !set.PeekHas("b") || !set.PeekHas("c") {
		t.Errorf("dragging the rows chosen changed them to %v", set.PeekKeys())
	}
	// A row that does not drag stays: its press chooses it.
	f := textBox(tt, "f")
	tt.Drag(f.Center(), trashBox.Center())
	if len(trash) != 1 {
		t.Errorf("f, which does not drag, dropped %v", trash[1:])
	}
	// The list takes nothing of its own: what it drags goes around it.
	b, e := textBox(tt, "b"), textBox(tt, "e")
	tt.Drag(b.Center(), e.Center())
	if len(around) != 1 || !slices.Equal(around[0], []string{"b"}) {
		t.Errorf("b onto e: around got %v", around)
	}
}

// TestListDragLabel shows the label of the rows dragged beside the pointer
// in place of the copy of the row, with their number on its corner.
func TestListDragLabel(t *testing.T) {
	items := []string{"a", "b", "c", "d", "e"}
	set := NewSet[string]()
	tt := NewTester(func() {
		List(items, func(s string) string { return s }, textOf).RowHeight(40).SelectMany(set).
			DragRows(func(rows []int) any { return items[rows[0]] }).
			DragLabel(func(rows []int) string {
				if items[rows[0]] == "c" {
					return ""
				}
				return "row " + items[rows[0]]
			})
	}, 300, 400)
	dragging := func(from string) {
		r, d := textBox(tt, from), textBox(tt, "d")
		tt.Press(r.Center(), 0)
		tt.MoveTo(Point{r.X, d.Y})
		tt.MoveTo(d.Center())
	}
	dragging("a")
	if !tt.HasText("row a") && !paintsText(tt, "row a") {
		t.Error("no label as a drags")
	}
	tt.Key(0, KeyEscape)
	tt.Release(textBox(tt, "d").Center())
	dragging("c")
	if paintsText(tt, "row c") {
		t.Error("a label for c, whose label is empty")
	}
	tt.Key(0, KeyEscape)
	tt.Release(textBox(tt, "d").Center())
	// Several rows: their number on the label's corner.
	tt.Click("a")
	clickWith(tt, "b", Cmd)
	dragging("b")
	if !paints(tt, func(op sceneOp) bool { return op.H == 18 && op.W >= 18 && op.W < 30 }) {
		t.Error("no badge counting the rows dragged")
	}
	tt.Key(0, KeyEscape)
	tt.Release(textBox(tt, "d").Center())
}

func textOf(s string, _ ListRow) { Text(s) }

// paintsText reports whether the last frame painted the text s, its
// glyphs shaped as a label is.
func paintsText(tt *Tester, s string) bool {
	d, ok := tt.e.gesture.(*dragger)
	if !ok || d.active == nil {
		return false
	}
	o, ok := d.active.shower.(*outDrag)
	return ok && o.label == s && o.noCopy()
}

// TestListDragRowsAndReorder panics: a list does one or the other.
func TestListDragRowsAndReorder(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Error("no panic")
		}
	}()
	NewTester(func() {
		List([]int{1}, self, textRow).Reorder(func([]int, int) {}).DragRows(func([]int) any { return nil })
	}, 100, 100)
}

// TestDragScrollsContainers scrolls a scroll view as a value is dragged
// near its bottom, step by step while the pointer stays, until it shows
// the target at its end.
func TestDragScrollsContainers(t *testing.T) {
	var got []string
	var view Element
	tt := NewTester(func() {
		Column().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
			Text("Drag me").Style(style.Height(30)).Drag("value")
			view = ScrollView().Style(style.Height(200)).Children(func() {
				for range 10 {
					Box().Style(style.Height(50), style.NoShrink(true))
				}
				Box().Style(style.Height(50), style.NoShrink(true)).Label("Target").
					OnDrop(func(v string, _ Point) { got = append(got, v) })
			})
		})
	}, 300, 300)
	src := textBox(tt, "Drag me")
	b := view.Bounds()
	tt.Press(src.Center(), 0)
	tt.MoveTo(Point{src.X, b.Y + 50})
	at := Point{b.X + 50, b.Y + b.H - 4}
	tt.MoveTo(at)
	before := tt.e.x(view.id).scroll.scrollY
	for range 60 {
		tt.Frame()
	}
	after := tt.e.x(view.id).scroll.scrollY
	if after <= before {
		t.Fatalf("the view did not scroll near its bottom: %v then %v", before, after)
	}
	target, _ := tt.Find("Target")
	tt.MoveTo(target.Center())
	tt.Release(target.Center())
	if !slices.Equal(got, []string{"value"}) {
		t.Errorf("the target scrolled into view got %v", got)
	}
}
