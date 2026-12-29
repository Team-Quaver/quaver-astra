//go:build linux && !android && (amd64 || arm64 || loong64)

// Package vulkan draws scenes with Vulkan, on Linux's GPUs, as package
// metal does on macOS and d3d11 on Windows: every op an instanced quad
// whose coverage the fragment shader computes (shader.glsl), with the
// classes of batches specialized (pipelines.go), opaque cores drawn
// unblended, and frames redrawn where they changed (gpu.Ages). It calls
// Vulkan through purego, without cgo (vk.go), and compiles no shader at
// run time: go generate compiles them ahead of time (gen.go).
//
// A window's frames go to the toolkit as DMA-BUFs (Renderer with a
// platform.DMABUFPresenter, dmabuf.go), which GTK 4 composites or the
// compositor scans out without a copy; where the toolkit takes none the
// device can draw, they are read back and presented in memory. Offscreen
// and Frames draw without a window, for tests and videos.
//
// # Effects
//
// An effect (scene.Effect) draws with its SPIR-V module, Effect.SPIRV:
// compiled ahead of time by its package from EffectSource(SPIRV.Source),
// with gpu.SourceSum of that source in SPIRV.Sum. A module compiled from
// other sources than this package's (an older shader.glsl), or none, does
// not draw on the GPU: Render fails, saying why, and the window draws on
// the CPU, with the effect's twin, until the renderer is made again. A
// shader of package ui/shader gives its module alone (SPIRV.Compiled,
// without Source nor Sum), which ShaderEffectStub's contract makes.
//
// The descriptors every pipeline of the renderer reads:
//
//   - set 0, the scene's: binding 0 its instances (a storage buffer of
//     gpu.Instance), 1 the mask atlas, 2 the color atlas, 3 the backdrop
//     of effects, 4 the stops of gradients (a storage buffer, two vec4s a
//     stop);
//   - set 1, a shader's of package ui/shader (ShaderEffectStub): binding 0
//     the uniform block ShaderUniforms, 1 to 4 the images T0 to T3;
//   - set 2, the batch's: binding 0 its image, 1 the chroma of a frame of
//     video, 2 the clip mask;
//   - push constants: a vec4, the frame's width and height, and 1 in z
//     where the target keeps wide colors.
//
// Images are combined with the renderer's sampler, linear and clamping to
// their edges; their rows go down, as frames' do.
package vulkan

import (
	"errors"
	"fmt"
	"image"
	"os"
	"sync"
	"syscall"
	"time"
	"unsafe"
	"weak"

	"github.com/egoist/mygo/internal/gpu"
	"github.com/egoist/mygo/internal/platform"
	"github.com/egoist/mygo/internal/scene"
)

// ringSize bounds the frames in flight: each slot has its command buffer,
// its fence, its descriptors and its host buffers, which the frame fills
// with what it uploads, so that the CPU records a frame while the GPU
// draws the one before.
const ringSize = 2

// frameSlot is what a frame in flight uses.
type frameSlot struct {
	pool, cb, fence uintptr
	busy            bool
	// wait and signal are the frame's semaphores of sync files
	// (syncfile.go), made the first time it needs them: wait imports the
	// fences of the DMA-BUF it draws into, signal exports its own.
	wait, signal uintptr
	descPools    []uintptr
	descPool     int // the pool sets are allocated from
	host         []*hostBuffer
	// garbage is what frames before this one may read, freed once it is
	// done.
	garbage []*vkImage
	// held are the frames of video in DMA-BUFs the frame reads, which it
	// releases once done (video.go).
	held []scene.DMABUFHolder
	// sets holds the batches' descriptor sets of the frame, by what they
	// bind.
	sets map[[3]uintptr]uintptr
	// modules are shader modules made for the frame, freed once done.
	modules []uintptr
}

// texture is an image's (scene.Image) image, and the chroma of a frame of
// video in NV12, whose luma it is.
type texture struct {
	im, chroma *vkImage
	ver        uint64
	lastFrame  uint64
}

// atlasImage is the image of an atlas, and what of it it holds.
type atlasImage struct {
	im       *vkImage
	gen, ver uint64
}

// bufRange is a range of a buffer.
type bufRange struct {
	buf       uintptr
	off, size uint64
}

// drawState is what drawing scenes into a target keeps from frame to
// frame: a frame's, and each canvas's.
type drawState struct {
	b gpu.Builder
	// pipes holds the pipeline of each batch built, 0 for none.
	pipes []uintptr
	// set is the scene's descriptor set of the frame (set 0).
	set uintptr
}

// canvasTexture is the image a canvas (scene.NewCanvas) is drawn into, and
// what drawing it keeps, for as long as the canvas lives.
type canvasTexture struct {
	im        *vkImage
	ver       uint64
	lastFrame uint64
	drawState
	canvas weak.Pointer[scene.Image]
}

// formatState is what a renderer draws into targets of a format with.
type formatState struct {
	format uint32
	// backdrop are the images of the backdrops of effects.
	backdrop [2]*vkImage
	// effects are the pipelines of the effects drawn, made as first
	// drawn.
	effects map[*scene.Effect]*effectPipe
}

// effectPipe is the module of an effect and its pipelines, made as first
// drawn, one for each variant its batches need (effectVariant), or why it
// has none.
type effectPipe struct {
	module uintptr
	pipes  [numEffectVariants]uintptr
	err    error
}

// Renderer draws scenes with Vulkan. Its methods run on one goroutine at
// a time, a window's on the main thread.
type Renderer struct {
	d   *device
	mem allocator

	slots       [ringSize]frameSlot
	slot, inUse int
	// syncIn, unless -1, is a sync file the next frame submitted waits
	// on; with syncOut, it signals a semaphore whose sync file end puts
	// in syncOutFd, or -1 where it could not. noSync tells that sync
	// files failed: frames wait on the CPU (syncfile.go).
	syncIn, syncOutFd int
	syncOut, noSync   bool
	// recording tells that a frame's command buffer, cb, is being
	// recorded.
	recording bool
	cb        uintptr

	formats [2]formatState
	cur     *formatState
	wide    bool

	mask, color atlasImage
	// atlases are the atlases of the frame being drawn: a canvas's scene
	// may draw from its own (scene.Scene.Own).
	atlases  [2]*scene.Atlas
	empty    *vkImage
	images   map[uint64]*texture
	canvases map[uint64]*canvasTexture
	// videos are the frames of video in DMA-BUFs imported, by their ID,
	// and foreign those of them the frame being recorded acquired from
	// their decoder (video.go).
	videos  map[uint64]*videoImport
	foreign []*vkImage
	// blurred are the images of the images the frame draws blurred, the
	// first used of them, and blurTmp those their passes go through.
	blurred []*vkImage
	used    int
	blurTmp [2]*vkImage
	// buildErr is what went wrong in the builder's callbacks.
	buildErr error

	shaderBytes []byte
	frame       uint64
	swept       uint64
	err         error
	// fallbacks counts the batches of the last frame drawn with the
	// general pipeline as the specialized one was being made.
	fallbacks int

	// diff finds what changed since the last frame drawn, and ages what
	// changed since each target was drawn; redrew is how much of the last
	// frame was drawn, for FrameInfo.
	diff   scene.Differ
	ages   gpu.Ages
	redrew redrawn
	part   gpu.Part
	// damage is what the last frame changed of the one before, unless
	// not known: what a window's output shows anew.
	damage    []image.Rectangle
	known     bool
	pipelines gpu.Pipelines
	// uploadedInstances is how many instances the last main-target
	// drawBuilt uploaded to the GPU host buffer (for tests and benchmarks).
	uploadedInstances int

	// out is where a window's frames go: DMA-BUFs or memory (dmabuf.go).
	out output

	// post runs a function on the main thread (SetPost); the idle timer
	// trims what frames use once none came for trimAfter, or
	// occludedTrimAfter while nothing of the window shows.
	idle     idleState
	released bool
	scratch  scratch
	drawState
}

// scratch holds what calls into Vulkan take by pointer on hot paths, in
// the renderer, so that they allocate nothing.
type scratch struct {
	barrier   imageMemoryBarrier
	copy      bufferImageCopy
	viewport  viewport
	scissor   rect2D
	globals   [4]float32
	sets      [3]uintptr
	pass      gpu.Pass
	color     renderingAttachmentInfo
	rendering renderingInfo
	clears    []clearRect
	clearAtt  clearAttachment
	writes    []writeDescriptorSet
	images    [5]descriptorImageInfo
	buffers   [2]descriptorBufferInfo
	setLayout uintptr
	alloc     descriptorSetAllocateInfo
	begin     commandBufferBeginInfo
	fence     uintptr
	spans     []instSpan
	draws     []batchDraw
}

