package ui

import (
	"testing"

	"github.com/egoist/mygo/style"
)

// An element's OnShortcut runs for its key with exactly its modifiers,
// pressed while the focus is on the element or inside it, unless what
// has the focus takes the key; elsewhere it does not, as before 1.0.
func TestElementOnShortcut(t *testing.T) {
	text := NewSignal("")
	bolds := 0
	tt := NewTester(func() {
		Box().Style(style.Gap(8)).Children(func() {
			Box().OnShortcut(Cmd, KeyB, func() { bolds++ }).Children(func() {
				TextInput(text).Label("Body")
			})
			Button("Elsewhere")
		})
	}, 300, 200)
	if err := tt.Focus("Body"); err != nil {
		t.Fatal(err)
	}
	tt.Key(Cmd, KeyB)
	if bolds != 1 {
		t.Fatalf("Cmd+B in the field: %d bolds, want 1", bolds)
	}
	tt.Key(Cmd|Shift, KeyB)
	tt.Key(Alt, KeyB)
	if bolds != 1 {
		t.Fatalf("other modifiers: %d bolds, want 1", bolds)
	}
	if err := tt.Focus("Elsewhere"); err != nil {
		t.Fatal(err)
	}
	tt.Key(Cmd, KeyB)
	if bolds != 1 {
		t.Fatalf("Cmd+B with the focus outside: %d bolds, want 1", bolds)
	}
}
