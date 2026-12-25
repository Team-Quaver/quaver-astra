//go:build linux && !android && (amd64 || arm64 || loong64)

package gl

import (
	"bytes"
	"testing"

	"github.com/egoist/mygo/internal/gpu/gputest"
	"github.com/egoist/mygo/internal/scene"
)

// TestPartialFramesMatchWhole draws random scenes changing a little at a
// time into a framebuffer that keeps what was drawn, as a canvas's,
// each frame only where it changed, and requires the bytes of each frame
// drawn whole, over an opaque color and a translucent one. Now and then
// the framebuffer loses what it held, as when its buffers are made
// anew, which Invalidate tells.
func TestPartialFramesMatchWhole(t *testing.T) {
	seeds := uint64(12)
	if testing.Short() {
		seeds = 6
	}
	for _, api := range apis {
		t.Run(api.name, func(t *testing.T) {
			read := offscreen(t, api.es, 320, 240)
			var outer int32
			glGetIntegerv(glFramebufferBinding, &outer)
			// The frames drawn whole go into a framebuffer of their own.
			tex := newTexture(glRGBA8, glRGBA, 320, 240, nil, 0)
			var fb uint32
			glGenFramebuffers(1, &fb)
			glBindFramebuffer(glFramebuffer, fb)
			glFramebufferTexture2D(glFramebuffer, glColorAttachment0, glTexture2D, tex, 0)
			defer func() {
				glDeleteFramebuffers(1, &fb)
				glDeleteTextures(1, &tex)
			}()
			frames, partial := 0, 0
			for seed := range seeds {
				m := gputest.NewChanging(seed)
				if seed%3 == 2 {
					m.Clear = scene.Color{R: 20, G: 40, B: 200, A: 77}
				}
				s := m.Scene()
				// Renderers of their own, as each scene has an atlas of its own.
				r, err := New()
				if err != nil {
					t.Fatal(err)
				}
				r.Partial = true
				whole, err := New()
				if err != nil {
					t.Fatal(err)
				}
				for step := range 30 {
					what := "first"
					if step > 0 {
						what = m.Change(s)
					}
					if step%11 == 10 {
						// The buffers were made anew: what they hold is undefined.
						glBindFramebuffer(glFramebuffer, uint32(outer))
						glClearColor(1, 0, 1, 1)
						glClear(glColorBufferBit)
						r.Invalidate()
						what += ", invalidated"
					}
					glBindFramebuffer(glFramebuffer, uint32(outer))
					if err := r.Render(s); err != nil {
						t.Fatal(err)
					}
					got := read()
					frames++
					part := "whole"
					if r.redrew != redrewWhole {
						partial++
						part = r.part.String()
					}
					glBindFramebuffer(glFramebuffer, fb)
					if err := whole.Render(s); err != nil {
						t.Fatal(err)
					}
					want := read()
					if !bytes.Equal(got, want) {
						n := 0
						for i := range got {
							if got[i] != want[i] {
								n++
							}
						}
						t.Fatalf("seed %d, step %d (%s), redrew %s: %d bytes differ from the frame drawn whole", seed, step, what, part, n)
					}
				}
				r.Release()
				whole.Release()
			}
			if partial < frames/3 {
				t.Errorf("%d frames of %d drawn in part", partial, frames)
			}
		})
	}
}

// TestPartialFramesApart checks that two changes in opposite corners, a
// spinner's and a progress bar's, redraw two rectangles, not all between,
// and the bytes of the frame drawn whole.
func TestPartialFramesApart(t *testing.T) {
	for _, api := range apis {
		t.Run(api.name, func(t *testing.T) {
			read := offscreen(t, api.es, 320, 240)
			s := gputest.NewChanging(5).Scene()
			s.Ops = append(s.Ops,
				scene.Op{Kind: scene.OpFill, Rect: scene.Rect{X: 4, Y: 4, W: 12, H: 12}, Radii: scene.Uniform(6), Color: scene.Color{R: 200, A: 255}},
				scene.Op{Kind: scene.OpFill, Rect: scene.Rect{X: 250, Y: 226, W: 60, H: 6}, Radii: scene.Uniform(3), Color: scene.Color{B: 200, A: 255}})
			r, err := New()
			if err != nil {
				t.Fatal(err)
			}
			defer r.Release()
			r.Partial = true
			whole, err := New()
			if err != nil {
				t.Fatal(err)
			}
			defer whole.Release()
			for step := range 4 {
				if step > 0 {
					n := len(s.Ops)
					s.Ops[n-2].Color.G += 60
					s.Ops[n-1].Rect.W -= 7
				}
				if err := r.Render(s); err != nil {
					t.Fatal(err)
				}
				got := read()
				if step > 0 && (r.redrew != redrewPart || len(r.part.Rects) != 2) {
					t.Errorf("step %d redrew %v: %s", step, r.redrew, r.part.String())
				}
				if err := whole.Render(s); err != nil {
					t.Fatal(err)
				}
				if !bytes.Equal(got, read()) {
					t.Fatalf("step %d, redrew %s: differs from the frame drawn whole", step, r.part.String())
				}
			}
		})
	}
}

