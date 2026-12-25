package chart

import (
	"math"
	"sort"
	"time"
)

// Time maps times from From to To onto the plot, as d3's scaleTime and
// Swift Charts' scales of dates. Its ticks fall on round times of the
// times' location, a second, a quarter of an hour, a day, the first of a
// month, chosen for the span: midnights for a week, months for a year.
//
//	x := chart.NewTime(start, end)
//	ticks := x.Ticks(6)
type Time struct {
	From, To time.Time
	// Format labels the ticks; nil labels each with what changed since
	// a round time of the coarser unit, as d3's multi-scale format:
	// "2026", "Mar", "Mar 5", "14:00", "14:05:30".
	Format func(t time.Time) string
}

// NewTime returns a time scale from from to to.
func NewTime(from, to time.Time) Time { return Time{From: from, To: to} }

// Sub clips spans longer than 292 years. Subtract the seconds before
// converting to float64 so nearby instants stay distinct too.
func elapsedNanos(from, to time.Time) float64 {
	return float64(to.Unix()-from.Unix())*1e9 + float64(to.Nanosecond()-from.Nanosecond())
}

// At returns where t is along the plot.
func (s Time) At(t time.Time) float32 {
	span := elapsedNanos(s.From, s.To)
	if span == 0 {
		return 0.5
	}
	return float32(elapsedNanos(s.From, t) / span)
}

// Span returns the stretch from a to b along the plot.
func (s Time) Span(a, b time.Time) Span { return Span{s.At(a), s.At(b)} }

// Invert returns the time at f along the plot.
func (s Time) Invert(f float32) time.Time {
	// Scale seconds and nanoseconds separately so a long span doesn't
	// round away the fractional second at either end.
	seconds := float64(s.To.Unix() - s.From.Unix())
	whole := int64(float64(f) * seconds)
	frac := math.FMA(float64(f), seconds, -float64(whole))
	ns := frac*1e9 + float64(f)*float64(s.To.Nanosecond()-s.From.Nanosecond())
	return time.Unix(s.From.Unix()+whole, int64(s.From.Nanosecond())+int64(ns)).In(s.From.Location())
}

// unit is a calendar unit of time ticks.
type unit int

const (
	unitMilli unit = iota
	unitSecond
	unitMinute
	unitHour
	unitDay
	unitWeek
	unitMonth
	unitYear
)

// interval is a step of ticks: every n units, about d long.
type interval struct {
	u unit
	n int
	d time.Duration
}

const (
	day   = 24 * time.Hour
	week  = 7 * day
	month = 30 * day
	year  = 365 * day
)

// intervals are d3-time's tick intervals, by their length.
var intervals = []interval{
	{unitSecond, 1, time.Second}, {unitSecond, 5, 5 * time.Second}, {unitSecond, 15, 15 * time.Second}, {unitSecond, 30, 30 * time.Second},
	{unitMinute, 1, time.Minute}, {unitMinute, 5, 5 * time.Minute}, {unitMinute, 15, 15 * time.Minute}, {unitMinute, 30, 30 * time.Minute},
	{unitHour, 1, time.Hour}, {unitHour, 3, 3 * time.Hour}, {unitHour, 6, 6 * time.Hour}, {unitHour, 12, 12 * time.Hour},
	{unitDay, 1, day}, {unitDay, 2, 2 * day},
	{unitWeek, 1, week},
	{unitMonth, 1, month}, {unitMonth, 3, 3 * month},
	{unitYear, 1, year},
}

// tickInterval returns the interval of about count ticks from lo to hi,
// as d3-time's tickInterval: the one closest to the span over count, in
// years beyond them and milliseconds below them.
func tickInterval(lo, hi time.Time, count int) interval {
	// The span in milliseconds, as d3 keeps it: one of centuries is more than
	// a time.Duration holds, and still has an interval.
	target := float64(hi.UnixMilli()-lo.UnixMilli()) * float64(time.Millisecond) / float64(max(1, count))
	i := sort.Search(len(intervals), func(i int) bool { return float64(intervals[i].d) > target })
	switch {
	case i == len(intervals):
		// The years of a year's step count from the epoch, as d3's, and
		// not from the first year of the domain: a 365-day year makes
		// 2019 49.4 of them, and it is the fraction that picks the step.
		from := float64(lo.UnixMilli()) / float64(year.Milliseconds())
		to := float64(hi.UnixMilli()) / float64(year.Milliseconds())
		n := tickStep(from, to, float64(count))
		return interval{unitYear, max(1, int(math.Round(n))), year}
	case i == 0:
		// So do the milliseconds of one, which d3 picks over the times
		// themselves: such a step that would leave fewer than two ticks
		// halves, so a span of no more than a second still has one.
		n := tickStep(float64(lo.UnixMilli()), float64(hi.UnixMilli()), float64(count))
		if !(n > 0) { // no time between them, or of no length
			n = 1
		}
		return interval{unitMilli, max(1, int(math.Round(n))), time.Millisecond}
	}
	if target/float64(intervals[i-1].d) < float64(intervals[i].d)/target {
		return intervals[i-1]
	}
	return intervals[i]
}

