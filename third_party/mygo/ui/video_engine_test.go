package ui

import (
	"errors"
	"image/color"
	"testing"
	"time"
)

// TestEngineVideoWakeFromGoroutine checks that an engine wakes the window
// from any goroutine, as a decoder's own thread does when a picture comes
// or a seek lands, and that the wake makes the window ask for the frame
// that shows it.
func TestEngineVideoWakeFromGoroutine(t *testing.T) {
	e := &pictureEngine{colors: []color.RGBA{videoRed, videoGreen}, shown: -1, state: VideoLoading}
	p, tt, shows := engineTester(e, true, NewSignal(true))
	t.Cleanup(p.Close)
	tt.Frame()
	if tt.FrameRequested() {
		t.Fatal("loading: a frame asked for")
	}
	e.setState(VideoReady)
	woke := make(chan struct{})
	go func() {
		defer close(woke)
		e.wakeNow()
	}()
	<-woke
	if !tt.FrameRequested() {
		t.Fatal("the engine's wake from another goroutine asked for no frame")
	}
	tt.Frame()
	if got := shows(); got != videoRed || !p.Ready() {
		t.Fatalf("loaded: %v, ready %v", got, p.Ready())
	}
}

// TestEngineVideoStates checks that the player reports the state the
// engine is in, a stream waiting for data as buffering, and a video that
// stopped with an error as failed, neither playing nor ended, its error
// kept.
func TestEngineVideoStates(t *testing.T) {
	e := &pictureEngine{colors: []color.RGBA{videoRed, videoGreen, videoBlue}, shown: -1, state: VideoLoading, readyOnFrame: true}
	p, tt, shows := engineTester(e, true, NewSignal(true))
	t.Cleanup(p.Close)
	tt.Frame()
	if got := shows(); got != videoRed || !p.Ready() || p.Buffering() {
		t.Fatalf("first picture: %v, ready %v, buffering %v", got, p.Ready(), p.Buffering())
	}
	e.setState(VideoBuffering)
	tt.Advance(100 * time.Millisecond)
	if !p.Buffering() {
		t.Fatal("buffering: the player does not report it")
	}
	e.fail(errors.New("a codec the system lacks"))
	tt.Advance(100 * time.Millisecond)
	if err := p.Err(); err == nil || p.Buffering() || p.Playing() || p.Ended() {
		t.Fatalf("failed: err %v, buffering %v, playing %v, ended %v", p.Err(), p.Buffering(), p.Playing(), p.Ended())
	}
}
