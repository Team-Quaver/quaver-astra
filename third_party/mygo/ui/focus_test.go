package ui

import (
	"fmt"
	"slices"
	"testing"

	"github.com/egoist/mygo/internal/platform"
	"github.com/egoist/mygo/style"
)

// combo makes a field with a list attached to it, as a combobox does, and
// a button outside it; left counts what the combo's OnFocusLeave told.
type combo struct {
	open, focusList, late *Signal[bool]
	left                  int
}

func newCombo() *combo {
	return &combo{open: NewSignal(false), focusList: NewSignal(false), late: NewSignal(false)}
}

func (m *combo) view() {
	Row().Style(style.Align(style.Start), style.Gap(10)).Children(func() {
		var field Element
		Column().OnFocusLeave(func() { m.left++ }).Children(func() {
			field = ButtonBase().Style(style.Width(60), style.Height(20)).Label("field")
		})
		ButtonBase().Style(style.Width(60), style.Height(20)).Label("other")
		Show(m.late.Get, func() {
			ButtonBase().Style(style.Width(60), style.Height(20)).Label("late").AutoFocus()
		})
		Show(m.open.Get, func() {
			AttachTo(field, Placement{}, func(Element) {
				opt := ButtonBase().Style(style.Width(60), style.Height(20)).Label("option")
				if m.focusList.Peek() {
					opt.AutoFocus()
				}
			})
		})
	})
}

func TestOnFocusLeave(t *testing.T) {
	m := newCombo()
	tt := NewTester(m.view, 300, 200)
	m.open.Set(true)
	tt.Frame()
	if err := tt.Click("field"); err != nil {
		t.Fatal(err)
	}
	if m.left != 0 {
		t.Fatal("the focus moving into the element left it")
	}
	if err := tt.Click("option"); err != nil {
		t.Fatal(err)
	}
	if !tt.Focused("option") || m.left != 0 {
		t.Fatalf("the focus on the attached list %v, left %d times; want it inside", tt.Focused("option"), m.left)
	}
	if err := tt.Click("field"); err != nil {
		t.Fatal(err)
	}
	if err := tt.Click("other"); err != nil {
		t.Fatal(err)
	}
	if m.left != 1 {
		t.Fatalf("the focus moving outside left %d times, want once", m.left)
	}
	tt.Frame()
	if m.left != 1 {
		t.Fatal("OnFocusLeave told it again in the next frame")
	}
	// Back in, then the window loses the keyboard: the focus goes nowhere.
	if err := tt.Click("field"); err != nil {
		t.Fatal(err)
	}
	tt.SetFocused(false)
	if m.left != 2 {
		t.Fatalf("the window losing the keyboard left %d times, want 2 in all", m.left)
	}
	tt.SetFocused(true)
	if m.left != 2 {
		t.Fatal("the focus coming back left")
	}
}

// TestOnFocusLeaveToAnElementMadeAfter moves the focus to an element made
// as it shows (AutoFocus).
func TestOnFocusLeaveToAnElementMadeAfter(t *testing.T) {
	m := newCombo()
	tt := NewTester(m.view, 300, 200)
	if err := tt.Click("field"); err != nil {
		t.Fatal(err)
	}
	m.late.Set(true)
	tt.Frame()
	if !tt.Focused("late") || m.left != 1 {
		t.Fatalf("the focus on late %v, left %d times; want once", tt.Focused("late"), m.left)
	}
}

// TestOnFocusLeaveIntoAListOpening opens the list as the focus moves into
// it: not out of the combo; the list closing with the focus in it gives
// the focus back to the field.
func TestOnFocusLeaveIntoAListOpening(t *testing.T) {
	m := newCombo()
	tt := NewTester(m.view, 300, 200)
	if err := tt.Click("field"); err != nil {
		t.Fatal(err)
	}
	m.focusList.Set(true)
	m.open.Set(true)
	tt.Frame()
	tt.Frame()
	if !tt.Focused("option") || m.left != 0 {
		t.Fatalf("the focus on the new list %v, left %d times; want it inside", tt.Focused("option"), m.left)
	}
	if tt.FrameRequested() {
		t.Fatal("frames go on")
	}
	m.open.Set(false)
	tt.Frame()
	tt.Frame()
	if m.left != 0 || !tt.Focused("field") {
		t.Fatalf("the focus going away with the list left the combo %d times, field focused %v", m.left, tt.Focused("field"))
	}
}

