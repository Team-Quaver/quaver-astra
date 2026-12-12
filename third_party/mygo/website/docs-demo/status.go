package main

import (
	"fmt"
	"image"
	"image/color"
	"io"
	"math"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// Icons of the status demos.
var (
	statusInbox  = icon(`<path d="M22 12h-6l-2 3h-4l-2-3H2"/><path d="M5.5 5.1 2 12v6a2 2 0 0 0 2 2h16a2 2 0 0 0 2-2v-6l-3.5-6.9A2 2 0 0 0 16.8 4H7.2a2 2 0 0 0-1.7 1.1z"/>`)
	statusSend   = icon(`<path d="m22 2-7 20-4-9-9-4z"/><path d="M22 2 11 13"/>`)
	statusDraft  = icon(`<path d="M12 20h9"/><path d="M16.5 3.5a2.1 2.1 0 0 1 3 3L7 19l-4 1 1-4z"/>`)
	statusLoader = icon(`<path d="M21 12a9 9 0 1 1-6.2-8.6"/>`)
	statusHeart  = icon(`<path d="M19 14c1.5-1.5 3-3.2 3-5.5A5.5 5.5 0 0 0 16.5 3c-1.8 0-3 .5-4.5 2-1.5-1.5-2.7-2-4.5-2A5.5 5.5 0 0 0 2 8.5c0 2.3 1.5 4 3 5.5l7 7z"/>`)
)

// statusArt is an illustration in its own colors, with currentColor for
// its ground.
var statusArt = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 120 80">
<defs><linearGradient id="sky" x1="0" y1="0" x2="0" y2="1"><stop offset="0" stop-color="#38BDF8"/><stop offset="1" stop-color="#E0F2FE"/></linearGradient>
<clipPath id="card"><rect width="120" height="80" rx="10"/></clipPath></defs>
<g clip-path="url(#card)">
<rect width="120" height="80" fill="url(#sky)"/>
<circle cx="88" cy="24" r="10" fill="#FACC15"/>
<path d="M0 62 30 30l22 22 14-12 26 22H0z" fill="#16A34A"/>
<path d="M30 30l8 8-8 4-8-4z" fill="#F0FDF4"/>
<rect y="62" width="120" height="18" fill="currentColor" opacity=".25"/>
</g>
</svg>`))

// statusMix mixes a and b, t of the way to b.
func statusMix(a, b color.RGBA, t float64) color.RGBA {
	t = max(0, min(1, t))
	m := func(x, y uint8) uint8 { return uint8(float64(x) + (float64(y)-float64(x))*t + 0.5) }
	return color.RGBA{m(a.R, b.R), m(a.G, b.G), m(a.B, b.B), 255}
}

// statusPhoto draws a sunset over hills, a photo of 320×180 pixels.
func statusPhoto() *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, 320, 180))
	statusSunset(img, 112)
	return img
}

// statusClip is a video decoder of the sunset's sun sinking behind the
// hills and rising again, drawn into one picture frame after frame: two
// seconds of 24 frames a second.
type statusClip struct {
	pic  *image.RGBA
	next int
}

func (d *statusClip) Next() (ui.VideoFrame, error) {
	const frames = 48
	if d.next == frames {
		return ui.VideoFrame{}, io.EOF
	}
	if d.pic == nil {
		d.pic = image.NewRGBA(image.Rect(0, 0, 320, 180))
	}
	statusSunset(d.pic, 112+24*math.Sin(2*math.Pi*float64(d.next)/frames))
	d.next++
	return ui.VideoFrame{Image: d.pic, Duration: time.Second / 24}, nil
}

func (d *statusClip) Rewind() error { d.next = 0; return nil }

// statusSunset draws a sunset over hills into img, of 320×180 pixels, its
// sun's center sunY pixels from the top.
func statusSunset(img *image.RGBA, sunY float64) {
	const w, h = 320, 180
	top, mid, low := color.RGBA{30, 41, 99, 255}, color.RGBA{219, 39, 119, 255}, color.RGBA{251, 146, 60, 255}
	sun := color.RGBA{254, 240, 138, 255}
	far, near := color.RGBA{88, 28, 135, 255}, color.RGBA{30, 27, 75, 255}
	for y := range h {
		for x := range w {
			fy := float64(y) / 120
			c := statusMix(top, mid, fy*1.6)
			if fy > 0.6 {
				c = statusMix(mid, low, (fy-0.6)/0.4)
			}
			// The sun, with a soft edge.
			d := math.Hypot(float64(x)-210, float64(y)-sunY) - 30
			c = statusMix(c, sun, 0.5-d)
			if glow := 1 - math.Hypot(float64(x)-210, float64(y)-sunY)/110; glow > 0 {
				c = statusMix(c, sun, glow*glow*0.35)
			}
			// Two hills, the far one first.
			fx := float64(x)
			if hy := 128 + 14*math.Sin(fx/38) + 6*math.Sin(fx/13); float64(y) > hy {
				c = statusMix(c, far, float64(y)-hy)
			}
			if hy := 148 + 12*math.Sin(fx/52+2) + 4*math.Sin(fx/17); float64(y) > hy {
				c = statusMix(c, near, float64(y)-hy)
			}
			img.SetRGBA(x, y, c)
		}
	}
}

// statusPortrait draws a person's silhouette on a gradient, 96 pixels
// square.
func statusPortrait() *image.RGBA {
	const n = 96
	img := image.NewRGBA(image.Rect(0, 0, n, n))
	a, b := color.RGBA{45, 212, 191, 255}, color.RGBA{59, 130, 246, 255}
	skin := color.RGBA{255, 237, 213, 255}
	for y := range n {
		for x := range n {
			fx, fy := float64(x)+0.5, float64(y)+0.5
			c := statusMix(a, b, (fx+fy)/(2*n))
			head := 20 - math.Hypot(fx-48, fy-38)
			body := 34 - math.Hypot((fx-48)*0.8, fy-100)
			c = statusMix(c, skin, max(head, body)+0.5)
			img.SetRGBA(x, y, c)
		}
	}
	return img
}

// statusLogo draws a logo, a ring on a diagonal gradient, 128 pixels
// square.
func statusLogo() *image.RGBA {
	const n = 128
	img := image.NewRGBA(image.Rect(0, 0, n, n))
	a, b := color.RGBA{99, 102, 241, 255}, color.RGBA{236, 72, 153, 255}
	white := color.RGBA{255, 255, 255, 255}
	for y := range n {
		for x := range n {
			fx, fy := float64(x)+0.5, float64(y)+0.5
			c := statusMix(a, b, (fx+fy)/(2*n))
			ring := 9 - math.Abs(math.Hypot(fx-64, fy-64)-34)
			c = statusMix(c, white, ring+0.5)
			img.SetRGBA(x, y, c)
		}
	}
	return img
}

var (
	statusPhotoBitmap    = ui.NewBitmap(statusPhoto())
	statusPortraitBitmap = ui.NewBitmap(statusPortrait())
	statusLogoBitmap     = ui.NewBitmap(statusLogo())
)

var (
	progressBox = s.Of(s.Width(320), s.Gap(8))
	meterBox    = s.Of(s.Width(320), s.Gap(6))
	meterHead   = s.Of(s.Direction(s.Horizontal), s.Padding(4, 0, 0, 0))
	mailboxes   = s.Of(s.Width(200), s.Height(130), s.Radius(8), s.Background(s.Palette.Surface))
	newBadge    = s.Of(s.Background(s.Palette.Accent), s.TextColor(s.Palette.AccentText))
	actions     = s.Of(s.Gap(8), s.Align(s.Start))
	logo        = s.Of(s.Width(64), s.Height(64), s.Radius(12))
	photoBox    = s.Of(s.Width(200), s.Height(130), s.Radius(8), s.Background(s.Palette.Surface))
	art         = s.Width(120)
	big         = s.FontSize(24)
)

func init() {
	demo("progress", func() {
		done, total := ui.NewSignal(2), 5
		ui.Column().Style(progressBox).Children(func() {
			ui.Text(func() string { return fmt.Sprintf("Uploaded %d of %d files", done.Get(), total) }).Style(s.FontSize(12))
			ui.ProgressBar(func() float64 { return float64(done.Get()) / float64(total) }).Label("Uploading")
			ui.Box().Style(s.Padding(4, 0)).Children(func() {
				ui.Text("Connecting to the server…").Style(s.FontSize(12))
			})
			ui.ProgressBar(-1.0).Label("Connecting")
		})
		ui.Row().Style(row).Children(func() {
			ui.Button("Upload a file").Disabled(func() bool { return done.Get() == total }).OnClick(func() { done.Update(inc) })
			ui.Button("Reset").Disabled(func() bool { return done.Get() == 0 }).OnClick(func() { done.Set(0) })
		})
	})

	demo("spinner", func() {
		loading := ui.NewSignal(true)
		ui.Row().Style(row, s.Height(24)).Children(func() {
			ui.Show(loading, func() {
				ui.Spinner().Label("Loading")
				ui.Text("Loading messages…")
			}, func() {
				ui.Text("12 messages")
			})
		})
		ui.Button(func() string {
			if loading.Get() {
				return "Stop"
			}
			return "Reload"
		}).OnClick(func() { loading.Set(!loading.Peek()) })
	})

	demo("meter", func() {
		const size = 500
		used, battery := ui.NewSignal(430.0), ui.NewSignal(64.0)
		ui.Column().Style(meterBox).Children(func() {
			ui.Row().Style(meterHead).Children(func() {
				ui.Text("Disk").Style(s.FontSize(12))
				ui.Spacer()
				ui.Text(func() string { return fmt.Sprintf("%.0f of %d GB", used.Get(), size) }).Style(small)
			})
			ui.Meter(used, 0, size, &ui.MeterLevels{Warning: 0.8 * size, Critical: 0.95 * size}).Label("Disk")
			ui.Slider(used, 0, size).Label("Disk used")
			ui.Row().Style(meterHead).Children(func() {
				ui.Text("Battery").Style(s.FontSize(12))
				ui.Spacer()
				ui.Text(func() string { return fmt.Sprintf("%.0f%%", battery.Get()) }).Style(small)
			})
			ui.Meter(battery, 0, 100, &ui.MeterLevels{Warning: 20, Critical: 10}).Label("Battery")
			ui.Slider(battery, 0, 100).Label("Battery charge")
		})
	})

	demo("badge", func() {
		mailbox, unread := ui.NewSignal("drafts"), ui.NewSignal(3)
		// Opening the inbox reads its messages.
		ui.Watch(mailbox.Get, func(m, _ string) {
			if m == "inbox" {
				unread.Set(0)
			}
		})
		ui.Row().Style(row, s.Gap(24)).Children(func() {
			ui.Sidebar(mailbox, func() {
				ui.SidebarSection("Mailboxes", nil, func() {
					ui.SidebarItem("inbox", statusInbox, "Inbox").Children(func() {
						ui.Show(func() bool { return unread.Get() > 0 }, func() {
							ui.Badge(func() string { return fmt.Sprint(unread.Get()) })
						})
					})
					ui.SidebarItem("drafts", statusDraft, "Drafts").Children(func() {
						ui.Badge("New").Style(newBadge)
					})
					ui.SidebarItem("sent", statusSend, "Sent")
				})
			}).Label("Mailboxes").Style(mailboxes)
			ui.Column().Style(actions).Children(func() {
				ui.Button("Receive a message").OnClick(func() { unread.Update(inc) })
				status(func() string {
					if n := unread.Get(); n > 0 {
						return fmt.Sprintf("%d unread: open the inbox to read them", n)
					}
					return "No unread messages"
				})
			})
		})
	})

	fits := []ui.Fit{ui.Contain, ui.Cover, ui.FillBox, ui.ScaleDown, ui.NaturalSize}
	demo("image", func() {
		fit, gray := ui.NewSignal(0), ui.NewSignal(false)
		ui.Row().Style(row, s.Gap(20)).Children(func() {
			ui.Image(statusLogoBitmap).Fit(ui.Contain).Style(logo)
			ui.Dynamic(func() {
				ui.Image(statusPhotoBitmap).Fit(fits[fit.Get()]).Grayscale(gray).Style(photoBox)
			})
			ui.Image(statusArt).Style(art)
		})
		ui.Row().Style(row, s.Gap(12)).Children(func() {
			ui.Segmented(fit, "Contain", "Cover", "Fill box", "Scale down", "Natural size").Label("Fit")
			ui.Checkbox(gray, "Grayscale")
		})
	})

	demo("video", func() {
		clip, err := ui.NewVideoPlayer(&statusClip{})
		if err != nil {
			panic(err)
		}
		clip.SetLoop(true)
		ui.Video(clip).Fit(ui.Cover).Style(s.Width(240), s.Height(135), s.Radius(12))
		ui.Button(func() string {
			if clip.IsPlaying() {
				return "Pause"
			}
			return "Play"
		}).Style(s.Width(96)).OnClick(func() {
			if clip.Playing() {
				clip.Pause()
			} else {
				clip.Play()
			}
		})
	})

	demo("icon", func() {
		ui.Row().Style(row, s.Gap(6)).Children(func() {
			ui.Icon(iconSave)
			ui.Text("Save")
		})
		ui.Row().Style(row, s.Gap(16)).Children(func() {
			ui.Icon(iconSave).Style(big, s.TextColor(s.Palette.Danger))
			ui.Icon(iconStar).Style(big, s.TextColor(s.Palette.Warning))
			ui.Icon(statusHeart).Style(big, s.TextColor(s.Palette.Accent))
			ui.Icon(iconBell).Style(big, s.TextColor(s.Palette.Success))
		})
		ui.Row().Style(row, s.Gap(8)).Children(func() {
			ui.PrimaryButton("").Label("Save").Children(func() {
				ui.Icon(iconSave)
				ui.Text("Save").Style(noWrap)
			})
			ui.Button("").Label("Syncing").Children(func() {
				spin := ui.Loop(time.Second, ui.Linear)
				ui.Icon(statusLoader).Style(s.Dynamic(func() s.Attr { return s.Of(s.Scale(1), s.Rotate(spin.Get()*360)) }))
				ui.Text("Syncing").Style(noWrap)
			})
		})
	})

	people := []string{"Grace Hopper", "Alan Turing", "Margaret Hamilton", "Linus"}
	demo("avatar", func() {
		name := ui.NewSignal("Ada Lovelace")
		ui.Row().Style(row).Children(func() {
			ui.Avatar("Katherine Johnson", statusPortraitBitmap)
			for _, p := range people {
				ui.Avatar(p, nil)
			}
		})
		ui.Row().Style(row).Children(func() {
			// The avatar's initials and color follow the name.
			ui.Dynamic(func() { ui.Avatar(name.Get(), nil) })
			ui.TextInput(name).Placeholder("A name").Label("Name").Style(s.Width(200))
		})
	})
}
