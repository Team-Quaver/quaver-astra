package ui

import (
	"slices"
	"testing"
	"time"

	"github.com/egoist/mygo/i18n"
	"github.com/egoist/mygo/internal/l10n"
	"github.com/egoist/mygo/internal/platform"
)

// changes counts the values a signal takes after the first.
func changes[T comparable](s *Signal[T]) *int {
	n := new(int)
	*n = -1
	Watch(s.Get, func(T, T) { *n++ })
	return n
}

func TestCalendar(t *testing.T) {
	day := NewSignal(time.Date(2026, 10, 15, 9, 41, 0, 0, time.UTC))
	var changed *int
	tt := NewTester(func() {
		changed = changes(day)
		Calendar(day)
	}, 400, 400)
	tt.Click("October 20, 2026")
	if d := day.Peek(); !sameDay(d, time.Date(2026, 10, 20, 0, 0, 0, 0, time.UTC)) || d.Hour() != 9 || *changed != 1 {
		t.Fatalf("a click: %v (%d changes)", d, *changed)
	}
	// The arrows choose as they move.
	for _, step := range []struct {
		key  Key
		want string
	}{{KeyRight, "2026-10-21"}, {KeyDown, "2026-10-28"}, {KeyEnd, "2026-10-31"}, {KeyHome, "2026-10-01"}, {KeyPageDown, "2026-11-01"}, {KeyLeft, "2026-10-31"}} {
		tt.Key(0, step.key)
		if got := day.Peek().Format("2006-01-02"); got != step.want {
			t.Fatalf("%v: %s, not %s", step.key, got, step.want)
		}
	}
	if !tt.HasText("October 2026") {
		t.Error("the calendar does not follow the day into its month")
	}
	// Assistive technology reads the day chosen.
	tree := accessOn(tt)
	if n := accessNode(t, tree, RoleButton, "October 31, 2026"); tree.Focus != n.ID || n.States&platform.AccessChecked == 0 {
		t.Errorf("the focus on %d, the day %+v", tree.Focus, n)
	}
}

func TestCalendarBrowse(t *testing.T) {
	date := NewSignal(time.Date(2026, 10, 29, 9, 41, 0, 0, time.UTC))
	var changed *int
	chosen := 0
	tt := NewTester(func() {
		changed = changes(date)
		Calendar(date).Browse().OnChoose(func(time.Time) { chosen++ })
	}, 400, 400)
	if err := tt.Click("Next month"); err != nil {
		t.Fatal(err)
	}
	if d := date.Peek(); *changed != 0 || d.Day() != 29 || d.Month() != time.October {
		t.Fatalf("paging to the next month chose %s (%d changes)", d.Format("2006-01-02"), *changed)
	}
	if !tt.HasText("November 2026") {
		t.Fatalf("Next month shows %q", shownTexts(tt))
	}
	// A click chooses.
	if err := tt.Click("November 12, 2026"); err != nil {
		t.Fatal(err)
	}
	if want := time.Date(2026, 11, 12, 9, 41, 0, 0, time.UTC); !date.Peek().Equal(want) || *changed != 1 || chosen != 1 {
		t.Fatalf("a click on the 12th: %v (%d changes, %d chosen)", date.Peek(), *changed, chosen)
	}
	// The keys move without choosing, Enter chooses.
	for _, key := range []Key{KeyPageDown, KeyRight, KeyEnd, KeyHome, KeyDown} {
		tt.Key(0, key)
	}
	if *changed != 1 || !sameDay(date.Peek(), time.Date(2026, 11, 12, 0, 0, 0, 0, time.UTC)) {
		t.Fatalf("Page Down and the arrows chose %v (%d changes)", date.Peek(), *changed)
	}
	if !tt.HasText("December 2026") {
		t.Fatalf("Page Down shows %q", shownTexts(tt))
	}
	// Assistive technology reads the day under the keys, the day chosen
	// marked so.
	tree := accessOn(tt)
	if n := accessNode(t, tree, RoleButton, "December 8, 2026"); tree.Focus != n.ID || n.States&platform.AccessChecked != 0 {
		t.Errorf("the focus on %d, the day %+v", tree.Focus, n)
	}
	tt.Key(0, KeyPageUp)
	if n := accessNode(t, tt.accessTree(), RoleButton, "November 12, 2026"); n.States&platform.AccessChecked == 0 {
		t.Errorf("the day chosen %+v", n)
	}
	tt.Key(0, KeyEnter)
	if want := time.Date(2026, 11, 8, 9, 41, 0, 0, time.UTC); !date.Peek().Equal(want) || *changed != 2 || chosen != 2 {
		t.Fatalf("Enter on the 8th: %v (%d changes)", date.Peek(), *changed)
	}
	// The calendar goes to a date the app sets.
	tt.Key(0, KeyPageDown)
	date.Set(time.Date(2027, 3, 3, 9, 41, 0, 0, time.UTC))
	tt.Frame()
	if !tt.HasText("March 2027") || *changed != 3 {
		t.Fatalf("a date the app set shows %q (%d changes)", shownTexts(tt), *changed)
	}
	tt.Key(0, KeyRight)
	tt.Key(0, KeySpace)
	if want := time.Date(2027, 3, 4, 9, 41, 0, 0, time.UTC); !date.Peek().Equal(want) || *changed != 4 {
		t.Fatalf("Right and Space from the 3rd: %v (%d changes)", date.Peek(), *changed)
	}
}

