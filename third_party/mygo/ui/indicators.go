package ui

import (
	"math"
	"time"
	"unicode"

	"github.com/egoist/mygo/internal/l10n"
	"github.com/egoist/mygo/internal/platform"
	"github.com/egoist/mygo/style"
)

// indicatorLooks are the looks of the widgets of this file, under the app's, made
// as the first is.
type indicatorLooks struct{ crumbsStyle, crumbStyle, crumbLastStyle, stepperStyle, stepperArrow, meterStyle, ratingStyle style.Attr }

var indicatorLooksMade *indicatorLooks

func indicatorLooksOf() *indicatorLooks {
	return looks(&indicatorLooksMade, func() *indicatorLooks {
		return &indicatorLooks{
			crumbsStyle: style.Of(style.Direction(style.Horizontal), style.Align(style.Center), style.Gap(2), style.MinWidth(0)),
			crumbStyle: style.Of(style.Direction(style.Horizontal), style.Align(style.Center), style.Padding(2, 6), themedRadius(6), style.MinWidth(24),
				style.NoWrap(true), style.MaxLines(1), style.TextColor(style.Palette.TextMuted), style.Hover(style.Background(style.Palette.SurfaceHover))),
			crumbLastStyle: style.Of(style.Direction(style.Horizontal), style.Align(style.Center), style.Padding(2, 6), style.MinWidth(24),
				style.NoWrap(true), style.MaxLines(1), style.FontWeight(style.Medium)),
			stepperStyle: style.Of(style.Width(20), themedRadius(6), style.BorderWidth(1), style.BorderColor(style.Palette.Border), style.Background(style.Palette.Surface),
				style.Overflow(style.Clip), style.NoShrink(true)),
			stepperArrow: style.Of(style.Height(14), style.Hover(style.Background(style.Palette.SurfaceHover)),
				style.Pressed(style.Background(style.Palette.SurfacePressed))),
			meterStyle:  style.Of(style.Height(8), style.MinWidth(80), style.Radius(4), style.Background(style.Palette.Border)),
			ratingStyle: style.Of(style.Direction(style.Horizontal), style.Gap(2), style.NoShrink(true)),
		}
	})
}

// crumbs is the widget of the last item of breadcrumbs: the current page.
type crumbs struct{}

func (crumbs) describe(n *platform.AccessNode) { n.Current = platform.CurrentPage }

// Breadcrumbs returns a path of items, as Finder's path bar and AppKit's
// path control, separated by chevrons: the items but the last are links,
// which a click chooses, as Enter does, calling choose with its index.
// items is a slice, or a function, signal or memo giving one, which the
// path follows. Assistive technology sees links in a navigation landmark,
// which Label names, and the last item as the current page.
//
//	ui.Breadcrumbs(app.path, func(i int) { app.open(app.path.Peek()[:i+1]) }).Label("Path")
func Breadcrumbs[V ListValue[string]](items V, choose func(i int)) Element {
	c := here()
	el := c.add(kindBox).baseStyle(indicatorLooksOf().crumbsStyle).Role(RoleNavigation)
	var read func() []string
	switch x := any(items).(type) {
	case []string:
		read = func() []string { return x }
	case func() []string:
		read = x
	case *Signal[[]string]:
		read = x.Get
	case *Memo[[]string]:
		read = x.Get
	default:
		read, _ = asyncRead(x).(func() []string)
	}
	e := c.e
	el.Children(func() {
		Dynamic(func() {
			list := read()
			Untrack(func() struct{} {
				for i, item := range list {
					if i > 0 {
						chevron(c, chevronRight).Style(style.TextColor(style.Palette.TextMuted))
					}
					if i == len(list)-1 {
						last := c.add(kindBox).baseStyle(indicatorLooksOf().crumbLastStyle).Role(RoleText).Label(item)
						e.x(last.id).widget = crumbs{}
						last.Children(func() { Text(item) })
						continue
					}
					b := c.add(kindBox).baseStyle(indicatorLooksOf().crumbStyle).Focusable().Role(RoleLink).Label(item)
					b.OnClick(func() {
						if choose != nil {
							choose(i)
						}
					})
					b.Children(func() { Text(item) })
				}
				return struct{}{}
			})
		})
	})
	return el
}

