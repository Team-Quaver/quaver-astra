package richtext

import (
	"testing"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// QuoteIndent sets how far a level of quotation goes, apart from a list's
// Indent: a quotation's text starts that far in for each level, its bars
// at their levels' starts. Zero keeps three quarters of Indent.
func TestQuoteIndentSetsTheQuotationsRoom(t *testing.T) {
	for _, c := range []struct {
		theme Theme
		want  float32 // the text's start, two levels deep
	}{
		{Theme{Indent: 2}, 2 * 0.75 * 20},
		{Theme{Indent: 2, QuoteIndent: 1}, 2 * 10},
	} {
		doc := NewDocument(TextOf(
			para("Before"),
			Paragraph{Style: ParagraphStyle{Quote: true, QuoteDepth: 2}, Runs: []Run{{Text: "Quoted"}}},
		))
		th := c.theme
		th.QuoteBar, th.QuoteBarWidth = style.RGB(255, 0, 0), 3
		tt := ui.NewTester(func() {
			ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
				EditorBase(doc, EditorOptions{FontSize: 10, Theme: &th})
			})
		}, 300, 200)
		start := doc.Text().Len() - len("Quoted")
		doc.SetSelection(start, start)
		tt.Frame()
		caret, ok := doc.CaretRect()
		if !ok {
			t.Fatal("no caret")
		}
		if d := caret.X - c.want; d < -0.5 || d > 0.5 {
			t.Errorf("QuoteIndent %v: the quotation's text starts at %v, want %v", th.QuoteIndent, caret.X, c.want)
		}
		img := tt.Image()
		for _, x := range []int{1, int(c.want/2) + 1} {
			pixel := img.RGBAAt(x, int(caret.Y+caret.H/2))
			if pixel.R < 200 || pixel.G > 60 || pixel.B > 60 {
				t.Errorf("QuoteIndent %v: no quote bar at x %d", th.QuoteIndent, x)
			}
		}
		tt.Close()
	}
}