// TestUnchangedFramesDrawNothing checks that a renderer drawing frames
// whole into buffers that keep nothing, as an EGL window surface's on
// Android, draws nothing for a frame the same as the last one, leaving the
// framebuffer as it was so the surface is not swapped and keeps showing
// the last frame drawn (Unchanged), and that what shows is always the
// frame drawn whole; after Invalidate it draws (#2339).
func TestUnchangedFramesDrawNothing(t *testing.T) {
	for _, api := range apis {
		t.Run(api.name, func(t *testing.T) {
			read := offscreen(t, api.es, 320, 240)
			m := gputest.NewChanging(3)
			s := m.Scene()
			r, err := New()
			if err != nil {
				t.Fatal(err)
			}
			defer r.Release()
			r.Unchanged = true
			whole, err := New()
			if err != nil {
				t.Fatal(err)
			}
			defer whole.Release()
			// shown is what the surface shows: the last frame drawn.
			var shown []byte
			drew := 0
			for step := range 16 {
				what := "first"
				switch {
				case step%4 == 1:
					what = "the same"
				case step%4 == 3:
					what = "the same, invalidated"
					r.Invalidate()
				case step > 0:
					what = m.Change(s)
				}
				// The buffer drawn into holds what no frame draws.
				glClearColor(1, 0, 1, 1)
				glClear(glColorBufferBit)
				before := read()
				if err := r.Render(s); err != nil {
					t.Fatal(err)
				}
				got := read()
				switch {
				case r.Drew():
					drew++
					shown = got
				case !bytes.Equal(got, before):
					t.Fatalf("step %d (%s): drew into the framebuffer, though Drew says not", step, what)
				case step == 0 || step%4 == 3:
					// A change may change nothing that shows; these must draw.
					t.Fatalf("step %d (%s): drew nothing", step, what)
				}
				if step%4 == 1 && r.Drew() {
					t.Fatalf("step %d (%s): drew the frame again", step, what)
				}
				if err := whole.Render(s); err != nil {
					t.Fatal(err)
				}
				if !bytes.Equal(shown, read()) {
					t.Fatalf("step %d (%s): what shows differs from the frame drawn whole", step, what)
				}
			}
			if drew > 12 {
				t.Errorf("drew %d frames of 16", drew)
			}
		})
	}
}

// TestPartialDisabledAtRuntimeKeepsUnchanged checks that setting
// MYGO_PARTIAL=0 after package init (as on Android after syncEnviron or in
// main, #4426) disables partial redraws on a new Renderer while keeping
// Unchanged active: alternating buffers without preservation match whole
// renders byte-for-byte, and identical frames still draw nothing.
func TestPartialDisabledAtRuntimeKeepsUnchanged(t *testing.T) {
	t.Setenv("MYGO_PARTIAL", "0")
	for _, api := range apis {
		t.Run(api.name, func(t *testing.T) {
			read := offscreen(t, api.es, 160, 120)
			// Two alternating backbuffers (unpreserved swapchain, as on Adreno
			// 730 in #4426) and a third framebuffer for the reference render.
			var fbs [3]uint32
			var texs [3]uint32
			glGenFramebuffers(3, &fbs[0])
			for i := range 3 {
				texs[i] = newTexture(glRGBA8, glRGBA, 160, 120, nil, 0)
				glBindFramebuffer(glFramebuffer, fbs[i])
				glFramebufferTexture2D(glFramebuffer, glColorAttachment0, glTexture2D, texs[i], 0)
				glClearColor(0, 0, 0, 1)
				glClear(glColorBufferBit)
			}
			defer func() {
				glDeleteFramebuffers(3, &fbs[0])
				glDeleteTextures(3, &texs[0])
			}()

			r, err := New()
			if err != nil {
				t.Fatal(err)
			}
			defer r.Release()
			r.Partial = true
			r.Unchanged = true

			whole, err := New()
			if err != nil {
				t.Fatal(err)
			}
			defer whole.Release()

			bgColors := []scene.Color{
				{R: 198, G: 40, B: 40, A: 255},
				{R: 46, G: 125, B: 50, A: 255},
				{R: 21, G: 101, B: 192, A: 255},
				{R: 249, G: 168, B: 37, A: 255},
			}
			s := &scene.Scene{
				Width:  160,
				Height: 120,
				Ops: []scene.Op{
					{Kind: scene.OpFill, Rect: scene.Rect{X: 0, Y: 0, W: 160, H: 120}, Color: bgColors[0]},
					{Kind: scene.OpFill, Rect: scene.Rect{X: 60, Y: 40, W: 40, H: 40}, Color: scene.Color{R: 255, G: 255, B: 255, A: 255}},
				},
			}

			var shown []byte
			buf := 0
			unchangedSkipped := 0
			for step := range 12 {
				unchanged := step == 3 || step == 7
				if !unchanged {
					s.Ops[0].Color = bgColors[step/4%len(bgColors)]
					s.Ops[1].Color = scene.Color{R: uint8(40 + step*15), G: uint8(200 - step*10), B: 255, A: 255}
				}
				glBindFramebuffer(glFramebuffer, fbs[buf])
				if err := r.Render(s); err != nil {
					t.Fatal(err)
				}
				if r.Drew() {
					shown = read()
					buf = 1 - buf
				} else {
					unchangedSkipped++
				}
				if unchanged && r.Drew() {
					t.Fatalf("step %d: unchanged frame redrew with MYGO_PARTIAL=0 and Unchanged=true", step)
				}
				glBindFramebuffer(glFramebuffer, fbs[2])
				if err := whole.Render(s); err != nil {
					t.Fatal(err)
				}
				if !bytes.Equal(shown, read()) {
					t.Fatalf("step %d: displayed buffer differs from whole render (stale unpreserved buffer)", step)
				}
			}
			if unchangedSkipped != 2 {
				t.Fatalf("unchangedSkipped = %d, want 2", unchangedSkipped)
			}
		})
	}
}