func TestFocusTakesText(t *testing.T) {
	name, ro := NewSignal(""), NewSignal("read")
	var c *Context
	tt := NewTester(func() {
		c = Current()
		Column().Children(func() {
			TextInput(name).Label("name")
			TextInput(ro).ReadOnly(true).Label("fixed")
			Button("go")
			Box().Style(style.Width(40), style.Height(20)).Label("term").Focusable().TextClient(&fakeTextClient{})
		})
	}, 300, 200)
	if c.FocusTakesText() {
		t.Fatal("nothing focused takes text")
	}
	for _, k := range []struct {
		click string
		want  bool
	}{{"name", true}, {"go", false}, {"fixed", false}, {"term", true}} {
		if err := tt.Click(k.click); err != nil {
			t.Fatal(err)
		}
		if !tt.Focused(k.click) {
			t.Fatalf("%s has no focus", k.click)
		}
		if got := c.FocusTakesText(); got != k.want {
			t.Errorf("%s focused: FocusTakesText %v, want %v", k.click, got, k.want)
		}
		if active := tt.TextInputState().Active; k.click != "fixed" && active != k.want {
			t.Errorf("%s focused: the window takes text %v, FocusTakesText says %v", k.click, active, k.want)
		}
	}
	if err := tt.Click("name"); err != nil {
		t.Fatal(err)
	}
	tt.e.event(platform.SurfaceEvent{Kind: platform.SurfaceBlur})
	if c.FocusTakesText() {
		t.Fatal("a window without the keyboard takes text")
	}
}

// fakeTextClient is a TextClient taking text, for FocusTakesText.
type fakeTextClient struct{ text string }

func (f *fakeTextClient) InsertText(s string, _ bool, _, _ int) { f.text += s }
func (f *fakeTextClient) Compose(string, int, bool, int, int)   {}
func (f *fakeTextClient) EndComposition()                       {}
func (f *fakeTextClient) TextInputState() TextInputState {
	return TextInputState{Text: f.text, Start: len(f.text), End: len(f.text), Caret: Rect{W: 1, H: 10}}
}

func TestFocusGroupIsOneTabStop(t *testing.T) {
	labels := []string{"Before", "Cut", "Bold", "Paste", "After"}
	bold := NewSignal(false)
	tt := NewTester(func() {
		Column().Style(style.Padding(10), style.Gap(8)).Children(func() {
			Button("Before")
			Row().Role(RoleToolbar).Label("Edit").FocusGroup(Horizontal).Children(func() {
				Button("Cut")
				Toggle(bold, "Bold")
				Button("Paste")
			})
			Button("After")
		})
	}, 500, 300)
	if got := tabs(tt, 0, 4, labels...); !slices.Equal(got, []string{"Before", "Cut", "After", "Before"}) {
		t.Fatalf("Tab went %q", got)
	}
	tt.Key(0, KeyTab) // into the group
	var arrows []string
	for _, k := range []Key{KeyRight, KeyRight, KeyRight, KeyLeft, KeyEnd, KeyHome, KeyEnd, KeyDown} {
		tt.Key(0, k)
		arrows = append(arrows, focusedOf(tt, labels...))
	}
	if want := []string{"Bold", "Paste", "Cut", "Paste", "Paste", "Cut", "Paste", "Paste"}; !slices.Equal(arrows, want) {
		t.Fatalf("the arrows went %q, not %q", arrows, want)
	}
	// Tab leaves the group, and comes back where it left it.
	if got := tabs(tt, 0, 1, labels...); got[0] != "After" {
		t.Fatalf("Tab from the group went to %q", got[0])
	}
	if got := tabs(tt, Shift, 1, labels...); got[0] != "Paste" {
		t.Errorf("Shift+Tab back into the group went to %q", got[0])
	}
	if got := tabs(tt, Shift, 1, labels...); got[0] != "Before" {
		t.Errorf("Shift+Tab out of the group went to %q", got[0])
	}
}

