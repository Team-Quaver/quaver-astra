package ui

import (
	"slices"
	"testing"

	"github.com/egoist/mygo/style"
)

func newStrings(v ...string) *Signal[[]string] {
	return NewSignalFunc(v, slices.Equal[[]string])
}

// triggerValue returns what assistive technology reads as the value of
// the select named label.
func triggerValue(t *testing.T, tt *Tester, label string) string {
	t.Helper()
	a, ok := tt.AccessByRole(RolePopUpButton, label)
	if !ok {
		t.Fatalf("no pop-up button %q", label)
	}
	return a.Value
}

// TestMultiSelect: clicks and the keys add options to the choice and take
// them out, the options staying open, the choice in their order, and the
// select shows it joined, or its placeholder.
func TestMultiSelect(t *testing.T) {
	labels := newStrings()
	other := 0
	tt := NewTester(func() {
		Row().Style(style.Padding(20), style.Gap(100), style.Align(style.Start)).Children(func() {
			MultiSelect(labels, []string{"Bug", "Docs", "Feature"}).Label("Labels").Placeholder("Any label")
			Button("Other").OnClick(func() { other++ })
		})
	}, 500, 400)
	if !tt.HasText("Any label") || triggerValue(t, tt, "Labels") != "Any label" {
		t.Fatalf("empty, the select shows %q and reads %q", tt.Texts(), triggerValue(t, tt, "Labels"))
	}
	tt.Click("Labels")
	if !tt.HasText("Feature") {
		t.Fatalf("the options did not show: %q", tt.Texts())
	}
	for _, o := range []string{"Bug", "Docs", "Feature"} {
		if tt.Focused(o) { // opened by the pointer, none chosen: no option
			t.Errorf("the focus went to %s", o)
		}
	}
	tt.Click("Feature")
	tt.Click("Bug")
	if !slices.Equal(labels.Peek(), []string{"Bug", "Feature"}) || !tt.HasText("Docs") {
		t.Fatalf("after two clicks: %q, texts %q", labels.Peek(), tt.Texts())
	}
	wantFocus(t, tt, "Bug")
	if !tt.HasText("Bug, Feature") || triggerValue(t, tt, "Labels") != "Bug, Feature" {
		t.Errorf("the select shows %q", tt.Texts())
	}
	// The keys: Space and Enter toggle the option with the focus.
	tt.Key(0, KeyDown)
	wantFocus(t, tt, "Docs")
	tt.Key(0, KeySpace)
	tt.Key(0, KeyHome)
	tt.Key(0, KeyEnter)
	if !slices.Equal(labels.Peek(), []string{"Docs", "Feature"}) || !tt.HasText("Docs, Feature") {
		t.Errorf("after Space on Docs and Enter on Bug: %q", labels.Peek())
	}
	// Typing the first letters moves to an option.
	tt.Key(0, KeyF)
	wantFocus(t, tt, "Feature")
	tt.Key(0, KeyEscape)
	if tt.HasText("Bug") {
		t.Errorf("Escape left the options: %q", tt.Texts())
	}
	wantFocus(t, tt, "Labels")
	// Opening again goes to the first chosen.
	tt.Key(0, KeyDown)
	wantFocus(t, tt, "Docs")
	// Tab closes them and moves on.
	tt.Key(0, KeyTab)
	if tt.HasText("Bug") {
		t.Errorf("Tab left the options: %q", tt.Texts())
	}
	wantFocus(t, tt, "Other")
	// A press outside closes them and goes no further.
	tt.Click("Labels")
	tt.Click("Other")
	if other != 0 || tt.HasText("Bug") {
		t.Errorf("a press outside: other %d, texts %q", other, tt.Texts())
	}
	// Taking every choice out shows the placeholder again.
	tt.Click("Labels")
	tt.Click("Docs")
	tt.Click("Feature")
	if len(labels.Peek()) != 0 || triggerValue(t, tt, "Labels") != "Any label" {
		t.Errorf("all taken out: %q, the select reads %q", labels.Peek(), triggerValue(t, tt, "Labels"))
	}
}