// Stepper returns a pair of arrows changing value by step between lo and
// hi, as AppKit's stepper beside a field: a click on an arrow steps up or
// down, as do Up and Down while the stepper has the focus, Home and End
// to lo and hi. Assistive technology sees a spin button; name it with
// Label.
func Stepper(value *Signal[float64], lo, hi, step float64) Element {
	c := cur()
	e := c.e
	el := c.add(kindBox).baseStyle(indicatorLooksOf().stepperStyle).Focusable().Role(RoleStepper).control().Step(step)
	id := el.id
	set := func(v float64) {
		v = math.Max(lo, math.Min(hi, v))
		if step > 0 {
			v = math.Min(hi, lo+math.Round((v-lo)/step)*step)
		}
		setByUser(e, id, value, v)
	}
	e.x(id).accOf().setRange = set
	el.OnKey(func(k KeyEvent) bool {
		if k.Mods != 0 {
			return false
		}
		switch e.lineKey(id, k.Key) {
		case KeyUp, KeyRight:
			set(value.Peek() + step)
		case KeyDown, KeyLeft:
			set(value.Peek() - step)
		case KeyHome:
			set(lo)
		case KeyEnd:
			set(hi)
		default:
			return false
		}
		return true
	})
	el.Children(func() {
		for _, up := range []bool{true, false} {
			label := func() string {
				if up {
					return l10n.In(c.Locale()).Increment()
				}
				return l10n.In(c.Locale()).Decrement()
			}
			arrow := c.add(kindBox).baseStyle(indicatorLooksOf().stepperArrow).Label(label)
			can := func() bool {
				if up {
					return value.Get() < hi
				}
				return value.Get() > lo
			}
			stepOnce := func() {
				if up {
					set(value.Peek() + step)
				} else {
					set(value.Peek() - step)
				}
			}
			// A press steps at once, and again while it is held, after
			// 400 ms every 80 ms, as AppKit's; assistive technology's
			// press clicks it.
			var stop func()
			pressed := false
			hold := func() {
				if stop != nil {
					stop()
					stop = nil
				}
			}
			var again func()
			again = func() {
				stepOnce()
				stop = e.schedule(80*time.Millisecond, again)
			}
			arrow.OnPointer(func(p PointerEvent) {
				switch p.Kind {
				case PointerPress:
					if p.Button != 0 {
						return
					}
					pressed = true
					e.setFocus(id, false)
					stepOnce()
					hold()
					stop = e.schedule(400*time.Millisecond, again)
				case PointerRelease, PointerCancel:
					hold()
					if n := e.n(arrow.id); p.Kind == PointerCancel || p.X < 0 || p.Y < 0 || p.X >= n.w || p.Y >= n.h {
						pressed = false // no click follows
					}
				}
			})
			arrow.OnClick(func() {
				if !pressed {
					stepOnce()
				}
				pressed = false
			})
			OnCleanup(hold)
			arrow.Draw(func(p *Painter, r Rect) {
				dir, color := chevronDown, style.Palette.Text
				if up {
					dir = chevronUp
				}
				if !Untrack(can) {
					color = style.Palette.TextMuted.Alpha(0.5)
				}
				s := min(r.W, r.H) * 0.8
				p.Icon(navIcon(dir), Rect{r.X + (r.W-s)/2, r.Y + (r.H-s)/2, s, s}, color)
			})
			Effect(func() { can(); arrow.Repaint() })
		}
	})
	Effect(func() {
		v := value.Get()
		x := e.x(id)
		x.accOf().min, x.accOf().max, x.accOf().now = lo, hi, v
		e.mark(id, dirtyAccess)
	})
	return el
}

// MeterLevels are the levels of a Meter from which its value shows it is
// worse: the theme's Warning color from Warning, its Danger color from
// Critical. A Critical below Warning makes low values the bad ones, as a
// battery's. Their zero value shows the theme's Success color throughout.
//
// NormalColor, WarningColor and CriticalColor fill the bar in colors of
// the app's own, in place of the theme's Success, Warning and Danger:
// those left unset keep the theme's.
type MeterLevels struct {
	Warning, Critical float64

	NormalColor, WarningColor, CriticalColor style.Color
}

// color returns the color of value.
func (l *MeterLevels) color(value float64) style.Color {
	color := style.Palette.Success
	if l == nil {
		return color
	}
	if l.NormalColor.IsSet() {
		color = l.NormalColor
	}
	or := func(c, d style.Color) style.Color {
		if c.IsSet() {
			return c
		}
		return d
	}
	low := l.Critical < l.Warning
	switch {
	case l.Warning == l.Critical:
	case !low && value >= l.Critical, low && value <= l.Critical:
		color = or(l.CriticalColor, style.Palette.Danger)
	case !low && value >= l.Warning, low && value <= l.Warning:
		color = or(l.WarningColor, style.Palette.Warning)
	}
	return color
}

