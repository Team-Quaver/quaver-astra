// Audio Capture demonstrates plugins/audiocapture in a native UI app:
// device selection (microphone & system audio loopback), format presets,
// live VU meter & scrolling waveform, Voice Activity Detection (VAD),
// mute/pause/resume controls, streaming WAV recording, and instant playback.
//
//	go run ./examples/audio-capture
package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/audio"
	"github.com/egoist/mygo/plugins/audiocapture"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

type presetChoice struct {
	name   string
	format audiocapture.Format
}

var presets = []presetChoice{
	{name: "Speech (16 kHz Mono)", format: audiocapture.PresetSpeech},
	{name: "Voice (24 kHz Mono)", format: audiocapture.PresetVoice},
	{name: "Studio (48 kHz Stereo)", format: audiocapture.PresetStudio},
}

type uiState struct {
	starting  bool
	recording bool
	paused    bool
	muted     bool
	speaking  bool
	level     audiocapture.Level
	peakTick  int
	devTick   int
	duration  time.Duration
	lastFile  string
	status    string
	errText   string
}

type appModel struct {
	backend audiocapture.Backend
	devIdx  *ui.Signal[int]
	preIdx  *ui.Signal[int]
	state   *ui.Signal[uiState]

	mu            sync.Mutex
	devices       []audiocapture.Device
	peaks         []audio.Peak
	rec           *audiocapture.Recorder
	saveDone      chan struct{}
	stopRequested bool
	player        *audio.Player
	uiCtx         *ui.Context
	outDir        string
}

func newModel(backend audiocapture.Backend, outDir string) *appModel {
	return &appModel{
		backend: backend,
		devIdx:  ui.NewSignal(0),
		preIdx:  ui.NewSignal(0),
		state: ui.NewSignal(uiState{
			status: "Loading devices...",
			level:  audiocapture.Level{PeakDB: -100, RMSDB: -100}, // silence: 0 dBFS is the loudest
		}),
		outDir: outDir,
	}
}

// loadDevices enumerates devices, on a goroutine the view starts.
func (m *appModel) loadDevices() {
	var (
		devs []audiocapture.Device
		err  error
	)
	if m.backend != nil {
		devs, err = m.backend.Devices()
	} else {
		devs, err = audiocapture.Devices()
	}
	m.mu.Lock()
	m.devices = devs
	m.mu.Unlock()
	m.postUpdate(func(st uiState) uiState {
		st.devTick++
		if err != nil {
			st.errText = err.Error()
			st.status = "Failed to enumerate devices"
		} else {
			st.errText = ""
			st.status = "Ready to record"
		}
		return st
	})
}

var (
	rootStyle  = s.Of(s.Width(s.Fill), s.Height(s.Fill), s.Padding(20), s.Gap(14))
	titleStyle = s.Of(s.FontSize(22), s.FontWeight(s.Bold))
	mutedStyle = s.Of(s.FontSize(13), s.TextColor(s.Palette.TextMuted))
	cardStyle  = s.Of(s.Padding(14), s.Gap(10), s.Radius(10), s.Background(s.Palette.Surface), s.BorderWidth(1), s.BorderColor(s.Palette.Border))
	rowStyle   = s.Of(s.Direction(s.Horizontal), s.Gap(8), s.Align(s.Center))
	labelStyle = s.Of(s.FontSize(12), s.FontWeight(s.Bold), s.TextColor(s.Palette.TextMuted))
	meterTrack = s.Of(s.Width(s.Fill), s.Height(10), s.Radius(5), s.Background(s.Palette.Border))
	waveBox    = s.Of(s.Width(s.Fill), s.Height(96), s.Radius(8), s.Background(s.Palette.Background), s.BorderWidth(1), s.BorderColor(s.Palette.Border))
)

