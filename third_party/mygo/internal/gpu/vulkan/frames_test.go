//go:build linux && !android && (amd64 || arm64 || loong64)

package vulkan

import (
	"bytes"
	"fmt"
	"sync"
	"testing"
	"unsafe"

	"github.com/egoist/mygo/internal/gpu"
	"github.com/egoist/mygo/internal/gpu/gputest"
	"github.com/egoist/mygo/internal/scene"
)

// TestPartialFramesMatchWhole draws random scenes changing a little at a
// time into three targets in turn, as a window's DMA-BUFs are, each frame
// only where it changed since its target was drawn, and requires the
// bytes of each frame drawn whole: in BGRA8 and float16 targets, over an
// opaque color and a translucent one.
func TestPartialFramesMatchWhole(t *testing.T) {
	seeds := uint64(40)
	if testing.Short() {
		seeds = 8
	}
	for _, wide := range []bool{false, true} {
		frames, partial := 0, 0
		for seed := range seeds {
			// A renderer of their own, as each has an atlas of its own.
			o := offscreen(t)
			if wide && !wideOffscreen(t, o) {
				break
			}
			m := gputest.NewChanging(seed)
			if seed%3 == 2 {
				m.Clear = scene.Color{R: 20, G: 40, B: 200, A: 77}
			}
			s := m.Scene()
			t.Run(fmt.Sprintf("wide=%v/seed=%d", wide, seed), func(t *testing.T) {
				partial += partialFrames(t, o, s, wide, 30, func(int) string { return m.Change(s) })
				frames += 30
			})
			o.Release()
		}
		if noPartial {
			if partial != 0 {
				t.Errorf("MYGO_PARTIAL=0, and %d frames drawn in part", partial)
			}
			continue
		}
		// Those after the first three, one for each target, are drawn in
		// part but where they change half of the scene.
		if partial < frames/3 {
			t.Errorf("wide %v: %d frames of %d drawn in part", wide, partial, frames)
		}
	}
}

