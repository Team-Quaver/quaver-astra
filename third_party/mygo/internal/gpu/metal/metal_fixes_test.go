//go:build darwin && !ios

package metal

import (
	"errors"
	"sync/atomic"
	"testing"
	"unsafe"

	"github.com/egoist/mygo/internal/gpu/gputest"
	"github.com/egoist/mygo/internal/scene"
	"github.com/egoist/mygo/internal/wait"
)

func newLayerRenderer(t *testing.T) (*Renderer, func()) {
	t.Helper()
	if err := load(); err != nil {
		t.Skip("no Metal:", err)
	}
	var layer id
	pool(func() { layer = send(class("CALayer"), "new") })
	if layer == 0 {
		t.Skip("no Core Animation")
	}
	r, err := New(uintptr(layer))
	if err != nil {
		pool(func() { release(&layer) })
		unavailable(t, err)
	}
	return r, func() {
		r.Release()
		pool(func() { release(&layer) })
	}
}

// TestNoPartialDrawsWholeAndDoesNotRetainTargets checks that when partial
// redraws are disabled (as on iOS, where CAMetalDrawable backing pixels are
// not guaranteed to persist across acquisitions), every frame draws whole,
// never retains target textures in r.ages, and produces the full frame even
// when targets are zeroed to black between frames.
func TestNoPartialDrawsWholeAndDoesNotRetainTargets(t *testing.T) {
	defer func(prev bool) { noPartial = prev }(noPartial)
	noPartial = true

	r, err := newRenderer()
	if err != nil {
		unavailable(t, err)
	}
	defer r.Release()

	ref, err := newRenderer()
	if err != nil {
		unavailable(t, err)
	}
	defer ref.Release()

	m := gputest.NewChanging(7)
	s := m.Scene()
	s.Ops = append(s.Ops, scene.Op{
		Kind:  scene.OpFill,
		Rect:  scene.Rect{X: 16, Y: 16, W: 8, H: 8},
		Color: scene.Color{R: 220, G: 80, B: 40, A: 255},
	})

	var targets [3]id
	pool(func() {
		for i := range targets {
			targets[i] = r.newTexture(s.Width, s.Height, pixelFormatBGRA8Unorm, usageRenderTarget|usageShaderRead, nil, 0)
		}
	})
	defer pool(func() {
		for i := range targets {
			release(&targets[i])
		}
	})

	zeros := make([]byte, s.Width*s.Height*4)
	for step := range 8 {
		if step > 0 {
			s.Ops[len(s.Ops)-1].Rect.X = float32(16 + step*3)
		}
		tex := targets[step%len(targets)]
		var got []byte
		var drawErr error
		pool(func() {
			r.waitLast()
			// Wipe the target to transparent black as an unpreserved iOS
			// CAMetalDrawable may be when re-acquired.
			msgReplaceRegion(tex, sel("replaceRegion:mipmapLevel:withBytes:bytesPerRow:"),
				mtlRegion{W: uint(s.Width), H: uint(s.Height), D: 1}, 0, unsafe.Pointer(&zeros[0]), uint(s.Width*4))
			r.diff.Wide = false
			damage, known := r.diff.Diff(s)
			cb, e := r.drawFrame(s, damage, known, func() id { return tex })
			if e != nil {
				drawErr = e
				return
			}
			send(cb, "commit")
			send(cb, "waitUntilCompleted")
			if int(send(cb, "status")) == statusError {
				drawErr = errors.New("frame failed")
				return
			}
			blit := send(r.queue, "commandBuffer")
			enc := send(blit, "blitCommandEncoder")
			send(enc, "synchronizeResource:", tex)
			send(enc, "endEncoding")
			send(blit, "commit")
			send(blit, "waitUntilCompleted")
			got = make([]byte, s.Width*s.Height*4)
			msgGetBytes(tex, sel("getBytes:bytesPerRow:fromRegion:mipmapLevel:"),
				unsafe.Pointer(&got[0]), uint(s.Width*4),
				mtlRegion{W: uint(s.Width), H: uint(s.Height), D: 1}, 0)
		})
		if drawErr != nil {
			t.Fatalf("step %d: %v", step, drawErr)
		}
		if r.redrew != redrewWhole {
			t.Fatalf("step %d: redrew %v, want redrewWhole", step, r.redrew)
		}
		if r.ages.Has(tex) {
			t.Fatalf("step %d: target texture was retained in r.ages while noPartial=true", step)
		}
		want := renderRaw(t, ref, s, false)
		if n := differing(got, want); n != 0 {
			t.Fatalf("step %d: %d bytes differ from whole frame", step, n)
		}
	}
}