// TestFocusGroupRightToLeft checks that Left moves to the next element of
// a group laid out right to left, and Vertical takes Up and Down alone.
func TestFocusGroupRightToLeft(t *testing.T) {
	labels := []string{"A", "B", "C"}
	tt := NewTester(func() {
		Row().FocusGroup(Horizontal).Direction(RightToLeft).Children(func() {
			Button("A")
			Button("B")
		})
		Column().FocusGroup(Vertical).Children(func() {
			Button("C")
			Button("D")
		})
	}, 400, 300)
	tt.Key(0, KeyTab)
	tt.Key(0, KeyLeft)
	if got := focusedOf(tt, labels...); got != "B" {
		t.Fatalf("Left right to left went to %q", got)
	}
	tt.Key(0, KeyTab)
	tt.Key(0, KeyRight)
	if !tt.Focused("C") {
		t.Fatal("Right moved the focus in a vertical group")
	}
	tt.Key(0, KeyDown)
	if !tt.Focused("D") {
		t.Fatal("Down did not move the focus in a vertical group")
	}
}

// TestFocusGroupEntersAtTheCheckedOne checks that Tab enters a radio
// group at the element checked, and a group of other roles at the one
// that had the focus last.
func TestFocusGroupEntersAtTheCheckedOne(t *testing.T) {
	tt := NewTester(func() {
		Button("Before")
		Row().Role(RoleRadioGroup).FocusGroup(Horizontal).Children(func() {
			Box().Focusable().Label("One")
			Box().Focusable().Label("Two").Checked(true)
		})
	}, 400, 300)
	tabs(tt, 0, 2)
	if !tt.Focused("Two") {
		t.Fatal("Tab did not enter the radio group at the checked one")
	}
}

// TestFocusGroupEntersAtItsFirstPastWhatIsOn checks that Tab enters a
// group of another role at its first element, not at a check box, a
// toggle or an item that is on: only a radio group's or a tab list's
// Checked one is where it enters.
func TestFocusGroupEntersAtItsFirstPastWhatIsOn(t *testing.T) {
	labels := []string{"Before", "Mail", "Calendar", "Bold", "Italic", "Inbox", "Sent"}
	mail, calendar := NewSignal(false), NewSignal(true)
	bold, italic := NewSignal(false), NewSignal(true)
	tt := NewTester(func() {
		Button("Before")
		Column().FocusGroup(Vertical).Children(func() {
			Checkbox(mail, "Mail")
			Checkbox(calendar, "Calendar")
		})
		Row().FocusGroup(Horizontal).Children(func() {
			Toggle(bold, "Bold")
			Toggle(italic, "Italic")
		})
		Column().Role(RoleList).FocusGroup(Vertical).Children(func() {
			Box().Focusable().Role(RoleListItem).Label("Inbox")
			Box().Focusable().Role(RoleListItem).Label("Sent").Checked(true)
		})
	}, 400, 400)
	want := []string{"Before", "Mail", "Bold", "Inbox"}
	if got := tabs(tt, 0, 4, labels...); !slices.Equal(got, want) {
		t.Errorf("Tab went %q, want %q", got, want)
	}
}

// TestFocusGroupEntersAtTheChosenSegment: a group of another role that
// holds a segmented control (a radio group, part of it) is entered at the
// segment chosen, as before 1.0, and where the focus left it once it was
// in it; a toolbar is entered at its first (TestToolbarEntersAtItsFirst).
func TestFocusGroupEntersAtTheChosenSegment(t *testing.T) {
	labels := []string{"Before", "Cut", "List", "Grid", "After"}
	view := NewSignal(1)
	tt := NewTester(func() {
		Button("Before")
		Row().FocusGroup(Horizontal).Children(func() {
			Button("Cut")
			Segmented(view, "List", "Grid").Label("View")
		})
		Button("After")
	}, 400, 300)
	if got := tabs(tt, 0, 2, labels...); !slices.Equal(got, []string{"Before", "Grid"}) {
		t.Fatalf("Tab went %q, want the segment chosen", got)
	}
	tt.Click("Cut")
	if got := tabs(tt, 0, 1, labels...); !slices.Equal(got, []string{"After"}) {
		t.Fatalf("Tab out of the group went %q", got)
	}
	if got := tabs(tt, Shift, 1, labels...); !slices.Equal(got, []string{"Cut"}) {
		t.Errorf("Shift+Tab back went %q, want where the focus left the group", got)
	}
}

