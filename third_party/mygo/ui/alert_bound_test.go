package ui

import (
	"testing"
)

// An alert's title and message follow a function, signal or memo, as
// before 1.0 an alert showed the strings of the frame: the name in its
// title changes while it shows, which assistive technology reads too, and
// a message that says nothing hides.
func TestAlertDialogFollows(t *testing.T) {
	open := NewSignal(true)
	name := NewSignal("Notes")
	note := NewSignal("You can put it back from the Trash.")
	tt := NewTester(func() {
		AlertDialog(open, func() string { return "Move “" + name.Get() + "” to the Trash?" }, note,
			AlertButton{Label: "Cancel"}, AlertButton{Label: "Move to Trash"})
	}, 500, 400)
	if !tt.HasText("Move “Notes” to the Trash?") || !tt.HasText("You can put it back from the Trash.") {
		t.Fatalf("the alert shows %q", tt.Texts())
	}
	if a, ok := tt.AccessByRole(RoleAlertDialog, "Move “Notes” to the Trash?"); !ok || a.Description != "You can put it back from the Trash." {
		t.Errorf("assistive technology reads the alert as %+v, %v", a, ok)
	}
	name.Set("Drafts")
	note.Set("")
	tt.Frame()
	if !tt.HasText("Move “Drafts” to the Trash?") || tt.HasText("Move “Notes” to the Trash?") {
		t.Errorf("after the name changed, the alert shows %q", tt.Texts())
	}
	if _, ok := tt.AccessByRole(RoleAlertDialog, "Move “Drafts” to the Trash?"); !ok {
		t.Error("assistive technology reads the old title")
	}
	if tt.HasText("You can put it back from the Trash.") {
		t.Errorf("an empty message shows the old one: %q", tt.Texts())
	}
}