// Meter returns a bar showing value between lo and hi, as AppKit's level
// indicator and the web's meter: the theme's Success color, or Warning and
// Danger from the levels given, nil for none, or the levels' own colors.
// value is a number, or a function, signal or memo giving one, which the
// bar follows, painting itself again and nothing else. Background colors
// its track. Assistive technology sees a level indicator of that value;
// name it with Label.
//
//	ui.Meter(app.used, 0, size, &ui.MeterLevels{Warning: 0.8 * size, Critical: 0.95 * size}).Label("Disk")
func Meter[V FloatValue](value V, lo, hi float64, levels *MeterLevels) Element {
	c := here()
	el := c.add(kindBox).baseStyle(indicatorLooksOf().meterStyle).Role(RoleMeter)
	e, id := c.e, el.id
	var v float64
	el.Draw(func(p *Painter, r Rect) {
		f := float32(0)
		if hi > lo {
			f = float32(max(0, min((v-lo)/(hi-lo), 1)))
		}
		if f > 0 {
			// From its start: the right right to left.
			x := r.X
			if e.rtlAt(id) {
				x = r.X + r.W*(1-f)
			}
			p.Fill(Rect{x, r.Y, r.W * f, r.H}, levels.color(v), min(r.H/2, e.style(id).Radius))
		}
	})
	bindFloat(value, func(f float64) {
		if math.IsNaN(f) {
			f = lo
		}
		v = f
		x := e.x(id)
		x.accOf().min, x.accOf().max, x.accOf().now = lo, hi, f
		el.Repaint()
		e.mark(id, dirtyAccess)
	})
	return el
}

// Rating returns a row of max stars, as AppKit's rating level indicator,
// of which value are filled: a click on a star sets it, a click on the
// star set clears it, and the arrows, Home and End change it while the
// rating has the focus. The stars the pointer would set show as it rests
// on them. Assistive technology sees a slider from 0 to max; name it with
// Label.
func Rating(value *Signal[int], max int) Element {
	c := cur()
	e := c.e
	el := c.add(kindBox).baseStyle(indicatorLooksOf().ratingStyle).Focusable().Role(RoleSlider).control().Step(1)
	id := el.id
	hover := NewSignal(-1)
	set := func(v int) {
		if v < 0 {
			v = 0
		}
		setByUser(e, id, value, min(v, max))
	}
	e.x(id).accOf().setRange = func(v float64) { set(int(math.Round(v))) }
	el.OnKey(func(k KeyEvent) bool {
		if k.Mods != 0 {
			return false
		}
		switch e.lineKey(id, k.Key) {
		case KeyRight, KeyUp:
			set(value.Peek() + 1)
		case KeyLeft, KeyDown:
			set(value.Peek() - 1)
		case KeyHome:
			set(0)
		case KeyEnd:
			set(max)
		default:
			return false
		}
		return true
	})
	el.Children(func() {
		for i := range max {
			star := c.add(kindBox).fontStyle(func(size float32) style.Attr {
				return style.Of(style.Width(size*1.25), style.Height(size*1.25), style.NoShrink(true))
			})
			star.OnHover(func(in bool) {
				if in {
					hover.Set(i)
				} else if hover.Peek() == i {
					hover.Set(-1)
				}
			})
			star.OnClick(func() {
				if value.Peek() == i+1 {
					set(0)
				} else {
					set(i + 1)
				}
			})
			star.Draw(func(p *Painter, r Rect) {
				filled, color := i < value.Peek(), style.Palette.Warning
				if h := hover.Peek(); h >= 0 {
					filled, color = i <= h, style.Palette.Warning.Alpha(0.6)
				}
				if filled {
					p.Icon(navIcon(starFilled), r, color)
				} else {
					p.Icon(navIcon(starOutline), r, style.Palette.TextMuted)
				}
			})
			// A star paints again only when its look changes.
			look := NewMemo(func() int {
				h := hover.Get()
				switch {
				case h >= 0 && i <= h:
					return 2
				case h >= 0:
					return 0
				case i < value.Get():
					return 1
				}
				return 0
			})
			Effect(func() { look.Get(); star.Repaint() })
		}
	})
	Effect(func() {
		v := value.Get()
		x := e.x(id)
		x.accOf().min, x.accOf().max, x.accOf().now = 0, float64(max), float64(v)
		e.mark(id, dirtyAccess)
	})
	return el
}

