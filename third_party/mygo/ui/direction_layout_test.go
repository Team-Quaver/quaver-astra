package ui

import (
	"testing"

	sty "github.com/egoist/mygo/style"
)

// fixedBox makes a w×h box named label that does not shrink.
func fixedBox(label string, w, h float32) Element {
	return Box().Label(label).Style(sty.Width(w), sty.Height(h), sty.NoShrink(true))
}

// wantX checks the left edges of the elements named, as Find gives them.
func wantX(t *testing.T, tt *Tester, xs map[string]float32) {
	t.Helper()
	for label, x := range xs {
		r, ok := tt.Find(label)
		if !ok {
			t.Errorf("no element named %q", label)
		} else if r.X != x {
			t.Errorf("%s at x %v, want %v", label, r.X, x)
		}
	}
}

// TestDirectionRow lays a row out from the right right to left, with its
// gap, its padding, Justify and automatic margins, and from the left again
// in reverse, as CSS's direction: rtl does.
func TestDirectionRow(t *testing.T) {
	justify, reverse := NewSignal(sty.Start), NewSignal(false)
	tt := NewTester(func() {
		Column().Style(sty.Width(sty.Fill), sty.Height(sty.Fill)).Children(func() {
			Row().Style(sty.Dynamic(func() sty.Attr {
				return sty.Of(sty.Height(20), sty.Gap(10), sty.Padding(0, 4, 0, 8), sty.Justify(justify.Get()), sty.Reverse(reverse.Get()))
			})).Children(func() {
				fixedBox("a", 30, 10)
				fixedBox("b", 40, 10)
			})
			Row().Style(sty.Height(20)).Children(func() {
				fixedBox("first", 10, 10)
				fixedBox("pushed", 10, 10).Style(sty.Margin(sty.Pad(0, 0, 0, sty.AutoMargin).Logical()))
			})
		})
	}, 300, 200)
	wantX(t, tt, map[string]float32{"a": 8, "b": 48, "first": 0, "pushed": 290})
	tt.SetDirection(RightToLeft)
	// The padding stays physical: 4 on the right.
	wantX(t, tt, map[string]float32{"a": 300 - 4 - 30, "b": 300 - 4 - 30 - 10 - 40, "first": 290, "pushed": 0})
	justify.Set(sty.End)
	tt.Frame()
	wantX(t, tt, map[string]float32{"a": 8 + 40 + 10, "b": 8})
	justify.Set(sty.Start)
	reverse.Set(true)
	tt.Frame()
	wantX(t, tt, map[string]float32{"a": 8, "b": 48})
}

// TestDirectionColumn aligns the children of a column across it from the
// right right to left, Start and End swapped, Center and Stretch alike.
func TestDirectionColumn(t *testing.T) {
	tt := NewTester(func() {
		Column().Style(sty.Width(sty.Fill), sty.Height(sty.Fill), sty.Align(sty.Start)).Children(func() {
			fixedBox("start", 30, 10)
			fixedBox("end", 30, 10).Style(sty.AlignSelf(sty.End))
			fixedBox("center", 30, 10).Style(sty.AlignSelf(sty.Center))
			Box().Label("stretch").Style(sty.Height(10), sty.AlignSelf(sty.Stretch), sty.Margin(sty.Pad(0, 0, 0, 20).Logical()))
		})
	}, 300, 200)
	wantX(t, tt, map[string]float32{"start": 0, "end": 270, "center": 135, "stretch": 20})
	tt.SetDirection(RightToLeft)
	wantX(t, tt, map[string]float32{"start": 270, "end": 0, "center": 135, "stretch": 0})
	if r, _ := tt.Find("stretch"); r.W != 280 {
		t.Errorf("stretched over %v DIPs with a start margin of 20, want 280", r.W)
	}
}

// TestDirectionEdges puts the logical edges on the left or the right by
// the element's direction, and keeps the physical ones where they are.
func TestDirectionEdges(t *testing.T) {
	tt := NewTester(func() {
		Column().Style(sty.Width(sty.Fill), sty.Height(sty.Fill), sty.Align(sty.Stretch)).Children(func() {
			Row().Style(sty.Padding(sty.Pad(0, 30, 0, 10).Logical())).Children(func() { fixedBox("padded", 10, 10) })
			Row().Style(sty.Padding(0, 0, 0, 7)).Children(func() { fixedBox("left", 10, 10) })
			Row().Style(sty.BorderColor(sty.RGB(0, 0, 0)), sty.BorderWidth(sty.Pad(0, 0, 0, 5).Logical())).Children(func() { fixedBox("bordered", 10, 10) })
			Box().Style(sty.Height(20)).Children(func() {
				fixedBox("abs-start", 10, 10).Style(sty.Position(sty.Absolute), sty.InsetStart(6))
				fixedBox("abs-end", 10, 10).Style(sty.Position(sty.Absolute), sty.InsetEnd(6))
				fixedBox("abs-left", 10, 10).Style(sty.Position(sty.Absolute), sty.Left(6))
				fixedBox("abs-static", 10, 10).Style(sty.Position(sty.Absolute))
				fixedBox("attached", 10, 10).Style(sty.Attach(sty.AnchorTopEnd, sty.AnchorTopEnd))
			})
		})
	}, 300, 200)
	wantX(t, tt, map[string]float32{"padded": 10, "left": 7, "bordered": 5, "abs-start": 6, "abs-end": 284, "abs-left": 6, "abs-static": 0, "attached": 290})
	tt.SetDirection(RightToLeft)
	wantX(t, tt, map[string]float32{"padded": 300 - 10 - 10, "left": 300 - 10, "bordered": 300 - 5 - 10, "abs-start": 284, "abs-end": 6, "abs-left": 6, "abs-static": 290, "attached": 0})
}

