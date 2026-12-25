package ui

import (
	"image/color"
	"slices"
	"testing"

	"github.com/egoist/mygo/internal/platform"
	"github.com/egoist/mygo/style"
)

// focusedOf returns which of labels has the focus, "" for none.
func focusedOf(tt *Tester, labels ...string) string {
	for _, l := range labels {
		if tt.Focused(l) {
			return l
		}
	}
	return ""
}

// tabs presses Tab (or Shift+Tab) n times and returns where the focus
// went each time.
func tabs(tt *Tester, mods Modifiers, n int, labels ...string) []string {
	var got []string
	for range n {
		tt.Key(mods, KeyTab)
		got = append(got, focusedOf(tt, labels...))
	}
	return got
}

func TestRadioGroupArrowsChoose(t *testing.T) {
	size := NewSignal("Medium")
	labels := []string{"Before", "Small", "Medium", "Large", "After"}
	tt := NewTester(func() {
		Column().Style(style.Padding(10), style.Gap(8)).Children(func() {
			Button("Before")
			RadioGroup(func() {
				for _, s := range []string{"Small", "Medium", "Large"} {
					Radio(size, s, s)
				}
			}).Label("Size")
			Button("After")
		})
	}, 400, 300)
	// Tab goes to the one chosen.
	if got := tabs(tt, 0, 2, labels...); !slices.Equal(got, []string{"Before", "Medium"}) {
		t.Fatalf("Tab went %q", got)
	}
	before := tt.Stats()
	tt.Key(0, KeyDown)
	if size.Peek() != "Large" || !tt.Focused("Large") || !tt.Checked("Large") || tt.Checked("Medium") {
		t.Fatalf("Down chose %q", size.Peek())
	}
	// A choice changes the two radio buttons alone: their dots repaint,
	// nothing lays out.
	if d := diff(tt.Stats(), before); d.Measured != 0 || d.Made != 0 || d.Painted > 12 {
		t.Errorf("a choice: %+v", d)
	}
	tt.Key(0, KeyDown) // round to the first
	tt.Key(0, KeyRight)
	if size.Peek() != "Medium" {
		t.Errorf("Down, Right chose %q", size.Peek())
	}
	tt.Key(0, KeyEnd)
	tt.Key(0, KeyHome)
	if size.Peek() != "Small" {
		t.Errorf("End, Home chose %q", size.Peek())
	}
	if got := tabs(tt, 0, 1, labels...); got[0] != "After" {
		t.Errorf("Tab went to %q", got[0])
	}
	acc := tt.accessTree()
	g := accessNode(t, acc, platform.RoleRadioGroup, "Size")
	n := 0
	for _, x := range acc.Nodes {
		if x.Role == platform.RoleRadio && acc.Nodes[x.Parent].ID == g.ID {
			n++
		}
	}
	if n != 3 {
		t.Errorf("the radio group holds %d radio buttons", n)
	}
	if r := accessNode(t, acc, platform.RoleRadio, "Small"); r.States&platform.AccessChecked == 0 {
		t.Errorf("the one chosen reads %+v", r)
	}
	if u := tt.Untracked(); len(u) > 0 {
		t.Errorf("untracked reads: %v", u)
	}
}

func TestRadioGroupEntersAtTheOneChosen(t *testing.T) {
	value := NewSignal("")
	labels := []string{"a", "b", "c", "After"}
	tt := NewTester(func() {
		Column().Style(style.Padding(10), style.Gap(8)).Children(func() {
			RadioGroup(func() {
				for _, v := range []string{"a", "b", "c"} {
					RadioBase(value, v).Label(v).Children(func() { Text(v) })
				}
			}).Label("Letters")
			Button("After")
		})
	}, 400, 300)
	// None chosen: Tab enters at the first.
	if got := tabs(tt, 0, 1, labels...); got[0] != "a" {
		t.Fatalf("Tab went to %q", got[0])
	}
	tt.Click("b")
	if got := tabs(tt, 0, 1, labels...); value.Peek() != "b" || got[0] != "After" {
		t.Fatalf("chose %q, then Tab went to %q", value.Peek(), got[0])
	}
	value.Set("c") // as another control would
	tt.Frame()
	if got := tabs(tt, Shift, 1, labels...); got[0] != "c" {
		t.Errorf("Shift+Tab back into the group went to %q, not to the one chosen", got[0])
	}
}