// TestMultiSelectAccessibility: a pop-up button reading what it shows, and
// a list box choosing several, its options selected while chosen, not as
// the focus moves.
func TestMultiSelectAccessibility(t *testing.T) {
	status := newStrings("Open", "Closed")
	tt := NewTester(func() {
		Column().Style(style.Padding(20), style.Align(style.Start)).Children(func() {
			MultiSelect(status, []string{"Open", "Draft", "Closed"}).Label("Status")
		})
	}, 400, 400)
	tt.UseScreenReader()
	if a, _ := tt.AccessByRole(RolePopUpButton, "Status"); a.Value != "Open, Closed" || a.Expanded {
		t.Errorf("the select reads %+v", a)
	}
	tt.Click("Status")
	wantFocus(t, tt, "Open")
	if a, _ := tt.AccessByRole(RolePopUpButton, "Status"); !a.Expanded {
		t.Errorf("open, the select reads %+v", a)
	}
	var list AccessInfo
	for _, a := range tt.AccessAll() {
		if a.Role == RoleList {
			list = a
		}
	}
	if !list.Multiselectable || !list.Selectable {
		t.Errorf("the options read %+v", list)
	}
	check := func(when string, want map[string]bool) {
		t.Helper()
		for name, on := range want {
			a, ok := tt.AccessByRole(RoleListItem, name)
			if !ok || !a.Selectable || a.Selected != on {
				t.Errorf("%s: %s reads %+v, want selected %v", when, name, a, on)
			}
		}
	}
	check("open", map[string]bool{"Open": true, "Draft": false, "Closed": true})
	tt.Key(0, KeyDown) // the focus on Draft does not select it
	wantFocus(t, tt, "Draft")
	check("Draft focused", map[string]bool{"Open": true, "Draft": false, "Closed": true})
	tt.Key(0, KeySpace)
	check("Draft chosen", map[string]bool{"Open": true, "Draft": true, "Closed": true})
	if v := triggerValue(t, tt, "Status"); v != "Open, Draft, Closed" {
		t.Errorf("the select reads %q", v)
	}
}

// TestMultiSelectLanguage: the choices are joined as the language lists
// them.
func TestMultiSelectLanguage(t *testing.T) {
	fruit := newStrings("Apple", "Pear")
	tt := NewTester(func() {
		MultiSelect(fruit, []string{"Apple", "Pear"}).Label("Fruit")
	}, 400, 200)
	tt.SetLocale("zh-Hans")
	if v := triggerValue(t, tt, "Fruit"); v != "Apple、Pear" || !tt.HasText("Apple、Pear") {
		t.Errorf("in Chinese the select reads %q, shows %q", v, tt.Texts())
	}
}

// TestMultiSelectFits: choices wider than the select are cut short to fit
// it.
func TestMultiSelectFits(t *testing.T) {
	all := []string{"Alpha", "Bravo", "Charlie", "Delta", "Echo", "Foxtrot", "Golf", "Hotel"}
	v := newStrings(all...)
	tt := NewTester(func() {
		Column().Style(style.Padding(20), style.Align(style.Start)).Children(func() {
			MultiSelect(v, all).Label("Many").Style(style.Width(160))
		})
	}, 600, 200)
	sel := box(t, tt, "Many")
	if sel.W != 160 {
		t.Fatalf("the select is %v wide", sel.W)
	}
	joined := "Alpha, Bravo, Charlie, Delta, Echo, Foxtrot, Golf, Hotel"
	text, _ := tt.Find(joined)
	if l := layoutOf(t, tt, joined); !l.Truncated || len(l.Lines) != 1 || text.X+text.W > sel.X+sel.W {
		t.Errorf("the choices at %v in the select at %v: truncated %v, %d lines", text, sel, l.Truncated, len(l.Lines))
	}
	// Without a width, it stops growing at its maximum.
	tt2 := NewTester(func() {
		MultiSelect(v, all).Label("Many")
	}, 600, 200)
	if r := box(t, tt2, "Many"); r.W > 280 {
		t.Errorf("unsized, the select grew to %v", r.W)
	}
}

// TestMultiSelectRightToLeft: right to left, the arrow is at the select's
// left and the check marks at the options' right.
func TestMultiSelectRightToLeft(t *testing.T) {
	v := newStrings("Bug")
	tt := NewTester(func() {
		Column().Style(style.Padding(20), style.Align(style.Start)).Children(func() {
			MultiSelect(v, []string{"Bug", "Docs"}).Label("Labels")
		})
	}, 400, 300)
	tt.SetDirection(RightToLeft)
	tt.Click("Labels")
	mark, label := box(t, tt, "✓"), box(t, tt, "Docs")
	if mark.X < label.X {
		t.Errorf("right to left, the check mark at %v is left of the options at %v", mark, label)
	}
	tt.Key(0, KeyDown)
	wantFocus(t, tt, "Docs")
	tt.Key(0, KeyEnter)
	if !slices.Equal(v.Peek(), []string{"Bug", "Docs"}) {
		t.Errorf("chose %q", v.Peek())
	}
}

