package editor

import (
	"bytes"
	"image/color"
	"math"
	"slices"
	"strings"
	"testing"
	"unicode"
	"unicode/utf8"

	"github.com/egoist/mygo/internal/text"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"golang.org/x/text/unicode/norm"
)

// invisibleTest is an editor of text in a white theme whose Warning, the
// color of the boxes, is pure red.
func invisibleTest(t *testing.T, text string, opts func(*State)) *editorTest {
	t.Helper()
	ct := newEditorTest(t, "", text)
	ct.st.Theme = &Theme{Background: style.RGB(255, 255, 255), Text: style.RGB(0, 0, 0), Warning: style.RGB(255, 0, 0)}
	ct.st.NoActiveLine, ct.st.NoIndentGuides = true, true
	if opts != nil {
		opts(ct.st)
	}
	ct.st.Select(0, 0)
	ct.tt.Frame()
	return ct
}

// outlined reports whether the last frame drew red where the characters
// from offset a to b show, on a line's first row: in the text engine's
// selection of them, or a column either side of their caret when it gives
// them no room.
func (ct *editorTest) outlined(a, b int) bool {
	ct.t.Helper()
	rects := ct.glyphRects(a, b)
	if len(rects) == 0 {
		r, ok := ct.st.Rect(a)
		if !ok {
			ct.t.Fatalf("offset %d doesn't show", a)
		}
		cw := ct.st.ed.view.charWidth
		rects = []ui.Rect{{X: r.X - cw, Y: r.Y, W: 2 * cw, H: r.H}}
	}
	for _, r := range rects {
		if hasColor(ct.tt.Tester, red, r.X-1, r.X+r.W+1, r.Y, r.Y+r.H) {
			return true
		}
	}
	return false
}

// drew reports whether the last frame drew a color is reports where the
// characters from offset a to b show, by the text engine's selection.
func (ct *editorTest) drew(is func(color.RGBA) bool, a, b int) bool {
	for _, r := range ct.glyphRects(a, b) {
		if hasColor(ct.tt.Tester, is, r.X, r.X+r.W, r.Y, r.Y+r.H) {
			return true
		}
	}
	return false
}

func red(c color.RGBA) bool  { return c.R > 200 && c.G < 90 && c.B < 90 }
func blue(c color.RGBA) bool { return c.B > 200 && c.R < 90 && c.G < 90 }

// hasColor reports whether the last frame of tt drew a color is reports
// in the DIPs from x0 to x1 and y0 to y1, all of it with x1 negative.
func hasColor(tt *ui.Tester, is func(color.RGBA) bool, x0, x1, y0, y1 float32) bool {
	img := tt.Image()
	s := float32(img.Bounds().Dx()) / 600
	if x1 < 0 {
		x1, y1 = float32(img.Bounds().Dx())/s, float32(img.Bounds().Dy())/s
	}
	for y := int(y0 * s); y < int(y1*s); y++ {
		for x := int(x0 * s); x <= int(x1*s); x++ {
			if is(img.RGBAAt(x, y)) {
				return true
			}
		}
	}
	return false
}

// xs are the left edges of the offsets of the first line of the text.
func (ct *editorTest) xs() []float32 {
	text, _, _ := strings.Cut(ct.st.Buffer.String(), "\n")
	var out []float32
	for i := range text + "." {
		r, _ := ct.st.Rect(i)
		out = append(out, r.X)
	}
	return out
}

// A right-to-left override shows as a space in a box and reorders nothing,
// where it used to show the rest of its line backwards (Trojan Source).
func TestBidiControlsReorderNothing(t *testing.T) {
	text := "if s == \"abc\u202edef\" { x() }"
	at := strings.Index(text, "\u202e")
	ct := invisibleTest(t, text, nil)
	xs := ct.xs()
	for i := 1; i < len(xs); i++ {
		if xs[i] < xs[i-1] {
			t.Fatalf("offset %d shows left of the one before it: %v", i, xs)
		}
	}
	r0, _ := ct.st.Rect(at)
	r1, _ := ct.st.Rect(at + len("\u202e"))
	if cw := ct.st.ed.view.charWidth; math.Abs(float64(r1.X-r0.X-cw)) > 0.5 {
		t.Fatalf("the override is %v DIPs wide, want a column, %v", r1.X-r0.X, cw)
	}
	if !ct.outlined(at, at+len("\u202e")) {
		t.Fatal("the override is not outlined")
	}
	if ct.outlined(0, at-1) {
		t.Fatal("text before it is outlined")
	}

	// Turned off, the font shows it, and the line reads backwards from
	// it; turned on again, it is boxed again.
	ct.st.NoInvisibleCharacters = true
	ct.tt.Frame()
	d, _ := ct.st.Rect(at + 3)
	e, _ := ct.st.Rect(at + 4)
	if e.X >= d.X {
		t.Fatal("with NoInvisibleCharacters, def shows left to right")
	}
	if ct.outlined(at, at+len("\u202e")) {
		t.Fatal("with NoInvisibleCharacters, the override is outlined")
	}
	ct.st.NoInvisibleCharacters = false
	ct.tt.Frame()
	if !ct.outlined(at, at+len("\u202e")) {
		t.Fatal("turned on again, the override is not outlined")
	}
}

