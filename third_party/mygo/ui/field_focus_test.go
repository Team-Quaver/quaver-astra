package ui

import "testing"

// A search field focused by the app types into its input, whichever way
// the app focuses it, and Tab leaves it and Shift-Tab comes back to it,
// selecting its text, which the keys typed then replace.
func TestSearchFieldProgrammaticFocus(t *testing.T) {
	for _, mode := range []string{"focus", "auto", "binding"} {
		t.Run(mode, func(t *testing.T) {
			query := NewSignal("")
			desired := NewSignal("search")
			tt := NewTester(func() {
				Column().Children(func() {
					field := SearchField(query).Label("Search mail")
					switch mode {
					case "focus":
						field.Focus()
					case "auto":
						field.AutoFocus()
					case "binding":
						field.FocusBind(desired, "search")
					}
					Button("Next")
				})
			}, 400, 200)
			tt.Type("invoice")
			if query.Peek() != "invoice" {
				t.Fatalf("typed %q, want %q", query.Peek(), "invoice")
			}
			if !tt.Focused("Search mail") {
				t.Fatal("the field does not hold the focus")
			}
			tt.Key(0, KeyTab)
			if !tt.Focused("Next") {
				t.Fatal("Tab did not leave the search input")
			}
			tt.Key(Shift, KeyTab)
			tt.Type("x")
			if query.Peek() != "x" {
				t.Fatalf("Shift-Tab did not return to the input selecting its text: %q", query.Peek())
			}
		})
	}
}
