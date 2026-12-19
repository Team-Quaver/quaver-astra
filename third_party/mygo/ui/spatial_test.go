package ui

import (
	"fmt"
	"testing"

	"github.com/egoist/mygo/internal/platform"
	"github.com/egoist/mygo/style"
)

// tile is a box that clicks, with a text in it, as an app builds a card
// with OnClick rather than a Button.
func tile(name string, clicked *string, st ...style.Attr) {
	Box().Style(append([]style.Attr{style.Width(100), style.Height(40)}, st...)...).OnClick(func() { *clicked = name }).Children(func() {
		Text(name)
	})
}

// spatialTester shows view with spatial focus on.
func spatialTester(view func(), w, h float32) *Tester {
	return NewTester(func() {
		Current().SetSpatialFocus(true)
		view()
	}, w, h)
}

// TestSpatialFocusGrid checks that the focus starts at the top left, that
// the arrows move it between two rows by where the elements are, boxes
// that click as buttons, and that Enter clicks the one with it.
func TestSpatialFocusGrid(t *testing.T) {
	clicked := ""
	names := []string{"A1", "A2", "A3", "B1", "B2", "B3"}
	tt := spatialTester(func() {
		Column().Style(style.Gap(20)).Children(func() {
			Row().Style(style.Gap(20)).Children(func() {
				tile("A1", &clicked)
				Button("A2").OnClick(func() { clicked = "A2" })
				tile("A3", &clicked)
			})
			Row().Style(style.Gap(20)).Children(func() {
				tile("B1", &clicked)
				tile("B2", &clicked)
				tile("B3", &clicked)
			})
		})
	}, 600, 400)
	if got := focusedOf(tt, names...); got != "A1" {
		t.Fatalf("shown with the focus on %q, want A1 at the top left", got)
	}
	for i, s := range []struct {
		key  Key
		want string
	}{
		{KeyRight, "A2"}, {KeyRight, "A3"}, {KeyDown, "B3"}, {KeyLeft, "B2"},
		{KeyUp, "A2"}, {KeyLeft, "A1"}, {KeyLeft, "A1"}, {KeyDown, "B1"},
	} {
		tt.Key(0, s.key)
		if got := focusedOf(tt, names...); got != s.want {
			t.Fatalf("step %d (%v): the focus is on %q, want %q", i, s.key, got, s.want)
		}
	}
	if !tt.e.focusVisible {
		t.Fatal("the focus the arrows moved shows no ring")
	}
	tt.Key(0, KeyEnter)
	if clicked != "B1" {
		t.Fatalf("Enter clicked %q, want B1", clicked)
	}
	tt.Key(0, KeyUp)
	tt.Key(0, KeyRight)
	tt.Key(0, KeyEnter)
	if clicked != "A2" {
		t.Fatalf("Enter clicked %q, want the button A2", clicked)
	}
}

// TestSpatialFocusOff checks that without spatial focus the arrows focus
// nothing and Tab passes over boxes that click, as before.
func TestSpatialFocusOff(t *testing.T) {
	clicked := ""
	tt := NewTester(func() {
		Row().Children(func() {
			tile("A1", &clicked)
			tile("A2", &clicked)
		})
	}, 400, 200)
	tt.Key(0, KeyRight)
	tt.Key(0, KeyTab)
	if got := focusedOf(tt, "A1", "A2"); got != "" {
		t.Fatalf("the focus is on %q without spatial focus", got)
	}
	if tt.e.spatial != nil {
		t.Fatal("a window that never turned spatial focus on has it")
	}
}

