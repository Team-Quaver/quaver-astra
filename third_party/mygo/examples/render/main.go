// Render makes a video of native UI with the render plugin: a six second
// promo at 1920×1080 and 30 frames a second, with sound, whose frames
// draw on the GPU, as a window's do, and encode with the system's encoder.
//
//	go run ./examples/render                    # promo.mp4
//	go run ./examples/render -o promo.mov -codec prores
//	go run ./examples/render -o frames/%04d.png # PNGs
//	go run ./examples/render -renderer cpu      # on the CPU
//	go run ./examples/render -workers 1         # one frame at a time
//	go run ./examples/render -preview           # plays it in a window
//
// The view is package ui's: text, boxes and real widgets, a switch, a
// slider and a progress bar, moved by the frame (Interpolate, Spring),
// which their bindings follow as they follow signals, and by ui's own
// animations, which follow the video's clock. The sound is made here
// too: plucks of a sine, played where the scenes start.
package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"math"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/plugins/render"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

const (
	fps    = 30
	frames = 6 * fps
)

var (
	accent = s.Hex("#22d3ee")
	ink    = s.Hex("#0b1120")
	muted  = s.Hex("#94a3b8")

	// centered fills a scene and centers what it holds.
	centered = s.Of(s.Width(s.Fill), s.Height(s.Fill), s.Align(s.Center), s.Justify(s.Center))
	card     = s.Of(s.Width(460), s.Padding(28), s.Gap(20), s.Radius(24), s.Background(s.Hex("#111827")),
		s.BorderWidth(1), s.BorderColor(s.Hex("#1f2937")), s.Shadow(s.BoxShadow{Y: 24, Blur: 60, Color: s.RGBA(0, 0, 0, 0.5)}))
	chip = s.Of(s.FontSize(26), s.TextColor(accent), s.Padding(10, 18), s.Radius(14), s.Background(s.RGBA(34, 211, 238, 0.12)))
)

// promo is the composition: a title, a card of widgets, and where its
// frames are drawn.
func promo(pluck *render.Sound) render.Composition {
	return render.Composition{
		Width: 1920, Height: 1080, FPS: fps, Frames: frames, Scale: 2,
		Dark: true, Background: ink,
		View: func(f render.Frame) {
			f.Sequence(0, 75, func(f render.Frame) { title(f, pluck) })
			f.Sequence(60, 75, func(f render.Frame) { scene(f, pluck) })
			f.Sequence(125, 0, func(f render.Frame) { outro(f, pluck) })
		},
	}
}

// title springs the name in, and fades the scene out at its end.
func title(f render.Frame, pluck *render.Sound) {
	f.Audio(pluck)
	tag := f.Shift(12, 0)
	ui.Column().Style(s.Dynamic(func() s.Attr {
		return s.Of(centered, s.Gap(14), s.Opacity(float32(f.Interpolate([]float64{60, 74}, []float64{1, 0}))))
	})).Children(func() {
		ui.Text("MyGo").Style(s.Dynamic(func() s.Attr {
			in := f.Spring(ui.Bouncy.Spring)
			return s.Of(s.FontSize(120), s.FontWeight(s.Bold), s.LetterSpacing(-3),
				s.Scale(float32(0.6+0.4*in)), s.Opacity(float32(min(in*1.5, 1))))
		}))
		ui.Text("Native UI, rendered to video").Style(s.Dynamic(func() s.Attr {
			return s.Of(s.FontSize(30), s.TextColor(muted),
				s.Opacity(float32(tag.Interpolate([]float64{0, 12}, []float64{0, 1}))),
				s.Y(float32(tag.Interpolate([]float64{0, 12}, []float64{24, 0}, render.Interpolation{Easing: ui.EaseOut}))))
		}))
	})
}

// scene shows widgets at work: the slider and the bar follow the frame,
// and the switch turns on halfway, with ui's own animation.
func scene(f render.Frame, pluck *render.Sound) {
	f.Audio(pluck, render.AudioOptions{Volume: 0.7})
	// The widgets take signals, which follow the frame.
	on := ui.NewSignal(false)
	level := ui.NewSignal(0.0)
	ui.Watch(func() bool { return f.Index() >= 30 }, func(v, _ bool) { on.Set(v) })
	ui.Watch(func() float64 {
		return f.Interpolate([]float64{8, 50}, []float64{0.1, 0.85}, render.Interpolation{Easing: ui.EaseInOut})
	}, func(v, _ float64) { level.Set(v) })
	ui.Column().Style(s.Dynamic(func() s.Attr {
		return s.Of(centered, s.Opacity(float32(f.Interpolate([]float64{60, 74}, []float64{1, 0}))))
	})).Children(func() {
		ui.Column().Style(s.Dynamic(func() s.Attr {
			rise := f.Spring(ui.Snappy.Spring)
			return s.Of(card, s.Y(float32(80*(1-rise))), s.Opacity(float32(min(rise*2, 1))))
		})).Children(func() {
			ui.Row().Style(s.Align(s.Center)).Children(func() {
				ui.Text("Export").Style(s.FontSize(26), s.FontWeight(s.Bold))
				ui.Spacer()
				ui.Switch(on, "").Label("Export")
			})
			ui.Text(func() string { return fmt.Sprintf("Quality %.0f%%", level.Get()*100) }).Style(s.TextColor(muted))
			ui.Slider(level, 0, 1).Label("Quality")
			ui.ProgressBar(func() float64 { return f.Interpolate([]float64{20, 70}, []float64{0, 1}) })
			ui.Row().Style(s.Gap(10)).Children(func() {
				ui.Badge(func() string { return fmt.Sprintf("frame %d", f.Index()) })
				ui.Spacer()
				ui.Button("Cancel")
				ui.PrimaryButton("Render")
			})
		})
	})
}

