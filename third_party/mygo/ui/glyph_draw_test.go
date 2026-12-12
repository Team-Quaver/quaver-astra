package ui

import (
	"image"
	"math"
	"testing"
	"unicode"

	"github.com/egoist/mygo/internal/text"
	"github.com/egoist/mygo/style"
)

// markAt is a glyph a text drew: its pen, and the baseline it sits on,
// in DIPs from the window's top-left corner, and how far below its line's
// baseline that is.
type markAt struct {
	font   *text.Font
	id     uint32
	pen, y float32
	dy     float32
}

// drawMarked draws s in black on white, 64 DIPs large, right to left, as
// way does, and returns the picture, the text system, and the glyphs of
// no advance it drew (the marks).
func drawMarked(t *testing.T, s, way string) (*image.RGBA, *text.System, []markAt) {
	t.Helper()
	const size, x, y = 64, 10, 90 // the baseline at y for the painters
	var el Element
	var marks []markAt
	black := style.RGB(0, 0, 0)
	tt := NewTester(func() {
		Column().Style(style.Width(style.Fill), style.Height(style.Fill), style.Padding(10), style.Align(style.Start),
			style.Background(style.RGB(255, 255, 255))).Children(func() {
			switch way {
			case "element":
				el = Text(s).Style(style.FontSize(size), style.TextColor(black)).Direction(RightToLeft)
			case "Glyphs":
				Box().Style(style.Width(380), style.Height(120)).Draw(func(p *Painter, r Rect) {
					gs := Shape(s, Font{Size: size})
					marks = marks[:0]
					for _, g := range gs {
						if g.Advance == 0 && g.font != nil {
							marks = append(marks, markAt{g.font, g.id, x + g.X, y + g.y, g.y})
						}
					}
					p.Glyphs(gs, x, y, black)
				})
			case "Text":
				Box().Style(style.Width(380), style.Height(120)).Draw(func(p *Painter, r Rect) {
					l := p.e.text.Layout(text.Params{Text: s, Style: text.Style{Size: size}, NoWrap: true, RTL: true})
					line := &l.Lines[0]
					marks = marks[:0]
					for _, g := range line.Glyphs {
						if g.Advance == 0 && g.Font != nil {
							marks = append(marks, markAt{g.Font, g.ID, x + line.X + g.X, y + g.Y - line.Baseline, g.Y - line.Baseline})
						}
					}
					p.Text(l, x, y-line.Baseline, black)
				})
			}
		})
	}, 400, 140)
	if way == "element" {
		lay, l, top := laidText(tt, el)
		if lay == nil || len(lay.Lines) == 0 {
			t.Fatalf("%q: no text laid out", s)
		}
		b := el.Bounds()
		ox, oy := b.X+l, b.Y+top
		line := &lay.Lines[0]
		for _, g := range line.Glyphs {
			if g.Advance == 0 && g.Font != nil {
				marks = append(marks, markAt{g.Font, g.ID, ox + line.X + g.X, oy + g.Y, g.Y - line.Baseline})
			}
		}
	}
	return tt.Image(), tt.e.text, marks
}

// laidText returns the layout of el's text, as it painted, and where its
// content starts in its box.
func laidText(tt *Tester, el Element) (*text.Layout, float32, float32) {
	e, id := tt.e, el.id
	l, t, r, _ := e.style(id).edges()
	return e.shape(id, max(e.n(id).w-l-r, 0)), l, t
}

// differs reports whether the pixel at (x, y) of a and b differs, as
// where ink of one is not the other's.
func differs(a, b *image.RGBA, x, y int) bool {
	ca, cb := a.RGBAAt(x, y), b.RGBAAt(x, y)
	return math.Abs(float64(ca.R)-float64(cb.R)) > 48 || math.Abs(float64(ca.G)-float64(cb.G)) > 48 || math.Abs(float64(ca.B)-float64(cb.B)) > 48
}