// instSpan is a contiguous range [lo, hi) of gpu.Builder.Instances to pack
// into the frame's uploaded instance buffer during a partial redraw.
type instSpan struct{ lo, hi int32 }

// batchDraw is the packed (firstInstance, instanceCount) of a batch in the
// uploaded instance buffer during a partial redraw; count == 0 skips it.
type batchDraw struct{ first, count int32 }

// newRenderer makes a renderer on the shared device; with software, one
// drawing on the CPU will do.
func newRenderer(software bool) (*Renderer, error) {
	return newRendererFor(software, "", nil)
}

func newRendererFor(software bool, backend string, formats []platform.DMABUFFormat) (*Renderer, error) {
	d, err := acquireDeviceFor(software, backend, formats)
	if err != nil {
		return nil, err
	}
	r := &Renderer{d: d, images: map[uint64]*texture{}, canvases: map[uint64]*canvasTexture{}, syncIn: -1, syncOutFd: -1}
	r.mem.d = d
	r.formats[0].format = formatB8G8R8A8Unorm
	r.formats[1].format = formatR16G16B16A16Float
	r.cur = &r.formats[0]
	r.b.Classes, r.b.Opaque = true, true
	// The GPU's quads reach a pixel out of their shapes, glyphs half a
	// pixel more, as they draw at whole pixels.
	r.diff.Reach = 2
	for i := range r.slots {
		s := &r.slots[i]
		pci := commandPoolCreateInfo{sType: stCommandPoolCreateInfo, flags: commandPoolTransient, family: d.family}
		if err := check("vkCreateCommandPool", call(d.vk.createCommandPool, d.dev, uintptr(unsafe.Pointer(&pci)), 0, uintptr(unsafe.Pointer(&s.pool)))); err != nil {
			r.Release()
			return nil, err
		}
		ai := commandBufferAllocateInfo{sType: stCommandBufferAllocateInfo, pool: s.pool, count: 1}
		if err := check("vkAllocateCommandBuffers", call(d.vk.allocateCommandBuffers, d.dev, uintptr(unsafe.Pointer(&ai)), uintptr(unsafe.Pointer(&s.cb)))); err != nil {
			r.Release()
			return nil, err
		}
		fci := fenceCreateInfo{sType: stFenceCreateInfo}
		if err := check("vkCreateFence", call(d.vk.createFence, d.dev, uintptr(unsafe.Pointer(&fci)), 0, uintptr(unsafe.Pointer(&s.fence)))); err != nil {
			r.Release()
			return nil, err
		}
	}
	return r, nil
}

// Software reports whether the renderer draws on the CPU, with a device
// such as lavapipe, which only MYGO_GPU=1 takes.
func (r *Renderer) Software() bool { return r.d.software }

// Name returns the name of the device, as "AMD Radeon 780M Graphics (RADV
// PHOENIX)".
func (r *Renderer) Name() string { return r.d.name }

// waitSlot waits for the GPU to finish the frame that last used slot i,
// and frees what it held.
func (r *Renderer) waitSlot(i int) error {
	s := &r.slots[i]
	if s.busy {
		r.scratch.fence = s.fence
		res := call(r.d.vk.waitForFences, r.d.dev, 1, uintptr(unsafe.Pointer(&r.scratch.fence)), 1, ^uintptr(0))
		call(r.d.vk.resetFences, r.d.dev, 1, uintptr(unsafe.Pointer(&r.scratch.fence)))
		s.busy = false
		if err := check("vkWaitForFences", res); err != nil && r.err == nil {
			r.err = err // the device is lost
		}
	}
	for _, im := range s.garbage {
		r.destroyImage(im)
	}
	clear(s.garbage)
	s.garbage = s.garbage[:0]
	for _, h := range s.held {
		h.Release()
	}
	clear(s.held)
	s.held = s.held[:0]
	for _, m := range s.modules {
		call(r.d.vk.destroyShaderModule, r.d.dev, m, 0)
	}
	s.modules = s.modules[:0]
	return r.err
}

// waitAll waits for every frame in flight.
func (r *Renderer) waitAll() {
	for i := range r.slots {
		// The newest first: the queue finishes frames in order.
		r.waitSlot((r.slot + ringSize - 1 - i) % ringSize)
	}
}

// begin starts recording a frame into the next slot's command buffer,
// once the GPU finished the frame that used it before.
func (r *Renderer) begin() error {
	if r.err != nil {
		return r.err
	}
	r.inUse = r.slot
	if err := r.waitSlot(r.inUse); err != nil {
		return err
	}
	s := &r.slots[r.inUse]
	d := r.d
	call(d.vk.resetCommandPool, d.dev, s.pool, 0)
	for _, p := range s.descPools {
		call(d.vk.resetDescriptorPool, d.dev, p, 0)
	}
	s.descPool = 0
	clear(s.sets)
	r.compactHost(s)
	r.scratch.begin = commandBufferBeginInfo{sType: stCommandBufferBeginInfo, flags: commandBufferOneTime}
	if err := check("vkBeginCommandBuffer", call(d.vk.beginCommandBuffer, s.cb, uintptr(unsafe.Pointer(&r.scratch.begin)))); err != nil {
		return err
	}
	r.cb, r.recording = s.cb, true
	r.frame++
	r.used = 0
	r.fallbacks = 0
	if r.empty == nil {
		im, err := r.newImage(1, 1, formatR8G8B8A8Unorm, imageUsageSampled|imageUsageTransferDst)
		if err != nil {
			r.end()
			return err
		}
		if err := r.uploadImage(im, make([]byte, 4), 4, 4, []rectXYWH{{w: 1, h: 1}}); err != nil {
			r.drop(im)
			r.end()
			return err
		}
		r.empty = im
	}
	return nil
}

// compactHost has the slot's host buffers start empty, made one as large
// as they all were when the last frame took several.
func (r *Renderer) compactHost(s *frameSlot) {
	if len(s.host) > 1 {
		var total uint64
		for _, h := range s.host {
			total += h.size
			r.freeHostBuffer(h)
		}
		s.host = s.host[:0]
		if h, err := r.newHostBuffer(total, false); err == nil {
			s.host = append(s.host, h)
		}
	}
	for _, h := range s.host {
		h.used = 0
	}
}

// end ends the frame's command buffer and submits it.
func (r *Renderer) end() error {
	if !r.recording {
		return nil
	}
	r.recording = false
	s := &r.slots[r.inUse]
	d := r.d
	r.slot = (r.inUse + 1) % ringSize
	r.releaseForeign()
	if err := check("vkEndCommandBuffer", call(d.vk.endCommandBuffer, s.cb)); err != nil {
		r.err = err
		return err
	}
	wait, signal := r.frameSemaphores(s)
	if err := d.submit(s.cb, s.fence, wait, signal); err != nil {
		r.err = err
		return err
	}
	s.busy = true
	if signal != 0 {
		fd, err := d.exportSyncFile(signal)
		if err != nil {
			// The semaphore stays signaled: the frame is waited for,
			// and the semaphore made anew, as later frames wait on the CPU.
			r.noSync = true
			r.waitSlot(r.inUse)
			call(d.vk.destroySemaphore, d.dev, signal, 0)
			s.signal = 0
			fd = -1
		}
		r.syncOutFd = fd
	}
	return nil
}

// frameSemaphores returns the semaphores the frame of slot s waits on and
// signals, 0 for none, importing syncIn into the first.
func (r *Renderer) frameSemaphores(s *frameSlot) (wait, signal uintptr) {
	d := r.d
	if fd := r.syncIn; fd >= 0 {
		r.syncIn = -1
		var err error
		if s.wait == 0 {
			s.wait, err = d.newSemaphore()
		}
		if err == nil {
			// s's last frame is done (begin), as importing asks.
			err = d.importSyncFile(s.wait, fd)
		}
		if err == nil {
			wait = s.wait
		} else {
			syscall.Close(fd)
		}
	}
	if r.syncOut {
		if s.signal == 0 {
			var err error
			if s.signal, err = d.newSemaphore(); err != nil {
				s.signal = 0
				r.noSync = true
			}
		}
		signal = s.signal
	}
	return wait, signal
}

