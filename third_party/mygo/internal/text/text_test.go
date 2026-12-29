package text

import (
	"image"
	"maps"
	"math"
	"runtime"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
	"unicode"
	"unicode/utf16"
	"weak"

	"github.com/egoist/mygo/internal/scene"
	"github.com/egoist/mygo/internal/wait"
	"golang.org/x/image/font/gofont/gobold"
	"golang.org/x/image/font/gofont/goitalic"
	"golang.org/x/image/font/gofont/gomedium"
	"golang.org/x/image/font/gofont/gomediumitalic"
	"golang.org/x/image/font/gofont/gomono"
	"golang.org/x/image/font/gofont/goregular"
	"golang.org/x/image/font/gofont/gosmallcaps"
)

func TestLayoutWraps(t *testing.T) {
	s := Shared()
	start := time.Now()
	s.Preload()
	t.Logf("system fonts loaded in %v", time.Since(start))

	one := s.Layout(Params{Text: "Hello, world", Style: Style{Size: 16}})
	if len(one.Lines) != 1 || one.Width <= 50 || one.Height <= 16 {
		t.Fatalf("single line: %d lines, %vx%v", len(one.Lines), one.Width, one.Height)
	}
	long := strings.Repeat("The quick brown fox jumps over the lazy dog. ", 6)
	wrapped := s.Layout(Params{Text: long, Style: Style{Size: 16}, Width: 200})
	if len(wrapped.Lines) < 4 {
		t.Fatalf("wrapped to %d lines", len(wrapped.Lines))
	}
	for i, line := range wrapped.Lines {
		if line.Width > 200.5 {
			t.Errorf("line %d is %v wide", i, line.Width)
		}
		if i > 0 && line.Start != wrapped.Lines[i-1].End {
			t.Errorf("line %d starts at %d, the previous ended at %d", i, line.Start, wrapped.Lines[i-1].End)
		}
	}
	if last := wrapped.Lines[len(wrapped.Lines)-1]; last.End != len(wrapped.Runes) {
		t.Errorf("last line ends at %d of %d", last.End, len(wrapped.Runes))
	}
}

func TestLayoutNewlinesAndEmpty(t *testing.T) {
	s := Shared()
	l := s.Layout(Params{Text: "a\n\nb", Style: Style{Size: 14}})
	if len(l.Lines) != 3 {
		t.Fatalf("%d lines", len(l.Lines))
	}
	if l.Lines[1].Start != 2 || l.Lines[1].End != 2 || l.Lines[2].Start != 3 {
		t.Errorf("lines %+v %+v", l.Lines[1], l.Lines[2])
	}
	empty := s.Layout(Params{Style: Style{Size: 14}})
	if len(empty.Lines) != 1 || empty.Height <= 0 {
		t.Errorf("empty text: %d lines, height %v", len(empty.Lines), empty.Height)
	}
}

// TestLayoutTrailingLineSeparator verifies that a paragraph ending with
// U+2028 lays out a trailing empty line matching trailing newline semantics,
// with caret placement and hit-testing on that line.
func TestLayoutTrailingLineSeparator(t *testing.T) {
	s := Shared()
	l := s.Layout(Params{Text: "alpha\u2028", Style: Style{Size: 14}})
	if len(l.Lines) != 2 {
		t.Fatalf("%d lines, want 2", len(l.Lines))
	}
	last := l.Lines[1]
	if last.Start != len(l.Runes) || last.End != len(l.Runes) {
		t.Errorf("empty line is %d:%d, want %d:%d", last.Start, last.End, len(l.Runes), len(l.Runes))
	}
	if last.Height <= 0 || last.Y < l.Lines[0].Height {
		t.Errorf("empty line at y=%v height=%v", last.Y, last.Height)
	}
	if want := l.Lines[0].Height + last.Height; math.Abs(float64(l.Height-want)) > 0.5 {
		t.Errorf("height %v, want %v", l.Height, want)
	}
	x, y, h := l.Caret(len(l.Runes))
	if y != last.Y || h != last.Height {
		t.Errorf("caret after the break at y=%v h=%v, want y=%v h=%v", y, h, last.Y, last.Height)
	}
	if got := l.IndexAt(x, last.Y+last.Height/2); got != len(l.Runes) {
		t.Errorf("IndexAt on the empty line = %d, want %d", got, len(l.Runes))
	}
	// Wrapping reports the empty line itself: it is not added twice.
	wide := s.Layout(Params{Text: "alpha\u2028", Style: Style{Size: 14}, Width: 1000})
	if len(wide.Lines) != 2 || wide.Lines[1].Start != 6 || wide.Lines[1].End != 6 {
		t.Errorf("trailing break with wrapping lines %+v", wide.Lines)
	}
	// A break inside the paragraph keeps two lines of text and adds none.
	inner := s.Layout(Params{Text: "alpha\u2028beta", Style: Style{Size: 14}, Width: 1000})
	if len(inner.Lines) != 2 || inner.Lines[1].Start != 6 || inner.Lines[1].End != 10 {
		t.Errorf("inner break lines %+v", inner.Lines)
	}
}

// TestLayoutTrailingLineSeparatorMaxLines verifies that MaxLines truncation
// accounts for the trailing empty line after U+2028 just like a trailing \n.
func TestLayoutTrailingLineSeparatorMaxLines(t *testing.T) {
	s := Shared()
	style := Style{Size: 14}
	cases := []struct {
		name      string
		text      string
		newline   string
		maxLines  int
		wantLines int
		wantTrunc bool
	}{
		{
			name:      "u2028_before_newline_max_2",
			text:      "alpha\u2028\nbeta",
			newline:   "alpha\n\nbeta",
			maxLines:  2,
			wantLines: 2,
			wantTrunc: true,
		},
		{
			name:      "trailing_u2028_max_1",
			text:      "alpha\u2028",
			newline:   "alpha\n",
			maxLines:  1,
			wantLines: 1,
			wantTrunc: true,
		},
		{
			name:      "trailing_u2028_max_2",
			text:      "alpha\u2028",
			newline:   "alpha\n",
			maxLines:  2,
			wantLines: 2,
			wantTrunc: false,
		},
	}
	for _, tc := range cases {
		for _, width := range []float32{0, 1000} {
			got := s.Layout(Params{Text: tc.text, Style: style, Width: width, MaxLines: tc.maxLines})
			if len(got.Lines) != tc.wantLines || got.Truncated != tc.wantTrunc {
				t.Errorf("%s (width=%v): got %d lines, truncated=%v; want %d lines, truncated=%v",
					tc.name, width, len(got.Lines), got.Truncated, tc.wantLines, tc.wantTrunc)
			}
			nl := s.Layout(Params{Text: tc.newline, Style: style, Width: width, MaxLines: tc.maxLines})
			if len(got.Lines) != len(nl.Lines) || got.Truncated != nl.Truncated {
				t.Errorf("%s (width=%v): got (%d lines, truncated=%v) != newline (%d lines, truncated=%v)",
					tc.name, width, len(got.Lines), got.Truncated, len(nl.Lines), nl.Truncated)
			}
		}
	}
}

func TestCarets(t *testing.T) {
	s := Shared()
	l := s.Layout(Params{Text: "office files", Style: Style{Size: 20}})
	prev := float32(-1)
	for i := 0; i <= len(l.Runes); i++ {
		x, _, h := l.Caret(i)
		if x < prev || h <= 0 {
			t.Fatalf("caret %d at %v after %v (height %v)", i, x, prev, h)
		}
		prev = x
		if got := l.IndexAt(x+0.1, 5); got != i {
			t.Errorf("IndexAt(caret %d) = %d", i, got)
		}
	}
	if rects := l.Selection(0, 6); len(rects) != 1 || rects[0].W <= 0 {
		t.Errorf("selection %+v", rects)
	}
}

func TestTruncation(t *testing.T) {
	s := Shared()
	l := s.Layout(Params{Text: strings.Repeat("word ", 50), Style: Style{Size: 14}, Width: 120, MaxLines: 2})
	if len(l.Lines) != 2 || !l.Truncated {
		t.Fatalf("%d lines, truncated %v", len(l.Lines), l.Truncated)
	}
}

// TestFitsItsWidth lays a line out again at the width it measured, as an
// element sized to its text gives it, and at a rounding under it, as summing
// the same advances in another order comes out: the line fits, uncut.
func TestFitsItsWidth(t *testing.T) {
	s := Shared()
	for _, text := range []string{"停止翻译", "Stop translating", "翻訳を開始"} {
		style := Style{Size: 16, Weight: 700}
		w := s.Layout(Params{Text: text, Style: style}).Width
		for _, at := range []float32{w, w * (1 - 1e-6)} {
			if l := s.Layout(Params{Text: text, Style: style, Width: at, MaxLines: 1}); l.Truncated || len(l.Lines) != 1 {
				t.Errorf("%q at %v of its %v: %d lines, truncated %v", text, at, w, len(l.Lines), l.Truncated)
			}
		}
	}
}

func TestGlyphRaster(t *testing.T) {
	s := Shared()
	l := s.Layout(Params{Text: "Ag", Style: Style{Size: 32}})
	n := 0
	for _, g := range l.Lines[0].Glyphs {
		img := s.Glyph(g.Font, g.ID, 1, 0, 0, false, true)
		if !img.OK || img.W == 0 || img.H == 0 || img.Top >= 0 {
			t.Fatalf("glyph %v: %+v", g.ID, img)
		}
		var ink int
		for y := 0; y < int(img.H); y++ {
			for x := 0; x < int(img.W); x++ {
				if s.MaskAtlas.Pix[(int(img.Y)+y)*s.MaskAtlas.W+int(img.X)+x] > 128 {
					ink++
				}
			}
		}
		if ink < 20 {
			t.Errorf("glyph %v has %d inked pixels", g.ID, ink)
		}
		n++
	}
	if n != 2 {
		t.Errorf("%d glyphs", n)
	}
}

// TestShadeOf checks shades against the steps of Core Text's smoothing,
// measured on macOS 27.
func TestShadeOf(t *testing.T) {
	for _, c := range []struct {
		r, g, b uint8
		want    Shade
	}{
		{0, 0, 0, 0}, {0x4d, 0x4d, 0x4d, 0}, {0, 0, 255, 0},
		{0x73, 0x73, 0x73, 1}, {0x99, 0x99, 0x99, 1}, {255, 0, 0, 1}, {0x25, 0x63, 0xeb, 1},
		{0xb3, 0xb3, 0xb3, 2},
		{0xd9, 0xd9, 0xd9, 3}, {0, 255, 0, 3}, {255, 255, 255, 3},
	} {
		if got := ShadeOf(c.r, c.g, c.b); got != c.want {
			t.Errorf("ShadeOf(%#x, %#x, %#x) = %d, want %d", c.r, c.g, c.b, got, c.want)
		}
	}
}

// TestGlyphShades rasterizes lighter text bolder where the engine does, as
// AppKit draws it, and color glyphs once.
func TestGlyphShades(t *testing.T) {
	s := newSystem()
	l := s.Layout(Params{Text: "O", Style: Style{Size: 13}})
	g := l.Lines[0].Glyphs[0]
	if !g.Font.shaded {
		t.Skip("the engine draws glyphs the same in any color")
	}
	var ink [Shades]int
	for shade := range Shade(Shades) {
		img := s.Glyph(g.Font, g.ID, 2, 0, shade, false, true)
		for y := range int(img.H) {
			for x := range int(img.W) {
				ink[shade] += int(s.MaskAtlas.Pix[(int(img.Y)+y)*s.MaskAtlas.W+int(img.X)+x])
			}
		}
	}
	if ink[Shades-1] == ink[0] {
		t.Skip("font smoothing is off")
	}
	for i := 1; i < Shades; i++ {
		// Browsers' canvases embolden in fewer steps than Core Text.
		if ink[i] < ink[i-1] || ink[i] == ink[i-1] && runtime.GOOS != "js" {
			t.Errorf("ink of the shades %v", ink)
		}
	}
	l = s.Layout(Params{Text: "🎉", Style: Style{Size: 32}})
	if g := l.Lines[0].Glyphs[0]; g.Font.shaded {
		t.Errorf("the emoji font is shaded")
	}
}

// TestThick rasterizes Thick text as bold as the lightest shade where the
// engine thickens glyphs (Core Graphics' smoothing has four strengths),
// whether or not the user smooths fonts, and as other text elsewhere.
func TestThick(t *testing.T) {
	s := newSystem()
	l := s.Layout(Params{Text: "O", Style: Style{Size: 13}})
	g := l.Lines[0].Glyphs[0]
	ink := func(f *Font, shade Shade) (n int) {
		img := s.Glyph(f, g.ID, 2, 0, shade, false, true)
		for y := range int(img.H) {
			for x := range int(img.W) {
				n += int(s.MaskAtlas.Pix[(int(img.Y)+y)*s.MaskAtlas.W+int(img.X)+x])
			}
		}
		return n
	}
	dark, light, thick := ink(g.Font, 0), ink(g.Font, Shades-1), ink(g.Font, Thick)
	if !g.Font.thickens {
		if thick != dark {
			t.Errorf("thick text has ink %d, other text %d", thick, dark)
		}
		return
	}
	if thick < light || thick <= dark {
		t.Errorf("thick text has ink %d, the lightest shade %d, the darkest %d", thick, light, dark)
	}
	// Without smoothing, as when the user turns it off.
	unsmoothed := *g.Font
	unsmoothed.shaded = false
	if plain, thick := ink(&unsmoothed, Shades-1), ink(&unsmoothed, Thick); thick <= plain {
		t.Errorf("thick text has ink %d unsmoothed, other text %d", thick, plain)
	}
}

// TestFlat rasterizes Flat text unsmoothed, thinner than the darkest shade
// where the engine smooths fonts, and as other text elsewhere.
func TestFlat(t *testing.T) {
	s := newSystem()
	l := s.Layout(Params{Text: "O", Style: Style{Size: 13}})
	g := l.Lines[0].Glyphs[0]
	ink := func(f *Font, shade Shade) (n int) {
		img := s.Glyph(f, g.ID, 2, 0, shade, false, true)
		for y := range int(img.H) {
			for x := range int(img.W) {
				n += int(s.MaskAtlas.Pix[(int(img.Y)+y)*s.MaskAtlas.W+int(img.X)+x])
			}
		}
		return n
	}
	dark, flat := ink(g.Font, 0), ink(g.Font, Flat)
	unsmoothed := *g.Font
	unsmoothed.shaded = false
	if plain := ink(&unsmoothed, 0); flat != plain {
		t.Errorf("flat text has ink %d, unsmoothed text %d", flat, plain)
	}
	// Browsers' canvases smooth text as they do, and draw Flat text as the
	// darkest shade.
	if g.Font.shaded && flat >= dark && runtime.GOOS != "js" {
		t.Errorf("flat text has ink %d, the darkest shade %d", flat, dark)
	}
}

// square draws a w×w mask filled with v.
func square(w int, v byte, calls *int) func() (int, int, []byte) {
	return func() (int, int, []byte) {
		*calls++
		pix := make([]byte, w*w)
		for i := range pix {
			pix[i] = v
		}
		return w, w, pix
	}
}

// TestMaskDrawUsesSystem: a mask's draw may shape and rasterize text with
// the system itself, as an SVG with <text> masked for an icon does, so
// Mask runs it without holding the system's mutex.
func TestMaskDrawUsesSystem(t *testing.T) {
	s := newSystem()
	s.BeginFrame()
	g := s.Mask(1, func() (int, int, []byte) {
		l := s.Shape(Params{Text: "Ag", Style: Style{Size: 14}})
		for _, gl := range l.Lines[0].Glyphs {
			s.GlyphBitmap(gl.Font, gl.ID, 1, 0, 0)
		}
		return 4, 4, make([]byte, 16)
	})
	s.EndFrame()
	if !g.OK {
		t.Fatalf("mask %+v", g)
	}
}

func (s *System) maskPixel(g GlyphImage) byte {
	return s.MaskAtlas.Pix[int(g.Y)*s.MaskAtlas.W+int(g.X)]
}

func TestMaskLastsOnceDrawnAgain(t *testing.T) {
	s := newSystem()
	width := s.MaskAtlas.W
	var calls int
	s.BeginFrame()
	first := s.Mask(1, square(8, 7, &calls))
	again := s.Mask(1, square(8, 7, &calls))
	s.EndFrame()
	if !first.OK || again != first || calls != 1 {
		t.Fatalf("first frame: %+v %+v, %d draws", first, again, calls)
	}
	if int(first.Y) < s.MaskAtlas.H/2 {
		t.Errorf("a new mask went to row %d, not to the transient rows", first.Y)
	}
	s.BeginFrame()
	second := s.Mask(1, square(8, 7, &calls))
	s.EndFrame()
	if !second.OK || calls != 2 || second.Y != 0 || s.maskPixel(second) != 7 {
		t.Fatalf("second frame: %+v, %d draws", second, calls)
	}
	s.BeginFrame()
	third := s.Mask(1, square(8, 7, &calls))
	s.EndFrame()
	if third != second || calls != 2 {
		t.Errorf("third frame: %+v, %d draws", third, calls)
	}
	// Masks drawn by one frame each, as in an animation, take the same
	// transient rows again and again.
	var y uint16
	for i := range 100 {
		s.BeginFrame()
		g := s.Mask(uint64(100+i), square(30, 9, &calls))
		s.EndFrame()
		if i == 0 {
			y = g.Y
		}
		if !g.OK || s.maskPixel(g) != 9 || g.Y != y || int(y) < s.MaskAtlas.H/2 {
			t.Fatalf("frame %d: %+v", i, g)
		}
	}
	if s.MaskAtlas.W != width {
		t.Errorf("the atlas grew to %d", s.MaskAtlas.W)
	}
}

func TestMakeRoom(t *testing.T) {
	s := newSystem()
	// Room for several old masks, so the test exercises eviction and
	// repacking rather than the small atlas's first growth.
	s.MaskAtlas = scene.NewAtlas(1, 1024, 1024)
	var calls int
	// Fill the lasting rows with masks of earlier frames.
	var old []uint64
	for i := 0; ; i++ {
		key := uint64(i + 1)
		for range 2 { // the second frame makes it last
			s.BeginFrame()
			s.Mask(key, square(200, byte(i+1), &calls))
			s.EndFrame()
		}
		if s.Full() {
			break
		}
		old = append(old, key)
	}
	// A frame drawing one old mask and new ones runs out of room...
	s.BeginFrame()
	kept := s.Mask(old[2], square(200, 3, &calls))
	var left int
	for i := range 3 {
		key := uint64(1000 + i)
		s.recent[key] = s.frame - 1 // drawn by the previous frame: lasting
		if !s.Mask(key, square(300, 50, &calls)).OK {
			left++
		}
	}
	if !s.Full() || left == 0 {
		t.Fatalf("full %v, %d left out", s.Full(), left)
	}
	// ...and has it when painted again.
	s.MakeRoom()
	if s.Full() {
		t.Fatal("still full")
	}
	if g := s.Mask(old[2], square(200, 3, &calls)); g == kept || s.maskPixel(g) != 3 {
		t.Errorf("the kept mask is at %d,%d with %d", g.X, g.Y, s.maskPixel(g))
	}
	for i := range 3 {
		if g := s.Mask(uint64(1000+i), square(300, 50, &calls)); !g.OK || s.maskPixel(g) != 50 {
			t.Errorf("mask %d: %+v", i, g)
		}
	}
	if s.Full() {
		t.Error("full again")
	}
	if _, ok := s.masks[old[0]]; ok {
		t.Error("kept a mask the frame did not draw")
	}
	s.EndFrame()
}

// Masks a frame drew and let go of (Unkeep) are not kept as it makes room,
// unless it draws them again before.
func TestUnkeep(t *testing.T) {
	s := newSystem()
	s.MaskAtlas = scene.NewAtlas(1, 1024, 1024)
	var calls int
	for range 2 { // the second frame makes them last
		s.BeginFrame()
		for key := range uint64(3) {
			s.Mask(key+1, square(200, byte(key+1), &calls))
		}
		s.EndFrame()
	}
	s.BeginFrame()
	for key := range uint64(3) {
		s.Mask(key+1, square(200, byte(key+1), &calls))
	}
	s.Unkeep([]uint64{1, 2, 9})
	s.Mask(2, square(200, 2, &calls))
	s.leftOut(false, 900, 900)
	s.MakeRoom()
	for key, want := range map[uint64]bool{1: false, 2: true, 3: true} {
		if _, ok := s.masks[key]; ok != want {
			t.Errorf("mask %d kept: %v", key, ok)
		}
	}
	s.EndFrame()
}

// squareEngine draws every glyph as a square of 20 pixels, of coverage or
// in color, and counts them.
type squareEngine struct {
	stubEngine
	color bool
	drawn int
}

func (e *squareEngine) glyph(*Font, uint32, float32, float32, Shade, bool) bitmap {
	e.drawn++
	if e.color {
		return bitmap{w: 20, h: 20, pix: make([]byte, 4*20*20), color: true}
	}
	return bitmap{w: 20, h: 20, pix: make([]byte, 20*20)}
}

