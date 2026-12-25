//go:build darwin

package video

import (
	"errors"
	"runtime"
	"sync"
	"unsafe"

	"github.com/ebitengine/purego"

	"github.com/egoist/mygo/internal/scene"
	"github.com/egoist/mygo/ui"
)

// On Apple's systems, a decoder leaves each picture in a CVPixelBuffer,
// in NV12 or BGRA backed by an IOSurface, which the Metal renderer wraps
// as textures without a copy: PicturePixelBuffer hands them over, binding
// CoreVideo alone. A plugin that imports it for this constructor needs
// neither AVFoundation nor the system's whole player.

var (
	cvOnce sync.Once
	cvErr  error

	// CoreVideo's functions and constants, which the AVFoundation engine
	// shares.
	cvBufferRelease                        func(buf uintptr)
	cvBufferRetain                         func(buf uintptr) uintptr
	cvBufferGetAttachment                  func(buf, key, mode uintptr) uintptr
	cvImageBufferGetDisplaySize            func(buf uintptr) cgSize
	cvPixelBufferGetWidth                  func(buf uintptr) uint
	cvPixelBufferGetHeight                 func(buf uintptr) uint
	cvPixelBufferGetPixelFormat            func(buf uintptr) uint32
	cvPixelBufferLock                      func(buf uintptr, flags uint64) int32
	cvPixelBufferUnlock                    func(buf uintptr, flags uint64) int32
	cvPixelBufferPlaneBase                 func(buf uintptr, plane uint) unsafe.Pointer
	cvPixelBufferPlaneStride               func(buf uintptr, plane uint) uint
	cfEqual                                func(a, b uintptr) bool
	cvMatrixKey                            uintptr
	cvMatrix709, cvMatrix601, cvMatrix2020 uintptr
)

// The pixel formats PicturePixelBuffer takes, and the matrices samples of
// video's range name.
const (
	cvPixelFormat420v = 0x34323076 // kCVPixelFormatType_420YpCbCr8BiPlanarVideoRange
	cvPixelFormat420f = 0x34323066 // kCVPixelFormatType_420YpCbCr8BiPlanarFullRange
	cvPixelFormatBGRA = 0x42475241 // kCVPixelFormatType_32BGRA
)

// loadCoreVideo binds CoreVideo's functions that read a pixel buffer's
// planes, and nothing of AVFoundation's.
func loadCoreVideo() error {
	cvOnce.Do(func() {
		defer func() {
			if v := recover(); v != nil {
				cvErr = errors.Join(ErrUnsupported, errors.New("video: CoreVideo: "+toString(v)))
			}
		}()
		open := func(path string) uintptr {
			h, err := purego.Dlopen(path, purego.RTLD_GLOBAL|purego.RTLD_NOW)
			if err != nil {
				panic(err)
			}
			return h
		}
		cv := open("/System/Library/Frameworks/CoreVideo.framework/CoreVideo")
		cf := open("/System/Library/Frameworks/CoreFoundation.framework/CoreFoundation")
		purego.RegisterLibFunc(&cvBufferRelease, cv, "CVBufferRelease")
		purego.RegisterLibFunc(&cvBufferRetain, cv, "CVBufferRetain")
		purego.RegisterLibFunc(&cvBufferGetAttachment, cv, "CVBufferGetAttachment")
		purego.RegisterLibFunc(&cvImageBufferGetDisplaySize, cv, "CVImageBufferGetDisplaySize")
		purego.RegisterLibFunc(&cvPixelBufferGetWidth, cv, "CVPixelBufferGetWidth")
		purego.RegisterLibFunc(&cvPixelBufferGetHeight, cv, "CVPixelBufferGetHeight")
		purego.RegisterLibFunc(&cvPixelBufferGetPixelFormat, cv, "CVPixelBufferGetPixelFormatType")
		purego.RegisterLibFunc(&cvPixelBufferLock, cv, "CVPixelBufferLockBaseAddress")
		purego.RegisterLibFunc(&cvPixelBufferUnlock, cv, "CVPixelBufferUnlockBaseAddress")
		purego.RegisterLibFunc(&cvPixelBufferPlaneBase, cv, "CVPixelBufferGetBaseAddressOfPlane")
		purego.RegisterLibFunc(&cvPixelBufferPlaneStride, cv, "CVPixelBufferGetBytesPerRowOfPlane")
		purego.RegisterLibFunc(&cfEqual, cf, "CFEqual")
		constant := func(name string) uintptr {
			p, err := purego.Dlsym(cv, name)
			if err != nil {
				panic(err)
			}
			return *(*uintptr)(cptr(p))
		}
		cvMatrixKey = constant("kCVImageBufferYCbCrMatrixKey")
		cvMatrix709 = constant("kCVImageBufferYCbCrMatrix_ITU_R_709_2")
		cvMatrix601 = constant("kCVImageBufferYCbCrMatrix_ITU_R_601_4")
		cvMatrix2020 = constant("kCVImageBufferYCbCrMatrix_ITU_R_2020")
	})
	return cvErr
}

