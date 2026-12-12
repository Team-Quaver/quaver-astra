//go:build linux && !android && (amd64 || arm64)

package vulkan

import (
	"bytes"
	"errors"
	"fmt"
	"image"
	"syscall"
	"testing"
	"unsafe"

	"github.com/egoist/mygo/internal/gpu/gputest"
	"github.com/egoist/mygo/internal/platform"
	"github.com/egoist/mygo/internal/scene"
)

// presenter shows DMA-BUFs as GTK does, for tests: it holds the last
// keep buffers presented, releasing the one before as another comes, and
// fails the test where the renderer presents one it holds.
type presenter struct {
	t       *testing.T
	formats []platform.DMABUFFormat
	keep    int
	held    []presented
	// shown is what the last frame presented.
	shown presented
	fds   map[int]bool
	// refuse has it refuse the buffers, as GTK may; asked counts the
	// frames the renderer asked for.
	refuse bool
	asked  int
}

func (p *presenter) RequestFrame() { p.asked++ }

type presented struct {
	buf     platform.DMABUF
	damage  []image.Rectangle
	release func()
}

func (p *presenter) DMABUFFormats() []platform.DMABUFFormat { return p.formats }

func (p *presenter) PresentDMABUF(b platform.DMABUF, damage []image.Rectangle, release func()) bool {
	if p.refuse {
		release()
		return false
	}
	for _, h := range p.held {
		if h.buf.Planes[0].FD == b.Planes[0].FD {
			p.t.Errorf("presented the DMA-BUF of fd %d while held", b.Planes[0].FD)
		}
	}
	p.fds[b.Planes[0].FD] = true
	p.shown = presented{b, damage, release}
	p.held = append(p.held, p.shown)
	if len(p.held) > p.keep {
		p.held[0].release()
		p.held = p.held[1:]
	}
	return true
}

// checkOpen fails t where the descriptor of a DMA-BUF p holds is closed:
// GTK reads them until it lets the texture go.
func (p *presenter) checkOpen(t *testing.T, when string) {
	t.Helper()
	for _, h := range p.held {
		for _, pl := range h.buf.Planes {
			if _, _, e := syscall.Syscall(syscall.SYS_FCNTL, uintptr(pl.FD), syscall.F_GETFD, 0); e != 0 {
				t.Errorf("%s: the descriptor %d of a DMA-BUF held: %v", when, pl.FD, e)
			}
		}
	}
}

// deviceFormats returns the DRM formats and modifiers the device draws
// into, and reads back from (as the tests import them).
func deviceFormats(t *testing.T) []platform.DMABUFFormat {
	r, err := newRenderer(false)
	if err != nil {
		t.Skip(err)
	}
	defer r.Release()
	if !r.d.dmabuf {
		t.Skip("the device exports no DMA-BUF of a DRM modifier")
	}
	o := &dmabufOutput{r: r, usage: imageUsageColor | imageUsageSampled | imageUsageTransferSrc}
	var formats []platform.DMABUFFormat
	for _, fourcc := range []uint32{fourccARGB8888, fourccXRGB8888, fourccABGR16161616F} {
		for _, m := range o.deviceModifiers(vkFormat(fourcc)) {
			formats = append(formats, platform.DMABUFFormat{Fourcc: fourcc, Modifier: m.mod})
		}
	}
	return formats
}

// dmabufRenderer returns a window's renderer showing on p, its frames in
// DMA-BUFs, which it also reads back from.
func dmabufRenderer(t *testing.T, p *presenter) *Renderer {
	t.Helper()
	compileTestEffects(t)
	r, err := New(p)
	if err != nil {
		t.Skip(err)
	}
	t.Cleanup(r.Release)
	o, ok := r.out.(*dmabufOutput)
	if !ok {
		t.Fatal("the renderer draws into memory")
	}
	o.usage |= imageUsageTransferSrc
	return r
}

