//go:build linux && !android && (amd64 || arm64 || loong64)

package vulkan

import (
	"errors"
	"fmt"
	"image"
	"log"
	"os"
	"sync"
	"syscall"
	"time"
	"unsafe"

	"github.com/egoist/mygo/internal/platform"
	"github.com/egoist/mygo/internal/scene"
)

// A window's frames. GTK 4 shows DMA-BUFs (GdkDmabufTexture), which it
// composites, or the compositor scans out, without copying them: the
// renderer draws each frame into one of a few images it exports as
// DMA-BUFs once, of a format and a modifier both the toolkit and the
// device take, and hands it to the surface (platform.DMABUFPresenter)
// once the GPU drew it. The toolkit and the compositor read a buffer
// shown until its release runs; a frame draws into one they let go of,
// only where it changed since that buffer was drawn (gpu.Ages), a new one
// where every buffer is held, up to four. Between frames the images
// belong to the queue family of other APIs and processes (Renderer.share).
// Where the toolkit takes no DMA-BUF the device makes, or refuses one
// shown, the renderer draws into an image of its own, and copies what
// changed of it into memory the surface shows (platform.DamageSurface).
// A frame that finds every buffer held draws nothing: it is deferred
// (Renderer.Deferred), and the release that frees one asks the surface
// for a frame to draw it.

// The DRM formats of the windows' frames: premultiplied BGRA (in memory,
// as VK_FORMAT_B8G8R8A8_UNORM), with or without alpha, and RGBA in half
// floats (VK_FORMAT_R16G16B16A16_SFLOAT), for wide colors.
const (
	fourccARGB8888      = 0x34325241 // AR24
	fourccXRGB8888      = 0x34325258 // XR24
	fourccABGR16161616F = 0x48344241 // AB4H
	// modifierInvalid is DRM_FORMAT_MOD_INVALID: a buffer whose tiling
	// the driver chose without saying.
	modifierInvalid = 0x00ffffffffffffff
)

// The queue families of other APIs and processes, and the memory planes
// of images of DRM modifiers.
const (
	queueFamilyExternal = ^uint32(0) - 1
	queueFamilyForeign  = ^uint32(0) - 2
	aspectMemoryPlane0  = 0x80
)

// maxSlots is how many DMA-BUFs a window draws into at most: as many as
// gpu.Ages tracks.
const maxSlots = 4

// New returns a renderer drawing a window's frames into DMA-BUFs that p
// shows (Linux's GTK 4), or, where p takes none the device makes, into
// memory p shows, when it is a platform.DamageSurface. Like Offscreen's,
// its device is on a GPU: ErrNoGPU where Vulkan has none, unless
// MYGO_GPU=1. Its methods run on the main thread.
func New(p platform.DMABUFPresenter) (*Renderer, error) {
	if p == nil {
		return nil, errors.New("vulkan: no surface to show frames on")
	}
	prepared.Lock()
	prepErr := prepared.err
	prepared.Unlock()
	if prepErr != nil {
		return nil, prepErr
	}
	formats := p.DMABUFFormats()
	r, err := newRendererFor(false, surfaceBackend(p, os.Getenv), formats)
	if err != nil {
		return nil, err
	}
	if out := newDMABUFOutput(r, p, formats); out != nil {
		r.out = out
		return r, nil
	}
	mem, ok := p.(platform.DamageSurface)
	if !ok {
		r.Release()
		return nil, errors.New("vulkan: the toolkit takes no DMA-BUF the device draws")
	}
	r.out = &memoryOutput{r: r, s: mem}
	return r, nil
}

// Render draws s and shows it on the window, once the GPU drew it, while
// the surface handles a SurfaceFrame event.
func (r *Renderer) Render(s *scene.Scene) error {
	if r.released {
		return errReleased
	}
	if r.out == nil {
		return errors.New("vulkan: the renderer has no window")
	}
	if s.Width <= 0 || s.Height <= 0 {
		return nil
	}
	r.useFormat()
	err := r.out.frame(s)
	if errors.Is(err, errRefused) {
		// The toolkit took the formats it offered but not this buffer:
		// the frames show in memory from now on.
		mem, ok := r.out.(*dmabufOutput).p.(platform.DamageSurface)
		if !ok {
			return err
		}
		r.out.release()
		r.out = &memoryOutput{r: r, s: mem}
		err = r.out.frame(s)
	}
	if err != nil {
		return err
	}
	r.rendered()
	return nil
}

