package ui

import (
	"image/color"
	"slices"
	"testing"

	"github.com/egoist/mygo/internal/platform"
	"github.com/egoist/mygo/style"
)

// TestBasesHaveNoLook: every base shows nothing of its own, open or not,
// on a white window.
func TestBasesHaveNoLook(t *testing.T) {
	on, check := NewSignal(false), NewSignal(false)
	radio, tab := NewSignal(0), NewSignal(0)
	value := NewSignal(50.0)
	size, text := NewSignal("M"), NewSignal("hello")
	open, menu, section, selOpen := NewSignal(true), NewSignal(true), NewSignal(true), NewSignal(true)
	sortBy := NewSignal("Name")
	mixed := NewSignal(CheckMixed)
	sized := style.Of(style.Width(60), style.Height(20))
	tt := NewTester(func() {
		th := *Current().Theme()
		th.Background = style.RGB(255, 255, 255)
		Current().SetTheme(&th)
		Column().Style(style.Width(style.Fill), style.Height(style.Fill), style.Padding(10), style.Gap(10), style.Align(style.Start), style.Background(style.Palette.Background)).Children(func() {
			ButtonBase().Style(sized)
			CheckboxBase(check).Style(sized)
			CheckboxStateBase(mixed).Style(sized)
			SwitchBase(on).Style(sized)
			RadioBase(radio, 1).Style(sized)
			SliderBase(value, 0, 100).Style(sized)
			tabs := TabsBase(tab)
			tabs.List.Children(func() {
				tabs.Tab().Style(style.Width(30), style.Height(20))
				tabs.Tab().Style(style.Width(30), style.Height(20))
			})
			sel := SelectBaseOpen(size, selOpen)
			sel.Trigger.Style(sized)
			sel.Popup(func(panel Element) {
				sel.Item("S").Style(sized)
				sel.Item("M").Style(sized)
			})
			TextInputBase(text).Style(style.Width(60), style.TextColor(style.RGB(255, 255, 255)))
			PopoverBase(sel.Trigger, open, func(panel Element) { Box().Style(style.Width(30), style.Height(30)) })
			acc := AccordionBase()
			acc.Root.Children(func() {
				item := acc.Item(section)
				item.Trigger.Style(sized)
				item.Panel(func(Element) { Box().Style(sized) })
			})
			m := MenuBase(menu)
			m.Trigger.Style(sized)
			m.Popup(func(panel Element) {
				m.Item().Style(sized)
				m.CheckItem(NewSignal(true)).Style(sized)
				sub := m.Submenu()
				sub.Trigger.Style(sized)
				sub.Popup(func(panel Element) { sub.RadioItem(sortBy, "Name").Style(sized) })
				m.RadioItem(sortBy, "Date").Style(sized)
			})
		})
	}, 300, 500)
	img := tt.Image()
	white := color.RGBA{255, 255, 255, 255}
	for y := range img.Rect.Dy() {
		for x := range img.Rect.Dx() {
			if c := img.RGBAAt(x, y); c != white {
				t.Fatalf("a base drew %v at (%d, %d)", c, x, y)
			}
		}
	}
}

// TestDialogAndPopoverBases: a DialogBase passes its backdrop, centers
// its panel, and closes on a click of the backdrop; a PopoverBase shows
// its panel under its anchor and closes on Escape.
func TestDialogAndPopoverBases(t *testing.T) {
	dialog, popover := NewSignal(true), NewSignal(false)
	var back Element
	tt := NewTester(func() {
		b := ButtonBase().Style(style.Width(40), style.Height(20)).Label("anchor").OnClick(func() { popover.Set(true) })
		PopoverBase(b, popover, func(panel Element) {
			panel.Label("popover").Style(style.Width(50), style.Height(50))
		}, Placement{})
		DialogBase(dialog, func(backdrop, panel Element) {
			back = backdrop
			backdrop.Style(style.Background(style.RGBA(0, 0, 0, 0.5)))
			panel.Label("dialog").Style(style.Width(100), style.Height(60))
		})
	}, 400, 300)
	if !back.Valid() {
		t.Fatal("DialogBase does not pass its backdrop")
	}
	if r, ok := tt.Find("dialog"); !ok || r.X != 150 || r.Y != 120 {
		t.Errorf("the dialog is at %v, not centered", r)
	}
	tt.ClickAt(Point{10, 290})
	if dialog.Peek() {
		t.Error("a click on the backdrop does not close the dialog")
	}
	tt.Click("anchor")
	if p, ok := tt.Find("popover"); !ok || p.Y != 20 {
		t.Errorf("the popover is at %v, not under its anchor", p)
	}
	tt.Key(0, KeyEscape)
	if popover.Peek() {
		t.Error("Escape does not close the popover")
	}
}

