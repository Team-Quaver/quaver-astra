package ui

import (
	"fmt"
	"image"
	"slices"
	"testing"
	"time"

	"github.com/egoist/mygo/internal/platform"
	"github.com/egoist/mygo/style"
)

// tcDrag presses at from, moves past where a drag starts, to to, and lets
// go there.
func tcDrag(tt *Tester, from, to Point) {
	tt.Press(from, 0)
	tt.MoveTo(Point{from.X + 8, from.Y + 8})
	tt.MoveTo(to)
	tt.Release(to)
}

// tcRect returns where the element named s is, by its label or text.
func tcRect(tt *Tester, s string) Rect {
	r, _ := tt.Find(s)
	return r
}

// tcBox makes a box w×h labeled label.
func tcBox(label string, w, h float32) Element {
	return Box().Label(label).Style(style.Width(w), style.Height(h), style.NoShrink(true))
}

// A press on a control taking clicks alone, inside an element that drags
// a value, drags that element once it moves, and is no click; a press that
// does not move clicks the control. Controls taking the pointer's moves,
// as a text input, keep them.
func TestDragAroundControls(t *testing.T) {
	items := []string{"a", "b", "c", "d"}
	var moves [][]int
	clicked := ""
	var dropped []string
	text := NewSignal("")
	tt := NewTester(func() {
		Column().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
			List(ints(len(items)), self, func(i int, r ListRow) {
				ButtonBase().Style(style.Padding(8)).OnClick(func() { clicked += items[i] }).Children(func() { Text(items[i]) })
			}).Style(style.Height(200)).
				Reorder(func(rows []int, to int) { moves = append(moves, append(slices.Clone(rows), to)) })
			Row().Style(style.Gap(8), style.Padding(8)).Drag("card").Children(func() {
				Button("Open")
				TextInput(text).Label("Note").Style(style.Width(120))
			})
			tcBox("Target", 200, 60).OnDrop(func(v string, _ Point) { dropped = append(dropped, v) })
		})
	}, 300, 400)
	b, d := tcRect(tt, "b"), tcRect(tt, "d")
	// b's button, below d's middle: before the end.
	tcDrag(tt, Point{b.X, b.Center().Y}, Point{d.X, d.Y + d.H})
	if len(moves) != 1 || !slices.Equal(moves[0], []int{1, 4}) || clicked != "" {
		t.Fatalf("moves %v, clicked %q", moves, clicked)
	}
	// A press that does not move clicks the button.
	tt.Click("a")
	if clicked != "a" || len(moves) != 1 {
		t.Errorf("clicked %q, moves %v", clicked, moves)
	}
	// A button in an element with Drag drags it.
	open, target := tcRect(tt, "Open"), tcRect(tt, "Target")
	tcDrag(tt, Point{open.X + 4, open.Y + 4}, Point{target.X + 20, target.Y + 20})
	if !slices.Equal(dropped, []string{"card"}) {
		t.Errorf("dropped %q", dropped)
	}
	// A text input keeps the pointer's moves, to choose text.
	note := tcRect(tt, "Note")
	tcDrag(tt, Point{note.X + 4, note.Y + 4}, Point{target.X + 20, target.Y + 20})
	if len(dropped) != 1 {
		t.Errorf("a text input dragged its row: %q", dropped)
	}
}

// A value let go over no element taking it, past the window's edge, tells
// its source where, once.
func TestDragMissedPastTheEdge(t *testing.T) {
	var missed []Point
	tt := NewTester(func() {
		Column().Style(style.Gap(20), style.Padding(20)).Children(func() {
			tcBox("Source", 100, 40).Drag("hello").OnDragMissed(func(at Point) { missed = append(missed, at) })
			tcBox("Target", 200, 100).OnDrop(func(string, Point) { t.Error("the target took a value let go elsewhere") })
		})
	}, 400, 400)
	src := tcRect(tt, "Source")
	tcDrag(tt, Point{src.X + 10, src.Y + 10}, Point{450, -30})
	tt.Frame()
	if !slices.Equal(missed, []Point{{450, -30}}) {
		t.Fatalf("let go past the edge: missed %v", missed)
	}
}

