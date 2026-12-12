package ui

import (
	"slices"
	"strings"
	"testing"

	"github.com/egoist/mygo/internal/text"
	"github.com/egoist/mygo/style"
)

func breakAllLines(tl *text.Layout) []string {
	if tl == nil {
		return nil
	}
	out := make([]string, len(tl.Lines))
	for i, l := range tl.Lines {
		out[i] = string(tl.Runes[l.Start:l.End])
	}
	return out
}

// TestBreakAllTextAndRichText verifies the opt-in BreakAll wrapping on Text,
// Spans and RichText (with inline Link children), keeping default wrapping
// unchanged (#2786).
func TestBreakAllTextAndRichText(t *testing.T) {
	mono := style.Of(style.Font("monospace"), style.FontSize(16))
	char := ShapeText("a", mono, 0).Width
	width := 5*char + 0.5

	var plainText, breakText, plainSpans, breakSpans, inlineRich, noWrap Element
	clicks := 0
	tt := NewTester(func() {
		Column().Style(style.Width(width), style.Align(style.Start)).Children(func() {
			plainText = Text("ab cdef").Style(mono, style.Width(style.Fill))
			breakText = Text("ab cdef").Style(mono, style.Width(style.Fill), style.BreakAll(true))
			plainSpans = Spans([]Span{
				{Text: "ab ", Style: style.TextColor(style.RGB(120, 120, 120))},
				{Text: "cdef", Style: style.FontWeight(style.Bold)},
			}).Style(mono, style.Width(style.Fill))
			breakSpans = Spans([]Span{
				{Text: "ab ", Style: style.TextColor(style.RGB(120, 120, 120))},
				{Text: "cdef", Style: style.FontWeight(style.Bold)},
			}).Style(mono, style.Width(style.Fill), style.BreakAll(true))
			inlineRich = RichText(func() {
				Text("ab ")
				Link("cdef", "https://example.com").OnClick(func() { clicks++ })
			}).Style(mono, style.Width(style.Fill), style.BreakAll(true))
			noWrap = Text("ab cdef").Style(mono, style.Width(style.Fill), style.NoWrap(true), style.BreakAll(true))
		})
	}, 300, 400)

	linesOf := func(el Element) (*text.Layout, []string) {
		tl := tt.e.tcache[el.id].l
		return tl, breakAllLines(tl)
	}

	plainTL, got := linesOf(plainText)
	if !slices.Equal(got, []string{"ab ", "cdef"}) {
		t.Errorf("default Text lines = %q, want [\"ab \" \"cdef\"]", got)
	}
	breakTL, got := linesOf(breakText)
	if !slices.Equal(got, []string{"ab cd", "ef"}) {
		t.Errorf("BreakAll Text lines = %q, want [\"ab cd\" \"ef\"]", got)
	}
	if !breakTL.Params.BreakAll || plainTL.Params.BreakAll {
		t.Errorf("Text Params.BreakAll: plain=%v break=%v", plainTL.Params.BreakAll, breakTL.Params.BreakAll)
	}
	if _, got := linesOf(plainSpans); !slices.Equal(got, []string{"ab ", "cdef"}) {
		t.Errorf("default Spans lines = %q, want [\"ab \" \"cdef\"]", got)
	}
	if _, got := linesOf(breakSpans); !slices.Equal(got, []string{"ab cd", "ef"}) {
		t.Errorf("BreakAll Spans lines = %q, want [\"ab cd\" \"ef\"]", got)
	}
	inlineTL, got := linesOf(inlineRich)
	if !slices.Equal(got, []string{"ab cd", "ef"}) {
		t.Errorf("BreakAll inline RichText lines = %q, want [\"ab cd\" \"ef\"]", got)
	}
	// The inline Link ("cdef") breaks across both visual lines and receives
	// clicks on either fragment.
	r := tt.e.absRect(inlineRich.id)
	rects := inlineTL.Selection(3, 7)
	if len(rects) != 2 {
		t.Errorf("inline Link selection rects = %d (%+v), want 2", len(rects), rects)
	}
	for _, fr := range rects {
		tt.ClickAt(Point{r.X + fr.X + fr.W/2, r.Y + fr.Y + fr.H/2})
	}
	if clicks != len(rects) {
		t.Errorf("inline Link clicks = %d, want %d", clicks, len(rects))
	}
	if _, got := linesOf(noWrap); !slices.Equal(got, []string{"ab cdef"}) {
		t.Errorf("NoWrap+BreakAll lines = %q, want [\"ab cdef\"]", got)
	}
}

