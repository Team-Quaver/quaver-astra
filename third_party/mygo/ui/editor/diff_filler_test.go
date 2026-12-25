package editor

import (
	"bytes"
	"testing"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// The room beside a wrapped line's rows is blank, and that beside a line
// the other side lacks is hatched: a line broken where it wrapped turns
// one into the other in a row as high as before.
func TestDiffFillerFollowsABrokenLine(t *testing.T) {
	view := func(new string) (*DiffState, *ui.Tester) {
		d := &DiffState{Old: NewBuffer("a\none\nc\n"), New: NewBuffer(new), Wrap: true}
		tt := ui.NewTester(func() { DiffView(d).Style(style.Width(300), style.Height(200)) }, 300, 200)
		tt.Frame()
		return d, tt
	}
	d, tt := view("a\none two three four\nc\n")
	top := d.LineTop(DiffOld, 2)
	at := len("a\none two")
	d.New.Edit(Edit{Start: at, End: at + 1, Text: "\n"})
	tt.Frame()
	if got := d.LineTop(DiffOld, 2); got != top {
		t.Fatalf("the line below is at %v, was at %v: the row is to be as high as before", got, top)
	}
	if _, fresh := view("a\none two\nthree four\nc\n"); !bytes.Equal(tt.Image().Pix, fresh.Image().Pix) {
		t.Error("does not look as a viewer of the same texts")
	}
}
