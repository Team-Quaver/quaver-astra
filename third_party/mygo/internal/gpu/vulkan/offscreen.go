//go:build linux && !android && (amd64 || arm64 || loong64)

package vulkan

import (
	"errors"
	"unsafe"

	"github.com/egoist/mygo/internal/scene"
)

// Offscreen draws frames with a renderer of its own into an image, without
// a window, and reads them back: for tests and benchmarks, as gl's and
// d3d11's do. It is not safe for concurrent use.
type Offscreen struct {
	r      *Renderer
	target *vkImage
	// read holds the frames read back, the one Draw drew last at last.
	read     [2]*hostBuffer
	readSlot [2]int
	readSize [2]int
	last     int
	// Partial draws each frame only where it changed since the one
	// before, as a window's renderer does, rather than whole.
	Partial bool
}

// NewOffscreen returns an Offscreen on the device a window's renderer
// would draw with: ErrNoGPU where there is none on a GPU, unless
// MYGO_GPU=1.
func NewOffscreen() (*Offscreen, error) { return newOffscreen(false) }

func newOffscreen(software bool) (*Offscreen, error) {
	r, err := newRenderer(software)
	if err != nil {
		return nil, err
	}
	return &Offscreen{r: r, last: -1}, nil
}

// Info names the device, as "AMD Radeon 780M Graphics (RADV PHOENIX)".
func (o *Offscreen) Info() string { return o.r.Name() }

// Software reports whether the device draws on the CPU.
func (o *Offscreen) Software() bool { return o.r.Software() }

// SetWide has the frames keep the colors outside the sRGB gamut, in
// RGBA16Float (Renderer.SetWide), which Read then returns, and reports
// whether they do.
func (o *Offscreen) SetWide(on bool) bool { return o.r.SetWide(on) }

// Render draws s and returns its pixels, as the CPU renderer draws them:
// premultiplied BGRA rows from the top, or, wide, RGBA rows of half
// floats.
func (o *Offscreen) Render(s *scene.Scene) ([]byte, error) {
	if err := o.Draw(s); err != nil {
		return nil, err
	}
	pix := make([]byte, s.Width*s.Height*o.bpp())
	return pix, o.Read(pix)
}

func (o *Offscreen) bpp() int {
	if o.r.wide {
		return 8
	}
	return 4
}

// Draw draws s, without waiting for the GPU: Read does, for videos
// (plugins/render), which build the next frame meanwhile.
func (o *Offscreen) Draw(s *scene.Scene) error {
	if s.Width <= 0 || s.Height <= 0 {
		return errors.New("vulkan: an empty frame")
	}
	r := o.r
	if r.released {
		return errReleased
	}
	r.useFormat()
	if o.target == nil || o.target.w != s.Width || o.target.h != s.Height || o.target.format != r.cur.format {
		r.drop(o.target)
		r.forgetFrames()
		im, err := r.newImage(s.Width, s.Height, r.cur.format, imageUsageColor|imageUsageSampled|imageUsageTransferSrc)
		if err != nil {
			o.target = nil
			return err
		}
		o.target = im
	}
	damage, known := r.diff.Diff(s)
	if !o.Partial {
		damage, known = nil, false
	} else if known && len(damage) == 0 && o.last >= 0 {
		r.redrew = redrewNothing
		return nil
	}
	i := (o.last + 1) % len(o.read)
	n := uint64(s.Width * s.Height * o.bpp())
	if b := o.read[i]; b == nil || b.size < n {
		if b != nil {
			r.waitAll()
			r.freeHostBuffer(b)
		}
		b, err := r.newHostBuffer(n, true)
		if err != nil {
			o.read[i] = nil
			return err
		}
		o.read[i] = b
	}
	buf := o.read[i]
	err := r.drawFrame(s, damage, known, o.target, func() error {
		r.readBack(o.target, buf.buf, 0)
		return nil
	})
	if err != nil {
		return err
	}
	o.readSlot[i] = r.inUse
	o.readSize[i] = int(n)
	o.last = i
	// Images and canvases no frame drew for a while go, as a window's do:
	// a video's frames may each have new ones.
	r.sweepIfDue()
	return nil
}