// A button in a row DragRows leaves out, returning nil, keeps its click
// when the press moves a little, as far as would start a drag: the row has
// nothing to drag. A row that drags still takes the press.
func TestDragRowsNilKeepsButtonClick(t *testing.T) {
	items := []string{"header", "file"}
	clicked := 0
	var dropped []string
	tt := NewTester(func() {
		Column().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
			List(ints(len(items)), self, func(i int, r ListRow) {
				Row().Style(style.Padding(8), style.Gap(8)).Children(func() {
					Text(items[i])
					Button("Add " + items[i]).OnClick(func() {
						if i == 0 {
							clicked++
						}
					})
				})
			}).Style(style.Height(200)).DragRows(func(rows []int) any {
				if rows[0] == 0 {
					return nil
				}
				return "file"
			})
			tcBox("Target", 200, 60).OnDrop(func(v string, _ Point) { dropped = append(dropped, v) })
		})
	}, 300, 400)
	add := tcRect(tt, "Add header").Center()
	tt.Press(add, 0)
	tt.MoveTo(Point{add.X + 3, add.Y + 3})
	tt.MoveTo(Point{add.X + 6, add.Y + 5})
	tt.Release(Point{add.X + 6, add.Y + 5})
	if clicked != 1 {
		t.Fatalf("a press moving 8 DIPs on a row that does not drag: %d clicks", clicked)
	}
	file, target := tcRect(tt, "Add file"), tcRect(tt, "Target")
	tcDrag(tt, Point{file.X + 4, file.Y + 4}, Point{target.X + 20, target.Y + 20})
	if !slices.Equal(dropped, []string{"file"}) {
		t.Errorf("the row that drags dropped %v", dropped)
	}
}

// A source made no more, as one in a view that went away while it was
// dragged, goes on: its copy follows the pointer, and it drops where it
// is let go of.
func TestDragSourceGone(t *testing.T) {
	var dropped []string
	shown := NewSignal(true)
	tt := NewTester(func() {
		Column().Style(style.Gap(20), style.Padding(20)).Children(func() {
			Show(shown, func() {
				tcBox("Source", 100, 40).Drag("hello").Style(style.Background(style.RGB(255, 0, 0)))
			}, func() {
				tcBox("Other", 100, 40)
			})
			tcBox("Target", 200, 100).OnDrop(func(v string, _ Point) { dropped = append(dropped, v) })
		})
	}, 400, 400)
	src, target := tcRect(tt, "Source"), tcRect(tt, "Target")
	tt.Press(Point{src.X + 10, src.Y + 10}, 0)
	tt.MoveTo(Point{src.X + 30, src.Y + 30})
	shown.Set(false)
	tt.Frame()
	if _, ok := tt.Find("Source"); ok {
		t.Fatal("the source is still made")
	}
	tt.MoveTo(Point{target.X + 20, target.Y + 20})
	if c := tt.Image().RGBAAt(int(target.X+40), int(target.Y+20)); c.R < 150 || c.G > 100 {
		t.Errorf("no copy of the source under the pointer: %v", c)
	}
	tt.Release(Point{target.X + 20, target.Y + 20})
	if !slices.Equal(dropped, []string{"hello"}) {
		t.Fatalf("dropped %q", dropped)
	}
	// It is forgotten once let go of.
	tt.Frame()
	if c := tt.Image().RGBAAt(int(target.X+40), int(target.Y+20)); c.R > 150 && c.G < 100 {
		t.Errorf("the copy stays after the drop: %v", c)
	}
}

