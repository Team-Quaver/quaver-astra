package ui

import "testing"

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
