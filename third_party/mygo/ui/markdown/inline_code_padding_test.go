package markdown

import (
	"testing"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// Theme.InlineCodePadding pads a code span's background past its glyphs,
// as CSS's padding-inline on <code>: the span takes the room on its line,
// and its margins beside letters keep only Theme.InlineCodeMargin, as the
// padding holds the background.
func TestInlineCodePadding(t *testing.T) {
	look := func(th *Theme) (pad style.Edges, margin style.Edges) {
		t.Helper()
		var v *ViewElement
		tt := ui.NewTester(func() { v = View("see a`ab`b here", &Options{Theme: th}) }, 700, 200)
		defer tt.Close()
		tt.Frame()
		for _, sp := range rvRow(t, v.st, 1).para.spans {
			if sp.Text == "ab" {
				r := style.Resolve(sp.Style)
				return r.Padding(), r.Margin()
			}
		}
		t.Fatal("no code span")
		return
	}
	pad, margin := look(&Theme{FontSize: 16, InlineCodePadding: 0.25})
	if pad.Left != 4 || pad.Right != 4 {
		t.Errorf("padding %+v, want 4 at both ends", pad)
	}
	if gap := float32(16 * 0.125); margin.Left != gap || margin.Right != gap {
		t.Errorf("margins %+v, want only InlineCodeMargin's %v", margin, gap)
	}
	// None, as before.
	if pad, _ := look(&Theme{FontSize: 16}); pad.IsSet() && (pad.Left != 0 || pad.Right != 0) {
		t.Errorf("without InlineCodePadding, padding %+v", pad)
	}
}

func TestCodePaddingAcrossFormatting(t *testing.T) {
	for _, margin := range []float32{0, -1} {
		for _, src := range []string{"<code>ab<b>cd</b>ef</code>", "see <code>ab<b>cd</b></code> here"} {
			width := func(pad float32) float32 {
				var v *ViewElement
				tt := ui.NewTester(func() {
					v = View(src, &Options{Theme: &Theme{FontSize: 16, InlineCodePadding: pad, InlineCodeMargin: margin}})
				}, 700, 200)
				defer tt.Close()
				tt.Frame()
				spans := rvRow(t, v.st, 1).para.spans
				return ui.ShapeRichText(spans, style.FontSize(16), 0).Width
			}
			if delta := width(.5) - width(.25); delta < 7.99 || delta > 8.01 {
				t.Errorf("%q: widening each end by 4 added %v, want 8", src, delta)
			}
		}
	}
}

func TestCodePaddingDuringFade(t *testing.T) {
	th := resolve(&Theme{FontSize: 16, InlineCodePadding: .25}, DefaultTheme(ui.LightTheme()))
	makeSpans := func(fade func(int) float32) []ui.Span {
		var p para
		sb := spanBuilder{p: &p, th: &th, base: 16, fade: fade}
		sb.add("abcdef", 0, 6, true, spanStyle{code: true})
		return p.spans
	}
	steady := makeSpans(nil)
	fading := makeSpans(func(i int) float32 { return float32(i+1) / 6 })
	if len(fading) != 6 {
		t.Fatalf("got %d spans during fade", len(fading))
	}
	for _, w := range []float32{0, 32} {
		shape := func(s []ui.Span) *ui.TextLayout {
			return ui.ShapeRichTextWith(s, style.FontSize(16), ui.TextShape{Width: w, BreakAll: true})
		}
		a, b := shape(steady), shape(fading)
		if len(a.Lines) != len(b.Lines) {
			t.Fatalf("width %v: got %d lines during fade, want %d", w, len(b.Lines), len(a.Lines))
		}
		for i, l := range a.Lines {
			if d := l.Width - b.Lines[i].Width; d < -0.01 || d > 0.01 {
				t.Errorf("width %v line %d: %v during fade, want %v", w, i, b.Lines[i].Width, l.Width)
			}
		}
	}
}

func TestCodePaddingPaint(t *testing.T) {
	for _, tc := range []struct {
		src   string
		boxes int
	}{
		{"see <code>ab<b>cd</b>ef</code> here", 1},
		{"see <code>ab</code><code>cd</code> here", 2},
	} {
		width := func(pad float32) int {
			th := &Theme{FontSize: 16, InlineCodePadding: pad, CodeBackground: style.RGB(255, 0, 0)}
			tt := ui.NewTester(func() { View(tc.src, &Options{Theme: th}) }, 700, 200)
			defer tt.Close()
			tt.SetScale(2)
			return redBox(tt.Image()).Dx()
		}
		if delta := width(.5) - width(.25); delta != 16*tc.boxes {
			t.Errorf("%q: background grew by %d pixels, want %d", tc.src, delta, 16*tc.boxes)
		}
	}
}
