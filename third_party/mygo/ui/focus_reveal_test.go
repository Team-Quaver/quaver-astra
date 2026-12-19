package ui

import (
	"fmt"
	"testing"

	"github.com/egoist/mygo/style"
)

// The control Tab brings to the edge of a scroll comes into view with
// room for its focus ring, which reaches past its box, and no more: at
// the scroll's foot as Tab goes down and at its top as Shift+Tab goes back
// up, for a link, whose ring is around its text, and a check box, as for
// a button. A control the view holds but for its ring shows whole, the
// ring giving way.
func TestTabBringsTheFocusRingIntoView(t *testing.T) {
	var reach float32
	ringOf := func() {
		th := Current().Theme()
		reach = th.FocusRingOffset + th.FocusRingWidth
		if th.FocusRingWidth == 0 {
			reach += 2 // the theme's default width
		}
	}
	page := func(content func()) func() {
		return func() {
			ringOf()
			Column().Children(func() {
				ScrollView().Style(style.Height(200)).Children(func() {
					Box().Style(style.Height(300), style.NoShrink(true))
					content()
					Box().Style(style.Height(300), style.NoShrink(true))
				})
			})
		}
	}
	focused := func(t *testing.T, tt *Tester, r AccessRole, name string) Rect {
		t.Helper()
		a, ok := tt.AccessByRole(r, name)
		if !ok || !a.Focused {
			t.Fatalf("%s: shown %v, focused %v", name, ok, a.Focused)
		}
		return a.Bounds
	}
	t.Run("buttons", func(t *testing.T) {
		rows := focusRows(func(int, Element) {})
		tt := NewTester(func() { ringOf(); rows() }, 400, 300)
		for range 41 {
			tt.Key(0, KeyTab)
		}
		if r := focused(t, tt, RoleButton, "Row 40"); r.Y+r.H+reach != 200 {
			t.Errorf("Tab to Row 40 left it at y = %v..%v; want its ring's %v DIPs below it to end on the view's foot, at 200", r.Y, r.Y+r.H, reach)
		}
		for range 30 {
			tt.Key(Shift, KeyTab)
		}
		if r := focused(t, tt, RoleButton, "Row 10"); r.Y-reach != 0 {
			t.Errorf("Shift+Tab to Row 10 left it at y = %v..%v; want its ring's %v DIPs above it to start at the view's top", r.Y, r.Y+r.H, reach)
		}
	})
	for _, tc := range []struct {
		name    string
		role    AccessRole
		content func()
	}{
		{"The guide", RoleLink, func() {
			RichText(func() { Link("The guide", "https://example.com") })
		}},
		{"Remember me", RoleCheckBox, func() {
			Checkbox(NewSignal(false), "Remember me")
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tt := NewTester(page(tc.content), 400, 300)
			tt.Key(0, KeyTab)
			if r := focused(t, tt, tc.role, tc.name); r.Y+r.H+reach != 200 {
				t.Errorf("Tab to %q below the view left it at y = %v..%v; want its ring's %v DIPs below it to end on the view's foot",
					tc.name, r.Y, r.Y+r.H, reach)
			}
		})
	}
	t.Run("nearly as tall as the view", func(t *testing.T) {
		for _, h := range []float32{194, 196, 198, 200} {
			tt := NewTester(page(func() {
				Button("Tall").Style(style.Height(h), style.NoShrink(true))
			}), 400, 300)
			tt.Key(0, KeyTab)
			top, room := focused(t, tt, RoleButton, "Tall").Y, min(reach, (200-h)/2)
			if top != room {
				t.Errorf("Tab to a button %v DIPs tall left it at y = %v..%v; want it at %v..%v, whole, its ring %v DIPs each way",
					h, top, top+h, room, room+h, room)
			}
		}
	})
}

