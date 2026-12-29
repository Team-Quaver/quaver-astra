package ui

import (
	"errors"
	"testing"

	"github.com/egoist/mygo/internal/l10n"
	"github.com/egoist/mygo/internal/platform"
	"github.com/egoist/mygo/style"
)

// recorderTester shows a shortcut recorder named Show launcher, with a
// button after it, and the window's shortcut Cmd+K counting its runs.
func recorderTester(value *Signal[KeyShortcut], opts func(*ShortcutRecorderElement)) (tt *Tester, ran *int) {
	ran = new(int)
	tt = NewTester(func() {
		Shortcut(Cmd, KeyK, func() { *ran++ })
		Column().Style(style.Gap(8), style.Padding(8)).Children(func() {
			r := ShortcutRecorder(value).Label("Show launcher")
			if opts != nil {
				opts(r)
			}
			Button("Next")
		})
	}, 400, 200)
	tt.Frame()
	return tt, ran
}

// TestShortcutRecorderRecords checks that a click starts recording, that
// the field shows the modifiers held, and that the next key pressed with
// a modifier is the shortcut, which the window's shortcuts do not run for.
func TestShortcutRecorderRecords(t *testing.T) {
	value := NewSignal(KeyShortcut{})
	tt, ran := recorderTester(value, nil)
	tt.UseScreenReader()
	if !tt.HasText(l10n.RecordShortcut()) {
		t.Fatalf("an empty recorder shows %q", tt.Texts())
	}
	if tt.HasText(l10n.Clear()) {
		t.Error("an empty recorder shows its clear button")
	}
	if err := tt.Click("Show launcher"); err != nil {
		t.Fatal(err)
	}
	if !tt.Focused("Show launcher") || !tt.HasText(l10n.PressShortcut()) || !tt.CapturingKeys() {
		t.Fatalf("a click: focused %v, capturing %v, shows %q", tt.Focused("Show launcher"), tt.CapturingKeys(), tt.Texts())
	}
	tt.HoldModifiers(Cmd | Shift)
	tt.Frame()
	if held := modifiersText(Cmd | Shift); !tt.HasText(held) {
		t.Errorf("holding Cmd and Shift shows %q, want %q", tt.Texts(), held)
	}
	// Typing keys, with Shift at most, make no shortcut.
	tt.Key(0, KeyJ)
	tt.Key(Shift, KeyJ)
	tt.Key(0, KeySpace)
	tt.Key(0, KeyEnter)
	if !value.Peek().IsZero() || !tt.CapturingKeys() {
		t.Fatalf("typing keys recorded %v", value.Peek())
	}
	tt.Key(Cmd, KeyK)
	want := KeyShortcut{Mods: Cmd, Key: KeyK}
	if value.Peek() != want || *ran != 0 {
		t.Fatalf("Cmd+K recorded %v, the window's shortcut ran %d times", value.Peek(), *ran)
	}
	tt.Frame()
	if tt.CapturingKeys() || !tt.HasText(want.String()) || !tt.Focused("Show launcher") {
		t.Fatalf("after recording: capturing %v, shows %q", tt.CapturingKeys(), tt.Texts())
	}
	wantTold(t, "Announcements", tt.Announcements(), l10n.PressShortcut(), want.String())
	// Recorded, the keys go to the window again.
	tt.Key(Cmd, KeyK)
	if *ran != 1 {
		t.Errorf("Cmd+K after recording ran the window's shortcut %d times", *ran)
	}
	// Function keys need no modifier.
	tt.Key(0, KeyEnter)
	tt.Key(0, KeyF5)
	if got := value.Peek(); got != (KeyShortcut{Key: KeyF5}) {
		t.Errorf("Enter then F5 recorded %v", got)
	}
	// Space starts recording too; Alt and a key is a shortcut.
	tt.Key(0, KeySpace)
	tt.Key(Alt|Shift, Key5)
	if got := value.Peek(); got != (KeyShortcut{Mods: Alt | Shift, Key: Key5}) {
		t.Errorf("Space then Alt+Shift+5 recorded %v", got)
	}
}