// The arrows, Home and End choose among the radio buttons alone, and
// click no button beside them, which Tab reaches instead.
func TestRadioGroupPassesOverOtherControls(t *testing.T) {
	item, removed := NewSignal("b"), []string(nil)
	labels := []string{"Before", "a", "Remove a", "b", "Remove b", "c", "Remove c", "After"}
	tt := NewTester(func() {
		Column().Style(style.Padding(10), style.Gap(8)).Children(func() {
			Button("Before")
			RadioGroup(func() {
				for _, v := range []string{"a", "b", "c"} {
					Row().Children(func() {
						Radio(item, v, v)
						Button("Remove " + v).OnClick(func() { removed = append(removed, v) })
					})
				}
			}).Label("Items")
			Button("After")
		})
	}, 400, 300)
	if got := tabs(tt, 0, 6, labels...); !slices.Equal(got, []string{"Before", "Remove a", "b", "Remove b", "Remove c", "After"}) {
		t.Fatalf("Tab went %q, not to the one chosen and each button", got)
	}
	if got := tabs(tt, Shift, 3, labels...); got[2] != "b" {
		t.Fatalf("Shift+Tab went %q, not back to the one chosen", got)
	}
	for _, step := range []struct {
		key  Key
		want string
	}{{KeyDown, "c"}, {KeyDown, "a"}, {KeyUp, "c"}, {KeyHome, "a"}, {KeyEnd, "c"}} {
		tt.Key(0, step.key)
		if item.Peek() != step.want || !tt.Focused(step.want) {
			t.Errorf("%v chose %q, want %q", step.key, item.Peek(), step.want)
		}
	}
	// From a button the arrows choose nothing: it is no choice.
	tt.Key(0, KeyTab)
	tt.Key(0, KeyDown)
	if item.Peek() != "c" || !tt.Focused("Remove c") {
		t.Errorf("Down on a button chose %q", item.Peek())
	}
	if len(removed) > 0 {
		t.Errorf("the arrows clicked the buttons of %q", removed)
	}
}

// Radios disabled while the group is made, and enabled after, are one
// stop of Tab, which enters at the one chosen.
func TestRadioGroupEnabledLater(t *testing.T) {
	off, size := NewSignal(true), NewSignal("Large")
	labels := []string{"Before", "Small", "Large", "After"}
	tt := NewTester(func() {
		Column().Style(style.Padding(10), style.Gap(8)).Children(func() {
			Button("Before")
			RadioGroup(func() {
				Radio(size, "Small", "Small").Disabled(off)
				Radio(size, "Large", "Large").Disabled(off)
			}).Label("Size")
			Button("After")
		})
	}, 400, 300)
	if s := tt.StaticEffects(); len(s) > 0 {
		t.Errorf("static effects: %v", s)
	}
	if got := tabs(tt, 0, 2, labels...); !slices.Equal(got, []string{"Before", "After"}) {
		t.Fatalf("disabled, Tab went %q", got)
	}
	off.Set(false)
	tt.Frame()
	if got := tabs(tt, Shift, 2, labels...); !slices.Equal(got, []string{"Large", "Before"}) {
		t.Fatalf("enabled, Shift+Tab went %q, not into the group at the one chosen and on out of it", got)
	}
	if got := tabs(tt, 0, 2, labels...); !slices.Equal(got, []string{"Large", "After"}) {
		t.Errorf("enabled, Tab went %q", got)
	}
}

