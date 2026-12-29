package mobile

import (
	"math"
	"time"

	"github.com/egoist/mygo/internal/l10n"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// defaultSheetMaxWidth is Material's bottom sheet maximum width in DIPs,
// keeping sheets centered in wide tablet, desktop and browser windows while
// still spanning narrower phone screens edge to edge.
const defaultSheetMaxWidth = 640

// SheetOptions are how a Sheet rests.
type SheetOptions struct {
	// Detents are the heights it rests at, as fractions of the window's,
	// in any order: UISheetPresentationController's medium and large are
	// {0.5, 0.92}. It opens at the first, and at 0.5 when there is none.
	Detents []float32
	// DetentsFunc returns the detents in place of Detents, which the sheet
	// follows while it shows, as one fitting a list that grows: a change
	// moves it, in the same order, to the detent it rests at, or the last.
	DetentsFunc func() []float32
	// MaxWidth caps the panel's width in DIPs, centered in the window:
	// 640 by default (Material's bottom sheet maximum), or negative for
	// the window's full width.
	MaxWidth float32
	// NoGrabber hides the grabber at its top.
	NoGrabber bool
	// NoDismiss keeps it from going away by a drag, a tap outside or back.
	NoDismiss bool
	// Background is its color, the theme's Background when not set.
	Background style.Color
	// Label names it for assistive technology.
	Label string
}

// closing is how long a sheet or a drawer takes to go, before it leaves
// the window.
const closing = 400 * time.Millisecond

// Sheet shows a panel coming up from the bottom of the window while open
// is true, over what is under it, dimmed: a finger drags it among its
// detents, and down and away, which sets open to false, as do a tap
// outside it and back (Android's, and Escape). What it holds that scrolls
// scrolls first.
//
//	mobile.Sheet(app.filters, mobile.SheetOptions{Detents: []float32{0.5, 0.92}}, func() {
//		ui.Text("Filters")
//	})
func Sheet(open *ui.Signal[bool], o SheetOptions, content func()) {
	c := ui.Current()
	// detents are the heights it rests at now, and tall the tallest.
	detents := func() []float32 {
		ds := o.Detents
		if o.DetentsFunc != nil {
			ds = o.DetentsFunc()
		}
		if len(ds) == 0 {
			ds = []float32{0.5}
		}
		return ds
	}
	tall := func() float32 {
		t := float32(0)
		for _, d := range detents() {
			t = max(t, d)
		}
		return t
	}
	bg := o.Background
	if !bg.IsSet() {
		bg = style.Palette.Background
	}
	// A clear panel, as iOS's action sheet's, casts no shadow.
	var shadow style.Attr
	if bg != style.Transparent {
		shadow = style.Shadow(style.BoxShadow{Y: -2, Blur: 16, Color: style.RGBA(0, 0, 0, 0.18)})
	}
	maxW := o.MaxWidth
	if maxW == 0 || math.IsNaN(float64(maxW)) {
		maxW = defaultSheetMaxWidth
	}
	var widthCap style.Attr
	if maxW > 0 && !math.IsInf(float64(maxW), 1) {
		widthCap = style.MaxWidth(maxW)
	}
	// detent is the detent it rests at, closed for none; shown
	// says it is in the window, which it stays in as it goes down.
	const closed = -1
	detent := ui.NewSignal(closed)
	shown := ui.NewSignal(false)
	d := newDrag(c, style.Vertical)
	stop := func() {} // cancels the timer set, as the sheet goes
	ui.OnCleanup(func() { stop() })
	ui.Watch(open.Get, func(o, _ bool) {
		if o {
			stop()
			// Shown, it goes back up from where it is; otherwise it comes
			// up once laid out below the window (AfterFrame below).
			if shown.Peek() {
				detent.Set(0)
			}
			shown.Set(true)
		} else if shown.Peek() {
			detent.Set(closed)
			d.stop()
			stop()
			stop = c.After(closing, func() {
				if !open.Peek() {
					shown.Set(false)
				}
			})
		}
	})
	// rest is how far down the panel rests at detent i, in percent of its
	// height (tall of the window's).
	rest := func(i int) float32 {
		if i == closed {
			return 100
		}
		ds, t := detents(), tall()
		return (t - ds[min(i, len(ds)-1)]) / t * 100
	}
	dismiss := func() {
		if !o.NoDismiss {
			open.Set(false)
		}
	}
	safe := c.SafeArea()
	ui.Show(shown, func() {
		// Laid out below the window, it comes up from there: set before
		// then, it would show at its detent at once.
		ui.AfterFrame(func() {
			if open.Peek() && detent.Peek() == closed {
				detent.Set(0)
			}
		})
		ui.Overlay(func() {
			var panel ui.Element
			back := ui.Column().Style(style.Dynamic(func() style.Attr {
				frac := 1 - rest(detent.Get())/100
				if h := ui.Untrack(panel.Bounds).H; h > 0 {
					frac -= d.at.Get() / h
				}
				return style.Of(style.Position(style.Absolute), style.Left(0), style.Top(0), style.Right(0), style.Bottom(0),
					style.Justify(style.End), style.Align(style.Center),
					style.Background(scrim(frac)), ui.Animate(d.transition()))
			})).Modal().OverlayShortcut(0, ui.KeyEscape, dismiss).OnClick(dismiss)
			back.Children(func() {
				r := overlayRadius()
				panel = ui.Column().Style(style.Dynamic(func() style.Attr {
					return style.Of(style.Width(style.Fill), widthCap, style.Height(style.Percent(tall()*100)), style.NoShrink(true),
						style.Background(bg), style.Radius(r, r, 0, 0), shadow,
						style.Y(d.at.Get()), style.TranslatePercent(0, rest(detent.Get())), style.Scale(1), ui.Animate(d.transition()))
				})).Role(ui.RoleDialog).Label(o.Label).OnClick(func() {}) // clicks in it stay in it
				d.on(panel)
				d.bounds = func() (float32, float32) {
					h := panel.Bounds().H
					at := rest(detent.Peek()) / 100 * h
					lo, hi := -at, h-at
					if o.NoDismiss {
						n := len(detents())
						hi = (rest(n-1)/100)*h - at
						for i := range n {
							hi = max(hi, rest(i)/100*h-at)
						}
					}
					return lo, hi
				}
				d.release = func(pos, velocity float32) {
					h := panel.Bounds().H
					if h <= 0 {
						return
					}
					to := rest(detent.Peek())/100*h + pos + throw(velocity)
					n := len(detents())
					var points []float32
					for i := range n {
						points = append(points, rest(i)/100*h)
					}
					if !o.NoDismiss {
						points = append(points, h)
					}
					if i := nearest(to, points); i < n {
						detent.Set(i)
					} else {
						detent.Set(closed)
						open.Set(false)
					}
				}
				panel.Children(func() {
					// Its color goes on a window down from its middle, past
					// its round corners: pulled up past its last detent,
					// as far as band lets it, it leaves no gap at the
					// window's bottom.
					ui.Box().Style(style.Position(style.Absolute), style.Left(0), style.Right(0), style.Top(style.Percent(50)),
						style.Background(bg), style.Dynamic(func() style.Attr { return style.Height(style.Percent(50 + 100/tall())) }))
					if !o.NoGrabber {
						ui.Box().Style(style.Width(36), style.Height(5), style.Radius(2.5), style.Background(style.Palette.TextMuted.Alpha(0.35)),
							style.AlignSelf(style.Center), style.NoShrink(true), style.Top(8))
						ui.Box().Style(style.Height(12), style.NoShrink(true))
					}
					// Clear of the home indicator, which it reaches down under.
					ui.Column().Style(style.Dynamic(func() style.Attr {
						return style.Of(style.Grow(1), style.Padding(0, 0, safe.Get().Bottom, 0))
					})).Children(content)
				})
			})
		})
	})
}

// Action is a choice of an ActionSheet.
type Action struct {
	Label string
	// Destructive shows that it destroys something, in the theme's Danger.
	Destructive bool
	// Disabled grays it, and it does nothing.
	Disabled bool
	// OnTap runs as it is chosen; the sheet then closes.
	OnTap func()
}

// ActionSheetOptions are what an ActionSheet says.
type ActionSheetOptions struct {
	Title, Message string
	// Cancel is what its button of going back says, localized "Cancel" by default.
	Cancel string
}

// ActionSheet shows a list of choices coming up from the bottom of the
// window while open is true: iOS's action sheet on Cupertino, a bottom
// sheet's list on Material, which scrolls where there are more than it has
// the room for. Choosing one, or going back, sets open to false.
func ActionSheet(open *ui.Signal[bool], o ActionSheetOptions, actions ...Action) {
	c := ui.Current()
	cancelLabel := func() string {
		if o.Cancel != "" {
			return o.Cancel
		}
		return l10n.In(c.Locale()).Cancel()
	}
	if Current() == Cupertino {
		Sheet(open, SheetOptions{Detents: []float32{0.6}, NoGrabber: true, Background: style.Transparent, Label: o.Title}, func() {
			// Around its groups the sheet is clear: a tap there is outside it.
			ui.Column().Style(style.Padding(0, 8, 8, 8), style.Gap(8), style.Grow(1), style.Justify(style.End)).
				Role(ui.RoleNone).OnClick(func() { open.Set(false) }).Children(func() {
				ui.Column().Style(style.Background(style.Palette.Surface), style.Radius(14), style.Overflow(style.Clip)).
					Role(ui.RoleNone).OnClick(func() {}).Children(func() {
					if o.Title != "" || o.Message != "" {
						ui.Column().Style(style.Padding(14, 16), style.Align(style.Center), style.Gap(2), style.NoShrink(true)).Children(func() {
							if o.Title != "" {
								ui.Text(o.Title).Style(style.FontSize(13), style.FontWeight(style.Bold), style.TextColor(style.Palette.TextMuted))
							}
							if o.Message != "" {
								ui.Text(o.Message).Style(style.FontSize(13), style.TextColor(style.Palette.TextMuted), style.TextAlign(style.Center))
							}
						})
						ui.Divider()
					}
					ui.ScrollView().Children(func() {
						for i, a := range actions {
							if i > 0 {
								ui.Divider()
							}
							actionRow(a, open, 57, true)
						}
					})
				})
				cancel := ui.Row().BaseStyle(style.Direction(style.Horizontal), style.Height(57), style.NoShrink(true), style.Align(style.Center), style.Justify(style.Center),
					style.Background(style.Palette.Surface), style.Radius(14), pressStyle()).Role(ui.RoleButton).Label(cancelLabel).
					Focusable().OnClick(func() { open.Set(false) })
				cancel.Children(func() {
					ui.Text(cancelLabel).Style(style.FontWeight(style.Bold), style.TextColor(style.Palette.Accent), style.FontSize(20))
				})
			})
		})
		return
	}
	Sheet(open, SheetOptions{Detents: []float32{0.5}, Label: o.Title}, func() {
		ui.Column().Style(style.Grow(1)).Children(func() {
			if o.Title != "" || o.Message != "" {
				ui.Column().Style(style.Padding(12, 24), style.Gap(4), style.NoShrink(true)).Children(func() {
					if o.Title != "" {
						ui.Text(o.Title).Style(style.TextColor(style.Palette.TextMuted))
					}
					if o.Message != "" {
						ui.Text(o.Message).Style(style.FontSize(14), style.TextColor(style.Palette.TextMuted))
					}
				})
			}
			ui.ScrollView().Style(style.Grow(1)).Children(func() {
				for _, a := range actions {
					actionRow(a, open, 52, false)
				}
			})
		})
	})
}

func actionRow(a Action, open *ui.Signal[bool], height float32, centered bool) {
	color := style.Palette.Accent
	size := float32(20)
	justify := style.Center
	if !centered {
		color, size, justify = style.Palette.Text, 16, style.Start
	}
	if a.Destructive {
		color = style.Palette.Danger
	}
	row := ui.Row().BaseStyle(style.Direction(style.Horizontal), style.Height(height), style.Align(style.Center), style.Justify(justify),
		style.Padding(0, 24), pressStyle(), style.Disabled(style.Opacity(0.4))).
		Role(ui.RoleButton).Label(a.Label).Disabled(a.Disabled).Focusable().FocusRingOffset(insideRing).OnClick(func() {
		open.Set(false)
		if a.OnTap != nil {
			a.OnTap()
		}
	})
	row.Children(func() { ui.Text(a.Label).Style(style.TextColor(color), style.FontSize(size)) })
	press(row)
}
