package ui

import (
	"testing"

	"github.com/egoist/mygo/style"
)

// keyNoter is a focused box noting the keys it hears, down and up, and
// taking those take says.
type keyNote struct {
	down bool
	k    KeyEvent
}

func keysTester(take func(KeyEvent) bool) (*Tester, *[]keyNote) {
	var got []keyNote
	hear := func(down bool) func(KeyEvent) bool {
		return func(k KeyEvent) bool {
			got = append(got, keyNote{down, k})
			return take != nil && take(k)
		}
	}
	tt := NewTester(func() {
		Box().Style(style.Width(100), style.Height(100), style.Background(style.RGB(200, 200, 200))).Focusable().
			OnKey(hear(true)).OnKeyUp(hear(false)).Focus()
	}, 200, 200)
	return tt, &got
}

// A tap of Super alone comes down and up, and tells its side, as
// TestKeysByPositionGTK sees it on Linux.
func TestModifierKeySuperTap(t *testing.T) {
	tt, got := keysTester(nil)
	tt.CodeDown(Super, CodeSuperRight)
	tt.CodeUp(0, CodeSuperRight)
	want := []keyNote{{true, KeyEvent{Code: CodeSuperRight, Mods: Super}}, {false, KeyEvent{Code: CodeSuperRight}}}
	if len(*got) != len(want) {
		t.Fatalf("got %+v, want %+v", *got, want)
	}
	for i, w := range want {
		if g := (*got)[i]; g != w {
			t.Errorf("event %d: %+v, want %+v", i, g, w)
		}
	}
}

// The left and right of a modifier are told apart, with the modifiers held
// as they change.
func TestModifierKeySides(t *testing.T) {
	tt, got := keysTester(nil)
	tt.CodeDown(Shift, CodeShiftLeft)
	tt.CodeDown(Shift, CodeShiftRight)
	tt.CodeUp(Shift, CodeShiftLeft)
	tt.CodeUp(0, CodeShiftRight)
	want := []keyNote{
		{true, KeyEvent{Code: CodeShiftLeft, Mods: Shift}},
		{true, KeyEvent{Code: CodeShiftRight, Mods: Shift}},
		{false, KeyEvent{Code: CodeShiftLeft, Mods: Shift}},
		{false, KeyEvent{Code: CodeShiftRight}},
	}
	if len(*got) != len(want) {
		t.Fatalf("got %+v, want %+v", *got, want)
	}
	for i, w := range want {
		if g := (*got)[i]; g != w {
			t.Errorf("event %d: %+v, want %+v", i, g, w)
		}
	}
}

// Keys of no Key reach the element: the lock keys, the keypad's, the 102nd.
func TestKeysOfNoName(t *testing.T) {
	for _, code := range []KeyCode{CodeCapsLock, CodeNumLock, CodeScrollLock, CodePrintScreen, CodePause, CodeIntlBackslash, CodeNumpad5, CodeNumpadAdd, CodeAltRight} {
		tt, got := keysTester(nil)
		tt.CodeDown(0, code)
		tt.CodeUp(0, code)
		if len(*got) != 2 || (*got)[0] != (keyNote{true, KeyEvent{Code: code}}) || (*got)[1] != (keyNote{false, KeyEvent{Code: code}}) {
			t.Errorf("key %#x: %+v", uint16(code), *got)
		}
	}
}

// Taking one tells the backend, which keeps it from the system; leaving it
// goes on as before, and the modifiers held change either way. Nothing
// else hears it: no shortcut, and no element without the focus.
func TestModifierKeyTaken(t *testing.T) {
	tt, _ := keysTester(func(k KeyEvent) bool { return k.Code == CodeAltLeft })
	if !tt.CodeDown(Alt, CodeAltLeft) {
		t.Error("Alt taken, not told")
	}
	if tt.CodeDown(Alt|Shift, CodeShiftLeft) {
		t.Error("Shift left, told taken")
	}
	var mods Modifiers
	shortcut := 0
	tt = NewTester(func() {
		Box().Style(style.Width(50), style.Height(50)).OnKey(func(KeyEvent) bool { t.Error("an element without the focus heard a key"); return true })
		Shortcut(Ctrl, KeyUnknown, func() { shortcut++ })
	}, 200, 200)
	if tt.CodeDown(Ctrl, CodeControlLeft) {
		t.Error("no element, told taken")
	}
	mods = tt.e.mods
	if mods != Ctrl || shortcut != 0 {
		t.Errorf("modifiers %v, want Ctrl; shortcuts run %d", mods, shortcut)
	}
}
