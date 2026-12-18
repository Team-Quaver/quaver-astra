package markdown

import (
	"slices"
	"testing"

	"github.com/egoist/mygo/ui"
)

// An <img> within text shows its description as a Markdown image does,
// and the tags of a <picture> around it show as nothing (#3983).
func TestInlineHTMLImage(t *testing.T) {
	const src = "Markdown image: ![Medium severity](https://example.com/m.png) done.\n\n" +
		"HTML image: <img src=\"https://example.com/m.png\" alt=\"Medium severity\" width=\"62\"> done.\n\n" +
		"Picture: <picture><source media=\"(prefers-color-scheme: dark)\" srcset=\"d.svg\"><img src='l.png' alt='Medium severity'></picture> done.\n\n" +
		"No alt: <img src=x.png/> and <IMG SRC=y.png ALT=Fish&amp;chips> done.\n\n" +
		"Formatting: <kbd>Ctrl</kbd> and <b>bold</b> done.\n"
	var o Options
	tt := ui.NewTester(func() { View(src, &o) }, 1200, 600)
	tt.Frame()
	got := tt.Texts()
	for _, want := range []string{
		"Markdown image: [Medium severity] done.",
		"HTML image: [Medium severity] done.",
		"Picture: [Medium severity] done.",
		"No alt: [image] and [Fish&chips] done.",
		"Formatting: Ctrl and bold done.",
	} {
		if !slices.Contains(got, want) {
			t.Errorf("no %q in %q", want, got)
		}
	}
}