// TestBreakAllEmojiAndCombining keeps combining sequences and ZWJ/flag/skin-tone
// emoji intact on both Text and Spans even at narrow widths.
func TestBreakAllEmojiAndCombining(t *testing.T) {
	graphemes := []string{"e\u0301", "👩‍👩‍👧", "👨‍💻", "🏳️‍🌈", "x", "🇯🇵", "👍🏽", "a\u0308\u0323"}
	joined := strings.Join(graphemes, "")

	var txt, rich Element
	tt := NewTester(func() {
		Column().Style(style.Width(1), style.Align(style.Start)).Children(func() {
			txt = Text(joined).Style(style.FontSize(16), style.Width(style.Fill), style.BreakAll(true))
			rich = Spans([]Span{
				{Text: strings.Join(graphemes[:4], "")},
				{Text: strings.Join(graphemes[4:], ""), Style: style.FontWeight(style.Bold)},
			}).Style(style.FontSize(16), style.Width(style.Fill), style.BreakAll(true))
		})
	}, 200, 400)

	if got := breakAllLines(tt.e.tcache[txt.id].l); !slices.Equal(got, graphemes) {
		t.Errorf("Text graphemes at width 1 = %q, want %q", got, graphemes)
	}
	if got := breakAllLines(tt.e.tcache[rich.id].l); !slices.Equal(got, graphemes) {
		t.Errorf("Spans graphemes at width 1 = %q, want %q", got, graphemes)
	}
}

// TestBreakAllSelectableCopy verifies that drag-selecting, Cmd+A, and
// double-clicking on BreakAll Text and Spans (both standalone Selectable
// and inside a Selectable container) copy the exact original text.
func TestBreakAllSelectableCopy(t *testing.T) {
	mono := style.Of(style.Font("monospace"), style.FontSize(16))
	char := ShapeText("a", mono, 0).Width
	width := 5*char + 0.5

	cases := []struct {
		name      string
		spans     []Span
		wantLines []string
	}{
		{
			name:      "mid_word_break",
			spans:     []Span{{Text: "ab ", Style: style.TextColor(style.RGB(100, 100, 100))}, {Text: "cdef", Style: style.FontWeight(style.Bold)}},
			wantLines: []string{"ab cd", "ef"},
		},
		{
			name:      "hanging_space_break",
			spans:     []Span{{Text: "ab cd ", Style: style.TextColor(style.RGB(100, 100, 100))}, {Text: "ef", Style: style.FontWeight(style.Bold)}},
			wantLines: []string{"ab cd ", "ef"},
		},
		{
			name: "emoji_and_combining",
			spans: []Span{
				{Text: "e\u0301👩‍👩‍👧", Style: style.TextColor(style.RGB(100, 100, 100))},
				{Text: "👨‍💻 /log", Style: style.FontWeight(style.Bold)},
			},
			wantLines: nil, // font-dependent break count; verify wrap and exact copy
		},
	}

	for _, tc := range cases {
		var full strings.Builder
		for _, sp := range tc.spans {
			full.WriteString(sp.Text)
		}
		want := full.String()

		for _, shared := range []bool{false, true} {
			mode := "standalone"
			if shared {
				mode = "container"
			}
			t.Run(tc.name+"/"+mode, func(t *testing.T) {
				var rich Element
				tt := NewTester(func() {
					col := Column().Style(style.Padding(12), style.Width(width+24))
					if shared {
						col.Selectable().Children(func() {
							rich = Spans(tc.spans).Style(mono, style.Width(style.Fill), style.BreakAll(true))
						})
					} else {
						col.Children(func() {
							rich = Spans(tc.spans).Style(mono, style.Width(style.Fill), style.BreakAll(true)).Selectable()
						})
					}
				}, 300, 200)

				tl := tt.e.tcache[rich.id].l
				if tc.wantLines != nil {
					if got := breakAllLines(tl); !slices.Equal(got, tc.wantLines) {
						t.Fatalf("lines = %q, want %q", got, tc.wantLines)
					}
				} else if len(tl.Lines) < 2 {
					t.Fatalf("expected wrapped lines, got %q", breakAllLines(tl))
				}

				// Drag from start of line 0 to end of last line and copy.
				r := tt.e.absRect(rich.id)
				l, top, _, _ := tt.e.style(rich.id).edges()
				p0 := textAt(t, tt, want, 0)
				lastLine := tl.Lines[len(tl.Lines)-1]
				p1 := Point{r.X + l + lastLine.X + lastLine.Width + 4, r.Y + top + lastLine.Y + lastLine.Height/2}
				tt.Drag(p0, p1)
				if got := copied(tt); got != want {
					t.Errorf("drag copy = %q, want %q", got, want)
				}

				// Select All + Copy yields the exact original text.
				tt.Key(Cmd, KeyA)
				if got := copied(tt); got != want {
					t.Errorf("Select All copy = %q, want %q", got, want)
				}
			})
		}
	}

	// Double-click inside a word broken across two visual lines selects the
	// whole original word.
	var rich Element
	tt := NewTester(func() {
		Column().Style(style.Padding(12), style.Width(width+24)).Children(func() {
			rich = Spans([]Span{{Text: "ab cdef"}}).Style(mono, style.Width(style.Fill), style.BreakAll(true)).Selectable()
		})
	}, 300, 200)
	if got := breakAllLines(tt.e.tcache[rich.id].l); !slices.Equal(got, []string{"ab cd", "ef"}) {
		t.Fatalf("lines = %q", got)
	}
	// Click inside "cd" (rune 3, on line 0); double-click must select "cdef".
	p := textAt(t, tt, "ab cdef", 3)
	p.X += 2
	tt.PressButton(p, 0, 2)
	tt.ReleaseButton(p, 0)
	if got := copied(tt); got != "cdef" {
		t.Errorf("double-click copy on broken word = %q, want \"cdef\"", got)
	}
}

