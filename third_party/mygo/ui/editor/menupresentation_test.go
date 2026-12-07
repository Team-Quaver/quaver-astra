package editor

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

// The editor's context menu draws in the window while the window draws its
// menus (ui.Context.SetMenuPresentation).
func TestCodeEditorMenuDrawnInTheWindow(t *testing.T) {
	st := &State{Buffer: NewBuffer("hello world")}
	tt := newTester(func() {
		c := ui.Current()
		c.SetMenuPresentation(ui.PopoverMenus)
		focus(View(st).Style(fillStyle))
	}, 600, 400)
	tt.Frame()
	tt.RightClickAt(ui.Point{X: 300, Y: 200})
	if menu := tt.Menu(); len(menu) != 0 || !tt.HasText("Select All") {
		t.Fatalf("Menu() %q, drawn %v", menu, tt.HasText("Select All"))
	}
	if err := tt.Click("Select All"); err != nil {
		t.Fatal(err)
	}
	ct := &editorTest{t: t, st: st, tt: tt}
	ct.want("[hello world]")
	if tt.HasText("Select All") {
		t.Fatal("the menu stayed open after a choice")
	}
}
