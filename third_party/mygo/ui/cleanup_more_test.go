package ui

import (
	"slices"
	"testing"
	"time"

	"github.com/egoist/mygo/style"
)

// exitIn is a tenth of a second's exit.
var exitIn = style.Of(style.Width(40), style.Height(40),
	Animate(&Transition{Animation: Animation{Duration: 100 * time.Millisecond, Ease: Linear}}),
	style.Exit(style.Opacity(0)))

// TestCleanupRunsWhenElementGoes: OnCleanup runs once its branch goes,
// outside the frame, once more for a branch made again, and once as the
// window closes.
func TestCleanupRunsWhenElementGoes(t *testing.T) {
	var ran []int
	inFrame := false
	shown := NewSignal(true)
	made := 0
	var tt *Tester
	tt = NewTester(func() {
		Column().Children(func() {
			Show(shown, func() {
				made++
				n := made
				Box().Style(style.Width(10), style.Height(10))
				OnCleanup(func() {
					ran = append(ran, n)
					inFrame = inFrame || tt.e.inFrame
				})
			})
			Box().Style(style.Width(10), style.Height(10))
		})
	}, 100, 100)
	for range 3 {
		tt.Frame()
	}
	if made != 1 || len(ran) != 0 {
		t.Fatalf("three frames: made %d, ran %v", made, ran)
	}
	shown.Set(false)
	tt.Frame()
	if !slices.Equal(ran, []int{1}) {
		t.Fatalf("the element went: ran %v", ran)
	}
	if inFrame {
		t.Error("the cleanup ran during the frame")
	}
	tt.Frame()
	tt.Frame()
	if len(ran) != 1 {
		t.Fatalf("ran %v", ran)
	}
	// Made again, it starts anew.
	shown.Set(true)
	tt.Frame()
	if made != 2 || len(ran) != 1 {
		t.Fatalf("back: made %d, ran %v", made, ran)
	}
	tt.e.close()
	if !slices.Equal(ran, []int{1, 2}) {
		t.Fatalf("the window closed: ran %v", ran)
	}
	tt.e.close()
	if len(ran) != 2 {
		t.Fatalf("closed twice: ran %v", ran)
	}
}

// TestCleanupUpdatesTheView: what a cleanup sets shows in the next
// frame.
func TestCleanupUpdatesTheView(t *testing.T) {
	status, shown := NewSignal("open"), NewSignal(true)
	tt := NewTester(func() {
		Text(status)
		Show(shown, func() {
			Box().Style(style.Width(10), style.Height(10))
			OnCleanup(func() { status.Set("closed") })
		})
	}, 100, 100)
	shown.Set(false)
	tt.Frame()
	if !tt.HasText("closed") {
		t.Fatalf("the frame after the cleanup shows %q", tt.Texts())
	}
}

// TestCleanupWhenExitInterrupted: a branch made again while the last
// one leaves is made anew, and the one leaving cleans up once.
func TestCleanupWhenExitInterrupted(t *testing.T) {
	var ran []int
	shown := NewSignal(true)
	made := 0
	tt := NewTester(func() {
		Column().Children(func() {
			Show(shown, func() {
				made++
				n := made
				Box().Style(exitIn)
				OnCleanup(func() { ran = append(ran, n) })
			})
		})
	}, 100, 100)
	shown.Set(false)
	tt.Frame()
	tt.Advance(30 * time.Millisecond)
	shown.Set(true)
	tt.Frame()
	if made != 2 {
		t.Fatalf("back while leaving: made %d", made)
	}
	tt.Advance(time.Second)
	if !slices.Equal(ran, []int{1}) {
		t.Fatalf("made again: ran %v", ran)
	}
}

// TestCleanupWithWindowClosedInFrame: the window closed from the frame's
// own work, as a drawing, cleans up once the frame is over.
func TestCleanupWithWindowClosedInFrame(t *testing.T) {
	var ran []bool
	var tt *Tester
	closeNow := NewSignal(false)
	tt = NewTester(func() {
		Box().Style(style.Dynamic(func() style.Attr {
			// Painted anew as it is asked to close.
			if closeNow.Get() {
				return style.Of(style.Width(10), style.Height(10), style.Background(style.RGB(255, 0, 0)))
			}
			return style.Of(style.Width(10), style.Height(10))
		})).Draw(func(p *Painter, r Rect) {
			if closeNow.Peek() {
				tt.e.close()
				if len(ran) != 0 {
					t.Error("cleaned up while the frame works")
				}
			}
		})
		OnCleanup(func() { ran = append(ran, tt.e.inFrame) })
	}, 100, 100)
	closeNow.Set(true)
	tt.Frame()
	if len(ran) != 1 || ran[0] {
		t.Fatalf("ran %v (true: during the frame)", ran)
	}
}

// TestCleanupListRowsScrolledOut: a List's rows clean up as they scroll
// out, and are made anew as they come back.
func TestCleanupListRowsScrolledOut(t *testing.T) {
	open := map[int]int{}
	items := make([]int, 1000)
	for i := range items {
		items[i] = i
	}
	var l *ListElement[int, int]
	tt := NewTester(func() {
		l = List(items, func(i int) int { return i }, func(i int, r ListRow) {
			Box().Style(style.Height(20))
			open[i]++
			OnCleanup(func() { open[i]-- })
		}).RowHeight(20)
		l.Style(style.Width(style.Fill), style.Height(style.Fill))
	}, 100, 100)
	if open[0] != 1 {
		t.Fatalf("open %v", open)
	}
	n := 0
	for _, v := range open {
		n += v
	}
	l.ScrollTo(500, style.Start)
	tt.Frame()
	if open[0] != 0 || open[500] != 1 {
		t.Fatalf("scrolled to row 500: open %v", open)
	}
	m := 0
	for _, v := range open {
		m += v
	}
	if m > 2*n+2 {
		t.Fatalf("%d rows open, %d at first", m, n)
	}
	l.ScrollTo(0, style.Start)
	tt.Frame()
	if open[0] != 1 || open[500] != 0 {
		t.Fatalf("back to row 0: open %v", open)
	}
}

// TestCleanupPanics: a cleanup's panic comes out of the frame, and the
// others still run.
func TestCleanupPanics(t *testing.T) {
	var ran []string
	shown := NewSignal(true)
	tt := NewTester(func() {
		Show(shown, func() {
			OnCleanup(func() { ran = append(ran, "a") })
			OnCleanup(func() { panic("closing b") })
			OnCleanup(func() { ran = append(ran, "c") })
		})
	}, 100, 100)
	func() {
		defer func() {
			if recover() == nil {
				t.Error("the panic did not come out")
			}
		}()
		shown.Set(false)
		tt.Frame()
	}()
	tt.Frame()
	slices.Sort(ran)
	if !slices.Equal(ran, []string{"a", "c"}) {
		t.Fatalf("ran %v", ran)
	}
}
