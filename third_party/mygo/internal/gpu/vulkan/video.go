//go:build linux && !android && (amd64 || arm64 || loong64)

package vulkan

import (
	"os"
	"slices"
	"sync"
	"syscall"
	"unsafe"

	"github.com/egoist/mygo/internal/scene"
)

// Frames of video in DMA-BUFs (scene.DMABUF), as GStreamer's decoders on
// the GPU leave them, are sampled where the decoder wrote them, as mpv
// (libplacebo) and wlroots import clients' buffers: each plane of NV12 is
// imported as an image of its own, R8 for the luma and R8G8 for the
// chroma, of the buffer's DRM format modifier, at the plane's offset and
// pitch, which the shader converts as it does planes uploaded. A decoder
// hands the same few buffers over again and again: each is imported once,
// by its ID, and freed once no frame read it for a while.
//
// A frame reading one acquires its images from the decoder's queue family
// (the foreign one) and gives them back once done; it waits on the GPU for
// the decoder's writes, whose fences the DMA-BUF exports as a sync file
// (syncfile.go), and it holds the frame (scene.DMABUFHolder) until the GPU
// drew it, so the decoder writes no other into it meanwhile.
//
// Engines offer their decoders DMA-BUFs of the modifiers the device
// imports both planes with (NV12Modifiers). Where an import fails, the
// frame is drawn from its pixels (Image.Pixels), as other images are.

var importOnce sync.Once

// videoImport is a frame of video in DMA-BUFs imported: its planes'
// images, how its buffers were laid out, and the last frame that read it.
type videoImport struct {
	luma, chroma *vkImage
	key          videoKey
	frame        uint64
}

// videoKey is how a frame's buffers are laid out: a buffer imported again
// with another layout, as after the decoder's buffers changed, is imported
// anew.
type videoKey struct {
	mod            uint64
	w, h           int
	offset, stride [2]uint32
}

// importVideo imports frames of video in DMA-BUFs (dmabufTexture), once
// an engine asked what the device imports (NV12Modifiers): apps without
// video link none of it.
var importVideo func(r *Renderer, img *scene.Image, s *scene.Surface) uintptr

// NV12Modifiers returns the DRM format modifiers of NV12's planes in
// DMA-BUFs that the device the windows draw with imports, none where it
// imports none, or windows draw without the GPU. It makes the device, the
// first time, as a renderer would. Renderers import frames in DMA-BUFs
// once it was called: before, no frame comes in them.
func NV12Modifiers() []uint64 {
	importOnce.Do(func() { importVideo = (*Renderer).dmabufTexture })
	if os.Getenv("MYGO_GPU") == "0" {
		return nil
	}
	d, err := acquireDevice(false)
	if err != nil {
		return nil
	}
	defer d.keep()
	return slices.Clone(d.nv12Modifiers())
}

// nv12Modifiers returns the DRM format modifiers the device imports the
// planes of NV12 with, R8 and R8G8 images it samples, found once.
func (d *device) nv12Modifiers() []uint64 {
	d.nv12Once.Do(func() {
		if !d.dmabuf || d.vk.getMemoryFdProperties == 0 || d.inst.getPhysicalDeviceFormatProperties2 == 0 || d.inst.getPhysicalDeviceImageFormatProperties2 == 0 {
			return
		}
		chroma := map[uint64]bool{}
		for _, m := range d.importModifiers(formatR8G8Unorm) {
			chroma[m] = true
		}
		for _, m := range d.importModifiers(formatR8Unorm) {
			if chroma[m] {
				d.nv12 = append(d.nv12, m)
			}
		}
	})
	return d.nv12
}

