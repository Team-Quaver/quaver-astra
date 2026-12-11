package ui

import (
	"bytes"
	"fmt"
	"testing"

	"github.com/egoist/mygo/internal/platform"
	"github.com/egoist/mygo/internal/surface"
	sty "github.com/egoist/mygo/style"
)

// heldSurface is a surface that can be out of sight, counting the frames
// it is asked for and the ones presented.
type heldSurface struct {
	platform.Surface
	occluded             bool
	requested, presented int
}

func (s *heldSurface) Occluded() bool                             { return s.occluded }
func (s *heldSurface) RequestFrame()                              { s.requested++ }
func (s *heldSurface) Size() (float64, float64, float64)          { return 200, 100, 1 }
func (s *heldSurface) Native() platform.SurfaceNative             { return platform.SurfaceNative{} }
func (s *heldSurface) PresentPixels(pix []byte, stride, w, h int) { s.presented++ }
func (s *heldSurface) UpdateAccessibility(*platform.AccessTree)   {}
func (s *heldSurface) SetCursor(platform.Cursor)                  {}
func (s *heldSurface) SetTextInput(platform.TextInputState)       {}
func (s *heldSurface) RefreshRate() float64                       { return 60 }
func (s *heldSurface) SetFrameRate(float64)                       {}

// heldHost is a window host on a heldSurface, whose view shows count,
// with the times the window was ready to show.
type heldHost struct {
	*windowHost
	s     *heldSurface
	count *Signal[int]
	ready int
}

// newHeldHost makes a heldHost, out of sight from the start if occluded,
// whose view is view, or one showing count when view is nil.
func newHeldHost(t *testing.T, occluded bool, view func(o *heldHost)) *heldHost {
	t.Setenv("MYGO_GPU", "0")
	o := &heldHost{s: &heldSurface{occluded: occluded}, count: NewSignal(0)}
	o.windowHost = &windowHost{conn: &surface.Conn{
		Surface: o.s,
		Ready:   func() { o.ready++ },
		Post:    func(f func()) { f() },
	}}
	o.e = newEngine(o.windowHost)
	o.view = func() {
		if view != nil {
			view(o)
			return
		}
		Text(func() string { return fmt.Sprint(o.count.Get()) })
	}
	o.conn.Event = o.event
	return o
}

func (o *heldHost) frame()      { o.event(platform.SurfaceEvent{Kind: platform.SurfaceFrame}) }
func (o *heldHost) frames() int { return o.e.stats.Frames }

// hide and show tell the window out of sight, and in sight again.
func (o *heldHost) hide() {
	o.s.occluded = true
	o.event(platform.SurfaceEvent{Kind: platform.SurfaceHidden})
}

func (o *heldHost) show() {
	o.s.occluded = false
	o.event(platform.SurfaceEvent{Kind: platform.SurfaceShown})
}

// shows returns the count the last frame laid out, as assistive
// technology reads it.
func (o *heldHost) shows() string {
	for _, n := range o.e.accessTree().Nodes {
		if n.Role == platform.RoleText {
			return n.Label
		}
	}
	return ""
}

// A capture of a window out of sight shows what changed since its last
// frame, which waited for the window to show; the window then waits
// again, and draws once it shows.
func TestCaptureBuildsHeldFrame(t *testing.T) {
	o := newHeldHost(t, false, nil)
	o.frame()
	o.hide()
	built := o.frames()
	o.count.Set(1)
	o.frame()
	if o.frames() != built || !o.held {
		t.Fatalf("a change out of sight: %d frames, held %v", o.frames()-built, o.held)
	}
	if w, h, pix := o.capture(); w == 0 || h == 0 || len(pix) == 0 || o.frames() != built+1 || o.shows() != "1" {
		t.Fatalf("captured %dx%d after %d frames, showing %q: the change not laid out", w, h, o.frames()-built, o.shows())
	}
	// The surface's frame the capture asked for waits for the window.
	presented := o.s.presented
	o.frame()
	if o.s.presented != presented || !o.held {
		t.Fatalf("after the capture, out of sight: presented %d, held %v", o.s.presented-presented, o.held)
	}
	asked := o.s.requested
	o.show()
	if o.s.requested == asked {
		t.Fatal("shown again, it asked for no frame")
	}
	if o.frame(); o.s.presented != presented+1 {
		t.Errorf("shown again, presented %d frames", o.s.presented-presented)
	}
}