// TestSpatialFocusStaysInDialog checks that the arrows stay among the
// elements of the dialog on top, and that Escape still closes it.
func TestSpatialFocusStaysInDialog(t *testing.T) {
	open := NewSignal(true)
	clicked := ""
	tt := spatialTester(func() {
		Column().Style(style.Gap(10)).Children(func() {
			Button("Behind top").OnClick(func() {})
			Button("Behind").OnClick(func() {})
		})
		Dialog(open, func(panel Element) {
			Row().Style(style.Gap(10)).Children(func() {
				Button("OK").OnClick(func() { clicked = "OK" })
				Button("Cancel").OnClick(func() { clicked = "Cancel" })
			})
		})
	}, 600, 400)
	names := []string{"Behind top", "Behind", "OK", "Cancel"}
	for i, k := range []Key{KeyDown, KeyUp, KeyLeft, KeyUp, KeyDown, KeyRight, KeyRight, KeyDown, KeyUp, KeyLeft} {
		tt.Key(0, k)
		if got := focusedOf(tt, names...); got != "OK" && got != "Cancel" {
			t.Fatalf("step %d (%v): the focus is on %q, out of the dialog", i, k, got)
		}
	}
	tt.Key(0, KeyEnter)
	if clicked == "" {
		t.Fatal("Enter clicked nothing in the dialog")
	}
	open.Set(true)
	tt.Frame()
	tt.Key(0, KeyEscape)
	if open.Peek() {
		t.Fatal("Escape did not close the dialog")
	}
	if got := focusedOf(tt, names...); got != "Behind top" && got != "Behind" {
		t.Fatalf("the dialog closed, the focus is on %q", got)
	}
}

// TestSpatialFocusScrollsWhenNothingThatWay checks that an arrow with
// nothing that way scrolls, and that the element coming into view takes
// the focus.
func TestSpatialFocusScrollsWhenNothingThatWay(t *testing.T) {
	tt := spatialTester(func() {
		Column().Style(style.Height(200), style.Overflow(style.Scroll)).Children(func() {
			Button("Top").OnClick(func() {})
			// A long text with nothing to focus.
			Box().Style(style.Height(600))
			Button("Bottom").OnClick(func() {})
		})
	}, 400, 200)
	if !tt.Focused("Top") {
		t.Fatal("Top, at the top left, does not have the focus")
	}
	for i := 0; i < 40 && !tt.Focused("Bottom"); i++ {
		tt.Key(0, KeyDown)
		if !tt.Focused("Top") && !tt.Focused("Bottom") {
			t.Fatalf("press %d: the focus left Top for nothing", i)
		}
	}
	if !tt.Focused("Bottom") {
		t.Fatal("scrolling down never focused Bottom")
	}
	if r, _ := tt.Find("Bottom"); r.Y < 0 || r.Y+r.H > 200 {
		t.Fatalf("Bottom has the focus out of view, at %v", r)
	}
}

// TestSpatialFocusScrollsBackBeforeLeaving checks that Up on a page
// scrolled down under a tab goes back up its rows, scrolling them in,
// before it leaves the page for the tab.
func TestSpatialFocusScrollsBackBeforeLeaving(t *testing.T) {
	tt := spatialTester(func() {
		Column().Style(style.Height(300)).Children(func() {
			Button("Tab").OnClick(func() {})
			Column().Style(style.Grow(1), style.Basis(0), style.MinHeight(0), style.Overflow(style.Scroll)).Children(func() {
				for i := range 12 {
					Button(fmt.Sprintf("Row %d", i)).OnClick(func() {})
					// Text between the rows, as a section's title.
					Box().Style(style.Height(60))
				}
			})
		})
	}, 400, 300)
	for range 9 {
		tt.Key(0, KeyDown)
		for range 5 {
			tt.Frame() // a line a frame
		}
	}
	if !tt.Focused("Row 8") {
		t.Fatal("eight Downs from the tab did not reach Row 8")
	}
	for i := 7; i >= 0; i-- {
		tt.Key(0, KeyUp)
		for range 5 {
			tt.Frame() // a line a frame
		}
		if !tt.Focused(fmt.Sprintf("Row %d", i)) {
			t.Fatalf("Up from Row %d went to %q, not Row %d", i+1, focusedOf(tt, "Tab"), i)
		}
	}
	tt.Key(0, KeyUp)
	for range 5 {
		tt.Frame()
	}
	if !tt.Focused("Tab") {
		t.Fatal("Up from the first row, the page at its top, did not reach the tab")
	}
}