// TestTabStopFalse checks that an element of TabStop(false) takes the
// focus from a click and from Focus while Tab passes over it, as HTML's
// tabindex="-1".
func TestTabStopFalse(t *testing.T) {
	var card Element
	labels := []string{"Before", "Inside", "After"}
	tt := NewTester(func() {
		Column().Style(style.Padding(10), style.Gap(8)).Children(func() {
			Button("Before")
			card = Column().Style(style.Padding(20)).TabStop(false).Label("Card").Children(func() {
				Button("Inside")
			})
			Button("After")
		})
	}, 400, 300)
	if got := tabs(tt, 0, 4, labels...); !slices.Equal(got, []string{"Before", "Inside", "After", "Before"}) {
		t.Fatalf("Tab went %q", got)
	}
	if got := tabs(tt, Shift, 3, labels...); !slices.Equal(got, []string{"After", "Inside", "Before"}) {
		t.Fatalf("Shift+Tab went %q", got)
	}
	// A press on it gives it the focus, and Tab goes on into it.
	r, ok := tt.Find("Card")
	if !ok {
		t.Fatal("no card")
	}
	tt.ClickAt(Point{r.X + 5, r.Y + 5})
	if tt.e.focused != card.id {
		t.Fatal("a click did not focus the card")
	}
	if got := tabs(tt, 0, 1, labels...); got[0] != "Inside" {
		t.Errorf("Tab from the card went to %q", got[0])
	}
	card.Focus()
	tt.Frame()
	if tt.e.focused != card.id {
		t.Fatal("Focus did not focus the card")
	}
	if got := tabs(tt, Shift, 1, labels...); got[0] != "Before" {
		t.Errorf("Shift+Tab from the card went to %q", got[0])
	}
	found := false
	for _, n := range tt.accessTree().Nodes {
		if n.Label == "Card" {
			found = n.States&platform.AccessFocusable != 0
		}
	}
	if !found {
		t.Error("the card is not focusable to assistive technology")
	}
	// TabStop(true) is a tab stop again.
	tt = NewTester(func() {
		Column().Children(func() {
			Button("Before")
			card = Column().Style(style.Padding(20)).TabStop(false).TabStop(true).Label("Card").Children(func() {
				Button("Inside")
			})
		})
	}, 400, 300)
	tabs(tt, 0, 2)
	if tt.e.focused != card.id {
		t.Error("Tab did not stop at TabStop(true)")
	}
}

// TestFocusGroupEntersPastTabStopFalse checks that Tab enters a focus
// group at a member it stops at, not at one of TabStop(false).
func TestFocusGroupEntersPastTabStopFalse(t *testing.T) {
	labels := []string{"Before", "Cut", "Copy", "Paste", "After"}
	tt := NewTester(func() {
		Column().Style(style.Padding(10), style.Gap(8)).Children(func() {
			Button("Before")
			Row().FocusGroup(Horizontal).Children(func() {
				Button("Cut").TabStop(false)
				Button("Copy")
				Button("Paste")
			})
			Button("After")
		})
	}, 500, 300)
	if got := tabs(tt, 0, 3, labels...); !slices.Equal(got, []string{"Before", "Copy", "After"}) {
		t.Fatalf("Tab went %q", got)
	}
	if got := tabs(tt, Shift, 1, labels...); got[0] != "Copy" {
		t.Fatalf("Shift+Tab went to %q", got[0])
	}
	tt.Key(0, KeyLeft)
	if !tt.Focused("Cut") {
		t.Fatal("Left did not go to Cut")
	}
	tabs(tt, 0, 1)
	if got := tabs(tt, Shift, 1, labels...); got[0] != "Copy" {
		t.Errorf("Shift+Tab back into the group went to %q", got[0])
	}
}

