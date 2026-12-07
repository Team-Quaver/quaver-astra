//go:build linux && !android && (amd64 || arm64)

package vulkan

import (
	"errors"
	"sort"
	"unsafe"
)

// A renderer's images take their memory from blocks of device memory it
// allocates and divides (allocator), as drivers bound how many allocations
// a process makes, and each costs a kernel call: atlases, images, canvases
// and backdrops come and go with the frames. Large images, and those
// exported as DMA-BUFs, take allocations of their own.

const (
	blockSize     = 16 << 20 // the size of a block of device memory
	dedicatedSize = 4 << 20  // images this large take memory of their own
)

// allocation is memory bound to an image or a buffer: a span of a block,
// or a whole allocation of its own (block nil).
type allocation struct {
	mem          uintptr
	offset, size uint64
	block        *memBlock
	ptr          unsafe.Pointer // where host-visible memory is mapped, at offset
}

// memBlock is a block of device memory of one memory type, and its spans
// free, by offset.
type memBlock struct {
	mem  uintptr
	size uint64
	kind int
	free []span
	used uint64
	ptr  unsafe.Pointer // mapped, for host-visible memory
}

type span struct{ offset, size uint64 }

// allocator divides blocks of device memory among a renderer's images.
type allocator struct {
	d      *device
	blocks []*memBlock
	// total is the memory allocated, blocks and allocations of their own.
	total uint64
}

// alloc allocates memory of req, of a type with the properties want
// (preferring prefer too), of its own when dedicated or large.
func (a *allocator) alloc(req memoryRequirements, want, prefer uint32, dedicated bool, next unsafe.Pointer) (allocation, error) {
	kind := a.d.memoryType(req.typeBits, want, prefer)
	if kind < 0 {
		return allocation{}, errors.New("vulkan: no memory type for the image")
	}
	host := want&memoryHostVisible != 0
	if dedicated || req.size >= dedicatedSize || next != nil {
		mem, ptr, err := a.allocate(req.size, kind, host, next)
		if err != nil {
			return allocation{}, err
		}
		return allocation{mem: mem, size: req.size, ptr: ptr}, nil
	}
	align := max(req.alignment, 1)
	for _, b := range a.blocks {
		if b.kind != kind {
			continue
		}
		if off, ok := b.take(req.size, align); ok {
			return allocation{mem: b.mem, offset: off, size: req.size, block: b, ptr: offsetPtr(b.ptr, off)}, nil
		}
	}
	mem, ptr, err := a.allocate(blockSize, kind, host, nil)
	if err != nil {
		return allocation{}, err
	}
	b := &memBlock{mem: mem, size: blockSize, kind: kind, free: []span{{0, blockSize}}, ptr: ptr}
	a.blocks = append(a.blocks, b)
	off, _ := b.take(req.size, align)
	return allocation{mem: b.mem, offset: off, size: req.size, block: b, ptr: offsetPtr(b.ptr, off)}, nil
}

func offsetPtr(p unsafe.Pointer, off uint64) unsafe.Pointer {
	if p == nil {
		return nil
	}
	return unsafe.Add(p, off)
}

// allocate makes an allocation of size bytes of memory type kind, mapped
// when host.
func (a *allocator) allocate(size uint64, kind int, host bool, next unsafe.Pointer) (uintptr, unsafe.Pointer, error) {
	d := a.d
	ai := memoryAllocateInfo{sType: stMemoryAllocateInfo, next: next, size: size, typeIndx: uint32(kind)}
	var mem uintptr
	if err := check("vkAllocateMemory", call(d.vk.allocateMemory, d.dev, uintptr(unsafe.Pointer(&ai)), 0, uintptr(unsafe.Pointer(&mem)))); err != nil {
		return 0, nil, err
	}
	var ptr unsafe.Pointer
	if host {
		if err := check("vkMapMemory", call(d.vk.mapMemory, d.dev, mem, 0, ^uintptr(0), 0, uintptr(unsafe.Pointer(&ptr)))); err != nil {
			call(d.vk.freeMemory, d.dev, mem, 0)
			return 0, nil, err
		}
	}
	a.total += size
	return mem, ptr, nil
}