// TestDirectionOverride lays a subtree out in its own direction, which
// the elements inside inherit, the window's direction around it.
func TestDirectionOverride(t *testing.T) {
	var els [3]Element
	var made [3]Direction
	tt := NewTester(func() {
		made[0] = cur().Direction()
		Column().Style(sty.Width(sty.Fill), sty.Height(sty.Fill)).Children(func() {
			Row().Children(func() { els[0] = fixedBox("window", 10, 10) })
			Column().Direction(LeftToRight).Children(func() {
				made[1] = cur().Direction()
				Row().Children(func() { els[1] = fixedBox("ltr", 10, 10) })
			})
			Row().Children(func() {
				Row().Direction(RightToLeft).Style(sty.Width(100)).Children(func() {
					made[2] = cur().Direction()
					els[2] = fixedBox("rtl", 10, 10)
				})
			})
		})
	}, 300, 200)
	read := func() (d [3]Direction) {
		for i, el := range els {
			if tt.e.rtlAt(el.node()) {
				d[i] = RightToLeft
			}
		}
		return d
	}
	if made != [3]Direction{LeftToRight, LeftToRight, RightToLeft} || read() != made {
		t.Errorf("left to right, the directions read %v as made, %v after", made, read())
	}
	wantX(t, tt, map[string]float32{"window": 0, "ltr": 0, "rtl": 90})
	tt.SetDirection(RightToLeft)
	if d := read(); d != [3]Direction{RightToLeft, LeftToRight, RightToLeft} {
		t.Errorf("right to left, the directions read %v", d)
	}
	wantX(t, tt, map[string]float32{"window": 290, "ltr": 0, "rtl": 290})
}

// TestDirectionLate gives an element its direction after its children
// and edges: they take it, and its logical edges move.
func TestDirectionLate(t *testing.T) {
	tt := NewTester(func() {
		Column().Style(sty.Width(sty.Fill), sty.Height(sty.Fill), sty.Align(sty.Stretch)).Children(func() {
			Row().Style(sty.Padding(sty.Pad(0, 0, 0, 20).Logical())).Children(func() {
				fixedBox("late", 10, 10)
			}).Direction(RightToLeft)
		})
	}, 300, 200)
	wantX(t, tt, map[string]float32{"late": 270})
}

// TestDirectionScroll scrolls sideways from the right right to left: the
// content starts at the right, the offset counts from there, and the wheel
// moves the content as it does left to right.
func TestDirectionScroll(t *testing.T) {
	s := NewScrollState()
	tt := NewTester(func() {
		Column().Children(func() {
			Box().TrackScroll(s).Style(sty.Width(200), sty.Height(50), sty.Overflow(sty.ScrollX)).Children(func() {
				Row().Children(func() {
					fixedBox("first", 150, 10)
					fixedBox("last", 150, 10)
				})
			})
			Box().Style(sty.Width(200), sty.Height(50), sty.Overflow(sty.ScrollX)).Children(func() {
				fixedBox("narrow", 50, 10)
			})
		})
	}, 200, 200)
	// The boxes the elements are laid out in, within the scroll
	// container, which shows 0 to 200.
	want := func(label string, x, w float32) {
		t.Helper()
		if r, _ := tt.Find(label); r.X != x || r.W != w {
			t.Errorf("%s is at %v+%v, want %v+%v", label, r.X, r.W, x, w)
		}
	}
	want("first", 0, 150)
	want("last", 150, 150)
	want("narrow", 0, 50)
	tt.SetDirection(RightToLeft)
	want("first", 50, 150)
	want("last", -100, 150)
	want("narrow", 150, 50)
	if s.X() != 0 || s.MaxX() != 100 {
		t.Errorf("at the start, the offset is %v of %v, want 0 of 100", s.X(), s.MaxX())
	}
	// The wheel going left shows what is further left: the end.
	tt.Scroll(Point{100, 25}, -50, 0)
	if s.X() != 50 {
		t.Errorf("scrolled 50 to the left, the offset is %v, want 50", s.X())
	}
	want("first", 100, 150)
	s.ScrollTo(100, 0)
	tt.Frame()
	want("last", 0, 150)
}

// TestDirectionTextArea starts the paragraphs of a text area at its
// right right to left, its caret too while it is empty.
func TestDirectionTextArea(t *testing.T) {
	text := NewSignal("")
	tt := NewTester(func() {
		TextArea(text).Label("Notes").Style(sty.Width(200), sty.Height(100))
	}, 300, 200)
	tt.SetDirection(RightToLeft)
	area, _ := tt.Find("Notes")
	tt.Click("Notes")
	if caret := tt.TextInputState().Caret; float32(caret.X) < area.X+area.W-20 {
		t.Errorf("right to left, an empty text area's caret is at %v of %v+%v, want at its right", caret.X, area.X, area.W)
	}
}