// errRefused is the error of a frame whose DMA-BUF the toolkit refused.
var errRefused = errors.New("vulkan: the toolkit refused the frame's DMA-BUF")

// Deferred reports whether the last frame drew nothing as every buffer
// was held, while the toolkit and the compositor read them: the content
// renders it again in the frame the renderer asks the surface for as one
// is let go.
func (r *Renderer) Deferred() bool {
	o, ok := r.out.(*dmabufOutput)
	return ok && o.waiting
}

// share records the barrier giving im, a window's DMA-BUF, to the
// toolkit after a frame drew it, or taking it back before the next.
func (r *Renderer) share(im *vkImage, give bool) {
	other := queueFamilyExternal
	if r.d.foreign {
		other = queueFamilyForeign
	}
	b := &r.scratch.barrier
	*b = imageMemoryBarrier{sType: stImageMemoryBarrier, image: im.img, aspect: aspectColor, levels: 1, layers: 1}
	src, dst := uintptr(stageAll), uintptr(stageAll)
	if give {
		b.src = accessMemoryWrite
		b.oldLayout, b.newLayout = im.layout, layoutGeneral
		b.srcFamily, b.dstFamily = r.d.family, other
		dst = stageBottom
		im.layout = layoutGeneral
	} else {
		b.dst = accessMemoryRead | accessMemoryWrite
		b.oldLayout, b.newLayout = layoutGeneral, layoutColor
		b.srcFamily, b.dstFamily = other, r.d.family
		src = stageTop
		im.layout = layoutColor
	}
	call(r.d.vk.cmdPipelineBarrier, r.cb, src, dst, 0, 0, 0, 0, 0, 1, uintptr(unsafe.Pointer(b)))
}

// dmabufOutput shows a window's frames as DMA-BUFs.
type dmabufOutput struct {
	r *Renderer
	p platform.DMABUFPresenter
	// mods are the modifiers of each DRM format that both the toolkit and
	// the device take, for images of the usage.
	mods  map[uint32][]modifier
	usage uint32
	slots []*dmabufSlot
	shown *dmabufSlot
	// held counts the frames that drew nothing as every slot was held,
	// and waiting tells that the last did.
	held    int
	waiting bool
}

// modifier is a DRM format modifier the device draws into, the planes of
// memory of its images, and how large they may be.
type modifier struct {
	mod        uint64
	planes     uint32
	maxW, maxH int
}

// dmabufSlot is an image exported as a DMA-BUF.
type dmabufSlot struct {
	im  *vkImage
	buf platform.DMABUF
	fd  int
	// held tells that the toolkit or the compositor reads it: the
	// renderer draws into it once its release ran. gone tells that the
	// renderer destroyed it while held: its release closes fd, which
	// GTK reads until then.
	held, gone bool
}

// newDMABUFOutput returns the DMA-BUFs of r's frames, nil where the
// toolkit takes no format and modifier of a DMA-BUF the device makes.
func newDMABUFOutput(r *Renderer, p platform.DMABUFPresenter, formats []platform.DMABUFFormat) *dmabufOutput {
	d := r.d
	if !d.dmabuf || d.inst.getPhysicalDeviceFormatProperties2 == 0 || d.inst.getPhysicalDeviceImageFormatProperties2 == 0 {
		return nil
	}
	o := &dmabufOutput{r: r, p: p, mods: map[uint32][]modifier{}, usage: imageUsageColor | imageUsageSampled}
	offered := map[platform.DMABUFFormat]bool{}
	for _, f := range formats {
		offered[f] = true
	}
	for _, fourcc := range []uint32{fourccARGB8888, fourccXRGB8888, fourccABGR16161616F} {
		for _, m := range o.deviceModifiers(vkFormat(fourcc)) {
			if offered[platform.DMABUFFormat{Fourcc: fourcc, Modifier: m.mod}] {
				o.mods[fourcc] = append(o.mods[fourcc], m)
			}
		}
	}
	if len(o.mods[fourccARGB8888]) == 0 && len(o.mods[fourccXRGB8888]) == 0 {
		return nil
	}
	return o
}

