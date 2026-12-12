package ui

import (
	"testing"

	"github.com/egoist/mygo/internal/scene"
	"github.com/egoist/mygo/style"
)

// glyphsIn returns the indexes of the glyphs of the last frame painted in
// c.
func glyphsIn(tt *Tester, c style.Color) []int {
	var out []int
	for i, g := range tt.scene().Glyphs {
		if g.Color == sceneColor(c) {
			out = append(out, i)
		}
	}
	return out
}

// TestSpanShadowAndStroke casts the shadows of a run's glyphs under their
// strokes, and strokes them under the glyphs, offset and blurred as asked;
// the run beside it has neither.
func TestSpanShadowAndStroke(t *testing.T) {
	black, red, white := style.RGB(0, 0, 0), style.RGB(255, 0, 0), style.RGB(255, 255, 254)
	tt := NewTester(func() {
		Spans([]Span{
			{Text: "HH", Style: style.Of(TextShadow(5, 7, 4, red), TextStroke(1, white))},
			{Text: "ii"},
		}).Style(style.FontSize(32), style.TextColor(black))
	}, 300, 100)
	shadows, strokes, fills := glyphsIn(tt, red), glyphsIn(tt, white), glyphsIn(tt, black)
	if len(shadows) != 2 || len(strokes) != 2 || len(fills) != 4 {
		t.Fatalf("%d shadows, %d strokes, %d fills; want 2, 2, 4", len(shadows), len(strokes), len(fills))
	}
	if shadows[1] > strokes[0] || strokes[1] > fills[0] {
		t.Errorf("painted in the order %v, %v, %v", shadows, strokes, fills)
	}
	gs := tt.scene().Glyphs
	for i, si := range shadows {
		s, f := gs[si], gs[fills[i]]
		dx, dy := s.X+s.W/2-(f.X+f.W/2), s.Y+s.H/2-(f.Y+f.H/2)
		// The blur widens it by three sigmas, of half the blur, each side.
		if dx < 4 || dx > 6 || dy < 6 || dy > 8 || s.W < f.W+10 || s.H < f.H+10 {
			t.Errorf("shadow %d at %v,%v %v×%v, its glyph at %v,%v %v×%v", i, s.X, s.Y, s.W, s.H, f.X, f.Y, f.W, f.H)
		}
		if st := gs[strokes[i]]; st.W <= f.W || st.H <= f.H {
			t.Errorf("stroke %d %v×%v, its glyph %v×%v", i, st.W, st.H, f.W, f.H)
		}
	}
}

// laidWidth returns how wide the text el laid out.
func laidWidth(tt *Tester, el Element) float32 {
	lay, _, _ := tt.e.textNode(el.id).layout()
	return lay.Width
}

// fillsIn returns the fills of the last frame painted in c.
func fillsIn(tt *Tester, c style.Color) []scene.Op {
	var out []scene.Op
	for _, op := range tt.scene().Ops {
		if op.Kind == scene.OpFill && op.Color == sceneColor(c) {
			out = append(out, op)
		}
	}
	return out
}

// TestSpanLines underlines runs in a wave, in dots, and in a color and
// thickness of their own.
func TestSpanLines(t *testing.T) {
	red := style.RGB(255, 0, 0)
	for _, c := range []struct {
		name  string
		span  Span
		fills func(n int) bool
	}{
		{"solid", Span{Text: "underlined", Style: style.Of(style.Underline(true), style.DecorationColor(red), style.DecorationThickness(3))}, func(n int) bool { return n == 1 }},
		{"dotted", Span{Text: "underlined", Style: style.Of(style.DottedUnderline(true), style.DecorationColor(red))}, func(n int) bool { return n > 5 }},
		{"wavy", Span{Text: "underlined", Style: style.Of(style.WavyUnderline(true), style.DecorationColor(red))}, func(n int) bool { return n > 20 }},
	} {
		tt := NewTester(func() {
			Box().Style(style.Background(style.RGB(255, 255, 255)), style.Padding(10)).Children(func() {
				Spans([]Span{{Text: "a "}, c.span}).Style(style.FontSize(20))
			})
		}, 200, 60)
		fills := fillsIn(tt, red)
		if !c.fills(len(fills)) {
			t.Errorf("%s: %d fills", c.name, len(fills))
		}
		if c.name == "solid" && len(fills) == 1 && fills[0].Rect.H < 3 {
			t.Errorf("solid: %v thick, want 3", fills[0].Rect.H)
		}
		// The line shows, under the run and not under "a ".
		img := tt.Image()
		rows := map[int]bool{}
		minX := 1000
		for y := range img.Bounds().Dy() {
			for x := range img.Bounds().Dx() {
				if p := img.RGBAAt(x, y); p.R > 200 && p.G < 120 && p.B < 120 {
					rows[y] = true
					minX = min(minX, x)
				}
			}
		}
		if len(rows) == 0 || minX < 20 {
			t.Errorf("%s: red on rows %v from x %d", c.name, rows, minX)
		}
		// A wave a pixel thick, as fonts' underlines are at this size on
		// Linux, rises and falls over two rows.
		if c.name == "wavy" && len(rows) < 2 {
			t.Errorf("wavy: red on %d rows, want a wave", len(rows))
		}
	}
}

