package ui

import (
	"fmt"
	"testing"
	"time"

	"github.com/egoist/mygo/style"
)

// TestTransitionEntersInListRows checks that a row coming into a List
// that was there comes in: its RowStyle collapsing in, and its content's
// Enter, though the content's row is made with it. The rows of a list
// newly shown appear at once, the rows already there stand still, and
// rows scrolled into view appear at once.
func TestTransitionEntersInListRows(t *testing.T) {
	n := NewSignalFunc([]int{0, 1}, nil)
	tr := &Transition{Animation: Animation{Duration: 200 * time.Millisecond, Ease: Linear}}
	rows := map[int]Element{}
	var list *ListElement[int, int]
	tt := NewTester(func() {
		Column().Style(style.Height(style.Fill)).Children(func() {
			list = List(n, func(i int) int { return i }, func(i int, _ ListRow) {
				rows[i] = Text(fmt.Sprintf("Row %d", i)).Style(style.Height(22), Animate(tr), style.Enter(style.Opacity(0)))
			}).RowStyle(style.Of(Animate(tr), style.Enter(style.Collapse(true))))
			list.Style(style.Grow(1))
		})
	}, 200, 200)
	if tt.Animating() {
		t.Error("a row of the list's first frame came in")
	}
	r0, r1 := rows[0].Bounds(), rows[1].Bounds()
	step := r1.Y - r0.Y
	// It comes in from the frame that makes it.
	n.Set([]int{0, 2, 1})
	tt.Frame()
	if !tt.Animating() {
		t.Fatal("the row coming in does not come in")
	}
	tt.Advance(84 * time.Millisecond)
	// Halfway, it takes half its room: the row after it is halfway down.
	if y := rows[1].Bounds().Y; y < r1.Y+step/2-2 || y > r1.Y+step/2+2 {
		t.Errorf("halfway, the row after the one coming in is at %v, from %v", y, r1.Y)
	}
	// The rows before stand still while the new one comes in.
	if rows[0].Bounds() != r0 {
		t.Errorf("the row before moved: %v", rows[0].Bounds())
	}
	if o := fracV(tt.e.paintStyle(rows[2].node()).Opacity); o < 0.4 || o > 0.6 {
		t.Errorf("halfway, the content of the row coming in is %v opaque", o)
	}
	untilRest(t, tt)
	if b := rows[2].Bounds(); b.Y != r1.Y {
		t.Errorf("once in, the row is at %v", b)
	}
	if y := rows[1].Bounds().Y; y != r1.Y+step {
		t.Errorf("once in, the row after it is at %v", y)
	}
	// Rows scrolled into view appear at once.
	many := make([]int, 100)
	for i := range many {
		many[i] = i
	}
	n.Set(many)
	tt.Frame()
	untilRest(t, tt)
	tt.Wheel(Point{50, 100}, 0, 300, false, 0)
	for range 3 {
		tt.Frame()
		for i, el := range rows {
			if id := el.node(); id != 0 && (tt.e.n(id).flags|tt.e.n(tt.e.n(id).parent).flags)&flagEntering != 0 {
				t.Fatalf("row %d scrolled into view comes in", i)
			}
		}
	}
}