// paintPage paints a frame of glyphs first to first+n-1 of f, again once
// room is made, as windows paint.
func paintPage(s *System, f *Font, first, n uint32) {
	s.BeginFrame()
	for range 3 {
		for id := first; id < first+n; id++ {
			s.Glyph(f, id, 1, 0, 0, false, true)
		}
		if !s.Full() {
			break
		}
		s.MakeRoom()
	}
	s.EndFrame()
}

// A page shown again soon after another filled the atlas, as text scrolled
// back to, draws its glyphs without rasterizing them again; glyphs no frame
// drew for keptGlyphFrames go as the atlas makes room.
func TestMakeRoomKeepsRecentGlyphs(t *testing.T) {
	s := newSystem()
	e := &squareEngine{}
	s.eng = e
	f := e.font(Style{})
	page := func(first uint32) { paintPage(s, f, first, 100) } // more than half the first atlas
	page(0)
	page(100)
	drawn := e.drawn
	page(0)
	if n := e.drawn - drawn; n != 0 {
		t.Fatalf("the first page shown again rasterized %d glyphs", n)
	}
	for range keptGlyphFrames {
		page(100)
	}
	s.BeginFrame()
	s.Glyph(f, 100, 1, 0, 0, false, true)
	s.leftOut(false, 20, 20)
	s.MakeRoom()
	s.EndFrame()
	for k := range s.glyphs {
		if k.id < 100 {
			t.Fatalf("glyph %d, last drawn %d frames ago, is kept", k.id, keptGlyphFrames+1)
		}
	}
	if len(s.glyphs) != 100 {
		t.Errorf("%d glyphs kept, not the second page's 100", len(s.glyphs))
	}
}

// Recent glyphs stay only while the atlas that holds them takes at most
// keptAtlasBytes: color ones, four bytes a pixel, grow no atlas past 1024
// pixels a side to stay; the frame's glyphs alone stay then.
func TestMakeRoomKeepsRecentGlyphsWithinBudget(t *testing.T) {
	s := newSystem()
	e := &squareEngine{color: true}
	s.eng = e
	f := e.font(Style{})
	// 1100 squares, 441 pixels each with their gaps: two pages would keep
	// an atlas of 2048×2048, 16 MB, half full.
	paintPage(s, f, 0, 1100)
	paintPage(s, f, 2000, 1100)
	drawn := e.drawn
	paintPage(s, f, 0, 1100)
	if n := e.drawn - drawn; n < 1100 {
		t.Errorf("the first page shown again rasterized %d glyphs, not all its 1100: two pages' don't fit the budget", n)
	}
	if a := s.ColorAtlas; a.W*a.H*a.BPP > keptAtlasBytes {
		t.Errorf("the color atlas grew to %d×%d to keep recent glyphs", a.W, a.H)
	}
}

func TestTrimAtlasesKeepsRecentGlyphs(t *testing.T) {
	s := newSystem()
	e := &squareEngine{color: true}
	s.eng = e
	f := e.font(Style{})
	// More than half a 1024×1024 atlas, the limit for shrinking it.
	paintPage(s, f, 0, 1300)
	a := s.ColorAtlas
	gen := a.Generation()
	s.TrimAtlases()
	if a.W != 2048 || a.Generation() != gen {
		t.Fatalf("trimmed an atlas still in use to %d×%d", a.W, a.H)
	}
	// Mark the last pixel of the glyph that will move to the first shelf.
	lastPixel := func() []byte {
		g := s.Glyph(f, 1299, 1, 0, 0, false, true)
		i := ((int(g.Y+g.H)-1)*a.W + int(g.X+g.W) - 1) * a.BPP
		return a.Pix[i : i+4]
	}
	want := []byte{1, 2, 3, 4}
	copy(lastPixel(), want)
	for range keptGlyphFrames {
		paintPage(s, f, 1299, 1)
	}
	s.TrimAtlases()
	if a.W != 1024 || a.H != 1024 || cap(a.Pix) != keptAtlasBytes || len(s.glyphs) != 1 {
		t.Fatalf("idle: %d×%d, %d bytes, %d glyphs", a.W, a.H, cap(a.Pix), len(s.glyphs))
	}
	gen = a.Generation()
	s.TrimAtlases()
	if a.Generation() != gen {
		t.Error("the atlas at the budget was repacked again")
	}
	drawn := e.drawn
	paintPage(s, f, 1299, 1)
	if got := lastPixel(); !slices.Equal(got, want) {
		t.Errorf("moved color glyph ends in %v, want %v", got, want)
	}
	if e.drawn != drawn {
		t.Error("rasterized the recent glyph again")
	}
	paintPage(s, f, 1298, 1)
	if e.drawn != drawn+1 {
		t.Error("an evicted glyph was still cached")
	}
}

// A thin run takes little area but must still fit with its padding.
func TestTrimAtlasWideRun(t *testing.T) {
	s := newSystem()
	a := scene.NewAtlas(4, 4096, 4096)
	s.ColorAtlas = a
	x, y, _ := a.Alloc(1024, 1)
	a.Put(x, y, 1024, 1, make([]byte, 4096), 4096)
	s.runs[runKey{}] = &atlasEntry{
		OK: true, Subpixel: true, X: uint16(x), Y: uint16(y), W: 1024, H: 1,
	}
	s.EndFrame()
	s.TrimAtlases()
	if a.W != 2048 || a.H != 2048 || len(s.runs) != 1 {
		t.Fatalf("trimmed to %d×%d with %d runs", a.W, a.H, len(s.runs))
	}
	gen := a.Generation()
	s.TrimAtlases()
	if a.Generation() != gen || len(s.runs) != 1 {
		t.Error("failed shrink changed the atlas or its cache")
	}
}

func TestTrimAtlasesKeepsLastingMasks(t *testing.T) {
	s := newSystem()
	s.MaskAtlas = scene.NewAtlas(1, 4096, 4096)
	var calls int
	for range 2 {
		s.BeginFrame()
		s.Mask(1, square(50, 1, &calls))
		s.Mask(2, square(10, 2, &calls))
		s.EndFrame()
	}
	s.BeginFrame()
	s.Mask(2, square(10, 2, &calls))
	s.Mask(3, square(10, 3, &calls))
	s.EndFrame()
	s.TrimAtlases()
	if len(s.transient) != 0 || len(s.masks) != 1 {
		t.Fatalf("idle: %d transient masks, %d lasting", len(s.transient), len(s.masks))
	}
	s.BeginFrame()
	calls = 0
	if g := s.Mask(2, square(10, 2, &calls)); calls != 0 || !g.OK || s.maskPixel(g) != 2 {
		t.Errorf("last frame's lasting mask: %+v, %d draws", g, calls)
	}
	s.EndFrame()
}

// What a frame draws many times counts once in the room it needs: an atlas
// that grew by every use of a glyph took 2048×2048 pixels, 16 MB of memory and
// as much of the GPU's, for 24 paragraphs that fill 3% of it.
func TestLeftOutCountsOnce(t *testing.T) {
	s := newSystem()
	s.BeginFrame()
	draws := 0
	draw := func(int) func() (int, int, []byte) {
		return func() (int, int, []byte) {
			draws++
			return 200, 200, make([]byte, 200*200)
		}
	}
	if !s.Mask(1, draw(1)).OK {
		t.Fatal("the first mask does not fit")
	}
	draws = 0
	for range 100 {
		if s.Mask(2, draw(2)).OK {
			t.Fatal("the second mask fit")
		}
	}
	if draws != 1 {
		t.Fatalf("a mask left out was drawn %d times", draws)
	}
	if want := 201 * 201; s.want[0] != want {
		t.Fatalf("the frame wants %d pixels, not %d", s.want[0], want)
	}
	s.MakeRoom()
	if s.MaskAtlas.W != 512 {
		t.Fatalf("the atlas grew to %d for two masks of 200", s.MaskAtlas.W)
	}
	if !s.Mask(2, draw(2)).OK {
		t.Fatal("the mask does not fit after making room")
	}
	s.EndFrame()

	// So does a glyph, in a frame after one that left it out too.
	s = newSystem()
	l := s.Layout(Params{Text: "Hi", Style: Style{Size: 40}})
	g := l.Lines[0].Glyphs[0]
	s.BeginFrame()
	s.MaskAtlas = scene.NewAtlas(1, 4, 4)
	s.MaskAtlas.Put(0, 0, 1, 1, []byte{1}, 1)
	if s.Glyph(g.Font, g.ID, 1, 0, 0, false, true).OK || !s.Full() {
		t.Skip("the glyph takes no room in the mask atlas")
	}
	want := s.want[0]
	for range 50 {
		s.Glyph(g.Font, g.ID, 1, 0, 0, false, true)
	}
	if s.want[0] != want {
		t.Fatalf("a glyph left out grew the room wanted from %d to %d", want, s.want[0])
	}
	s.MakeRoom()
	if !s.Glyph(g.Font, g.ID, 1, 0, 0, false, true).OK {
		t.Fatal("the glyph does not fit after making room")
	}
	s.EndFrame()
	s.BeginFrame()
	if len(s.outGlyphs) != 0 {
		t.Fatal("a new frame remembers what was left out")
	}
}

// Thin masks can need a much wider or taller atlas without taking much
// area: one MakeRoom must accommodate them, whatever the starting size.
func TestMakeRoomForLongMasks(t *testing.T) {
	for _, size := range []image.Point{{X: 2000, Y: 3}, {X: 3, Y: 2000}} {
		s := newSystem()
		s.BeginFrame()
		draw := func() (int, int, []byte) {
			pix := make([]byte, size.X*size.Y)
			for i := range pix {
				pix[i] = 123
			}
			return size.X, size.Y, pix
		}
		if s.Mask(1, draw).OK || !s.Full() {
			t.Fatal("the long mask fit the initial atlas")
		}
		s.MakeRoom()
		if g := s.Mask(1, draw); !g.OK || s.maskPixel(g) != 123 || s.Full() {
			t.Fatalf("mask %v still does not fit after making room: %+v", size, g)
		}
		s.EndFrame()
	}
}

// TestTryMaskAsksForNoRoom draws a mask too long for the initial atlas
// with TryMask, which a caller that draws it another way uses: it misses
// without leaving it out of the frame, which then needs no room made,
// and finds it once room was made for it otherwise.
func TestTryMaskAsksForNoRoom(t *testing.T) {
	s := newSystem()
	s.BeginFrame()
	draw := func() (int, int, []byte) {
		pix := make([]byte, 2000*3)
		for i := range pix {
			pix[i] = 123
		}
		return 2000, 3, pix
	}
	for range 2 {
		if s.TryMask(1, draw).OK || s.Full() {
			t.Fatal("the long mask fit the initial atlas, or asked for room")
		}
	}
	if s.Mask(1, draw).OK || !s.Full() {
		t.Fatal("Mask did not ask for room for the mask TryMask missed")
	}
	s.MakeRoom()
	if g := s.TryMask(1, draw); !g.OK || s.maskPixel(g) != 123 || s.Full() {
		t.Fatalf("the mask does not fit after making room: %+v", g)
	}
	s.EndFrame()
}

func TestMaskCanDeferRasterizationUntilRoom(t *testing.T) {
	for _, size := range []image.Point{{X: 256, Y: 3}, {X: 3, Y: 256}} {
		s := newSystem()
		s.BeginFrame()
		calls, rasterized := 0, 0
		draw := func() (int, int, []byte) {
			calls++
			if a := s.MaskAtlas; size.X >= a.W || size.Y >= a.H {
				return size.X, size.Y, nil
			}
			rasterized++
			pix := make([]byte, size.X*size.Y)
			pix[0] = 123
			return size.X, size.Y, pix
		}
		// The padding pixel makes even a 256-pixel mask need growth.
		for range 2 {
			if s.Mask(1, draw).OK || !s.MaskFull() {
				t.Fatal("the mask fit before its dimensions had room")
			}
		}
		if calls != 1 || rasterized != 0 {
			t.Fatalf("before growth: %d requests, %d rasterizations", calls, rasterized)
		}
		s.MakeRoom()
		if g := s.Mask(1, draw); !g.OK || s.maskPixel(g) != 123 || s.Full() || rasterized != 1 {
			t.Fatalf("after growth: mask %+v, rasterizations %d, full %v", g, rasterized, s.Full())
		}
		s.EndFrame()
	}
}

// Stale masks can fill a lasting shelf while an animation leaves a slot
// in a transient one. A repeated mask must still request recovery before
// using that slot, so it gets cached instead of rasterized every frame.
func TestRepeatedMaskReclaimsStaleLastingRoom(t *testing.T) {
	s := newSystem()
	ignored, calls := 0, 0
	for range 2 {
		s.BeginFrame()
		for key := uint64(1); key <= 2; key++ {
			if !s.Mask(key, square(127, byte(key), &ignored)).OK {
				t.Fatal("the masks did not fit while warming the lasting shelf")
			}
		}
		s.EndFrame()
	}
	draw := square(127, 123, &calls)
	s.BeginFrame()
	if !s.Mask(3, draw).OK {
		t.Fatal("the new mask did not fit in transient room")
	}
	s.EndFrame()
	s.BeginFrame()
	if !s.Mask(4, square(127, 4, &ignored)).OK {
		t.Fatal("the animation did not fit in transient room")
	}
	if s.Mask(3, draw).OK || !s.MaskFull() {
		t.Fatal("the repeated mask used transient room instead of requesting recovery")
	}
	s.MakeRoom()
	if !s.Mask(4, square(127, 4, &ignored)).OK {
		t.Fatal("the animation did not fit after recovery")
	}
	uses := s.TransientUses()
	if g := s.Mask(3, draw); !g.OK || s.maskPixel(g) != 123 || s.Full() || s.TransientUses() != uses {
		t.Fatalf("the repeated mask was not cached after recovery: %+v", g)
	}
	s.EndFrame()
	for range 3 {
		s.BeginFrame()
		before := calls
		if g := s.Mask(3, draw); !g.OK || s.maskPixel(g) != 123 || calls != before || s.TransientUses() != uses {
			t.Fatalf("the stable mask was rasterized again or remained transient: %+v", g)
		}
		s.EndFrame()
	}
}

func TestRepeatedMissingMaskUsesLastingRoom(t *testing.T) {
	s := newSystem()
	draw := func(w int) func() (int, int, []byte) {
		return func() (int, int, []byte) {
			pix := make([]byte, w*200)
			pix[0] = 123
			return w, 200, pix
		}
	}
	s.BeginFrame()
	s.Mask(1, draw(8))
	s.EndFrame()
	s.BeginFrame()
	s.Mask(1, draw(8)) // a lasting shelf with room beside this mask
	if s.Mask(2, draw(100)).OK || !s.MaskFull() {
		t.Fatal("the new mask fit in transient room below the lasting shelf")
	}
	s.EndFrame()
	s.BeginFrame()
	s.Mask(1, draw(8))
	if g := s.Mask(2, draw(100)); !g.OK || s.maskPixel(g) != 123 || s.Full() {
		t.Fatalf("the repeated request did not use spare lasting room: %+v", g)
	}
	if a := s.MaskAtlas; a.W != 256 || a.H != 256 {
		t.Fatalf("the atlas grew instead of sharing its lasting shelf: %dx%d", a.W, a.H)
	}
	s.EndFrame()
}

// A repeated miss prefers lasting storage, but cannot start a lasting
// shelf when transient shelves occupy every row. It must still use an
// empty slot after recovery and forget that bitmap at the next frame.
func TestRepeatedMissingMaskUsesTransientRoom(t *testing.T) {
	s := newSystem()
	// At the size limit, recovery must reuse the four slots rather than
	// grow room for another lasting shelf.
	s.MaskAtlas = scene.NewAtlas(1, scene.MaxAtlasSize, scene.MaxAtlasSize)
	const size = scene.MaxAtlasSize/2 - 1
	pix := make([]byte, size*size)
	calls := 0
	draw := func() (int, int, []byte) {
		calls++
		pix[0] = byte(calls)
		return size, size, pix
	}
	s.BeginFrame()
	for key := uint64(1); key <= 4; key++ {
		if !s.Mask(key, draw).OK {
			t.Fatal("the four transient masks did not fit")
		}
	}
	if s.Mask(5, draw).OK || !s.MaskFull() {
		t.Fatal("the fifth mask fit the full atlas")
	}
	s.EndFrame()
	s.BeginFrame()
	for key := uint64(6); key <= 8; key++ {
		if !s.Mask(key, draw).OK {
			t.Fatal("the new transient masks did not fit")
		}
	}
	if s.Mask(5, draw).OK || !s.MaskFull() {
		t.Fatal("the repeated request did not ask for recovery before falling back")
	}
	s.MakeRoom()
	for key := uint64(6); key <= 8; key++ {
		if !s.Mask(key, draw).OK {
			t.Fatal("the transient masks did not fit after recovery")
		}
	}
	if g := s.Mask(5, draw); !g.OK || s.maskPixel(g) != byte(calls) || s.Full() {
		t.Fatalf("the repeated request did not use spare transient room: %+v", g)
	}
	s.EndFrame()
	s.BeginFrame()
	before := calls
	if g := s.Mask(5, draw); !g.OK || calls != before+1 || s.maskPixel(g) != byte(calls) {
		t.Fatalf("the transient mask survived into the next frame: %+v, calls %d", g, calls-before)
	}
	s.EndFrame()
	s.BeginFrame()
	before = calls
	if g := s.Mask(5, draw); !g.OK || calls != before {
		t.Fatalf("the repeated mask was not cached once lasting room was free: %+v", g)
	}
	s.EndFrame()
}