// importModifiers returns the modifiers of format, of images of one plane
// of memory, that the device imports from DMA-BUFs and samples, filtering.
func (d *device) importModifiers(format uint32) []uint64 {
	list := drmFormatModifierPropertiesList{sType: stDrmFormatModifierPropertiesList}
	fp := formatProperties2{sType: stFormatProperties2, next: unsafe.Pointer(&list)}
	call(d.inst.getPhysicalDeviceFormatProperties2, d.phys, uintptr(format), uintptr(unsafe.Pointer(&fp)))
	if list.count == 0 {
		return nil
	}
	props := make([]drmFormatModifierProperties, list.count)
	list.properties = unsafe.Pointer(&props[0])
	call(d.inst.getPhysicalDeviceFormatProperties2, d.phys, uintptr(format), uintptr(unsafe.Pointer(&fp)))
	var mods []uint64
	for _, p := range props[:list.count] {
		const need = formatFeatureSampledImage | formatFeatureSampledLinear
		if p.features&need != need || p.planeCount != 1 || p.modifier == modifierInvalid {
			continue
		}
		mi := physicalDeviceImageDrmFormatModifierInfo{sType: stImageDrmFormatModifierInfo, modifier: p.modifier}
		ei := physicalDeviceExternalImageFormatInfo{sType: stPhysicalDeviceExternalImageFormat, next: unsafe.Pointer(&mi), handleType: externalMemoryDmaBuf}
		fi := physicalDeviceImageFormatInfo2{sType: stPhysicalDeviceImageFormatInfo2, next: unsafe.Pointer(&ei), format: format,
			imageType: imageType2D, tiling: imageTilingDrmFormat, use: imageUsageSampled}
		ep := externalImageFormatProperties{sType: stExternalImageFormatProperties}
		ip := imageFormatProperties2{sType: stImageFormatProperties2, next: unsafe.Pointer(&ep)}
		res := call(d.inst.getPhysicalDeviceImageFormatProperties2, d.phys, uintptr(unsafe.Pointer(&fi)), uintptr(unsafe.Pointer(&ip)))
		if res != 0 || ep.features&externalMemoryImportable == 0 {
			continue
		}
		mods = append(mods, p.modifier)
	}
	return mods
}

// dmabufTexture returns the view of the luma of a frame of video in
// DMA-BUFs, imported the first time, or 0 where it cannot be.
func (r *Renderer) dmabufTexture(img *scene.Image, s *scene.Surface) uintptr {
	b := s.DMABUF
	if !r.recording {
		return 0
	}
	key := videoKey{mod: b.Modifier, w: img.W, h: img.H}
	for i, p := range b.Planes {
		key.offset[i], key.stride[i] = p.Offset, p.Stride
	}
	v := r.videos[b.ID]
	if v != nil && v.key != key {
		r.dropVideo(b.ID, v)
		v = nil
	}
	if v == nil {
		var err error
		if v, err = r.importVideo(b, key); err != nil {
			return 0
		}
		if r.videos == nil {
			r.videos = map[uint64]*videoImport{}
		}
		r.videos[b.ID] = v
	}
	if v.frame != r.frame {
		v.frame = r.frame
		if b.Holder != nil {
			b.Holder.Hold()
			sl := &r.slots[r.inUse]
			sl.held = append(sl.held, b.Holder)
		}
		r.waitForWrites(b)
		r.acquireForeign(v.luma)
		r.acquireForeign(v.chroma)
	}
	return v.luma.view
}

// dmabufChroma returns the view of the chroma of a frame of video in
// DMA-BUFs, after dmabufTexture returned that of its luma, or 0.
func (r *Renderer) dmabufChroma(b *scene.DMABUF) uintptr {
	if v := r.videos[b.ID]; v != nil && v.frame == r.frame {
		return v.chroma.view
	}
	return 0
}

// importVideo imports the planes of a frame of video in DMA-BUFs.
func (r *Renderer) importVideo(b *scene.DMABUF, key videoKey) (*videoImport, error) {
	luma, err := r.importPlane(b.Planes[0], b.Modifier, formatR8Unorm, key.w, key.h)
	if err != nil {
		return nil, err
	}
	chroma, err := r.importPlane(b.Planes[1], b.Modifier, formatR8G8Unorm, (key.w+1)/2, (key.h+1)/2)
	if err != nil {
		r.destroyImage(luma)
		return nil, err
	}
	return &videoImport{luma: luma, chroma: chroma, key: key}, nil
}