// TestBreakAllMinContent verifies that BreakAll lowers a text element's
// min-content width from its longest word to its widest grapheme.
func TestBreakAllMinContent(t *testing.T) {
	const token = "4f9c2a7e1b3d9e0f"
	mono := style.Of(style.Font("monospace"), style.FontSize(16))
	var plain, broken Element
	tt := NewTester(func() {
		Column().Style(style.Width(200)).Children(func() {
			Row().Style(style.Width(60)).Children(func() {
				plain = Text(token).Style(mono)
			})
			Row().Style(style.Width(60)).Children(func() {
				broken = Text(token).Style(mono, style.BreakAll(true))
			})
		})
	}, 300, 200)

	plainMin := tt.e.textWidest(plain.id)
	brokenMin := tt.e.textWidest(broken.id)
	if brokenMin >= plainMin/4 {
		t.Errorf("BreakAll min-content = %v, default = %v (expected single-grapheme width)", brokenMin, plainMin)
	}
	if w := tt.e.n(broken.id).w; w > 60.5 {
		t.Errorf("BreakAll width inside 60 DIP row = %v, want <= 60", w)
	}
	if n := len(tt.e.tcache[broken.id].l.Lines); n < 2 {
		t.Errorf("BreakAll wrapped into %d lines, want >= 2", n)
	}
}

// TestBreakAllDynamicWidth checks that resizing a BreakAll text rewraps
// between graphemes without hitting word-wrapping layout caches.
func TestBreakAllDynamicWidth(t *testing.T) {
	mono := style.Of(style.Font("monospace"), style.FontSize(16))
	char := ShapeText("a", mono, 0).Width
	w := NewSignal(10*char + 0.5)
	var target Element
	tt := NewTester(func() {
		Column().Style(style.Width(w)).Children(func() {
			target = Text("ab cdef").Style(mono, style.Width(style.Fill), style.BreakAll(true))
		})
	}, 200, 200)

	if got := breakAllLines(tt.e.tcache[target.id].l); !slices.Equal(got, []string{"ab cdef"}) {
		t.Fatalf("at wide width: %q", got)
	}
	w.Set(5*char + 0.5)
	tt.Frame()
	if got := breakAllLines(tt.e.tcache[target.id].l); !slices.Equal(got, []string{"ab cd", "ef"}) {
		t.Errorf("after narrowing: %q, want [\"ab cd\" \"ef\"]", got)
	}
	w.Set(3*char + 0.5)
	tt.Frame()
	if got := breakAllLines(tt.e.tcache[target.id].l); !slices.Equal(got, []string{"ab ", "cde", "f"}) {
		t.Errorf("after narrowing further: %q, want [\"ab \" \"cde\" \"f\"]", got)
	}
}

