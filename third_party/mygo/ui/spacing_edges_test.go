package ui

import (
	"testing"

	sty "github.com/egoist/mygo/style"
)

// One physical side of Padding and Margin set over the others moves the
// element and what is inside it by that side, whatever the direction.
func TestPhysicalSpacingEdges(t *testing.T) {
	for side, name := range []string{"top", "right", "bottom", "left"} {
		t.Run(name, func(t *testing.T) {
			margin, padding := [4]float32{2, 4, 6, 8}, [4]float32{11, 13, 15, 17}
			margin[side], padding[side] = 10, 20
			tt := NewTester(func() {
				Column().Style(sty.Width(sty.Fill), sty.Height(sty.Fill)).Children(func() {
					Column().Label("panel").Style(sty.Grow(1), sty.AlignSelf(sty.Stretch),
						sty.Margin(margin[0], margin[1], margin[2], margin[3]),
						sty.Padding(padding[0], padding[1], padding[2], padding[3])).Children(func() {
						Box().Label("content").Style(sty.Grow(1), sty.AlignSelf(sty.Stretch))
					})
				})
			}, 100, 90)
			panel := Rect{X: margin[3], Y: margin[0], W: 100 - margin[1] - margin[3], H: 90 - margin[0] - margin[2]}
			content := Rect{X: panel.X + padding[3], Y: panel.Y + padding[0], W: panel.W - padding[1] - padding[3], H: panel.H - padding[0] - padding[2]}
			for _, dir := range []Direction{LeftToRight, RightToLeft} {
				tt.SetDirection(dir)
				if got := box(t, tt, "panel"); got != panel {
					t.Errorf("%v panel at %v, want %v", dir, got, panel)
				}
				if got := box(t, tt, "content"); got != content {
					t.Errorf("%v content at %v, want %v", dir, got, content)
				}
			}
		})
	}
}

// Logical sides go where the direction puts them; physical ones stay.
func TestPhysicalSpacingLogicalPrecedence(t *testing.T) {
	for _, tc := range []struct {
		dir            Direction
		panel, content Rect
	}{
		{LeftToRight, Rect{X: 7, W: 74, H: 80}, Rect{X: 22, W: 54, H: 80}},
		{RightToLeft, Rect{X: 19, W: 74, H: 80}, Rect{X: 24, W: 54, H: 80}},
	} {
		t.Run(tc.dir.String(), func(t *testing.T) {
			tt := NewTester(func() {
				Column().Style(sty.Width(sty.Fill), sty.Height(sty.Fill)).Children(func() {
					Column().Label("panel").Style(sty.Grow(1), sty.AlignSelf(sty.Stretch),
						sty.Margin(sty.Pad(0, 19, 0, 7).Logical()),
						sty.Padding(sty.Pad(0, 5, 0, 15).Logical())).Children(func() {
						Box().Label("content").Style(sty.Grow(1), sty.AlignSelf(sty.Stretch))
					})
				})
			}, 100, 80)
			tt.SetDirection(tc.dir)
			if got := box(t, tt, "panel"); got != tc.panel {
				t.Errorf("panel at %v, want %v", got, tc.panel)
			}
			if got := box(t, tt, "content"); got != tc.content {
				t.Errorf("content at %v, want %v", got, tc.content)
			}
		})
	}
}

// Physical sides stay where they are as the direction changes.
func TestPhysicalSpacingReplacesLogicalEdges(t *testing.T) {
	tt := NewTester(func() {
		Column().Style(sty.Width(sty.Fill), sty.Height(sty.Fill)).Children(func() {
			Column().Label("panel").Style(sty.Grow(1), sty.AlignSelf(sty.Stretch),
				sty.Margin(0, 11, 0, 7), sty.Padding(0, 17, 0, 13)).Direction(RightToLeft).Children(func() {
				Box().Label("content").Style(sty.Grow(1), sty.AlignSelf(sty.Stretch))
			})
		})
	}, 100, 80)
	if got, want := box(t, tt, "panel"), (Rect{X: 7, W: 82, H: 80}); got != want {
		t.Errorf("panel at %v, want %v", got, want)
	}
	if got, want := box(t, tt, "content"), (Rect{X: 20, W: 52, H: 80}); got != want {
		t.Errorf("content at %v, want %v", got, want)
	}
}

// An automatic margin on one side and a negative one on the other place
// an element alike in both directions.
func TestPhysicalMarginsWithAutoAndNegativeValues(t *testing.T) {
	tt := NewTester(func() {
		Column().Style(sty.Width(sty.Fill), sty.Height(sty.Fill)).Children(func() {
			Row().Style(sty.Height(20), sty.Padding(0, 10)).Children(func() {
				fixedBox("right", 10, 10).Style(sty.Margin(0, -3, 0, sty.AutoMargin))
			})
			Row().Style(sty.Height(20), sty.Padding(0, 10)).Children(func() {
				fixedBox("left", 10, 10).Style(sty.Margin(0, sty.AutoMargin, 0, -3))
			})
		})
	}, 100, 80)
	for _, dir := range []Direction{LeftToRight, RightToLeft} {
		tt.SetDirection(dir)
		wantX(t, tt, map[string]float32{"right": 83, "left": 7})
	}
}