// TestNilCommandBufferAndEncoderAfterChecked checks that nil command buffers
// and nil render command encoders always return an error—even after the first
// frame set r.checked=true—and never commit or present an unwritten drawable.
func TestNilCommandBufferAndEncoderAfterChecked(t *testing.T) {
	sceneAt := func(i int) *scene.Scene {
		s := &scene.Scene{}
		s.Reset(64, 32, scene.Color{R: 251, G: 247, B: 240, A: 255})
		s.Ops = append(s.Ops, scene.Op{
			Kind:  scene.OpFill,
			Rect:  scene.Rect{X: float32(i % 48), Y: 4, W: 8, H: 8},
			Color: scene.Color{R: 200, G: 40, B: 40, A: 255},
		})
		return s
	}

	t.Run("nil_command_buffer", func(t *testing.T) {
		r, cleanup := newLayerRenderer(t)
		defer cleanup()
		if err := r.Render(sceneAt(0)); err != nil {
			t.Fatal(err)
		}
		if !r.checked {
			t.Fatal("expected r.checked to be true after first frame")
		}
		origCB := newCommandBuffer
		newCommandBuffer = func(id) id { return 0 }
		defer func() { newCommandBuffer = origCB }()

		if err := r.Render(sceneAt(1)); err == nil {
			t.Fatal("Render succeeded when commandBuffer returned nil after r.checked=true")
		}
	})

	t.Run("nil_render_encoder_render", func(t *testing.T) {
		r, cleanup := newLayerRenderer(t)
		defer cleanup()
		if err := r.Render(sceneAt(0)); err != nil {
			t.Fatal(err)
		}
		if !r.checked {
			t.Fatal("expected r.checked to be true after first frame")
		}
		var capturedCB id
		origCB, origEnc := newCommandBuffer, newRenderEncoder
		newCommandBuffer = func(q id) id {
			cb := origCB(q)
			if cb != 0 {
				capturedCB = send(cb, "retain")
			}
			return cb
		}
		newRenderEncoder = func(cb, rpd id) id { return 0 }
		defer func() {
			newCommandBuffer, newRenderEncoder = origCB, origEnc
			pool(func() { release(&capturedCB) })
		}()

		err := r.Render(sceneAt(1))
		if err == nil {
			t.Fatal("Render succeeded when renderCommandEncoderWithDescriptor: returned nil")
		}
		if capturedCB == 0 {
			t.Fatal("expected command buffer to be created before encoder failed")
		}
		// MTLCommandBufferStatusNotEnqueued == 0: neither presentDrawable:
		// nor commit was called on the unwritten drawable's command buffer.
		if status := int(send(capturedCB, "status")); status != 0 {
			t.Fatalf("failed command buffer status = %d, want 0 (not enqueued/committed)", status)
		}
	})

	t.Run("nil_render_encoder_clearTexel", func(t *testing.T) {
		r, err := newRenderer()
		if err != nil {
			unavailable(t, err)
		}
		defer r.Release()

		var tex id
		pool(func() {
			tex = r.newTexture(64, 32, pixelFormatBGRA8Unorm, usageRenderTarget|usageShaderRead, nil, 0)
		})
		defer pool(func() { release(&tex) })

		// Draw one frame first so r.checked == true and pipelines exist.
		pool(func() {
			cb, e := r.encode(sceneAt(0), tex)
			if e != nil {
				err = e
				return
			}
			send(cb, "commit")
			send(cb, "waitUntilCompleted")
		})
		if err != nil {
			t.Fatal(err)
		}
		if !r.checked {
			t.Fatal("expected r.checked to be true after first frame")
		}

		origEnc := newRenderEncoder
		newRenderEncoder = func(cb, rpd id) id { return 0 }
		defer func() { newRenderEncoder = origEnc }()

		pool(func() {
			cb := newCommandBuffer(r.queue)
			err = r.clearTexel(cb, sceneAt(1))
		})
		if err == nil {
			t.Fatal("clearTexel succeeded when renderCommandEncoderWithDescriptor: returned nil")
		}
	})

	t.Run("nil_render_encoder_finishPending", func(t *testing.T) {
		r, cleanup := newLayerRenderer(t)
		defer cleanup()

		posted := make(chan func(), 4)
		r.SetPost(func(fn func()) { posted <- fn })
		gate := make(chan struct{})
		origNext := nextDrawable
		nextDrawable = func(l id) id { <-gate; return origNext(l) }
		defer func() {
			nextDrawable = origNext
			select {
			case <-gate:
			default:
				close(gate)
			}
		}()

		if err := r.Render(sceneAt(0)); err != nil {
			t.Fatal(err)
		}
		if err := r.Render(sceneAt(1)); err != nil {
			t.Fatal(err)
		}
		if err := r.Render(sceneAt(2)); err != nil {
			t.Fatal(err)
		}
		if r.pending.cb == 0 {
			t.Fatal("expected frame 2 to be stashed pending drawable")
		}
		pendingCB := send(r.pending.cb, "retain")
		defer pool(func() { release(&pendingCB) })

		origEnc := newRenderEncoder
		newRenderEncoder = func(cb, rpd id) id { return 0 }
		defer func() { newRenderEncoder = origEnc }()

		gate <- struct{}{}
		finish := wait.For(t, "pending post", posted)
		finish()

		if r.err == nil {
			t.Fatal("finishPending did not record an error when render encoder was nil")
		}
		if status := int(send(pendingCB, "status")); status != 0 {
			t.Fatalf("pending command buffer status = %d, want 0 (not committed/presented)", status)
		}
	})
}

