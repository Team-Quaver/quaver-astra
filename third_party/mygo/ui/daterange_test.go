package ui

import (
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/i18n"
	"github.com/egoist/mygo/internal/platform"
)

// localDay returns the date of y-m-d at midnight local time, as a range chosen
// anew starts and ends.
func localDay(y int, m time.Month, d int) time.Time {
	return time.Date(y, m, d, 0, 0, 0, 0, time.Local)
}

// checkedDays returns the days of October 2026 shown checked.
func checkedDays(tt *Tester) []int {
	var days []int
	for d := 1; d <= 31; d++ {
		if tt.Checked(time.Date(2026, 10, d, 0, 0, 0, 0, time.UTC).Format("January 2, 2006")) {
			days = append(days, d)
		}
	}
	return days
}

func sameInts(a []int, b ...int) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func TestRangeCalendar(t *testing.T) {
	stay := NewSignal(DateRange{})
	var changed *int
	var chosen []DateRange
	tt := NewTester(func() {
		changed = changes(stay)
		RangeCalendar(stay).OnChoose(func(r DateRange) { chosen = append(chosen, r) }).Label("Stay")
	}, 400, 400)
	tt.Advance(0)
	// The Tester's clock starts in 2026; go to October.
	stay.Set(DateRange{Start: localDay(2026, 10, 1), End: localDay(2026, 10, 1)})
	tt.Frame()
	*changed, chosen = 0, nil
	tt.UseScreenReader()
	tt.Announcements()

	// A first click begins the range, the pointer shows where it would end.
	tt.Click("October 20, 2026")
	if *changed != 0 || !sameInts(checkedDays(tt), 20) {
		t.Fatalf("a first click: %d changes, checked %v", *changed, checkedDays(tt))
	}
	tt.Hover("October 23, 2026")
	if !sameInts(checkedDays(tt), 20, 21, 22, 23) {
		t.Fatalf("hovering the 23rd: checked %v", checkedDays(tt))
	}
	// Picked before the first, the range turns around.
	tt.Hover("October 12, 2026")
	tt.Click("October 12, 2026")
	want := DateRange{Start: localDay(2026, 10, 12), End: localDay(2026, 10, 20)}
	if stay.Peek() != want || *changed != 1 || len(chosen) != 1 || chosen[0] != want {
		t.Fatalf("a second click on the 12th: %+v (%d changes, chosen %v)", stay.Peek(), *changed, chosen)
	}
	if got := checkedDays(tt); len(got) != 9 || got[0] != 12 || got[8] != 20 {
		t.Fatalf("the range checks %v", got)
	}
	// Screen readers hear the range chosen.
	tt.Frame()
	said := strings.Join(tt.Announcements(), "|")
	if wantSaid := "Selected range: " + i18n.FormatDateRange("en", dayOf(dayNumber(want.Start)), dayOf(dayNumber(want.End)), i18n.DateOptions{Skeleton: "yMMMMd"}); said != wantSaid {
		t.Errorf("announced %q, not %q", said, wantSaid)
	}
	if !strings.Contains(said, "October 12") || !strings.Contains(said, "20, 2026") {
		t.Errorf("announced %q", said)
	}
	// A range begun the pointer leaves keeps where the pointer left it.
	tt.Click("October 5, 2026")
	if !sameInts(checkedDays(tt), 5) {
		t.Fatalf("a new range begun shows %v", checkedDays(tt))
	}
}