// TestMakeRoomTrialPacksShelfWaste checks that MakeRoom sizes the atlas by
// trial-packing kept and left-out rectangles, not by pixel area alone:
//   - masks whose combined area is under half the atlas but whose shelves do
//     not fit grow in a single MakeRoom call;
//   - lasting entries plus a tall transient mask that exceed the atlas height
//     grow in a single MakeRoom call;
//   - stale recent glyphs are dropped when their shelves prevent fitting
//     within keptAtlasBytes;
//   - a ColorAtlas MakeRoom in the same frame preserves MaskAtlas transient
//     size tracking.
func TestMakeRoomTrialPacksShelfWaste(t *testing.T) {
	t.Run("wideShelvesUnderHalfArea", func(t *testing.T) {
		s := newSystem()
		s.MaskAtlas = scene.NewAtlas(1, 512, 512)
		sizes := []image.Point{{260, 170}, {260, 135}, {260, 105}, {260, 80}}
		draw := func(sz image.Point, v byte) func() (int, int, []byte) {
			return func() (int, int, []byte) {
				pix := make([]byte, sz.X*sz.Y)
				pix[0] = v
				return sz.X, sz.Y, pix
			}
		}
		s.BeginFrame()
		for i, sz := range sizes {
			s.Mask(uint64(i+1), draw(sz, byte(i+1)))
		}
		if !s.MaskFull() {
			t.Fatal("expected the 4 wide masks to exceed 512×512 shelves")
		}
		s.MakeRoom()
		if s.MaskAtlas.W != 1024 || s.MaskAtlas.H != 1024 {
			t.Fatalf("atlas = %dx%d, want 1024x1024 after one MakeRoom", s.MaskAtlas.W, s.MaskAtlas.H)
		}
		for i, sz := range sizes {
			if g := s.Mask(uint64(i+1), draw(sz, byte(i+1))); !g.OK || s.maskPixel(g) != byte(i+1) {
				t.Fatalf("mask %d (%v) failed after one MakeRoom: %+v", i, sz, g)
			}
		}
		if s.Full() {
			t.Fatal("still full after one MakeRoom")
		}
		s.EndFrame()
	})

	t.Run("lastingPlusTallTransient", func(t *testing.T) {
		s := newSystem()
		s.MaskAtlas = scene.NewAtlas(1, 512, 512)
		draw := func(w, h int, v byte) func() (int, int, []byte) {
			return func() (int, int, []byte) {
				pix := make([]byte, w*h)
				pix[0] = v
				return w, h, pix
			}
		}
		// Warm a lasting mask taking ~150 rows (small area, under half of 512×512).
		for range 2 {
			s.BeginFrame()
			if !s.Mask(1, draw(200, 140, 11)).OK {
				t.Fatal("lasting warm failed")
			}
			s.EndFrame()
		}
		s.BeginFrame()
		if !s.Mask(1, draw(200, 140, 11)).OK {
			t.Fatal("lasting hit failed")
		}
		// A 4×400 transient mask fits inside 512 alone, and total area is tiny,
		// but lasting bottom (153) + 401 > 512.
		if s.Mask(2, draw(4, 400, 22)).OK || !s.MaskFull() {
			t.Fatal("expected 4×400 transient mask to miss below lasting shelf")
		}
		s.MakeRoom()
		if s.MaskAtlas.W != 1024 || s.MaskAtlas.H != 1024 {
			t.Fatalf("atlas = %dx%d, want 1024x1024", s.MaskAtlas.W, s.MaskAtlas.H)
		}
		if g := s.Mask(2, draw(4, 400, 22)); !g.OK || s.maskPixel(g) != 22 || s.Full() {
			t.Fatalf("transient mask failed after one MakeRoom: %+v", g)
		}
		s.EndFrame()
	})

	t.Run("colorMakeRoomKeepsMaskTransientSizes", func(t *testing.T) {
		s := newSystem()
		s.MaskAtlas = scene.NewAtlas(1, 512, 512)
		s.ColorAtlas = scene.NewAtlas(4, 32, 32)
		draw := func(w, h int, v byte) func() (int, int, []byte) {
			return func() (int, int, []byte) {
				pix := make([]byte, w*h)
				pix[0] = v
				return w, h, pix
			}
		}
		s.BeginFrame()
		if !s.Mask(1, draw(260, 170, 1)).OK || !s.Mask(2, draw(260, 135, 2)).OK {
			t.Fatal("initial transient masks did not fit")
		}
		// Trigger ColorAtlas MakeRoom alone.
		s.leftOut(true, 16, 16)
		s.MakeRoom()
		if len(s.transientSizes) != 2 {
			t.Fatalf("ColorAtlas MakeRoom dropped MaskAtlas transientSizes: got %d, want 2", len(s.transientSizes))
		}
		// Now overflow MaskAtlas with two more 260-wide masks.
		s.Mask(3, draw(260, 105, 3))
		s.Mask(4, draw(260, 80, 4))
		if !s.MaskFull() {
			t.Fatal("expected MaskAtlas to fill")
		}
		s.MakeRoom()
		if s.MaskAtlas.W != 1024 || s.MaskAtlas.H != 1024 {
			t.Fatalf("MaskAtlas = %dx%d, want 1024x1024", s.MaskAtlas.W, s.MaskAtlas.H)
		}
		s.EndFrame()
	})

	t.Run("staleRecentShelvesDropBeforeBudgetGrowth", func(t *testing.T) {
		s := newSystem()
		// ColorAtlas budget is keptAtlasBytes (4 MB = 1024×1024 at 4 BPP).
		s.ColorAtlas = scene.NewAtlas(4, 1024, 1024)
		// Insert two recent (previous-frame) 520×340 color entries: small area
		// (~35% of 1024×1024), yet together with a current 520×340 miss they
		// exceed 1024 height (three shelves of ~384 > 1024, cannot share width).
		s.BeginFrame()
		for id := uint32(1); id <= 2; id++ {
			x, y, ok := s.ColorAtlas.Alloc(520, 340)
			if !ok {
				t.Fatalf("recent entry %d did not fit", id)
			}
			s.glyphs[glyphKey{id: id, subpixel: true}] = &atlasEntry{
				OK: true, Subpixel: true, X: uint16(x), Y: uint16(y), W: 520, H: 340,
				used: s.frame,
			}
		}
		s.EndFrame()
		s.BeginFrame()
		// New frame needs one 520×340 color glyph, which does not fit beside
		// the two stale entries in 1024×1024.
		s.leftOut(true, 520, 340)
		s.MakeRoom()
		if s.ColorAtlas.W != 1024 || s.ColorAtlas.H != 1024 {
			t.Fatalf("ColorAtlas grew to %dx%d past budget instead of evicting stale recent entries", s.ColorAtlas.W, s.ColorAtlas.H)
		}
		if len(s.glyphs) != 0 {
			t.Fatalf("kept %d stale entries whose shelves overflowed budget", len(s.glyphs))
		}
		s.EndFrame()
	})

	t.Run("forgetClearsTransientSizes", func(t *testing.T) {
		s := newSystem()
		draw := func(w, h int) func() (int, int, []byte) {
			return func() (int, int, []byte) {
				return w, h, make([]byte, w*h)
			}
		}
		s.BeginFrame()
		// Allocate a transient mask and record a left-out mask, then Forget.
		if !s.Mask(1, draw(200, 200)).OK {
			t.Fatal("initial transient mask failed")
		}
		s.Mask(2, draw(200, 200))
		s.Forget()
		if len(s.transientSizes) != 0 || len(s.wantLasting[0]) != 0 || len(s.wantTransient) != 0 {
			t.Fatalf("Forget left stale sizing slices: transient=%d lasting=%d wantTrans=%d",
				len(s.transientSizes), len(s.wantLasting[0]), len(s.wantTransient))
		}
		// Next frame only needs a single 200×200 mask after a miss: must not
		// grow beyond 256×256 because of pre-Forget transient entries.
		s.BeginFrame()
		s.leftOut(false, 10, 10)
		s.MakeRoom()
		if s.MaskAtlas.W != 256 || s.MaskAtlas.H != 256 {
			t.Fatalf("MaskAtlas grew to %dx%d after Forget, want 256×256", s.MaskAtlas.W, s.MaskAtlas.H)
		}
		s.EndFrame()
	})
}

func TestRightToLeft(t *testing.T) {
	s := Shared()
	l := s.Layout(Params{Text: "שלום עולם", Style: Style{Size: 16}})
	if len(l.Lines) != 1 || !l.Lines[0].RTL || len(l.Lines[0].Glyphs) == 0 {
		t.Fatalf("%+v", l.Lines)
	}
	// The caret before the first rune is on the right.
	first, _, _ := l.Caret(0)
	last, _, _ := l.Caret(len(l.Runes))
	if first <= last {
		t.Errorf("carets at %v and %v", first, last)
	}
	// Start aligns right-to-left lines to the right.
	wide := s.Layout(Params{Text: "שלום", Style: Style{Size: 16}, Width: 300})
	if line := wide.Lines[0]; line.X+line.Width < 299 {
		t.Errorf("line at %v, %v wide", line.X, line.Width)
	}
}

// TestGlyphsInVisualOrder checks that every engine gives the glyphs of a
// line in visual order: X ascends along the line, and through a
// right-to-left run the clusters descend, the glyphs marked RTL.
func TestGlyphsInVisualOrder(t *testing.T) {
	s := Shared()
	for _, p := range []Params{
		{Text: "中文 hello שלום，مرحبا world。", NoWrap: true, KeepSpaces: true},
		{Text: "שלום abc עולם 123 مرحبا", NoWrap: true},
		{Text: "hello שלום עולם, مرحبا بالعالم and the rest of it", Width: 120},
		{Text: "שלום עולם, hello world and مرحبا بالعالم again", Width: 120},
		// Broken at soft hyphens, which show a hyphen at the left.
		{Text: "مرح\u00adبا بال\u00adعالم", Width: 30},
		{Text: "ab مرح\u00adبا بال\u00adعالم", Width: 30},
	} {
		p.Style = Style{Size: 17}
		l := s.Layout(p)
		rtl := 0
		for li, line := range l.Lines {
			// The leftmost glyph of the cluster before: within one, as of
			// an Arabic letter and its marks, Core Text may place a glyph
			// left of the one before it.
			var start, at float32
			for i, g := range line.Glyphs {
				if g.Cluster < 0 || g.Cluster >= len(l.Runes) {
					continue
				}
				r := l.Runes[g.Cluster]
				if strong := unicode.In(r, unicode.Hebrew, unicode.Arabic); strong != g.RTL && (strong || unicode.IsLetter(r)) {
					t.Errorf("%q: line %d glyph %d of %q has RTL %v", p.Text, li, i, r, g.RTL)
				}
				if g.RTL {
					rtl++
				}
				if i == 0 {
					at = g.X
					continue
				}
				prev := line.Glyphs[i-1]
				if g.Cluster != prev.Cluster {
					start, at = at, g.X
					if g.X < start-0.01 {
						t.Errorf("%q: line %d glyph %d (cluster %d) at %v, left of the cluster before it (%d) at %v", p.Text, li, i, g.Cluster, g.X, prev.Cluster, start)
					}
				} else {
					at = min(at, g.X)
				}
				if g.RTL && prev.RTL && g.Cluster > prev.Cluster {
					t.Errorf("%q: line %d right to left, cluster %d follows cluster %d", p.Text, li, g.Cluster, prev.Cluster)
				}
				if !g.RTL && !prev.RTL && g.Cluster < prev.Cluster && prev.Cluster >= 0 {
					t.Errorf("%q: line %d left to right, cluster %d follows cluster %d", p.Text, li, g.Cluster, prev.Cluster)
				}
			}
		}
		if rtl == 0 {
			t.Errorf("%q: no glyph is right to left", p.Text)
		}
	}
}

func TestKeepSpaces(t *testing.T) {
	s := Shared()
	p := Params{Text: "aaaa bbbb", Style: Style{Size: 16}}
	p.Width = s.Layout(p).Width - 1
	trimmed := s.Layout(p)
	p.KeepSpaces = true
	kept := s.Layout(p)
	if len(trimmed.Lines) != 2 || len(kept.Lines) != 2 {
		t.Fatalf("%d and %d lines", len(trimmed.Lines), len(kept.Lines))
	}
	if trimmed.Lines[0].End != 5 || kept.Lines[0].End != 5 || trimmed.Lines[1].Start != 5 {
		t.Errorf("lines %d-%d and %d-%d", trimmed.Lines[0].Start, trimmed.Lines[0].End, trimmed.Lines[1].Start, trimmed.Lines[1].End)
	}
	if kept.Lines[0].Width <= trimmed.Lines[0].Width {
		t.Errorf("with the space %v wide, without %v", kept.Lines[0].Width, trimmed.Lines[0].Width)
	}
}

// A no-break space ending a line keeps its room, as in CSS, where the
// other whitespace hangs.
func TestNoBreakSpaceKept(t *testing.T) {
	s := Shared()
	width := func(text string) float32 { return s.Layout(Params{Text: text, Style: Style{Size: 16}}).Width }
	x := width("x")
	if w := width("x "); math.Abs(float64(w-x)) > 0.05 {
		t.Errorf("x and a space are %v wide, x %v", w, x)
	}
	if w := width("x\u00a0"); w <= x {
		t.Errorf("x and a no-break space are %v wide, x %v", w, x)
	}
}

func TestNoBreakWords(t *testing.T) {
	s := Shared()
	p := Params{Text: "Supercalifragilistic word", Style: Style{Size: 16}, Width: 40}
	if l := s.Layout(p); len(l.Lines) < 3 {
		t.Errorf("a long word took %d lines", len(l.Lines))
	}
	p.NoBreakWords = true
	if l := s.Layout(p); len(l.Lines) != 2 || l.Lines[0].Width <= 40 || l.Lines[0].End != 21 {
		t.Errorf("%d lines, the first %v wide, ending at %d", len(l.Lines), l.Lines[0].Width, l.Lines[0].End)
	}
}

func TestEllipsis(t *testing.T) {
	s := Shared()
	l := s.Layout(Params{Text: "The quick brown fox jumps", Style: Style{Size: 16}, Width: 100, MaxLines: 1})
	line := l.Lines[0]
	if !l.Truncated || len(line.Glyphs) == 0 || line.Width > 100 || line.End >= len(l.Runes) {
		t.Fatalf("truncated %v, %d glyphs, %v wide, ending at %d", l.Truncated, len(line.Glyphs), line.Width, line.End)
	}
	if g := line.Glyphs[len(line.Glyphs)-1]; g.Runes != 0 || g.Cluster != line.End {
		t.Errorf("the last glyph is %+v", g)
	}
}

func TestEllipsisInlineObjectSpan(t *testing.T) {
	s := newSystem()
	text := "aa \uFFFC bbbbbbbbbbbb"
	custom := Style{Size: 16, Weight: 700}
	spans := EncodeSpans([]Span{{End: 3, Size: custom.Size, Weight: custom.Weight}, {End: 4, ObjectWidth: 24, ObjectHeight: 24}})
	style := Style{Size: 14}
	prefix := s.Layout(Params{Text: string([]rune(text)[:4]), Style: style, Spans: spans})
	customMark := s.Layout(Params{Text: "…", Style: custom})
	mark := customMark.Width
	customFont := customMark.Lines[0].Glyphs[0].Font
	width := prefix.Width + mark
	end := s.Layout(Params{Text: text, Style: style, Spans: spans, Width: width, MaxLines: 1})
	if end.Lines[0].End != 4 {
		t.Errorf("end truncation stopped at rune %d, want 4: %+v", end.Lines[0].End, end.Lines[0].Glyphs)
	}
	var endObject bool
	var endMark *Glyph
	for _, g := range end.Lines[0].Glyphs {
		if g.Cluster == 3 && g.Object && g.Advance > 23.9 {
			endObject = true
		}
		if g.Runes == 0 {
			endMark = &g
		}
		if g.Runes == 0 && g.Advance > mark+1e-3 {
			t.Errorf("end ellipsis has advance %v, want at most %v: %+v", g.Advance, mark, end.Lines[0].Glyphs)
		}
	}
	if !endObject {
		t.Errorf("inline object at rune 3 was not preserved: %+v", end.Lines[0].Glyphs)
	}
	if endMark == nil || endMark.Object || endMark.Advance <= 0 || endMark.Size != custom.Size || endMark.Font != customFont {
		t.Errorf("end ellipsis did not inherit text style: %+v", endMark)
	}
	middleText := "a \uFFFC bbbbbbbbbbbb"
	middleSpans := EncodeSpans([]Span{{End: 2, Size: custom.Size, Weight: custom.Weight}, {End: 3, ObjectWidth: 24, ObjectHeight: 24}})
	s.UseTruncateMiddle()
	middleFull := s.Layout(Params{Text: middleText, Style: style, Spans: middleSpans})
	middleWidth := customMark.Width
	for _, g := range middleFull.Lines[0].Glyphs {
		if g.Cluster < 3 || g.Cluster >= len([]rune(middleText))-2 {
			middleWidth += g.Advance
		}
	}
	middle := s.Layout(Params{Text: middleText, Style: style, Spans: middleSpans, Width: middleWidth, MaxLines: 1, TruncateMiddle: true})
	var middleMark *Glyph
	var middleObject *Glyph
	middleMarkIndex, middleObjectIndex := -1, -1
	for i := range middle.Lines[0].Glyphs {
		g := &middle.Lines[0].Glyphs[i]
		if g.Object && g.Cluster == 2 {
			middleObject = g
			middleObjectIndex = i
		}
		if g.Runes == 0 {
			middleMark = g
			middleMarkIndex = i
		}
	}
	if middleObject == nil || middleObject.Advance <= 23.9 {
		t.Errorf("inline object at rune 2 was not preserved: %+v", middle.Lines[0].Glyphs)
	}
	if middleMark == nil || middleMark.Cluster != 3 || middleObjectIndex >= middleMarkIndex {
		t.Errorf("middle ellipsis at %v, want 3 after object: %+v", middleMark, middle.Lines[0].Glyphs)
	} else if middleMark.Advance > mark+1e-3 {
		t.Errorf("middle ellipsis has advance %v, want at most %v: %+v", middleMark.Advance, mark, middle.Lines[0].Glyphs)
	}
	if middleMark == nil || middleMark.Object || middleMark.Advance <= 0 || middleMark.Size != custom.Size || middleMark.Font != customFont {
		t.Errorf("middle ellipsis did not inherit text style: %+v", middleMark)
	}

	allObjectText := "\uFFFC bbbbbbbbbbbb"
	allObjectSpans := EncodeSpans([]Span{{End: 1, ObjectWidth: 24, ObjectHeight: 24}})
	allObjectPrefix := s.Layout(Params{Text: string([]rune(allObjectText)[:1]), Style: style, Spans: allObjectSpans})
	allObjectMark := s.Layout(Params{Text: "…", Style: style}).Width
	allObject := s.Layout(Params{Text: allObjectText, Style: style, Spans: allObjectSpans, Width: allObjectPrefix.Width + allObjectMark, MaxLines: 1})
	var allObjectEllipsis *Glyph
	for _, g := range allObject.Lines[0].Glyphs {
		if g.Runes == 0 {
			allObjectEllipsis = &g
		}
	}
	if allObjectEllipsis == nil || allObjectEllipsis.Object || allObjectEllipsis.Advance <= 0 {
		t.Errorf("all-object fallback ellipsis is not text: %+v", allObject.Lines[0].Glyphs)
	}
}

func TestEllipsisTooNarrow(t *testing.T) {
	s := newSystem()
	s.UseTruncateMiddle()
	s.UseTruncateStart()
	style := Style{Size: 14}
	lineHeight := s.Layout(Params{Text: "some/path", Style: style}).Height
	markW := s.Layout(Params{Text: "…", Style: style}).Width
	dotsW := s.Layout(Params{Text: "...", Style: style}).Width
	if markW <= 3 || dotsW <= 3 {
		t.Fatalf("ellipsis widths %v and %v too small to test", markW, dotsW)
	}

	narrowCases := []struct {
		name string
		p    Params
	}{
		{"end", Params{Text: "some/path", Style: style, Width: 3, MaxLines: 1}},
		{"custom", Params{Text: "some/path", Style: style, Width: dotsW - 1, MaxLines: 1, Ellipsis: "..."}},
		{"middle", Params{Text: "some/path", Style: style, Width: 3, MaxLines: 1, TruncateMiddle: true}},
		{"start", Params{Text: "some/path", Style: style, Width: 3, MaxLines: 1, TruncateStart: true}},
		{"single_char", Params{Text: "W", Style: style, Width: 3, MaxLines: 1}},
		{"multiline", Params{Text: "alpha\nbeta", Style: style, Width: 3, MaxLines: 1}},
		{"indent_fills_width", Params{Text: "some/path", Style: style, Width: 20, Indent: 20, MaxLines: 1}},
	}
	for _, tc := range narrowCases {
		t.Run(tc.name, func(t *testing.T) {
			l := s.Layout(tc.p)
			if !l.Truncated || len(l.Lines) != 1 || len(l.Lines[0].Glyphs) != 0 || l.Lines[0].Width != 0 || l.Width != tc.p.Indent {
				t.Errorf("got truncated=%v lines=%d glyphs=%d lineW=%v layoutW=%v", l.Truncated, len(l.Lines), len(l.Lines[0].Glyphs), l.Lines[0].Width, l.Width)
			}
			if l.Height != lineHeight {
				t.Errorf("height %v, want %v", l.Height, lineHeight)
			}
			_, _, ch := l.Caret(0)
			if ch != lineHeight {
				t.Errorf("caret height %v, want %v", ch, lineHeight)
			}
			if pos := l.PositionAt(0, 0); pos.Index != 0 {
				t.Errorf("PositionAt(0, 0) = %+v", pos)
			}
			if rects := l.Selection(0, len(l.Runes)); len(rects) != 0 {
				t.Errorf("Selection = %+v, want empty", rects)
			}
		})
	}

	// Wide enough for the ellipsis alone: keeps the ellipsis within Width.
	fitW := markW + 0.5
	for _, p := range []Params{
		{Text: "some/path", Style: style, Width: fitW, MaxLines: 1},
		{Text: "some/path", Style: style, Width: fitW, MaxLines: 1, TruncateMiddle: true},
		{Text: "some/path", Style: style, Width: fitW, MaxLines: 1, TruncateStart: true},
	} {
		l := s.Layout(p)
		if !l.Truncated || len(l.Lines) != 1 || len(l.Lines[0].Glyphs) == 0 || l.Lines[0].Width > fitW {
			t.Errorf("at %v (middle=%v start=%v): truncated=%v glyphs=%d width=%v", fitW, p.TruncateMiddle, p.TruncateStart, l.Truncated, len(l.Lines[0].Glyphs), l.Lines[0].Width)
		}
	}

	// Single wide character narrower than itself but wide enough for the ellipsis.
	if wW := s.Layout(Params{Text: "W", Style: style}).Width; wW > fitW+0.5 {
		l := s.Layout(Params{Text: "W", Style: style, Width: fitW, MaxLines: 1})
		if !l.Truncated || len(l.Lines[0].Glyphs) == 0 || l.Lines[0].Width > fitW || l.Lines[0].Glyphs[0].Runes != 0 {
			t.Errorf("single wide char at %v: truncated=%v width=%v glyphs=%+v", fitW, l.Truncated, l.Lines[0].Width, l.Lines[0].Glyphs)
		}
	}

	// Ellipsis inheriting a larger span's font size must not overflow Width.
	t.Run("large_span_ellipsis_fits", func(t *testing.T) {
		for _, tc := range []struct {
			name string
			p    Params
		}{
			{"end", Params{Text: "iiii", Style: Style{Size: 14}, Spans: EncodeSpans([]Span{{End: 4, Size: 48}}), Width: 24, MaxLines: 1}},
			{"middle", Params{Text: "iiii", Style: Style{Size: 14}, Spans: EncodeSpans([]Span{{End: 4, Size: 96}}), Width: 52, MaxLines: 1, TruncateMiddle: true}},
			{"start", Params{Text: "iiii", Style: Style{Size: 14}, Spans: EncodeSpans([]Span{{End: 4, Size: 96}}), Width: 52, MaxLines: 1, TruncateStart: true}},
		} {
			t.Run(tc.name, func(t *testing.T) {
				l := s.Layout(tc.p)
				if !l.Truncated || len(l.Lines) != 1 || l.Lines[0].Width > tc.p.Width+1e-3 {
					t.Errorf("large span at width %v: truncated=%v width=%v glyphs=%+v", tc.p.Width, l.Truncated, l.Lines[0].Width, l.Lines[0].Glyphs)
				}
			})
		}
	})

	// KeepSpaces counts trailing spaces toward single-line overflow and inside truncation.
	t.Run("keep_spaces_overflow", func(t *testing.T) {
		full := s.Layout(Params{Text: "a    ", Style: style, KeepSpaces: true}).Width
		w := full - 1
		l := s.Layout(Params{Text: "a    ", Style: style, Width: w, MaxLines: 1, KeepSpaces: true})
		if !l.Truncated || len(l.Lines) != 1 || l.Lines[0].Width > w+1e-3 {
			t.Errorf("KeepSpaces at width %v (full %v): truncated=%v width=%v", w, full, l.Truncated, l.Lines[0].Width)
		}
		spans := EncodeSpans([]Span{{End: 9, Size: 18}})
		for _, tc := range []struct {
			name string
			p    Params
		}{
			{"start", Params{Text: "iiiiiiii ", Style: style, Spans: spans, Width: 20, MaxLines: 1, KeepSpaces: true, TruncateStart: true}},
			{"middle", Params{Text: "iiiiiiii ", Style: style, Spans: spans, Width: 28, MaxLines: 1, KeepSpaces: true, TruncateMiddle: true}},
		} {
			l := s.Layout(tc.p)
			if !l.Truncated || len(l.Lines) != 1 || l.Lines[0].Width > tc.p.Width+1e-3 {
				t.Errorf("KeepSpaces %s at width %v: truncated=%v width=%v", tc.name, tc.p.Width, l.Truncated, l.Lines[0].Width)
			}
		}
	})
}