// Zero-width spaces, controls and odd spaces are outlined; what shapes or
// varies the text around it is not.
func TestInvisibleCharactersAreOutlined(t *testing.T) {
	for _, c := range []struct {
		text, char string
		want       bool
	}{
		{"a\u200bb", "\u200b", true},
		{"a\x1bb", "\x1b", true},
		{"a\ufeffb", "\ufeff", true},
		{"a\u2066b\u2069c", "\u2066", true},
		{"a\u2028b", "\u2028", true},
		{"x \U0001F469\u200d\U0001F467 y", "\u200d", false},
		{"x \U0001F3F4\U000E0067\U000E0062\U000E0073\U000E0063\U000E0074\U000E007F y", "\U000E0067", false},
		{"a\U000E0067b", "\U000E0067", true},
		{"\u0645\u06cc\u200c\u062e\u0648\u0627\u0647\u0645", "\u200c", false}, // Persian: the non-joiner shapes the word
		{"a\u200cb", "\u200c", true},
		{"let \u0430\u200c = 1", "\u200c", true},      // after a Cyrillic letter
		{"const caf\u00e9\u200d = 1", "\u200d", true}, // after a Latin letter
		{"\u03b1\u200d\u03b2", "\u200d", true},        // Greek
		{"\u0561\u200c\u0562", "\u200c", true},        // Armenian
		{"\u0645\u200c", "\u200c", true},              // no letter after it to join
		{"\u0915\u094d\u200c\u0937", "\u200c", false}, // after a virama
		{"x \U0001F469\u200dy", "\u200d", true},       // no emoji after it
		{"s = \"\u00e9\ufe0f\"", "\ufe0f", true},      // after a letter
		{"x1\ufe0f = 2", "\ufe0f", true},              // a digit, not a keycap's
		{"\u845b\U000E0100", "\U000E0100", false},     // a Han ideograph's variant
		{"a\U000E0100b", "\U000E0100", true},          // not after Han
		{"\u2229\ufe00", "\ufe00", false},             // a symbol's standardized variant
		{"\u65e5\u672c\u200b\u8a9e", "\u200b", true},  // among CJK
		{"\tx\u00a0y", "\u00a0", true},                // after a tab's segment
		{"a\u200bb\u00a0c", "\u00a0", true},           // after a box
		{"isAdmin\u200d = 1", "\u200d", true},
		{"a\u200db", "\u200d", true},
		{"\u0915\u094d\u200d\u0937", "\u200d", false}, // Devanagari: the joiner shapes the conjunct
		{"\u09b0\u200d\u09cd\u09af", "\u200d", false}, // Bengali ya-phala: a letter, the joiner, a virama
		{"a\u200d\u094d", "\u200d", true},             // a Latin letter before another script's virama
		{"x \U0001F469\U0001F3FD\u200d\U0001F4BB y", "\u200d", false},
		{"a\u180eb", "\u180e", true},
		{"\u1820\u180e\u1821", "\u180e", false}, // Mongolian
		{"x \u263a\ufe0f y", "\ufe0f", false},
		{"x \u263a\ufe0f\ufe01 y", "\ufe01", true}, // a run of variation selectors
		{"a\ufe0fb", "\ufe0f", true},
		{"key 1\ufe0f\u20e3", "\ufe0f", false},
		{"a\u034fb", "\u034f", true},
		{"a\u115fb", "\u115f", true},
		{"a\u17b4b", "\u17b4", true},
		{"a\u00a0b", "\u00a0", true},
		{"a\u2003b", "\u2003", true},
		{"a\u202fb", "\u202f", true},
		{"\u65e5\u672c\u3000\u8a9e", "\u3000", false}, // the ideographic space of CJK text
		// Tags only as a flag's: a black flag, two to six of a-z and 0-9, and the cancel tag.
		{"x \U0001F3F4\U000E0061\U000E0061\U000E0061\U000E0061\U000E0061\U000E0061\U000E0061\U000E007F y", "\U000E0061", true},
		{"x \U0001F3F4\U000E0068\U000E0069\U000E0064\U000E0065 y", "\U000E0068", true},
		{"x \U0001F3F4\U000E0047\U000E0042\U000E007F y", "\U000E0047", true},
		{"x \U0001F3F4\U000E0067\U000E0062\U000E007F\U000E0061 y", "\U000E0061", true},
	} {
		ct := invisibleTest(t, c.text, nil)
		at := strings.Index(c.text, c.char)
		if c.char == "\U000E0061" && strings.Contains(c.text, "\U000E007F\U000E0061") {
			at = strings.LastIndex(c.text, c.char)
		}
		if got := ct.outlined(at, at+len(c.char)); got != c.want {
			t.Errorf("%+q: %+q outlined %v, want %v", c.text, c.char, got, c.want)
		}
	}
}

