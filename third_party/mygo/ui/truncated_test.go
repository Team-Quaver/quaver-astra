package ui

import (
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/style"
)

// Truncated reports the last layout's cut of an element's text: true
// while MaxLines or NoWrap cut it, false once it fits.
func TestTruncatedCuts(t *testing.T) {
	long := strings.Repeat("A long name that does not fit ", 4)
	for _, tc := range []struct {
		name string
		cut  style.Attr
	}{
		{"MaxLines", style.MaxLines(1)},
		{"MaxLines(2)", style.MaxLines(2)},
		{"NoWrap", style.NoWrap(true)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			width := NewSignal(float32(120))
			var cut, fits, plain, empty Reader[bool]
			tt := NewTester(func() {
				Column().Style(style.Align(style.Start), style.Overflow(style.Clip)).Children(func() {
					w := func(st style.Attr) func() style.Attr {
						return func() style.Attr { return style.Of(st, style.Width(width.Get())) }
					}
					cut = Text(long).Style(style.Dynamic(w(tc.cut))).Truncated()
					fits = Text("Short").Style(style.Dynamic(w(tc.cut))).Truncated()
					plain = Text(long).Style(style.Dynamic(w(style.Attr{}))).Truncated()
					empty = Column().Style(style.Dynamic(w(style.Attr{}))).Truncated()
				})
			}, 400, 300)
			if !cut.Peek() {
				t.Fatal("cut text is not Truncated")
			}
			if fits.Peek() || plain.Peek() || empty.Peek() {
				t.Fatalf("fits %v, plain %v, empty %v; want false", fits.Peek(), plain.Peek(), empty.Peek())
			}
			width.Set(2000)
			tt.Frame()
			if cut.Peek() {
				t.Fatal("text that fits at its new width is still Truncated")
			}
			width.Set(120)
			tt.Frame()
			if !cut.Peek() {
				t.Fatal("text narrowed again is not Truncated")
			}
		})
	}
}

// An element without text of its own reports the text cut inside it, as
// a button's label, and not that of a sibling or of hidden text.
func TestTruncatedInside(t *testing.T) {
	label := "Export everything to a folder"
	var narrow, wide, row, sibling, hidden Reader[bool]
	NewTester(func() {
		Column().Style(style.Gap(8), style.Align(style.Start)).Children(func() {
			narrow = Button(label).Style(style.Width(60), style.NoWrap(true), style.Overflow(style.Clip)).Truncated()
			wide = Button(label).Style(style.NoWrap(true)).Truncated()
			row = Row().Children(func() {
				Row().Style(style.Width(50), style.Overflow(style.Clip)).Children(func() {
					Text(label).Style(style.NoWrap(true))
				})
			}).Truncated()
			sibling = Text("OK").Truncated()
			hidden = Row().Style(style.Width(50)).Children(func() {
				Text(label).Style(style.NoWrap(true)).Hidden(true)
			}).Truncated()
		})
	}, 400, 300)
	if !narrow.Peek() {
		t.Error("a button whose label is cut is not Truncated")
	}
	if wide.Peek() || sibling.Peek() || hidden.Peek() {
		t.Errorf("wide %v, sibling %v, hidden %v; want false", wide.Peek(), sibling.Peek(), hidden.Peek())
	}
	if !row.Peek() {
		t.Error("text cut two levels down does not make the row Truncated")
	}
}

// TooltipTruncated shows the text whole by the element only while it is
// cut.
func TestTooltipTruncated(t *testing.T) {
	long := "Quarterly report, final version, reviewed"
	width := NewSignal(float32(80))
	tt := NewTester(func() {
		Column().Style(style.Padding(40), style.Align(style.Start)).Children(func() {
			Text(long).Style(style.Dynamic(func() style.Attr { return style.Of(style.Width(width.Get()), style.MaxLines(1)) })).TooltipTruncated()
		})
	}, 600, 300)
	r, _ := tt.Find(long)
	tt.MoveTo(r.Center())
	tt.Advance(time.Second)
	if n := strings.Count(strings.Join(tt.Texts(), "\n"), long); n != 2 {
		t.Fatalf("cut, the text shows %d times, want twice, with its tip: %q", n, tt.Texts())
	}
	// Once it fits, no tip shows.
	tt.MoveTo(Point{590, 290})
	width.Set(500)
	tt.Frame()
	tt.MoveTo(r.Center())
	tt.Advance(time.Second)
	if n := strings.Count(strings.Join(tt.Texts(), "\n"), long); n != 1 {
		t.Errorf("fitting, the text shows %d times, want once: %q", n, tt.Texts())
	}
}