// Radios a For makes after the group, empty as it is made, are one stop
// of Tab, which enters at the one chosen, and the arrows choose among
// all those there, as they come and go (#3750).
func TestRadioGroupFollowsLateRadios(t *testing.T) {
	rows, size := NewSignalFunc([]string(nil), slices.Equal[[]string]), NewSignal("")
	labels := []string{"Before", "Small", "Medium", "Large", "After"}
	tt := NewTester(func() {
		Column().Style(style.Padding(10), style.Gap(8)).Children(func() {
			Button("Before")
			RadioGroup(func() {
				For(rows.Get, func(s string) string { return s }, func(s string) {
					Radio(size, s, s)
				})
			}).Label("Size")
			Button("After")
		})
	}, 400, 300)
	if s := tt.StaticEffects(); len(s) > 0 {
		t.Errorf("static effects: %v", s)
	}
	if got := tabs(tt, 0, 2, labels...); !slices.Equal(got, []string{"Before", "After"}) {
		t.Fatalf("empty, Tab went %q", got)
	}
	rows.Set([]string{"Small", "Medium"})
	tt.Frame()
	if got := tabs(tt, Shift, 2, labels...); !slices.Equal(got, []string{"Small", "Before"}) {
		t.Fatalf("none chosen, Shift+Tab went %q, not into the group at the first and on out of it", got)
	}
	if got := tabs(tt, 0, 2, labels...); !slices.Equal(got, []string{"Small", "After"}) {
		t.Fatalf("none chosen, Tab went %q", got)
	}
	// A radio coming later still is one of them.
	rows.Set([]string{"Small", "Medium", "Large"})
	size.Set("Medium")
	tt.Frame()
	if got := tabs(tt, Shift, 1, labels...); got[0] != "Medium" {
		t.Fatalf("Shift+Tab went to %q, not to the one chosen", got[0])
	}
	tt.Key(0, KeyDown)
	if size.Peek() != "Large" || !tt.Focused("Large") {
		t.Fatalf("Down chose %q", size.Peek())
	}
	tt.Key(0, KeyDown) // round to the first
	if size.Peek() != "Small" {
		t.Fatalf("Down from the last chose %q", size.Peek())
	}
	if got := tabs(tt, 0, 1, labels...); got[0] != "After" {
		t.Fatalf("Tab went to %q", got[0])
	}
	// The one chosen gone, Tab enters at the first there.
	rows.Set([]string{"Medium", "Large"})
	tt.Frame()
	if got := tabs(tt, Shift, 2, labels...); !slices.Equal(got, []string{"Medium", "Before"}) {
		t.Errorf("the one chosen gone, Shift+Tab went %q", got)
	}
}

func TestToggle(t *testing.T) {
	bold := NewSignal(false)
	tt := NewTester(func() { Toggle(bold, "Bold") }, 300, 200)
	tt.Click("Bold")
	if !bold.Peek() || !tt.Checked("Bold") {
		t.Fatalf("a click: bold %v", bold.Peek())
	}
	n := accessNode(t, tt.accessTree(), platform.RoleToggleButton, "Bold")
	if n.States&platform.AccessChecked == 0 {
		t.Errorf("pressed, it reads %+v", n)
	}
	before := tt.Stats()
	tt.Key(0, KeySpace)
	if bold.Peek() {
		t.Error("Space did not let it go")
	}
	if d := diff(tt.Stats(), before); d.Measured != 0 || d.Bindings > 1 || d.Painted > 3 {
		t.Errorf("letting it go: %+v", d)
	}
	tt.Key(0, KeyEnter)
	if !bold.Peek() {
		t.Error("Enter did not press it")
	}
}