// checkMiddleCut returns the runes a line that TruncateMiddle cut keeps
// before its ellipsis and from where it keeps them after it, checking
// that its glyphs hold no hidden rune and that one ellipsis stands
// between them.
func checkMiddleCut(t *testing.T, l *Layout) (cut, resume int) {
	t.Helper()
	if !l.Truncated || len(l.Lines) != 1 {
		t.Fatalf("truncated %v, %d lines", l.Truncated, len(l.Lines))
	}
	line := l.Lines[0]
	cut, resume = -1, len(l.Runes)
	for _, g := range line.Glyphs {
		if g.Runes == 0 {
			if cut >= 0 && g.Cluster != cut {
				t.Fatalf("ellipsis glyphs at %d and %d", cut, g.Cluster)
			}
			cut = g.Cluster
		}
	}
	if cut < 0 {
		t.Fatalf("no ellipsis in %+v", line.Glyphs)
	}
	for _, g := range line.Glyphs {
		if g.Runes > 0 && g.Cluster >= cut {
			resume = min(resume, g.Cluster)
		}
	}
	for _, g := range line.Glyphs {
		if g.Runes > 0 && g.Cluster < cut && g.Cluster+g.Runes > cut {
			t.Errorf("glyph %+v holds runes the ellipsis hides from %d", g, cut)
		}
	}
	if line.Start != 0 || line.End != len(l.Runes) || resume <= cut {
		t.Fatalf("line %d to %d, cut at %d, resuming at %d", line.Start, line.End, cut, resume)
	}
	return cut, resume
}

func TestTruncateMiddle(t *testing.T) {
	s := newSystem()
	s.UseTruncateMiddle()
	path := "src/components/settings/appearance/theme/picker.go"
	p := Params{Text: path, Style: Style{Size: 14}, Width: 160, MaxLines: 1, TruncateMiddle: true}
	l := s.Layout(p)
	cut, resume := checkMiddleCut(t, l)
	if w := l.Lines[0].Width; w > p.Width {
		t.Errorf("the line is %v wide in %v", w, p.Width)
	}
	if !strings.HasPrefix(path, "src/") || cut < 4 || resume > len(path)-len("picker.go") {
		t.Errorf("kept %q…%q", path[:cut], path[resume:])
	}
	// Both sides are about as wide: they differ by less than a grapheme.
	width := func(text string) float32 { return s.Layout(Params{Text: text, Style: p.Style}).Width }
	head, tail, m := width(path[:cut]), width(path[resume:]), width("m")
	if head-tail > m || tail-head > m {
		t.Errorf("%q is %v wide, %q %v", path[:cut], head, path[resume:], tail)
	}
	// The runes it hides sit where the text resumes, after the ellipsis.
	at, _, _ := l.Caret(resume)
	for i := cut + 1; i < resume; i++ {
		if x, _, _ := l.Caret(i); x != at {
			t.Errorf("the caret before hidden rune %d is at %v, not %v", i, x, at)
		}
	}
	prev := float32(-1)
	for i := 0; i <= len(path); i++ {
		x, _, _ := l.Caret(i)
		if x < prev {
			t.Errorf("the caret before rune %d is at %v, left of %v", i, x, prev)
		}
		prev = x
	}
	if i := l.IndexAt(l.Lines[0].Width+10, 5); i != len(path) {
		t.Errorf("past the end is rune %d", i)
	}
}

// graphemesRoom is a width at which text, repeats of one grapheme, is
// cut with at least two of them showing besides the ellipsis, 90 or more:
// without a color emoji font, a family of four shows as four glyphs.
func graphemesRoom(s *System, text string) float32 {
	var b Boundaries
	b.Reset([]rune(text))
	one := s.Layout(Params{Text: string([]rune(text)[:b.graphemes[1]]), Style: Style{Size: 14}}).Width
	ellipsis := s.Layout(Params{Text: "…", Style: Style{Size: 14}}).Width
	return max(90, 2*one+ellipsis+1)
}

func TestTruncateMiddleGraphemes(t *testing.T) {
	s := newSystem()
	s.UseTruncateMiddle()
	// Each grapheme is two runes: an e and its accent, and a family of
	// four joined into one emoji is seven.
	for _, text := range []string{strings.Repeat("é", 40), strings.Repeat("👩‍👩‍👧‍👦", 12)} {
		l := s.Layout(Params{Text: text, Style: Style{Size: 14}, Width: graphemesRoom(s, text), MaxLines: 1, TruncateMiddle: true})
		cut, resume := checkMiddleCut(t, l)
		var b Boundaries
		b.Reset(l.Runes)
		for _, i := range []int{cut, resume} {
			if _, ok := slices.BinarySearch(b.graphemes, i); !ok {
				t.Errorf("%q is cut at rune %d, inside a grapheme", text, i)
			}
		}
	}
}

func TestTruncateMiddleRTL(t *testing.T) {
	s := newSystem()
	s.UseTruncateMiddle()
	for _, text := range []string{
		"שלום עולם זהו טקסט ארוך מאוד שצריך לקצר באמצע",
		"مرحبا بالعالم هذا نص طويل جدا يجب اختصاره في المنتصف",
		"docs/מדריכים/התחלה/מהירה/readme.md",
	} {
		p := Params{Text: text, Style: Style{Size: 14}, Width: 140, MaxLines: 1, TruncateMiddle: true}
		l := s.Layout(p)
		cut, resume := checkMiddleCut(t, l)
		line := l.Lines[0]
		// Arabic's letters join, and beside the ellipsis take other forms
		// than those measured, as at the end of a line cut there.
		joins := strings.ContainsFunc(text, func(r rune) bool { return unicode.Is(unicode.Arabic, r) })
		if line.Width > p.Width && !joins || cut == 0 || resume == len(l.Runes) {
			t.Errorf("%q: %v wide, cut at %d, resuming at %d", text, line.Width, cut, resume)
		}
		if want := isRTL(l.Runes, false); line.RTL != want {
			t.Errorf("%q: RTL %v", text, line.RTL)
		}
	}
}

func TestTruncateMiddleSpans(t *testing.T) {
	s := newSystem()
	s.UseTruncateMiddle()
	// A folder in the style of the text, then a file's name larger.
	text := "src/components/settings/theme/picker.go"
	name := strings.Index(text, "picker")
	spans := EncodeSpans([]Span{{End: name}, {End: len(text), Size: 20}})
	// The line keeps as much of its start as of its end, so room for the
	// name twice and the ellipsis, in any font, keeps the name whole.
	width := 2*s.Layout(Params{Text: text[name:], Style: Style{Size: 20}}).Width + 30
	l := s.Layout(Params{Text: text, Style: Style{Size: 12}, Spans: spans, Width: width, MaxLines: 1, TruncateMiddle: true})
	cut, resume := checkMiddleCut(t, l)
	if resume > name {
		t.Fatalf("resumes at %d, after the name at %d", resume, name)
	}
	for _, g := range l.Lines[0].Glyphs {
		want := float32(12)
		if g.Runes > 0 && g.Cluster >= name {
			want = 20
		}
		if g.Size != want {
			t.Errorf("glyph %+v of rune %d (cut at %d) is %v large", g, g.Cluster, cut, g.Size)
		}
	}
}

func TestTruncateMiddleEnds(t *testing.T) {
	s := newSystem()
	text := "src/components/settings/appearance/theme/picker.go"
	p := Params{Text: text, Style: Style{Size: 14}, Width: 160, MaxLines: 1, TruncateMiddle: true}
	endsWithEllipsis := func(l *Layout) bool {
		gs := l.Lines[0].Glyphs
		return l.Truncated && gs[len(gs)-1].Runes == 0 && l.Lines[0].End < len(l.Runes)
	}
	// Before UseTruncateMiddle the ellipsis ends the line.
	if l := s.Layout(p); !endsWithEllipsis(l) {
		t.Errorf("without UseTruncateMiddle: %+v", l.Lines[0])
	}
	s.UseTruncateMiddle()
	// So it does where the paragraph fits and only the next one is cut,
	// and without a width.
	for _, q := range []Params{
		{Text: "src/a.go\nsrc/b.go", Style: p.Style, Width: 160, MaxLines: 1, TruncateMiddle: true},
		{Text: text + "\n" + text, Style: p.Style, MaxLines: 1, TruncateMiddle: true},
	} {
		if l := s.Layout(q); !endsWithEllipsis(l) {
			t.Errorf("%q in %v: %+v", q.Text, q.Width, l.Lines[0])
		}
	}
	// A text that fits is not cut.
	p.Width = 1000
	if l := s.Layout(p); l.Truncated {
		t.Errorf("a text that fits is cut: %+v", l.Lines[0])
	}
	// The last of several lines is cut in its middle, keeping the end of
	// its paragraph.
	long := "The quick brown fox jumps over the lazy dog and keeps running to the end.txt"
	l := s.Layout(Params{Text: long, Style: p.Style, Width: 160, MaxLines: 2, TruncateMiddle: true})
	if len(l.Lines) != 2 || !l.Truncated {
		t.Fatalf("%d lines, truncated %v", len(l.Lines), l.Truncated)
	}
	last := l.Lines[1]
	if g := last.Glyphs[len(last.Glyphs)-1]; last.End != len(l.Runes) || g.Runes == 0 || g.Cluster+g.Runes != len(l.Runes) || last.Width > 160 {
		t.Errorf("the last line ends at %d with %+v, %v wide", last.End, g, last.Width)
	}
}

// checkStartCut returns from where a line that TruncateStart cut keeps
// the runes of its paragraph, checking it as checkMiddleCut does and
// that the ellipsis, before them, keeps none of its start.
func checkStartCut(t *testing.T, l *Layout) (resume int) {
	t.Helper()
	cut, resume := checkMiddleCut(t, l)
	if cut != 0 {
		t.Fatalf("keeps %d runes before the ellipsis", cut)
	}
	return resume
}

func TestTruncateStart(t *testing.T) {
	s := newSystem()
	s.UseTruncateStart()
	path := "src/components/settings/appearance/theme/picker.go"
	p := Params{Text: path, Style: Style{Size: 14}, Width: 160, MaxLines: 1, TruncateStart: true}
	l := s.Layout(p)
	resume := checkStartCut(t, l)
	line := l.Lines[0]
	if line.Width > p.Width {
		t.Errorf("the line is %v wide in %v", line.Width, p.Width)
	}
	if g := line.Glyphs[0]; g.Runes != 0 {
		t.Errorf("the line starts with %+v, not the ellipsis", g)
	}
	if resume > len(path)-len("theme/picker.go") {
		t.Errorf("kept …%q", path[resume:])
	}
	// It keeps as much of the end as fits: one grapheme more does not.
	width := func(text string) float32 { return s.Layout(Params{Text: text, Style: p.Style}).Width }
	if w := width("…" + path[resume-1:]); w <= p.Width {
		t.Errorf("…%q is %v wide, fitting %v", path[resume-1:], w, p.Width)
	}
	// The runes it hides, its first too, sit where the text resumes,
	// after the ellipsis, as those an end cut hides sit before it.
	at, _, _ := l.Caret(resume)
	for i := range resume {
		if x, _, _ := l.Caret(i); x != at {
			t.Errorf("the caret before hidden rune %d is at %v, not %v", i, x, at)
		}
	}
	prev := float32(-1)
	for i := 0; i <= len(path); i++ {
		x, _, _ := l.Caret(i)
		if x < prev {
			t.Errorf("the caret before rune %d is at %v, left of %v", i, x, prev)
		}
		prev = x
	}
	if i := l.IndexAt(-10, 5); i != resume {
		t.Errorf("before the start is rune %d, not %d", i, resume)
	}
	if i := l.IndexAt(line.Width+10, 5); i != len(path) {
		t.Errorf("past the end is rune %d", i)
	}
	// Asked for both, the start is cut.
	p.TruncateMiddle = true
	if r := checkStartCut(t, s.Layout(p)); r != resume {
		t.Errorf("with TruncateMiddle too, resumes at %d, not %d", r, resume)
	}
}

func TestTruncateStartGraphemes(t *testing.T) {
	s := newSystem()
	s.UseTruncateStart()
	for _, text := range []string{strings.Repeat("é", 40), strings.Repeat("👩‍👩‍👧‍👦", 12)} {
		l := s.Layout(Params{Text: text, Style: Style{Size: 14}, Width: graphemesRoom(s, text), MaxLines: 1, TruncateStart: true})
		resume := checkStartCut(t, l)
		var b Boundaries
		b.Reset(l.Runes)
		if _, ok := slices.BinarySearch(b.graphemes, resume); !ok {
			t.Errorf("%q resumes at rune %d, inside a grapheme", text, resume)
		}
	}
}

func TestTruncateStartRTL(t *testing.T) {
	s := newSystem()
	s.UseTruncateStart()
	for _, text := range []string{
		"שלום עולם זהו טקסט ארוך מאוד שצריך לקצר בהתחלה",
		"مرحبا بالعالم هذا نص طويل جدا يجب اختصاره في البداية",
		"docs/מדריכים/התחלה/מהירה/readme.md",
	} {
		p := Params{Text: text, Style: Style{Size: 14}, Width: 140, MaxLines: 1, TruncateStart: true}
		l := s.Layout(p)
		resume := checkStartCut(t, l)
		line := l.Lines[0]
		joins := strings.ContainsFunc(text, func(r rune) bool { return unicode.Is(unicode.Arabic, r) })
		if line.Width > p.Width && !joins || resume == len(l.Runes) {
			t.Errorf("%q: %v wide, resuming at %d", text, line.Width, resume)
		}
		if want := isRTL(l.Runes, false); line.RTL != want {
			t.Errorf("%q: RTL %v", text, line.RTL)
		}
	}
}

func TestTruncateStartSpans(t *testing.T) {
	s := newSystem()
	s.UseTruncateStart()
	// A folder in the style of the text, then a file's name larger.
	text := "src/components/settings/theme/picker.go"
	name := strings.Index(text, "picker")
	spans := EncodeSpans([]Span{{End: name}, {End: len(text), Size: 20}})
	l := s.Layout(Params{Text: text, Style: Style{Size: 12}, Spans: spans, Width: 180, MaxLines: 1, TruncateStart: true})
	resume := checkStartCut(t, l)
	if resume > name {
		t.Fatalf("resumes at %d, after the name at %d", resume, name)
	}
	for _, g := range l.Lines[0].Glyphs {
		want := float32(12)
		if g.Runes > 0 && g.Cluster >= name {
			want = 20
		}
		if g.Size != want {
			t.Errorf("glyph %+v of rune %d (resuming at %d) is %v large", g, g.Cluster, resume, g.Size)
		}
	}
	// Where only the name shows, the ellipsis takes its style, as it
	// takes that of the text it ends at the end of a line.
	l = s.Layout(Params{Text: text, Style: Style{Size: 12}, Spans: spans, Width: 80, MaxLines: 1, TruncateStart: true})
	if resume := checkStartCut(t, l); resume < name {
		t.Fatalf("resumes at %d, before the name at %d", resume, name)
	}
	for _, g := range l.Lines[0].Glyphs {
		if g.Size != 20 {
			t.Errorf("glyph %+v is %v large", g, g.Size)
		}
	}
}

func TestTruncateStartEnds(t *testing.T) {
	s := newSystem()
	text := "src/components/settings/appearance/theme/picker.go"
	p := Params{Text: text, Style: Style{Size: 14}, Width: 160, MaxLines: 1, TruncateStart: true}
	endsWithEllipsis := func(l *Layout) bool {
		gs := l.Lines[0].Glyphs
		return l.Truncated && gs[len(gs)-1].Runes == 0 && l.Lines[0].End < len(l.Runes)
	}
	// Before UseTruncateStart the ellipsis ends the line.
	if l := s.Layout(p); !endsWithEllipsis(l) {
		t.Errorf("without UseTruncateStart: %+v", l.Lines[0])
	}
	s.UseTruncateStart()
	// So it does where the paragraph fits and only the next one is cut,
	// and without a width.
	for _, q := range []Params{
		{Text: "src/a.go\nsrc/b.go", Style: p.Style, Width: 160, MaxLines: 1, TruncateStart: true},
		{Text: text + "\n" + text, Style: p.Style, MaxLines: 1, TruncateStart: true},
	} {
		if l := s.Layout(q); !endsWithEllipsis(l) {
			t.Errorf("%q in %v: %+v", q.Text, q.Width, l.Lines[0])
		}
	}
	// A text that fits is not cut.
	p.Width = 1000
	if l := s.Layout(p); l.Truncated {
		t.Errorf("a text that fits is cut: %+v", l.Lines[0])
	}
	// The last of several lines is cut at its start, keeping the end of
	// its paragraph, and the lines before it are whole.
	long := "The quick brown fox jumps over the lazy dog and keeps running to the end.txt"
	whole := s.Layout(Params{Text: long, Style: p.Style, Width: 160})
	l := s.Layout(Params{Text: long, Style: p.Style, Width: 160, MaxLines: 2, TruncateStart: true})
	if len(l.Lines) != 2 || !l.Truncated || len(whole.Lines) < 3 {
		t.Fatalf("%d lines, truncated %v, of %d", len(l.Lines), l.Truncated, len(whole.Lines))
	}
	if first := l.Lines[0]; first.Start != 0 || first.End != whole.Lines[0].End {
		t.Errorf("the first line holds runes %d to %d, not to %d", first.Start, first.End, whole.Lines[0].End)
	}
	last := l.Lines[1]
	head, tail := last.Glyphs[0], last.Glyphs[len(last.Glyphs)-1]
	if head.Runes != 0 || head.Cluster != last.Start || last.End != len(l.Runes) || tail.Cluster+tail.Runes != len(l.Runes) || last.Width > 160 {
		t.Errorf("the last line, runes %d to %d, starts with %+v and ends with %+v, %v wide", last.Start, last.End, head, tail, last.Width)
	}
}

func TestColorEmoji(t *testing.T) {
	if runtime.GOOS != "windows" && runtime.GOOS != "darwin" {
		t.Skip("emoji fonts vary")
	}
	s := Shared()
	l := s.Layout(Params{Text: "🎉", Style: Style{Size: 32}})
	g := l.Lines[0].Glyphs[0]
	if img := s.Glyph(g.Font, g.ID, 1, 0, 0, false, true); !img.OK || !img.Colored || img.W < 16 {
		t.Errorf("%+v", img)
	}
}

// TestTextPresentation checks that symbols with text presentation, such as
// ⏺, draw in the text's color though only a color font has them, and that
// emoji and those with the emoji presentation selector draw in color.
func TestTextPresentation(t *testing.T) {
	if runtime.GOOS != "windows" && runtime.GOOS != "darwin" {
		t.Skip("emoji fonts vary")
	}
	for _, tc := range []struct {
		text  string
		color bool
	}{
		{"\u23fa", false}, {"\u23fa\ufe0f", true}, {"\u2b50", true}, {"\u2b50\ufe0e", false}, {"\U0001f389", true},
	} {
		s := newSystem() // each glyph in atlases of its own
		l := s.Layout(Params{Text: "a" + tc.text + "a", Style: Style{Size: 32}})
		g := l.Lines[0].Glyphs[1]
		if g.Font.color != tc.color {
			t.Errorf("%+q: color %v, want %v", tc.text, g.Font.color, tc.color)
		}
		if img := s.Glyph(g.Font, g.ID, 1, 0, 0, false, true); !img.OK || img.Colored != tc.color || img.W < 8 {
			t.Errorf("%+q: %+v", tc.text, img)
		}
	}
}

func TestRegisterFont(t *testing.T) {
	s := newSystem()
	if err := s.RegisterFont(goregular.TTF, "MyGo Test Sans"); err != nil {
		t.Fatal(err)
	}
	font := func(family string) *Font {
		return s.Layout(Params{Text: "Hello", Style: Style{Size: 20, Family: family}}).Lines[0].Glyphs[0].Font
	}
	system := font("")
	if font("MyGo Test Sans") == system || font("Go") == system {
		t.Error("text does not use the registered font")
	}
}