// readDMABUF imports b into an image on r's device and returns its
// pixels: BGRA or, of AB4H, RGBA in half floats.
func readDMABUF(t *testing.T, r *Renderer, b platform.DMABUF) []byte {
	t.Helper()
	d := r.d
	layouts := make([]subresourceLayout, len(b.Planes))
	for i, pl := range b.Planes {
		layouts[i] = subresourceLayout{offset: uint64(pl.Offset), rowPitch: uint64(pl.Stride)}
	}
	format := vkFormat(b.Fourcc)
	explicit := imageDrmFormatModifierExplicitCreateInfo{sType: stImageDrmFormatModifierExplicit, modifier: b.Modifier,
		planeCount: uint32(len(layouts)), layouts: unsafe.Pointer(&layouts[0])}
	ext := externalMemoryImageCreateInfo{sType: stExternalMemoryImageCreateInfo, next: unsafe.Pointer(&explicit), handleTypes: externalMemoryDmaBuf}
	ci := imageCreateInfo{sType: stImageCreateInfo, next: unsafe.Pointer(&ext), imageType: imageType2D, format: format,
		extent: extent3D{uint32(b.Width), uint32(b.Height), 1}, mipLevels: 1, arrayLayers: 1, samples: sampleCount1,
		tiling: imageTilingDrmFormat, usage: imageUsageColor | imageUsageTransferSrc}
	im := &vkImage{w: b.Width, h: b.Height, format: format, layout: layoutGeneral, shared: true}
	if err := check("vkCreateImage", call(d.vk.createImage, d.dev, uintptr(unsafe.Pointer(&ci)), 0, uintptr(unsafe.Pointer(&im.img)))); err != nil {
		t.Fatal(err)
	}
	defer r.destroyImage(im)
	fd, err := syscall.Dup(b.Planes[0].FD)
	if err != nil {
		t.Fatal(err)
	}
	var req memoryRequirements
	call(d.vk.getImageMemoryRequirements, d.dev, im.img, uintptr(unsafe.Pointer(&req)))
	ded := memoryDedicatedAllocateInfo{sType: stMemoryDedicatedAllocateInfo, image: im.img}
	imp := importMemoryFdInfo{sType: stImportMemoryFdInfo, next: unsafe.Pointer(&ded), handleType: externalMemoryDmaBuf, fd: int32(fd)}
	if im.al, err = r.mem.alloc(req, 0, memoryDeviceLocal, true, unsafe.Pointer(&imp)); err != nil {
		syscall.Close(fd)
		t.Fatal(err)
	}
	if err := check("vkBindImageMemory", call(d.vk.bindImageMemory, d.dev, im.img, im.al.mem, 0)); err != nil {
		t.Fatal(err)
	}
	bpp := 4
	if b.Fourcc == fourccABGR16161616F {
		bpp = 8
	}
	n := b.Width * b.Height * bpp
	buf, err := r.newHostBuffer(uint64(n), true)
	if err != nil {
		t.Fatal(err)
	}
	defer r.freeHostBuffer(buf)
	if err := r.begin(); err != nil {
		t.Fatal(err)
	}
	r.share(im, false)
	r.readBack(im, buf.buf, 0)
	if err := r.end(); err != nil {
		t.Fatal(err)
	}
	r.waitAll()
	if r.err != nil {
		t.Fatal(r.err)
	}
	return bytes.Clone(unsafe.Slice((*byte)(buf.ptr), n))
}

