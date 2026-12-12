// Video plays video in native UI, as a launcher's store page does: a
// short GIF loops behind the window's content, and a trailer with sound
// plays over it, with controls to pause it, seek and mute it.
//
//	go run ./examples/video
//
// The GIF decodes in Go (ui.NewGIFDecoder), on every system: its frames
// decode on a goroutine a few ahead, and each reaches the screen as it
// comes due, so the window draws one frame for each of the clip's and none
// between. It stands still while the window is out of sight, and shows its
// first frame while the desktop asks for less motion.
//
// The trailer, an MP4 of H.264 and AAC embedded in the app, plays with the
// system's media framework (package ui/video): AVFoundation on macOS,
// Media Foundation on Windows, GStreamer on Linux and the video element in
// browsers, which decode it in hardware where they can and play its sound
// in sync. Its pictures reach the window's renderer where the decoder left
// them, on the GPU.
package main

import (
	_ "embed"
	"fmt"
	"log"
	"time"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/video"
)

var (
	//go:embed waves.gif
	wavesGIF []byte
	//go:embed trailer.mp4
	trailerMP4 []byte
)

// app is the state the window shows.
type app struct {
	waves *ui.VideoPlayer
	// trailer is the trailer's player once opened, and trailerErr what
	// stopped it from opening, as a system without a media framework.
	trailer    *ui.Signal[*ui.VideoPlayer]
	trailerErr *ui.Signal[string]
	openErr    error
	muted      *ui.Signal[bool]
	seek       *ui.Signal[float64]
}

func newApp() (*app, error) {
	d, err := ui.NewGIFDecoder(wavesGIF)
	if err != nil {
		return nil, err
	}
	waves, err := ui.NewVideoPlayer(d)
	if err != nil {
		return nil, err
	}
	return &app{
		waves:   waves.SetLoop(true).SetMuted(true),
		trailer: ui.NewSignal[*ui.VideoPlayer](nil), trailerErr: ui.NewSignal(""),
		muted: ui.NewSignal(false), seek: ui.NewSignal(0.0),
	}, nil
}

// watch opens the trailer, which plays once a Video shows it.
func (s *app) watch() {
	p, err := video.OpenData(trailerMP4)
	if s.openErr = err; err != nil {
		s.trailerErr.Set(err.Error())
		return
	}
	s.muted.Set(false)
	s.trailer.Set(p)
	// The background holds still while the trailer plays.
	s.waves.Pause()
}

// closeTrailer stops the trailer and its sound.
func (s *app) closeTrailer() {
	s.trailer.Peek().Close()
	s.trailer.Set(nil)
	s.waves.Play()
}

var (
	white   = s.RGB(255, 255, 255)
	fill    = s.Of(s.Width(s.Fill), s.Height(s.Fill))
	overlay = s.Of(s.Position(s.Absolute), s.Top(0), s.Left(0), s.Right(0), s.Bottom(0),
		s.Align(s.Center), s.Justify(s.Center), s.Gap(16))
	title = s.Of(s.FontSize(44), s.FontWeight(s.Bold), s.TextColor(white))
	panel = s.Of(s.Width(480), s.Gap(8), s.Padding(12), s.Background(s.RGBA(0, 0, 0, 0.8)), s.Radius(12))
)

// view makes the interface, once: what changes follows the signals.
func (a *app) view() {
	ui.Box().Style(fill).Children(func() {
		ui.Video(a.waves).Fit(ui.Cover).Style(fill)
		// Over the clip, which takes the window.
		ui.Column().Style(overlay).Children(func() {
			ui.Show(func() bool { return a.trailer.Get() != nil }, func() {
				a.trailerView(a.trailer.Peek())
			}, func() {
				ui.Text("Wavelength").Style(title)
				ui.Row().Style(s.Gap(8)).Children(func() {
					ui.Button(func() string {
						if a.waves.IsPlaying() {
							return "Pause"
						}
						return "Play"
					}).Style(s.Width(96)).OnClick(func() {
						if a.waves.Playing() {
							a.waves.Pause()
						} else {
							a.waves.Play()
						}
					})
					ui.Button("Watch the trailer").OnClick(a.watch)
				})
				ui.Text(a.trailerErr).Style(s.TextColor(white))
			})
		})
	})
}

// trailerView shows the trailer and its controls.
func (a *app) trailerView(p *ui.VideoPlayer) {
	ui.Column().Style(panel).Children(func() {
		ui.Box().Style(s.Width(456), s.Height(256), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
			ui.Video(p).Fit(ui.Contain).Label("Trailer").Style(s.Width(456), s.Height(256), s.Radius(6))
			ui.Text(func() string {
				switch err := p.Err(); {
				case err != nil:
					return err.Error()
				case !p.Ready() || p.Buffering():
					return "Loading…"
				}
				return ""
			}).Style(s.Position(s.Absolute), s.TextColor(white))
		})
		ui.Row().Style(s.Gap(8)).Children(func() {
			ui.Button(func() string {
				if p.IsPlaying() {
					return "Pause"
				}
				return "Play"
			}).Style(s.Width(72)).OnClick(func() {
				if p.Playing() {
					p.Pause()
				} else {
					p.Play()
				}
			})
			// The slider follows the video, and seeks it as it is dragged.
			ui.Watch(func() float64 { return p.Position().Seconds() }, func(v, _ float64) { a.seek.Set(v) })
			ui.Watch(a.seek.Get, func(v, _ float64) {
				if abs(v-p.Position().Seconds()) > 0.3 {
					p.Seek(time.Duration(v * float64(time.Second)))
				}
			})
			ui.Dynamic(func() {
				// Made again once the video's length is known.
				ui.Slider(a.seek, 0, max(p.Duration().Seconds(), 0.001)).Label("Position").Style(s.Grow(1))
			})
			ui.Text(func() string { return clock(p.Position()) + " / " + clock(p.Duration()) }).Style(s.TextColor(white))
			ui.Button(func() string {
				if a.muted.Get() {
					return "Unmute"
				}
				return "Mute"
			}).Style(s.Width(92)).OnClick(func() {
				a.muted.Set(!a.muted.Peek())
				p.SetMuted(a.muted.Peek())
			})
			ui.Button("Close").OnClick(a.closeTrailer)
		})
	})
}

func abs(v float64) float64 {
	if v < 0 {
		return -v
	}
	return v
}

// clock is a time as minutes and seconds.
func clock(d time.Duration) string {
	sec := int(d.Round(time.Second) / time.Second)
	return fmt.Sprintf("%d:%02d", sec/60, sec%60)
}

func main() {
	s, err := newApp()
	if err != nil {
		log.Fatal(err)
	}
	mygo.App.WhenReady(func() {
		mygo.NewWindow(mygo.WindowOptions{
			Title:   "Video",
			Width:   640,
			Height:  400,
			Content: ui.View(s.view),
		})
	})
	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}
