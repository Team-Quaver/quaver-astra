package ui

import (
	"testing"
	"time"

	"github.com/egoist/mygo/internal/scene"
	"github.com/egoist/mygo/style"
)

// TestOverscrollStretchCachesLayer verifies that Android overscroll stretch
// renders a scroll view's unstretched interior into a temporary GPU layer once,
// composites that single stretched quad across drag and bounce-back frames
// without re-rendering children, redraws when a child updates mid-stretch,
// frees the layer at rest, and falls back cleanly for native holes.
func TestOverscrollStretchCachesLayer(t *testing.T) {
	withOverscroll(t, overscrollStretch)
	accent := NewSignal(style.RGB(200, 40, 40))
	var sv Element
	tt := NewTester(func() {
		sv = ScrollView().Style(style.Width(240), style.Height(300)).Children(func() {
			Column().Children(func() {
				for i := range 12 {
					b := Box().Style(style.Height(60), style.Radius(16), style.Overflow(style.Clip))
					if i == 0 {
						b.Style(style.Background(accent.Get))
					} else {
						b.Style(style.Background(style.RGB(40, 80, 180)))
					}
					b.Children(func() {
						Textf("Card %d", i).Style(style.FontSize(14))
					})
				}
			})
		})
	}, 240, 300)
	defer tt.Close()
	tt.Frame()

	// Pull past the top edge to start Android overscroll stretch.
	tt.FingerDown(Point{120, 50})
	tt.Advance(time.Millisecond)
	tt.FingerMove(Point{120, 60})
	tt.Advance(16 * time.Millisecond)
	tt.FingerMove(Point{120, 140})
	tt.Frame()

	f := tt.e.touch.(*fingers)
	o := f.overOf(sv.id)
	if o == nil || o.over[1] >= 0 || o.layer == nil || !o.layer.drawn || o.layer.img == nil {
		t.Fatalf("expected active stretch layer, got over=%+v", o)
	}
	img := o.layer.img
	layersAfterFirst := tt.Stats().Layers
	if layersAfterFirst != 1 {
		t.Fatalf("first stretch frame rendered %d layers, want 1", layersAfterFirst)
	}

	// Continue dragging: stretch factor changes every frame, layer must NOT redraw.
	for _, y := range []float32{170, 200, 230} {
		tt.Advance(16 * time.Millisecond)
		tt.FingerMove(Point{120, y})
		tt.Frame()
	}
	if got := tt.Stats().Layers; got != layersAfterFirst {
		t.Errorf("continuing stretch drag re-rendered layer %d times, want 0", got-layersAfterFirst)
	}

	// A child changing mid-stretch must redraw the layer and show the new color.
	accent.Set(style.RGB(30, 190, 60))
	tt.Frame()
	if got := tt.Stats().Layers; got != layersAfterFirst+1 {
		t.Errorf("child update mid-stretch rendered %d times, want 1", got-layersAfterFirst)
	}
	px := tt.Image().RGBAAt(120, 30)
	if px.G < 150 || px.R > 80 {
		t.Errorf("mid-stretch child update not visible: pixel at (120,30) = %v, want green", px)
	}
	layersAfterUpdate := tt.Stats().Layers

	// Lift finger and let the spring bounce back: no extra layer renders while springing.
	tt.FingerUp(Point{120, 230})
	for range 3 {
		tt.Advance(16 * time.Millisecond)
	}
	if got := tt.Stats().Layers; got != layersAfterUpdate {
		t.Errorf("bounce-back re-rendered layer %d times, want 0", got-layersAfterUpdate)
	}

	// Settle back to rest: layer is dropped and marked transient so GPU frees its texture.
	for range 80 {
		tt.Advance(16 * time.Millisecond)
	}
	if o := f.overOf(sv.id); o != nil && o.layer != nil {
		t.Errorf("stretch layer was not dropped at rest: %+v", o.layer)
	}
	if !img.Transient {
		t.Error("dropped stretch layer image was not marked Transient")
	}
	// Back at rest, direct painting shows the updated green card cleanly.
	px = tt.Image().RGBAAt(120, 30)
	if px.G < 150 || px.R > 80 {
		t.Errorf("restored direct paint pixel at (120,30) = %v, want green", px)
	}
}

// TestOverscrollStretchHoleFallback checks that a scroll view containing a
// native hole (e.g. an embedded web view) falls back to direct stretched
// painting instead of trapping the hole inside an offscreen layer.
func TestOverscrollStretchHoleFallback(t *testing.T) {
	withOverscroll(t, overscrollStretch)
	var sv Element
	tt := NewTester(func() {
		sv = ScrollView().Style(style.Width(200), style.Height(200)).Children(func() {
			Column().Children(func() {
				Box().Style(style.Width(100), style.Height(400)).Draw(func(p *Painter, box Rect) {
					p.add(scene.Op{Kind: scene.OpHole, Rect: p.snap(Rect{X: box.X, Y: box.Y, W: 80, H: 40})})
				})
			})
		})
	}, 200, 200)
	defer tt.Close()
	tt.Frame()

	tt.FingerDown(Point{100, 50})
	tt.Advance(time.Millisecond)
	tt.FingerMove(Point{100, 60})
	tt.Advance(16 * time.Millisecond)
	tt.FingerMove(Point{100, 160})
	tt.Frame()

	o := tt.e.touch.(*fingers).overOf(sv.id)
	if o == nil || o.layer == nil || !o.layer.apart {
		t.Fatalf("expected hole fallback (apart=true), got %+v", o)
	}
	foundHole := false
	for _, op := range tt.scene().Ops {
		if op.Kind == scene.OpHole && op.Transform.Set {
			foundHole = true
			break
		}
	}
	if !foundHole {
		t.Error("expected stretched OpHole in window scene after fallback")
	}
}