// A calendar in a popover that closes as the user picks a day.
func TestCalendarBrowsePopover(t *testing.T) {
	due := NewSignal(time.Date(2026, 10, 29, 0, 0, 0, 0, time.UTC))
	open := NewSignal(false)
	tt := NewTester(func() {
		chip := Button(func() string { return due.Get().Format("Jan 2") }).OnClick(func() { open.Set(!open.Peek()) })
		Popover(chip, open, func(Element) {
			Calendar(due).Browse().OnChoose(func(time.Time) { open.Set(false) })
		})
	}, 400, 420)
	tt.Click("Oct 29")
	tt.Click("Next month")
	tt.Click("Next month")
	if !open.Peek() || !tt.HasText("December 2026") || due.Peek().Month() != time.October {
		t.Fatalf("paging: open %v, due %v, texts %q", open.Peek(), due.Peek(), shownTexts(tt))
	}
	tt.Click("December 24, 2026")
	if open.Peek() || !sameDay(due.Peek(), time.Date(2026, 12, 24, 0, 0, 0, 0, time.UTC)) {
		t.Fatalf("a click on the 24th: open %v, due %v", open.Peek(), due.Peek())
	}
}

func TestDateInput(t *testing.T) {
	due := NewSignal(time.Date(2026, 10, 29, 9, 41, 0, 0, time.UTC))
	tt := NewTester(func() {
		Field("Due date", func() { DateInput(due) })
	}, 400, 500)
	tt.SetRegion(i18n.Region{Locale: "en-US", FirstWeekday: time.Sunday, HourCycle: 12})
	if !tt.HasText("10/29/2026") {
		t.Fatalf("shows %q", shownTexts(tt))
	}
	tree := accessOn(tt)
	if n := accessNode(t, tree, RolePopUpButton, "Due date"); n.Value != "10/29/2026" || n.States&platform.AccessExpanded != 0 {
		t.Fatalf("the input: %+v", n)
	}
	tt.Click("10/29/2026")
	if !tt.HasText("October 2026") || !focusedRole(tt, RoleButton, "October 29, 2026") {
		t.Fatalf("the calendar did not open with the focus on the date: %q", shownTexts(tt))
	}
	tt.Key(0, KeyRight)
	tt.Key(0, KeyRight)
	tt.Key(0, KeyEnter)
	if tt.HasText("October 2026") || !due.Peek().Equal(time.Date(2026, 10, 31, 9, 41, 0, 0, time.UTC)) {
		t.Fatalf("Enter on the 31st: %v, %q", due.Peek(), shownTexts(tt))
	}
	if !tt.HasText("10/31/2026") || !tt.Focused("10/31/2026") {
		t.Errorf("after choosing: %q, the input focused %v", shownTexts(tt), tt.Focused("10/31/2026"))
	}
	// Down opens it, Escape closes it.
	tt.Key(0, KeyDown)
	if !tt.HasText("October 2026") {
		t.Fatal("Down did not open the calendar")
	}
	tt.Key(0, KeyEscape)
	if tt.HasText("October 2026") {
		t.Error("Escape left the calendar open")
	}
	tt.SetRegion(i18n.Region{Locale: "en-GB", FirstWeekday: time.Monday, HourCycle: 24})
	if !tt.HasText("31/10/2026") {
		t.Errorf("in British formats: %q", shownTexts(tt))
	}
}

