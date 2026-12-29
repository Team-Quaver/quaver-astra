package ui

import (
	"fmt"
	"slices"
	"testing"

	"github.com/egoist/mygo/style"
)

// optionsUpTo returns n options, "Option 00" and on.
func optionsUpTo(n int) []string {
	var out []string
	for i := range n {
		out = append(out, fmt.Sprintf("Option %02d", i))
	}
	return out
}

// inPopup fails t unless the element labeled label shows whole in the
// popup open on top, and returns how far its middle is from the popup's.
func inPopup(t *testing.T, tt *Tester, label string) float32 {
	t.Helper()
	r := box(t, tt, label)
	e := tt.e
	if len(e.layers) == 0 {
		t.Fatalf("no popup shows")
	}
	p := e.absRect(e.layers[len(e.layers)-1].root)
	if r.Y < p.Y-0.5 || r.Y+r.H > p.Y+p.H+0.5 {
		t.Errorf("%s is out of view, at %v; the popup shows %v", label, r, p)
	}
	return r.Center().Y - p.Center().Y
}

// TestPopupOpensOnChosen: a popup too high for its options opens
// scrolled to the one chosen, in its middle, by the pointer and by the
// keys, as a virtualized one does.
func TestPopupOpensOnChosen(t *testing.T) {
	name := func(s string) string { return s }
	for _, tc := range []struct {
		name string
		n    int
		view func(options []string, chosen string)
	}{
		{"Select", 40, func(o []string, v string) { Select(NewSignal(v), o).Label("Pick") }},
		{"SelectNamed", 40, func(o []string, v string) { SelectNamed(NewSignal(v), o, name).Label("Pick") }},
		{"MultiSelect", 40, func(o []string, v string) {
			MultiSelect(NewSignalFunc([]string{v}, slices.Equal[[]string]), o).Label("Pick")
		}},
		{"Combobox", 40, func(o []string, v string) { Combobox(NewSignal(v), o).Label("Pick") }},
		{"Select virtualized", 80, func(o []string, v string) { Select(NewSignal(v), o).Label("Pick") }},
		{"Combobox virtualized", 80, func(o []string, v string) { Combobox(NewSignal(v), o).Label("Pick") }},
	} {
		for _, key := range []Key{0, KeyDown} {
			t.Run(fmt.Sprintf("%s/%d", tc.name, key), func(t *testing.T) {
				options := optionsUpTo(tc.n)
				chosen := options[tc.n/2]
				tt := NewTester(func() {
					Column().Style(style.Align(style.Start)).Children(func() { tc.view(options, chosen) })
				}, 400, 400)
				if key == 0 {
					tt.Click("Pick")
				} else {
					tt.Key(0, KeyTab)
					tt.Key(0, key)
				}
				if off := inPopup(t, tt, chosen); abs32(off) > 13 {
					t.Errorf("%s shows %v from the popup's middle", chosen, off)
				}
			})
		}
	}
}

// TestPopupOpensOnLast: Up opens a popup on its last option or item, in
// view.
func TestPopupOpensOnLast(t *testing.T) {
	options := optionsUpTo(40)
	for _, tc := range []struct {
		name string
		view func()
	}{
		{"Select", func() { Select(NewSignal(""), options).Label("Pick") }},
		{"Combobox", func() { Combobox(NewSignal(options[3]), options).Label("Pick") }},
		{"Autocomplete", func() { Autocomplete(NewSignal(""), options, AutocompleteOptions{OpenOnClick: true}).Label("Pick") }},
		{"MenuBase", func() {
			m := MenuBase(NewSignal(false))
			m.Trigger.Label("Pick").Children(func() { Text("Pick") })
			m.Popup(func(panel Element) {
				panel.Style(style.Overflow(style.Scroll), style.MaxHeight(200))
				for _, o := range options {
					m.Item().Label(o).Style(style.Height(20), style.NoShrink(true)).Children(func() { Text(o) })
				}
			})
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tt := NewTester(func() {
				Column().Style(style.Align(style.Start)).Children(tc.view)
			}, 400, 400)
			tt.Key(0, KeyTab)
			tt.Key(0, KeyUp)
			inPopup(t, tt, options[len(options)-1])
		})
	}
}

// TestInlineComboboxLeavesPageAlone: the option an inline combobox
// highlights as it is made does not scroll the page to it.
func TestInlineComboboxLeavesPageAlone(t *testing.T) {
	var page Element
	tt := NewTester(func() {
		page = ScrollView().Style(style.Grow(1)).Children(func() {
			Box().Style(style.Height(900), style.NoShrink(true))
			cb := ComboboxBase(NewSignal(""))
			cb.Inline(func(panel Element) {
				for _, o := range optionsUpTo(5) {
					cb.Item(o).Label(o).Children(func() { Text(o) })
				}
			})
		})
	}, 400, 400)
	tt.Frame()
	if x := tt.e.ext[page.id]; x.scroll.scrollY != 0 {
		t.Errorf("the page scrolled to %v", x.scroll.scrollY)
	}
}
