package ui

import (
	"testing"
	"time"

	"github.com/egoist/mygo/style"
)

// The text of a Select, a DateInput and a DateRangeInput narrower than
// it is cut on one line with an ellipsis, its icon staying inside the
// button, as before 1.0.
func TestTriggerTextCutWhenNarrow(t *testing.T) {
	day := time.Date(2026, 9, 30, 0, 0, 0, 0, time.UTC)
	plan := NewSignal("A very long option that cannot fit")
	due := NewSignal(day)
	stay := NewSignal(DateRange{Start: day, End: day.AddDate(0, 1, 3)})
	narrow := style.Of(style.Width(90), style.MinWidth(0))
	tt := NewTester(func() {
		Column().Style(style.Padding(20), style.Gap(8), style.Align(style.Start)).Children(func() {
			Select(plan, []string{plan.Peek(), "B"}).Label("Plan").Style(narrow)
			DateInput(due).Label("Due").Style(narrow)
			DateRangeInput(stay).Label("Stay").Style(narrow)
		})
	}, 400, 300)
	for _, label := range []string{"Plan", "Due", "Stay"} {
		id := tt.find(label)
		if id == 0 {
			t.Fatalf("no %s", label)
		}
		n := tt.e.n(id)
		text := n.first
		if text == 0 || tt.e.n(text).kind != kindText {
			t.Fatalf("%s: its first child is not its text", label)
		}
		if !tt.e.truncated(text) {
			t.Errorf("%s: its text is not cut", label)
		}
		for k := n.first; k != 0; k = tt.e.n(k).next {
			if c := tt.e.n(k); c.x+c.w > n.w+0.5 {
				t.Errorf("%s: a child ends at %v, past the button's %v", label, c.x+c.w, n.w)
			}
		}
	}
}