// partialFrames draws frames of s, changed by change before each but the
// first, into three targets in turn, each only where it changed, and
// requires the bytes of each frame drawn whole by another renderer; it
// returns how many were drawn in part.
func partialFrames(t *testing.T, o *Offscreen, s *scene.Scene, wide bool, frames int, change func(step int) string) (partial int) {
	t.Helper()
	whole := offscreen(t)
	r := o.r
	if r.SetWide(wide) != wide {
		t.Fatal("no float16 target")
	}
	r.useFormat()
	r.forgetFrames()
	defer r.forgetFrames()
	bpp := o.bpp()
	n := s.Width * s.Height * bpp
	var targets [3]*vkImage
	for i := range targets {
		im, err := r.newImage(s.Width, s.Height, r.cur.format, imageUsageColor|imageUsageSampled|imageUsageTransferSrc)
		if err != nil {
			t.Fatal(err)
		}
		targets[i] = im
	}
	buf, err := r.newHostBuffer(uint64(n), true)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		r.waitAll()
		for _, im := range targets {
			r.destroyImage(im)
		}
		r.freeHostBuffer(buf)
	}()
	for step := range frames {
		what := "first"
		if step > 0 {
			what = change(step)
		}
		target := targets[step%len(targets)]
		damage, known := r.diff.Diff(s)
		err := r.drawFrame(s, damage, known, target, func() error {
			r.readBack(target, buf.buf, 0)
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
		part := "whole"
		if r.redrew == redrewPart {
			partial++
			part = r.part.String()
		}
		r.waitAll()
		if r.err != nil {
			t.Fatal(r.err)
		}
		got := bytes.Clone(unsafe.Slice((*byte)(buf.ptr), n))
		want := renderRaw(t, whole, s, wide)
		if d := differing(got, want); d != 0 {
			var at []string
			for i := range got {
				if got[i] != want[i] && len(at) < 6 {
					px := i / bpp
					at = append(at, fmt.Sprintf("(%d,%d)c%d %d≠%d", px%s.Width, px/s.Width, i%bpp, got[i], want[i]))
				}
			}
			t.Fatalf("step %d (%s), redrew %s: %d bytes differ from the frame drawn whole, at %v", step, what, part, d, at)
		}
	}
	return partial
}

// TestPartialFramesOfOneChange checks that a caret blinking redraws its
// own box alone once each target was drawn whole.
func TestPartialFramesOfOneChange(t *testing.T) {
	if noPartial {
		t.Skip("MYGO_PARTIAL=0")
	}
	o := offscreen(t)
	r := o.r
	m := gputest.NewChanging(5)
	s := m.Scene()
	s.Ops = append(s.Ops, scene.Op{Kind: scene.OpFill, Rect: scene.Rect{X: 100, Y: 100, W: 2, H: 18}, Color: scene.Color{A: 255}})
	var areas []string
	redrew := func() string {
		if r.redrew != redrewPart {
			return "whole"
		}
		a := r.part.Bounds()
		return fmt.Sprintf("%d×%d", a.Right-a.Left, a.Bottom-a.Top)
	}
	partialFrames(t, o, s, false, 8, func(step int) string {
		areas = append(areas, redrew())
		s.Ops[len(s.Ops)-1].Color.A = byte(255 * (step % 2))
		return fmt.Sprint("caret ", step%2)
	})
	areas = append(areas, redrew())
	// The three targets drawn whole, then each the caret's box, grown by
	// the reach of the GPU's quads.
	want := []string{"whole", "whole", "whole", "6×22", "6×22", "6×22", "6×22", "6×22"}
	if fmt.Sprint(areas) != fmt.Sprint(want) {
		t.Errorf("redrew %v, want %v", areas, want)
	}
}

// TestPartialFramesApart checks that two changes in opposite corners
// redraw two rectangles once each target was drawn whole, not all
// between.
func TestPartialFramesApart(t *testing.T) {
	if noPartial {
		t.Skip("MYGO_PARTIAL=0")
	}
	o := offscreen(t)
	r := o.r
	s := gputest.NewChanging(5).Scene()
	s.Ops = append(s.Ops,
		scene.Op{Kind: scene.OpFill, Rect: scene.Rect{X: 4, Y: 4, W: 12, H: 12}, Radii: scene.Uniform(6), Color: scene.Color{R: 200, A: 255}},
		scene.Op{Kind: scene.OpFill, Rect: scene.Rect{X: float32(s.Width) - 70, Y: float32(s.Height) - 14, W: 60, H: 6}, Radii: scene.Uniform(3), Color: scene.Color{B: 200, A: 255}})
	var rects []int
	partialFrames(t, o, s, false, 7, func(step int) string {
		if r.redrew == redrewPart {
			rects = append(rects, len(r.part.Rects))
		}
		n := len(s.Ops)
		s.Ops[n-2].Color.G += 30
		s.Ops[n-1].Rect.W -= 5
		return fmt.Sprint("spinner and progress ", step)
	})
	if r.redrew == redrewPart {
		rects = append(rects, len(r.part.Rects))
	}
	if fmt.Sprint(rects) != "[2 2 2 2]" {
		t.Errorf("redrew rectangles %v, want [2 2 2 2]", rects)
	}
}

// TestUnchangedFramesDrawNothing checks that an Offscreen drawing in part
// draws nothing for a frame the same as the last, and keeps its pixels.
func TestUnchangedFramesDrawNothing(t *testing.T) {
	o := offscreen(t)
	o.Partial = true
	s := gputest.NewChanging(3).Scene()
	first := render(t, o, s)
	again := render(t, o, s)
	if o.r.redrew != redrewNothing {
		t.Errorf("the same frame redrew %v", o.r.redrew)
	}
	if !bytes.Equal(first, again) {
		t.Error("the same frame changed pixels")
	}
	s.Ops = append(s.Ops, scene.Op{Kind: scene.OpFill, Rect: scene.Rect{X: 10, Y: 10, W: 20, H: 20}, Color: scene.Color{R: 255, A: 255}})
	render(t, o, s)
	if o.r.redrew == redrewNothing {
		t.Error("a changed frame drew nothing")
	}
}

// TestFramesInFlight draws frames one after the other without waiting for
// the GPU, among them frames that change an atlas, an image and a canvas
// in place while the frame before is in flight, and requires each frame
// to have the pixels it has when drawn alone.
func TestFramesInFlight(t *testing.T) {
	const frames = 12
	const w, h = 480, 360
	img := scene.NewImageRGBA(8, 8, make([]byte, 8*8*4))
	s := gputest.OpaqueScene(w, h)
	x, y, _ := s.MaskAtlas.Alloc(16, 16)
	s.Glyphs = append(s.Glyphs, scene.Glyph{X: 300, Y: 300, W: 16, H: 16, U: uint16(x), V: uint16(y), UW: 16, VH: 16, Color: scene.Color{A: 255}})
	s.Ops = append(s.Ops, scene.Op{Kind: scene.OpImage, Rect: scene.Rect{X: 20, Y: 250, W: 80, H: 80}, ImageIdx: s.AddImage(img), Src: scene.Rect{W: 8, H: 8}},
		scene.Op{Kind: scene.OpGlyphs, Start: int32(len(s.Glyphs) - 1), End: int32(len(s.Glyphs))},
		scene.Op{Kind: scene.OpFill, Rect: scene.Rect{X: 30, Y: 40, W: 200, H: 150}, Radii: [4]float32{12, 12, 12, 12}, Color: scene.Color{G: 120, B: 200, A: 255}})
	last := len(s.Ops) - 1
	canvas := scene.NewCanvas(160, 100)
	canvas.Scene.Ops = []scene.Op{{Kind: scene.OpFill, Rect: scene.Rect{W: 160, H: 100}, Color: scene.Color{R: 40, A: 255}},
		{Kind: scene.OpFill, Rect: scene.Rect{X: 10, Y: 10, W: 40, H: 40}, Color: scene.Color{G: 220, A: 255}}}
	s.Ops = append(s.Ops, scene.Op{Kind: scene.OpImage, Rect: scene.Rect{X: 300, Y: 20, W: 160, H: 100}, ImageIdx: s.AddImage(canvas), Src: scene.Rect{W: 160, H: 100}})
	step := func(i int) {
		canvas.Scene.Ops[1].Rect.X = 10 + float32(i)*7
		canvas.Scene.Ops[1].Color.R = byte(i * 20)
		canvas.Changed()
		s.Ops[last].Rect.X = 30 + float32(i)*20
		s.Ops[last].Color.R = byte(20 * i)
		if i%4 == 0 {
			pix := make([]byte, 16*16)
			for k := range pix {
				pix[k] = byte(k*i + 1)
			}
			s.MaskAtlas.Put(x, y, 16, 16, pix, 16)
		}
		if i%4 == 1 {
			for k := range img.Pix {
				img.Pix[k] = byte(k * (i + 3))
			}
			img.Changed()
		}
	}
	alone := offscreen(t)
	want := make([][]byte, frames)
	for i := range want {
		step(i)
		want[i] = render(t, alone, s)
	}
	clear(img.Pix) // as the first frame had it
	img.Changed()
	o := offscreen(t)
	got := make([][]byte, frames)
	for i := range frames {
		step(i)
		if err := o.Draw(s); err != nil {
			t.Fatal(err)
		}
		// The frame before, whose buffer the next Draw writes, while this
		// one may be in flight.
		if i > 0 {
			o.r.waitAll()
			prev := o.read[(o.last+1)%len(o.read)]
			got[i-1] = bytes.Clone(unsafe.Slice((*byte)(prev.ptr), w*h*4))
		}
	}
	got[frames-1] = make([]byte, w*h*4)
	if err := o.Read(got[frames-1]); err != nil {
		t.Fatal(err)
	}
	for i := range got {
		if d := differing(got[i], want[i]); d != 0 {
			t.Errorf("frame %d: %d bytes differ from drawing it alone", i, d)
		}
	}
	if differing(want[0], want[1]) == 0 || differing(want[3], want[4]) == 0 || differing(want[4], want[5]) == 0 {
		t.Error("the frames do not differ: the test checks nothing")
	}
}

// TestFramesOnGoroutines draws frames on several goroutines at once, each
// with Frames of its own on the shared device, as plugins/render does.
func TestFramesOnGoroutines(t *testing.T) {
	compileTestEffects(t)
	if _, err := NewFrames(1, 1, false); err != nil {
		t.Skip(err)
	}
	var wg sync.WaitGroup
	errs := make(chan error, 4)
	for g := range 4 {
		wg.Go(func() {
			s := gputest.Scene()
			if g%2 == 1 {
				s = gputest.CardsScene(320, 240)
			}
			f, err := NewFrames(s.Width, s.Height, false)
			if err != nil {
				errs <- err
				return
			}
			defer f.Release()
			pix := make([]byte, s.Width*s.Height*4)
			var first []byte
			for i := range 6 {
				if err := f.Draw(s); err != nil {
					errs <- err
					return
				}
				if err := f.Read(pix); err != nil {
					errs <- err
					return
				}
				if i == 0 {
					first = bytes.Clone(pix)
				} else if !bytes.Equal(pix, first) {
					errs <- fmt.Errorf("goroutine %d: frame %d differs from the first", g, i)
					return
				}
			}
			errs <- nil
		})
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			t.Error(err)
		}
	}
}