// A byte order mark opening the text is not outlined; one elsewhere is.
func TestByteOrderMarkAtTheStart(t *testing.T) {
	ct := invisibleTest(t, "\ufeffpackage main\nx\ufeffy", nil)
	if ct.outlined(0, len("\ufeff")) {
		t.Fatal("the byte order mark opening the text is outlined")
	}
	if !ct.st.ed.view.line(1).hasSeg(segInvisible) {
		t.Fatal("a byte order mark inside the text is not shown")
	}
}

// A line in another font boxes them too.
func TestStyledLineOutlinesInvisibleCharacters(t *testing.T) {
	ct := invisibleTest(t, "a\u200bb", nil)
	ct.st.SetLineStyles([]LineStyle{{Line: 0, Font: Font{Size: 20}}})
	ct.tt.Frame()
	if !ct.outlined(1, 1+len("\u200b")) {
		t.Fatal("the zero-width space of a styled line is not outlined")
	}
}

// A diff outlines the invisible characters of its old side, and a unified
// one those of its deleted lines, which reorder nothing there either;
// NoInvisibleCharacters turns it off.
func TestDiffOutlinesInvisibleCharacters(t *testing.T) {
	for _, layout := range []DiffLayout{DiffSplit, DiffUnified} {
		for _, off := range []bool{false, true} {
			d := &DiffState{Old: NewBuffer("x := \"abc\u202edef\"\n"), New: NewBuffer("y\n"), Layout: layout,
				NoBackground: true, Inline: DiffInlineNone, NoInvisibleCharacters: off,
				Theme: &Theme{Background: style.RGB(255, 255, 255), Text: style.RGB(0, 0, 0), Warning: style.RGB(255, 0, 0),
					Deleted: style.RGB(0, 0, 255), Added: style.RGB(0, 0, 255), Modified: style.RGB(0, 0, 255)}}
			tt := newTester(func() { DiffView(d).Style(fillStyle) }, 600, 200)
			tt.Frame()
			if red := hasColor(tt.Tester, red, 0, -1, 0, 0); red == off {
				t.Fatalf("%v, NoInvisibleCharacters %v: red drawn %v", layout, off, red)
			}
			v := &d.eds[0].view
			if layout == DiffUnified {
				v = &d.oldView
			}
			if l := v.line(0); l.hasSeg(segInvisible) == off {
				t.Fatalf("%v, NoInvisibleCharacters %v: the old line shows the override as %q", layout, off, l.disp)
			}
		}
	}
}

func (l *lineLayout) hasSeg(kind uint8) bool {
	return slices.ContainsFunc(l.segs, func(s dispSeg) bool { return s.kind == kind })
}