// A capture of a window out of sight whose surface draws no frame, as
// macOS's of a hidden window or behind the locked screen, shows what
// changed since its last frame, which never came; and a capture after it,
// with nothing changed, lays out nothing more.
func TestCaptureBuildsFrameAskedOutOfSight(t *testing.T) {
	o := newHeldHost(t, false, nil)
	o.frame()
	o.hide()
	built := o.frames()
	o.count.Set(1)
	if w, _, _ := o.capture(); w == 0 || o.frames() != built+1 || o.shows() != "1" {
		t.Fatalf("captured after %d frames, showing %q: the change not laid out", o.frames()-built, o.shows())
	}
	o.capture()
	if o.frames() != built+1 {
		t.Errorf("a capture of what was captured laid out %d more", o.frames()-built-1)
	}
	o.count.Set(2)
	if o.capture(); o.frames() != built+2 || o.shows() != "2" {
		t.Errorf("a change after the capture: %d frames, showing %q", o.frames()-built, o.shows())
	}
}

// A capture before the surface sent the frame asked for, in sight, shows
// the change and tells assistive technology of it.
func TestCaptureBuildsPendingFrame(t *testing.T) {
	o := newHeldHost(t, false, nil)
	o.frame()
	o.s.occluded = true
	o.count.Set(1)
	if !o.e.asked || o.held {
		t.Fatalf("a frame asked for and not yet held: asked %v, held %v", o.e.asked, o.held)
	}
	if w, h, pix := o.capture(); w == 0 || h == 0 || len(pix) == 0 || o.shows() != "1" {
		t.Fatalf("captured %dx%d showing %q before the surface sent its frame", w, h, o.shows())
	}
	accessNode(t, o.e.accessTree(), platform.RoleText, "1")
}

// A press assistive technology made before a frame is taken once, by the
// capture or the frame after it.
func TestCaptureConsumesPendingPressOnce(t *testing.T) {
	presses := 0
	o := newHeldHost(t, false, func(o *heldHost) {
		Button("Increment").OnClick(func() { presses++ })
	})
	o.frame()
	button := accessNode(t, o.e.accessTree(), platform.RoleButton, "Increment")
	o.event(platform.SurfaceEvent{Kind: platform.AccessAction, ID: button.ID, Action: platform.AccessPress})
	o.capture()
	if presses != 1 {
		t.Fatalf("pressed %d times by the capture", presses)
	}
	o.capture()
	o.frame()
	if presses != 1 {
		t.Fatalf("a capture or the frame after it pressed again: %d", presses)
	}
}

// A window made hidden, out of sight until shown, still draws its first
// frame to its surface, and so becomes ready to show, though a capture
// laid out a frame first: OnReadyToShow(w.Show) shows such windows.
func TestHiddenWindowShowsAfterCapture(t *testing.T) {
	o := newHeldHost(t, true, nil)
	o.capture()
	o.frame()
	if o.ready != 1 {
		t.Fatalf("ready to show %d times after its first frame on the surface", o.ready)
	}
}

// firstFrameSurface is a heldSurface told of the first frame
// (platform.FirstFrameSurface), with the times the window was ready to
// show by then.
type firstFrameSurface struct {
	*heldSurface
	o           *heldHost
	firstFrames []int
}

func (s *firstFrameSurface) FirstFrame() { s.firstFrames = append(s.firstFrames, s.o.ready) }