func TestTimeInput(t *testing.T) {
	alarm := NewSignal(time.Date(2026, 10, 4, 7, 30, 0, 0, time.UTC))
	var changed *int
	tt := NewTester(func() {
		changed = changes(alarm)
		TimeInput(alarm).Label("Alarm")
	}, 300, 100)
	tt.SetRegion(i18n.Region{Locale: "en-GB", FirstWeekday: time.Monday, HourCycle: 24})
	if !tt.HasText("07") || !tt.HasText("30") {
		t.Fatalf("shows %q", shownTexts(tt))
	}
	tt.Click("07")
	tt.Key(0, KeyUp)
	if alarm.Peek().Hour() != 8 || *changed != 1 {
		t.Fatalf("Up: %v", alarm.Peek())
	}
	// Round the clock.
	for range 9 {
		tt.Key(0, KeyDown)
	}
	if alarm.Peek().Hour() != 23 {
		t.Fatalf("Down nine times from 8: %v", alarm.Peek())
	}
	// Digits typed set the hours, then go on to the minutes.
	tt.Key(0, Key1)
	tt.Key(0, Key5)
	if alarm.Peek().Hour() != 15 || !tt.Focused("30") {
		t.Fatalf("1 and 5: %v, minutes focused %v", alarm.Peek(), tt.Focused("30"))
	}
	tt.Key(0, Key4)
	tt.Key(0, Key5)
	if alarm.Peek().Minute() != 45 {
		t.Fatalf("4 and 5 in the minutes: %v", alarm.Peek())
	}
	tt.Key(0, KeyLeft)
	tt.Key(0, Key9)
	if alarm.Peek().Hour() != 9 || !tt.Focused("45") {
		t.Errorf("9, which can't begin two digits of hours: %v, minutes focused %v", alarm.Peek(), tt.Focused("45"))
	}
	if y, m, d := alarm.Peek().Date(); y != 2026 || m != 10 || d != 4 {
		t.Errorf("the date changed: %v", alarm.Peek())
	}
	// Digits typed a while apart start anew.
	tt.Key(0, Key1)
	tt.Advance(2 * time.Second)
	tt.Key(0, Key2)
	if alarm.Peek().Minute() != 2 {
		t.Errorf("1, a pause and 2 in the minutes: %v", alarm.Peek())
	}
	tree := accessOn(tt)
	hours := accessNode(t, tree, RoleStepper, "Alarm hours")
	if hours.Now != 9 || hours.Max != 23 {
		t.Errorf("hours: %+v", hours)
	}
	accessNode(t, tree, RoleStepper, "Alarm minutes")
	// Assistive technology steps the hours.
	tt.send(platform.SurfaceEvent{Kind: platform.AccessAction, ID: hours.ID, Action: platform.AccessIncrement})
	if alarm.Peek().Hour() != 10 {
		t.Errorf("incremented the hours to %v", alarm.Peek())
	}
	tt.send(platform.SurfaceEvent{Kind: platform.AccessAction, ID: hours.ID, Action: platform.AccessSetValue, Text: "18"})
	if alarm.Peek().Hour() != 18 || alarm.Peek().Minute() != 2 {
		t.Errorf("setting the hours: %v", alarm.Peek())
	}
}

// Up and Down step over the hour the clocks skip the day they go
// forward, which time.Date would turn back into the hour before.
func TestTimeInputStepsOverAGap(t *testing.T) {
	ny, err := time.LoadLocation("America/New_York")
	if err != nil {
		t.Skip(err)
	}
	// The clocks go from 2:00 to 3:00 that night.
	alarm := NewSignal(time.Date(2026, 3, 8, 1, 30, 0, 0, ny))
	tt := NewTester(func() { TimeInput(alarm).Label("Alarm") }, 300, 100)
	tt.SetRegion(i18n.Region{Locale: "en-GB", FirstWeekday: time.Monday, HourCycle: 24})
	tt.Click("01")
	tt.Key(0, KeyUp)
	if a := alarm.Peek(); a.Hour() != 3 || a.Minute() != 30 {
		t.Fatalf("Up from 1:30: %v", a)
	}
	tt.Key(0, KeyDown)
	if a := alarm.Peek(); a.Hour() != 1 || a.Minute() != 30 {
		t.Errorf("Down from 3:30: %v", a)
	}
}

