package ui

import (
	"math"
	"strings"
	"testing"

	"github.com/egoist/mygo/style"
)

// linesOf returns how many lines the text showing s is laid out on.
func linesOf(tt *Tester, s string) int {
	for id, c := range tt.e.tcache {
		if c.l != nil && tt.e.texts[nodeID(id)] == s {
			return len(c.l.Lines)
		}
	}
	return 0
}

// A row too narrow for its children shrinks them no narrower than their
// widest word, as CSS's flex items: a button's label stays whole, a text
// wraps between its words, and what a child at its floor cannot give the
// others give.
func TestRowShrinksToWidestWord(t *testing.T) {
	var button, prose, last Element
	tt := NewTester(func() {
		Row().Style(style.Width(s(150)), style.Gap(4), style.Align(style.Start)).Children(func() {
			button = Button("Pick").Style(style.Padding(2, 6), style.MinHeight(0))
			prose = Text("one two three four five six seven eight").Label("prose")
			last = Button("Close").Style(style.Padding(2, 6), style.MinHeight(0))
		})
	}, 400, 200)
	tt.Frame()
	if n := linesOf(tt, "Pick"); n != 1 {
		t.Errorf("the button's label is on %d lines: %+v", n, button.Bounds())
	}
	if n := linesOf(tt, "Close"); n != 1 {
		t.Errorf("the last button's label is on %d lines: %+v", n, last.Bounds())
	}
	if n := linesOf(tt, "one two three four five six seven eight"); n < 2 {
		t.Errorf("the text did not wrap: %+v", prose.Bounds())
	}
	b, l := button.Bounds(), last.Bounds()
	if l.X+l.W > 150+0.5 || prose.Bounds().W >= 150 || b.W < 20 {
		t.Errorf("the button %+v, the text %+v, the last %+v in 150 DIPs", b, prose.Bounds(), l)
	}
}

// MinWidth 0 lets a child shrink to nothing, as min-width: 0 in CSS, and
// a text that does not wrap keeps its width where the row gives it less
// room, as its min-content width in CSS.
func TestRowShrinksPastWordWithMinWidth(t *testing.T) {
	var free, nowrap Element
	NewTester(func() {
		Row().Style(style.Width(s(60))).Children(func() {
			free = Text("Unbreakable").Style(style.MinWidth(0))
		})
		Row().Style(style.Width(s(60))).Children(func() {
			nowrap = Text("Unbreakable").Style(style.NoWrap(true))
		})
	}, 400, 200)
	if w := free.Bounds().W; w > 60 {
		t.Errorf("with MinWidth 0, %v wide in a row of 60", w)
	}
	if w := nowrap.Bounds().W; w <= 60 {
		t.Errorf("not wrapping, %v wide in a row of 60", w)
	}
}

// A word wider than the row overflows it rather than break, as in CSS.
func TestRowWordWiderThanRow(t *testing.T) {
	var word Element
	tt := NewTester(func() {
		Row().Style(style.Width(s(30))).Children(func() {
			word = Text("Unbreakable")
		})
	}, 400, 200)
	if n := linesOf(tt, "Unbreakable"); n != 1 || word.Bounds().W <= 30 {
		t.Errorf("the word is on %d lines, %+v", n, word.Bounds())
	}
}

// A button keeps its label whole on one line beside text that wraps, as
// native buttons do; given a MinWidth, it shrinks to it, its label cut.
func TestButtonKeepsItsLabel(t *testing.T) {
	label := "Show picked"
	var free, kept, cut Element
	var truncated Reader[bool]
	tt := NewTester(func() {
		Row().Children(func() { free = Button(label) })
		Row().Style(style.Width(s(200)), style.Gap(8)).Children(func() {
			Text("Only the rows in view are made; pick one with a click.").Style(style.Grow(1))
			kept = Button(label)
		})
		Row().Style(style.Width(s(200)), style.Gap(8)).Children(func() {
			// Not growing, the text starts as wide as it asks, and both
			// shrink: the button to its MinWidth.
			Text("Only the rows in view are made; pick one with a click.")
			cut = Button(label).Style(style.MinWidth(s(40)))
			truncated = cut.Truncated()
		})
	}, 400, 300)
	tt.Frame()
	if n := linesOf(tt, label); n != 1 {
		t.Errorf("the label is on %d lines", n)
	}
	if b, w := kept.Bounds(), free.Bounds(); b.W != w.W {
		t.Errorf("beside the text the button is %v wide, %v by itself", b.W, w.W)
	}
	if b := cut.Bounds(); b.W >= kept.Bounds().W || !truncated.Peek() {
		t.Errorf("with a MinWidth, the button is %v wide (truncated %v), not cut", b.W, truncated.Peek())
	}
}

