package markdown

import (
	"bytes"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// TestEditedTableColumns makes a table's columns as narrow as its cells
// again once the widest is gone, also in a table that ends the document,
// which stays open. Only while it is written do they never shrink.
func TestEditedTableColumns(t *testing.T) {
	const table = "| a | b |\n|---|---|\n| 1 | 2 |\n"
	const wide = table + "| a much longer cell | 3 |\n"
	width := func(tt *ui.Tester) float32 {
		t.Helper()
		tt.Frame()
		r, ok := tt.Find("1")
		if !ok {
			t.Fatalf("no cell among %q", tt.Texts())
		}
		return r.W
	}
	want := width(ui.NewTester(func() { View(table, nil) }, 600, 400))

	src := ui.NewSignal(wide)
	tt := ui.NewTester(func() { View(src.Get, nil) }, 600, 400)
	before := width(tt)
	if before <= want {
		t.Fatalf("the column of the longer cell is %v wide, that without it %v", before, want)
	}
	src.Set(table)
	if got := width(tt); got != want {
		t.Errorf("View: the column is %v wide without its longest cell, want %v", got, want)
	}

	src, done := ui.NewSignal(wide), ui.NewSignal(false)
	tt = ui.NewTester(func() { Stream(src.Get, done.Get, &Options{Reveal: &Reveal{Unit: AtOnce}}) }, 600, 400)
	tt.Frame()
	tt.Advance(time.Second)
	src.Set(table)
	if got := width(tt); got != before {
		t.Errorf("Stream: the column went from %v to %v wide while the table is written", before, got)
	}
	done.Set(true)
	tt.Frame()
	tt.Advance(time.Second)
	if got := width(tt); got != want {
		t.Errorf("Stream: the column is %v wide once written, want %v", got, want)
	}
}

// TestEditedLargeTableColumns is TestEditedTableColumns for a table large
// enough to keep its rows as text is appended: the last cell shrinks as
// what follows makes it a link.
func TestEditedLargeTableColumns(t *testing.T) {
	head := "| a | b |\n|---|---|\n" + strings.Repeat("| 1 | 2 |\n", 200)
	src := ui.NewSignal(head + "| 1 | [x](http://example.com/a/long/path")
	tt := ui.NewTester(func() { View(src.Get, nil) }, 600, 400)
	tt.Frame()
	src.Update(func(s string) string { return s + ") |\n" })
	tt.Frame()
	got, _ := tt.Find("b")
	tt = ui.NewTester(func() { View(src.Peek(), nil) }, 600, 400)
	tt.Frame()
	if want, _ := tt.Find("b"); got.W != want.W {
		t.Errorf("the column is %v wide, want %v", got.W, want.W)
	}
}

// TestEditedListDelimiter shows a list's numbers with the delimiter they
// have now.
func TestEditedListDelimiter(t *testing.T) {
	src := ui.NewSignal("1. one\n2. two\n")
	tt := ui.NewTester(func() { View(src.Get, nil) }, 600, 400)
	tt.Frame()
	src.Set("1) one\n2) two\n")
	tt.Frame()
	if got, want := tt.Texts(), []string{"1)", "one", "2)", "two"}; !slices.Equal(got, want) {
		t.Errorf("shows %q, want %q", got, want)
	}
}

// TestEditedTableAlign aligns a table's header as its delimiter row says
// now, though the header stays where it was.
func TestEditedTableAlign(t *testing.T) {
	const before = "| a | a longer header |\n|---|---|\n| 1 | 2 |\n"
	const after = "| a | a longer header |\n|---|--:|\n| 1 | a cell longer than the header |\n"
	src := ui.NewSignal(before)
	tt := ui.NewTester(func() { View(src.Get, nil) }, 600, 400)
	tt.Frame()
	src.Set(after)
	tt.Frame()
	fresh := ui.NewTester(func() { View(after, nil) }, 600, 400)
	fresh.Frame()
	if !bytes.Equal(tt.Image().Pix, fresh.Image().Pix) {
		t.Error("the table isn't drawn as a new view draws it")
	}
}
