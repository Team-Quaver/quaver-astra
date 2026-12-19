package ui

import (
	"math"
	"testing"

	sty "github.com/egoist/mygo/style"
)

// The flexbox tests below lay out what Chrome lays out alike: the sizes
// they want are Chrome's. A row has no basis of its own: an element's
// Width is its basis there, as with CSS's flex-basis: auto.

// cssIn lays out what view makes in a 600×500 column.
func cssIn(view func()) *Tester {
	return NewTester(func() {
		Column().Style(sty.Width(600), sty.Height(500)).Children(view)
	}, 600, 500)
}

// wantBox checks the size of the element labeled name, to a twentieth.
func wantBox(t *testing.T, tt *Tester, name string, w, h float32) {
	t.Helper()
	r := box(t, tt, name)
	if math.Abs(float64(r.W-w)) > 0.05 || math.Abs(float64(r.H-h)) > 0.05 {
		t.Errorf("%s is %v×%v, want %v×%v", name, r.W, r.H, w, h)
	}
}

// An item whose minimum wins over its maximum is frozen at it, and its
// siblings share the rest.
func TestMinimumOverMaximumFreezes(t *testing.T) {
	tt := cssIn(func() {
		Column().Children(func() {
			Row().Label("clamped").Style(sty.Height(163), sty.MinHeight(42), sty.MaxHeight(14))
			Box().Label("growing").Style(sty.Grow(1)).Children(func() {
				Box().Style(sty.Margin(8, 0, 0, 0))
			})
		})
	})
	wantBox(t, tt, "clamped", 600, 42)
	wantBox(t, tt, "growing", 600, 8)
}

// Items of a column that wraps stretch to their line, as wide as the
// widest there, not to the column.
func TestWrappingColumnStretchesToLine(t *testing.T) {
	tt := NewTester(func() {
		Column().Style(sty.Width(600), sty.Height(500), sty.Wrap(true)).Children(func() {
			Row().Label("stretched").Style(sty.Align(sty.Stretch), sty.Height(10))
			Row().Label("widest").Style(sty.Width(50), sty.Height(10))
		})
	}, 600, 500)
	wantBox(t, tt, "stretched", 50, 10)
	wantBox(t, tt, "widest", 50, 10)
}

// A row as wide as its content counts an item that cannot shrink at least
// as wide as its basis, its Width.
func TestContentWidthOfRowByBasis(t *testing.T) {
	tt := cssIn(func() {
		Row().Style(sty.Align(sty.Start)).Children(func() {
			Row().Label("fixed").Children(func() {
				Box().Style(sty.Width(47), sty.NoShrink(true))
			})
		})
	})
	wantBox(t, tt, "fixed", 47, 0)
}

// A text of a no-break space between words keeps its advance, as
// `&nbsp;` does on the web; a space alone in its text is removed, as a
// collapsible space starting a line is in CSS.
func TestNoBreakSpaceText(t *testing.T) {
	tt := cssIn(func() {
		Row().Children(func() {
			Text("a").Label("a")
			Text(" ").Label("nbsp")
			Text("b").Label("b")
			Text(" ").Label("space")
		})
	})
	a, nbsp, b, space := box(t, tt, "a"), box(t, tt, "nbsp"), box(t, tt, "b"), box(t, tt, "space")
	if nbsp.W <= 0 || math.Abs(float64(b.X-a.W-nbsp.W)) > 0.05 {
		t.Errorf("the no-break space is %v wide, b at %v after a %v wide", nbsp.W, b.X, a.W)
	}
	if space.W != 0 {
		t.Errorf("the space is %v wide", space.W)
	}
}

// A box with nothing in it takes the size its parent gives it, and lays
// out nothing. One that scrolls has nothing to scroll, and one whose only
// child is placed absolutely still places it.
func TestEmptyBoxes(t *testing.T) {
	s := NewScrollState()
	tt := cssIn(func() {
		cellBox("plain", sty.Of(sty.Height(30), sty.Padding(4)))
		ScrollView().Label("scroll").TrackScroll(s).Style(sty.Height(50), sty.Padding(5))
		Box().Label("holder").Style(sty.Height(40)).Children(func() {
			cellBox("abs", sty.Of(sty.Position(sty.Absolute), sty.Left(10), sty.Top(5), sty.Width(20), sty.Height(10)))
		})
	})
	wantBox(t, tt, "plain", 600, 30)
	wantBox(t, tt, "scroll", 600, 50)
	if s.MaxX() != 0 || s.MaxY() != 0 {
		t.Errorf("the empty scrolling box scrolls %v×%v", s.MaxX(), s.MaxY())
	}
	wantBox(t, tt, "holder", 600, 40)
	holder, abs := box(t, tt, "holder"), box(t, tt, "abs")
	if x, y := abs.X-holder.X, abs.Y-holder.Y; x != 10 || y != 5 || abs.W != 20 || abs.H != 10 {
		t.Errorf("the absolute child at %v,%v %v×%v in its box, want 10,5 20×10", x, y, abs.W, abs.H)
	}
}

