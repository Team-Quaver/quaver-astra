package ui

import (
	"fmt"
	"testing"

	"github.com/egoist/mygo/style"
)

// TestKeysUnderStillPointer: the option or item a key moves to keeps the
// highlight as the popup scrolls to it, though the pointer rests on
// another of them; the pointer takes it back once it moves.
func TestKeysUnderStillPointer(t *testing.T) {
	var forty, eighty []string
	for i := range 80 {
		o := fmt.Sprintf("Option %02d", i)
		if eighty = append(eighty, o); i < 40 {
			forty = append(forty, o)
		}
	}
	for _, tc := range []struct {
		name    string
		options []string
		view    func(options []string)
	}{
		{"Select", forty, func(o []string) { Select(NewSignal(o[0]), o).Label("Pick") }},
		{"Select virtualized", eighty, func(o []string) { Select(NewSignal(o[0]), o).Label("Pick") }},
		{"Combobox", forty, func(o []string) { Combobox(NewSignal(o[0]), o).Label("Pick") }},
		{"Combobox virtualized", eighty, func(o []string) { Combobox(NewSignal(o[0]), o).Label("Pick") }},
		{"MenuBase", forty, func(o []string) {
			m := MenuBase(NewSignal(false))
			m.Trigger.Label("Pick").Children(func() { Text("Pick") })
			m.Popup(func(panel Element) {
				panel.Style(style.Overflow(style.Scroll), style.MaxHeight(280))
				for _, s := range o {
					m.Item().Label(s).Style(style.Height(24), style.NoShrink(true)).Children(func() { Text(s) })
				}
			})
		}},
		{"PopoverMenuButton", forty, func(o []string) {
			PopoverMenuButton("Pick", func(m *Menu) {
				for _, s := range o {
					m.Item(s)
				}
			}).Label("Pick")
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tt := NewTester(func() {
				Column().Style(style.Align(style.Start)).Children(func() { tc.view(tc.options) })
			}, 400, 400)
			tt.UseScreenReader()
			at := func(want string) {
				t.Helper()
				tree := tt.accessTree()
				for _, n := range tree.Nodes {
					if n.ID == tree.Focus {
						if n.Label != want {
							t.Fatalf("%q is highlighted, not %q", n.Label, want)
						}
						return
					}
				}
				t.Fatalf("nothing is highlighted, not %q", want)
			}
			tt.Click("Pick")
			rest := box(t, tt, "Option 05").Center()
			tt.MoveTo(rest)
			at("Option 05")
			for i := range 20 {
				tt.Key(0, KeyDown)
				tt.Frame()
				at(tc.options[6+i])
			}
			// The pointer moves on to another option, then back to where it rested.
			var underRest, other string
			var otherPt Point
			for _, o := range tc.options {
				r, ok := tt.Find(o)
				if !ok {
					continue
				}
				if r.Contains(rest) {
					underRest = o
				} else if other == "" && r.Y > 100 && o != "Option 25" {
					other, otherPt = o, r.Center()
				}
			}
			if underRest == "" || other == "" {
				t.Fatalf("could not find options under rest (%q) and elsewhere (%q)", underRest, other)
			}
			tt.MoveTo(otherPt)
			at(other)
			tt.MoveTo(rest)
			at(underRest)
		})
	}
}

// TestComboboxTypingUnderStillPointer: what is typed highlights the
// first match, which Enter chooses, though the pointer rests on another
// of the options.
func TestComboboxTypingUnderStillPointer(t *testing.T) {
	for _, n := range []int{40, 80} {
		var options []string
		for i := range n {
			options = append(options, fmt.Sprintf("Option %02d", i))
		}
		choice := NewSignal(options[0])
		tt := NewTester(func() {
			Column().Style(style.Align(style.Start)).Children(func() {
				Combobox(choice, options).Label("Pick")
			})
		}, 400, 400)
		tt.Click("Pick")
		tt.MoveTo(box(t, tt, "Option 05").Center())
		tt.Type("2")
		tt.Frame()
		tt.Key(0, KeyEnter)
		if got := choice.Peek(); got != "Option 02" {
			t.Errorf("%d options: typing 2 and Enter chose %s", n, got)
		}
	}
}