// A surface waiting for the content's first frame, as Windows' keeps its
// window out of sight until then, is told once, as the frame reached it,
// before the window is ready to show: not for a capture's frame, which
// never reaches it, nor for the frames after. Told of the first frame on
// its new native objects after a SurfaceRenew, as Android's host holds
// the window's first draw until it shows one, it is told again; the
// window is not ready to show again.
func TestFirstFrameTold(t *testing.T) {
	o := newHeldHost(t, false, nil)
	s := &firstFrameSurface{heldSurface: o.s, o: o}
	o.conn.Surface = s
	o.capture()
	if len(s.firstFrames) != 0 {
		t.Fatalf("told of the first frame after a capture")
	}
	o.frame()
	o.count.Set(1)
	o.frame()
	if len(s.firstFrames) != 1 || s.firstFrames[0] != 0 || o.ready != 1 {
		t.Fatalf("told of the first frame %d times, when ready to show %v times; ready %d times", len(s.firstFrames), s.firstFrames, o.ready)
	}
	o.event(platform.SurfaceEvent{Kind: platform.SurfaceRenew})
	if len(s.firstFrames) != 1 {
		t.Fatalf("renewed: told of a first frame before one")
	}
	o.frame()
	o.count.Set(2)
	o.frame()
	if len(s.firstFrames) != 2 || o.ready != 1 {
		t.Errorf("renewed: told of the first frame %d times in all, ready %d times", len(s.firstFrames), o.ready)
	}
}

// A window out of sight holds its frames though assistive technology
// once read it, as utilities reading every window's accessibility do;
// and draws the frame waiting as assistive technology turns on, which
// then reads what the window shows now.
func TestOccludedHoldsWithAccessibility(t *testing.T) {
	o := newHeldHost(t, false, nil)
	o.frame()
	o.event(platform.SurfaceEvent{Kind: platform.AccessibilityOn})
	o.frame()
	o.hide()
	built := o.frames()
	o.count.Set(1)
	o.frame()
	if o.frames() != built || !o.held {
		t.Fatalf("a change out of sight, accessibility on: %d frames more, held %v", o.frames()-built, o.held)
	}

	// Assistive technology turning on while a frame waits.
	o = newHeldHost(t, false, nil)
	o.frame()
	o.hide()
	o.count.Set(1)
	o.frame()
	asked := o.s.requested
	o.event(platform.SurfaceEvent{Kind: platform.AccessibilityOn})
	if o.s.requested == asked {
		t.Fatal("accessibility on while a frame waits: no frame asked for")
	}
	o.frame()
	if o.shows() != "1" {
		t.Errorf("accessibility reads %q, not what the window shows now", o.shows())
	}
}

// A view following WindowHidden runs as its window hides, though frames
// wait while nothing of it shows, and again as it shows; a window whose
// view never reads it asks for no frame as it hides.
func TestWindowHiddenBuilds(t *testing.T) {
	for _, reads := range []bool{false, true} {
		var hidden []bool
		o := newHeldHost(t, false, func(o *heldHost) {
			if reads {
				h := Current().WindowHidden()
				Effect(func() { hidden = append(hidden, h.Get()) })
			}
			Text(func() string { return fmt.Sprint(o.count.Get()) })
		})
		o.frame()
		asked := o.s.requested
		o.hide()
		if !reads && o.s.requested != asked {
			t.Fatalf("a view that never reads it: hiding asked for %d frames", o.s.requested-asked)
		}
		if reads && (len(hidden) != 2 || !hidden[1]) {
			t.Fatalf("hiding, the view read %v", hidden)
		}
		// What changes next waits.
		built := o.frames()
		o.count.Set(1)
		o.frame()
		if o.frames() != built || !o.held {
			t.Fatalf("reads %v: a change out of sight laid out %d frames, held %v", reads, o.frames()-built, o.held)
		}
		asked = o.s.requested
		o.show()
		o.frame()
		if o.s.requested == asked || o.frames() != built+1 || o.shows() != "1" {
			t.Fatalf("reads %v: shown again, asked for %d frames, laid out %d, showing %q", reads, o.s.requested-asked, o.frames()-built, o.shows())
		}
		if reads && hidden[len(hidden)-1] {
			t.Fatalf("shown again, the view read %v", hidden)
		}
	}
}

// A window hidden and shown again and again, as a popover flyout's Hide
// and Show do, while what it shows changes out of sight, as a clock's
// ticker has it, draws what changed as it shows, without waiting for the
// next change (#2053).
func TestShownDrawsHeldFrame(t *testing.T) {
	o := newHeldHost(t, false, nil)
	o.frame()
	for i := range 3 {
		o.hide()
		o.frame()
		built, presented := o.frames(), o.s.presented
		for range 2 {
			o.count.Set(o.count.Peek() + 1)
			o.frame()
		}
		if o.frames() != built || o.s.presented != presented || !o.held {
			t.Fatalf("%d: changes out of sight laid out %d frames, presented %d, held %v", i, o.frames()-built, o.s.presented-presented, o.held)
		}
		asked := o.s.requested
		o.show()
		if o.s.requested == asked {
			t.Fatalf("%d: shown again, it asked for no frame", i)
		}
		o.frame()
		if want := fmt.Sprint(o.count.Peek()); o.frames() != built+1 || o.s.presented != presented+1 || o.shows() != want {
			t.Fatalf("%d: shown again, laid out %d frames, presented %d, showing %q, want %q", i, o.frames()-built, o.s.presented-presented, o.shows(), want)
		}
	}
}

