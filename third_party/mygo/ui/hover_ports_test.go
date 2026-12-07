package ui

import (
	"fmt"
	"slices"
	"testing"

	sty "github.com/egoist/mygo/style"
)

// A row whose button shows while the pointer is over it: deleting the
// row moves the next under the pointer, which hovers then, its button
// showing, with its cursor.
func TestHoverFollowsLayout(t *testing.T) {
	items := NewSignalFunc([]int{1, 2, 3}, slices.Equal)
	hovered := map[int]bool{}
	tt := NewTester(func() {
		Column().Children(func() {
			For(items, func(id int) int { return id }, func(id int) {
				over := NewSignal(false)
				Row().Style(sty.Width(200), sty.Height(40), sty.NoShrink(true)).OnHover(func(in bool) {
					hovered[id] = in
					over.Set(in)
				}).Children(func() {
					Text(fmt.Sprint("Item ", id)).Style(sty.Grow(1))
					Show(over, func() {
						Button(fmt.Sprint("Delete ", id)).Style(sty.Cursor(sty.CursorPointer)).OnClick(func() {
							items.Set(slices.DeleteFunc(slices.Clone(items.Peek()), func(i int) bool { return i == id }))
						})
					})
				})
			})
		})
	}, 300, 200)
	tt.MoveTo(Point{150, 20})
	r, ok := tt.Find("Delete 1")
	if !ok {
		t.Fatalf("no button on the hovered row; texts %q", tt.Texts())
	}
	tt.ClickAt(r.Center())
	if got := items.Peek(); len(got) != 2 || got[0] != 2 {
		t.Fatalf("items %v after the click", got)
	}
	if !hovered[2] || !tt.HasText("Delete 2") {
		t.Error("the row moved under the pointer does not hover")
	}
	// The button shows as the row hovers, after the frame: its cursor
	// shows with the frame that lays it out, which it asks for.
	if !tt.FrameRequested() {
		t.Error("the button showing asked for no frame")
	}
	tt.Frame()
	if tt.Cursor() != sty.CursorPointer {
		t.Errorf("cursor %v over the button moved under the pointer", tt.Cursor())
	}
}

// The row under the pointer of a list scrolling paints hovering in the
// frame that shows the scroll, and the row it left no longer does.
func TestHoverFollowsScroll(t *testing.T) {
	const rowH = 24
	rows := make([]int, 1000)
	for i := range rows {
		rows[i] = i
	}
	hoverBg := sty.RGB(200, 0, 0)
	tt := NewTester(func() {
		List(rows, func(i int) int { return i }, func(i int, r ListRow) {
			Row().Style(sty.Height(rowH), sty.Width(sty.Fill), sty.Padding(4), sty.Hover(sty.Background(hoverBg))).Children(func() {
				Text(fmt.Sprint("Row ", i)).Label(fmt.Sprint(i))
			})
		}).RowHeight(rowH).Style(sty.Width(sty.Fill), sty.Height(sty.Fill))
	}, 300, 400)
	const x, y = 250, 112
	tt.MoveTo(Point{x, y})
	// lit returns the rows of pixels down the window at x that paint
	// hovering.
	lit := func() (top, bottom int) {
		top, bottom = -1, -1
		img := tt.Image()
		for py := range 400 {
			if c := img.RGBAAt(x, py); c.R == 200 && c.G == 0 && c.B == 0 {
				if top < 0 {
					top = py
				}
				bottom = py
			}
		}
		return top, bottom
	}
	for _, step := range []struct {
		name string
		dy   float32
	}{{"at rest", 0}, {"a row", rowH}, {"part of a row", 10}, {"back", -30}, {"a jump", 600}} {
		if step.dy != 0 {
			tt.Scroll(Point{x, y}, 0, step.dy)
		}
		top, bottom := lit()
		if top < 0 || top > y || bottom < y || bottom-top+1 > rowH {
			t.Errorf("%s: pixels %d to %d paint hovering, not the row under the pointer at %d", step.name, top, bottom, y)
		}
	}
}

// What the pointer is over hovers but while a press holds it elsewhere:
// pressing a button and leaving its row for another element, neither
// hovers until the release; a button that goes as the pointer leaves the
// row takes no click.
func TestHoverWhilePressed(t *testing.T) {
	rowHovered, otherHovered := NewSignal(false), NewSignal(false)
	removes, keeps := 0, 0
	tt := NewTester(func() {
		Column().Children(func() {
			Row().Style(sty.Width(200), sty.Height(40), sty.NoShrink(true)).OnHover(rowHovered.Set).Children(func() {
				Button("Keep").OnClick(func() { keeps++ })
				Spacer()
				Show(rowHovered, func() { Button("Remove").OnClick(func() { removes++ }) })
			})
			Box().Style(sty.Width(200), sty.Height(40), sty.NoShrink(true)).OnHover(otherHovered.Set)
		})
	}, 300, 200)
	press := func(label string) Point {
		t.Helper()
		r, ok := tt.Find(label)
		if !ok {
			t.Fatalf("no %q; texts %q", label, tt.Texts())
		}
		tt.Press(r.Center(), 0)
		return r.Center()
	}
	tt.MoveTo(Point{150, 20})
	p := press("Remove")
	if !rowHovered.Peek() {
		t.Error("pressing the button unhovered the row around it")
	}
	tt.Release(p)
	if removes != 1 {
		t.Fatalf("%d clicks of the button showing over the row", removes)
	}
	// Pressing a button and leaving the row for another element: neither
	// hovers until the release.
	press("Keep")
	tt.MoveTo(Point{20, 60})
	if rowHovered.Peek() || otherHovered.Peek() {
		t.Errorf("pressing a button, the pointer elsewhere: the row hovered %v, the element under the pointer %v", rowHovered.Peek(), otherHovered.Peek())
	}
	tt.Release(Point{20, 60})
	if !otherHovered.Peek() || keeps != 0 {
		t.Errorf("after the release: the element under the pointer hovered %v, %d clicks", otherHovered.Peek(), keeps)
	}
	// Pressing the button over the row and leaving the row, which hides
	// the button: the element under the pointer hovers then.
	tt.MoveTo(Point{150, 20})
	press("Remove")
	tt.MoveTo(Point{20, 60})
	if rowHovered.Peek() || !otherHovered.Peek() || tt.HasText("Remove") {
		t.Errorf("the button over the row gone: the row hovered %v, the element under the pointer %v", rowHovered.Peek(), otherHovered.Peek())
	}
	tt.Release(Point{20, 60})
	if removes != 1 {
		t.Errorf("%d clicks of the button, released away from it", removes)
	}
}
