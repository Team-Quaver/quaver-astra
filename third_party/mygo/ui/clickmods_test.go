package ui

import (
	"slices"
	"testing"

	"github.com/egoist/mygo/internal/platform"
)

// While an OnClick runs, Modifiers returns the keys its click was made
// with: those held as the pointer went down, though let go before the
// release, and none for a click by the keyboard or by assistive
// technology, whatever is held meanwhile, as pre-1.0's ClickModifiers.
func TestClickModifiersOfPress(t *testing.T) {
	var got []Modifiers
	tt := NewTester(func() {
		Button("Go").OnClick(func() { got = append(got, Current().Modifiers()) })
	}, 300, 200)
	r, _ := tt.Find("Go")
	tt.HoldModifiers(Shift)
	tt.ClickAt(r.Center())
	tt.HoldModifiers(0)
	tt.ClickAt(r.Center())
	// Cmd held as it went down, let go before the release.
	tt.Press(r.Center(), Cmd)
	tt.HoldModifiers(0)
	tt.Release(r.Center())
	// Space, with the focus on it.
	if err := tt.Focus("Go"); err != nil {
		t.Fatal(err)
	}
	tt.Key(0, KeySpace)
	// Assistive technology presses it while Shift is held.
	tt.HoldModifiers(Shift)
	for _, n := range tt.e.accessTree().Nodes {
		if n.Label == "Go" && n.Role == platform.RoleButton {
			tt.send(platform.SurfaceEvent{Kind: platform.AccessAction, ID: n.ID, Action: platform.AccessPress})
		}
	}
	tt.Frame()
	if want := []Modifiers{Shift, 0, Cmd, 0, 0}; !slices.Equal(got, want) {
		t.Fatalf("clicks read modifiers %v, want %v", got, want)
	}
	// Outside a click, the keys held now.
	if m := tt.e.ctx.Modifiers(); m != Shift {
		t.Fatalf("Modifiers outside a click = %v, want Shift", m)
	}
}