// TestSpatialFocusTextInput checks that a text input the remote has not
// opened is a place the arrows go on from, with no on-screen keyboard;
// that OK opens it; that, open, Left and Right move its caret and leave
// it at its ends, Up and Down leave it, and Escape closes it.
func TestSpatialFocusTextInput(t *testing.T) {
	text := NewSignal("ab")
	tt := spatialTester(func() {
		Column().Style(style.Gap(10), style.Align(style.Start)).Children(func() {
			Button("Above").OnClick(func() {})
			Row().Style(style.Gap(10)).Children(func() {
				Button("West").OnClick(func() {})
				TextInput(text).Label("Name").Style(style.Width(200))
				Button("East").OnClick(func() {})
			})
			Button("Below").OnClick(func() {})
		})
	}, 500, 300)
	names := []string{"Above", "West", "Name", "East", "Below"}
	tt.Key(0, KeyDown)  // West
	tt.Key(0, KeyRight) // Name
	for i, s := range []struct {
		key  Key
		want string
	}{
		{KeyLeft, "West"}, {KeyRight, "Name"}, {KeyRight, "East"}, {KeyLeft, "Name"},
		{KeyDown, "Below"}, {KeyUp, "West"}, {KeyRight, "Name"}, {KeyUp, "Above"},
	} {
		tt.Key(0, s.key)
		if got := focusedOf(tt, names...); got != s.want {
			t.Fatalf("step %d (%v): the focus is on %q, want %q", i, s.key, got, s.want)
		}
		if tt.TextInputState().Active {
			t.Fatalf("step %d (%v): the focus on the input brought up the keyboard", i, s.key)
		}
	}
	tt.Key(0, KeyDown)  // West
	tt.Key(0, KeyRight) // Name
	tt.Key(0, KeyEnter)
	if !tt.TextInputState().Active || !tt.Focused("Name") {
		t.Fatal("OK did not open the input for typing")
	}
	if text.Peek() != "ab" {
		t.Fatalf("OK typed into the input: %q", text.Peek())
	}
	tt.Key(0, KeyLeft) // the caret, at the end, goes left
	if !tt.Focused("Name") {
		t.Fatal("Left with the caret after a letter left the open input")
	}
	tt.Key(0, KeyLeft)
	tt.Key(0, KeyLeft) // at the start: out
	if !tt.Focused("West") {
		t.Fatalf("Left at the start went to %q, not West", focusedOf(tt, names...))
	}
	if tt.TextInputState().Active {
		t.Fatal("leaving the input kept the keyboard")
	}
	tt.Key(0, KeyRight)
	tt.Key(0, KeyEnter)
	tt.Key(0, KeyEscape)
	if tt.TextInputState().Active || !tt.Focused("Name") {
		t.Fatal("Back did not close the open input, keeping the focus on it")
	}
	took := tt.e.event(platform.SurfaceEvent{Kind: platform.KeyPressed, Key: platform.Key(KeyEscape)})
	tt.Frame()
	if took || !tt.Focused("Name") {
		t.Fatalf("Back on the closed input was taken (%v), the focus on %q: it goes on to the system", took, focusedOf(tt, names...))
	}
}

// TestSpatialFocusBackClosesDialogFromInput checks that Back with the
// focus on a text input not opened closes the dialog it is in, as it does
// from a button, rather than moving the focus.
func TestSpatialFocusBackClosesDialogFromInput(t *testing.T) {
	open := NewSignal(true)
	tt := spatialTester(func() {
		Button("Behind").OnClick(func() {})
		Dialog(open, func(panel Element) {
			Column().Style(style.Gap(10)).Children(func() {
				TextInput(NewSignal("")).Label("Name").Style(style.Width(200))
				Button("OK").OnClick(func() {})
			})
		})
	}, 600, 400)
	if !tt.Focused("Name") {
		t.Fatalf("the dialog showed with the focus on %q, want Name", focusedOf(tt, "Behind", "Name", "OK"))
	}
	if tt.TextInputState().Active {
		// The dialog focused it as a press does: Back closes it first.
		tt.Key(0, KeyEscape)
		if !open.Peek() || tt.TextInputState().Active || !tt.Focused("Name") {
			t.Fatal("Back on the open input did not close it alone")
		}
	}
	tt.Key(0, KeyEscape)
	if open.Peek() {
		t.Fatalf("Back on the closed input did not close the dialog, the focus on %q", focusedOf(tt, "Behind", "Name", "OK"))
	}
}