// importPlane imports a plane of a DMA-BUF as an image of w×h pixels of
// format, laid out by mod.
func (r *Renderer) importPlane(p scene.DMABUFPlane, mod uint64, format uint32, w, h int) (*vkImage, error) {
	d := r.d
	layout := subresourceLayout{offset: uint64(p.Offset), rowPitch: uint64(p.Stride)}
	explicit := imageDrmFormatModifierExplicitCreateInfo{sType: stImageDrmFormatModifierExplicit, modifier: mod, planeCount: 1, layouts: unsafe.Pointer(&layout)}
	ext := externalMemoryImageCreateInfo{sType: stExternalMemoryImageCreateInfo, next: unsafe.Pointer(&explicit), handleTypes: externalMemoryDmaBuf}
	// Undefined, as images of external memory start; their modifiers
	// have one plane, no metadata a transition from it would clear.
	ci := imageCreateInfo{sType: stImageCreateInfo, next: unsafe.Pointer(&ext), imageType: imageType2D, format: format,
		extent: extent3D{uint32(w), uint32(h), 1}, mipLevels: 1, arrayLayers: 1, samples: sampleCount1,
		tiling: imageTilingDrmFormat, usage: imageUsageSampled}
	im := &vkImage{w: w, h: h, format: format}
	if err := check("vkCreateImage", call(d.vk.createImage, d.dev, uintptr(unsafe.Pointer(&ci)), 0, uintptr(unsafe.Pointer(&im.img)))); err != nil {
		return nil, err
	}
	fd, err := dupCloexec(p.FD)
	if err != nil {
		r.destroyImage(im)
		return nil, err
	}
	props := memoryFdProperties{sType: stMemoryFdProperties}
	if err := check("vkGetMemoryFdPropertiesKHR", call(d.vk.getMemoryFdProperties, d.dev, externalMemoryDmaBuf, uintptr(fd), uintptr(unsafe.Pointer(&props)))); err != nil {
		syscall.Close(fd)
		r.destroyImage(im)
		return nil, err
	}
	var req memoryRequirements
	call(d.vk.getImageMemoryRequirements, d.dev, im.img, uintptr(unsafe.Pointer(&req)))
	req.typeBits &= props.typeBits
	ded := memoryDedicatedAllocateInfo{sType: stMemoryDedicatedAllocateInfo, image: im.img}
	imp := importMemoryFdInfo{sType: stImportMemoryFdInfo, next: unsafe.Pointer(&ded), handleType: externalMemoryDmaBuf, fd: int32(fd)}
	if im.al, err = r.mem.alloc(req, 0, memoryDeviceLocal, true, unsafe.Pointer(&imp)); err != nil {
		syscall.Close(fd) // the memory took it only if made
		r.destroyImage(im)
		return nil, err
	}
	if err := check("vkBindImageMemory", call(d.vk.bindImageMemory, d.dev, im.img, im.al.mem, 0)); err != nil {
		r.destroyImage(im)
		return nil, err
	}
	if err := r.makeView(im); err != nil {
		r.destroyImage(im)
		return nil, err
	}
	return im, nil
}

// dupCloexec duplicates fd, closed on exec.
func dupCloexec(fd int) (int, error) {
	nfd, _, e := syscall.Syscall(syscall.SYS_FCNTL, uintptr(fd), syscall.F_DUPFD_CLOEXEC, 0)
	if e != 0 {
		return -1, e
	}
	return int(nfd), nil
}

// dropVideo frees an imported frame once the frames in flight read it.
func (r *Renderer) dropVideo(id uint64, v *videoImport) {
	r.drop(v.luma)
	r.drop(v.chroma)
	delete(r.videos, id)
}

