package ui

import (
	"math"
	"testing"

	sty "github.com/egoist/mygo/style"
)

// flexBoxes lays out view in a window w×h and returns the boxes of the
// labeled elements.
func flexBoxes(t *testing.T, view func(), w, h float32, labels ...string) map[string]Rect {
	t.Helper()
	tt := NewTester(view, w, h)
	out := map[string]Rect{}
	for _, l := range labels {
		out[l] = box(t, tt, l)
	}
	return out
}

func TestFlexOptions(t *testing.T) {
	t.Run("gaps and align content", func(t *testing.T) {
		b := flexBoxes(t, func() {
			Row().Style(sty.Wrap(true), sty.Width(100), sty.Height(100), sty.GapX(10), sty.GapY(6), sty.AlignContent(sty.Center), sty.Align(sty.Start)).Children(func() {
				cellBox("a", sty.Of(sty.Width(40), sty.Height(10)))
				cellBox("b", sty.Of(sty.Width(40), sty.Height(10)))
				cellBox("c", sty.Of(sty.Width(40), sty.Height(10)))
			})
		}, 200, 200, "a", "b", "c")
		// Two lines of 10 and a gap of 6: 74 left, 37 above.
		checkBoxes(t, b, map[string]Rect{"a": {0, 37, 40, 10}, "b": {50, 37, 40, 10}, "c": {0, 53, 40, 10}})
	})
	t.Run("stretched lines", func(t *testing.T) {
		b := flexBoxes(t, func() {
			Row().Style(sty.Wrap(true), sty.Width(100), sty.Height(100), sty.AlignContent(sty.Stretch), sty.Align(sty.Stretch)).Children(func() {
				cellBox("a", sty.Width(60))
				cellBox("b", sty.Width(60))
			})
		}, 200, 200, "a", "b")
		if b["a"].H != 50 || b["b"].Y != 50 {
			t.Errorf("lines did not stretch: %v %v", b["a"], b["b"])
		}
	})
	t.Run("reverse", func(t *testing.T) {
		b := flexBoxes(t, func() {
			Column().Style(sty.Align(sty.Start)).Children(func() {
				Row().Style(sty.Reverse(true), sty.Width(100), sty.Gap(10)).Children(func() {
					cellBox("a", sty.Of(sty.Width(20), sty.Height(10), sty.Margin(0, 5, 0, 0)))
					cellBox("b", sty.Of(sty.Width(20), sty.Height(10)))
				})
				Column().Style(sty.Reverse(true), sty.Height(100)).Children(func() {
					cellBox("c", sty.Of(sty.Width(20), sty.Height(10)))
					cellBox("d", sty.Of(sty.Width(20), sty.Height(10)))
				})
				Row().Style(sty.WrapReverse(true), sty.Width(50), sty.Height(40), sty.Align(sty.Start)).Children(func() {
					cellBox("e", sty.Of(sty.Width(30), sty.Height(10)))
					cellBox("f", sty.Of(sty.Width(30), sty.Height(10)))
				})
			})
		}, 200, 300, "a", "b", "c", "d", "e", "f")
		checkBoxes(t, b, map[string]Rect{
			"a": {75, 0, 20, 10}, "b": {45, 0, 20, 10}, // from the right, a's right margin first
			"c": {0, 100, 20, 10}, "d": {0, 90, 20, 10},
			"e": {0, 140, 30, 10}, "f": {0, 130, 30, 10}, // lines from the bottom
		})
	})
	t.Run("auto margins", func(t *testing.T) {
		b := flexBoxes(t, func() {
			Column().Style(sty.Width(200), sty.Align(sty.Start)).Children(func() {
				cellBox("centered", sty.Of(sty.Width(50), sty.Height(10), sty.Margin(0, sty.AutoMargin)))
				Row().Style(sty.Width(sty.Fill), sty.Height(40)).Children(func() {
					cellBox("left", sty.Of(sty.Width(20), sty.Height(10)))
					cellBox("right", sty.Of(sty.Width(20), sty.Height(10), sty.Margin(sty.AutoMargin, 0, sty.AutoMargin, sty.AutoMargin)))
				})
			})
			cellBox("abs", sty.Of(sty.Position(sty.Absolute), sty.Left(0), sty.Right(0), sty.Top(100), sty.Width(40), sty.Height(40),
				sty.Margin(0, sty.AutoMargin)))
		}, 200, 200, "centered", "left", "right", "abs")
		checkBoxes(t, b, map[string]Rect{"centered": {75, 0, 50, 10}, "left": {0, 25, 20, 10}, "right": {180, 25, 20, 10}, "abs": {80, 100, 40, 40}})
	})
	t.Run("relative offsets and percentages", func(t *testing.T) {
		b := flexBoxes(t, func() {
			Column().Style(sty.Align(sty.Start)).Children(func() {
				Row().Style(sty.Width(200)).Children(func() {
					cellBox("moved", sty.Of(sty.Width(20), sty.Height(20), sty.Top(5), sty.Left(3)))
					cellBox("next", sty.Of(sty.Width(20), sty.Height(20)))
					cellBox("quarter", sty.Of(sty.Width(sty.Percent(25)), sty.Height(20)))
					cellBox("tenth", sty.Of(sty.Grow(1), sty.MaxWidth(sty.Percent(10)), sty.Height(20)))
				})
			})
			cellBox("half", sty.Of(sty.Position(sty.Absolute), sty.Left(sty.Percent(50)), sty.Top(sty.Percent(50)), sty.Width(10), sty.Height(10)))
		}, 200, 200, "moved", "next", "quarter", "tenth", "half")
		checkBoxes(t, b, map[string]Rect{"moved": {3, 5, 20, 20}, "next": {20, 0, 20, 20}, "quarter": {40, 0, 50, 20}, "tenth": {90, 0, 20, 20}, "half": {100, 100, 10, 10}})
	})
	t.Run("percentage limits on the main axis", func(t *testing.T) {
		// A maximum that is a percentage of the parent binds as one in
		// DIPs does.
		row := flexBoxes(t, func() {
			Row().Style(sty.Width(400), sty.Height(100)).Children(func() {
				Text("supercalifragilisticexpialidocious").Label("pct").Style(sty.MaxWidth(sty.Percent(10)), sty.NoShrink(true))
				Text("supercalifragilisticexpialidocious").Label("px").Style(sty.MaxWidth(40), sty.NoShrink(true))
			})
		}, 400, 400, "pct", "px")
		if row["pct"].W > 40.5 {
			t.Errorf("a text limited to 10%% of a 400-wide row is %g wide, want 40 (MaxWidth 40 gives %g)", row["pct"].W, row["px"].W)
		}
		column := flexBoxes(t, func() {
			Column().Style(sty.Width(200), sty.Height(400)).Children(func() {
				cellBox("pct", sty.Of(sty.Height(300), sty.MaxHeight(sty.Percent(50)), sty.NoShrink(true)))
			})
		}, 200, 400, "pct")
		if column["pct"].H > 200.5 {
			t.Errorf("a box limited to 50%% of a 400-high column is %g high, want 200", column["pct"].H)
		}
	})
	t.Run("absolute in the padding box", func(t *testing.T) {
		// As in CSS, insets are measured from inside the border, whatever
		// the padding, and percentages from the padding box's size.
		b := flexBoxes(t, func() {
			Box().Style(sty.Width(36), sty.Height(20), sty.BorderWidth(1), sty.BorderColor(sty.RGB(0, 0, 0)), sty.Padding(5)).Children(func() {
				cellBox("start", sty.Of(sty.Position(sty.Absolute), sty.Left(3), sty.Top(3), sty.Width(14), sty.Height(14)))
				cellBox("end", sty.Of(sty.Position(sty.Absolute), sty.Right(3), sty.Bottom(3), sty.Width(4), sty.Height(4)))
				cellBox("half", sty.Of(sty.Position(sty.Absolute), sty.Left(sty.Percent(50)), sty.Top(sty.Percent(50)), sty.Width(2), sty.Height(2)))
			})
		}, 200, 200, "start", "end", "half")
		checkBoxes(t, b, map[string]Rect{"start": {4, 4, 14, 14}, "end": {28, 12, 4, 4}, "half": {18, 10, 2, 2}})
	})
}