// vkFormat returns the format of Vulkan's images of the DRM format fourcc.
func vkFormat(fourcc uint32) uint32 {
	if fourcc == fourccABGR16161616F {
		return formatR16G16B16A16Float
	}
	return formatB8G8R8A8Unorm
}

// deviceModifiers returns the modifiers of the device's images of format
// that it draws into, blending, and exports as DMA-BUFs.
func (o *dmabufOutput) deviceModifiers(format uint32) []modifier {
	return physModifiers(&o.r.d.inst, o.r.d.phys, format, o.usage)
}

// physModifiers returns the DRM format modifiers that physical device
// phys supports for drawing into, blending, sampling, and exporting as
// DMA-BUFs with the given usage.
func physModifiers(inst *instanceFuncs, phys uintptr, format, usage uint32) []modifier {
	list := drmFormatModifierPropertiesList{sType: stDrmFormatModifierPropertiesList}
	fp := formatProperties2{sType: stFormatProperties2, next: unsafe.Pointer(&list)}
	call(inst.getPhysicalDeviceFormatProperties2, phys, uintptr(format), uintptr(unsafe.Pointer(&fp)))
	if list.count == 0 {
		return nil
	}
	props := make([]drmFormatModifierProperties, list.count)
	list.properties = unsafe.Pointer(&props[0])
	call(inst.getPhysicalDeviceFormatProperties2, phys, uintptr(format), uintptr(unsafe.Pointer(&fp)))
	props = props[:list.count]
	var mods []modifier
	for _, p := range props {
		// Frames with effects read their backdrops from the target.
		need := uint32(formatFeatureColor | formatFeatureColorBlend | formatFeatureSampledImage)
		if usage&imageUsageTransferSrc != 0 {
			need |= formatFeatureTransferSrc
		}
		if p.features&need != need || p.modifier == modifierInvalid {
			continue
		}
		mi := physicalDeviceImageDrmFormatModifierInfo{sType: stImageDrmFormatModifierInfo, modifier: p.modifier}
		ei := physicalDeviceExternalImageFormatInfo{sType: stPhysicalDeviceExternalImageFormat, next: unsafe.Pointer(&mi), handleType: externalMemoryDmaBuf}
		fi := physicalDeviceImageFormatInfo2{sType: stPhysicalDeviceImageFormatInfo2, next: unsafe.Pointer(&ei), format: format,
			imageType: imageType2D, tiling: imageTilingDrmFormat, use: usage}
		ep := externalImageFormatProperties{sType: stExternalImageFormatProperties}
		ip := imageFormatProperties2{sType: stImageFormatProperties2, next: unsafe.Pointer(&ep)}
		res := call(inst.getPhysicalDeviceImageFormatProperties2, phys, uintptr(unsafe.Pointer(&fi)), uintptr(unsafe.Pointer(&ip)))
		if res != 0 || ep.features&externalMemoryExportable == 0 {
			continue
		}
		mods = append(mods, modifier{mod: p.modifier, planes: p.planeCount, maxW: int(ip.maxExtent.w), maxH: int(ip.maxExtent.h)})
	}
	return mods
}

func (o *dmabufOutput) wide() bool { return len(o.mods[fourccABGR16161616F]) > 0 }

// fourcc returns the DRM format of the frames drawn now.
func (o *dmabufOutput) fourcc() uint32 {
	switch {
	case o.r.wide:
		return fourccABGR16161616F
	case len(o.mods[fourccARGB8888]) > 0:
		return fourccARGB8888
	}
	return fourccXRGB8888
}

