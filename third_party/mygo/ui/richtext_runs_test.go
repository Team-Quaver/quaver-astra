package ui

import (
	"image"
	"image/color"
	"testing"

	"github.com/egoist/mygo/style"
)

// runBoxes returns the boxes of the words of run k of the RichText
// labeled para, in the window.
func runBoxes(t *testing.T, tt *Tester, para string, k int) []Rect {
	t.Helper()
	tn := tt.e.ext[tt.find(para)].widget.(*textNode)
	lay, l, top := tn.layout()
	r := box(t, tt, para)
	start := 0
	if k > 0 {
		start = tn.ends[k-1]
	}
	var out []Rect
	for _, b := range lay.Selection(start, tn.ends[k]) {
		out = append(out, Rect{r.X + l + b.X, r.Y + top + b.Y, b.W, b.H})
	}
	return out
}

// The runs of a RichText take their own styles over the paragraph's: its
// size, theirs weight, color, slant, font and background.
func TestInlineStyles(t *testing.T) {
	red, gray := style.RGB(255, 0, 0), style.RGB(200, 200, 200)
	italic := style.Italic(true)
	tt := NewTester(func() {
		Column().Style(style.Padding(10), style.Align(style.Start)).Children(func() {
			RichText(func() {
				Text("Own ")
				Text("bold ").Style(style.FontWeight(style.Bold))
				Text("red ").Style(style.TextColor(red))
				Text("nested ").Style(italic)
				Text("code").Style(italic, style.Font("monospace"), style.Background(gray))
			}).Label("para").Style(style.FontSize(20))
		})
	}, 600, 200)
	tn := tt.e.ext[tt.find("para")].widget.(*textNode)
	if got := len(tn.spans); got != 5 {
		t.Fatalf("%d runs", got)
	}
	if st := tn.looks[1]; st.FontWeight != style.Bold {
		t.Errorf("bold run %+v", st)
	}
	if st := tn.looks[4]; !st.Italic || st.Font != "monospace" || st.Background != gray {
		t.Errorf("code run %+v", st)
	}
	// The paragraph's size applies to all of it, and each run has boxes
	// where its own words show.
	code, plain := runBoxes(t, tt, "para", 4), runBoxes(t, tt, "para", 2)
	if code[0].H < 20 || code[0].X <= plain[0].X {
		t.Errorf("code at %v, red at %v", code, plain)
	}
	img := tt.Image()
	reds := 0
	r := plain[0]
	for y := int(r.Y); y < int(r.Y+r.H); y++ {
		for x := int(r.X); x < int(r.X+r.W); x++ {
			if c := img.RGBAAt(x, y); c.R > 200 && c.G < 80 && c.B < 80 {
				reds++
			}
		}
	}
	if reds < 20 {
		t.Errorf("%d red pixels in the red text", reds)
	}
	if c := img.RGBAAt(int(code[0].X+1), int(code[0].Y+1)); c.R != 200 || c.G != 200 {
		t.Errorf("the code's background is %v", c)
	}
}

// A run that runs a function on a click, in a paragraph that can be
// selected, is clicked by its words, and not while disabled; the
// paragraph selects all of its text.
func TestInlineInteraction(t *testing.T) {
	clicks := 0
	disabled := NewSignal(false)
	tt := NewTester(func() {
		RichText(func() {
			Text("Twelve files changed. ")
			Text("Show all").OnClick(func() { clicks++ }).Disabled(disabled)
		}).Label("para").Selectable()
	}, 400, 100)
	more := runBoxes(t, tt, "para", 1)[0]
	at := Point{more.X + more.W/2, more.Y + more.H/2}
	tt.ClickAt(at)
	if clicks != 1 {
		t.Fatalf("%d clicks on a run", clicks)
	}
	tt.Command("selectAll")
	tt.Command("copy")
	if got := tt.Clipboard(); got != "Twelve files changed. Show all" {
		t.Errorf("the paragraph selects %q", got)
	}
	disabled.Set(true)
	tt.Frame()
	tt.ClickAt(at)
	if clicks != 1 {
		t.Error("a disabled run was clicked")
	}
}

// A link's underline shows on hover for its words alone; a run's own
// underline beside it stays as it is.
func TestLinkHoverSolidUnderline(t *testing.T) {
	tt := NewTester(func() {
		RichText(func() {
			Text("See ")
			Link("example.com/gypsy", "https://example.com/gypsy").Style(style.FontWeight(style.Bold))
			Text(" or ").Style(style.Underline(true))
		}).Label("para")
	}, 400, 100)
	tn := tt.e.ext[tt.find("para")].widget.(*textNode)
	if tn.spanStyle(1).Underline {
		t.Error("the link is underlined at rest")
	}
	link := runBoxes(t, tt, "para", 1)[0]
	tt.MoveTo(Point{link.X + link.W/2, link.Y + link.H/2})
	if !tn.spanStyle(1).Underline || tn.spanStyle(1).FontWeight != style.Bold {
		t.Errorf("the hovered link: %+v", tn.spanStyle(1))
	}
	if !tn.spanStyle(2).Underline {
		t.Error("the underlined run by the link lost its underline")
	}
}

