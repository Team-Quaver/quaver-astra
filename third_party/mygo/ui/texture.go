package ui

import (
	"sync/atomic"
	"weak"

	"github.com/egoist/mygo/internal/imagesrc"
)

// The textures of native modules (*native.Texture, internal/texture) show
// in an Image as bitmaps do. Package ui knows them as imagesrc.Frames,
// and sizes and paints them through textureOn, which the first texture
// the program makes sets (imagesrc.Enable), so that apps without one link
// none of this.

type textureFuncs struct {
	size  func(src ImageSource) [2]float32
	paint func(p *Painter, src ImageSource, box Rect, fit Fit)
}

var textureOn atomic.Pointer[textureFuncs]

type textureHook struct{}

func (textureHook) EnableFrames() {
	textureOn.Store(&textureFuncs{size: textureSize, paint: paintTexture})
}

func init() { imagesrc.Register(textureHook{}) }

// textureSize is textureFuncs.size: the last frame's pixels, as DIPs.
func textureSize(src ImageSource) [2]float32 {
	f, ok := src.(imagesrc.Frames)
	if !ok {
		return [2]float32{}
	}
	w, h := f.Size()
	return [2]float32{w, h}
}

// textureWatch is who a texture's next frame paints again: an element of
// a window, which it holds weakly, as the texture may outlive it.
type textureWatch struct {
	e   weak.Pointer[engine]
	id  nodeID
	gen uint32
}

// paintTexture is textureFuncs.paint: the frame a native module presented
// last, whose next paints again the element painting it, and nothing
// else.
func paintTexture(p *Painter, src ImageSource, box Rect, fit Fit) {
	f, ok := src.(imagesrc.Frames)
	if !ok {
		return
	}
	e, id := p.e, p.id
	key := textureWatch{e: weak.Make(e), id: id}
	if id != 0 {
		key.gen = e.n(id).gen
	}
	img := f.Frame(key, func() {
		e := key.e.Value()
		if e == nil {
			return
		}
		e.host.post(func() {
			if key.id == 0 {
				e.markAll(dirtyPaint)
			} else if int(key.id) < len(e.nodes) && e.n(key.id).gen == key.gen {
				e.mark(key.id, dirtyPaint)
			}
		})
	})
	if img == nil || img.W == 0 || img.H == 0 {
		return
	}
	iw, ih := float32(img.W), float32(img.H)
	p.image(img, box, p.fitted(box, iw, ih, fit), iw, ih, false)
}