func (o *dmabufOutput) frame(s *scene.Scene) error {
	r := o.r
	o.waiting = false
	fourcc := o.fourcc()
	if sh := o.shown; sh != nil && (sh.buf.Width != s.Width || sh.buf.Height != s.Height || sh.buf.Fourcc != fourcc) {
		// A new size or format: new buffers, drawn whole.
		o.drop(func(*dmabufSlot) bool { return true })
		r.forgetFrames()
	}
	damage, known := r.diff.Diff(s)
	if known && len(damage) == 0 && o.shown != nil {
		r.redrew = redrewNothing
		return nil
	}
	sl, err := o.free(s.Width, s.Height, fourcc)
	if err != nil {
		return err
	}
	if sl == nil {
		// Every buffer is held: none to draw into until the toolkit lets
		// one go, whose release asks for a frame to draw this one.
		o.held++
		o.waiting = true
		r.redrew = redrewNothing
		return nil
	}
	// With sync files the frame waits on the GPU for those still reading
	// the buffer, and the buffer carries the frame's fence to the toolkit
	// (syncfile.go).
	sync := r.d.syncFile && !r.noSync
	if sync {
		fd, err := dmabufFences(sl.fd)
		if err != nil {
			r.noSync, sync = true, false // a kernel before 6.0
		} else {
			r.syncIn, r.syncOut = fd, true
		}
	}
	err = r.drawFrame(s, damage, known, sl.im, nil)
	r.syncOut = false
	if r.syncIn >= 0 { // the frame was not submitted
		syscall.Close(r.syncIn)
		r.syncIn = -1
	}
	out := r.syncOutFd
	r.syncOutFd = -1
	if err != nil {
		if out >= 0 {
			syscall.Close(out)
		}
		return err
	}
	if sync && out >= 0 {
		err = setDMABUFFence(sl.fd, out)
		syscall.Close(out)
		if err != nil {
			r.noSync, sync = true, false
		}
	} else {
		sync = false
	}
	if !sync {
		// The toolkit reads the buffer at once: the GPU draws it first.
		if err := r.waitSlot(r.inUse); err != nil {
			return err
		}
	}
	shown := r.damage
	if !r.known {
		shown = nil
	}
	sl.held = true
	o.shown = sl
	if !o.p.PresentDMABUF(sl.buf, shown, func() { o.released(sl) }) {
		return errRefused
	}
	return nil
}

// released runs as the toolkit lets sl go: it closes its file descriptor
// where the renderer destroyed it, and asks for the frame deferred while
// every buffer was held.
func (o *dmabufOutput) released(sl *dmabufSlot) {
	sl.held = false
	if sl.gone {
		syscall.Close(sl.fd)
		sl.fd = -1
		return
	}
	if o.waiting && !o.r.released {
		if f, ok := o.p.(interface{ RequestFrame() }); ok {
			f.RequestFrame()
		}
	}
}

// free returns a slot of the size and format the toolkit holds none of,
// made if none is, or nil where all it may make are held.
func (o *dmabufOutput) free(w, h int, fourcc uint32) (*dmabufSlot, error) {
	for _, sl := range o.slots {
		if !sl.held {
			return sl, nil
		}
	}
	if len(o.slots) == maxSlots {
		return nil, nil
	}
	sl, err := o.newSlot(w, h, fourcc)
	if err != nil {
		return nil, err
	}
	o.slots = append(o.slots, sl)
	return sl, nil
}