// floor returns the latest round time of the interval at or before t, in
// t's location: the field of the unit a multiple of n, as d3-time's every.
func (iv interval) floor(t time.Time) time.Time {
	y, mo, d := t.Date()
	h, mi, s := t.Clock()
	loc := t.Location()
	switch iv.u {
	case unitMilli:
		ms := t.Nanosecond() / 1e6
		return time.Date(y, mo, d, h, mi, s, (ms-ms%iv.n)*1e6, loc)
	case unitSecond:
		return time.Date(y, mo, d, h, mi, s-s%iv.n, 0, loc)
	case unitMinute:
		return time.Date(y, mo, d, h, mi-mi%iv.n, 0, 0, loc)
	case unitHour:
		for p := pastHour(t); p != 0 || t.Hour()%iv.n != 0; p = pastHour(t) {
			if p == 0 {
				p = time.Hour
			}
			t = t.Add(-p)
		}
		return t
	case unitDay:
		return dayStart(y, mo, d-(d-1)%iv.n, loc)
	case unitWeek: // weeks start on Sunday, as d3's timeWeek
		return dayStart(y, mo, d-int(t.Weekday()), loc)
	case unitMonth:
		m := int(mo) - 1
		return dayStart(y, time.Month(m-m%iv.n+1), 1, loc)
	default: // floored, as d3's: the year -500 in steps of 1000 is -1000
		r := y % iv.n
		if r < 0 {
			r += iv.n
		}
		return dayStart(y-r, 1, 1, loc)
	}
}

// pastHour returns how far t is past a whole hour of its clock.
func pastHour(t time.Time) time.Duration {
	_, mi, s := t.Clock()
	return time.Duration(mi)*time.Minute + time.Duration(s)*time.Second + time.Duration(t.Nanosecond())
}

// dayStart returns a day's midnight, or what clocks skip to over it, where
// time.Date may give a time of the day before.
func dayStart(y int, mo time.Month, d int, loc *time.Location) time.Time {
	t := time.Date(y, mo, d, 0, 0, 0, 0, loc)
	ty, tmo, td := t.Date()
	if time.Date(ty, tmo, td, 0, 0, 0, 0, time.UTC).Before(time.Date(y, mo, d, 0, 0, 0, 0, time.UTC)) {
		_, t = t.ZoneBounds()
	}
	return t
}

// next returns the round time of the interval after t, a round time.
func (iv interval) next(t time.Time) time.Time {
	switch iv.u {
	case unitMilli:
		return t.Add(time.Duration(iv.n) * time.Millisecond)
	case unitSecond, unitMinute:
		return t.Add(iv.d)
	case unitHour: // by the hours that pass, as clocks may skip the next
		for {
			t = t.Add(time.Hour - pastHour(t))
			if pastHour(t) == 0 && t.Hour()%iv.n == 0 {
				return t
			}
		}
	case unitDay:
		y, mo, d := t.Date()
		n := dayStart(y, mo, d+iv.n, t.Location())
		if n.Month() != mo { // days of a month count from its first
			n = dayStart(n.Year(), n.Month(), 1, t.Location())
		}
		return n
	case unitWeek:
		y, mo, d := t.Date()
		return dayStart(y, mo, d+7*iv.n, t.Location())
	case unitMonth:
		y, mo, _ := t.Date()
		return dayStart(y, mo+time.Month(iv.n), 1, t.Location())
	default:
		return dayStart(t.Year()+iv.n, 1, 1, t.Location())
	}
}

// ceil returns the earliest round time of the interval at or after t.
func (iv interval) ceil(t time.Time) time.Time {
	f := iv.floor(t)
	if f.Equal(t) {
		return t
	}
	return iv.next(f)
}

// Nice extends the domain to round times, as Linear.Nice extends it to round
// values: the start goes back to the first round time of the interval of
// about count ticks and the end forward to the next, so the plot begins and
// ends on a midnight, an hour, the first of a month, whichever the span
// calls for:
//
//	x := chart.NewTime(start, end).Nice(6)
//
// It rounds once, as d3's does, so the niced domain's Ticks can step
// coarser and leave its ends unmarked, mostly for a count of one or two.
// A domain of no time, or a count of no ticks, is unchanged.
func (s Time) Nice(count int) Time {
	if count <= 0 {
		return s
	}
	lo, hi := s.From, s.To
	reverse := hi.Before(lo)
	if reverse {
		lo, hi = hi, lo
	}
	if !lo.Before(hi) {
		return s
	}
	iv := tickInterval(lo, hi, count)
	lo, hi = iv.floor(lo), iv.ceil(hi)
	if reverse {
		lo, hi = hi, lo
	}
	s.From, s.To = lo, hi
	return s
}

// Ticks returns about count round times within the domain.
func (s Time) Ticks(count int) []Tick {
	lo, hi := s.From, s.To
	if hi.Before(lo) {
		lo, hi = hi, lo
	}
	if count <= 0 || !lo.Before(hi) {
		return nil
	}
	iv := tickInterval(lo, hi, count)
	format := s.Format
	if format == nil {
		format = formatTime
	}
	var out []Tick
	t := iv.floor(lo)
	for !t.After(hi) && len(out) < 1000 {
		if !t.Before(lo) {
			out = append(out, Tick{At: s.At(t), Value: float64(t.UnixMilli()), Label: format(t)})
		}
		t = iv.next(t)
	}
	if s.To.Before(s.From) {
		for i, j := 0, len(out)-1; i < j; i, j = i+1, j-1 {
			out[i], out[j] = out[j], out[i]
		}
	}
	return out
}

// formatTime labels a tick with the finest unit it is not round in, as
// d3's multi-scale time format.
func formatTime(t time.Time) string {
	_, mo, d := t.Date()
	h, mi, s := t.Clock()
	switch {
	case t.Nanosecond() != 0:
		return t.Format(".000")
	case s != 0:
		return t.Format(":05")
	case mi != 0:
		return t.Format("15:04")
	case h != 0:
		return t.Format("15:00")
	case d != 1:
		return t.Format("Jan 2")
	case mo != 1:
		return t.Format("Jan")
	}
	return t.Format("2006")
}
