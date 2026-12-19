package ui

import (
	"testing"

	sty "github.com/egoist/mygo/style"
)

// The built-in widgets' metrics follow the theme's Spacing, as an app's
// elements sized with Theme.Space do: compact at 3, roomy at 5, and no
// Spacing is the default 4.
func TestSpacingScalesWidgets(t *testing.T) {
	type sizes struct{ button, check, tab Rect }
	measure := func(spacing float32) sizes {
		on, tab := NewSignal(false), NewSignal(0)
		tt := NewTester(func() {
			c := Current()
			th := *c.Theme()
			th.Spacing = spacing
			c.SetTheme(&th)
			Column().Style(sty.Align(sty.Start)).Children(func() {
				Button("OK").Label("button")
				Checkbox(on, "").Label("check")
				Tabs(tab, "One", "Two")
			})
		}, 400, 300)
		var s sizes
		s.button, _ = tt.Find("button")
		s.check, _ = tt.Find("check")
		s.tab = textBox(tt, "One")
		return s
	}
	compact, normal, roomy, unset := measure(3), measure(4), measure(5), measure(0)
	if normal.check.W != 16 || normal.check.H != 16 {
		t.Errorf("the check box is %vx%v at the default spacing, not 16x16", normal.check.W, normal.check.H)
	}
	if unset != normal {
		t.Errorf("no spacing lays widgets out as %+v, not as the default %+v", unset, normal)
	}
	for name, got := range map[string][3]Rect{
		"button":    {compact.button, normal.button, roomy.button},
		"check box": {compact.check, normal.check, roomy.check},
	} {
		if !(got[0].W < got[1].W && got[1].W < got[2].W && got[0].H < got[1].H && got[1].H < got[2].H) {
			t.Errorf("the %s does not grow with the spacing: %v", name, got)
		}
	}
	// The text of a tab sits in its padding.
	if compact.tab.W <= 0 {
		t.Fatal("no tab")
	}
	if !(compact.tab.X < normal.tab.X && normal.tab.X < roomy.tab.X) {
		t.Errorf("the tabs' padding does not follow the spacing: %v, %v, %v", compact.tab.X, normal.tab.X, roomy.tab.X)
	}
}

// A theme whose Spacing changes as the window shows lays its widgets out
// again in it.
func TestSpacingChangeRestyles(t *testing.T) {
	sp := NewSignal[float32](4)
	tt := NewTester(func() {
		c := Current()
		Effect(func() {
			th := *LightTheme()
			th.Spacing = sp.Get()
			c.SetTheme(&th)
		})
		Column().Style(sty.Align(sty.Start)).Children(func() { Button("OK").Label("button") })
	}, 400, 300)
	before := box(t, tt, "button")
	sp.Set(6)
	tt.Frame()
	after := box(t, tt, "button")
	if after.W <= before.W || after.H <= before.H {
		t.Errorf("at Spacing 6 the button is %v, at 4 %v", after, before)
	}
	sp.Set(4)
	tt.Frame()
	if again := box(t, tt, "button"); again != before {
		t.Errorf("back at Spacing 4 the button is %v, not %v", again, before)
	}
}

// The widgets in a Themed follow its Spacing, as they follow the
// window's, and a change of it lays them out again.
func TestThemedSpacingScalesWidgets(t *testing.T) {
	sp := NewSignal[float32](3)
	tt := NewTester(func() {
		Column().Style(sty.Align(sty.Start)).Children(func() {
			Button("OK").Label("outside")
			Themed(func() *Theme {
				th := *LightTheme()
				th.Spacing = sp.Get()
				return &th
			}).Children(func() { Button("OK").Label("inside") })
		})
	}, 400, 300)
	outside, compact := box(t, tt, "outside"), box(t, tt, "inside")
	if !(compact.W < outside.W && compact.H < outside.H) {
		t.Errorf("a button in a Themed of Spacing 3 is %v, outside it %v", compact, outside)
	}
	sp.Set(4)
	tt.Frame()
	if again := box(t, tt, "inside"); again.W != outside.W || again.H != outside.H {
		t.Errorf("at Spacing 4 the button in the Themed is %v, outside it %v", again, outside)
	}
	sp.Set(5)
	tt.Frame()
	if roomy := box(t, tt, "inside"); !(roomy.W > outside.W && roomy.H > outside.H) {
		t.Errorf("at Spacing 5 the button in the Themed is %v, outside it %v", roomy, outside)
	}
}

// A table's header and rows are 8 units of the Spacing high, in the
// window's theme or a Themed's, under a line of 1 DIP, as before 1.0: a
// Spacing of 3 makes them 24.
func TestTableFollowsSpacing(t *testing.T) {
	names := []string{"a.txt", "b.txt"}
	cols := []TableColumn{{Title: "Name"}}
	for _, scope := range []string{"window", "Themed"} {
		for _, rowHeight := range []float32{-1, 0, 22} {
			sp := NewSignal[float32](3)
			var tb *TableElement[int, int]
			tt := NewTester(func() {
				th := func() *Theme {
					th := *LightTheme()
					th.Spacing = sp.Get()
					return &th
				}
				table := func() {
					tb = Table(ints(len(names)), self, cols, func(row, col int) { Text(names[row]) })
					if rowHeight >= 0 {
						tb.RowHeight(rowHeight)
					}
				}
				if scope == "window" {
					c := Current()
					Effect(func() { c.SetTheme(th()) })
					Column().Style(sty.Width(sty.Fill), sty.Height(sty.Fill)).Children(table)
				} else {
					Themed(th).Style(sty.Width(sty.Fill), sty.Height(sty.Fill)).Children(table)
				}
			}, 400, 300)
			for _, spacing := range []float32{3, 5} {
				sp.Set(spacing)
				tt.Frame()
				unit := spacing * 8
				h := head(t, tt, "Name")
				r0, _ := rowBox(tb.Rows, 0)
				r1, _ := rowBox(tb.Rows, 1)
				want := unit
				if rowHeight > 0 {
					want = rowHeight
				}
				// Measured, a row is as high as its cell, the text and 1.5
				// units above and below it, and at least the header. The
				// text's height is the platform's font's.
				if rowHeight == 0 {
					want = max(unit, box(t, tt, names[0]).H+3*spacing)
				}
				rowOK := r0.H == want
				if h.H != unit || r0.Y != h.Y+h.H+1 || !rowOK || r1.Y != r0.Y+r0.H {
					t.Errorf("%s, RowHeight %v, Spacing %v: header %v, rows %v and %v; want a header %v high, a line of 1, rows %v high",
						scope, rowHeight, spacing, h, r0, r1, unit, want)
				}
			}
		}
	}
}
