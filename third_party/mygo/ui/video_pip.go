package ui

import (
	"github.com/egoist/mygo/internal/media"
	"github.com/egoist/mygo/internal/platform"
	"github.com/egoist/mygo/internal/reactive"
)

type videoPiP struct {
	active   *reactive.Signal[bool]
	auto     bool
	restore  func()
	used     bool
	surface  platform.PictureInPictureSurface
	sentAuto bool
	win      *engine
	// frame is where the window last showed the video, which the system
	// animates picture in picture from and back to.
	frame     platform.RectF
	restoring bool
}

func (p *VideoPlayer) pipState() *videoPiP {
	if p.pip == nil {
		p.pip = &videoPiP{active: reactive.NewSignal(false).OwnedWrite()}
	}
	return p.pip
}

// TogglePictureInPicture moves the video in or out of picture in picture,
// on iOS for a video a Video shows; elsewhere it does nothing.
func (p *VideoPlayer) TogglePictureInPicture() {
	st := p.pipState()
	st.used = true
	p.syncPiP()
	if np, ok := p.eng.(media.NativePlayer); ok && st.surface != nil {
		st.surface.TogglePictureInPicture(np.NativePlayer())
	}
}

// IsPictureInPictureActive reports whether picture in picture shows it.
func (p *VideoPlayer) IsPictureInPictureActive() Reader[bool] { return p.pipState().active }

// SetPictureInPictureAutomatically starts it as the app goes to the
// background while it plays, on iOS. It returns the player.
func (p *VideoPlayer) SetPictureInPictureAutomatically(on bool) *VideoPlayer {
	st := p.pipState()
	st.auto = on
	st.used = st.used || on
	p.syncPiP()
	return p
}

// PictureInPictureAutomatically reports SetPictureInPictureAutomatically.
func (p *VideoPlayer) PictureInPictureAutomatically() bool { return p.pip != nil && p.pip.auto }

// OnPictureInPictureRestore sets fn to show the video again before the
// system moves it back from picture in picture. It returns the player.
func (p *VideoPlayer) OnPictureInPictureRestore(fn func()) *VideoPlayer {
	p.pipState().restore = fn
	return p
}

func (p *VideoPlayer) pipActive() bool { return p.pip != nil && p.pip.active.Peek() }

func (p *VideoPlayer) syncPiP() {
	st := p.pip
	if st == nil || !st.used || p.closed || p.e == nil {
		return
	}
	np, ok := p.eng.(media.NativePlayer)
	h, _ := p.e.host.(pipSurfaceHost)
	if !ok || h == nil {
		return
	}
	s := h.pipSurface()
	if s == nil || s == st.surface && st.auto == st.sentAuto {
		return
	}
	st.surface, st.sentAuto, st.win = s, st.auto, p.e
	if r, ok := p.pipFrame(p.e); ok {
		st.frame = r
	}
	s.SetPictureInPicture(np.NativePlayer(), st.frame, st.auto, videoPiPHandler{p})
}

// pipFrame returns where an element of window e shows the video.
func (p *VideoPlayer) pipFrame(e *engine) (platform.RectF, bool) {
	for _, el := range p.views {
		if el.c.e == e && e.alive(el.id, el.gen) && e.shown(el.id) {
			b := e.contentBox(el.id)
			return platform.RectF{X: float64(b.X), Y: float64(b.Y), W: float64(b.W), H: float64(b.H)}, true
		}
	}
	return platform.RectF{}, false
}

// placePiP runs after each frame of window e: it tells the system where
// the video moved, and that a restore may finish once the frame shows it.
func (p *VideoPlayer) placePiP(e *engine) {
	st := p.pip
	if st == nil || st.surface == nil || st.win != e || p.closed {
		return
	}
	np := p.eng.(media.NativePlayer)
	if r, ok := p.pipFrame(e); ok && r != st.frame {
		st.frame = r
		st.surface.SetPictureInPicture(np.NativePlayer(), r, st.auto, videoPiPHandler{p})
	}
	if st.restoring {
		st.restoring = false
		st.surface.PictureInPictureRestored(np.NativePlayer())
	}
}

type pipSurfaceHost interface {
	pipSurface() platform.PictureInPictureSurface
}

func (h *windowHost) pipSurface() platform.PictureInPictureSurface {
	if h.conn == nil {
		return nil
	}
	s, _ := h.conn.Surface.(platform.PictureInPictureSurface)
	return s
}

func (p *VideoPlayer) releasePiP() {
	st := p.pip
	if st == nil || st.surface == nil {
		return
	}
	if np, ok := p.eng.(media.NativePlayer); ok {
		st.surface.ReleasePictureInPicture(np.NativePlayer())
	}
	st.surface = nil
	st.active.Set(false)
}

type videoPiPHandler struct{ p *VideoPlayer }

func (h videoPiPHandler) PictureInPictureChanged(active bool) {
	p := h.p
	if p.closed {
		return
	}
	p.pip.win.handle(func() {
		p.pip.active.Set(active)
		p.holdEngine()
		p.changed()
	})
}

func (h videoPiPHandler) PictureInPictureRestore() {
	p, st := h.p, h.p.pip
	if p.closed {
		return
	}
	if st.restore != nil {
		st.win.handle(st.restore)
	}
	// The next frame that shows the video lets the system finish.
	for _, el := range p.views {
		if el.c.e == st.win && st.win.alive(el.id, el.gen) {
			st.restoring = true
			st.win.mark(el.id, dirtyPaint)
			return
		}
	}
	st.surface.PictureInPictureRestored(p.eng.(media.NativePlayer).NativePlayer())
}
