package ui

import (
	"math"
	"testing"

	sty "github.com/egoist/mygo/style"
)

// baselineAt returns how far below the window's top el's first baseline
// is.
func baselineAt(t *testing.T, tt *Tester, el Element) float32 {
	t.Helper()
	b, ok := tt.e.baselineOf(el.node())
	if !ok {
		t.Fatalf("%v has no baseline", el.node())
	}
	return tt.e.absRect(el.node()).Y + b
}

// Across a column, Baseline lines up the left edges of the children, right
// to left too (the boxes are Chrome's).
func TestBaselineColumn(t *testing.T) {
	b, _ := boxesOf(t, func() {
		Column().Style(sty.Width(300), sty.Height(100), sty.Align(sty.Baseline)).Direction(RightToLeft).Children(func() {
			cellBox("a", sty.Of(sty.Width(50), sty.Height(10)))
			cellBox("b", sty.Of(sty.Width(100), sty.Height(10), sty.Margin(0, 10, 0, 0)))
		})
	}, 400, 300, "a", "b")
	checkBoxes(t, b, map[string]Rect{
		"a": {190, 0, 50, 10},
		"b": {190, 10, 100, 10},
	})
}

// An invisible child keeps its room and gives its box a baseline, as
// CSS's visibility: hidden does, while a hidden one, as display: none,
// gives none.
func TestBaselineInvisible(t *testing.T) {
	var price, sizer, shown Element
	tt := NewTester(func() {
		Row().Style(sty.Align(sty.Baseline), sty.Gap(4)).Children(func() {
			price = Text("$42").Style(sty.FontSize(40))
			Box().Children(func() {
				sizer = Text("88:88").Style(sty.FontSize(13), sty.Invisible(true))
				Text("12:34").Style(sty.FontSize(13), sty.Position(sty.Absolute))
			})
			Box().Children(func() {
				Text("gone").Style(sty.FontSize(30)).Hidden(true)
				shown = Text("here").Style(sty.FontSize(11))
			})
		})
	}, 400, 300)
	want := baselineAt(t, tt, price)
	for name, el := range map[string]Element{"invisible": sizer, "shown": shown} {
		if b := baselineAt(t, tt, el); math.Abs(float64(b-want)) > 0.01 {
			t.Errorf("the %s text's baseline is at %v, want %v", name, b, want)
		}
	}
}

// A check box or a radio button with a label lines up the label's
// baseline, not the bottom of its box, and one without a label keeps the
// bottom of its box.
func TestBaselineCheckboxLabel(t *testing.T) {
	for _, name := range []string{"check box", "radio button"} {
		t.Run(name, func(t *testing.T) {
			checked := NewSignal(false)
			choice := NewSignal(0)
			var text, plain Element
			tt := NewTester(func() {
				Row().Style(sty.Align(sty.Baseline), sty.Gap(6)).Children(func() {
					text = Text("M").Style(sty.FontSize(12))
					if name == "check box" {
						Checkbox(checked, "Viewed").Style(sty.FontSize(12))
						plain = Checkbox(checked, "").Label("plain")
					} else {
						Radio(choice, 1, "Viewed").Style(sty.FontSize(12))
						plain = Radio(choice, 2, "").Label("plain")
					}
				})
			}, 300, 60)
			m := textBox(tt, "M")
			v := textBox(tt, "Viewed")
			if math.Abs(float64(m.Y-v.Y)) > 0.01 {
				t.Errorf("the %s's label is at %v, want %v, the text's", name, v.Y, m.Y)
			}
			mb := baselineAt(t, tt, text)
			pr := tt.e.absRect(plain.node())
			if bottom := pr.Y + pr.H; math.Abs(float64(bottom-mb)) > 0.01 {
				t.Errorf("the %s without a label ends at %v, want the baseline %v", name, bottom, mb)
			}
		})
	}
}

// A child of a row aligned by baselines keeps the size the row gives it
// when a sibling of the row changes. Measuring the row lays the child out
// at its own size to find its baseline; the row, its size the same, was
// not laid out again to give the child back its size, and a control
// growing in it was left 0 wide.
func TestBaselineRowKeepsChildSizes(t *testing.T) {
	around := map[string]func(func()){
		"a column as wide as it may be": func(f func()) {
			Column().Style(sty.Width(sty.Fill), sty.Height(sty.Fill), sty.Align(sty.Center)).Children(func() {
				Column().Style(sty.Width(sty.Fill), sty.MaxWidth(280)).Children(f)
			})
		},
		"a column growing in a row": func(f func()) {
			Row().Style(sty.Width(sty.Fill), sty.Height(sty.Fill)).Children(func() {
				Column().Style(sty.Grow(1)).Children(f)
			})
		},
	}
	for name, wrap := range around {
		shown := NewSignal(false)
		var control Element
		tt := NewTester(func() {
			wrap(func() {
				Row().Style(sty.Width(sty.Fill), sty.Align(sty.Baseline)).Children(func() {
					Text("Name")
					control = Row().Style(sty.Grow(1), sty.Height(20)).Children(func() {
						Box().Style(sty.Grow(1), sty.Height(10))
					})
				})
				Show(shown, func() { Text("Wrong") })
			})
		}, 300, 200)
		want := tt.e.absRect(control.node())
		if want.W < 150 {
			t.Fatalf("in %s, the control is %v, want it to grow", name, want)
		}
		shown.Set(true)
		tt.Frame()
		if got := tt.e.absRect(control.node()); got.W != want.W || got.X != want.X {
			t.Errorf("in %s, a sibling of the row shown, the control is %v, want %v wide at %v", name, got, want.W, want.X)
		}
	}
}