// TestSpatialFocusStartsAtTopStart checks that, right to left, the focus
// starts on the element at the top right, the first in the row.
func TestSpatialFocusStartsAtTopStart(t *testing.T) {
	tt := NewTester(func() {
		Current().e.setDirection(true)
		Current().SetSpatialFocus(true)
		Row().Style(style.Gap(10)).Children(func() {
			Button("First").OnClick(func() {})
			Button("Second").OnClick(func() {})
			Button("Third").OnClick(func() {})
		})
	}, 600, 400)
	if got := focusedOf(tt, "First", "Second", "Third"); got != "First" {
		t.Fatalf("right to left, the focus starts on %q, want First at the top right", got)
	}
	tt.Key(0, KeyLeft)
	if got := focusedOf(tt, "First", "Second", "Third"); got != "Second" {
		t.Fatalf("Left from First went to %q, want Second", got)
	}
}

// TestSpatialFocusTurnedOnAgain checks that spatial focus turned off and
// on again, as an app does as a game pad comes and goes, works as before
// and adds nothing each time.
func TestSpatialFocusTurnedOnAgain(t *testing.T) {
	on := NewSignal(true)
	tt := NewTester(func() {
		Effect(func() { Current().SetSpatialFocus(on.Get()) })
		Column().Children(func() {
			Box().Label("Card").Style(style.Width(100), style.Height(40)).OnClick(func() {})
			Button("Below").OnClick(func() {})
		})
	}, 600, 400)
	hooks := len(tt.e.focusMoved)
	on.Set(false)
	tt.Frame()
	tt.Key(0, KeyDown)
	if tt.Focused("Below") {
		t.Fatal("turned off, Down still moved the focus")
	}
	for range 3 {
		on.Set(true)
		tt.Frame()
		on.Set(false)
		tt.Frame()
	}
	on.Set(true)
	tt.Frame()
	if n := len(tt.e.focusMoved); n != hooks {
		t.Fatalf("turned off and on again, %d hooks on the focus, want %d", n, hooks)
	}
	tt.Focus("Card")
	tt.Key(0, KeyDown)
	if !tt.Focused("Below") {
		t.Fatalf("turned on again, Down went to %q, want Below", focusedOf(tt, "Card", "Below"))
	}
}

// TestSpatialFocusOffTakesTextAtOnce checks that, without spatial focus, a
// text input with the focus takes text at once, as before.
func TestSpatialFocusOffTakesTextAtOnce(t *testing.T) {
	tt := NewTester(func() {
		TextInput(NewSignal("")).Label("Name").AutoFocus()
	}, 400, 200)
	if !tt.TextInputState().Active {
		t.Fatal("a text input with the focus takes no text")
	}
}

// TestSpatialFocusCardsAndRail checks that a card that clicks gives way to
// the controls in it, and that Down from a tab goes to what is under it,
// not to a rail's item beside it that starts a little lower.
func TestSpatialFocusCardsAndRail(t *testing.T) {
	card := ""
	tt := spatialTester(func() {
		Row().Style(style.Align(style.Start)).Children(func() {
			Column().Style(style.Width(80)).Children(func() {
				Box().Style(style.Height(25))
				Button("Rail").OnClick(func() {})
			})
			Box().Style(style.Width(300), style.Padding(10)).OnClick(func() { card = "card" }).Children(func() {
				Column().Style(style.Gap(10)).Children(func() {
					Button("Tab").OnClick(func() {})
					Box().Style(style.Height(40))
					Button("Inside").OnClick(func() {})
				})
			})
		})
	}, 600, 400)
	names := []string{"Rail", "Tab", "Inside"}
	if tt.Focused("Rail") {
		tt.Key(0, KeyRight)
	}
	if !tt.Focused("Tab") {
		t.Fatalf("the focus is on %q, not Tab inside the card", focusedOf(tt, names...))
	}
	tt.Key(0, KeyDown)
	if !tt.Focused("Inside") {
		t.Fatalf("Down from Tab went to %q, not Inside", focusedOf(tt, names...))
	}
	if card != "" {
		t.Fatal("moving the focus clicked the card")
	}
}

