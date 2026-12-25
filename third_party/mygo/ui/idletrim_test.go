package ui

import (
	"bytes"
	"testing"

	"github.com/egoist/mygo/internal/platform"
	"github.com/egoist/mygo/internal/scene"
	"github.com/egoist/mygo/internal/surface"
	"github.com/egoist/mygo/internal/text"
)

// trimmingGPU is a GPU renderer that gives back what its frames took
// once its window is idle, as Direct3D 11's does.
type trimmingGPU struct {
	deferringGPU
	trims int
}

func (g *trimmingGPU) TrimIdle() { g.trims++ }

// idleSurface is a surface of a size that hears when the window is idle.
type idleSurface struct {
	sizedSurface
	idles int
}

func (s *idleSurface) Idle() { s.idles++ }

// TestIdleTrims checks that a window whose frames stopped for frameIdle
// has its GPU renderer give back what its frames took and its surface
// give back memory, as it did before 1.0 (#3628): Direct3D 11 frees them
// nowhere else while no frame comes.
func TestIdleTrims(t *testing.T) {
	t.Setenv("MYGO_GPU", "")
	g := &trimmingGPU{}
	newGPU = func(platform.SurfaceNative) (gpuRenderer, error) { return g, nil }
	t.Cleanup(func() { newGPU = newGPURenderer })
	s := &idleSurface{}
	var posted int
	h := &windowHost{conn: &surface.Conn{Surface: s, Post: func(func()) { posted++ }}, shown: true, gpuAsked: true}
	h.e = newEngine(h)
	t.Cleanup(h.detach)
	h.event(platform.SurfaceEvent{Kind: platform.SurfaceFrame})
	if len(g.rendered) != 1 {
		t.Fatalf("rendered %d frames, want 1", len(g.rendered))
	}
	if !h.idleArmed {
		t.Fatal("a frame presented arms no idle timer")
	}
	// The timer fired frameIdle after the frame.
	h.lastPresent = h.lastPresent.Add(-frameIdle)
	h.idle()
	if g.trims != 1 || s.idles != 1 {
		t.Errorf("idle: renderer trimmed %d times, surface told %d times; want 1 each", g.trims, s.idles)
	}
	if h.idleArmed {
		t.Error("idle rearmed with no frame since")
	}
}

// One window goes idle while another has built a frame for a capture
// that its surface has yet to show. The latter must paint again before
// presenting: its glyphs refer to the atlases before they shrank.
func TestIdleShrinksSharedAtlases(t *testing.T) {
	sys := text.New()
	sys.MaskAtlas = scene.NewAtlas(1, 4096, 4096)
	sys.ColorAtlas = scene.NewAtlas(4, 2048, 2048)
	a := newHeldHost(t, false, nil)
	nested := false
	b := newHeldHost(t, false, func(*heldHost) {
		Box().Children(func() { Text("Hello") }).DrawOver(func(*Painter, Rect) {
			nested = true
			a.idle()
		})
	})
	for _, h := range []*heldHost{a, b} {
		h.e.text = sys
		h.conn.Post = nil
		t.Cleanup(h.detach)
	}
	a.frame()
	a.lastPresent = a.lastPresent.Add(-frameIdle)
	b.size()
	_, _, want := b.capture()
	if !nested || !b.unshown {
		t.Fatal("no frame waiting to show after a nested idle")
	}
	if sys.MaskAtlas.W != 4096 || sys.ColorAtlas.W != 2048 {
		t.Fatal("idle moved glyphs during another window's paint")
	}
	a.idle()
	for _, atlas := range []*scene.Atlas{sys.MaskAtlas, sys.ColorAtlas} {
		if len(atlas.Pix) != 4<<20 {
			t.Errorf("idle atlas holds %d bytes, want 4 MiB", len(atlas.Pix))
		}
	}
	b.frame()
	if b.e.atlasesMoved() || b.unshown {
		t.Error("the pending frame was not painted and shown with the smaller atlases")
	}
	if _, _, got := b.capture(); !bytes.Equal(got, want) {
		t.Error("the window's text changed after shrinking the atlases")
	}
}
