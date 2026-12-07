//go:build !mygo_noinspector

package ui

import (
	"testing"

	"github.com/egoist/mygo/style"
)

// TestInspectorDirection lays the window out right to left with the
// inspector's toggle, and back, the panel staying left to right.
func TestInspectorDirection(t *testing.T) {
	tt, in := inspected(func() {
		Row().Label("row").Style(style.Width(400)).Children(func() { Box().Label("box").Style(style.Width(50), style.Height(20)) })
	})
	openInspector(tt, in)
	if err := tt.Click("RTL"); err != nil {
		t.Fatal(err)
	}
	at := func() float32 { return tt.e.absRect(tt.find("box")).X - tt.e.absRect(tt.find("row")).X }
	if !tt.e.rtl || at() != 350 {
		t.Fatalf("the toggle did not lay the window out right to left: box at %v", at())
	}
	if tt.e.rtlAt(tt.find("Close")) {
		t.Error("the panel is not left to right")
	}
	tt.Click("RTL")
	if tt.e.rtl || at() != 0 {
		t.Error("the toggle did not lay the window out left to right again")
	}
}