// TestMultiSelectAppChanges: the app setting the choice, options that
// change, choices not among them, and duplicates.
func TestMultiSelectAppChanges(t *testing.T) {
	v := newStrings()
	opts := newStrings("A", "B", "C")
	tt := NewTester(func() {
		Column().Style(style.Padding(20), style.Align(style.Start)).Children(func() {
			MultiSelect(v, opts).Label("Pick")
		})
	}, 400, 400)
	// The app sets the choice: the select and the check marks follow.
	v.Set([]string{"C", "A"})
	tt.Frame()
	if triggerValue(t, tt, "Pick") != "C, A" {
		t.Errorf("the select reads %q", triggerValue(t, tt, "Pick"))
	}
	tt.Click("Pick")
	wantFocus(t, tt, "A") // the first chosen, in the options' order
	if !tt.Checked("A") || tt.Checked("B") || !tt.Checked("C") {
		t.Errorf("checked A %v, B %v, C %v", tt.Checked("A"), tt.Checked("B"), tt.Checked("C"))
	}
	v.Set([]string{"B"})
	tt.Frame()
	if tt.Checked("A") || !tt.Checked("B") {
		t.Errorf("set while open: checked A %v, B %v", tt.Checked("A"), tt.Checked("B"))
	}
	// Choosing puts the choice in the options' order.
	tt.Click("A")
	if !slices.Equal(v.Peek(), []string{"A", "B"}) {
		t.Errorf("chose %q", v.Peek())
	}
	tt.Key(0, KeyEscape)
	// Options that change: those chosen that are gone stay, after.
	opts.Set([]string{"B", "C", "D"})
	tt.Click("Pick")
	if tt.HasExactText("A") || !tt.HasExactText("D") {
		t.Fatalf("the new options: %q", tt.Texts())
	}
	tt.Click("D")
	if !slices.Equal(v.Peek(), []string{"B", "D", "A"}) {
		t.Errorf("with A gone, chose %q", v.Peek())
	}
	// Duplicates in the choice are taken out together, and come back
	// once.
	v.Set([]string{"C", "C", "B"})
	tt.Frame()
	tt.Click("C")
	if !slices.Equal(v.Peek(), []string{"B"}) {
		t.Errorf("taking out a duplicate: %q", v.Peek())
	}
	tt.Click("C")
	if !slices.Equal(v.Peek(), []string{"B", "C"}) {
		t.Errorf("adding it back: %q", v.Peek())
	}
}

// TestMultiSelectDuplicateOptions: two options of one value are chosen
// together, and the choice holds it once.
func TestMultiSelectDuplicateOptions(t *testing.T) {
	v := newStrings()
	n := 0
	tt := NewTester(func() {
		Column().Style(style.Padding(20), style.Align(style.Start)).Children(func() {
			sel := SelectBaseMultiple(v)
			sel.Trigger.Label("Pick").Children(func() { Text("Pick") })
			sel.Popup(func(panel Element) {
				for _, o := range []string{"X", "Y", "X"} {
					n++
					name := o + string(rune('0'+n))
					sel.Item(o).Label(name).Children(func() { Text(name) })
				}
			})
		})
	}, 400, 400)
	tt.Click("Pick")
	tt.Click("X3")
	if !slices.Equal(v.Peek(), []string{"X"}) || !tt.Checked("X1") || !tt.Checked("X3") || tt.Checked("Y2") {
		t.Errorf("chose %q", v.Peek())
	}
}

// TestSelectBaseMultiple: the headless select of any comparable type, the
// pointer pressed on the trigger and released on an option choosing it,
// the options staying open.
func TestSelectBaseMultiple(t *testing.T) {
	days := NewSignalFunc([]int{5}, slices.Equal[[]int])
	names := []string{"Sun", "Mon", "Tue", "Wed", "Thu", "Fri", "Sat"}
	tt := NewTester(func() {
		Column().Style(style.Padding(20), style.Align(style.Start)).Children(func() {
			sel := SelectBaseMultiple(days)
			sel.Trigger.Label("Days").Style(style.Width(80), style.Height(24)).Children(func() { Text("Days") })
			sel.Popup(func(panel Element) {
				panel.Label("Weekdays")
				for i, d := range names {
					sel.Item(i).Label(d).Style(style.Padding(4)).Children(func() { Text(d) })
				}
			})
		})
	}, 400, 600)
	tt.Click("Days")
	wantFocus(t, tt, "Fri")
	tt.Key(0, KeyEscape)
	// Pressed on the trigger, dragged to Mon and released there.
	trig, _ := tt.Find("Days")
	from := Point{trig.X + 10, trig.Y + 10}
	tt.Press(from, 0)
	mon := box(t, tt, "Mon")
	tt.MoveTo(Point{mon.X + 5, mon.Y + 5})
	tt.Release(Point{mon.X + 5, mon.Y + 5})
	if !slices.Equal(days.Peek(), []int{1, 5}) || !tt.HasText("Sat") {
		t.Errorf("after the release on Mon: %v, texts %q", days.Peek(), tt.Texts())
	}
	tt.Click("Sun")
	tt.Click("Fri")
	if !slices.Equal(days.Peek(), []int{0, 1}) {
		t.Errorf("after Sun and Fri: %v", days.Peek())
	}
	if a, _ := tt.AccessNamed("Weekdays"); !a.Multiselectable {
		t.Errorf("the options read %+v", a)
	}
}
