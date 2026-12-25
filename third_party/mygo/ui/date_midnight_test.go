package ui

import (
	"testing"
	"time"

	"github.com/egoist/mygo/i18n"
)

// santiago returns the zone whose clocks go from 0:00 to 1:00 on
// September 6, 2026: time.Date takes that midnight for 23:00 the day
// before.
func santiago(t *testing.T) *time.Location {
	t.Helper()
	loc, err := time.LoadLocation("America/Santiago")
	if err != nil {
		t.Skip(err)
	}
	return loc
}

// A day whose midnight the clocks skip is chosen as any other, by a click
// and by the keys, and begins at 1:00.
func TestCalendarSkippedMidnight(t *testing.T) {
	loc := santiago(t)
	day := func(d int) time.Time { return time.Date(2026, 9, d, 0, 0, 0, 0, loc) }
	want := time.Date(2026, 9, 6, 1, 0, 0, 0, loc)
	date := NewSignal(day(2))
	tt := NewTester(func() { Calendar(date).Label("Day") }, 400, 400)
	tt.Click("September 6, 2026")
	if !date.Peek().Equal(want) {
		t.Errorf("a click on the 6th chose %v", date.Peek())
	}
	for _, c := range []struct {
		what string
		from time.Time
		key  Key
	}{
		{"Right", day(5), KeyRight},
		{"Left", day(7), KeyLeft},
		{"Down", time.Date(2026, 8, 30, 0, 0, 0, 0, loc), KeyDown},
		{"Up", day(13), KeyUp},
		{"Page Down", time.Date(2026, 8, 6, 0, 0, 0, 0, loc), KeyPageDown},
		{"Page Up", time.Date(2026, 10, 6, 0, 0, 0, 0, loc), KeyPageUp},
	} {
		date.Set(c.from)
		tt.Frame()
		tt.Focus("Day")
		tt.Key(0, c.key)
		if !date.Peek().Equal(want) {
			t.Errorf("%s from %v chose %v", c.what, c.from, date.Peek())
		}
	}
}

func TestRangeCalendarSkippedMidnight(t *testing.T) {
	loc := santiago(t)
	r := NewSignal(DateRange{Start: time.Date(2026, 9, 1, 0, 0, 0, 0, loc), End: time.Date(2026, 9, 2, 0, 0, 0, 0, loc)})
	tt := NewTester(func() { RangeCalendar(r) }, 400, 400)
	tt.Click("September 6, 2026")
	tt.Click("September 8, 2026")
	if got := r.Peek(); got.Start.Day() != 6 || got.End.Day() != 8 {
		t.Errorf("the 6th to the 8th chose %v to %v", got.Start, got.End)
	}
}

// Typing the hour the clocks skip keeps the date.
func TestTimeInputSkippedMidnight(t *testing.T) {
	loc := santiago(t)
	at := NewSignal(time.Date(2026, 9, 6, 9, 0, 0, 0, loc))
	tt := NewTester(func() { TimeInput(at) }, 300, 100)
	tt.SetRegion(i18n.Region{Locale: "en-GB", FirstWeekday: time.Monday, HourCycle: 24})
	tt.Click("09")
	tt.Key(0, Key0)
	if want := time.Date(2026, 9, 6, 1, 0, 0, 0, loc); !at.Peek().Equal(want) {
		t.Errorf("0 typed in the hours: %v, want %v", at.Peek(), want)
	}
	tt.Key(0, Key8)
	if want := time.Date(2026, 9, 6, 8, 0, 0, 0, loc); !at.Peek().Equal(want) {
		t.Errorf("08 typed in the hours: %v, want %v", at.Peek(), want)
	}
}
