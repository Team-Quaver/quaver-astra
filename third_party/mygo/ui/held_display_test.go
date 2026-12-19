package ui

import (
	"fmt"
	"testing"
	"time"

	"github.com/egoist/mygo/internal/platform"
	"github.com/egoist/mygo/style"
)

// heldPaced is a window host on a pacedSurface whose view shows count and
// a drawing that moves while moving is set.
type heldPaced struct {
	*windowHost
	s      *pacedSurface
	count  *Signal[int]
	moving bool
}

func newHeldPaced(t *testing.T) *heldPaced {
	o := &heldPaced{s: &pacedSurface{}, count: NewSignal(0), moving: true}
	o.windowHost, _, _ = pacedHost(t, o.s, func() {
		Text(func() string { return fmt.Sprint(o.count.Get()) })
		Box().Style(style.Width(10), style.Height(10)).Draw(func(p *Painter, r Rect) {
			if o.moving {
				p.AnimationFrame()
			}
		})
	})
	o.s.h = o.windowHost
	o.conn.Post = func(fn func()) { fn() }
	o.frame()
	return o
}

// frame draws the frame the surface asks for, and reports whether the
// window laid out or painted it and whether it asked for another.
func (o *heldPaced) frame() (built, more bool) {
	n, asked := o.e.stats.Frames, o.s.asked
	o.event(platform.SurfaceEvent{Kind: platform.SurfaceFrame})
	return o.e.stats.Frames > n, o.s.asked > asked
}

// shows returns the count the last frame laid out, as assistive
// technology reads it.
func (o *heldPaced) shows() string {
	for _, n := range o.e.accessTree().Nodes {
		if n.Role == platform.RoleText {
			return n.Label
		}
	}
	return ""
}

func (o *heldPaced) setHidden(hidden bool) {
	o.s.hidden = hidden
	kind := platform.SurfaceShown
	if hidden {
		kind = platform.SurfaceHidden
	}
	o.event(platform.SurfaceEvent{Kind: kind})
}

// TestHeldWhileOccluded checks that what moves draws no frames while
// nothing of the window shows, nor do changes of the state, and that both
// go on once some of it shows again: as browsers draw nothing for windows
// out of sight, and as Apple asks of Mac apps.
func TestHeldWhileOccluded(t *testing.T) {
	o := newHeldPaced(t)
	// The frame the drawing moving asked for comes, and asks for no more.
	o.setHidden(true)
	if built, more := o.frame(); built || more || !o.held {
		t.Fatalf("out of sight: built %v, asked for another %v, held %v", built, more, o.held)
	}
	// The app's state changes: the frame waits for the window to show,
	// and asks for no more.
	o.count.Set(1)
	if built, more := o.frame(); built || more || !o.held {
		t.Fatalf("a change out of sight: built %v, asked for another %v, held %v", built, more, o.held)
	}
	// Some of the window shows again: the frame lays out what changed,
	// and what moves goes on.
	asked := o.s.asked
	o.setHidden(false)
	if o.held || o.s.asked == asked {
		t.Fatalf("shown again: held %v, asked for a frame %v", o.held, o.s.asked > asked)
	}
	if built, more := o.frame(); !built || !more || o.shows() != "1" {
		t.Errorf("the frame after showing: built %v, asked for another %v, shows %q", built, more, o.shows())
	}
	// Shown while nothing waited, it asks for nothing.
	asked = o.s.asked
	o.setHidden(false)
	if o.s.asked != asked {
		t.Error("shown again while nothing waited, it asked for a frame")
	}
}

// TestHeldFrameKeepsNoDisplayTime checks that a frame the display asked
// for, drawn late as the GPU renderer could take it (waitDisplay), which
// then waited for the window to show, is laid out at the time it draws
// rather than at the time the display asked for it.
func TestHeldFrameKeepsNoDisplayTime(t *testing.T) {
	o := newHeldPaced(t)
	o.moving = false
	o.frame()
	o.setHidden(true)
	asked := time.Now().Add(-10 * time.Minute)
	o.frameAt = asked // as the display's frame drawn once it could
	o.count.Set(1)
	if built, _ := o.frame(); built || !o.held {
		t.Fatalf("out of sight: built %v, held %v", built, o.held)
	}
	o.setHidden(false)
	if built, _ := o.frame(); !built {
		t.Fatal("shown again, the frame did not lay out")
	}
	if !o.e.now.After(asked.Add(time.Minute)) {
		t.Errorf("the frame after showing was laid out at %v, the time the display asked for the frame held", o.e.now)
	}
}

// TestOccludedFramesAfterInput checks that a window out of sight draws the
// frame after input, as keys typed into a key window another app's
// covers, and holds the next one again.
func TestOccludedFramesAfterInput(t *testing.T) {
	o := newHeldPaced(t)
	o.moving = false
	o.frame()
	o.setHidden(true)
	o.count.Set(1)
	o.event(platform.SurfaceEvent{Kind: platform.KeyPressed, Key: platform.Key(KeyA)})
	if built, _ := o.frame(); !built || o.shows() != "1" {
		t.Errorf("a key out of sight: built %v, shows %q", built, o.shows())
	}
	// The input was the last frame's: a change since waits.
	o.count.Set(2)
	if built, _ := o.frame(); built || !o.held {
		t.Errorf("a change out of sight, after the input's frame: built %v, held %v", built, o.held)
	}
}
