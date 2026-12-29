//go:build darwin && !ios

package metal

import (
	"testing"
	"unsafe"

	"github.com/ebitengine/purego"

	"github.com/egoist/mygo/internal/gpu/gputest"
	"github.com/egoist/mygo/internal/scene"
)

// TestDrawsVideoAsTheCPURenderer draws frames of video in NV12 from their
// planes in memory, then from CVPixelBuffers backed by IOSurfaces, which
// the renderer samples where they are, as the shader converts them as
// the CPU renderer does.
func TestDrawsVideoAsTheCPURenderer(t *testing.T) {
	r, err := newRenderer()
	if err != nil {
		unavailable(t, err)
	}
	defer r.Release()
	s := gputest.VideoScene()
	for range 2 {
		for i := range s.Ops {
			s.ImageOf(&s.Ops[i]).Changed()
		}
		pix, err := r.renderOffscreen(s)
		if err != nil {
			t.Fatal(err)
		}
		gputest.Compare(t, "metal-video", pix, s.Width*4, s)
	}
	for i := range s.Ops {
		if tex := r.images[s.ImageOf(&s.Ops[i]).ID()]; tex == nil || tex.chroma == 0 {
			t.Fatal("a frame of video drew from RGBA, not its planes")
		}
	}

	// The same frames in CVPixelBuffers.
	if err := loadCoreVideo(); err != nil {
		t.Fatal(err)
	}
	var bufs []uintptr
	defer func() {
		for _, b := range bufs {
			purego.SyscallN(cfRelease, b)
		}
	}()
	done := map[*scene.Image]bool{}
	for i := range s.Ops {
		img := s.ImageOf(&s.Ops[i])
		if done[img] {
			continue
		}
		done[img] = true
		b := pixelBuffer(t, img)
		bufs = append(bufs, b)
		img.Surface = &scene.Surface{Format: img.Surface.Format, Matrix: img.Surface.Matrix, Native: b, Planes: img.Surface.Planes}
		img.Changed()
	}
	for range 3 {
		pix, err := r.renderOffscreen(s)
		if err != nil {
			t.Fatal(err)
		}
		gputest.Compare(t, "metal-video-iosurface", pix, s.Width*4, s)
		if len(r.video.held[r.inUse]) != 0 {
			t.Fatal("completed offscreen draw retained old video textures")
		}
		for img := range done {
			img.Changed()
		}
	}
	for i := range s.Ops {
		if tex := r.images[s.ImageOf(&s.Ops[i]).ID()]; tex == nil || tex.cv[1] == 0 {
			t.Fatal("a frame in a CVPixelBuffer was not wrapped as textures")
		}
	}
}