// Registering a font forgets the layouts of the styles that name its
// family alone, and the ones that fell back for a glyph, which it may
// cover: the layouts of other families still draw, as they would have,
// where registering a book's faces once laid out every window's text
// again (#245).
func TestRegisterFontKeepsOtherLayouts(t *testing.T) {
	const family = "MyGo Test Registered"
	s := newSystem()
	lay := func(text, family string) *Layout {
		return s.Layout(Params{Text: text, Style: Style{Size: 20, Family: family}})
	}
	span := func(family string) *Layout {
		return s.Layout(Params{Text: "a b", Style: Style{Size: 20}, Spans: EncodeSpans([]Span{{End: 1, Family: family}})})
	}
	mine, spanned := lay("Mine", family), span(family)
	other, plain, otherSpan := lay("Other", "Go Mono"), lay("Plain", ""), span("Go Smallcaps")
	made := s.LayoutsMade()
	if err := s.RegisterFont(goregular.TTF, family); err != nil {
		t.Fatal(err)
	}
	if got := lay("Mine", family); got == mine {
		t.Error("the layout of the family registered is the one made before")
	} else if got.Lines[0].Glyphs[0].Font == mine.Lines[0].Glyphs[0].Font {
		t.Error("the layout of the family registered draws with the font it drew with before")
	}
	if got := span(family); got == spanned {
		t.Error("the layout of a span that names the family registered is the one made before")
	}
	for name, l := range map[string]*Layout{"another family": other, "no family": plain, "a span of another family": otherSpan} {
		got := s.Layout(l.Params)
		if got != l {
			t.Errorf("the layout of %s was made anew, which the font cannot change", name)
		} else if fresh := newSystem().Layout(l.Params); fresh.Width != got.Width || len(fresh.Lines) != len(got.Lines) {
			t.Errorf("the layout of %s kept is %v×%d, which a system made after the registration lays out %v×%d",
				name, got.Width, len(got.Lines), fresh.Width, len(fresh.Lines))
		}
	}
	if now := s.LayoutsMade(); now != made+2 {
		t.Errorf("the registration made %d layouts anew, not 2", int64(now)-int64(made))
	}
}

// A layout that drew a glyph from a font its styles do not name fell back
// for it, and any font registered may cover that glyph: the layout is
// made anew, whatever family it names.
func TestRegisterFontForgetsLayoutsThatFellBack(t *testing.T) {
	s := newSystem()
	p := Params{Text: "日本語", Style: Style{Size: 20, Family: "Go Mono"}}
	l := s.Layout(p)
	if !s.fellBack(l, p, nil) {
		t.Skip("no font of the system covers 日本語")
	}
	if err := s.RegisterFont(goregular.TTF, "MyGo Test Fallback Unrelated"); err != nil {
		t.Fatal(err)
	}
	if got := s.Layout(p); got == l {
		t.Error("a layout that fell back for a glyph is kept")
	}
}

// A font registered under no family is found under its own, which the
// layouts naming it must not keep drawing without.
func TestRegisterFontUnderOwnFamilyForgetsItsLayouts(t *testing.T) {
	s := newSystem()
	p := Params{Text: "Mono", Style: Style{Size: 20, Family: "Go Mono"}}
	l := s.Layout(p)
	if err := s.RegisterFont(gomono.TTF, ""); err != nil {
		t.Fatal(err)
	}
	if got := s.Layout(p); got == l {
		t.Error("a layout naming the family of the font registered is kept")
	}
}

// An app's fonts (RegisterAppFont) reach Shared and every System New
// makes, as a Tester's window has: one made before them takes them at its
// next layout, one made after before its first. Go Mono is monospaced, so
// "iiiiiiii" is as wide as "mmmmmmmm" only in it.
func TestRegisterAppFontReachesSystemsNewMakes(t *testing.T) {
	const family = "MyGo Test App Mono"
	monospaced := func(s *System) bool {
		width := func(text string) float32 {
			return s.Layout(Params{Text: text, Style: Style{Size: 20, Family: family}}).Lines[0].Width
		}
		i, m := width("iiiiiiii"), width("mmmmmmmm")
		return i > m-0.5 && i < m+0.5
	}
	before := New()
	if monospaced(before) {
		t.Fatal("text uses the app's font before it is registered")
	}
	if err := RegisterAppFont(gomono.TTF, family); err != nil {
		t.Fatal(err)
	}
	after := New()
	for name, s := range map[string]*System{"Shared": Shared(), "made before": before, "made after": after} {
		if !monospaced(s) {
			t.Errorf("%s: text does not use the app's font", name)
		}
	}
}

// A System New made takes the app's fonts registered since its last
// layout as a frame reads its Generation, before the frame's first
// layout: that layout would otherwise change the generation the frame
// started with, and the next frame lay out everything again, and drop
// the layouts elements hold, as TestHeldText found after a test that
// registered a font.
func TestGenerationTakesAppFonts(t *testing.T) {
	s := New()
	s.Layout(Params{Text: "before", Style: Style{Size: 13}})
	if err := RegisterAppFont(gomono.TTF, "MyGo Test Generation Mono"); err != nil {
		t.Fatal(err)
	}
	gen := s.Generation()
	s.Layout(Params{Text: "after", Style: Style{Size: 13}})
	if got := s.Generation(); got != gen {
		t.Errorf("the first layout after a font registered changed the generation from %d to %d", gen, got)
	}
}

// Registering an app's font again, the same data under the same family,
// does nothing: neither Shared nor a System New makes registers it again,
// as each Tester's would, which kept a font again in each (#1902). The
// same data under another family is another font of the app's.
func TestRegisterAppFontTwiceAddsItOnce(t *testing.T) {
	const family = "MyGo Test Once App Mono"
	count := func(family string) int {
		appFonts.mu.Lock()
		defer appFonts.mu.Unlock()
		n := 0
		for _, f := range appFonts.fonts {
			if f.family == family {
				n++
			}
		}
		return n
	}
	if err := RegisterAppFont(gomono.TTF, family); err != nil {
		t.Fatal(err)
	}
	shared := Shared().Generation()
	// The same bytes, from another slice too.
	for _, data := range [][]byte{gomono.TTF, slices.Clone(gomono.TTF)} {
		if err := RegisterAppFont(data, family); err != nil {
			t.Fatal(err)
		}
	}
	if n := count(family); n != 1 {
		t.Errorf("%s is %d of the app's fonts, want 1", family, n)
	}
	if got := Shared().Generation(); got != shared {
		t.Errorf("Shared registered the font again: generation %d, want %d", got, shared)
	}
	if err := RegisterAppFont(gomono.TTF, family+" Other"); err != nil {
		t.Fatal(err)
	}
	if n := count(family + " Other"); n != 1 {
		t.Errorf("the same data under another family is %d of the app's fonts, want 1", n)
	}
	// Go Mono is monospaced, so "iiiiiiii" is as wide as "mmmmmmmm" only
	// in it.
	s := New()
	width := func(text string) float32 {
		return s.Layout(Params{Text: text, Style: Style{Size: 20, Family: family}}).Lines[0].Width
	}
	if i, m := width("iiiiiiii"), width("mmmmmmmm"); i < m-0.5 || i > m+0.5 {
		t.Error("a System New makes does not use the app's font")
	}
}

// TestRegisterFontUnderGivenFamilies tells apart faces of one family
// registered under families the app gives, as two that declare the same
// weight need: each family the app gives holds only the files registered
// under it, matched by weight and style among them, and the font's own
// family, which the app gives none, holds them all (#1224).
func TestRegisterFontUnderGivenFamilies(t *testing.T) {
	s := newSystem()
	for _, f := range []struct {
		data   []byte
		family string
	}{
		{goregular.TTF, "MyGo Test Given Upright"},
		{goitalic.TTF, "MyGo Test Given Other"},
		{gobold.TTF, "MyGo Test Given Other"},
	} {
		if err := s.RegisterFont(f.data, f.family); err != nil {
			t.Fatal(err)
		}
	}
	width := func(family string, weight int, italic bool) float32 {
		return s.Layout(Params{Text: "The quick brown fox jumps over the lazy dog 0123456789", Style: Style{Size: 40, Family: family, Weight: weight, Italic: italic}}).Width
	}
	// The faces, in their own family Go.
	regular, italic, bold := width("Go", 400, false), width("Go", 400, true), width("Go", 700, false)
	if regular == italic || regular == bold || italic == bold {
		t.Fatalf("Go's faces are alike: regular %v, italic %v, bold %v", regular, italic, bold)
	}
	for _, c := range []struct {
		family string
		weight int
		italic bool
		want   float32
	}{
		{"MyGo Test Given Upright", 400, false, regular},
		{"MyGo Test Given Other", 400, true, italic},
		{"MyGo Test Given Other", 700, false, bold},
	} {
		if got := width(c.family, c.weight, c.italic); got != c.want {
			t.Errorf("%s at %d, italic %v: width %v, want %v (regular %v, italic %v, bold %v)", c.family, c.weight, c.italic, got, c.want, regular, italic, bold)
		}
	}
	// Regular is Go's face at 400, but not one of this family's.
	if got := width("MyGo Test Given Other", 400, false); got != italic && got != bold {
		t.Errorf("MyGo Test Given Other at 400: width %v, not one of its faces (regular %v, italic %v, bold %v)", got, regular, italic, bold)
	}
}

// TestRegisterFontUnderOwnFamily gives a font's own family name to some
// of its faces, after another face of the family was registered under a
// family of its own: the own name then holds only the faces registered
// under it, whichever came first, as Selawik's Light and Semilight need
// (#1224).
func TestRegisterFontUnderOwnFamily(t *testing.T) {
	s := newSystem()
	if err := s.RegisterFont(gomediumitalic.TTF, "MyGo Test Given Medium Italic"); err != nil {
		t.Fatal(err)
	}
	if err := s.RegisterFont(gomedium.TTF, "Go Medium"); err != nil {
		t.Fatal(err)
	}
	width := func(family string, italic bool) float32 {
		return s.Layout(Params{Text: "The quick brown fox jumps over the lazy dog 0123456789", Style: Style{Size: 40, Family: family, Weight: 500, Italic: italic}}).Width
	}
	upright, italic := width("Go Medium", false), width("MyGo Test Given Medium Italic", true)
	if upright == italic {
		t.Fatalf("Go Medium's faces are alike: %v", upright)
	}
	if got := width("Go Medium", true); got == italic {
		t.Errorf("Go Medium, italic: width %v, the face registered under another family (upright %v)", got, upright)
	}
}

// TestFontFamilies lists the app's families first, each under the name
// it registered it with, or its own, then the system's, telling the
// monospaced ones, and lists the system's again after RegisterFont.
func TestFontFamilies(t *testing.T) {
	s := newSystem()
	if err := s.RegisterFont(goregular.TTF, "MyGo Test Families"); err != nil {
		t.Fatal(err)
	}
	if err := s.RegisterFont(gomono.TTF, ""); err != nil {
		t.Fatal(err)
	}
	start := time.Now()
	all := s.FontFamilies()
	t.Logf("%d families in %v", len(all), time.Since(start))
	app := []FontFamily{{Name: "Go Mono", Monospaced: true, Registered: true}, {Name: "MyGo Test Families", Registered: true}}
	if len(all) < len(app) || !slices.Equal(all[:len(app)], app) {
		t.Fatalf("the registered families are not first: %+v", all[:min(4, len(all))])
	}
	name := func(f FontFamily) string { return f.Name }
	names := func(fs []FontFamily) []string {
		out := make([]string, len(fs))
		for i, f := range fs {
			out[i] = name(f)
		}
		return out
	}
	if slices.Contains(names(all), "Go") {
		t.Error("a font registered under a name the app gave is listed under its own too")
	}
	system := all[len(app):]
	if slices.ContainsFunc(system, func(f FontFamily) bool { return f.Registered }) ||
		!slices.IsSortedFunc(system, func(a, b FontFamily) int { return strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name)) }) {
		t.Errorf("the system's families are not sorted without regard to case: %q", names(system)[:min(8, len(system))])
	}
	start = time.Now()
	if again := s.FontFamilies(); !slices.Equal(again, all) {
		t.Error("listing again changed the families")
	}
	t.Logf("again in %v", time.Since(start))
	// Not Go, which a font registered under its own family would take from
	// the faces other tests register under families of their own: the
	// families given are the process's, as fontconfig's faces are.
	if err := s.RegisterFont(gosmallcaps.TTF, ""); err != nil {
		t.Fatal(err)
	}
	after := s.FontFamilies()
	if i := slices.IndexFunc(after, func(f FontFamily) bool { return f.Name == "Go Smallcaps" }); i < 0 || i > len(app) || !after[i].Registered {
		t.Errorf("a font registered after listing is at %d", i)
	}

	// A monospaced and a proportional family every such system has.
	known, ok := map[string][2]string{
		"windows": {"Consolas", "Segoe UI"},
		"darwin":  {"Menlo", "Helvetica"},
	}[runtime.GOOS]
	if !ok {
		return // the families of Linux desktops vary
	}
	for i, want := range known {
		j := slices.IndexFunc(system, func(f FontFamily) bool { return f.Name == want })
		if j < 0 || system[j].Monospaced != (i == 0) {
			t.Errorf("%s: at %d of the system's families, %+v", want, j, system[max(j, 0)])
		}
	}
}

// TestUIFamily gives system-ui the desktop's interface font where the
// engine takes it, as Pango does: the family before fontconfig's default.
func TestUIFamily(t *testing.T) {
	s := newSystem()
	if err := s.RegisterFont(goregular.TTF, "MyGo Test UI"); err != nil {
		t.Fatal(err)
	}
	font := func(family string) *Font {
		return s.Layout(Params{Text: "Hello", Style: Style{Size: 20, Family: family}}).Lines[0].Glyphs[0].Font
	}
	before := font("")
	registered := font("MyGo Test UI")
	s.SetUIFamily("MyGo Test UI")
	_, takes := s.engine().(uiFamilySetter)
	for _, family := range []string{"", "system-ui"} {
		if got := font(family); takes && got != registered || !takes && got != before {
			t.Errorf("%q after SetUIFamily: the font of the interface family %v, of the system %v", family, got == registered, got == before)
		}
	}
	s.SetUIFamily("")
	if font("") != before {
		t.Error("system-ui keeps the interface family once it is unset")
	}
}

func TestLetterSpacing(t *testing.T) {
	s := newSystem()
	width := func(spacing float32) float32 {
		return s.Layout(Params{Text: "Hello", Style: Style{Size: 20, LetterSpacing: spacing}}).Width
	}
	plain, spaced, tight := width(0), width(4), width(-1)
	// Four DIPs after each of the five letters, or of the four between
	// them, as engines differ.
	if d := spaced - plain; d < 4*4-0.5 || d > 4*5+0.5 {
		t.Errorf("letter spacing of 4 widens Hello from %v to %v", plain, spaced)
	}
	if tight >= plain {
		t.Errorf("negative letter spacing makes Hello %v wide, not less than %v", tight, plain)
	}
}

func TestFontFeatures(t *testing.T) {
	s := newSystem()
	width := func(features string) float32 {
		return s.Layout(Params{Text: "AVAVAVAVAV", Style: Style{Size: 40, Features: features}}).Width
	}
	// The system's interface font kerns A and V together.
	kerned, plain := width(""), width("kern=0")
	if plain <= kerned {
		t.Errorf("AVAVAVAVAV is %v wide without kerning, %v with it", plain, kerned)
	}
	if w := width("kern=0, bogus, liga"); w != plain {
		t.Errorf("a list with an invalid tag is %v wide, not %v", w, plain)
	}
}

func TestParseFeatures(t *testing.T) {
	got := features(" tnum, liga=0 ,salt=2,toolong, bad=x, ss01")
	want := []feature{{[4]byte{'t', 'n', 'u', 'm'}, 1}, {[4]byte{'l', 'i', 'g', 'a'}, 0}, {[4]byte{'s', 'a', 'l', 't'}, 2}, {[4]byte{'s', 's', '0', '1'}, 1}}
	if !slices.Equal(got, want) {
		t.Errorf("features = %v, want %v", got, want)
	}
}

func TestSpans(t *testing.T) {
	s := newSystem()
	if err := s.RegisterFont(goregular.TTF, "MyGo Test Span"); err != nil {
		t.Fatal(err)
	}
	const text = "Small LARGE small"
	lay := func(spans ...Span) *Layout {
		return s.Layout(Params{Text: text, Style: Style{Size: 14}, Spans: EncodeSpans(spans)})
	}
	glyph := func(l *Layout, r int) Glyph {
		for _, g := range l.Lines[0].Glyphs {
			if g.Cluster == r {
				return g
			}
		}
		t.Fatalf("no glyph of rune %d", r)
		return Glyph{}
	}
	plain := lay()
	big := lay(Span{End: 6}, Span{End: 11, Size: 28, Weight: 700})
	if glyph(big, 0).Size != 14 || glyph(big, 7).Size != 28 || glyph(big, 13).Size != 14 {
		t.Errorf("glyph sizes %v, %v, %v", glyph(big, 0).Size, glyph(big, 7).Size, glyph(big, 13).Size)
	}
	if big.Height < plain.Height*1.5 || big.Width <= plain.Width {
		t.Errorf("a span twice the size leaves the text %v×%v, from %v×%v", big.Width, big.Height, plain.Width, plain.Height)
	}
	reg := lay(Span{End: 6}, Span{End: 11, Family: "MyGo Test Span"})
	want := s.Layout(Params{Text: "L", Style: Style{Size: 14, Family: "MyGo Test Span"}}).Lines[0].Glyphs[0].Font
	if glyph(reg, 7).Font != want || glyph(reg, 0).Font == want {
		t.Error("a span's family does not draw its runes, or draws the others")
	}
	// Truncated, the last line keeps its spans' styles.
	cut := s.Layout(Params{Text: text, Style: Style{Size: 14}, Width: glyph(big, 9).X, MaxLines: 1, Spans: EncodeSpans([]Span{{End: 6}, {End: 11, Size: 28}})})
	if !cut.Truncated || glyph(cut, 7).Size != 28 {
		t.Errorf("truncated: %v, the large run's size %v", cut.Truncated, glyph(cut, 7).Size)
	}
}

// TestUprightSpans sets runs of an italic text upright (Span.Upright),
// as a title in an italic quotation, and runs of an upright text italic:
// each run is shaped in the face its own italics pick, its glyphs and
// advances those of the run laid out alone in that face, whatever the
// text's.
func TestUprightSpans(t *testing.T) {
	s := newSystem()
	for _, data := range [][]byte{goregular.TTF, goitalic.TTF} {
		if err := s.RegisterFont(data, "MyGo Test Upright"); err != nil {
			t.Fatal(err)
		}
	}
	const word = "jumpy fox "
	n := len([]rune(word))
	text := word + word + word
	// The glyphs of a word alone, upright or italic.
	alone := func(italic bool) []Glyph {
		return s.Layout(Params{Text: word, Style: Style{Family: "MyGo Test Upright", Size: 40, Italic: italic}, KeepSpaces: true}).Lines[0].Glyphs
	}
	upright, italic := alone(false), alone(true)
	differ := false
	for i := range upright {
		differ = differ || upright[i].Advance != italic[i].Advance || upright[i].ID != italic[i].ID
	}
	if len(upright) != len(italic) || !differ {
		t.Fatalf("Go's upright and italic glyphs are alike: %d, %d glyphs", len(upright), len(italic))
	}
	check := func(name string, l *Layout, k int, wantItalic bool) {
		t.Helper()
		want := upright
		if wantItalic {
			want = italic
		}
		var got []Glyph
		for _, g := range l.Lines[0].Glyphs {
			if g.Cluster >= k*n && g.Cluster < (k+1)*n {
				got = append(got, g)
			}
		}
		if len(got) != len(want) {
			t.Fatalf("%s, run %d: %d glyphs, want %d", name, k, len(got), len(want))
		}
		for i, g := range got {
			if g.ID != want[i].ID || math.Abs(float64(g.Advance-want[i].Advance)) > 1e-3 || g.Font != want[i].Font {
				t.Errorf("%s, run %d, glyph %d: id %d advance %v, want id %d advance %v (italic %v)", name, k, i, g.ID, g.Advance, want[i].ID, want[i].Advance, wantItalic)
			}
		}
	}
	// In italics, the middle run upright; Italic wins over Upright.
	l := s.Layout(Params{Text: text, Style: Style{Family: "MyGo Test Upright", Size: 40, Italic: true}, KeepSpaces: true,
		Spans: EncodeSpans([]Span{{End: n}, {End: 2 * n, Upright: true}, {End: 3 * n, Italic: true, Upright: true}})})
	check("italic text", l, 0, true)
	check("italic text", l, 1, false)
	check("italic text", l, 2, true)
	// Upright, the middle run italic, and Upright in it changes nothing.
	l = s.Layout(Params{Text: text, Style: Style{Family: "MyGo Test Upright", Size: 40}, KeepSpaces: true,
		Spans: EncodeSpans([]Span{{End: n, Upright: true}, {End: 2 * n, Italic: true}})})
	check("upright text", l, 0, false)
	check("upright text", l, 1, true)
	check("upright text", l, 2, false)
}

