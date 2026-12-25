package ui

import (
	"testing"
	"time"

	"github.com/egoist/mygo/style"
)

// Enter and Space on a button inside what opens a popup click the button,
// as a pointer's click on it does, and open nothing.
func TestKeysOnAButtonInATrigger(t *testing.T) {
	for _, kind := range []string{"select", "menu", "menu button"} {
		for _, key := range []Key{KeyEnter, KeySpace} {
			clicks, opened := 0, 0
			clearing := func() {
				ButtonBase().Style(style.Width(18), style.Height(18)).Label("Clear").OnClick(func() { clicks++ })
			}
			tt := NewTester(func() {
				open := NewSignal(false)
				Watch(open.Get, func(on, _ bool) {
					if on {
						opened++
					}
				})
				size := style.Of(style.Width(120), style.Height(30))
				switch kind {
				case "select":
					sel := SelectBaseOpen(NewSignal("a"), open)
					sel.Trigger.Label("Fruit").Style(size).Children(clearing)
					sel.Popup(func(Element) { sel.Item("a").Label("a") })
				case "menu":
					m := MenuBase(open)
					m.Trigger.Label("Fruit").Style(size).Children(clearing)
					m.Popup(func(Element) { m.Item().Label("a") })
				case "menu button":
					MenuButton("Fruit", func(m *Menu) { opened++; m.Item("a") }).Children(clearing)
				}
			}, 500, 400)
			tt.Frame()
			if err := tt.Focus("Clear"); err != nil {
				t.Fatal(err)
			}
			tt.Key(0, key)
			tt.Frame()
			if clicks != 1 || opened != 0 {
				t.Errorf("%s, key %v on its button: %d clicks, opened %d times", kind, key, clicks, opened)
			}
			if err := tt.Focus("Fruit"); err != nil {
				t.Fatal(err)
			}
			tt.Key(0, key)
			tt.Frame()
			if clicks != 1 || opened != 1 {
				t.Errorf("%s, key %v on itself: %d clicks, opened %d times", kind, key, clicks, opened)
			}
		}
	}
}

// Enter on a check box in a row activates the row chosen, as the check box
// takes Space alone.
func TestKeysOnACheckBoxInARow(t *testing.T) {
	done := NewSignal(false)
	activated := 0
	tt := NewTester(func() {
		List(ints(2), self, func(i int, _ ListRow) {
			if i == 0 {
				Checkbox(done, "Done")
			}
		}).Select(NewSignal(0)).OnActivate(func(int) { activated++ }).Style(style.Height(200))
	}, 500, 400)
	tt.Frame()
	if err := tt.Focus("Done"); err != nil {
		t.Fatal(err)
	}
	tt.Key(0, KeyEnter)
	if done.Peek() || activated != 1 {
		t.Errorf("Enter: checked %v, activated %d", done.Peek(), activated)
	}
	tt.Key(0, KeySpace)
	if !done.Peek() || activated != 1 {
		t.Errorf("Space: checked %v, activated %d", done.Peek(), activated)
	}
}

// Enter and Space on a calendar's buttons go to another month: they do
// not choose the day the arrows are on, which closes a date input's
// calendar.
func TestKeysOnACalendarsMonthButtons(t *testing.T) {
	for _, key := range []Key{KeyEnter, KeySpace} {
		day := time.Date(2026, 12, 24, 0, 0, 0, 0, time.UTC)
		date := NewSignal(day)
		chosen := 0
		tt := NewTester(func() { Calendar(date).Browse().OnChoose(func(time.Time) { chosen++ }).Label("Due") }, 400, 400)
		tt.Frame()
		if err := tt.Focus("Next month"); err != nil {
			t.Fatal(err)
		}
		tt.Key(0, key)
		tt.Frame()
		if _, ok := tt.Find("January 2027"); !ok || chosen != 0 || !date.Peek().Equal(day) {
			t.Errorf("key %v on Next month: shows January %v, chose %d days, the date %v", key, ok, chosen, date.Peek())
		}
	}
}