// descriptorSet allocates a descriptor set of layout from the slot's
// pools, making another when they are full.
func (r *Renderer) descriptorSet(layout uintptr) (uintptr, error) {
	s := &r.slots[r.inUse]
	d := r.d
	r.scratch.setLayout = layout
	for {
		if s.descPool == len(s.descPools) {
			sizes := [3]descriptorPoolSize{{descriptorCombinedImageSampler, 1024}, {descriptorStorageBuffer, 256}, {descriptorUniformBuffer, 128}}
			ci := descriptorPoolCreateInfo{sType: stDescriptorPoolCreateInfo, maxSets: 256, sizeCount: 3, sizes: unsafe.Pointer(&sizes[0])}
			var p uintptr
			if err := check("vkCreateDescriptorPool", call(d.vk.createDescriptorPool, d.dev, uintptr(unsafe.Pointer(&ci)), 0, uintptr(unsafe.Pointer(&p)))); err != nil {
				return 0, err
			}
			s.descPools = append(s.descPools, p)
		}
		r.scratch.alloc = descriptorSetAllocateInfo{sType: stDescriptorSetAllocateInfo, pool: s.descPools[s.descPool], count: 1, layouts: unsafe.Pointer(&r.scratch.setLayout)}
		var set uintptr
		res := int32(call(d.vk.allocateDescriptorSets, d.dev, uintptr(unsafe.Pointer(&r.scratch.alloc)), uintptr(unsafe.Pointer(&set))))
		if res == vkSuccess {
			return set, nil
		}
		if res != vkErrorOutOfPool && res != vkErrorFragmented && res != -2 {
			return 0, check("vkAllocateDescriptorSets", uintptr(uint32(res)))
		}
		s.descPool++
	}
}

// imageInfo returns the descriptor of view (r.empty's for none), sampled
// with the device's sampler.
func (r *Renderer) imageInfo(view uintptr) descriptorImageInfo {
	if view == 0 {
		view = r.empty.view
	}
	return descriptorImageInfo{sampler: r.d.sampler, view: view, layout: layoutShaderRead}
}

// writeImages writes views into the bindings first... of set.
func (r *Renderer) writeSet(set uintptr, images []uintptr, firstImage uint32, buffers []bufRange, bufferBindings []uint32, bufferType uint32) {
	w := r.scratch.writes[:0]
	for i, v := range images {
		r.scratch.images[i] = r.imageInfo(v)
		w = append(w, writeDescriptorSet{sType: stWriteDescriptorSet, set: set, binding: firstImage + uint32(i), count: 1,
			descriptorType: descriptorCombinedImageSampler, image: unsafe.Pointer(&r.scratch.images[i])})
	}
	for i, b := range buffers {
		r.scratch.buffers[i] = descriptorBufferInfo{buffer: b.buf, offset: b.off, rangE: b.size}
		w = append(w, writeDescriptorSet{sType: stWriteDescriptorSet, set: set, binding: bufferBindings[i], count: 1,
			descriptorType: bufferType, buffer: unsafe.Pointer(&r.scratch.buffers[i])})
	}
	if len(w) > 0 {
		call(r.d.vk.updateDescriptorSets, r.d.dev, uintptr(len(w)), uintptr(unsafe.Pointer(&w[0])), 0, 0)
	}
	r.scratch.writes = w[:0]
}

// syncAtlas uploads what changed in an atlas since its image had it.
func (r *Renderer) syncAtlas(t *atlasImage, a *scene.Atlas, format uint32) error {
	if a == nil {
		return nil
	}
	if t.im == nil || t.gen != a.Generation() || t.im.w != a.W || t.im.h != a.H {
		r.drop(t.im)
		t.im = nil
		im, err := r.newImage(a.W, a.H, format, imageUsageSampled|imageUsageTransferDst)
		if err != nil {
			return err
		}
		if err := r.uploadImage(im, a.Pix, a.W*a.BPP, a.BPP, []rectXYWH{{w: a.W, h: a.H}}); err != nil {
			r.drop(im)
			return err
		}
		t.im, t.gen, t.ver = im, a.Generation(), a.Version()
		return nil
	}
	rects, full := a.Changes(t.gen, t.ver)
	if full {
		rects = []image.Rectangle{image.Rect(0, 0, a.W, a.H)}
	}
	if len(rects) == 0 {
		t.ver = a.Version()
		return nil
	}
	up := make([]rectXYWH, 0, len(rects))
	for _, rc := range rects {
		rc = rc.Intersect(image.Rect(0, 0, a.W, a.H))
		if !rc.Empty() {
			up = append(up, rectXYWH{rc.Min.X, rc.Min.Y, rc.Dx(), rc.Dy(), rc.Min.X, rc.Min.Y})
		}
	}
	if err := r.uploadImage(t.im, a.Pix, a.W*a.BPP, a.BPP, up); err != nil {
		return err // the next frame uploads them
	}
	t.ver = a.Version()
	return nil
}

// imageTexture returns the view of an image's image, uploading it when
// new or changed, or 0.
func (r *Renderer) imageTexture(img *scene.Image) uintptr {
	if img.W <= 0 || img.H <= 0 {
		return 0
	}
	if img.Scene != nil {
		// A canvas, drawn before the scene showing it.
		if c := r.canvases[img.ID()]; c != nil && c.im != nil {
			return c.im.view
		}
		return 0
	}
	if s := img.Surface; s != nil && s.Format == scene.SurfaceNV12 && (s.Planes[1].Pix != nil || s.DMABUF != nil) {
		if img.W > r.d.maxImage || img.H > r.d.maxImage {
			return 0 // a frame of video larger than images can be
		}
		if s.DMABUF == nil {
			return r.planesTexture(img, s)
		}
		if importVideo != nil {
			if view := importVideo(r, img, s); view != 0 {
				return view
			}
		}
		// It could not be imported: its pixels, as an image's.
	}
	// An image larger than images can be goes to a smaller one.
	w, h := gpu.TextureSize(img.W, img.H, r.d.maxImage)
	t := r.images[img.ID()]
	if t != nil && (t.chroma != nil || t.im.w != w || t.im.h != h) {
		// It showed a frame of video in planes, and no longer does, or
		// its size changed.
		r.drop(t.im)
		r.drop(t.chroma)
		delete(r.images, img.ID())
		t = nil
	}
	if t == nil || t.ver != img.Version() {
		pix := gpu.TexturePixels(img, w, h)
		if pix == nil {
			if t != nil {
				t.lastFrame = r.frame
				return t.im.view
			}
			return 0
		}
		if t == nil {
			im, err := r.newImage(w, h, formatR8G8B8A8Unorm, imageUsageSampled|imageUsageTransferDst)
			if err != nil {
				r.buildErr = err
				return 0
			}
			t = &texture{im: im}
			r.images[img.ID()] = t
		}
		if err := r.uploadImage(t.im, pix, w*4, 4, []rectXYWH{{w: w, h: h}}); err != nil {
			r.buildErr = err
			return 0
		}
		t.ver = img.Version()
		img.Uploaded()
	}
	t.lastFrame = r.frame
	return t.im.view
}

// planesTexture uploads the planes of a frame of video in NV12, the luma
// into the image whose view it returns and the chroma into the one
// chromaTexture returns, which the shader converts as it samples them.
func (r *Renderer) planesTexture(img *scene.Image, s *scene.Surface) uintptr {
	cw, ch := (img.W+1)/2, (img.H+1)/2
	t := r.images[img.ID()]
	if t != nil && (t.chroma == nil || t.im.w != img.W || t.im.h != img.H) {
		r.drop(t.im)
		r.drop(t.chroma)
		delete(r.images, img.ID())
		t = nil
	}
	if t == nil {
		luma, err := r.newImage(img.W, img.H, formatR8Unorm, imageUsageSampled|imageUsageTransferDst)
		if err != nil {
			r.buildErr = err
			return 0
		}
		chroma, err := r.newImage(cw, ch, formatR8G8Unorm, imageUsageSampled|imageUsageTransferDst)
		if err != nil {
			r.destroyImage(luma)
			r.buildErr = err
			return 0
		}
		t = &texture{im: luma, chroma: chroma, ver: img.Version() - 1}
		r.images[img.ID()] = t
	}
	if t.ver != img.Version() {
		if err := r.uploadImage(t.im, s.Planes[0].Pix, s.Planes[0].Stride, 1, []rectXYWH{{w: img.W, h: img.H}}); err != nil {
			r.buildErr = err
			return 0
		}
		if err := r.uploadImage(t.chroma, s.Planes[1].Pix, s.Planes[1].Stride, 2, []rectXYWH{{w: cw, h: ch}}); err != nil {
			r.buildErr = err
			return 0
		}
		t.ver = img.Version()
	}
	t.lastFrame = r.frame
	return t.im.view
}

// chromaTexture returns the view of the chroma of a frame of video in
// NV12, after imageTexture returned that of its luma, or 0.
func (r *Renderer) chromaTexture(img *scene.Image) uintptr {
	if s := img.Surface; s != nil && s.DMABUF != nil {
		return r.dmabufChroma(s.DMABUF)
	}
	if t := r.images[img.ID()]; t != nil && t.chroma != nil {
		return t.chroma.view
	}
	return 0
}