func TestEncodeSpans(t *testing.T) {
	spans := []Span{{End: 3, Family: "A, B", Size: 1.5, Weight: 600, Italic: true, LetterSpacing: -0.5, Features: "tnum", Lang: "ja"}, {End: 5, BaselineShift: -2.5}, {End: 7, SpacingSet: true, PaddingX: 3}, {End: 8, PaddingStart: 16}, {End: 9, PaddingX: 2, Slice: true, OpenEnd: true}, {End: 10, PaddingX: 2, Slice: true, OpenStart: true}, {End: 11, Weight: 700, Upright: true}, {End: 12, Upright: true}, {End: 13, MarginLeft: 2.5, MarginRight: 1, MarginLogical: true}, {End: 14, MarginRight: 3, Italic: true}}
	if got := DecodeSpans(EncodeSpans(spans)); !slices.Equal(got, spans) {
		t.Errorf("decoded %+v, want %+v", got, spans)
	}
	if got := DecodeSpans(EncodeSpans(spans)[:5]); len(got) != 0 {
		t.Errorf("a cut encoding decodes to %+v", got)
	}
	// The spans of a paragraph, relative to it.
	in := spansIn([]Span{{End: 3, Weight: 1}, {End: 8, Weight: 2}, {End: 12, Weight: 3}}, 5, 10)
	if want := []Span{{End: 3, Weight: 2}, {End: 5, Weight: 3}}; !slices.Equal(in, want) {
		t.Errorf("spansIn = %+v, want %+v", in, want)
	}
}

// TestSpanZeroLetterSpacing checks that a span's letter spacing of 0,
// once set, is its own over the text's, as CSS's letter-spacing: 0 on an
// inline box, and that a zero not set is the text's.
func TestSpanZeroLetterSpacing(t *testing.T) {
	s := newSystem()
	width := func(spacing float32, spans ...Span) float32 {
		return s.Layout(Params{Text: "LABEL 42", Style: Style{Size: 20, LetterSpacing: spacing}, Spans: EncodeSpans(spans)}).Width
	}
	plain, tracked := width(0), width(4)
	if tracked <= plain+20 {
		t.Fatalf("letter spacing of 4 leaves LABEL 42 %v wide, from %v", tracked, plain)
	}
	if w := width(4, Span{End: 6}, Span{End: 8}); w != tracked {
		t.Errorf("spans without a spacing are %v wide, the tracked text %v", w, tracked)
	}
	// The number keeps normal spacing: two letters' worth less.
	untracked := width(4, Span{End: 6}, Span{End: 8, SpacingSet: true})
	if d := tracked - untracked; d < 4*1-0.5 || d > 4*2+0.5 {
		t.Errorf("a span set to no spacing makes the text %v wide, %v tracked", untracked, tracked)
	}
	if w := width(0, Span{End: 6}, Span{End: 8, SpacingSet: true}); w != plain {
		t.Errorf("no spacing over none is %v wide, not %v", w, plain)
	}
}

// TestSpanPaddingStart checks a span's padding at its start alone: in
// left-to-right text its glyphs move in by it, and the text after it by it
// too, not twice; in right-to-left text the room is at the span's right,
// which is where it starts.
func TestSpanPaddingStart(t *testing.T) {
	s := newSystem()
	const pad = 16
	lay := func(text string, spans ...Span) *Layout {
		return s.Layout(Params{Text: text, Style: Style{Size: 14}, Spans: EncodeSpans(spans)})
	}
	x := func(l *Layout, r int) float32 {
		for _, g := range l.Lines[0].Glyphs {
			if g.Cluster == r {
				return g.X
			}
		}
		t.Fatalf("no glyph of rune %d", r)
		return 0
	}
	check := func(name, text string, spans []Span, moves [][2]int) {
		t.Helper()
		plain, padded := lay(text), lay(text, spans...)
		if d := padded.Width - plain.Width; math.Abs(float64(d-pad)) > 0.01 {
			t.Errorf("%s: a span padded at its start widens the text by %v, not %v", name, d, pad)
		}
		for _, c := range moves {
			if d := x(padded, c[0]) - x(plain, c[0]); math.Abs(float64(d-float32(c[1]))) > 0.01 {
				t.Errorf("%s: rune %d moves %v, not %d", name, c[0], d, c[1])
			}
		}
	}
	// "Ctrl K" padded: the room is at its left, before rune 4
	check("left to right", "See Ctrl K now", []Span{{End: 4}, {End: 10, PaddingStart: pad}, {End: 14}},
		[][2]int{{3, 0}, {4, pad}, {9, pad}, {10, pad}, {13, pad}})
	// "עולם" (runes 5-8) padded, laid out right to left: the room is at its
	// right, between it and the space and word before it, which are on its
	// right and move; it and what follows it, on its left, stay
	check("right to left", "שלום עולם זה", []Span{{End: 5}, {End: 9, PaddingStart: pad}, {End: 12}},
		[][2]int{{11, 0}, {8, 0}, {5, 0}, {4, pad}, {0, pad}})
}

// TestSpanPadding checks the horizontal padding of spans: each line's
// piece of a span takes it at both ends, moving its glyphs in and the
// text after it on, and lines break to fit it.
func TestSpanPadding(t *testing.T) {
	s := newSystem()
	const text = "See Ctrl K now"
	const pad = 6
	lay := func(width float32, maxLines int, spans ...Span) *Layout {
		return s.Layout(Params{Text: text, Style: Style{Size: 14}, Width: width, MaxLines: maxLines, Spans: EncodeSpans(spans)})
	}
	chip := []Span{{End: 4}, {End: 10, PaddingX: pad}, {End: 14}}
	x := func(l *Layout, r int) float32 {
		for _, line := range l.Lines {
			for _, g := range line.Glyphs {
				if g.Cluster == r {
					return g.X
				}
			}
		}
		t.Fatalf("no glyph of rune %d", r)
		return 0
	}
	plain, padded := lay(0, 0), lay(0, 0, chip...)
	if d := padded.Width - plain.Width; math.Abs(float64(d-2*pad)) > 0.01 {
		t.Errorf("a padded span widens the text by %v, not %v", d, 2*pad)
	}
	for _, c := range []struct{ r, by int }{{0, 0}, {3, 0}, {4, pad}, {9, pad}, {10, 2 * pad}, {13, 2 * pad}} {
		if d := x(padded, c.r) - x(plain, c.r); math.Abs(float64(d-float32(c.by))) > 0.01 {
			t.Errorf("rune %d moves %v, not %d", c.r, d, c.by)
		}
	}
	// Wide enough for the text but not its padding, the line breaks
	// before what does not fit.
	fit := x(plain, 10) + 1
	if l := lay(fit, 0); len(l.Lines) != 2 || l.Lines[0].End != 11 {
		t.Fatalf("unpadded at %v: %d lines, the first to %d", fit, len(l.Lines), l.Lines[0].End)
	}
	wrapped := lay(fit, 0, chip...)
	if len(wrapped.Lines) < 2 {
		t.Fatalf("padded at %v: %d lines", fit, len(wrapped.Lines))
	}
	for i, line := range wrapped.Lines {
		if line.Width > fit+0.01 {
			t.Errorf("line %d is %v wide, past %v", i, line.Width, fit)
		}
	}
	// A span that wraps pads its piece of each line: the clone of
	// box-decoration-break.
	long := []Span{{End: 4}, {End: 14, PaddingX: pad}}
	at := x(plain, 9) + 1
	unpadded, split := lay(at, 0), lay(at+2*pad, 0, long...)
	if len(unpadded.Lines) != 2 || len(split.Lines) != 2 || split.Lines[0].End != unpadded.Lines[0].End {
		t.Fatalf("lines %d and %d, the first to %d and %d", len(unpadded.Lines), len(split.Lines), unpadded.Lines[0].End, split.Lines[0].End)
	}
	for i := range split.Lines {
		if d := split.Lines[i].Width - unpadded.Lines[i].Width; math.Abs(float64(d-2*pad)) > 0.01 {
			t.Errorf("line %d is %v wider padded, not %v", i, d, 2*pad)
		}
	}
	second := split.Lines[1].Start
	if d := x(split, second) - x(unpadded, second); math.Abs(float64(d-pad)) > 0.01 {
		t.Errorf("the second line's first glyph moves %v, not %d", d, pad)
	}
	// Truncated, the ellipsis and the padding fit the width.
	if cut := lay(fit, 1, chip...); !cut.Truncated || cut.Width > fit+0.01 {
		t.Errorf("truncated at %v: %v, %v wide", fit, cut.Truncated, cut.Width)
	}
	// Justified, padded lines stretch to the width, not past it.
	s.UseJustify()
	j := s.Layout(Params{Text: text, Style: Style{Size: 14}, Width: fit, Justify: true, Spans: EncodeSpans(chip)})
	if w := j.Lines[0].Width; len(j.Lines) > 1 && math.Abs(float64(w-fit)) > 0.01 {
		t.Errorf("a justified padded line is %v wide, not %v", w, fit)
	}
}

// TestSpanPaddingSlice checks spans padded as one inline box
// (Span.Slice), as CSS's box-decoration-break: slice: a box split into
// spans, or broken across lines, takes its padding at its ends only,
// while boxes side by side keep their own.
func TestSpanPaddingSlice(t *testing.T) {
	s := newSystem()
	const text = "See Ctrl K now"
	const pad = 6
	lay := func(width float32, spans ...Span) *Layout {
		l := s.Shape(Params{Text: text, Style: Style{Size: 14}, Width: width, Spans: EncodeSpans(spans)})
		l.EnablePaddedCarets()
		return l
	}
	x := func(l *Layout, r int) float32 {
		for _, line := range l.Lines {
			for _, g := range line.Glyphs {
				if g.Cluster == r {
					return g.X
				}
			}
		}
		t.Fatalf("no glyph of rune %d", r)
		return 0
	}
	near := func(a, b float32) bool { return math.Abs(float64(a-b)) < 0.01 }
	plain := lay(0)
	for _, c := range []struct {
		name  string
		spans []Span
		boxes int
		moves []struct{ r, by int }
	}{
		// One box whose runs differ, as a range with a color inside.
		{"split", []Span{{End: 4}, {End: 6, PaddingX: pad, Slice: true, OpenEnd: true}, {End: 8, Weight: 400, PaddingX: pad, Slice: true, OpenStart: true, OpenEnd: true}, {End: 10, PaddingX: pad, Slice: true, OpenStart: true}, {End: 14}},
			1, []struct{ r, by int }{{3, 0}, {4, pad}, {6, pad}, {8, pad}, {9, pad}, {10, 2 * pad}}},
		// Two boxes side by side.
		{"apart", []Span{{End: 4}, {End: 7, PaddingX: pad, Slice: true}, {End: 10, PaddingX: pad, Slice: true}, {End: 14}},
			2, []struct{ r, by int }{{4, pad}, {6, pad}, {7, 3 * pad}, {10, 4 * pad}}},
		// A box going on from before the text pads only its end.
		{"open", []Span{{End: 4, PaddingX: pad, Slice: true, OpenStart: true}, {End: 14}},
			0, []struct{ r, by int }{{0, 0}, {3, 0}, {4, pad}}},
	} {
		l := lay(0, c.spans...)
		want := plain.Width + 2*pad*float32(c.boxes)
		if c.name == "open" {
			want = plain.Width + pad
		}
		if !near(l.Width, want) {
			t.Errorf("%s: %v wide, want %v", c.name, l.Width, want)
		}
		for _, m := range c.moves {
			if d := x(l, m.r) - x(plain, m.r); !near(d, float32(m.by)) {
				t.Errorf("%s: rune %d moves %v, not %d", c.name, m.r, d, m.by)
			}
		}
	}
	// The carets of a split box: outside its padding at its ends, at the
	// glyphs inside it, where its runs meet too.
	split := lay(0, Span{End: 4}, Span{End: 7, PaddingX: pad, Slice: true, OpenEnd: true}, Span{End: 10, PaddingX: pad, Slice: true, OpenStart: true}, Span{End: 14})
	for _, c := range []struct{ i, by int }{{4, 0}, {5, pad}, {7, pad}, {9, pad}, {10, 2 * pad}, {11, 2 * pad}} {
		got, _, _ := split.Caret(c.i)
		want, _, _ := plain.Caret(c.i)
		if !near(got-want, float32(c.by)) {
			t.Errorf("caret %d moves %v, not %d", c.i, got-want, c.by)
		}
	}
	if r := split.Selection(4, 10); len(r) != 1 || !near(r[0].W, x(plain, 10)-x(plain, 4)+2*pad) {
		t.Errorf("the box selected is %v", r)
	}
	// Broken across lines, a box pads its start on the first and its end
	// on the last, and its runs' meeting nowhere.
	for _, spans := range [][]Span{
		{{End: 4}, {End: 14, PaddingX: pad, Slice: true}},
		{{End: 4}, {End: 6, PaddingX: pad, Slice: true, OpenEnd: true}, {End: 14, PaddingX: pad, Slice: true, OpenStart: true}},
	} {
		at := x(plain, 9) + 1
		unpadded, broken := lay(at), lay(at+pad, spans...)
		if len(unpadded.Lines) != 2 || len(broken.Lines) != 2 || broken.Lines[0].End != unpadded.Lines[0].End {
			t.Fatalf("lines %d and %d, the first to %d and %d", len(unpadded.Lines), len(broken.Lines), unpadded.Lines[0].End, broken.Lines[0].End)
		}
		for i := range broken.Lines {
			if d := broken.Lines[i].Width - unpadded.Lines[i].Width; !near(d, pad) {
				t.Errorf("%d spans: line %d is %v wider padded, not %v", len(spans), i, d, pad)
			}
		}
		second := broken.Lines[1].Start
		if d := x(broken, second) - x(unpadded, second); !near(d, 0) {
			t.Errorf("%d spans: the second line's first glyph moves %v", len(spans), d)
		}
		for i, c := range []struct {
			line, glyph int
			left        bool
			pad         float32
			closed      bool
		}{
			{0, 4, true, pad, true}, {0, len(broken.Lines[0].Glyphs) - 1, false, 0, false},
			{1, 0, true, 0, false}, {1, len(broken.Lines[1].Glyphs) - 1, false, pad, true},
		} {
			p, closed := broken.Lines[c.line].BoxEdge(spans, c.glyph, c.left)
			if p != c.pad || closed != c.closed {
				t.Errorf("%d spans, edge %d: padding %v, closed %v, want %v, %v", len(spans), i, p, closed, c.pad, c.closed)
			}
		}
	}
	// Right to left, the box's start is on its right; and a box ending in
	// a right-to-left word in a left-to-right line pads its end on the
	// line's right, after the word, not where the word starts.
	for _, c := range []struct {
		text       string
		start, end int
	}{{"שלום abc עולם", 5, 8}, {"to @سلام now", 3, 8}} {
		spans := []Span{{End: c.start}, {End: c.end, PaddingX: pad, Slice: true}, {End: len([]rune(c.text))}}
		bare := s.Shape(Params{Text: c.text, Style: Style{Size: 14}})
		l := s.Shape(Params{Text: c.text, Style: Style{Size: 14}, Spans: EncodeSpans(spans)})
		if !near(l.Width, bare.Width+2*pad) {
			t.Errorf("%q: %v wide, want %v", c.text, l.Width, bare.Width+2*pad)
		}
		line := l.Lines[0]
		first, last := -1, -1
		for i, g := range line.Glyphs {
			if g.Cluster >= c.start && g.Cluster < c.end {
				if first < 0 {
					first = i
				}
				last = i
			}
		}
		lp, lc := line.BoxEdge(spans, first, true)
		rp, rc := line.BoxEdge(spans, last, false)
		if lp != pad || rp != pad || !lc || !rc {
			t.Errorf("%q: the box's left %v %v, right %v %v", c.text, lp, lc, rp, rc)
		}
	}
}

func TestSpansAcrossParagraphs(t *testing.T) {
	s := newSystem()
	l := s.Layout(Params{Text: "ab\ncd", Style: Style{Size: 14}, Spans: EncodeSpans([]Span{{End: 1}, {End: 4, Size: 30}})})
	sizes := map[int]float32{}
	for _, line := range l.Lines {
		for _, g := range line.Glyphs {
			sizes[g.Cluster] = g.Size
		}
	}
	if sizes[0] != 14 || sizes[1] != 30 || sizes[3] != 30 || sizes[4] != 14 {
		t.Errorf("sizes by rune %v", sizes)
	}
}

// TestDigitFeatures picks proportional or tabular figures of the system's
// font, where it has both.
func TestDigitFeatures(t *testing.T) {
	s := newSystem()
	width := func(features string) float32 {
		return s.Layout(Params{Text: "1111111111", Style: Style{Size: 40, Features: features}}).Width
	}
	tabular, proportional := width("tnum"), width("pnum")
	if tabular == proportional {
		t.Skip("the system's font has digits of one kind")
	}
	if proportional >= tabular {
		t.Errorf("proportional ones are %v wide, tabular ones %v", proportional, tabular)
	}
}

// TestFontListFallback draws what the first family of a list lacks with
// the next family that has it, before the system's choice.
func TestFontListFallback(t *testing.T) {
	second := map[string]string{"windows": "MS Gothic", "darwin": "Hiragino Mincho ProN", "linux": "Noto Serif CJK JP"}[runtime.GOOS]
	if second == "" {
		// Browsers fall back within a list themselves (package text's
		// canvas engine), and their fonts vary.
		t.Skip("no font of another family to fall back to on " + runtime.GOOS)
	}
	s := newSystem()
	if err := s.RegisterFont(goregular.TTF, "MyGo Latin"); err != nil {
		t.Fatal(err)
	}
	// drawn tells fonts apart by what they draw, as engines may make a
	// Font of one face for each family list.
	drawn := func(text, family string, rune int) [4]float32 {
		for _, g := range s.Layout(Params{Text: text, Style: Style{Size: 20, Family: family}}).Lines[0].Glyphs {
			if g.Cluster == rune {
				return [4]float32{float32(g.ID), g.Advance, g.Font.Ascent, g.Font.Descent}
			}
		}
		return [4]float32{}
	}
	want := drawn("日", second, 0)
	// Without a font that has it, engines draw a missing glyph: 0, or one
	// of Pango's PANGO_GLYPH_UNKNOWN_FLAG.
	if id := uint32(want[0]); id == 0 || id&0x10000000 != 0 || want == drawn("日", "MyGo Latin", 0) {
		t.Skipf("%s is missing, or what the system falls back to", second)
	}
	list := "MyGo Latin, " + second
	if got := drawn("A日", list, 1); got != want {
		t.Errorf("日 in %q is not drawn with %s", list, second)
	}
	if drawn("A日", list, 0) != drawn("A", "MyGo Latin", 0) {
		t.Errorf("A in %q is not drawn with MyGo Latin", list)
	}
}

// TestFontsOfManySizes lets go of the fonts of sizes once they are many,
// as with an animated size, and draws on.
func TestFontsOfManySizes(t *testing.T) {
	s := newSystem()
	f, ok := s.engine().(fontForgetter)
	if !ok {
		t.Skip("the engine keeps no fonts")
	}
	for i := range 2 * maxFonts {
		l := s.Layout(Params{Text: "Hi", Style: Style{Size: 10 + float32(i)/10}})
		g := l.Lines[0].Glyphs[0]
		img := s.Glyph(g.Font, g.ID, 1, 0, 0, false, true)
		if !img.OK && s.Full() {
			s.MakeRoom() // as frames do once the atlas fills
			img = s.Glyph(g.Font, g.ID, 1, 0, 0, false, true)
		}
		if !img.OK {
			t.Fatalf("no glyph at size %v", g.Size)
		}
		s.EndFrame()
		if n := f.fontCount(); n > maxFonts {
			t.Fatalf("%d fonts after a frame", n)
		}
	}
}

// TestLayoutKeptAcrossFontFlush draws a layout kept while the System lets
// go of its fonts, as a cross-fade draws the text it fades out (#982): its
// fonts still draw it as before.
func TestLayoutKeptAcrossFontFlush(t *testing.T) {
	s := newSystem()
	f, ok := s.engine().(fontForgetter)
	if !ok {
		t.Skip("the engine keeps no fonts")
	}
	kept := s.Layout(Params{Text: "Saved", Style: Style{Size: 13}})
	before := layoutInk(t, s, kept)
	for i := 0; f.fontCount() <= maxFonts; i++ {
		s.Layout(Params{Text: "Hi", Style: Style{Size: 20 + float32(i)/10}})
	}
	s.EndFrame()
	if f.fontCount() != 0 {
		t.Fatalf("%d fonts after letting go of them", f.fontCount())
	}
	// The fonts nothing refers to are released.
	runtime.GC()
	s.EndFrame()
	if after := layoutInk(t, s, kept); after != before {
		t.Fatalf("the kept layout draws %d of ink, %d before", after, before)
	}
}

// layoutInk draws a layout's glyphs and returns their coverage.
func layoutInk(t *testing.T, s *System, l *Layout) int {
	t.Helper()
	ink := 0
	for _, g := range l.Lines[0].Glyphs {
		img := s.Glyph(g.Font, g.ID, 2, 0, 0, false, true)
		if !img.OK && s.Full() {
			s.MakeRoom()
			img = s.Glyph(g.Font, g.ID, 2, 0, 0, false, true)
		}
		if !img.OK || img.inColor() {
			t.Fatalf("glyph %v: %+v", g.ID, img)
		}
		for y := range int(img.H) {
			for x := range int(img.W) {
				ink += int(s.MaskAtlas.Pix[(int(img.Y)+y)*s.MaskAtlas.W+int(img.X)+x])
			}
		}
	}
	return ink
}