func TestRangeCalendarKeys(t *testing.T) {
	r := NewSignal(DateRange{Start: localDay(2026, 10, 14), End: localDay(2026, 10, 16)})
	var changed *int
	tt := NewTester(func() {
		changed = changes(r)
		RangeCalendar(r).Label("Report")
	}, 400, 400)
	tree := accessOn(tt)
	group := accessNode(t, tree, RoleGroup, "Report")
	accessNode(t, tree, RoleTable, "October 2026")
	day := accessNode(t, tree, RoleButton, "October 15, 2026")
	if day.States&platform.AccessChecked == 0 || day.Description != "Choose the first day of the range" {
		t.Fatalf("a day of the range: %+v", day)
	}
	tt.Focus("Report")
	if !focusedRole(tt, RoleButton, "October 14, 2026") {
		t.Fatalf("the focus is not on the range's first day: %+v", group)
	}
	// Enter begins, the arrows extend, Escape drops what was begun.
	tt.Key(0, KeyEnter)
	tt.Key(0, KeyRight)
	tt.Key(0, KeyDown)
	if !sameInts(checkedDays(tt), 14, 15, 16, 17, 18, 19, 20, 21, 22) || *changed != 0 {
		t.Fatalf("Enter, Right and Down: checked %v (%d changes)", checkedDays(tt), *changed)
	}
	if n := accessNode(t, tt.accessTree(), RoleButton, "October 22, 2026"); n.Description != "Choose the last day of the range" {
		t.Errorf("a day while a range is begun: %+v", n)
	}
	tt.Key(0, KeyEscape)
	if !sameInts(checkedDays(tt), 14, 15, 16) || *changed != 0 {
		t.Fatalf("Escape: checked %v (%d changes)", checkedDays(tt), *changed)
	}
	// Space begins and ends, backwards from the cursor.
	tt.Key(0, KeySpace)
	tt.Key(0, KeyHome)
	tt.Key(0, KeyEnter)
	if want := (DateRange{Start: localDay(2026, 10, 1), End: localDay(2026, 10, 22)}); r.Peek() != want || *changed != 1 {
		t.Fatalf("Space on the 22nd, Home, Enter: %+v (%d changes)", r.Peek(), *changed)
	}
	if !focusedRole(tt, RoleButton, "October 1, 2026") {
		t.Error("the cursor left the day it chose")
	}
	// The cursor stays on the day that ended the range, not its first.
	tt.Key(0, KeyEnter)
	tt.Key(0, KeyEnd)
	tt.Key(0, KeyEnter)
	if want := (DateRange{Start: localDay(2026, 10, 1), End: localDay(2026, 10, 31)}); r.Peek() != want || *changed != 2 {
		t.Fatalf("Enter on the 1st, End, Enter: %+v (%d changes)", r.Peek(), *changed)
	}
	if !focusedRole(tt, RoleButton, "October 31, 2026") {
		t.Error("the cursor went back to the range's first day")
	}
	// Page Down goes by months, with Shift by years.
	tt.Key(0, KeyPageDown)
	if !tt.HasText("November 2026") || !focusedRole(tt, RoleButton, "November 30, 2026") {
		t.Fatalf("Page Down: %q", tt.Texts())
	}
	tt.Key(Shift, KeyPageDown)
	if !tt.HasText("November 2027") {
		t.Fatalf("Shift+Page Down: %q", tt.Texts())
	}
	tt.Key(Shift, KeyPageUp)
	tt.Key(0, KeyPageUp)
	if !tt.HasText("October 2026") {
		t.Fatalf("back: %q", tt.Texts())
	}
	// Escape with no range begun is not the calendar's.
	if tt.Key(0, KeyEscape); *changed != 2 {
		t.Errorf("Escape changed the range")
	}
}

// The days of the months around are not shown: each day once, in its
// month, and a range's band ends with the month.
func TestRangeCalendarMonths(t *testing.T) {
	r := NewSignal(DateRange{Start: localDay(2026, 10, 30), End: localDay(2026, 11, 2)})
	tt := NewTester(func() {
		RangeCalendar(r).Months(2).Label("Trip")
	}, 600, 400)
	if !tt.HasText("October 2026") || !tt.HasText("November 2026") {
		t.Fatalf("two months show %q", tt.Texts())
	}
	tree := accessOn(tt)
	n := 0
	for _, node := range tree.Nodes {
		if node.Label == "November 1, 2026" {
			n++
			if node.States&platform.AccessChecked == 0 {
				t.Errorf("November 1 is not in the range: %+v", node)
			}
		}
	}
	if n != 1 {
		t.Errorf("November 1 shows %d times", n)
	}
	// Each month is a table.
	accessNode(t, tree, RoleTable, "October 2026")
	accessNode(t, tree, RoleTable, "November 2026")
	// The buttons turn two months, the cursor with them.
	tt.Click("Next month")
	if !tt.HasText("December 2026") || !tt.HasText("January 2027") || tt.HasText("November 2026") {
		t.Fatalf("Next month shows %q", tt.Texts())
	}
	if g := accessNode(t, tt.accessTree(), RoleGroup, "Trip"); g.Label != "Trip" {
		t.Error(g)
	}
	tt.Click("Previous month")
	tt.Click("Previous month")
	if !tt.HasText("August 2026") || !tt.HasText("September 2026") {
		t.Fatalf("Previous month twice shows %q", tt.Texts())
	}
	// The keys turn the page as the cursor leaves it: before, its month
	// is the last shown; after, the first.
	tt.Focus("Trip")
	if !focusedRole(tt, RoleButton, "August 30, 2026") {
		t.Fatalf("the cursor is not two pages back")
	}
	tt.Key(0, KeyPageUp)
	if !tt.HasText("June 2026") || !tt.HasText("July 2026") || !focusedRole(tt, RoleButton, "July 30, 2026") {
		t.Fatalf("Page Up before the first month shows %q", tt.Texts())
	}
	tt.Key(0, KeyPageDown)
	tt.Key(0, KeyPageDown)
	if !tt.HasText("August 2026") || !tt.HasText("September 2026") || !focusedRole(tt, RoleButton, "September 30, 2026") {
		t.Fatalf("Page Down after the last month shows %q", tt.Texts())
	}
	// The app's range brings its months back.
	r.Set(DateRange{Start: localDay(2027, 2, 27), End: localDay(2027, 3, 2)})
	tt.Frame()
	if !tt.HasText("February 2027") || !tt.HasText("March 2027") {
		t.Fatalf("a range the app set shows %q", tt.Texts())
	}
	// Unlabeled, the group is named by its months.
	tt2 := NewTester(func() { RangeCalendar(r).Months(2) }, 600, 400)
	want := i18n.FormatDateRange("en", time.Date(2027, 2, 1, 0, 0, 0, 0, time.UTC), time.Date(2027, 3, 1, 0, 0, 0, 0, time.UTC), i18n.DateOptions{Skeleton: "yMMMM"})
	accessNode(t, accessOn(tt2), RoleGroup, want)
}

