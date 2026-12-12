package ui

import (
	"fmt"
	"strings"
	"testing"

	"github.com/egoist/mygo/style"
)

// Rich text measures the same spans to the same size, and spans wider
// or bolder wider.
func TestMeasureTextAgain(t *testing.T) {
	w := func(spans ...Span) float32 { return ShapeRichText(spans, style.Attr{}, 0).Width }
	short := w(Span{Text: "000"})
	long := w(Span{Text: "000000"})
	bold := w(Span{Text: "000", Style: style.Of(style.FontWeight(800), style.FontSize(30))})
	if again := w(Span{Text: "000"}); again != short || long <= short || bold <= short {
		t.Errorf("widths %v, %v, %v, then %v", short, long, bold, again)
	}
}

// Many rich texts keep each its runs' colors, and follow them as they
// change.
func TestPainterRichTextKeepsSpans(t *testing.T) {
	const lines, step = 40, 20
	swap := NewSignal(false)
	color := func(i int) style.Color {
		if (i%2 == 0) != swap.Get() {
			return style.RGB(255, 0, 0)
		}
		return style.RGB(0, 0, 255)
	}
	tt := NewTester(func() {
		Column().Children(func() {
			for i := range lines {
				// Both runs in the line's color, a primary one: the fringes
				// of text in the theme's could pass for the other color.
				look := func() style.Attr { return style.TextColor(color(i)) }
				RichText(func() {
					Text(fmt.Sprintf("line %d: ", i)).Style(style.Dynamic(look))
					Text(fmt.Sprintf("value %d", i*7)).Style(style.Dynamic(func() style.Attr { return style.Of(look(), style.FontWeight(700)) }))
				}).Style(style.Height(step), style.NoShrink(true))
			}
		})
	}, 300, lines*step)
	check := func(when string) {
		t.Helper()
		img := tt.Image()
		for i := range lines {
			want := color(i)
			red := want == style.RGB(255, 0, 0)
			found, wrong := false, false
			for y := i * step; y < (i+1)*step; y++ {
				for x := range 300 {
					c := img.RGBAAt(x, y)
					isRed, isBlue := c.R > 200 && c.B < 80 && c.G < 80, c.B > 200 && c.R < 80 && c.G < 80
					found = found || red && isRed || !red && isBlue
					wrong = wrong || red && isBlue || !red && isRed
				}
			}
			if !found || wrong {
				t.Fatalf("%s: line %d drawn without its color (found %v, other color %v)", when, i, found, wrong)
			}
		}
	}
	check("first frame")
	tt.Frame()
	check("steady frame")
	swap.Set(true)
	tt.Frame()
	check("swapped colors")
	tt.Frame()
	check("swapped colors, steady")
}

// A small edit of a large TextBuffer allocates by the depth of its rope,
// not by its length.
func TestTextBufferEditAllocationIsBounded(t *testing.T) {
	doc := NewTextBuffer(strings.Repeat("a", 8<<20))
	if n := testing.AllocsPerRun(20, func() { doc.Replace(100, 101, "b") }); n > 100 {
		t.Fatalf("a small edit allocates %.0f objects", n)
	}
	if doc.ByteLen() != 8<<20 || doc.Slice(99, 102) != "aba" {
		t.Fatal("a small edit corrupted the document")
	}
}