// releasingEngine gives its Fonts native fonts, numbered, and records
// which it released, as the system's engines release theirs.
type releasingEngine struct {
	stubEngine
	nativeFonts
	made     uintptr
	released map[uintptr]bool
}

func (e *releasingEngine) font(style Style) *Font {
	f := e.stubEngine.font(style)
	if f.native == 0 {
		e.made++
		f.native = e.made
		e.own(f)
	}
	return f
}

func (e *releasingEngine) shape(text []rune, style Style, spans []Span, width float32, rtl, wholeWords bool) []shapedLine {
	e.font(style) // the stub's shape finds it among its fonts
	return e.stubEngine.shape(text, style, spans, width, rtl, wholeWords)
}

func (e *releasingEngine) fontCount() int { return len(e.fonts) }

func (e *releasingEngine) forgetFonts() { clear(e.fonts) }

func (e *releasingEngine) releaseFonts() {
	e.releaseDead(func(native uintptr) { e.released[native] = true })
}

// TestFontOfKeptLayoutOutlivesFlush keeps a layout while the System lets
// go of its fonts (#982): the native font of the layout's Font stays for
// as long as the layout refers to it, and goes after, as the others do.
func TestFontOfKeptLayoutOutlivesFlush(t *testing.T) {
	s := newSystem()
	e := &releasingEngine{released: map[uintptr]bool{}}
	s.eng = e
	kept := s.Layout(Params{Text: "Saved", Style: Style{Size: 13}})
	native := kept.Lines[0].Glyphs[0].Font.native
	for i := 0; e.fontCount() <= maxFonts; i++ {
		s.Layout(Params{Text: "Hi", Style: Style{Size: 20 + float32(i)/10}})
	}
	s.EndFrame()
	if e.fontCount() != 0 || len(e.released) != 0 {
		t.Fatalf("%d fonts kept, %d released as the System let go of them", e.fontCount(), len(e.released))
	}
	wait.Until(t, "the fonts nothing refers to released", func() bool {
		runtime.GC()
		s.EndFrame()
		return len(e.released) == int(e.made)-1
	})
	if e.released[native] {
		t.Fatal("the font of the kept layout was released")
	}
	if got := kept.Lines[0].Glyphs[0].Font.native; got != native {
		t.Fatalf("the kept layout's font is %d, was %d", got, native)
	}
	runtime.KeepAlive(kept)
	wait.Until(t, "the kept layout's font released", func() bool {
		runtime.GC()
		s.EndFrame()
		return e.released[native]
	})
}

// closingEngine is a releasingEngine that closes, as the system's engines
// do (engineCloser), recording in rec, which the cleanup goroutines that
// close it and release its fonts write.
type closingEngine struct {
	releasingEngine
	rec *closeRecord
}

type closeRecord struct {
	mu       sync.Mutex
	closed   bool
	closes   int
	released map[uintptr]bool
}

func (r *closeRecord) release(native uintptr) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.released[native] = true
}

func (r *closeRecord) read() (closed bool, released map[uintptr]bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.closed, maps.Clone(r.released)
}

func (e *closingEngine) releaseFonts() { e.releaseDead(e.rec.release) }

func (e *closingEngine) close() {
	e.forgetFonts()
	e.closeFonts(e.rec.release)
	e.rec.mu.Lock()
	e.rec.closed = true
	e.rec.closes++
	e.rec.mu.Unlock()
}

// TestSystemCloseClosesEngineAtOnce closes a System New made, as package
// ui does with the text systems of ended Testers it doesn't keep: its
// engine closes as CloseEngine returns, on the caller's goroutine, and once
// however many times CloseEngine is called.
func TestSystemCloseClosesEngineAtOnce(t *testing.T) {
	rec := &closeRecord{released: map[uintptr]bool{}}
	s := New()
	s.start(&closingEngine{rec: rec})
	s.Layout(Params{Text: "Hi", Style: Style{Size: 13}})
	s.CloseEngine()
	if closed, _ := rec.read(); !closed {
		t.Fatal("the engine didn't close as CloseEngine returned")
	}
	s.CloseEngine()
	rec.mu.Lock()
	defer rec.mu.Unlock()
	if rec.closes != 1 {
		t.Fatalf("the engine closed %d times; want once", rec.closes)
	}
}

// TestFontCleanupsAllocateNothing finds Fonts unreachable as the
// runtime's cleanup goroutines do (deadFonts.add), with the engine open
// and once it closed through CloseEngine: noting their native fonts
// allocates nothing, in the room own made for them, as these goroutines
// may run while a Tester counts a frame's allocations, which
// testing.AllocsPerRun counts for the whole process.
func TestFontCleanupsAllocateNothing(t *testing.T) {
	var n nativeFonts
	fonts := make([]*Font, 200)
	for i := range fonts {
		fonts[i] = &Font{native: uintptr(i + 1)}
		n.own(fonts[i])
	}
	d := n.dead
	// 50 Fonts at a time, which AllocsPerRun finds twice: any allocation
	// counts.
	var found uintptr
	add := func() {
		for range 50 {
			found++
			d.add(found)
		}
	}
	if a := testing.AllocsPerRun(1, add); a != 0 {
		t.Errorf("%v allocations for 50 Fonts found unreachable", a)
	}
	n.releaseLater()
	n.closeFonts(func(uintptr) {})
	if a := testing.AllocsPerRun(1, add); a != 0 {
		t.Errorf("%v allocations for 50 Fonts found unreachable once the engine closed", a)
	}
	// What add noted was none of the Fonts': they go now, for real.
	d.mu.Lock()
	d.live += int(found)
	d.native = d.native[:0]
	d.mu.Unlock()
	fonts = nil
	wait.Until(t, "the Fonts found unreachable", func() bool {
		runtime.GC()
		d.mu.Lock()
		defer d.mu.Unlock()
		return d.live == 0
	})
	releaseClosedFonts()
}

// TestClosedEngineFontsWaitForTheNextSystem closes the engine of a
// System New made through CloseEngine, as package ui does with the text
// systems of ended Testers it doesn't keep, while a layout keeps one of
// its Fonts: the native font isn't released on the cleanup goroutine that
// finds the Font unreachable (a call into the system allocates), but as
// the next System is made.
func TestClosedEngineFontsWaitForTheNextSystem(t *testing.T) {
	rec := &closeRecord{released: map[uintptr]bool{}}
	var d *deadFonts
	var native uintptr
	var kept *Layout
	func() {
		s, e := New(), &closingEngine{rec: rec}
		s.start(e)
		kept = s.Layout(Params{Text: "Kept", Style: Style{Size: 13}})
		native = kept.Lines[0].Glyphs[0].Font.native
		d = e.dead
		s.CloseEngine()
	}()
	if closed, released := rec.read(); !closed || released[native] {
		t.Fatalf("closed %v, the kept layout's font released %v", closed, released[native])
	}
	runtime.KeepAlive(kept)
	kept = nil
	wait.Until(t, "the kept layout's Font found unreachable", func() bool {
		runtime.GC()
		d.mu.Lock()
		defer d.mu.Unlock()
		return d.live == 0
	})
	if _, released := rec.read(); released[native] {
		t.Fatal("the font was released on the cleanup goroutine that found it unreachable")
	}
	New()
	if _, released := rec.read(); !released[native] {
		t.Fatal("the next System made didn't release the font")
	}
	closedFonts.mu.Lock()
	defer closedFonts.mu.Unlock()
	if slices.Contains(closedFonts.engines, d) {
		t.Fatal("the closed engine's fonts are still waited for, all released")
	}
}

// TestNewSystemClosesEngine drops a System New made, as a Tester's
// window does (#1902): its engine closes once the System is unreachable,
// and the native fonts of its Fonts go with it, or once nothing refers to
// them, those it forgot before as those it held; a layout kept past the
// System keeps its Font's until it goes too.
func TestNewSystemClosesEngine(t *testing.T) {
	rec := &closeRecord{released: map[uintptr]bool{}}
	var kept *Layout
	var made int
	func() {
		s, e := New(), &closingEngine{rec: rec}
		s.start(e)
		defer func() { made = int(e.made) }()
		kept = s.Layout(Params{Text: "Kept", Style: Style{Size: 13}})
		for i := 0; e.fontCount() <= maxFonts; i++ {
			s.Layout(Params{Text: "Hi", Style: Style{Size: 20 + float32(i)/10}})
		}
		s.EndFrame()
		// A font the engine holds as it closes.
		s.Layout(Params{Text: "Held", Style: Style{Size: 14}})
	}()
	native := kept.Lines[0].Glyphs[0].Font.native
	wait.Until(t, "the engine of the unreachable System closed", func() bool {
		runtime.GC()
		closed, _ := rec.read()
		return closed
	})
	wait.Until(t, "the fonts nothing refers to released", func() bool {
		runtime.GC()
		_, released := rec.read()
		return len(released) == made-1
	})
	if _, released := rec.read(); released[native] {
		t.Fatal("the font of the layout kept past its System was released")
	}
	runtime.KeepAlive(kept)
	wait.Until(t, "the kept layout's font released", func() bool {
		runtime.GC()
		_, released := rec.read()
		return released[native]
	})
}

// TestNewSystemsUnreachable drops Systems New made that laid out text and
// rasterized glyphs with the system's engine: each becomes unreachable,
// and its cleanup closes the engine, which must not refer to it (#1902);
// a layout kept past its System keeps its Fonts.
func TestNewSystemsUnreachable(t *testing.T) {
	var systems []weak.Pointer[System]
	var kept []*Layout
	for range 8 {
		s := New()
		l := s.Layout(Params{Text: "Hello, world", Style: Style{Size: 13}})
		g := l.Lines[0].Glyphs[0]
		s.Glyph(g.Font, g.ID, 2, 0, 0, false, true)
		systems = append(systems, weak.Make(s))
		kept = append(kept, l)
	}
	wait.Until(t, "the Systems New made unreachable", func() bool {
		runtime.GC()
		return !slices.ContainsFunc(systems, func(w weak.Pointer[System]) bool { return w.Value() != nil })
	})
	for _, l := range kept {
		if f := l.Lines[0].Glyphs[0].Font; f == nil || f.Ascent <= 0 {
			t.Fatalf("the font of a layout kept past its System is %+v", f)
		}
	}
}

// TestPlacement checks that glyphs go to the positions within a pixel the
// system's text stack draws them at, and baselines to its whole pixels:
// Core Graphics' two positions a pixel at 26 pixels an em, left of the pen,
// and baselines down to the next pixel; GSK's four positions a pixel, the
// nearest to the pen, and baselines on the nearest pixel, or whole pixels
// and baselines up to the pixel where metrics are hinted, as GTK 3.
func TestPlacement(t *testing.T) {
	s := newSystem()
	l := s.Layout(Params{Text: "l", Style: Style{Size: 13}})
	g := l.Lines[0].Glyphs[0]
	at := func(x float32) GlyphImage { return s.Glyph(g.Font, g.ID, 2, x, 0, false, true) }
	same := func(a, b GlyphImage) bool { return a.X == b.X && a.Y == b.Y && a.Left == b.Left }
	switch runtime.GOOS {
	case "darwin":
		if !same(at(10), at(10.49)) || same(at(10), at(10.5)) {
			t.Error("not two positions a pixel")
		}
		if b := s.Baseline(20.01); b != 21 {
			t.Errorf("baseline 20.01 drawn at %v", b)
		}
	case "linux":
		if !same(at(10), at(10.12)) || same(at(10), at(10.13)) || !same(at(10.13), at(10.37)) || same(at(10.37), at(10.38)) {
			t.Error("not four positions a pixel")
		}
		if b := s.Baseline(20.49); b != 20 {
			t.Errorf("baseline 20.49 drawn at %v", b)
		}
		if b := s.Baseline(20.5); b != 21 {
			t.Errorf("baseline 20.5 drawn at %v", b)
		}
		// Where metrics are hinted, Pango rounds glyph positions to the
		// nearest whole pixel, as GTK 3.
		s.SetFontRendering("gray", "slight", "", true)
		g = s.Layout(Params{Text: "l", Style: Style{Size: 13}}).Lines[0].Glyphs[0]
		if !same(at(10), at(10.49)) || same(at(10), at(10.5)) {
			t.Error("not whole pixels where metrics are hinted")
		}
		if b := s.Baseline(20.9); b != 20 {
			t.Errorf("baseline 20.9 drawn at %v where metrics are hinted", b)
		}
	case "windows":
		if b := s.Baseline(20.6); b != 21 {
			t.Errorf("baseline 20.6 drawn at %v", b)
		}
	}
}

// TestDecorate checks underlines and strikethroughs: below and above the
// baseline, at least a fraction of a pixel thick, from the text's start,
// on whole pixels with a thickness of the app's, and on macOS where AppKit draws them for the system font at 13 points,
// skipping the ink of descenders.
func TestDecorate(t *testing.T) {
	s := newSystem()
	l := s.Layout(Params{Text: "Hello", Style: Style{Size: 13}})
	under := s.Decorate(l, 0, 0, len(l.Lines[0].Glyphs), 0, 0, 1, Underline, LineStyle{})
	strike := s.Decorate(l, 0, 0, len(l.Lines[0].Glyphs), 0, 0, 1, Strikethrough, LineStyle{})
	if len(under) != 1 || len(strike) != 1 {
		t.Fatalf("%d underlines, %d strikethroughs", len(under), len(strike))
	}
	base := s.Baseline(l.Lines[0].Baseline)
	u, st := under[0], strike[0]
	if u.Top < base || u.Bottom <= u.Top || st.Bottom > base || st.Bottom <= st.Top || u.X0 > 1 || u.X1 < l.Width-1 {
		t.Errorf("underline %+v, strikethrough %+v, baseline %v, width %v", u, st, base, l.Width)
	}
	// Lines of a thickness of the app's cover whole pixels, wherever the
	// text is.
	for _, scale := range []float32{1, 1.5} {
		for _, d := range []Decoration{Underline, Strikethrough} {
			for _, st := range s.Decorate(l, 0, 0, len(l.Lines[0].Glyphs), 0, 0.3, scale, d, LineStyle{Thick: 3}) {
				if st.Bottom-st.Top != float32(math.Round(float64(3*scale))) || st.Top != float32(math.Floor(float64(st.Top))) {
					t.Errorf("a line 3 DIPs thick at scale %v: %+v", scale, st)
				}
			}
		}
	}
	if runtime.GOOS == "darwin" {
		if u.Top != base+1 || u.Bottom != base+2 || st.Top != base-4 || st.Bottom != base-3 {
			t.Errorf("underline %+v, strikethrough %+v from baseline %v", u, st, base)
		}
		l = s.Layout(Params{Text: "gypsy", Style: Style{Size: 24}})
		if n := len(s.Decorate(l, 0, 0, len(l.Lines[0].Glyphs), 0, 0, 2, Underline, LineStyle{})); n < 3 {
			t.Errorf("an underline of gypsy in %d pieces", n)
		}
	}
	// A solid underline stays whole through descenders, where the
	// underline is, on every system.
	l = s.Layout(Params{Text: "gypsy/url", Style: Style{Size: 24}})
	solid := s.Decorate(l, 0, 0, len(l.Lines[0].Glyphs), 0, 0, 2, SolidUnderline, LineStyle{})
	plain := s.Decorate(l, 0, 0, len(l.Lines[0].Glyphs), 0, 0, 2, Underline, LineStyle{})
	if len(solid) != 1 || len(plain) == 0 || solid[0].Top != plain[0].Top || solid[0].Bottom != plain[0].Bottom {
		t.Errorf("solid underline %+v, underline %+v", solid, plain)
	}
}

// TestUnderlineOffset checks text-underline-offset: the top of the
// underline that many DIPs below the baseline, on a whole pixel, as thick
// as without it, a strikethrough where it was, and an underline low
// enough to clear the descenders skipping none of them.
func TestUnderlineOffset(t *testing.T) {
	s := newSystem()
	l := s.Layout(Params{Text: "Hello", Style: Style{Size: 13}})
	n := len(l.Lines[0].Glyphs)
	// Solid underlines, which Core Text does not cut where they cross the
	// ink of the glyphs at their offset: where they are is the same.
	for _, scale := range []float32{1, 1.5, 2} {
		for _, y := range []float32{0, 0.3} {
			base := s.Baseline((y + l.Lines[0].Baseline) * scale)
			plain := s.Decorate(l, 0, 0, n, 0, y, scale, SolidUnderline, LineStyle{})
			for _, off := range []float32{0, 4, -3} {
				under := s.Decorate(l, 0, 0, n, 0, y, scale, SolidUnderline, LineStyle{Offset: off, HasOffset: true})
				if len(under) != len(plain) || len(under) == 0 {
					t.Fatalf("scale %v, offset %v: %d strokes, %d without", scale, off, len(under), len(plain))
				}
				want := base + float32(math.Round(float64(off*scale)))
				for k, st := range under {
					if st.Top != want || st.Bottom-st.Top != plain[k].Bottom-plain[k].Top || st.X0 != plain[k].X0 || st.X1 != plain[k].X1 {
						t.Errorf("scale %v, y %v, offset %v: %+v, want top %v as thick as %+v", scale, y, off, st, want, plain[k])
					}
				}
				thick := s.Decorate(l, 0, 0, n, 0, y, scale, SolidUnderline, LineStyle{Thick: 2, Offset: off, HasOffset: true})
				if thick[0].Top != want || thick[0].Bottom != want+float32(math.Round(float64(2*scale))) {
					t.Errorf("scale %v, offset %v, 2 thick: %+v, want top %v", scale, off, thick[0], want)
				}
			}
			strike := s.Decorate(l, 0, 0, n, 0, y, scale, Strikethrough, LineStyle{})
			moved := s.Decorate(l, 0, 0, n, 0, y, scale, Strikethrough, LineStyle{Offset: 4, HasOffset: true})
			if len(strike) != len(moved) || len(strike) > 0 && strike[0] != moved[0] {
				t.Errorf("an offset moved a strikethrough: %+v, was %+v", moved, strike)
			}
		}
	}
	if runtime.GOOS == "darwin" {
		// An underline skipping ink skips the glyphs where its offset puts
		// it: through the letters, it is cut.
		ls := LineStyle{Offset: -3, HasOffset: true}
		var cut, whole float32
		for _, st := range s.Decorate(l, 0, 0, n, 0, 0, 2, Underline, ls) {
			cut += st.X1 - st.X0
		}
		for _, st := range s.Decorate(l, 0, 0, n, 0, 0, 2, SolidUnderline, ls) {
			whole += st.X1 - st.X0
		}
		if cut >= whole {
			t.Errorf("an underline through Hello is %v wide, as wide as a solid one, %v", cut, whole)
		}
		// Below the descenders, an underline skipping ink is whole.
		l = s.Layout(Params{Text: "gypsy", Style: Style{Size: 24}})
		if n := len(s.Decorate(l, 0, 0, len(l.Lines[0].Glyphs), 0, 0, 2, Underline, LineStyle{Offset: 10, HasOffset: true})); n != 1 {
			t.Errorf("an underline of gypsy 10 points down in %d pieces", n)
		}
	}
}

