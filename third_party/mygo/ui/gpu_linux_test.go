//go:build linux && !android && (amd64 || arm64 || loong64)

package ui

import (
	"image"
	"strings"
	"testing"

	"github.com/egoist/mygo/internal/gpu/gputest"
	"github.com/egoist/mygo/internal/platform"
	"github.com/egoist/mygo/internal/scene"
	"github.com/egoist/mygo/internal/surface"
)

// dmabufSurface is GTK 4's surface for tests: it shows DMA-BUFs of the
// formats it takes, and frames in memory, of which it keeps the pixels.
type dmabufSurface struct {
	platform.Surface
	formats   []platform.DMABUFFormat
	presented int
	pix       []byte
	w, h      int
}

func (s *dmabufSurface) RequestFrame()                          {}
func (s *dmabufSurface) Native() platform.SurfaceNative         { return platform.SurfaceNative{DMABUF: s} }
func (s *dmabufSurface) DMABUFFormats() []platform.DMABUFFormat { return s.formats }
func (s *dmabufSurface) PresentDMABUF(platform.DMABUF, []image.Rectangle, func()) bool {
	s.presented++
	return true
}

func (s *dmabufSurface) PresentDamage(pix []byte, stride, w, h int, damage []image.Rectangle) {
	if s.w != w || s.h != h {
		s.pix, s.w, s.h = make([]byte, w*h*4), w, h
	}
	for _, r := range damage {
		for y := r.Min.Y; y < r.Max.Y; y++ {
			copy(s.pix[(y*w+r.Min.X)*4:(y*w+r.Max.X)*4], pix[y*stride+r.Min.X*4:])
		}
	}
}

// gpuHost returns a window's host on s with its GPU renderer, or skips t
// where Vulkan has no device on a GPU.
func gpuHost(t *testing.T, s platform.Surface) *windowHost {
	t.Helper()
	t.Setenv("MYGO_GPU", "")
	h := &windowHost{conn: &surface.Conn{Surface: s}, shown: true, last: &scene.Scene{}}
	h.e = newEngine(h)
	h.makeGPU()
	if h.gpu == nil {
		t.Skip("no Vulkan device on a GPU")
	}
	t.Cleanup(func() { h.gpu.Release() })
	return h
}

// TestVulkanFramesInMemory draws frames with Vulkan for a surface that
// takes none of the DMA-BUFs the device draws, which then get the pixels
// in memory, as the CPU renderer draws them.
func TestVulkanFramesInMemory(t *testing.T) {
	s := &dmabufSurface{}
	h := gpuHost(t, s)
	sc := gputest.CardsScene(320, 240)
	for frame := range 2 {
		if frame == 1 {
			sc.Ops[len(sc.Ops)-1].Color.R += 40
		}
		if !h.render(sc) {
			t.Fatal("the frame was not drawn on the GPU")
		}
		gputest.Compare(t, "ui-vulkan-memory", s.pix, sc.Width*4, sc)
	}
	if s.presented != 0 {
		t.Errorf("%d DMA-BUFs presented", s.presented)
	}
	if path := h.framePath(); !strings.Contains(path, "memory") {
		t.Errorf("frame path %q", path)
	}
}

// TestVulkanFramesInDMABUFs draws frames with Vulkan for a surface that
// takes DMA-BUFs of linear BGRA, as every driver draws.
func TestVulkanFramesInDMABUFs(t *testing.T) {
	s := &dmabufSurface{formats: []platform.DMABUFFormat{{Fourcc: 0x34325241, Modifier: 0}}}
	h := gpuHost(t, s)
	if !h.render(gputest.CardsScene(320, 240)) {
		t.Fatal("the frame was not drawn on the GPU")
	}
	if s.presented == 0 {
		t.Skipf("the device draws no linear DMA-BUF: %s", h.framePath())
	}
	if path := h.framePath(); !strings.Contains(path, "DMA-BUFs AR24") {
		t.Errorf("frame path %q", path)
	}
}