// TestTimeInput12 checks a time field in 12 hours: the half of the day a
// segment of its own, after the hours in English and before them in
// Chinese, as the locale's pattern writes it.
func TestTimeInput12(t *testing.T) {
	alarm := NewSignal(time.Date(2026, 10, 4, 7, 30, 0, 0, time.UTC))
	tt := NewTester(func() { TimeInput(alarm).Label("Alarm") }, 300, 100)
	tt.SetRegion(i18n.Region{Locale: "en-US", FirstWeekday: time.Sunday, HourCycle: 12})
	if got := shownTexts(tt); !slices.Equal(got, []string{"7", ":", "30", "AM"}) {
		t.Fatalf("shows %q", got)
	}
	tt.Click("AM")
	tt.Key(0, KeyUp)
	if alarm.Peek().Hour() != 19 {
		t.Fatalf("Up on AM: %v", alarm.Peek())
	}
	tt.Key(0, KeyA)
	if alarm.Peek().Hour() != 7 {
		t.Fatalf("A: %v", alarm.Peek())
	}
	tt.Click("7")
	for range 7 {
		tt.Key(0, KeyDown)
	}
	if alarm.Peek().Hour() != 0 || !tt.HasText("12") {
		t.Fatalf("seven hours down from 7 AM: %v, %q", alarm.Peek(), shownTexts(tt))
	}
	tt.Key(0, Key1)
	tt.Key(0, Key1)
	if alarm.Peek().Hour() != 11 || !tt.Focused("30") {
		t.Fatalf("1 and 1: %v", alarm.Peek())
	}
	tt.SetLocale("zh-Hans")
	if got := shownTexts(tt); !slices.Equal(got, []string{"上午", "11", ":", "30"}) {
		t.Errorf("in Chinese, shows %q", got)
	}
	tree := accessOn(tt)
	accessNode(t, tree, RoleStepper, "Alarm "+l10n.In("zh-Hans").DayPeriod())
}

// TestCalendarRegion checks that a calendar starts its weeks on the first
// day of the user's formats and says its names in the window's language.
func TestCalendarRegion(t *testing.T) {
	day := NewSignal(time.Date(2026, 10, 15, 9, 41, 0, 0, time.UTC))
	tt := NewTester(func() { Calendar(day) }, 400, 400)
	tt.SetRegion(i18n.Region{Locale: "en-US", FirstWeekday: time.Sunday, HourCycle: 12})
	week := func(first string) []string {
		texts := shownTexts(tt)
		i := slices.Index(texts, first)
		if i < 0 || i+8 > len(texts) {
			return texts
		}
		return texts[i : i+8]
	}
	// October 2026 starts on a Thursday: the 27th of September before it.
	if got := week("Su"); !slices.Equal(got, []string{"Su", "Mo", "Tu", "We", "Th", "Fr", "Sa", "27"}) {
		t.Errorf("the days of a week from Sunday: %q", got)
	}
	tt.SetRegion(i18n.Region{Locale: "en-GB", FirstWeekday: time.Monday, HourCycle: 24})
	if got := week("Mo"); !slices.Equal(got, []string{"Mo", "Tu", "We", "Th", "Fr", "Sa", "Su", "28"}) {
		t.Errorf("the days of a week from Monday: %q", got)
	}
	accessNode(t, accessOn(tt), RoleButton, "28 September 2026")
	tt.SetLocale("zh-Hans")
	if !tt.HasText("2026年10月") || !tt.HasText("周一") {
		t.Errorf("in Chinese: %q", shownTexts(tt))
	}
	tt.SetLocale("fa")
	if !tt.HasText("۱۵") {
		t.Errorf("in Persian, the days are not in its digits: %q", shownTexts(tt))
	}
	tt.SetLocale("de")
	accessNode(t, tt.accessTree(), RoleButton, "15. Oktober 2026")
	// MyGo's own strings have no German: the source language's.
	accessNode(t, tt.accessTree(), RoleButton, "Next month")
	tt.SetLocale("zh-Hant")
	accessNode(t, tt.accessTree(), RoleButton, l10n.In("zh-Hant").NextMonth())
}

