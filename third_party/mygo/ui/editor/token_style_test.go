package editor

import (
	"image/color"
	"math"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/internal/text"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

type staticHighlighter struct {
	tokens func(line int, s string) []Token
}

func (h *staticHighlighter) Edit(Snapshot, Snapshot, []Change) {}
func (h *staticHighlighter) Highlight(int, time.Duration) bool { return true }
func (h *staticHighlighter) Tokens(line int, s string, dst []Token) ([]Token, bool) {
	return append(dst[:0], h.tokens(line, s)...), true
}

func newStaticTokenEditor(t *testing.T, src string, tokFn func(int, string) []Token, th *Theme) *editorTest {
	t.Helper()
	ct := newEditorTest(t, "", src)
	ct.st.Buffer.SetLanguage(&Language{
		Name: "test-rich",
		Tokenizer: HighlighterFunc(func(Snapshot, func()) Highlighter {
			return &staticHighlighter{tokens: tokFn}
		}),
	})
	ct.st.Theme = th
	ct.tt.Frame()
	ct.tt.Frame()
	return ct
}

func TestTokenStyleFontScaleAndBaselineShiftSpans(t *testing.T) {
	th := DefaultTheme(ui.LightTheme())
	th.Tokens[TokenCode] = TokenStyle{Color: style.Hex("#2563eb"), Font: "monospace"}
	th.Tokens[TokenProperty] = TokenStyle{Color: style.Hex("#0550ae"), SizeScale: 0.75, BaselineShift: 4}
	th.Tokens[TokenAttribute] = TokenStyle{Color: style.Hex("#0550ae"), SizeScale: 0.75, BaselineShift: -3}

	// "abc code x2 H2O"
	//  0..4 text, 4..8 code, 8..10 text, 10..11 sup, 11..13 text, 13..14 sub, 14..15 text
	tokFn := func(_ int, s string) []Token {
		if len(s) < 15 {
			return []Token{{End: len(s), Kind: TokenText}}
		}
		return []Token{
			{End: 4, Kind: TokenText},
			{End: 8, Kind: TokenCode},
			{End: 10, Kind: TokenText},
			{End: 11, Kind: TokenProperty},
			{End: 13, Kind: TokenText},
			{End: 14, Kind: TokenAttribute},
			{End: len(s), Kind: TokenText},
		}
	}

	ct := newStaticTokenEditor(t, "|abc code x2 H2O", tokFn, th)
	ct.st.Font = Font{Family: "sans-serif", Size: 16}
	ct.tt.Frame()

	v := &ct.st.ed.view
	l := v.line(0)
	encoded := v.spansOf(l, 0, len(l.disp))
	if encoded == "" {
		t.Fatal("expected encoded spans for styled tokens")
	}
	spans := text.DecodeSpans(encoded)
	var sawCode, sawSup, sawSub bool
	for _, sp := range spans {
		if sp.Family == "monospace" {
			sawCode = true
		}
		if math.Abs(float64(sp.Size-12)) < 0.01 && sp.BaselineShift == 4 {
			sawSup = true
		}
		if math.Abs(float64(sp.Size-12)) < 0.01 && sp.BaselineShift == -3 {
			sawSub = true
		}
	}
	if !sawCode || !sawSup || !sawSub {
		t.Fatalf("missing expected span attributes (code=%v sup=%v sub=%v), spans=%+v", sawCode, sawSup, sawSub, spans)
	}

	// Caret Rect advances monotonically across mixed-font and scaled runs,
	// and OffsetAt round-trips back to the character offset.
	prevX := float32(-1)
	for off := 0; off <= len("abc code x2 H2O"); off++ {
		rc, ok := ct.st.Rect(off)
		if !ok {
			t.Fatalf("Rect(%d) unavailable", off)
		}
		if off > 0 && rc.X <= prevX {
			t.Fatalf("Rect(%d).X = %.2f did not advance past %.2f", off, rc.X, prevX)
		}
		prevX = rc.X
	}

	// LineStyle (e.g. 28px heading) scales SizeScale proportionally to the line's font size.
	ct.st.SetLineStyles([]LineStyle{{Line: 0, Font: Font{Size: 28}}})
	ct.tt.Frame()
	child := v.line(0).owner
	hSpans := text.DecodeSpans(child.spansOf(v.line(0), 0, len(v.line(0).disp)))
	foundHeadingScaled := false
	for _, sp := range hSpans {
		if math.Abs(float64(sp.Size-21)) < 0.01 && sp.BaselineShift == 4 {
			foundHeadingScaled = true
		}
	}
	if !foundHeadingScaled {
		t.Fatalf("expected SizeScale 0.75 on 28px heading to produce Size 21, got spans=%+v", hSpans)
	}
}

func TestTokenStyleDecorationsReuseShapesAndPaintPixels(t *testing.T) {
	th := DefaultTheme(ui.LightTheme())
	strikeColor := style.Hex("#dc2626")
	underColor := style.Hex("#2563eb")
	th.Tokens[TokenDeleted] = TokenStyle{Color: strikeColor, Strikethrough: true}
	th.Tokens[TokenLink] = TokenStyle{Color: underColor, Underline: true}

	// Use spaces inside the decorated tokens so the painted horizontal line
	// stands alone cleanly against the white background.
	src := "|   " + "      " + "   " + "      "
	tokFn := func(_ int, s string) []Token {
		if len(s) < 18 {
			return []Token{{End: len(s), Kind: TokenText}}
		}
		return []Token{
			{End: 3, Kind: TokenText},
			{End: 9, Kind: TokenDeleted},
			{End: 12, Kind: TokenText},
			{End: 18, Kind: TokenLink},
		}
	}

	shaped := recordShapes(t)
	ct := newStaticTokenEditor(t, src, tokFn, th)
	ct.st.NoActiveLine = true
	ct.st.CursorShape = CursorNone
	ct.tt.Frame()
	ct.tt.Frame()

	// Verify strikethrough (red) and underline (blue) pixels actually paint inside their ranges.
	img := ct.tt.Image()
	checkColorInRange := func(startOff, endOff int, want color.RGBA, label string) {
		t.Helper()
		r0, ok0 := ct.st.Rect(startOff)
		r1, ok1 := ct.st.Rect(endOff)
		if !ok0 || !ok1 || r1.X <= r0.X {
			t.Fatalf("%s range rects invalid: r0=%+v(%v) r1=%+v(%v)", label, r0, ok0, r1, ok1)
		}
		midX := int((r0.X + r1.X) / 2)
		found := false
		for y := int(r0.Y); y < int(r0.Y+r0.H); y++ {
			got := img.RGBAAt(midX, y)
			if got.R == want.R && got.G == want.G && got.B == want.B {
				found = true
				break
			}
		}
		if !found {
			t.Fatalf("expected %s pixel %v at x=%d y=[%d..%d]", label, want, midX, int(r0.Y), int(r0.Y+r0.H))
		}
	}
	checkColorInRange(3, 9, color.RGBA{R: strikeColor.R, G: strikeColor.G, B: strikeColor.B, A: 255}, "strikethrough")
	checkColorInRange(12, 18, color.RGBA{R: underColor.R, G: underColor.G, B: underColor.B, A: 255}, "underline")

	// Decoration-only theme toggle must NOT reshape lines.
	for range 3 {
		ct.tt.Frame()
	}
	*shaped = nil
	th.Tokens[TokenDeleted].Strikethrough = false
	th.Tokens[TokenLink].Underline = false
	ct.tt.Frame()
	if len(*shaped) != 0 {
		t.Fatalf("decoration-only theme change reshaped %d texts: %q", len(*shaped), *shaped)
	}

	// Shaping-affecting change (SizeScale) MUST invalidate and match fresh shaping.
	th.Tokens[TokenDeleted].SizeScale = 0.75
	ct.tt.Frame()
	kept := shownGlyphs(ct)
	v := &ct.st.ed.view
	v.lines.m, v.shaped.prev, v.shaped.cur = nil, nil, nil
	anew := shownGlyphs(ct)
	if !reflect.DeepEqual(kept, anew) {
		t.Fatalf("SizeScale change differed from fresh shaping:\n%s\nwant\n%s", strings.Join(kept, "\n"), strings.Join(anew, "\n"))
	}

	// NaN / negative / zero SizeScale and BaselineShift are safely ignored without panic.
	th.Tokens[TokenDeleted].SizeScale = float32(math.NaN())
	th.Tokens[TokenDeleted].BaselineShift = float32(math.Inf(1))
	ct.tt.Frame()
}

func TestTokenStyleDecorationsSkipInlaysAndInlineObjects(t *testing.T) {
	th := DefaultTheme(ui.LightTheme())
	strikeColor := style.Hex("#dc2626")
	th.Tokens[TokenDeleted] = TokenStyle{Color: strikeColor, Strikethrough: true}

	// Whole line is TokenDeleted, with an inlay in the middle.
	src := "|      "
	tokFn := func(_ int, s string) []Token {
		return []Token{{End: len(s), Kind: TokenDeleted}}
	}
	ct := newStaticTokenEditor(t, src, tokFn, th)
	ct.st.NoActiveLine = true
	ct.st.CursorShape = CursorNone
	ct.st.SetInlays([]Inlay{{Offset: 3, Text: "     "}})
	ct.tt.Frame()
	ct.tt.Frame()

	// Pixels inside the inlay gap must NOT contain the red strikethrough color.
	img := ct.tt.Image()
	l := ct.st.ed.view.line(0)
	var inlayDispStart, inlayDispEnd int
	for i, sg := range l.segs {
		if sg.kind == segInlay {
			inlayDispStart = sg.disp
			inlayDispEnd = sg.disp + segLen(l, i)
			break
		}
	}
	if inlayDispEnd <= inlayDispStart {
		t.Fatal("inlay segment not found")
	}
	rects := ct.st.ed.view.rangeRects(l, &l.rows[0], inlayDispStart, inlayDispEnd, nil)
	if len(rects) == 0 {
		t.Fatal("inlay rects unavailable")
	}
	r0, _ := ct.st.Rect(0)
	ox := ct.st.ed.r.X + ct.st.ed.textX - ct.st.ed.scrollX
	midX := int(ox + rects[0].X + rects[0].W/2)
	for y := int(r0.Y); y < int(r0.Y+r0.H); y++ {
		got := img.RGBAAt(midX, y)
		if got.R == strikeColor.R && got.G == strikeColor.G && got.B == strikeColor.B {
			t.Fatalf("strikethrough painted over inlay at (%d, %d)", midX, y)
		}
	}
}