// What scrolls up and down shrinks in a row as what scrolls across does,
// with the others, its content's words no floor, as CSS's scroll containers:
// a page scrolling beside a sidebar of a fixed width held at its widest
// words, and the sidebar shrank to nothing for it.
func TestScrollViewHasNoFloor(t *testing.T) {
	tt := NewTester(func() {
		Row().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
			Box().Label("side").Style(style.Width(260))
			ScrollView().Label("page").Style(style.Grow(1)).Children(func() {
				Row().Children(func() {
					for range 5 {
						Text("Supercalifragilisticexpialidocious")
					}
				})
			})
		})
	}, 1000, 400)
	side, _ := tt.Find("side")
	page, _ := tt.Find("page")
	// Both shrink in proportion to their sizes, as CSS's flex items do.
	if side.W < 200 || side.W+page.W > 1000.5 {
		t.Fatalf("the sidebar is %v wide, the page %v", side.W, page.W)
	}
}

// What grows starts from no size, as before 1.0 (CSS's flex: 1), so what it
// holds doesn't take room from its siblings of a fixed size: from its
// content's, a page beside a sidebar narrowed the sidebar by what the page's
// text asked, and a list under a header made the header shorter.
func TestGrowStartsFromNone(t *testing.T) {
	long := strings.Repeat("a page of words that wrap ", 60)
	tt := NewTester(func() {
		Row().Style(style.Width(style.Fill), style.Height(s(200))).Children(func() {
			Box().Label("side").Style(style.Width(260))
			Box().Style(style.Grow(1)).Children(func() { Text(long) })
		})
		Column().Style(style.Width(s(300)), style.Height(s(300))).Children(func() {
			Box().Label("header").Style(style.Height(50))
			ScrollView().Style(style.Grow(1)).Children(func() {
				Box().Style(style.Height(2000))
			})
		})
		// A Grow below 0 takes nothing from what grows beside it.
		Column().Style(style.Width(s(300)), style.Height(s(200))).Children(func() {
			Box().Style(style.Height(50), style.Grow(-1))
			ScrollView().Label("list").Style(style.Grow(1)).Children(func() {
				Box().Style(style.Height(2000))
			})
		})
	}, 1000, 800)
	if r, _ := tt.Find("side"); r.W != 260 {
		t.Errorf("the sidebar is %v wide", r.W)
	}
	if r, _ := tt.Find("header"); r.H != 50 {
		t.Errorf("the header is %v high", r.H)
	}
	if r, _ := tt.Find("list"); r.H != 150 {
		t.Errorf("the list beside a Grow of -1 is %v high", r.H)
	}
}

// Texts in a row too narrow for them shrink in proportion to their widths,
// as CSS's flex items (flex-shrink scaled by the flex base size): each of
// two or three texts keeps the same share of its width, as before 1.0.
func TestRowShrinksTextsByTheirWidths(t *testing.T) {
	sets := [][]string{
		{"Alpha beta gamma", "Delta epsilon"},
		{"ab cd ef gh ij kl mn op", "qr st uv"},
		{"one two three four", "five six", "seven eight nine ten eleven"},
	}
	for _, words := range sets {
		// Measure the texts and their widest words.
		var texts []Element
		tt := NewTester(func() {
			Column().Style(style.Align(style.Start)).Children(func() {
				for _, w := range words {
					Row().Children(func() { texts = append(texts, Text(w)) })
				}
			})
		}, 2000, 300)
		var total, least float32
		widths := make([]float32, len(words))
		for i, el := range texts {
			widths[i] = shapedWidth(tt, el)
			total += widths[i]
			least = max(least, widestWordOf(tt, el)/widths[i])
		}
		if least > 0.85 {
			t.Fatalf("%q: a word takes %v of its text", words, least)
		}
		// Rows that give them a share of their widths no text's widest
		// word is past.
		for _, share := range []float32{least + 0.02, (least + 1) / 2} {
			texts = nil
			NewTester(func() {
				Row().Style(style.Width(s(share*total)), style.Align(style.Start)).Children(func() {
					for _, w := range words {
						texts = append(texts, Text(w))
					}
				})
			}, 2000, 300)
			for i, el := range texts {
				want := widths[i] * share
				if got := el.LayoutBounds().W; math.Abs(float64(got-want)) > 1e-2 {
					t.Errorf("%q at %v: %q is %v wide, want %v of its %v", words, share, words[i], got, share, widths[i])
				}
			}
		}
	}
}