// take takes size bytes aligned to align from the block's free spans,
// first fit.
func (b *memBlock) take(size, align uint64) (uint64, bool) {
	for i, s := range b.free {
		off := (s.offset + align - 1) / align * align
		if off+size > s.offset+s.size {
			continue
		}
		end := s.offset + s.size
		// What precedes the aligned offset stays free, and what follows.
		rest := b.free[:i:i]
		if off > s.offset {
			rest = append(rest, span{s.offset, off - s.offset})
		}
		if off+size < end {
			rest = append(rest, span{off + size, end - off - size})
		}
		b.free = append(rest, b.free[i+1:]...)
		b.used += size
		return off, true
	}
	return 0, false
}

// give gives a span back to the block, joining it with its neighbors.
func (b *memBlock) give(off, size uint64) {
	b.used -= size
	i := sort.Search(len(b.free), func(i int) bool { return b.free[i].offset > off })
	b.free = append(b.free, span{})
	copy(b.free[i+1:], b.free[i:])
	b.free[i] = span{off, size}
	if i+1 < len(b.free) && b.free[i].offset+b.free[i].size == b.free[i+1].offset {
		b.free[i].size += b.free[i+1].size
		b.free = append(b.free[:i+1], b.free[i+2:]...)
	}
	if i > 0 && b.free[i-1].offset+b.free[i-1].size == b.free[i].offset {
		b.free[i-1].size += b.free[i].size
		b.free = append(b.free[:i], b.free[i+1:]...)
	}
}

// free gives al back.
func (a *allocator) free(al allocation) {
	if al.mem == 0 {
		return
	}
	if al.block != nil {
		al.block.give(al.offset, al.size)
		return
	}
	call(a.d.vk.freeMemory, a.d.dev, al.mem, 0)
	a.total -= al.size
}

// trim frees the blocks nothing uses.
func (a *allocator) trim() {
	kept := a.blocks[:0]
	for _, b := range a.blocks {
		if b.used == 0 {
			call(a.d.vk.freeMemory, a.d.dev, b.mem, 0)
			a.total -= b.size
			continue
		}
		kept = append(kept, b)
	}
	clear(a.blocks[len(kept):])
	a.blocks = kept
}

// vkImage is a 2D image with a view, in the layout it was left in.
type vkImage struct {
	img, view uintptr
	al        allocation
	w, h      int
	format    uint32
	layout    uint32
	// shared tells that the image is a window's DMA-BUF, which the
	// toolkit and the compositor read between frames: the queue family
	// of other APIs and processes owns it then (Renderer.share).
	shared bool
}

// newImage makes an image of w×h pixels of format, in optimal tiling, for
// usage, from the renderer's memory.
func (r *Renderer) newImage(w, h int, format, usage uint32) (*vkImage, error) {
	if w <= 0 || h <= 0 || w > r.d.maxImage || h > r.d.maxImage {
		return nil, errors.New("vulkan: no image of that size")
	}
	d := r.d
	ci := imageCreateInfo{sType: stImageCreateInfo, imageType: imageType2D, format: format, extent: extent3D{uint32(w), uint32(h), 1},
		mipLevels: 1, arrayLayers: 1, samples: sampleCount1, tiling: imageTilingOptimal, usage: usage}
	im := &vkImage{w: w, h: h, format: format}
	if err := check("vkCreateImage", call(d.vk.createImage, d.dev, uintptr(unsafe.Pointer(&ci)), 0, uintptr(unsafe.Pointer(&im.img)))); err != nil {
		return nil, err
	}
	var req memoryRequirements
	call(d.vk.getImageMemoryRequirements, d.dev, im.img, uintptr(unsafe.Pointer(&req)))
	var err error
	if im.al, err = r.mem.alloc(req, memoryDeviceLocal, 0, false, nil); err != nil {
		call(d.vk.destroyImage, d.dev, im.img, 0)
		return nil, err
	}
	if err := check("vkBindImageMemory", call(d.vk.bindImageMemory, d.dev, im.img, im.al.mem, uintptr(im.al.offset))); err != nil {
		r.destroyImage(im)
		return nil, err
	}
	if err := r.makeView(im); err != nil {
		r.destroyImage(im)
		return nil, err
	}
	return im, nil
}