// A run's Opacity, a transparent TextColor and Invisible fade or hide its
// words in the paragraph, as CSS's opacity, color: transparent and
// visibility: hidden do, and leave the line's layout as it is. The faded
// word is one glyph: the edges of glyphs that meet between pixels are
// blended twice, as GSK blends glyphs.
func TestInlineFade(t *testing.T) {
	black := style.RGB(0, 0, 0)
	look := NewSignal(style.Attr{})
	tt := NewTester(func() {
		Column().Style(style.Background(style.RGB(255, 255, 255)), style.Padding(10), style.Align(style.Start)).Children(func() {
			RichText(func() {
				Text("█").Style(style.Dynamic(look))
				Text(" █")
			}).Label("para").Style(style.FontSize(40), style.TextColor(black))
		})
	}, 400, 100)
	darkest := func(img *image.RGBA, boxes []Rect) uint8 {
		low := uint8(255)
		for _, r := range boxes {
			for y := int(r.Y) + 1; y < int(r.Y+r.H)-1; y++ {
				for x := int(r.X) + 1; x < int(r.X+r.W)-1; x++ {
					low = min(low, img.RGBAAt(x, y).R)
				}
			}
		}
		return low
	}
	boxes := runBoxes(t, tt, "para", 0)
	if got := darkest(tt.Image(), boxes); got != 0 {
		t.Fatalf("the opaque word's darkest red is %d", got)
	}
	width := box(t, tt, "para").W
	for _, tc := range []struct {
		name     string
		look     style.Attr
		min, max uint8
	}{
		{"Opacity 0", style.Opacity(0), 255, 255},
		{"Opacity 0.01", style.Opacity(0.01), 245, 254},
		{"Opacity 0.5", style.Opacity(0.5), 100, 140},
		{"TextColor transparent", style.TextColor(style.Transparent), 255, 255},
		{"TextColor half", style.TextColor(style.RGBA(0, 0, 0, 0.5)), 100, 140},
		{"Invisible", style.Invisible(true), 255, 255},
		{"Invisible with a background", style.Of(style.Background(style.RGB(0, 0, 255)), style.Invisible(true)), 255, 255},
		{"Opacity 0 over a color", style.Of(style.TextColor(black), style.Opacity(0)), 255, 255},
	} {
		look.Set(tc.look)
		tt.Frame()
		if got := darkest(tt.Image(), boxes); got < tc.min || got > tc.max {
			t.Errorf("%s: the word's darkest red is %d, want %d to %d", tc.name, got, tc.min, tc.max)
		}
		if now := runBoxes(t, tt, "para", 0); now[0] != boxes[0] || box(t, tt, "para").W != width {
			t.Errorf("%s: the word moved to %v from %v", tc.name, now, boxes)
		}
	}
}

// The corners and padding of a run round and pad its background, and
// the padding takes room in the line (#2206).
func TestInlineRadiusPadding(t *testing.T) {
	yellow := style.RGB(250, 220, 40)
	build := func(pad bool) *Tester {
		return NewTester(func() {
			Column().Style(style.Padding(10), style.Align(style.Start)).Children(func() {
				RichText(func() {
					Text("Result: ")
					look := style.Of(style.Background(yellow), style.Radius(6))
					if pad {
						look = style.Of(look, style.Padding(style.Edges{Top: 3, Right: 8, Bottom: 3, Left: 12}))
					}
					Text("match").Style(style.Dynamic(look))
					Text(" after")
				}).Label("para").Style(style.FontSize(20))
			})
		}, 400, 100)
	}
	plain := build(false)
	plainAfter := runBoxes(t, plain, "para", 2)[0].X
	tt := build(true)
	// The padding takes room in the line: 8 on the end, 12 on the start.
	if d := runBoxes(t, tt, "para", 2)[0].X - plainAfter; d < 19 || d > 21 {
		t.Errorf("the padding moves the text after it on by %v, want 20", d)
	}
	// The background is rounded: its middle is filled, its corners not.
	img := tt.Image()
	f := runBoxes(t, tt, "para", 1)[0]
	isYellow := func(x, y int) bool {
		c := img.RGBAAt(x, y)
		return c.R == 250 && c.G == 220 && c.B == 40
	}
	// In its padding, where no glyph, nor its subpixel fringe, lies.
	if !isYellow(int(f.X-6), int(f.Y+f.H/2)) {
		t.Errorf("the background in the padding is %v", img.RGBAAt(int(f.X-6), int(f.Y+f.H/2)))
	}
	x0, top := -1, -1
	for x := int(f.X) - 20; x < int(f.X+f.W); x++ {
		if isYellow(x, int(f.Y+f.H/2)) {
			x0 = x
			break
		}
	}
	for y := int(f.Y) - 10; y < int(f.Y+f.H); y++ {
		if isYellow(int(f.X+f.W/2), y) {
			top = y
			break
		}
	}
	if x0 < 0 || top < 0 {
		t.Fatalf("no background around %v", f)
	}
	if isYellow(x0, top) {
		t.Errorf("the background's top-left corner at %d,%d is filled: not rounded", x0, top)
	}
}

