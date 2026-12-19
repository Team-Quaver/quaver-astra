//go:build darwin && !ios

package metal

import (
	"runtime"
	"testing"

	"github.com/egoist/mygo/internal/scene"
)

// TestCanvasTexturePooling verifies that sweeping a transient canvas recycles
// its Metal render-target texture for the next canvas of the same dimensions
// instead of destroying and reallocating it.
func TestCanvasTexturePooling(t *testing.T) {
	r, err := newRenderer()
	if err != nil {
		t.Skip("no Metal:", err)
	}
	defer r.Release()

	c1 := scene.NewCanvas(128, 128)
	c1.Transient = true
	s := &scene.Scene{Width: 128, Height: 128, Canvases: []*scene.Image{c1}}
	if _, err := r.renderOffscreen(s); err != nil {
		t.Fatal(err)
	}
	tex1 := r.canvases[c1.ID()].tex
	if tex1 == 0 {
		t.Fatal("first canvas has no texture")
	}

	// Next frame without c1: sweep moves c1's render target into canvasPool.
	r.frame++
	r.sweep()
	if r.canvases[c1.ID()] != nil {
		t.Fatal("transient canvas still active after sweep")
	}
	if len(r.canvasPool) != 1 {
		t.Fatalf("canvasPool len = %d, want 1", len(r.canvasPool))
	}

	// A new canvas of the same size reuses tex1 directly.
	c2 := scene.NewCanvas(128, 128)
	c2.Transient = true
	s2 := &scene.Scene{Width: 128, Height: 128, Canvases: []*scene.Image{c2}}
	if _, err := r.renderOffscreen(s2); err != nil {
		t.Fatal(err)
	}
	tex2 := r.canvases[c2.ID()].tex
	if tex2 != tex1 {
		t.Fatalf("reused texture = %#x, want %#x", tex2, tex1)
	}
	runtime.KeepAlive(c1)
	runtime.KeepAlive(c2)

	// A pooled target no canvas takes goes at the sweep after.
	r.frame++
	r.sweep()
	if len(r.canvasPool) != 1 {
		t.Fatalf("canvasPool len = %d after c2 went, want 1", len(r.canvasPool))
	}
	r.frame += sweepEvery
	r.sweep()
	if len(r.canvasPool) != 0 {
		t.Fatalf("canvasPool len = %d a sweep later, want 0", len(r.canvasPool))
	}
}
