package ui

import (
	"fmt"
	"testing"

	"github.com/egoist/mygo/internal/platform"
	"github.com/egoist/mygo/style"
)

// splitPanes returns the boxes of a split's panes, labeled a and b.
func splitPanes(t *testing.T, tt *Tester) (Rect, Rect) {
	t.Helper()
	return box(t, tt, "a"), box(t, tt, "b")
}

func TestSplit(t *testing.T) {
	size := NewSignal[float32](120)
	var sp *SplitElement
	tt := NewTester(func() {
		sp = Split(size,
			func() { Box().Label("a").Style(style.Width(style.Fill), style.Height(style.Fill)) },
			func() {
				Box().Label("b").Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
					for i := range 30 {
						Textf("Line %d", i)
					}
				})
			})
		sp.Style(style.Width(style.Fill), style.Height(style.Fill))
		sp.Reset(200)
	}, 500, 300)
	tt.Frame()
	a, b := splitPanes(t, tt)
	if a.W != 120 || b.X != 121 || b.W != 379 {
		t.Fatalf("panes %v and %v", a, b)
	}
	// Dragging the divider resizes the panes; the texts in the second are
	// not shaped again (their width changes, their lines don't).
	before := tt.Stats()
	tt.Drag(Point{120.5, 150}, Point{180.5, 150})
	tt.Frame()
	if size.Peek() != 180 {
		t.Fatalf("dragged 60 to %v", size.Peek())
	}
	a, b = splitPanes(t, tt)
	if a.W != 180 || b.X != 181 {
		t.Fatalf("after the drag, panes %v and %v", a, b)
	}
	if d := diff(tt.Stats(), before); d.Made != 0 || d.Painted > 50 {
		t.Errorf("a drag: %+v", d)
	}
	// It stops 40 DIPs from either edge.
	tt.Drag(Point{180.5, 150}, Point{490, 150})
	tt.Frame()
	if size.Peek() != 500-1-40 {
		t.Errorf("dragged to the end: %v", size.Peek())
	}
	// The arrows move it, once it has the focus, as a press gives it.
	tt.Key(0, KeyLeft)
	if size.Peek() != 449 {
		t.Errorf("Left: %v", size.Peek())
	}
	// A double click puts it back where Reset says.
	r := box(t, tt, "a")
	tt.ClickCount(Point{r.W + 0.5, 150}, 2)
	tt.Frame()
	if size.Peek() != 200 {
		t.Errorf("double click: %v", size.Peek())
	}
	// With less room, the first pane gives way, keeping the size.
	tt.Resize(150, 300)
	tt.Frame()
	a, b = splitPanes(t, tt)
	if a.W != 150-1-40 || b.W != 40 || size.Peek() != 200 {
		t.Errorf("narrow: panes %v and %v, size %v", a, b, size.Peek())
	}
	tt.Resize(500, 300)
	tt.Frame()
	if a, _ := splitPanes(t, tt); a.W != 200 {
		t.Errorf("wide again: %v", a)
	}
	n := accessNode(t, tt.Access(), platform.RoleSplitter, "Divider")
	if n.Now != 200 || n.Min != 40 || n.Max != 459 {
		t.Errorf("the divider for assistive technology: %+v", n)
	}
}

func TestSplitOptions(t *testing.T) {
	for _, c := range []struct {
		name  string
		make  func(size *Signal[float32], first, second func()) *SplitElement
		size  float32
		apply func(*SplitElement)
		a, b  Rect
	}{
		{"second", Split, 100, func(s *SplitElement) { s.Second() }, Rect{0, 0, 399, 200}, Rect{400, 0, 100, 200}},
		{"gap", Split, 100, func(s *SplitElement) { s.Gap(8) }, Rect{0, 0, 100, 200}, Rect{108, 0, 392, 200}},
		{"flush", Split, 100, func(s *SplitElement) { s.Gap(0) }, Rect{0, 0, 100, 200}, Rect{100, 0, 400, 200}},
		{"percent", SplitPercent, 25, func(*SplitElement) {}, Rect{0, 0, 124.75, 200}, Rect{125.75, 0, 374.25, 200}},
		{"vertical", SplitVertical, 50, func(*SplitElement) {}, Rect{0, 0, 500, 50}, Rect{0, 51, 500, 149}},
		{"vertical percent", SplitVerticalPercent, 50, func(*SplitElement) {}, Rect{0, 0, 500, 99.5}, Rect{0, 100.5, 500, 99.5}},
		{"first max", Split, 300, func(s *SplitElement) { s.Limits(SplitLimits{FirstMax: 200}) }, Rect{0, 0, 200, 200}, Rect{201, 0, 299, 200}},
		{"second max", Split, 100, func(s *SplitElement) { s.Limits(SplitLimits{SecondMax: 250}) }, Rect{0, 0, 249, 200}, Rect{250, 0, 250, 200}},
		{"second min", Split, 450, func(s *SplitElement) { s.Limits(SplitLimits{SecondMin: 100}) }, Rect{0, 0, 399, 200}, Rect{400, 0, 100, 200}},
	} {
		size := NewSignal(c.size)
		tt := NewTester(func() {
			s := c.make(size,
				func() { Box().Label("a").Style(style.Width(style.Fill), style.Height(style.Fill)) },
				func() { Box().Label("b").Style(style.Width(style.Fill), style.Height(style.Fill)) },
			)
			s.Style(style.Width(style.Fill), style.Height(style.Fill))
			c.apply(s)
		}, 500, 200)
		tt.Frame()
		if a, b := splitPanes(t, tt); a != c.a || b != c.b {
			t.Errorf("%s: panes %v and %v, want %v and %v", c.name, a, b, c.a, c.b)
		}
	}
	_ = fmt.Sprint
}

