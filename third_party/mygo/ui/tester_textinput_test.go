package ui

import (
	"testing"

	"github.com/egoist/mygo/style"
)

// TextInputActive and TextCaret tell what the window tells the system of
// the focused element: whether it takes text, whether it turned input
// methods off, and where they compose.
func TestTesterTextInputActive(t *testing.T) {
	text, fixed := NewSignal("hello"), NewSignal("read")
	tt := NewTester(func() {
		Column().Children(func() {
			TextInput(text).Label("name").Style(style.Width(200))
			TextInput(fixed).ReadOnly(true).Label("fixed").Style(style.Width(200))
			Button("go")
		})
	}, 300, 200)
	if active, _ := tt.TextInputActive(); active {
		t.Fatal("nothing focused takes text")
	}
	if _, ok := tt.TextCaret(); ok {
		t.Fatal("input methods compose with nothing focused")
	}
	for _, c := range []struct {
		click       string
		active, off bool
	}{{"name", true, false}, {"go", false, false}, {"fixed", false, false}} {
		if err := tt.Click(c.click); err != nil {
			t.Fatal(err)
		}
		active, off := tt.TextInputActive()
		if active != c.active || off != c.off {
			t.Errorf("%s focused: TextInputActive %v, %v, want %v, %v", c.click, active, off, c.active, c.off)
		}
		caret, ok := tt.TextCaret()
		if ok != (c.active && !c.off) {
			t.Errorf("%s focused: input methods compose %v", c.click, ok)
		}
		if ok {
			box, _ := tt.Find(c.click)
			if caret.H <= 0 || !box.Contains(Point{X: caret.X, Y: caret.Y + caret.H/2}) {
				t.Errorf("%s focused: the caret %v is not in the input %v", c.click, caret, box)
			}
		}
	}
	if err := tt.Click("name"); err != nil {
		t.Fatal(err)
	}
	tt.SetFocused(false)
	tt.Frame()
	if active, _ := tt.TextInputActive(); active {
		t.Fatal("a window without the keyboard takes text")
	}
}