// A capture after another window made room in the glyph atlases they
// share (System.MakeRoom) shows the window's text: its last frame drew
// its glyphs from where they were before, which then held the other
// window's (#1920). A capture after that, with nothing changed, lays out
// nothing more.
func TestCaptureAfterAtlasMoved(t *testing.T) {
	drawing := func(draw func(p *Painter, r Rect)) *heldHost {
		return newHeldHost(t, false, func(o *heldHost) {
			Box().Style(sty.Width(200), sty.Height(100), sty.Background(sty.RGB(255, 255, 255))).Draw(draw)
		})
	}
	b := drawing(func(p *Painter, r Rect) {
		p.Text(ShapeText("Hello, world", sty.FontSize(20), 0), r.X+4, r.Y+10, sty.RGB(0, 0, 0))
	})
	b.frame()
	_, _, want := b.capture()
	built := b.frames()
	// Another window drawing more glyphs than the atlases have room for,
	// at new sizes each frame, as one zooming in and out. ASCII, which
	// every font the tests may get has.
	size := NewSignal(float32(40))
	a := drawing(func(p *Painter, r Rect) {
		for s := size.Get(); s < size.Peek()+40; s += 4 {
			for c := '!'; c <= '~'; c++ {
				p.Text(ShapeText(string(c), sty.FontSize(s), 0), r.X, r.Y+40, sty.RGB(0, 0, 0))
			}
		}
	})
	moved := false
	for range 20 {
		a.frame()
		if moved = b.e.atlasesMoved(); moved {
			break
		}
		size.Set(size.Peek() + 40)
	}
	if !moved {
		t.Skip("the other window never made room in the atlases")
	}
	if _, _, got := b.capture(); !bytes.Equal(got, want) {
		t.Errorf("captured after %d frames, not what it showed before", b.frames()-built)
	}
	built = b.frames()
	if b.capture(); b.frames() != built {
		t.Errorf("a capture of what was captured laid out %d more", b.frames()-built)
	}
}

// A window hidden by the input it takes, as a click on a button that
// hides it or ⌘W in a menu bar app, draws no frame for that input while
// it is out of sight, but as it shows again (#3342); input out of sight,
// as keys typed into a key window others cover, still draws.
func TestHiddenByInputHolds(t *testing.T) {
	var o *heldHost
	o = newHeldHost(t, false, func(o *heldHost) {
		Button("Hide").OnClick(func() {
			o.count.Set(o.count.Peek() + 1)
			if o.count.Peek() == 1 {
				o.hide()
			}
		})
		Text(func() string { return fmt.Sprint(o.count.Get()) })
	})
	o.frame()
	button := accessNode(t, o.e.accessTree(), platform.RoleButton, "Hide")
	built, presented := o.frames(), o.s.presented
	o.event(platform.SurfaceEvent{Kind: platform.AccessAction, ID: button.ID, Action: platform.AccessPress})
	o.frame()
	if o.frames() != built || o.s.presented != presented || !o.held {
		t.Fatalf("hidden by a press: laid out %d frames, presented %d, held %v", o.frames()-built, o.s.presented-presented, o.held)
	}
	o.show()
	o.frame()
	if o.s.presented != presented+1 || o.shows() != "1" {
		t.Fatalf("shown again: presented %d, showing %q", o.s.presented-presented, o.shows())
	}
	o.hide()
	o.event(platform.SurfaceEvent{Kind: platform.AccessAction, ID: button.ID, Action: platform.AccessPress})
	o.frame()
	if o.s.presented != presented+2 {
		t.Errorf("input out of sight: presented %d frames, want 1", o.s.presented-presented-1)
	}
}