// TestTextShapeBreakAll checks BreakAll through ShapeRichTextWith / TextShape.
func TestTextShapeBreakAll(t *testing.T) {
	mono := style.Of(style.Font("monospace"), style.FontSize(16))
	char := ShapeText("a", mono, 0).Width
	width := 5*char + 0.5
	spans := []Span{{Text: "ab "}, {Text: "cdef", Style: style.FontWeight(style.Bold)}}

	plain := ShapeRichTextWith(spans, mono, TextShape{Width: width})
	if ls := plain.Lines; len(ls) != 2 || ls[0].End != 3 {
		t.Fatalf("default ShapeRichTextWith lines = %+v, want break at 3", ls)
	}
	broken := ShapeRichTextWith(spans, mono, TextShape{Width: width, BreakAll: true})
	if ls := broken.Lines; len(ls) != 2 || ls[0].End != 5 || ls[1].Start != 5 || ls[1].End != 7 {
		t.Errorf("BreakAll ShapeRichTextWith lines = %+v, want [0..5, 5..7]", ls)
	}
}

// TestBreakAllInherited breaks the lines of the texts inside an element
// setting s.BreakAll, as CSS's word-break is inherited, but of a text
// setting it false; a signal turns it on and off again.
func TestBreakAllInherited(t *testing.T) {
	mono := style.Of(style.Font("monospace"), style.FontSize(16))
	char := ShapeText("a", mono, 0).Width
	on := NewSignal(true)
	var inner, own, rich Element
	tt := NewTester(func() {
		Column().Style(style.Width(5*char+0.5), style.Align(style.Start), style.BreakAll(on)).Children(func() {
			inner = Text("ab cdef").Style(mono, style.Width(style.Fill))
			own = Text("ab cdef").Style(mono, style.Width(style.Fill), style.BreakAll(false))
			rich = RichText(func() {
				Text("ab ")
				Text("cdef").Style(style.FontWeight(style.Bold))
			}).Style(mono, style.Width(style.Fill))
		})
	}, 300, 300)
	lines := func(el Element) []string { return breakAllLines(tt.e.tcache[el.id].l) }
	if got := lines(inner); !slices.Equal(got, []string{"ab cd", "ef"}) {
		t.Errorf("inherited lines = %q, want [\"ab cd\" \"ef\"]", got)
	}
	if got := lines(rich); !slices.Equal(got, []string{"ab cd", "ef"}) {
		t.Errorf("inherited RichText lines = %q, want [\"ab cd\" \"ef\"]", got)
	}
	if got := lines(own); !slices.Equal(got, []string{"ab ", "cdef"}) {
		t.Errorf("s.BreakAll(false) lines = %q, want [\"ab \" \"cdef\"]", got)
	}
	on.Set(false)
	tt.Frame()
	if got := lines(inner); !slices.Equal(got, []string{"ab ", "cdef"}) {
		t.Errorf("lines once turned off = %q, want [\"ab \" \"cdef\"]", got)
	}
	on.Set(true)
	tt.Frame()
	if got := lines(inner); !slices.Equal(got, []string{"ab cd", "ef"}) {
		t.Errorf("lines once turned on again = %q, want [\"ab cd\" \"ef\"]", got)
	}
}

// TestBreakAllTextArea breaks the lines of a text area between any
// graphemes as its style or an ancestor's says, as CSS's word-break does
// a textarea's.
func TestBreakAllTextArea(t *testing.T) {
	mono := style.Of(style.Font("monospace"), style.FontSize(16))
	on := NewSignal(true)
	v := NewSignal("ab " + strings.Repeat("c", 40))
	tt := NewTester(func() {
		Column().Style(style.BreakAll(on)).Children(func() {
			TextArea(v).Label("area").Style(mono, style.Width(200), style.Height(120))
		})
	}, 300, 300)
	ed := editOf(t, tt, "area")
	lines := func() []string { return breakAllLines(ed.layoutOf(0)) }
	// The first line takes "ab " and as much of the word as fits.
	if got := lines(); len(got) < 2 || !strings.HasPrefix(got[0], "ab cc") {
		t.Errorf("text area lines = %q, want the word begun on the first", got)
	}
	on.Set(false)
	tt.Frame()
	if got := lines(); len(got) < 2 || got[0] != "ab " {
		t.Errorf("text area lines once turned off = %q, want the word on the next", got)
	}
}