// An edit that leaves the text a line shows as it was, as a character boxed
// before a tab, which takes a column less, or a tab in place of spaces, still
// draws its boxes and whitespace marks anew.
func TestEditShowingTheSameSpacesRepaints(t *testing.T) {
	for _, c := range []struct {
		name, text string
		edit       Edit
		opts       func(*State)
	}{
		{"boxed before a tab", "ab\tc", Edit{Start: 2, End: 2, Text: "\u200b"}, nil},
		{"removed before a tab", "ab\u200b\tc", Edit{Start: 2, End: 2 + len("\u200b")}, nil},
		{"boxed for a space", "a b", Edit{Start: 1, End: 2, Text: "\u202e"}, nil},
		{"a space for a boxed one", "a\u202eb", Edit{Start: 1, End: 1 + len("\u202e"), Text: " "}, nil},
		{"a tab for spaces", "a   b", Edit{Start: 1, End: 4, Text: "\t"}, func(st *State) {
			st.TabSize, st.Whitespace = 4, WhitespaceAll
		}},
	} {
		ct := invisibleTest(t, c.text, c.opts)
		shown := ct.st.ed.view.line(0).disp
		ct.st.Buffer.Edit(c.edit)
		ct.st.Select(0, 0)
		ct.tt.Frame()
		if got := ct.st.ed.view.line(0).disp; got != shown {
			t.Fatalf("%s: the line shows %q, was %q: the edit is to leave it", c.name, got, shown)
		}
		fresh := invisibleTest(t, ct.st.Buffer.String(), c.opts)
		if !bytes.Equal(ct.tt.Image().Pix, fresh.tt.Image().Pix) {
			t.Errorf("%s: does not look as an editor opened with the text", c.name)
		}
	}
}

// The scans' shortcuts miss no character: each that shows as invisible
// between letters, at any of eight bytes' places, or after a byte that
// starts no well-formed character, makes its line show otherwise, and
// each odd space is found.
func TestScansMissNoCharacter(t *testing.T) {
	v := &view{invisibles: true}
	for r := rune(0); r <= unicode.MaxRune; r++ {
		if !utf8.ValidRune(r) || !invisible(r) && !oddSpace(r) {
			continue
		}
		for _, before := range []string{"a", "\u65e5", "\xe6", "\xe6\x97", "\xf0\x9f", "\xd0", "abcdefgh", "abcdefghijk"} {
			s := before + string(r) + "bcdefghij"
			if want := invisibleAt(s, len(before), false) > 0; v.showsAsIs(s, false) == want {
				t.Fatalf("U+%04X after %+q: showsAsIs %v, want %v", r, before, !want, want)
			}
		}
		if got := oddSpacesIn("a"+string(r)+"b", nil); oddSpace(r) != (len(got) == 1) {
			t.Fatalf("U+%04X: odd spaces %v", r, got)
		}
	}
}

// invisible's ranges told at once hide no control but tab and no format
// character but a prepended concatenation mark.
func TestInvisibleMissesNoFormatCharacter(t *testing.T) {
	for r := rune(0); r <= unicode.MaxRune; r++ {
		format := unicode.Is(unicode.Cf, r) && !unicode.Is(unicode.Prepended_Concatenation_Mark, r)
		if (format || unicode.IsControl(r) && r != '\t') && !invisible(r) {
			t.Fatalf("U+%04X is not invisible", r)
		}
	}
}

// Painting a long line of boxes goes through the segments and spaces of
// the part of it in view once, not through the line again for each box.
func TestPaintingBoxesTakesWorkInView(t *testing.T) {
	ct := invisibleTest(t, strings.Repeat("ab\x1b\u00a0", 6000), nil)
	v := &ct.st.ed.view
	v.markSteps = 0
	// The rows paint again, as when the theme changes.
	ct.st.ed.lookGen++
	ct.st.Select(1, 1)
	ct.tt.Frame()
	if v.markSteps == 0 || v.markSteps > 2*pieceBytes {
		t.Fatalf("a frame went through %d segments and spaces", v.markSteps)
	}
}

// The controls of bidirectional text in an inlay or a replacement, as a
// language server's hints, reorder nothing of the line around them.
func TestInlaysAndReplacementsReorderNothing(t *testing.T) {
	text := "x := f(a, b) // ok"
	for _, set := range []func(st *State){
		func(st *State) { st.SetInlays([]Inlay{{Offset: 5, Text: "\u202e: int"}}) },
		func(st *State) { st.SetReplacements([]Replacement{{Start: 5, End: 6, Text: "\u202eg"}}) },
	} {
		ct := invisibleTest(t, text, nil)
		set(ct.st)
		ct.tt.Frame()
		xs := ct.xs()
		for i := 7; i < len(xs); i++ {
			if xs[i] < xs[i-1] {
				t.Fatalf("offset %d shows left of the one before it: %v", i, xs)
			}
		}
	}
}

