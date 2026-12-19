//go:build linux && !android && (amd64 || arm64 || loong64)

package linux

import (
	"testing"

	"github.com/egoist/mygo/internal/platform"
)

func TestPointerAxes(t *testing.T) {
	getTime, getAxis := gdkEventGetTime, gdkEventGetAxis
	t.Cleanup(func() {
		gdkEventGetTime, gdkEventGetAxis = getTime, getAxis
	})
	gdkEventGetTime = func(ptr) uint32 { return 1234 }
	axes := map[int32]float64{gdkAxisXTilt: 0.25, gdkAxisYTilt: -0.5, gdkAxisRotation: 0.75}
	gdkEventGetAxis = func(_ ptr, axis int32, value *float64) bool {
		v, ok := axes[axis]
		if ok {
			*value = v
		}
		return ok
	}

	time, tiltX, tiltY, twist := pointerAxes(0, platform.PointerPen)
	if time != 1234 || tiltX != 23 || tiltY != -45 || twist != 270 {
		t.Errorf("pen sample = %v ms, tilt %d/%d, twist %d", time, tiltX, tiltY, twist)
	}
	if time, x, y, rotation := pointerAxes(0, platform.PointerMouse); time != 1234 || x != 0 || y != 0 || rotation != 0 {
		t.Errorf("mouse sample = %v ms, tilt %d/%d, twist %d", time, x, y, rotation)
	}
}

func TestAxisDegrees(t *testing.T) {
	for _, c := range []struct {
		name  string
		value float64
		want  int
	}{
		{"left", -1, -90}, {"half right", 0.5, 45}, {"vertical", 0, 0},
		{"clamped right", 2, 90}, {"three-quarter turn", 0.75, 270}, {"full turn", 1, 0},
	} {
		t.Run(c.name, func(t *testing.T) {
			got := axisTiltDegrees(c.value)
			if c.name == "three-quarter turn" || c.name == "full turn" {
				got = axisRotationDegrees(c.value)
			}
			if got != c.want {
				t.Errorf("conversion(%v) = %d, want %d", c.value, got, c.want)
			}
		})
	}
}
