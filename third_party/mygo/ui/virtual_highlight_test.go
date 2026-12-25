package ui

import (
	"fmt"
	"slices"
	"testing"

	"github.com/egoist/mygo/style"
)

// TestVirtualAutocompleteTypingClearsHighlight: typing on after moving to
// a suggestion highlights none, and Enter submits what was typed, with
// the suggestions virtualized or not.
func TestVirtualAutocompleteTypingClearsHighlight(t *testing.T) {
	for _, n := range []int{20, 80} {
		var cities []string
		for i := range n {
			cities = append(cities, fmt.Sprintf("Springfield %02d", i))
		}
		value, submitted := NewSignal(""), ""
		tt := NewTester(func() {
			Column().Style(style.Align(style.Start)).Children(func() {
				Autocomplete(value, cities).OnSubmit(func() { submitted = value.Peek() }).Label("City")
			})
		}, 400, 400)
		tt.UseScreenReader()
		tt.Click("City")
		tt.Type("Spring")
		tt.Key(0, KeyDown)
		if got := highlightedLabel(tt); got != "Springfield 00" {
			t.Fatalf("%d: Down highlights %q", n, got)
		}
		tt.Type("f")
		tt.Frame()
		if got := highlightedLabel(tt); got != "City" {
			t.Errorf("%d: typing on leaves %q highlighted", n, got)
		}
		tt.Key(0, KeyEnter)
		if value.Peek() != "Springf" || submitted != "Springf" {
			t.Errorf("%d: Enter gave %q and submitted %q", n, value.Peek(), submitted)
		}
	}
}

// TestVirtualComboboxHighlightFollowsOptions: the option highlighted
// keeps the highlight as others come before it or go, and loses it as it
// goes itself, with the options virtualized or not.
func TestVirtualComboboxHighlightFollowsOptions(t *testing.T) {
	for _, n := range []int{20, 80} {
		var all []string
		for i := range n {
			all = append(all, fmt.Sprintf("Option %02d", i))
		}
		options := NewSignalFunc(all[10:], slices.Equal[[]string])
		choice := NewSignal("")
		tt := NewTester(func() {
			Column().Style(style.Align(style.Start)).Children(func() {
				Combobox(choice, options).Label("Pick")
			})
		}, 400, 400)
		tt.UseScreenReader()
		tt.Click("Pick")
		tt.Key(0, KeyDown)
		tt.Key(0, KeyDown)
		if got := highlightedLabel(tt); got != "Option 11" {
			t.Fatalf("%d: Down twice highlights %q", n, got)
		}
		options.Set(all)
		tt.Frame()
		if got := highlightedLabel(tt); got != "Option 11" {
			t.Errorf("%d: with ten more before it, %q is highlighted", n, got)
		}
		options.Set(all[5:])
		tt.Frame()
		if got := highlightedLabel(tt); got != "Option 11" {
			t.Errorf("%d: with five fewer before it, %q is highlighted", n, got)
		}
		tt.Key(0, KeyDown)
		if got := highlightedLabel(tt); got != "Option 12" {
			t.Errorf("%d: Down highlights %q", n, got)
		}
		// Far past those in view.
		var before []string
		for i := range 25 {
			before = append(before, fmt.Sprintf("Before %02d", i))
		}
		options.Set(append(before, all...))
		tt.Frame()
		if got := highlightedLabel(tt); got != "Option 12" {
			t.Errorf("%d: with 25 more before it, %q is highlighted", n, got)
		}
		options.Set(append(slices.Clone(all[:12]), all[13:]...))
		tt.Frame()
		if got := highlightedLabel(tt); got != "Pick" {
			t.Errorf("%d: with it gone, %q is highlighted", n, got)
		}
	}
}

// TestVirtualSelectFocusFollowsOptions: the option with the focus keeps
// it as others come before it, for the keys to go on from there, with the
// options virtualized (Items) or not. The panel of virtualized ones takes
// it as the option goes.
func TestVirtualSelectFocusFollowsOptions(t *testing.T) {
	for _, virtual := range []bool{false, true} {
		var all []string
		for i := range 40 {
			all = append(all, fmt.Sprintf("Option %02d", i))
		}
		options := NewSignalFunc(all[10:], slices.Equal[[]string])
		choice := NewSignal("")
		tt := NewTester(func() {
			Column().Style(style.Align(style.Start)).Children(func() {
				sel := SelectBase(choice)
				sel.Trigger.Label("Pick").Children(func() { Text("Pick") })
				sel.Popup(func(panel Element) {
					fill := func(o string, item Element) {
						item.Label(o).Style(style.Height(20), style.NoShrink(true)).Children(func() { Text(o) })
					}
					if virtual {
						panel.Style(style.MaxHeight(300))
						sel.Items(options, fill)
						return
					}
					panel.Style(style.MaxHeight(300), style.Overflow(style.Scroll))
					For(options, func(o string) string { return o }, func(o string) { fill(o, sel.Item(o)) })
				})
			})
		}, 400, 400)
		tt.UseScreenReader()
		tt.Click("Pick")
		tt.Key(0, KeyDown)
		tt.Key(0, KeyDown)
		options.Set(all[5:])
		tt.Frame()
		if got := highlightedLabel(tt); got != "Option 11" {
			t.Errorf("virtual %v: with five more before it, %q has the focus", virtual, got)
		}
		tt.Key(0, KeyDown)
		if got := highlightedLabel(tt); got != "Option 12" {
			t.Errorf("virtual %v: Down goes to %q", virtual, got)
		}
		if virtual {
			options.Set(append(slices.Clone(all[5:12]), all[13:]...))
			tt.Frame()
			tt.Key(0, KeyDown)
			if got := highlightedLabel(tt); got != "Option 05" {
				t.Errorf("Down with the option gone goes to %q", got)
			}
		}
		want := highlightedLabel(tt)
		tt.Key(0, KeyEnter)
		if got := choice.Peek(); got != want {
			t.Errorf("virtual %v: Enter chose %q, not %q", virtual, got, want)
		}
	}
}

// highlightedLabel returns the name of what assistive technology takes
// for the focus: the option highlighted, or the input with none.
func highlightedLabel(tt *Tester) string {
	tree := tt.accessTree()
	for _, n := range tree.Nodes {
		if n.ID == tree.Focus {
			return n.Label
		}
	}
	return ""
}