// pixelBuffer returns a CVPixelBuffer backed by an IOSurface holding the
// planes of img's surface, in NV12 of the video range ('420v'), as
// AVFoundation's decoders give them.
func pixelBuffer(t *testing.T, img *scene.Image) uintptr {
	cv, err := purego.Dlopen("/System/Library/Frameworks/CoreVideo.framework/CoreVideo", purego.RTLD_GLOBAL|purego.RTLD_NOW)
	if err != nil {
		t.Fatal(err)
	}
	cf, err := purego.Dlopen("/System/Library/Frameworks/CoreFoundation.framework/CoreFoundation", purego.RTLD_GLOBAL|purego.RTLD_NOW)
	if err != nil {
		t.Fatal(err)
	}
	var (
		create     func(alloc uintptr, w, h uint, format uint32, attrs uintptr, out *uintptr) int32
		lock       func(buf uintptr, flags uint64) int32
		unlock     func(buf uintptr, flags uint64) int32
		base       func(buf uintptr, plane uint) unsafe.Pointer
		stride     func(buf uintptr, plane uint) uint
		dictCreate func(alloc uintptr, keys, values *uintptr, n int, kcb, vcb uintptr) uintptr
	)
	purego.RegisterLibFunc(&create, cv, "CVPixelBufferCreate")
	purego.RegisterLibFunc(&lock, cv, "CVPixelBufferLockBaseAddress")
	purego.RegisterLibFunc(&unlock, cv, "CVPixelBufferUnlockBaseAddress")
	purego.RegisterLibFunc(&base, cv, "CVPixelBufferGetBaseAddressOfPlane")
	purego.RegisterLibFunc(&stride, cv, "CVPixelBufferGetBytesPerRowOfPlane")
	purego.RegisterLibFunc(&dictCreate, cf, "CFDictionaryCreate")
	sym := func(h uintptr, name string) uintptr {
		p, err := purego.Dlsym(h, name)
		if err != nil {
			t.Fatal(err)
		}
		return *(*uintptr)(ptr(p))
	}
	keyCB, _ := purego.Dlsym(cf, "kCFTypeDictionaryKeyCallBacks")
	valueCB, _ := purego.Dlsym(cf, "kCFTypeDictionaryValueCallBacks")
	empty := dictCreate(0, nil, nil, 0, keyCB, valueCB)
	defer purego.SyscallN(cfRelease, empty)
	keys := []uintptr{sym(cv, "kCVPixelBufferIOSurfacePropertiesKey"), sym(cv, "kCVPixelBufferMetalCompatibilityKey")}
	values := []uintptr{empty, sym(cf, "kCFBooleanTrue")}
	attrs := dictCreate(0, &keys[0], &values[0], len(keys), keyCB, valueCB)
	defer purego.SyscallN(cfRelease, attrs)
	var buf uintptr
	const format420v = 0x34323076
	if create(0, uint(img.W), uint(img.H), format420v, attrs, &buf) != 0 {
		t.Fatal("cannot create a CVPixelBuffer")
	}
	lock(buf, 0)
	s := img.Surface
	rows := [2]int{img.H, (img.H + 1) / 2}
	widths := [2]int{img.W, 2 * ((img.W + 1) / 2)}
	for p := range 2 {
		dst := unsafe.Slice((*byte)(base(buf, uint(p))), int(stride(buf, uint(p)))*rows[p])
		for y := range rows[p] {
			copy(dst[y*int(stride(buf, uint(p))):][:widths[p]], s.Planes[p].Pix[y*s.Planes[p].Stride:][:widths[p]])
		}
	}
	unlock(buf, 0)
	return buf
}

// A removed video must not keep a full-size IOSurface until the general
// image sweep. An idle window may never draw enough frames to reach it.
func TestVideoTextureRetirement(t *testing.T) {
	f, err := NewFrames()
	if err != nil {
		unavailable(t, err)
	}
	defer f.Release()
	if err := loadCoreVideo(); err != nil {
		t.Fatal(err)
	}
	s := gputest.VideoScene()
	s.Ops = s.Ops[:2]
	for i := range s.Ops {
		img := s.ImageOf(&s.Ops[i])
		b := pixelBuffer(t, img)
		defer purego.SyscallN(cfRelease, b)
		img.Surface.Native = b
	}
	draw := func(s *scene.Scene) {
		t.Helper()
		if err := f.Draw(s); err != nil {
			t.Fatal(err)
		}
	}
	r := f.r
	draw(s)
	a, b := s.ImageOf(&s.Ops[0]).ID(), s.ImageOf(&s.Ops[1]).ID()
	first := r.images[a]
	if first == nil || r.images[b] == nil {
		t.Fatal("missing video textures")
	}
	one := *s
	one.Ops = s.Ops[:1]
	draw(&one)
	if r.images[a] != first || r.images[b] != nil {
		t.Error("did not keep just the visible video")
	}
	if len(r.video.held[r.inUse]) != 2 {
		t.Error("removed NV12 planes must survive until the slot completes")
	}
	// Use the same drain as an idle window, with no following frame to
	// revisit the slots and release any textures left in them.
	pool(func() { r.waitLast(); r.releaseTextures() })
	for i, held := range r.video.held {
		if len(held) != 0 {
			t.Errorf("idle slot %d still holds %d textures", i, len(held))
		}
	}
	if r.video.cache != 0 {
		t.Error("idle renderer still holds the CoreVideo cache")
	}
	draw(s)
	if r.images[a] == nil || r.images[b] == nil {
		t.Fatal("video did not resume after trimming")
	}
}
