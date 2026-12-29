//go:build linux && !android && (amd64 || arm64 || loong64)

package linux

import (
	"image"
	"slices"
	"sync"
	"unsafe"
)

// framePool holds the buffers of a surface's frames drawn in memory,
// which GTK's textures keep, as GBytes, for as long as they live (#3687).
// A frame goes into a buffer GTK let go of, which holds a frame shown
// before, so that only what changed since is copied into it: the damage
// of the frames presented in between, as EGL's buffer age has renderers
// do, and as GTK 3 kept the buffers of its Wayland windows. That spares
// each frame a copy of the whole window into memory malloc'd anew, whose
// churn grew the heap of C while a window drew.
//
// A buffer GTK lets go of goes back to the pool, two at most. A spare no
// frame took for spareAge frames is freed as a frame is presented, as
// Mesa's Wayland EGL frees the buffers of a swapchain a window no longer
// cycles through: GTK holding one more frame once, as when two frames come
// before it draws, would otherwise leave a spare for good while frames
// keep coming, each taking the newest spare and giving back the one
// before (#4211). Idle frees the spares left as the window rests, as do
// the buffers GTK holds as the pool closes once GTK lets go of them.
type framePool struct {
	// alloc and free get and give back the memory of buffers: g_malloc
	// and g_free, but in tests.
	alloc func(n int) unsafe.Pointer
	free  func(unsafe.Pointer)

	// The fields below are framesMu's, as GTK lets go of buffers on any
	// thread.

	// spare are the buffers GTK let go of.
	spare []*frameBuf
	// frame counts the frames presented; damage is that of the last
	// frameHistory of them, by frame%frameHistory.
	frame  uint64
	damage [frameHistory]frameDamage
	closed bool
}

// frameHistory is how many frames back the damage is known: a buffer
// holding an older frame takes the whole of a new one.
const frameHistory = 4

// frameDamage is what a frame changed of the one before: rects of its
// width×height pixels, or all of them.
type frameDamage struct {
	width, height int
	rects         []image.Rectangle
	whole         bool
}

// spareAge is how many frames a spare can go untaken before it is freed.
const spareAge = 20

// frameBuf is a buffer of a frame: stride×height bytes at mem, which
// hold the pixels of frame (0 for none) of its pool, and was a spare since
// the pool's frame spareSince.
type frameBuf struct {
	pool                  *framePool
	mem                   unsafe.Pointer
	stride, width, height int
	frame, spareSince     uint64
	key                   ptr
}

func (b *frameBuf) bytes() []byte { return unsafe.Slice((*byte)(b.mem), b.stride*b.height) }

// The buffers of the pools, those GTK holds and the spare ones, by the
// key their GBytes' destroy notification gets.
var (
	framesMu  sync.Mutex
	frameBufs = map[ptr]*frameBuf{}
	frameKey  ptr
)

// present copies a frame of width×height pixels, stride bytes a row in
// pix, which changed the last one within damage (nil for all of it), into
// a buffer, which it returns for GTK to hold until it calls release with
// its key. The renderer is free to draw into pix again as it returns.
func (p *framePool) present(pix []byte, stride, width, height int, damage []image.Rectangle) *frameBuf {
	framesMu.Lock()
	p.frame++
	p.damage[p.frame%frameHistory] = frameDamage{width: width, height: height, rects: slices.Clone(damage), whole: damage == nil}
	// The newest spare of the size, which takes the least copying.
	var b *frameBuf
	for _, s := range p.spare {
		if s.stride == stride && s.width == width && s.height == height && (b == nil || s.frame > b.frame) {
			b = s
		}
	}
	kept := p.spare[:0]
	for _, s := range p.spare {
		switch {
		case s == b:
		case s.stride != stride || s.width != width || s.height != height:
			p.drop(s) // of a size the window had
		case p.frame-s.spareSince > spareAge:
			p.drop(s) // no frame took it for long: newer spares served
		default:
			kept = append(kept, s)
		}
	}
	clear(p.spare[len(kept):])
	p.spare = kept
	if b == nil {
		frameKey++
		b = &frameBuf{pool: p, mem: p.alloc(stride * height), stride: stride, width: width, height: height, key: frameKey}
		frameBufs[b.key] = b
	}
	rects, whole := p.since(b.frame, width, height)
	b.frame = p.frame
	framesMu.Unlock()

	// Neither GTK nor another frame has b now: copy without the lock.
	dst := b.bytes()
	if whole {
		copy(dst, pix[:stride*height])
		return b
	}
	bounds := image.Rect(0, 0, width, height)
	for _, r := range rects {
		r = r.Intersect(bounds)
		for y := r.Min.Y; y < r.Max.Y; y++ {
			i, j := y*stride+r.Min.X*4, y*stride+r.Max.X*4
			copy(dst[i:j], pix[i:j])
		}
	}
	return b
}

// since returns what changed of the frames after frame, those the pool
// knows of, of width×height pixels: whole when it can't tell.
func (p *framePool) since(frame uint64, width, height int) (rects []image.Rectangle, whole bool) {
	if frame == 0 || p.frame-frame > frameHistory {
		return nil, true
	}
	bounds := image.Rect(0, 0, width, height)
	covered := false
	for f := frame + 1; f <= p.frame; f++ {
		d := &p.damage[f%frameHistory]
		if d.whole || d.width != width || d.height != height {
			return nil, true
		}
		// Renderers report a full repaint as one window-sized rectangle.
		// It covers every other pixel change, but keep checking for a
		// whole frame or a resize above: those copy row padding too.
		if len(d.rects) == 1 && d.rects[0] == bounds {
			rects, covered = d.rects, true
		} else if !covered {
			rects = append(rects, d.rects...)
		}
	}
	return rects, false
}

// releaseFrame takes back the buffer of key, which GTK let go of, on any
// thread.
func releaseFrame(key ptr) {
	framesMu.Lock()
	defer framesMu.Unlock()
	b := frameBufs[key]
	if b == nil {
		return
	}
	p := b.pool
	if p.closed {
		p.drop(b)
		return
	}
	b.spareSince = p.frame
	p.spare = append(p.spare, b)
	if len(p.spare) > 2 {
		// Keep the spares of the latest frames, which take the least.
		oldest := 0
		for i, s := range p.spare {
			if s.frame < p.spare[oldest].frame {
				oldest = i
			}
		}
		p.drop(p.spare[oldest])
		p.spare = slices.Delete(p.spare, oldest, oldest+1)
	}
}

// trim frees the spare buffers, as the window rests: it keeps only those
// GTK holds, the frame it shows.
func (p *framePool) trim() {
	framesMu.Lock()
	defer framesMu.Unlock()
	for _, s := range p.spare {
		p.drop(s)
	}
	clear(p.spare)
	p.spare = p.spare[:0]
}

// close frees the spare buffers, and has those GTK holds freed as it lets
// go of them.
func (p *framePool) close() {
	p.trim()
	framesMu.Lock()
	p.closed = true
	framesMu.Unlock()
}

// drop frees b, which no texture holds, with framesMu held.
func (p *framePool) drop(b *frameBuf) {
	delete(frameBufs, b.key)
	p.free(b.mem)
	b.mem = nil
}
