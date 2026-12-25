package ui

import (
	"slices"
	"testing"

	"github.com/egoist/mygo/internal/platform"
	"github.com/egoist/mygo/style"
)

func TestSelect(t *testing.T) {
	plan := NewSignal("Free")
	other := 0
	tt := NewTester(func() {
		Row().Style(style.Padding(20), style.Gap(100), style.Align(style.Start)).Children(func() {
			Select(plan, []string{"Free", "Pro", "Team"}).Label("Plan")
			Button("Other").OnClick(func() { other++ })
		})
	}, 400, 400)
	tt.Click("Plan")
	if !tt.HasText("Team") {
		t.Fatalf("the options did not show: %q", tt.Texts())
	}
	wantFocus(t, tt, "Free") // the choice is highlighted
	tt.Click("Team")
	if plan.Peek() != "Team" || tt.HasText("Pro") {
		t.Errorf("plan %q, texts %q", plan.Peek(), tt.Texts())
	}
	wantFocus(t, tt, "Plan")
	// The keys.
	tt.Key(0, KeyDown)
	wantFocus(t, tt, "Team")
	tt.Key(0, KeyHome)
	tt.Key(0, KeyDown)
	tt.Key(0, KeyEnter)
	if plan.Peek() != "Pro" {
		t.Errorf("plan %q after Home, Down, Enter", plan.Peek())
	}
	tt.Key(0, KeySpace)
	tt.Key(0, KeyF)
	wantFocus(t, tt, "Free")
	tt.Key(0, KeyEscape)
	if plan.Peek() != "Pro" || tt.HasText("Team") {
		t.Errorf("Escape: plan %q, texts %q", plan.Peek(), tt.Texts())
	}
	wantFocus(t, tt, "Plan")
	// A press outside closes it and goes no further.
	tt.Click("Plan")
	tt.Click("Other")
	if other != 0 || tt.HasText("Team") {
		t.Errorf("a press outside: other %d, texts %q", other, tt.Texts())
	}
	for _, n := range tt.accessTree().Nodes {
		if n.Label == "Plan" && (n.Role != RolePopUpButton || n.Value != "Pro") {
			t.Errorf("Plan is %v %q, plan %q", n.Role, n.Value, plan.Peek())
		}
	}
}

func TestSelectPopupFitsTheWindow(t *testing.T) {
	var opts []string
	for i := range 40 {
		opts = append(opts, "Option "+string(rune('A'+i%26))+string(rune('a'+i/26)))
	}
	v := NewSignal(opts[0])
	tt := NewTester(func() {
		Column().Style(style.Padding(20)).Children(func() {
			Select(v, opts).Label("Pick")
		})
	}, 300, 300)
	tt.Click("Pick")
	tt.Key(0, KeyEnd)
	r := box(t, tt, opts[len(opts)-1])
	if r.Y+r.H > 300 || r.Y < 0 {
		t.Errorf("the last option at %v is out of the window after End", r)
	}
	tt.Key(0, KeyEnter)
	if v.Peek() != opts[len(opts)-1] {
		t.Errorf("chose %q", v.Peek())
	}
}

func TestCombobox(t *testing.T) {
	font := NewSignal("Helvetica")
	fonts := []string{"Arial", "Courier", "Helvetica", "Times", "Comic Sans"}
	tt := NewTester(func() {
		Column().Style(style.Padding(20), style.Gap(8), style.Align(style.Start)).Children(func() {
			Combobox(font, fonts).Label("Font")
			Button("Elsewhere")
		})
	}, 400, 400)
	tt.Focus("Font")
	tt.Key(Cmd, KeyA)
	tt.Type("co")
	texts := tt.Texts()
	if !slices.Contains(texts, "Courier") || !slices.Contains(texts, "Comic Sans") || slices.Contains(texts, "Arial") {
		t.Fatalf("typing co shows %q", texts)
	}
	wantFocus(t, tt, "Font")
	tt.Key(0, KeyDown)
	tt.Key(0, KeyEnter)
	if font.Peek() != "Comic Sans" || tt.HasText("Courier") {
		t.Errorf("chose %q, texts %q", font.Peek(), tt.Texts())
	}
	wantFocus(t, tt, "Font")
	// Down shows them all.
	tt.Key(0, KeyDown)
	if !tt.HasText("Arial") {
		t.Error("Down did not show every option")
	}
	tt.Key(0, KeyEscape)
	if tt.HasText("Arial") {
		t.Error("Escape left the options")
	}
	// A click on an option chooses it, and the field keeps the focus.
	tt.Key(Cmd, KeyA)
	tt.Type("t")
	tt.Click("Times")
	if font.Peek() != "Times" {
		t.Errorf("chose %q", font.Peek())
	}
	wantFocus(t, tt, "Font")
	// Leaving the field puts the choice back.
	tt.Key(Cmd, KeyA)
	tt.Type("zz")
	tt.Click("Elsewhere")
	if font.Peek() != "Times" || tt.find("Font") == 0 {
		t.Fatalf("font %q", font.Peek())
	}
	ed := tt.e.ext[tt.find("Font")].widget.(*textEdit)
	if ed.value.Peek() != "Times" {
		t.Errorf("the field shows %q after it lost the focus", ed.value.Peek())
	}
}

