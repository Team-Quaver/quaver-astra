package ui

import (
	"testing"

	"github.com/egoist/mygo/internal/platform"
)

// A window's shortcut of a key that types steps aside while a field
// takes text: the key types, as it would with no such shortcut.
func TestShortcutLeavesTypingToField(t *testing.T) {
	name := NewSignal("")
	ran, alt := 0, 0
	tt := NewTester(func() {
		Shortcut(0, KeyS, func() { ran++ })
		Shortcut(Shift, KeyJ, func() { ran++ })
		Shortcut(Cmd, KeyS, func() { ran += 10 })
		Shortcut(Alt, KeyF, func() { alt++ })
		Column().Children(func() {
			TextInput(name).Label("name")
			Button("go")
		})
	}, 300, 200)
	press := func(mods Modifiers, k Key) bool {
		handled := false
		tt.e.event(platform.SurfaceEvent{Kind: platform.KeyPressed, Key: platform.Key(k), Mods: platform.Modifiers(mods), Handled: &handled})
		return handled
	}
	if err := tt.Click("name"); err != nil {
		t.Fatal(err)
	}
	if press(0, KeyS) || press(Shift, KeyJ) || ran != 0 {
		t.Errorf("S and Shift+J in a field: handled, ran %d", ran)
	}
	if !press(Cmd, KeyS) || ran != 10 {
		t.Errorf("Cmd+S in a field: ran %d", ran)
	}
	// Option+F types on a Mac; elsewhere Alt+F is a chord, the shortcut's.
	if handled := press(Alt, KeyF); handled == platform.MacKeys || (alt == 1) == platform.MacKeys {
		t.Errorf("Alt+F in a field: handled %v, ran %d", handled, alt)
	}
	// In a browser on a Mac, Option types as it does in an app there.
	macBrowser, was := platform.MacBrowser, alt
	platform.MacBrowser = true
	handled := press(Alt, KeyF)
	platform.MacBrowser = macBrowser
	if handled || alt != was {
		t.Errorf("Option+F in a field in a Mac browser: handled %v, ran %d", handled, alt-was)
	}
	if err := tt.Click("go"); err != nil {
		t.Fatal(err)
	}
	if !press(0, KeyS) || ran != 11 {
		t.Errorf("S on a button: ran %d", ran)
	}
}

// An ancestor's OnShortcut of a key that types steps aside for a field
// inside it taking text, as Shortcut does; one given to the field runs.
func TestOnShortcutLeavesTypingToField(t *testing.T) {
	name, other := NewSignal(""), NewSignal("")
	panel, field := 0, 0
	tt := NewTester(func() {
		Column().OnShortcut(0, KeyJ, func() { panel++ }).OnShortcut(Cmd, KeyJ, func() { panel += 10 }).Children(func() {
			TextInput(name).Label("name")
			TextInput(other).Label("other").OnShortcut(0, KeySpace, func() { field++ })
			Button("go")
		})
	}, 300, 200)
	press := func(mods Modifiers, k Key) bool {
		handled := false
		tt.e.event(platform.SurfaceEvent{Kind: platform.KeyPressed, Key: platform.Key(k), Mods: platform.Modifiers(mods), Handled: &handled})
		return handled
	}
	if err := tt.Click("name"); err != nil {
		t.Fatal(err)
	}
	if press(0, KeyJ) || panel != 0 {
		t.Errorf("J in a field: the panel's shortcut ran %d", panel)
	}
	if !press(Cmd, KeyJ) || panel != 10 {
		t.Errorf("Cmd+J in a field: ran %d", panel)
	}
	if err := tt.Click("other"); err != nil {
		t.Fatal(err)
	}
	if !press(0, KeySpace) || field != 1 {
		t.Errorf("Space in the field with its own OnShortcut: ran %d", field)
	}
	if err := tt.Click("go"); err != nil {
		t.Fatal(err)
	}
	if !press(0, KeyJ) || panel != 11 {
		t.Errorf("J on a button: ran %d", panel)
	}
}