// Items stretching across a row of a known height that does not wrap take
// its height, clamped by their own minimum and maximum heights, however
// tall their content. Items with a height or an aspect ratio of their own
// keep it, and in a row that wraps the stretching items take their line.
func TestStretchedItemsOfRowTakeItsHeight(t *testing.T) {
	tt := cssIn(func() {
		Row().Style(sty.Align(sty.Stretch), sty.Height(40)).Children(func() {
			cellBox("plain", sty.Width(10))
			cellBox("tall", sty.Of(sty.Width(10), sty.MinHeight(60)))
			cellBox("short", sty.Of(sty.Width(10), sty.MaxHeight(25)))
			Column().Label("nested").Style(sty.Width(50)).Children(func() {
				for range 4 {
					Box().Style(sty.Height(20))
				}
			})
			cellBox("fixed", sty.Of(sty.Width(10), sty.Height(20)))
			cellBox("pct", sty.Of(sty.Width(10), sty.Height(sty.Percent(25))))
			cellBox("ratio", sty.Of(sty.Width(30), sty.AspectRatio(2)))
			cellBox("centered", sty.Of(sty.Width(10), sty.Padding(6, 0), sty.AlignSelf(sty.Center)))
			cellBox("baseline", sty.Of(sty.Width(10), sty.Padding(8, 0, 0, 0), sty.AlignSelf(sty.Baseline)))
		})
		Row().Style(sty.Align(sty.Stretch), sty.AlignContent(sty.Start), sty.Height(40), sty.Wrap(true)).Children(func() {
			cellBox("wrapped", sty.Of(sty.Width(10), sty.Padding(5, 0)))
		})
	})
	wantBox(t, tt, "plain", 10, 40)
	wantBox(t, tt, "tall", 10, 60)
	wantBox(t, tt, "short", 10, 25)
	wantBox(t, tt, "nested", 50, 40)
	wantBox(t, tt, "fixed", 10, 20)
	wantBox(t, tt, "pct", 10, 10)
	wantBox(t, tt, "ratio", 30, 15)
	wantBox(t, tt, "centered", 10, 12)
	wantBox(t, tt, "baseline", 10, 8)
	wantBox(t, tt, "wrapped", 10, 10)
}

// A child growing in a column whose height its content sets keeps the
// height of its content, as with CSS's flex: 1.
func TestGrowInColumnOfContentHeight(t *testing.T) {
	tt := NewTester(func() {
		Column().Style(sty.Width(sty.Fill), sty.Height(sty.Fill)).Children(func() {
			Row().Children(func() {
				Column().Style(sty.Grow(1)).Children(func() {
					Column().Style(sty.Grow(1), sty.Padding(10)).Children(func() {
						Text("Label").Label("Label")
					})
				})
			})
			Text("After").Label("After")
		})
	}, 400, 300)
	label, after := box(t, tt, "Label"), box(t, tt, "After")
	if after.Y < label.Y+label.H+10 {
		t.Errorf("the text after the row at %v, over the row's content at %v", after.Y, label)
	}
}

// A short row of children with definite heights is as tall as the tallest
// outer child, whatever it gives them along the main axis. Hidden and
// absolute children take no room, and the minimum and maximum heights
// still bind.
func TestDefiniteRowHeight(t *testing.T) {
	tt := NewTester(func() {
		Column().Style(sty.Align(sty.Start)).Children(func() {
			Row().Label("row").Style(sty.Width(100)).Children(func() {
				Box().Style(sty.Height(10), sty.Grow(1), sty.Margin(2, 0, 3, 0))
				Box().Style(sty.Height(20), sty.MinHeight(25))
				Box().Style(sty.Height(100)).Hidden(true)
				Box().Style(sty.Height(200), sty.Position(sty.Absolute))
			})
		})
	}, 100, 100)
	wantBox(t, tt, "row", 100, 25)
}

