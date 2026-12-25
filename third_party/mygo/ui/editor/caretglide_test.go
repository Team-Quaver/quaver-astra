package editor

import (
	"image/color"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func TestSmoothCaretPaintsBetweenPositions(t *testing.T) {
	st := &State{
		Buffer: NewBuffer("abcdefghi"), Theme: &Theme{Cursor: style.RGB(255, 0, 255)},
		SmoothCaret: true,
	}
	tt := newTester(func() { focus(View(st).Style(fillStyle)) }, 300, 120)
	st.Select(2, 2)
	tt.Frame()
	x := func() int {
		t.Helper()
		r, _ := st.ed.caretRect(st.Cursor())
		y := int(st.ed.r.Y + r.Center().Y - float32(st.ed.scrollY))
		img := tt.Image()
		for x := range img.Bounds().Dx() {
			if img.RGBAAt(x, y) == (color.RGBA{R: 255, B: 255, A: 255}) {
				return x
			}
		}
		t.Fatal("no caret ink")
		return -1
	}
	start := x()
	tt.Key(0, ui.KeyRight)
	if st.Cursor() != 3 || x() != start {
		t.Fatalf("after Right the offset is %d and caret x is %d, want 3 and %d", st.Cursor(), x(), start)
	}
	before := tt.Stats()
	tt.Advance(32 * time.Millisecond)
	between := x()
	if after := tt.Stats(); after.Measured != before.Measured || after.Arranged != before.Arranged || after.Painted <= before.Painted {
		t.Fatalf("advancing the caret did not paint alone, before %+v, after %+v", before, after)
	}
	tt.Advance(caretDuration)
	end := x()
	if !(start < between && between < end) {
		t.Fatalf("painted x at start, middle and end = %d, %d, %d", start, between, end)
	}
	if st.ed.caretGlide.moving {
		t.Fatal("the caret still reports motion after reaching its destination")
	}
	tt.Advance(blinkFor + time.Second)
	if tt.FramePending() || x() != end {
		t.Fatal("the caret did not settle after blinking finished")
	}
}

func TestSmoothCaretRetargetsAndSnaps(t *testing.T) {
	st := &State{Buffer: NewBuffer("abcdefghi\nabcdefghi"), SmoothCaret: true}
	tt := newTester(func() { focus(View(st).Style(fillStyle)) }, 300, 120)
	st.SetSelections(Selection{2, 2}, Selection{12, 12})
	tt.Frame()
	tt.Key(0, ui.KeyRight)
	tt.Advance(32 * time.Millisecond)
	g := st.ed.caretGlide
	previous := make(map[int]caretTransition)
	for _, s := range st.ed.sels {
		f := g.carets[s.id]
		if f.duration != caretDuration {
			t.Fatalf("caret %d first trip duration = %s", s.id, f.duration)
		}
		previous[s.id] = f
	}
	tt.Key(0, ui.KeyRight)
	for _, s := range st.ed.sels {
		f := g.carets[s.id]
		from, _ := previous[s.id].position(g.now)
		if f.duration != caretRetarget || f.head != s.head || f.from != from {
			t.Fatalf("caret %d retargeted to %+v, want offset %d and duration %s", s.id, f, s.head, caretRetarget)
		}
	}
	tt.Type("x")
	if st.ed.caretGlide == nil || st.ed.caretGlide.moving {
		t.Fatal("carets continued gliding after typing")
	}
	for _, s := range st.ed.sels {
		if f := st.ed.caretGlide.carets[s.id]; f.duration != 0 || f.head != s.head {
			t.Fatalf("caret %d did not snap to the edited position: %+v", s.id, f)
		}
	}
	tt.SetReduceMotion(true)
	tt.Key(0, ui.KeyLeft)
	if st.ed.caretGlide != nil {
		t.Fatal("caret motion state was kept while Reduce Motion was on")
	}
}

func TestSmoothCaretSnapsWhenScrolling(t *testing.T) {
	st := &State{Buffer: NewBuffer(strings.Repeat("abcdefghi\n", 30)), SmoothCaret: true}
	tt := newTester(func() { focus(View(st).Style(fillStyle)) }, 300, 160)
	st.Select(42, 42)
	tt.Frame()
	tt.Key(0, ui.KeyRight)
	if !st.ed.caretGlide.moving {
		t.Fatal("the caret did not start gliding")
	}
	st.SetScrollY(st.ScrollY() + 20)
	tt.Frame()
	g := st.ed.caretGlide
	if g.moving || g.carets[st.ed.primary().id].duration != 0 {
		t.Fatal("the caret continued gliding after the view scrolled")
	}
}
