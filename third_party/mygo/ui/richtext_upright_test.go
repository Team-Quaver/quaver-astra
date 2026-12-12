package ui

import (
	"math"
	"testing"

	sa "github.com/egoist/mygo/internal/styleattr"
	"github.com/egoist/mygo/internal/text"
	"github.com/egoist/mygo/style"
	"golang.org/x/image/font/gofont/goitalic"
	"golang.org/x/image/font/gofont/goregular"
)

// A run that sets Italic(false) in italic text, its paragraph's or an
// ancestor's, reaches the shaper upright, as a title in an italic
// quotation or emphasis inside emphasis; a nested RichText's
// Italic(false) sets its runs upright, and a run's Italic(true) inside it
// italic again.
func TestRichTextUprightRuns(t *testing.T) {
	const family = "MyGo Test Upright Runs"
	for _, data := range [][]byte{goregular.TTF, goitalic.TTF} {
		if err := RegisterFont(data, family); err != nil {
			t.Fatal(err)
		}
	}
	tt := NewTester(func() {
		Column().Style(style.Italic(true), style.Font(family), style.FontSize(20)).Children(func() {
			RichText(func() {
				Text("jumpy ")
				Text("jumpy ").Style(style.Italic(false))
				RichText(func() {
					Text("jumpy ")
					Text("jumpy ").Style(style.Italic(true))
				}).Style(style.Italic(false))
				Text("jumpy")
			}).Label("quote")
		})
	}, 600, 200)
	tn := tt.e.ext[tt.find("quote")].widget.(*textNode)
	if ts := tt.e.textStyleOf(tn.id).ts; !ts.Italic {
		t.Fatal("the paragraph is not italic")
	}
	spans := text.DecodeSpans(tn.spanParams())
	type want struct {
		end             int
		italic, upright bool
	}
	// The two upright runs side by side are one run of the shaper's.
	wants := []want{{6, false, false}, {18, false, true}, {24, true, false}, {29, false, false}}
	if len(spans) != len(wants) {
		t.Fatalf("spans %+v, want %d", spans, len(wants))
	}
	for i, w := range wants {
		if sp := spans[i]; sp.End != w.end || sp.Italic != w.italic || sp.Upright != w.upright {
			t.Errorf("span %d: end %d, italic %v, upright %v; want end %d, italic %v, upright %v", i, sp.End, sp.Italic, sp.Upright, w.end, w.italic, w.upright)
		}
	}
	// The shaper's glyphs: the upright runs in the upright face, as the
	// word in an upright text, the others in the italic one.
	alone := func(italic bool) []text.Glyph {
		return ShapeText("jumpy ", style.Of(style.Font(family), style.FontSize(20), style.Italic(italic)), 0).Lines[0].Glyphs
	}
	upright, italic := alone(false), alone(true)
	lay, _, _ := tn.layout()
	for k, up := range []bool{false, true, true, false, false} {
		start := k * 6
		face, name := italic, "italic"
		if up {
			face, name = upright, "upright"
		}
		i := 0
		for _, g := range lay.Lines[0].Glyphs {
			if g.Cluster < start || g.Cluster >= start+6 || i >= len(face) {
				continue
			}
			if g.ID != face[i].ID || math.Abs(float64(g.Advance-face[i].Advance)) > 1e-3 {
				t.Errorf("run %d, glyph %d: id %d advance %v, not the %s face's id %d advance %v", k, i, g.ID, g.Advance, name, face[i].ID, face[i].Advance)
			}
			i++
		}
	}
}

// A run's WavyUnderline(false) or DottedUnderline(false) in a text that
// draws its lines so draws them straight, as its Underline(false) draws
// none.
func TestRunPlainLinesOverText(t *testing.T) {
	wavy := lineDeco{wavy: true}
	var st cstyle
	(&styleTable{}).decodeConst(&st, style.WavyUnderline(false))
	if !st.has(sa.UWavyUnderline) {
		t.Fatal("the run does not set WavyUnderline")
	}
	if d := st.lines(wavy); d.wavy {
		t.Error("a run's WavyUnderline(false) in a wavy text draws a wave")
	}
	if d := (&cstyle{}).lines(wavy); !d.wavy {
		t.Error("a run that sets nothing loses the text's wave")
	}
	var dot cstyle
	(&styleTable{}).decodeConst(&dot, style.DottedUnderline(false))
	if d := dot.lines(lineDeco{dotted: true}); d.dotted {
		t.Error("a run's DottedUnderline(false) in a dotted text draws dots")
	}
	if d := dot.lines(wavy); !d.wavy {
		t.Error("a run's DottedUnderline(false) takes away the text's wave")
	}
}
