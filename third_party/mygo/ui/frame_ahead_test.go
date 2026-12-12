package ui

import (
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/internal/platform"
	"github.com/egoist/mygo/internal/scene"
	"github.com/egoist/mygo/style"
)

// aheadTestHost is a Tester's host that may ask for frames ahead, as
// Android's surface does (platform.FrameAheadSurface), and logs the frames
// asked for and presented, in order.
type aheadTestHost struct {
	*testHost
	ahead bool
	log   []byte // 'r' for a frame asked for, 'p' for one presented
}

func (h *aheadTestHost) frameAhead() bool { return h.ahead }

func (h *aheadTestHost) requestFrame() {
	h.log = append(h.log, 'r')
	h.testHost.requestFrame()
}

func (h *aheadTestHost) present(s *scene.Scene) {
	h.log = append(h.log, 'p')
	h.testHost.present(s)
}

// aheadTester runs view under a host asking for frames ahead, or not.
func aheadTester(ahead bool, view func()) (*Tester, *aheadTestHost) {
	tt := NewTester(view, 200, 200)
	h := &aheadTestHost{testHost: tt.h, ahead: ahead}
	tt.e.host = h
	return tt, h
}

// scrollAhead is a scroll container a wheel's notch glides in.
func scrollAhead() {
	ScrollView().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
		Box().Style(style.Height(5000), style.Width(style.Fill))
	})
}

// TestFrameAhead checks that a frame asks for the next as it starts, before
// it presents, only while the view moves and only where the host asks for
// frames ahead; that the frame's end asks once more, for the host to
// coalesce; and that the frames stop once the view stops.
func TestFrameAhead(t *testing.T) {
	for _, ahead := range []bool{false, true} {
		tt, h := aheadTester(ahead, scrollAhead)

		// A frame of a view that does not move asks for no frame.
		tt.e.markAll(dirtyPaint)
		h.log = nil
		tt.Frame()
		if got := string(h.log); got != "p" {
			t.Errorf("ahead %v: still: %q, want %q", ahead, got, "p")
		}

		// A wheel's notch glides over frames: each frame of it asks for
		// the next, ahead of presenting where the host asks so.
		tt.e.event(platform.SurfaceEvent{Kind: platform.PointerScroll, X: 100, Y: 100, DY: 300})
		h.log = nil
		tt.Frame()
		if len(tt.e.wheels) == 0 {
			t.Fatalf("ahead %v: the notch does not glide", ahead)
		}
		want := "pr"
		if ahead {
			want = "rpr"
		}
		if got := string(h.log); got != want {
			t.Errorf("ahead %v: gliding: %q, want %q", ahead, got, want)
		}

		// Once the glide stops, no frame asks for another.
		tt.Advance(2 * time.Second)
		if len(tt.e.wheels) != 0 || tt.FrameRequested() {
			t.Errorf("ahead %v: still gliding after the glide (asked %v)", ahead, tt.FrameRequested())
		}
		h.log = nil
		tt.Advance(time.Second)
		if len(h.log) != 0 {
			t.Errorf("ahead %v: frames after the glide stopped: %q", ahead, h.log)
		}
	}
}

// TestFrameAheadOccluded checks that a window nothing of which shows asks
// for no frame ahead: what moves waits until it shows.
func TestFrameAheadOccluded(t *testing.T) {
	tt, h := aheadTester(true, scrollAhead)
	tt.e.event(platform.SurfaceEvent{Kind: platform.PointerScroll, X: 100, Y: 100, DY: 300})
	h.log = nil
	tt.Advance(time.Second / 60)
	if got := string(h.log); !strings.HasPrefix(got, "r") {
		t.Fatalf("shown: %q, want the frame to ask for the next before it presents", got)
	}
	tt.h.plat.hidden = true
	h.log = nil
	tt.Advance(time.Second / 60)
	if got := string(h.log); !strings.HasPrefix(got, "p") {
		t.Errorf("hidden: %q, want the frame to ask for none before it presents", got)
	}
}

// TestFrameAheadAnimationFrame checks that a drawing asking for frames as
// it paints (Painter.AnimationFrame) asks for the next as it does, before
// the rest of the frame and its present, once a frame however often it
// asks, and that the frames stop once it stops asking (#2131).
func TestFrameAheadAnimationFrame(t *testing.T) {
	for _, ahead := range []bool{false, true} {
		moving := true
		var h *aheadTestHost
		tt := NewTester(func() {
			Box().Style(style.Width(32), style.Height(32)).Draw(func(p *Painter, r Rect) {
				if moving {
					p.AnimationFrame()
					p.AnimationFrame()
				}
				if h != nil {
					h.log = append(h.log, 'b') // the rest of the frame
				}
			})
		}, 200, 200)
		h = &aheadTestHost{testHost: tt.h, ahead: ahead}
		tt.e.host = h

		h.log = nil
		tt.Frame()
		want := "bpr"
		if ahead {
			want = "rbpr"
		}
		if got := string(h.log); got != want {
			t.Errorf("ahead %v: animating: %q, want %q", ahead, got, want)
		}

		// The frame that finds the drawing still asks for no frame.
		moving = false
		tt.Advance(time.Second / 60)
		h.log = nil
		tt.Advance(time.Second)
		if tt.FrameRequested() || len(h.log) != 0 {
			t.Errorf("ahead %v: frames after the drawing stopped: %q", ahead, h.log)
		}
	}
}

// TestFrameAheadAfterBuild checks that what the frame's layout starts
// moving, without Painter.AnimationFrame, asks for its frame ahead once
// the frame laid out and painted, before it presents: a box gliding to
// where a box above it growing puts it (Transition.Position).
func TestFrameAheadAfterBuild(t *testing.T) {
	tall := NewSignal[float32](20)
	tt, h := aheadTester(true, func() {
		Column().Children(func() {
			Box().Style(style.Dynamic(func() style.Attr { return style.Of(style.Width(32), style.Height(tall.Get())) }))
			Box().Label("glides").Style(style.Width(32), style.Height(20),
				Animate(&Transition{Position: true, Animation: linear.Animation}))
		})
	})
	tall.Set(60)
	h.log = nil
	tt.Frame()
	if !tt.Animating() {
		t.Fatal("the box does not glide")
	}
	if got := string(h.log); got != "rpr" {
		t.Errorf("%q, want %q", got, "rpr")
	}
}