func TestTimeLayout(t *testing.T) {
	for _, c := range []struct {
		pattern, sep string
		periodFirst  bool
	}{
		{"h:mm a", ":", false},
		{"ah:mm", ":", true},
		{"H 'h' mm", " h ", false},
		{"HH.mm", ".", false},
		{"H'm' mm", "m ", false},
		{"a h'''h' mm", "'h ", true},
		{"B h:mm", ":", true},
	} {
		if sep, first := timeLayout(c.pattern); sep != c.sep || first != c.periodFirst {
			t.Errorf("timeLayout(%q) = %q, %v; want %q, %v", c.pattern, sep, first, c.sep, c.periodFirst)
		}
	}
	// French of Canada writes 07 h 30.
	alarm := NewSignal(time.Date(2026, 10, 4, 7, 30, 0, 0, time.UTC))
	tt := NewTester(func() { TimeInput(alarm) }, 300, 100)
	tt.SetLocale("fr-CA")
	tt.SetRegion(i18n.Region{Locale: "fr-CA", FirstWeekday: time.Sunday, HourCycle: 24})
	if !tt.HasText(" h ") {
		t.Errorf("fr-CA: %q", shownTexts(tt))
	}
}

func TestCalendarMonthEnds(t *testing.T) {
	zone := time.FixedZone("UTC+08", 8*60*60)
	for _, tc := range []struct {
		name      string
		from, to  time.Time
		direction int
	}{
		{"next-February", time.Date(2026, 1, 31, 9, 41, 17, 123, time.UTC), time.Date(2026, 2, 28, 9, 41, 17, 123, time.UTC), 1},
		{"previous-February", time.Date(2026, 3, 31, 9, 41, 17, 123, time.UTC), time.Date(2026, 2, 28, 9, 41, 17, 123, time.UTC), -1},
		{"leap-February", time.Date(2028, 1, 31, 9, 41, 17, 123, time.UTC), time.Date(2028, 2, 29, 9, 41, 17, 123, time.UTC), 1},
		{"thirty-day-month", time.Date(2026, 5, 31, 9, 41, 17, 123, time.UTC), time.Date(2026, 4, 30, 9, 41, 17, 123, time.UTC), -1},
		{"next-year", time.Date(2026, 12, 31, 9, 41, 17, 123, time.UTC), time.Date(2027, 1, 31, 9, 41, 17, 123, time.UTC), 1},
		{"previous-year", time.Date(2026, 1, 31, 9, 41, 17, 123, time.UTC), time.Date(2025, 12, 31, 9, 41, 17, 123, time.UTC), -1},
		{"mid-month", time.Date(2026, 1, 15, 9, 41, 17, 123, zone), time.Date(2026, 2, 15, 9, 41, 17, 123, zone), 1},
		{"local-month-end", time.Date(2026, 1, 31, 9, 41, 17, 123, zone), time.Date(2026, 2, 28, 9, 41, 17, 123, zone), 1},
	} {
		for _, widget := range []string{"Calendar", "Browse", "DateInput"} {
			for _, input := range []string{"button", "keyboard"} {
				t.Run(tc.name+"/"+widget+"/"+input, func(t *testing.T) {
					date := NewSignal(tc.from)
					var changed *int
					tt := NewTester(func() {
						changed = changes(date)
						if widget == "DateInput" {
							DateInput(date).Label("Due date")
							return
						}
						cal := Calendar(date)
						if widget == "Browse" {
							cal.Browse()
						}
						cal.Focus()
					}, 400, 500)
					tt.SetLocale("en-US")
					if widget == "DateInput" {
						if err := tt.Click("Due date"); err != nil {
							t.Fatal(err)
						}
					}
					if input == "button" {
						label := "Next month"
						if tc.direction < 0 {
							label = "Previous month"
						}
						if err := tt.Click(label); err != nil {
							t.Fatal(err)
						}
					} else {
						key := KeyPageDown
						if tc.direction < 0 {
							key = KeyPageUp
						}
						tt.Key(0, key)
					}
					if month := tc.to.Format("January 2006"); !tt.HasText(month) {
						t.Fatalf("paging from %s did not show %s: %q", tc.from.Format("2006-01-02"), month, shownTexts(tt))
					}
					if widget == "Calendar" {
						if date.Peek() != tc.to || *changed != 1 {
							t.Fatalf("date %v, changes %d; want %v, 1", date.Peek(), *changed, tc.to)
						}
					} else if date.Peek() != tc.from || *changed != 0 {
						t.Fatalf("browsing chose %v (%d changes)", date.Peek(), *changed)
					}
					if widget != "Calendar" && input == "keyboard" {
						tt.Key(0, KeyEnter)
						if date.Peek() != tc.to || *changed != 1 {
							t.Fatalf("choosing the cursor: date %v, changes %d; want %v, 1", date.Peek(), *changed, tc.to)
						}
					}
				})
			}
		}
	}
}