// TestDismissed: a dialog is dismissed, its open signal cleared, by
// Escape and by a click outside its panel, and a popover by Escape; a
// dialog's own button closing it is no dismissal.
func TestDismissed(t *testing.T) {
	dialog, popover := NewSignal(true), NewSignal(false)
	dismissed, closed := 0, false
	tt := NewTester(func() {
		b := Button("anchor").OnClick(func() { popover.Set(true) })
		Popover(b, popover, func(Element) { Text("popover") })
		Dialog(dialog, func(panel Element) {
			Button("Close").OnClick(func() {
				closed = true
				dialog.Set(false)
			})
		})
		Watch(dialog.Get, func(open, _ bool) {
			if !open && !closed {
				// Dismissed: the app shows it again.
				dismissed++
				dialog.Set(true)
			}
		})
	}, 400, 300)
	tt.Key(0, KeyEscape)
	tt.Frame()
	if !dialog.Peek() || dismissed != 1 {
		t.Fatalf("Escape: open %v, dismissed %d times", dialog.Peek(), dismissed)
	}
	tt.ClickAt(Point{5, 295})
	tt.Frame()
	if !dialog.Peek() || dismissed != 2 {
		t.Fatalf("a click outside: open %v, dismissed %d times", dialog.Peek(), dismissed)
	}
	tt.Click("Close")
	tt.Frame()
	if dialog.Peek() || dismissed != 2 {
		t.Fatalf("Close: open %v, dismissed %d times", dialog.Peek(), dismissed)
	}
	tt.Click("anchor")
	if !popover.Peek() || !tt.HasText("popover") {
		t.Fatal("the popover does not open")
	}
	tt.Key(0, KeyEscape)
	if popover.Peek() {
		t.Error("Escape left the popover open")
	}
}

// TestEnterWithWindowShortcut: a focused button takes Enter before the
// window's shortcut of Enter, as a dialog's default button would
// otherwise take it; a focused check box leaves Enter to the window and
// takes Space.
func TestEnterWithWindowShortcut(t *testing.T) {
	window, button := 0, 0
	checked := NewSignal(false)
	tt := NewTester(func() {
		Shortcut(0, KeyEnter, func() { window++ })
		Column().Children(func() {
			Button("Other").OnClick(func() { button++ })
			Checkbox(checked, "Agree")
		})
	}, 300, 200)
	tt.Key(0, KeyEnter)
	if window != 1 || button != 0 {
		t.Fatalf("Enter without a focus: window %d, button %d", window, button)
	}
	tt.Key(0, KeyTab)
	tt.Key(0, KeyEnter)
	if window != 1 || button != 1 {
		t.Fatalf("Enter on a focused button: window %d, button %d", window, button)
	}
	tt.Key(0, KeyTab)
	tt.Key(0, KeyEnter)
	if window != 2 || checked.Peek() {
		t.Fatalf("Enter on a focused check box: window %d, checked %v", window, checked.Peek())
	}
	tt.Key(0, KeySpace)
	if window != 2 || !checked.Peek() {
		t.Fatalf("Space on a focused check box: window %d, checked %v", window, checked.Peek())
	}
}

// TestFocusRing: a base focused by the keyboard shows the focus ring
// around its box, unless FocusRing(false) turns it off.
func TestFocusRing(t *testing.T) {
	ringed := func(show bool) bool {
		tt := NewTester(func() {
			th := *Current().Theme()
			th.Background = style.RGB(255, 255, 255)
			Current().SetTheme(&th)
			Column().Style(style.Width(style.Fill), style.Height(style.Fill), style.Padding(20), style.Align(style.Start), style.Background(style.Palette.Background)).Children(func() {
				ButtonBase().Style(style.Width(40), style.Height(20)).Label("b").FocusRing(show)
			})
		}, 100, 60)
		tt.Key(0, KeyTab)
		// Just outside the button's box.
		return tt.Image().RGBAAt(18, 30) != color.RGBA{255, 255, 255, 255}
	}
	if !ringed(true) {
		t.Error("no ring around the focused button")
	}
	if ringed(false) {
		t.Error("a ring around a button that turned it off")
	}
}