// An offset inside a boxed character maps to its box, as a diagnostic's
// start there shows from the box.
func TestDiagnosticFromInsideABox(t *testing.T) {
	text := "ab\u200bcd"
	ct := invisibleTest(t, text, func(st *State) { st.Theme.Error = style.RGB(0, 0, 255) })
	ct.st.SetDiagnostics(ct.st.Buffer.Version(), []Diagnostic{{Start: 3, End: 5, Severity: SeverityError}})
	ct.tt.Frame()
	if !ct.drew(blue, 2, 5) {
		t.Fatal("the diagnostic does not show under the box")
	}
}

// A click on a box's right half places the caret after its character, and
// the arrows step over it whole.
func TestCaretAcrossABox(t *testing.T) {
	ct := invisibleTest(t, "a\u200bbc", nil)
	r0, _ := ct.st.Rect(0)
	cw := ct.st.ed.view.charWidth
	ct.tt.ClickAt(r0.X+1.75*cw, r0.Y+r0.H/2)
	ct.tt.Frame()
	if got := ct.st.Selection(); got.Head != 4 || got.Anchor != 4 {
		t.Fatalf("a click on the box's right half selects %+v, want 4", got)
	}
	ct.tt.Key(0, ui.KeyLeft)
	ct.tt.Frame()
	if got := ct.st.Selection().Head; got != 1 {
		t.Fatalf("left from after the box goes to %d, want 1", got)
	}
}

// A selection and a find match of a boxed character cover its box.
func TestSelectionAndMatchCoverTheBox(t *testing.T) {
	// Below the find bar, which shows over the first lines.
	text := "x\n\n\n\n\nab\u200bcd"
	at := strings.Index(text, "\u200b")
	covered := func(ct *editorTest) bool { return ct.drew(blue, at, at+len("\u200b")) }
	ct := invisibleTest(t, text, func(st *State) { st.Theme.Selection = style.RGB(0, 0, 255) })
	ct.st.Select(at, at+len("\u200b"))
	ct.tt.Frame()
	if !covered(ct) {
		t.Fatal("the selection does not cover the box")
	}
	ct = invisibleTest(t, text, func(st *State) {
		st.Theme.Match, st.Theme.CurrentMatch = style.RGB(0, 0, 255), style.RGB(0, 0, 255)
		// The match is selected too: a selection all but clear.
		st.Theme.Selection = style.RGBA(0, 255, 0, 0.01)
		st.Theme.InactiveSelection = st.Theme.Selection
	})
	ct.st.Find("\u200b")
	ct.tt.Frame()
	if n, _ := ct.st.FindMatches(); n != 1 || !covered(ct) {
		t.Fatalf("the find match (of %d) does not cover the box", n)
	}
}

// Boxes take room in soft-wrapped lines, those in view and those measured
// away from it.
func TestSoftWrapCountsBoxes(t *testing.T) {
	line := "abcd" + strings.Repeat("\u200b", 8) + "xyz"
	ct := invisibleTest(t, line, func(st *State) { st.SoftWrap, st.WrapColumn = true, 10 })
	first, _ := ct.st.Rect(0)
	last, _ := ct.st.Rect(len(line))
	if last.Y <= first.Y {
		t.Fatal("a line of 15 columns does not wrap at 10")
	}
	far := strings.Repeat("x\n", 300) + line
	ct = invisibleTest(t, far, func(st *State) { st.SoftWrap, st.WrapColumn = true, 10 })
	for i := 0; i < 100 && ct.tt.FramePending(); i++ {
		ct.tt.Frame()
	}
	lh := float64(ct.st.ed.view.lineHeight)
	if got := ct.st.LineTop(301) - ct.st.LineTop(300); got != 2*lh {
		t.Fatalf("the last line is %v high, want two rows, %v", got, 2*lh)
	}
}

// The viramas are those of canonical combining class 9.
func TestViramas(t *testing.T) {
	for r := rune(0); r <= unicode.MaxRune; r++ {
		if want := norm.NFC.PropertiesString(string(r)).CCC() == 9; isVirama(r) != want {
			t.Fatalf("U+%04X: isVirama %v, want %v", r, !want, want)
		}
	}
}