// The weeks start on the regional formats' first weekday, and right to
// left the arrows run from the right.
func TestRangeCalendarRegionAndDirection(t *testing.T) {
	r := NewSignal(DateRange{Start: localDay(2026, 10, 14), End: localDay(2026, 10, 14)})
	tt := NewTester(func() { RangeCalendar(r).Label("Report") }, 400, 400)
	for _, c := range []struct {
		region i18n.Region
		first  string
	}{
		{i18n.Region{Locale: "en-US", FirstWeekday: time.Sunday, HourCycle: 12}, "Su"},
		{i18n.Region{Locale: "en-GB", FirstWeekday: time.Monday, HourCycle: 24}, "Mo"},
		{i18n.Region{Locale: "en-AE", FirstWeekday: time.Saturday, HourCycle: 12}, "Sa"},
	} {
		tt.SetRegion(c.region)
		var heads []string
		for _, n := range accessOn(tt).Nodes {
			if n.Role == RoleColumnHeader {
				heads = append(heads, n.Label)
			}
		}
		if len(heads) != 7 || heads[0] != c.first {
			t.Errorf("%s: the weekdays %q", c.region.Locale, heads)
		}
	}
	tt.SetDirection(RightToLeft)
	tt.Focus("Report")
	tt.Key(0, KeyEnter)
	tt.Key(0, KeyLeft)
	tt.Key(0, KeyEnter)
	if want := (DateRange{Start: localDay(2026, 10, 14), End: localDay(2026, 10, 15)}); r.Peek() != want {
		t.Errorf("Left right to left: %+v", r.Peek())
	}
}

// The days chosen keep the times of day and the locations of the range
// before, over a change of the clocks.
func TestRangeCalendarKeepsTimes(t *testing.T) {
	ny, err := time.LoadLocation("America/New_York")
	if err != nil {
		t.Skip(err)
	}
	r := NewSignal(DateRange{Start: time.Date(2026, 3, 2, 9, 0, 0, 0, ny), End: time.Date(2026, 3, 4, 17, 30, 0, 0, ny)})
	tt := NewTester(func() { RangeCalendar(r) }, 400, 400)
	// The clocks go forward on March 8.
	tt.Click("March 7, 2026")
	tt.Click("March 9, 2026")
	want := DateRange{Start: time.Date(2026, 3, 7, 9, 0, 0, 0, ny), End: time.Date(2026, 3, 9, 17, 30, 0, 0, ny)}
	if !r.Peek().Start.Equal(want.Start) || !r.Peek().End.Equal(want.End) || r.Peek().End.Location() != ny {
		t.Fatalf("%+v, not %+v", r.Peek(), want)
	}
	if !r.Peek().Contains(time.Date(2026, 3, 8, 2, 30, 0, 0, ny)) || !r.Peek().Contains(time.Date(2026, 3, 9, 23, 59, 0, 0, ny)) ||
		r.Peek().Contains(time.Date(2026, 3, 10, 0, 0, 0, 0, ny)) || r.Peek().Contains(time.Date(2026, 3, 6, 23, 59, 0, 0, ny)) {
		t.Error("Contains")
	}
}

