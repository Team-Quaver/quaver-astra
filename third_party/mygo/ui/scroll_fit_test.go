package ui

import (
	"testing"

	sty "github.com/egoist/mygo/style"
)

// fitPlacer is the scroll guide's: a picture nw×nh in a scroll
// view's child, at zoom, or fitted to the view (zoom 0) up to most
// times its size, centered, a padding of pad around it; shown is the
// scale it shows at.
type fitPlacer struct {
	nw, nh, pad, most float32
	zoom              func() float32
	shown             *Signal[float32]
	pic               *Element
}

func (p fitPlacer) ContentSize() (float32, float32) {
	z := Untrack(p.zoom)
	if z == 0 {
		return 0, 0 // fitted: the view's size, its MinWidth and MinHeight
	}
	return p.nw*z + 2*p.pad, p.nh*z + 2*p.pad
}

func (p fitPlacer) Place(w, h float32) {
	sc := Untrack(p.zoom)
	if sc == 0 {
		sc = min(p.most, (w-2*p.pad)/p.nw, (h-2*p.pad)/p.nh)
	}
	pw, ph := p.nw*sc, p.nh*sc
	p.pic.Place((w-pw)/2, (h-ph)/2, pw, ph)
	p.shown.Set(sc)
}

// A picture fitted to its room, or zoomed in it, with one Placer: on its
// first frame, as it zooms and as the room changes, the scale it shows
// at said in the same frame, without making a node.
func TestAPictureFitsItsRoomWithOnePlacer(t *testing.T) {
	zoom := NewSignal[float32](0)
	shown := NewSignal[float32](0)
	st := NewScrollState()
	var content, pic Element
	tt := NewTester(func() {
		Column().Style(sty.Width(sty.Fill), sty.Height(sty.Fill)).Children(func() {
			Box().Label("says").Style(sty.Position(sty.Absolute), sty.Height(1), sty.Width(func() float32 { return 100 * shown.Get() }))
			ScrollView().Style(sty.Grow(1), sty.Overflow(sty.ScrollBoth)).TrackScroll(st).Children(func() {
				content = Box().Style(sty.MinWidth(sty.Percent(100)), sty.MinHeight(sty.Percent(100)))
				content.Placer(fitPlacer{nw: 1000, nh: 500, pad: 10, most: 1, zoom: zoom.Get, shown: shown, pic: &pic})
				content.Children(func() { pic = Box().Label("pic") })
			})
			Watch(zoom.Get, func(_, _ float32) { content.Relayout() })
		})
	}, 520, 270)
	want := func(when string, r Rect, sc, mx, my float32) {
		t.Helper()
		if got := box(t, tt, "pic"); got != r {
			t.Errorf("%s: the picture is %v, want %v", when, got, r)
		}
		if w := box(t, tt, "says").W; w != 100*sc {
			t.Errorf("%s: it says it shows at %v, want %v", when, w/100, sc)
		}
		if st.MaxX() != mx || st.MaxY() != my {
			t.Errorf("%s: it scrolls to %v, %v, want %v, %v", when, st.MaxX(), st.MaxY(), mx, my)
		}
	}
	want("first frame", Rect{10, 10, 500, 250}, 0.5, 0, 0)
	made, frames := tt.Stats().Made, tt.Stats().Frames
	zoom.Set(1)
	tt.Frame()
	want("at 100%", Rect{10, 10, 1000, 500}, 1, 500, 250)
	zoom.Set(0)
	tt.Frame()
	want("fitted again", Rect{10, 10, 500, 250}, 0.5, 0, 0)
	tt.Resize(1020, 520)
	want("fitted in a larger room", Rect{10, 10, 1000, 500}, 1, 0, 0)
	tt.Resize(2020, 1020)
	// Up to most, centered in the room.
	want("in a room larger than it", Rect{510, 260, 1000, 500}, 1, 0, 0)
	if n := tt.Stats().Made - made; n != 0 {
		t.Errorf("made %d nodes", n)
	}
	if n := tt.Stats().Frames - frames; n != 4 {
		t.Errorf("four changes took %d frames", n)
	}
}