// TestSpanPaddingAndRadius pads a run's background, which takes room in
// the line at its left and right, paints over the lines around at its
// top and bottom, and rounds it.
func TestSpanPaddingAndRadius(t *testing.T) {
	blue := style.RGB(0, 0, 255)
	width := func(s string, st style.Attr) (float32, []scene.Op, *Tester) {
		var el Element
		tt := NewTester(func() {
			el = RichText(func() {
				Text("Press ")
				Text(s).Style(st)
				Text(" to save")
			})
		}, 400, 80)
		return laidWidth(tt, el), fillsIn(tt, blue), tt
	}
	plain, plainFills, _ := width("⌘S", style.Background(blue))
	padded, fills, _ := width("⌘S", style.Of(style.Background(blue), style.Radius(4), style.Padding(2, 6)))
	if padded < plain+11 || padded > plain+13 {
		t.Fatalf("padded %v wide, plain %v: want 12 more", padded, plain)
	}
	if len(fills) != 1 || fills[0].Radii[0] < 3.5 || len(plainFills) != 1 {
		t.Fatalf("background %+v", fills)
	}
	if h, ph := fills[0].Rect.H, plainFills[0].Rect.H; h < ph+3 {
		t.Errorf("the padded background %v high, the line's %v", h, ph)
	}
	started, _, _ := width("site", style.Padding(0, 0, 0, 16))
	bare, _, _ := width("site", style.Attr{})
	if started < bare+15 || started > bare+17 {
		t.Fatalf("padding at the start: %v wide, %v without", started, bare)
	}
}

// TestSpanBaselineShift raises a superscript above its line's baseline,
// and the line makes room for it.
func TestSpanBaselineShift(t *testing.T) {
	var el Element
	tt := NewTester(func() {
		el = RichText(func() {
			Text("x")
			Text("2").Style(style.FontSize(9), style.BaselineShift(6))
		})
	}, 200, 60)
	_ = tt
	tn := tt.e.ext[el.id].widget.(*textNode)
	lay, _, _ := tn.layout()
	gs := lay.Lines[0].Glyphs
	if len(gs) != 2 || gs[1].Y > gs[0].Y-5 {
		t.Fatalf("glyphs at %v and %v", gs[0].Y, gs[1].Y)
	}
	var flat Element
	NewTester(func() { flat = Spans([]Span{{Text: "x"}, {Text: "2", Style: style.FontSize(9)}}) }, 200, 60)
	if el.Bounds().H <= flat.Bounds().H {
		t.Errorf("shifted %v high, flat %v", el.Bounds().H, flat.Bounds().H)
	}
}

// TestInlineObjectElement lays out an element that draws itself between
// words: it takes its width in the line, stands on the baseline, reaching
// below it by its BaselineShift, and lines break around it.
func TestInlineObjectElement(t *testing.T) {
	var drawn []Rect
	var el, plain Element
	tt := NewTester(func() {
		Column().Style(style.Align(style.Start)).Children(func() {
			plain = Text("ab")
			el = RichText(func() {
				Text("a")
				Box().Label("obj").Style(style.Width(40), style.Height(54), style.BaselineShift(-4)).Draw(func(p *Painter, r Rect) {
					drawn = append(drawn, r)
					p.Fill(r, style.RGB(0, 200, 0), 0)
				})
				Text("b")
			})
		})
	}, 300, 200)
	pw, w := laidWidth(tt, plain), laidWidth(tt, el)
	if w < pw+39 || w > pw+41 || el.Bounds().H < 54 {
		t.Errorf("%v×%v, want %v and the element's 40 wide, 54 high", w, el.Bounds().H, pw)
	}
	tn := tt.e.textNode(el.id)
	lay, _, top := tn.layout()
	obj, b := box(t, tt, "obj"), el.Bounds()
	if base := b.Y + top + lay.Lines[0].Baseline; obj.Y+obj.H < base+3.5 || obj.Y+obj.H > base+4.5 {
		t.Errorf("the element's bottom at %v, 4 below the baseline at %v", obj.Y+obj.H, base)
	}
	if len(drawn) != 1 || drawn[0].W != 40 {
		t.Errorf("drew %+v", drawn)
	}
	// Narrow, the line breaks around it rather than overflowing.
	var narrow Element
	NewTester(func() {
		narrow = RichText(func() {
			Text("words words ")
			Box().Style(style.Width(60), style.Height(20))
			Text(" more")
		}).Style(style.Width(90))
	}, 300, 200)
	if h := narrow.Bounds().H; h < 2*20 {
		t.Errorf("narrow height %v: no line broke at the element", h)
	}
}

