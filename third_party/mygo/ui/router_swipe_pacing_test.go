package ui

import (
	"testing"
	"time"

	"github.com/egoist/mygo/internal/platform"
	"github.com/egoist/mygo/internal/scene"
)

// asyncIOSHost mirrors iOS SurfaceWindow + internal/mobile/surface.go:
// RequestFrame crosses the wire asynchronously to the main thread after the
// current RunLoop tick, while touchesMoved and CADisplayLink.tick execute in
// the same VSync turn on the main thread before Go drains its queue.
type asyncIOSHost struct {
	*testHost
	// Go-side surface.pending (cleared when Event.frame starts).
	pending bool
	// Wire messages queued from Go to UIKit main thread (drained after Go handles events).
	wireRequests int
	// UIKit main-thread CADisplayLink state.
	frameWanted bool
	paused      bool

	presented    int
	missedVSyncs int
	pauses       int
}

func (h *asyncIOSHost) frameAhead() bool { return true }

func (h *asyncIOSHost) requestFrame() {
	if h.pending {
		return
	}
	h.pending = true
	h.wireRequests++
	h.testHost.requestFrame()
}

func (h *asyncIOSHost) present(s *scene.Scene) {
	h.presented++
	h.testHost.present(s)
}

func (h *asyncIOSHost) drainWireToMain() {
	if h.wireRequests > 0 {
		h.wireRequests = 0
		h.frameWanted = true
		h.paused = false
	}
}

// TestRouterSwipeFrameAheadPacing verifies that an interactive swipe-back drag
// keeps the display link armed ahead on every VSync (zero missed refreshes,
// zero display-link pauses), updates page positions without interning
// throwaway styles or re-rendering cached slide layers, and settles cleanly
// idle on both cancel and finish in LTR and RTL.
func TestRouterSwipeFrameAheadPacing(t *testing.T) {
	withOverscroll(t, overscrollBounce)
	for _, tc := range []struct {
		name   string
		rtl    bool
		finish bool
	}{
		{"LTR cancel", false, false},
		{"LTR finish", false, true},
		{"RTL cancel", true, false},
		{"RTL finish", true, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := NewRouter("/a")
			r.Transition = PageSlide
			tt := phoneTester(nil, func() {
				dir := LeftToRight
				if tc.rtl {
					dir = RightToLeft
				}
				Box().Direction(dir).Style(fillStyle).Children(func() {
					r.View(func(rt *Route) {
						Text("page " + rt.Path())
						Box().Style(fillStyle)
					})
				})
			}, 400, 800)
			h := &asyncIOSHost{testHost: tt.h, paused: true}
			tt.e.host = h

			r.Push("/a/b")
			tt.Advance(time.Second)
			h.pending, h.wireRequests, h.frameWanted, h.paused = false, 0, false, true

			// Begin edge swipe past touch slop.
			startX := float32(10)
			dir := float32(1)
			if tc.rtl {
				startX = 390
				dir = -1
			}
			tt.e.event(platform.SurfaceEvent{Kind: platform.PointerDown, X: float64(startX), Y: 300, Touch: true, Pointer: platform.PointerTouch, TouchTime: 1.0})
			tt.e.event(platform.SurfaceEvent{Kind: platform.PointerMove, X: float64(startX + 25*dir), Y: 300, Touch: true, Pointer: platform.PointerTouch, TouchTime: 1.008})
			h.drainWireToMain()
			if !h.frameWanted {
				t.Fatal("initial edge swipe did not request a frame")
			}
			h.frameWanted = false
			h.pending = false
			tt.frameAt(tt.now.Add(8333 * time.Microsecond))
			h.drainWireToMain()

			// Steady-state interactive drag back and forth for 60 VSyncs at 120 Hz,
			// with 2 coalesced touch samples per VSync (240 Hz touch digitizer).
			const vsyncs = 60
			h.presented, h.missedVSyncs, h.pauses = 0, 0, 0
			stBefore := tt.Stats()
			grownBefore := tt.e.styles.grown
			touchTime := 1.016
			var lastX float32

			for i := range vsyncs {
				var frac float32
				if tc.finish {
					frac = 0.08 + 0.62*float32(i)/vsyncs
				} else if i < 30 {
					frac = 0.08 + 0.40*float32(i)/30
				} else {
					frac = 0.48 - 0.40*float32(i-30)/30
				}
				xMid := startX + (frac*400-2)*dir
				xEnd := startX + (frac*400)*dir
				lastX = xEnd

				// 1. UIKit main thread: touchesMoved queues coalesced samples to Go,
				//    then CADisplayLink.tick fires in the same VSync before Go drains.
				sendFrame := false
				if !h.frameWanted {
					h.missedVSyncs++
					if !h.paused {
						h.paused = true
						h.pauses++
					}
				} else {
					h.frameWanted = false
					sendFrame = true
				}

				// 2. Go main thread processes queued touches, then queued frame.
				touchTime += 0.004
				tt.e.event(platform.SurfaceEvent{Kind: platform.PointerMove, X: float64(xMid), Y: 300, Touch: true, Pointer: platform.PointerTouch, TouchTime: touchTime})
				touchTime += 0.004333
				tt.e.event(platform.SurfaceEvent{Kind: platform.PointerMove, X: float64(xEnd), Y: 300, Touch: true, Pointer: platform.PointerTouch, TouchTime: touchTime})
				if sendFrame {
					h.pending = false
					tt.frameAt(tt.now.Add(8333 * time.Microsecond))
				}

				// 3. UIKit main thread drains async wire.RequestFrame calls after tick.
				h.drainWireToMain()
			}

			stAfter := tt.Stats()
			grownDelta := tt.e.styles.grown - grownBefore
			t.Logf("%s: presented=%d/%d missedVSyncs=%d displayLinkPauses=%d restyled=%d layers=%d styleGrown=%d",
				tc.name, h.presented, vsyncs, h.missedVSyncs, h.pauses,
				stAfter.Restyled-stBefore.Restyled, stAfter.Layers-stBefore.Layers, grownDelta)

			if h.missedVSyncs != 0 {
				t.Errorf("%s: missed %d/%d VSyncs (displayLinkPauses=%d)", tc.name, h.missedVSyncs, vsyncs, h.pauses)
			}
			if h.pauses != 0 {
				t.Errorf("%s: display link paused %d times during continuous drag", tc.name, h.pauses)
			}
			if d := stAfter.Restyled - stBefore.Restyled; d != 0 {
				t.Errorf("%s: restyled %d times during drag, want 0", tc.name, d)
			}
			if d := stAfter.Layers - stBefore.Layers; d != 0 {
				t.Errorf("%s: re-rendered slide layers %d times during drag, want 0", tc.name, d)
			}
			if grownDelta != 0 {
				t.Errorf("%s: interned %d throwaway styles during drag, want 0", tc.name, grownDelta)
			}

			// Release finger slowly -> cancels or finishes cleanly and settles idle.
			tt.e.event(platform.SurfaceEvent{Kind: platform.PointerUp, X: float64(lastX), Y: 300, Touch: true, Pointer: platform.PointerTouch, TouchTime: touchTime + 0.2})
			tt.Advance(time.Second)
			tt.Frame()
			if tt.Animating() || tt.FrameRequested() {
				t.Errorf("%s: not idle after release: animating=%v frameRequested=%v", tc.name, tt.Animating(), tt.FrameRequested())
			}
			wantPath := "/a/b"
			if tc.finish {
				wantPath = "/a"
			}
			if r.Path() != wantPath {
				t.Errorf("%s: after release at %q, want %q", tc.name, r.Path(), wantPath)
			}
			if got := shownX(tt, "page "+wantPath); got != 0 {
				t.Errorf("%s: settled page at X=%v, want 0", tc.name, got)
			}
		})
	}
}