func (m *appModel) view() {
	m.mu.Lock()
	m.uiCtx = ui.Current()
	m.mu.Unlock()
	go m.loadDevices()

	ui.Column().Style(rootStyle).Children(func() {
		ui.Column().Style(s.Gap(4)).Children(func() {
			ui.Text("Audio Capture").Style(titleStyle)
			ui.Text("Zero-cgo native recording, live metering, VAD, and streaming WAV export.").Style(mutedStyle)
		})

		// Source & preset picker.
		ui.Column().Style(cardStyle).Children(func() {
			ui.Text("INPUT SOURCE").Style(labelStyle)
			ui.Row().Style(rowStyle).Children(func() {
				ui.DynamicOn(func() int { return m.state.Get().devTick }, func(_ int) {
					m.mu.Lock()
					devs := append([]audiocapture.Device(nil), m.devices...)
					m.mu.Unlock()
					if len(devs) == 0 {
						ui.Text("No capture devices detected").Style(mutedStyle)
						return
					}
					for i, dev := range devs {
						idx := i
						label := dev.Name
						if dev.Kind == audiocapture.KindSystem {
							label = "System: " + label
						}
						ui.Button(label).Key(fmt.Sprintf("dev-%d", i)).
							Disabled(func() bool { st := m.state.Get(); return st.recording || st.starting }).
							OnClick(func() { m.devIdx.Set(idx) })
					}
				})
			})

			ui.Text("FORMAT PRESET").Style(labelStyle)
			ui.Row().Style(rowStyle).Children(func() {
				for i, p := range presets {
					idx := i
					ui.Button(p.name).Key(fmt.Sprintf("preset-%d", i)).
						Disabled(func() bool { st := m.state.Get(); return st.recording || st.starting }).
						OnClick(func() { m.preIdx.Set(idx) })
				}
			})
		})

		// Live meter & waveform.
		ui.Column().Style(cardStyle).Children(func() {
			ui.Row().Style(s.Of(s.Direction(s.Horizontal), s.Justify(s.SpaceBetween), s.Align(s.Center))).Children(func() {
				ui.Text(func() string {
					st := m.state.Get()
					return fmt.Sprintf("Duration: %s  |  RMS: %.1f dBFS  |  Peak: %.1f dBFS",
						st.duration.Truncate(100*time.Millisecond), st.level.RMSDB, st.level.PeakDB)
				}).Style(mutedStyle)

				ui.Text(func() string {
					st := m.state.Get()
					if st.starting {
						return "STARTING"
					}
					if !st.recording {
						return "IDLE"
					}
					if st.paused {
						return "PAUSED"
					}
					if st.speaking {
						return "SPEAKING"
					}
					return "LISTENING"
				}).Style(s.Dynamic(func() s.Attr {
					st := m.state.Get()
					col := s.Palette.TextMuted
					if st.speaking {
						col = s.Palette.Success
					} else if st.recording && !st.paused {
						col = s.Palette.Accent
					}
					return s.Of(s.FontSize(12), s.FontWeight(s.Bold), s.TextColor(col))
				}))
			})

			// VU level bar.
			bar := ui.Box().Style(meterTrack).Draw(func(p *ui.Painter, bounds ui.Rect) {
				lvl := m.state.Peek().level
				frac := min(1, max(0, (lvl.RMSDB+60)/60))
				col := s.RGBA(59, 130, 246, 255)
				if lvl.Clipped {
					col = s.RGBA(239, 68, 68, 255)
				} else if lvl.RMSDB > -18 {
					col = s.RGBA(34, 197, 94, 255)
				}
				if w := bounds.W * frac; w > 0 {
					p.Fill(ui.Rect{X: bounds.X, Y: bounds.Y, W: w, H: bounds.H}, col, 5)
				}
			})
			ui.Watch(func() audiocapture.Level { return m.state.Get().level }, func(_, _ audiocapture.Level) { bar.Repaint() })

			// Live scrolling waveform canvas.
			wave := ui.Box().Style(waveBox).Draw(func(p *ui.Painter, bounds ui.Rect) {
				m.mu.Lock()
				peaks := m.peaks
				m.mu.Unlock()
				if len(peaks) == 0 {
					return
				}
				midY := bounds.Y + bounds.H/2
				barW := bounds.W / float32(len(peaks))
				if barW < 1 {
					barW = 1
				}
				for i, pk := range peaks {
					amp := max(pk.Max, -pk.Min)
					h := max(2, amp*(bounds.H-8))
					x := bounds.X + float32(i)*barW
					p.Fill(ui.Rect{X: x, Y: midY - h/2, W: max(1, barW-1), H: h}, s.RGBA(59, 130, 246, 220), 1)
				}
			})
			ui.Watch(func() int { return m.state.Get().peakTick }, func(_, _ int) { wave.Repaint() })
		})

		// Transport controls.
		ui.Row().Style(rowStyle).Children(func() {
			ui.PrimaryButton(func() string {
				if m.state.Get().recording {
					return "Stop"
				}
				return "Record"
			}).Key("toggle-record").
				Disabled(func() bool { return m.state.Get().starting }).
				OnClick(func() {
					if m.state.Get().recording {
						m.stopAsync()
					} else {
						m.start()
					}
				})

			ui.Button(func() string {
				if m.state.Get().paused {
					return "Resume"
				}
				return "Pause"
			}).Key("toggle-pause").
				Disabled(func() bool { return !m.state.Get().recording }).
				OnClick(m.togglePause)

			ui.Button(func() string {
				if m.state.Get().muted {
					return "Unmute"
				}
				return "Mute"
			}).Key("toggle-mute").
				Disabled(func() bool { return !m.state.Get().recording }).
				OnClick(m.toggleMute)

			ui.Button("Play Recording").Key("play").
				Disabled(func() bool {
					st := m.state.Get()
					return st.recording || st.starting || st.lastFile == ""
				}).
				OnClick(m.playLast)
		})

		ui.Text(func() string {
			st := m.state.Get()
			if st.errText != "" {
				return "Error: " + st.errText
			}
			return st.status
		}).Style(s.Dynamic(func() s.Attr {
			if m.state.Get().errText != "" {
				return s.Of(s.FontSize(13), s.TextColor(s.Palette.Danger))
			}
			return mutedStyle
		}))
	})
}