// prepare builds the frame s, after drawing its canvases and uploading
// what changed in its atlases, and returns the scene built.
func (r *Renderer) prepare(s *scene.Scene) (*scene.Scene, error) {
	if err := r.syncAtlas(&r.mask, s.MaskAtlas, formatR8Unorm); err != nil {
		return nil, err
	}
	if err := r.syncAtlas(&r.color, s.ColorAtlas, formatR8G8B8A8Unorm); err != nil {
		return nil, err
	}
	r.atlases = [2]*scene.Atlas{s.MaskAtlas, s.ColorAtlas}
	var err error
	// Canvases first, into images of their own, which the frame samples.
	s.EachCanvas(func(c *scene.Image) {
		if err == nil {
			err = r.drawCanvas(c)
		}
	})
	if err != nil {
		return nil, err
	}
	r.b.Wide = r.cur.format == formatR16G16B16A16Float
	// The frames' builder replays what did not change since the last
	// frame, as the Differ finds it (gpu.Builder.Differ).
	r.b.Differ = &r.diff
	return r.build(s, &r.drawState)
}

// drawCanvas draws a canvas into its image, unless it holds its version
// already.
func (r *Renderer) drawCanvas(c *scene.Image) error {
	if c.W > r.d.maxImage || c.H > r.d.maxImage {
		return nil // larger than images can be: it shows nothing
	}
	t := r.canvases[c.ID()]
	if t == nil {
		t = &canvasTexture{canvas: weak.Make(c)}
		r.canvases[c.ID()] = t
	}
	t.lastFrame = r.frame
	if t.im != nil && t.im.w == c.W && t.im.h == c.H && t.ver == c.Version() {
		return nil
	}
	if t.im == nil || t.im.w != c.W || t.im.h != c.H {
		r.drop(t.im)
		im, err := r.newImage(c.W, c.H, formatB8G8R8A8Unorm, imageUsageColor|imageUsageSampled|imageUsageTransferSrc)
		if err != nil {
			t.im = nil
			return err
		}
		t.im = im
	}
	// In BGRA8, in sRGB, whatever the frame's format.
	saved, frame := r.cur, [2]atlasImage{r.mask, r.color}
	r.cur = &r.formats[0]
	defer func() {
		r.cur = saved
		for i, a := range [2]*atlasImage{&r.mask, &r.color} {
			if a.im != frame[i].im {
				r.drop(a.im)
			}
			*a = frame[i]
		}
	}()
	cs := c.Scene
	cs.Width, cs.Height = c.W, c.H
	// A canvas that keeps its glyphs (scene.Scene.Own) draws them from
	// atlases of its own, in images made for this drawing.
	if a := cs.MaskAtlas; a != nil && a != r.atlases[0] {
		r.mask = atlasImage{}
		if err := r.syncAtlas(&r.mask, a, formatR8Unorm); err != nil {
			return err
		}
	}
	if a := cs.ColorAtlas; a != nil && a != r.atlases[1] {
		r.color = atlasImage{}
		if err := r.syncAtlas(&r.color, a, formatR8G8B8A8Unorm); err != nil {
			return err
		}
	}
	t.b.Wide = false
	t.b.Opaque, t.b.Classes = r.b.Opaque, r.b.Classes
	t.b.NoCull, t.b.NoShadowSplit, t.b.NoRingSplit, t.b.NoCornerSplit = r.b.NoCull, r.b.NoShadowSplit, r.b.NoRingSplit, r.b.NoCornerSplit
	t.b.NoClasses, t.b.GeneralClasses = r.b.NoClasses, r.b.GeneralClasses
	t.b.GeneralFill, t.b.NoClipSkip = r.b.GeneralFill, r.b.NoClipSkip
	built, err := r.build(cs, &t.drawState)
	if err != nil {
		return err
	}
	if err := r.drawBuilt(built, t.im, &t.drawState, nil); err != nil {
		return err
	}
	r.barrier(t.im, layoutShaderRead)
	t.ver = c.Version()
	return nil
}

// build builds the instances of s with d's builder, in the format r.cur
// is, readies the images they read (backdrops included), and finds the
// pipeline of each batch, returning the scene built. Instances and stops
// are uploaded in drawBuilt once the partial-redraw area is known.
func (r *Renderer) build(s *scene.Scene, d *drawState) (*scene.Scene, error) {
	d.b.ClipSkip = true
	d.b.SplitCorners()
	d.b.BlurredImage = r.blurImage
	d.b.Chroma = r.chromaTexture
	r.buildErr = nil
	s = d.b.Build(s, r.imageTexture)
	d.b.BlurredImage, d.b.Chroma = nil, nil
	if r.buildErr != nil {
		return nil, r.buildErr
	}
	if err := r.fitBackdrop(&d.b); err != nil {
		return nil, err
	}
	var err error
	d.pipes = d.pipes[:0]
	for _, b := range d.b.Batches {
		var pipe uintptr
		if b.Count > 0 && !frameScissor(b.Scissor, s).Empty() {
			if pipe, err = r.batchPipe(b, d.b.Instances); err != nil {
				return nil, err
			}
		}
		d.pipes = append(d.pipes, pipe)
	}
	return s, nil
}

// partialInstFilterThreshold is the minimum instance count of a single op
// (e.g. a multi-line OpGlyphs run) above which individual instances are
// tested against the partial damage rectangles after the op's bounds match.
const partialInstFilterThreshold = 16

func appendSpan(spans []instSpan, lo, hi int32) []instSpan {
	if lo >= hi {
		return spans
	}
	if n := len(spans); n > 0 && spans[n-1].hi == lo {
		spans[n-1].hi = hi
		return spans
	}
	return append(spans, instSpan{lo, hi})
}

// meetsRect reports whether r overlaps one of areas.
func meetsRect(r image.Rectangle, areas []gpu.Scissor) bool {
	if r.Empty() {
		return false
	}
	for _, a := range areas {
		if r.Min.X < int(a.Right) && r.Max.X > int(a.Left) && r.Min.Y < int(a.Bottom) && r.Max.Y > int(a.Top) {
			return true
		}
	}
	return false
}

// instMeets conservatively reports whether in may draw within any rectangle
// of areas. Transformed instances are always kept (their op's bounds already
// tested them).
func instMeets(in *gpu.Instance, areas []gpu.Scissor) bool {
	if in.Transform0[3] > 0.5 {
		return true
	}
	pad := float32(2)
	if k := in.Params[0]; k >= 0.5 && k < 1.5 {
		pad = 3*in.Params[2] + 2
	}
	x0 := in.Rect[0] - pad
	y0 := in.Rect[1] - pad
	x1 := in.Rect[0] + in.Rect[2] + pad
	y1 := in.Rect[1] + in.Rect[3] + pad
	for _, a := range areas {
		if x1 > float32(a.Left) && x0 < float32(a.Right) && y1 > float32(a.Top) && y0 < float32(a.Bottom) {
			return true
		}
	}
	return false
}

// planPartialInstances collects the spans of d.b.Instances that may draw
// into areas, storing coalesced spans in r.scratch.spans and each batch's
// packed (first, count) in r.scratch.draws. It returns the total packed
// instance count.
func (r *Renderer) planPartialInstances(s *scene.Scene, d *drawState, areas []gpu.Scissor) int32 {
	batches := d.b.Batches
	if cap(r.scratch.draws) < len(batches) {
		r.scratch.draws = make([]batchDraw, len(batches))
	}
	draws := r.scratch.draws[:len(batches)]
	r.scratch.draws = draws
	spans := r.scratch.spans[:0]

	var opBounds []image.Rectangle
	if d == &r.drawState {
		opBounds = r.diff.Bounds()
	}
	opStart := d.b.OpStart
	nOps := len(opStart) - 1
	useOps := nOps > 0 && len(opBounds) == nOps
	insts := d.b.Instances

	var total int32
	op := 0
	for i, b := range batches {
		sc := d.b.Within(i, frameScissor(b.Scissor, s))
		if b.Count == 0 || sc.Empty() || d.pipes[i] == 0 || !meets(sc, areas) {
			draws[i] = batchDraw{}
			continue
		}
		first := total
		lo, hi := int32(b.Start), int32(b.Start+b.Count)
		if !useOps || b.Effect != nil || b.Count <= 1 {
			spans = appendSpan(spans, lo, hi)
			total += hi - lo
			draws[i] = batchDraw{first: first, count: hi - lo}
			continue
		}
		if op > 0 && opStart[op] > lo {
			op = 0
		}
		for op < nOps && opStart[op+1] <= lo {
			op++
		}
		for k := op; k < nOps && opStart[k] < hi; k++ {
			oLo, oHi := opStart[k], opStart[k+1]
			if oLo >= oHi {
				continue
			}
			if oLo < lo {
				oLo = lo
			}
			if oHi > hi {
				oHi = hi
			}
			if !meetsRect(opBounds[k], areas) {
				continue
			}
			if oHi-oLo <= partialInstFilterThreshold {
				spans = appendSpan(spans, oLo, oHi)
				total += oHi - oLo
				continue
			}
			runLo := int32(-1)
			for j := oLo; j < oHi; j++ {
				if instMeets(&insts[j], areas) {
					if runLo < 0 {
						runLo = j
					}
				} else if runLo >= 0 {
					spans = appendSpan(spans, runLo, j)
					total += j - runLo
					runLo = -1
				}
			}
			if runLo >= 0 {
				spans = appendSpan(spans, runLo, oHi)
				total += oHi - runLo
			}
		}
		draws[i] = batchDraw{first: first, count: total - first}
	}
	r.scratch.spans = spans
	return total
}