// PicturePixelBuffer returns a picture of a CVPixelBufferRef, a frame a
// decoder left on an IOSurface, which the Metal renderer draws without a
// copy: NV12 for kCVPixelFormatType_420YpCbCr8BiPlanarVideoRange and its
// full-range variant, BGRA for kCVPixelFormatType_32BGRA.
//
// It retains the buffer, so the engine may release its own reference
// right away; the picture releases it once no renderer draws it any
// more. A buffer in another format, or 0, gives an empty picture.
func PicturePixelBuffer(buf uintptr) ui.VideoPicture {
	if buf == 0 || loadCoreVideo() != nil || cvBufferRetain(buf) == 0 {
		return ui.VideoPicture{}
	}
	w, h := int(cvPixelBufferGetWidth(buf)), int(cvPixelBufferGetHeight(buf))
	// Its size in square pixels, which its aspect ratio attachment gives,
	// fits the picture in its box.
	size := cvImageBufferGetDisplaySize(buf)
	s := &scene.Surface{Native: buf, DisplaySize: [2]float32{float32(size.W), float32(size.H)}}
	switch cvPixelBufferGetPixelFormat(buf) {
	case cvPixelFormat420v, cvPixelFormat420f:
		s.Format = scene.SurfaceNV12
		s.Matrix = matrixOf(buf)
		if cvPixelBufferGetPixelFormat(buf) == cvPixelFormat420f {
			s.Matrix += scene.FullRange
		}
	case cvPixelFormatBGRA:
		s.Format = scene.SurfaceBGRA
	default:
		cvBufferRelease(buf)
		return ui.VideoPicture{}
	}
	if w <= 0 || h <= 0 {
		cvBufferRelease(buf)
		return ui.VideoPicture{}
	}
	runtime.AddCleanup(s, func(b uintptr) { cvBufferRelease(b) }, buf)
	return picture(s, w, h, func(dst []byte) []byte { return pixelBufferPixels(s, dst, w, h) })
}

// matrixOf is the YUV matrix a pixel buffer's attachment says, or
// for none that of its size.
func matrixOf(buf uintptr) scene.YUVMatrix {
	if m := cvBufferGetAttachment(buf, cvMatrixKey, 0); m != 0 {
		switch {
		case cfEqual(m, cvMatrix709):
			return scene.BT709
		case cfEqual(m, cvMatrix601):
			return scene.BT601
		case cfEqual(m, cvMatrix2020):
			return scene.BT2020
		}
	}
	if cvPixelBufferGetHeight(buf) >= 720 {
		return scene.BT709
	}
	return scene.BT601
}

// pixelBufferPixels converts a surface's pixel buffer to premultiplied
// RGBA, for the CPU renderer, captures and smaller levels, reading its
// planes in memory.
func pixelBufferPixels(s *scene.Surface, dst []byte, w, h int) []byte {
	buf := s.Native
	if buf == 0 || cvPixelBufferLock(buf, 1) != 0 { // kCVPixelBufferLock_ReadOnly
		return nil
	}
	defer cvPixelBufferUnlock(buf, 1)
	planes := scene.Surface{Format: s.Format, Matrix: s.Matrix}
	if s.Format == scene.SurfaceNV12 {
		rows := [2]int{h, (h + 1) / 2}
		for p := range 2 {
			base, stride := cvPixelBufferPlaneBase(buf, uint(p)), int(cvPixelBufferPlaneStride(buf, uint(p)))
			if base == nil {
				return nil
			}
			planes.Planes[p] = scene.Plane{Pix: unsafe.Slice((*byte)(base), stride*rows[p]), Stride: stride}
		}
	} else {
		base, stride := cvPixelBufferPlaneBase(buf, 0), int(cvPixelBufferPlaneStride(buf, 0))
		if base == nil {
			return nil
		}
		planes.Planes[0] = scene.Plane{Pix: unsafe.Slice((*byte)(base), stride*h), Stride: stride}
	}
	return planes.RGBA(dst, w, h)
}