// Avatar returns a picture of a person or a thing named name: the image,
// cropped to a circle, or the initials of name on a color it picks from
// it, as high as about twice the font size. Assistive technology sees an
// image named name.
func Avatar(name string, image *Bitmap) Element {
	c := cur()
	el := c.add(kindBox).fontStyle(func(size float32) style.Attr {
		size *= 2.25
		return style.Of(style.Width(size), style.Height(size), style.Radius(size/2), style.Overflow(style.Clip),
			style.NoShrink(true), style.Align(style.Center), style.Justify(style.Center))
	}).Role(RoleImage).Label(name)
	if image != nil {
		el.Children(func() { Image(image).Fit(Cover).Style(style.Width(style.Fill), style.Height(style.Fill)) })
		return el
	}
	// The hue of the name's FNV-1a hash.
	h := uint32(2166136261)
	for i := 0; i < len(name); i++ {
		h = (h ^ uint32(name[i])) * 16777619
	}
	el.Style(style.Background(hslColor(float64(h%360), 0.45, 0.55)), style.TextColor(style.RGB(255, 255, 255)))
	el.Children(func() {
		Text(initials(name)).Style(style.FontWeight(style.Semibold), style.FontSize(func() float32 { return el.fontSize() * 0.9 }), style.NoWrap(true))
	})
	return el
}

// initials returns the first letters of the first and last words of name.
func initials(name string) string {
	var first, last rune
	inWord := false
	for _, r := range name {
		letter := unicode.IsLetter(r) || unicode.IsDigit(r)
		if letter && !inWord {
			if first == 0 {
				first = unicode.ToUpper(r)
			} else {
				last = unicode.ToUpper(r)
			}
		}
		inWord = letter
	}
	switch {
	case first == 0:
		return ""
	case last == 0:
		return string(first)
	}
	return string([]rune{first, last})
}

// hslColor returns the color of hue h in degrees, saturation s and
// lightness l.
func hslColor(h, s, l float64) style.Color {
	c := (1 - math.Abs(2*l-1)) * s
	x := c * (1 - math.Abs(math.Mod(h/60, 2)-1))
	m := l - c/2
	var r, g, b float64
	switch {
	case h < 60:
		r, g = c, x
	case h < 120:
		r, g = x, c
	case h < 180:
		g, b = c, x
	case h < 240:
		g, b = x, c
	case h < 300:
		r, b = x, c
	default:
		r, b = c, x
	}
	return style.RGB(uint8((r+m)*255), uint8((g+m)*255), uint8((b+m)*255))
}

// Spinner returns an indicator of work of unknown length, as AppKit's
// spinning progress indicator: spokes turning, as high as 1.25 times the
// font size, in the theme's muted text color, or the s.TextColor it is
// given. It paints a twelfth of a turn on every twelfth of 0.9 s,
// while it shows, without running a binding or laying anything out. It
// goes on turning while the desktop asks for less motion, as the system's
// spinners do: it shows that something is going on. Assistive technology
// sees a progress indicator of unknown length; name it with Label.
func Spinner() Element {
	c := cur()
	e := c.e
	el := c.add(kindBox).fontStyle(func(size float32) style.Attr {
		return style.Of(style.Width(size*1.25), style.Height(size*1.25), style.NoShrink(true), style.TextColor(style.Palette.TextMuted))
	}).Role(RoleProgress)
	id := el.id
	x := e.x(id)
	x.accOf().min, x.accOf().max, x.accOf().now = 0, 1, -1
	// next is the frame's time the spinner waits for, zero for none.
	var next time.Time
	el.Draw(func(p *Painter, r Rect) {
		const spokes, turn = 12, 900
		now := p.Now()
		ms := int(now.UnixMilli() % turn)
		lead := ms * spokes / turn
		if due := now.Add(time.Duration((lead+1)*turn/spokes-ms) * time.Millisecond); !due.Equal(next) {
			next = due
			c.After(due.Sub(now), func() {
				next = time.Time{}
				el.Repaint()
			})
		}
		ink := e.textStyleOf(id).color
		cx, cy := r.X+r.W/2, r.Y+r.H/2
		in, out, w := r.W*0.22, r.W*0.46, r.W*0.09
		for i := range spokes {
			s, co := math.Sincos(float64(i) * 2 * math.Pi / spokes)
			sx, sy := float32(s), -float32(co)
			// Fading behind the spoke leading.
			age := (lead - i + spokes) % spokes
			var path Path
			path.MoveTo(cx+sx*in, cy+sy*in).LineTo(cx+sx*out, cy+sy*out)
			p.StrokePath(&path, w, ink.Alpha(1-float32(age)/spokes*0.85))
		}
	})
	return el
}