// uploadScene uploads the instances and gradient stops of d into the frame
// slot's host buffers and updates d.set (set 0). When part is non-nil, only
// instances that may draw into part.Rects are packed and uploaded, and each
// batch's packed range is placed in r.scratch.draws.
func (r *Renderer) uploadScene(s *scene.Scene, d *drawState, part *gpu.Part) error {
	var inst bufRange
	var err error
	if part == nil {
		n := len(d.b.Instances)
		inst, err = r.uploadSlice(unsafe.Pointer(unsafe.SliceData(d.b.Instances)), n*gpu.InstanceSize)
		if d == &r.drawState {
			r.uploadedInstances = n
		}
	} else {
		total := r.planPartialInstances(s, d, part.Rects)
		if d == &r.drawState {
			r.uploadedInstances = int(total)
		}
		if total == 0 {
			inst, err = r.uploadSlice(nil, 0)
		} else {
			nbytes := int(total) * gpu.InstanceSize
			var buf uintptr
			var off uint64
			var dstBytes []byte
			buf, off, dstBytes, err = r.upload(nbytes)
			if err == nil {
				dst := unsafe.Slice((*gpu.Instance)(unsafe.Pointer(unsafe.SliceData(dstBytes))), int(total))
				at := 0
				for _, sp := range r.scratch.spans {
					at += copy(dst[at:], d.b.Instances[sp.lo:sp.hi])
				}
				inst = bufRange{buf, off, uint64(nbytes)}
			}
		}
	}
	if err != nil {
		return err
	}
	stops, err := r.uploadSlice(unsafe.Pointer(unsafe.SliceData(d.b.Stops)), len(d.b.Stops)*4)
	if err != nil {
		return err
	}
	if d.set, err = r.descriptorSet(r.d.setLayouts[0]); err != nil {
		return err
	}
	var backdrop uintptr
	if len(d.b.Backdrops) > 0 {
		backdrop = r.cur.backdrop[0].view
	}
	var mask, color uintptr
	if r.mask.im != nil {
		mask = r.mask.im.view
	}
	if r.color.im != nil {
		color = r.color.im.view
	}
	r.writeSet(d.set, []uintptr{mask, color, backdrop}, 1, []bufRange{inst, stops}, []uint32{0, 4}, descriptorStorageBuffer)
	return nil
}

// uploadSlice copies n bytes at p into the frame slot's host buffers,
// returning where: 16 bytes of zeros for none.
func (r *Renderer) uploadSlice(p unsafe.Pointer, n int) (bufRange, error) {
	buf, off, b, err := r.upload(max(n, 16))
	if err != nil {
		return bufRange{}, err
	}
	if n > 0 {
		copy(b, unsafe.Slice((*byte)(p), n))
	} else {
		clear(b)
	}
	return bufRange{buf, off, uint64(max(n, 16))}, nil
}

// frameScissor returns sc within the frame of s: Vulkan takes no scissor
// rectangle starting before the target.
func frameScissor(sc gpu.Scissor, s *scene.Scene) gpu.Scissor {
	sc.Left, sc.Top = max(sc.Left, 0), max(sc.Top, 0)
	sc.Right, sc.Bottom = min(sc.Right, int32(s.Width)), min(sc.Bottom, int32(s.Height))
	return sc
}

// batchPipe returns the pipeline batch b, of the instances inst, draws
// with, or 0 for none.
func (r *Renderer) batchPipe(b gpu.Batch, inst []gpu.Instance) (uintptr, error) {
	if b.Effect != nil {
		return r.effectPipeline(b.Effect, effectVariantOf(inst[b.Start:b.Start+b.Count]))
	}
	mode := blendOver
	switch {
	case b.Hole:
		mode = blendHole
	case b.Opaque:
		mode = blendNone
	}
	p, fallback, err := r.d.pipeFor(r.cur.format, b.Classes(), b.Continuous, mode)
	if fallback {
		r.fallbacks++
	}
	return p, err
}

// errEffect is the error of a frame drawing an effect the renderer has
// no module for.
type errEffect struct{ err error }

func (e *errEffect) Error() string { return e.err.Error() }
func (e *errEffect) Unwrap() error { return e.err }

// effectPipeline returns the pipeline of e specialized as v says in the
// frame's format, from its SPIR-V module, made the first time. An effect
// without a module of this renderer's sources fails the frame (see the
// package's comment): the window then draws on the CPU, with the effect's
// twin.
func (r *Renderer) effectPipeline(e *scene.Effect, v effectVariant) (uintptr, error) {
	f := r.cur
	p := f.effects[e]
	if p == nil {
		p = &effectPipe{}
		if f.effects == nil {
			f.effects = map[*scene.Effect]*effectPipe{}
		}
		f.effects[e] = p
		code := e.SPIRV.Compiled
		switch {
		case len(code) == 0 || len(code)%4 != 0:
			p.err = fmt.Errorf("vulkan: the effect %s has no SPIR-V module", e.Name)
		case e.Shader == nil && e.SPIRV.Sum != gpu.SourceSum(EffectSource(e.SPIRV.Source)):
			p.err = fmt.Errorf("vulkan: the effect %s was compiled from other sources than the renderer's (go generate its package)", e.Name)
		}
		if p.err == nil {
			p.module, p.err = r.d.shaderModule(words(code))
		}
		if p.err != nil {
			p.err = &errEffect{p.err}
		}
	}
	if p.err != nil || p.pipes[v] != 0 {
		return p.pipes[v], p.err
	}
	pipe, err := r.d.newEffectPipeline(p.module, f.format, v)
	if err != nil {
		p.err = &errEffect{err}
		return 0, p.err
	}
	p.pipes[v] = pipe
	return pipe, nil
}

// redrawn is how much of a frame was drawn.
type redrawn int8

const (
	redrewWhole redrawn = iota
	redrewPart
	redrewNothing
)

// noPartial draws every frame whole, for measurements that compare.
var noPartial = os.Getenv("MYGO_PARTIAL") == "0"

// beginRendering begins rendering into target, cleared to the color s
// starts with, or keeping what it holds (load), with the frame's state.
func (r *Renderer) beginRendering(target *vkImage, load bool, s *scene.Scene, d *drawState) {
	c := s.Clear.Premul(1)
	r.scratch.color = renderingAttachmentInfo{sType: stRenderingAttachmentInfo, view: target.view, layout: layoutColor,
		loadOp: loadOpClear, storeOp: storeOpStore, clear: [4]float32{c[0], c[1], c[2], c[3]}}
	if load {
		r.scratch.color.loadOp = loadOpLoad
	}
	r.scratch.rendering = renderingInfo{sType: stRenderingInfo, area: rect2D{w: uint32(target.w), h: uint32(target.h)}, layerCount: 1,
		colorCount: 1, colors: unsafe.Pointer(&r.scratch.color)}
	vk := &r.d.vk
	call(vk.cmdBeginRendering, r.cb, uintptr(unsafe.Pointer(&r.scratch.rendering)))
	r.scratch.viewport = viewport{w: float32(target.w), h: float32(target.h), maxDepth: 1}
	call(vk.cmdSetViewport, r.cb, 0, 1, uintptr(unsafe.Pointer(&r.scratch.viewport)))
	// The frame's size, and whether its target keeps wide colors.
	r.scratch.globals = [4]float32{float32(s.Width), float32(s.Height), 0, 0}
	if d.b.Wide {
		r.scratch.globals[2] = 1
	}
	call(vk.cmdPushConstants, r.cb, r.d.layout, shaderStageVertex|shaderStageFragment, 0, 16, uintptr(unsafe.Pointer(&r.scratch.globals)))
	r.scratch.sets[0] = d.set
	call(vk.cmdBindDescriptorSets, r.cb, pipelineBindGraphics, r.d.layout, 0, 1, uintptr(unsafe.Pointer(&r.scratch.sets[0])), 0, 0)
}