// TestSpatialFocusDownStaysInColumn checks that Down from a tab goes down
// the tab's column, to a switch off to its right and then the row under
// it, not to the rail beside the column.
func TestSpatialFocusDownStaysInColumn(t *testing.T) {
	tt := spatialTester(func() {
		Row().Style(style.Align(style.Start), style.Gap(20)).Children(func() {
			Column().Style(style.Width(80)).Children(func() {
				Button("Rail1").Style(style.Height(30)).OnClick(func() {})
				Box().Style(style.Height(30))
				Button("Rail2").Style(style.Height(30)).OnClick(func() {})
			})
			Column().Style(style.Width(300), style.Gap(10)).Children(func() {
				Button("Tab").Style(style.Width(60), style.Height(30)).OnClick(func() {})
				Row().Children(func() {
					Box().Style(style.Width(240))
					Button("Switch").Style(style.Width(40), style.Height(20)).OnClick(func() {})
				})
				Box().Style(style.Height(60))
				Button("Row").Style(style.Width(300), style.Height(30)).OnClick(func() {})
			})
		})
	}, 600, 400)
	names := []string{"Rail1", "Rail2", "Tab", "Switch", "Row"}
	for tt.Focused("Rail1") || tt.Focused("Rail2") {
		tt.Key(0, KeyRight)
	}
	for _, want := range []string{"Switch", "Row"} {
		tt.Key(0, KeyDown)
		if got := focusedOf(tt, names...); got != want {
			t.Fatalf("Down went to %q, not %q", got, want)
		}
	}
	tt.Key(0, KeyLeft)
	if got := focusedOf(tt, names...); got != "Rail2" {
		t.Fatalf("Left from Row went to %q, not Rail2", got)
	}
}

// TestSpatialFocusNextRowFirst checks that, both off to the side, Down
// goes to the next row before a nearer element across in the row after.
func TestSpatialFocusNextRowFirst(t *testing.T) {
	tt := spatialTester(func() {
		Column().Style(style.Gap(10), style.Align(style.Start)).Children(func() {
			Button("From").Style(style.Width(60)).OnClick(func() {})
			Row().Children(func() {
				Box().Style(style.Width(300))
				Button("Next").Style(style.Width(60)).OnClick(func() {})
			})
			Row().Children(func() {
				Box().Style(style.Width(70))
				Button("After").Style(style.Width(60)).OnClick(func() {})
			})
		})
	}, 600, 400)
	tt.Key(0, KeyDown)
	if got := focusedOf(tt, "From", "Next", "After"); got != "Next" {
		t.Fatalf("Down went to %q, not the next row's Next", got)
	}
}

// TestSpatialFocusBackKeepsFocus checks that Escape, the remote's Back,
// keeps the focus and goes on to the system.
func TestSpatialFocusBackKeepsFocus(t *testing.T) {
	tt := spatialTester(func() {
		Button("One").OnClick(func() {})
	}, 400, 200)
	took := tt.e.event(platform.SurfaceEvent{Kind: platform.KeyPressed, Key: platform.Key(KeyEscape)})
	tt.Frame()
	if took {
		t.Fatal("Back was taken, not left to the system")
	}
	if !tt.Focused("One") {
		t.Fatal("Back took the focus away")
	}
}

// TestSpatialFocusKeptWhenGone checks that the focus goes to the nearest
// element as the one with it goes away.
func TestSpatialFocusKeptWhenGone(t *testing.T) {
	shown := NewSignal(true)
	tt := spatialTester(func() {
		Column().Style(style.Gap(10), style.Align(style.Start)).Children(func() {
			Button("Top").OnClick(func() {})
			Row().Style(style.Gap(10)).Children(func() {
				Show(shown, func() {
					Button("Gone").OnClick(func() {})
				})
				Button("Beside").OnClick(func() {})
			})
		})
	}, 400, 200)
	tt.Key(0, KeyDown)
	if !tt.Focused("Gone") {
		t.Fatalf("Down went to %q, not Gone", focusedOf(tt, "Top", "Gone", "Beside"))
	}
	shown.Set(false)
	tt.Frame()
	if got := focusedOf(tt, "Top", "Beside"); got != "Beside" {
		t.Fatalf("the focus went to %q, not Beside, nearest to where it was", got)
	}
}

