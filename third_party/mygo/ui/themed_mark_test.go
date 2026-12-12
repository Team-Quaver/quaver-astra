package ui

import (
	"bytes"
	"testing"

	"github.com/egoist/mygo/style"
)

// Mounting or re-theming a Themed marks its own subtree, not the
// window's: the siblings beside it do not paint again, those after it
// move as it grows, and the window shows what it shows made in the new
// theme (#3301).
func TestThemedMarksOnlyItsSubtree(t *testing.T) {
	compact := *DarkTheme()
	compact.Radius = 12
	compact.FontSize = 15
	view := func(show *Signal[bool], th *Signal[*Theme]) func() {
		return func() {
			Column().Children(func() {
				for i := 0; i < 40; i++ {
					Textf("sibling %02d", i)
				}
				Show(show, func() {
					Themed(th).Children(func() {
						Button("inside")
						Text("inside words")
					})
				})
				for i := 0; i < 5; i++ {
					Textf("after %d", i)
				}
			})
		}
	}
	show := NewSignal(false)
	th := NewSignal[*Theme](DarkTheme())
	tt := NewTester(view(show, th), 400, 1200)
	tt.e.stats = Stats{}
	show.Set(true)
	tt.Frame()
	if p := tt.Stats().Painted; p > 25 {
		t.Errorf("mounting a Themed repainted %d nodes, want the subtree's", p)
	}
	// Re-theming it is the same: its own tree, not the window's.
	tt.e.stats = Stats{}
	th.Set(&compact)
	tt.Frame()
	if p := tt.Stats().Painted; p > 25 {
		t.Errorf("re-theming repainted %d nodes, want the subtree's", p)
	}
	if m := tt.Stats().Measured; m > 40 {
		t.Errorf("re-theming measured %d nodes, want the subtree's and its parents'", m)
	}
	// What the window shows is what it shows made in that theme.
	fresh := NewTester(view(NewSignal(true), NewSignal[*Theme](&compact)), 400, 1200)
	if !bytes.Equal(tt.Image().Pix, fresh.Image().Pix) {
		t.Error("the window after the theme change differs from the window made in it")
	}
}

// A theme change of a Themed reaches the layers opened from inside it,
// and those opened from inside them, as a submenu is from its menu:
// their panels take its Radius and paint in it, and the window shows
// what it does made in that theme from the start.
func TestThemedChangeReachesItsLayers(t *testing.T) {
	round := *DarkTheme()
	round.Radius = 14
	round.FontSize = 15
	view := func(th *Signal[*Theme], p1, p2 *Element) func() {
		return func() {
			Current().SetTheme(LightTheme())
			Column().Style(style.Padding(20), style.Gap(8)).Children(func() {
				for i := 0; i < 5; i++ {
					Textf("sibling %d", i)
				}
				Themed(th).Children(func() {
					open := Button("Open")
					Popover(open, NewSignal(true), func(p Element) {
						*p1 = p
						deeper := Button("Deeper")
						Popover(deeper, NewSignal(true), func(p Element) {
							*p2 = p
							Text("nested")
						}, Placement{Side: SideRight})
					})
				})
			})
		}
	}
	var p1, p2 Element
	th := NewSignal[*Theme](LightTheme())
	tt := NewTester(view(th, &p1, &p2), 600, 400)
	th.Set(&round)
	tt.Frame()
	var f1, f2 Element
	fresh := NewTester(view(NewSignal[*Theme](&round), &f1, &f2), 600, 400)
	for _, c := range []struct {
		name     string
		got, ref Element
	}{{"the popover", p1, f1}, {"the popover opened from it", p2, f2}} {
		if got, want := tt.e.style(c.got.node()).Radius, fresh.e.style(c.ref.node()).Radius; got != want {
			t.Errorf("%s has radius %v after the change, %v made in the theme", c.name, got, want)
		}
		if got, want := c.got.Bounds(), c.ref.Bounds(); got != want {
			t.Errorf("%s is at %v after the change, %v made in the theme", c.name, got, want)
		}
	}
	if !bytes.Equal(tt.Image().Pix, fresh.Image().Pix) {
		t.Error("the window after the theme change differs from the window made in it")
	}
}
