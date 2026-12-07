package ui

import (
	"fmt"
	"testing"

	"github.com/egoist/mygo/style"
)

// sidewaysList shows a header and a list whose rows are 600 wide in a
// window 300 wide, the header going with them.
func sidewaysList(rtl bool) *Tester {
	tt := NewTester(func() {
		Column().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
			head := Row().Style(style.Height(20), style.NoShrink(true), style.Overflow(style.Clip)).Children(func() {
				Text("Name").Style(style.Width(500), style.NoShrink(true))
				Text("Size").Style(style.Width(100), style.NoShrink(true))
			})
			List(ints(50), self, func(i int, _ ListRow) {
				Row().Children(func() {
					Text("file").Style(style.Width(500), style.NoShrink(true))
					Textf("%d KB", i).Style(style.Width(100), style.NoShrink(true))
				})
			}).RowHeight(20).RowStyle(style.Padding(0)).
				Style(style.Padding(0)).RowWidth(600).ScrollWith(head)
		})
	}, 300, 200)
	if rtl {
		tt.SetDirection(RightToLeft)
	}
	return tt
}

// TestListRowWidth scrolls a List whose rows are wider than it sideways,
// a header going with it through ScrollWith, and down, the header
// staying.
func TestListRowWidth(t *testing.T) {
	tt := sidewaysList(false)
	size, cell := textBox(tt, "Size"), textBox(tt, "0 KB")
	if size.X != 500 || cell.X != 500 {
		t.Fatalf("before scrolling: the header's Size at %v, the cell under it at %v, want 500", size.X, cell.X)
	}
	tt.Scroll(Point{150, 100}, 300, 0)
	size, cell = textBox(tt, "Size"), textBox(tt, "0 KB")
	if size.X != 200 || cell.X != 200 {
		t.Errorf("scrolled 300 sideways: the header's Size at %v, the cell under it at %v, want 200", size.X, cell.X)
	}
	// As far as the rows go, not further.
	tt.Scroll(Point{150, 100}, 300, 0)
	if size = textBox(tt, "Size"); size.X != 200 {
		t.Errorf("scrolled past the end: Size at %v, want 200", size.X)
	}
	tt.Scroll(Point{150, 100}, 0, 200)
	if after := textBox(tt, "Size"); after.Y != size.Y || after.X != size.X {
		t.Errorf("scrolled down: the header moved from %v to %v", size, after)
	}
	if r := textBox(tt, "10 KB"); r.Y != cell.Y || r.X != 200 {
		t.Errorf("scrolled 200 down: the eleventh row at %v, want where the first was, %v", r, cell)
	}
	// Shift turns the wheel sideways.
	tt.HoldModifiers(Shift)
	tt.Scroll(Point{150, 100}, 0, -300)
	tt.HoldModifiers(0)
	if r := textBox(tt, "10 KB"); r.X != 500 {
		t.Errorf("Shift and the wheel up: the cell at %v, want back at 500", r.X)
	}
	// A bar shows where the view is sideways: half as long as its track,
	// which leaves room for the vertical bar's corner.
	if !paints(tt, func(op sceneOp) bool { return op.H == 6 && op.W > 120 && op.W <= 150 }) {
		t.Error("no sideways scroll bar")
	}
}

// TestListRowWidthRightToLeft starts the rows of a list scrolling
// sideways at their right, right to left, the header with them.
func TestListRowWidthRightToLeft(t *testing.T) {
	tt := sidewaysList(true)
	name, file := textBox(tt, "Name"), textBox(tt, "file")
	if name.X != file.X || name.W != file.W || name.X+name.W != 300 {
		t.Fatalf("at the start right to left, Name shows over %v+%v and the cell under it over %v+%v", name.X, name.W, file.X, file.W)
	}
	tt.Scroll(Point{150, 100}, -300, 0)
	size, kb := textBox(tt, "Size"), textBox(tt, "0 KB")
	if size.X != kb.X || size.X != 0 {
		t.Errorf("scrolled to the end right to left, Size shows at %v and the cell under it at %v, want 0", size.X, kb.X)
	}
}

// TestListRowWidthFits grows the rows of a List to its width where they
// ask for less, and keeps it from scrolling sideways.
func TestListRowWidthFits(t *testing.T) {
	var l *ListElement[int, int]
	tt := NewTester(func() {
		l = List(ints(5), self, textRow).RowHeight(20).RowWidth(100)
	}, 300, 200)
	if r, _ := rowBox(l, 0); r.W != 300 {
		t.Errorf("a row asking for 100 in a list 300 wide is %v wide", r.W)
	}
	tt.Scroll(Point{150, 100}, 100, 0)
	if l.ScrollX() != 0 {
		t.Errorf("a list whose rows fit scrolled sideways to %v", l.ScrollX())
	}
}

// TestListRevealsSideways scrolls a list sideways to show a row's part
// that gets the focus.
func TestListRevealsSideways(t *testing.T) {
	var l *ListElement[int, int]
	tt := NewTester(func() {
		l = List(ints(5), self, func(i int, _ ListRow) {
			Box().Style(style.Width(500), style.NoShrink(true))
			Button(fmt.Sprintf("Open %d", i))
		}).RowStyle(style.Direction(style.Horizontal)).RowHeight(30).RowWidth(700)
	}, 300, 200)
	tt.Key(0, KeyTab)
	tt.Key(0, KeyTab)
	if b, _ := tt.Find("Open 0"); b.X+b.W > 300 || b.X < 0 {
		t.Errorf("the button with the focus shows at %v in a list 300 wide (scrolled %v)", b, l.ScrollX())
	}
}

