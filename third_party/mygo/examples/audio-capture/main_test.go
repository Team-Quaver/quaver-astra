package main

import (
	"os"
	"testing"

	"github.com/egoist/mygo/internal/wait"
	"github.com/egoist/mygo/plugins/audiocapture"
	"github.com/egoist/mygo/ui"
)

func TestAudioCaptureUI(t *testing.T) {
	fb := audiocapture.NewToneBackend(440, 0.5, audiocapture.PresetSpeech, 3200, false)
	outDir := t.TempDir()
	m := newModel(fb, outDir)
	tt := ui.NewTester(m.view, 680, 480)
	m.loadDevices()
	tt.Frame()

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
