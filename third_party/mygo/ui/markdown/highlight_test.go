package markdown

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// TestViewHighlightText: a TextHighlight on a view finds its term in
// paragraphs, emphasis, inline code, headings, lists, quotes, tables and
// code blocks, in what the view shows rather than in its source, but not
// in its controls' labels, and follows the text streaming in.
func TestViewHighlightText(t *testing.T) {
	const src = "# Find go\n\nGo is **go**, and `go run` runs it.\n\n- a go item\n\n> go quoted\n\n| lang | go? |\n| --- | --- |\n| Go | yes |\n\n```go\npackage main // go\n```\n\n[a link to golang](https://go.dev/go)\n"
	text := ui.NewSignal(src)
	done := ui.NewSignal(false)
	h := &ui.TextHighlight{Terms: func() []string { return []string{"go"} }}
	tt := ui.NewTester(func() {
		Stream(text, done, nil).HighlightText(h)
	}, 700, 1200)
	tt.Advance(time.Second)
	tt.Advance(16 * time.Millisecond)
	// Find go, Go, go, go (run), go item, go quoted, go?, Go, go (the
	// comment; the fence's language is a label, left out), golang; not
	// the link's address.
	if got, want := h.Count(), 10; got != want {
		t.Errorf("count %d, want %d", got, want)
	}
	text.Set(src + "\nOne more go.\n")
	tt.Advance(time.Second)
	tt.Advance(16 * time.Millisecond)
	if got, want := h.Count(), 11; got != want {
		t.Errorf("count %d after more streamed in, want %d", got, want)
	}
}
