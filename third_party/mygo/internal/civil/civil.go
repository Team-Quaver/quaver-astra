// Package civil makes times of the dates and the hours a user chooses.
package civil

import "time"

// Time returns time.Date's time, but on the date asked for where the
// clocks skip that time of day by going forward at midnight, as in Chile:
// time.Date gives the evening before, 23:00 for 0:00, and Time as long
// after the change, 1:00. The date must exist: not April 31.
func Time(year int, month time.Month, day, hour, min, sec, nsec int, loc *time.Location) time.Time {
	t := time.Date(year, month, day, hour, min, sec, nsec, loc)
	y, m, d := t.Date()
	if !time.Date(y, m, d, 0, 0, 0, 0, time.UTC).Before(time.Date(year, month, day, 0, 0, 0, 0, time.UTC)) {
		return t
	}
	_, change := t.ZoneBounds()
	if change.IsZero() {
		return t
	}
	_, before := t.Zone()
	_, after := change.Zone()
	return t.Add(time.Duration(after-before) * time.Second)
}