// acquireForeign records the barrier taking im, a plane of a frame of
// video, from its decoder for the frame's shaders to sample, which
// releaseForeign gives back as the frame ends.
func (r *Renderer) acquireForeign(im *vkImage) {
	b := &r.scratch.barrier
	*b = imageMemoryBarrier{sType: stImageMemoryBarrier, dst: accessShaderRead, oldLayout: im.layout, newLayout: layoutShaderRead,
		srcFamily: r.otherFamily(), dstFamily: r.d.family, image: im.img, aspect: aspectColor, levels: 1, layers: 1}
	call(r.d.vk.cmdPipelineBarrier, r.cb, stageTop, stageAll, 0, 0, 0, 0, 0, 1, uintptr(unsafe.Pointer(b)))
	im.layout = layoutShaderRead
	r.foreign = append(r.foreign, im)
}

// releaseForeign records the barriers giving the planes the frame read
// back to their decoder.
func (r *Renderer) releaseForeign() {
	for _, im := range r.foreign {
		b := &r.scratch.barrier
		*b = imageMemoryBarrier{sType: stImageMemoryBarrier, src: accessShaderRead, oldLayout: layoutShaderRead, newLayout: layoutGeneral,
			srcFamily: r.d.family, dstFamily: r.otherFamily(), image: im.img, aspect: aspectColor, levels: 1, layers: 1}
		call(r.d.vk.cmdPipelineBarrier, r.cb, stageAll, stageBottom, 0, 0, 0, 0, 0, 1, uintptr(unsafe.Pointer(b)))
		im.layout = layoutGeneral
	}
	clear(r.foreign)
	r.foreign = r.foreign[:0]
}

// otherFamily is the queue family of other APIs and processes.
func (r *Renderer) otherFamily() uint32 {
	if r.d.foreign {
		return queueFamilyForeign
	}
	return queueFamilyExternal
}

// waitForWrites has the frame wait on the GPU for what the decoder still
// writes into b's buffers, where sync files work; otherwise the kernel's
// implicit fences order them.
func (r *Renderer) waitForWrites(b *scene.DMABUF) {
	if !r.d.syncFile || r.noSync {
		return
	}
	for i, p := range b.Planes {
		if i > 0 && p.FD == b.Planes[0].FD {
			continue
		}
		a := dmaBufSyncFile{flags: dmaBufSyncRead, fd: -1}
		if ioctl(p.FD, dmaBufIoctlExportSyncFile, unsafe.Pointer(&a)) != nil {
			return
		}
		r.syncIn = mergeSyncFiles(r.syncIn, int(a.fd))
	}
}

// syncIocMerge is SYNC_IOC_MERGE (linux/sync_file.h), and syncMergeData
// its struct sync_merge_data.
const syncIocMerge = 0xc0303e03

type syncMergeData struct {
	name  [32]byte
	fd2   int32
	fence int32
	flags uint32
	_     uint32
}

// mergeSyncFiles returns a sync file signaled once both a and b are, -1
// for none, taking both. Where the kernel cannot merge them, it waits for
// b on the CPU.
func mergeSyncFiles(a, b int) int {
	if a < 0 {
		return b
	}
	m := syncMergeData{fd2: int32(b), fence: -1}
	copy(m.name[:], "mygo")
	err := ioctl(a, syncIocMerge, unsafe.Pointer(&m))
	if err != nil {
		pollIn(b)
		syscall.Close(b)
		return a
	}
	syscall.Close(a)
	syscall.Close(b)
	return int(m.fence)
}

// pollIn waits until the sync file fd is signaled.
func pollIn(fd int) {
	type pollFd struct {
		fd             int32
		events, revent int16
	}
	p := pollFd{fd: int32(fd), events: 1} // POLLIN
	for {
		_, _, e := syscall.Syscall(syscall.SYS_PPOLL, uintptr(unsafe.Pointer(&p)), 1, 0)
		if e != syscall.EINTR {
			return
		}
	}
}
