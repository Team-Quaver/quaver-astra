package mobile

import (
	"fmt"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/i18n"
	"github.com/egoist/mygo/internal/civil"
	"github.com/egoist/mygo/internal/l10n"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

const wheelRow = 36

// Wheel shows a wheel of items a finger spins to choose one, as
// UIPickerView, choosing value's item, with a tick of the haptics as the
// choice changes.
//
//	mobile.Wheel(app.size, []string{"S", "M", "L", "XL"})
func Wheel(value *ui.Signal[int], items []string) ui.Element {
	c := ui.Current()
	box := ui.Box().BaseStyle(style.Height(wheelRow*5), style.Grow(1), style.Overflow(style.Clip)).Role(ui.RoleSlider).Focusable()
	n := len(items)
	if n == 0 {
		return box
	}
	cur := func() int { return max(0, min(value.Get(), n-1)) }
	set := func(i int) {
		i = max(0, min(i, n-1))
		if i != value.Peek() {
			value.Set(i)
			mygo.Haptics.Selection()
		}
	}
	// Screen readers read the item and where it is among them, and step
	// it with a slider's keys: the one that raises it, Right, or Left
	// right to left, to the next item.
	box.Range(0, float64(n-1), func() float64 { return float64(cur()) }).Step(1).
		Value(func() string { return items[cur()] })
	rtl := false
	ui.Effect(func() { rtl = c.Direction() == ui.RightToLeft })
	box.OnKey(func(k ui.KeyEvent) bool {
		switch k.Key {
		case ui.KeyUp:
			set(ui.Untrack(cur) - 1)
		case ui.KeyDown:
			set(ui.Untrack(cur) + 1)
		case ui.KeyLeft, ui.KeyRight:
			if (k.Key == ui.KeyRight) != rtl {
				set(ui.Untrack(cur) + 1)
			} else {
				set(ui.Untrack(cur) - 1)
			}
		default:
			return false
		}
		return true
	})
	d := newDrag(c, style.Vertical)
	box.Children(func() {
		// The band of the choice.
		ui.Box().Style(style.Position(style.Absolute), style.Left(4), style.Right(4), style.Top(wheelRow*2), style.Height(wheelRow),
			style.Radius(8), style.Background(style.Palette.Surface))
		track := ui.Column().Style(style.Dynamic(func() style.Attr {
			return style.Of(style.Position(style.Absolute), style.Left(0), style.Right(0), style.Top(wheelRow*2),
				style.Y(-float32(cur())*wheelRow+d.at.Get()), style.Scale(1), ui.Animate(d.transition()))
		}))
		d.bounds = func() (float32, float32) {
			at := float32(ui.Untrack(cur)) * wheelRow
			return -float32(n-1)*wheelRow + at, at
		}
		d.release = func(pos, velocity float32) {
			if !d.moved {
				return // a tap, which chooses its item
			}
			at := float32(ui.Untrack(cur))*wheelRow - pos - throw(velocity)
			set(int(at/wheelRow + 0.5))
		}
		track.Children(func() {
			for i, item := range items {
				// Each item spins the wheel itself: a mouse's press goes to
				// the innermost element that takes it alone.
				row := ui.Row().Style(style.Direction(style.Horizontal), style.Height(wheelRow), style.NoShrink(true), style.Align(style.Center), style.Justify(style.Center))
				d.on(row).OnClick(func() {
					if !d.moved {
						set(i)
					}
				}).Children(func() {
					// Only the items near the choice show their text.
					ui.Show(func() bool { return abs(float32(cur()-i)) <= 4 }, func() {
						ui.Text(item).Style(style.Dynamic(func() style.Attr {
							dist := abs(float32(cur() - i))
							return style.Of(style.NoWrap(true), style.TextColor(style.Palette.Text.Alpha(max(0.2, 1-dist*0.35))))
						}))
					})
				})
			}
		})
	})
	return box
}

// numbers returns the labels of the numbers from lo to hi, formatted.
func numbers(lo, hi int, format string) []string {
	out := make([]string, 0, hi-lo+1)
	for i := lo; i <= hi; i++ {
		out = append(out, fmt.Sprintf(format, i))
	}
	return out
}

// TimePickerElement is a TimePicker: the row of wheels choosing a time of
// day, embedding ui.Element so styles, labels, and picker modifiers chain
// on it.
type TimePickerElement struct {
	ui.Element
	_ [0]func()
}

// Style sets the picker's style, as ui.Element.Style does.
func (p *TimePickerElement) Style(attrs ...style.Attr) *TimePickerElement {
	p.Element.Style(attrs...)
	return p
}

// Label names the picker for assistive technology, as ui.Element.Label
// does.
func (p *TimePickerElement) Label[V ui.StringValue](v V) *TimePickerElement {
	p.Element.Label(v)
	return p
}

// Disabled turns the picker off while v is true, as ui.Element.Disabled
// does.
func (p *TimePickerElement) Disabled[V ui.BoolValue](v V) *TimePickerElement {
	p.Element.Disabled(v)
	return p
}

// TimePicker shows wheels of hours and minutes choosing value's time of
// day, which keeps its date, as UIDatePicker's time mode: of 24 hours, or
// of 12 with a wheel of AM and PM, named in the window's language, as the
// user's region writes times (Context.Region), following it as it
// changes.
func TimePicker(value *ui.Signal[time.Time]) *TimePickerElement {
	c := ui.Current()
	hour, minute := ui.NewSignal(value.Peek().Hour()), ui.NewSignal(value.Peek().Minute())
	ui.Watch(value.Get, func(v, _ time.Time) {
		hour.Set(v.Hour())
		minute.Set(v.Minute())
	})
	ui.Watch(func() [2]int { return [2]int{hour.Get(), minute.Get()} }, func(hm, _ [2]int) {
		h, m := hm[0], hm[1]
		v := value.Peek()
		if v.Hour() != h || v.Minute() != m {
			value.Set(civil.Time(v.Year(), v.Month(), v.Day(), h, m, v.Second(), v.Nanosecond(), v.Location()))
		}
	})
	h12 := ui.NewMemo(func() bool { return twelveHours(c) })
	el := ui.Row().Style(style.Direction(style.Horizontal), style.Gap(4)).Children(func() {
		ui.Dynamic(func() {
			if !h12.Get() {
				Wheel(hour, numbers(0, 23, "%02d")).Label(l10n.Hour)
				Wheel(minute, numbers(0, 59, "%02d")).Label(l10n.Minute)
				return
			}
			// 12 is the first hour of a half of the day, shown as the
			// wheel's last.
			half := ui.NewSignal((hour.Peek() + 11) % 12)
			pm := ui.NewSignal(hour.Peek() / 12)
			ui.Watch(hour.Get, func(h, _ int) {
				half.Set((h + 11) % 12)
				pm.Set(h / 12)
			})
			ui.Watch(func() int { return (half.Get()+1)%12 + 12*pm.Get() }, func(h, _ int) {
				hour.Set(h)
			})
			am, pmName := i18n.DayPeriods(locale(c), i18n.Abbreviated)
			Wheel(half, numbers(1, 12, "%d")).Label(l10n.Hour)
			Wheel(minute, numbers(0, 59, "%02d")).Label(l10n.Minute)
			Wheel(pm, []string{am, pmName}).Label(l10n.DayPeriod)
		})
	})
	return &TimePickerElement{Element: el}
}

// twelveHours reports whether the user's region writes times of 12 hours,
// with AM and PM, or, where the system says nothing, the window's
// language does.
func twelveHours(c *ui.Context) bool {
	r := c.Region().Get()
	if r.HourCycle != 12 && r.HourCycle != 24 {
		return i18n.HourCycle(locale(c)) == 12
	}
	return r.HourCycle == 12
}

// locale returns the locale times are written in: the window's language
// in the user's region.
func locale(c *ui.Context) string {
	lang := c.Locale()
	if lang == "" {
		lang = "en"
	}
	return c.Region().Get().FormatLocale(lang)
}

// DatePickerElement is a DatePicker: the row of wheels choosing a date,
// embedding ui.Element so styles, labels, and picker modifiers chain on
// it.
type DatePickerElement struct {
	ui.Element
	_ [0]func()
}

// Style sets the picker's style, as ui.Element.Style does.
func (p *DatePickerElement) Style(attrs ...style.Attr) *DatePickerElement {
	p.Element.Style(attrs...)
	return p
}

// Label names the picker for assistive technology, as ui.Element.Label
// does.
func (p *DatePickerElement) Label[V ui.StringValue](v V) *DatePickerElement {
	p.Element.Label(v)
	return p
}

// Disabled turns the picker off while v is true, as ui.Element.Disabled
// does.
func (p *DatePickerElement) Disabled[V ui.BoolValue](v V) *DatePickerElement {
	p.Element.Disabled(v)
	return p
}

// DatePicker shows wheels of month, day and year choosing value's date,
// which keeps its time of day, as UIDatePicker's wheels, the months named
// in the window's language.
func DatePicker(value *ui.Signal[time.Time]) *DatePickerElement {
	c := ui.Current()
	v0 := value.Peek()
	year0 := v0.Year() - 100
	month, day, year := ui.NewSignal(int(v0.Month())-1), ui.NewSignal(v0.Day()-1), ui.NewSignal(v0.Year()-year0)
	ui.Watch(value.Get, func(v, _ time.Time) {
		month.Set(int(v.Month()) - 1)
		day.Set(v.Day() - 1)
		year.Set(v.Year() - year0)
	})
	ui.Watch(func() [3]int { return [3]int{month.Get(), day.Get(), year.Get()} }, func(mdy, _ [3]int) {
		m, d, y := mdy[0], mdy[1], mdy[2]
		v := value.Peek()
		yy, mm := year0+y, time.Month(m+1)
		dd := min(d+1, time.Date(yy, mm+1, 0, 0, 0, 0, 0, time.UTC).Day())
		if v.Year() != yy || v.Month() != mm || v.Day() != dd {
			value.Set(civil.Time(yy, mm, dd, v.Hour(), v.Minute(), v.Second(), v.Nanosecond(), v.Location()))
		}
	})
	names := i18n.Months(c.Locale(), i18n.Wide, true)
	el := ui.Row().Style(style.Direction(style.Horizontal), style.Gap(4)).Children(func() {
		Wheel(month, names[:]).Label(l10n.Month).Style(style.Grow(2))
		ui.Dynamic(func() {
			// The days of the month chosen.
			last := time.Date(year0+year.Get(), time.Month(month.Get()+2), 0, 0, 0, 0, 0, time.UTC).Day()
			Wheel(day, numbers(1, last, "%d")).Label(l10n.Day)
		})
		Wheel(year, numbers(year0, year0+200, "%d")).Label(l10n.Year)
	})
	return &DatePickerElement{Element: el}
}