// TestDMABUFFrames draws frames of a scene changing a little at a time
// into DMA-BUFs, which the toolkit holds two of, so that the frames go
// round three, each drawn only where it changed since, and requires each
// DMA-BUF presented, imported as the toolkit does, to have the bytes of
// the frame drawn whole; and that it exports each DMA-BUF once, never
// draws into one held, and keeps the one shown alone once idle.
func TestDMABUFFrames(t *testing.T) {
	formats := deviceFormats(t)
	for _, wide := range []bool{false, true} {
		t.Run(fmt.Sprint("wide=", wide), func(t *testing.T) {
			p := &presenter{t: t, formats: formats, keep: 2, fds: map[int]bool{}}
			r := dmabufRenderer(t, p)
			if r.SetWide(wide) != wide {
				t.Skip("the device draws no DMA-BUF of half floats")
			}
			whole := offscreen(t)
			m := gputest.NewChanging(7)
			s := m.Scene()
			partial := 0
			for step := range 24 {
				if step > 0 {
					m.Change(s)
				}
				if err := r.Render(s); err != nil {
					t.Fatal(err)
				}
				if r.redrew == redrewNothing {
					continue
				}
				if r.redrew == redrewPart {
					partial++
				}
				b := p.shown.buf
				want := renderRaw(t, whole, s, wide)
				if b.Width != s.Width || b.Height != s.Height {
					t.Fatalf("step %d: a DMA-BUF of %d×%d for a frame of %d×%d", step, b.Width, b.Height, s.Width, s.Height)
				}
				got := readDMABUF(t, r, b)
				if d := differing(got, want); d != 0 {
					t.Fatalf("step %d: %d bytes differ from the frame drawn whole (DMA-BUF %s %#x)", step, d, fourccName(b.Fourcc), b.Modifier)
				}
				if step == 0 && p.shown.damage != nil {
					t.Errorf("the first frame presented damage %v", p.shown.damage)
				}
			}
			o := r.out.(*dmabufOutput)
			if len(o.slots) != 3 || len(p.fds) != 3 {
				t.Errorf("%d slots, %d DMA-BUFs exported, want 3", len(o.slots), len(p.fds))
			}
			if !noPartial && partial < 24/3 {
				t.Errorf("%d frames drawn in part", partial)
			}
			// With sync files the frames went to the toolkit with their
			// fences, waiting on nothing.
			if r.d.syncFile && r.noSync {
				t.Error("sync files failed: the frames waited on the CPU")
			} else if !r.d.syncFile {
				t.Log("the device makes no sync file: frames wait on the CPU")
			}
			t.Log(r.FrameInfo())

			// Idle: the DMA-BUF shown stays, alone; the next frame draws
			// whole into another.
			r.Idle()
			if len(o.slots) != 1 || o.slots[0] != o.shown {
				t.Fatalf("idle kept %d slots", len(o.slots))
			}
			// The toolkit lets go of the others in time; the numbers of
			// their descriptors, closed, may come again.
			for _, h := range p.held[:len(p.held)-1] {
				h.release()
			}
			p.held = p.held[len(p.held)-1:]
			m.Change(s)
			s.Ops = append(s.Ops, scene.Op{Kind: scene.OpFill, Rect: scene.Rect{X: 3, Y: 3, W: 9, H: 9}, Color: scene.Color{G: 255, A: 255}})
			if err := r.Render(s); err != nil {
				t.Fatal(err)
			}
			if r.redrew != redrewWhole {
				t.Errorf("the frame after idle redrew %v", r.redrew)
			}
			if d := differing(readDMABUF(t, r, p.shown.buf), renderRaw(t, whole, s, wide)); d != 0 {
				t.Errorf("after idle: %d bytes differ", d)
			}
		})
	}
}

// TestDMABUFsAllHeld checks that a renderer whose every DMA-BUF the
// toolkit holds draws nothing, defers the frame, asks for a frame as one
// is let go, and draws then.
func TestDMABUFsAllHeld(t *testing.T) {
	p := &presenter{t: t, formats: deviceFormats(t), keep: 100, fds: map[int]bool{}}
	r := dmabufRenderer(t, p)
	m := gputest.NewChanging(2)
	s := m.Scene()
	for i := range maxSlots + 2 {
		s.Ops = append(s.Ops, scene.Op{Kind: scene.OpFill, Rect: scene.Rect{X: float32(4 * i), Y: 4, W: 3, H: 3}, Color: scene.Color{R: 255, A: 255}})
		if err := r.Render(s); err != nil {
			t.Fatal(err)
		}
	}
	if len(p.held) != maxSlots {
		t.Fatalf("%d DMA-BUFs presented, want %d", len(p.held), maxSlots)
	}
	if !r.Deferred() {
		t.Error("a frame that drew nothing is not deferred")
	}
	asked := p.asked
	p.held[0].release()
	p.held = p.held[1:]
	if p.asked != asked+1 {
		t.Error("letting a DMA-BUF go asked for no frame to draw the one deferred")
	}
	if err := r.Render(s); err != nil {
		t.Fatal(err)
	}
	if len(p.held) != maxSlots {
		t.Fatal("the frame after a DMA-BUF was let go drew nothing")
	}
	if d := differing(readDMABUF(t, r, p.shown.buf), renderRaw(t, offscreen(t), s, false)); d != 0 {
		t.Errorf("%d bytes differ from the frame drawn whole", d)
	}
	if r.Deferred() {
		t.Error("the frame drawn is deferred")
	}
}