// Truncated asked of an element laid out already, as a test holding it
// asks after the view is built, reports what the last frame cut at once,
// and what the frames after change.
func TestTruncatedAskedLate(t *testing.T) {
	long := strings.Repeat("A long name that does not fit ", 4)
	width := NewSignal(float32(120))
	var cut, fits Element
	tt := NewTester(func() {
		Column().Style(style.Align(style.Start), style.Overflow(style.Clip)).Children(func() {
			w := func() style.Attr { return style.Of(style.MaxLines(1), style.Width(width.Get())) }
			cut = Text(long).Style(style.Dynamic(w))
			fits = Text("Short").Style(style.Dynamic(w))
		})
	}, 400, 300)
	tt.Frame()
	c, f := cut.Truncated(), fits.Truncated()
	if !c.Peek() || f.Peek() {
		t.Fatalf("asked after the frame: cut %v, fits %v; want true and false", c.Peek(), f.Peek())
	}
	width.Set(2000)
	tt.Frame()
	if c.Peek() {
		t.Fatal("text that fits at its new width is still Truncated")
	}
}

// Truncated asked between a change and the frame after it tells what
// the last frame cut, not the new text shaped at its old width: a text
// that grows as its box widens, asked by a view the same change shows,
// is cut in neither frame, and the view shows it whole at once.
func TestTruncatedAskedAfterAChange(t *testing.T) {
	long := strings.Repeat("A long name that does not fit ", 4)
	txt := NewSignal("Short")
	width := NewSignal(float32(120))
	show := NewSignal(false)
	var el Element
	var seen []bool
	tt := NewTester(func() {
		Column().Style(style.Align(style.Start), style.Overflow(style.Clip)).Children(func() {
			el = Text(func() string { return txt.Get() }).Style(style.Dynamic(func() style.Attr {
				return style.Of(style.MaxLines(1), style.Width(width.Get()))
			}))
			Show(func() bool { return show.Get() }, func() {
				c := el.Truncated()
				Text(func() string {
					seen = append(seen, c.Get())
					if c.Get() {
						return "cut"
					}
					return "whole"
				})
			})
		})
	}, 4000, 300)
	tt.Frame()
	txt.Set(long)
	width.Set(2000)
	show.Set(true)
	tt.Frame()
	if tt.HasText("cut") {
		t.Errorf("the frame after the change shows a cut neither frame made: %v", seen)
	}
	tt.Frame()
	if len(seen) != 1 || seen[0] {
		t.Errorf("the view read %v, want [false] once", seen)
	}
}

// Truncated asked late of an element with no text of its own tells
// whether a text inside it was cut, and a view reading it runs once.
func TestTruncatedAskedLateInside(t *testing.T) {
	long := strings.Repeat("A long name that does not fit ", 4)
	show := NewSignal(false)
	var box Element
	runs := 0
	tt := NewTester(func() {
		Column().Style(style.Align(style.Start), style.Overflow(style.Clip)).Children(func() {
			box = Row().Style(style.Width(120)).Children(func() {
				Text(long).Style(style.NoWrap(true))
			})
			Show(func() bool { return show.Get() }, func() {
				c := box.Truncated()
				Text(func() string {
					runs++
					if c.Get() {
						return "cut"
					}
					return "whole"
				})
			})
		})
	}, 400, 300)
	tt.Frame()
	show.Set(true)
	tt.Frame()
	tt.Frame()
	if !tt.HasText("cut") || runs != 1 {
		t.Errorf("shows %q after %d runs, want cut after one", tt.Texts(), runs)
	}
}
