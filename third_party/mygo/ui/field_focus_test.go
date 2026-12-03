package ui

import "testing"

func TestSearchFieldProgrammaticFocus(t *testing.T) {
	for _, mode := range []string{"focus", "auto", "handle", "handle-select", "binding"} {
		t.Run(mode, func(t *testing.T) {
			query, desired := "", "search"
			if mode == "handle-select" {
				query = "old"
			}
			focus := true
			var handle Handle
			switch mode {
			case "handle":
				handle.Focus()
			case "handle-select":
				handle.SelectAll()
			}
			tt := NewTester(func(c *Context) {
				field := SearchField(c.Key("search"), &query).Label("Search mail").Width(240)
				switch mode {
				case "focus":
					if focus {
						if field.Focus() != field {
							t.Fatal("Focus changed the field handle")
						}
						if !field.Focused() || !field.FocusWithin() {
							t.Fatal("field does not contain focus")
						}
						focus = false
					}
				case "auto":
					if field.AutoFocus() != field {
						t.Fatal("AutoFocus changed the field handle")
					}
				case "handle", "handle-select":
					field.Bind(&handle)
				case "binding":
					field.FocusBind(&desired, "search")
				}
				Button(c, "Next")
			}, 400, 200)
			tt.Type("invoice")
			if query != "invoice" {
				t.Fatalf("typed %q, want %q", query, "invoice")
			}
			if (mode == "handle" || mode == "handle-select") && !handle.Focused(tt.rt.public) {
				t.Fatal("handle did not report input focus")
			}
			tt.Key(0, KeyTab)
			if !tt.Focused("Next") {
				t.Fatal("Tab did not leave the search input")
			}
			tt.Key(Shift, KeyTab)
			tt.Type("x")
			if query != "x" {
				t.Fatalf("Tab did not return to input: %q", query)
			}
		})
	}
}
