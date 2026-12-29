package ui

import (
	"testing"

	"github.com/egoist/mygo/internal/platform"
	"github.com/egoist/mygo/style"
)

// TestAccessActions checks what the access tree offers assistive
// technology to do to each element, which the platforms gate their
// actions on (VoiceOver's press, UIA's patterns, ATK's actions): pressing
// buttons, focusing what takes the focus, stepping and setting sliders, setting the
// text of inputs, and scrolling into view what a scroll container holds;
// an unavailable button only focused, a disabled one nothing, and a
// read-only input no new value.
func TestAccessActions(t *testing.T) {
	text, fixed := NewSignal("hello"), NewSignal("fixed")
	level := NewSignal(0.5)
	tt := NewTester(func() {
		Column().Style(style.Height(200), style.Overflow(style.Scroll)).Children(func() {
			Button("Save").OnClick(func() {})
			Button("Delete").AccessDisabled(true).OnClick(func() {})
			Button("Close").Disabled(true).OnClick(func() {})
			Slider(level, 0, 1).Label("Level")
			TextInput(text).Label("Name")
			TextInput(fixed).ReadOnly(true).Label("Fixed")
			Box().Style(style.Height(600))
		})
	}, 300, 200)
	tt.Frame()
	tree := tt.e.accessTree()
	actions := func(label string) platform.AccessActions {
		t.Helper()
		for _, n := range tree.Nodes {
			if n.Label == label {
				return n.Actions
			}
		}
		t.Fatalf("no %q in the tree", label)
		return 0
	}
	const (
		focus  = platform.ActionFocus
		press  = platform.ActionPress
		scroll = platform.ActionScrollIntoView
		step   = platform.ActionIncrement | platform.ActionDecrement
		set    = platform.ActionSetValue
	)
	for _, c := range []struct {
		label     string
		want, not platform.AccessActions
	}{
		{"Save", focus | press | scroll, set | step},
		{"Delete", focus | scroll, press},
		{"Close", 0, focus | press | scroll},
		{"Level", focus | step | set | scroll, 0},
		{"Name", focus | set | scroll, step},
		{"Fixed", focus | scroll, set},
	} {
		got := actions(c.label)
		if got&c.want != c.want || got&c.not != 0 {
			t.Errorf("%s: actions %b, want %b and none of %b", c.label, got, c.want, c.not)
		}
	}
}

// TestAccessPressChoosesRow presses a row of a List as assistive
// technology does, which chooses it as a click does, and an item of a
// GridView.
func TestAccessPressChoosesRow(t *testing.T) {
	items := []int{0, 1, 2, 3, 4}
	chosen, picked := NewSignal(-1), NewSignal(-1)
	tt := NewTester(func() {
		Column().Children(func() {
			List(items, func(i int) int { return i }, func(i int, _ ListRow) {
				Textf("Item %d", i)
			}).Select(chosen).Label("Items").Style(style.Height(120))
			GridView(items, func(i int) int { return i }, func(i int, _ ListRow) {
				Textf("Tile %d", i)
			}).Select(picked).Label("Tiles").Style(style.Height(120))
		})
	}, 300, 300)
	tt.Frame()
	press := func(label string) {
		t.Helper()
		for _, n := range tt.e.accessTree().Nodes {
			if n.Label == label && n.Role == platform.RoleListItem {
				if n.Actions&platform.ActionPress == 0 {
					t.Errorf("%s offers no press: actions %b", label, n.Actions)
				}
				tt.send(platform.SurfaceEvent{Kind: platform.AccessAction, ID: n.ID, Action: platform.AccessPress})
				return
			}
		}
		t.Fatalf("no row %q", label)
	}
	press("Item 3")
	if got := chosen.Peek(); got != 3 {
		t.Errorf("chosen %d, want 3", got)
	}
	press("Tile 2")
	if got := picked.Peek(); got != 2 {
		t.Errorf("picked %d, want 2", got)
	}
}
