//go:build windows

package d3d11

import (
	"unsafe"

	"github.com/egoist/mygo/internal/scene"
)

// bgraView uploads opaque or premultiplied BGRA without a CPU swizzle.
// Preserve Image.Restore for screenshots. Stride can include row padding.
func (r *Renderer) bgraView(img *scene.Image, p scene.Plane) uintptr {
	w, h := img.W, img.H
	if w <= 0 || h <= 0 || w > len(p.Pix)/4 || p.Stride < 4*w || uint64(p.Stride) > 1<<32-1 || h-1 > (len(p.Pix)-4*w)/p.Stride {
		return 0
	}
	id := img.ID()
	t := r.images[id]
	if t != nil && (!t.bgra || t.w != w || t.h != h) {
		freeTexture(t)
		delete(r.images, id)
		t = nil
	}
	if t == nil {
		t = &texture{bgra: true}
		if r.planeTexture(t, w, h, formatB8G8R8A8Unorm, p) != nil {
			freeTexture(t)
			return 0
		}
		r.images[id] = t
	} else if t.ver != img.Version() {
		call(r.ctx, ctxUpdateSubresource, t.tex, 0, 0, uintptr(unsafe.Pointer(&p.Pix[0])), uintptr(p.Stride), 0)
	}
	t.ver = img.Version()
	t.lastFrame = r.frame
	return t.srv
}