// TestPopupsOpenWhereTheyFit: a popover that does not fit below its
// anchor first shows above it, inside the window, and one that fits
// first shows below: no frame paints it elsewhere first.
func TestPopupsOpenWhereTheyFit(t *testing.T) {
	for _, tc := range []struct {
		name  string
		align style.Alignment
	}{{"bottom right", style.End}, {"top left", style.Start}} {
		open := NewSignal(false)
		var first *Rect
		tt := NewTester(func() {
			Column().Style(style.Width(style.Fill), style.Height(style.Fill), style.Padding(10), style.Justify(tc.align), style.Align(tc.align)).Children(func() {
				b := ButtonBase().Style(style.Width(80), style.Height(24)).Label("anchor").OnClick(func() { open.Set(true) })
				PopoverBase(b, open, func(panel Element) {
					panel.Style(style.Width(160), style.Height(120)).Draw(func(p *Painter, r Rect) {
						if first == nil {
							first = &r
						}
					})
				}, Placement{Offset: 4})
			})
		}, 300, 300)
		tt.Click("anchor")
		a, _ := tt.Find("anchor")
		if first == nil {
			t.Fatalf("%s: the popover was not painted", tc.name)
		}
		r := *first
		if r.X < 4 || r.X+r.W > 296 {
			t.Errorf("%s: the popover first shows at %v, out of the window", tc.name, r)
		}
		if tc.align == style.End && r.Y+r.H != a.Y-4 {
			t.Errorf("%s: the popover first shows at %v, not 4 DIPs above its anchor at %v", tc.name, r, a)
		}
		if tc.align == style.Start && (r.Y != a.Y+a.H+4 || r.X != a.X) {
			t.Errorf("%s: the popover first shows at %v, not 4 DIPs below its anchor at %v", tc.name, r, a)
		}
	}
}

// selectOf makes a SelectBase of the options a to d, those off disabled,
// for the disabled options' tests.
func selectOf(sel *Signal[string], off func(string) bool) func() {
	return func() {
		Column().Style(style.Padding(10), style.Align(style.Start)).Children(func() {
			s := SelectBase(sel)
			s.Trigger.Label("trigger").Style(style.Padding(4)).Children(func() { Text(func() string { return "Choice: " + sel.Get() }) })
			s.Popup(func(panel Element) {
				for _, v := range []string{"a", "b", "c", "d"} {
					s.Item(v).Label("opt-" + v).Style(style.Padding(4)).Disabled(func() bool { return off(v) }).Children(func() { Text(v) })
				}
			})
		})
	}
}

// TestSelectBaseDisabledItemPublic: Down passes a disabled option by.
func TestSelectBaseDisabledItemPublic(t *testing.T) {
	sel := NewSignal("a")
	tt := NewTester(selectOf(sel, func(v string) bool { return v == "b" }), 300, 300)
	if err := tt.Click("trigger"); err != nil {
		t.Fatal(err)
	}
	tt.Key(0, KeyDown)
	tt.Key(0, KeyEnter)
	if sel.Peek() != "c" {
		t.Errorf("Down and Enter choose %q, not c past the disabled b", sel.Peek())
	}
}