// newSlot makes an image of w×h pixels of fourcc, with one of the
// modifiers the toolkit takes, and exports it.
func (o *dmabufOutput) newSlot(w, h int, fourcc uint32) (*dmabufSlot, error) {
	r := o.r
	d := r.d
	var mods []uint64
	planes := map[uint64]uint32{}
	for _, m := range o.mods[fourcc] {
		if w <= m.maxW && h <= m.maxH {
			mods = append(mods, m.mod)
			planes[m.mod] = m.planes
		}
	}
	if len(mods) == 0 {
		return nil, fmt.Errorf("vulkan: no DMA-BUF of %d×%d pixels the toolkit takes", w, h)
	}
	format := vkFormat(fourcc)
	list := imageDrmFormatModifierListCreateInfo{sType: stImageDrmFormatModifierListCreate, count: uint32(len(mods)), modifiers: unsafe.Pointer(&mods[0])}
	ext := externalMemoryImageCreateInfo{sType: stExternalMemoryImageCreateInfo, next: unsafe.Pointer(&list), handleTypes: externalMemoryDmaBuf}
	ci := imageCreateInfo{sType: stImageCreateInfo, next: unsafe.Pointer(&ext), imageType: imageType2D, format: format,
		extent: extent3D{uint32(w), uint32(h), 1}, mipLevels: 1, arrayLayers: 1, samples: sampleCount1, tiling: imageTilingDrmFormat, usage: o.usage}
	im := &vkImage{w: w, h: h, format: format, shared: true}
	if err := check("vkCreateImage", call(d.vk.createImage, d.dev, uintptr(unsafe.Pointer(&ci)), 0, uintptr(unsafe.Pointer(&im.img)))); err != nil {
		return nil, err
	}
	sl := &dmabufSlot{im: im, fd: -1}
	var req memoryRequirements
	call(d.vk.getImageMemoryRequirements, d.dev, im.img, uintptr(unsafe.Pointer(&req)))
	ded := memoryDedicatedAllocateInfo{sType: stMemoryDedicatedAllocateInfo, image: im.img}
	exp := exportMemoryAllocateInfo{sType: stExportMemoryAllocateInfo, next: unsafe.Pointer(&ded), handleTypes: externalMemoryDmaBuf}
	var err error
	if im.al, err = r.mem.alloc(req, memoryDeviceLocal, 0, true, unsafe.Pointer(&exp)); err != nil {
		o.destroy(sl)
		return nil, err
	}
	if err := check("vkBindImageMemory", call(d.vk.bindImageMemory, d.dev, im.img, im.al.mem, 0)); err != nil {
		o.destroy(sl)
		return nil, err
	}
	if err := r.makeView(im); err != nil {
		o.destroy(sl)
		return nil, err
	}
	mp := imageDrmFormatModifierProperties{sType: stImageDrmFormatModifierProperties}
	if err := check("vkGetImageDrmFormatModifierPropertiesEXT", call(d.vk.getImageDrmFormatModifierProperties, d.dev, im.img, uintptr(unsafe.Pointer(&mp)))); err != nil {
		o.destroy(sl)
		return nil, err
	}
	gi := memoryGetFdInfo{sType: stMemoryGetFdInfo, memory: im.al.mem, handleType: externalMemoryDmaBuf}
	var fd int32
	if err := check("vkGetMemoryFdKHR", call(d.vk.getMemoryFd, d.dev, uintptr(unsafe.Pointer(&gi)), uintptr(unsafe.Pointer(&fd)))); err != nil {
		o.destroy(sl)
		return nil, err
	}
	sl.fd = int(fd)
	sl.buf = platform.DMABUF{Fourcc: fourcc, Modifier: mp.modifier, Width: w, Height: h}
	n := max(planes[mp.modifier], 1)
	for i := range n {
		sub := imageSubresource{aspect: aspectMemoryPlane0 << i}
		var l subresourceLayout
		call(d.vk.getImageSubresourceLayout, d.dev, im.img, uintptr(unsafe.Pointer(&sub)), uintptr(unsafe.Pointer(&l)))
		sl.buf.Planes = append(sl.buf.Planes, platform.DMABUFPlane{FD: sl.fd, Offset: uint32(l.offset), Stride: uint32(l.rowPitch)})
	}
	return sl, nil
}

// destroy frees sl's image once the frames in flight are done with it,
// and closes its file descriptor, or has its release close it where the
// toolkit holds it: GTK reads the descriptors of a texture until it lets
// it go.
func (o *dmabufOutput) destroy(sl *dmabufSlot) {
	o.r.drop(sl.im)
	switch {
	case sl.held:
		sl.gone = true
	case sl.fd >= 0:
		syscall.Close(sl.fd)
		sl.fd = -1
	}
}

// drop destroys the slots which, and forgets what was drawn into them.
func (o *dmabufOutput) drop(which func(*dmabufSlot) bool) {
	r := o.r
	kept := o.slots[:0]
	for _, sl := range o.slots {
		if !which(sl) {
			kept = append(kept, sl)
			continue
		}
		o.destroy(sl)
		if o.shown == sl {
			o.shown = nil
		}
	}
	clear(o.slots[len(kept):])
	o.slots = kept
	// A new image may take a freed one's address, which ages know it by.
	r.ages.Reset()
}