// TestDMABUFsHeldStayOpen checks that the descriptors of the DMA-BUFs the
// toolkit holds stay open as the renderer frees their images, at idle and
// at a new size, until it lets them go.
func TestDMABUFsHeldStayOpen(t *testing.T) {
	p := &presenter{t: t, formats: deviceFormats(t), keep: 3, fds: map[int]bool{}}
	r := dmabufRenderer(t, p)
	m := gputest.NewChanging(2)
	s := m.Scene()
	for i := range 4 {
		s.Ops = append(s.Ops, scene.Op{Kind: scene.OpFill, Rect: scene.Rect{X: float32(4 * i), Y: 4, W: 3, H: 3}, Color: scene.Color{R: 255, A: 255}})
		if err := r.Render(s); err != nil {
			t.Fatal(err)
		}
	}
	r.Idle()
	p.checkOpen(t, "after idle")
	s.Width, s.Height = s.Width+16, s.Height+8
	if err := r.Render(s); err != nil {
		t.Fatal(err)
	}
	p.checkOpen(t, "at a new size")
	for _, h := range p.held {
		h.release()
	}
	p.held = nil
}

// TestDMABUFRefused checks that a renderer whose DMA-BUF the toolkit
// refuses shows its frames in memory from then on.
func TestDMABUFRefused(t *testing.T) {
	compileTestEffects(t)
	surf := &damageSurface{presenter: presenter{t: t, formats: deviceFormats(t), keep: 2, fds: map[int]bool{}}}
	r, err := New(surf)
	if err != nil {
		t.Skip(err)
	}
	defer r.Release()
	if _, ok := r.out.(*dmabufOutput); !ok {
		t.Skip("the renderer draws into memory")
	}
	m := gputest.NewChanging(2)
	s := m.Scene()
	if err := r.Render(s); err != nil {
		t.Fatal(err)
	}
	surf.refuse = true
	s.Ops = append(s.Ops, scene.Op{Kind: scene.OpFill, Rect: scene.Rect{X: 3, Y: 3, W: 9, H: 9}, Color: scene.Color{G: 255, A: 255}})
	if err := r.Render(s); err != nil {
		t.Fatal(err)
	}
	if _, ok := r.out.(*memoryOutput); !ok {
		t.Fatal("the renderer still draws DMA-BUFs the toolkit refuses")
	}
	if d := differing(surf.pix, renderRaw(t, offscreen(t), s, false)); d != 0 {
		t.Errorf("%d bytes in memory differ from the frame drawn whole", d)
	}
}

// damageSurface keeps the frames presented in memory, as GTK's surface
// does, only what changed of each.
type damageSurface struct {
	presenter
	pix  []byte
	w, h int
}

func (s *damageSurface) PresentDamage(pix []byte, stride, w, h int, damage []image.Rectangle) {
	if s.w != w || s.h != h {
		s.pix, s.w, s.h = make([]byte, w*h*4), w, h
	}
	for _, r := range damage {
		for y := r.Min.Y; y < r.Max.Y; y++ {
			copy(s.pix[y*w*4+r.Min.X*4:y*w*4+r.Max.X*4], pix[y*stride+r.Min.X*4:])
		}
	}
}

// TestMemoryFallback draws frames for a toolkit that takes no DMA-BUF
// the device draws into memory, of which the surface takes what changed,
// and requires the frames drawn whole.
func TestMemoryFallback(t *testing.T) {
	compileTestEffects(t)
	surf := &damageSurface{presenter: presenter{t: t, formats: []platform.DMABUFFormat{{Fourcc: 0x20203852, Modifier: 0}}}}
	r, err := New(surf)
	if errors.Is(err, ErrNoGPU) {
		t.Skip(err)
	}
	if err != nil {
		t.Fatal(err)
	}
	defer r.Release()
	if _, ok := r.out.(*memoryOutput); !ok {
		t.Fatal("drawing into DMA-BUFs of a format the toolkit does not take")
	}
	if r.SetWide(true) {
		t.Error("frames in memory are wide")
	}
	whole := offscreen(t)
	m := gputest.NewChanging(11)
	s := m.Scene()
	partial := 0
	for step := range 20 {
		if step > 0 {
			m.Change(s)
		}
		if err := r.Render(s); err != nil {
			t.Fatal(err)
		}
		if r.redrew == redrewPart {
			partial++
		}
		if d := differing(surf.pix, renderRaw(t, whole, s, false)); d != 0 {
			t.Fatalf("step %d: %d bytes differ from the frame drawn whole", step, d)
		}
	}
	if !noPartial && partial < 8 {
		t.Errorf("%d frames drawn in part", partial)
	}
}