// TestShortcutRecorderKeys checks the keys that do not record: Escape
// stops, Backspace and Delete clear, Tab moves on, and a focus that came
// by Tab does not record until Enter.
func TestShortcutRecorderKeys(t *testing.T) {
	start := KeyShortcut{Mods: Cmd | Shift, Key: KeyP}
	value := NewSignal(start)
	recording := []bool{}
	tt, _ := recorderTester(value, func(r *ShortcutRecorderElement) {
		r.OnRecording(func(on bool) { recording = append(recording, on) })
	})
	tt.Key(0, KeyTab)
	if !tt.Focused("Show launcher") || tt.CapturingKeys() {
		t.Fatalf("Tab: focused %v, capturing %v", tt.Focused("Show launcher"), tt.CapturingKeys())
	}
	tt.Key(0, KeyEnter)
	if !tt.CapturingKeys() {
		t.Fatal("Enter did not start recording")
	}
	tt.Key(0, KeyEscape)
	if tt.CapturingKeys() || value.Peek() != start || !tt.Focused("Show launcher") {
		t.Fatalf("Escape: capturing %v, value %v", tt.CapturingKeys(), value.Peek())
	}
	for _, k := range []Key{KeyBackspace, KeyDelete} {
		value.Set(start)
		tt.Key(0, KeyEnter)
		tt.Key(0, k)
		if tt.CapturingKeys() || !value.Peek().IsZero() {
			t.Errorf("%v: capturing %v, value %v", k, tt.CapturingKeys(), value.Peek())
		}
	}
	value.Set(start)
	tt.Key(0, KeyEnter)
	tt.Key(0, KeyTab)
	if tt.CapturingKeys() || !tt.Focused("Next") || value.Peek() != start {
		t.Fatalf("Tab while recording: capturing %v, focus on Next %v", tt.CapturingKeys(), tt.Focused("Next"))
	}
	tt.Key(Shift, KeyTab)
	tt.Key(0, KeySpace)
	tt.Key(Shift, KeyTab)
	if tt.CapturingKeys() || tt.Focused("Show launcher") {
		t.Errorf("Shift+Tab while recording: capturing %v, focus kept", tt.CapturingKeys())
	}
	// Ctrl+Tab is a shortcut.
	tt.Key(0, KeyTab)
	tt.Key(0, KeyEnter)
	tt.Key(Ctrl, KeyTab)
	if got := value.Peek(); got != (KeyShortcut{Mods: Ctrl, Key: KeyTab}) {
		t.Errorf("Ctrl+Tab recorded %v", got)
	}
	want := []bool{true, false, true, false, true, false, true, false, true, false, true, false}
	if len(recording) != len(want) {
		t.Errorf("OnRecording heard %v, want %v", recording, want)
	}
}

// TestShortcutRecorderOnChange checks that OnChange runs as the user
// records a shortcut or clears one, by a key or by the clear button, and
// not as the app sets the value or a refused shortcut leaves it.
func TestShortcutRecorderOnChange(t *testing.T) {
	value := NewSignal(KeyShortcut{})
	var heard []KeyShortcut
	tt, _ := recorderTester(value, func(r *ShortcutRecorderElement) {
		r.OnChange(func() { heard = append(heard, value.Peek()) })
		r.Validate(func(k KeyShortcut) error {
			if k.Key == KeyL {
				return errors.New("Used by Lock")
			}
			return nil
		})
	})
	cmdN := KeyShortcut{Mods: Cmd, Key: KeyN}
	tt.Click("Show launcher")
	tt.Key(Cmd, KeyN)
	tt.Click("Show launcher")
	tt.Key(Cmd, KeyL) // refused
	tt.Key(Cmd, KeyN) // the one it holds
	tt.Click("Show launcher")
	tt.Key(0, KeyBackspace)
	value.Set(cmdN)
	tt.Frame()
	if err := tt.Click(l10n.Clear()); err != nil {
		t.Fatal(err)
	}
	want := []KeyShortcut{cmdN, {}, {}}
	if len(heard) != len(want) || heard[0] != want[0] || heard[1] != want[1] || heard[2] != want[2] {
		t.Errorf("OnChange heard %v, want %v", heard, want)
	}
}

// TestShortcutRecorderRefuses checks that a shortcut of the window's menus,
// or one Validate refuses, is not taken: the field says why and goes on
// recording.
func TestShortcutRecorderRefuses(t *testing.T) {
	value := NewSignal(KeyShortcut{Mods: Cmd, Key: KeyJ})
	tt, _ := recorderTester(value, func(r *ShortcutRecorderElement) {
		r.Validate(func(k KeyShortcut) error {
			if k.Key == KeyL {
				return errors.New("Used by Lock")
			}
			return nil
		})
	})
	tt.UseScreenReader()
	tt.SetMenuShortcut(KeyShortcut{Mods: Cmd, Key: KeyQ}, "Quit")
	tt.SetMenuShortcut(KeyShortcut{Mods: Cmd, Key: KeyJ}, "Jump")
	tt.Click("Show launcher")
	tt.Key(Cmd, KeyQ)
	used := l10n.ShortcutUsedByMenu("Quit")
	tt.Frame()
	if value.Peek() != (KeyShortcut{Mods: Cmd, Key: KeyJ}) || !tt.CapturingKeys() || !tt.HasText(used) {
		t.Fatalf("Cmd+Q of a menu: value %v, capturing %v, shows %q", value.Peek(), tt.CapturingKeys(), tt.Texts())
	}
	tt.Key(Cmd|Shift, KeyL)
	tt.Frame()
	if !tt.HasText("Used by Lock") || !tt.CapturingKeys() {
		t.Fatalf("a shortcut Validate refuses: capturing %v, shows %q", tt.CapturingKeys(), tt.Texts())
	}
	// The shortcut it holds is no conflict, though a menu has it too.
	tt.Key(Cmd, KeyJ)
	if tt.CapturingKeys() || value.Peek() != (KeyShortcut{Mods: Cmd, Key: KeyJ}) {
		t.Fatalf("its own shortcut: capturing %v, value %v", tt.CapturingKeys(), value.Peek())
	}
	wantTold(t, "Announcements", tt.Announcements(), l10n.PressShortcut(), used, "Used by Lock", value.Peek().String())
	tt.Click("Show launcher")
	tt.Key(Ctrl|Alt, KeyM)
	if value.Peek() != (KeyShortcut{Mods: Ctrl | Alt, Key: KeyM}) {
		t.Errorf("Ctrl+Alt+M recorded %v", value.Peek())
	}
}