func TestLangRuns(t *testing.T) {
	for _, c := range []struct {
		text, base string
		spans      []Span
		want       []langRun
	}{
		{"abc 直", "", nil, nil},
		{"abc 直", "zh-Hans", nil, nil},
		{"abc", "en", nil, nil},
		// Han characters, and their punctuation, in a language that does
		// not write them keep the engine's own language.
		{"ab直骨。c", "en", nil, []langRun{{2, 5, ""}}},
		{"ab直c", "en", []Span{{End: 2}, {End: 3, Lang: "ja"}}, []langRun{{2, 3, "ja"}}},
		{"ab直c", "", []Span{{End: 1, Lang: "fr"}}, []langRun{{0, 1, "fr"}}},
		{"直直", "ja", []Span{{End: 1, Lang: "zh-Hans"}}, []langRun{{0, 1, "zh-Hans"}}},
		{"a直", "", []Span{{End: 2, Lang: "en"}}, []langRun{{0, 1, "en"}}},
	} {
		if got := langRuns([]rune(c.text), c.base, c.spans); !slices.Equal(got, c.want) {
			t.Errorf("langRuns(%q, %q, %+v) = %+v, want %+v", c.text, c.base, c.spans, got, c.want)
		}
	}
	// The Han characters langRuns leaves in the engine's own language.
	for _, c := range []struct {
		text, base string
		spans      []Span
		want       []langRun
	}{
		{"abc", "", nil, nil},
		{"直", "zh-Hans", nil, nil},
		{"ab直骨。c", "", nil, []langRun{{2, 5, ""}}},
		{"ab直骨。c", "en", nil, []langRun{{2, 5, ""}}},
		{"直 直", "en", nil, []langRun{{0, 1, ""}, {2, 3, ""}}},
		{"ab直c直", "en", []Span{{End: 2}, {End: 3, Lang: "ja"}}, []langRun{{4, 5, ""}}},
		{"直直", "ja", []Span{{End: 1, Lang: "fr"}}, []langRun{{0, 1, ""}}},
	} {
		if got := userHanRuns([]rune(c.text), c.base, c.spans); !slices.Equal(got, c.want) {
			t.Errorf("userHanRuns(%q, %q, %+v) = %+v, want %+v", c.text, c.base, c.spans, got, c.want)
		}
	}
	for _, c := range []struct {
		locale    string
		preferred []string
		want      string
	}{
		{"en-US", []string{"en-US", "zh-Hans-CN"}, "zh-Hans-CN"},
		{"en-US", []string{"en-GB", "ja-JP", "zh-Hans-CN"}, "ja-JP"},
		{"en-US", []string{"en-US"}, ""},
		{"en-US", nil, ""},
		{"zh-CN", []string{"en-US", "ja-JP"}, ""},
		{"en-US", []string{"en-US", "zh-Hant-TW", "zh-Hans-CN"}, "zh-Hant-TW"},
		{"en-GB", []string{"en-GB", "ko-KR", "ja-JP"}, "ko-KR"},
		{"de-DE", []string{"fr-FR", "ja", "zh-Hans"}, "ja"},
		{"ja-JP", []string{"en-US", "zh-Hans-CN"}, ""},
	} {
		if got := userHanLanguage(c.locale, c.preferred); got != c.want {
			t.Errorf("userHanLanguage(%q, %q) = %q, want %q", c.locale, c.preferred, got, c.want)
		}
	}
	for _, s := range [][]uint16{nil, {0}, {0, 0}} {
		if got := splitMultiString(s); got != nil {
			t.Errorf("splitMultiString(%v) = %q", s, got)
		}
	}
	for _, c := range []struct {
		list string
		want []string
	}{
		{"en-US\x00zh-Hans-CN\x00\x00", []string{"en-US", "zh-Hans-CN"}},
		{"en-US\x00\x00\x00\x00", []string{"en-US"}},
		{"ja-JP\x00ko", []string{"ja-JP", "ko"}},
	} {
		if got := splitMultiString(utf16.Encode([]rune(c.list))); !slices.Equal(got, c.want) {
			t.Errorf("splitMultiString(%q) = %q, want %q", c.list, got, c.want)
		}
	}
}

// Windows lists the user's display languages apart from the languages of
// their profile: English Windows with Simplified Chinese second among the
// languages of Settings, without its language pack, has en-US alone for
// the first and en-US and zh-Hans-CN for the second (#1479). Han
// characters take the first list's first language that writes them, else
// the second's, and a list is read only when needed.
func TestResolveUserHanLanguage(t *testing.T) {
	for _, c := range []struct {
		locale       string
		ui, profile  []string
		want         string
		readsUI      bool
		readsProfile bool
	}{
		// #1479: the display languages have no Chinese, the profile has.
		{"en-US", []string{"en-US"}, []string{"en-US", "zh-Hans-CN"}, "zh-Hans-CN", true, true},
		// #1454: the display languages have Chinese already.
		{"en-US", []string{"en-US", "zh-Hans-CN"}, []string{"en-US", "ja-JP", "zh-Hans-CN"}, "zh-Hans-CN", true, false},
		{"en-US", nil, []string{"en-GB", "zh-Hant-TW", "zh-Hans-CN"}, "zh-Hant-TW", true, true},
		{"en-US", []string{"en-US"}, []string{"en-US", "ja-JP", "zh-Hans-CN"}, "ja-JP", true, true},
		{"en-US", []string{"en-US"}, []string{"en-US", "ko-KR", "ja-JP"}, "ko-KR", true, true},
		// No list has a language writing Han characters, or none is read.
		{"en-US", []string{"en-US"}, []string{"en-US", "fr-FR"}, "", true, true},
		{"en-US", nil, nil, "", true, true},
		// A locale writing Han characters reads no list.
		{"zh-CN", []string{"en-US"}, []string{"en-US", "ja-JP"}, "", false, false},
		{"ja-JP", nil, []string{"en-US", "zh-Hans-CN"}, "", false, false},
	} {
		var readUI, readProfile bool
		got := resolveUserHanLanguage(c.locale,
			func() []string { readUI = true; return c.ui },
			func() []string { readProfile = true; return c.profile })
		if got != c.want || readUI != c.readsUI || readProfile != c.readsProfile {
			t.Errorf("resolveUserHanLanguage(%q, %q, %q) = %q, reading the display languages %v and the profile's %v; want %q, %v and %v",
				c.locale, c.ui, c.profile, got, readUI, readProfile, c.want, c.readsUI, c.readsProfile)
		}
	}
	if got := resolveUserHanLanguage("en-US"); got != "" {
		t.Errorf("resolveUserHanLanguage without lists = %q", got)
	}
	for lang, want := range map[string]bool{"zh-Hant": true, "ja_JP": true, "ko": true, "yue": true, "en": false, "vi": false, "": false} {
		if writesHan(lang) != want {
			t.Errorf("writesHan(%q) = %v", lang, !want)
		}
	}
}

// TestSetLanguage holds the system's language to a new generation of
// layouts, which the layouts of text without a language are made anew in.
func TestSetLanguage(t *testing.T) {
	s := newSystem()
	p := Params{Text: "abc", Style: Style{Size: 14}}
	before, gen := s.Layout(p), s.Generation()
	s.SetLanguage("ja")
	if s.Generation() == gen || s.Language() != "ja" {
		t.Fatal("SetLanguage kept the generation")
	}
	after := s.Layout(p)
	if after == before || after.Params != p {
		t.Errorf("the layout of text without a language was kept, or took other parameters: %+v", after.Params)
	}
	gen = s.Generation()
	s.SetLanguage("ja")
	if s.Generation() != gen {
		t.Error("the same language made a new generation")
	}
}

// A flex item gives text exactly the width of its unconstrained layout.
// That width sums advances in float32, which may round below the
// engine's own line width: on Core Text, 20pt semibold "Action required:
// Complete your Artifact Signing identity validation" measured 599.78
// and wrapped its last word at that width.
func TestLayoutAtMeasuredWidth(t *testing.T) {
	s := Shared()
	texts := []string{
		"Action required: Complete your Artifact Signing identity validation",
		"The quick brown fox jumps over the lazy dog",
		"Settings and Privacy",
		"Welcome back, your inbox is up to date",
	}
	for _, text := range texts {
		for _, weight := range []int{400, 500, 600, 700} {
			for size := float32(10); size <= 32; size += 0.5 {
				p := Params{Text: text, Style: Style{Size: size, Weight: weight}}
				p.Width = s.Layout(p).Width
				if l := s.Layout(p); len(l.Lines) != 1 {
					t.Errorf("%q, weight %d, size %g: at measured width %g, %d lines", text, weight, size, p.Width, len(l.Lines))
				}
			}
		}
	}
}

// TestLayoutUnwrappedAtWidths checks that a text laid out at widths its
// lines fit in is shaped once for every width, and lays out as it would at
// each, its lines where its alignment puts them.
func TestLayoutUnwrappedAtWidths(t *testing.T) {
	style := Style{Size: 14}
	for _, c := range []struct {
		name   string
		p      Params
		shares bool
	}{
		{"label", Params{Text: "Forest in the rain", Style: style}, true},
		{"lines", Params{Text: "Forest\nin the rain\n", Style: style}, true},
		{"indented", Params{Text: "Forest in the rain", Style: style, Indent: 12}, true},
		{"spans", Params{Text: "Forest in the rain", Style: style, Spans: EncodeSpans([]Span{{End: 6, Weight: 700}, {End: 18}})}, true},
		{"right to left", Params{Text: "שלום עולם", Style: style}, true},
		{"right to left at the end", Params{Text: "שלום עולם", Style: style, Align: End}, true},
		{"centered", Params{Text: "Forest in the rain", Style: style, Align: Center}, true},
		{"centered lines", Params{Text: "Forest\nin the rain", Style: style, Align: Center, Indent: 8}, true},
		{"at the right", Params{Text: "Forest in the rain", Style: style, Align: Right}, true},
		{"centered, not wrapped", Params{Text: "Forest in the rain, and the sea", Style: style, Align: Center, NoWrap: true}, true},
		{"no wrap", Params{Text: "Forest in the rain, and the sea", Style: style, NoWrap: true}, true},
		{"justified", Params{Text: "Forest in the rain", Style: style, Justify: true}, true},
		{"cut", Params{Text: "Forest in the rain", Style: style, MaxLines: 1}, false},
		{"wrapping", Params{Text: "Forest in the rain, and the sea at dusk", Style: style}, false},
	} {
		t.Run(c.name, func(t *testing.T) {
			// From the layout at the width before, as a box resizing lays
			// its text out, and from the text's unwrapped layout.
			for _, unwrapped := range []bool{false, true} {
				s := newSystem()
				if unwrapped {
					s.Layout(unwrappedParams(c.p))
				}
				var last *Layout
				var n uint64
				for _, w := range []float32{400, 300, 250.5, 200, 180} {
					p := c.p
					p.Width = w
					made := s.LayoutsMade()
					got := s.LayoutFrom(last, p)
					if unwrapped {
						got = s.Layout(p)
					}
					n += s.LayoutsMade() - made
					// Made anew by the same system, whose glyph IDs are the
					// same, as the browser's engine numbers glyphs as it meets
					// them.
					want := &s.layout(p).layout
					last = got
					if got.Params != p {
						t.Fatalf("at %v, the layout's parameters are %+v", w, got.Params)
					}
					if !sameLayout(got, want) {
						t.Fatalf("at %v, the layout differs from one made at that width:\n%+v\n%+v", w, got.Lines, want.Lines)
					}
					for i := range len(want.Runes) + 1 {
						gx, gy, _ := got.CaretAt(CaretPosition{Index: i})
						wx, wy, _ := want.CaretAt(CaretPosition{Index: i})
						if gx != wx || gy != wy {
							t.Fatalf("at %v, the caret at %d is at %v, %v, not %v, %v", w, i, gx, gy, wx, wy)
						}
					}
				}
				shaped := uint64(1)
				if unwrapped {
					shaped = 0
				}
				if c.shares && n != shaped {
					t.Errorf("unwrapped first %v, laid out %d times, not %d", unwrapped, n, shaped)
				}
			}
		})
	}
	// A text laid out at a width is shaped once, wrapping or not.
	s := newSystem()
	for _, p := range []Params{
		{Text: "Harbor lights at night", Style: style, Width: 40},
		{Text: "Lighthouse keepers", Style: style, Width: 400},
	} {
		made := s.LayoutsMade()
		s.Layout(p)
		if n := s.LayoutsMade() - made; n != 1 {
			t.Errorf("%q at %v laid out %d times", p.Text, p.Width, n)
		}
	}
}

// sameLayout reports whether a and b place the same glyphs on the same
// lines.
func sameLayout(a, b *Layout) bool {
	if a.Width != b.Width || a.Height != b.Height || a.Truncated != b.Truncated || !slices.Equal(a.Runes, b.Runes) || len(a.Lines) != len(b.Lines) {
		return false
	}
	for i := range a.Lines {
		x, y := &a.Lines[i], &b.Lines[i]
		if x.X != y.X || x.Y != y.Y || x.Width != y.Width || x.Height != y.Height || x.Baseline != y.Baseline ||
			x.Start != y.Start || x.End != y.End || x.RTL != y.RTL || len(x.Glyphs) != len(y.Glyphs) {
			return false
		}
		for j := range x.Glyphs {
			g, h := x.Glyphs[j], y.Glyphs[j]
			if g.ID != h.ID || g.X != h.X || g.Y != h.Y || g.Advance != h.Advance || g.Cluster != h.Cluster || g.Size != h.Size {
				return false
			}
		}
	}
	return true
}

// A layout from before SetLanguage is not realigned for another width: its
// glyphs were picked for the language before, as 直 is drawn apart in
// Japanese and in Chinese.
func TestLayoutFromShapesAnewInAnotherLanguage(t *testing.T) {
	s := newSystem()
	p := Params{Text: "直骨", Style: Style{Family: "sans-serif", Size: 16}, Width: 300}
	s.SetLanguage("ja")
	last := s.Layout(p)
	p.Width = 200
	made := s.LayoutsMade()
	if s.LayoutFrom(last, p); s.LayoutsMade() != made {
		t.Fatalf("the same language shaped anew: %d layouts made, want none", s.LayoutsMade()-made)
	}
	s.SetLanguage("zh-Hans")
	p.Width = 250
	made = s.LayoutsMade()
	if s.LayoutFrom(last, p); s.LayoutsMade() != made+1 {
		t.Fatalf("another language: %d layouts made, want one shaped anew", s.LayoutsMade()-made)
	}
}

// LayoutFrom must never alias an owned layout mutated in place by LayoutInto
// into the shared layout cache.
func TestLayoutFromIgnoresOwnedLayout(t *testing.T) {
	s := newSystem()
	owned := &Layout{}
	base := Params{Text: "BetaGamma", Style: Style{Size: 14}, Width: 300}
	s.LayoutInto(owned, base)

	// Both the alike path (realign) and the different-width path (reuseRunes)
	// must copy/shape independently rather than aliasing owned.Runes/Lines.
	alikeP := base
	alikeP.Width = 250
	cachedAlike := s.LayoutFrom(owned, alikeP)

	widestP := base
	widestP.Width = 0.01
	widestP.NoBreakWords = true
	cachedWidest := s.LayoutFrom(owned, widestP)

	// Mutate owned in place with a different string.
	s.LayoutInto(owned, Params{Text: "12345", Style: Style{Size: 14}, Width: 300})

	if got := string(cachedAlike.Runes); got != "BetaGamma" {
		t.Fatalf("cachedAlike.Runes corrupted to %q, want %q", got, "BetaGamma")
	}
	if got := string(cachedWidest.Runes); got != "BetaGamma" {
		t.Fatalf("cachedWidest.Runes corrupted to %q, want %q", got, "BetaGamma")
	}
	if len(cachedAlike.Lines) != 1 || len(cachedAlike.Lines[0].Glyphs) != len("BetaGamma") {
		t.Fatalf("cachedAlike.Lines corrupted: %d lines", len(cachedAlike.Lines))
	}
}

// TestSpanMargin checks the horizontal margins of spans (#3429): room
// between a span and what is beside it on its line, which moves the text
// after it on and which lines break to fit, but none at the start or end
// of a line, and none between spans of one box.
func TestSpanMargin(t *testing.T) {
	s := newSystem()
	const text = "See Ctrl K now"
	const m = 5
	lay := func(width float32, spans ...Span) *Layout {
		return s.Layout(Params{Text: text, Style: Style{Size: 14}, Width: width, Spans: EncodeSpans(spans)})
	}
	x := func(l *Layout, r int) float32 {
		for _, line := range l.Lines {
			for _, g := range line.Glyphs {
				if g.Cluster == r {
					return g.X
				}
			}
		}
		t.Fatalf("no glyph of rune %d", r)
		return 0
	}
	moves := func(name string, l, plain *Layout, want map[int]float32) {
		t.Helper()
		for r, by := range want {
			if d := x(l, r) - x(plain, r); math.Abs(float64(d-by)) > 0.01 {
				t.Errorf("%s: rune %d moves %v, not %v", name, r, d, by)
			}
		}
	}
	plain := lay(0)
	chip := []Span{{End: 4}, {End: 10, MarginLeft: m, MarginRight: m}, {End: 14}}
	if got := DecodeSpans(EncodeSpans(chip)); got[1].MarginLeft != m || got[1].MarginRight != m || got[0].MarginLeft != 0 {
		t.Errorf("margins read back as %+v", got)
	}
	l := lay(0, chip...)
	if d := l.Width - plain.Width; math.Abs(float64(d-2*m)) > 0.01 {
		t.Errorf("a span with margins widens the text by %v, not %v", d, 2*m)
	}
	moves("between words", l, plain, map[int]float32{0: 0, 3: 0, 4: m, 9: m, 10: 2 * m, 13: 2 * m})

	// At the start and the end of the text, which are lines', none.
	edges := []Span{{End: 3, MarginLeft: m, MarginRight: m}, {End: 11}, {End: 14, MarginLeft: m, MarginRight: m}}
	l = lay(0, edges...)
	if d := l.Width - plain.Width; math.Abs(float64(d-2*m)) > 0.01 {
		t.Errorf("spans at the text's ends widen it by %v, not %v (their inner margins)", d, 2*m)
	}
	moves("at the ends", l, plain, map[int]float32{0: 0, 3: m, 11: 2 * m})

	// Spans of one box have none between them: a margin at the box's
	// ends alone.
	box := []Span{{End: 4}, {End: 7, MarginLeft: m, Slice: true, OpenEnd: true}, {End: 10, MarginRight: m, Slice: true, OpenStart: true}, {End: 14}}
	moves("one box", lay(0, box...), plain, map[int]float32{4: m, 7: m, 10: 2 * m})

	// Wide enough for the text but not its margins, the line breaks
	// before what does not fit, and the margin before the line's end
	// goes with the line break.
	fit := x(plain, 10) + 1
	wrapped := lay(fit, chip...)
	if len(wrapped.Lines) < 2 {
		t.Fatalf("with margins at %v: %d lines", fit, len(wrapped.Lines))
	}
	for i, line := range wrapped.Lines {
		if line.Width > fit+0.01 {
			t.Errorf("line %d is %v wide, past %v", i, line.Width, fit)
		}
	}
	// "Ctrl K" starting the second line: no margin before it.
	at := x(plain, 4) + 1
	broken := lay(at, chip...)
	if len(broken.Lines) < 2 || broken.Lines[1].Start != 4 {
		t.Fatalf("at %v: %d lines, the second from %d", at, len(broken.Lines), broken.Lines[1].Start)
	}
	if g := broken.Lines[1].Glyphs[0]; g.Cluster != 4 || math.Abs(float64(g.X)) > 0.01 {
		t.Errorf("the span starting a line is at %v (rune %d), not 0", g.X, g.Cluster)
	}

	// Logical margins of a right-to-left paragraph: MarginLeft is at its
	// start, the right.
	rtl := s.Layout(Params{Text: "שלום עולם זה", Style: Style{Size: 14},
		Spans: EncodeSpans([]Span{{End: 5}, {End: 9, MarginLeft: m, MarginLogical: true}, {End: 12}})})
	rtlPlain := s.Layout(Params{Text: "שלום עולם זה", Style: Style{Size: 14}})
	moves("right to left", rtl, rtlPlain, map[int]float32{11: 0, 8: 0, 5: 0, 4: m, 0: m})
}

// A right-to-left paragraph breaks its lines, and cuts them, with its
// spans' logical margins at the sides it draws them: a line that fits
// stays whole, and none is wider than its width.
func TestSpanMarginRightToLeftWraps(t *testing.T) {
	const text = "שלום עולם זה"
	const m = 20
	for _, c := range []struct {
		name string
		span Span
		// room is what the margin takes between the words: none at the
		// start of the line.
		room float32
	}{
		{"at its start", Span{End: 4, MarginLeft: m, MarginLogical: true}, 0},
		{"at its end", Span{End: 4, MarginRight: m, MarginLogical: true}, m},
	} {
		for how, p := range map[string]Params{"wrapped": {}, "broken anywhere": {BreakAll: true}, "cut": {MaxLines: 1}} {
			p.Text, p.Style = text, Style{Size: 14}
			plain := newSystem().Layout(p).Width
			p.Spans = EncodeSpans([]Span{c.span, {End: 12}})
			lay := func(width float32) *Layout {
				// Anew: a layout kept without a width would answer for it.
				s := newSystem()
				s.UseBreakAll()
				p.Width = width
				return s.Layout(p)
			}
			fits := plain + c.room
			if l := lay(fits + 0.5); len(l.Lines) != 1 || l.Truncated {
				t.Errorf("%s, %s: %v wide in %v, it has %d lines, cut %v", c.name, how, fits, p.Width, len(l.Lines), l.Truncated)
			}
			for _, less := range []float32{1, 5, m - 1} {
				l := lay(fits - less)
				if len(l.Lines) == 1 && !l.Truncated {
					t.Errorf("%s, %s: %v wide, it is whole in %v", c.name, how, fits, p.Width)
				}
				if l.Width > p.Width+0.01 {
					t.Errorf("%s, %s: lines %v wide in %v", c.name, how, l.Width, p.Width)
				}
			}
		}
	}
}

// TestStyleNotUTF8 lays text out in a font family and a language that are
// not UTF-8, as a name cut inside a character: Core Foundation has no
// string of them, and crashes on what is made of a NULL, and DirectWrite
// lays out nothing in a language that is no tag.
func TestStyleNotUTF8(t *testing.T) {
	s := newSystem()
	for _, style := range []Style{{Size: 14, Family: "会议"[:4]}, {Size: 14, Lang: "ja\xe8"}, {Size: 14, Lang: "日本語"}} {
		if l := s.Layout(Params{Text: "abc", Style: style}); len(l.Lines) != 1 || l.Lines[0].Width <= 0 {
			t.Errorf("family %q, language %q: laid out %+v", style.Family, style.Lang, l.Lines)
		}
	}
}
