package main

import (
	"bytes"
	"os"
	"testing"

	"github.com/egoist/mygo/audio"
	"github.com/egoist/mygo/internal/wait"
	"github.com/egoist/mygo/plugins/audiocapture"
	"github.com/egoist/mygo/ui"
)

func TestAudioCaptureUI(t *testing.T) {
	fb := audiocapture.NewToneBackend(440, 0.5, audiocapture.PresetSpeech, 3200, false)
	outDir := t.TempDir()
	m := newModel(fb, outDir)
	tt := open(t, m, m.view)

	for _, want := range []string{"Audio Capture", "Fake Tone Generator", "Speech (16 kHz Mono)", "Record", "Ready to record"} {
		if _, ok := tt.Find(want); !ok {
			t.Errorf("missing expected UI text %q", want)
		}
	}

	// Start a recording via the UI and wait for it to finish & save cleanly.
	if err := tt.Click("Record"); err != nil {
		t.Fatalf("Click Record: %v", err)
	}
	wait.Until(t, "recording saved", func() bool {
		tt.Frame()
		return m.state.Get().lastFile != ""
	})
	savedPath := m.state.Get().lastFile
	info, err := os.Stat(savedPath)
	if err != nil || info.Size() <= 44 {
		t.Fatalf("expected non-empty saved WAV at %s: %v", savedPath, err)
	}
	if u := tt.Untracked(); len(u) > 0 {
		t.Errorf("untracked signals: %v", u)
	}
}

// open shows the app in view, with its devices found.
func open(t *testing.T, m *appModel, view func()) *ui.Tester {
	t.Helper()
	tt := ui.NewTester(view, 680, 480)
	wait.Until(t, "the devices", func() bool {
		tt.Frame()
		return m.state.Peek().devTick > 0
	})
	return tt
}

// The level bar and the waveform are drawn anew as sound comes in: a view
// that heard it shows what one made after it does. That one is made in the
// same window, which has drawn its glyphs: another window draws them for
// itself, which DirectWrite now and then does with other pixels.
func TestMetersFollowSound(t *testing.T) {
	m := newModel(audiocapture.NewToneBackend(440, 0.5, audiocapture.PresetSpeech, 3200, false), t.TempDir())
	made := ui.NewSignal(0)
	tt := open(t, m, func() { ui.DynamicOn(made.Get, func(int) { m.view() }) })
	same := func(what string) {
		t.Helper()
		heard := tt.Image().Pix
		tick := m.state.Peek().devTick
		made.Update(func(n int) int { return n + 1 })
		wait.Until(t, "the devices", func() bool {
			tt.Frame()
			return m.state.Peek().devTick > tick
		})
		if !bytes.Equal(tt.Image().Pix, heard) {
			t.Errorf("%s: the window shows what it did before", what)
		}
	}
	same("nothing heard")
	if !tt.HasText("Duration: 0s  |  RMS: -100.0 dBFS  |  Peak: -100.0 dBFS") {
		t.Errorf("before any sound the level is not silence: %q", tt.Texts())
	}
	m.state.Update(func(st uiState) uiState { st.level.RMSDB = -10; return st })
	tt.Frame()
	same("a level")
	m.peaks = []audio.Peak{{Min: -1, Max: 1}, {Min: -0.2, Max: 0.4}, {Min: -0.5, Max: 0.5}}
	m.state.Update(func(st uiState) uiState { st.peakTick++; return st })
	tt.Frame()
	same("peaks")
}