// trim frees the slots but the one shown.
func (o *dmabufOutput) trim() { o.drop(func(sl *dmabufSlot) bool { return sl != o.shown }) }

func (o *dmabufOutput) release() { o.drop(func(*dmabufSlot) bool { return true }) }

func (o *dmabufOutput) name() string {
	info := "no DMA-BUF"
	if sl := o.shown; sl != nil {
		info = fmt.Sprintf("DMA-BUFs %s modifier %#x, %d", fourccName(sl.buf.Fourcc), sl.buf.Modifier, len(o.slots))
	}
	if o.held > 0 {
		info += fmt.Sprintf(", %d frames with every DMA-BUF held", o.held)
	}
	return info
}

func fourccName(f uint32) string {
	return string([]byte{byte(f), byte(f >> 8), byte(f >> 16), byte(f >> 24)})
}

// memoryOutput shows a window's frames in memory, where the toolkit
// takes no DMA-BUF the device makes: it draws into an image, and copies
// what changed of it into a buffer the CPU reads.
type memoryOutput struct {
	r      *Renderer
	s      platform.DamageSurface
	target *vkImage
	buf    *hostBuffer
}

func (o *memoryOutput) wide() bool { return false }

func (o *memoryOutput) frame(s *scene.Scene) error {
	r := o.r
	if o.target == nil || o.target.w != s.Width || o.target.h != s.Height {
		o.release()
		r.forgetFrames()
		im, err := r.newImage(s.Width, s.Height, formatB8G8R8A8Unorm, imageUsageColor|imageUsageSampled|imageUsageTransferSrc)
		if err != nil {
			return err
		}
		o.target = im
		if o.buf, err = r.newHostBuffer(uint64(s.Width*s.Height*4), true); err != nil {
			return err
		}
	}
	damage, known := r.diff.Diff(s)
	if known && len(damage) == 0 {
		r.redrew = redrewNothing
		return nil
	}
	whole := []image.Rectangle{image.Rect(0, 0, s.Width, s.Height)}
	err := r.drawFrame(s, damage, known, o.target, func() error {
		rects := r.damage
		if !r.known {
			rects = whole
		}
		o.copyOut(rects)
		return nil
	})
	if err != nil {
		return err
	}
	if err := r.waitSlot(r.inUse); err != nil {
		return err
	}
	shown := r.damage
	if !r.known {
		shown = whole
	}
	pix := unsafe.Slice((*byte)(o.buf.ptr), s.Width*s.Height*4)
	o.s.PresentDamage(pix, s.Width*4, s.Width, s.Height, shown)
	return nil
}

// copyOut records copying the rectangles rects of the target into the
// buffer, where they are in the frame.
func (o *memoryOutput) copyOut(rects []image.Rectangle) {
	r, im := o.r, o.target
	r.barrier(im, layoutTransferSrc)
	bounds := image.Rect(0, 0, im.w, im.h)
	copies := make([]bufferImageCopy, 0, len(rects))
	for _, rc := range rects {
		rc = rc.Intersect(bounds)
		if rc.Empty() {
			continue
		}
		copies = append(copies, bufferImageCopy{offset: uint64((rc.Min.Y*im.w + rc.Min.X) * 4), rowLength: uint32(im.w),
			aspect: aspectColor, layers: 1, imageOffset: offset3D{int32(rc.Min.X), int32(rc.Min.Y), 0},
			imageExtent: extent3D{uint32(rc.Dx()), uint32(rc.Dy()), 1}})
	}
	if len(copies) > 0 {
		call(r.d.vk.cmdCopyImageToBuffer, r.cb, im.img, layoutTransferSrc, o.buf.buf, uintptr(len(copies)), uintptr(unsafe.Pointer(&copies[0])))
	}
	mb := memoryBarrier{sType: stMemoryBarrier, src: accessTransferWrite, dst: accessHostRead}
	call(r.d.vk.cmdPipelineBarrier, r.cb, stageTransfer, stageHost, 0, 1, uintptr(unsafe.Pointer(&mb)), 0, 0, 0, 0)
}

func (o *memoryOutput) trim() {}

func (o *memoryOutput) release() {
	r := o.r
	r.waitAll()
	r.destroyImage(o.target)
	r.freeHostBuffer(o.buf)
	o.target, o.buf = nil, nil
	r.ages.Reset()
}