func (r *Renderer) setScissor(sc gpu.Scissor) {
	r.scratch.scissor = rect2D{x: sc.Left, y: sc.Top, w: uint32(sc.Right - sc.Left), h: uint32(sc.Bottom - sc.Top)}
	call(r.d.vk.cmdSetScissor, r.cb, 0, 1, uintptr(unsafe.Pointer(&r.scratch.scissor)))
}

// passState is what the batches drawn last bound.
type passState struct {
	pipe, set, shader uintptr
	scissor           gpu.Scissor
}

// noScissor is no scissor rectangle set.
var noScissor = gpu.Scissor{Left: -1}

// drawBuilt records drawing s, built with d (build), into target, whole
// or, unless part is nil, in its rectangles: what target holds elsewhere
// is kept.
func (r *Renderer) drawBuilt(s *scene.Scene, target *vkImage, d *drawState, part *gpu.Part) error {
	if part != nil && len(part.Rects) == 0 {
		if d == &r.drawState {
			r.uploadedInstances = 0
		}
		return nil
	}
	if err := r.uploadScene(s, d, part); err != nil {
		return err
	}
	vk := &r.d.vk
	r.barrier(target, layoutColor)
	r.beginRendering(target, part != nil, s, d)
	whole := [1]gpu.Scissor{{Right: int32(s.Width), Bottom: int32(s.Height)}}
	areas := whole[:]
	if part != nil {
		areas = part.Rects
		r.clearAreas(s, areas)
	}
	st := passState{scissor: noScissor}
	for i, b := range d.b.Batches {
		sc := frameScissor(b.Scissor, s)
		want := d.pipes[i]
		first, count := b.Start, b.Count
		if part != nil {
			dr := r.scratch.draws[i]
			if dr.count == 0 {
				continue
			}
			first, count = int(dr.first), int(dr.count)
			// Where its instances draw (gpu.Builder.BoundBatches).
			sc = d.b.Within(i, sc)
		} else if count == 0 || sc.Empty() || want == 0 {
			continue
		}
		if b.Backdrop != 0 {
			// The effect shows what is drawn so far.
			call(vk.cmdEndRendering, r.cb)
			if err := r.readBackdrop(target, d.b.Backdrops[b.Backdrop-1]); err != nil {
				return err
			}
			r.barrier(target, layoutColor)
			r.beginRendering(target, true, s, d)
			st = passState{scissor: noScissor}
		}
		if want != st.pipe {
			st.pipe = want
			call(vk.cmdBindPipeline, r.cb, pipelineBindGraphics, want)
		}
		set, err := r.batchSet(b)
		if err != nil {
			call(vk.cmdEndRendering, r.cb)
			return err
		}
		if set != st.set {
			st.set = set
			r.scratch.sets[2] = set
			call(vk.cmdBindDescriptorSets, r.cb, pipelineBindGraphics, r.d.layout, 2, 1, uintptr(unsafe.Pointer(&r.scratch.sets[2])), 0, 0)
		}
		if b.Shader != nil {
			set, err := r.shaderSet(b)
			if err != nil {
				call(vk.cmdEndRendering, r.cb)
				return err
			}
			r.scratch.sets[1] = set
			call(vk.cmdBindDescriptorSets, r.cb, pipelineBindGraphics, r.d.layout, 1, 1, uintptr(unsafe.Pointer(&r.scratch.sets[1])), 0, 0)
		}
		// Drawn once in each rectangle of the part it meets, which are
		// apart from each other.
		for _, a := range areas {
			in := sc.Intersect(a)
			if in.Empty() {
				continue
			}
			if in != st.scissor {
				st.scissor = in
				r.setScissor(in)
			}
			call(vk.cmdDraw, r.cb, 4, uintptr(count), 0, uintptr(first))
		}
	}
	call(vk.cmdEndRendering, r.cb)
	return nil
}

// clearAreas clears the rectangles of a frame drawn in part to the color
// it starts with, as a frame drawn whole clears its target.
func (r *Renderer) clearAreas(s *scene.Scene, areas []gpu.Scissor) {
	if len(areas) == 0 {
		return
	}
	c := s.Clear.Premul(1)
	r.scratch.clearAtt = clearAttachment{aspect: aspectColor, color: [4]float32{c[0], c[1], c[2], c[3]}}
	rects := r.scratch.clears[:0]
	for _, a := range areas {
		rects = append(rects, clearRect{rect: rect2D{x: a.Left, y: a.Top, w: uint32(a.Right - a.Left), h: uint32(a.Bottom - a.Top)}, layers: 1})
	}
	call(r.d.vk.cmdClearAttachments, r.cb, 1, uintptr(unsafe.Pointer(&r.scratch.clearAtt)), uintptr(len(rects)), uintptr(unsafe.Pointer(&rects[0])))
	r.scratch.clears = rects[:0]
}

// meets reports whether sc meets one of areas.
func meets(sc gpu.Scissor, areas []gpu.Scissor) bool {
	for _, a := range areas {
		if !sc.Intersect(a).Empty() {
			return true
		}
	}
	return false
}

// batchSet returns the descriptor set of what batch b reads: its image,
// the chroma of a frame of video, and its clip mask, made once a frame.
func (r *Renderer) batchSet(b gpu.Batch) (uintptr, error) {
	key := [3]uintptr{b.Image, b.Chroma, b.ClipMask}
	s := &r.slots[r.inUse]
	if set := s.sets[key]; set != 0 {
		return set, nil
	}
	set, err := r.descriptorSet(r.d.setLayouts[2])
	if err != nil {
		return 0, err
	}
	r.writeSet(set, key[:], 0, nil, nil, 0)
	if s.sets == nil {
		s.sets = map[[3]uintptr]uintptr{}
	}
	s.sets[key] = set
	return set, nil
}

// shaderSet returns a descriptor set of what the shader of batch b reads:
// its uniforms, laid out as its effect says, and its images.
func (r *Renderer) shaderSet(b gpu.Batch) (uintptr, error) {
	r.shaderBytes = b.Effect.Shader.Pack(r.shaderBytes, b.Uniforms)
	uniforms, err := r.uploadSlice(unsafe.Pointer(unsafe.SliceData(r.shaderBytes)), len(r.shaderBytes))
	if err != nil {
		return 0, err
	}
	set, err := r.descriptorSet(r.d.setLayouts[1])
	if err != nil {
		return 0, err
	}
	var views [4]uintptr
	for i, t := range b.Textures {
		if i == gpu.BackdropImage && b.Backdrop != 0 {
			// A shader reading its backdrop reads it as this image.
			t = r.cur.backdrop[0].view
		}
		views[i] = t
	}
	r.writeSet(set, views[:], 1, []bufRange{uniforms}, []uint32{0}, descriptorUniformBuffer)
	return set, nil
}

// fitBackdrop makes the images of backdrops as large as the scene built
// needs, ready to be sampled.
func (r *Renderer) fitBackdrop(b *gpu.Builder) error {
	f := r.cur
	w, h := b.BackdropSize()
	if w == 0 {
		return nil
	}
	if f.backdrop[0] == nil || f.backdrop[0].w < w || f.backdrop[0].h < h {
		// Somewhat larger, so that a pane growing does not make them
		// again every frame.
		if f.backdrop[0] != nil {
			w, h = max(w+w/4, f.backdrop[0].w), max(h+h/4, f.backdrop[0].h)
		}
		for i := range f.backdrop {
			r.drop(f.backdrop[i])
			im, err := r.newImage(w, h, f.format, imageUsageColor|imageUsageSampled)
			if err != nil {
				// None, for the next frame to make them all again: the
				// passes take them together.
				for j := range f.backdrop {
					if j != i {
						r.drop(f.backdrop[j])
					}
					f.backdrop[j] = nil
				}
				return err
			}
			f.backdrop[i] = im
		}
	}
	r.barrier(f.backdrop[0], layoutShaderRead)
	return nil
}

// readBackdrop records the passes computing the backdrop bk of what target
// holds, into r.cur.backdrop[0], outside rendering.
func (r *Renderer) readBackdrop(target *vkImage, bk scene.Backdrop) error {
	f := r.cur
	w, h := bk.Size()
	p := gpu.DownPass(bk, [2]int32{})
	r.barrier(target, layoutShaderRead)
	if err := r.pass(false, f.format, target, f.backdrop[0], w, h, &p); err != nil {
		return err
	}
	if bk.Radius == 0 {
		return nil
	}
	p = gpu.BlurPass(bk, [2]int32{1, 0})
	if err := r.pass(true, f.format, f.backdrop[0], f.backdrop[1], w, h, &p); err != nil {
		return err
	}
	p = gpu.BlurPass(bk, [2]int32{0, 1})
	return r.pass(true, f.format, f.backdrop[1], f.backdrop[0], w, h, &p)
}

