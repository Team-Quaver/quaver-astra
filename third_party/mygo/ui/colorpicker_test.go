package ui

import (
	"testing"

	"github.com/egoist/mygo/internal/platform"
	"github.com/egoist/mygo/style"
)

func TestColorPicker(t *testing.T) {
	color := NewSignal(style.Hex("#3b82f6"))
	var changed *int
	tt := NewTester(func() {
		changed = changes(color)
		ColorPicker(color)
	}, 400, 500)
	// A swatch.
	tt.Click("Red")
	if c := color.Peek(); c != style.Hex("#ef4444") || *changed != 1 {
		t.Fatalf("Red: %v (%d changes)", hexOf(c), *changed)
	}
	tree := accessOn(tt)
	if n := accessNode(t, tree, RoleButton, "Red"); n.States&platform.AccessChecked == 0 {
		t.Errorf("the swatch chosen: %+v", n)
	}
	// The hex typed.
	tt.Click("Hex")
	tt.Key(Cmd, KeyA)
	tt.Type("#00ff0080")
	if c := color.Peek(); c != style.Hex("#00ff0080") {
		t.Fatalf("typed: %v", hexOf(c))
	}
	if n := accessNode(t, tt.accessTree(), RoleTextField, "Hex"); n.Value != "#00ff0080" {
		t.Errorf("the hex shows %q as typed", n.Value)
	}
	// The square: its top-right corner is the hue itself; its bottom black.
	sq := accessNode(t, tt.accessTree(), RoleSlider, "Saturation and brightness").Bounds
	tt.ClickAt(Point{float32(sq.X + sq.W - 1), float32(sq.Y + 1)})
	if h := toHSVA(color.Peek()); h.s < 0.98 || h.v < 0.98 || h.h < 115 || h.h > 125 {
		t.Fatalf("the top-right corner: %v (%+v)", hexOf(color.Peek()), h)
	}
	if n := accessNode(t, tt.accessTree(), RoleTextField, "Hex"); n.Value != hexOf(color.Peek()) {
		t.Errorf("the hex shows %q, not the square's %s", n.Value, hexOf(color.Peek()))
	}
	// Let go at the bottom-left corner before a frame: black, though the
	// pointer went back.
	tt.e.event(platform.SurfaceEvent{Kind: platform.PointerMove, X: sq.X + sq.W - 1, Y: sq.Y + 1})
	tt.e.event(platform.SurfaceEvent{Kind: platform.PointerDown, X: sq.X + sq.W - 1, Y: sq.Y + 1, Clicks: 1})
	tt.e.event(platform.SurfaceEvent{Kind: platform.PointerUp, X: sq.X + 1, Y: sq.Y + sq.H - 1})
	tt.e.event(platform.SurfaceEvent{Kind: platform.PointerMove, X: sq.X + sq.W - 1, Y: sq.Y + 1})
	tt.Frame()
	if h := toHSVA(color.Peek()); h.v > 0.02 {
		t.Errorf("let go at the bottom-left corner before a frame: %v (%+v)", hexOf(color.Peek()), h)
	}
	// A gray keeps the hue it came from.
	tt.ClickAt(Point{float32(sq.X + 1), float32(sq.Y + sq.H/2)})
	tt.Key(0, KeyRight)
	if h := toHSVA(color.Peek()); h.h < 115 || h.h > 125 {
		t.Errorf("out of the grays, the hue is %v", h.h)
	}
	// The app sets another color.
	color.Set(style.Hex("#ffffff"))
	tt.Frame()
	if n := accessNode(t, tt.accessTree(), RoleTextField, "Hex"); n.Value != "#ffffff" {
		t.Errorf("the hex shows %q", n.Value)
	}
	if n := accessNode(t, tt.accessTree(), RoleSlider, "Hue"); n.Max != 360 || n.Now != 0 {
		t.Errorf("the hue: %+v", n)
	}
	// The opacity's slider.
	op := accessNode(t, tt.accessTree(), RoleSlider, "Opacity")
	tt.send(platform.SurfaceEvent{Kind: platform.AccessAction, ID: op.ID, Action: platform.AccessDecrement})
	if c := color.Peek(); c.A != 252 {
		t.Errorf("the opacity decremented: %v", hexOf(c))
	}
}

func TestColorWell(t *testing.T) {
	color := NewSignal(style.Hex("#3b82f6"))
	tt := NewTester(func() { ColorWell(color).Label("Tint") }, 400, 500)
	tree := accessOn(tt)
	if n := accessNode(t, tree, RoleColorWell, "Tint"); n.Value != "#3b82f6" || n.States&platform.AccessExpanded != 0 {
		t.Fatalf("the well: %+v", n)
	}
	tt.Click("Tint")
	if _, ok := tt.Find("Red"); !ok {
		t.Fatal("the picker did not open")
	}
	tt.Click("Green")
	if c := color.Peek(); c != style.Hex("#22c55e") {
		t.Errorf("chose %v", hexOf(c))
	}
	if n := accessNode(t, tt.accessTree(), RoleColorWell, "Tint"); n.Value != "#22c55e" || n.States&platform.AccessExpanded == 0 {
		t.Errorf("the well: %+v", n)
	}
	tt.Key(0, KeyEscape)
	if _, ok := tt.Find("Red"); ok {
		t.Error("Escape left the picker open")
	}
}

// TestColorPickerBudget checks what a drag in the square costs: the
// square, the sliders, the chip, the hex and the swatches chosen, not
// every swatch.
func TestColorPickerBudget(t *testing.T) {
	color := NewSignal(style.Hex("#3b82f6"))
	tt := NewTester(func() { ColorPicker(color) }, 400, 500)
	tt.Frame()
	sq := tt.e.absRect(tt.find("Saturation and brightness"))
	tt.PressButton(Point{sq.X + 10, sq.Y + 10}, 0, 1)
	before := tt.Stats()
	tt.MoveTo(Point{sq.X + 20, sq.Y + 20})
	s := tt.Stats()
	if n := s.Bindings - before.Bindings; n > 12 {
		t.Errorf("a move of a drag ran %d bindings", n)
	}
	if n := s.Made - before.Made; n != 0 {
		t.Errorf("a move of a drag made %d elements", n)
	}
}
