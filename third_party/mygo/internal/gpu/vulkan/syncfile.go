//go:build linux && !android && (amd64 || arm64 || loong64)

package vulkan

import (
	"os"
	"syscall"
	"unsafe"
)

// A window's frames carry the GPU's fences in their DMA-BUFs, as Mesa's
// window systems do, so that neither the renderer nor the main thread
// waits for the GPU:
//
//   - a frame signals a semaphore, which exports a sync file that the
//     DMA-BUF takes as its write fence (DMA_BUF_IOCTL_IMPORT_SYNC_FILE):
//     GTK and the compositor, which sync implicitly, read the buffer once
//     the GPU drew it, and the renderer hands it over as soon as it
//     submitted the frame;
//   - a frame drawing into a buffer that the toolkit released waits on
//     the GPU, not the CPU, for those still reading it: the DMA-BUF's
//     fences export as a sync file (DMA_BUF_IOCTL_EXPORT_SYNC_FILE), which
//     a semaphore the frame waits on imports.
//
// Both ioctls are Linux 6.0's. Where the kernel or the driver has none,
// the renderer waits for its frame's fence before it presents, and draws
// into a released buffer at once.

// The ioctls of DMA-BUFs (linux/dma-buf.h), and their flags.
const (
	dmaBufIoctlExportSyncFile = 0xc0086202 // _IOWR('b', 2, struct dma_buf_export_sync_file)
	dmaBufIoctlImportSyncFile = 0x40086203 // _IOW('b', 3, struct dma_buf_import_sync_file)
	dmaBufSyncRead            = 1
	dmaBufSyncWrite           = 2
)

// dmaBufSyncFile is struct dma_buf_export_sync_file, and
// dma_buf_import_sync_file.
type dmaBufSyncFile struct {
	flags uint32
	fd    int32
}

// syncFiles reports whether phys's semaphores export and import sync
// files, unless MYGO_VULKAN_SYNC_FILE=0.
func (d *device) syncFiles(phys uintptr) bool {
	if os.Getenv("MYGO_VULKAN_SYNC_FILE") == "0" {
		return false
	}
	f := &d.vk
	if f.createSemaphore == 0 || f.destroySemaphore == 0 || f.getSemaphoreFd == 0 || f.importSemaphoreFd == 0 || d.inst.getPhysicalDeviceExternalSemaphoreProperties == 0 {
		return false
	}
	info := physicalDeviceExternalSemaphoreInfo{sType: stPhysicalDeviceExternalSemaphore, handleType: externalSemaphoreSyncFd}
	props := externalSemaphoreProperties{sType: stExternalSemaphoreProperties}
	call(d.inst.getPhysicalDeviceExternalSemaphoreProperties, phys, uintptr(unsafe.Pointer(&info)), uintptr(unsafe.Pointer(&props)))
	const both = externalSemaphoreExportable | externalSemaphoreImportable
	return props.features&both == both
}

// newSemaphore makes a binary semaphore that exports sync files.
func (d *device) newSemaphore() (uintptr, error) {
	ex := exportSemaphoreCreateInfo{sType: stExportSemaphoreCreateInfo, handleTypes: externalSemaphoreSyncFd}
	ci := semaphoreCreateInfo{sType: stSemaphoreCreateInfo, next: unsafe.Pointer(&ex)}
	var s uintptr
	err := check("vkCreateSemaphore", call(d.vk.createSemaphore, d.dev, uintptr(unsafe.Pointer(&ci)), 0, uintptr(unsafe.Pointer(&s))))
	return s, err
}

// exportSyncFile returns a sync file of what s was signaled by, or the
// signal pending, and unsignals s.
func (d *device) exportSyncFile(s uintptr) (int, error) {
	gi := semaphoreGetFdInfo{sType: stSemaphoreGetFdInfo, semaphore: s, handleType: externalSemaphoreSyncFd}
	fd := int32(-1)
	if err := check("vkGetSemaphoreFdKHR", call(d.vk.getSemaphoreFd, d.dev, uintptr(unsafe.Pointer(&gi)), uintptr(unsafe.Pointer(&fd)))); err != nil {
		return -1, err
	}
	return int(fd), nil
}

// importSyncFile has s, which no work in flight uses, signaled when the
// sync file fd signals, for the next wait on it alone. s owns fd then;
// otherwise the caller still does.
func (d *device) importSyncFile(s uintptr, fd int) error {
	ii := importSemaphoreFdInfo{sType: stImportSemaphoreFdInfo, semaphore: s, flags: semaphoreImportTemporary, handleType: externalSemaphoreSyncFd, fd: int32(fd)}
	return check("vkImportSemaphoreFdKHR", call(d.vk.importSemaphoreFd, d.dev, uintptr(unsafe.Pointer(&ii))))
}

// dmabufFences returns a sync file of the fences of the DMA-BUF buf that a
// writer must wait for: those of the toolkit and the compositor reading
// it.
func dmabufFences(buf int) (int, error) {
	a := dmaBufSyncFile{flags: dmaBufSyncWrite, fd: -1}
	if err := ioctl(buf, dmaBufIoctlExportSyncFile, unsafe.Pointer(&a)); err != nil {
		return -1, err
	}
	return int(a.fd), nil
}

// setDMABUFFence has the DMA-BUF buf's readers wait for the sync file fd,
// as for a write. buf does not take fd: the caller closes it.
func setDMABUFFence(buf, fd int) error {
	a := dmaBufSyncFile{flags: dmaBufSyncWrite, fd: int32(fd)}
	return ioctl(buf, dmaBufIoctlImportSyncFile, unsafe.Pointer(&a))
}

func ioctl(fd int, req uintptr, arg unsafe.Pointer) error {
	for {
		_, _, e := syscall.Syscall(syscall.SYS_IOCTL, uintptr(fd), req, uintptr(arg))
		switch e {
		case 0:
			return nil
		case syscall.EINTR, syscall.EAGAIN:
			continue
		}
		return e
	}
}