// pass records drawing the w×h texels at the start of dst with the down
// pass, or the blur pass, which reads src; it leaves dst to be sampled.
func (r *Renderer) pass(blur bool, format uint32, src, dst *vkImage, w, h int, p *gpu.Pass) error {
	d := r.d
	pipe, err := d.passPipe(format, blur)
	if err != nil {
		return err
	}
	set, err := r.descriptorSet(d.passSetLayout)
	if err != nil {
		return err
	}
	r.barrier(src, layoutShaderRead)
	r.writeSet(set, []uintptr{src.view}, 0, nil, nil, 0)
	r.barrier(dst, layoutColor)
	r.scratch.color = renderingAttachmentInfo{sType: stRenderingAttachmentInfo, view: dst.view, layout: layoutColor, loadOp: loadOpDontCare, storeOp: storeOpStore}
	r.scratch.rendering = renderingInfo{sType: stRenderingInfo, area: rect2D{w: uint32(w), h: uint32(h)}, layerCount: 1, colorCount: 1, colors: unsafe.Pointer(&r.scratch.color)}
	vk := &d.vk
	call(vk.cmdBeginRendering, r.cb, uintptr(unsafe.Pointer(&r.scratch.rendering)))
	r.scratch.viewport = viewport{w: float32(dst.w), h: float32(dst.h), maxDepth: 1}
	call(vk.cmdSetViewport, r.cb, 0, 1, uintptr(unsafe.Pointer(&r.scratch.viewport)))
	r.setScissor(gpu.Scissor{Right: int32(w), Bottom: int32(h)})
	call(vk.cmdBindPipeline, r.cb, pipelineBindGraphics, pipe)
	r.scratch.sets[0] = set
	call(vk.cmdBindDescriptorSets, r.cb, pipelineBindGraphics, d.passLayout, 0, 1, uintptr(unsafe.Pointer(&r.scratch.sets[0])), 0, 0)
	r.scratch.pass = *p
	call(vk.cmdPushConstants, r.cb, d.passLayout, shaderStageFragment, 0, unsafe.Sizeof(*p), uintptr(unsafe.Pointer(&r.scratch.pass)))
	call(vk.cmdDraw, r.cb, 4, 1, 0, 0)
	call(vk.cmdEndRendering, r.cb)
	r.barrier(dst, layoutShaderRead)
	return nil
}

// blurImage records the passes blurring the area of img that bk says
// (gpu.Builder.BlurredImage) into an image of the frame's own, in BGRA8
// whatever the frame's format, and returns its view, or 0.
func (r *Renderer) blurImage(img *scene.Image, bk scene.Backdrop) uintptr {
	if img.W > r.d.maxImage || img.H > r.d.maxImage {
		return 0 // its image is smaller than bk's pixels say
	}
	src := r.imageTexture(img)
	w, h := bk.Size()
	if src == 0 || w <= 0 || h <= 0 {
		return 0
	}
	var srcImage *vkImage
	if c := r.canvases[img.ID()]; img.Scene != nil && c != nil {
		srcImage = c.im
	} else if t := r.images[img.ID()]; t != nil {
		srcImage = t.im
	}
	if srcImage == nil {
		return 0
	}
	for i := range r.blurTmp {
		t := r.blurTmp[i]
		if t == nil || t.w < w || t.h < h {
			nw, nh := w, h
			if t != nil {
				nw, nh = max(w, t.w), max(h, t.h)
			}
			r.drop(t)
			im, err := r.newImage(nw, nh, formatB8G8R8A8Unorm, imageUsageColor|imageUsageSampled)
			if err != nil {
				r.blurTmp[i] = nil
				r.buildErr = err
				return 0
			}
			r.blurTmp[i] = im
		}
	}
	if r.used == len(r.blurred) {
		r.blurred = append(r.blurred, nil)
	}
	out := r.blurred[r.used]
	r.used++
	if out == nil || out.w != w || out.h != h {
		r.drop(out)
		im, err := r.newImage(w, h, formatB8G8R8A8Unorm, imageUsageColor|imageUsageSampled)
		if err != nil {
			r.blurred[r.used-1] = nil
			r.buildErr = err
			return 0
		}
		out = im
		r.blurred[r.used-1] = out
	}
	p := gpu.ImageDownPass(bk)
	const bgra = formatB8G8R8A8Unorm
	if bk.Radius == 0 {
		if err := r.pass(false, bgra, srcImage, out, w, h, &p); err != nil {
			r.buildErr = err
			return 0
		}
		return out.view
	}
	err := r.pass(false, bgra, srcImage, r.blurTmp[0], w, h, &p)
	if err == nil {
		p = gpu.ImageBlurPass(bk, [2]int32{1, 0})
		err = r.pass(true, bgra, r.blurTmp[0], r.blurTmp[1], w, h, &p)
	}
	if err == nil {
		p = gpu.ImageBlurPass(bk, [2]int32{0, 1})
		err = r.pass(true, bgra, r.blurTmp[1], out, w, h, &p)
	}
	if err != nil {
		r.buildErr = err
		return 0
	}
	return out.view
}

// drawFrame records and submits the frame s, which changed damage since
// the last frame drawn (unless not known), into target, only where it
// changed since target was drawn; after, unless nil, records what follows
// the frame in its command buffer, as reading it back.
func (r *Renderer) drawFrame(s *scene.Scene, damage []image.Rectangle, known bool, target *vkImage, after func() error) error {
	if err := r.begin(); err != nil {
		r.forgetFrames()
		return err
	}
	built, err := r.prepare(s)
	if err == nil {
		damage = r.pipelineDamage(damage, known)
		r.damage, r.known = damage, known
		r.ages.Add(damage, !known)
		if target.shared && target.layout != layoutUndefined {
			r.share(target, false)
		}
		part := r.partOf(s, target)
		if part != nil {
			r.b.BoundBatches(r.diff.Bounds())
		}
		err = r.drawBuilt(built, target, &r.drawState, part)
	}
	if err == nil && after != nil {
		err = after()
	}
	if err == nil && target.shared {
		r.share(target, true)
	}
	if eerr := r.end(); err == nil {
		err = eerr
	}
	if err != nil {
		r.forgetFrames()
		return err
	}
	r.diff.Remember(s)
	r.pipelines.Remember()
	return nil
}

// pipelineDamage adds to damage the bounds of the ops that draw with other
// pipelines than they did (gpu.Pipelines), and returns it.
func (r *Renderer) pipelineDamage(damage []image.Rectangle, known bool) []image.Rectangle {
	return r.pipelines.Damage(&r.b, func(i int) uint64 { return uint64(r.drawState.pipes[i]) }, &r.diff, damage, known)
}

// partOf returns the part of the frame s to draw into target, or nil to
// draw it whole: what changed since target was drawn (r.ages), and the
// backdrops of the effects that meets.
func (r *Renderer) partOf(s *scene.Scene, target *vkImage) *gpu.Part {
	since, ok := r.ages.Take(uintptr(unsafe.Pointer(target)))
	r.redrew = redrewWhole
	if !ok || noPartial {
		return nil
	}
	if !r.part.Set(since, s.Width, s.Height, func(d []image.Rectangle) []image.Rectangle { return r.diff.AddBackdrops(s, d) }) {
		return nil
	}
	r.redrew = redrewPart
	return &r.part
}

// forgetFrames forgets the frames drawn: the next draws whole.
func (r *Renderer) forgetFrames() {
	r.ages.Reset()
	r.diff.Invalidate()
}

// Invalidate has the next frame draw whole, as after the target was made
// anew.
func (r *Renderer) Invalidate() { r.forgetFrames() }

// SetWide has the frames drawn from now on keep the colors of scenes
// outside the sRGB gamut (scene.Scene.Wide), into targets of RGBA16Float
// in extended sRGB, or their nearest sRGB colors, into BGRA8 ones, and
// reports whether they do: a window's only where the toolkit takes
// DMA-BUFs of half floats.
func (r *Renderer) SetWide(on bool) bool {
	if on && !r.canWide() {
		on = false
	}
	if on != r.wide {
		r.wide = on
		r.forgetFrames()
	}
	return r.wide
}

