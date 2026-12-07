package ui

import (
	"testing"

	"github.com/egoist/mygo/internal/platform"
	"github.com/egoist/mygo/style"
)

// keyRepeat sends key's auto-repeat, as a key held down sends it.
func keyRepeat(tt *Tester, mods Modifiers, key Key) {
	tt.send(platform.SurfaceEvent{Kind: platform.KeyPressed, Key: platform.Key(key), PhysicalKey: platform.Key(key), Mods: platform.Modifiers(mods), Repeat: true})
}

// The window's shortcut tells a key held down repeating from its first
// press, and the element with the focus reads it from its keys.
func TestShortcutRepeatedInActions(t *testing.T) {
	var window, element []bool
	tt := NewTester(func() {
		c := Current()
		Shortcut(0, KeyDown, func() { window = append(window, c.ShortcutRepeated()) })
		Box().Style(style.Width(40), style.Height(20)).Label("list").Focusable().AutoFocus().
			OnKey(func(k KeyEvent) bool {
				if k.Key != KeyRight {
					return false
				}
				element = append(element, k.Repeat)
				return true
			})
	}, 100, 50)
	tt.KeyPress(0, KeyDown)
	keyRepeat(tt, 0, KeyDown)
	keyRepeat(tt, 0, KeyRight)
	tt.Key(0, KeyRight)
	if len(window) != 2 || window[0] || !window[1] {
		t.Fatalf("the window's shortcut saw repeats %v, want [false true]", window)
	}
	if len(element) != 2 || !element[0] || element[1] {
		t.Fatalf("the element saw repeats %v, want [true false]", element)
	}
}

func TestOverlayShortcutRepeated(t *testing.T) {
	var seen []bool
	tt := NewTester(func() {
		c := Current()
		Overlay(func() {
			Box().Style(style.Width(10), style.Height(10)).OverlayShortcut(0, KeyEscape, func() {
				seen = append(seen, c.ShortcutRepeated())
			})
		})
	}, 100, 50)
	keyRepeat(tt, 0, KeyEscape)
	if len(seen) != 1 || !seen[0] {
		t.Fatalf("the overlay saw repeats %v, want [true]", seen)
	}
}

// hint is a component that listens for its own key wherever it is made.
func hint(key Key, ran *int) {
	Shortcut(Cmd, key, func() { *ran++ })
	Text("⌘K")
}

// A shortcut made deep in the tree runs with nothing focused; a key an
// element there hears (OnKey) needs the focus in it.
func TestOnWindowShortcutFromDeepInTheTree(t *testing.T) {
	deep, scoped := 0, 0
	tt := NewTester(func() {
		Column().Children(func() {
			Column().OnKey(func(k KeyEvent) bool {
				if k.Key == KeyJ && k.Mods == Cmd {
					scoped++
					return true
				}
				return false
			}).Children(func() {
				hint(KeyK, &deep)
			})
		})
	}, 100, 50)
	tt.Key(Cmd, KeyK)
	if deep != 1 {
		t.Fatalf("a window shortcut made deep in the tree ran %d times with nothing focused", deep)
	}
	tt.Key(Cmd, KeyJ)
	if scoped != 0 {
		t.Fatal("an element deep in the tree heard a key while nothing in it had the focus")
	}
}

// The element with the focus takes its key before the window's
// shortcuts, and a modal dialog holds the shortcuts made behind it while
// it shows.
func TestOnWindowShortcutYieldsToTheFocusAndDialogs(t *testing.T) {
	behind, inside, focused := 0, 0, 0
	open := NewSignal(false)
	tt := NewTester(func() {
		Column().Children(func() {
			Column().Children(func() {
				hint(KeyK, &behind)
			})
			Box().Style(style.Width(40), style.Height(20)).Label("field").Focusable().OnKey(func(k KeyEvent) bool {
				if k.Key == KeyL && k.Mods == Cmd {
					focused++
					return true
				}
				return false
			})
		})
		Shortcut(Cmd, KeyL, func() { t.Error("the window took a key the focused element takes") })
		Show(open, func() {
			Overlay(func() {
				Column().Style(style.Width(style.Fill), style.Height(style.Fill)).Modal().Children(func() {
					hint(KeyI, &inside)
					Button("ok")
				})
			})
		})
	}, 200, 100)
	if err := tt.Click("field"); err != nil {
		t.Fatal(err)
	}
	tt.Key(Cmd, KeyL)
	if focused != 1 {
		t.Fatalf("the focused element took Cmd+L %d times", focused)
	}
	open.Set(true)
	tt.Frame()
	tt.Key(Cmd, KeyK)
	if behind != 0 {
		t.Fatal("a window shortcut made behind a dialog ran")
	}
	tt.Key(Cmd, KeyI)
	if inside != 1 {
		t.Fatalf("a window shortcut made in the dialog ran %d times", inside)
	}
	open.Set(false)
	tt.Frame()
	tt.Key(Cmd, KeyK)
	if behind != 1 {
		t.Fatalf("a window shortcut ran %d times once the dialog closed", behind)
	}
}
