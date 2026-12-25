//go:build windows && (amd64 || arm64)

package video

import (
	"github.com/egoist/mygo/internal/scene"
	"github.com/egoist/mygo/ui"
)

// On Windows, a decoder draws each picture into a texture of its own
// Direct3D 11 device, in BGRA, shares it with the window's by an NT
// handle and a keyed mutex on key 0, and Media Foundation's engine or a
// plugin's hands it over with PictureD3D11.

// A SharedTexture is a texture in BGRA that a producer shares with the
// window's Direct3D 11 renderer by an NT handle, guarded by a keyed mutex
// on key 0: ShareTexture gives it an id unique among all the textures the
// app's producers ever share, which renderers open it once by.
//
// The producer owns the handle: it stays open, and the texture valid,
// until the engine closes, as VideoEngine's contract says. A texture made
// again, such as at a new size, is shared again for a new id.
type SharedTexture struct {
	handle uintptr
	id     uint64
}

// ShareTexture returns a shared texture of handle, an NT handle of a
// Direct3D 11 texture in BGRA that its producer has shared (by
// IDXGIResource1::CreateSharedHandle) with a keyed mutex, or nil for 0.
func ShareTexture(handle uintptr) *SharedTexture {
	if handle == 0 {
		return nil
	}
	return &SharedTexture{handle: handle, id: scene.NextNativeID()}
}

// PictureD3D11 returns a picture of a shared texture, which the window's
// Direct3D 11 renderer draws without a copy once it opened the handle.
// rgba, unless nil, reads the texture back into premultiplied RGBA, for
// the CPU renderer, captures and smaller levels, on the main thread; only
// the producer's device reads its texture, so it gives that function
// (Media Foundation's engine copies it through a staging texture of its
// own device). With nil the picture shows on the GPU alone, and those
// paths get no pixels.
//
// The function runs on the main thread while the producer may be decoding
// on the same device, so the producer serializes its context, as the
// engine does with ID3D10Multithread and a lock of its own. The engine
// holds the texture's keyed mutex on key 0 only while it writes a
// picture, never across a decode: the renderer waits at most 100 ms for
// it and gives up on the picture for that frame.
func PictureD3D11(t *SharedTexture, w, h int, rgba func(dst []byte) []byte) ui.VideoPicture {
	if t == nil || t.handle == 0 || w <= 0 || h <= 0 {
		return ui.VideoPicture{}
	}
	s := &scene.Surface{Format: scene.SurfaceBGRA, Native: t.handle, NativeID: t.id}
	return picture(s, w, h, rgba)
}