// canWide reports whether the device draws into RGBA16Float targets, and
// the window's output takes them.
func (r *Renderer) canWide() bool {
	var fp formatProperties
	call(r.d.inst.getPhysicalDeviceFormatProperties, r.d.phys, formatR16G16B16A16Float, uintptr(unsafe.Pointer(&fp)))
	const need = formatFeatureColor | formatFeatureColorBlend | formatFeatureSampledImage
	if fp.optimal&need != need {
		return false
	}
	return r.out == nil || r.out.wide()
}

// useFormat has the frame draw in the format the renderer's wide asks.
func (r *Renderer) useFormat() {
	r.cur = &r.formats[0]
	if r.wide {
		r.cur = &r.formats[1]
	}
	r.diff.Wide = r.wide
}

// FrameInfo describes the last frame for MYGO_FRAME_STATS.
func (r *Renderer) FrameInfo() string {
	info := r.b.Summary()
	switch r.redrew {
	case redrewPart:
		info = fmt.Sprintf("redrew %s, %s", r.part.String(), info)
	case redrewNothing:
		info = "unchanged"
	}
	if n := r.fallbacks; n > 0 {
		info += fmt.Sprintf(", %d batches awaiting specialized pipelines", n)
	}
	if r.out != nil {
		info += ", " + r.out.name()
	}
	return info
}

// sweepEvery is how many frames go by between sweeps.
const sweepEvery = 120

// sweepIfDue sweeps once sweepEvery frames went by since the last sweep.
func (r *Renderer) sweepIfDue() {
	if r.frame-r.swept >= sweepEvery {
		r.swept = r.frame
		r.sweep()
	}
}

// sweep frees the images of images no frame drew for a while, and those
// of canvases gone, or transient and not drawn this frame.
func (r *Renderer) sweep() {
	for key, t := range r.images {
		if r.frame-t.lastFrame > 240 {
			r.drop(t.im)
			r.drop(t.chroma)
			delete(r.images, key)
		}
	}
	for key, t := range r.canvases {
		if c := t.canvas.Value(); c == nil || c.Transient && t.lastFrame != r.frame {
			r.drop(t.im)
			t.b.Release()
			delete(r.canvases, key)
		}
	}
	for id, v := range r.videos {
		if r.frame-v.frame > 240 {
			r.dropVideo(id, v)
		}
	}
}

// releaseImages frees what the frames use, but the device's: the next
// frame makes it again, uploading the atlases whole. Nothing is in flight.
func (r *Renderer) releaseImages() {
	r.destroyImage(r.mask.im)
	r.destroyImage(r.color.im)
	r.mask, r.color = atlasImage{}, atlasImage{}
	for key, t := range r.images {
		r.destroyImage(t.im)
		r.destroyImage(t.chroma)
		delete(r.images, key)
	}
	for key, t := range r.canvases {
		r.destroyImage(t.im)
		t.b.Release()
		delete(r.canvases, key)
	}
	for id, v := range r.videos {
		r.destroyImage(v.luma)
		r.destroyImage(v.chroma)
		delete(r.videos, id)
	}
	for _, im := range r.blurred {
		r.destroyImage(im)
	}
	r.blurred, r.used = nil, 0
	for i := range r.blurTmp {
		r.destroyImage(r.blurTmp[i])
		r.blurTmp[i] = nil
	}
	for i := range r.formats {
		for j := range r.formats[i].backdrop {
			r.destroyImage(r.formats[i].backdrop[j])
			r.formats[i].backdrop[j] = nil
		}
	}
	for i := range r.slots {
		s := &r.slots[i]
		for _, h := range s.host {
			r.freeHostBuffer(h)
		}
		s.host = nil
		for _, p := range s.descPools {
			call(r.d.vk.destroyDescriptorPool, r.d.dev, p, 0)
		}
		s.descPools, s.sets = nil, nil
	}
	r.b.Release()
	r.b.Classes, r.b.Opaque = true, true // Release empties the builder
	r.scratch.spans, r.scratch.draws = nil, nil
	r.mem.trim()
}

// Idle gives back what drawing frames took, once frames stopped for a
// while: the images of the atlases, images and canvases, the host buffers,
// and the window's spare buffers. The next frame makes them again, and
// draws whole. Windows' renderers call it themselves (SetPost).
func (r *Renderer) Idle() {
	if r.released {
		return
	}
	r.waitAll()
	if r.out != nil {
		r.out.trim()
	}
	r.releaseImages()
	r.ages.Reset()
	r.diff.Release()
	trimHeapIdle()
}

// Release frees the renderer's GPU objects.
func (r *Renderer) Release() {
	if r.released {
		return
	}
	r.released = true
	r.idle.stop()
	if r.d == nil {
		return
	}
	r.waitAll()
	if r.out != nil {
		r.out.release()
		r.out = nil
	}
	r.releaseImages()
	r.destroyImage(r.empty)
	r.empty = nil
	for i := range r.formats {
		for _, p := range r.formats[i].effects {
			for _, pipe := range p.pipes {
				if pipe != 0 {
					call(r.d.vk.destroyPipeline, r.d.dev, pipe, 0)
				}
			}
			if p.module != 0 {
				call(r.d.vk.destroyShaderModule, r.d.dev, p.module, 0)
			}
		}
		r.formats[i].effects = nil
	}
	for i := range r.slots {
		s := &r.slots[i]
		if s.fence != 0 {
			call(r.d.vk.destroyFence, r.d.dev, s.fence, 0)
		}
		for _, sem := range []uintptr{s.wait, s.signal} {
			if sem != 0 {
				call(r.d.vk.destroySemaphore, r.d.dev, sem, 0)
			}
		}
		if s.pool != 0 {
			call(r.d.vk.destroyCommandPool, r.d.dev, s.pool, 0)
		}
		*s = frameSlot{}
	}
	for _, b := range r.mem.blocks {
		call(r.d.vk.freeMemory, r.d.dev, b.mem, 0)
	}
	r.mem.blocks = nil
	r.d.release()
	r.d = nil
}

// idleState is the timer trimming a window's renderer once idle.
type idleState struct {
	mu         sync.Mutex
	post       func(func())
	timer      *time.Timer
	lastRender time.Time
	occluded   bool
	trimmed    bool
	stopped    bool
}

// trimAfter is how long a window draws nothing before what its frames
// use goes, and occludedTrimAfter that time while nothing of it shows, as
// Metal's renderer waits.
const (
	trimAfter         = 2 * time.Second
	occludedTrimAfter = 500 * time.Millisecond
)

// SetPost gives the renderer the function running a function on the main
// thread, which its idle timer trims with.
func (r *Renderer) SetPost(post func(func())) {
	r.idle.mu.Lock()
	r.idle.post = post
	r.idle.mu.Unlock()
}

// SetOccluded tells the renderer whether nothing of its window shows, so
// that it gives back what its frames use occludedTrimAfter after its last
// frame rather than trimAfter.
func (r *Renderer) SetOccluded(on bool) {
	if on == r.idle.occluded {
		return
	}
	r.idle.occluded = on
	if on && !r.idle.trimmed && !r.idle.lastRender.IsZero() {
		r.armTrim()
	}
}

// rendered notes that a frame drew, and arms the trim.
func (r *Renderer) rendered() {
	r.idle.lastRender = time.Now()
	r.idle.trimmed = false
	r.armTrim()
	r.sweepIfDue()
}

// armTrim has the idle timer trim once the window drew nothing for the
// while.
func (r *Renderer) armTrim() {
	i := &r.idle
	i.mu.Lock()
	defer i.mu.Unlock()
	if i.post == nil || i.stopped {
		return
	}
	after := trimAfter
	if i.occluded {
		after = occludedTrimAfter
	}
	if i.timer == nil {
		post := i.post
		i.timer = time.AfterFunc(after, func() { post(r.trimIfIdle) })
		return
	}
	i.timer.Reset(after)
}

// trimIfIdle trims if the window drew nothing for the while, and waits
// for the rest of it otherwise. It runs on the main thread.
func (r *Renderer) trimIfIdle() {
	if r.released || r.idle.trimmed {
		return
	}
	after := trimAfter
	if r.idle.occluded {
		after = occludedTrimAfter
	}
	if since := time.Since(r.idle.lastRender); since < after {
		r.idle.mu.Lock()
		if r.idle.timer != nil && !r.idle.stopped {
			r.idle.timer.Reset(after - since)
		}
		r.idle.mu.Unlock()
		return
	}
	r.idle.trimmed = true
	r.Idle()
}

func (i *idleState) stop() {
	i.mu.Lock()
	defer i.mu.Unlock()
	i.stopped = true
	if i.timer != nil {
		i.timer.Stop()
	}
}

// errReleased is the error of a renderer used after Release.
var errReleased = errors.New("vulkan: the renderer was released")
