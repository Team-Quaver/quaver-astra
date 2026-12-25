package ui

import (
	"testing"

	"github.com/egoist/mygo/style"
)

// A view sees the modifier keys held on their own, follows them as they
// change, and lets them go with the window's focus.
func TestModifiersHeld(t *testing.T) {
	var seen []Modifiers
	tt := NewTester(func() {
		c := Current()
		Show(func() bool {
			m := c.Modifiers()
			seen = append(seen, m)
			return m&Cmd != 0
		}, func() { Text("Shortcuts") })
	}, 200, 100)
	if tt.HasText("Shortcuts") {
		t.Fatal("shortcuts with nothing held")
	}
	tt.HoldModifiers(Cmd)
	if !tt.HasText("Shortcuts") || seen[len(seen)-1] != Cmd {
		t.Fatalf("holding Cmd: %v", seen)
	}
	// A key pressed with them says what is held too.
	tt.Key(Cmd|Shift, KeyA)
	if seen[len(seen)-1] != Cmd|Shift {
		t.Errorf("after Cmd+Shift+A: %v", seen[len(seen)-1])
	}
	tt.HoldModifiers(0)
	if tt.HasText("Shortcuts") {
		t.Error("letting go kept the shortcuts")
	}
	tt.HoldModifiers(Cmd)
	tt.SetFocused(false)
	if tt.HasText("Shortcuts") {
		t.Error("the window losing the keyboard kept Cmd held")
	}
}

// The modifiers HoldModifiers holds come with the pointer's moves,
// presses, releases and the wheel, as Context.Modifiers tells, until let
// go of or the window loses the keyboard.
func TestHoldModifiersAcrossPointerEvents(t *testing.T) {
	type event struct {
		kind string
		mods Modifiers
	}
	var events []event
	var c *Context
	tt := NewTester(func() {
		c = Current()
		Box().Style(style.Width(200), style.Height(100)).OnPointerMove(func(x, y float32) {
			events = append(events, event{"move", c.Modifiers()})
		}).OnPointer(func(ev PointerEvent) {
			kinds := map[PointerEventKind]string{PointerPress: "press", PointerMove: "move", PointerRelease: "release"}
			events = append(events, event{kinds[ev.Kind], ev.Mods})
		}).OnScroll(func(ev ScrollEvent) bool {
			events = append(events, event{"scroll", ev.Mods})
			return true
		})
	}, 200, 100)
	expect := func(name, kind string, mods Modifiers, fn func()) {
		t.Helper()
		events = nil
		fn()
		if len(events) == 0 {
			t.Fatalf("%s: no events", name)
		}
		for _, ev := range events {
			if ev.mods != mods {
				t.Errorf("%s (%s): Mods = %v, want %v", name, ev.kind, ev.mods, mods)
			}
		}
		if last := events[len(events)-1].kind; last != kind {
			t.Errorf("%s: last kind = %s, want %s", name, last, kind)
		}
		if m := c.Modifiers(); m != mods {
			t.Errorf("%s: Context.Modifiers() = %v, want %v", name, m, mods)
		}
	}
	tt.HoldModifiers(Alt)
	expect("Move", "move", Alt, func() { tt.MoveTo(Point{20, 20}) })
	expect("Press", "press", Alt, func() { tt.PressButton(Point{20, 20}, 0, 1) })
	expect("Move while pressed", "move", Alt, func() { tt.MoveTo(Point{30, 20}) })
	expect("Release", "release", Alt, func() { tt.Release(Point{30, 20}) })
	expect("Press with Shift", "press", Alt|Shift, func() { tt.Press(Point{40, 20}, Alt|Shift) })
	expect("Release with Shift", "release", Alt|Shift, func() { tt.Release(Point{40, 20}) })
	tt.HoldModifiers(Alt)
	expect("Scroll", "scroll", Alt, func() { tt.Scroll(Point{40, 20}, 0, -10) })
	expect("Drag", "release", Alt, func() { tt.Drag(Point{40, 20}, Point{60, 20}) })

	tt.HoldModifiers(0)
	expect("Move after release", "move", 0, func() { tt.MoveTo(Point{50, 20}) })
	expect("Press after release", "press", 0, func() { tt.PressButton(Point{50, 20}, 0, 1) })
	expect("Release after release", "release", 0, func() { tt.Release(Point{50, 20}) })

	tt.HoldModifiers(Alt)
	tt.SetFocused(false)
	expect("Move after blur", "move", 0, func() { tt.MoveTo(Point{60, 20}) })
}

// A drag hears the modifiers held as it goes over a target and as it
// drops there.
func TestHoldModifiersAcrossDragAndDrop(t *testing.T) {
	var overMods, dropMods []Modifiers
	tt := NewTester(func() {
		c := Current()
		Column().Style(style.Gap(20), style.Padding(20)).Children(func() {
			Box().Label("Source").Style(style.Width(100), style.Height(40)).Drag("item")
			Box().Label("Target").Style(style.Width(200), style.Height(100)).
				OnDragOver(func(v string, over bool) {
					if over {
						overMods = append(overMods, c.Modifiers())
					}
				}).
				OnDrop(func(v string, at Point) { dropMods = append(dropMods, c.Modifiers()) })
		})
	}, 400, 400)
	src, _ := tt.Find("Source")
	target, _ := tt.Find("Target")
	tt.PressButton(Point{src.X + 10, src.Y + 10}, 0, 1)
	tt.MoveTo(Point{src.X + 30, src.Y + 30})
	tt.HoldModifiers(Alt)
	tt.MoveTo(Point{target.X + 20, target.Y + 20})
	if len(overMods) == 0 || overMods[len(overMods)-1] != Alt {
		t.Fatalf("OnDragOver saw modifiers %v, want Alt", overMods)
	}
	tt.Release(Point{target.X + 20, target.Y + 20})
	if len(dropMods) != 1 || dropMods[0] != Alt {
		t.Fatalf("a drop with Alt held saw modifiers %v, want [Alt]", dropMods)
	}
	tt.HoldModifiers(0)
	tt.PressButton(Point{src.X + 10, src.Y + 10}, 0, 1)
	tt.MoveTo(Point{src.X + 30, src.Y + 30})
	tt.MoveTo(Point{target.X + 20, target.Y + 20})
	tt.Release(Point{target.X + 20, target.Y + 20})
	if len(dropMods) != 2 || dropMods[1] != 0 {
		t.Fatalf("a drop after HoldModifiers(0) saw modifiers %v, want [Alt 0]", dropMods)
	}
}

func TestRightClickHeldModifiers(t *testing.T) {
	var seen []Modifiers
	tt := NewTester(func() {
		c := Current()
		Button("Open").ContextMenu(func(m *Menu) {
			seen = append(seen, c.Modifiers())
			m.Item("Copy")
		})
	}, 200, 100)
	defer tt.Close()
	tt.HoldModifiers(Shift)
	if err := tt.RightClick("Open"); err != nil {
		t.Fatal(err)
	}
	tt.CloseMenu()
	tt.HoldModifiers(0)
	r, _ := tt.Find("Open")
	tt.RightClickAt(r.Center())
	if len(seen) != 2 || seen[0] != Shift || seen[1] != 0 {
		t.Errorf("menu modifiers = %v, want [%v 0]", seen, Shift)
	}
}
