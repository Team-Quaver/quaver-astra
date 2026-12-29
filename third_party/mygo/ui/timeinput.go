package ui

import (
	"math"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/egoist/mygo/i18n"
	"github.com/egoist/mygo/internal/civil"
	"github.com/egoist/mygo/internal/platform"
	"github.com/egoist/mygo/style"
)

// timeLook is the look of time inputs, made as the first of them is
// (lazy).
type timeLook struct {
	timeInputStyle   style.Attr
	timeSegmentStyle style.Attr
	timeSepStyle     style.Attr
}

var timeLookOf lazy[timeLook]

func timeLooks() *timeLook {
	return timeLookOf.get(func() timeLook {
		return timeLook{
			timeInputStyle: style.Of(
				style.Direction(style.Horizontal), style.Align(style.Center), style.AlignSelf(style.Start), style.Padding(6, 8), style.MinHeight(28), style.NoShrink(true),
				themedRadius(6), style.Background(style.Palette.Surface), style.BorderWidth(1), style.BorderColor(style.Palette.Border),
				style.Invalid(style.BorderColor(style.Palette.Danger)),
			),
			timeSegmentStyle: style.Of(
				style.Padding(0, 2), style.Radius(4),
				style.Focused(style.Background(style.Palette.Accent), style.TextColor(style.Palette.AccentText)),
			),
			timeSepStyle: style.Of(style.TextColor(style.Palette.TextMuted), style.Padding(0, 1)),
		}
	})
}

// timeGroup marks a TimeInput's element as one control for a Field.
type timeGroup struct{}

func (timeGroup) fieldGroup() {}

// timeFormat is how a TimeInput writes times: in 12 hours or 24, what
// separates the hours from the minutes, whether the half of the day comes
// first, and its names.
type timeFormat struct {
	twelve, periodFirst bool
	sep, am, pm         string
}

// timeSegment is the state of a TimeInput's hours, minutes or half of the
// day: the digits or the letter typed into it, and when.
type timeSegment struct {
	typed   string
	typedAt time.Time
}