func (m *appModel) postUpdate(fn func(uiState) uiState) {
	m.mu.Lock()
	ctx := m.uiCtx
	m.mu.Unlock()
	ctx.Post(func() { m.state.Update(fn) })
}

func (m *appModel) start() {
	devIdx := m.devIdx.Get()
	preIdx := m.preIdx.Get()
	m.mu.Lock()
	if m.rec != nil || m.saveDone != nil {
		m.mu.Unlock()
		return
	}
	var dev audiocapture.Device
	if devIdx >= 0 && devIdx < len(m.devices) {
		dev = m.devices[devIdx]
	}
	dir := m.outDir
	if dir == "" {
		dir = os.TempDir()
	}
	done := make(chan struct{})
	m.saveDone = done
	m.stopRequested = false
	m.mu.Unlock()

	preset := presets[preIdx]
	m.state.Update(func(st uiState) uiState {
		st.starting = true
		st.errText = ""
		st.status = "Starting audio capture..."
		return st
	})

	// Open hardware and output file off the UI thread.
	go func() {
		defer func() {
			m.mu.Lock()
			m.rec = nil
			if m.saveDone == done {
				m.saveDone = nil
			}
			m.mu.Unlock()
			close(done)
		}()

		tmp, err := os.CreateTemp(dir, "mygo-capture-*.wav.tmp")
		if err != nil {
			m.postUpdate(func(st uiState) uiState { st.starting = false; st.errText = err.Error(); return st })
			return
		}
		tmpPath := tmp.Name()
		outPath := filepath.Join(dir, fmt.Sprintf("mygo-capture-%d.wav", time.Now().UnixNano()))

		ww, err := audiocapture.NewWAVWriter(tmp, preset.format, audiocapture.WAVPCM16)
		if err != nil {
			_ = tmp.Close()
			_ = os.Remove(tmpPath)
			m.postUpdate(func(st uiState) uiState { st.starting = false; st.errText = err.Error(); return st })
			return
		}

		opts := audiocapture.Options{
			DeviceID:      dev.ID,
			SystemAudio:   dev.Kind == audiocapture.KindSystem,
			Format:        preset.format,
			FrameDuration: 20 * time.Millisecond,
			HighPass:      true,
			WaveformBins:  96,
			Backend:       m.backend,
			VAD: &audiocapture.VADOptions{
				ThresholdDB:        -38,
				AdaptiveNoiseFloor: true,
			},
		}
		rec, err := audiocapture.Open(opts)
		if err != nil {
			_ = ww.Close()
			_ = tmp.Close()
			_ = os.Remove(tmpPath)
			m.postUpdate(func(st uiState) uiState { st.starting = false; st.errText = err.Error(); return st })
			return
		}
		m.mu.Lock()
		if m.stopRequested {
			m.mu.Unlock()
			_ = rec.Close()
			_ = ww.Close()
			_ = tmp.Close()
			_ = os.Remove(tmpPath)
			m.postUpdate(func(st uiState) uiState { st.starting = false; return st })
			return
		}
		m.rec = rec
		m.mu.Unlock()

		if err := rec.Start(); err != nil {
			_ = rec.Close()
			_ = ww.Close()
			_ = tmp.Close()
			_ = os.Remove(tmpPath)
			m.postUpdate(func(st uiState) uiState { st.starting = false; st.errText = err.Error(); return st })
			return
		}

		m.mu.Lock()
		if m.stopRequested {
			m.mu.Unlock()
			rec.RequestStop()
		} else {
			m.mu.Unlock()
		}

		m.postUpdate(func(st uiState) uiState {
			st.starting = false
			st.recording = true
			st.paused = false
			st.muted = false
			st.errText = ""
			st.status = "Recording to " + filepath.Base(outPath)
			return st
		})

		buf := make([]float32, max(1024, preset.format.SampleRate/20*preset.format.Channels))
		var peakScratch []audio.Peak
		lastUI := time.Now()
		var saveErr error
		for {
			n, rerr := rec.ReadFloat32(context.Background(), buf)
			if n > 0 {
				if werr := ww.WriteFloat32(buf[:n]); werr != nil {
					saveErr = werr
					rec.RequestStop()
					break
				}
				if time.Since(lastUI) >= 33*time.Millisecond {
					lastUI = time.Now()
					lvl := rec.Level()
					peaks := append([]audio.Peak(nil), rec.Peaks(peakScratch)...)
					dur := rec.Duration()
					spk := rec.Speaking()
					m.mu.Lock()
					m.peaks = peaks
					m.mu.Unlock()
					m.postUpdate(func(st uiState) uiState {
						st.level = lvl
						st.peakTick++
						st.duration = dur
						st.speaking = spk
						return st
					})
				}
			}
			if rerr != nil {
				if !errors.Is(rerr, io.EOF) {
					saveErr = rerr
				}
				break
			}
		}
		if cerr := ww.Close(); cerr != nil && saveErr == nil {
			saveErr = cerr
		}
		if cerr := tmp.Close(); cerr != nil && saveErr == nil {
			saveErr = cerr
		}
		if saveErr == nil {
			if rerr := os.Rename(tmpPath, outPath); rerr != nil {
				saveErr = rerr
			}
		}
		if saveErr != nil {
			_ = os.Remove(tmpPath)
		}
		dur := ww.Duration()
		size := ww.BytesWritten()

		m.postUpdate(func(st uiState) uiState {
			st.recording = false
			st.paused = false
			st.speaking = false
			st.duration = dur
			if saveErr != nil {
				st.errText = saveErr.Error()
				st.status = "Recording failed"
			} else {
				st.lastFile = outPath
				st.status = fmt.Sprintf("Saved %s (%s, %d KB)", filepath.Base(outPath), dur.Truncate(10*time.Millisecond), size/1024)
			}
			return st
		})
	}()
}