func TestToggleGroupIsOneTabStop(t *testing.T) {
	bold, italic, under := NewSignal(false), NewSignal(true), NewSignal(false)
	labels := []string{"Before", "B", "I", "U", "After"}
	tt := NewTester(func() {
		Column().Style(style.Padding(10), style.Gap(8), style.Align(style.Start)).Children(func() {
			Button("Before")
			ToggleGroup(func() {
				Toggle(bold, "B")
				Toggle(italic, "I")
				Toggle(under, "U")
			}).Label("Style")
			Button("After")
		})
	}, 400, 300)
	if got := tabs(tt, 0, 3, labels...); !slices.Equal(got, []string{"Before", "B", "After"}) {
		t.Fatalf("Tab went %q", got)
	}
	tt.Key(Shift, KeyTab)
	var went []string
	for _, k := range []Key{KeyRight, KeyRight, KeyRight, KeyLeft, KeyEnd, KeyHome, KeyDown} {
		tt.Key(0, k)
		went = append(went, focusedOf(tt, labels...))
	}
	if want := []string{"I", "U", "B", "U", "U", "B", "I"}; !slices.Equal(went, want) {
		t.Fatalf("the arrows went %q, not %q", went, want)
	}
	if bold.Peek() || !italic.Peek() {
		t.Fatal("the arrows pressed toggles")
	}
	tt.Key(0, KeySpace)
	if italic.Peek() {
		t.Fatal("Space did not let I go")
	}
	// Tab leaves the group, and comes back where it left it.
	if got := tabs(tt, 0, 1, labels...); got[0] != "After" {
		t.Fatalf("Tab from the group went to %q", got[0])
	}
	if got := tabs(tt, Shift, 1, labels...); got[0] != "I" {
		t.Errorf("Shift+Tab back into the group went to %q", got[0])
	}
	// The toggles look as segments, the one pressed raised from the
	// track.
	e := tt.e
	id := tt.find("B")
	if st := e.styles.get(e.n(id).base); st.Checked == nil || st.Checked.Background != resolved(choiceLooksOf().segment).Checked.Background {
		t.Errorf("a toggle in a group looks %+v", st)
	}
	g := accessNode(t, tt.accessTree(), platform.RoleGroup, "Style")
	if b := accessNode(t, tt.accessTree(), platform.RoleToggleButton, "B"); tt.accessTree().Nodes[b.Parent].ID != g.ID {
		t.Error("the toggle is not in its group")
	}
}

// Toggles hidden while the group is made, and shown after, are one stop of
// Tab with the others, and Choice counts them.
func TestToggleGroupShownLater(t *testing.T) {
	shown, bold, italic := NewSignal(false), NewSignal(false), NewSignal(false)
	labels := []string{"Before", "B", "I", "After"}
	var ch *ChoiceElement
	tt := NewTester(func() {
		Column().Style(style.Padding(10), style.Gap(8), style.Align(style.Start)).Children(func() {
			Button("Before")
			ch = ToggleGroup(func() {
				Toggle(bold, "B").Hidden(func() bool { return !shown.Get() })
				Toggle(italic, "I")
			})
			ch.Label("Style")
			Button("After")
		})
	}, 400, 300)
	if id := ch.Choice(1).id; id != tt.find("I") {
		t.Errorf("Choice(1) is %d, not I", id)
	}
	shown.Set(true)
	tt.Frame()
	tt.Click("Before")
	if got := tabs(tt, 0, 2, labels...); !slices.Equal(got, []string{"B", "After"}) {
		t.Errorf("shown, Tab went %q", got)
	}
}

func TestToggleGroupInToolbar(t *testing.T) {
	bold := NewSignal(true)
	labels := []string{"Cut", "Bold", "Italic", "Paste", "After"}
	tt := NewTester(func() {
		Column().Children(func() {
			Toolbar(func() {
				Button("Cut")
				ToggleGroup(func() {
					Toggle(bold, "Bold")
					Toggle(NewSignal(false), "Italic")
				}).Label("Style")
				Button("Paste")
			}).Label("Format")
			Button("After")
		})
	}, 500, 200)
	acc := tt.accessTree()
	tb := accessNode(t, acc, platform.RoleToolbar, "Format")
	b := accessNode(t, acc, platform.RoleToggleButton, "Bold")
	if b.States&platform.AccessChecked == 0 {
		t.Errorf("Bold reads %+v", b)
	}
	group := acc.Nodes[b.Parent]
	if group.Label != "Style" || acc.Nodes[group.Parent].ID != tb.ID {
		t.Errorf("the toggle is in %+v", group)
	}
	// The arrows go through the group and on along the toolbar.
	tt.Click("Cut")
	var went []string
	for _, k := range []Key{KeyRight, KeyRight, KeyRight} {
		tt.Key(0, k)
		went = append(went, focusedOf(tt, labels...))
	}
	if want := []string{"Bold", "Italic", "Paste"}; !slices.Equal(went, want) {
		t.Errorf("the arrows went %q, not %q", went, want)
	}
}

