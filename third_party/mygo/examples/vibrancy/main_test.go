package main

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// Over the window's material, the sidebar draws no background, and a
// material chosen there shows how to set it; where no material shows, the
// sidebar draws its own and the pane says why.
func TestVibrancy(t *testing.T) {
	a := newApp("sidebar")
	tt := ui.NewTester(a.view, 880, 640)
	tt.SetVibrancy(true)
	alpha := func(x, y int) uint8 {
		img := tt.Image()
		return img.Pix[img.PixOffset(x, y)+3]
	}
	if alpha(100, 600) != 0 || alpha(600, 600) != 255 {
		t.Errorf("over the material, the sidebar's alpha is %d and the pane's %d; want 0 and 255", alpha(100, 600), alpha(600, 600))
	}
	// How far down the sidebar Mica sits depends on the system's fonts;
	// scroll it into the window first.
	for range 20 {
		if r, ok := tt.Find("Mica"); !ok || r.Y+r.H <= 640 {
			break
		}
		tt.Scroll(ui.Point{X: 100, Y: 400}, 0, 40)
	}
	if err := tt.Click("Mica"); err != nil {
		t.Fatal(err)
	}
	if a.chosen.Peek() != "mica" || !tt.HasText("win.SetVibrancy(mygo.VibrancyMica)") {
		t.Errorf("chose %q, texts %q", a.chosen.Peek(), tt.Texts())
	}
	if err := tt.Click("Hide Sidebar"); err != nil {
		t.Fatal(err)
	}
	for tt.Animating() { // as it slides out
		tt.Advance(50 * time.Millisecond)
	}
	if !a.collapsed.Peek() || alpha(100, 600) != 255 {
		t.Errorf("the sidebar shows after Hide Sidebar: collapsed %v, alpha %d", a.collapsed.Peek(), alpha(100, 600))
	}
	if err := tt.Click("Show Sidebar"); err != nil {
		t.Fatal(err)
	}
	for tt.Animating() { // as it slides back in
		tt.Advance(50 * time.Millisecond)
	}
	tt.SetVibrancy(false)
	if alpha(100, 600) != 255 || !tt.HasText("This window shows no material here, so the sidebar draws a background of its own: materials show on macOS, and on Windows 11 22H2 and later.") {
		t.Errorf("without a material, the sidebar's alpha is %d, texts %q", alpha(100, 600), tt.Texts())
	}
	if u := tt.Untracked(); len(u) > 0 {
		t.Errorf("signals read once, outside any binding, at %v", u)
	}
}
