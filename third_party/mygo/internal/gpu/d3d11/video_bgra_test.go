//go:build windows

package d3d11

import (
	"runtime"
	"testing"

	"github.com/egoist/mygo/internal/scene"
)

func TestDirectBGRA(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	r, err := New(hiddenWindow(t, 64, 48))
	if err != nil {
		t.Skip(err)
	}
	defer r.Release()
	img := scene.NewImageRGBA(64, 48, nil)
	img.Restore = func() []byte { t.Fatal("unexpected CPU conversion"); return nil }
	rect := scene.Rect{W: 64, H: 48}
	s := &scene.Scene{Width: 64, Height: 48, Images: []*scene.Image{img}, Ops: []scene.Op{{Kind: scene.OpImage, ImageIdx: 1, Rect: rect, Src: rect}}}
	const pitch = 64*4 + 16
	data := make([]byte, pitch*48)
	img.Surface = &scene.Surface{Format: scene.SurfaceBGRA}
	img.Surface.Planes[0] = scene.Plane{Pix: data, Stride: pitch}
	var cached *texture
	for _, red := range []byte{250, 70} {
		for y := range 48 {
			for x := range 64 {
				i := y*pitch + 4*x
				data[i], data[i+2], data[i+3] = 10, red, 255
			}
		}
		img.Changed()
		if err := r.draw(s); err != nil {
			t.Fatal(err)
		}
		r.sweep()
		current := r.images[img.ID()]
		if current == nil || !current.bgra || (cached != nil && current != cached) {
			t.Fatal("BGRA texture was discarded or replaced between frames")
		}
		cached = current
		pixels, stride := r.readBack(t)
		i := stride*24 + 32*4
		if pixels[i] != 10 || pixels[i+2] != red || pixels[i+3] != 255 {
			t.Fatalf("BGRA %v", pixels[i:i+4])
		}
	}
	img.Surface = nil
	img.Pix = make([]byte, 64*48*4)
	img.Changed()
	if r.imageView(img) == 0 || r.images[img.ID()].bgra {
		t.Fatal("stale BGRA texture")
	}
}

func TestBGRATextureLimit(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	r, err := New(hiddenWindow(t, 64, 48))
	if err != nil {
		t.Skip(err)
	}
	defer r.Release()
	// Exercise both axes without allocating a device-sized image.
	r.maxTexture = 32
	for _, size := range [][2]int{{64, 24}, {24, 64}, {32, 32}} {
		w, h := size[0], size[1]
		img := scene.NewImageRGBA(w, h, nil)
		s := &scene.Surface{Format: scene.SurfaceBGRA}
		s.Planes[0] = scene.Plane{Pix: make([]byte, 4*w*h), Stride: 4 * w}
		img.Surface = s
		img.Restore = func() []byte { return s.RGBA(nil, w, h) }
		if r.imageView(img) == 0 {
			t.Fatalf("no view for %dx%d", w, h)
		}
		got := r.images[img.ID()]
		if got.w != w*32/max(w, h) || got.h != h*32/max(w, h) || got.bgra != (max(w, h) == 32) {
			t.Fatalf("%dx%d: got %dx%d, direct BGRA %v", w, h, got.w, got.h, got.bgra)
		}
	}
}
