package ui

import "testing"

// One accessor reading a store with Get serves every caller: a memo or a
// binding calling it follows the store, and a handler, a Watch's apply
// or a test calling it reads the value now, reported nowhere. Only a
// component's body calling it is reported, as it reads once there: the
// mistake the report is for. No second, peeking accessor is needed.
func TestOneGetAccessorServesEveryCaller(t *testing.T) {
	type machine struct{ Status string }
	st := NewStore(map[string]machine{"mini": {"idle"}})
	// statusOf is the app's one accessor, serving every caller.
	statusOf := func(name string) string { return st.Get()[name].Status }
	var clicked, applied string
	bound := 0
	tt := NewTester(func() {
		Column().Children(func() {
			label := NewMemo(func() string { return "mini: " + statusOf("mini") })
			Text(func() string { bound++; return label.Get() })
			Watch(label.Get, func(string, string) { applied = statusOf("mini") })
			Button("Check").OnClick(func() {
				clicked = statusOf("mini")
				st.Update(func(m *map[string]machine) { (*m)["mini"] = machine{"checking"} })
			})
		})
	}, 300, 200)
	if err := tt.Click("Check"); err != nil {
		t.Fatal(err)
	}
	if clicked != "idle" || applied != "checking" || !tt.HasText("mini: checking") || bound != 2 {
		t.Errorf("clicked %q, applied %q, %d binding runs; texts %q", clicked, applied, bound, tt.Texts())
	}
	if got := statusOf("mini"); got != "checking" { // a test's read
		t.Errorf("read %q", got)
	}
	if u := tt.Untracked(); len(u) != 0 {
		t.Errorf("reads in a memo, a handler, an apply and a test reported: %v", u)
	}

	// In a component's body it reads once, and is reported.
	tt2 := NewTester(func() { Text(statusOf("mini")) }, 300, 200)
	if u := tt2.Untracked(); len(u) != 1 {
		t.Errorf("a body's read: %d reported, want 1", len(u))
	}
}