func TestCheckboxGroup(t *testing.T) {
	mail, calendar := NewSignal(false), NewSignal(false)
	tt := NewTester(func() {
		CheckboxGroup("Notifications", func() {
			Checkbox(mail, "Mail")
			Checkbox(calendar, "Calendar")
		})
	}, 300, 200)
	tt.Click("Notifications")
	if !mail.Peek() || !calendar.Peek() || !tt.Checked("Notifications") {
		t.Fatalf("a click on the group: %v %v", mail.Peek(), calendar.Peek())
	}
	tt.Click("Mail")
	if n := accessNode(t, tt.accessTree(), platform.RoleCheckBox, "Notifications"); n.States&platform.AccessMixed == 0 || n.States&platform.AccessChecked != 0 {
		t.Fatalf("with one of two: %+v", n)
	}
	// Mixed, a click checks them all; all, it checks none.
	tt.Click("Notifications")
	if !mail.Peek() || !calendar.Peek() {
		t.Fatalf("from mixed: %v %v", mail.Peek(), calendar.Peek())
	}
	tt.Key(0, KeySpace)
	if mail.Peek() || calendar.Peek() {
		t.Errorf("Space with all checked: %v %v", mail.Peek(), calendar.Peek())
	}
	accessNode(t, tt.accessTree(), platform.RoleGroup, "Notifications")
	if u := tt.Untracked(); len(u) > 0 {
		t.Errorf("untracked reads: %v", u)
	}
}

func TestCheckboxGroupFollowsRowsAddedLater(t *testing.T) {
	rows := NewSignal(0)
	boxes := []*Signal[bool]{NewSignal(false), NewSignal(false), NewSignal(false)}
	names := []string{"a", "b", "c"}
	tt := NewTester(func() {
		CheckboxGroup("Letters", func() {
			For(func() []int { return []int{0, 1, 2}[:rows.Get()] }, func(i int) int { return i }, func(i int) { Checkbox(boxes[i], names[i]) })
		})
	}, 300, 200)
	if s := tt.StaticEffects(); len(s) > 0 {
		t.Errorf("static effects: %v", s)
	}
	rows.Set(2)
	tt.Frame()
	tt.Click("Letters")
	if !boxes[0].Peek() || !boxes[1].Peek() || !tt.Checked("Letters") {
		t.Fatalf("a click on the group with two rows: %v %v, group checked %v", boxes[0].Peek(), boxes[1].Peek(), tt.Checked("Letters"))
	}
	rows.Set(3)
	tt.Frame()
	if n := accessNode(t, tt.accessTree(), platform.RoleCheckBox, "Letters"); n.States&platform.AccessMixed == 0 || n.States&platform.AccessChecked != 0 {
		t.Fatalf("two of three checked: %+v", n)
	}
	tt.Click("Letters")
	if !boxes[2].Peek() {
		t.Fatalf("a click from mixed left the row added last unchecked")
	}
	rows.Set(2)
	boxes[2].Set(false)
	tt.Frame()
	if !tt.Checked("Letters") {
		t.Errorf("with the unchecked row gone, the group is not checked")
	}
	if u := tt.Untracked(); len(u) > 0 {
		t.Errorf("untracked reads: %v", u)
	}
}

