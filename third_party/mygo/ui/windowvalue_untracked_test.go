package ui

import (
	"strings"
	"testing"
)

// A window value read in a view's body, by the app, is reported as a
// signal read there is: it is read once and never followed (#3005).
// Read in a binding it is not, nor as package ui makes its widgets.
func TestWindowValueReadInBody(t *testing.T) {
	tt := NewTester(func() {
		name := "light"
		if Current().Theme().Dark {
			name = "dark"
		}
		Text(name)
		_ = Current().Preferences()
		_ = Current().Zoom()
		_ = Current().Modifiers()
		_ = Current().Direction()
	}, 200, 100)
	if u := tt.Untracked(); len(u) != 5 {
		t.Fatalf("untracked %q, want the 5 reads of the window's values", u)
	} else {
		for _, at := range u {
			if !strings.Contains(at, "windowvalue_untracked_test.go") {
				t.Errorf("reported at %s, not at the read", at)
			}
		}
	}

	tt = NewTester(func() {
		Text(func() string {
			if Current().Theme().Dark {
				return "dark"
			}
			return "light"
		})
		Untrack(func() bool { return Current().Theme().Dark })
		// Widgets that read the theme and the direction as they are made.
		Button("OK")
		Checkbox(NewSignal(true), "On")
		Slider(NewSignal(0.5), 0, 1)
	}, 200, 100)
	tt.SetDark(true)
	tt.Frame()
	if u := tt.Untracked(); len(u) != 0 {
		t.Errorf("untracked %q, want none", u)
	}
	if got := tt.Texts(); len(got) == 0 || got[0] != "dark" {
		t.Errorf("texts %q, want the binding to follow the theme", got)
	}
}
