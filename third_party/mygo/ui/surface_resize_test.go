package ui

import (
	"slices"
	"testing"

	"github.com/egoist/mygo/internal/platform"
	"github.com/egoist/mygo/internal/scene"
	"github.com/egoist/mygo/internal/surface"
	"github.com/egoist/mygo/style"
)

// resizableSurface is a surface whose size a test sets, as native layout
// resizes a window's, and that counts the frames asked for.
type resizableSurface struct {
	platform.Surface
	w, h, scale float64
	asked       int
}

func (s *resizableSurface) Size() (float64, float64, float64) { return s.w, s.h, s.scale }
func (s *resizableSurface) RequestFrame()                     { s.asked++ }
func (s *resizableSurface) SetCursor(platform.Cursor)         {}
func (s *resizableSurface) Native() platform.SurfaceNative {
	return platform.SurfaceNative{HWND: 1}
}

// recordingGPU is a GPU renderer that keeps the scenes it renders.
type recordingGPU struct{ rendered []*scene.Scene }

func (g *recordingGPU) Render(s *scene.Scene) error {
	g.rendered = append(g.rendered, s)
	return nil
}
func (g *recordingGPU) Release() {}

// resizeHost is a window's host on a resizableSurface, drawing with a
// recordingGPU.
func resizeHost(t *testing.T, view func()) (*windowHost, *resizableSurface, *recordingGPU) {
	t.Setenv("MYGO_GPU", "")
	g := &recordingGPU{}
	newGPU = func(platform.SurfaceNative) (gpuRenderer, error) { return g, nil }
	t.Cleanup(func() { newGPU = newGPURenderer })
	s := &resizableSurface{w: 300, h: 200, scale: 1}
	h := &windowHost{conn: &surface.Conn{Surface: s}, shown: true, gpuAsked: true, view: view}
	h.e = newEngine(h)
	return h, s, g
}

// Moving to another display can change both the scale and the size in
// DIPs. A binding sees them together, even if the pixel size stays put.
func TestSurfaceResizeScale(t *testing.T) {
	type sample struct {
		size  Size
		scale float32
	}
	var seen []sample
	h, s, _ := resizeHost(t, func() {
		size, scale := Current().Size(), Current().Scale()
		Effect(func() { seen = append(seen, sample{size.Get(), scale.Get()}) })
		Box()
	})
	s.scale = 1.5
	h.size()
	h.event(platform.SurfaceEvent{Kind: platform.SurfaceFrame})
	s.asked = 0
	s.w, s.h, s.scale = 225, 150, 2
	h.event(platform.SurfaceEvent{Kind: platform.SurfaceResize})
	if s.asked == 0 {
		t.Fatal("moving to another display asked for no frame")
	}
	h.event(platform.SurfaceEvent{Kind: platform.SurfaceFrame})
	// A frame also picks up a change of scale without a resize event.
	s.scale = 1.25
	h.event(platform.SurfaceEvent{Kind: platform.SurfaceFrame})
	want := []sample{{Size{300, 200}, 1.5}, {Size{225, 150}, 2}, {Size{225, 150}, 1.25}}
	if !slices.Equal(seen, want) {
		t.Fatalf("size and scale: got %v, want %v", seen, want)
	}
}

// TestResizeDuringBuildUsesCurrentSurface: a surface resized as the view
// is made, or as a binding runs, as native layout resizes a window that
// fits what it shows, draws the frame that follows at its new size, not a
// frame later that catches up.
func TestResizeDuringBuildUsesCurrentSurface(t *testing.T) {
	size := NewSignal([2]float64{300, 200})
	var s *resizableSurface
	h, s, g := resizeHost(t, func() {
		Column().Style(style.Dynamic(func() style.Attr {
			v := size.Get()
			s.w, s.h = v[0], v[1]
			return style.Of(style.Width(float32(v[0])), style.Height(float32(v[1])), style.Background(style.RGB(255, 255, 255)))
		}))
	})
	for _, v := range [][2]float64{{300, 200}, {300, 400}, {300, 160}, {380, 260}} {
		size.Set(v)
		h.event(platform.SurfaceEvent{Kind: platform.SurfaceFrame})
		last := g.rendered[len(g.rendered)-1]
		if last.Width != int(v[0]) || last.Height != int(v[1]) {
			t.Fatalf("rendered %dx%d for a surface of %vx%v", last.Width, last.Height, v[0], v[1])
		}
	}
}

// TestSurfaceResizeDuringFrameSchedulesRelayout: native layout resizing
// the surface during the frame drawing asks for another frame, which lays
// out at the new size and asks for none after it.
func TestSurfaceResizeDuringFrameSchedulesRelayout(t *testing.T) {
	resize := false
	var h *windowHost
	var s *resizableSurface
	h, s, g := resizeHost(t, func() {
		Box().Style(style.Width(style.Fill), style.Height(style.Fill)).Draw(func(p *Painter, r Rect) {
			if resize {
				resize = false
				s.w = 340
				h.event(platform.SurfaceEvent{Kind: platform.SurfaceResize})
			}
		})
	})
	h.event(platform.SurfaceEvent{Kind: platform.SurfaceFrame})
	resize = true
	h.e.markAll(dirtyPaint)
	s.asked = 0
	h.event(platform.SurfaceEvent{Kind: platform.SurfaceFrame})
	if s.asked == 0 {
		t.Fatal("a surface resized during a frame asked for no frame after it")
	}
	s.asked = 0
	h.event(platform.SurfaceEvent{Kind: platform.SurfaceFrame})
	if last := g.rendered[len(g.rendered)-1]; last.Width != 340 || h.e.laidW != 340 {
		t.Fatalf("the frame after the resize rendered %d wide, laid out %v", last.Width, h.e.laidW)
	}
	if s.asked != 0 {
		t.Errorf("the frame at the new size asked for %d more", s.asked)
	}
}

// TestSurfaceResizeRelayoutWithoutPointer: a surface resized between
// frames, with no input, asks for a frame, which lays out at the new
// size.
func TestSurfaceResizeRelayoutWithoutPointer(t *testing.T) {
	h, s, g := resizeHost(t, func() { Box().Style(style.Width(style.Fill), style.Height(style.Fill)) })
	h.event(platform.SurfaceEvent{Kind: platform.SurfaceFrame})
	s.asked = 0
	s.w = 340
	h.event(platform.SurfaceEvent{Kind: platform.SurfaceResize})
	if s.asked == 0 {
		t.Fatal("a surface resized asked for no frame")
	}
	s.asked = 0
	h.event(platform.SurfaceEvent{Kind: platform.SurfaceFrame})
	if last := g.rendered[len(g.rendered)-1]; last.Width != 340 || h.e.laidW != 340 {
		t.Fatalf("the frame after the resize rendered %d wide, laid out %v", last.Width, h.e.laidW)
	}
	if s.asked != 0 {
		t.Errorf("the frame at the new size asked for %d more", s.asked)
	}
}