// TimeInput returns a field of the time of day of tm, in the hour cycle
// of the user's regional formats (Context.Region): 15:04, or 3:04 PM with
// the window's language's names of the halves of the day, before the
// hours where the language writes them so (下午3:04). Its hours, minutes
// and half of the day each take the focus, as the segments of AppKit's
// date picker: Up and Down step the one with the focus round the clock,
// past the times the clocks skip, digits typed set it, going on to the
// minutes once the hours are typed, the first letter of a half of the day
// chooses it, and Left and Right move between them. On a touch screen, a
// tap on the hours or the minutes shows the on-screen keyboard's digits
// to type them with, and a tap on the half of the day switches it, as
// UIKit's compact date picker has it. A time set keeps the
// date and the location of tm. Assistive technology sees steppers, named
// after the field's label and "hours", "minutes" and "AM/PM".
//
//	ui.Field("Alarm", func() { ui.TimeInput(alarm) })
func TimeInput(tm *Signal[time.Time]) Element {
	c := cur()
	e := c.e
	f := c.formatsOf()
	group := c.add(kindBox).baseStyle(timeLooks().timeInputStyle).Role(RoleGroup)
	e.x(group.id).widget = timeGroup{}
	layout := NewMemo(func() timeFormat {
		region, locale := f.get()
		tf := timeFormat{twelve: region.HourCycle == 12}
		cycle := 24
		if tf.twelve {
			cycle = 12
		}
		tf.sep, tf.periodFirst = timeLayout(i18n.NewDateFormatter(locale, i18n.DateOptions{Skeleton: "jmm", HourCycle: cycle}).Pattern())
		if !tf.twelve {
			tf.periodFirst = false
		}
		tf.am, tf.pm = i18n.DayPeriods(locale, i18n.Abbreviated)
		return tf
	})
	// within says a segment has the focus, which the field's border shows.
	within := NewSignal(0)
	group.Style(style.Dynamic(func() style.Attr {
		if within.Get() > 0 {
			return style.BorderColor(style.Palette.Accent)
		}
		return style.Attr{}
	}))
	set := func(h, m int) {
		t := tm.Peek()
		y, mo, d := t.Date()
		next := civil.Time(y, mo, d, h, m, t.Second(), t.Nanosecond(), t.Location())
		if !next.Equal(t) {
			tm.Set(next)
			e.userChanged(group.id)
		}
	}
	group.Children(func() {
		Dynamic(func() {
			tf := layout.Get()
			order := []int{0, 1}
			if tf.twelve {
				order = []int{0, 1, 2}
				if tf.periodFirst {
					order = []int{2, 0, 1}
				}
			}
			var segs [3]Element
			for i, k := range order {
				if k == 1 {
					Text(tf.sep).Style(timeLooks().timeSepStyle)
				} else if i > 0 {
					Box().Style(style.Width(4))
				}
				segs[k] = timeSegmentView(c, f, tm, group, k, tf)
			}
			for i, k := range order {
				seg, st := segs[k], &timeSegment{}
				var digits *digitsEditor
				if k != 2 {
					// A finger types the digits on an on-screen keyboard's.
					digits = &digitsEditor{e: e}
					e.x(seg.id).widget = digits
					e.x(seg.id).accOf().setRange = func(v float64) {
						st.typed = ""
						t, n := tm.Peek(), int(math.Round(v))
						switch {
						case k == 1:
							set(t.Hour(), n)
						case tf.twelve:
							set(t.Hour()/12*12+n%12, t.Minute())
						default:
							set(n, t.Minute())
						}
					}
				}
				seg.OnFocus(func(in bool) {
					st.typed = ""
					if digits != nil {
						digits.on = in && e.byFinger
					}
					within.Update(func(n int) int {
						if in {
							return n + 1
						}
						return max(n-1, 0)
					})
				})
				key := func(ev KeyEvent) bool {
					if ev.Mods&^Shift != 0 {
						return false
					}
					t := tm.Peek()
					h, m := t.Hour(), t.Minute()
					step := 0
					switch e.lineKey(seg.id, ev.Key) {
					case KeyUp:
						step = 1
					case KeyDown:
						step = -1
					case KeyRight:
						if i+1 < len(order) {
							segs[order[i+1]].Focus()
						}
						return true
					case KeyLeft:
						if i > 0 {
							segs[order[i-1]].Focus()
						}
						return true
					}
					r := keyRune(ev.Key)
					if step == 0 && r == 0 {
						return false
					}
					if now := c.Now(); now.Sub(st.typedAt) > typePause {
						st.typed = ""
					}
					st.typedAt = c.Now()
					if k == 2 {
						// The half of the day: Up and Down switch it, as does
						// the first letter of the other's name.
						pmNow := h >= 12
						want := pmNow
						switch {
						case step != 0:
							want = !pmNow
						case startsWith(tf.pm, r) || r == 'p':
							want = true
						case startsWith(tf.am, r) || r == 'a':
							want = false
						default:
							return false
						}
						if want != pmNow {
							if want {
								h += 12
							} else {
								h -= 12
							}
							set(h, m)
						}
						return true
					}
					value, top := &h, 24
					if k == 1 {
						value, top = &m, 60
					}
					if step != 0 {
						st.typed = ""
						// Past the times the clocks skip, as 2:30 the day they
						// go forward, which time.Date would turn back into 1:30.
						y, mo, d := t.Date()
						for range top {
							if k == 0 && tf.twelve {
								// Round the twelve hours of the same half of the day.
								half := *value / 12 * 12
								*value = half + (*value%12+step+12)%12
							} else {
								*value = (*value + step + top) % top
							}
							if n := time.Date(y, mo, d, h, m, 0, 0, t.Location()); n.Hour() == h && n.Minute() == m {
								break
							}
						}
						set(h, m)
						return true
					}
					if r < '0' || r > '9' {
						return false
					}
					if digits != nil && digits.on && !digits.inserting {
						// With the keyboard's digits up, a hardware
						// keyboard's key types by its text, which comes
						// after it: typed here too, it would type twice.
						return true
					}
					// Digits typed: the first sets the segment, a second makes
					// two digits of them, or starts anew past the top; both
					// typed, or one that can't begin two, go on to the minutes.
					if k == 0 && tf.twelve {
						top = 13
					}
					typed := st.typed + string(r)
					n, err := strconv.Atoi(typed)
					if err != nil || len(typed) > 2 || n >= top {
						typed = string(r)
						n = int(r - '0')
					}
					st.typed = typed
					switch {
					case k == 0 && tf.twelve && n == 0:
						// The first digit of 01 to 09.
					case k == 0 && tf.twelve:
						*value = h/12*12 + n%12
						set(h, m)
					default:
						*value = n
						set(h, m)
					}
					if (len(typed) == 2 || n*10 >= top) && k == 0 {
						st.typed = ""
						if i+1 < len(order) && order[i+1] == 1 {
							segs[1].Focus()
						} else if i+2 < len(order) && order[i+2] == 1 {
							segs[1].Focus()
						}
					}
					return true
				}
				seg.OnKey(key)
				if digits != nil {
					digits.key = key
					// A finger's tap shows the keyboard again, after it was
					// dismissed while the segment kept the focus.
					seg.OnClick(func() {
						digits.on = e.byFinger
						if e.byFinger {
							digits.shows++
						}
					})
				} else {
					// A finger's tap switches the half of the day: a touch
					// screen has no keys to.
					seg.OnClick(func() {
						if e.byFinger {
							key(KeyEvent{Key: KeyUp})
						}
					})
				}
			}
		})
	})
	return group
}