// makeView makes the view of im.
func (r *Renderer) makeView(im *vkImage) error {
	d := r.d
	vci := imageViewCreateInfo{sType: stImageViewCreateInfo, image: im.img, viewType: imageViewType2D, format: im.format,
		subresourceRange: subresourceRange{aspect: aspectColor, levels: 1, layers: 1}}
	return check("vkCreateImageView", call(d.vk.createImageView, d.dev, uintptr(unsafe.Pointer(&vci)), 0, uintptr(unsafe.Pointer(&im.view))))
}

// destroyImage frees im at once: nothing in flight may use it.
func (r *Renderer) destroyImage(im *vkImage) {
	if im == nil {
		return
	}
	d := r.d
	if im.view != 0 {
		call(d.vk.destroyImageView, d.dev, im.view, 0)
	}
	if im.img != 0 {
		call(d.vk.destroyImage, d.dev, im.img, 0)
	}
	r.mem.free(im.al)
	*im = vkImage{}
}

// drop frees im once the frames in flight are done with it, without
// waiting for them: with the frame being recorded's slot, or the last
// submitted's, which the queue finishes after those before, or at once
// when none is in flight.
func (r *Renderer) drop(im *vkImage) {
	if im == nil || im.img == 0 {
		return
	}
	i := r.inUse
	if !r.recording {
		i = (r.slot + ringSize - 1) % ringSize
		if !r.slots[i].busy {
			r.destroyImage(im)
			return
		}
	}
	r.slots[i].garbage = append(r.slots[i].garbage, im)
}

// barrier records a transition of im into layout, after all that came
// before it and before all that follows: the renderer's frames are small
// enough that finer stages would gain little.
func (r *Renderer) barrier(im *vkImage, layout uint32) {
	if im.layout == layout {
		return
	}
	b := &r.scratch.barrier
	*b = imageMemoryBarrier{sType: stImageMemoryBarrier, src: accessMemoryWrite, dst: accessMemoryRead | accessMemoryWrite,
		oldLayout: im.layout, newLayout: layout, srcFamily: queueFamilyIgnored, dstFamily: queueFamilyIgnored, image: im.img,
		subresourceRange: subresourceRange{aspect: aspectColor, levels: 1, layers: 1}}
	src := uintptr(stageAll)
	if im.layout == layoutUndefined {
		b.src, src = 0, stageTop
	}
	call(r.d.vk.cmdPipelineBarrier, r.cb, src, stageAll, 0, 0, 0, 0, 0, 1, uintptr(unsafe.Pointer(b)))
	im.layout = layout
}

// hostBuffer is a buffer in host-visible memory, mapped, which a frame
// slot fills from the start (used) with what its frame uploads and
// reads: instances, stops, uniforms, and pixels to copy into images.
type hostBuffer struct {
	buf        uintptr
	mem        uintptr
	ptr        unsafe.Pointer
	size, used uint64
}

// hostUsage is what host buffers are used for.
const hostUsage = bufferUsageTransferSrc | bufferUsageTransferDst | bufferUsageStorage | 0x10 /* uniform */