// TestSelectBaseDisabledItems: the keys and the pointer pass the
// disabled options by, the options open on the first that can be chosen
// when the choice is disabled, and with every option disabled nothing is
// highlighted or chosen.
func TestSelectBaseDisabledItems(t *testing.T) {
	sel := NewSignal("a")
	off := NewSignalFunc(map[string]bool{"b": true, "d": true}, func(a, b map[string]bool) bool { return false })
	tt := NewTester(selectOf(sel, func(v string) bool { return off.Get()[v] }), 300, 300)
	highlighted := func() string {
		for _, v := range []string{"a", "b", "c", "d"} {
			if tt.Focused("opt-" + v) {
				return v
			}
		}
		return ""
	}
	tt.Click("trigger")
	tt.Key(0, KeyDown)
	if h := highlighted(); h != "c" {
		t.Errorf("Down from a highlights %q, not c past the disabled b", h)
	}
	tt.Key(0, KeyDown)
	tt.Key(0, KeyEnd)
	if h := highlighted(); h != "c" {
		t.Errorf("Down and End onto the disabled d highlight %q", h)
	}
	tt.Key(0, KeyUp)
	if h := highlighted(); h != "a" {
		t.Errorf("Up from c highlights %q, not a past the disabled b", h)
	}
	tt.Key(0, KeyEnd)
	tt.Key(0, KeyHome)
	if h := highlighted(); h != "a" {
		t.Errorf("Home highlights %q", h)
	}
	tt.Key(0, KeyDown)
	tt.Key(0, KeyEnter)
	if sel.Peek() != "c" {
		t.Errorf("Down and Enter choose %q, not c", sel.Peek())
	}
	// The pointer neither highlights nor chooses a disabled option.
	tt.Click("trigger")
	tt.Hover("opt-b")
	if h := highlighted(); h != "c" {
		t.Errorf("the pointer on the disabled b highlights %q", h)
	}
	tt.Click("opt-b")
	if sel.Peek() != "c" || !tt.HasText("d") {
		t.Errorf("a click on the disabled b chooses %q, popup open %v", sel.Peek(), tt.HasText("d"))
	}
	tt.Key(0, KeyEscape)
	// A disabled choice leaves the highlight on the first option that
	// can be chosen.
	sel.Set("b")
	tt.Click("trigger")
	if h := highlighted(); h != "a" {
		t.Errorf("the popup of the disabled choice b highlights %q, not a", h)
	}
	tt.Key(0, KeyEscape)
	// With every option disabled, nothing is highlighted or chosen.
	off.Set(map[string]bool{"a": true, "b": true, "c": true, "d": true})
	tt.Click("trigger")
	tt.Key(0, KeyDown)
	tt.Key(0, KeyEnter)
	if h := highlighted(); h != "" || sel.Peek() != "b" {
		t.Errorf("with every option disabled, %q is highlighted and %q chosen", h, sel.Peek())
	}
}

// TestSliderBaseMapsItsContentBox: a press maps over the slider's
// content box, inside its padding, which holds the knob at the ends.
func TestSliderBaseMapsItsContentBox(t *testing.T) {
	value := NewSignal(0.0)
	tt := NewTester(func() {
		Column().Style(style.Align(style.Start), style.Padding(10)).Children(func() {
			SliderBase(value, 0, 100).Style(style.Width(120), style.Height(20), style.Padding(0, 10)).Label("volume")
		})
	}, 200, 100)
	r, _ := tt.Find("volume")
	// The content box spans 20 DIPs to 120 of the window: 100 DIPs.
	for _, tc := range []struct{ x, want float32 }{{r.X + 10, 0}, {r.X + 60, 50}, {r.X + 110, 100}, {r.X + 2, 0}, {r.X + 118, 100}} {
		tt.Press(Point{tc.x, r.Y + 10}, 0)
		tt.Release(Point{tc.x, r.Y + 10})
		if float32(value.Peek()) != tc.want {
			t.Errorf("pressing at %v sets %v, want %v", tc.x, value.Peek(), tc.want)
		}
	}
	tt.Key(0, KeyHome)
	if value.Peek() != 0 {
		t.Errorf("Home sets %v", value.Peek())
	}
	tt.Key(0, KeyRight)
	if value.Peek() != 1 {
		t.Errorf("Right sets %v", value.Peek())
	}
	tt.Key(0, KeyEnd)
	if value.Peek() != 100 {
		t.Errorf("End sets %v", value.Peek())
	}
}

// TestTabsBase: a click chooses a tab, the arrows go round, and End goes
// to the last.
func TestTabsBase(t *testing.T) {
	tab := NewSignal(0)
	tt := NewTester(func() {
		tabs := TabsBase(tab)
		tabs.List.Children(func() {
			for _, name := range []string{"One", "Two", "Three"} {
				tabs.Tab().Label(name).Style(style.Padding(4)).Children(func() { Text(name) })
			}
		})
	}, 300, 100)
	tt.Click("Three")
	if tab.Peek() != 2 {
		t.Fatalf("a click chooses tab %d", tab.Peek())
	}
	tt.Key(0, KeyRight)
	if tab.Peek() != 0 || !tt.Focused("One") {
		t.Errorf("Right from the last tab chooses %d, focused %v", tab.Peek(), tt.Focused("One"))
	}
	tt.Key(0, KeyEnd)
	if tab.Peek() != 2 || !tt.Focused("Three") {
		t.Errorf("End chooses %d", tab.Peek())
	}
}

