//go:build windows

package d3d11

import (
	"runtime"
	"testing"
	"weak"

	"github.com/egoist/mygo/internal/gpu/gputest"
	"github.com/egoist/mygo/internal/scene"
)

// TestTrimIdle checks that an idle renderer gives back the textures of
// its images, canvases, atlases and blurs, its instance buffer and what
// its builder keeps (#3329), and that the next frame makes them again and
// draws as the CPU renderer does, the canvases the scene only shows too.
func TestTrimIdle(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	for _, tc := range []struct {
		name  string
		scene *scene.Scene
	}{
		{"scene", gputest.Scene()},
		{"canvas", gputest.CanvasScene()},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := tc.scene
			r, err := New(hiddenWindow(t, s.Width, s.Height))
			if err != nil {
				t.Skip("no Direct3D 11:", err)
			}
			defer r.Release()
			if err := r.draw(s); err != nil {
				t.Fatal(err)
			}
			if err := r.present(1); err != nil {
				t.Fatal(err)
			}
			if r.instBuf == 0 || len(r.images)+len(r.canvases) == 0 {
				t.Fatal("the frame made no instance buffer, image or canvas texture")
			}
			// The next frames only show the canvases drawn.
			s.Canvases = nil
			r.TrimIdle()
			if len(r.images) != 0 || len(r.canvases) != 0 || r.mask.tex != 0 || r.color.tex != 0 || r.instBuf != 0 || r.instCap != 0 || len(r.b.Instances) != 0 {
				t.Errorf("idle renderer kept %d images, %d canvases, atlases %#x %#x, instance buffer %#x of %d, %d instances built",
					len(r.images), len(r.canvases), r.mask.tex, r.color.tex, r.instBuf, r.instCap, len(r.b.Instances))
			}
			if !r.idle || r.dev.idle != 1 {
				t.Errorf("idle = %v, the device counts %d idle renderers; want true, 1", r.idle, r.dev.idle)
			}
			r.TrimIdle() // again, as nothing drew since: no change
			if r.dev.idle != 1 {
				t.Errorf("trimming twice counts %d idle renderers, want 1", r.dev.idle)
			}
			for frame := range 2 {
				if err := r.draw(s); err != nil {
					t.Fatal(err)
				}
				pix, stride := r.readBack(t)
				gputest.Compare(t, "d3d11-after-idle-"+tc.name, pix, stride, s)
				if err := r.present(1); err != nil {
					t.Fatalf("frame %d: %v", frame, err)
				}
			}
			if r.idle || r.dev.idle != 0 {
				t.Errorf("after a frame: idle = %v, the device counts %d idle renderers; want false, 0", r.idle, r.dev.idle)
			}
		})
	}
}

// TestTrimIdleCountsRenderers checks that the device counts the renderers
// sharing it that are idle, so that the driver trims once all are, and
// that a renderer released while idle counts no more.
func TestTrimIdleCountsRenderers(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	s := gputest.Scene()
	a, err := New(hiddenWindow(t, s.Width, s.Height))
	if err != nil {
		t.Skip("no Direct3D 11:", err)
	}
	defer a.Release()
	b, err := New(hiddenWindow(t, s.Width, s.Height))
	if err != nil {
		t.Fatal(err)
	}
	released := false
	defer func() {
		if !released {
			b.Release()
		}
	}()
	if a.dev != b.dev {
		t.Skip("the renderers share no device")
	}
	d := a.dev
	for _, r := range []*Renderer{a, b} {
		if err := r.draw(s); err != nil {
			t.Fatal(err)
		}
	}
	a.TrimIdle()
	if d.idle != 1 || d.idle >= d.refs {
		t.Errorf("one of two renderers idle: the device counts %d of %d", d.idle, d.refs)
	}
	b.TrimIdle()
	if d.idle != 2 || d.idle < d.refs {
		t.Errorf("both renderers idle: the device counts %d of %d", d.idle, d.refs)
	}
	b.Release()
	released = true
	if d.idle != 1 {
		t.Errorf("after an idle renderer's release the device counts %d idle, want 1", d.idle)
	}
	if err := a.draw(s); err != nil {
		t.Fatal(err)
	}
	pix, stride := a.readBack(t)
	gputest.Compare(t, "d3d11-after-device-trim", pix, stride, s)
	if d.idle != 0 {
		t.Errorf("after a frame the device counts %d idle, want 0", d.idle)
	}
}

// TestSweepReleasesCollectedImages checks that the sweep, as frames go
// by, frees the texture of an image collected without waiting for the
// frames that free those not drawn, and keeps a live one's.
func TestSweepReleasesCollectedImages(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	r, err := New(hiddenWindow(t, 64, 64))
	if err != nil {
		t.Skip("no Direct3D 11:", err)
	}
	defer r.Release()
	live := scene.NewImageRGBA(16, 16, make([]byte, 16*16*4))
	stale := scene.NewImageRGBA(16, 16, make([]byte, 16*16*4))
	liveID, staleID := live.ID(), stale.ID()
	if r.imageView(live) == 0 || r.imageView(stale) == 0 {
		t.Fatal("could not upload both images")
	}
	liveTexture := r.images[liveID]
	staleSource := weak.Make(stale)
	stale = nil
	runtime.GC()
	if staleSource.Value() != nil {
		t.Fatal("texture cache retains the source image")
	}
	r.sweep()
	if r.images[staleID] != nil {
		t.Error("the sweep kept the collected image's texture")
	}
	if r.images[liveID] != liveTexture {
		t.Error("the sweep freed the texture of a live image")
	}
	runtime.KeepAlive(live)
}