// A run's Margin keeps room between it and the runs beside it, outside
// its background, which stays where it was on its glyphs, and none at
// the start of a line (#3429).
func TestInlineMargin(t *testing.T) {
	yellow := style.RGB(250, 220, 40)
	build := func(first bool, look style.Attr) *Tester {
		return NewTester(func() {
			Column().Style(style.Padding(10), style.Align(style.Start)).Children(func() {
				RichText(func() {
					if !first {
						Text("Result:")
					}
					Text("match").Style(style.Dynamic(style.Of(style.Background(yellow), style.Radius(6), look)))
					Text("after")
				}).Label("para").Style(style.FontSize(20))
			})
		}, 400, 100)
	}
	run := 1
	for _, first := range []bool{false, true} {
		if first {
			run = 0
		}
		plain, tt := build(first, style.Of()), build(first, style.Margin(0, 7, 0, 5))
		at, plainAt := runBoxes(t, tt, "para", run)[0].X, runBoxes(t, plain, "para", run)[0].X
		want := float32(5)
		if first {
			want = 0 // the start of its line
		}
		if d := at - plainAt; d < want-0.5 || d > want+0.5 {
			t.Errorf("first %v: the run moves %v, want %v", first, d, want)
		}
		after := runBoxes(t, tt, "para", run+1)[0].X - runBoxes(t, plain, "para", run+1)[0].X
		if d := after - (at - plainAt); d < 6.5 || d > 7.5 {
			t.Errorf("first %v: the run after moves %v past it, want 7", first, d)
		}
		// The background hugs the glyphs as without a margin: a column
		// between its edge and the next run is clear.
		img := tt.Image()
		f := runBoxes(t, tt, "para", run)[0]
		next := runBoxes(t, tt, "para", run+1)[0]
		if c := img.RGBAAt(int(next.X)-2, int(f.Y+f.H/2)); c.R == 250 && c.G == 220 && c.B == 40 {
			t.Errorf("first %v: the background reaches %v, beside the next run at %v", first, int(next.X)-2, next.X)
		}
	}
}

// A run's TextBackground fills behind its words on each line they wrap
// to, as a marker pen, the way pre-1.0's inline text painted its own and
// a Text alone fills its lines; the words around it stay clear, and it
// fades with the run (Invisible).
func TestRunTextBackground(t *testing.T) {
	yellow := style.RGB(255, 240, 0)
	look := NewSignal(style.TextBackground(yellow))
	tt := NewTester(func() {
		Column().Style(style.Background(style.RGB(255, 255, 255)), style.Padding(10), style.Align(style.Start)).Children(func() {
			RichText(func() {
				Text("Plain words before ")
				Text("the marked words that wrap onto the lines after").Style(style.Dynamic(look))
				Text(" and after.")
			}).Label("para").Style(style.FontSize(16), style.Width(160))
		})
	}, 400, 300)
	want := runBoxes(t, tt, "para", 1)
	if len(want) < 2 {
		t.Fatalf("the run takes %d lines, want it wrapped", len(want))
	}
	got := fillsIn(tt, yellow)
	if len(got) != len(want) {
		t.Fatalf("%d fills behind the run, want one on each of its %d lines: %v", len(got), len(want), got)
	}
	for i, op := range got {
		w := want[i]
		if d := max(abs32(op.Rect.X-w.X), abs32(op.Rect.Y-w.Y), abs32(op.Rect.W-w.W), abs32(op.Rect.H-w.H)); d > 1 {
			t.Errorf("fill %d at %v,%v %v×%v, the run's words at %v", i, op.Rect.X, op.Rect.Y, op.Rect.W, op.Rect.H, w)
		}
	}
	// Painted: the middle of its first line is yellow, the words before
	// it are not.
	img := tt.Image()
	marked := func(c color.RGBA) bool { return c.R == 255 && c.G == 240 && c.B == 0 }
	if c := img.RGBAAt(int(want[0].X+want[0].W/2), int(want[0].Y+1)); !marked(c) {
		t.Errorf("behind the run's first line is %v", c)
	}
	before := runBoxes(t, tt, "para", 0)[0]
	if c := img.RGBAAt(int(before.X+before.W/2), int(before.Y+1)); marked(c) {
		t.Errorf("behind the words before the run is %v", c)
	}
	look.Set(style.Of(style.TextBackground(yellow), style.Invisible(true)))
	tt.Frame()
	if c := tt.Image().RGBAAt(int(want[0].X+want[0].W/2), int(want[0].Y+1)); marked(c) {
		t.Errorf("an invisible run's background shows: %v", c)
	}
}