// A check box a For adds inside a CheckboxGroup within another tells
// both: the outer one checks it too.
func TestNestedCheckboxGroupFollowsRowsAddedLater(t *testing.T) {
	more := NewSignal(false)
	mail, push := NewSignal(false), NewSignal(false)
	tt := NewTester(func() {
		CheckboxGroup("All", func() {
			CheckboxGroup("Alerts", func() {
				Checkbox(mail, "Mail")
				Show(more.Get, func() { Checkbox(push, "Push") })
			})
		})
	}, 300, 300)
	tt.Click("Mail")
	if !tt.Checked("All") {
		t.Fatalf("with its only box checked, the outer group is not checked")
	}
	more.Set(true)
	tt.Frame()
	if n := accessNode(t, tt.accessTree(), platform.RoleCheckBox, "All"); n.States&platform.AccessMixed == 0 {
		t.Fatalf("with one of two checked, the outer group: %+v", n)
	}
	tt.Click("All")
	if !push.Peek() {
		t.Fatalf("a click on the outer group left the box added later unchecked")
	}
	if u := tt.Untracked(); len(u) > 0 {
		t.Errorf("untracked reads: %v", u)
	}
}

func TestToggleBases(t *testing.T) {
	on := NewSignal(false)
	radio := NewSignal("a")
	tt := NewTester(func() {
		th := *Current().Theme()
		th.Background = style.RGB(255, 255, 255)
		Current().SetTheme(&th)
		Column().Style(style.Width(style.Fill), style.Height(style.Fill), style.Align(style.Start), style.Gap(4), style.Background(style.Palette.Background)).Children(func() {
			ToggleBase(on).Label("toggle").Style(style.Width(20), style.Height(20))
			RadioBase(radio, "a").Label("a").Style(style.Width(20), style.Height(20))
			RadioBase(radio, "b").Label("b").Style(style.Width(20), style.Height(20))
		})
	}, 200, 200)
	// Without a look: nothing drawn but the background.
	img := tt.Image()
	white := color.RGBA{255, 255, 255, 255}
	for y := range img.Rect.Dy() {
		for x := range img.Rect.Dx() {
			if c := img.RGBAAt(x, y); c != white {
				t.Fatalf("a base drew %v at (%d, %d)", c, x, y)
			}
		}
	}
	tt.Click("toggle")
	tt.Click("b")
	if !on.Peek() || radio.Peek() != "b" {
		t.Fatalf("clicks: toggle %v, radio %q", on.Peek(), radio.Peek())
	}
	acc := tt.accessTree()
	for label, role := range map[string]platform.AccessRole{"toggle": platform.RoleToggleButton, "b": platform.RoleRadio, "a": platform.RoleRadio} {
		n := accessNode(t, acc, role, label)
		if got, want := n.States&platform.AccessChecked != 0, label != "a"; got != want {
			t.Errorf("%s is checked %v to assistive technology, want %v", label, got, want)
		}
	}
}

// TestCheckboxState: a box that can be mixed shows a dash while mixed and
// a check while on, tells assistive technology so, and a click checks it,
// then clears it.
func TestCheckboxState(t *testing.T) {
	all := NewSignal(CheckMixed)
	tt := NewTester(func() { CheckboxState(all, "Select all") }, 300, 100)
	center := func() color.RGBA {
		r := box(t, tt, "Select all")
		return pixel(tt, Point{r.X + 8, r.Y + r.H/2})
	}
	ink := tt.e.theme.Resolve(tt.e.theme.AccentText)
	inkRGBA := color.RGBA{ink.R, ink.G, ink.B, 255}
	if c := center(); c != inkRGBA {
		t.Errorf("mixed: the middle of the box %v, want the dash %v", c, inkRGBA)
	}
	if n := accessNode(t, tt.accessTree(), platform.RoleCheckBox, "Select all"); n.States&platform.AccessMixed == 0 {
		t.Errorf("mixed: %+v", n)
	}
	tt.Click("Select all")
	if all.Peek() != CheckOn || !tt.Checked("Select all") {
		t.Fatalf("a click from mixed: %v", all.Peek())
	}
	if c := center(); c == inkRGBA {
		t.Error("checked: a dash in the middle of the box")
	}
	tt.Click("Select all")
	if all.Peek() != CheckOff || tt.Checked("Select all") {
		t.Errorf("a click when on: %v", all.Peek())
	}
	if u := tt.Untracked(); len(u) > 0 {
		t.Errorf("untracked reads: %v", u)
	}
}
