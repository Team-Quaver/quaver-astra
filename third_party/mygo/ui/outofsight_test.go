package ui

import (
	"fmt"
	"testing"
	"time"

	"github.com/egoist/mygo/internal/platform"
	"github.com/egoist/mygo/style"
)

// remadeOutOfSight is a window host on a pacedSurface whose view is n
// texts made anew each time gen changes, each styled as apps style a text
// of their type ramp: a bundle whose size follows a memo, and a colour.
type remadeOutOfSight struct {
	*windowHost
	s      *pacedSurface
	gen    *Signal[int]
	posted int
}

func newRemadeOutOfSight(t *testing.T, n int) *remadeOutOfSight {
	o := &remadeOutOfSight{s: &pacedSurface{}, gen: NewSignal(0)}
	scale := NewSignal(float32(1))
	size := NewMemo(func() float32 { return 13 * scale.Get() })
	ramp := style.Of(style.FontSize(size), style.LineHeight(1.4), style.FontWeight(style.Medium))
	o.windowHost, _, _ = pacedHost(t, o.s, func() {
		Column().Children(func() {
			Dynamic(func() {
				g := o.gen.Get()
				for i := range n {
					Text(fmt.Sprint(g, ".", i)).Style(ramp, style.TextColor(style.RGB(uint8(g), 0, 0)))
				}
			})
		})
	})
	o.s.h = o.windowHost
	// What the idle timer posts is counted, not run: the tests run idle
	// themselves, as the timer would on the main thread.
	o.conn.Post = func(func()) { o.posted++ }
	t.Cleanup(o.detach)
	o.event(platform.SurfaceEvent{Kind: platform.SurfaceFrame})
	return o
}

// TestOutOfSightLetsGo checks that a window whose content is made anew
// while nothing of it shows, which draws no frame then, frees the elements
// it removed and the styles only they held once it is idle, as a frame
// would as it ends, rather than keeping all it made until it shows again.
func TestOutOfSightLetsGo(t *testing.T) {
	const n, rounds, remakes = 200, 20, 10
	o := newRemadeOutOfSight(t, n)
	o.s.hidden = true
	o.event(platform.SurfaceEvent{Kind: platform.SurfaceHidden})
	o.event(platform.SurfaceEvent{Kind: platform.SurfaceFrame})
	if !o.held {
		t.Fatal("the window out of sight drew the frame it was asked for")
	}
	frames := o.e.stats.Frames
	for r := range rounds {
		o.idleArmed = false
		for i := range remakes {
			o.gen.Set(r*remakes + i + 1)
		}
		if !o.idleArmed {
			t.Fatalf("round %d: elements removed out of sight armed no idle timer to free them", r)
		}
		// What the idle timer runs on the main thread, frameIdle after
		// the last frame.
		o.lastPresent = time.Time{}
		o.idle()
		if len(o.e.retired) != 0 {
			t.Fatalf("round %d: idle left %d nodes retired", r, len(o.e.retired))
		}
	}
	if o.e.stats.Frames != frames {
		t.Fatalf("out of sight, the window drew %d frames", o.e.stats.Frames-frames)
	}
	// One round's elements and styles, and those shown, at most: not
	// every round's.
	if most := (remakes + 2) * (n + 8); len(o.e.nodes) > most {
		t.Errorf("%d nodes after %d remakes of %d texts, want at most %d", len(o.e.nodes), rounds*remakes, n, most)
	}
	if most := 3 * (remakes + 2) * (n + 8); len(o.e.styles.list) > most {
		t.Errorf("%d style slots after %d remakes of %d texts, want at most %d", len(o.e.styles.list), rounds*remakes, n, most)
	}
	// Shown again, it draws what the app made last.
	o.s.hidden = false
	o.event(platform.SurfaceEvent{Kind: platform.SurfaceShown})
	o.event(platform.SurfaceEvent{Kind: platform.SurfaceFrame})
	if o.e.stats.Frames != frames+1 {
		t.Fatalf("shown again, the window drew %d frames, want 1", o.e.stats.Frames-frames)
	}
	want := fmt.Sprint(rounds*remakes, ".", n-1)
	found := false
	for _, a := range o.e.accessTree().Nodes {
		if a.Role == platform.RoleText && a.Label == want {
			found = true
		}
	}
	if !found {
		t.Errorf("shown again, the window does not show %q", want)
	}
}

