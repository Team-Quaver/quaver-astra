package mobile

import (
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// TopBarOptions are what a TopBar shows.
type TopBarOptions struct {
	Title string
	// Leading and Trailing make what goes at its ends, as buttons.
	Leading, Trailing func()
	// Large shows the title large, under the bar, as UINavigationBar's
	// large titles.
	Large bool
	// Background is its color, the theme's Background when not set.
	Background style.Color
}

// TopBar shows a bar across the top of a screen, drawn by the app rather
// than the system: its title centered on Cupertino and from the start on
// Material, for screens of one window that route within it (ui.Router).
func TopBar(o TopBarOptions) ui.Element {
	cupertino := Current() == Cupertino
	bg := o.Background
	if !bg.IsSet() {
		bg = style.Palette.Background
	}
	height, size := float32(44), float32(17)
	if !cupertino {
		height, size = 56, 22
	}
	bar := ui.Column().BaseStyle(style.Width(style.Fill), style.Background(bg), style.NoShrink(true)).Role(ui.RoleGroup)
	bar.Children(func() {
		ui.Row().Style(style.Direction(style.Horizontal), style.Height(height), style.Align(style.Center), style.Padding(0, 4), style.Gap(4)).Children(func() {
			ui.Row().Style(style.Direction(style.Horizontal), style.Align(style.Center), style.MinWidth(48)).Children(func() {
				if o.Leading != nil {
					o.Leading()
				}
			})
			title := style.Of(style.Direction(style.Horizontal), style.Grow(1), style.Align(style.Center))
			if cupertino {
				title = style.Of(title, style.Justify(style.Center))
			}
			ui.Row().Style(title).Children(func() {
				if !o.Large {
					ui.Text(o.Title).Style(style.FontSize(size), style.FontWeight(style.Semibold), style.MaxLines(1))
				}
			})
			ui.Row().Style(style.Direction(style.Horizontal), style.Align(style.Center), style.Justify(style.End), style.MinWidth(48)).Children(func() {
				if o.Trailing != nil {
					o.Trailing()
				}
			})
		})
		if o.Large {
			ui.Text(o.Title).Style(style.FontSize(34), style.FontWeight(style.Bold), style.Padding(0, 16, 8, 16))
		}
	})
	return bar
}

// BarButton is a destination of a BottomBar.
type BarButton struct {
	Label string
	// Icon draws it, in color, in r: lines and shapes (ui.Painter).
	Icon func(p *ui.Painter, r ui.Rect, color style.Color)
	// Badge shows a count or a word on it.
	Badge string
}

// BottomBar shows a bar of destinations across the bottom of a screen,
// choosing selected: UITabBar's on Cupertino, Material's navigation bar on
// Material, drawn by the app rather than the system, its background
// reaching down under the home indicator (Context.SafeArea). It hides
// while the keyboard shows.
func BottomBar(selected *ui.Signal[int], buttons ...BarButton) ui.Element {
	cupertino := Current() == Cupertino
	height, size := float32(49), float32(10)
	if !cupertino {
		height, size = 80, 12
	}
	safe := ui.Current().SafeArea()
	bar := ui.Row().BaseStyle(style.Direction(style.Horizontal), style.Width(style.Fill), style.Background(style.Palette.Surface), style.NoShrink(true)).Role(ui.RoleTabList).
		FocusGroup(ui.Horizontal)
	// The keyboard covers it, as it does the system's.
	bar.Hidden(func() bool { return safe.Get().Bottom > keyboardAtLeast })
	bar.Children(func() {
		// Down to the screen's edge, under the home indicator or the
		// system's bar: the window's root keeps the bar above it.
		ui.Box().Style(style.Dynamic(func() style.Attr {
			return style.Of(style.Position(style.Absolute), style.Left(0), style.Right(0), style.Top(style.Percent(100)),
				style.Height(safe.Get().Bottom), style.Background(style.Palette.Surface))
		}))
		for i, b := range buttons {
			on := func() bool { return selected.Get() == i }
			color := func() style.Color {
				if on() {
					return style.Palette.Accent
				}
				return style.Palette.TextMuted
			}
			item := ui.Column().Style(style.Grow(1), style.Height(height), style.Align(style.Center), style.Justify(style.Center), style.Gap(2)).
				Role(ui.RoleTab).Label(b.Label).Checked(on).Focusable().FocusRingOffset(insideRing).OnClick(func() { selected.Set(i) })
			item.Children(func() {
				icon := ui.Box().Style(style.Dynamic(func() style.Attr {
					if !cupertino && on() {
						return style.Of(style.Width(56), style.Height(32), style.Radius(16), style.Background(style.Palette.Accent.Alpha(0.18)))
					}
					return style.Of(style.Width(28), style.Height(24))
				}))
				if b.Icon != nil {
					icon.Draw(func(p *ui.Painter, r ui.Rect) {
						s := float32(24)
						col := ui.Untrack(color)
						b.Icon(p, ui.Rect{X: r.X + (r.W-s)/2, Y: r.Y + (r.H-s)/2, W: s, H: s}, col)
					})
					ui.Effect(func() {
						on()
						icon.Repaint()
					})
				}
				if b.Badge != "" {
					icon.Children(func() {
						ui.Text(b.Badge).Style(style.Position(style.Absolute), style.Top(-2), style.Right(-6), style.FontSize(10), style.Padding(0, 4),
							style.Radius(8), style.Background(style.Palette.Danger), style.TextColor(style.RGB(255, 255, 255)))
					})
				}
				ui.Text(b.Label).Style(style.Dynamic(func() style.Attr { return style.Of(style.FontSize(size), style.TextColor(color()), style.NoWrap(true)) }))
			})
		}
	})
	return bar
}

// keyboardAtLeast tells a keyboard from the system's bars in the window's
// inset at the bottom, in DIPs.
const keyboardAtLeast = 120

// DrawerOptions are how a Drawer shows.
type DrawerOptions struct {
	// Width is how wide it is, 300 by default.
	Width float32
	// End puts it at the end of the window, rather than the start: the
	// right, or the left right to left.
	End bool
}

// Drawer shows a panel sliding in from the side of the window while open
// is true, over what is under it, dimmed, as Material's navigation drawer:
// a finger drags it away, and a tap outside and back close it, which set
// open to false.
func Drawer(open *ui.Signal[bool], o DrawerOptions, content func()) {
	c := ui.Current()
	width := o.Width
	if width <= 0 {
		width = 300
	}
	in := ui.NewSignal(false)
	shown := ui.NewSignal(false)
	d := newDrag(c, style.Horizontal)
	stop := func() {} // cancels the timer set, as the drawer goes
	ui.OnCleanup(func() { stop() })
	ui.Watch(open.Get, func(o, _ bool) {
		if o {
			stop()
			// Shown, it slides back from where it is; otherwise in from
			// off the window once laid out there (AfterFrame below).
			if shown.Peek() {
				in.Set(true)
			}
			shown.Set(true)
		} else if shown.Peek() {
			in.Set(false)
			d.stop()
			stop()
			stop = c.After(closing, func() {
				if !open.Peek() {
					shown.Set(false)
				}
			})
		}
	})
	ui.Show(shown, func() {
		// Laid out off the window, it slides in from there: set before
		// then, it would show open at once.
		ui.AfterFrame(func() {
			if open.Peek() && !in.Peek() {
				in.Set(true)
			}
		})
		// Made anew as the direction turns, as a PageView's pages.
		ui.Dynamic(func() {
			// The side it slides in from, physical: the start is the right
			// right to left.
			right := o.End != (c.Direction() == ui.RightToLeft)
			sign := float32(-1)
			if right {
				sign = 1
			}
			ui.Overlay(func() {
				back := ui.Box().Style(style.Dynamic(func() style.Attr {
					frac := float32(0)
					if in.Get() {
						frac = 1 - abs(d.at.Get())/width
					}
					return style.Of(style.Position(style.Absolute), style.Left(0), style.Top(0), style.Right(0), style.Bottom(0),
						style.Background(scrim(frac)), ui.Animate(d.transition()))
				})).Modal().OverlayShortcut(0, ui.KeyEscape, func() { open.Set(false) }).OnClick(func() { open.Set(false) })
				back.Children(func() {
					st := style.Of(style.Position(style.Absolute), style.Top(0), style.Bottom(0), style.Width(width), style.Background(style.Palette.Background),
						style.Shadow(style.BoxShadow{Blur: 16, Color: style.RGBA(0, 0, 0, 0.2)}))
					if right {
						st = style.Of(st, style.Right(0))
					} else {
						st = style.Of(st, style.Left(0))
					}
					safe := c.SafeArea()
					panel := ui.Column().Style(style.Dynamic(func() style.Attr {
						s := st
						area := safe.Get()
						s = style.Of(s, style.Padding(area.Top, 0, area.Bottom, 0))
						x := d.at.Get()
						if !in.Get() {
							x = sign * width
						}
						s = style.Of(s, style.X(x), style.Scale(1), ui.Animate(d.transition()))
						return s
					})).Role(ui.RoleDialog).OnClick(func() {})
					d.on(panel)
					d.bounds = func() (float32, float32) {
						if right {
							return 0, width
						}
						return -width, 0
					}
					d.release = func(pos, velocity float32) {
						if abs(pos+throw(velocity)) > width/2 {
							open.Set(false)
						}
					}
					panel.Children(func() {
						// Its color goes on a window out from its middle: pulled
						// on past open, as far as band lets it, it leaves no gap
						// at the window's edge.
						ui.Box().Style(style.Dynamic(func() style.Attr {
							st := style.Of(style.Position(style.Absolute), style.Top(0), style.Bottom(0), style.Width(width/2+c.Size().Get().Width),
								style.Background(style.Palette.Background))
							if right {
								return style.Of(st, style.Left(style.Percent(50)))
							}
							return style.Of(st, style.Right(style.Percent(50)))
						}))
						content()
					})
				})
			})
		})
	})
}

// FloatingButton shows Material's floating action button, or a round
// button on Cupertino: place it with Position Absolute.
func FloatingButton(label string, icon func(p *ui.Painter, r ui.Rect, color style.Color)) ui.Element {
	radius := float32(16)
	if Current() == Cupertino {
		radius = 28
	}
	el := ui.Box().BaseStyle(style.Width(56), style.Height(56), style.Radius(radius), style.Background(style.Palette.Accent),
		style.Shadow(style.BoxShadow{Y: 3, Blur: 8, Color: style.RGBA(0, 0, 0, 0.3)}), style.Pressed(style.Background(style.Palette.AccentPressed))).
		Role(ui.RoleButton).Label(label).Focusable()
	if icon != nil {
		el.Draw(func(p *ui.Painter, r ui.Rect) {
			icon(p, ui.Rect{X: r.X + 16, Y: r.Y + 16, W: 24, H: 24}, p.Theme().AccentText)
		})
	}
	return press(el)
}
