package ui

import (
	"runtime"
	"testing"
	"time"
	"weak"

	"github.com/egoist/mygo/internal/scene"
)

// A leaving element paints into a layer of its own when what it holds
// overlaps, and the layer is a buffer as large as the window. When its
// exit ends, the copy of the element stays in the frame before, and with
// it the pixels of the layer, for as long as the window draws no frame.
func TestExitTransitionReleasesGroupLayer(t *testing.T) {
	t.Run("the copy", func(t *testing.T) {
		show := true
		// The copy of the page fades as it goes, and what the page holds
		// overlaps: it paints into a layer of its own.
		tt, now := clockTester(func(c *context) {
			if !show {
				return
			}
			coreBox(c).Key("page").Transition(ElementTransition{Exit: &Motion{}, Duration: 100 * time.Millisecond}).
				Background(RGB(255, 255, 255)).Children(func() {
				for range 5 {
					coreRow(c).Padding(6, 12).Radius(12).Background(RGB(251, 235, 225)).Children(func() {
						coreText(c, "the quick brown fox jumps over the lazy dog")
					})
				}
			})
		}, 200, 150)
		show = false
		tt.Frame()
		// Halfway through the exit, the copy fades.
		*now = now.Add(50 * time.Millisecond)
		tt.Frame()
		pixels := exitLayerPixels(tt, true)
		if pixels.Value() == nil {
			t.Fatal("the copy of the leaving element painted no layer")
		}
		// The exit ends.
		*now = now.Add(100 * time.Millisecond)
		tt.Frame()
		if n := len(tt.rt.trans); n != 0 {
			t.Errorf("%d transitions kept after the exit ended", n)
		}
		if !released(pixels) {
			t.Error("the pixels of the exit's layer are still held")
		}
		runtime.KeepAlive(tt)
	})
	t.Run("what is inside it", func(t *testing.T) {
		show := true
		// The rows of the page fade on their own, and each holds a text
		// over its own background: each paints into a layer of its own.
		tt, now := clockTester(func(c *context) {
			if !show {
				return
			}
			coreBox(c).Key("page").Transition(ElementTransition{Exit: &Motion{}, Duration: 100 * time.Millisecond}).Children(func() {
				for range 5 {
					coreRow(c).Padding(6, 12).Radius(12).Opacity(0.5).Background(RGB(251, 235, 225)).Children(func() {
						coreText(c, "the quick brown fox jumps over the lazy dog")
					})
				}
			})
		}, 200, 150)
		show = false
		tt.Frame()
		*now = now.Add(50 * time.Millisecond)
		tt.Frame()
		pixels := exitLayerPixels(tt, false)
		if pixels.Value() == nil {
			t.Fatal("what is inside the copy painted no layer")
		}
		*now = now.Add(100 * time.Millisecond)
		tt.Frame()
		if !released(pixels) {
			t.Error("the pixels of the exit's layer are still held")
		}
		runtime.KeepAlive(tt)
	})
}

// exitLayerPixels returns a weak pointer to the pixels of the layer the
// copy of a leaving element paints into, if it paints into one. Without
// its own, the layer of what is inside the copy is looked for.
func exitLayerPixels(tt *Tester, own bool) weak.Pointer[scene.Image] {
	for _, r := range tt.rt.trans {
		if r.ghost == nil {
			continue
		}
		if img := layerImage(r.ghost, own); img != nil {
			return weak.Make(img)
		}
	}
	return weak.Pointer[scene.Image]{}
}

// layerImage returns the image of the layer e painted into, or of the
// layer of what is inside e, if any holds one.
func layerImage(e *node, own bool) *scene.Image {
	if own && e.st.effectLayer != nil {
		return e.st.effectLayer.img
	}
	for c := e.first; c != nil; c = c.next {
		if img := layerImage(c, true); img != nil {
			return img
		}
	}
	return nil
}

// released reports whether the pixels a weak pointer holds are gone.
func released(pixels weak.Pointer[scene.Image]) bool {
	runtime.GC()
	runtime.GC()
	return pixels.Value() == nil
}
