package ui

import (
	"testing"

	sty "github.com/egoist/mygo/style"
)

// sizedPlacer is a Placer as large as its fields say, which places its
// one child, if any, over all of it.
type sizedPlacer struct {
	w, h   *float32
	kid    *Element
	places *int
}

func (p sizedPlacer) ContentSize() (float32, float32) { return *p.w, *p.h }
func (p sizedPlacer) Place(w, h float32) {
	*p.places++
	if p.kid != nil {
		p.kid.Place(0, 0, w, h)
	}
}

// Relayout measures an element with a Placer again: a content that grew
// wider, or higher, or both, sizes the element sized by it in the frame
// Relayout asks for, in a scroll view that then scrolls over all of it.
func TestRelayoutMeasuresAPlacerAgain(t *testing.T) {
	cw, ch := float32(100), float32(50)
	places := 0
	var el, kid Element
	st := NewScrollState()
	tt := NewTester(func() {
		Column().Style(sty.Width(600), sty.Height(400)).Children(func() {
			ScrollView().Style(sty.Overflow(sty.ScrollBoth), sty.Grow(1)).TrackScroll(st).Children(func() {
				el = Box().Label("content")
				el.Placer(sizedPlacer{w: &cw, h: &ch, kid: &kid, places: &places})
				el.Children(func() { kid = Box().Label("kid") })
			})
		})
	}, 600, 400)
	want := func(when string, w, h float32) {
		t.Helper()
		if r := box(t, tt, "content"); r.W != w || r.H != h {
			t.Errorf("%s: the content is %v×%v, want %v×%v", when, r.W, r.H, w, h)
		}
		if r := box(t, tt, "kid"); r.W != w || r.H != h {
			t.Errorf("%s: what it placed is %v×%v, want %v×%v", when, r.W, r.H, w, h)
		}
		if mx, my := st.MaxX(), st.MaxY(); mx != max(w-600, 0) || my != max(h-400, 0) {
			t.Errorf("%s: it scrolls to %v, %v, want %v, %v", when, mx, my, max(w-600, 0), max(h-400, 0))
		}
	}
	want("first frame", 100, 50)

	for _, c := range []struct {
		name string
		w, h float32
	}{
		{"wider only", 900, 50},
		{"higher only", 900, 700},
		{"narrower and lower", 200, 80},
	} {
		frames := tt.Stats().Frames
		places = 0
		cw, ch = c.w, c.h
		el.Relayout()
		tt.Frame()
		want(c.name, c.w, c.h)
		if n := tt.Stats().Frames - frames; n != 1 {
			t.Errorf("%s: took %d frames, want 1", c.name, n)
		}
		// Placed at the size it had, which tells it changed, then at the
		// new one.
		if places != 2 {
			t.Errorf("%s: placed %d times, want 2", c.name, places)
		}
	}

	// A Relayout that changes no size places again, and lays nothing
	// else out.
	places = 0
	arranged := tt.Stats().Arranged
	el.Relayout()
	tt.Frame()
	if places != 1 {
		t.Errorf("a Relayout of the same size placed %d times, want 1", places)
	}
	if n := tt.Stats().Arranged - arranged; n > 2 {
		t.Errorf("a Relayout of the same size arranged %d nodes, want the element and its child", n)
	}
}

// An element with a Placer whose width is its own does not lay out again
// when its content's width changes.
func TestRelayoutOfAFixedWidthPlacesOnly(t *testing.T) {
	cw, ch := float32(100), float32(50)
	places := 0
	var el Element
	tt := NewTester(func() {
		Row().Style(sty.Width(600), sty.Height(400), sty.Align(sty.Start)).Children(func() {
			el = Box().Label("fixed").Style(sty.Width(300))
			el.Placer(sizedPlacer{w: &cw, h: &ch, places: &places})
		})
	}, 600, 400)
	places = 0
	measured := tt.Stats().Measured
	cw = 500
	el.Relayout()
	tt.Frame()
	if r := box(t, tt, "fixed"); r.W != 300 || r.H != 50 {
		t.Errorf("the element is %v×%v, want 300×50", r.W, r.H)
	}
	if places != 1 {
		t.Errorf("placed %d times, want 1", places)
	}
	if n := tt.Stats().Measured - measured; n != 0 {
		t.Errorf("measured %d nodes, want none", n)
	}
}