// TestFramesBeforeThePipelines draws frames while the worker makes the
// specialized pipelines, which the general one draws meanwhile, as the CPU
// renderer does.
func TestFramesBeforeThePipelines(t *testing.T) {
	syncPipelines = false
	defer func() { syncPipelines = true }()
	o := offscreen(t)
	for range 3 {
		s := gputest.Scene()
		gputest.Compare(t, "vulkan-before-pipelines", render(t, o, s), s.Width*4, s)
	}
}

// TestOffscreenFreesImages draws frames each with a new image, as a video
// may, and requires the images no frame draws any more to go.
func TestOffscreenFreesImages(t *testing.T) {
	o := offscreen(t)
	const frames = 600
	for i := range frames {
		s := gputest.OpaqueScene(64, 64)
		img := scene.NewImageRGBA(4, 4, bytes.Repeat([]byte{byte(i), 0, 0, 255}, 16))
		s.Ops = append(s.Ops, scene.Op{Kind: scene.OpImage, Rect: scene.Rect{X: 8, Y: 8, W: 16, H: 16}, ImageIdx: s.AddImage(img), Src: scene.Rect{W: 4, H: 4}})
		if err := o.Draw(s); err != nil {
			t.Fatal(err)
		}
	}
	if n := len(o.r.images); n > 240+sweepEvery {
		t.Errorf("%d images kept after %d frames each with a new one", n, frames)
	}
}