// readBack records copying im into buf at off, and making it visible to
// the CPU once the frame is done.
func (r *Renderer) readBack(im *vkImage, buf uintptr, off uint64) {
	r.barrier(im, layoutTransferSrc)
	r.scratch.copy = bufferImageCopy{offset: off, aspect: aspectColor, layers: 1,
		imageExtent: extent3D{uint32(im.w), uint32(im.h), 1}}
	call(r.d.vk.cmdCopyImageToBuffer, r.cb, im.img, layoutTransferSrc, buf, 1, uintptr(unsafe.Pointer(&r.scratch.copy)))
	mb := memoryBarrier{sType: stMemoryBarrier, src: accessTransferWrite, dst: accessHostRead}
	call(r.d.vk.cmdPipelineBarrier, r.cb, stageTransfer, stageHost, 0, 1, uintptr(unsafe.Pointer(&mb)), 0, 0, 0, 0)
}

// Pixels waits only for the GPU frame Draw drew last and returns a direct
// view of its mapped host buffer (zero copy), valid until the second
// subsequent Draw reuses that buffer.
func (o *Offscreen) Pixels() ([]byte, error) { return o.pixelsAt(o.last) }

// PixelsPrev waits only for the GPU frame before the one Draw drew last and
// returns a direct view of its mapped host buffer (zero copy), letting a
// caller submit frame i before reading frame i-1.
func (o *Offscreen) PixelsPrev() ([]byte, error) {
	if o.last < 0 {
		return nil, errors.New("vulkan: no frame to read")
	}
	return o.pixelsAt((o.last + 1) % len(o.read))
}

func (o *Offscreen) pixelsAt(i int) ([]byte, error) {
	if o.r == nil || o.r.released {
		return nil, errReleased
	}
	if i < 0 || i >= len(o.read) || o.read[i] == nil || o.target == nil {
		return nil, errors.New("vulkan: no frame to read")
	}
	if err := o.r.waitSlot(o.readSlot[i]); err != nil {
		return nil, err
	}
	return unsafe.Slice((*byte)(o.read[i].ptr), o.readSize[i]), nil
}

// Read waits for the GPU to finish the frame Draw drew last, and copies
// its pixels into dst: premultiplied BGRA rows from the top, 4×width
// bytes each, or, wide, RGBA rows of half floats.
func (o *Offscreen) Read(dst []byte) error {
	pix, err := o.Pixels()
	if err != nil {
		return err
	}
	if len(dst) < len(pix) {
		return errors.New("vulkan: too small a buffer")
	}
	copy(dst[:len(pix)], pix)
	return nil
}

// Release frees the image and the renderer.
func (o *Offscreen) Release() {
	r := o.r
	if r == nil || r.released {
		return
	}
	r.waitAll()
	r.destroyImage(o.target)
	for _, b := range o.read {
		r.freeHostBuffer(b)
	}
	r.Release()
}

// Frames draws frames one after another without a window, for videos
// (plugins/render): Draw draws one and copies it into memory the CPU
// reads, without waiting for the GPU, while the caller builds the next;
// Read waits for it. Frames on several goroutines draw at once, each with
// a renderer of its own on the shared device. Frames is not safe for
// concurrent use.
type Frames struct {
	o    *Offscreen
	w, h int
}

// NewFrames returns a Frames drawing frames of w×h pixels: with software,
// on a device drawing on the CPU (lavapipe) where Vulkan has none on a
// GPU, which plugins/render takes when asked for the GPU whatever it is;
// otherwise ErrNoGPU there.
func NewFrames(w, h int, software bool) (*Frames, error) {
	if w <= 0 || h <= 0 {
		return nil, errors.New("vulkan: an empty frame")
	}
	o, err := newOffscreen(software)
	if err != nil {
		return nil, err
	}
	return &Frames{o: o, w: w, h: h}, nil
}

// Software reports whether the frames draw on the CPU.
func (f *Frames) Software() bool { return f.o.Software() }

// Name returns the name of the device.
func (f *Frames) Name() string { return f.o.Info() }

// Draw draws s whole, and copies it for Read.
func (f *Frames) Draw(s *scene.Scene) error {
	if s.Width != f.w || s.Height != f.h {
		return errors.New("vulkan: a frame of another size")
	}
	return f.o.Draw(s)
}

// Pixels waits for the last drawn frame and returns its zero-copy BGRA slice.
func (f *Frames) Pixels() ([]byte, error) { return f.o.Pixels() }

// PixelsPrev waits for the frame before the last drawn one and returns its
// zero-copy BGRA slice.
func (f *Frames) PixelsPrev() ([]byte, error) { return f.o.PixelsPrev() }

// Read copies the pixels of the frame Draw drew last into dst:
// premultiplied BGRA rows from the top, 4×w bytes each. It waits for the
// GPU to finish the frame.
func (f *Frames) Read(dst []byte) error { return f.o.Read(dst) }

// Release frees what the Frames hold.
func (f *Frames) Release() { f.o.Release() }
