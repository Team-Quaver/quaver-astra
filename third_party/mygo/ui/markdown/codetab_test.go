package markdown

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

// TestCodeBlockTabs indents code with tabs of 4 columns, as the editor
// does, on every system: without a tab size, a tab is as wide as the
// system's text stack sets it, a single space in a browser.
func TestCodeBlockTabs(t *testing.T) {
	src := "```\n    b\n```\n\n```\n\tb\n```"
	// At a size where 4 spaces aren't the 28 points of macOS's own stops.
	o := &Options{Theme: &Theme{FontSize: 24}}
	tt := ui.NewTester(func() { View(src, o) }, 600, 400)
	width := func(s string) float32 {
		r, ok := tt.Find(s)
		if !ok {
			t.Fatalf("no %q in %q", s, tt.Texts())
		}
		return r.W
	}
	// As wide as 4 spaces, each box rounded up to a whole pixel.
	if a, b := width("\tb"), width("    b"); a != b {
		t.Errorf("a tab and a letter are %v wide, 4 spaces and the letter %v", a, b)
	}
}

// A hook's TabSize sets the block's tab stops: a tab as wide as two
// spaces at 2.
func TestCodeBlockTabSize(t *testing.T) {
	src := "```js\n  b\n```\n\n```js\n\tb\n```"
	o := &Options{Theme: &Theme{FontSize: 24}, CodeBlock: func(b *CodeBlockView) {
		b.TabSize = 2
		DefaultCodeBlock(b)
	}}
	tt := ui.NewTester(func() { View(src, o) }, 600, 400)
	tab, ok1 := tt.Find("\tb")
	spaces, ok2 := tt.Find("  b")
	if !ok1 || !ok2 {
		t.Fatalf("no code in %q", tt.Texts())
	}
	if tab.W != spaces.W {
		t.Errorf("a tab and a letter are %v wide, 2 spaces and the letter %v", tab.W, spaces.W)
	}
}