// tabsOf makes a TabsBase of names, those off disabled.
func tabsOf(tab *Signal[int], names []string, off func(int) bool) func() {
	return func() {
		tabs := TabsBase(tab)
		tabs.List.Children(func() {
			for i, name := range names {
				tabs.Tab().Label(name).Style(style.Padding(4)).Disabled(func() bool { return off(i) }).Children(func() { Text(name) })
			}
		})
	}
}

// TestTabsBaseDisabledTabPublic: Right passes a disabled tab by.
func TestTabsBaseDisabledTabPublic(t *testing.T) {
	tab := NewSignal(0)
	tt := NewTester(tabsOf(tab, []string{"One", "Two", "Three"}, func(i int) bool { return i == 1 }), 300, 100)
	if err := tt.Click("One"); err != nil {
		t.Fatal(err)
	}
	tt.Key(0, KeyRight)
	if tab.Peek() != 2 {
		t.Errorf("Right from One chooses %d, not Three past the disabled Two", tab.Peek())
	}
}

// TestTabsBaseDisabledTabs: the keys go round past the disabled tabs,
// which a click does not choose and assistive technology reads disabled;
// with the others disabled, the keys stay on the tab chosen.
func TestTabsBaseDisabledTabs(t *testing.T) {
	tab := NewSignal(0)
	off := NewSignalFunc(map[int]bool{1: true, 3: true}, func(a, b map[int]bool) bool { return false })
	tt := NewTester(tabsOf(tab, []string{"One", "Two", "Three", "Four"}, func(i int) bool { return off.Get()[i] }), 300, 100)
	tt.Click("One")
	tt.Key(0, KeyRight)
	if tab.Peek() != 2 || !tt.Focused("Three") {
		t.Errorf("Right from One chooses %d, not Three past the disabled Two", tab.Peek())
	}
	tt.Key(0, KeyRight)
	if tab.Peek() != 0 || !tt.Focused("One") {
		t.Errorf("Right from Three chooses %d, not One round past the disabled Four", tab.Peek())
	}
	tt.Key(0, KeyLeft)
	if tab.Peek() != 2 || !tt.Focused("Three") {
		t.Errorf("Left from One chooses %d, not Three round past the disabled Four", tab.Peek())
	}
	tt.Key(0, KeyEnd)
	if tab.Peek() != 2 {
		t.Errorf("End chooses %d, not Three before the disabled Four", tab.Peek())
	}
	tt.Key(0, KeyHome)
	if tab.Peek() != 0 || !tt.Focused("One") {
		t.Errorf("Home chooses %d", tab.Peek())
	}
	tt.Click("Two")
	if tab.Peek() != 0 {
		t.Errorf("a click on the disabled Two chooses %d", tab.Peek())
	}
	if n := accessNode(t, tt.accessTree(), platform.RoleTab, "Two"); n.States&platform.AccessDisabled == 0 {
		t.Errorf("the disabled tab: %+v", n)
	}
	if n := accessNode(t, tt.accessTree(), platform.RoleTab, "One"); n.States&platform.AccessDisabled != 0 || n.States&platform.AccessChecked == 0 {
		t.Errorf("the tab chosen: %+v", n)
	}
	// With the others disabled, the keys stay on the tab chosen.
	off.Set(map[int]bool{1: true, 2: true, 3: true})
	tt.Frame()
	tt.Click("One")
	tt.Key(0, KeyRight)
	tt.Key(0, KeyEnd)
	if tab.Peek() != 0 || !tt.Focused("One") {
		t.Errorf("with the others disabled, the keys choose %d", tab.Peek())
	}
}

// TestTextInputBase: the base edits its text, without a look.
func TestTextInputBase(t *testing.T) {
	text := NewSignal("")
	tt := NewTester(func() {
		TextInputBase(text).Style(style.Width(100)).Label("name").AutoFocus()
	}, 200, 100)
	tt.Type("Ada")
	if text.Peek() != "Ada" {
		t.Errorf("typed %q", text.Peek())
	}
	st := tt.e.style(tt.find("name"))
	if st.Padding != (style.Edges{}) || st.BorderWidth != 0 || st.Background != (style.Color{}) {
		t.Errorf("the base has a look: padding %v, border %v, background %v", st.Padding, st.BorderWidth, st.Background)
	}
}