// An element taking the value made under a pointer that stands still, as
// in a view that just showed, is the one the value is over, and takes it.
func TestDragTargetBuiltUnderPointer(t *testing.T) {
	var dropped []string
	over := false
	shown := NewSignal(false)
	tt := NewTester(func() {
		Column().Style(style.Gap(20), style.Padding(20)).Children(func() {
			tcBox("Source", 100, 40).Drag("hello")
			Show(shown, func() {
				tcBox("Target", 200, 100).
					OnDrop(func(v string, _ Point) { dropped = append(dropped, v) }).
					OnDragOver(func(_ string, o bool) { over = o })
			})
		})
	}, 400, 400)
	src := tcRect(tt, "Source")
	p := Point{src.X + 20, src.Y + src.H + 60}
	tt.Press(Point{src.X + 10, src.Y + 10}, 0)
	tt.MoveTo(Point{src.X + 30, src.Y + 30})
	tt.MoveTo(p)
	shown.Set(true)
	tt.Frame()
	tt.Frame()
	if !over {
		t.Fatal("the target made under the pointer does not see the value")
	}
	tt.Release(p)
	if !slices.Equal(dropped, []string{"hello"}) {
		t.Fatalf("dropped %q", dropped)
	}
}

// An element takes values of several types, an OnDrop for each.
func TestDropSeveralTypes(t *testing.T) {
	var words []string
	var numbers []int
	tt := NewTester(func() {
		Column().Style(style.Gap(20), style.Padding(20)).Children(func() {
			tcBox("Word", 100, 40).Drag("hello")
			tcBox("Number", 100, 40).Drag(7)
			tcBox("Target", 200, 100).
				OnDrop(func(v string, _ Point) { words = append(words, v) }).
				OnDrop(func(v int, _ Point) { numbers = append(numbers, v) })
		})
	}, 400, 400)
	word, number, target := tcRect(tt, "Word"), tcRect(tt, "Number"), tcRect(tt, "Target")
	tcDrag(tt, Point{word.X + 10, word.Y + 10}, Point{target.X + 20, target.Y + 20})
	tcDrag(tt, Point{number.X + 10, number.Y + 10}, Point{target.X + 20, target.Y + 20})
	if !slices.Equal(words, []string{"hello"}) || !slices.Equal(numbers, []int{7}) {
		t.Errorf("dropped words %q, numbers %v", words, numbers)
	}
}

// A grid view's items drop where they were let go, though the pointer
// moved on before the next frame.
func TestGridViewReorderWherePressed(t *testing.T) {
	var moves [][]int
	tt := gridOf(12, NewSignal(-1), nil, &moves)
	from, to, five := tcRect(tt, "Item 0"), tcRect(tt, "Item 2"), tcRect(tt, "Item 5")
	at := Point{to.X + to.W + 20, to.Y}
	tt.Press(from.Center(), 0)
	tt.MoveTo(Point{from.X + 20, from.Y})
	tt.MoveTo(at)
	tt.pev(platform.SurfaceEvent{Kind: platform.PointerUp, X: float64(at.X), Y: float64(at.Y)})
	tt.pev(platform.SurfaceEvent{Kind: platform.PointerMove, X: float64(five.X), Y: float64(five.Y + 80)})
	tt.Frame()
	if len(moves) != 1 || !slices.Equal(moves[0], []int{0, 3}) {
		t.Errorf("moves %v", fmt.Sprint(moves))
	}
}

