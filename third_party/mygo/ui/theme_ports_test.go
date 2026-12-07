package ui

import (
	"testing"
	"time"

	"github.com/egoist/mygo/style"
)

// inverseFills shows a tooltip and a toast in a window of theme th, and
// returns the colors they are filled with.
func inverseFills(t *testing.T, th *Theme) (tooltip, toast style.Color) {
	t.Helper()
	tt := NewTester(func() {
		c := Current()
		c.SetTheme(th)
		Column().Style(style.Padding(40)).Children(func() {
			Button("Save").Tooltip("Save the note").OnClick(func() { c.Toast("Saved") })
		})
	}, 400, 300)
	// Left of the text, inside the padding.
	fill := func(s string) style.Color {
		r := textBox(tt, s)
		if r.W == 0 {
			t.Fatalf("no text %q; texts %q", s, tt.Texts())
		}
		return themePixel(tt, r.X-3, r.Y+r.H/2)
	}
	// Past the delay, then past its fading in.
	tt.Hover("Save")
	tt.Advance(time.Second)
	tt.Advance(time.Second)
	tooltip = fill("Save the note")
	tt.Click("Save")
	tt.Advance(time.Second)
	return tooltip, fill("Saved")
}

// Tooltips and toasts are filled with the theme's Inverse, its text color
// where it sets none.
func TestInverseFillsTooltipsAndToasts(t *testing.T) {
	th := *DarkTheme()
	if tooltip, toast := inverseFills(t, &th); tooltip != th.Text || toast != th.Text {
		t.Errorf("a dark theme fills a tooltip with %v and a toast with %v, not its text color %v", tooltip, toast, th.Text)
	}
	th.Inverse, th.InverseText = style.Hex("#3a3a40"), style.Hex("#f2f2f7")
	if tooltip, toast := inverseFills(t, &th); tooltip != th.Inverse || toast != th.Inverse {
		t.Errorf("a theme fills a tooltip with %v and a toast with %v, not its Inverse %v", tooltip, toast, th.Inverse)
	}
}

// SetTheme inside a Themed sets the window's theme: the root takes it,
// and so does what follows the scope, which keeps its own.
func TestThemedSetThemeInside(t *testing.T) {
	dark, light, other := DarkTheme(), LightTheme(), DarkTheme()
	other.Background = style.Hex("#101040")
	var text Element
	var after *Theme
	tt := NewTester(func() {
		Current().SetTheme(dark)
		Row().Style(style.Gap(16), style.Align(style.Start)).Children(func() {
			Themed(light).Style(style.Padding(8)).Children(func() {
				text = Text("preview")
				Current().SetTheme(other)
			})
			after = Current().Theme()
		})
	}, 400, 300)
	if got := themePixel(tt, 390, 290); got != other.Background {
		t.Errorf("SetTheme inside a Themed leaves the window %v, want %v", got, other.Background)
	}
	if after != other {
		t.Errorf("after the scope, Context.Theme() is %p, want the window's new %p", after, other)
	}
	if got := textColor(text); got != light.Text {
		t.Errorf("the scope's text is %v, want its own theme's %v", got, light.Text)
	}
}
