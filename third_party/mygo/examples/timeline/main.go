// Timeline shows what a timeline is for: several tweens on one playhead,
// arranged and controlled together.
//
//	go run ./examples/timeline
//
// The card slides in from the left as it grows to its size, its title
// follows it, the rows come one after another, and the card bounces a
// little as it lands. One playhead (ui.Timeline) drives all of it, so
// Play, Pause, Reverse, Restart and the scrubber move the whole intro
// together. The playhead moves with the window's frames only while it
// plays.
package main

import (
	"fmt"
	"log"
	"time"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

const windowW, windowH = 520, 480

// app is the window's state: what the intro's controls set.
type app struct {
	paused  *ui.Signal[bool]
	reverse *ui.Signal[bool]
	// runs counts the plays Restart started.
	runs int
}

func newApp() *app { return &app{paused: ui.NewSignal(false), reverse: ui.NewSignal(false)} }

func main() {
	s := newApp()
	mygo.App.WhenReady(func() {
		mygo.NewWindow(mygo.WindowOptions{
			Title:   "Timeline",
			Width:   windowW,
			Height:  windowH,
			Content: ui.View(s.view),
		})
	})
	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}

var (
	page      = s.Of(s.Width(s.Fill), s.Height(s.Fill), s.Align(s.Center), s.Justify(s.Center), s.Gap(18), s.Padding(24))
	cardStyle = s.Of(s.Width(300), s.Padding(22), s.Gap(10), s.Radius(16), s.Background(s.Palette.Surface))
	titleText = s.Of(s.FontSize(20), s.FontWeight(s.Bold), s.TextColor(s.Palette.Text))
	rowStyle  = s.Of(s.Direction(s.Horizontal), s.Gap(8), s.TextColor(s.Palette.TextMuted))
	controls  = s.Of(s.Direction(s.Horizontal), s.Gap(8))
	scrubRow  = s.Of(s.Direction(s.Horizontal), s.Gap(10), s.Align(s.Center), s.Width(300))
	timeText  = s.Of(s.FontSize(12), s.TextColor(s.Palette.TextMuted), s.Width(96))
)

// view arranges the intro on one timeline, and its controls.
func (a *app) view() {
	tl := ui.NewTimeline(ui.TimelineOptions{})
	ms := 450 * time.Millisecond
	slide := tl.Tween(ui.Tween{From: -420, To: 0, Duration: ms, Ease: ui.EaseOut})
	grow := tl.Tween(ui.Tween{From: 0.9, To: 1, Duration: ms, Ease: ui.EaseOut}, ui.WithPrevious(0))
	fade := tl.Tween(ui.Tween{From: 0, To: 1, Duration: 300 * time.Millisecond}, ui.AtTime(150*time.Millisecond))
	tl.Label("rows", ui.AtTime(ms)) // where the card lands
	names := [3]string{"Plan", "Build", "Ship"}
	var rows [3]*ui.Memo[float32]
	for i := range rows {
		rows[i] = tl.Tween(ui.Tween{From: 0, To: 1, Duration: 240 * time.Millisecond},
			ui.AtLabel("rows", time.Duration(i)*90*time.Millisecond))
	}
	bounce := tl.Tween(ui.Tween{From: 10, To: 0, Duration: 360 * time.Millisecond, Ease: ui.Bounce(ui.EaseOut)}, ui.AtTime(ms))
	// play goes on in the direction the controls say, unless paused.
	play := func() {
		switch {
		case a.paused.Peek():
			tl.Pause()
		case a.reverse.Peek():
			tl.Reverse()
		case tl.Time() < tl.Duration():
			tl.Play()
		}
	}

	// Each moving element's style reads the playhead: as it plays, these
	// bindings alone run, and the frames only paint.
	ui.Column().Style(page).Children(func() {
		ui.Column().Style(s.Dynamic(func() s.Attr {
			return s.Of(cardStyle, s.X(slide.Get()+bounce.Get()), s.Scale(grow.Get()))
		})).Children(func() {
			ui.Text("A timeline").Style(s.Dynamic(func() s.Attr {
				f := fade.Get()
				return s.Of(titleText, s.Opacity(f), s.Y((1-f)*12))
			}))
			for i, name := range names {
				ui.Row().Style(s.Dynamic(func() s.Attr {
					r := rows[i].Get()
					return s.Of(rowStyle, s.Opacity(r), s.Y((1-r)*14))
				})).Children(func() { ui.Text(name) })
			}
		})
		ui.Row().Style(controls).Children(func() {
			ui.PrimaryButton("Restart").OnClick(func() {
				a.runs++
				if a.reverse.Peek() {
					tl.Seek(tl.Duration())
				} else {
					tl.Seek(0)
				}
				play()
			})
			ui.Button("Pause").Disabled(a.paused).OnClick(func() { a.paused.Set(true); play() })
			ui.Button("Play").Disabled(func() bool { return !a.paused.Get() }).OnClick(func() { a.paused.Set(false); play() })
			ui.Button("Reverse").OnClick(func() { a.reverse.Set(!a.reverse.Peek()); play() })
		})
		ui.Row().Style(scrubRow).Children(func() {
			// The scrubber shows the playhead, and moving it puts the
			// playhead there, held while the pointer holds the scrubber,
			// from where the intro goes on once it lets go.
			scrub := ui.NewSignal(0.0)
			held := false
			ui.Watch(func() float64 { return float64(tl.Progress()) }, func(v, _ float64) { scrub.Set(v) })
			ui.Watch(scrub.Get, func(v, _ float64) {
				// The playhead moving the scrubber comes back here
				// within rounding: only a move of the user's seeks.
				if at := time.Duration(v * float64(tl.Duration())); (at - tl.Time()).Abs() > time.Millisecond {
					tl.Seek(at)
					if held {
						tl.Pause()
					} else {
						play()
					}
				}
			})
			ui.Slider(scrub, 0, 1).Label("Playhead").Style(s.Grow(1)).OnPress(func(down bool) {
				held = down
				if down {
					tl.Pause()
				} else {
					play()
				}
			})
			ui.Text(func() string {
				return fmt.Sprintf("%d / %d ms", tl.Time().Milliseconds(), tl.Duration().Milliseconds())
			}).Style(timeText)
		})
	})
}
