package editor

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

// The pointer moving unpressed over the editor after a press whose release
// it never heard, as one the app's OnInput took, hovers: it drags no
// selection.
func TestHoverAfterUnheardReleaseDoesNotDrag(t *testing.T) {
	ct := newEditorTest(t, "", "alpha beta gamma\nsecond line\nthird line\n")
	ct.st.OnInput = func(ev InputEvent) bool { return ev.Kind == InputPointerUp }
	ct.tt.Frame()
	ed := &ct.st.ed
	x, lh := ed.gutterW+4, ed.view.lineHeight
	ct.tt.ClickAt(x, lh/2)
	before := ct.st.Selection()
	ct.tt.MoveTo(ui.Point{X: x + 40, Y: 2*lh + lh/2})
	if got := ct.st.Selection(); got != before {
		t.Fatalf("hovering dragged the selection from %+v to %+v", before, got)
	}
}

// An editor unmounted while a press on it drags, then shown again, forgets
// the drag: the release went elsewhere, and the pointer moving over it
// hovers, as does the wheel turning.
func TestRemountMidDragForgetsDrag(t *testing.T) {
	st := &State{Buffer: NewBuffer("alpha beta gamma\nsecond line\nthird line\nfourth\n")}
	shown := ui.NewSignal(true)
	tt := newTester(func() {
		ui.Show(shown, func() { focus(View(st).Style(fillStyle)) })
	}, 600, 400)
	tt.Frame()
	ed := &st.ed
	x, lh := ed.gutterW+4, ed.view.lineHeight
	at := ui.Point{X: x, Y: lh / 2}
	tt.PressButton(at, 0, 1)
	if !ed.gesture.active {
		t.Fatal("the press started no drag")
	}
	shown.Set(false)
	tt.Frame()
	tt.ReleaseButton(at, 0)
	shown.Set(true)
	tt.Frame()
	if ed.gesture.active || ed.scrollbar.active {
		t.Fatalf("shown again still dragging: gesture %v, scroll bar %v", ed.gesture.active, ed.scrollbar.active)
	}
	before := st.Selection()
	tt.MoveTo(ui.Point{X: x + 40, Y: 2*lh + lh/2})
	if got := st.Selection(); got != before {
		t.Fatalf("hovering dragged the selection from %+v to %+v", before, got)
	}
}
