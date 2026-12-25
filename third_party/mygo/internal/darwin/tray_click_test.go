//go:build darwin && !ios

package darwin

import "testing"

// TestSecondaryClick tells a status item's right-clicks from its clicks: the
// right button's, and the primary button's with Control held, whatever else is.
func TestSecondaryClick(t *testing.T) {
	const (
		leftUp, rightUp                 = 2, 4
		shift, control, option, command = 1 << 17, 1 << 18, 1 << 19, 1 << 20
	)
	for _, c := range []struct {
		typ, flags uint
		want       bool
	}{
		{leftUp, 0, false},
		{leftUp, shift, false},
		{leftUp, option, false},
		{leftUp, command, false},
		{leftUp, control, true},
		{leftUp, control | shift, true},
		{rightUp, 0, true},
		{rightUp, control, true},
	} {
		if got := secondaryClick(c.typ, c.flags); got != c.want {
			t.Errorf("type %d, flags %#x: %v, want %v", c.typ, c.flags, got, c.want)
		}
	}
}

// TestClickedCopy finds the copy of a menu bar item that a click hit from the
// pointer's place on screen and the click's place in the item's window: here a
// copy on an external display, far from the item's window.
func TestClickedCopy(t *testing.T) {
	got := clickedCopy(NSPoint{X: 2251, Y: 1422}, NSPoint{X: 30, Y: 12}, NSSize{Width: 54, Height: 24})
	want := NSRect{Origin: NSPoint{X: 2221, Y: 1410}, Size: NSSize{Width: 54, Height: 24}}
	if got != want {
		t.Errorf("clickedCopy = %+v, want %+v", got, want)
	}
}

// TestItemFrame keeps the copy clicked while the item's window keeps the frame
// it had at the click, and goes back to the window's frame without a click or
// once the window moved.
func TestItemFrame(t *testing.T) {
	window := NSRect{Origin: NSPoint{X: 159, Y: 1050}, Size: NSSize{Width: 54, Height: 24}}
	clicked := NSRect{Origin: NSPoint{X: 2221, Y: 1410}, Size: NSSize{Width: 54, Height: 24}}
	if got := itemFrame(window, NSRect{}, NSRect{}); got != window {
		t.Errorf("no click: %+v, want the window's %+v", got, window)
	}
	if got := itemFrame(window, clicked, window); got != clicked {
		t.Errorf("clicked: %+v, want the copy's %+v", got, clicked)
	}
	moved := window
	moved.Origin.X -= 40
	if got := itemFrame(moved, clicked, window); got != moved {
		t.Errorf("window moved: %+v, want its new frame %+v", got, moved)
	}
}

// TestClickedItem takes a click whose pointer is in the item's window as a
// click on the item itself, whatever the click's place in the window says,
// which macOS 26 and 27 make the item's middle wherever the click landed.
func TestClickedItem(t *testing.T) {
	window := NSRect{Origin: NSPoint{X: 159, Y: 1050}, Size: NSSize{Width: 54, Height: 24}}
	if got := clickedItem(window, NSPoint{X: 190, Y: 1060}, NSPoint{X: 12, Y: 3}); got != window {
		t.Errorf("click on the item: %+v, want the window's %+v", got, window)
	}
	want := NSRect{Origin: NSPoint{X: 2221, Y: 1410}, Size: window.Size}
	if got := clickedItem(window, NSPoint{X: 2251, Y: 1422}, NSPoint{X: 30, Y: 12}); got != want {
		t.Errorf("click on a copy: %+v, want %+v", got, want)
	}
}

// TestAboveScreen finds how far the menu bar item of a hidden menu bar is over
// the top of its screen, with a screen beside it and one above it.
func TestAboveScreen(t *testing.T) {
	below := NSRect{Origin: NSPoint{X: -1920, Y: -223}, Size: NSSize{Width: 1920, Height: 1080}}
	above := NSRect{Origin: NSPoint{X: -1920, Y: 857}, Size: NSSize{Width: 1920, Height: 1080}}
	beside := NSRect{Size: NSSize{Width: 1512, Height: 982}}
	for _, c := range []struct {
		name    string
		x, y    float64
		screens []NSRect
		want    float64
	}{
		{"in the menu bar", -680, 827, []NSRect{beside, below}, 0},
		{"hidden", -680, 857, []NSRect{beside, below}, 30},
		{"sliding", -680, 839, []NSRect{beside, below}, 12},
		{"hidden, into the screen above", -680, 857, []NSRect{above, below}, 30},
		{"in the menu bar of the screen above", -680, 1907, []NSRect{below, above}, 0},
		{"on no screen's menu bar", 4000, 857, []NSRect{beside, below}, 0},
	} {
		item := NSRect{Origin: NSPoint{X: c.x, Y: c.y}, Size: NSSize{Width: 29, Height: 30}}
		if got := aboveScreen(item, c.screens); got != c.want {
			t.Errorf("%s: %v, want %v", c.name, got, c.want)
		}
	}
}
