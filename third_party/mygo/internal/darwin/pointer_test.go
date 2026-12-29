//go:build darwin && !ios

package darwin

import (
	"testing"

	"github.com/ebitengine/purego"
	"github.com/egoist/mygo/internal/platform"
)

func TestTabletTilt(t *testing.T) {
	for _, c := range []struct {
		tilt NSPoint
		x, y int
	}{
		{NSPoint{}, 0, 0},
		{NSPoint{X: 0.5}, 45, 0}, // leaning right
		{NSPoint{X: -1}, -90, 0},
		{NSPoint{Y: 0.5}, 0, -45}, // away from the user
		{NSPoint{Y: -1}, 0, 90},   // toward the user
		{NSPoint{X: 2, Y: 2}, 90, -90},
	} {
		if x, y := tabletTilt(c.tilt); x != c.x || y != c.y {
			t.Errorf("tabletTilt(%v) = %d, %d, want %d, %d", c.tilt, x, y, c.x, c.y)
		}
	}
}

func TestNormalizeTabletTwist(t *testing.T) {
	for _, c := range []struct {
		degrees float64
		want    int
	}{
		{-1, 359}, {0, 0}, {90, 90}, {359, 359}, {360, 0}, {721, 1}, {359.6, 0},
	} {
		if got := normalizeTwist(c.degrees); got != c.want {
			t.Errorf("normalizeTwist(%v) = %d, want %d", c.degrees, got, c.want)
		}
	}
}

func TestMouseDeviceTrackpadTouchSubtype(t *testing.T) {
	load()
	var setField func(uintptr, uint32, int64)
	purego.RegisterLibFunc(&setField, libCG, "CGEventSetIntegerValueField")
	withPool(func() {
		ev := msgMouseEvent(
			class("NSEvent"),
			sel("mouseEventWithType:location:modifierFlags:timestamp:windowNumber:context:eventNumber:clickCount:pressure:"),
			1, // NSEventTypeLeftMouseDown
			NSPoint{X: 10, Y: 10},
			0, 0, 0, 0, 0, 1, 1,
		)
		cg := uintptr(send(ev, "CGEvent"))
		setField(cg, 7, 3) // kCGMouseEventSubtype: NSEventSubtypeTouch (indirect trackpad)
		ev = send(class("NSEvent"), "eventWithCGEvent:", cg)
		if got := sendInt(ev, "subtype"); got != 3 {
			t.Fatalf("event subtype = %d, want 3 (NSEventSubtypeTouch)", got)
		}
		if kind, pressure, known := mouseDevice(ev); kind != platform.PointerMouse || pressure != 0 || known {
			t.Fatalf("mouseDevice(NSEventSubtypeTouch) = (%v, %v, %v), want (%v, 0, false)", kind, pressure, known, platform.PointerMouse)
		}
	})
}