// TestReleaseAndTrimFlushTransactions checks that Renderer.Release and
// Renderer.trim call flushTransactions after committing their CATransactions
// so layer removal/resizing reaches Core Animation on threads without a run
// loop (iOS).
func TestReleaseAndTrimFlushTransactions(t *testing.T) {
	r, cleanup := newLayerRenderer(t)
	released := false
	defer func() {
		if !released {
			cleanup()
		}
	}()

	var flushes atomic.Int32
	origFlush := flushTransactions
	flushTransactions = func() {
		flushes.Add(1)
		origFlush()
	}
	defer func() { flushTransactions = origFlush }()

	r.trim()
	if flushes.Load() == 0 {
		t.Fatal("trim did not flush CATransaction")
	}

	flushes.Store(0)
	cleanup()
	released = true
	if flushes.Load() == 0 {
		t.Fatal("Release did not flush CATransaction")
	}
}

// TestSetLayerOpaqueWaitsForPresenter checks that changing CAMetalLayer.opaque
// is tracked by layerChanges and waits for any in-flight presenter
// nextDrawable fetch before committing setOpaque:.
func TestSetLayerOpaqueWaitsForPresenter(t *testing.T) {
	defer func(on bool) { withTransactions = on }(withTransactions)
	withTransactions = false

	r, cleanup := newLayerRenderer(t)
	defer cleanup()

	gate := make(chan struct{})
	inFetch := make(chan struct{}, 8)
	origNext := nextDrawable
	nextDrawable = func(l id) id {
		inFetch <- struct{}{}
		<-gate
		return origNext(l)
	}
	defer func() {
		select {
		case <-gate:
		default:
			close(gate)
		}
		r.pre.wait() // the last fetch, whose thread reads nextDrawable
		nextDrawable = origNext
	}()

	var busyAtOpaqueFlush atomic.Bool
	var opaqueFlushes atomic.Int32
	origFlush := flushTransactions
	flushTransactions = func() {
		if r.pre.busy() {
			busyAtOpaqueFlush.Store(true)
		}
		opaqueFlushes.Add(1)
		origFlush()
	}
	defer func() { flushTransactions = origFlush }()

	makeScene := func(i int, alpha uint8) *scene.Scene {
		s := &scene.Scene{}
		bg := scene.Color{R: 251, G: 247, B: 240, A: alpha}
		s.Reset(64, 32, bg)
		s.Background = bg
		s.Ops = append(s.Ops, scene.Op{
			Kind:  scene.OpFill,
			Rect:  scene.Rect{X: float32(i % 48), Y: 4, W: 8, H: 8},
			Color: scene.Color{R: 20, G: 120, B: 200, A: 255},
		})
		return s
	}

	// Frame 0: first opaque frame (layerOpaque stays false, opaqueBefore=true).
	if err := r.Render(makeScene(0, 255)); err != nil {
		t.Fatal(err)
	}
	wait.For(t, "presenter fetch after frame 0", inFetch)
	if r.layerOpaque {
		t.Fatal("layerOpaque became true on first opaque frame")
	}

	// Frame 1: second opaque frame flips layerOpaque false -> true while a
	// presenter fetch is in flight; layerChanges must report true and wait.
	s1 := makeScene(1, 255)
	if !r.layerChanges(s1, 1, true) {
		t.Fatal("layerChanges returned false when layerOpaque transitions false -> true")
	}
	opaqueFlushes.Store(0)
	busyAtOpaqueFlush.Store(false)
	go func() { gate <- struct{}{} }()
	if err := r.Render(s1); err != nil {
		t.Fatal(err)
	}
	if !r.layerOpaque {
		t.Fatal("layerOpaque did not become true on second opaque frame")
	}
	if opaqueFlushes.Load() == 0 {
		t.Fatal("setLayerOpaque did not flush transaction")
	}
	if busyAtOpaqueFlush.Load() {
		t.Fatal("setLayerOpaque ran while presenter nextDrawable fetch was still in flight")
	}

	// Wait for presenter to enter nextDrawable after frame 1.
	wait.For(t, "presenter fetch after frame 1", inFetch)

	// Frame 2: translucent background flips layerOpaque true -> false while a
	// presenter fetch is in flight.
	s2 := makeScene(2, 128)
	if !r.layerChanges(s2, 1, false) {
		t.Fatal("layerChanges returned false when layerOpaque transitions true -> false")
	}
	opaqueFlushes.Store(0)
	busyAtOpaqueFlush.Store(false)
	go func() { gate <- struct{}{} }()
	if err := r.Render(s2); err != nil {
		t.Fatal(err)
	}
	if r.layerOpaque {
		t.Fatal("layerOpaque did not become false on translucent frame")
	}
	if opaqueFlushes.Load() == 0 {
		t.Fatal("setLayerOpaque did not flush transaction on opaque -> transparent transition")
	}
	if busyAtOpaqueFlush.Load() {
		t.Fatal("setLayerOpaque ran while presenter nextDrawable fetch was still in flight")
	}
	// Release the fetch started after frame 2 before cleanup stops presenter.
	close(gate)
}