func TestSplitSecondDrag(t *testing.T) {
	size := NewSignal[float32](100)
	tt := NewTester(func() {
		Split(size,
			func() { Box().Label("a").Style(style.Width(style.Fill), style.Height(style.Fill)) },
			func() { Box().Label("b").Style(style.Width(style.Fill), style.Height(style.Fill)) },
		).Second().Style(style.Width(style.Fill), style.Height(style.Fill))
	}, 500, 200)
	tt.Frame()
	// Toward the end, the second pane, which the size measures, shrinks.
	tt.Drag(Point{399.5, 100}, Point{429.5, 100})
	tt.Frame()
	if size.Peek() != 70 {
		t.Errorf("dragged 30 toward the end: %v", size.Peek())
	}
	tt.Key(0, KeyLeft)
	if size.Peek() != 80 {
		t.Errorf("Left: %v", size.Peek())
	}
}

// The divider tells assistive technology its range in the room the split
// has, from its first frame and as the room changes, though the size
// stays.
func TestSplitAccessRangeFollowsRoom(t *testing.T) {
	size := NewSignal[float32](200)
	tt := NewTester(func() {
		Split(size,
			func() { Box().Label("a").Style(style.Width(style.Fill), style.Height(style.Fill)) },
			func() { Box().Label("b").Style(style.Width(style.Fill), style.Height(style.Fill)) },
		).Style(style.Width(style.Fill), style.Height(style.Fill))
	}, 500, 300)
	tt.UseScreenReader()
	tt.Frame()
	n := accessNode(t, tt.Access(), platform.RoleSplitter, "Divider")
	if n.Now != 200 || n.Min != 40 || n.Max != 459 {
		t.Errorf("first frame: %+v", n)
	}
	tt.Resize(150, 300)
	tt.Frame()
	n = accessNode(t, tt.Access(), platform.RoleSplitter, "Divider")
	if n.Now != 109 || n.Min != 40 || n.Max != 109 {
		t.Errorf("narrow: %+v", n)
	}
}

// A finger dragging a divider along its axis moves the divider, not a row
// around it that drags the same way, though the divider leaves the point
// the finger went down on as it moves.
func TestSplitTouchInDraggable(t *testing.T) {
	for _, vertical := range []bool{false, true} {
		t.Run(map[bool]string{false: "side by side", true: "stacked"}[vertical], func(t *testing.T) {
			size := NewSignal[float32](100)
			off := NewSignal(Point{})
			axis := style.Horizontal
			if vertical {
				axis = style.Vertical
			}
			tt := NewTester(func() {
				Box().Style(style.Width(300), style.Height(300)).Draggable(off, DraggableOptions{Axis: axis}).Children(func() {
					pane := func() { Box().Style(style.Width(style.Fill), style.Height(style.Fill)) }
					sp := Split(size, pane, pane)
					if vertical {
						sp = SplitVertical(size, pane, pane)
					}
					sp.Style(style.Width(style.Fill), style.Height(style.Fill))
				})
			}, 300, 300)
			tt.Frame()
			// In steps of 3 DIPs: those within the slop move the divider
			// before the finger is known to drag it.
			at := func(d float32) Point {
				if vertical {
					return Point{150, 100.5 + d}
				}
				return Point{100.5 + d, 150}
			}
			tt.FingerDown(at(0))
			for d := float32(3); d <= 60; d += 3 {
				tt.FingerMove(at(d))
			}
			to := at(60)
			tt.FingerUp(to)
			tt.Frame()
			if size.Peek() != 160 || off.Peek() != (Point{}) {
				t.Errorf("divider %v, row %v, want 160 and the row still", size.Peek(), off.Peek())
			}
		})
	}
	t.Run("cross axis hands off to draggable", func(t *testing.T) {
		size := NewSignal[float32](100)
		off := NewSignal(Point{})
		tt := NewTester(func() {
			Box().Style(style.Width(300), style.Height(300)).Draggable(off, DraggableOptions{Axis: style.Vertical}).Children(func() {
				pane := func() { Box().Style(style.Width(style.Fill), style.Height(style.Fill)) }
				Split(size, pane, pane).Style(style.Width(style.Fill), style.Height(style.Fill))
			})
		}, 300, 300)
		tt.Frame()
		tt.FingerDown(Point{100.5, 100})
		for d := float32(3); d <= 60; d += 3 {
			tt.FingerMove(Point{100.5, 100 + d})
		}
		tt.FingerUp(Point{100.5, 160})
		tt.Frame()
		if size.Peek() != 100 || off.Peek().Y <= 0 {
			t.Errorf("divider %v, draggable %v, want divider 100 and draggable moved down", size.Peek(), off.Peek())
		}
	})
}
