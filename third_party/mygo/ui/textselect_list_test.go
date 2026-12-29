package ui

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/style"
)

// A list's texts share the selection of Selectable on the list, as those
// of a column do (#3120).
func TestSelectableList(t *testing.T) {
	items := []string{"First row.", "Second row.", "Third row."}
	tt := NewTester(func() {
		List(items, func(s string) string { return s }, func(s string, r ListRow) {
			Text(s)
		}).Selectable()
	}, 400, 200)
	selectBetween(t, tt, items[0], 6, items[2], 5)
	if got, want := copied(tt), "row.\nSecond row.\nThird"; got != want {
		t.Fatalf("copied %q, want %q", got, want)
	}
	tt.SetClipboard("")
	if !tt.Command("copy") || tt.Clipboard() != "row.\nSecond row.\nThird" {
		t.Errorf("the Edit menu's Copy copied %q", tt.Clipboard())
	}
	tt.RightClickAt(textAt(t, tt, items[1], 2))
	if !slices.Equal(tt.Menu(), []string{"Copy", "-", "Select All"}) {
		t.Fatalf("selection menu: %q", tt.Menu())
	}
	tt.SetClipboard("")
	if err := tt.ChooseMenuItem("Copy"); err != nil {
		t.Fatal(err)
	}
	if tt.Clipboard() != "row.\nSecond row.\nThird" {
		t.Errorf("the context menu's Copy copied %q", tt.Clipboard())
	}
	tt.Key(Cmd, KeyA)
	if got, want := copied(tt), "First row.\nSecond row.\nThird row."; got != want {
		t.Errorf("Select All copied %q, want %q", got, want)
	}
}

// A drag down a Selectable list that scrolls selects the rows it shows.
func TestSelectableListScrolled(t *testing.T) {
	tt := NewTester(func() {
		List(ints(100), self, func(i int, r ListRow) {
			Textf("Row %02d", i)
		}).RowHeight(20).Style(style.Height(100)).Selectable()
	}, 300, 200)
	tt.Scroll(Point{50, 50}, 0, 200)
	from, to := "Row 10", "Row 12"
	if !tt.HasText(from) || !tt.HasText(to) {
		t.Fatalf("scrolled to %q", tt.Texts())
	}
	selectBetween(t, tt, from, 4, to, 6)
	if got, want := copied(tt), "10\nRow 11\nRow 12"; got != want {
		t.Fatalf("copied %q, want %q", got, want)
	}
}

// Unselectable keeps a list's texts out of the selection around it, and
// a list choosing its rows still chooses them with a click.
func TestSelectableListUnselectableAndChoosing(t *testing.T) {
	sel := NewSignal(-1)
	tt := NewTester(func() {
		Column().Selectable().Children(func() {
			Text("Before")
			List(ints(2), self, func(i int, r ListRow) { Textf("Kept out %d", i) }).Unselectable()
			Text("After")
		})
		List(ints(3), self, func(i int, r ListRow) { Textf("Choice %d", i) }).Select(sel).Selectable()
	}, 300, 300)
	selectBetween(t, tt, "Before", 0, "After", 5)
	if got := copied(tt); got != "Before\nAfter" {
		t.Errorf("copied %q, want the list kept out", got)
	}
	if err := tt.Click("Choice 1"); err != nil {
		t.Fatal(err)
	}
	if sel.Peek() != 1 {
		t.Errorf("a click chose row %d, want 1", sel.Peek())
	}
}

// Dragging a selection past the bottom of a Selectable list scrolls it,
// a step every frame while the pointer stays, the selection's end
// following the rows coming into view, and holding the rows scrolled out
// of view, over more than a screen, to the last row (#4088).
func TestSelectableListDragScrolls(t *testing.T) {
	tt := NewTester(func() {
		List(ints(30), self, func(i int, r ListRow) {
			Textf("Row %02d", i)
		}).RowHeight(20).Style(style.Height(100)).Label("list").Selectable()
	}, 300, 200)
	list := tt.find("list")
	v := tt.e.x(list).scroll.virt
	sc := tt.e.ext[list].scoped()
	tt.PressButton(textAt(t, tt, "Row 01", 2), 0, 1)
	past := Point{X: 50, Y: 120}
	tt.MoveTo(past)
	first, _, _ := v.bar()
	if first <= 0 {
		t.Fatalf("past the bottom, the list did not scroll: %v", first)
	}
	tt.Advance(16 * time.Millisecond)
	if later, _, _ := v.bar(); later <= first {
		t.Fatalf("held past the bottom, it stopped at %v", later)
	}
	for range 40 {
		tt.Advance(16 * time.Millisecond)
	}
	if off, content, view := v.bar(); off+view < content-0.5 {
		t.Fatalf("held past the bottom, it stopped at %v of %v", off, content-view)
	}
	if got := tt.e.texts[sc.caret.id]; got != "Row 29" {
		t.Fatalf("the selection's end is in %q, want the last row", got)
	}
	tt.ReleaseButton(past, 0)
	var want strings.Builder
	want.WriteString("w 01")
	for i := 2; i < 30; i++ {
		fmt.Fprintf(&want, "\nRow %02d", i)
	}
	if got := copied(tt); got != want.String() {
		t.Errorf("copied %q, want %q", got, want.String())
	}
}

