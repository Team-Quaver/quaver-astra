package main

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

// The list of colors chooses with the keys and the pointer, and the note's
// input takes the focus as the editor opens.
func TestFlyouts(t *testing.T) {
	a := newApp()
	main := ui.NewTester(a.view, 300, 240)
	list := ui.NewTester(a.listView, 180, float32(len(colors)*28+12))
	list.Key(0, ui.KeyDown)
	list.Key(0, ui.KeyDown)
	list.Key(0, ui.KeyEnter)
	main.Frame()
	if a.color.Peek() != 2 || !main.HasText("Yellow ▾") {
		t.Errorf("the keys chose %d, the window shows %q", a.color.Peek(), main.Texts())
	}
	if err := list.Hover("Blue"); err != nil {
		t.Fatal(err)
	}
	if a.hover.Peek() != 4 {
		t.Errorf("the pointer over Blue moved to %d", a.hover.Peek())
	}
	if err := list.Click("Purple"); err != nil {
		t.Fatal(err)
	}
	if a.color.Peek() != 5 {
		t.Errorf("a click chose %d", a.color.Peek())
	}
	editor := ui.NewTester(a.editorView, 260, 96)
	if !editor.Focused("Note text") {
		t.Fatal("the note's input does not have the focus")
	}
	editor.Type("Buy milk")
	main.Frame()
	if !main.HasText("Buy milk") {
		t.Errorf("the window shows %q", main.Texts())
	}
	for _, tt := range []*ui.Tester{main, list, editor} {
		if u := tt.Untracked(); len(u) > 0 {
			t.Errorf("signals read once, outside any binding, at %v", u)
		}
	}
}