func TestDateRange(t *testing.T) {
	a, b := localDay(2026, 1, 31), localDay(2026, 2, 2)
	for _, c := range []struct {
		r    DateRange
		t    time.Time
		want bool
	}{
		{DateRange{}, a, false},
		{DateRange{Start: a, End: b}, localDay(2026, 2, 1), true},
		{DateRange{Start: b, End: a}, localDay(2026, 2, 1), true},
		{DateRange{Start: a}, a.Add(23 * time.Hour), true},
		{DateRange{End: b}, a, false},
	} {
		if got := c.r.Contains(c.t); got != c.want {
			t.Errorf("%+v contains %v: %v", c.r, c.t, got)
		}
	}
	if !(DateRange{}).IsZero() || (DateRange{End: b}).IsZero() {
		t.Error("IsZero")
	}
}

func TestDateRangeInput(t *testing.T) {
	r := NewSignal(DateRange{})
	tt := NewTester(func() {
		Field("Orders", func() { DateRangeInput(r) })
	}, 700, 500)
	tt.SetRegion(i18n.Region{Locale: "en-US", FirstWeekday: time.Sunday, HourCycle: 12})
	if !tt.HasText("Choose dates") {
		t.Fatalf("shows %q", tt.Texts())
	}
	tree := accessOn(tt)
	if n := accessNode(t, tree, RolePopUpButton, "Orders"); n.Value != "" || n.States&platform.AccessExpanded != 0 {
		t.Fatalf("the input: %+v", n)
	}
	r.Set(DateRange{Start: localDay(2026, 10, 3), End: localDay(2026, 10, 10)})
	tt.Frame()
	text := i18n.FormatDateRange("en-US", time.Date(2026, 10, 3, 0, 0, 0, 0, time.UTC), time.Date(2026, 10, 10, 0, 0, 0, 0, time.UTC), i18n.DateOptions{Skeleton: "yMd"})
	if !tt.HasText(text) || !strings.Contains(text, "10/3/2026") || !strings.Contains(text, "10/10/2026") {
		t.Fatalf("shows %q, not %q", tt.Texts(), text)
	}
	if n := accessNode(t, tt.accessTree(), RolePopUpButton, "Orders"); n.Value != text {
		t.Fatalf("the input's value: %+v", n)
	}
	// Two months open, the focus on the range's first day.
	tt.Click(text)
	if !tt.HasText("October 2026") || !tt.HasText("November 2026") || !focusedRole(tt, RoleButton, "October 3, 2026") {
		t.Fatalf("the calendar did not open on the range: %q", tt.Texts())
	}
	// Escape drops a range begun, then closes.
	tt.Key(0, KeyEnter)
	tt.Key(0, KeyEscape)
	if !tt.HasText("October 2026") {
		t.Fatal("Escape with a range begun closed the calendar")
	}
	tt.Key(0, KeyEscape)
	if tt.HasText("October 2026") {
		t.Fatal("a second Escape left the calendar open")
	}
	// Down opens it; a range picked over the months closes it.
	tt.Key(0, KeyDown)
	tt.Click("October 28, 2026")
	tt.Click("November 4, 2026")
	if tt.HasText("October 2026") || r.Peek() != (DateRange{Start: localDay(2026, 10, 28), End: localDay(2026, 11, 4)}) {
		t.Fatalf("picking a range: %+v, %q", r.Peek(), tt.Texts())
	}
	if !tt.HasText("10/28/2026") || !focusedRole(tt, RolePopUpButton, "Orders") {
		t.Errorf("after picking: %q", tt.Texts())
	}
	tt.SetRegion(i18n.Region{Locale: "en-GB", FirstWeekday: time.Monday, HourCycle: 24})
	if !tt.HasText("28/10/2026") {
		t.Errorf("in British formats: %q", tt.Texts())
	}
}

// Shift and Page Up or Page Down go by years in a calendar too, February
// 29 to February 28.
func TestCalendarYears(t *testing.T) {
	day := NewSignal(time.Date(2028, 2, 29, 0, 0, 0, 0, time.UTC))
	tt := NewTester(func() { Calendar(day).Label("Day") }, 400, 400)
	tt.Focus("Day")
	tt.Key(Shift, KeyPageDown)
	if got := day.Peek().Format("2006-01-02"); got != "2029-02-28" {
		t.Errorf("Shift+Page Down from a leap day: %s", got)
	}
	tt.Key(Shift, KeyPageUp)
	if got := day.Peek().Format("2006-01-02"); got != "2028-02-28" {
		t.Errorf("Shift+Page Up: %s", got)
	}
}