// endList shows a list of n rows, 20 high in a window 200 high, calling
// EndReached with near.
func endList(n *Signal[int], near int, calls *[]int) (*Tester, **ListElement[int, int]) {
	var l *ListElement[int, int]
	tt := NewTester(func() {
		l = List(func() []int { return ints(n.Get()) }, self, textRow).RowHeight(20).
			Style(style.Padding(0)).NearEnd(near).
			EndReached(func(last int) { *calls = append(*calls, last) })
	}, 300, 200)
	return tt, &l
}

// TestListEndReachedWheel calls EndReached once the wheel brings the rows
// in view near the end, once for them.
func TestListEndReachedWheel(t *testing.T) {
	n := NewSignal(50)
	var calls []int
	tt, _ := endList(n, 5, &calls)
	if len(calls) != 0 {
		t.Fatalf("called %v before scrolling", calls)
	}
	tt.Scroll(Point{150, 100}, 0, 500) // rows 25 to 34
	if len(calls) != 0 {
		t.Fatalf("called %v far from the end", calls)
	}
	tt.Scroll(Point{150, 100}, 0, 300) // rows 40 to 49
	tt.Frame()
	if len(calls) != 1 || calls[0] != 49 {
		t.Fatalf("called %v near the end, want [49]", calls)
	}
	tt.Scroll(Point{150, 100}, 0, -20)
	tt.Frame()
	if len(calls) != 1 {
		t.Errorf("called %v again while near the end", calls)
	}
}

// TestListEndReachedAfterLoading calls EndReached again once a page loaded
// and the user scrolled near the new end, not as the page comes.
func TestListEndReachedAfterLoading(t *testing.T) {
	n := NewSignal(50)
	var calls []int
	tt, _ := endList(n, 0, &calls)
	tt.Scroll(Point{150, 100}, 0, 1000)
	tt.Frame()
	if len(calls) != 1 {
		t.Fatalf("called %v at the end", calls)
	}
	n.Set(100)
	tt.Frame()
	tt.Frame()
	if len(calls) != 1 {
		t.Fatalf("called %v as rows came", calls)
	}
	tt.Scroll(Point{150, 100}, 0, 2000)
	tt.Frame()
	if len(calls) != 2 || calls[1] != 99 {
		t.Errorf("called %v at the new end, want a second call with 99", calls)
	}
}

// TestListEndReachedNotByTheApp leaves EndReached alone as the app
// scrolls the list to its end.
func TestListEndReachedNotByTheApp(t *testing.T) {
	n := NewSignal(50)
	var calls []int
	tt, l := endList(n, 0, &calls)
	(*l).ScrollToEnd()
	tt.Frame()
	(*l).ScrollBy(-100)
	tt.Frame()
	(*l).ScrollTo(49, style.End)
	tt.Frame()
	tt.Resize(300, 300)
	tt.Frame()
	if len(calls) != 0 {
		t.Errorf("called %v without the user scrolling", calls)
	}
}

// TestListEndReachedByTheKeys calls EndReached as the keys move the
// choice to the end.
func TestListEndReachedByTheKeys(t *testing.T) {
	sel := NewSignal(0)
	var calls []int
	tt := NewTester(func() {
		List(ints(30), self, textRow).RowHeight(20).Select(sel).Label("Rows").
			EndReached(func(last int) { calls = append(calls, last) })
	}, 300, 200)
	tt.Focus("Rows")
	tt.Key(0, KeyEnd)
	tt.Frame()
	if len(calls) != 1 || calls[0] != 29 {
		t.Errorf("called %v after End, want [29]", calls)
	}
}

// TestListSelectionColor fills the rows chosen with the list's color,
// with or without the focus, and its text color.
func TestListSelectionColor(t *testing.T) {
	sel := NewSignal(1)
	gray, light := style.Hex("#3a3a3c"), style.Hex("#fafafa")
	var plain, colored *ListElement[int, int]
	tt := NewTester(func() {
		Row().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
			colored = List(ints(3), self, textRow).Select(sel).SelectionColor(gray).Label("Colored")
			plain = List(ints(3), self, textRow).Select(sel).SelectionTextColor(light).Label("Plain")
		})
	}, 400, 200)
	look := func(l *ListElement[int, int]) (style.Color, style.Color) {
		st := tt.e.style(nodeOfRow(l, 1))
		return st.Background, st.TextColor
	}
	if bg, fg := look(colored); bg != gray || fg != style.Palette.Text {
		t.Errorf("without the focus, a row chosen in the colored list is %v on %v", fg, bg)
	}
	if bg, fg := look(plain); bg != style.Palette.SurfacePressed || fg.IsSet() {
		t.Errorf("without the focus, a row chosen in the plain list is %v on %v, want the gray", fg, bg)
	}
	tt.Focus("Plain")
	if bg, fg := look(plain); bg != style.Palette.Accent || fg != light {
		t.Errorf("with the focus, a row chosen in the plain list is %v on %v", fg, bg)
	}
	tt.Focus("Colored")
	if bg, _ := look(colored); bg != gray {
		t.Errorf("with the focus, a row chosen in the colored list is on %v", bg)
	}
}
