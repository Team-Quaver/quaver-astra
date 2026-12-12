package ui

import (
	"math"
	"testing"

	"github.com/egoist/mygo/style"
)

// widestWordOf returns the width the text system lays element el's text
// out at with no word broken: its widest word.
func widestWordOf(tt *Tester, el Element) float32 {
	p, _ := tt.e.textParams(el.node(), 0.01)
	p.MaxLines, p.Ellipsis, p.NoBreakWords = 0, "", true
	return tt.e.text.Layout(p).Width
}

// A row too narrow for a SingleLine text shrinks it to nothing, cut with
// an ellipsis, where a text MaxLines or Ellipsis cuts keeps its widest
// word, as a text that wraps does.
func TestSingleLineShrinksMaxLinesKeepsWord(t *testing.T) {
	const words = "Unbreakable words"
	var single, one, two, ell, wrap, inherited Element
	tt := NewTester(func() {
		Column().Style(style.Align(style.Start)).Children(func() {
			row := func(fn func()) { Row().Style(style.Width(s(30))).Children(fn) }
			row(func() { single = Text(words).Style(style.SingleLine(true)) })
			row(func() { one = Text(words).Style(style.MaxLines(1)) })
			row(func() { two = Text(words).Style(style.MaxLines(2)) })
			row(func() { ell = Text(words).Style(style.Ellipsis("…")) })
			row(func() { wrap = Text(words) })
			// A NoWrap the text inherits gives way to its own SingleLine.
			Row().Style(style.Width(s(30)), style.NoWrap(true)).Children(func() {
				inherited = Text(words).Style(style.SingleLine(true))
			})
		})
	}, 400, 300)
	tt.Frame()
	for name, el := range map[string]Element{"SingleLine": single, "SingleLine under NoWrap": inherited} {
		if w := el.LayoutBounds().W; w > 30+1e-3 {
			t.Errorf("%s: %v wide in a row of 30", name, w)
		}
		if !tt.e.truncated(el.node()) {
			t.Errorf("%s: not cut", name)
		}
	}
	for name, el := range map[string]Element{"MaxLines(1)": one, "MaxLines(2)": two, "Ellipsis": ell, "wrapping": wrap} {
		want := widestWordOf(tt, el)
		if want <= 30 {
			t.Fatalf("the widest word is %v wide, not past the row", want)
		}
		if got := el.LayoutBounds().W; math.Abs(float64(got-want)) > 1e-3 {
			t.Errorf("%s: %v wide in a row of 30, its widest word %v", name, got, want)
		}
	}
	if h, h1 := two.LayoutBounds().H, one.LayoutBounds().H; h < 1.5*h1 {
		t.Errorf("MaxLines(2) is %v high, MaxLines(1) %v: not on two lines", h, h1)
	}
}

// The widgets whose text is cut on one line where room is short give way
// in a narrow sidebar or column instead of drawing past it.
func TestWidgetLabelsCutOnOneLine(t *testing.T) {
	const long = "A label far too long for the room it has"
	sel := NewSignal("a")
	open := NewSignal(true)
	tt := NewTester(func() {
		Row().Children(func() {
			Sidebar(sel, func() {
				SidebarSection(long, open, func() {
					SidebarItem("a", nil, long)
				})
			}).Style(style.Width(s(90)))
			Column().Style(style.Width(s(90)), style.Align(style.Start)).Children(func() {
				Collapsible(long, NewSignal(false), func() {})
			})
		})
	}, 400, 300)
	tt.Frame()
	n := 0
	for i, s := range tt.e.texts {
		if s != long {
			continue
		}
		n++
		id := nodeID(i)
		if !tt.e.truncated(id) {
			t.Errorf("text %d (of the sidebar's section, its item, the collapsible) is not cut", n)
		}
		if w := tt.e.n(id).w; w >= 90 {
			t.Errorf("text %d is %v wide in 90", n, w)
		}
	}
	if n != 3 {
		t.Fatalf("%d texts, not the section's, the item's and the collapsible's", n)
	}
}