func TestFocusGroupLeavesKeysToWhatTakesThem(t *testing.T) {
	name, volume := NewSignal("abc"), NewSignal(0.5)
	tt := NewTester(func() {
		Row().FocusGroup(Horizontal).Children(func() {
			Button("Cut")
			TextInput(name).Label("Name").Style(style.Width(100))
			Slider(volume, 0, 1).Label("Volume").Style(style.Width(100))
			Button("Paste")
		})
	}, 600, 200)
	if err := tt.Focus("Name"); err != nil {
		t.Fatal(err)
	}
	tt.Key(0, KeyLeft)
	if !tt.Focused("Name") {
		t.Fatal("Left in the text input moved the focus")
	}
	if err := tt.Focus("Volume"); err != nil {
		t.Fatal(err)
	}
	tt.Key(0, KeyRight)
	if !tt.Focused("Volume") || volume.Peek() <= 0.5 {
		t.Fatalf("Right on the slider: focused %v, volume %v", tt.Focused("Volume"), volume.Peek())
	}
}

// TestFocusBind checks that a signal bound to elements moves the focus,
// waits for an element that does not show, and follows the user's focus.
func TestFocusBind(t *testing.T) {
	type field int
	const (
		none field = iota
		name
		email
		late
	)
	focus := NewSignal(name)
	shown := NewSignal(false)
	a, b := NewSignal(""), NewSignal("")
	tt := NewTester(func() {
		Column().Children(func() {
			TextInput(a).Label("Name").FocusBind(focus, name)
			TextInput(b).Label("Email").FocusBind(focus, email)
			Button("Other")
			Show(shown.Get, func() { Button("Late").FocusBind(focus, late) })
		})
	}, 300, 300)
	if !tt.Focused("Name") {
		t.Fatal("the bound value did not focus its element")
	}
	focus.Set(email)
	tt.Frame()
	if !tt.Focused("Email") {
		t.Fatal("setting the signal did not move the focus")
	}
	if err := tt.Click("Name"); err != nil {
		t.Fatal(err)
	}
	if focus.Peek() != name {
		t.Fatalf("the user's focus set %v", focus.Peek())
	}
	if err := tt.Click("Other"); err != nil {
		t.Fatal(err)
	}
	if focus.Peek() != none {
		t.Fatalf("the focus out of the bound elements set %v", focus.Peek())
	}
	// A request for an element not shown waits for it.
	focus.Set(late)
	tt.Frame()
	if focus.Peek() != late || !tt.Focused("Other") {
		t.Fatalf("the waiting request: %v, Other focused %v", focus.Peek(), tt.Focused("Other"))
	}
	shown.Set(true)
	tt.Frame()
	tt.Frame()
	if !tt.Focused("Late") {
		t.Fatal("the element that came did not take the focus waiting for it")
	}
	// The zero value takes the focus away.
	focus.Set(none)
	tt.Frame()
	if tt.e.focused != 0 {
		t.Fatal("the zero value left the focus on a bound element")
	}
}

// focusRows makes 60 buttons in a scroll view 200 DIPs high.
func focusRows(row func(i int, b Element)) func() {
	return func() {
		Column().Children(func() {
			ScrollView().Label("rows").Style(style.Height(200)).Children(func() {
				for i := range 60 {
					row(i, Button(fmt.Sprintf("Row %d", i)).Style(style.Height(24), style.NoShrink(true)))
				}
			})
		})
	}
}

// rowShows returns where s shows, and whether that is within the 200 DIPs
// of the scroll view.
func rowShows(t *testing.T, tt *Tester, s string) (Rect, bool) {
	t.Helper()
	r, ok := tt.Find(s)
	if !ok {
		t.Fatalf("no %q", s)
	}
	return r, r.Y >= 0 && r.Y+r.H <= 200
}