// TestCalendarBudget checks what a calendar's keys cost: moving within a
// month runs the bindings of the two days it leaves and reaches, not the
// month's.
func TestCalendarBudget(t *testing.T) {
	day := NewSignal(time.Date(2026, 10, 15, 9, 41, 0, 0, time.UTC))
	tt := NewTester(func() { Calendar(day).Browse().Focus() }, 400, 400)
	tt.Frame()
	before := tt.Stats()
	tt.Key(0, KeyRight)
	s := tt.Stats()
	if n := s.Bindings - before.Bindings; n > 6 {
		t.Errorf("a move within the month ran %d bindings", n)
	}
	if n := s.Made - before.Made; n != 0 {
		t.Errorf("a move within the month made %d elements", n)
	}
	// Another month changes the days' texts and names, not the elements.
	before = tt.Stats()
	tt.Key(0, KeyPageDown)
	s = tt.Stats()
	if n := s.Made - before.Made; n != 0 {
		t.Errorf("another month made %d elements", n)
	}
	// Four bindings a day: its name, its text, its style and whether it
	// is chosen.
	if n := s.Bindings - before.Bindings; n > 42*4+8 {
		t.Errorf("another month ran %d bindings", n)
	}
}

// TestTimeInputTouchKeyboard: a finger's tap on the hours shows an
// on-screen keyboard's digits, which type the hours and then the
// minutes; a tap on the half of the day switches it; a click shows no
// keyboard.
func TestTimeInputTouchKeyboard(t *testing.T) {
	alarm := NewSignal(time.Date(2026, 10, 4, 7, 30, 0, 0, time.UTC))
	tt := NewTester(func() { TimeInput(alarm).Label("Alarm") }, 300, 100)
	tt.SetRegion(i18n.Region{Locale: "en-US", FirstWeekday: time.Sunday, HourCycle: 12})
	tt.Click("7")
	if tt.TextInputState().Active {
		t.Error("a click shows an on-screen keyboard")
	}
	tap := func(s string) {
		t.Helper()
		r, ok := tt.Find(s)
		if !ok {
			t.Fatalf("no %q among %q", s, shownTexts(tt))
		}
		tt.FingerDown(r.Center())
		tt.FingerUp(r.Center())
		tt.Frame()
	}
	tap("7")
	if in := tt.TextInputState(); !in.Active || in.Traits.Keyboard != KeyboardNumber {
		t.Fatalf("a tap on the hours: %+v", in)
	}
	tt.Type("1045")
	if h, m := alarm.Peek().Hour(), alarm.Peek().Minute(); h != 10 || m != 45 {
		t.Errorf("typed 1045: %02d:%02d", h, m)
	}
	if in := tt.TextInputState(); !in.Active {
		t.Error("on the minutes, the keyboard went")
	}
	tap("AM")
	if h := alarm.Peek().Hour(); h != 22 {
		t.Errorf("a tap on AM: hour %d", h)
	}
	if tt.TextInputState().Active {
		t.Error("on the half of the day, the keyboard stays")
	}
}
