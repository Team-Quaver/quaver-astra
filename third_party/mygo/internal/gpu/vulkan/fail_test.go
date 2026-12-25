//go:build linux && !android && (amd64 || arm64 || loong64)

package vulkan

import (
	"testing"

	"github.com/ebitengine/purego"

	"github.com/egoist/mygo/internal/gpu/gputest"
	"github.com/egoist/mygo/internal/scene"
)

// failing has the function of Vulkan at fn go through stand until t ends:
// stand is given the function itself, and what it is called with.
// A function of fewer than five arguments ignores those past its own.
func failing(t *testing.T, fn *uintptr, stand func(real uintptr, a [5]uintptr) uintptr) {
	real := *fn
	*fn = purego.NewCallback(func(a, b, c, d, e uintptr) uintptr { return stand(real, [5]uintptr{a, b, c, d, e}) })
	t.Cleanup(func() { *fn = real })
}

// noMemory is VK_ERROR_OUT_OF_HOST_MEMORY, as Vulkan returns it.
const noMemory = 0xffffffff

// A frame whose upload finds no memory fails, and the next draws all of it:
// what was not uploaded does not count as there.
func TestFailedUploadIsTriedAgain(t *testing.T) {
	o := offscreen(t)
	r := o.r
	fail := false
	failing(t, &r.d.vk.createBuffer, func(real uintptr, a [5]uintptr) uintptr {
		if fail {
			return noMemory
		}
		return call(real, a[0], a[1], a[2], a[3])
	})
	s := &scene.Scene{Width: 64, Height: 64, Clear: scene.Color{A: 255}, MaskAtlas: scene.NewAtlas(1, 64, 64)}
	x, y, _ := s.MaskAtlas.Alloc(16, 16)
	s.Glyphs = []scene.Glyph{{X: 8, Y: 8, W: 16, H: 16, U: uint16(x), V: uint16(y), UW: 16, VH: 16, Color: scene.Color{R: 255, A: 255}}}
	s.Ops = []scene.Op{{Kind: scene.OpGlyphs, End: 1}}
	glyph := func(c byte) {
		pix := make([]byte, 16*16)
		for i := range pix {
			pix[i] = c
		}
		s.MaskAtlas.Put(x, y, 16, 16, pix, 16)
	}
	// fails draws a frame that has no memory for its first upload.
	fails := func(what string) {
		t.Helper()
		r.waitAll()
		for i := range r.slots {
			for _, h := range r.slots[i].host {
				r.freeHostBuffer(h)
			}
			r.slots[i].host = nil
		}
		fail = true
		if err := o.Draw(s); err == nil {
			t.Fatalf("%s: the frame drew without memory", what)
		}
		fail = false
	}
	draws := func(what string) {
		t.Helper()
		gputest.Compare(t, "vulkan-failed-upload-"+what, render(t, o, s), s.Width*4, s)
	}

	// The buffers frames are read back into are made before the frame.
	for i := range o.read {
		b, err := r.newHostBuffer(64*64*4, true)
		if err != nil {
			t.Fatal(err)
		}
		o.read[i] = b
	}
	glyph(255)
	fails("the empty image")
	if r.empty != nil {
		t.Error("the image standing for none was kept without its pixel")
	}
	draws("empty")

	glyph(100)
	fails("a change of the atlas")
	draws("change")

	s.MaskAtlas.Grow()
	fails("a new atlas")
	draws("new")
}