// TestAccordionBase: a click opens a section and focuses its header; the
// arrows, Home and End move between the headers; Space opens the one
// focused; Tab goes into an open section; assistive technology reads
// each header expanded or not.
func TestAccordionBase(t *testing.T) {
	open := []*Signal[bool]{NewSignal(true), NewSignal(false), NewSignal(false)}
	names := []string{"General", "Privacy", "Advanced"}
	tt := NewTester(func() {
		acc := AccordionBase()
		acc.Root.Style(style.Gap(4)).Children(func() {
			for i, name := range names {
				item := acc.Item(open[i])
				item.Trigger.Label(name).Style(style.Padding(4)).Children(func() { Text(name) })
				item.Panel(func(Element) { Button(name + " content") })
			}
		})
	}, 300, 300)
	tt.SetReduceMotion(true)
	if !tt.HasText("General content") || tt.HasText("Privacy content") {
		t.Fatalf("shows %q", tt.Texts())
	}
	tt.Click("Privacy")
	if !open[1].Peek() || !tt.HasText("Privacy content") || !tt.Focused("Privacy") {
		t.Fatalf("a click: open %v", open[1].Peek())
	}
	for _, step := range []struct {
		key  Key
		want string
	}{{KeyDown, "Advanced"}, {KeyDown, "Advanced"}, {KeyHome, "General"}, {KeyUp, "General"}, {KeyDown, "Privacy"}, {KeyEnd, "Advanced"}} {
		tt.Key(0, step.key)
		if !tt.Focused(step.want) {
			t.Fatalf("%v did not move to %s", step.key, step.want)
		}
	}
	tt.Key(0, KeySpace)
	if !open[2].Peek() {
		t.Error("Space did not open Advanced")
	}
	// Tab goes into the content of a section open.
	tt.Key(Shift, KeyTab)
	if !tt.Focused("Privacy content") {
		t.Error("Shift+Tab did not go into Privacy's content")
	}
	for i, name := range names {
		if n := accessNode(t, tt.accessTree(), platform.RoleDisclosure, name); (n.States&platform.AccessExpanded != 0) != open[i].Peek() {
			t.Errorf("%s: %+v", name, n)
		}
	}
}

// TestCheckboxStateBase: a box of rows some of which are checked reads
// mixed; a click checks it, and the app all the rows; Space on it then
// unchecks it, and again checks it.
func TestCheckboxStateBase(t *testing.T) {
	rows := []*Signal[bool]{NewSignal(true), NewSignal(false), NewSignal(true)}
	all := NewMemo(func() CheckState {
		n := 0
		for _, r := range rows {
			if r.Get() {
				n++
			}
		}
		switch n {
		case len(rows):
			return CheckOn
		case 0:
			return CheckOff
		}
		return CheckMixed
	})
	state := NewSignal(all.Peek())
	tt := NewTester(func() {
		Column().Style(style.Align(style.Start)).Children(func() {
			Watch(all.Get, func(s, _ CheckState) { state.Set(s) })
			Watch(state.Get, func(s, _ CheckState) {
				if s != CheckMixed {
					for _, r := range rows {
						r.Set(s == CheckOn)
					}
				}
			})
			CheckboxStateBase(state).Style(style.Width(20), style.Height(20)).Label("all")
			CheckboxState(state, "themed")
		})
	}, 200, 200)
	states := func(label string) platform.AccessStates {
		return accessNode(t, tt.accessTree(), platform.RoleCheckBox, label).States
	}
	if s := states("all"); s&platform.AccessMixed == 0 || s&platform.AccessChecked != 0 {
		t.Fatalf("some rows checked: states %b, not mixed", s)
	}
	if states("themed")&platform.AccessMixed == 0 {
		t.Error("the themed check box is not mixed")
	}
	checked := func() []bool {
		var c []bool
		for _, r := range rows {
			c = append(c, r.Peek())
		}
		return c
	}
	tt.Click("all")
	if state.Peek() != CheckOn || !slices.Equal(checked(), []bool{true, true, true}) {
		t.Fatalf("a click on mixed: %v, rows %v", state.Peek(), checked())
	}
	if s := states("all"); s&platform.AccessChecked == 0 || s&platform.AccessMixed != 0 {
		t.Errorf("all rows checked: states %b", s)
	}
	if !tt.Focused("all") {
		t.Fatal("the click did not focus the check box")
	}
	tt.Key(0, KeySpace)
	if state.Peek() != CheckOff || slices.Contains(checked(), true) {
		t.Errorf("Space on checked: %v, rows %v", state.Peek(), checked())
	}
	tt.Key(0, KeySpace)
	if state.Peek() != CheckOn {
		t.Errorf("Space on unchecked: %v", state.Peek())
	}
}
