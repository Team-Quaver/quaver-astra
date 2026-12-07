package ui

import (
	"fmt"
	"testing"

	"github.com/egoist/mygo/style"
)

// An element's Size is read as a signal is, as before 1.0 a view read an
// element's Bounds each frame: what reads it follows the box as the
// window or the layout resizes it.
func TestElementSize(t *testing.T) {
	var size Reader[Size]
	tt := NewTester(func() {
		Column().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
			panel := Box().Style(style.Width(style.Percent(50)), style.Height(30))
			size = panel.Size()
			Text(func() string { return fmt.Sprintf("%.0f×%.0f", size.Get().Width, size.Get().Height) })
		})
	}, 200, 100)
	tt.Frame()
	if got := size.Peek(); got != (Size{100, 30}) {
		t.Errorf("size %v, want 100×30", got)
	}
	if !tt.HasText("100×30") {
		t.Errorf("the text reads %q, want 100×30", tt.Texts())
	}
	tt.Resize(300, 100)
	tt.Frame()
	if got := size.Peek(); got != (Size{150, 30}) {
		t.Errorf("resized, size %v, want 150×30", got)
	}
	if !tt.HasText("150×30") {
		t.Errorf("resized, the text reads %q, want 150×30", tt.Texts())
	}
}
