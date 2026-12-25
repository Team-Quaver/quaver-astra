package ui

import (
	"sync"
	"time"

	"github.com/egoist/mygo/i18n"
	"github.com/egoist/mygo/internal/civil"
	"github.com/egoist/mygo/internal/l10n"
)

// Dates and times in the user's regional formats, and MyGo's own strings
// in the window's language, for the controls that show them (Calendar,
// DateInput, TimeInput, ColorPicker, FindBar). Only they reach this file:
// the engine tells it of changes of the language and the formats through
// a function the first of them sets (engine.localeChanged).

// formats is a window's regional formats as the controls use them, which
// bindings follow as the language or the formats change.
type formats struct {
	e   *engine
	ver *Signal[int]
	// The formats worked out for the last version.
	at     int
	sys    i18n.Region // the system's, as Context.Region last gave it
	region i18n.Region
	locale string
	cache  map[fmtKey]string
}

// fmtKey is a string the controls format, by locale, kind and value.
type fmtKey struct {
	locale string
	kind   uint8
	v      int64
}

// The kinds of fmtKey.
const (
	fmtMonthYear  uint8 = iota // a calendar's title: the month v of year*12
	fmtDay                     // a calendar's day: v days after 1970-01-01
	fmtShortDate               // a date field's date: as fmtDay
	fmtTwoDigits               // a number of two digits at least
	fmtNumber                  // a number
	fmtColorValue              // a color picker's saturation*1000+brightness, in percents
	fmtColorName               // the name of a color picker's swatch v
)

// formatsOf returns the window's formats, made on first use.
func (c *Context) formatsOf() *formats {
	e := c.e
	if e.fmts == nil {
		f := &formats{e: e, ver: NewSignal(0), at: -1}
		e.fmts = f
		e.localeChanged = func() { f.ver.Update(func(v int) int { return v + 1 }) }
	}
	return e.fmts
}

// get returns the regional formats the controls write dates and times in,
// and the locale that puts them together with the window's language
// (Region.FormatLocale); a binding reading it follows them. Where the
// system says nothing of them, as for a Tester's, they are those CLDR
// gives the language.
func (f *formats) get() (i18n.Region, string) {
	c := &Context{e: f.e}
	sys := c.Region().Get()
	v := f.ver.Get()
	if v == f.at && sys == f.sys {
		return f.region, f.locale
	}
	f.sys = sys
	lang := c.Locale()
	if lang == "" {
		lang = "en"
	}
	r := sys
	if r.HourCycle != 12 && r.HourCycle != 24 {
		r = i18n.RegionFor(lang)
		r.Locale = ""
	}
	f.at, f.region, f.locale = v, r, r.FormatLocale(lang)
	return f.region, f.locale
}

// lang returns the window's language, for MyGo's own strings; a binding
// reading it follows it.
func (f *formats) texts() l10n.Messages {
	f.ver.Get()
	return l10n.In((&Context{e: f.e}).Locale())
}

// formatted returns the string of key, formatting it with make once: the
// controls write the same dates and numbers again and again.
func (f *formats) formatted(key fmtKey, make func() string) string {
	if s, ok := f.cache[key]; ok {
		return s
	}
	if f.cache == nil || len(f.cache) >= 1024 {
		f.cache = map[fmtKey]string{}
	}
	s := make()
	f.cache[key] = s
	return s
}

// number returns n in the locale's digits, with min digits at least and
// without grouping.
func (f *formats) number(locale string, n, min int) string {
	kind := fmtNumber
	if min == 2 {
		kind = fmtTwoDigits
	}
	return f.formatted(fmtKey{locale, kind, int64(n)}, func() string {
		return i18n.FormatNumber(locale, n, i18n.NumberOptions{NoGrouping: true, MinIntegerDigits: min})
	})
}

// dayNumber returns the days from 1970-01-01 to the date of t.
func dayNumber(t time.Time) int64 {
	y, m, d := t.Date()
	return time.Date(y, m, d, 0, 0, 0, 0, time.UTC).Unix() / 86400
}

// dayOf returns the date of a day number, at midnight UTC.
func dayOf(n int64) time.Time { return time.Unix(n*86400, 0).UTC() }

// sameDay reports whether a and b fall on the same day.
func sameDay(a, b time.Time) bool { return dayNumber(a) == dayNumber(b) }

// withDay returns t on the day d, keeping its time of day, unless the
// clocks skip it that day (civil.Time), and location.
func withDay(t, d time.Time) time.Time {
	y, m, day := d.Date()
	h, mi, s := t.Clock()
	return civil.Time(y, m, day, h, mi, s, t.Nanosecond(), t.Location())
}

// lazy is a value made once, as it is first asked for: the looks of
// widgets that package-level values would make in every app's init.
type lazy[T any] struct {
	once sync.Once
	v    T
}

// get returns the value, made with make the first time.
func (l *lazy[T]) get(make func() T) *T {
	l.once.Do(func() { l.v = make() })
	return &l.v
}
