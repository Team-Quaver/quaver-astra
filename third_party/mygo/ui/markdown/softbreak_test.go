package markdown

import (
	"slices"
	"testing"

	"github.com/egoist/mygo/ui"
)

// A soft break within a paragraph shows as a space, as CommonMark reads it,
// or as a line break of its own, as Options.PreserveLineBreaks says.
func TestPreserveLineBreaks(t *testing.T) {
	const src = "First line\nSecond line\n"
	tt := ui.NewTester(func() { View(src, nil) }, 400, 300)
	tt.Frame()
	if got := tt.Texts(); !slices.Contains(got, "First line Second line") {
		t.Errorf("texts %q, want the soft break as a space", got)
	}
	one, ok := tt.Find("First line Second line")
	if !ok {
		t.Fatal("no paragraph in the view")
	}

	tt = ui.NewTester(func() {
		View(src, &Options{PreserveLineBreaks: true})
	}, 400, 300)
	tt.Frame()
	if got := tt.Texts(); !slices.Contains(got, "First line\nSecond line") {
		t.Errorf("texts %q, want the soft break as a line break", got)
	}
	two, ok := tt.Find("First line\nSecond line")
	if !ok {
		t.Fatal("no paragraph in the view")
	}
	if two.H <= one.H {
		t.Errorf("the paragraph is %v high, want more than the %v of one line", two.H, one.H)
	}
}

// The lines of a list item's text keep their own lines too.
func TestPreserveLineBreaksInList(t *testing.T) {
	const src = "- one\n  two\n"
	tt := ui.NewTester(func() {
		View(src, &Options{PreserveLineBreaks: true})
	}, 400, 300)
	tt.Frame()
	if got := tt.Texts(); !slices.Contains(got, "one\ntwo") {
		t.Errorf("texts %q, want the item's lines kept", got)
	}
}

// The text copied keeps the lines the view shows, and the Markdown copied
// keeps them as hard breaks.
func TestPreserveLineBreaksCopy(t *testing.T) {
	const src = "First line\nSecond line\n"
	tt := ui.NewTester(func() {
		View(src, &Options{PreserveLineBreaks: true})
	}, 400, 300)
	tt.Frame()
	r, ok := tt.Find("First line\nSecond line")
	if !ok {
		t.Fatal("no paragraph in the view")
	}
	tt.ClickAt(ui.Point{X: r.X + 2, Y: r.Y + r.H/2})
	tt.Command("selectAll")
	tt.Command("copy")
	if got := tt.Clipboard(); got != "First line\nSecond line" {
		t.Errorf("copied %q, want the lines kept", got)
	}
	tt.Key(ui.Cmd|ui.Shift, ui.KeyC)
	if got := tt.Clipboard(); got != "First line\\\nSecond line" {
		t.Errorf("copied as Markdown %q, want a hard break", got)
	}
}
