//go:build windows

package d3d11

import (
	"runtime"
	"testing"

	"github.com/egoist/mygo/internal/scene"
)

// TestFirstFrameWaitsForGPU checks that the first frame a renderer
// presents waits for the GPU to draw it before Render returns, as the
// window then shows (FirstFrame), and that the frames after it do not:
// DWM showed the window's background until the GPU had drawn the frame,
// which flashed in before the content (#3746).
func TestFirstFrameWaitsForGPU(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	r, err := New(hiddenWindow(t, 200, 150))
	if err != nil {
		t.Skip("no Direct3D 11:", err)
	}
	defer r.Release()
	waits := 0
	prev := awaitFirst
	awaitFirst = func(r *Renderer) bool {
		waits++
		drawn := prev(r)
		t.Logf("the GPU drew the first frame within the wait: %v", drawn)
		return drawn
	}
	defer func() { awaitFirst = prev }()

	for i, bg := range []scene.Color{{R: 220, G: 30, B: 30, A: 255}, {R: 30, G: 220, B: 30, A: 255}, {R: 30, G: 30, B: 220, A: 255}} {
		if err := r.Render(&scene.Scene{Width: 200, Height: 150, Background: bg}); err != nil {
			t.Fatal(err)
		}
		if waits != 1 {
			t.Fatalf("after frame %d: the GPU was waited for after %d frames; want the first alone", i+1, waits)
		}
	}
}
