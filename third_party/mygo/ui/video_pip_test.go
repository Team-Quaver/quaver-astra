package ui

import (
	"testing"

	"github.com/egoist/mygo/internal/platform"
	"github.com/egoist/mygo/style"
)

type pipEngine struct {
	fakeEngine
	wake           func()
	sysPlaying     bool
	followsPending bool
}

func (f *pipEngine) SetWake(w func())      { f.wake = w }
func (f *pipEngine) NativePlayer() uintptr { return 42 }
func (f *pipEngine) Followed() (bool, bool) {
	changed := f.followsPending
	f.followsPending = false
	return f.playing, changed
}

func (f *pipEngine) systemPlays(on bool) {
	f.playing, f.followsPending = on, true
	if f.wake != nil {
		f.wake()
	}
}

type pipSurface struct {
	player   uintptr
	frame    platform.RectF
	restored int
	auto     bool
	h        platform.PictureInPictureHandler
	sets     int
	toggles  int
	released bool
}

func (s *pipSurface) SetPictureInPicture(player uintptr, frame platform.RectF, auto bool, h platform.PictureInPictureHandler) {
	s.player, s.frame, s.auto, s.h = player, frame, auto, h
	s.sets++
}
func (s *pipSurface) PictureInPictureRestored(uintptr) { s.restored++ }
func (s *pipSurface) ReleasePictureInPicture(uintptr)  { s.released = true }
func (s *pipSurface) TogglePictureInPicture(uintptr)   { s.toggles++ }

var testPiP *pipSurface

func (h *testHost) pipSurface() platform.PictureInPictureSurface {
	if testPiP == nil {
		return nil
	}
	return testPiP
}

func pipTester(t *testing.T, muted bool) (*Tester, *pipEngine, *VideoPlayer, *pipSurface) {
	t.Helper()
	s := &pipSurface{}
	testPiP = s
	t.Cleanup(func() { testPiP = nil })
	f := &pipEngine{}
	p := NewEngineVideoPlayer(f).SetMuted(muted)
	t.Cleanup(p.Close)
	tt, _, _ := videoTester(p, NewSignal(true))
	return tt, f, p, s
}

func TestVideoPictureInPictureToggle(t *testing.T) {
	tt, _, p, s := pipTester(t, false)
	if s.sets != 0 {
		t.Fatal("a video that never used picture in picture readied it")
	}
	var active bool
	Effect(func() { active = p.IsPictureInPictureActive().Get() })
	p.TogglePictureInPicture()
	if s.sets != 1 || s.toggles != 1 || s.player != 42 || s.auto {
		t.Fatalf("set %d times, toggled %d, player %d, auto %v", s.sets, s.toggles, s.player, s.auto)
	}
	s.h.PictureInPictureChanged(true)
	tt.Frame()
	if !active {
		t.Error("in picture in picture, the binding says it is not")
	}
	p.TogglePictureInPicture()
	if s.sets != 1 || s.toggles != 2 {
		t.Errorf("toggled back: set %d times, toggled %d", s.sets, s.toggles)
	}
	s.h.PictureInPictureChanged(false)
	tt.Frame()
	if active {
		t.Error("back, the binding says it is in picture in picture")
	}
}

func TestVideoPictureInPictureAutomatically(t *testing.T) {
	_, _, p, s := pipTester(t, false)
	p.SetPictureInPictureAutomatically(true)
	if s.sets != 1 || !s.auto || !p.PictureInPictureAutomatically() {
		t.Fatalf("set %d times, auto %v", s.sets, s.auto)
	}
	p.SetPictureInPictureAutomatically(false)
	if s.sets != 2 || s.auto {
		t.Errorf("turned off: set %d times, auto %v", s.sets, s.auto)
	}
}

func TestVideoFollowsSystem(t *testing.T) {
	tt, f, p, _ := pipTester(t, false)
	f.systemPlays(false)
	tt.Frame()
	if p.Playing() || p.IsPlaying() {
		t.Fatal("the system paused it, and it says it plays")
	}
	f.systemPlays(true)
	tt.Frame()
	if !p.Playing() {
		t.Fatal("the system played it, and it says it is paused")
	}
}

func TestVideoPictureInPictureMutedPlaysOn(t *testing.T) {
	tt, f, p, s := pipTester(t, true)
	p.TogglePictureInPicture()
	s.h.PictureInPictureChanged(true)
	tt.SetWindowHidden(true)
	if !f.playing {
		t.Error("muted, in picture in picture, out of sight, it stopped")
	}
}

func TestVideoPictureInPictureRestoreAndClose(t *testing.T) {
	tt, _, p, s := pipTester(t, false)
	restored := 0
	p.OnPictureInPictureRestore(func() { restored++ })
	p.TogglePictureInPicture()
	s.h.PictureInPictureChanged(true)
	s.h.PictureInPictureRestore()
	if restored != 1 || s.restored != 0 {
		t.Fatalf("app restored %d times; the system let finish %d times before a frame", restored, s.restored)
	}
	tt.Frame()
	if s.restored != 1 {
		t.Errorf("after the frame, the system let finish %d times", s.restored)
	}
	p.Close()
	if !s.released || p.IsPictureInPictureActive().Peek() {
		t.Errorf("closed: released %v, active %v", s.released, p.IsPictureInPictureActive().Peek())
	}
}

func TestVideoPictureInPictureUnsupported(t *testing.T) {
	f := &pipEngine{}
	p := NewEngineVideoPlayer(f)
	t.Cleanup(p.Close)
	videoTester(p, NewSignal(true))
	p.TogglePictureInPicture()
	p.SetPictureInPictureAutomatically(true)
	if p.IsPictureInPictureActive().Peek() {
		t.Error("unsupported, it says it is in picture in picture")
	}
}

func TestVideoPictureInPictureFrame(t *testing.T) {
	s := &pipSurface{}
	testPiP = s
	t.Cleanup(func() { testPiP = nil })
	p := NewEngineVideoPlayer(&pipEngine{})
	t.Cleanup(p.Close)
	pad := NewSignal(float32(0))
	tt := NewTester(func() {
		Box().Style(style.Dynamic(func() style.Attr { return style.Padding(pad.Get()) })).Children(func() {
			Video(p).Style(style.Width(16), style.Height(12))
		})
	}, 40, 40)
	p.TogglePictureInPicture()
	if s.frame != (platform.RectF{W: 16, H: 12}) {
		t.Fatalf("readied at %+v", s.frame)
	}
	pad.Set(8)
	tt.Frame()
	if s.frame != (platform.RectF{X: 8, Y: 8, W: 16, H: 12}) {
		t.Errorf("moved, the system has it at %+v", s.frame)
	}
}