// TestComboboxAccessibility checks what assistive technology reads of a
// combobox: a combo box, expanded with its value, its options a list box
// of selectable items, and the option the arrows are on as the focus,
// chosen, and where it is among them.
func TestComboboxAccessibility(t *testing.T) {
	font := NewSignal("Arial")
	fonts := []string{"Arial", "Helvetica", "Times", "Courier", "Comic Sans"}
	tt := NewTester(func() {
		Column().Style(style.Padding(20)).Children(func() {
			Combobox(font, fonts).Label("Font")
		})
	}, 400, 400)
	tt.UseScreenReader()
	tt.Focus("Font")
	tt.Key(0, KeyDown) // the options, on Arial
	tt.Key(0, KeyDown)
	tree := tt.accessTree()
	var cb, list, focus platform.AccessNode
	for _, n := range tree.Nodes {
		switch {
		case n.Role == platform.RoleComboBox:
			cb = n
		case n.Role == platform.RoleList:
			list = n
		}
		if n.ID == tree.Focus {
			focus = n
		}
	}
	if cb.Label != "Font" || cb.States&platform.AccessExpanded == 0 || cb.Value != "Arial" || !slices.Contains(cb.Controls, list.ID) {
		t.Errorf("the combobox: %+v", cb)
	}
	if list.States&platform.AccessSelectable == 0 {
		t.Errorf("the options: %+v", list)
	}
	if focus.Role != platform.RoleListItem || focus.Label != "Helvetica" || focus.PosInSet != 2 || focus.SetSize != 5 ||
		focus.States&platform.AccessSelected == 0 {
		t.Errorf("the focus is on %+v", focus)
	}
	// Typing narrows the options, and the places follow.
	tt.Key(Cmd, KeyA)
	tt.Type("co")
	tt.Key(0, KeyDown)
	tt.Key(0, KeyDown)
	tree = tt.accessTree()
	for _, n := range tree.Nodes {
		if n.ID == tree.Focus && (n.Label != "Comic Sans" || n.PosInSet != 2 || n.SetSize != 2) {
			t.Errorf("with co typed, the focus is on %+v", n)
		}
	}
}

// TestPositionsInSets checks that menu items and tabs say where they are
// among theirs, where the app gave no PositionInSet, and that an app's
// own places win.
func TestPositionsInSets(t *testing.T) {
	open := NewSignal(true)
	tab := NewSignal(0)
	tt := NewTester(func() {
		Column().Style(style.Padding(20), style.Gap(8), style.Align(style.Start)).Children(func() {
			Tabs(tab, "General", "Advanced", "About").Label("Settings")
			m := MenuBase(open)
			m.Trigger.Label("Actions").Children(func() { Text("⋯") })
			m.Popup(func(panel Element) {
				for _, a := range []string{"Copy", "Cut"} {
					m.Item().Label(a).Children(func() { Text(a) })
				}
				m.Separator()
				m.Item().Label("Paste").PositionInSet(7, 9).Children(func() { Text("Paste") })
			})
		})
	}, 400, 400)
	tt.UseScreenReader()
	for _, w := range []struct {
		label     string
		pos, size int
	}{{"General", 1, 3}, {"About", 3, 3}, {"Copy", 1, 3}, {"Cut", 2, 3}, {"Paste", 7, 9}} {
		if n, _ := accessNodeOf(tt, w.label); n.PosInSet != w.pos || n.SetSize != w.size {
			t.Errorf("%s is %d of %d, not %d of %d", w.label, n.PosInSet, n.SetSize, w.pos, w.size)
		}
	}
}

// A select of values of its own shows their names, and chooses the
// values.
func TestSelectNamed(t *testing.T) {
	unit := NewSignal("km")
	names := map[string]string{"km": "Kilometers", "mi": "Miles"}
	tt := NewTester(func() {
		Row().Style(style.Padding(20)).Children(func() {
			SelectNamed(unit, []string{"km", "mi"}, func(v string) string { return names[v] }).Label("Unit")
		})
	}, 400, 300)
	if !tt.HasText("Kilometers") || tt.HasText("km") {
		t.Fatalf("the select shows %q", tt.Texts())
	}
	tt.Click("Unit")
	wantFocus(t, tt, "Kilometers")
	tt.Click("Miles")
	if unit.Peek() != "mi" || !tt.HasText("Miles") {
		t.Errorf("unit %q, texts %q", unit.Peek(), tt.Texts())
	}
	for _, n := range tt.accessTree().Nodes {
		if n.Label == "Unit" && n.Value != "Miles" {
			t.Errorf("assistive technology hears %q", n.Value)
		}
	}
	// Typing a name's first letter goes to it.
	tt.Click("Unit")
	tt.Key(0, KeyK)
	wantFocus(t, tt, "Kilometers")
}

// The names of a select of values said by a catalog are said again in
// place as the language changes: the view is not made anew, and the
// select keeps its value.
func TestSelectNamedLanguage(t *testing.T) {
	say, _, setLang := translatedApp(t)
	made := 0
	choice := NewSignal("open")
	tt := NewTester(func() {
		made++
		SelectNamed(choice, []string{"open", "more"}, func(v string) string { return say(v) }).Label("Choice")
	}, 300, 200)
	if !tt.HasText("Open") {
		t.Fatalf("texts %q", tt.Texts())
	}
	setLang(tt, "de")
	tt.Frame()
	if made != 1 || !tt.HasText("Öffnen") || choice.Peek() != "open" {
		t.Errorf("made %d times, texts %q, choice %q", made, tt.Texts(), choice.Peek())
	}
}
