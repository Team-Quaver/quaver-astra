package ui

import "testing"

func TestVideoPlayerNativePlayer(t *testing.T) {
	p := NewEngineVideoPlayer(&pipEngine{})
	t.Cleanup(p.Close)
	if got := p.NativePlayer(); got != 42 {
		t.Errorf("NativePlayer() = %d, want the engine's, 42", got)
	}
	p.Close()
	if got := p.NativePlayer(); got != 0 {
		t.Errorf("closed, NativePlayer() = %d, want 0", got)
	}

	plain := NewEngineVideoPlayer(&fakeEngine{})
	t.Cleanup(plain.Close)
	if got := plain.NativePlayer(); got != 0 {
		t.Errorf("of an engine without one, NativePlayer() = %d, want 0", got)
	}

	decoder := newVideo(t, videoRed)
	if got := decoder.NativePlayer(); got != 0 {
		t.Errorf("of a decoder's video, NativePlayer() = %d, want 0", got)
	}
}
