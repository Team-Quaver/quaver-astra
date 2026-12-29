package editor

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// A drag held past the top or the bottom keeps scrolling in wrapped text
// while the app shows a note, cut to the room left, at the end of the caret's
// line: the note going from line to line leaves their rows as they were.
func TestDragScrollsPastANoteOnTheCaretsLine(t *testing.T) {
	var b strings.Builder
	for i := range 120 {
		if i%4 == 0 {
			b.WriteString("<tr>\n")
			continue
		}
		fmt.Fprintf(&b, "  line %d %s\n", i, strings.Repeat("of words that wrap ", 3+i%11))
	}
	for _, width := range []float32{250, 600} {
		for _, down := range []bool{false, true} {
			t.Run(fmt.Sprintf("%v/down=%v", width, down), func(t *testing.T) {
				st := &State{Buffer: NewBuffer(b.String()), SoftWrap: true}
				tt := newTester(func() {
					ui.Watch(func() int { return st.CursorPos().Line }, func(line, _ int) {
						st.SetInlays([]Inlay{{
							Offset: st.Buffer.Snapshot().LineEnd(line), Trailing: true, Ellipsis: "…",
							Text: "  someone, 20 hours ago • docs(readme): show the latest features and a new demo",
						}})
					})
					focus(View(st).Style(fillStyle))
				}, width, 400)
				tt.Frame()
				st.ed.setScroll(st.ed.rowTop(60))
				tt.Frame()
				tt.Press(150, 200)
				y := float32(-12)
				if down {
					y = 412
				}
				tt.Move(150, y)
				last := st.ed.scrollY
				for i := range 1500 {
					tt.Advance(16 * time.Millisecond)
					now := st.ed.scrollY
					if down && now < last-1 || !down && now > last+1 {
						t.Fatalf("step %d scrolled back, from %v to %v", i, last, now)
					}
					last = now
					for line, r := range st.ed.rows {
						next, l := st.ed.rows[line+1], st.ed.view.lines.m[line]
						if next == nil || l == nil {
							continue
						}
						if h := next.el.Bounds().Y - r.el.Bounds().Y; h < float32(len(l.rows))*l.rowHeight-1 {
							t.Fatalf("step %d: line %d of %d rows is %v high", i, line, len(l.rows), h)
						}
					}
				}
				if end := st.ed.scrollMax(); down && last < end-1 || !down && last > 0 {
					t.Fatalf("the drag stopped at %v of %v", last, end)
				}
			})
		}
	}
}

// A wheel or a drag that comes before the frame showing a note the app just
// moved goes by the rows its lines have, not by the one they count as until
// they are measured again.
func TestScrollsBeforeTheFrameOfAMovedNote(t *testing.T) {
	const line = 99 // of 11 rows or so, across the top of the view
	text := strings.Repeat(strings.Repeat("of words that wrap ", 12)+"\n", 200)
	open := func(t *testing.T) (*tester, *State) {
		st := &State{Buffer: NewBuffer(text), SoftWrap: true}
		tt := newTester(func() { focus(View(st).Style(fillStyle)) }, 300, 400)
		tt.Frame()
		st.ed.setScroll(st.ed.rowTop(line) + 3*float64(st.ed.view.rowHeight(line)))
		tt.Frame()
		return tt, st
	}
	note := func(st *State) {
		st.SetInlays([]Inlay{{Offset: st.Buffer.Snapshot().LineEnd(line), Trailing: true, Ellipsis: "…", Text: " • note"}})
	}
	// moved is how far the view went from where it was in the text.
	moved := func(st *State, off float64) float64 { return st.ed.scrollY - st.ed.rowTop(line) - off }

	t.Run("wheel", func(t *testing.T) {
		tt, st := open(t)
		off := st.ed.scrollY - st.ed.rowTop(line)
		note(st)
		tt.Wheel(150, 200, 0, -1)
		tt.Frame()
		if d := moved(st, off); d < -2 || d > 0 {
			t.Errorf("a wheel of 1 moved the view by %v", d)
		}
	})
	t.Run("autoscroll", func(t *testing.T) {
		tt, st := open(t)
		tt.Press(150, 200)
		tt.Move(150, -1)
		tt.Advance(16 * time.Millisecond)
		off := st.ed.scrollY - st.ed.rowTop(line)
		note(st)
		tt.Advance(16 * time.Millisecond)
		if d := moved(st, off); d < -20 || d > 0 {
			t.Errorf("a step of a drag past the top moved the view by %v", d)
		}
	})
	t.Run("drag", func(t *testing.T) {
		tt, st := open(t)
		tt.Press(150, 100)
		tt.Move(150, 300)
		want := st.CursorPos()
		tt.Move(150, 200)
		note(st)
		tt.Move(150, 300)
		if got := st.CursorPos(); got != want {
			t.Errorf("the drag is at %v, want %v", got, want)
		}
	})
}
