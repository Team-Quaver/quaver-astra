package editor

import (
	"strings"
	"testing"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// An edit paints its line again alone, also where the editor draws
// another theme than the window's: its copy with the accent faded, as the
// window is not active, or a Themed's.
func TestEditPaintsItsLineInAnotherTheme(t *testing.T) {
	// painted is how many elements an edit paints anew.
	painted := func(active, themed bool) int {
		st := &State{Buffer: NewBuffer(strings.Repeat("value\n", 100))}
		dark := ui.DarkTheme()
		tt := newTester(func() {
			if !themed {
				View(st).Style(fillStyle)
				return
			}
			ui.Themed(dark).Style(fillStyle).Children(func() { View(st).Style(fillStyle) })
		}, 600, 400)
		tt.SetWindowActive(active)
		for range 3 {
			tt.Frame()
		}
		from := tt.Stats().Painted
		st.Buffer.Edit(Edit{Text: "x"})
		tt.Frame()
		if row := tt.Image().RGBAAt(5, 5); themed != (row.R < 128) {
			t.Fatalf("themed %v, the editor's background is %v", themed, row)
		}
		return tt.Stats().Painted - from
	}
	want := painted(true, false)
	if got := painted(false, false); got != want {
		t.Errorf("in an inactive window an edit paints %d elements, want %d", got, want)
	}
	// The Themed is one more around it.
	if got := painted(true, true); got != want+1 {
		t.Errorf("in a Themed an edit paints %d elements, want %d", got, want+1)
	}
}

// The selection keeps the faded accent of a window not active as the
// editor updates, and has its own again once it is.
func TestSelectionFollowsTheWindowsAccent(t *testing.T) {
	st := &State{Buffer: NewBuffer("value\n"), NoActiveLine: true}
	tt := newTester(func() { View(st).Style(fillStyle) }, 300, 100)
	selection := func() style.Color { return st.ed.theme.Selection }
	st.Select(0, 5)
	tt.Frame()
	active := selection()
	tt.SetWindowActive(false)
	tt.Frame()
	faded := selection()
	if faded == active {
		t.Fatal("the selection kept the accent of an active window")
	}
	st.Refresh()
	tt.Frame()
	if got := selection(); got != faded {
		t.Fatalf("an update of an inactive window's editor turned its selection from %v to %v", faded, got)
	}
	tt.SetWindowActive(true)
	tt.Frame()
	if got := selection(); got != active {
		t.Fatalf("active again, the selection is %v, want %v", got, active)
	}
}