// TestOpaqueBeforeItsPipeline: the first frame of opaque cores waits for no
// general pipeline writing them, the largest the driver compiles: it draws
// them blended over, the same pixels, while that one is made.
func TestOpaqueBeforeItsPipeline(t *testing.T) {
	syncPipelines = false
	defer func() { syncPipelines = true }()
	var held []func()
	goLater = func(f func()) { held = append(held, sync.OnceFunc(f)) }
	defer func() { goLater = func(f func()) { go f() } }()
	o := offscreen(t)
	t.Cleanup(func() { // before Release, which waits for them
		for _, f := range held {
			f()
		}
	})
	d := o.r.d
	// As a device with no cache starts: no opaque pipelines yet,
	// though an earlier test made some.
	d.mu.Lock()
	stash := map[pipeKey]uintptr{}
	for k, p := range d.pipelines {
		if k.mode == blendNone {
			stash[k] = p
			delete(d.pipelines, k)
		}
	}
	d.mu.Unlock()
	d.warmer.mu.Lock()
	d.warmer.opaque = nil
	d.warmer.mu.Unlock()
	t.Cleanup(func() {
		d.mu.Lock()
		for k, p := range stash {
			if q := d.pipelines[k]; q != 0 && q != p {
				call(d.vk.destroyPipeline, d.dev, q, 0)
			}
			d.pipelines[k] = p
		}
		d.mu.Unlock()
	})

	s := gputest.OpaqueScene(640, 480)
	first := render(t, o, s)
	k := fallbackKey(o.r.cur.format, 1<<gpu.ClassPlain, false, blendNone)
	if coresBlend(k.format) {
		t.Skip("this format blends its opaque cores anyway")
	}
	if d.made(k) {
		t.Fatal("the first frame waited for the opaque general pipeline")
	}
	if len(held) != 1 {
		t.Fatalf("%d pipelines asked for in the background, want the opaque general one", len(held))
	}
	held[0]()
	if !d.made(k) {
		t.Fatal("the background did not make the opaque general pipeline")
	}
	if then := render(t, o, s); !bytes.Equal(first, then) {
		t.Errorf("%d bytes differ between opaque cores blended over and written", differing(first, then))
	}
	gputest.Compare(t, "vulkan-opaque-before-pipeline", first, s.Width*4, s)
}