// Buttons sharing a row by Grow keep their labels on one line, whole,
// in a row wide enough for the widest of them.
func TestButtonLabelsAtIntrinsicWidth(t *testing.T) {
	labels := []string{"1911", "2011", "2111", "2211", "2012", "2011-04-17", "11", "11:30"}
	for _, family := range []string{"sans-serif", "monospace"} {
		t.Run(family, func(t *testing.T) {
			tt := NewTester(func() {
				Row().Style(sty.Gap(2)).Children(func() {
					for _, label := range labels {
						Button(label).Style(sty.Font(family), sty.FontSize(12), sty.Grow(1), sty.Height(28))
					}
				})
			}, 1000, 100)
			check := func() {
				t.Helper()
				for _, label := range labels {
					id := tt.find(label)
					var tid nodeID
					for c := tt.e.n(id).first; c != 0 && tid == 0; c = tt.e.n(c).next {
						if tt.e.n(c).kind == kindText {
							tid = c
						}
					}
					if tid == 0 {
						t.Fatalf("button %q has no text", label)
					}
					l := tt.e.tcache[tid].l
					if l == nil || len(l.Lines) != 1 || l.Truncated || l.Lines[0].End != len(l.Runes) {
						t.Errorf("button label %q: %v", label, l)
					}
				}
			}
			var widest float32
			for _, label := range labels {
				widest = max(widest, box(t, tt, label).W)
			}
			width := float32(math.Ceil(float64(widest)*float64(len(labels))+2*float64(len(labels)-1))) + 1
			tt.Resize(width, 100)
			check()
			tt.Resize(width+160, 100)
			check()
		})
	}
}

func TestTextOptions(t *testing.T) {
	b := flexBoxes(t, func() {
		Column().Style(sty.Width(60), sty.Align(sty.Start)).Children(func() {
			Text("one\ntwo").Label("fixed").Style(sty.FixedLineHeight(30))
			Text("a long line of words").Label("nowrap").Style(sty.NoWrap(true))
			Text("a long line of words").Label("wraps")
		})
	}, 300, 300, "fixed", "nowrap", "wraps")
	if b["fixed"].H != 60 {
		t.Errorf("two lines 30 high take %v", b["fixed"].H)
	}
	if b["nowrap"].W <= 60 || b["nowrap"].H >= b["wraps"].H {
		t.Errorf("text that does not wrap: %v, text that does: %v", b["nowrap"], b["wraps"])
	}
}
