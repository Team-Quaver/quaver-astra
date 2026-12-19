package editor

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestDiffBarOpenFollowsTheFindBar(t *testing.T) {
	state := &DiffState{Old: NewBuffer("one\ntwo\n"), New: NewBuffer("one\nthree\n")}
	if state.BarOpen() {
		t.Fatal("a new diff view has no bar")
	}
	state.Find("one")
	if !state.BarOpen() {
		t.Fatal("Find opens the bar")
	}
}

// With NoCaretFind a bare caret puts nothing in the find bar.
func TestDiffFindWithoutTheWordAtTheCaret(t *testing.T) {
	for _, no := range []bool{false, true} {
		d := &DiffState{Old: NewBuffer("alpha\n"), New: NewBuffer("alpha\n"), ExpandUnchanged: true, NoCaretFind: no}
		tt := newTester(func() { DiffView(d).Style(fillStyle) }, 600, 300)
		tt.Frame()
		tt.Frame()
		tt.ClickAt(450, d.eds[1].view.lineHeight/2)
		tt.Frame()
		tt.Key(ui.Cmd, ui.KeyF)
		tt.Frame()
		tt.Frame()
		if !d.BarOpen() {
			t.Fatalf("NoCaretFind %v: no bar", no)
		}
		if got := d.eds[1].find.query; (got == "") != no {
			t.Fatalf("NoCaretFind %v: query %q", no, got)
		}
	}
}