// A grid view that reorders its items takes other values dropped on it
// too.
func TestGridReorderTakesOtherDrops(t *testing.T) {
	var moves [][]int
	var words []string
	tt := NewTester(func() {
		Column().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
			tcBox("Word", 100, 40).Drag("hello")
			GridView(ints(12), self, func(i int, _ ListRow) { Textf("Item %d", i) }).CellSize(100, 60).
				Reorder(func(items []int, to int) { moves = append(moves, append(slices.Clone(items), to)) }).
				OnDrop(func(v string, _ Point) { words = append(words, v) })
		})
	}, 448, 400)
	word, one := tcRect(tt, "Word"), tcRect(tt, "Item 1")
	tcDrag(tt, Point{word.X + 10, word.Y + 10}, Point{one.X + 5, one.Y + 5})
	if !slices.Equal(words, []string{"hello"}) {
		t.Errorf("the grid took words %q", words)
	}
	from, to := tcRect(tt, "Item 0"), tcRect(tt, "Item 2")
	tt.Drag(from.Center(), Point{to.X + to.W + 20, to.Y})
	if len(moves) != 1 || !slices.Equal(moves[0], []int{0, 3}) {
		t.Errorf("moves %v", moves)
	}
}

// A list that reorders its rows takes other values dropped on it too.
func TestListReorderTakesOtherDrops(t *testing.T) {
	items := []string{"a", "b", "c"}
	var moves [][]int
	var words []string
	tt := NewTester(func() {
		Column().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
			tcBox("Word", 100, 40).Drag("hello")
			List(items, func(s string) string { return s }, func(s string, _ ListRow) {
				Text(s).Style(style.Padding(8))
			}).Style(style.Height(200)).
				Reorder(func(rows []int, to int) { moves = append(moves, append(slices.Clone(rows), to)) }).
				OnDrop(func(v string, _ Point) { words = append(words, v) })
		})
	}, 300, 400)
	word, b := tcRect(tt, "Word"), tcRect(tt, "b")
	tcDrag(tt, Point{word.X + 10, word.Y + 10}, Point{b.X + 5, b.Y + 5})
	if !slices.Equal(words, []string{"hello"}) {
		t.Errorf("the list took words %q", words)
	}
	a, c := tcRect(tt, "a"), tcRect(tt, "c")
	tcDrag(tt, Point{a.X, a.Center().Y}, Point{c.X, c.Y + c.H})
	if len(moves) != 1 || !slices.Equal(moves[0], []int{0, 3}) {
		t.Errorf("moves %v", moves)
	}
}

// A list running under bars floating over its ends, which its scroll bars
// keep clear of (ScrollbarInsets), scrolls as a row dragged nears a bar,
// and on over it, where the row still drops.
func TestListReorderScrollsUnderBars(t *testing.T) {
	var moves [][]int
	var l *ListElement[int, int]
	tt := NewTester(func() {
		Box().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
			l = List(ints(60), self, func(i int, _ ListRow) {
				Text(fmt.Sprint("row ", i)).Style(style.Padding(8))
			}).Style(style.Width(style.Fill), style.Height(style.Fill), style.Padding(64, 0, 84, 0)).
				Reorder(func(rows []int, to int) { moves = append(moves, append(slices.Clone(rows), to)) })
			l.ScrollbarInsets(style.Pad(64, 0, 84, 0))
			Box().Style(style.Position(style.Absolute), style.Left(0), style.Top(0), style.Width(300), style.Height(64), style.Background(style.RGBA(0, 0, 0, 0.01)))
			Box().Style(style.Position(style.Absolute), style.Left(0), style.Bottom(0), style.Width(300), style.Height(84), style.Background(style.RGBA(0, 0, 0, 0.01)))
		})
	}, 300, 400)
	r := tcRect(tt, "row 2")
	pos := func() float32 { return float32(l.v.top(l.v.anchor) + l.v.off) }
	hold := func(y float32) float32 {
		was := pos()
		tt.MoveTo(Point{r.X + 10, y})
		for range 10 {
			tt.Advance(16 * time.Millisecond)
		}
		return pos() - was
	}
	tt.Press(Point{r.X + 10, r.Center().Y}, 0)
	tt.MoveTo(Point{r.X + 10, r.Y})
	if d := hold(150); d != 0 {
		t.Fatalf("held in the middle, the list scrolled %v", d)
	}
	near := hold(400 - 84 - 8)
	over := hold(400 - 20)
	if near <= 0 || over <= near {
		t.Fatalf("held above the bottom bar the list scrolled %v, over it %v", near, over)
	}
	if dr := tt.e.madeDrops(); dr == nil || dr.valueOver != l.id {
		t.Fatal("over the bottom bar, the rows are not over the list")
	}
	if up := hold(20); up >= 0 {
		t.Fatalf("over the top bar the list scrolled %v", up)
	}
	hold(400 - 20)
	tt.Release(Point{r.X + 10, 400 - 20})
	if len(moves) != 1 || moves[0][1] <= 8 {
		t.Errorf("dropped over the bottom bar after scrolling: moves %v", moves)
	}
}

