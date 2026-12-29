//go:build windows && (amd64 || arm64)

package text

import (
	"testing"
	"unsafe"
)

func circleID(f *Font) uint32 {
	if f == nil || f.native == 0 {
		return 0
	}
	unit := uint32(dottedCircle)
	var id uint16
	call(f.native, faceGetGlyphIndices, uintptr(unsafe.Pointer(&unit)), 1, uintptr(unsafe.Pointer(&id)))
	return uint32(id)
}

func assertNoDottedCirclesAndContiguous(t *testing.T, label string, l *Layout) {
	t.Helper()
	for li, line := range l.Lines {
		var x float32
		hasAdv := false
		for _, g := range line.Glyphs {
			if cid := circleID(g.Font); cid != 0 && g.ID == cid {
				t.Errorf("%s line %d: unexpected dotted circle at rune %d", label, li, g.Cluster)
			}
			if g.Advance == 0 {
				continue
			}
			if hasAdv {
				if d := g.X - x; d > 1 || d < -1 {
					t.Errorf("%s line %d: glyph of rune %d at %.2f, want %.2f", label, li, g.Cluster, g.X, x)
				}
			}
			x = g.X + g.Advance
			hasAdv = true
		}
	}
}

// Marks after a base from another font are drawn over it, without
// DirectWrite's dotted circle and the room it takes (#4671).
func TestNoDottedCircles(t *testing.T) {
	s := New()
	cases := []string{
		"(๑･ิᴗ･ิ๑)",
		"(๑･̀ㅂ･́)",
		"a\u0e34",
		"中\u0301",
		"･\u0e34\u0e49",
		"･\u0300\u0323",
		"･\u0300\u0e34",
		"a\u0301\u0e34",
		"a\u093e",
		" \u0e34",
	}
	for _, txt := range cases {
		l := s.Layout(Params{Text: txt, Style: Style{Size: 20}})
		assertNoDottedCirclesAndContiguous(t, txt, l)
		if len(l.Lines) != 1 {
			t.Fatalf("%q: got %d lines, want 1", txt, len(l.Lines))
		}
		// Ensure every zero-advance mark is placed near its base, not off the line.
		line := l.Lines[0]
		for _, g := range line.Glyphs {
			if g.Advance == 0 && g.Cluster >= 0 && g.Cluster < len(l.Runes) && isMark(l.Runes[g.Cluster]) {
				if g.X < -20 || g.X > line.Width+20 {
					t.Errorf("%q: mark at rune %d placed at %.2f outside line width %.2f", txt, g.Cluster, g.X, line.Width)
				}
			}
		}
	}
}

// Wrapped text containing cross-font combining marks drops dotted circles,
// wraps at the true post-drop widths, never splits a mark onto a new line,
// and does not mark the font's wrapWhole cache as disagreed.
func TestDottedCirclesWrapped(t *testing.T) {
	s := New()
	style := Style{Size: 20}

	// Measure true unwrapped width of "(๑･ิᴗ･ิ๑)".
	kaomoji := "(๑･ิᴗ･ิ๑)"
	unwrapped := s.Layout(Params{Text: kaomoji, Style: style})
	assertNoDottedCirclesAndContiguous(t, "unwrapped", unwrapped)

	// Wrapping at slightly more than the true unwrapped width must fit on 1 line
	// (with dotted circles, DirectWrite would have needed ~20 DIPs more and wrapped).
	fit := s.Layout(Params{Text: kaomoji, Width: unwrapped.Width + 1, Style: style})
	assertNoDottedCirclesAndContiguous(t, "fit", fit)
	if len(fit.Lines) != 1 {
		t.Errorf("%q at width %.2f (unwrapped %.2f): got %d lines, want 1", kaomoji, unwrapped.Width+1, unwrapped.Width, len(fit.Lines))
	}

	// Wrapping across narrow and medium widths must never leave dotted circles
	// or split a combining mark onto the start of the next line.
	para := "hello (๑･ิᴗ･ิ๑) world (๑･̀ㅂ･́) end"
	for _, w := range []float32{25, 45, 80, 120, 180} {
		l := s.Layout(Params{Text: para, Width: w, Style: style})
		assertNoDottedCirclesAndContiguous(t, "wrapped", l)
		for i := 1; i < len(l.Lines); i++ {
			if st := l.Lines[i].Start; st < len(l.Runes) && isMark(l.Runes[st]) {
				t.Errorf("width %.0f: line %d starts with combining mark %U at rune %d", w, i, l.Runes[st], st)
			}
		}
	}

	// Verify wrapWhole fell back cleanly without marking the font disagreed.
	s.mu.Lock()
	e := s.engine().(*dwrite)
	for k, wf := range e.wrapFonts {
		if wf.disagreed {
			t.Errorf("wrapFont %+v was marked disagreed", k)
		}
	}
	s.mu.Unlock()
}

