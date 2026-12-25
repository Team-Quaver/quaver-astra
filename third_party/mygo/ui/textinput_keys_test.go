package ui

import (
	"slices"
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

// On Windows and Linux, a text field takes the CUA clipboard keys as the
// code editor and the terminal do: Ctrl+Insert copies, Shift+Insert
// pastes and Shift+Delete cuts, or deletes as Delete with nothing to cut,
// as in a password field. On macOS they are none of these, and
// Shift+Delete deletes as it did.
func TestTextFieldsTakeCUAClipboardKeys(t *testing.T) {
	cua := !platform.MacKeys
	for _, multiline := range []bool{false, true} {
		value := NewSignal("one two three")
		var seen []TextKey
		var sel func(a, b int)
		tt := NewTester(func() {
			keys := func(k TextKey) bool {
				seen = append(seen, k)
				return false
			}
			if multiline {
				area := TextArea(value).OnTextKey(keys)
				area.Label("field").Style(style.Width(250), style.Height(100))
				sel = func(a, b int) { area.SetTextSelection(a, b) }
			} else {
				input := TextInput(value).OnTextKey(keys)
				input.Label("field").Style(style.Width(250))
				sel = func(a, b int) { input.SetTextSelection(a, b) }
			}
		}, 300, 200)
		tt.Focus("field")
		selectTwo := func() {
			tt.e.handle(func() { sel(4, 7) })
			tt.Frame()
		}

		selectTwo()
		tt.Key(Ctrl, KeyInsert)
		if want := map[bool]string{true: "two", false: ""}[cua]; tt.Clipboard() != want || value.Peek() != "one two three" {
			t.Errorf("multiline %v: Ctrl+Insert copied %q and left %q, want %q copied", multiline, tt.Clipboard(), value.Peek(), want)
		}

		tt.SetClipboard("")
		selectTwo()
		tt.Key(Shift, KeyDelete)
		if cua && (value.Peek() != "one  three" || tt.Clipboard() != "two") {
			t.Errorf("multiline %v: Shift+Delete left %q and cut %q, want \"one  three\" and \"two\"", multiline, value.Peek(), tt.Clipboard())
		}
		if !cua && (value.Peek() != "one  three" || tt.Clipboard() != "") {
			t.Errorf("multiline %v: Shift+Delete on macOS left %q and cut %q, want \"one  three\" and nothing cut", multiline, value.Peek(), tt.Clipboard())
		}

		tt.SetClipboard("2")
		tt.Key(Shift, KeyInsert)
		if want := map[bool]string{true: "one 2 three", false: "one  three"}[cua]; value.Peek() != want {
			t.Errorf("multiline %v: Shift+Insert left %q, want %q", multiline, value.Peek(), want)
		}

		// With nothing selected, Shift+Delete deletes the next character.
		value.Set("abc")
		tt.Frame()
		tt.e.handle(func() { sel(1, 1) })
		tt.Frame()
		tt.SetClipboard("kept")
		tt.Key(Shift, KeyDelete)
		if value.Peek() != "ac" || tt.Clipboard() != "kept" {
			t.Errorf("multiline %v: Shift+Delete with no selection left %q and clipboard %q, want \"ac\" and \"kept\"", multiline, value.Peek(), tt.Clipboard())
		}

		// OnTextKey sees each of them, Shift+Insert as the others.
		for _, k := range []struct {
			name string
			mods Modifiers
			key  Key
		}{{"Ctrl+Insert", Ctrl, KeyInsert}, {"Shift+Insert", Shift, KeyInsert}, {"Shift+Delete", Shift, KeyDelete}} {
			if !slices.ContainsFunc(seen, func(s TextKey) bool { return s.Mods == k.mods && s.Key == k.key }) {
				t.Errorf("multiline %v: OnTextKey did not see %s", multiline, k.name)
			}
		}
	}

	// A password field cuts nothing: Shift+Delete deletes what it selects.
	secret := NewSignal("secret")
	tt := NewTester(func() {
		TextInput(secret).Password(NewSignal(true)).Label("Password")
	}, 300, 100)
	tt.Focus("Password")
	tt.SetClipboard("before")
	tt.Key(Cmd, KeyA)
	tt.Key(Ctrl, KeyInsert)
	tt.Key(Shift, KeyDelete)
	if secret.Peek() != "" || tt.Clipboard() != "before" {
		t.Errorf("Shift+Delete in a password field left %q and clipboard %q, want it empty and \"before\"", secret.Peek(), tt.Clipboard())
	}
}

// The keys of a button inside a text input, as an app's own clear button,
// are the button's: they neither edit the text nor submit it.
func TestKeysOfAButtonInsideATextInput(t *testing.T) {
	query, clicks, submits, seen := NewSignal("abc"), 0, 0, 0
	tt := NewTester(func() {
		TextInput(query).Search().OnSubmit(func() { submits++ }).OnTextKey(func(TextKey) bool { seen++; return false }).Label("Find").
			Style(style.Width(200), style.Padding(4, 26, 4, 8)).Children(func() {
			ButtonBase().Style(style.Position(style.Absolute), style.Right(5), style.Top(4), style.Width(18), style.Height(18)).
				Label("Clear the search").OnClick(func() { clicks++ })
		})
	}, 400, 200)
	tt.Frame()
	if err := tt.Focus("Clear the search"); err != nil {
		t.Fatal(err)
	}
	for _, k := range []Key{KeyBackspace, KeyDelete, KeyHome, KeyLeft} {
		tt.Key(0, k)
	}
	tt.Key(Cmd, KeyA)
	tt.Key(Cmd, KeyX)
	if query.Peek() != "abc" || seen != 0 || !tt.Focused("Clear the search") {
		t.Errorf("the button's keys edited the text: %q, and OnTextKey saw %d", query.Peek(), seen)
	}
	tt.Key(0, KeyEnter)
	tt.Key(0, KeySpace)
	if clicks != 2 || submits != 0 {
		t.Errorf("Enter and Space on the button clicked it %d times and submitted %d times, want 2 and 0", clicks, submits)
	}
	// The input's own keys still edit it.
	if err := tt.Focus("Find"); err != nil {
		t.Fatal(err)
	}
	tt.Key(0, KeyEnd)
	tt.Key(0, KeyBackspace)
	tt.Key(0, KeyEnter)
	if query.Peek() != "ab" || submits != 1 {
		t.Errorf("Backspace and Enter in the input: %q, %d submits, want ab and 1", query.Peek(), submits)
	}
}