// TestSpatialFocusEntersGroupWhereTabWould checks that moving into a tab
// list lands on the tab shown, as Tab does, and moving inside it goes to
// the nearest.
func TestSpatialFocusEntersGroupWhereTabWould(t *testing.T) {
	tt := spatialTester(func() {
		Column().Style(style.Gap(20), style.Align(style.Start)).Children(func() {
			Row().Role(RoleTabList).FocusGroup(Horizontal).Style(style.Gap(10)).Children(func() {
				Box().Focusable().Label("One").Style(style.Width(60), style.Height(30))
				Box().Focusable().Label("Two").Style(style.Width(60), style.Height(30))
				Box().Focusable().Label("Three").Style(style.Width(60), style.Height(30)).Checked(true)
			})
			Button("Below").OnClick(func() {})
		})
	}, 600, 300)
	names := []string{"One", "Two", "Three", "Below"}
	tt.Key(0, KeyDown) // from One, the top left
	if !tt.Focused("Below") {
		t.Fatalf("Down went to %q, not Below", focusedOf(tt, names...))
	}
	tt.Key(0, KeyUp)
	if got := focusedOf(tt, names...); got != "Three" {
		t.Fatalf("Up into the tabs went to %q, not the one shown", got)
	}
	tt.Key(0, KeyLeft)
	if got := focusedOf(tt, names...); got != "Two" {
		t.Fatalf("Left in the tabs went to %q, not Two", got)
	}
}

// TestSpatialFocusMenuButtonOpensOnOK checks that Down moves on from a
// menu button, which OK opens.
func TestSpatialFocusMenuButtonOpensOnOK(t *testing.T) {
	tt := spatialTester(func() {
		Column().Style(style.Gap(10)).Children(func() {
			MenuButton("Sort", func(m *Menu) { m.Item("Name") })
			Button("Below").OnClick(func() {})
		})
	}, 400, 300)
	if !tt.Focused("Sort") {
		t.Fatal("the menu button, at the top left, does not have the focus")
	}
	tt.Key(0, KeyDown)
	if !tt.Focused("Below") || tt.Menu() != nil {
		t.Fatalf("Down opened the menu (%q) or stayed", tt.Menu())
	}
}

// TestSpatialFocusSliderKeepsArrowsAlongIt checks that a slider takes the
// arrows along it and lets those across it move the focus on, as
// Android's SeekBar does, so that it does not keep the focus: Up and Down
// leave one across, Left and Right one up and down.
func TestSpatialFocusSliderKeepsArrowsAlongIt(t *testing.T) {
	across, upDown := NewSignal(0.5), NewSignal(0.5)
	clicked := ""
	tt := spatialTester(func() {
		Row().Style(style.Gap(20)).Children(func() {
			Column().Style(style.Gap(20)).Children(func() {
				tile("A", &clicked)
				Slider(across, 0, 1).Label("Across")
			})
			SliderBase(upDown, 0, 1, SliderOptions{Orientation: Vertical, Step: 0.1}).
				Style(style.Width(20), style.Height(120)).Label("Up and down")
		})
	}, 600, 400)
	tt.Key(0, KeyDown)
	if !tt.Focused("Across") {
		t.Fatal("Down from A is not on the slider under it")
	}
	tt.Key(0, KeyRight)
	if !tt.Focused("Across") || across.Get() <= 0.5 {
		t.Fatalf("Right on the slider: focused %v, value %v, want it kept and raised", tt.Focused("Across"), across.Get())
	}
	tt.Key(0, KeyUp)
	if !tt.Focused("A") || across.Get() <= 0.5 {
		t.Fatalf("Up from the slider: on A %v, value %v, want the focus on A and the value kept", tt.Focused("A"), across.Get())
	}
	tt.Key(0, KeyRight)
	if !tt.Focused("Up and down") {
		t.Fatal("Right from A is not on the slider going up and down")
	}
	tt.Key(0, KeyUp)
	if !tt.Focused("Up and down") || upDown.Get() <= 0.5 {
		t.Fatalf("Up on the slider going up and down: focused %v, value %v", tt.Focused("Up and down"), upDown.Get())
	}
	v := upDown.Get()
	tt.Key(0, KeyLeft)
	if tt.Focused("Up and down") || upDown.Get() != v {
		t.Fatalf("Left from the slider going up and down kept the focus or changed it to %v", upDown.Get())
	}
}