// TestShortcutRecorderEnds checks what else ends recording: the window
// losing the keyboard, a click elsewhere, the cancel button, another
// recorder starting, and the recorder going away.
func TestShortcutRecorderEnds(t *testing.T) {
	a, b := NewSignal(KeyShortcut{}), NewSignal(KeyShortcut{Mods: Cmd, Key: KeyB})
	shown := NewSignal(true)
	tt := NewTester(func() {
		Column().Style(style.Gap(8)).Children(func() {
			Show(shown, func() { ShortcutRecorder(a).Label("A") })
			ShortcutRecorder(b).Label("B")
			Button("Other")
		})
	}, 400, 200)
	tt.Frame()
	tt.Click("A")
	tt.SetFocused(false)
	if tt.CapturingKeys() {
		t.Error("recording went on in a window without the keyboard")
	}
	tt.SetFocused(true)
	tt.Click("A")
	tt.Click("Other")
	if tt.CapturingKeys() {
		t.Error("recording went on after a click elsewhere")
	}
	tt.Click("A")
	tt.ClickAt(Point{390, 190})
	if tt.CapturingKeys() {
		t.Error("recording went on after a click on the window's background")
	}
	tt.Click("A")
	if err := tt.Click(l10n.Cancel()); err != nil {
		t.Fatal(err)
	}
	if tt.CapturingKeys() {
		t.Error("the cancel button left it recording")
	}
	tt.Click("A")
	tt.Click("B")
	tt.Key(Cmd, KeyN)
	if !a.Peek().IsZero() || b.Peek() != (KeyShortcut{Mods: Cmd, Key: KeyN}) {
		t.Errorf("A then B recorded %v and %v", a.Peek(), b.Peek())
	}
	// The clear button clears B.
	if err := tt.Click(l10n.Clear()); err != nil {
		t.Fatal(err)
	}
	if !b.Peek().IsZero() {
		t.Errorf("Clear left %v", b.Peek())
	}
	tt.Click("A")
	shown.Set(false)
	tt.Frame()
	if tt.CapturingKeys() {
		t.Error("a recorder gone left the window capturing keys")
	}
}

// TestShortcutRecorderDisabled checks that a disabled recorder does not
// record.
func TestShortcutRecorderDisabled(t *testing.T) {
	value := NewSignal(KeyShortcut{})
	tt := NewTester(func() {
		ShortcutRecorder(value).Label("Show launcher").Disabled(true)
	}, 300, 100)
	tt.Frame()
	tt.Click("Show launcher")
	tt.Key(Cmd, KeyK)
	if tt.CapturingKeys() || !value.Peek().IsZero() {
		t.Errorf("a disabled recorder recorded %v", value.Peek())
	}
}

// TestShortcutRecorderAccess checks what assistive technology reads: a
// button named by its label whose value is the shortcut, pressing which
// records, and the clear button beside it.
func TestShortcutRecorderAccess(t *testing.T) {
	value := NewSignal(KeyShortcut{Mods: Cmd | Shift, Key: KeyK})
	tt, _ := recorderTester(value, nil)
	n, ok := tt.AccessByRole(RoleButton, "Show launcher")
	if !ok || n.Value != value.Peek().String() {
		t.Fatalf("the recorder reads %+v", n)
	}
	if _, ok := tt.AccessByRole(RoleButton, l10n.Clear()); !ok {
		t.Error("assistive technology sees no clear button")
	}
	accessAct(t, tt, "Show launcher", platform.AccessPress)
	if !tt.CapturingKeys() {
		t.Fatal("pressing it did not start recording")
	}
	tt.HoldModifiers(Ctrl)
	tt.Frame()
	if n, _ := tt.AccessByRole(RoleButton, "Show launcher"); n.Value != modifiersText(Ctrl) {
		t.Errorf("recording with Ctrl held reads %q", n.Value)
	}
	if _, ok := tt.AccessByRole(RoleButton, l10n.Cancel()); !ok {
		t.Error("assistive technology sees no cancel button while it records")
	}
}