// newHostBuffer makes a host buffer of size bytes, in memory the CPU
// reads fast when cached.
func (r *Renderer) newHostBuffer(size uint64, cached bool) (*hostBuffer, error) {
	d := r.d
	ci := bufferCreateInfo{sType: stBufferCreateInfo, size: size, usage: hostUsage}
	h := &hostBuffer{size: size}
	if err := check("vkCreateBuffer", call(d.vk.createBuffer, d.dev, uintptr(unsafe.Pointer(&ci)), 0, uintptr(unsafe.Pointer(&h.buf)))); err != nil {
		return nil, err
	}
	var req memoryRequirements
	call(d.vk.getBufferMemoryRequirements, d.dev, h.buf, uintptr(unsafe.Pointer(&req)))
	prefer := uint32(0)
	if cached {
		prefer = memoryHostCached
	}
	kind := d.memoryType(req.typeBits, memoryHostVisible|memoryHostCoherent, prefer)
	if kind < 0 {
		call(d.vk.destroyBuffer, d.dev, h.buf, 0)
		return nil, errors.New("vulkan: no host-visible memory")
	}
	var err error
	if h.mem, h.ptr, err = r.mem.allocate(req.size, kind, true, nil); err != nil {
		call(d.vk.destroyBuffer, d.dev, h.buf, 0)
		return nil, err
	}
	h.size = req.size
	if err := check("vkBindBufferMemory", call(d.vk.bindBufferMemory, d.dev, h.buf, h.mem, 0)); err != nil {
		r.freeHostBuffer(h)
		return nil, err
	}
	return h, nil
}

func (r *Renderer) freeHostBuffer(h *hostBuffer) {
	if h == nil {
		return
	}
	d := r.d
	if h.buf != 0 {
		call(d.vk.destroyBuffer, d.dev, h.buf, 0)
	}
	if h.mem != 0 {
		call(d.vk.freeMemory, d.dev, h.mem, 0)
		r.mem.total -= h.size
	}
	*h = hostBuffer{}
}

// upload returns room for n bytes in the frame slot's host buffers,
// aligned for any use: the buffer, the offset in it, and the bytes.
func (r *Renderer) upload(n int) (buf uintptr, off uint64, b []byte, err error) {
	s := &r.slots[r.inUse]
	need := uint64(max(n, 16))
	align := r.d.align
	for _, h := range s.host {
		at := (h.used + align - 1) / align * align
		if at+need <= h.size {
			h.used = at + need
			return h.buf, at, unsafe.Slice((*byte)(unsafe.Add(h.ptr, at)), n), nil
		}
	}
	size := uint64(1 << 20)
	for size < need*2 {
		size *= 2
	}
	if len(s.host) > 0 {
		size = max(size, s.host[len(s.host)-1].size*2)
	}
	h, err := r.newHostBuffer(size, false)
	if err != nil {
		return 0, 0, nil, err
	}
	s.host = append(s.host, h)
	h.used = need
	return h.buf, 0, unsafe.Slice((*byte)(h.ptr), n), nil
}

// uploadImage records copying rectangles of pix, rows of stride bytes of
// pixels of bpp bytes, from x, y to dx, dy in im, leaving im to be
// sampled.
func (r *Renderer) uploadImage(im *vkImage, pix []byte, stride, bpp int, rects []rectXYWH) error {
	if len(rects) == 0 {
		return nil
	}
	r.barrier(im, layoutTransferDst)
	for _, rc := range rects {
		row := rc.w * bpp
		buf, off, dst, err := r.upload(row * rc.h)
		if err != nil {
			return err
		}
		for y := range rc.h {
			at := (rc.y+y)*stride + rc.x*bpp
			copy(dst[y*row:(y+1)*row], pix[at:at+row])
		}
		r.scratch.copy = bufferImageCopy{offset: off, subresourceLayers: subresourceLayers{aspect: aspectColor, layers: 1},
			imageOffset: offset3D{int32(rc.dx), int32(rc.dy), 0}, imageExtent: extent3D{uint32(rc.w), uint32(rc.h), 1}}
		call(r.d.vk.cmdCopyBufferToImage, r.cb, buf, im.img, layoutTransferDst, 1, uintptr(unsafe.Pointer(&r.scratch.copy)))
	}
	r.barrier(im, layoutShaderRead)
	return nil
}

// rectXYWH is a rectangle of pixels to copy from x, y to dx, dy.
type rectXYWH struct{ x, y, w, h, dx, dy int }
