package mobile

import (
	"testing"
	"time"

	"github.com/egoist/mygo/i18n"
	"github.com/egoist/mygo/ui"
)

// The wheels choose a day whose midnight the clocks skip, which begins at
// 1:00, and that hour chosen keeps the date.
func TestPickersSkippedMidnight(t *testing.T) {
	loc, err := time.LoadLocation("America/Santiago")
	if err != nil {
		t.Skip(err)
	}
	// The clocks go from 0:00 to 1:00 on September 6.
	want := time.Date(2026, 9, 6, 1, 0, 0, 0, loc)
	v := ui.NewSignal(time.Date(2026, 9, 5, 0, 0, 0, 0, loc))
	tt := ui.NewTester(func() { DatePicker(v) }, 400, 200)
	tt.Focus("Day")
	tt.Key(0, ui.KeyDown)
	if !v.Peek().Equal(want) {
		t.Errorf("down from the 5th: %v, want %v", v.Peek(), want)
	}
	tt.Key(0, ui.KeyDown)
	if d := v.Peek().Day(); d != 7 {
		t.Errorf("down again: %v", v.Peek())
	}

	for _, cycle := range []int{24, 12} {
		v := ui.NewSignal(want)
		tt := ui.NewTester(func() { TimePicker(v) }, 400, 200)
		tt.SetRegion(i18n.Region{Locale: "en-US", HourCycle: cycle})
		tt.Frame()
		tt.Focus("Hour")
		if cycle == 24 {
			tt.Key(0, ui.KeyUp)
		} else {
			for range 11 { // to 12, the last of the wheel
				tt.Key(0, ui.KeyDown)
			}
		}
		if !v.Peek().Equal(want) {
			t.Errorf("%d hours, the hour skipped chosen: %v, want %v", cycle, v.Peek(), want)
		}
	}
}

// The keys go past an hour the clocks skip.
func TestTimePickerPastSkippedHour(t *testing.T) {
	loc, err := time.LoadLocation("America/New_York")
	if err != nil {
		t.Skip(err)
	}
	// The clocks go from 2:00 to 3:00 that night.
	v := ui.NewSignal(time.Date(2026, 3, 8, 1, 30, 0, 0, loc))
	tt := ui.NewTester(func() { TimePicker(v) }, 400, 200)
	tt.SetRegion(i18n.Region{Locale: "en-GB", HourCycle: 24})
	tt.Frame()
	tt.Focus("Hour")
	tt.Key(0, ui.KeyDown)
	tt.Key(0, ui.KeyDown)
	if want := time.Date(2026, 3, 8, 3, 30, 0, 0, loc); !v.Peek().Equal(want) {
		t.Errorf("down twice from 1:30: %v, want %v", v.Peek(), want)
	}
}

// A month whose last day skips midnight keeps its last day in DatePicker.
func TestDatePickerSkippedMidnightMonthEnd(t *testing.T) {
	loc, err := time.LoadLocation("Atlantic/Azores")
	if err != nil {
		t.Skip(err)
	}
	// The clocks go from 0:00 to 1:00 on Sunday, March 31, 2024.
	want := time.Date(2024, 3, 31, 1, 0, 0, 0, loc)
	v := ui.NewSignal(time.Date(2024, 3, 30, 0, 0, 0, 0, loc))
	tt := ui.NewTester(func() { DatePicker(v) }, 400, 200)
	tt.Focus("Day")
	tt.Key(0, ui.KeyDown)
	if !v.Peek().Equal(want) {
		t.Errorf("down from March 30: %v, want %v", v.Peek(), want)
	}
}
