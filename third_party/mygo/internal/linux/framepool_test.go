//go:build linux && !android && (amd64 || arm64 || loong64)

package linux

import (
	"bytes"
	"image"
	"math/rand/v2"
	"testing"
	"unsafe"
)

// testPool is a framePool of Go memory that counts what it holds.
type testPool struct {
	*framePool
	mem map[unsafe.Pointer][]byte
}

func newTestPool() *testPool {
	t := &testPool{mem: map[unsafe.Pointer][]byte{}}
	t.framePool = &framePool{
		alloc: func(n int) unsafe.Pointer {
			b := make([]byte, n)
			for i := range b {
				b[i] = 0xAA // what malloc leaves, which no frame shows
			}
			t.mem[unsafe.Pointer(&b[0])] = b
			return unsafe.Pointer(&b[0])
		},
		free: func(p unsafe.Pointer) {
			if t.mem[p] == nil {
				panic("freed twice, or never allocated")
			}
			delete(t.mem, p)
		},
	}
	return t
}

// TestFramePoolFrames checks that each frame presented holds the pixels
// the renderer drew, as GTK lets go of the frames shown before at random
// and the renderer changes its frame within the damage it reports (#3687).
func TestFramePoolFrames(t *testing.T) {
	const width, height, stride = 37, 23, 37*4 + 8
	p := newTestPool()
	r := rand.New(rand.NewPCG(1, 2))
	pix := make([]byte, stride*height)
	var held []*frameBuf // GTK's, the last the one shown
	for frame := range 2000 {
		var damage []image.Rectangle
		switch {
		case frame == 0 || r.IntN(50) == 0:
			damage = nil
			for i := range pix {
				pix[i] = byte(r.Uint32())
			}
		default:
			damage = []image.Rectangle{} // a frame that changed nothing
			for range r.IntN(3) {
				x, y := r.IntN(width), r.IntN(height)
				d := image.Rect(x, y, x+1+r.IntN(width), y+1+r.IntN(height)) // past the edges, too
				damage = append(damage, d)
				d = d.Intersect(image.Rect(0, 0, width, height))
				for y := d.Min.Y; y < d.Max.Y; y++ {
					for x := d.Min.X * 4; x < d.Max.X*4; x++ {
						pix[y*stride+x] = byte(r.Uint32())
					}
				}
			}
		}
		b := p.present(pix, stride, width, height, damage)
		for _, h := range held {
			if h == b {
				t.Fatalf("frame %d: a buffer GTK holds was drawn into", frame)
			}
		}
		if !bytes.Equal(b.bytes(), pix) {
			t.Fatalf("frame %d holds other pixels than the renderer drew", frame)
		}
		held = append(held, b)
		// GTK lets go of the frames before the one shown, now or later.
		for len(held) > 1 && r.IntN(3) != 0 {
			i := r.IntN(len(held) - 1)
			releaseFrame(held[i].key)
			held = append(held[:i], held[i+1:]...)
		}
	}
	if n := len(p.mem); n > len(held)+2 {
		t.Errorf("%d buffers for %d frames GTK holds, want at most two spares", n, len(held))
	}
	for _, h := range held {
		releaseFrame(h.key)
	}
	p.close()
	if len(p.mem) != 0 {
		t.Errorf("%d buffers left after the pool closed", len(p.mem))
	}
}

// TestFramePoolReuse checks that a window drawing frame after frame, as
// GTK lets go of the one before, takes two buffers and copies only what
// changed, and that resting keeps the frame shown alone.
func TestFramePoolReuse(t *testing.T) {
	const width, height = 64, 48
	p := newTestPool()
	pix := make([]byte, width*4*height)
	var shown *frameBuf
	for frame := range 100 {
		var damage []image.Rectangle
		if frame > 0 {
			damage = []image.Rectangle{image.Rect(0, 0, 1, 1)}
		}
		pix[0] = byte(frame)
		pix[width*4*height-1] = byte(frame) // outside the damage: never copied but first
		b := p.present(pix, width*4, width, height, damage)
		if b.bytes()[0] != byte(frame) {
			t.Fatalf("frame %d: the damage was not copied", frame)
		}
		if got := b.bytes()[width*4*height-1]; frame > 1 && got != 0 && got != 1 {
			t.Fatalf("frame %d: %d bytes past the damage were copied", frame, got)
		}
		if shown != nil {
			releaseFrame(shown.key)
		}
		shown = b
	}
	if len(p.mem) != 2 {
		t.Errorf("%d buffers, want 2: the frame shown and one spare", len(p.mem))
	}
	p.trim()
	if len(p.mem) != 1 {
		t.Errorf("%d buffers once trimmed, want the frame shown alone", len(p.mem))
	}

	// A window resized drops the buffers of its old size.
	big := make([]byte, 2*width*4*2*height)
	b := p.present(big, 2*width*4, 2*width, 2*height, nil)
	releaseFrame(shown.key)
	if len(p.mem) != 2 {
		t.Errorf("%d buffers after a resize, want 2", len(p.mem))
	}
	p.present(big, 2*width*4, 2*width, 2*height, nil)
	if len(p.mem) != 2 {
		t.Errorf("%d buffers after a frame of the new size, want 2: the old size's freed", len(p.mem))
	}
	p.close()
	releaseFrame(b.key)
	if len(p.mem) != 1 {
		t.Errorf("%d buffers once closed, want the one GTK holds", len(p.mem))
	}
}

// TestFramePoolStaleSpare checks that a spare left over as GTK held one
// more frame once, as when two frames come before it draws, is freed while
// the window keeps drawing, which takes the newest spare each frame and
// never that one, without waiting for Idle (#4211).
func TestFramePoolStaleSpare(t *testing.T) {
	const width, height = 64, 48
	p := newTestPool()
	pix := make([]byte, width*4*height)
	damage := []image.Rectangle{image.Rect(0, 0, 1, 1)}
	shown := p.present(pix, width*4, width, height, nil)
	// Two frames before GTK draws: it holds three, then lets go of two.
	a := p.present(pix, width*4, width, height, damage)
	b := p.present(pix, width*4, width, height, damage)
	releaseFrame(shown.key)
	releaseFrame(a.key)
	shown = b
	if len(p.mem) != 3 {
		t.Fatalf("%d buffers, want 3: the frame shown and two spares", len(p.mem))
	}
	for frame := range spareAge + 2 {
		b := p.present(pix, width*4, width, height, damage)
		releaseFrame(shown.key)
		shown = b
		if frame < spareAge-2 && len(p.mem) != 3 {
			t.Fatalf("frame %d: %d buffers, want the spare kept for a while", frame, len(p.mem))
		}
	}
	if len(p.mem) != 2 {
		t.Errorf("%d buffers after %d frames, want 2: the frame shown and one spare", len(p.mem), spareAge+2)
	}
	releaseFrame(shown.key)
	p.close()
}