func selectableScrollList() Element {
	return List(ints(30), self, func(i int, r ListRow) {
		Textf("Row %02d", i)
	}).RowHeight(20).Style(style.Height(100), style.NoShrink(true)).Label("list").Selectable()
}

func dragFromBottom(t *testing.T, tt *Tester) Point {
	t.Helper()
	tt.Scroll(Point{X: 50, Y: 100}, 0, 10000)
	tt.Advance(time.Second)
	r, ok := tt.Find("Row 28")
	if !ok {
		t.Fatalf("scrolled to the bottom, Row 28 not there: %q", tt.Texts())
	}
	tt.PressButton(Point{X: r.X + 1, Y: r.Y + 10}, 0, 1)
	above := Point{X: 0, Y: 10}
	tt.MoveTo(above)
	return above
}

func stepWithoutFrame(t *testing.T, tt *Tester, sc *selScope, list nodeID) {
	t.Helper()
	edge := sc.edge
	if edge == nil {
		t.Fatal("expected an active edge scroll")
	}
	if edge.timer != nil {
		edge.timer()
		edge.timer = nil
	}
	edge.drag(tt.e, sc.around, list, edge.at, func() bool { return sc.edge == edge }, sc.dragTo)
}

// dragListUp presses at the start of Row 28 and holds the pointer above the list.
func dragListUp(t *testing.T) (*Tester, *ListElement[int, int], Point) {
	t.Helper()
	var list *ListElement[int, int]
	tt := NewTester(func() {
		Column().Style(style.PaddingTop(50)).Children(func() {
			list = List(ints(30), self, func(i int, r ListRow) {
				Textf("Row %02d", i)
			}).RowHeight(20).Style(style.Height(100), style.Shrink(0))
			list.Selectable()
		})
	}, 300, 200)
	tt.Scroll(Point{50, 100}, 0, 10000)
	tt.Advance(time.Second)
	row, ok := tt.Find("Row 28")
	start := Point{row.X + 1, row.Y + 10}
	if !ok || !list.Bounds().Contains(start) {
		t.Fatalf("Row 28 not in view: %v", row)
	}
	tt.PressButton(start, 0, 1)
	past := Point{0, 10}
	tt.MoveTo(past)
	return tt, list, past
}

// Held above a list, the pointer selects the first row as it scrolls
// into view, without another move (#4363).
func TestSelectableListDragScrollsUp(t *testing.T) {
	tt, list, past := dragListUp(t)
	for range 60 {
		tt.Advance(16 * time.Millisecond)
	}
	if off, _, _ := list.v.bar(); off != 0 {
		t.Fatalf("held above the list, it stopped at %v", off)
	}
	if first, ok := tt.Find("Row 00"); !ok || first.Intersect(list.Bounds()).Empty() {
		t.Fatalf("Row 00 not in view: %v", first)
	}
	if !list.Selecting() {
		t.Error("not selecting while the button is down")
	}
	if parts := list.SelectedTexts(); len(parts) == 0 || parts[0].Text != "Row 00" || parts[0].Start != 0 || parts[0].End != len("Row 00") {
		t.Errorf("first selected part: %+v, want all of Row 00", parts[:min(1, len(parts))])
	}
	tt.ReleaseButton(past, 0)
	var want strings.Builder
	for i := range 28 {
		fmt.Fprintf(&want, "Row %02d\n", i)
	}
	if got := copied(tt); got != want.String() {
		t.Errorf("copied %q, want %q", got, want.String())
	}
}

func TestSelectableListDragScrollsUpRelease(t *testing.T) {
	tt, list, past := dragListUp(t)
	tt.Advance(16 * time.Millisecond)
	off, content, view := list.v.bar()
	parts := list.SelectedTexts()
	if off <= 0 || off >= content-view || !list.Selecting() || len(parts) < 2 {
		t.Fatalf("want a drag partway up the list, offset %v of %v, selected %+v", off, content-view, parts)
	}
	tt.ReleaseButton(past, 0)
	tt.Advance(time.Second)
	if got, _, _ := list.v.bar(); got != off {
		t.Errorf("after release the list scrolled from %v to %v", off, got)
	}
	if got := list.SelectedTexts(); list.Selecting() || !slices.Equal(got, parts) {
		t.Errorf("after release selecting %v, selected %+v, want %+v", list.Selecting(), got, parts)
	}
}

