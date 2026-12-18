package ui

import (
	"testing"
	"time"

	"github.com/egoist/mygo/style"
)

// focusFromCode is a heading a button focuses, as a drawer opening does,
// and a dialog's button AutoFocus focuses as it shows.
func focusFromCode(t *testing.T, options ...FocusOptions) (tt *Tester, heading, open *Element, dialog func() *Element) {
	t.Helper()
	heading, open = new(Element), new(Element)
	var ok Element
	shown := NewSignal(false)
	tt = NewTester(func() {
		Column().Children(func() {
			*heading = Text("Settings").Focusable()
			*open = Button("Open").OnClick(func() { heading.Focus(options...) })
			Button("Dialog").OnClick(func() { shown.Set(true) })
			Show(shown.Get, func() {
				ok = Button("OK").AutoFocus(options...)
			})
		})
	}, 400, 300)
	tt.Frame()
	return tt, heading, open, func() *Element { return &ok }
}

// Focus from code after a click leaves the ring hidden, as the web's
// focus() and 0.11 did (#3362).
func TestFocusFromCodeAfterAClick(t *testing.T) {
	tt, heading, _, dialog := focusFromCode(t)
	if err := tt.Click("Open"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !heading.Focused() {
		t.Fatal("Focus did not move the focus")
	}
	if heading.FocusVisible() {
		t.Error("FocusVisible after a click and Focus from code")
	}
	if err := tt.Click("Dialog"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if ok := dialog(); !ok.Focused() || ok.FocusVisible() {
		t.Errorf("AutoFocus after a click: focused %v, visible %v; want focused, hidden", ok.Focused(), ok.FocusVisible())
	}
}

// Focus from code after the keyboard pressed the button shows the ring,
// whether the button had the focus from Tab or from a click.
func TestFocusFromCodeAfterAKey(t *testing.T) {
	for _, key := range []Key{KeyEnter, KeySpace} {
		for _, byClick := range []bool{false, true} {
			tt, heading, open, _ := focusFromCode(t)
			if byClick {
				// Pressed, and let go off it: focused, not clicked.
				tt.Press(Point{open.Bounds().X + 2, open.Bounds().Y + 2}, 0)
				tt.Release(Point{390, 290})
			} else {
				tt.Key(0, KeyTab)
				tt.Key(0, KeyTab)
			}
			tt.Frame()
			if !open.Focused() {
				t.Fatalf("the button has no focus (by click %v)", byClick)
			}
			tt.Key(0, key)
			tt.Frame()
			if !heading.Focused() || !heading.FocusVisible() {
				t.Errorf("%v on the button focused by click %v: heading focused %v, visible %v; want both",
					key, byClick, heading.Focused(), heading.FocusVisible())
			}
		}
	}
}

// FocusVisible shows the ring also after a click, until a click moves the
// focus.
func TestFocusVisibleOption(t *testing.T) {
	tt, heading, open, dialog := focusFromCode(t, FocusOptions{FocusVisible: true})
	if err := tt.Click("Open"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !heading.Focused() || !heading.FocusVisible() {
		t.Fatalf("Focus with FocusVisible: focused %v, visible %v", heading.Focused(), heading.FocusVisible())
	}
	// A press moves the focus to the button, without its ring.
	tt.Press(Point{open.Bounds().X + 2, open.Bounds().Y + 2}, 0)
	tt.Release(Point{390, 290})
	if !open.Focused() || open.FocusVisible() {
		t.Errorf("after a press: focused %v, visible %v; want focused, hidden", open.Focused(), open.FocusVisible())
	}
	if err := tt.Click("Dialog"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if ok := dialog(); !ok.Focused() || !ok.FocusVisible() {
		t.Errorf("AutoFocus with FocusVisible: focused %v, visible %v", ok.Focused(), ok.FocusVisible())
	}
}

// NoRing gives the focus with no ring and no tooltip though the keyboard
// was the last to move it, where the pointer left it alone: entering a
// row, pressing its secondary button on it, or pressing a row that keeps
// the focus. Tab shows the ring again.
func TestFocusNoRing(t *testing.T) {
	for _, how := range []string{"enter", "secondary", "keep"} {
		for _, noRing := range []bool{false, true} {
			var row, action, next Element
			tt := NewTester(func() {
				focus := func() { action.Focus(FocusOptions{NoRing: noRing}) }
				Column().Style(style.Gap(10)).Children(func() {
					Button("First")
					row = Box().Style(style.Width(200), style.Height(30))
					switch how {
					case "enter":
						row.OnHover(func(on bool) {
							if on {
								focus()
							}
						})
					case "secondary":
						row.OnPointer(func(ev PointerEvent) {
							if ev.Kind == PointerPress && ev.Button == 1 {
								focus()
							}
						})
					case "keep":
						row.KeepFocus().OnClick(focus)
					}
					action = Button("Copy").Tooltip("Copies the hash")
					next = Button("Next")
				})
			}, 400, 300)
			tt.Frame()
			tt.Key(0, KeyTab)
			b := row.Bounds()
			p := Point{b.X + 5, b.Y + 5}
			tt.MoveTo(p)
			switch how {
			case "secondary":
				tt.PressButton(p, 1, 1)
				tt.ReleaseButton(p, 1)
			case "keep":
				tt.ClickAt(p)
			}
			tt.Advance(time.Second)
			if !action.Focused() {
				t.Fatalf("%s: the focus did not move", how)
			}
			if got := action.FocusVisible(); got == noRing {
				t.Errorf("%s, NoRing %v: the ring shows: %v", how, noRing, got)
			}
			if got := tt.HasText("Copies the hash"); got == noRing {
				t.Errorf("%s, NoRing %v: the tooltip shows: %v", how, noRing, got)
			}
			tt.Key(0, KeyTab)
			if !next.Focused() || !next.FocusVisible() {
				t.Errorf("%s, NoRing %v: after Tab: focused %v, visible %v; want both", how, noRing, next.Focused(), next.FocusVisible())
			}
		}
	}
}

// NoRing wins over FocusVisible, and takes the ring off an element that
// has the focus already; AutoFocus takes it too.
func TestFocusNoRingOptions(t *testing.T) {
	tt, heading, open, dialog := focusFromCode(t, FocusOptions{NoRing: true, FocusVisible: true})
	tt.Key(0, KeyTab)
	tt.Key(0, KeyTab)
	tt.Key(0, KeyEnter)
	tt.Frame()
	if !heading.Focused() || heading.FocusVisible() {
		t.Errorf("focused %v, visible %v; want focused, hidden", heading.Focused(), heading.FocusVisible())
	}
	tt.Key(0, KeyTab)
	if !open.Focused() || !open.FocusVisible() {
		t.Fatalf("after Tab: focused %v, visible %v; want both", open.Focused(), open.FocusVisible())
	}
	open.Focus(FocusOptions{NoRing: true})
	if !open.Focused() || open.FocusVisible() {
		t.Errorf("given again: focused %v, visible %v; want focused, hidden", open.Focused(), open.FocusVisible())
	}
	tt.Key(0, KeyTab)
	tt.Key(0, KeyEnter)
	tt.Frame()
	if ok := dialog(); !ok.Focused() || ok.FocusVisible() {
		t.Errorf("AutoFocus: focused %v, visible %v; want focused, hidden", ok.Focused(), ok.FocusVisible())
	}
}