// coreTextSpaces shapes a right-to-left paragraph's trailing whitespace
// as Core Text does: it hangs off the line's left end with no advance, so
// its carets are those of the line's start (macOS CI on #2501).
func coreTextSpaces(sys *text.System, p text.Params) *text.Layout {
	l := sys.Shape(p)
	out := *l
	out.Lines = slices.Clone(l.Lines)
	for li := range out.Lines {
		line := &out.Lines[li]
		trail := line.End
		for trail > line.Start && unicode.IsSpace(l.Runes[trail-1]) {
			trail--
		}
		if !line.RTL || trail == line.End || len(line.Glyphs) == 0 {
			continue
		}
		gs := slices.Clone(line.Glyphs)
		left, hung := gs[0].X, float32(0)
		for k := range gs {
			if gs[k].Cluster >= trail {
				hung += gs[k].Advance
				gs[k].X, gs[k].Advance = left, 0
			}
		}
		for k := range gs {
			if gs[k].Cluster < trail {
				gs[k].X -= hung
			}
		}
		line.Glyphs = gs
		line.Width -= hung
	}
	return &out
}

// redSpan returns the left and right of the red the last frame of tt drew
// in the DIPs from y0 to y1, and whether it drew any.
func redSpan(tt *ui.Tester, y0, y1 float32) (left, right float32, ok bool) {
	img := tt.Image()
	s := float32(img.Bounds().Dx()) / 600
	lo, hi := img.Bounds().Dx(), -1
	for y := int(y0 * s); y < int(y1*s); y++ {
		for x := range img.Bounds().Dx() {
			if red(img.RGBAAt(x, y)) {
				lo, hi = min(lo, x), max(hi, x)
			}
		}
	}
	return float32(lo) / s, float32(hi+1) / s, hi >= 0
}

// glyphRects returns where the characters from offset a to b show, on
// their line's first row, in the window, by the text engine's selection of
// them: a rectangle a visual run.
func (ct *editorTest) glyphRects(a, b int) []ui.Rect {
	v := &ct.st.ed.view
	l := v.line(v.text.LineOf(a))
	row := &l.rows[0]
	at, _ := ct.st.Rect(l.start)
	ox := at.X - v.xOf(l, row, l.toDisp(0, false))
	a, b = a-l.start, b-l.start
	rects := v.rangeRects(l, row, l.toDisp(a, false), l.toDisp(b, false), nil)
	for i := range rects {
		rects[i].X += ox
		rects[i].Y = at.Y
	}
	return rects
}

// A box beside right-to-left text shows, in view, and covers none of the
// letters around it. It is as wide as the text engine makes the space it
// shows as, which takes the font of the letters beside it (a narrow one
// beside Arabic), or, where the engine gives the character no room of its
// own, as Core Text does to the whitespace ending a right-to-left line, a
// column over the letter beside it.
func TestBoxesBesideRightToLeftText(t *testing.T) {
	for _, coreText := range []bool{false, true} {
		t.Run(map[bool]string{false: "native", true: "Core Text"}[coreText], func(t *testing.T) {
			if coreText {
				useShaper(t, coreTextSpaces)
			}
			for _, line := range []string{"\u0645\u200c", "\u0645\u200b", "\u0645\u00a0", "\u0645\u200cx", "\u0645\u200bx"} {
				ct := invisibleTest(t, line, nil)
				cw := ct.st.ed.view.charWidth
				r0, _ := ct.st.Rect(0)
				left, right, ok := redSpan(ct.tt.Tester, r0.Y, r0.Y+r0.H)
				if start := ct.st.TextX(); !ok || right-left < 2 || right-left > cw+1 || left < start-2 {
					t.Errorf("%+q: the box spans %v to %v, want at least 2 DIPs and at most a column, %v, from the text's start, %v", line, left, right, cw, start)
				}
				if coreText && !strings.HasSuffix(line, "x") {
					continue
				}
				_, size := utf8.DecodeRuneInString(line)
				letters := ct.glyphRects(0, size)
				if strings.HasSuffix(line, "x") {
					letters = append(letters, ct.glyphRects(len(line)-1, len(line))...)
				}
				for _, g := range letters {
					if hasColor(ct.tt.Tester, red, g.X+2, g.X+g.W-2, g.Y, g.Y+g.H) {
						t.Errorf("%+q: the box covers the letter at %v, %v wide", line, g.X, g.W)
					}
				}
			}
		})
	}
}
