package ui

import (
	"testing"

	"github.com/egoist/mygo/style"
)

// TestSelectedLook: Selected shows an element as chosen in the accent, as
// before 1.0, with the accent's text color; faded in a window drawn
// inactive; following its signal; and a Checked style of the app's draws
// over it. Assistive technology reads it as checked.
func TestSelectedLook(t *testing.T) {
	on := NewSignal(true)
	tt := NewTester(func() {
		Column().Style(style.Padding(10), style.Gap(4), style.Align(style.Start)).Children(func() {
			Box().Label("Chosen").Style(style.Width(80), style.Height(20)).Selected(on)
			Box().Label("Other").Style(style.Width(80), style.Height(20)).Selected(false)
			Box().Label("Styled").Style(style.Width(80), style.Height(20), style.Checked(style.Background(style.Palette.Danger))).Selected(true)
		})
	}, 200, 200)
	look := func(label string) (bg, fg style.Color) {
		st := tt.e.style(tt.find(label))
		return st.Background, st.TextColor
	}
	if bg, fg := look("Chosen"); bg != style.Palette.Accent || fg != style.Palette.AccentText {
		t.Errorf("selected: background %v, text %v; want the accent", bg, fg)
	}
	if bg, fg := look("Other"); bg.IsSet() || fg.IsSet() {
		t.Errorf("not selected: background %v, text %v", bg, fg)
	}
	if bg, fg := look("Styled"); bg != style.Palette.Danger || fg != style.Palette.AccentText {
		t.Errorf("the app's Checked style: background %v, text %v", bg, fg)
	}
	if !tt.Checked("Chosen") || tt.Checked("Other") {
		t.Errorf("checked: chosen %v, other %v", tt.Checked("Chosen"), tt.Checked("Other"))
	}
	th := tt.e.theme
	r := tt.e.windowRect(tt.e.shownBox(tt.find("Chosen")))
	x, y := r.X+r.W/2, r.Y+r.H/2
	if got, want := themePixel(tt, x, y), th.Resolve(th.Accent); got != want {
		t.Errorf("paints %v, want the accent %v", got, want)
	}
	tt.SetWindowActive(false)
	if got, want := themePixel(tt, x, y), th.Resolve(th.InactiveAccent); got != want {
		t.Errorf("inactive window: paints %v, want %v", got, want)
	}
	tt.SetWindowActive(true)
	handle(func() { on.Set(false) })
	tt.Frame()
	if bg, _ := look("Chosen"); bg.IsSet() || tt.Checked("Chosen") {
		t.Errorf("unselected: background %v, checked %v", bg, tt.Checked("Chosen"))
	}
}