// TestSelectionShowsOverSpanBackground paints the selection over a run's
// background, under its glyphs.
func TestSelectionShowsOverSpanBackground(t *testing.T) {
	yellow := style.RGB(255, 230, 0)
	tt := NewTester(func() {
		Spans([]Span{{Text: "marked", Style: style.Background(yellow)}}).Selectable().Label("text")
	}, 200, 60)
	tt.Click("text")
	tt.Key(Cmd, KeyA)
	bg, sel := -1, -1
	selection := sceneColor(tt.e.theme.Resolve(style.Palette.Selection))
	for i, op := range tt.scene().Ops {
		switch {
		case op.Kind == scene.OpFill && op.Color == sceneColor(yellow):
			bg = i
		case op.Kind == scene.OpFill && op.Color == selection:
			sel = i
		}
	}
	if bg < 0 || sel < bg {
		t.Fatalf("background at %d, selection at %d", bg, sel)
	}
}

// selectionPixels counts the pixels of box in the color c.
func selectionPixels(tt *Tester, c style.Color, box Rect) int {
	img, n := tt.Image(), 0
	for y := int(box.Y); y < int(box.Y+box.H); y++ {
		for x := int(box.X); x < int(box.X+box.W); x++ {
			if p := img.RGBAAt(x, y); p.R == c.R && p.G == c.G && p.B == c.B {
				n++
			}
		}
	}
	return n
}

// A text moved by its Pose from outside the window's layout into view
// paints its run's background with it, takes the press that selects it
// where it shows, and paints its selection over the background.
func TestTransformedSelectionShowsOverSpanBackground(t *testing.T) {
	highlight, background := style.RGB(255, 200, 0), style.RGB(80, 80, 80)
	var paragraph Element
	tt := NewTester(func() {
		Column().Selectable().Style(style.Width(200), style.Height(100), style.SelectionColor(highlight)).Children(func() {
			paragraph = Spans([]Span{{Text: "test.go", Style: style.Background(background)}}).
				Style(style.Position(style.Absolute), style.Top(120), style.Y(-110))
		})
	}, 200, 100)
	box := paragraph.Bounds() // where its Pose shows it
	if box.Y > 20 {
		t.Fatalf("the text is at %v, not where its Pose moves it", box)
	}
	if selectionPixels(tt, background, box) == 0 {
		t.Fatal("the background outside the layout's view did not move with the text")
	}
	tt.ClickAt(Point{box.X + 2, box.Y + box.H/2})
	tt.Key(Cmd, KeyA)
	if selectionPixels(tt, highlight, box) == 0 {
		t.Fatal("the run's background covers the moved selection")
	}
}

// TestSpanLinesPaintInRunOrder draws the fancy lines of runs run after
// run, whichever way the line runs: where the lines of runs side by side
// overlap, the later run's shows, in right-to-left text as in
// left-to-right, and plain lines keep their place among them.
func TestSpanLinesPaintInRunOrder(t *testing.T) {
	red, blue, green := style.RGB(255, 0, 0), style.RGB(0, 0, 255), style.RGB(0, 160, 0)
	for _, words := range [][3]string{{"one ", "two ", "three"}, {"שלום ", "עולם ", "אבג"}} {
		tt := NewTester(func() {
			Spans([]Span{
				{Text: words[0], Style: style.Of(style.WavyUnderline(true), style.DecorationColor(red))},
				{Text: words[1], Style: style.Of(style.Underline(true), style.DecorationColor(green))},
				{Text: words[2], Style: style.Of(style.DottedUnderline(true), style.DecorationColor(blue))},
			}).Style(style.FontSize(20))
		}, 300, 60)
		last := map[style.Color]int{}
		first := map[style.Color]int{}
		for i, op := range tt.scene().Ops {
			for _, c := range []style.Color{red, green, blue} {
				if op.Kind == scene.OpFill && op.Color == sceneColor(c) {
					if _, ok := first[c]; !ok {
						first[c] = i
					}
					last[c] = i
				}
			}
		}
		if len(first) != 3 {
			t.Fatalf("%s: lines in %d colors, want 3", words[0], len(first))
		}
		if last[red] > first[green] || last[green] > first[blue] {
			t.Errorf("%s: red %d..%d, green %d..%d, blue %d..%d: not in run order", words[0], first[red], last[red], first[green], last[green], first[blue], last[blue])
		}
	}
}
