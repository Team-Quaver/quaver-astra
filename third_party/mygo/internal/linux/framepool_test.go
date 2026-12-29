//go:build linux && !android && (amd64 || arm64 || loong64)

package linux

import (
	"bytes"
	"image"
	"math/rand/v2"
	"slices"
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

func fillFrame(pix []byte, stride, width, height int, pixelSeed, padVal byte) {
	for y := range height {
		row := pix[y*stride : (y+1)*stride]
		for x := range width * 4 {
			row[x] = byte(int(pixelSeed) + y*7 + x)
		}
		for x := width * 4; x < stride; x++ {
			row[x] = padVal
		}
	}
}

func paintRect(pix []byte, stride, width, height int, r image.Rectangle, seed byte) {
	r = r.Intersect(image.Rect(0, 0, width, height))
	for y := r.Min.Y; y < r.Max.Y; y++ {
		for x := r.Min.X * 4; x < r.Max.X*4; x++ {
			pix[y*stride+x] = byte(int(seed) + y*11 + x)
		}
	}
}

func damageCopyBytes(rects []image.Rectangle, bounds image.Rectangle) int {
	n := 0
	for _, r := range rects {
		r = r.Intersect(bounds)
		n += r.Dx() * r.Dy() * 4
	}
	return n
}

type heldFrame struct {
	buf  *frameBuf
	snap []byte
}

func checkHeldUntouched(t *testing.T, held []heldFrame, current *frameBuf, step string) {
	t.Helper()
	for i, h := range held {
		if h.buf == current {
			t.Fatalf("%s: reused buffer %d still held by GTK", step, i)
		}
		if !bytes.Equal(h.buf.bytes(), h.snap) {
			t.Fatalf("%s: held buffer %d was overwritten", step, i)
		}
	}
}

// TestFramePoolFullRepaints checks full-repaint deduplication in since() and
// end-to-end present() behavior with row stride padding, resizes, nil damage,
// non-nil empty damage, history wraparound, and held-buffer immutability.
func TestFramePoolFullRepaints(t *testing.T) {
	const w, h, stride = 37, 23, 37*4 + 8
	full := []image.Rectangle{image.Rect(0, 0, w, h)}
	small := []image.Rectangle{image.Rect(1, 2, 7, 9)}
	empty := []image.Rectangle{}

	t.Run("small_full_full_small", func(t *testing.T) {
		p := framePool{frame: 1}
		for _, rects := range [][]image.Rectangle{small, full, full, small} {
			p.frame++
			p.damage[p.frame%frameHistory] = frameDamage{width: w, height: h, rects: rects}
		}
		if rects, whole := p.since(1, w, h); whole || !slices.Equal(rects, full) {
			t.Fatalf("since(small->full->full->small) = (%v, %t), want (%v, false)", rects, whole, full)
		}

		// Explicitly check logical bytes copied for 1920x1080 2x full repaint.
		const fw, fh = 1920, 1080
		fullHD := []image.Rectangle{image.Rect(0, 0, fw, fh)}
		hd := framePool{frame: 1}
		for range 2 {
			hd.frame++
			hd.damage[hd.frame%frameHistory] = frameDamage{width: fw, height: fh, rects: fullHD}
		}
		rects, whole := hd.since(1, fw, fh)
		if whole || !slices.Equal(rects, fullHD) {
			t.Fatalf("since(1920x1080 2x full) = (%v, %t), want single full rect", rects, whole)
		}
		if got, want := damageCopyBytes(rects, image.Rect(0, 0, fw, fh)), fw*fh*4; got != want {
			t.Fatalf("logical copied bytes = %d, want %d", got, want)
		}

		// End-to-end present() with 8-byte row stride padding across
		// small -> full -> full -> small (4 frames behind = frameHistory).
		tp := newTestPool()
		pix := make([]byte, stride*h)
		fillFrame(pix, stride, w, h, 1, 0x11)
		b1 := tp.present(pix, stride, w, h, nil)
		if !bytes.Equal(b1.bytes(), pix) {
			t.Fatal("frame 1 mismatch")
		}
		held := []heldFrame{{buf: b1, snap: bytes.Clone(b1.bytes())}}

		paintRect(pix, stride, w, h, small[0], 2)
		b2 := tp.present(pix, stride, w, h, small)
		checkHeldUntouched(t, held, b2, "frame 2")
		if !bytes.Equal(b2.bytes(), pix) {
			t.Fatal("frame 2 mismatch")
		}
		held = append(held, heldFrame{buf: b2, snap: bytes.Clone(b2.bytes())})

		paintRect(pix, stride, w, h, full[0], 3)
		b3 := tp.present(pix, stride, w, h, full)
		checkHeldUntouched(t, held, b3, "frame 3")
		if !bytes.Equal(b3.bytes(), pix) {
			t.Fatal("frame 3 mismatch")
		}
		held = append(held, heldFrame{buf: b3, snap: bytes.Clone(b3.bytes())})

		paintRect(pix, stride, w, h, full[0], 4)
		b4 := tp.present(pix, stride, w, h, full)
		checkHeldUntouched(t, held, b4, "frame 4")
		if !bytes.Equal(b4.bytes(), pix) {
			t.Fatal("frame 4 mismatch")
		}
		held = append(held, heldFrame{buf: b4, snap: bytes.Clone(b4.bytes())})

		// Release b1 (frame 1) so frame 5 reuses it across frames 2..5.
		releaseFrame(b1.key)
		held = held[1:]

		paintRect(pix, stride, w, h, small[0], 5)
		b5 := tp.present(pix, stride, w, h, small)
		if b5 != b1 {
			t.Fatal("frame 5 did not reuse released buffer b1")
		}
		checkHeldUntouched(t, held, b5, "frame 5")
		if !bytes.Equal(b5.bytes(), pix) {
			t.Fatal("frame 5 does not match rendered buffer byte-for-byte")
		}
		for _, hf := range held {
			releaseFrame(hf.buf.key)
		}
		releaseFrame(b5.key)
		tp.close()
		if len(tp.mem) != 0 {
			t.Errorf("%d buffers left after close", len(tp.mem))
		}
	})

	t.Run("full_then_nil", func(t *testing.T) {
		p := framePool{frame: 1}
		p.frame++
		p.damage[p.frame%frameHistory] = frameDamage{width: w, height: h, rects: small}
		p.frame++
		p.damage[p.frame%frameHistory] = frameDamage{width: w, height: h, rects: full}
		p.frame++
		p.damage[p.frame%frameHistory] = frameDamage{width: w, height: h, whole: true}
		if rects, whole := p.since(1, w, h); !whole || rects != nil {
			t.Fatalf("since(small->full->nil) = (%v, %t), want (nil, true)", rects, whole)
		}

		// End-to-end: nil after full must copy the updated 8-byte row padding too.
		tp := newTestPool()
		pix := make([]byte, stride*h)
		fillFrame(pix, stride, w, h, 1, 0x11)
		b1 := tp.present(pix, stride, w, h, nil)

		paintRect(pix, stride, w, h, full[0], 2)
		b2 := tp.present(pix, stride, w, h, full)
		held := []heldFrame{{buf: b2, snap: bytes.Clone(b2.bytes())}}
		releaseFrame(b1.key)

		fillFrame(pix, stride, w, h, 3, 0x33) // padding changes from 0x11 to 0x33
		b3 := tp.present(pix, stride, w, h, nil)
		if b3 != b1 {
			t.Fatal("frame 3 did not reuse released buffer b1")
		}
		checkHeldUntouched(t, held, b3, "full->nil frame 3")
		if !bytes.Equal(b3.bytes(), pix) {
			t.Fatal("full->nil did not copy full buffer including row padding")
		}
		releaseFrame(b2.key)
		releaseFrame(b3.key)
		tp.close()
		if len(tp.mem) != 0 {
			t.Errorf("%d buffers left after close", len(tp.mem))
		}
	})

	t.Run("full_resize_original_size", func(t *testing.T) {
		const w2, h2, stride2 = 41, 25, 41*4 + 8
		full2 := []image.Rectangle{image.Rect(0, 0, w2, h2)}

		p := framePool{frame: 1}
		p.frame++
		p.damage[p.frame%frameHistory] = frameDamage{width: w, height: h, rects: full}
		p.frame++
		p.damage[p.frame%frameHistory] = frameDamage{width: w2, height: h2, rects: full2}
		p.frame++
		p.damage[p.frame%frameHistory] = frameDamage{width: w, height: h, rects: small}
		if rects, whole := p.since(1, w, h); !whole || rects != nil {
			t.Fatalf("since(full->resize->original) = (%v, %t), want (nil, true)", rects, whole)
		}

		// End-to-end: b1 stays held across the resize so it is not dropped as a
		// spare, then is released before returning to the original size.
		tp := newTestPool()
		pix := make([]byte, stride*h)
		fillFrame(pix, stride, w, h, 1, 0x11)
		b1 := tp.present(pix, stride, w, h, nil)
		held := []heldFrame{{buf: b1, snap: bytes.Clone(b1.bytes())}}

		paintRect(pix, stride, w, h, full[0], 2)
		b2 := tp.present(pix, stride, w, h, full)
		checkHeldUntouched(t, held, b2, "resize frame 2")
		held = append(held, heldFrame{buf: b2, snap: bytes.Clone(b2.bytes())})

		pix2 := make([]byte, stride2*h2)
		fillFrame(pix2, stride2, w2, h2, 3, 0x22)
		b3 := tp.present(pix2, stride2, w2, h2, full2)
		checkHeldUntouched(t, held, b3, "resize frame 3")
		if !bytes.Equal(b3.bytes(), pix2) {
			t.Fatal("resized frame 3 mismatch")
		}
		held = append(held, heldFrame{buf: b3, snap: bytes.Clone(b3.bytes())})

		// Release b1 after the resized frame so it returns to spare at (w, h).
		releaseFrame(b1.key)
		held = held[1:]

		// Return to (w, h) with completely new pixels and new padding 0x44,
		// passing only small damage: since() must force a whole copy.
		fillFrame(pix, stride, w, h, 4, 0x44)
		b4 := tp.present(pix, stride, w, h, small)
		if b4 != b1 {
			t.Fatal("frame 4 did not reuse original-size buffer b1")
		}
		checkHeldUntouched(t, held, b4, "resize frame 4")
		if !bytes.Equal(b4.bytes(), pix) {
			t.Fatal("full->resize->original did not copy whole buffer including padding")
		}
		for _, hf := range held {
			releaseFrame(hf.buf.key)
		}
		releaseFrame(b4.key)
		tp.close()
		if len(tp.mem) != 0 {
			t.Errorf("%d buffers left after close", len(tp.mem))
		}
	})

	t.Run("empty_damage", func(t *testing.T) {
		p := framePool{frame: 1}
		p.frame++
		p.damage[p.frame%frameHistory] = frameDamage{width: w, height: h, rects: empty}
		p.frame++
		p.damage[p.frame%frameHistory] = frameDamage{width: w, height: h, rects: empty}
		if rects, whole := p.since(1, w, h); whole || len(rects) != 0 {
			t.Fatalf("since(empty->empty) = (%v, %t), want (empty, false)", rects, whole)
		}

		p2 := framePool{frame: 1}
		for _, rects := range [][]image.Rectangle{empty, full, empty} {
			p2.frame++
			p2.damage[p2.frame%frameHistory] = frameDamage{width: w, height: h, rects: rects}
		}
		if rects, whole := p2.since(1, w, h); whole || !slices.Equal(rects, full) {
			t.Fatalf("since(empty->full->empty) = (%v, %t), want (%v, false)", rects, whole, full)
		}

		p3 := framePool{frame: 1}
		for _, rects := range [][]image.Rectangle{small, empty} {
			p3.frame++
			p3.damage[p3.frame%frameHistory] = frameDamage{width: w, height: h, rects: rects}
		}
		if rects, whole := p3.since(1, w, h); whole || !slices.Equal(rects, small) {
			t.Fatalf("since(small->empty) = (%v, %t), want (%v, false)", rects, whole, small)
		}

		// End-to-end: non-nil empty damage copies 0 bytes (never treated as nil),
		// and empty -> full -> empty still matches byte-for-byte.
		tp := newTestPool()
		pix := make([]byte, stride*h)
		fillFrame(pix, stride, w, h, 1, 0x11)
		b1 := tp.present(pix, stride, w, h, nil)
		snap1 := bytes.Clone(b1.bytes())

		b2 := tp.present(pix, stride, w, h, empty)
		snap2 := bytes.Clone(b2.bytes())
		if !bytes.Equal(b2.bytes(), pix) {
			t.Fatal("frame 2 mismatch")
		}
		releaseFrame(b1.key)

		// Present mutated scratch pixels with empty damage: b1 must remain snap1.
		dirty := bytes.Repeat([]byte{0x99}, stride*h)
		b3 := tp.present(dirty, stride, w, h, empty)
		if b3 != b1 {
			t.Fatal("frame 3 did not reuse b1")
		}
		if !bytes.Equal(b3.bytes(), snap1) {
			t.Fatal("non-nil empty damage copied bytes into reused buffer")
		}
		if !bytes.Equal(b2.bytes(), snap2) {
			t.Fatal("held buffer b2 was overwritten")
		}

		// Follow with full then empty: reused buffer must receive full frame.
		releaseFrame(b2.key)
		paintRect(pix, stride, w, h, full[0], 4)
		b4 := tp.present(pix, stride, w, h, full)
		if b4 != b2 {
			t.Fatal("frame 4 did not reuse b2")
		}
		snap4 := bytes.Clone(b4.bytes())
		if !bytes.Equal(b4.bytes(), pix) {
			t.Fatal("frame 4 mismatch")
		}
		if !bytes.Equal(b3.bytes(), snap1) {
			t.Fatal("held buffer b3 was overwritten")
		}

		releaseFrame(b3.key)
		b5 := tp.present(pix, stride, w, h, empty)
		if b5 != b3 {
			t.Fatal("frame 5 did not reuse b3")
		}
		if !bytes.Equal(b5.bytes(), pix) {
			t.Fatal("full->empty reused buffer does not match byte-for-byte")
		}
		if !bytes.Equal(b4.bytes(), snap4) {
			t.Fatal("held buffer b4 was overwritten")
		}
		releaseFrame(b4.key)
		releaseFrame(b5.key)
		tp.close()
		if len(tp.mem) != 0 {
			t.Errorf("%d buffers left after close", len(tp.mem))
		}
	})

	t.Run("history_wraparound", func(t *testing.T) {
		// Ring buffer wraparound within frameHistory (frames 4..7 -> indices 0,1,2,3).
		p := framePool{frame: 3}
		for _, rects := range [][]image.Rectangle{small, full, full, small} {
			p.frame++
			p.damage[p.frame%frameHistory] = frameDamage{width: w, height: h, rects: rects}
		}
		if rects, whole := p.since(3, w, h); whole || !slices.Equal(rects, full) {
			t.Fatalf("since(wraparound within history) = (%v, %t), want (%v, false)", rects, whole, full)
		}
		// One more frame pushes frame 3 beyond frameHistory (>4 frames behind).
		p.frame++
		p.damage[p.frame%frameHistory] = frameDamage{width: w, height: h, rects: full}
		if rects, whole := p.since(3, w, h); !whole || rects != nil {
			t.Fatalf("since(>frameHistory) = (%v, %t), want (nil, true)", rects, whole)
		}

		// End-to-end multi-wrap cycle (12 frames) with 8-byte row stride padding.
		tp := newTestPool()
		pix := make([]byte, stride*h)
		fillFrame(pix, stride, w, h, 1, 0x11)
		pattern := [][]image.Rectangle{small, full, full, empty, small, full}
		var held []heldFrame
		for frame := range 12 {
			var dmg []image.Rectangle
			if frame > 0 {
				dmg = pattern[(frame-1)%len(pattern)]
				for _, r := range dmg {
					paintRect(pix, stride, w, h, r, byte(frame+1))
				}
			}
			b := tp.present(pix, stride, w, h, dmg)
			checkHeldUntouched(t, held, b, "wraparound cycle")
			if !bytes.Equal(b.bytes(), pix) {
				t.Fatalf("wraparound frame %d mismatch", frame)
			}
			held = append(held, heldFrame{buf: b, snap: bytes.Clone(b.bytes())})
			if len(held) > 2 {
				releaseFrame(held[0].buf.key)
				held = held[1:]
			}
		}
		for _, hf := range held {
			releaseFrame(hf.buf.key)
		}
		tp.close()
		if len(tp.mem) != 0 {
			t.Errorf("%d buffers left after wraparound cycle close", len(tp.mem))
		}

		// End-to-end buffer older than frameHistory (5 frames behind): must do a
		// whole copy including pixels outside small and updated 8-byte row padding.
		tp2 := newTestPool()
		fillFrame(pix, stride, w, h, 10, 0x11)
		b1 := tp2.present(pix, stride, w, h, nil)
		held2 := []heldFrame{{buf: b1, snap: bytes.Clone(b1.bytes())}}
		for f := 2; f <= frameHistory+1; f++ {
			paintRect(pix, stride, w, h, full[0], byte(10+f))
			b := tp2.present(pix, stride, w, h, full)
			checkHeldUntouched(t, held2, b, "overflow history")
			held2 = append(held2, heldFrame{buf: b, snap: bytes.Clone(b.bytes())})
		}
		// Release only b1 (frame 1); next frame is frame 6 (6-1 = 5 > frameHistory).
		releaseFrame(b1.key)
		held2 = held2[1:]

		fillFrame(pix, stride, w, h, 99, 0x66)
		b6 := tp2.present(pix, stride, w, h, small)
		if b6 != b1 {
			t.Fatal("frame 6 did not reuse stale buffer b1")
		}
		checkHeldUntouched(t, held2, b6, "overflow frame 6")
		if !bytes.Equal(b6.bytes(), pix) {
			t.Fatal("buffer older than frameHistory did not receive whole copy with padding")
		}
		for _, hf := range held2 {
			releaseFrame(hf.buf.key)
		}
		releaseFrame(b6.key)
		tp2.close()
		if len(tp2.mem) != 0 {
			t.Errorf("%d buffers left after overflow close", len(tp2.mem))
		}
	})

	t.Run("row_padding_preserved_on_full_rect", func(t *testing.T) {
		tp := newTestPool()
		pix := make([]byte, stride*h)
		fillFrame(pix, stride, w, h, 1, 0x11)
		b1 := tp.present(pix, stride, w, h, nil)

		paintRect(pix, stride, w, h, full[0], 2)
		b2 := tp.present(pix, stride, w, h, full)
		held := []heldFrame{{buf: b2, snap: bytes.Clone(b2.bytes())}}
		releaseFrame(b1.key)

		// Change both pixels and row padding while passing non-nil full damage:
		// full rect copies pixels only (whole == false), keeping b1's 0x11 padding.
		fillFrame(pix, stride, w, h, 3, 0x77)
		b3 := tp.present(pix, stride, w, h, full)
		if b3 != b1 {
			t.Fatal("frame 3 did not reuse b1")
		}
		checkHeldUntouched(t, held, b3, "padding check")
		got := b3.bytes()
		wantPad := bytes.Repeat([]byte{0x11}, stride-w*4)
		for y := range h {
			rowGot := got[y*stride : (y+1)*stride]
			rowPix := pix[y*stride : (y+1)*stride]
			if !bytes.Equal(rowGot[:w*4], rowPix[:w*4]) {
				t.Fatalf("row %d pixels mismatch", y)
			}
			if !bytes.Equal(rowGot[w*4:], wantPad) {
				t.Fatalf("row %d padding = %x, want %x", y, rowGot[w*4:], wantPad)
			}
		}
		releaseFrame(b2.key)
		releaseFrame(b3.key)
		tp.close()
		if len(tp.mem) != 0 {
			t.Errorf("%d buffers left after close", len(tp.mem))
		}
	})
}

func benchFramePool(b *testing.B, damage []image.Rectangle) {
	const w, h = 1920, 1080
	p := newTestPool()
	defer p.close()
	pix := make([]byte, w*h*4)
	for i := range pix {
		pix[i] = byte(i)
	}
	first := p.present(pix, w*4, w, h, damage)
	shown := p.present(pix, w*4, w, h, damage)
	releaseFrame(first.key)
	for b.Loop() {
		next := p.present(pix, w*4, w, h, damage)
		releaseFrame(shown.key)
		shown = next
	}
	if p.frame >= 3 {
		rects, whole := p.since(p.frame-2, w, h)
		copied := w * h * 4
		if !whole {
			copied = damageCopyBytes(rects, image.Rect(0, 0, w, h))
		}
		b.ReportMetric(float64(copied), "copied-B/op")
	}
	releaseFrame(shown.key)
}

func BenchmarkFramePoolRepaint(b *testing.B) {
	benchFramePool(b, []image.Rectangle{image.Rect(0, 0, 1920, 1080)})
}

func BenchmarkFramePoolPartialDamage(b *testing.B) {
	benchFramePool(b, []image.Rectangle{image.Rect(100, 100, 228, 132)})
}
