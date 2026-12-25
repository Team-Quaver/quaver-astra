package ui

import (
	"slices"
	"testing"
)

// Texts lists what text inputs and text areas hold, typed or set by the
// app, in tree order, as the window shows it: a password's as bullets,
// and never a placeholder.
func TestTextsIncludeInputs(t *testing.T) {
	name, notes, pass := NewSignal(""), NewSignal("seeded"), NewSignal("")
	tt := NewTester(func() {
		Column().Children(func() {
			Text("Form")
			TextInput(name).Placeholder("Your name")
			TextArea(notes).Placeholder("Notes")
			TextInput(pass).Password(true).Label("Password")
		})
	}, 400, 400)
	if got := tt.Texts(); !slices.Equal(got, []string{"Form", "seeded", "Password"}) {
		t.Errorf("texts %q, want [Form seeded Password]", got)
	}
	if err := tt.Focus("Your name"); err != nil {
		t.Fatal(err)
	}
	tt.Type("Ada")
	if err := tt.Focus("Notes"); err != nil {
		t.Fatal(err)
	}
	tt.Key(0, KeyEnd)
	tt.Type(" and typed")
	if err := tt.Focus("Password"); err != nil {
		t.Fatal(err)
	}
	tt.Type("hunter2")
	want := []string{"Form", "Ada", "seeded and typed", "Password", "•••••••"}
	if got := tt.Texts(); !slices.Equal(got, want) {
		t.Errorf("texts %q, want %q", got, want)
	}
	if !tt.HasText("Ada") || !tt.HasExactText("seeded and typed") || tt.HasText("hunter2") || tt.HasText("Your name") {
		t.Errorf("HasText of what was typed: texts %q", tt.Texts())
	}
}