// digitsEditor is a TextInput's hours or minutes as the input method's:
// a finger focusing it shows an on-screen keyboard's digits, which type
// as the keys of the digits do, and a tap on the half of the day
// switches it.
type digitsEditor struct {
	e     *engine
	on    bool
	shows uint32
	key   func(KeyEvent) bool
	// inserting says the keys come from the text typed (insert).
	inserting bool
}

// insert types the digits of s into the segment with the focus, which
// goes on from the hours to the minutes as they are typed: the digits of
// every script, as Arabic's keyboard types ٠ to ٩.
func (d *digitsEditor) insert(s string, replace bool, from, to int) {
	for _, r := range s {
		ed, ok := d.e.editor().(*digitsEditor)
		if !ok {
			return
		}
		if v, ok := digitValue(r); ok {
			ed.inserting = true
			ed.key(KeyEvent{Key: Key0 + Key(v)})
			ed.inserting = false
		}
	}
}

// digitValue returns the value of r, a decimal digit of any script: the
// digits of a script run from 0 to 9 in a row of code points, and those
// of a few, as the mathematical ones, follow each other.
func digitValue(r rune) (int, bool) {
	if !unicode.IsDigit(r) {
		return 0, false
	}
	start := r
	for unicode.IsDigit(start - 1) {
		start--
	}
	return int(r-start) % 10, true
}

func (d *digitsEditor) compose(string, int, bool, int, int) {}
func (d *digitsEditor) blur()                               { d.on = false }

func (d *digitsEditor) inputState() platform.TextInputState {
	if !d.on {
		return platform.TextInputState{}
	}
	return platform.TextInputState{Active: true, Traits: platform.TextTraits{Keyboard: KeyboardNumber}, NoInputMethod: true, ShowKeyboard: d.shows}
}

