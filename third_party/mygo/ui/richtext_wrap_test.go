package ui

import (
	"slices"
	"testing"

	"github.com/egoist/mygo/internal/text"
	"github.com/egoist/mygo/style"
)

// A link wrapped over lines of a narrow paragraph is one: a click on any
// of its lines opens it, the pointer is a hand over each and not over the
// words around it, and its focus ring goes around its words on each line.
func TestInlineLink(t *testing.T) {
	const url = "https://example.com/guide"
	tt := NewTester(func() {
		Column().Style(style.Padding(10), style.Align(style.Start)).Children(func() {
			RichText(func() {
				Text("Read ")
				Link("the documentation of the toolkit", url)
				Text(" to get started.")
			}).Label("para").Style(style.Width(180))
		})
	}, 200, 200)
	if want := []string{"Read the documentation of the toolkit to get started."}; !slices.Equal(shownTexts(tt), want) {
		t.Fatalf("the paragraph shows %q", shownTexts(tt))
	}
	tn := tt.e.ext[tt.find("para")].widget.(*textNode)
	lay, l, top := tn.layout()
	r := box(t, tt, "para")
	const start, end = 5, 5 + len("the documentation of the toolkit")
	lines := lay.Selection(start, end)
	if len(lines) < 2 {
		t.Fatalf("the link takes %d lines in a narrow paragraph", len(lines))
	}
	at := func(b text.Rect) Point { return Point{r.X + l + b.X + b.W/2, r.Y + top + b.Y + b.H/2} }
	first, last := lines[0], lines[len(lines)-1]
	if first.X <= 0 || last.Y <= first.Y {
		t.Errorf("the link's boxes %v", lines)
	}
	tt.MoveTo(at(last))
	if tt.Cursor() != style.CursorPointer {
		t.Errorf("the pointer is %v over the link's last line", tt.Cursor())
	}
	read := Point{r.X + l + 5, r.Y + top + first.Y + first.H/2}
	tt.MoveTo(read)
	if tt.Cursor() == style.CursorPointer {
		t.Error("the pointer is a hand over the text before the link")
	}
	tt.ClickAt(read)
	tt.ClickAt(at(last))
	tt.ClickAt(at(first))
	if got := tt.OpenedURLs(); !slices.Equal(got, []string{url, url}) {
		t.Fatalf("opened %q, want the link twice", got)
	}
	// The ring goes around its words, on each line.
	tt.Key(0, KeyTab)
	img := tt.Image()
	for _, b := range lines {
		p := at(b)
		if c := img.RGBAAt(int(p.X), int(r.Y+top+b.Y-2)); int(c.B) < int(c.R)+40 {
			t.Errorf("no focus ring above the link's box %v: %v", b, c)
		}
	}
}