// TestFocusScrollsTheElementIntoView checks that the app moving the focus
// to an element scrolls it into view, as little as shows it, as Tab does
// and the web's focus() does: by Focus, by AutoFocus and by FocusBind.
func TestFocusScrollsTheElementIntoView(t *testing.T) {
	tab := NewTester(focusRows(func(int, Element) {}), 400, 300)
	for range 41 {
		tab.Key(0, KeyTab)
	}
	tabbed, in := rowShows(t, tab, "Row 40")
	if !tab.Focused("Row 40") || !in {
		t.Fatalf("Tab to Row 40 left it at %v", tabbed.Y)
	}
	bound := NewSignal(0)
	var target Element
	ways := map[string]struct {
		row   func(i int, b Element)
		focus func()
	}{
		"Focus": {func(i int, b Element) {
			if i == 40 {
				target = b
			}
		}, func() { target.Focus() }},
		"FocusBind": {func(i int, b Element) { b.FocusBind(bound, i+1) }, func() { bound.Set(41) }},
		"AutoFocus": {func(i int, b Element) {
			if i == 40 {
				b.AutoFocus()
			}
		}, func() {}},
	}
	for name, w := range ways {
		t.Run(name, func(t *testing.T) {
			bound.Set(0)
			tt := NewTester(focusRows(w.row), 400, 300)
			if name != "AutoFocus" {
				if r, in := rowShows(t, tt, "Row 40"); in {
					t.Fatalf("Row 40 shows at the start, at %v", r.Y)
				}
			}
			w.focus()
			tt.Frame()
			tt.Frame()
			r, in := rowShows(t, tt, "Row 40")
			if !tt.Focused("Row 40") || !in {
				t.Fatalf("focused Row 40 (%v) is at y = %v..%v, out of the 200 DIP view", tt.Focused("Row 40"), r.Y, r.Y+r.H)
			}
			if r.Y != tabbed.Y {
				t.Errorf("Row 40 is at y = %v, where Tab brings it to %v", r.Y, tabbed.Y)
			}
		})
	}
}

// TestFocusPreventScroll checks that FocusOptions' PreventScroll gives
// the focus without scrolling, as the web's focus({ preventScroll: true
// }) does, through Focus and AutoFocus.
func TestFocusPreventScroll(t *testing.T) {
	for _, auto := range []bool{false, true} {
		for _, prevent := range []bool{false, true} {
			t.Run(fmt.Sprintf("auto=%v/prevent=%v", auto, prevent), func(t *testing.T) {
				show := NewSignal(!auto)
				var below, scroll Element
				tt := NewTester(func() {
					scroll = ScrollView().Style(style.Height(100), style.Width(200), style.Grow(-1)).Children(func() {
						Box().Style(style.Height(300), style.Width(100), style.NoShrink(true))
						Show(show.Get, func() {
							below = Button("Below")
							if auto {
								below.AutoFocus(FocusOptions{PreventScroll: prevent})
							}
						})
					})
				}, 400, 300)
				if auto {
					show.Set(true)
				} else {
					below.Focus(FocusOptions{PreventScroll: prevent})
				}
				tt.Frame()
				tt.Frame()
				if !tt.Focused("Below") {
					t.Fatal("the element did not get the focus")
				}
				y := tt.e.ext[scroll.id].scroll.scrollY
				if prevent && y != 0 {
					t.Errorf("PreventScroll scrolled to %v", y)
				}
				if !prevent && y <= 0 {
					t.Errorf("Focus left the offset at %v, out of view", y)
				}
			})
		}
	}
}

// Focused, FocusVisible and FocusWithin track the focus in a binding:
// moving it runs again the bindings that read them, and only those of
// the elements it came into or left.
func TestFocusReadsTrack(t *testing.T) {
	var first, second, group Element
	runs := 0
	tt := NewTester(func() {
		Column().Children(func() {
			first = Button("First")
			group = Column().Children(func() {
				second = Button("Second")
			})
			Text(func() string {
				runs++
				s := ""
				if first.Focused() {
					s += "first "
				}
				if second.FocusVisible() {
					s += "second-ring "
				} else if second.Focused() {
					s += "second "
				}
				if group.FocusWithin() {
					s += "within"
				}
				return "state: " + s
			})
		})
	}, 400, 300)
	has := func(want string) {
		t.Helper()
		tt.Frame()
		if !tt.HasText(want) {
			t.Errorf("want %q in %q", want, tt.Texts())
		}
	}
	has("state: ")
	if err := tt.Click("First"); err != nil {
		t.Fatal(err)
	}
	has("state: first ")
	if err := tt.Click("Second"); err != nil {
		t.Fatal(err)
	}
	has("state: second within")
	tt.Key(Shift, KeyTab)
	tt.Key(0, KeyTab)
	has("state: second-ring within")
	before := runs
	if err := tt.Click("Second"); err != nil {
		t.Fatal(err)
	}
	has("state: second within")
	if runs != before+1 {
		t.Errorf("a click hiding the ring ran the binding %d times, want once", runs-before)
	}
}