// TestSpatialFocusNearerRowInBeam checks that, of the elements straight
// up from a wide button, the one wholly nearer wins: the slider right over
// it, not a card over that, nearer the button's middle.
func TestSpatialFocusNearerRowInBeam(t *testing.T) {
	v := NewSignal(0.5)
	clicked := ""
	names := []string{"C1", "C2", "C3", "C4", "Volume", "Wide"}
	tt := spatialTester(func() {
		Column().Style(style.Gap(24)).Children(func() {
			Row().Style(style.Gap(24)).Children(func() {
				for _, n := range names[:4] {
					tile(n, &clicked, style.Width(180), style.Height(100))
				}
			})
			Slider(v, 0, 1).Label("Volume").Style(style.Width(400))
			Button("Wide").Style(style.Width(900)).OnClick(func() {})
		})
	}, 960, 540)
	for i, s := range []struct {
		key  Key
		want string
	}{
		{KeyDown, "Volume"}, {KeyDown, "Wide"}, {KeyUp, "Volume"}, {KeyUp, "C2"},
	} {
		tt.Key(0, s.key)
		if got := focusedOf(tt, names...); got != s.want {
			t.Fatalf("step %d (%v): the focus is on %q, want %q", i, s.key, got, s.want)
		}
	}
}

// TestSpatialFocusTie checks that of two elements as near, the buttons
// over and under the middle of the one beside them, the first in the page
// takes the focus, wherever layout's rounding put them: Right from the
// one beside them, and as the one with the focus goes away.
func TestSpatialFocusTie(t *testing.T) {
	clicked := ""
	for i := range 40 {
		top, h := float32(i)*0.37, 23+float32(i%7)*0.29
		shown := NewSignal(true)
		tt := spatialTester(func() {
			Row().Style(style.Gap(10), style.Padding(top, 0, 0, 0)).Children(func() {
				Show(shown, func() { tile("Sort", &clicked, style.Height(2*h+7.3)) })
				Column().Style(style.Gap(7.3)).Children(func() {
					tile("Up", &clicked, style.Height(h))
					tile("Down", &clicked, style.Height(h))
				})
			})
		}, 600, 400)
		if got := focusedOf(tt, "Sort", "Up", "Down"); got != "Sort" {
			t.Fatalf("top %v: shown with the focus on %q, want Sort", top, got)
		}
		tt.Key(0, KeyRight)
		if got := focusedOf(tt, "Sort", "Up", "Down"); got != "Up" {
			t.Errorf("top %v, height %v: Right went to %q, want Up", top, h, got)
		}
		tt.Key(0, KeyLeft)
		shown.Set(false)
		tt.Frame()
		if got := focusedOf(tt, "Sort", "Up", "Down"); got != "Up" {
			t.Errorf("top %v, height %v: Sort gone, the focus went to %q, want Up", top, h, got)
		}
	}
}

// TestSpatialFocusTouching checks that an element ending where another
// starts, the way of the arrow, is not wholly nearer than it, wherever
// layout's rounding put the two: Right from a tall button goes to the one
// in line with it over the small one at its top corner that ends where it
// starts.
func TestSpatialFocusTouching(t *testing.T) {
	clicked := ""
	for i := range 40 {
		off := float32(i) * 0.37
		h1, h2 := 3+float32(i%11)*0.173, 10+float32(i%7)*0.29
		tt := spatialTester(func() {
			Row().Style(style.Padding(off, 0, 0, off)).Children(func() {
				tile("Src", &clicked, style.Width(20), style.Height(260))
				Column().Children(func() {
					Row().Children(func() {
						Box().Style(style.Width(h1))
						tile("A", &clicked, style.Width(h2))
					})
					Row().Children(func() {
						Box().Style(style.Width(h1 + h2))
						tile("B", &clicked, style.Width(20), style.Height(180))
					})
				})
			})
		}, 600, 400)
		if got := focusedOf(tt, "Src", "A", "B"); got != "Src" {
			t.Fatalf("offset %v: shown with the focus on %q, want Src", off, got)
		}
		tt.Key(0, KeyRight)
		if got := focusedOf(tt, "Src", "A", "B"); got != "B" {
			t.Errorf("offset %v, A %v wide: Right went to %q, want B", off, h2, got)
		}
	}
}