// A row with a child of an automatic height, or one aligning its
// baseline, takes the height its children lay out at.
func TestDefiniteRowHeightFallsBack(t *testing.T) {
	for _, tc := range []struct {
		name  string
		child func()
		h     float32
	}{
		{"automatic", func() { Box().Children(func() { Box().Style(sty.Height(10)) }) }, 10},
		{"baseline", func() { Box().Style(sty.Height(10), sty.AlignSelf(sty.Baseline)) }, 10},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tt := NewTester(func() {
				Column().Style(sty.Align(sty.Start)).Children(func() {
					Row().Label("row").Style(sty.Width(100)).Children(tc.child)
				})
			}, 100, 100)
			wantBox(t, tt, "row", 100, tc.h)
		})
	}
}

// What a column lays out after a child whose measure lays out many
// elements is placed where it belongs.
func TestItemsSurviveTheScratchGrowing(t *testing.T) {
	tt := NewTester(func() {
		Column().Style(sty.Width(300)).Children(func() {
			Row().Children(func() {
				for range 100 {
					Box().Style(sty.Width(10), sty.Height(10))
				}
			})
			cellBox("second", sty.Of(sty.Width(20), sty.Height(20)))
			cellBox("third", sty.Of(sty.Width(30), sty.Height(30)))
		})
	}, 300, 500)
	wantBox(t, tt, "second", 20, 20)
	wantBox(t, tt, "third", 30, 30)
	if s, th := box(t, tt, "second"), box(t, tt, "third"); s.Y != 10 || th.Y != 30 {
		t.Errorf("the second is at %v and the third at %v, want 10 and 30", s.Y, th.Y)
	}
}

// The children out of their parent's flow are placed by the parent's
// layout: an absolute one with insets takes no room in the flow.
func TestLayoutAbsoluteChild(t *testing.T) {
	tt := NewTester(func() {
		Column().Style(sty.Width(200), sty.Height(200)).Children(func() {
			cellBox("flow", sty.Of(sty.Width(40), sty.Height(20), sty.NoShrink(true)))
			cellBox("abs", sty.Of(sty.Position(sty.Absolute), sty.Left(30), sty.Top(50), sty.Width(60), sty.Height(40)))
		})
	}, 200, 200)
	checkBoxes(t, map[string]Rect{"abs": box(t, tt, "abs"), "flow": box(t, tt, "flow")},
		map[string]Rect{"abs": {30, 50, 60, 40}, "flow": {0, 0, 40, 20}})
}

// An attached element is placed at the anchor of its target, wherever the
// target is: a box in the corner of its parent, a panel below a button.
func TestLayoutAttachedChild(t *testing.T) {
	tt := NewTester(func() {
		Column().Style(sty.Width(200), sty.Height(200)).Children(func() {
			var target Element
			Row().Style(sty.Width(200)).Children(func() {
				Box().Style(sty.Width(40), sty.Height(20), sty.NoShrink(true))
				target = Box().Label("target").Style(sty.Width(40), sty.Height(20), sty.NoShrink(true))
			})
			Box().Style(sty.Width(10), sty.Height(10))
			cellBox("corner", sty.Of(sty.Width(30), sty.Height(10), sty.Attach(sty.AnchorBottomRight, sty.AnchorBottomRight)))
			AttachTo(target, Placement{}, func(Element) {
				cellBox("panel", sty.Of(sty.Width(30), sty.Height(10)))
			})
		})
	}, 200, 200)
	if c := box(t, tt, "corner"); c.X != 170 || c.Y != 190 {
		t.Errorf("the attached corner at %v, %v, want 170, 190", c.X, c.Y)
	}
	target, panel := box(t, tt, "target"), box(t, tt, "panel")
	if panel.X != target.X || panel.Y != target.Y+target.H {
		t.Errorf("the panel at %v, %v, want %v, %v", panel.X, panel.Y, target.X, target.Y+target.H)
	}
}

// A child of an overlay is placed by the overlay, over the window.
func TestLayoutOverlayChild(t *testing.T) {
	tt := NewTester(func() {
		Box().Style(sty.Width(100), sty.Height(100), sty.NoShrink(true))
		Overlay(func() {
			cellBox("over", sty.Of(sty.Position(sty.Absolute), sty.Left(10), sty.Top(20), sty.Width(30), sty.Height(30)))
		})
	}, 200, 200)
	checkBoxes(t, map[string]Rect{"over": box(t, tt, "over")}, map[string]Rect{"over": {10, 20, 30, 30}})
}