// TestShortcutRecorderRTL checks that the clear button is at the field's
// end, its left right to left.
func TestShortcutRecorderRTL(t *testing.T) {
	value := NewSignal(KeyShortcut{Mods: Cmd, Key: KeyK})
	view := func() { ShortcutRecorder(value).Label("Show launcher").Style(style.Width(200)) }
	for _, rtl := range []bool{false, true} {
		tt := NewTester(view, 300, 100)
		if rtl {
			tt = rtlTester(view, 300, 100)
		}
		tt.Frame()
		field, _ := tt.Find("Show launcher")
		x, ok := tt.Find(l10n.Clear())
		if !ok {
			t.Fatal("no clear button")
		}
		if atEnd := x.X > field.X+field.W/2; atEnd == rtl {
			t.Errorf("right to left %v: the clear button is at %v in %v", rtl, x, field)
		}
	}
}

// TestKeyShortcutText checks how shortcuts are written and read back.
func TestKeyShortcutText(t *testing.T) {
	for _, k := range []KeyShortcut{
		{Mods: Super | Shift, Key: KeyK}, {Mods: Ctrl | Alt, Key: KeyF5}, {Key: KeyF12},
		{Mods: Cmd, Key: KeyComma}, {Mods: Alt, Key: KeySpace}, {Mods: Ctrl | Shift, Key: KeyLeft}, {},
	} {
		got, err := ParseKeyShortcut(k.Accelerator())
		if err != nil || got != k {
			t.Errorf("%q read back %v, %v; want %v", k.Accelerator(), got, err, k)
		}
		if k.String() != ShortcutText(k.Mods, k.Key) {
			t.Errorf("%v writes %q", k, k.String())
		}
	}
	if got, err := ParseKeyShortcut("CmdOrCtrl+Shift+P"); err != nil || got != (KeyShortcut{Mods: Cmd | Shift, Key: KeyP}) {
		t.Errorf("CmdOrCtrl+Shift+P reads %v, %v", got, err)
	}
	if got, err := ParseKeyShortcut("CmdOrCtrl+Comma"); err != nil || got != (KeyShortcut{Mods: Cmd, Key: KeyComma}) {
		t.Errorf("CmdOrCtrl+Comma reads %v, %v", got, err)
	}
	if got := (KeyShortcut{Mods: Super | Shift, Key: KeyK}).Accelerator(); got != "Super+Shift+K" {
		t.Errorf("Super+Shift+K writes %q", got)
	}
	for _, bad := range []string{"Ctrl+", "Ctrl+Nope", "Ctrl+VolumeUp"} {
		if _, err := ParseKeyShortcut(bad); err == nil {
			t.Errorf("%q read without an error", bad)
		}
	}
}

// TestKeyShortcutPunctuationAndInsert checks that the punctuation keys and
// Insert are written as accelerators, read back, and recorded.
func TestKeyShortcutPunctuationAndInsert(t *testing.T) {
	value := NewSignal(KeyShortcut{})
	tt, _ := recorderTester(value, nil)
	for _, tc := range []struct {
		key  Key
		name string
	}{
		{KeySemicolon, ";"},
		{KeyQuote, "'"},
		{KeyBracketLeft, "["},
		{KeyBracketRight, "]"},
		{KeyBackslash, `\`},
		{KeyBackquote, "`"},
		{KeyInsert, "Insert"},
	} {
		want := KeyShortcut{Mods: Ctrl | Alt, Key: tc.key}
		wantAcc := "Ctrl+Alt+" + tc.name
		if got := want.Accelerator(); got != wantAcc {
			t.Errorf("%s writes %q, want %q", tc.name, got, wantAcc)
		}
		if got, err := ParseKeyShortcut(wantAcc); err != nil || got != want {
			t.Errorf("%s reads %v, %v; want %v", wantAcc, got, err, want)
		}
		if !want.recordable() {
			t.Errorf("%s is not recordable", wantAcc)
		}
		if err := tt.Click("Show launcher"); err != nil {
			t.Fatal(err)
		}
		tt.Key(Ctrl|Alt, tc.key)
		if got := value.Peek(); got != want {
			t.Errorf("pressing %s recorded %v, want %v", wantAcc, got, want)
		}
		tt.Frame()
		if tt.CapturingKeys() || !tt.HasText(want.String()) {
			t.Errorf("after recording %s: capturing %v, shows %q", wantAcc, tt.CapturingKeys(), tt.Texts())
		}
	}
}
