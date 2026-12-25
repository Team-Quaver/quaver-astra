package ui

import (
	"slices"
	"testing"

	"github.com/egoist/mygo/style"
)

// A source's DragStartDistance sets how far the pointer moves before it
// drags: a press moving less is a click (#4173).
func TestDragStartDistance(t *testing.T) {
	for _, tc := range []struct {
		dist  float32
		moved float32
		drags bool
	}{
		{0, 3, false},
		{0, 5, true},
		{10, 5, false},
		{10, 9, false},
		{10, 11, true},
	} {
		clicks := 0
		tt := NewTester(func() {
			Column().Style(style.Padding(20)).Children(func() {
				el := tcBox("Source", 100, 40).Drag("row").OnClick(func() { clicks++ })
				if tc.dist > 0 {
					el.DragStartDistance(tc.dist)
				}
			})
		}, 400, 400)
		src := tcRect(tt, "Source")
		from := Point{src.X + 20, src.Y + 20}
		tt.Press(from, 0)
		tt.MoveTo(Point{from.X + tc.moved, from.Y})
		drags := tt.e.gesture.(*dragger).active != nil
		tt.Release(Point{from.X + tc.moved, from.Y})
		if drags != tc.drags {
			t.Errorf("distance %v, moved %v: drags %v, want %v", tc.dist, tc.moved, drags, tc.drags)
		}
		if want := 0; !tc.drags {
			want = 1
			if clicks != want {
				t.Errorf("distance %v, moved %v: %d clicks, want %d", tc.dist, tc.moved, clicks, want)
			}
		} else if clicks != want {
			t.Errorf("distance %v, moved %v: %d clicks after a drag", tc.dist, tc.moved, clicks)
		}
	}
}

// A list's rows reordered take a DragStartDistance and a DragLook given
// to their elements (#4173): a click moving a little stays a click, and
// the copy paints opaque with the look's background.
func TestListReorderRowDragOptions(t *testing.T) {
	items := NewSignalFunc([]string{"a", "b", "c", "d"}, nil)
	var moves [][]int
	var clicked []string
	tt := NewTester(func() {
		List(items, func(s string) string { return s }, func(s string, r ListRow) {
			Text(s)
			r.Element().OnClick(func() { clicked = append(clicked, s) }).
				DragStartDistance(8).
				DragLook(style.Opacity(1), style.Background(style.RGB(255, 0, 0)), style.Radius(6),
					style.Shadow(style.BoxShadow{Y: 4, Blur: 12, Color: style.RGBA(0, 0, 0, 0.25)}))
		}).RowHeight(30).Reorder(func(rows []int, to int) {
			moves = append(moves, append(slices.Clone(rows), to))
			items.Set(MoveItems(items.Peek(), rows, to))
		})
	}, 300, 400)
	b := textBox(tt, "b")
	tt.Press(b.Center(), 0)
	tt.MoveTo(Point{b.Center().X + 6, b.Center().Y})
	tt.Release(Point{b.Center().X + 6, b.Center().Y})
	if len(moves) != 0 || !slices.Equal(clicked, []string{"b"}) {
		t.Fatalf("a press moving 6 DIPs: moves %v, clicks %q", moves, clicked)
	}
	tt.Press(b.Center(), 0)
	tt.MoveTo(Point{b.Center().X, b.Center().Y + 10})
	at := Point{200, 300}
	tt.MoveTo(at)
	if tt.e.gesture.(*dragger).active == nil {
		t.Fatal("no drag")
	}
	// Below the rows, on the window's white, the copy paints pure red.
	if c := tt.Image().RGBAAt(int(at.X), int(at.Y)); c.R != 255 || c.G != 0 || c.B != 0 {
		t.Errorf("the copy with its look paints %v, want opaque red", c)
	}
	tt.Release(at)
	if len(moves) != 1 || !slices.Equal(items.Peek(), []string{"a", "c", "d", "b"}) {
		t.Errorf("moves %v, items %q", moves, items.Peek())
	}
	// The look is the copy's alone: the row in place paints no red.
	if c := tt.Image().RGBAAt(int(b.Center().X)+40, int(b.Center().Y)); c.R == 255 && c.G == 0 {
		t.Errorf("the row in place took the look: %v", c)
	}
}

// Without a look, the copy paints at 0.75 opacity; a look without an
// opacity keeps it.
func TestDragLookOpacity(t *testing.T) {
	for _, tc := range []struct {
		name string
		look []style.Attr
		want bool // opaque
	}{
		{"none", nil, false},
		{"background", []style.Attr{style.Background(style.RGB(255, 0, 0))}, false},
		{"opaque", []style.Attr{style.Opacity(1)}, true},
	} {
		tt := NewTester(func() {
			Column().Style(style.Padding(20)).Children(func() {
				tcBox("Source", 100, 40).Drag("row").Style(style.Background(style.RGB(0, 0, 255))).DragLook(tc.look...)
			})
		}, 400, 400)
		src := tcRect(tt, "Source")
		tt.Press(Point{src.X + 10, src.Y + 10}, 0)
		tt.MoveTo(Point{src.X + 30, src.Y + 30})
		tt.MoveTo(Point{60, 250})
		c := tt.Image().RGBAAt(100, 260)
		tt.Release(Point{60, 250})
		if opaque := c.R < 5 && c.G < 5 || c.R == 255 && c.G == 0 && c.B == 0; opaque != tc.want {
			t.Errorf("%s: the copy paints %v, opaque %v", tc.name, c, tc.want)
		}
	}
}

// The drag source and the copy in flight can hold different style IDs.
// Either look must survive the style table being compacted at idle.
func TestDragLookSurvivesStyleCompaction(t *testing.T) {
	for _, tc := range []struct {
		name   string
		active bool
	}{
		{"before-drag", false},
		{"during-drag", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			many := NewSignal(true)
			var source Element
			tt := NewTester(func() {
				Column().Children(func() {
					source = tcBox("Source", 80, 30).Drag("tab")
					Show(many.Get, func() {
						for i := range 900 {
							Box().Style(style.Width(float32(i)+0.5), style.Height(1))
						}
					})
				})
			}, 400, 320)
			defer tt.Close()
			tt.Frame()

			// Give the look a high slot, then free the slots below it.
			source.DragLook(style.Opacity(1), style.Background(style.RGB(255, 0, 0)))
			from := source.Bounds().Center()
			if tc.active {
				tt.Press(from, 0)
				tt.MoveTo(Point{140, 60})
				source.DragLook() // Only the active drag still holds the red look.
			}
			many.Set(false)
			tt.Frame()
			n := len(tt.e.styles.list)
			tt.e.restStyles()
			if len(tt.e.styles.list) >= n {
				t.Fatal("style table did not compact")
			}

			if !tc.active {
				tt.Press(from, 0)
			}
			at := Point{200, 180}
			tt.MoveTo(at)
			c := tt.Image().RGBAAt(int(at.X), int(at.Y))
			tt.Release(at)
			if c.R != 255 || c.G != 0 || c.B != 0 || c.A != 255 {
				t.Fatalf("drag copy painted %v, want opaque red", c)
			}
		})
	}
}