// Focus on the element that has the focus scrolls nothing: the view
// stays where the user scrolled it.
func TestFocusEveryFrameKeepsTheUserScroll(t *testing.T) {
	var row40 Element
	tt := NewTester(focusRows(func(i int, b Element) {
		if i == 40 {
			row40 = b
		}
	}), 400, 300)
	row40.Focus()
	tt.Frame()
	if _, in := rowShows(t, tt, "Row 40"); !in {
		t.Fatal("Focus didn't scroll Row 40 into view")
	}
	// The user scrolls back to the top, the focus staying on Row 40.
	tt.MoveTo(Point{100, 100})
	tt.Scroll(Point{100, 100}, 0, -10000)
	row40.Focus()
	tt.Frame()
	if r, in := rowShows(t, tt, "Row 40"); in || !tt.Focused("Row 40") {
		t.Errorf("Focus again on the focused Row 40 scrolled the view back (Row 40 at %v)", r.Y)
	}
}

// A control that takes the focus as a grip beside it is pressed stays
// where the user scrolled it, as one a click focuses does: Focus scrolls
// nothing while a pointer button is held.
func TestFocusUnderAPressKeepsTheScroll(t *testing.T) {
	var sc Element
	tt := NewTester(func() {
		Column().Children(func() {
			sc = ScrollView().Style(style.Height(200)).Children(func() {
				Box().Style(style.Height(150), style.NoShrink(true))
				// 150 to 250 of a view 200 high: its lower half is out of view.
				line := Box().Style(style.Height(100), style.NoShrink(true)).Focusable().Label("Line")
				Box().Style(abs(0, 150, 20, 100)).OnPress(func(down bool) {
					if down {
						line.Focus()
					}
				})
				Box().Style(style.Height(400), style.NoShrink(true))
			})
		})
	}, 400, 300)
	tt.Press(Point{10, 180}, 0)
	tt.Frame()
	if !tt.Focused("Line") {
		t.Fatal("the press on the grip didn't focus the line")
	}
	if _, y := tt.e.scrollOffset(tt.e.x(sc.node())); y != 0 {
		t.Errorf("the press scrolled the view to %v", y)
	}
	tt.Release(Point{10, 180})
}

// AutoFocus gives FocusOptions' PreventScroll on, also through a field
// that gives the focus to its input.
func TestAutoFocusAndHandlePreventScroll(t *testing.T) {
	for _, field := range []bool{false, true} {
		for _, prevent := range []bool{false, true} {
			t.Run(fmt.Sprintf("field=%v/prevent=%v", field, prevent), func(t *testing.T) {
				var sc, e Element
				tt := NewTester(func() {
					Column().Children(func() {
						sc = ScrollView().Style(style.Height(100), style.Width(200)).Children(func() {
							Box().Style(style.Height(300), style.Width(100), style.NoShrink(true))
							if field {
								e = SearchField(NewSignal("")).Label("q")
							} else {
								e = Button("Below")
							}
							e.AutoFocus(FocusOptions{PreventScroll: prevent})
						})
					})
				}, 400, 300)
				tt.Frame()
				if !e.FocusWithin() {
					t.Fatal("the element did not get the focus")
				}
				_, y := tt.e.scrollOffset(tt.e.x(sc.node()))
				if prevent && y != 0 {
					t.Errorf("PreventScroll scrolled to %v", y)
				}
				if !prevent && y <= 0 {
					t.Errorf("without PreventScroll, the offset stayed at %v", y)
				}
			})
		}
	}
}

// Focus and AutoFocus take at most one FocusOptions.
func TestFocusTwoOptionsPanic(t *testing.T) {
	for name, fn := range map[string]func(e Element){
		"Focus":     func(e Element) { e.Focus(FocusOptions{}, FocusOptions{}) },
		"AutoFocus": func(e Element) { e.AutoFocus(FocusOptions{}, FocusOptions{}) },
	} {
		t.Run(name, func(t *testing.T) {
			want := "ui: " + name + " takes at most one FocusOptions"
			defer func() {
				if r := recover(); r != want {
					t.Errorf("recovered %v, want %q", r, want)
				}
			}()
			NewTester(func() { fn(Box()) }, 100, 100)
		})
	}
}