func (o *memoryOutput) name() string { return "copied into memory" }

// prepared is what Prepare made: the device and its initial pipeline,
// kept for the first renderer.
// Lock order: prepared before devices (devices never locks prepared).
var prepared struct {
	sync.Mutex
	busy, done bool
	err        error
	ready      []func()
}

// slowPipelineWarn is how long Prepare waits before logging that initial
// Vulkan pipeline creation is still running while the window draws on CPU.
var slowPipelineWarn = 5 * time.Second

// warnSlowPipeline logs the slow pipeline warning; tests replace it.
var warnSlowPipeline = func(name string, after time.Duration) {
	log.Printf("mygo: Vulkan pipeline creation on %s is taking longer than %v; drawing on the CPU until it finishes (set MYGO_GPU=0 to disable Vulkan)", name, after)
}

// preparePipelines builds the initial graphics pipeline for d on Prepare's
// background goroutine so a window's first Vulkan frame does not block the
// main thread compiling shaders; tests replace it.
var preparePipelines = (*device).preparePipelines

// buildInitialPipeline compiles the initial fallback pipeline for d; tests
// replace it.
var buildInitialPipeline = func(d *device) error {
	if d.dev == 0 {
		return nil
	}
	_, err := d.generalPipe(fallbackKey(formatB8G8R8A8Unorm, plainGeneral, false, blendOver))
	return err
}

// preparePipelines builds the initial untransformed BGRA8 fallback
// pipeline off the main thread, logging if the driver takes unusually
// long, and saves the pipeline cache once built.
func (d *device) preparePipelines() error {
	delay, warnFn := slowPipelineWarn, warnSlowPipeline
	warn := time.AfterFunc(delay, func() {
		warnFn(d.name, delay)
	})
	defer warn.Stop()
	if err := buildInitialPipeline(d); err != nil {
		return err
	}
	d.saveCache()
	trimHeap()
	return nil
}

// Prepare reports whether the device renderers share and its initial
// pipeline are made, so that a window's renderer made now draws at once.
// Where they are not, it makes them on another goroutine, and ready,
// unless nil, runs there once they are, or failed to be: loading the
// driver, making the device and compiling the first graphics pipeline
// take tens of milliseconds to seconds (or longer on slow drivers), which
// a window's first frame would otherwise wait out on the main thread
// before the window shows. It is called on the main thread, with the
// surface p a renderer would show frames on, if any: the toolkit sets up
// its own Vulkan first, as p's DMABUFFormats has it do, and then the
// process's instance is made, there, before the device is on the other
// goroutine (makeInstance says why).
func Prepare(p platform.DMABUFPresenter, ready func()) bool {
	prepared.Lock()
	defer prepared.Unlock()
	if prepared.done {
		return true
	}
	if prepared.busy {
		if ready != nil {
			prepared.ready = append(prepared.ready, ready)
		}
		return false
	}
	// Check devices only before Prepare has started: once busy, the
	// background goroutine holds devices.Lock for the whole newDevice
	// call, so callers registering ready callbacks must not take it.
	devices.Lock()
	made := devices.current != nil
	devices.Unlock()
	if made {
		return true
	}
	if ready != nil {
		prepared.ready = append(prepared.ready, ready)
	}
	prepared.busy = true
	var (
		backend string
		formats []platform.DMABUFFormat
	)
	if os.Getenv("MYGO_GPU") == "1" || hasGPU() {
		if p != nil {
			formats = p.DMABUFFormats()
		}
		backend = surfaceBackend(p, os.Getenv)
		makeInstance(backend) // its error is the device's, below
	}
	go func() {
		var prepErr error
		if d, err := acquireDeviceFor(false, backend, formats); err == nil {
			if err := preparePipelines(d); err == nil {
				d.keep()
			} else {
				prepErr = err
				d.release()
			}
		}
		prepared.Lock()
		prepared.done, prepared.busy, prepared.err = true, false, prepErr
		ready := prepared.ready
		prepared.ready = nil
		prepared.Unlock()
		for _, f := range ready {
			f()
		}
	}()
	return false
}