func TestSelectableListDragScrollsDownToLastRow(t *testing.T) {
	tt := NewTester(func() {
		Column().Style(style.PaddingTop(50)).Children(func() { selectableScrollList() })
	}, 300, 200)
	tt.PressButton(textAt(t, tt, "Row 01", 2), 0, 1)
	below := Point{X: 0, Y: 190}
	tt.MoveTo(below)
	for range 60 {
		tt.Advance(16 * time.Millisecond)
	}
	tt.ReleaseButton(below, 0)
	if got := copied(tt); !strings.HasSuffix(got, "Row 29") {
		t.Errorf("copied ...%q, want it ending at Row 29", got[max(len(got)-30, 0):])
	}
}

func TestSelectableListDragReleasedBeforeFollow(t *testing.T) {
	tt := NewTester(func() {
		Column().Style(style.PaddingTop(50)).Children(func() { selectableScrollList() })
	}, 300, 200)
	list := tt.find("list")
	sc := tt.e.ext[list].scoped()
	above := dragFromBottom(t, tt)
	tt.Advance(16 * time.Millisecond)
	off, _, _ := tt.e.x(list).scroll.virt.bar()
	stepWithoutFrame(t, tt, sc, list)
	if later, _, _ := tt.e.x(list).scroll.virt.bar(); later >= off {
		t.Fatalf("a step scrolled the list from %v nowhere", off)
	}
	end := tt.e.texts[sc.caret.id]
	tt.ReleaseButton(above, 0)
	if got := tt.e.texts[sc.caret.id]; got != end {
		t.Errorf("the selection's end moved to %q after the drag ended", got)
	}
	if got := copied(tt); !strings.HasPrefix(got, end) {
		t.Errorf("copied %q, want it from %q as the drag ended", got, end)
	}
}

func TestSelectableListDragTakenAwayBeforeFollow(t *testing.T) {
	on := NewSignal(true)
	tt := NewTester(func() {
		Column().Style(style.PaddingTop(50)).Children(func() {
			Show(on, func() { selectableScrollList() }, func() { Text("Gone") })
		})
	}, 300, 200)
	list := tt.find("list")
	sc := tt.e.ext[list].scoped()
	dragFromBottom(t, tt)
	tt.Advance(16 * time.Millisecond)
	off, _, _ := tt.e.x(list).scroll.virt.bar()
	stepWithoutFrame(t, tt, sc, list)
	if later, _, _ := tt.e.x(list).scroll.virt.bar(); later >= off {
		t.Fatalf("a step scrolled the list from %v nowhere", off)
	}
	on.Set(false)
	tt.Advance(time.Second)
	if _, ok := tt.Find("Row 00"); ok {
		t.Errorf("the list is still there")
	}
	if _, ok := tt.Find("Gone"); !ok {
		t.Fatalf("what replaced the list did not show")
	}
	tt.SetClipboard("")
	tt.Key(Cmd, KeyC)
	if got := tt.Clipboard(); got != "" {
		t.Errorf("copied %q with the list gone", got)
	}
}

// A selectable text in a row of a list scrolls the list as the pointer
// drags its selection past the bottom, the row kept as it scrolls away.
func TestSelectableTextInListDragScrolls(t *testing.T) {
	tt := NewTester(func() {
		List(ints(30), self, func(i int, r ListRow) {
			Textf("Row %02d of the list", i).Selectable()
		}).RowHeight(20).Style(style.Height(100)).Label("list")
	}, 300, 200)
	v := tt.e.x(tt.find("list")).scroll.virt
	tt.PressButton(textAt(t, tt, "Row 01 of the list", 0), 0, 1)
	past := Point{X: 50, Y: 120}
	tt.MoveTo(past)
	for range 10 {
		tt.Advance(16 * time.Millisecond)
	}
	if off, _, _ := v.bar(); off <= 40 {
		t.Fatalf("past the bottom, the list scrolled to %v", off)
	}
	tt.ReleaseButton(past, 0)
	if got := copied(tt); !strings.HasPrefix(got, "Row 01") {
		t.Errorf("copied %q, want the row's text", got)
	}
}

// A selection from a text before a list into its rows holds as the list
// scrolls them out of view.
func TestSelectionIntoListHoldsAsItScrolls(t *testing.T) {
	tt := NewTester(func() {
		Column().Selectable().Children(func() {
			Text("Before")
			List(ints(30), self, func(i int, r ListRow) {
				Textf("Row %02d", i)
			}).RowHeight(20).Style(style.Height(100))
		})
	}, 300, 300)
	selectBetween(t, tt, "Before", 0, "Row 02", 6)
	tt.Scroll(textAt(t, tt, "Row 03", 2), 0, 200)
	if tt.HasText("Row 02") && !tt.HasText("Row 12") {
		t.Fatalf("the list did not scroll: %q", tt.Texts())
	}
	if got, want := copied(tt), "Before\nRow 00\nRow 01\nRow 02"; got != want {
		t.Errorf("copied %q, want %q", got, want)
	}
}