// TestPredictiveBackCommitSettlesIdle verifies that Android's predictive back
// keeps FrameAhead active during progress and clears cleanly to idle once
// KeyBack commits the pop.
func TestPredictiveBackCommitSettlesIdle(t *testing.T) {
	r := NewRouter("/a")
	r.Transition = PageSlideFade
	tt := swipeTester(r)
	h := &asyncIOSHost{testHost: tt.h, paused: true}
	tt.e.host = h

	r.Push("/a/b")
	tt.Advance(time.Second)

	tt.e.event(platform.SurfaceEvent{Kind: platform.SurfaceBackGesture, Text: "started"})
	tt.e.event(platform.SurfaceEvent{Kind: platform.SurfaceBackGesture, Text: "progress", Scale: 0.5})
	tt.Frame()
	if !tt.FingersMoving() {
		t.Fatal("predictive back progress did not keep fingers moving for FrameAhead")
	}

	// Commit with KeyBack, as Android does when the user completes the gesture.
	tt.e.event(platform.SurfaceEvent{Kind: platform.KeyPressed, Key: platform.KeyBack})
	tt.Advance(time.Second)
	tt.Frame()
	if r.Path() != "/a" {
		t.Fatalf("after predictive back commit: at %q, want /a", r.Path())
	}
	if tt.FingersMoving() || tt.Animating() || tt.FrameRequested() {
		t.Errorf("not idle after predictive back commit: fingers=%v animating=%v requested=%v",
			tt.FingersMoving(), tt.Animating(), tt.FrameRequested())
	}
}

// TestBackGestureUpdateNoStyleChurn verifies that programmatic BackGesture.Update
// moves both pages via paint-time poses without interning styles or restyling.
func TestBackGestureUpdateNoStyleChurn(t *testing.T) {
	r := NewRouter("/a")
	r.Transition = PageSlide
	tt := swipeTester(r)
	r.Push("/a/b")
	tt.Advance(time.Second)

	g := r.BeginBack()
	if g == nil {
		t.Fatal("BeginBack returned nil")
	}
	g.Update(0.05)
	tt.Frame()

	stBefore := tt.Stats()
	grownBefore := tt.e.styles.grown
	for i := 1; i <= 40; i++ {
		g.Update(0.05 + 0.5*float32(i)/40)
		tt.Frame()
	}
	stAfter := tt.Stats()
	if d := stAfter.Restyled - stBefore.Restyled; d != 0 {
		t.Errorf("BackGesture.Update restyled %d times, want 0", d)
	}
	if d := stAfter.Layers - stBefore.Layers; d != 0 {
		t.Errorf("BackGesture.Update re-rendered layers %d times, want 0", d)
	}
	if d := tt.e.styles.grown - grownBefore; d != 0 {
		t.Errorf("BackGesture.Update interned %d styles, want 0", d)
	}
	if x := shownX(tt, "page /a/b"); x < 210 || x > 230 {
		t.Errorf("page /a/b at X=%v after Update(0.55), want ~220", x)
	}
	g.Cancel()
	tt.Advance(time.Second)
	tt.Frame()
	if tt.Animating() || tt.FrameRequested() || shownX(tt, "page /a/b") != 0 {
		t.Errorf("after Cancel: animating=%v requested=%v x=%v", tt.Animating(), tt.FrameRequested(), shownX(tt, "page /a/b"))
	}
}