// TestOutOfSightTidiesNothingShown checks that a window that shows is
// unchanged: removing elements arms no idle timer, its next frame frees
// them, and no tidy waits for the idle after it.
func TestOutOfSightTidiesNothingShown(t *testing.T) {
	o := newRemadeOutOfSight(t, 10)
	o.idleArmed = false
	frames := o.e.stats.Frames
	o.gen.Set(1)
	if o.idleArmed || len(o.e.retired) == 0 {
		t.Fatalf("shown: idle armed %v by the removal, %d nodes retired", o.idleArmed, len(o.e.retired))
	}
	o.event(platform.SurfaceEvent{Kind: platform.SurfaceFrame})
	if o.e.stats.Frames != frames+1 || len(o.e.retired) != 0 {
		t.Fatalf("shown: %d frames drawn, %d nodes left retired; want 1 and 0", o.e.stats.Frames-frames, len(o.e.retired))
	}
	// No tidy waits: the idle after it sweeps only the styles made since
	// the last sweep, as any window at rest does.
	if o.e.tidyAsked {
		t.Fatalf("shown: a tidy waits after the frame")
	}
	o.lastPresent = time.Time{}
	o.idle()
	if len(o.e.retired) != 0 || o.e.tidyAsked {
		t.Fatalf("shown: idle left %d nodes retired, a tidy asked %v", len(o.e.retired), o.e.tidyAsked)
	}
	// At rest, the styles made since the last sweep are swept (restStyles).
	if o.e.styles.grown != 0 {
		t.Fatalf("shown: idle left %d styles made since the last sweep", o.e.styles.grown)
	}
}

// TestOutOfSightShownBeforeIdle checks that a window shown again before
// its idle timer fires frees what it removed out of sight at its frame,
// and that no tidy waits for the idle after it.
func TestOutOfSightShownBeforeIdle(t *testing.T) {
	o := newRemadeOutOfSight(t, 10)
	o.s.hidden = true
	o.event(platform.SurfaceEvent{Kind: platform.SurfaceHidden})
	o.idleArmed = false
	o.gen.Set(1)
	if !o.idleArmed || len(o.e.retired) == 0 {
		t.Fatalf("out of sight: idle armed %v, %d nodes retired", o.idleArmed, len(o.e.retired))
	}
	o.s.hidden = false
	o.event(platform.SurfaceEvent{Kind: platform.SurfaceShown})
	o.event(platform.SurfaceEvent{Kind: platform.SurfaceFrame})
	if len(o.e.retired) != 0 {
		t.Fatalf("shown again, the frame left %d nodes retired", len(o.e.retired))
	}
	// No tidy waits: the idle after it sweeps only the styles made since
	// the last sweep, as any window at rest does.
	if o.e.tidyAsked {
		t.Fatalf("shown again: a tidy waits after the frame")
	}
	o.lastPresent = time.Time{}
	o.idle()
	if len(o.e.retired) != 0 || o.e.tidyAsked {
		t.Fatalf("shown again: idle left %d nodes retired, a tidy asked %v", len(o.e.retired), o.e.tidyAsked)
	}
	// At rest, the styles made since the last sweep are swept (restStyles).
	if o.e.styles.grown != 0 {
		t.Fatalf("shown again: idle left %d styles made since the last sweep", o.e.styles.grown)
	}
}

// TestOutOfSightAsksOncePerFrame checks that a window that shows asks
// the surface whether it shows once for all it removes between frames,
// not once a node: a remake of a thousand texts asks once.
func TestOutOfSightAsksOncePerFrame(t *testing.T) {
	o := newRemadeOutOfSight(t, 1000)
	asked := o.s.occludedAsked
	o.gen.Set(1)
	if n := o.s.occludedAsked - asked; n > 1 {
		t.Fatalf("removing 1,000 texts asked the surface %d times whether the window shows, want at most 1", n)
	}
	o.event(platform.SurfaceEvent{Kind: platform.SurfaceFrame})
	asked = o.s.occludedAsked
	o.gen.Set(2)
	if n := o.s.occludedAsked - asked; n > 1 {
		t.Fatalf("after a frame, removing 1,000 texts asked %d times, want at most 1", n)
	}
}

// TestOutOfSightHiddenAfterRemoving checks that what a window removed
// while it showed, with no frame since, is freed once idle if the window
// is then hidden: the hiding asks for the tidy.
func TestOutOfSightHiddenAfterRemoving(t *testing.T) {
	o := newRemadeOutOfSight(t, 10)
	o.gen.Set(1)
	if len(o.e.retired) == 0 {
		t.Fatal("nothing retired")
	}
	o.idleArmed = false
	o.s.hidden = true
	o.event(platform.SurfaceEvent{Kind: platform.SurfaceHidden})
	if !o.idleArmed {
		t.Fatal("hidden with nodes retired, the window armed no idle timer to free them")
	}
	o.lastPresent = time.Time{}
	o.idle()
	if len(o.e.retired) != 0 {
		t.Fatalf("idle left %d nodes retired", len(o.e.retired))
	}
}

// TestOutOfSightClosedBeforeIdle checks that a window closed while a
// tidy waits for idle does nothing at that idle.
func TestOutOfSightClosedBeforeIdle(t *testing.T) {
	o := newRemadeOutOfSight(t, 10)
	o.s.hidden = true
	o.event(platform.SurfaceEvent{Kind: platform.SurfaceHidden})
	frames := o.e.stats.Frames
	o.gen.Set(1)
	o.detach()
	o.lastPresent = time.Time{}
	o.idle()
	if o.e.stats.Frames != frames {
		t.Fatalf("closed, the window drew %d frames", o.e.stats.Frames-frames)
	}
}