// Standalone marks (no base) and explicit U+25CC characters keep their dotted circle,
// and an explicit U+25CC followed by a cross-font mark keeps exactly one circle.
func TestDottedCirclesKeptWhenNeeded(t *testing.T) {
	s := New()
	style := Style{Size: 20}

	countCircles := func(l *Layout) int {
		n := 0
		for _, line := range l.Lines {
			for _, g := range line.Glyphs {
				if cid := circleID(g.Font); cid != 0 && g.ID == cid {
					n++
				}
			}
		}
		return n
	}

	// Explicit U+25CC + same-font mark: must keep the explicit circle.
	explicitSame := s.Layout(Params{Text: "\u25cc\u0301", Style: style})
	if n := countCircles(explicitSame); n != 1 {
		t.Errorf(`"\u25cc\u0301": got %d dotted circles, want 1`, n)
	}

	// Explicit U+25CC + cross-font Thai mark: must keep exactly 1 circle (not 2).
	explicitCross := s.Layout(Params{Text: "\u25cc\u0e34", Style: style})
	if n := countCircles(explicitCross); n != 1 {
		t.Errorf(`"\u25cc\u0e34": got %d dotted circles, want 1`, n)
	}

	// A standalone Thai combining mark has no preceding base and keeps
	// DirectWrite's synthesized dotted circle.
	standalone := s.Layout(Params{Text: "\u0e34", Style: style})
	if len(standalone.Lines) != 1 || len(standalone.Lines[0].Glyphs) == 0 {
		t.Fatal(`standalone "\u0e34": expected glyphs`)
	}
	if n := countCircles(standalone); n != 1 {
		t.Errorf(`standalone "\u0e34": got %d dotted circles, want 1`, n)
	}
}

// Right-to-left runs with cross-font combining marks drop synthesized dotted circles
// and shift the remaining glyphs cleanly.
func TestDottedCirclesRTL(t *testing.T) {
	s := New()
	style := Style{Size: 20}
	for _, txt := range []string{"שלום\u0e34", "مرحبا\u0301", "hello שלום\u0e34 world"} {
		l := s.Layout(Params{Text: txt, Style: style})
		assertNoDottedCirclesAndContiguous(t, txt, l)
	}
}

// Tabs and inline objects beside cross-font combining marks stay contiguous with no dotted circles.
func TestDottedCirclesTabsAndObjects(t *testing.T) {
	s := New()
	s.UseTabSize()

	for _, style := range []Style{{Size: 20}, {Size: 20, TabSize: 4}} {
		for _, txt := range []string{"a\t(๑･ิᴗ･ิ๑)", "(๑･ิᴗ･ิ๑)\tabc"} {
			l := s.Layout(Params{Text: txt, Style: style})
			assertNoDottedCirclesAndContiguous(t, txt, l)
		}
	}

	// Inline object right after a kaomoji with combining marks.
	txt := "(๑･ิᴗ･ิ๑)\ufffcabc"
	runes := []rune(txt)
	objIdx := len([]rune("(๑･ิᴗ･ิ๑)"))
	spans := EncodeSpans([]Span{
		{End: objIdx},
		{End: objIdx + 1, ObjectWidth: 16, ObjectHeight: 16},
		{End: len(runes)},
	})
	l := s.Layout(Params{Text: txt, Spans: spans, Style: Style{Size: 20}})
	assertNoDottedCirclesAndContiguous(t, "inline-object", l)

	// forgetFonts must release and clear cached dotted-circle glyph indices.
	s.mu.Lock()
	e := s.engine().(*dwrite)
	if len(e.circles) == 0 {
		s.mu.Unlock()
		t.Fatal("expected e.circles cache to be populated")
	}
	e.forgetFonts()
	rem := len(e.circles)
	s.mu.Unlock()
	if rem != 0 {
		t.Errorf("forgetFonts left %d entries in e.circles", rem)
	}
}