// tcDragOut drags row a of a list of four, whose rows DragLabel names
// label, onto row d, and returns the image as it is dragged, where the
// pointer is, and the color of the label's box.
func tcDragOut(t *testing.T, label string) (img *image.RGBA, x, y float32, surface style.Color) {
	items := []string{"a", "b", "c", "d"}
	tt := NewTester(func() {
		List(items, func(s string) string { return s }, func(s string, _ ListRow) {
			Row().Style(style.Height(40)).Children(func() { Text(s) })
		}).Style(style.Height(300)).
			DragRows(func(rows []int) any { return items[rows[0]] }).
			DragLabel(func([]int) string { return label })
	}, 500, 400)
	from, to := tcRect(tt, "a"), tcRect(tt, "d")
	x, y0, y := float32(40), from.Center().Y, to.Center().Y
	tt.Press(Point{x, y0}, 0)
	for k := 1; k <= 4; k++ {
		tt.MoveTo(Point{x, y0 + (y-y0)*float32(k)/4})
	}
	t.Cleanup(func() { tt.Release(Point{x, y}) })
	return tt.Image(), x, y, tt.e.theme.Resolve(style.Palette.Surface)
}

// A label in a right to left script draws within its box, which is as
// wide as the text, not at the right of the width it wraps at.
func TestListDragLabelRTL(t *testing.T) {
	img, x, y, surface := tcDragOut(t, "قاعدة البيانات")
	isSurface := func(px int) bool {
		c := img.RGBAAt(px, int(y)+16)
		near := func(a, b uint8) bool { return a+6 >= b && b+6 >= a }
		return near(c.R, surface.R) && near(c.G, surface.G) && near(c.B, surface.B)
	}
	right := int(x) + 20
	for right < 500 && isSurface(right+1) {
		right++
	}
	inked := func(from, to int) bool {
		for px := from; px < to; px++ {
			for py := int(y) + 10; py < int(y)+40; py++ {
				if c := img.RGBAAt(px, py); c.R < 100 && c.G < 100 && c.B < 100 {
					return true
				}
			}
		}
		return false
	}
	if !inked(int(x)+14, right) {
		t.Error("no text in the label")
	}
	if inked(right+4, 500) {
		t.Errorf("text right of the label, which ends at %d", right)
	}
}

// A label too long for the width of a tooltip stays on one line, cut.
func TestListDragLabelOneLine(t *testing.T) {
	img, x, y, surface := tcDragOut(t, "Database rows and a long name going on past the width of a tooltip, which it cuts")
	near := func(a, b uint8) bool { return a+6 >= b && b+6 >= a }
	isSurface := func(py int) bool {
		c := img.RGBAAt(int(x)+16, py)
		return near(c.R, surface.R) && near(c.G, surface.G) && near(c.B, surface.B)
	}
	top := int(y) + 12
	if !isSurface(top) {
		t.Fatalf("no label below the pointer: %v", img.RGBAAt(int(x)+16, top))
	}
	bottom := top
	for bottom < 400 && isSurface(bottom+1) {
		bottom++
	}
	if h := bottom - top; h > 30 {
		t.Errorf("the label is %d DIPs high, more than a line", h)
	}
}