// timeSegmentView makes a TimeInput's segment k: its hours, its minutes
// or its half of the day.
func timeSegmentView(c *Context, f *formats, tm *Signal[time.Time], group Element, k int, tf timeFormat) Element {
	e := c.e
	seg := c.add(kindBox).baseStyle(timeLooks().timeSegmentStyle).Focusable().Role(RoleStepper).control()
	id := seg.id
	if k < 2 {
		// Up and Down move the hours and the minutes by one.
		seg.Step(1)
	}
	seg.Label(func() string {
		m := f.texts()
		switch k {
		case 0:
			return m.Hours()
		case 1:
			return m.Minutes()
		}
		return m.DayPeriod()
	})
	// Named after the field's label too.
	e.x(id).accOf().access = func(an *platform.AccessNode) {
		if gl := e.x(group.id).label; gl != "" {
			an.Label = gl + " " + an.Label
		}
	}
	text := func() string {
		t := tm.Get()
		_, locale := f.get()
		switch k {
		case 0:
			if tf.twelve {
				return f.number(locale, (t.Hour()+11)%12+1, 1)
			}
			return f.number(locale, t.Hour(), 2)
		case 1:
			return f.number(locale, t.Minute(), 2)
		}
		if t.Hour() >= 12 {
			return tf.pm
		}
		return tf.am
	}
	Effect(func() {
		t := tm.Get()
		if e.n(id).flags&flagRemoved != 0 {
			return
		}
		x := e.x(id)
		switch k {
		case 0:
			h, lo, hi := t.Hour(), 0, 23
			if tf.twelve {
				h, lo, hi = (h+11)%12+1, 1, 12
			}
			x.accOf().min, x.accOf().max, x.accOf().now = float64(lo), float64(hi), float64(h)
		case 1:
			x.accOf().min, x.accOf().max, x.accOf().now = 0, 59, float64(t.Minute())
		case 2:
			x.accOf().value = tf.am
			if t.Hour() >= 12 {
				x.accOf().value = tf.pm
			}
		}
		e.mark(id, dirtyAccess)
	})
	seg.Children(func() { Text(text) })
	return seg
}

// timeLayout reads a pattern of hours and minutes of CLDR, as "h:mm a",
// "ah:mm" or "H 'h' mm": the text that separates the hours from the
// minutes, its quotes removed, and whether the half of the day comes
// before the hours.
func timeLayout(pattern string) (sep string, periodFirst bool) {
	// The fields (a letter repeated, outside quotes) and the literal text
	// between them.
	type item struct {
		field byte
		text  string
	}
	var items []item
	var lit strings.Builder
	quoted := false
	for i := 0; i < len(pattern); i++ {
		c := pattern[i]
		switch {
		case c == '\'':
			if i+1 < len(pattern) && pattern[i+1] == '\'' {
				lit.WriteByte('\'')
				i++
			} else {
				quoted = !quoted
			}
		case !quoted && (c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z'):
			items = append(items, item{text: lit.String()})
			lit.Reset()
			for i+1 < len(pattern) && pattern[i+1] == c {
				i++
			}
			items = append(items, item{field: c})
		default:
			lit.WriteByte(c)
		}
	}
	hour, minute, period := -1, -1, -1
	for i, it := range items {
		switch it.field {
		case 'h', 'H', 'k', 'K':
			if hour < 0 {
				hour = i
			}
		case 'm':
			if minute < 0 {
				minute = i
			}
		case 'a', 'b', 'B':
			if period < 0 {
				period = i
			}
		}
	}
	sep = ":"
	if hour >= 0 && minute > hour {
		var b strings.Builder
		for _, it := range items[hour+1 : minute] {
			b.WriteString(it.text)
		}
		sep = b.String()
	}
	return sep, period >= 0 && hour >= 0 && period < hour
}

// startsWith reports whether a name of a half of the day starts with r,
// ignoring case.
func startsWith(name string, r rune) bool {
	first, _ := utf8.DecodeRuneInString(name)
	return r != 0 && unicode.ToLower(first) == unicode.ToLower(r)
}
