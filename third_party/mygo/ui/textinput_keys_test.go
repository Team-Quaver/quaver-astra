package ui

import (
	"strings"
	"testing"

	"github.com/egoist/mygo/internal/platform"
	"github.com/egoist/mygo/style"
)

// A key a handler acts on is Handled, for macOS to give the input method
// none of it; one a text input only keeps to type it is not, as its text
// comes from the input method. A key a text input acts on is Handled
// too, as the engine edits with the keys that reach it (architecture
// guide, "Text input"), where before 1.0 the input method's commands
// moved the caret.
func TestKeyHandled(t *testing.T) {
	tt := NewTester(func() {
		TextInput(NewSignal("abc")).OnKey(func(k KeyEvent) bool {
			return k.Mods == Alt|Shift && k.Key == KeyF
		}).Style(style.Width(250)).AutoFocus()
	}, 300, 100)
	for _, c := range []struct {
		mods platform.Modifiers
		key  platform.Key
		want bool
	}{
		{0, platform.KeyJ, false},
		{platform.ModShift, platform.KeyJ, false},
		{0, platform.KeySpace, false},
		{0, platform.KeyLeft, true},
		{platform.ModAlt | platform.ModShift, platform.KeyF, true},
	} {
		handled := false
		tt.e.event(platform.SurfaceEvent{Kind: platform.KeyPressed, Key: c.key, PhysicalKey: c.key, Mods: c.mods, Handled: &handled})
		tt.e.event(platform.SurfaceEvent{Kind: platform.KeyReleased, Key: c.key, PhysicalKey: c.key, Mods: c.mods})
		if handled != c.want {
			t.Errorf("key %v with %v: handled %v, want %v", c.key, c.mods, handled, c.want)
		}
	}
}

// PageUp and PageDown with Control, Command or the Windows key go to
// shortcuts from a text field, as switching tabs with Ctrl+PageDown does;
// Alt with them does too but on macOS, where it pages the text, as
// NSTextView's pageDown:. Alone or with Shift, a text area pages its text.
func TestTextFieldsLeaveModifiedPageKeysToShortcuts(t *testing.T) {
	all := []Modifiers{0, Shift, Ctrl, Ctrl | Shift, Alt, Super}
	for _, multiline := range []bool{false, true} {
		value := NewSignal("one\ntwo\nthree")
		ran := map[Modifiers]int{}
		tt := NewTester(func() {
			if multiline {
				TextArea(value).Style(style.Width(250), style.Height(100)).AutoFocus()
			} else {
				TextInput(value).Style(style.Width(250)).AutoFocus()
			}
			for _, m := range all {
				Shortcut(m, KeyPageDown, func() { ran[m]++ })
			}
		}, 300, 200)
		for _, m := range all {
			tt.Key(m, KeyPageDown)
			field := m&^Shift == 0 && multiline || m == Alt && platform.MacKeys
			if got := ran[m] == 0; got != field {
				t.Errorf("multiline %v: the field took %v+PageDown: %v, want %v", multiline, m, got, field)
			}
		}
	}
	// With no shortcut of the key, a text area still pages its text.
	for _, m := range all {
		value := NewSignal(strings.Repeat("line\n", 40))
		var area *TextAreaElement
		tt := NewTester(func() {
			area = TextArea(value)
			area.Style(style.Width(250), style.Height(100), style.Overflow(style.Scroll)).AutoFocus()
		}, 300, 200)
		tt.e.handle(func() { area.SetTextSelection(0, 0) })
		tt.Frame()
		tt.Key(m, KeyPageDown)
		if _, caret := area.TextSelection(); caret == 0 || caret == len([]rune(value.Peek())) {
			t.Errorf("%v+PageDown with no shortcut of it: the caret at %d, want a page down", m, caret)
		}
	}
}

// Ctrl+Up and Ctrl+Down, Option's on macOS, move by paragraphs, as the
// rich text editor: up to the start of the caret's paragraph, or the one
// before's when it is there already; down to the end of it or the one
// after's on macOS, and to the next one's start elsewhere. An input's
// are its start and its end.
func TestTextFieldsMoveByParagraphs(t *testing.T) {
	para := Ctrl
	if platform.MacKeys {
		para = Alt
	}
	value := NewSignal("one two")
	tt := NewTester(func() {
		TextInput(value).Label("field").Style(style.Width(250))
	}, 300, 200)
	tt.Focus("field")
	ed := editOf(t, tt, "field")
	tt.Key(0, KeyEnd)
	tt.Key(0, KeyLeft)
	tt.Key(para, KeyUp)
	if ed.caret != 0 || ed.anchor != 0 {
		t.Errorf("%v+Up in an input went to %d..%d, want its start", para, ed.anchor, ed.caret)
	}
	tt.Key(para, KeyDown)
	if ed.caret != 7 || ed.anchor != 7 {
		t.Errorf("%v+Down in an input went to %d..%d, want its end, 7", para, ed.anchor, ed.caret)
	}
	tt.Key(para|Shift, KeyUp)
	if ed.caret != 0 || ed.anchor != 7 {
		t.Errorf("%v+Shift+Up in an input selected %d..%d, want 7..0", para, ed.anchor, ed.caret)
	}

	text := NewSignal("first\nsecond line\nthird")
	tt = NewTester(func() {
		TextArea(text).Label("notes").Style(style.Width(300))
	}, 400, 400)
	tt.Focus("notes")
	ed = editOf(t, tt, "notes")
	at := func(want int, what string) {
		t.Helper()
		if ed.caret != want {
			t.Errorf("%s went to %d, want %d", what, ed.caret, want)
		}
	}
	tt.Key(Ctrl, KeyEnd)
	tt.Key(0, KeyLeft)
	tt.Key(para, KeyUp)
	at(18, "Up from inside the last paragraph")
	tt.Key(para, KeyUp)
	at(6, "Up from a paragraph's start")
	tt.Key(para, KeyUp)
	at(0, "Up from the second paragraph's start")
	tt.Key(para, KeyUp)
	at(0, "Up at the start")
	down := []int{6, 18}
	if platform.MacKeys {
		down = []int{5, 17}
	}
	tt.Key(para, KeyDown)
	at(down[0], "Down from the first paragraph's start")
	tt.Key(para, KeyDown)
	at(down[1], "Down again")
	tt.Key(para, KeyDown)
	at(23, "Down from the second paragraph")
	tt.Key(para, KeyDown)
	at(23, "Down at the end")
	// Shift extends from the caret, and without it a selection collapses
	// to the edge of the paragraph on the arrow's side.
	tt.Key(para|Shift, KeyUp)
	tt.Key(para|Shift, KeyUp)
	if ed.anchor != 23 || ed.caret != 6 {
		t.Errorf("Shift twice up selected %d..%d, want 23..6", ed.anchor, ed.caret)
	}
	tt.Key(para, KeyDown)
	if ed.anchor != 23 || ed.caret != 23 {
		t.Errorf("Down from a selection went to %d..%d, want the end of its last paragraph", ed.anchor, ed.caret)
	}
}