// outro names the renderers, one after another.
func outro(f render.Frame, pluck *render.Sound) {
	f.Audio(pluck, render.AudioOptions{Volume: 0.8})
	ui.Column().Style(centered, s.Gap(18)).Children(func() {
		ui.Text("Drawn on the GPU").Style(s.Dynamic(func() s.Attr {
			return s.Of(s.FontSize(56), s.FontWeight(s.Bold), s.Opacity(float32(f.Interpolate([]float64{0, 10}, []float64{0, 1}))))
		}))
		ui.Row().Style(s.Gap(16)).Children(func() {
			for i, name := range []string{"Metal", "Direct3D 11", "OpenGL", "CPU"} {
				g := f.Shift(8+5*i, 0)
				ui.Text(name).Style(s.Dynamic(func() s.Attr {
					st := g.Spring(ui.Snappy.Spring)
					return s.Of(chip, s.Opacity(float32(min(st*2, 1))), s.Y(float32(30*(1-st))))
				}))
			}
		})
	})
}

// newPluck makes a pluck: a sine of A4 with its octave, dying away.
func newPluck() *render.Sound {
	const rate = 48000
	pcm := make([]float32, rate*6/10)
	for i := range pcm {
		t := float64(i) / rate
		env := math.Exp(-7*t) * min(t/0.004, 1)
		pcm[i] = float32(0.3 * env * (math.Sin(2*math.Pi*440*t) + 0.4*math.Sin(2*math.Pi*880*t)))
	}
	return render.SoundOf(rate, 1, pcm)
}

func main() {
	out := flag.String("o", "promo.mp4", "the video (.mp4, .mov, .webm), or images with a verb for the frame's number (frames/%04d.png)")
	codec := flag.String("codec", "", "h264, hevc, prores, prores4444 or vp9")
	renderer := flag.String("renderer", "auto", "auto, gpu or cpu")
	ffmpeg := flag.Bool("ffmpeg", false, "encode with ffmpeg")
	workers := flag.Int("workers", 0, "how many frames draw at once, 0 to choose")
	preview := flag.Bool("preview", false, "play the video in a window")
	flag.Parse()

	comp := promo(newPluck())
	if *preview {
		previewWindow(comp)
		return
	}
	o := render.Options{
		Renderer: map[string]render.Renderer{"auto": render.Auto, "gpu": render.GPU, "cpu": render.CPU}[*renderer],
		Codec: map[string]render.Codec{"h264": render.H264, "hevc": render.HEVC, "prores": render.ProRes,
			"prores4444": render.ProRes4444, "vp9": render.VP9}[*codec],
		Workers: *workers,
		Progress: func(p render.Progress) {
			if p.Done%fps == 0 || p.Done == p.Frames {
				fmt.Printf("\r%s: %d/%d frames, %.0f fps", p.Renderer, p.Done, p.Frames, float64(p.Done)/p.Elapsed.Seconds())
			}
		},
	}
	if *ffmpeg {
		o.Encoder = render.FFmpeg
	}
	start := time.Now()
	var err error
	if strings.Contains(*out, "%") {
		err = render.Images(context.Background(), comp, *out, o)
	} else {
		err = render.Video(context.Background(), comp, *out, o)
	}
	fmt.Println()
	if err != nil {
		log.Fatal(err)
	}
	abs, _ := filepath.Abs(*out)
	fmt.Printf("%s in %v\n", abs, time.Since(start).Round(time.Millisecond))
}

// previewWindow plays the composition in a window, with controls to pause
// it and seek.
func previewWindow(comp render.Composition) {
	player, err := render.NewPlayer(comp)
	if err != nil {
		log.Fatal(err)
	}
	player.SetLoop(true)
	mygo.App.WhenReady(func() {
		mygo.NewWindow(mygo.WindowOptions{
			Title: "Render preview", Width: 1000, Height: 640,
			Content: ui.View(func() { previewView(player) }),
		})
	})
	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
	os.Exit(0)
}

func previewView(p *ui.VideoPlayer) {
	seek := ui.NewSignal(0.0)
	ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Padding(16), s.Gap(12)).Children(func() {
		ui.Video(p).Style(s.Grow(1), s.Width(s.Fill))
		ui.Row().Style(s.Gap(12), s.Align(s.Center)).Children(func() {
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
			ui.Watch(func() float64 { return p.Position().Seconds() }, func(v, _ float64) { seek.Set(v) })
			ui.Watch(seek.Get, func(v, _ float64) {
				if math.Abs(v-p.Position().Seconds()) > 0.3 {
					p.Seek(time.Duration(v * float64(time.Second)))
				}
			})
			// The composition's length, known from the start.
			ui.Slider(seek, 0, ui.Untrack(func() float64 { return p.Duration().Seconds() })).Label("Position").Style(s.Grow(1))
			ui.Text(func() string { return fmt.Sprintf("frame %d", int(p.Position().Seconds()*fps)) }).
				Style(s.Width(90), s.TextColor(muted))
		})
	})
}
