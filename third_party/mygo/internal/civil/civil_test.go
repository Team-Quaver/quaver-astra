package civil

import (
	"testing"
	"time"
)

// Every date of years with clocks going forward at midnight, and at other
// hours, keeps its date, and its hour where the clocks do not skip it.
func TestTime(t *testing.T) {
	for _, zone := range []string{"America/Santiago", "America/Havana", "Atlantic/Azores", "Africa/Cairo", "America/New_York", "Australia/Lord_Howe", "UTC"} {
		loc, err := time.LoadLocation(zone)
		if err != nil {
			t.Skip(err)
		}
		for n := range 3 * 365 {
			y, m, d := time.Date(2025, 1, 1+n, 0, 0, 0, 0, time.UTC).Date()
			for _, clock := range [][2]int{{0, 0}, {0, 30}, {1, 0}, {2, 15}, {12, 0}, {23, 59}} {
				got := Time(y, m, d, clock[0], clock[1], 5, 7, loc)
				if gy, gm, gd := got.Date(); gy != y || gm != m || gd != d {
					t.Errorf("%s: %d-%d-%d %v is %v", zone, y, m, d, clock, got)
				}
				std := time.Date(y, m, d, clock[0], clock[1], 5, 7, loc)
				if std.Hour() == clock[0] && std.Minute() == clock[1] && !got.Equal(std) {
					t.Errorf("%s: %v, want %v", zone, got, std)
				}
			}
		}
	}
	loc, err := time.LoadLocation("America/Santiago")
	if err != nil {
		t.Skip(err)
	}
	if got, want := Time(2026, 9, 6, 0, 30, 0, 0, loc), time.Date(2026, 9, 6, 1, 30, 0, 0, loc); !got.Equal(want) {
		t.Errorf("0:30 is %v, want %v", got, want)
	}
}