// TestMarksDrawWhereShaped draws Arabic marks where shaping placed them
// off the baseline (OpenType's mark positioning): a fatha above a joined
// kaf, a kasra below a joined reh, not on the baseline of their line,
// where the fatha fell on the kaf's top stroke and the kasra into the
// reh's tail (#1925). Each mark's ink, what the text with marks has that
// the text without them has not, in the mark's columns, reaches as far up
// (a mark above) or down (a mark below) as its glyph's bitmap where the
// layout places it: in an element's text, and in text Painter.Glyphs and
// Painter.Text draw.
func TestMarksDrawWhereShaped(t *testing.T) {
	for _, way := range []string{"element", "Glyphs", "Text"} {
		img, sys, marks := drawMarked(t, "کَسرِه", way)
		bare, _, _ := drawMarked(t, "کسره", way)
		off := 0
		for _, m := range marks {
			if math.Abs(float64(m.dy)) < 3 {
				continue // no farther off the baseline than the tolerance below
			}
			off++
			gi := sys.Glyph(m.font, m.id, 1, m.pen, text.ShadeOf(0, 0, 0), true, true)
			if !gi.OK {
				t.Fatalf("%s: mark %d has no bitmap", way, m.id)
			}
			x0 := int(math.Floor(float64(m.pen))) + int(gi.Left)
			y0 := int(sys.Baseline(m.y)) + int(gi.Top)
			y1 := y0 + int(gi.H)
			top, bottom := -1, -1
			for y := range img.Bounds().Dy() {
				for x := x0; x < x0+int(gi.W); x++ {
					if differs(img, bare, x, y) {
						if top < 0 {
							top = y
						}
						bottom = y + 1
						break
					}
				}
			}
			switch {
			case top < 0:
				t.Errorf("%s: mark %d, %v off the baseline: no ink in columns %d to %d", way, m.id, m.dy, x0, x0+int(gi.W))
			case m.dy < 0 && (top < y0-1 || top > y0+2):
				t.Errorf("%s: mark %d, %v above the baseline: ink from row %d, want its bitmap's top, row %d", way, m.id, -m.dy, top, y0)
			case m.dy > 0 && (bottom > y1+1 || bottom < y1-2):
				t.Errorf("%s: mark %d, %v below the baseline: ink down to row %d, want its bitmap's bottom, row %d", way, m.id, m.dy, bottom, y1)
			}
		}
		if off == 0 {
			t.Logf("%s: the system's Arabic font puts no mark of %q off the baseline", way, "کَسرِه")
		}
	}
}

// TestBaselineShiftDrawsGlyphs raises the glyphs of a span with a
// BaselineShift, as the line has room for them, not only its objects
// and decorations.
func TestBaselineShiftDrawsGlyphs(t *testing.T) {
	const shift = 8
	var el Element
	tt := NewTester(func() {
		Column().Style(style.Width(style.Fill), style.Height(style.Fill), style.Padding(10), style.Align(style.Start),
			style.Background(style.RGB(255, 255, 255))).Children(func() {
			el = RichText(func() {
				Text("l")
				Text("  ")
				Text("l").Style(style.BaselineShift(shift))
			}).Style(style.FontSize(32), style.TextColor(style.RGB(0, 0, 0)))
		})
	}, 200, 100)
	img := tt.Image()
	lay, l, _ := laidText(tt, el)
	if lay == nil || len(lay.Lines) == 0 {
		t.Fatal("no text laid out")
	}
	ox := el.Bounds().X + l + lay.Lines[0].X
	// top returns the first row with ink in the advance of the glyph of
	// rune i.
	top := func(i int) int {
		for _, g := range lay.Lines[0].Glyphs {
			if g.Cluster != i {
				continue
			}
			x0, x1 := int(math.Floor(float64(ox+g.X))), int(math.Ceil(float64(ox+g.X+g.Advance)))
			for y := range img.Bounds().Dy() {
				for x := x0; x < x1; x++ {
					if c := img.RGBAAt(x, y); c.R < 128 {
						return y
					}
				}
			}
		}
		return -1
	}
	plain, raised := top(0), top(3)
	if plain < 0 || raised < 0 {
		t.Fatalf("no ink: %d and %d", plain, raised)
	}
	if d := plain - raised; d < shift-1 || d > shift+1 {
		t.Errorf("the shifted l's ink starts %d rows above the other's, want %d", d, shift)
	}
}

// TestShapeVisualOrder checks that Shape gives glyphs from the left on
// every platform, those of a right-to-left run marked RTL, their clusters
// descending.
func TestShapeVisualOrder(t *testing.T) {
	s := []rune("中文 hello שלום，مرحبا world。")
	glyphs := Shape(string(s), Font{Size: 17})
	rtl := 0
	// The leftmost glyph of the cluster before: within one, as of an
	// Arabic letter and its marks, a glyph may be left of the one before.
	var start, at float32
	for i, g := range glyphs {
		if r := s[g.Cluster]; unicode.In(r, unicode.Hebrew, unicode.Arabic) != g.RTL && unicode.IsLetter(r) {
			t.Errorf("glyph %d of %q has RTL %v", i, r, g.RTL)
		}
		if g.RTL {
			rtl++
		}
		if i == 0 {
			at = g.X
			continue
		}
		prev := glyphs[i-1]
		if g.Cluster != prev.Cluster {
			start, at = at, g.X
			if g.X < start-0.01 {
				t.Errorf("glyph %d (cluster %d) at %v, left of cluster %d at %v", i, g.Cluster, g.X, prev.Cluster, start)
			}
		} else {
			at = min(at, g.X)
		}
		if g.RTL && prev.RTL && g.Cluster > prev.Cluster {
			t.Errorf("right to left, cluster %d follows cluster %d", g.Cluster, prev.Cluster)
		}
	}
	if rtl == 0 {
		t.Error("no glyph is right to left")
	}
}
