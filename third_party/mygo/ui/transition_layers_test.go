package ui

import (
	"runtime"
	"testing"
	"time"
	"weak"

	"github.com/egoist/mygo/internal/scene"
	"github.com/egoist/mygo/style"
)

// A leaving element paints into a layer of its own when what it holds
// overlaps. When its exit ends, the layer's pixels are let go, though the
// window draws no frame after.
func TestExitTransitionReleasesGroupLayer(t *testing.T) {
	row := style.Of(style.Direction(style.Horizontal), style.Padding(6, 12), style.Radius(12), style.Background(style.RGB(251, 235, 225)))
	for _, c := range []struct {
		name      string
		row, page style.Attr
	}{
		// The page fades as it goes, and what it holds overlaps: it
		// paints into a layer of its own.
		{"the page", row, style.Background(style.RGB(255, 255, 255))},
		// The rows of the page fade on their own, and each holds a text
		// over its own background: each paints into a layer of its own.
		{"what is inside it", style.Of(row, style.Opacity(0.5)), style.Attr{}},
	} {
		t.Run(c.name, func(t *testing.T) {
			show := NewSignal(true)
			page := c.page
			page = style.Of(page, Animate(&Transition{Animation: lin100}))
			page = style.Of(page, style.Exit(style.Opacity(0)))
			tt := NewTester(func() {
				Show(show, func() {
					Column().Label("page").Style(page).Children(func() {
						for range 5 {
							Row().Style(c.row).Children(func() {
								Text("the quick brown fox jumps over the lazy dog")
							})
						}
					})
				})
			}, 200, 150)
			id := tt.find("page")
			show.Set(false)
			tt.Frame()
			tt.Advance(34 * time.Millisecond) // halfway through the exit
			pixels := layerPixels(tt, id)
			if pixels.Value() == nil {
				t.Fatal("the leaving page painted no layer")
			}
			settle(tt)
			if tt.e.n(id).flags&flagRemoved == 0 {
				t.Fatal("the page did not go")
			}
			if !released(pixels) {
				t.Error("the pixels of the exit's layer are still held")
			}
			runtime.KeepAlive(tt)
		})
	}
}

// layerPixels returns a weak pointer to the pixels of the layer id, or
// an element inside it, paints into.
func layerPixels(tt *Tester, id nodeID) weak.Pointer[scene.Image] {
	if x := tt.e.ext[id]; x != nil {
		for _, st := range []*effectState{x.more.fading, effectOf(x)} {
			if st != nil && st.img != nil {
				return weak.Make(st.img)
			}
		}
	}
	for c := tt.e.n(id).first; c != 0; c = tt.e.n(c).next {
		if p := layerPixels(tt, c); p.Value() != nil {
			return p
		}
	}
	return weak.Pointer[scene.Image]{}
}

// released reports whether the pixels a weak pointer holds are gone.
func released(pixels weak.Pointer[scene.Image]) bool {
	runtime.GC()
	runtime.GC()
	return pixels.Value() == nil
}

// effectOf returns the layer of an element's effect, if it has one.
func effectOf(x *nodeExt) *effectState {
	st, _ := x.more.fx.(*effectState)
	return st
}
