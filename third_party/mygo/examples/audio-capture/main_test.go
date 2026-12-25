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
	tt := open(t, m)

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

// open shows the app, with its devices found.
func open(t *testing.T, m *appModel) *ui.Tester {
	t.Helper()
	tt := ui.NewTester(m.view, 680, 480)
	wait.Until(t, "the devices", func() bool {
		tt.Frame()
		return m.state.Peek().devTick > 0
	})
	return tt
}

// The level bar and the waveform are drawn anew as sound comes in: a window
// that heard it shows what one opened after it does.
func TestMetersFollowSound(t *testing.T) {
	same := func(what string, tt *ui.Tester, m *appModel) {
		t.Helper()
		fresh := newModel(m.backend, m.outDir)
		st := m.state.Peek()
		st.devTick = 0
		fresh.state.Set(st)
		fresh.peaks = m.peaks
		if !bytes.Equal(tt.Image().Pix, open(t, fresh).Image().Pix) {
			t.Errorf("%s: the window shows what it did before", what)
		}
	}
	m := newModel(audiocapture.NewToneBackend(440, 0.5, audiocapture.PresetSpeech, 3200, false), t.TempDir())
	tt := open(t, m)
	same("nothing heard", tt, m)
	if !tt.HasText("Duration: 0s  |  RMS: -100.0 dBFS  |  Peak: -100.0 dBFS") {
		t.Errorf("before any sound the level is not silence: %q", tt.Texts())
	}
	m.state.Update(func(st uiState) uiState { st.level.RMSDB = -10; return st })
	tt.Frame()
	same("a level", tt, m)
	m.peaks = []audio.Peak{{Min: -1, Max: 1}, {Min: -0.2, Max: 0.4}, {Min: -0.5, Max: 0.5}}
	m.state.Update(func(st uiState) uiState { st.peakTick++; return st })
	tt.Frame()
	same("peaks", tt, m)
}
