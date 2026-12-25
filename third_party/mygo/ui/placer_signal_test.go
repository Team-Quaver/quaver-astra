package ui

import (
	"testing"

	sty "github.com/egoist/mygo/style"
)

// placeFunc is a Placer whose Place is a function, with no content size
// of its own.
type placeFunc func(w, h float32)

func (p placeFunc) ContentSize() (float32, float32) { return 0, 0 }
func (p placeFunc) Place(w, h float32)              { p(w, h) }

// A signal a Placer's Place sets lays out what reads it in the frame that
// placed it: inside the element, which places again, as outside it.
func TestPlaceSetsASignalInTheSameFrame(t *testing.T) {
	type size struct{ W, H float32 }
	room := NewSignal(size{})
	places := 0
	var kid Element
	tt := NewTester(func() {
		Column().Style(sty.Width(sty.Fill), sty.Height(sty.Fill)).Children(func() {
			Box().Label("outside").Style(sty.Height(10), sty.Width(func() float32 { return room.Get().W / 4 }))
			r := Box().Style(sty.Grow(1), sty.Width(sty.Fill))
			r.Placer(placeFunc(func(w, h float32) {
				places++
				room.Set(size{w, h})
				kid.Place(0, 0, w, h)
			}))
			r.Children(func() {
				kid = Column().Style(sty.Align(sty.Center)).Children(func() {
					Box().Label("inside").Style(sty.Width(func() float32 { return room.Get().W / 2 }), sty.Height(10))
				})
			})
		})
	}, 400, 300)
	want := func(when string, w float32) {
		t.Helper()
		if r := box(t, tt, "inside"); r.W != w/2 || r.X != w/4 {
			t.Errorf("%s: inside is %v, want %v wide at %v", when, r, w/2, w/4)
		}
		if r := box(t, tt, "outside"); r.W != w/4 {
			t.Errorf("%s: outside is %v wide, want %v", when, r.W, w/4)
		}
	}
	want("first frame", 400)
	if places != 2 {
		t.Errorf("the first frame placed %d times, want 2: once, and again for what the signal changed inside", places)
	}

	frames, made := tt.Stats().Frames, tt.Stats().Made
	places = 0
	tt.Resize(600, 300)
	want("the frame of a resize", 600)
	if n := tt.Stats().Frames - frames; n != 1 {
		t.Errorf("a resize took %d frames, want 1", n)
	}
	if places != 2 {
		t.Errorf("a resize placed %d times, want 2", places)
	}

	// Nothing changed: the signal set to what it was wakes nothing, and
	// nothing places again.
	places = 0
	tt.Frame()
	want("a frame after", 600)
	if places != 0 {
		t.Errorf("a frame with nothing to do placed %d times", places)
	}
	if n := tt.Stats().Made - made; n != 0 {
		t.Errorf("made %d nodes", n)
	}
}
