//go:build !mygo_noinspector

package ui

import (
	"testing"

	"github.com/egoist/mygo/style"
)

// TestMenuPresentationInspectorFields: the inspector's fields keep the
// system's menus in a window that draws its own.
func TestMenuPresentationInspectorFields(t *testing.T) {
	var box Element
	tt, in := inspected(drawingMenus(func() {
		Column().Style(style.Padding(20)).Children(func() {
			Box().Ref(&box).Key("box").Style(style.Width(120), style.Height(40))
		})
	}))
	openInspector(tt, in)
	handle(func() { in.choose(box.id) })
	tt.Frame()
	if err := tt.Click("Width value"); err != nil {
		t.Fatal(err)
	}
	tt.Key(Shift, KeyF10)
	if tt.SystemMenu() == nil || tt.HasText("Select All") {
		t.Fatalf("the inspector's field: system menu %v, drawn %v", tt.SystemMenu() != nil, tt.HasText("Select All"))
	}
}