func (m *appModel) stopAsync() {
	m.mu.Lock()
	m.stopRequested = true
	rec := m.rec
	m.mu.Unlock()
	if rec != nil {
		rec.RequestStop()
	}
}

// beginStop requests capture stop and returns a channel closed once the WAV
// file is finalized (or nil if no capture is active or starting).
func (m *appModel) beginStop() <-chan struct{} {
	m.mu.Lock()
	m.stopRequested = true
	rec := m.rec
	done := m.saveDone
	m.mu.Unlock()
	if rec != nil {
		rec.RequestStop()
	}
	return done
}

func (m *appModel) togglePause() {
	m.mu.Lock()
	rec := m.rec
	m.mu.Unlock()
	if rec == nil {
		return
	}
	if rec.State() == audiocapture.StatePaused {
		_ = rec.Resume()
		m.state.Update(func(st uiState) uiState { st.paused = false; return st })
	} else {
		_ = rec.Pause()
		m.state.Update(func(st uiState) uiState { st.paused = true; return st })
	}
}

func (m *appModel) toggleMute() {
	m.mu.Lock()
	rec := m.rec
	m.mu.Unlock()
	if rec == nil {
		return
	}
	next := !rec.Muted()
	rec.SetMuted(next)
	m.state.Update(func(st uiState) uiState { st.muted = next; return st })
}

func (m *appModel) playLast() {
	path := m.state.Get().lastFile
	if path == "" {
		return
	}
	f, err := os.Open(path)
	if err != nil {
		m.state.Update(func(st uiState) uiState { st.errText = err.Error(); return st })
		return
	}
	p, err := audio.OpenStream(f)
	if err != nil {
		_ = f.Close()
		m.state.Update(func(st uiState) uiState { st.errText = err.Error(); return st })
		return
	}
	m.mu.Lock()
	if m.player != nil {
		m.player.Close()
	}
	m.player = p
	m.mu.Unlock()
	p.Play()
}

func main() {
	m := newModel(nil, os.TempDir())
	mygo.App.WhenReady(func() {
		win := mygo.NewWindow(mygo.WindowOptions{
			Title:   "MyGo Audio Capture",
			Width:   680,
			Height:  480,
			Content: ui.View(m.view),
		})
		// Defer window close off the main thread while an active recording
		// finalizes its WAV header so the main loop stays responsive for
		// UI updates and mobile native calls.
		win.OnClose(func(e *mygo.CloseEvent) {
			if done := m.beginStop(); done != nil {
				e.PreventDefault()
				go func() {
					<-done
					win.Close()
				}()
			}
		})
		win.Show()
	})
	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}
