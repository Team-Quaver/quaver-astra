package editor

import (
	"bytes"
	"fmt"
	"testing"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// A mounted diff follows the edits of both its texts, in either layout,
// and so do the bindings that read its changes, with no Refresh.
func TestDiffFollowsBothTexts(t *testing.T) {
	const w, h = 400, 200
	view := func(d *DiffState) *ui.Tester {
		tt := ui.NewTester(func() {
			DiffView(d).Style(style.Width(w), style.Height(h-20))
			ui.Text(func() string {
				added, deleted := d.Stats()
				return fmt.Sprintf("+%d -%d", added, deleted)
			})
		}, w, h)
		tt.Frame()
		return tt
	}
	for _, layout := range []DiffLayout{DiffSplit, DiffUnified} {
		for _, c := range []struct {
			name     string
			old, new string // the texts they become
			change   func(d *DiffState)
		}{
			{"lines added to the old text", "a\nx\ny\nb\nc\n", "a\nB\nc\n", func(d *DiffState) { d.Old.Edit(Edit{Start: 2, End: 2, Text: "x\ny\n"}) }},
			{"a deleted line edited", "a\nq\nc\n", "a\nB\nc\n", func(d *DiffState) { d.Old.Edit(Edit{Start: 2, End: 3, Text: "q"}) }},
			{"the old text reset", "a\nB\nc\n", "a\nB\nc\n", func(d *DiffState) { d.Old.Reset("a\nB\nc\n") }},
			{"the new text edited", "a\nb\nc\n", "a\nx\nc\n", func(d *DiffState) { d.New.Edit(Edit{Start: 2, End: 3, Text: "x"}) }},
			{"another old buffer edited", "a\nq\nc\n", "a\nB\nc\n", func(d *DiffState) {
				d.Old = NewBuffer("a\nz\nz\nc\n")
				d.Refresh()
				d.Old.Edit(Edit{Start: 2, End: 5, Text: "q"})
			}},
		} {
			t.Run(fmt.Sprint(layout, " ", c.name), func(t *testing.T) {
				d := &DiffState{Old: NewBuffer("a\nb\nc\n"), New: NewBuffer("a\nB\nc\n"), Layout: layout}
				tt := view(d)
				c.change(d)
				tt.Frame()
				fresh := view(&DiffState{Old: NewBuffer(c.old), New: NewBuffer(c.new), Layout: layout})
				if got, want := tt.Texts(), fresh.Texts(); fmt.Sprint(got) != fmt.Sprint(want) {
					t.Errorf("shows %q, a viewer of the same texts %q", got, want)
				}
				if !bytes.Equal(tt.Image().Pix, fresh.Image().Pix) {
					t.Error("does not look as a viewer of the same texts")
				}
			})
		}
	}
}

// The words marked in a deleted line follow the edits of the new line it is
// compared with, which is not the line it is painted with.
func TestDiffDeletedWordsFollowTheNewText(t *testing.T) {
	view := func(new string) (*DiffState, *ui.Tester) {
		d := &DiffState{Old: NewBuffer("a\none two\nsix ten\nc\n"), New: NewBuffer(new), Layout: DiffUnified}
		tt := ui.NewTester(func() { DiffView(d).Style(style.Width(400), style.Height(200)) }, 400, 200)
		tt.Frame()
		return d, tt
	}
	d, tt := view("a\none 2\nsix 10\nc\n")
	at := len("a\none 2\n")
	d.New.Edit(Edit{Start: at, End: at + len("six"), Text: "five"})
	tt.Frame()
	_, fresh := view("a\none 2\nfive 10\nc\n")
	if !bytes.Equal(tt.Image().Pix, fresh.Image().Pix) {
		t.Error("does not look as a viewer of the same texts")
	}
}
