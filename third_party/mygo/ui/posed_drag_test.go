package ui

import (
	"slices"
	"testing"
	"time"

	"github.com/egoist/mygo/style"
)

// posedDrag makes view in a box of 400×300 at the window's corner with
// pose, and drags from from to to, points of the box as it is laid out,
// which the pointer goes to where the pose shows them.
func posedDrag(t *testing.T, pose style.Attr, view func(), from, to Point) *Tester {
	t.Helper()
	var box Element
	tt := NewTester(func() {
		box = Column().Style(style.Position(style.Absolute), style.Left(0), style.Top(0), style.Width(400), style.Height(300), pose)
		box.Children(view)
	}, 1000, 800)
	tt.Frame()
	at := func(p Point) Point {
		r := tt.e.posedRect(box.id, Rect{p.X, p.Y, 0, 0})
		return Point{r.X, r.Y}
	}
	tt.MoveTo(at(from))
	tt.Frame()
	tt.Press(at(from), 0)
	for i := range 4 {
		f := float32(i+1) / 4
		tt.MoveTo(at(Point{from.X + (to.X-from.X)*f, from.Y + (to.Y-from.Y)*f}))
		tt.Frame()
	}
	tt.Release(at(to))
	tt.Frame()
	return tt
}

// posedBoxes are poses an app gives what is around a widget.
var posedBoxes = map[string]style.Attr{
	"in place": style.Of(),
	"moved":    style.Of(style.X(120), style.Y(40)),
	"larger":   style.Of(style.Scale(1.5), style.X(150), style.Y(100)),
	"smaller":  style.Scale(0.5),
	"turned":   style.Of(style.Rotate(90), style.X(200), style.Y(200)),
}

// What the pointer drags follows it in an element that is moved, scaled
// or turned, as out of one.
func TestDragsUnderPoses(t *testing.T) {
	for name, pose := range posedBoxes {
		t.Run(name, func(t *testing.T) {
			near := func(what string, got, want float32) {
				t.Helper()
				if abs32(got-want) > 0.1 {
					t.Errorf("%s: %v, want %v", what, got, want)
				}
			}

			low, high := NewSignal(0.0), NewSignal(380.0)
			slider := func() { RangeSlider(low, high, 0, 400-knobW, 0) }
			posedDrag(t, pose, slider, Point{390, 10}, Point{300, 10})
			near("the high knob", float32(high.Peek()), 300-knobW/2)
			near("the low knob", float32(low.Peek()), 0)
			posedDrag(t, pose, slider, Point{50, 10}, Point{100, 10})
			near("the low knob, from the track", float32(low.Peek()), 100-knobW/2)

			size := NewSignal[float32](150)
			posedDrag(t, pose, func() {
				Split(size, func() {}, func() {}).Style(style.Width(400), style.Height(200))
			}, Point{150, 50}, Point{250, 50})
			near("a split", size.Peek(), 250)
			size.Set(100)
			posedDrag(t, pose, func() {
				SplitVertical(size, func() {}, func() {}).Style(style.Width(400), style.Height(300))
			}, Point{50, 100}, Point{50, 160})
			near("a vertical split", size.Peek(), 160)

			layout := NewSignalFunc(TableLayout{}, TableLayout.Equal)
			table := func() {
				Table(ints(3), self, []TableColumn{{Title: "A", Width: 100}, {Title: "B", Width: 80}, {Title: "C", Width: 80}}, func(row, col int) {
					Textf("%d", row)
				}).Columns(layout).Style(style.Width(400), style.Height(200))
			}
			posedDrag(t, pose, table, Point{98, 10}, Point{148, 10})
			near("a column's width", layout.Peek().Widths["A"], 150)
			layout.Set(TableLayout{})
			posedDrag(t, pose, table, Point{50, 10}, Point{105, 10})
			if got := layout.Peek().Order; !slices.Equal(got, []string{"B", "A", "C"}) {
				t.Errorf("a column moved: %q, want B, A, C", got)
			}

			clicks := 0
			posedDrag(t, pose, func() {
				Column().OnClick(func() { clicks++ }).Children(func() { EditableText(NewSignal("title")) })
			}, Point{5, 8}, Point{6, 8})
			if clicks != 1 {
				t.Errorf("a card around an EditableText clicked %d times, want 1", clicks)
			}
		})
	}
}

// A click on the text of the row chosen edits it where the text shows, in
// a list that is moved, scaled or turned.
func TestRowTextEditsUnderPoses(t *testing.T) {
	for name, pose := range posedBoxes {
		t.Run(name, func(t *testing.T) {
			names := []*Signal[string]{NewSignal("one"), NewSignal("two")}
			tt := posedDrag(t, pose, func() {
				List(ints(2), self, func(i int, r ListRow) { EditableText(names[i]) }).RowHeight(30).
					Select(NewSignal(1)).Style(style.Width(400), style.Height(200))
			}, Point{20, 45}, Point{20, 45})
			tt.Advance(renameDelay + 50*time.Millisecond)
			tt.Frame()
			if editOfFocus(tt) == nil {
				t.Error("a click on the text of the row chosen shows no input")
			}
		})
	}
}
